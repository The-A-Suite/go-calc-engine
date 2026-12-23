package xlsx

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

type xmlDataValidations struct {
	Items []xmlDataValidation `xml:"dataValidation"`
}

type xmlDataValidation struct {
	Type             string `xml:"type,attr"`
	Operator         string `xml:"operator,attr"`
	AllowBlank       string `xml:"allowBlank,attr"`
	ShowDropDown     string `xml:"showDropDown,attr"`
	ShowInputMessage string `xml:"showInputMessage,attr"`
	ShowErrorMessage string `xml:"showErrorMessage,attr"`
	IMEMode          string `xml:"imeMode,attr"`
	PromptTitle      string `xml:"promptTitle,attr"`
	Prompt           string `xml:"prompt,attr"`
	ErrorTitle       string `xml:"errorTitle,attr"`
	Error            string `xml:"error,attr"`
	ErrorStyle       string `xml:"errorStyle,attr"`
	Sqref            string `xml:"sqref,attr"`
	Formula1         string `xml:"formula1"`
	Formula2         string `xml:"formula2"`
}

func parseSqref(sheet uint16, sqref string) []engine.CellRange {
	var out []engine.CellRange
	for _, part := range strings.Fields(sqref) {
		if rg, ok := parseSqrefPart(sheet, part); ok {
			out = append(out, rg)
		}
	}
	return out
}

func parseSqrefPart(sheet uint16, part string) (engine.CellRange, bool) {
	items := strings.SplitN(part, ":", 2)
	if len(items) == 1 {
		c, ok := cell.ParseA1(strings.TrimSpace(items[0]), sheet)
		if !ok {
			return engine.CellRange{}, false
		}
		return engine.CellRange{R1: c.Row(), C1: c.Col(), R2: c.Row(), C2: c.Col()}, true
	}
	first, second := strings.TrimSpace(items[0]), strings.TrimSpace(items[1])
	if c1, ok1 := parseSqrefCol(first); ok1 {
		if c2, ok2 := parseSqrefCol(second); ok2 {
			return engine.CellRange{R1: 0, C1: c1, R2: cell.MaxRows - 1, C2: c2}, true
		}
	}
	if r1, ok1 := parseSqrefRow(first); ok1 {
		if r2, ok2 := parseSqrefRow(second); ok2 {
			return engine.CellRange{R1: r1, C1: 0, R2: r2, C2: cell.MaxCols - 1}, true
		}
	}
	start, ok := cell.ParseA1(first, sheet)
	if !ok {
		return engine.CellRange{}, false
	}
	end, ok := cell.ParseA1(second, sheet)
	if !ok {
		return engine.CellRange{}, false
	}
	return engine.CellRange{
		R1: start.Row(), C1: start.Col(),
		R2: end.Row(), C2: end.Col(),
	}, true
}

func parseSqrefCol(s string) (uint32, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "$")
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) {
			return 0, false
		}
	}
	return cell.ColumnIndex(s)
}

func parseSqrefRow(s string) (uint32, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "$")
	if s == "" {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil || n == 0 || n > uint64(cell.MaxRows) {
		return 0, false
	}
	return uint32(n - 1), true
}

func validationFormulaIn(typ engine.DataValidationType, raw string) string {
	f := decodeOOXMLText(strings.TrimSpace(raw))
	if typ == engine.DataValidationCustom && f != "" && !strings.HasPrefix(f, "=") {
		f = "=" + f
	}
	return f
}

func validationFormulaOut(f string) string {
	f = strings.TrimPrefix(f, "=")
	if f == "" {
		return ""
	}
	return encodeOOXMLText(f)
}

func applySheetDataValidations(wb *engine.Workbook, sheet uint16, dvs xmlDataValidations) error {
	for _, xdv := range dvs.Items {
		ranges := parseSqref(sheet, xdv.Sqref)
		if len(ranges) == 0 {
			continue
		}
		typ := engine.DataValidationAny
		switch raw := strings.TrimSpace(xdv.Type); {
		case raw == "", strings.EqualFold(raw, "none"), strings.EqualFold(raw, "any"):
			typ = engine.DataValidationAny
		default:
			typ = engine.DataValidationType(raw)
		}
		formula1 := validationFormulaIn(typ, xdv.Formula1)
		formula2 := validationFormulaIn(typ, xdv.Formula2)
		errStyle := engine.ValidationErrorStyle("")
		switch strings.ToLower(strings.TrimSpace(xdv.ErrorStyle)) {
		case "stop":
			errStyle = engine.ValidationErrorStop
		case "warning":
			errStyle = engine.ValidationErrorWarning
		case "information", "info":
			errStyle = engine.ValidationErrorInfo
		}
		for _, rg := range ranges {
			if _, err := wb.SetDataValidation(engine.DataValidation{
				Sheet: sheet,
				R1:    rg.R1, C1: rg.C1, R2: rg.R2, C2: rg.C2,
				Type:             typ,
				Operator:         engine.DataValidationOperator(strings.TrimSpace(xdv.Operator)),
				Formula1:         formula1,
				Formula2:         formula2,
				AllowBlank:       parseXMLBool(xdv.AllowBlank),
				HideDropDown:     parseXMLBool(xdv.ShowDropDown),
				ShowInputMessage: parseXMLBool(xdv.ShowInputMessage),
				PromptTitle:      decodeOOXMLText(xdv.PromptTitle),
				PromptMessage:    decodeOOXMLText(xdv.Prompt),
				ShowErrorMessage: parseXMLBool(xdv.ShowErrorMessage),
				ErrorTitle:       decodeOOXMLText(xdv.ErrorTitle),
				ErrorMessage:     decodeOOXMLText(xdv.Error),
				ErrorStyle:       errStyle,
				IMEMode:          engine.DataValidationIMEMode(strings.TrimSpace(xdv.IMEMode)),
			}); err != nil {
				return fmt.Errorf("data validation sqref %q: %w", xdv.Sqref, err)
			}
		}
	}
	return nil
}

func dataValidationsXML(snap *engine.Snapshot, sheetID uint16) string {
	var rules []engine.DataValidation
	for _, dv := range snap.DataValidations {
		if dv.Sheet == sheetID {
			rules = append(rules, dv)
		}
	}
	if len(rules) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<dataValidations count="%d">`, len(rules))
	for _, dv := range rules {
		b.WriteString(`<dataValidation`)
		typ := dv.Type
		if typ == "" {
			typ = engine.DataValidationAny
		}
		xmlType := string(typ)
		if typ == engine.DataValidationAny {
			xmlType = "none"
		}
		fmt.Fprintf(&b, ` type="%s"`, esc(xmlType))
		op := dv.Operator
		if op == "" {
			op = engine.DataValidationBetween
		}
		needsOp := typ != engine.DataValidationList && typ != engine.DataValidationCustom && typ != engine.DataValidationAny
		if needsOp || op != engine.DataValidationBetween {
			fmt.Fprintf(&b, ` operator="%s"`, esc(string(op)))
		}
		if dv.AllowBlank {
			b.WriteString(` allowBlank="1"`)
		}
		if dv.HideDropDown {
			b.WriteString(` showDropDown="1"`)
		}
		if dv.ShowInputMessage {
			b.WriteString(` showInputMessage="1"`)
		}
		if dv.ShowErrorMessage {
			b.WriteString(` showErrorMessage="1"`)
		}
		if dv.IMEMode != "" {
			fmt.Fprintf(&b, ` imeMode="%s"`, esc(string(dv.IMEMode)))
		}
		if dv.PromptTitle != "" {
			fmt.Fprintf(&b, ` promptTitle="%s"`, esc(encodeOOXMLText(dv.PromptTitle)))
		}
		if dv.PromptMessage != "" {
			fmt.Fprintf(&b, ` prompt="%s"`, esc(encodeOOXMLText(dv.PromptMessage)))
		}
		if dv.ErrorTitle != "" {
			fmt.Fprintf(&b, ` errorTitle="%s"`, esc(encodeOOXMLText(dv.ErrorTitle)))
		}
		if dv.ErrorMessage != "" {
			fmt.Fprintf(&b, ` error="%s"`, esc(encodeOOXMLText(dv.ErrorMessage)))
		}
		if dv.ErrorStyle != "" && dv.ErrorStyle != engine.ValidationErrorStop {
			style := string(dv.ErrorStyle)
			if style == string(engine.ValidationErrorInfo) {
				style = "information"
			}
			fmt.Fprintf(&b, ` errorStyle="%s"`, esc(style))
		}
		fmt.Fprintf(&b, ` sqref="%s"`, rangeRef(dv.R1, dv.C1, dv.R2, dv.C2))
		f1 := validationFormulaOut(dv.Formula1)
		f2 := validationFormulaOut(dv.Formula2)
		if f1 == "" && f2 == "" {
			b.WriteString(`/>`)
			continue
		}
		b.WriteString(`>`)
		if f1 != "" {
			fmt.Fprintf(&b, `<formula1>%s</formula1>`, esc(f1))
		}
		if f2 != "" {
			fmt.Fprintf(&b, `<formula2>%s</formula2>`, esc(f2))
		}
		b.WriteString(`</dataValidation>`)
	}
	b.WriteString(`</dataValidations>`)
	return b.String()
}
