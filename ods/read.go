package ods

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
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
				if f := dataStyleNodeToExcel(&node); f != "" {
					reg.numberFormats[name] = f
				}
			}
		}
	}
}

func (reg *styleRegistry) addStyle(rec *odsStyleRecord) {
	if rec == nil || rec.name == "" {
		return
	}
	switch rec.family {
	case "table-cell":
		reg.cellStyles[rec.name] = rec
	case "table-column":
		reg.colStyles[rec.name] = rec
	case "table-row":
		reg.rowStyles[rec.name] = rec
	}
}

type pendingFormula struct {
	coord       cell.Coord
	formula     string
	fallback    cell.CellValue
	hasFallback bool
}

func parseContentXML(data []byte, reg *styleRegistry) (*engine.Workbook, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	wb := engine.NewBlank()
	wb.SetUndoEnabled(false)
	var pending []pendingFormula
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
					if f := dataStyleNodeToExcel(&node); f != "" {
						reg.numberFormats[name] = f
					}
				}
			case "spreadsheet":
				inSpreadsheet = true
			case "table":
				if inSpreadsheet {
					tp, err := parseTable(d, t, wb, reg)
					if err != nil {
						return nil, err
					}
					pending = append(pending, tp.pending...)
					sheetCount++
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
	for _, pf := range pending {
		if err := wb.SetFormula(pf.coord, pf.formula); err != nil {
			if pf.hasFallback {
				_ = wb.SetValue(pf.coord, pf.fallback)
			}
		}
	}
	wb.SetUndoEnabled(true)
	return wb, nil
}

type tableParser struct {
	d          *xml.Decoder
	wb         *engine.Workbook
	reg        *styleRegistry
	sheet      uint16
	meta       engine.SheetMeta
	merges     []engine.MergeRange
	pending    []pendingFormula
	row        uint32
	headerRows uint32
	headerCols uint32
	nextCol    uint32
}

func parseTable(d *xml.Decoder, start xml.StartElement, wb *engine.Workbook, reg *styleRegistry) (*tableParser, error) {
	attrs := attrMap(start.Attr)
	name := strings.TrimSpace(attrs["name"])
	if name == "" {
		name = fmt.Sprintf("Sheet%d", len(wb.Sheets())+1)
	}
	sheet, err := wb.AddSheet(name)
	if err != nil {
		return nil, fmt.Errorf("ods: add sheet %q: %w", name, err)
	}
	tp := &tableParser{d: d, wb: wb, reg: reg, sheet: sheet}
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
			default:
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
	if err := wb.SetSheetMeta(sheet, tp.meta); err != nil {
		return nil, fmt.Errorf("ods: sheet %q metadata: %w", name, err)
	}
	if strings.EqualFold(strings.TrimSpace(attrs["display"]), "false") {
		_ = wb.SetSheetVisibility(sheet, engine.SheetHidden)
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
	if hasWidth || hidden {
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
		}
	}
	tp.nextCol += uint32(repeat)
}

type parsedRowCell struct {
	col         uint32
	repeat      int
	styleName   string
	formulaRaw  string
	spanCols    uint32
	spanRows    uint32
	valueType   string
	calcextType string
	valueStr    string
	stringValue string
	hasString   bool
	booleanVal  string
	dateValue   string
	timeValue   string
	text        string
}

func (pc *parsedRowCell) isEmpty() bool {
	return pc.styleName == "" && pc.formulaRaw == "" && pc.spanCols <= 1 && pc.spanRows <= 1 &&
		pc.valueType == "" && !pc.hasString && pc.valueStr == "" && pc.booleanVal == "" &&
		pc.dateValue == "" && pc.timeValue == "" && pc.text == ""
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
	if len(cells) == 0 && !hasHeight && !hidden {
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
		for i := range cells {
			if err := tp.applyCell(r, &cells[i]); err != nil {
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
		}
	}
	text, err := readCellText(tp.d)
	if err != nil {
		return parsedRowCell{}, err
	}
	pc.text = text
	return pc, nil
}

// readCellText consumes the current cell element's children and returns its
// text content, joining multiple text:p paragraphs with newlines and expanding
// text:s, text:tab, and text:line-break elements.
func readCellText(d *xml.Decoder) (string, error) {
	var paras []string
	var cur strings.Builder
	inP := false
	depth := 1
	ignoreAt := 0
	for depth > 0 {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if ignoreAt == 0 && (t.Name.Local == "annotation" || t.Name.Local == "comment") {
				ignoreAt = depth
				continue
			}
			if ignoreAt != 0 {
				continue
			}
			switch t.Name.Local {
			case "p":
				inP = true
				cur.Reset()
			case "s":
				n := atoiDefault(attrMap(t.Attr)["c"], 1)
				if n < 1 {
					n = 1
				}
				if inP {
					cur.WriteString(strings.Repeat(" ", n))
				}
			case "tab":
				if inP {
					cur.WriteByte('\t')
				}
			case "line-break":
				if inP {
					cur.WriteByte('\n')
				}
			}
		case xml.EndElement:
			if ignoreAt != 0 {
				if depth == ignoreAt {
					ignoreAt = 0
				}
				depth--
				continue
			}
			if t.Name.Local == "p" {
				paras = append(paras, cur.String())
				cur.Reset()
				inP = false
			}
			depth--
		case xml.CharData:
			if ignoreAt == 0 && inP {
				cur.Write(t)
			}
		}
	}
	if inP {
		paras = append(paras, cur.String())
	}
	if len(paras) == 0 {
		return "", nil
	}
	return strings.Join(paras, "\n"), nil
}

func (tp *tableParser) applyCell(row uint32, pc *parsedRowCell) error {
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
