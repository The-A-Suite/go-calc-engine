package ods

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"fmt"
	"hash/crc32"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// Marshal serializes wb to an .ods package.
func Marshal(wb *engine.Workbook) ([]byte, error) {
	if wb == nil {
		return nil, fmt.Errorf("ods: nil workbook")
	}
	snap := wb.PublishSnapshot()
	if len(snap.Sheets) == 0 {
		return nil, fmt.Errorf("ods: cannot write a workbook with no sheets")
	}
	raw := snap.Extras.ODS
	sb := newStyleBuilder(&raw)
	ctx := newWriteContext(snap, sb)
	var body strings.Builder
	if ctx.dvDefsXML != "" {
		body.WriteString(ctx.dvDefsXML)
	}
	for _, sh := range snap.Sheets {
		writeSheet(&body, snap, sh, sb, ctx)
	}
	body.WriteString(ctx.workbookNamesXML())
	body.WriteString(writeDatabaseRangeElements(snap))
	for _, el := range raw.SpreadsheetElements {
		body.WriteString(el)
	}
	body.WriteString(writeGceWorkbookProtection(snap))
	content := buildContentXML(sb.autoStylesXML(), body.String(), &raw)
	styles := buildStylesXML(sb, &raw)
	meta := buildMetaXML()
	manifest := buildManifestXML(&raw)
	return writePackage(content, styles, meta, manifest, &raw)
}

type styleBuilder struct {
	raw      *engine.ODSRaw
	reserved map[string]bool

	dataNames map[string]string
	dataXML   strings.Builder
	nextData  int

	cellNames map[engine.CellStyleSpec]string
	cellXML   strings.Builder
	nextCell  int

	colNames map[float64]string
	colXML   strings.Builder
	nextCol  int

	rowNames map[float64]string
	rowXML   strings.Builder
	nextRow  int

	textNames map[string]string
	textXML   strings.Builder
	nextText  int

	cfNames map[engine.ConditionalFormatStyle]string
	cfXML   strings.Builder
	nextCF  int
}

func extractRawStyleName(rawXML string) string {
	const marker = `style:name="`
	i := strings.Index(rawXML, marker)
	if i < 0 {
		return ""
	}
	start := i + len(marker)
	end := strings.IndexByte(rawXML[start:], '"')
	if end < 0 {
		return ""
	}
	return rawXML[start : start+end]
}

func newStyleBuilder(raw *engine.ODSRaw) *styleBuilder {
	sb := &styleBuilder{
		raw:       raw,
		reserved:  make(map[string]bool),
		dataNames: make(map[string]string),
		cellNames: make(map[engine.CellStyleSpec]string),
		colNames:  make(map[float64]string),
		rowNames:  make(map[float64]string),
		textNames: make(map[string]string),
		cfNames:   make(map[engine.ConditionalFormatStyle]string),
	}
	if raw != nil {
		for _, def := range raw.DefaultStyles {
			if name := extractRawStyleName(def); name != "" {
				sb.reserved[name] = true
			}
		}
		for _, def := range raw.Styles {
			if name := extractRawStyleName(def); name != "" {
				sb.reserved[name] = true
			}
		}
	}
	return sb
}

func (sb *styleBuilder) claim(prefix string, counter *int) string {
	for {
		*counter++
		name := fmt.Sprintf("%s%d", prefix, *counter)
		if sb.reserved[name] {
			continue
		}
		sb.reserved[name] = true
		return name
	}
}

func (sb *styleBuilder) autoStylesXML() string {
	var b strings.Builder
	b.WriteString(sb.dataXML.String())
	b.WriteString(sb.cellXML.String())
	b.WriteString(sb.colXML.String())
	b.WriteString(sb.rowXML.String())
	b.WriteString(sb.textXML.String())
	return b.String()
}

func (sb *styleBuilder) dataStyle(formatCode string) string {
	if formatCode == "" || strings.EqualFold(formatCode, "General") {
		return ""
	}
	if name, ok := sb.dataNames[formatCode]; ok {
		return name
	}
	name := sb.claim("N", &sb.nextData)
	xml, ok := excelFormatToODSStyles(formatCode, name)
	if !ok {
		sb.dataNames[formatCode] = ""
		return ""
	}
	sb.dataNames[formatCode] = name
	sb.dataXML.WriteString(xml)
	return name
}

func (sb *styleBuilder) textStyle(run engine.RichTextRun) string {
	tmpl := run
	tmpl.Text = ""
	if !runHasFormatting(tmpl) {
		return ""
	}
	key := fmt.Sprintf("%t|%t|%t|%t|%s|%g|%s", tmpl.Bold, tmpl.Italic, tmpl.Underline, tmpl.Strike,
		tmpl.FontName, tmpl.FontSize, tmpl.Color)
	if name, ok := sb.textNames[key]; ok {
		return name
	}
	name := sb.claim("T", &sb.nextText)
	var attrs []string
	if tmpl.Bold {
		attrs = append(attrs, `fo:font-weight="bold"`)
	}
	if tmpl.Italic {
		attrs = append(attrs, `fo:font-style="italic"`)
	}
	if tmpl.Underline {
		attrs = append(attrs, `style:text-underline-style="solid"`)
	}
	if tmpl.Strike {
		attrs = append(attrs, `fo:strike-through="true" style:text-line-through-type="solid"`)
	}
	if c := odsColor(tmpl.Color); c != "" {
		attrs = append(attrs, `fo:color="`+c+`"`)
	}
	if tmpl.FontSize > 0 {
		attrs = append(attrs, `fo:font-size="`+strconv.FormatFloat(tmpl.FontSize, 'f', -1, 64)+`pt"`)
	}
	if tmpl.FontName != "" {
		attrs = append(attrs, `fo:font-family="`+escXML(tmpl.FontName)+`"`)
	}
	if len(attrs) == 0 {
		return ""
	}
	sb.textXML.WriteString(`<style:style style:name="` + name + `" style:family="text"><style:text-properties ` +
		strings.Join(attrs, " ") + `/></style:style>`)
	sb.textNames[key] = name
	return name
}

func (sb *styleBuilder) cfStyle(style engine.ConditionalFormatStyle) string {
	if style == (engine.ConditionalFormatStyle{}) {
		return ""
	}
	if name, ok := sb.cfNames[style]; ok {
		return name
	}
	name := sb.claim("cs", &sb.nextCF)
	var b strings.Builder
	b.WriteString(`<style:style style:name="` + name + `" style:family="table-cell">`)
	if c := odsColor(style.FillColor); c != "" {
		b.WriteString(`<style:table-cell-properties fo:background-color="` + c + `"/>`)
	}
	var textAttrs []string
	if c := odsColor(style.FontColor); c != "" {
		textAttrs = append(textAttrs, `fo:color="`+c+`"`)
	}
	if style.Bold {
		textAttrs = append(textAttrs, `fo:font-weight="bold"`)
	}
	if style.Italic {
		textAttrs = append(textAttrs, `fo:font-style="italic"`)
	}
	if style.Underline {
		textAttrs = append(textAttrs, `style:text-underline-style="solid"`)
	}
	if len(textAttrs) > 0 {
		b.WriteString(`<style:text-properties ` + strings.Join(textAttrs, " ") + `/>`)
	}
	b.WriteString(`</style:style>`)
	sb.cfXML.WriteString(b.String())
	sb.cfNames[style] = name
	return name
}

func (sb *styleBuilder) cellStyle(spec engine.CellStyleSpec) (string, bool) {
	if spec == (engine.CellStyleSpec{}) {
		return "", false
	}
	if name, ok := sb.cellNames[spec]; ok {
		return name, name != ""
	}
	dataName := sb.dataStyle(spec.NumberFormat)
	props, hasProps := cellStylePropsXML(spec)
	if !hasProps && dataName == "" {
		sb.cellNames[spec] = ""
		return "", false
	}
	name := fmt.Sprintf("ce%d", sb.nextCell+1)
	sb.nextCell++
	var b strings.Builder
	b.WriteString(`<style:style style:name="` + name + `" style:family="table-cell"`)
	if dataName != "" {
		b.WriteString(` style:data-style-name="` + dataName + `"`)
	}
	b.WriteString(`>`)
	b.WriteString(props)
	b.WriteString(`</style:style>`)
	sb.cellXML.WriteString(b.String())
	sb.cellNames[spec] = name
	return name, true
}

func (sb *styleBuilder) colStyle(widthChars float64) string {
	cm := columnCMFromChars(widthChars)
	if cm <= 0 {
		return ""
	}
	if name, ok := sb.colNames[cm]; ok {
		return name
	}
	name := fmt.Sprintf("co%d", sb.nextCol+1)
	sb.nextCol++
	sb.colXML.WriteString(`<style:style style:name="` + name + `" style:family="table-column"><style:table-column-properties style:column-width="` + formatCM(cm) + `cm"/></style:style>`)
	sb.colNames[cm] = name
	return name
}

func (sb *styleBuilder) rowStyle(heightPT float64) string {
	cm := rowHeightCMFromPT(heightPT)
	if cm <= 0 {
		return ""
	}
	if name, ok := sb.rowNames[cm]; ok {
		return name
	}
	name := fmt.Sprintf("ro%d", sb.nextRow+1)
	sb.nextRow++
	sb.rowXML.WriteString(`<style:style style:name="` + name + `" style:family="table-row"><style:table-row-properties style:row-height="` + formatCM(cm) + `cm"/></style:style>`)
	sb.rowNames[cm] = name
	return name
}

func formatCM(v float64) string {
	return strconv.FormatFloat(v, 'f', 4, 64)
}

func cellStylePropsXML(spec engine.CellStyleSpec) (string, bool) {
	var b strings.Builder
	if tp := cellPropsXML(spec); tp != "" {
		b.WriteString(tp)
	}
	if tx := textPropsXML(spec); tx != "" {
		b.WriteString(tx)
	}
	if pp := paragraphPropsXML(spec); pp != "" {
		b.WriteString(pp)
	}
	return b.String(), b.Len() > 0
}

func cellPropsXML(spec engine.CellStyleSpec) string {
	var attrs []string
	if bg := odsColor(spec.FillColor); bg != "" {
		attrs = append(attrs, `fo:background-color="`+bg+`"`)
	}
	if v := odsBorder(spec.Borders.Top); v != "" {
		attrs = append(attrs, `fo:border-top="`+v+`"`)
	}
	if v := odsBorder(spec.Borders.Bottom); v != "" {
		attrs = append(attrs, `fo:border-bottom="`+v+`"`)
	}
	if v := odsBorder(spec.Borders.Left); v != "" {
		attrs = append(attrs, `fo:border-left="`+v+`"`)
	}
	if v := odsBorder(spec.Borders.Right); v != "" {
		attrs = append(attrs, `fo:border-right="`+v+`"`)
	}
	if spec.WrapText {
		attrs = append(attrs, `fo:wrap-option="wrap"`)
	}
	switch spec.VAlign {
	case "top":
		attrs = append(attrs, `style:vertical-align="top"`)
	case "center":
		attrs = append(attrs, `style:vertical-align="middle"`)
	case "bottom":
		attrs = append(attrs, `style:vertical-align="bottom"`)
	}
	if spec.Unlocked || spec.Hidden {
		switch {
		case spec.Unlocked && spec.Hidden:
			attrs = append(attrs, `style:cell-protect="formula-hidden"`)
		case spec.Unlocked:
			attrs = append(attrs, `style:cell-protect="none"`)
		default:
			attrs = append(attrs, `style:cell-protect="protected formula-hidden"`)
		}
	}
	if len(attrs) == 0 {
		return ""
	}
	return `<style:table-cell-properties ` + strings.Join(attrs, " ") + `/>`
}

func textPropsXML(spec engine.CellStyleSpec) string {
	var attrs []string
	if spec.Bold {
		attrs = append(attrs, `fo:font-weight="bold"`)
	}
	if spec.Italic {
		attrs = append(attrs, `fo:font-style="italic"`)
	}
	if spec.Underline {
		attrs = append(attrs, `style:text-underline-style="solid"`)
	}
	if spec.Strike {
		attrs = append(attrs, `fo:strike-through="true"`)
	}
	if c := odsColor(spec.FontColor); c != "" {
		attrs = append(attrs, `fo:color="`+c+`"`)
	}
	if spec.FontSize != 0 {
		attrs = append(attrs, `fo:font-size="`+strconv.FormatFloat(spec.FontSize, 'f', -1, 64)+`pt"`)
	}
	if spec.FontName != "" {
		attrs = append(attrs, `fo:font-family="`+escXML(spec.FontName)+`"`)
	}
	switch spec.VertAlign {
	case "superscript":
		attrs = append(attrs, `style:text-position="super"`)
	case "subscript":
		attrs = append(attrs, `style:text-position="sub"`)
	}
	if len(attrs) == 0 {
		return ""
	}
	return `<style:text-properties ` + strings.Join(attrs, " ") + `/>`
}

func paragraphPropsXML(spec engine.CellStyleSpec) string {
	var align string
	switch spec.HAlign {
	case "left":
		align = "start"
	case "center":
		align = "center"
	case "right":
		align = "end"
	case "justify":
		align = "justify"
	}
	if align == "" {
		return ""
	}
	return `<style:paragraph-properties fo:text-align="` + align + `"/>`
}

func snapshotStyleSpec(snap *engine.Snapshot, coord cell.Coord, styleIdx uint32) (engine.CellStyleSpec, bool) {
	spec, ok := snap.StyleSpecAt(coord)
	if !ok {
		spec = engine.CellStyleSpec{}
	}
	if nf := snap.NumberFormat(styleIdx); nf != "" && !strings.EqualFold(nf, "General") {
		spec.NumberFormat = nf
	} else if strings.EqualFold(spec.NumberFormat, "General") {
		spec.NumberFormat = ""
	}
	if spec == (engine.CellStyleSpec{}) {
		return spec, false
	}
	return spec, true
}

type writeCell struct {
	styleName string
	covered   bool
	spanCols  uint32
	spanRows  uint32
}

func writeSheet(b *strings.Builder, snap *engine.Snapshot, sh engine.Sheet, sb *styleBuilder, ctx *writeContext) {
	sheet := sh.ID
	meta := snap.SheetMeta[sheet]
	rows := make(map[uint32]map[uint32]*writeCell)
	get := func(r, c uint32) *writeCell {
		row := rows[r]
		if row == nil {
			row = make(map[uint32]*writeCell)
			rows[r] = row
		}
		wc := row[c]
		if wc == nil {
			wc = &writeCell{}
			row[c] = wc
		}
		return wc
	}

	for key, tile := range snap.Tiles {
		if key.Sheet() != sheet {
			continue
		}
		baseRow := key.TileRow() * storage.TileSize
		baseCol := key.TileCol() * storage.TileSize
		for idx := 0; idx < storage.CellsPerTile; idx++ {
			if tile.PopulatedMask[idx>>6]&(uint64(1)<<(uint(idx)&63)) == 0 {
				continue
			}
			if tile.Cells[idx].Type == cell.TypeEmpty {
				continue
			}
			get(baseRow+uint32(idx/storage.TileSize), baseCol+uint32(idx%storage.TileSize))
		}
	}
	for c := range snap.Formulas {
		if c.Sheet() == sheet {
			get(c.Row(), c.Col())
		}
	}
	for c := range snap.OpaqueFormulas {
		if c.Sheet() == sheet {
			get(c.Row(), c.Col())
		}
	}
	for c, styleIdx := range snap.CellStyles {
		if c.Sheet() != sheet {
			continue
		}
		spec, ok := snapshotStyleSpec(snap, c, styleIdx)
		if !ok {
			continue
		}
		name, ok2 := sb.cellStyle(spec)
		if !ok2 {
			continue
		}
		wc := get(c.Row(), c.Col())
		wc.styleName = name
	}
	for _, m := range meta.Merges {
		if m.R1 >= cell.MaxRows || m.C1 >= cell.MaxCols {
			continue
		}
		r2 := m.R2
		c2 := m.C2
		if r2 >= cell.MaxRows {
			r2 = cell.MaxRows - 1
		}
		if c2 >= cell.MaxCols {
			c2 = cell.MaxCols - 1
		}
		if r2 < m.R1 || c2 < m.C1 {
			continue
		}
		anchor := get(m.R1, m.C1)
		anchor.spanCols = c2 - m.C1 + 1
		anchor.spanRows = r2 - m.R1 + 1
		for r := m.R1; r <= r2; r++ {
			for c := m.C1; c <= c2; c++ {
				if r == m.R1 && c == m.C1 {
					continue
				}
				wc := get(r, c)
				wc.covered = true
			}
		}
	}

	for coord := range ctx.comments {
		if coord.Sheet() == sheet {
			get(coord.Row(), coord.Col())
		}
	}
	for coord := range ctx.extras {
		if coord.Sheet() == sheet {
			get(coord.Row(), coord.Col())
		}
	}

	rowSet := make(map[uint32]bool)
	hasCells, maxCol := false, uint32(0)
	bumpCol := func(c uint32) {
		if !hasCells || c > maxCol {
			maxCol = c
		}
		hasCells = true
	}
	for r, cols := range rows {
		if len(cols) == 0 {
			continue
		}
		rowSet[r] = true
		for c := range cols {
			bumpCol(c)
		}
	}
	for c := range meta.ColWidths {
		bumpCol(c)
	}
	for c := range meta.HiddenCols {
		bumpCol(c)
	}
	for c := range snap.ColStyles[sheet] {
		bumpCol(c)
	}
	if meta.FreezeCols > 0 && meta.FreezeCols-1 > maxCol {
		maxCol = meta.FreezeCols - 1
	}

	maxRow, hasRow := uint32(0), false
	bumpRow := func(r uint32) {
		if !hasRow || r > maxRow {
			maxRow = r
		}
		hasRow = true
	}
	for r := range rowSet {
		bumpRow(r)
	}
	for r := range meta.RowHeights {
		rowSet[r] = true
		bumpRow(r)
	}
	for r := range meta.HiddenRows {
		rowSet[r] = true
		bumpRow(r)
	}
	for r := range snap.RowStyles[sheet] {
		rowSet[r] = true
		bumpRow(r)
	}
	if meta.FreezeRows > 0 && meta.FreezeRows-1 > maxRow {
		maxRow = meta.FreezeRows - 1
	}
	_ = hasRow

	const maxValidationCells = 100000
	for _, rule := range ctx.dvRules {
		if rule.sheet != sheet {
			continue
		}
		rr2, cc2 := rule.r2, rule.c2
		area := uint64(rr2-rule.r1+1) * uint64(cc2-rule.c1+1)
		if area > maxValidationCells {
			limRow := maxRow
			if !hasRow || limRow < rule.r1 {
				limRow = rule.r1
			}
			limCol := maxCol
			if !hasCells || limCol < rule.c1 {
				limCol = rule.c1
			}
			if limRow < rr2 {
				rr2 = limRow
			}
			if limCol < cc2 {
				cc2 = limCol
			}
		}
		for r := rule.r1; r <= rr2; r++ {
			rowSet[r] = true
			bumpRow(r)
			for c := rule.c1; c <= cc2; c++ {
				get(r, c)
				bumpCol(c)
			}
		}
	}

	colSpecials := make(map[uint32]colSpecial)
	for c, w := range meta.ColWidths {
		cs := colSpecials[c]
		cs.style = sb.colStyle(w)
		colSpecials[c] = cs
	}
	for c := range meta.HiddenCols {
		cs := colSpecials[c]
		cs.hidden = true
		colSpecials[c] = cs
	}
	for c, styleIdx := range snap.ColStyles[sheet] {
		spec, ok := snap.StyleSpec(styleIdx)
		if !ok {
			continue
		}
		name, ok2 := sb.cellStyle(spec)
		if !ok2 {
			continue
		}
		cs := colSpecials[c]
		cs.defaultCell = name
		colSpecials[c] = cs
	}

	b.WriteString(`<table:table table:name="` + escXML(sh.Name) + `"`)
	if sh.Visibility != engine.SheetVisible {
		b.WriteString(` table:display="false"`)
	}
	rawODS := snap.Extras.ODS
	if meta.Protected {
		b.WriteString(` table:protected="true"`)
		if rawKey, ok := rawODS.ProtectionKeys[sheet]; ok {
			b.WriteString(odsProtectionKeyAttrs(meta.ProtectionHash, rawKey, true))
		} else {
			b.WriteString(odsProtectionKeyAttrs(meta.ProtectionHash, engine.ODSProtectionKey{}, false))
		}
	}
	b.WriteString(`>`)
	if meta.Protected && meta.ProtectionOptions != nil {
		if attrs := loextProtectionAttrs(meta.ProtectionOptions); attrs != "" {
			b.WriteString(`<loext:table-protection ` + attrs + `/>`)
		} else {
			b.WriteString(`<loext:table-protection/>`)
		}
	}
	for _, el := range rawODS.SheetElements[sheet] {
		b.WriteString(el)
	}

	if meta.FreezeCols > 0 {
		b.WriteString(`<table:table-header-columns>`)
		writeColumns(b, 0, meta.FreezeCols-1, colSpecials)
		b.WriteString(`</table:table-header-columns>`)
		writeColumns(b, meta.FreezeCols, maxCol, colSpecials)
	} else {
		writeColumns(b, 0, maxCol, colSpecials)
	}

	sortedRows := make([]uint32, 0, len(rowSet))
	for r := range rowSet {
		sortedRows = append(sortedRows, r)
	}
	sort.Slice(sortedRows, func(i, j int) bool { return sortedRows[i] < sortedRows[j] })

	if len(sortedRows) == 0 && meta.FreezeRows == 0 {
		writeRow(b, snap, sheet, 0, nil, meta, sb, ctx)
	} else if meta.FreezeRows > 0 {
		b.WriteString(`<table:table-header-rows>`)
		writeRowsRange(b, snap, sheet, rows, sortedRows, meta, sb, ctx, 0, meta.FreezeRows-1)
		b.WriteString(`</table:table-header-rows>`)
		if maxRow >= meta.FreezeRows {
			writeRowsRange(b, snap, sheet, rows, sortedRows, meta, sb, ctx, meta.FreezeRows, maxRow)
		}
	} else {
		writeRowsRange(b, snap, sheet, rows, sortedRows, meta, sb, ctx, 0, maxRow)
	}
	b.WriteString(ctx.localNamesXML(sheet))
	b.WriteString(ctx.conditionalFormatsXML(sheet))
	b.WriteString(`</table:table>`)
}

type colSpecial struct {
	style       string
	hidden      bool
	defaultCell string
}

func writeColumns(b *strings.Builder, start, end uint32, specials map[uint32]colSpecial) {
	if start > end {
		return
	}
	for c := start; c <= end; {
		sp, hasSp := specials[c]
		runEnd := c
		for runEnd+1 <= end {
			next, hasNext := specials[runEnd+1]
			if hasNext != hasSp {
				break
			}
			if hasSp && next != sp {
				break
			}
			runEnd++
		}
		n := runEnd - c + 1
		b.WriteString(`<table:table-column`)
		if hasSp {
			if sp.style != "" {
				b.WriteString(` table:style-name="` + sp.style + `"`)
			}
			if sp.defaultCell != "" {
				b.WriteString(` table:default-cell-style-name="` + sp.defaultCell + `"`)
			}
			if sp.hidden {
				b.WriteString(` table:visibility="collapse"`)
			}
		}
		if n > 1 {
			fmt.Fprintf(b, ` table:number-columns-repeated="%d"`, n)
		}
		b.WriteString(`/>`)
		c = runEnd + 1
	}
}

func writeRowsRange(b *strings.Builder, snap *engine.Snapshot, sheet uint16, rows map[uint32]map[uint32]*writeCell, sortedRows []uint32, meta engine.SheetMeta, sb *styleBuilder, ctx *writeContext, start, end uint32) {
	if start > end {
		return
	}
	cursor := start
	for _, r := range sortedRows {
		if r < start {
			continue
		}
		if r > end {
			break
		}
		if r > cursor {
			writeEmptyRows(b, r-cursor)
		}
		writeRow(b, snap, sheet, r, rows[r], meta, sb, ctx)
		cursor = r + 1
	}
	if cursor <= end {
		writeEmptyRows(b, end-cursor+1)
	}
}

func writeEmptyRows(b *strings.Builder, n uint32) {
	if n == 0 {
		return
	}
	b.WriteString(`<table:table-row`)
	if n > 1 {
		fmt.Fprintf(b, ` table:number-rows-repeated="%d"`, n)
	}
	b.WriteString(`><table:table-cell/></table:table-row>`)
}

func writeRow(b *strings.Builder, snap *engine.Snapshot, sheet uint16, r uint32, cells map[uint32]*writeCell, meta engine.SheetMeta, sb *styleBuilder, ctx *writeContext) {
	b.WriteString(`<table:table-row`)
	if h, ok := meta.RowHeights[r]; ok {
		if name := sb.rowStyle(h); name != "" {
			b.WriteString(` table:style-name="` + name + `"`)
		}
	}
	if meta.HiddenRows[r] {
		b.WriteString(` table:visibility="collapse"`)
	}
	if styleIdx := snap.RowStyles[sheet][r]; styleIdx != 0 {
		if spec, ok := snap.StyleSpec(styleIdx); ok {
			if name, ok2 := sb.cellStyle(spec); ok2 {
				b.WriteString(` table:default-cell-style-name="` + name + `"`)
			}
		}
	}
	b.WriteString(`>`)
	if len(cells) == 0 {
		b.WriteString(`<table:table-cell/>`)
	} else {
		cols := make([]uint32, 0, len(cells))
		for c := range cells {
			cols = append(cols, c)
		}
		sort.Slice(cols, func(i, j int) bool { return cols[i] < cols[j] })
		cursor := uint32(0)
		for _, c := range cols {
			if c > cursor {
				n := c - cursor
				b.WriteString(`<table:table-cell`)
				if n > 1 {
					fmt.Fprintf(b, ` table:number-columns-repeated="%d"`, n)
				}
				b.WriteString(`/>`)
			}
			writeCellXML(b, snap, sheet, r, c, cells[c], sb, ctx)
			cursor = c + 1
		}
	}
	b.WriteString(`</table:table-row>`)
}

func writeCellXML(b *strings.Builder, snap *engine.Snapshot, sheet uint16, r, c uint32, wc *writeCell, sb *styleBuilder, ctx *writeContext) {
	if wc.covered {
		b.WriteString(`<table:covered-table-cell/>`)
		return
	}
	coord := cell.MakeCoord(sheet, r, c)
	var attrs strings.Builder
	if wc.styleName != "" {
		attrs.WriteString(` table:style-name="` + wc.styleName + `"`)
	}
	if wc.spanCols > 1 {
		fmt.Fprintf(&attrs, ` table:number-columns-spanned="%d"`, wc.spanCols)
	}
	if wc.spanRows > 1 {
		fmt.Fprintf(&attrs, ` table:number-rows-spanned="%d"`, wc.spanRows)
	}
	if f, ok := snap.FormulaText(coord); ok {
		if resolved, err := resolveStructuredReferences(f, snap, sheet, coord); err == nil {
			if odsFormula, err2 := excelFormulaToOpenFormula(resolved); err2 == nil && odsFormula != "" {
				attrs.WriteString(` table:formula="` + escXML(odsFormula) + `"`)
			}
		}
	}
	if name := ctx.validationNameAt(sheet, r, c); name != "" {
		attrs.WriteString(` table:content-validation-name="` + name + `"`)
	}

	var inner strings.Builder
	if comment, ok := ctx.comments[coord]; ok {
		inner.WriteString(writeAnnotationXML(comment))
	}
	for _, el := range ctx.extras[coord] {
		inner.WriteString(el)
	}
	v := snap.CellAt(coord)
	switch v.Type {
	case cell.TypeNumber:
		attrs.WriteString(` office:value-type="float" office:value="` + escXML(strconv.FormatFloat(v.Num, 'g', -1, 64)) + `"`)
		disp := format.General(v.Num)
		if res, err := snap.Display(coord); err == nil && res.Text != "" {
			disp = res.Text
		}
		inner.WriteString(`<text:p>` + escXML(disp) + `</text:p>`)
	case cell.TypeBool:
		if v.Bool {
			attrs.WriteString(` office:value-type="boolean" office:boolean-value="true"`)
			inner.WriteString(`<text:p>TRUE</text:p>`)
		} else {
			attrs.WriteString(` office:value-type="boolean" office:boolean-value="false"`)
			inner.WriteString(`<text:p>FALSE</text:p>`)
		}
	case cell.TypeString:
		s := ""
		if snap.In != nil {
			s = snap.In.Get(v.Handle)
		}
		attrs.WriteString(` office:value-type="string"`)
		runs := snap.CellRichRuns(coord)
		formatted := false
		for _, run := range runs {
			if runHasFormatting(run) {
				formatted = true
				break
			}
		}
		if len(runs) > 0 && formatted && runsPlainText(runs) == s {
			inner.WriteString(writeRichTextCell(runs, sb))
		} else {
			inner.WriteString(writeODFStringContent(s))
		}
	case cell.TypeError:
		attrs.WriteString(` office:value-type="string" calcext:value-type="error"`)
		inner.WriteString(`<text:p>` + escXML(v.Err.Literal()) + `</text:p>`)
	}
	b.WriteString(`<table:table-cell`)
	b.WriteString(attrs.String())
	if inner.Len() == 0 {
		b.WriteString(`/>`)
	} else {
		b.WriteString(`>`)
		b.WriteString(inner.String())
		b.WriteString(`</table:table-cell>`)
	}
}

func writeODFStringContent(s string) string {
	if s == "" {
		return `<text:p/>`
	}
	lines := strings.Split(s, "\n")
	var b strings.Builder
	for _, line := range lines {
		b.WriteString(`<text:p>`)
		writeODFTextRun(&b, line)
		b.WriteString(`</text:p>`)
	}
	return b.String()
}

func writeODFTextRun(b *strings.Builder, text string) {
	runes := []rune(text)
	for i := 0; i < len(runes); {
		r := runes[i]
		switch r {
		case ' ':
			j := i
			for j < len(runes) && runes[j] == ' ' {
				j++
			}
			n := j - i
			if i == 0 || j == len(runes) || n > 1 {
				for n > 0 {
					take := n
					if take > 1024 {
						take = 1024
					}
					fmt.Fprintf(b, `<text:s text:c="%d"/>`, take)
					n -= take
				}
			} else {
				b.WriteByte(' ')
			}
			i = j
		case '\t':
			b.WriteString(`<text:tab/>`)
			i++
		case '\r':
			i++
		default:
			b.WriteString(escXML(string(r)))
			i++
		}
	}
}

func buildContentXML(autoStyles, body string, raw *engine.ODSRaw) []byte {
	var b strings.Builder
	b.WriteString(xmlDecl)
	b.WriteString(`<office:document-content`)
	b.WriteString(rootNamespaceAttrs(raw))
	b.WriteString(` office:version="1.3">`)
	b.WriteString(`<office:scripts/><office:font-face-decls/>`)
	b.WriteString(`<office:automatic-styles>` + autoStyles + `</office:automatic-styles>`)
	b.WriteString(`<office:body><office:spreadsheet>` + body + `</office:spreadsheet></office:body>`)
	b.WriteString(`</office:document-content>`)
	return []byte(b.String())
}

func buildStylesXML(sb *styleBuilder, raw *engine.ODSRaw) []byte {
	var b strings.Builder
	b.WriteString(xmlDecl)
	b.WriteString(`<office:document-styles`)
	b.WriteString(rootNamespaceAttrs(raw))
	b.WriteString(` office:version="1.3">`)
	b.WriteString(`<office:styles><style:default-style style:family="table-cell"/>`)
	if raw != nil {
		for _, def := range raw.DefaultStyles {
			b.WriteString(def)
		}
		for _, st := range raw.Styles {
			b.WriteString(st)
		}
	}
	if sb != nil {
		b.WriteString(sb.cfXML.String())
	}
	b.WriteString(`</office:styles>`)
	b.WriteString(`<office:automatic-styles/><office:master-styles/>`)
	b.WriteString(`</office:document-styles>`)
	return []byte(b.String())
}

func buildMetaXML() []byte {
	var b strings.Builder
	b.WriteString(xmlDecl)
	b.WriteString(`<office:document-meta`)
	b.WriteString(` xmlns:office="` + nsOffice + `"`)
	b.WriteString(` xmlns:meta="` + nsMeta + `"`)
	b.WriteString(` office:version="1.3">`)
	b.WriteString(`<office:meta><meta:generator>go-calc-engine</meta:generator></office:meta>`)
	b.WriteString(`</office:document-meta>`)
	return []byte(b.String())
}

func buildManifestXML(raw *engine.ODSRaw) []byte {
	var b strings.Builder
	b.WriteString(xmlDecl)
	b.WriteString(`<manifest:manifest xmlns:manifest="` + nsManifest + `" manifest:version="1.3">`)
	b.WriteString(`<manifest:file-entry manifest:full-path="/" manifest:version="1.3" manifest:media-type="` + odsMimeType + `"/>`)
	b.WriteString(`<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>`)
	b.WriteString(`<manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/>`)
	b.WriteString(`<manifest:file-entry manifest:full-path="meta.xml" manifest:media-type="text/xml"/>`)
	if raw != nil {
		for _, e := range preservedManifestEntries(*raw) {
			if e.FullPath == "" {
				continue
			}
			b.WriteString(`<manifest:file-entry manifest:full-path="` + escXML(e.FullPath) + `"`)
			if e.Version != "" {
				b.WriteString(` manifest:version="` + escXML(e.Version) + `"`)
			}
			b.WriteString(` manifest:media-type="` + escXML(e.MediaType) + `"/>`)
		}
	}
	b.WriteString(`</manifest:manifest>`)
	return []byte(b.String())
}

const xmlDecl = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

func writePackage(content, styles, meta, manifest []byte, raw *engine.ODSRaw) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	modTime := time.Now()
	writeEntry := func(name string, data []byte, method uint16) error {
		compressed := data
		if method == zip.Deflate {
			var cbuf bytes.Buffer
			fw, err := flate.NewWriter(&cbuf, flate.DefaultCompression)
			if err != nil {
				return err
			}
			if _, err := fw.Write(data); err != nil {
				return err
			}
			if err := fw.Close(); err != nil {
				return err
			}
			compressed = cbuf.Bytes()
		}
		hdr := &zip.FileHeader{
			Name:               name,
			Method:             method,
			Modified:           modTime,
			CRC32:              crc32.ChecksumIEEE(data),
			CompressedSize64:   uint64(len(compressed)),
			UncompressedSize64: uint64(len(data)),
		}
		w, err := zw.CreateRaw(hdr)
		if err != nil {
			return err
		}
		_, err = w.Write(compressed)
		return err
	}
	if err := writeEntry("mimetype", []byte(odsMimeType), zip.Store); err != nil {
		return nil, err
	}
	add := func(name string, data []byte) error {
		return writeEntry(name, data, zip.Deflate)
	}
	if err := add("META-INF/manifest.xml", manifest); err != nil {
		return nil, err
	}
	if err := add("content.xml", content); err != nil {
		return nil, err
	}
	if err := add("styles.xml", styles); err != nil {
		return nil, err
	}
	if err := add("meta.xml", meta); err != nil {
		return nil, err
	}
	if raw != nil && len(raw.Parts) > 0 {
		names := make([]string, 0, len(raw.Parts))
		for name := range raw.Parts {
			if !isCorePart(name) {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		for _, name := range names {
			if err := add(name, raw.Parts[name]); err != nil {
				return nil, err
			}
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
