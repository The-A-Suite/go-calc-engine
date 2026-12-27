package ods

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

// xmlNode is a small generic XML tree used to decode compact ODS number/date
// style elements in child order.
type xmlNode struct {
	Name     xml.Name
	Attrs    []xml.Attr
	Children []*xmlNode
	Text     string
}

func (n *xmlNode) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	n.Name = start.Name
	n.Attrs = append(n.Attrs[:0], start.Attr...)
	for {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			child := &xmlNode{}
			if err := d.DecodeElement(child, &t); err != nil {
				return err
			}
			n.Children = append(n.Children, child)
		case xml.CharData:
			n.Text += string(t)
		case xml.EndElement:
			return nil
		}
	}
}

func parseStylesXML(data []byte, reg *styleRegistry) error {
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("ods: parse styles.xml: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "style":
			rec, err := parseStyleElement(d, start)
			if err != nil {
				return fmt.Errorf("ods: parse styles.xml: %w", err)
			}
			reg.addStyle(rec)
		case "default-style":
			rec, err := parseStyleElement(d, start)
			if err != nil {
				return fmt.Errorf("ods: parse styles.xml: %w", err)
			}
			if rec.family == "table-cell" {
				reg.defaultCell = rec.layer
			}
		case "number-style", "percentage-style", "currency-style", "date-style", "time-style", "text-style", "boolean-style":
			var node xmlNode
			if err := d.DecodeElement(&node, &start); err != nil {
				return fmt.Errorf("ods: parse styles.xml: %w", err)
			}
			name := attrMap(node.Attrs)["name"]
			if name != "" {
				reg.addDataStyle(name, &node)
			}
		}
	}
}

type pendingFormula struct {
	coord       cell.Coord
	formula     string
	fallback    cell.CellValue
	hasFallback bool
}

type odsReadState struct {
	reg                 *styleRegistry
	raw                 *engine.ODSRaw
	rc                  *rawXMLCollector
	validationTemplates map[string]*odsValidationTemplate
	validationCells     map[string][]cell.Coord
	pendingNames        []pendingDefinedName
	pendingCF           []engine.ConditionalFormat
	pendingDBRanges     []pendingDatabaseRange
	protections         []odsSheetProtection
	wbProtection        *odsWorkbookProtection
}

func parseContentXML(data []byte, reg *styleRegistry, raw *engine.ODSRaw, rc *rawXMLCollector) (*engine.Workbook, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	wb := engine.NewBlank()
	wb.SetUndoEnabled(false)
	var pending []pendingFormula
	st := &odsReadState{
		reg:                 reg,
		raw:                 raw,
		rc:                  rc,
		validationTemplates: make(map[string]*odsValidationTemplate),
		validationCells:     make(map[string][]cell.Coord),
	}
	inSpreadsheet := false
	sheetCount := 0
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("ods: parse content.xml: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "style":
				rec, err := parseStyleElement(d, t)
				if err != nil {
					return nil, fmt.Errorf("ods: parse content.xml: %w", err)
				}
				reg.addStyle(rec)
			case "default-style":
				rec, err := parseStyleElement(d, t)
				if err != nil {
					return nil, fmt.Errorf("ods: parse content.xml: %w", err)
				}
				if rec.family == "table-cell" {
					reg.defaultCell = rec.layer
				}
			case "number-style", "percentage-style", "currency-style", "date-style", "time-style", "text-style", "boolean-style":
				var node xmlNode
				if err := d.DecodeElement(&node, &t); err != nil {
					return nil, fmt.Errorf("ods: parse content.xml: %w", err)
				}
				name := attrMap(node.Attrs)["name"]
				if name != "" {
					reg.addDataStyle(name, &node)
				}
			case "spreadsheet":
				inSpreadsheet = true
			case "table":
				if inSpreadsheet {
					tp, err := parseTable(d, t, wb, st)
					if err != nil {
						return nil, err
					}
					pending = append(pending, tp.pending...)
					sheetCount++
				}
			case "content-validations":
				if inSpreadsheet {
					var node xmlNode
					if err := d.DecodeElement(&node, &t); err != nil {
						return nil, fmt.Errorf("ods: parse content-validations: %w", err)
					}
					for name, tpl := range parseContentValidations(&node) {
						st.validationTemplates[name] = tpl
					}
				}
			case "named-expressions":
				if inSpreadsheet {
					var node xmlNode
					if err := d.DecodeElement(&node, &t); err != nil {
						return nil, fmt.Errorf("ods: parse named-expressions: %w", err)
					}
					st.pendingNames = append(st.pendingNames, parseNamedExpressionsNode(&node, -1)...)
				}
			case "database-ranges":
				if inSpreadsheet {
					var node xmlNode
					if err := d.DecodeElement(&node, &t); err != nil {
						return nil, fmt.Errorf("ods: parse database-ranges: %w", err)
					}
					st.pendingDBRanges = append(st.pendingDBRanges, parseDatabaseRangesNode(&node)...)
				}
			case "calculation-settings":
				if inSpreadsheet {
					if err := d.Skip(); err != nil {
						return nil, fmt.Errorf("ods: parse calculation-settings: %w", err)
					}
				}
			case "workbook-protection":
				if inSpreadsheet && t.Name.Space == nsGce {
					st.wbProtection = parseGceWorkbookProtection(attrMap(t.Attr))
				}
				if err := d.Skip(); err != nil {
					return nil, fmt.Errorf("ods: parse workbook protection: %w", err)
				}
			default:
				if inSpreadsheet && raw != nil && rc != nil && t.Name.Space == nsTable {
					rawXML, err := rc.capture(d, t)
					if err != nil {
						return nil, fmt.Errorf("ods: preserve spreadsheet element: %w", err)
					}
					raw.SpreadsheetElements = append(raw.SpreadsheetElements, rawXML)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "spreadsheet" {
				inSpreadsheet = false
			}
		}
	}
	if sheetCount == 0 {
		return nil, fmt.Errorf("ods: document has no sheets")
	}
	for _, def := range st.pendingNames {
		dn := engine.DefinedName{Name: def.name, Sheet: def.sheet, Formula: def.formula, Opaque: def.opaque}
		if err := wb.SetName(dn); err != nil {
			_ = wb.SetOpaqueName(engine.DefinedName{Name: def.name, Sheet: def.sheet, Formula: def.formula, Opaque: true})
		}
	}
	applyDatabaseRanges(wb, st.pendingDBRanges)
	for _, pf := range pending {
		if err := wb.SetFormula(pf.coord, pf.formula); err != nil {
			if pf.hasFallback {
				_ = wb.SetValue(pf.coord, pf.fallback)
			}
		}
	}
	for _, cf := range st.pendingCF {
		_, _ = wb.SetConditionalFormat(cf)
	}
	applyPendingValidations(wb, st)
	for _, prot := range st.protections {
		if prot.options != nil {
			_ = wb.SetSheetProtectionOptions(prot.sheet, prot.options)
		}
		if prot.key != nil && raw != nil {
			if raw.ProtectionKeys == nil {
				raw.ProtectionKeys = make(map[uint16]engine.ODSProtectionKey)
			}
			raw.ProtectionKeys[prot.sheet] = *prot.key
		}
	}
	if raw != nil && !raw.IsEmpty() {
		extras := wb.PackageExtras()
		extras.ODS = *raw
		wb.SetPackageExtras(extras)
	}
	for _, prot := range st.protections {
		if prot.protected {
			_ = wb.SetSheetProtected(prot.sheet, true)
		}
	}
	if wp := st.wbProtection; wp != nil {
		wb.SetWorkbookProtectionOptions(wp.structure, wp.windows, wp.revision)
		if !wp.hash.IsZero() {
			wb.SetWorkbookStructureHash(wp.hash)
		}
	}
	wb.SetUndoEnabled(true)
	return wb, nil
}

func applyPendingValidations(wb *engine.Workbook, st *odsReadState) {
	for name, coords := range st.validationCells {
		tpl := st.validationTemplates[name]
		if tpl == nil || len(coords) == 0 {
			continue
		}
		bySheet := make(map[uint16][]cell.Coord)
		for _, c := range coords {
			bySheet[c.Sheet()] = append(bySheet[c.Sheet()], c)
		}
		for sheet, list := range bySheet {
			for _, rect := range groupValidationRects(list) {
				dv := tpl.dv
				dv.Sheet = sheet
				dv.R1, dv.C1, dv.R2, dv.C2 = rect[0], rect[1], rect[2], rect[3]
				_, _ = wb.SetDataValidation(dv)
			}
		}
	}
}

// groupValidationRects merges per-cell validation references into rectangular
// ranges by combining contiguous horizontal runs across adjacent rows.
func groupValidationRects(coords []cell.Coord) [][4]uint32 {
	rows := make(map[uint32]map[uint32]bool)
	for _, c := range coords {
		if rows[c.Row()] == nil {
			rows[c.Row()] = make(map[uint32]bool)
		}
		rows[c.Row()][c.Col()] = true
	}
	type run struct{ r, c1, c2 uint32 }
	var runs []run
	rowNums := make([]uint32, 0, len(rows))
	for r := range rows {
		rowNums = append(rowNums, r)
	}
	sort.Slice(rowNums, func(i, j int) bool { return rowNums[i] < rowNums[j] })
	for _, r := range rowNums {
		cols := make([]uint32, 0, len(rows[r]))
		for c := range rows[r] {
			cols = append(cols, c)
		}
		sort.Slice(cols, func(i, j int) bool { return cols[i] < cols[j] })
		start := cols[0]
		prev := cols[0]
		for _, c := range cols[1:] {
			if c == prev+1 {
				prev = c
				continue
			}
			runs = append(runs, run{r: r, c1: start, c2: prev})
			start, prev = c, c
		}
		runs = append(runs, run{r: r, c1: start, c2: prev})
	}
	active := make(map[[2]uint32][2]uint32) // (c1,c2) -> (r1, r2)
	var out [][4]uint32
	for _, rn := range runs {
		key := [2]uint32{rn.c1, rn.c2}
		if span, ok := active[key]; ok && span[1]+1 == rn.r {
			active[key] = [2]uint32{span[0], rn.r}
			continue
		}
		if span, ok := active[key]; ok {
			out = append(out, [4]uint32{span[0], rn.c1, span[1], rn.c2})
		}
		active[key] = [2]uint32{rn.r, rn.r}
	}
	for key, span := range active {
		out = append(out, [4]uint32{span[0], key[0], span[1], key[1]})
	}
	return out
}

type tableParser struct {
	d                 *xml.Decoder
	wb                *engine.Workbook
	reg               *styleRegistry
	st                *odsReadState
	sheet             uint16
	name              string
	meta              engine.SheetMeta
	merges            []engine.MergeRange
	pending           []pendingFormula
	row               uint32
	headerRows        uint32
	headerCols        uint32
	nextCol           uint32
	protected         bool
	protectionOptions *engine.SheetProtectionOptions
	protectionKey     *engine.ODSProtectionKey
	colStyles         map[uint32]engine.CellStyleSpec
	rowStyles         map[uint32]engine.CellStyleSpec
}

func parseTable(d *xml.Decoder, start xml.StartElement, wb *engine.Workbook, st *odsReadState) (*tableParser, error) {
	attrs := attrMap(start.Attr)
	name := strings.TrimSpace(attrs["name"])
	if name == "" {
		name = fmt.Sprintf("Sheet%d", len(wb.Sheets())+1)
	}
	sheet, err := wb.AddSheet(name)
	if err != nil {
		return nil, fmt.Errorf("ods: add sheet %q: %w", name, err)
	}
	tp := &tableParser{d: d, wb: wb, reg: st.reg, st: st, sheet: sheet, name: name}
	tp.protected = strings.EqualFold(strings.TrimSpace(attrs["protected"]), "true") || strings.TrimSpace(attrs["protected"]) == "1"
	if key := strings.TrimSpace(attrs["protection-key"]); key != "" {
		tp.protectionKey = &engine.ODSProtectionKey{
			Key:       key,
			Digest:    strings.TrimSpace(attrs["protection-key-digest-algorithm"]),
			DigestAlt: strings.TrimSpace(attrs["protection-key-digest-algorithm-2"]),
		}
	}
	headerRowsDepth, headerColsDepth := 0, 0
	depth := 1
	for depth > 0 {
		tok, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("ods: parse sheet %q: %w", name, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "table-row":
				if err := tp.parseRow(t, headerRowsDepth > 0); err != nil {
					return nil, fmt.Errorf("ods: sheet %q: %w", name, err)
				}
				// parseRow consumed the row subtree.
			case "table-column":
				tp.applyColumnDecl(t, headerColsDepth > 0)
				depth++
			case "table-header-rows":
				headerRowsDepth++
				depth++
			case "table-header-columns":
				headerColsDepth++
				depth++
			case "table-protection":
				tp.protectionOptions = parseLoextTableProtection(attrMap(t.Attr))
				depth++
			case "named-expressions":
				var node xmlNode
				if err := d.DecodeElement(&node, &t); err != nil {
					return nil, fmt.Errorf("ods: sheet %q named expressions: %w", name, err)
				}
				st.pendingNames = append(st.pendingNames, parseNamedExpressionsNode(&node, int(sheet))...)
			case "conditional-formats":
				var node xmlNode
				if err := d.DecodeElement(&node, &t); err != nil {
					return nil, fmt.Errorf("ods: sheet %q conditional formats: %w", name, err)
				}
				st.pendingCF = append(st.pendingCF, parseConditionalFormatsNode(&node, st.reg, sheet)...)
			default:
				if depth == 1 && st.raw != nil && st.rc != nil {
					rawXML, err := st.rc.capture(d, t)
					if err != nil {
						return nil, fmt.Errorf("ods: sheet %q preserve element: %w", name, err)
					}
					if st.raw.SheetElements == nil {
						st.raw.SheetElements = make(map[uint16][]string)
					}
					st.raw.SheetElements[sheet] = append(st.raw.SheetElements[sheet], rawXML)
					continue
				}
				depth++
			}
		case xml.EndElement:
			depth--
			if depth <= 0 {
				break
			}
			switch t.Name.Local {
			case "table-header-rows":
				if headerRowsDepth > 0 {
					headerRowsDepth--
				}
			case "table-header-columns":
				if headerColsDepth > 0 {
					headerColsDepth--
				}
			}
		}
	}
	tp.meta.Merges = tp.merges
	tp.meta.FreezeRows = tp.headerRows
	tp.meta.FreezeCols = tp.headerCols
	if len(tp.colStyles) > 0 {
		if err := wb.SetColumnStyleSpecs(sheet, tp.colStyles); err != nil {
			return nil, fmt.Errorf("ods: sheet %q column styles: %w", name, err)
		}
	}
	if len(tp.rowStyles) > 0 {
		if err := wb.SetRowStyleSpecs(sheet, tp.rowStyles); err != nil {
			return nil, fmt.Errorf("ods: sheet %q row styles: %w", name, err)
		}
	}
	if err := wb.SetSheetMeta(sheet, tp.meta); err != nil {
		return nil, fmt.Errorf("ods: sheet %q metadata: %w", name, err)
	}
	if strings.EqualFold(strings.TrimSpace(attrs["display"]), "false") {
		_ = wb.SetSheetVisibility(sheet, engine.SheetHidden)
	}
	if tp.protected || tp.protectionOptions != nil || tp.protectionKey != nil {
		st.protections = append(st.protections, odsSheetProtection{
			sheet: sheet, protected: tp.protected, options: tp.protectionOptions, key: tp.protectionKey,
		})
	}
	return tp, nil
}

func (tp *tableParser) applyColumnDecl(start xml.StartElement, inHeaderCols bool) {
	attrs := attrMap(start.Attr)
	repeat := atoiDefault(attrs["number-columns-repeated"], 1)
	if repeat < 1 {
		repeat = 1
	}
	remaining := int(cell.MaxCols - tp.nextCol)
	if remaining <= 0 {
		return
	}
	if repeat > remaining {
		repeat = remaining
	}
	if inHeaderCols {
		tp.headerCols += uint32(repeat)
	}
	widthCM, hasWidth := 0.0, false
	if styleName := attrs["style-name"]; styleName != "" {
		if cm, ok := tp.reg.columnWidthCM(styleName); ok {
			widthCM, hasWidth = cm, true
		}
	}
	visibility := strings.ToLower(strings.TrimSpace(attrs["visibility"]))
	hidden := visibility == "collapse" || visibility == "filter"
	var defaultSpec engine.CellStyleSpec
	hasDefault := false
	if styleName := attrs["default-cell-style-name"]; styleName != "" {
		defaultSpec, hasDefault = tp.reg.resolveCellStyle(styleName)
	}
	if hasWidth || hidden || hasDefault {
		for k := 0; k < repeat; k++ {
			col := tp.nextCol + uint32(k)
			if hasWidth {
				if tp.meta.ColWidths == nil {
					tp.meta.ColWidths = make(map[uint32]float64)
				}
				tp.meta.ColWidths[col] = columnCharsFromCM(widthCM)
			}
			if hidden {
				if tp.meta.HiddenCols == nil {
					tp.meta.HiddenCols = make(map[uint32]bool)
				}
				tp.meta.HiddenCols[col] = true
			}
			if hasDefault {
				if tp.colStyles == nil {
					tp.colStyles = make(map[uint32]engine.CellStyleSpec)
				}
				tp.colStyles[col] = defaultSpec
			}
		}
	}
	tp.nextCol += uint32(repeat)
}

type parsedRowCell struct {
	col            uint32
	repeat         int
	styleName      string
	formulaRaw     string
	spanCols       uint32
	spanRows       uint32
	valueType      string
	calcextType    string
	valueStr       string
	stringValue    string
	hasString      bool
	booleanVal     string
	dateValue      string
	timeValue      string
	validationName string
	text           string
	comment        *engine.Comment
	runs           []engine.RichTextRun
	hasRuns        bool
	extras         []string
}

func (pc *parsedRowCell) isEmpty() bool {
	return pc.styleName == "" && pc.formulaRaw == "" && pc.spanCols <= 1 && pc.spanRows <= 1 &&
		pc.valueType == "" && !pc.hasString && pc.valueStr == "" && pc.booleanVal == "" &&
		pc.dateValue == "" && pc.timeValue == "" && pc.text == "" &&
		pc.validationName == "" && pc.comment == nil && len(pc.extras) == 0
}

func (tp *tableParser) parseRow(start xml.StartElement, inHeaderRows bool) error {
	attrs := attrMap(start.Attr)
	repeat := atoiDefault(attrs["number-rows-repeated"], 1)
	if repeat < 1 {
		repeat = 1
	}
	heightPT, hasHeight := 0.0, false
	if styleName := attrs["style-name"]; styleName != "" {
		if cm, ok := tp.reg.rowHeightCM(styleName); ok {
			heightPT, hasHeight = rowHeightPTFromCM(cm), true
		}
	}
	visibility := strings.ToLower(strings.TrimSpace(attrs["visibility"]))
	hidden := visibility == "collapse" || visibility == "filter"
	var defaultSpec engine.CellStyleSpec
	hasDefault := false
	if styleName := attrs["default-cell-style-name"]; styleName != "" {
		defaultSpec, hasDefault = tp.reg.resolveCellStyle(styleName)
	}

	var cells []parsedRowCell
	col := uint32(0)
	depth := 1
	for depth > 0 {
		tok, err := tp.d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "table-cell":
				pc, err := tp.parseCell(t)
				if err != nil {
					return err
				}
				rc := pc.repeat
				if rc < 1 {
					rc = 1
				}
				pc.col = col
				if col < cell.MaxCols && !pc.isEmpty() {
					cells = append(cells, pc)
				}
				if uint64(col)+uint64(rc) >= cell.MaxCols {
					col = cell.MaxCols
				} else {
					col += uint32(rc)
				}
			case "covered-table-cell":
				ca := attrMap(t.Attr)
				rc := atoiDefault(ca["number-columns-repeated"], 1)
				if rc < 1 {
					rc = 1
				}
				if uint64(col)+uint64(rc) >= cell.MaxCols {
					col = cell.MaxCols
				} else {
					col += uint32(rc)
				}
				if err := tp.d.Skip(); err != nil {
					return err
				}
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}

	remaining := int(cell.MaxRows - tp.row)
	if remaining <= 0 {
		return nil
	}
	if repeat > remaining {
		repeat = remaining
	}
	if inHeaderRows {
		tp.headerRows += uint32(repeat)
	}
	if repeat == 0 {
		return nil
	}
	if len(cells) == 0 && !hasHeight && !hidden && !hasDefault {
		tp.row += uint32(repeat)
		return nil
	}
	for k := 0; k < repeat; k++ {
		r := tp.row + uint32(k)
		if hasHeight {
			if tp.meta.RowHeights == nil {
				tp.meta.RowHeights = make(map[uint32]float64)
			}
			tp.meta.RowHeights[r] = heightPT
		}
		if hidden {
			if tp.meta.HiddenRows == nil {
				tp.meta.HiddenRows = make(map[uint32]bool)
			}
			tp.meta.HiddenRows[r] = true
		}
		if hasDefault {
			if tp.rowStyles == nil {
				tp.rowStyles = make(map[uint32]engine.CellStyleSpec)
			}
			tp.rowStyles[r] = defaultSpec
		}
		for i := range cells {
			if err := tp.applyCell(r, &cells[i], k == 0); err != nil {
				return err
			}
		}
	}
	tp.row += uint32(repeat)
	return nil
}

func (tp *tableParser) parseCell(start xml.StartElement) (parsedRowCell, error) {
	var pc parsedRowCell
	for _, a := range start.Attr {
		switch a.Name.Local {
		case "style-name":
			pc.styleName = a.Value
		case "formula":
			pc.formulaRaw = a.Value
		case "number-columns-repeated":
			pc.repeat = atoiDefault(a.Value, 1)
		case "number-columns-spanned":
			pc.spanCols = uint32(atoiDefault(a.Value, 1))
		case "number-rows-spanned":
			pc.spanRows = uint32(atoiDefault(a.Value, 1))
		case "value-type":
			if a.Name.Space == nsCalcext {
				pc.calcextType = a.Value
			} else {
				pc.valueType = a.Value
			}
		case "value":
			pc.valueStr = a.Value
		case "string-value":
			pc.stringValue = a.Value
			pc.hasString = true
		case "boolean-value":
			pc.booleanVal = a.Value
		case "date-value":
			pc.dateValue = a.Value
		case "time-value":
			pc.timeValue = a.Value
		case "content-validation-name":
			pc.validationName = a.Value
		}
	}
	content, err := readCellChildren(tp.d, tp.reg, tp.st.rc)
	if err != nil {
		return parsedRowCell{}, err
	}
	pc.text = content.text
	pc.comment = content.comment
	pc.runs = content.runs
	pc.hasRuns = content.hasRuns
	pc.extras = content.extras
	return pc, nil
}

func (tp *tableParser) applyCell(row uint32, pc *parsedRowCell, firstRowRepeat bool) error {
	col := pc.col
	repeats := pc.repeat
	if repeats < 1 {
		repeats = 1
	}
	remaining := int(cell.MaxCols - col)
	if remaining <= 0 {
		return nil
	}
	if repeats > remaining {
		repeats = remaining
	}
	for k := 0; k < repeats; k++ {
		c := col + uint32(k)
		coord := cell.MakeCoord(tp.sheet, row, c)
		first := firstRowRepeat && k == 0
		if pc.styleName != "" {
			if spec, ok := tp.reg.resolveCellStyle(pc.styleName); ok {
				if _, err := tp.wb.SetCellStyleSpec(coord, spec); err != nil {
					return err
				}
			}
		}
		if pc.spanCols > 1 || pc.spanRows > 1 {
			sc := pc.spanCols
			if sc < 1 {
				sc = 1
			}
			sr := pc.spanRows
			if sr < 1 {
				sr = 1
			}
			r2 := uint64(row) + uint64(sr) - 1
			c2 := uint64(c) + uint64(sc) - 1
			if r2 < cell.MaxRows && c2 < cell.MaxCols {
				tp.merges = append(tp.merges, engine.MergeRange{
					R1: row, C1: c, R2: uint32(r2), C2: uint32(c2),
				})
			}
		}
		if pc.comment != nil && first {
			comment := *pc.comment
			comment.Sheet = tp.sheet
			comment.Row = row
			comment.Col = c
			if err := tp.wb.SetComment(comment); err != nil {
				return err
			}
		}
		if len(pc.extras) > 0 && first && tp.st.raw != nil {
			if tp.st.raw.CellElements == nil {
				tp.st.raw.CellElements = make(map[cell.Coord][]string)
			}
			tp.st.raw.CellElements[coord] = append(tp.st.raw.CellElements[coord], pc.extras...)
		}
		if pc.validationName != "" {
			tp.st.validationCells[pc.validationName] = append(tp.st.validationCells[pc.validationName], coord)
		}
		if pc.formulaRaw != "" {
			if excel, err := openFormulaToExcel(pc.formulaRaw); err == nil && strings.TrimSpace(excel) != "" {
				fb := pc.cellValue(tp.wb)
				tp.pending = append(tp.pending, pendingFormula{
					coord: coord, formula: excel, fallback: fb, hasFallback: fb.Type != cell.TypeEmpty,
				})
				continue
			}
		}
		v := pc.cellValue(tp.wb)
		if pc.hasRuns && v.Type == cell.TypeString {
			s := tp.wb.String(v.Handle)
			if runsPlainText(pc.runs) == s {
				if err := tp.wb.SetCellRichRuns(coord, pc.runs); err != nil {
					return err
				}
				continue
			}
		}
		if v.Type != cell.TypeEmpty {
			if err := tp.wb.SetValue(coord, v); err != nil {
				return err
			}
		}
	}
	return nil
}

func (pc *parsedRowCell) cellValue(wb *engine.Workbook) cell.CellValue {
	switch pc.valueType {
	case "float", "percentage", "currency":
		if f, ok := parseODSNumber(pc.valueStr); ok {
			return cell.NewNumber(f)
		}
		if f, ok := parseODSNumber(pc.text); ok {
			return cell.NewNumber(f)
		}
		return cell.CellValue{}
	case "boolean":
		s := strings.TrimSpace(pc.booleanVal)
		return cell.NewBool(strings.EqualFold(s, "true") || s == "1")
	case "string":
		if strings.EqualFold(pc.calcextType, "error") {
			txt := strings.TrimSpace(pc.text)
			if pc.hasString && strings.TrimSpace(pc.stringValue) != "" {
				txt = strings.TrimSpace(pc.stringValue)
			}
			if code, ok := cell.ErrFromLiteral(strings.ToUpper(txt)); ok {
				return cell.NewError(code)
			}
		}
		s := pc.text
		if pc.hasString {
			s = pc.stringValue
		}
		return cell.NewString(wb.Intern(s))
	case "date":
		if v, ok := parseODSDate(pc.dateValue, wb.Date1904()); ok {
			return v
		}
	case "time":
		if v, ok := parseODSTime(pc.timeValue); ok {
			return v
		}
	case "void":
		return cell.NewEmpty()
	}
	if pc.hasString {
		return cell.NewString(wb.Intern(pc.stringValue))
	}
	if pc.text != "" {
		return cell.NewString(wb.Intern(pc.text))
	}
	return cell.NewEmpty()
}

func parseODSNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func parseODSDate(s string, date1904 bool) (cell.CellValue, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return cell.CellValue{}, false
	}
	sys := cell.Date1900
	if date1904 {
		sys = cell.Date1904
	}
	datePart := s
	timePart := ""
	if i := strings.IndexAny(s, "Tt"); i >= 0 {
		datePart = s[:i]
		timePart = s[i+1:]
	}
	if i := strings.IndexAny(timePart, "Zz"); i >= 0 {
		timePart = timePart[:i]
	}
	if i := strings.IndexAny(timePart, "+-"); i > 0 {
		timePart = timePart[:i]
	}
	parts := strings.Split(datePart, "-")
	if len(parts) != 3 {
		return cell.CellValue{}, false
	}
	y, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	d, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return cell.CellValue{}, false
	}
	serial, ec := cell.DateToSerialSys(sys, y, m, d)
	if ec != cell.ErrNone {
		return cell.CellValue{}, false
	}
	frac := 0.0
	if timePart != "" {
		f, ok := parseClockFraction(timePart)
		if !ok {
			return cell.CellValue{}, false
		}
		frac = f
	}
	return cell.NewNumber(float64(serial) + frac), true
}

func parseClockFraction(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	fracSec := 0.0
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		f, err := strconv.ParseFloat("0"+s[dot:], 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		fracSec = f
		s = s[:dot]
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	nums := make([]float64, len(parts))
	for i, p := range parts {
		v, err := strconv.ParseFloat(p, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		nums[i] = v
	}
	var h, m, sec float64
	if len(nums) == 3 {
		h, m, sec = nums[0], nums[1], nums[2]
	} else {
		h, m = nums[0], nums[1]
	}
	total := h*3600 + m*60 + sec + fracSec
	return total / 86400, true
}

func parseODSTime(s string) (cell.CellValue, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return cell.CellValue{}, false
	}
	neg := false
	if s[0] == '-' {
		neg = true
		s = s[1:]
	}
	if len(s) >= 2 && (s[0] == 'P' || s[0] == 'p') {
		rest := s[1:]
		days := 0.0
		seconds := 0.0
		inTime := false
		for i := 0; i < len(rest); {
			if rest[i] == 'T' || rest[i] == 't' {
				inTime = true
				i++
				continue
			}
			start := i
			for i < len(rest) && ((rest[i] >= '0' && rest[i] <= '9') || rest[i] == '.') {
				i++
			}
			if i == start || i >= len(rest) {
				return cell.CellValue{}, false
			}
			v, err := strconv.ParseFloat(rest[start:i], 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return cell.CellValue{}, false
			}
			unit := asciiLowerByte(rest[i])
			i++
			switch unit {
			case 'w':
				if inTime {
					return cell.CellValue{}, false
				}
				days += v * 7
			case 'd':
				if inTime {
					return cell.CellValue{}, false
				}
				days += v
			case 'h':
				if !inTime {
					return cell.CellValue{}, false
				}
				seconds += v * 3600
			case 'm':
				if !inTime {
					return cell.CellValue{}, false
				}
				seconds += v * 60
			case 's':
				if !inTime {
					return cell.CellValue{}, false
				}
				seconds += v
			default:
				return cell.CellValue{}, false
			}
		}
		frac := (days*86400 + seconds) / 86400
		if neg {
			frac = -frac
		}
		return cell.NewNumber(frac), true
	}
	if f, ok := parseClockFraction(s); ok {
		if neg {
			f = -f
		}
		return cell.NewNumber(f), true
	}
	return cell.CellValue{}, false
}
