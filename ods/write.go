package ods

import (
	"archive/zip"
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"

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
	sb := newStyleBuilder()
	var body strings.Builder
	for _, sh := range snap.Sheets {
		writeSheet(&body, snap, sh, sb)
	}
	content := buildContentXML(sb.autoStylesXML(), body.String())
	styles := buildStylesXML()
	meta := buildMetaXML()
	manifest := buildManifestXML()
	return writePackage(content, styles, meta, manifest)
}

type styleBuilder struct {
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
}

func newStyleBuilder() *styleBuilder {
	return &styleBuilder{
		dataNames: make(map[string]string),
		cellNames: make(map[engine.CellStyleSpec]string),
		colNames:  make(map[float64]string),
		rowNames:  make(map[float64]string),
	}
}

func (sb *styleBuilder) autoStylesXML() string {
	var b strings.Builder
	b.WriteString(sb.dataXML.String())
	b.WriteString(sb.cellXML.String())
	b.WriteString(sb.colXML.String())
	b.WriteString(sb.rowXML.String())
	return b.String()
}

func (sb *styleBuilder) dataStyle(formatCode string) string {
	if formatCode == "" || strings.EqualFold(formatCode, "General") {
		return ""
	}
	if name, ok := sb.dataNames[formatCode]; ok {
		return name
	}
	name := fmt.Sprintf("N%d", sb.nextData+1)
	xml, ok := excelFormatToODSDataStyle(formatCode, name)
	if !ok {
		sb.dataNames[formatCode] = ""
		return ""
	}
	sb.nextData++
	sb.dataNames[formatCode] = name
	sb.dataXML.WriteString(xml)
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

func writeSheet(b *strings.Builder, snap *engine.Snapshot, sh engine.Sheet, sb *styleBuilder) {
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
	if meta.FreezeRows > 0 && meta.FreezeRows-1 > maxRow {
		maxRow = meta.FreezeRows - 1
	}
	_ = hasRow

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

	b.WriteString(`<table:table table:name="` + escXML(sh.Name) + `"`)
	if sh.Visibility != engine.SheetVisible {
		b.WriteString(` table:display="false"`)
	}
	b.WriteString(`>`)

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
		writeRow(b, snap, sheet, 0, nil, meta, sb)
	} else if meta.FreezeRows > 0 {
		b.WriteString(`<table:table-header-rows>`)
		writeRowsRange(b, snap, sheet, rows, sortedRows, meta, sb, 0, meta.FreezeRows-1)
		b.WriteString(`</table:table-header-rows>`)
		if maxRow >= meta.FreezeRows {
			writeRowsRange(b, snap, sheet, rows, sortedRows, meta, sb, meta.FreezeRows, maxRow)
		}
	} else {
		writeRowsRange(b, snap, sheet, rows, sortedRows, meta, sb, 0, maxRow)
	}
	b.WriteString(`</table:table>`)
}

type colSpecial struct {
	style  string
	hidden bool
}

func writeColumns(b *strings.Builder, start, end uint32, specials map[uint32]colSpecial) {
	if start > end {
		return
	}
	for c := start; c <= end; {
		if sp, ok := specials[c]; ok {
			b.WriteString(`<table:table-column`)
			if sp.style != "" {
				b.WriteString(` table:style-name="` + sp.style + `"`)
			}
			if sp.hidden {
				b.WriteString(` table:visibility="collapse"`)
			}
			b.WriteString(`/>`)
			c++
			continue
		}
		runEnd := c
		for runEnd+1 <= end {
			if _, ok := specials[runEnd+1]; ok {
				break
			}
			runEnd++
		}
		n := runEnd - c + 1
		b.WriteString(`<table:table-column`)
		if n > 1 {
			fmt.Fprintf(b, ` table:number-columns-repeated="%d"`, n)
		}
		b.WriteString(`/>`)
		c = runEnd + 1
	}
}

func writeRowsRange(b *strings.Builder, snap *engine.Snapshot, sheet uint16, rows map[uint32]map[uint32]*writeCell, sortedRows []uint32, meta engine.SheetMeta, sb *styleBuilder, start, end uint32) {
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
		writeRow(b, snap, sheet, r, rows[r], meta, sb)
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

func writeRow(b *strings.Builder, snap *engine.Snapshot, sheet uint16, r uint32, cells map[uint32]*writeCell, meta engine.SheetMeta, sb *styleBuilder) {
	b.WriteString(`<table:table-row`)
	if h, ok := meta.RowHeights[r]; ok {
		if name := sb.rowStyle(h); name != "" {
			b.WriteString(` table:style-name="` + name + `"`)
		}
	}
	if meta.HiddenRows[r] {
		b.WriteString(` table:visibility="collapse"`)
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
			writeCellXML(b, snap, sheet, r, c, cells[c])
			cursor = c + 1
		}
	}
	b.WriteString(`</table:table-row>`)
}

func writeCellXML(b *strings.Builder, snap *engine.Snapshot, sheet uint16, r, c uint32, wc *writeCell) {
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
		if odsFormula, err := excelFormulaToOpenFormula(f); err == nil && odsFormula != "" {
			attrs.WriteString(` table:formula="` + escXML(odsFormula) + `"`)
		}
	}

	v := snap.CellAt(coord)
	var inner string
	switch v.Type {
	case cell.TypeNumber:
		attrs.WriteString(` office:value-type="float" office:value="` + escXML(strconv.FormatFloat(v.Num, 'g', -1, 64)) + `"`)
		disp := format.General(v.Num)
		if res, err := snap.Display(coord); err == nil && res.Text != "" {
			disp = res.Text
		}
		inner = `<text:p>` + escXML(disp) + `</text:p>`
	case cell.TypeBool:
		if v.Bool {
			attrs.WriteString(` office:value-type="boolean" office:boolean-value="true"`)
			inner = `<text:p>TRUE</text:p>`
		} else {
			attrs.WriteString(` office:value-type="boolean" office:boolean-value="false"`)
			inner = `<text:p>FALSE</text:p>`
		}
	case cell.TypeString:
		s := ""
		if snap.In != nil {
			s = snap.In.Get(v.Handle)
		}
		attrs.WriteString(` office:value-type="string"`)
		inner = writeODFStringContent(s)
	case cell.TypeError:
		attrs.WriteString(` office:value-type="string" calcext:value-type="error"`)
		inner = `<text:p>` + escXML(v.Err.Literal()) + `</text:p>`
	}
	b.WriteString(`<table:table-cell`)
	b.WriteString(attrs.String())
	if inner == "" {
		b.WriteString(`/>`)
	} else {
		b.WriteString(`>`)
		b.WriteString(inner)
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

func buildContentXML(autoStyles, body string) []byte {
	var b strings.Builder
	b.WriteString(xmlDecl)
	b.WriteString(`<office:document-content`)
	b.WriteString(` xmlns:office="` + nsOffice + `"`)
	b.WriteString(` xmlns:style="` + nsStyle + `"`)
	b.WriteString(` xmlns:text="` + nsText + `"`)
	b.WriteString(` xmlns:table="` + nsTable + `"`)
	b.WriteString(` xmlns:fo="` + nsFo + `"`)
	b.WriteString(` xmlns:number="` + nsNumber + `"`)
	b.WriteString(` xmlns:calcext="` + nsCalcext + `"`)
	b.WriteString(` office:version="1.3">`)
	b.WriteString(`<office:scripts/><office:font-face-decls/>`)
	b.WriteString(`<office:automatic-styles>` + autoStyles + `</office:automatic-styles>`)
	b.WriteString(`<office:body><office:spreadsheet>` + body + `</office:spreadsheet></office:body>`)
	b.WriteString(`</office:document-content>`)
	return []byte(b.String())
}

func buildStylesXML() []byte {
	var b strings.Builder
	b.WriteString(xmlDecl)
	b.WriteString(`<office:document-styles`)
	b.WriteString(` xmlns:office="` + nsOffice + `"`)
	b.WriteString(` xmlns:style="` + nsStyle + `"`)
	b.WriteString(` xmlns:text="` + nsText + `"`)
	b.WriteString(` xmlns:fo="` + nsFo + `"`)
	b.WriteString(` xmlns:number="` + nsNumber + `"`)
	b.WriteString(` office:version="1.3">`)
	b.WriteString(`<office:styles><style:default-style style:family="table-cell"/></office:styles>`)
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

func buildManifestXML() []byte {
	var b strings.Builder
	b.WriteString(xmlDecl)
	b.WriteString(`<manifest:manifest xmlns:manifest="` + nsManifest + `" manifest:version="1.3">`)
	b.WriteString(`<manifest:file-entry manifest:full-path="/" manifest:version="1.3" manifest:media-type="` + odsMimeType + `"/>`)
	b.WriteString(`<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>`)
	b.WriteString(`<manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/>`)
	b.WriteString(`<manifest:file-entry manifest:full-path="meta.xml" manifest:media-type="text/xml"/>`)
	b.WriteString(`</manifest:manifest>`)
	return []byte(b.String())
}

const xmlDecl = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

func writePackage(content, styles, meta, manifest []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	mh := &zip.FileHeader{Name: "mimetype", Method: zip.Store}
	mw, err := zw.CreateHeader(mh)
	if err != nil {
		return nil, err
	}
	if _, err := mw.Write([]byte(odsMimeType)); err != nil {
		return nil, err
	}
	add := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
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
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
