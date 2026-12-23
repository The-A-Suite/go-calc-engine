package xlsx

import (
	"encoding/xml"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

type xmlStyleDxfs struct {
	Dxfs struct {
		Dxf []xmlDxf `xml:"dxf"`
	} `xml:"dxfs"`
}

type xmlDxf struct {
	Font struct {
		B     *struct{}  `xml:"b"`
		I     *struct{}  `xml:"i"`
		U     *struct{}  `xml:"u"`
		Color ooxmlColor `xml:"color"`
	} `xml:"font"`
	Fill struct {
		PatternFill struct {
			PatternType string     `xml:"patternType,attr"`
			FGColor     ooxmlColor `xml:"fgColor"`
			BGColor     ooxmlColor `xml:"bgColor"`
		} `xml:"patternFill"`
	} `xml:"fill"`
}

type xmlConditionalFormatting struct {
	Sqref  string      `xml:"sqref,attr"`
	Rules  []xmlCFRule `xml:"cfRule"`
	ExtLst *struct{}   `xml:"extLst"`
}

type xmlCFVO struct {
	Type string `xml:"type,attr"`
	Val  string `xml:"val,attr"`
}

type xmlCFRule struct {
	Type         string   `xml:"type,attr"`
	Operator     string   `xml:"operator,attr"`
	DxfID        string   `xml:"dxfId,attr"`
	Priority     string   `xml:"priority,attr"`
	StopIfTrue   string   `xml:"stopIfTrue,attr"`
	Text         string   `xml:"text,attr"`
	TimePeriod   string   `xml:"timePeriod,attr"`
	Rank         string   `xml:"rank,attr"`
	Percent      string   `xml:"percent,attr"`
	Bottom       string   `xml:"bottom,attr"`
	AboveAverage string   `xml:"aboveAverage,attr"`
	EqualAverage string   `xml:"equalAverage,attr"`
	StdDev       string   `xml:"stdDev,attr"`
	Formulas     []string `xml:"formula"`
	ColorScale   *struct {
		Cfvo   []xmlCFVO    `xml:"cfvo"`
		Color  []ooxmlColor `xml:"color"`
		ExtLst *struct{}    `xml:"extLst"`
	} `xml:"colorScale"`
	DataBar *struct {
		ShowValue string       `xml:"showValue,attr"`
		Cfvo      []xmlCFVO    `xml:"cfvo"`
		Color     []ooxmlColor `xml:"color"`
		ExtLst    *struct{}    `xml:"extLst"`
	} `xml:"dataBar"`
	IconSet *struct {
		IconSet   string    `xml:"iconSet,attr"`
		ShowValue string    `xml:"showValue,attr"`
		Reverse   string    `xml:"reverse,attr"`
		Percent   string    `xml:"percent,attr"`
		Cfvo      []xmlCFVO `xml:"cfvo"`
		ExtLst    *struct{} `xml:"extLst"`
	} `xml:"iconSet"`
	ExtLst *struct{} `xml:"extLst"`
}

var xlsxIconSetCounts = map[string]int{
	"3Arrows": 3, "3ArrowsGray": 3, "3Flags": 3,
	"3TrafficLights1": 3, "3TrafficLights2": 3,
	"3Signs": 3, "3Symbols": 3, "3Symbols2": 3,
	"3Stars": 3, "3Triangles": 3,
	"4Arrows": 4, "4ArrowsGray": 4, "4RedToBlack": 4,
	"4Rating": 4, "4TrafficLights": 4,
	"5Arrows": 5, "5ArrowsGray": 5, "5Rating": 5,
	"5Quarters": 5, "5Boxes": 5,
}

func xlsxValidCFVOType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "min", "max", "num", "percent", "percentile", "formula":
		return true
	}
	return false
}

var xlsxTimePeriods = map[string]bool{
	"today": true, "yesterday": true, "tomorrow": true,
	"last7Days": true, "thisWeek": true, "lastWeek": true, "nextWeek": true,
	"thisMonth": true, "lastMonth": true, "nextMonth": true,
	"thisYear": true, "lastYear": true,
}

func argbToEngineColor(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.TrimPrefix(s, "#")
	s = strings.ToUpper(s)
	switch len(s) {
	case 6:
		return "#" + s
	case 8:
		if strings.HasPrefix(s, "FF") {
			return "#" + s[2:]
		}
		return "#" + s
	default:
		return ""
	}
}

func engineColorToARGB(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "FF000000"
	}
	s = strings.TrimPrefix(s, "#")
	s = strings.ToUpper(s)
	if len(s) == 6 {
		return "FF" + s
	}
	if len(s) == 8 {
		return s
	}
	return "FF000000"
}

// styleDxfs parses differential-formatting styles referenced by conditional
// formatting rules, resolving RGB, theme+tint, and indexed colors.
func styleDxfs(data []byte, resolver styleColorResolver) []engine.ConditionalFormatStyle {
	var doc xmlStyleDxfs
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil
	}
	out := make([]engine.ConditionalFormatStyle, len(doc.Dxfs.Dxf))
	for i, d := range doc.Dxfs.Dxf {
		var st engine.ConditionalFormatStyle
		if d.Font.B != nil {
			st.Bold = true
		}
		if d.Font.I != nil {
			st.Italic = true
		}
		if d.Font.U != nil {
			st.Underline = true
		}
		st.FontColor = resolver.resolve(d.Font.Color)
		fill := resolver.resolve(d.Fill.PatternFill.BGColor)
		if fill == "" {
			fill = resolver.resolve(d.Fill.PatternFill.FGColor)
		}
		st.FillColor = fill
		out[i] = st
	}
	return out
}

func ooxmlFormulaToEngine(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "=") {
		return s
	}
	return "=" + s
}

func engineFormulaToOOXML(s string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "="))
}

func parseCFOperator(op string) (engine.ConditionalOperator, bool) {
	switch strings.TrimSpace(op) {
	case "between":
		return engine.ConditionalBetween, true
	case "notBetween":
		return engine.ConditionalNotBetween, true
	case "equal", "equalTo":
		return engine.ConditionalEqual, true
	case "notEqual", "notEqualTo":
		return engine.ConditionalNotEqual, true
	case "greaterThan":
		return engine.ConditionalGreaterThan, true
	case "greaterThanOrEqual":
		return engine.ConditionalGreaterThanOrEqual, true
	case "lessThan":
		return engine.ConditionalLessThan, true
	case "lessThanOrEqual":
		return engine.ConditionalLessThanOrEqual, true
	default:
		return "", false
	}
}

func parseCFRule(xr xmlCFRule, dxfs []engine.ConditionalFormatStyle, sheet uint16, rect engine.CellRange, resolver styleColorResolver) (engine.ConditionalFormat, bool) {
	if xr.ExtLst != nil {
		return engine.ConditionalFormat{}, false
	}
	cf := engine.ConditionalFormat{
		Sheet: sheet,
		R1:    rect.R1, C1: rect.C1, R2: rect.R2, C2: rect.C2,
		StopIfTrue: parseXMLBool(xr.StopIfTrue),
	}
	if p, err := strconv.Atoi(strings.TrimSpace(xr.Priority)); err == nil {
		cf.Priority = p
	}
	styleFromDxf := func() bool {
		if strings.TrimSpace(xr.DxfID) == "" {
			return true
		}
		id, err := strconv.Atoi(strings.TrimSpace(xr.DxfID))
		if err != nil || id < 0 || id >= len(dxfs) {
			return false
		}
		cf.Style = dxfs[id]
		return true
	}
	switch strings.TrimSpace(xr.Type) {
	case "cellIs":
		cf.Type = engine.ConditionalCellValue
		op, ok := parseCFOperator(xr.Operator)
		if !ok || len(xr.Formulas) == 0 {
			return engine.ConditionalFormat{}, false
		}
		cf.Operator = op
		cf.Formula1 = ooxmlFormulaToEngine(decodeOOXMLText(xr.Formulas[0]))
		if (op == engine.ConditionalBetween || op == engine.ConditionalNotBetween) && len(xr.Formulas) < 2 {
			return engine.ConditionalFormat{}, false
		}
		if len(xr.Formulas) > 1 {
			cf.Formula2 = ooxmlFormulaToEngine(decodeOOXMLText(xr.Formulas[1]))
		}
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "expression":
		cf.Type = engine.ConditionalExpression
		if len(xr.Formulas) == 0 {
			return engine.ConditionalFormat{}, false
		}
		cf.Formula1 = ooxmlFormulaToEngine(decodeOOXMLText(xr.Formulas[0]))
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "containsText":
		cf.Type = engine.ConditionalTextContains
		cf.Text = decodeOOXMLText(xr.Text)
		if cf.Text == "" && len(xr.Formulas) > 0 {
			return engine.ConditionalFormat{}, false
		}
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "notContainsText":
		cf.Type = engine.ConditionalTextNotContains
		cf.Text = decodeOOXMLText(xr.Text)
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "beginsWith":
		cf.Type = engine.ConditionalBeginsWith
		cf.Text = decodeOOXMLText(xr.Text)
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "endsWith":
		cf.Type = engine.ConditionalEndsWith
		cf.Text = decodeOOXMLText(xr.Text)
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "colorScale":
		if xr.ColorScale == nil || xr.ColorScale.ExtLst != nil {
			return engine.ConditionalFormat{}, false
		}
		cv := xr.ColorScale.Cfvo
		cols := xr.ColorScale.Color
		if (len(cv) != 2 && len(cv) != 3) || len(cols) != len(cv) {
			return engine.ConditionalFormat{}, false
		}
		rule := &engine.ColorScaleRule{}
		colors := make([]string, len(cols))
		for i, c := range cols {
			colors[i] = resolver.resolve(c)
			if colors[i] == "" {
				return engine.ConditionalFormat{}, false
			}
		}
		if !xlsxValidCFVOType(cv[0].Type) || !xlsxValidCFVOType(cv[len(cv)-1].Type) {
			return engine.ConditionalFormat{}, false
		}
		rule.MinType = cv[0].Type
		rule.MinValue = cv[0].Val
		rule.MaxType = cv[len(cv)-1].Type
		rule.MaxValue = cv[len(cv)-1].Val
		rule.MinColor = colors[0]
		rule.MaxColor = colors[len(colors)-1]
		if len(cv) == 3 {
			if !xlsxValidCFVOType(cv[1].Type) {
				return engine.ConditionalFormat{}, false
			}
			rule.MidType = cv[1].Type
			rule.MidValue = cv[1].Val
			rule.MidColor = colors[1]
		}
		cf.Type = engine.ConditionalColorScale
		cf.ColorScale = rule
	case "dataBar":
		if xr.DataBar == nil || xr.DataBar.ExtLst != nil || len(xr.DataBar.Cfvo) != 2 || len(xr.DataBar.Color) == 0 {
			return engine.ConditionalFormat{}, false
		}
		col := resolver.resolve(xr.DataBar.Color[0])
		if col == "" {
			return engine.ConditionalFormat{}, false
		}
		if !xlsxValidCFVOType(xr.DataBar.Cfvo[0].Type) || !xlsxValidCFVOType(xr.DataBar.Cfvo[1].Type) {
			return engine.ConditionalFormat{}, false
		}
		showValue := true
		if strings.TrimSpace(xr.DataBar.ShowValue) != "" {
			showValue = parseXMLBool(xr.DataBar.ShowValue)
		}
		cf.Type = engine.ConditionalFormatDataBar
		cf.DataBar = &engine.DataBarRule{
			MinType: xr.DataBar.Cfvo[0].Type, MinValue: xr.DataBar.Cfvo[0].Val,
			MaxType: xr.DataBar.Cfvo[1].Type, MaxValue: xr.DataBar.Cfvo[1].Val,
			Color: col, ShowValue: showValue,
		}
	case "iconSet":
		if xr.IconSet == nil || xr.IconSet.ExtLst != nil {
			return engine.ConditionalFormat{}, false
		}
		iconSetName := strings.TrimSpace(xr.IconSet.IconSet)
		if iconSetName == "" {
			iconSetName = "3TrafficLights1"
		}
		count, ok := xlsxIconSetCounts[iconSetName]
		if !ok || len(xr.IconSet.Cfvo) != count {
			return engine.ConditionalFormat{}, false
		}
		thresholds := make([]engine.IconThreshold, count)
		for i, cv := range xr.IconSet.Cfvo {
			if !xlsxValidCFVOType(cv.Type) {
				return engine.ConditionalFormat{}, false
			}
			thresholds[i] = engine.IconThreshold{Type: strings.TrimSpace(cv.Type), Value: cv.Val}
		}
		showValue := true
		if strings.TrimSpace(xr.IconSet.ShowValue) != "" {
			showValue = parseXMLBool(xr.IconSet.ShowValue)
		}
		cf.Type = engine.ConditionalIconSet
		cf.IconSet = &engine.IconSetRule{
			IconSet:    iconSetName,
			ShowValue:  showValue,
			Reverse:    parseXMLBool(xr.IconSet.Reverse),
			Percent:    parseXMLBool(xr.IconSet.Percent),
			Thresholds: thresholds,
		}
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "timePeriod":
		tp := strings.TrimSpace(xr.TimePeriod)
		if !xlsxTimePeriods[tp] {
			return engine.ConditionalFormat{}, false
		}
		cf.Type = engine.ConditionalTimePeriod
		cf.TimePeriod = tp
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "top10":
		cf.Type = engine.ConditionalTop10
		cf.Rank = 10
		if v := strings.TrimSpace(xr.Rank); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 1000 {
				return engine.ConditionalFormat{}, false
			}
			cf.Rank = n
		}
		cf.Percent = parseXMLBool(xr.Percent)
		cf.Bottom = parseXMLBool(xr.Bottom)
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "aboveAverage":
		cf.Type = engine.ConditionalAboveAverage
		cf.BelowAverage = strings.TrimSpace(xr.AboveAverage) != "" && !parseXMLBool(xr.AboveAverage)
		cf.EqualAverage = parseXMLBool(xr.EqualAverage)
		if v := strings.TrimSpace(xr.StdDev); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < -3 || n > 3 {
				return engine.ConditionalFormat{}, false
			}
			cf.StdDev = n
		}
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "duplicateValues":
		cf.Type = engine.ConditionalDuplicateValues
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "uniqueValues":
		cf.Type = engine.ConditionalUniqueValues
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "containsBlanks":
		cf.Type = engine.ConditionalContainsBlanks
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "notContainsBlanks":
		cf.Type = engine.ConditionalNotContainsBlanks
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "containsErrors":
		cf.Type = engine.ConditionalContainsErrors
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	case "notContainsErrors":
		cf.Type = engine.ConditionalNotContainsErrors
		if !styleFromDxf() {
			return engine.ConditionalFormat{}, false
		}
	default:
		return engine.ConditionalFormat{}, false
	}
	return cf, true
}

// applySheetConditionalFormats consumes supported conditionalFormatting
// elements and registers engine rules. Supported elements are removed from the
// preserved extras; unsupported elements remain verbatim.
func applySheetConditionalFormats(wb *engine.Workbook, sheet uint16, raw string, dxfs []engine.ConditionalFormatStyle, resolver styleColorResolver) (bool, error) {
	var xcf xmlConditionalFormatting
	if err := xml.Unmarshal([]byte(raw), &xcf); err != nil || xcf.ExtLst != nil {
		return false, nil
	}
	ranges := parseSqref(sheet, xcf.Sqref)
	if len(ranges) == 0 || len(xcf.Rules) == 0 {
		return false, nil
	}
	var specs []engine.ConditionalFormat
	for _, xr := range xcf.Rules {
		for _, rg := range ranges {
			cf, ok := parseCFRule(xr, dxfs, sheet, rg, resolver)
			if !ok {
				return false, nil
			}
			specs = append(specs, cf)
		}
	}
	ids := make([]uint32, 0, len(specs))
	for _, cf := range specs {
		id, err := wb.SetConditionalFormat(cf)
		if err != nil {
			for _, added := range ids {
				wb.DeleteConditionalFormat(added)
			}
			return false, err
		}
		ids = append(ids, id)
	}
	return true, nil
}

func cfNeedsDxf(cf engine.ConditionalFormat) bool {
	switch cf.Type {
	case engine.ConditionalColorScale, engine.ConditionalFormatDataBar:
		return false
	}
	return cf.Style != (engine.ConditionalFormatStyle{})
}

func sortedConditionalFormats(snap *engine.Snapshot) []engine.ConditionalFormat {
	out := append([]engine.ConditionalFormat(nil), snap.ConditionalFormats...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Sheet != out[j].Sheet {
			return out[i].Sheet < out[j].Sheet
		}
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func dxfXML(style engine.ConditionalFormatStyle) string {
	var b strings.Builder
	b.WriteString(`<dxf>`)
	if style.Bold || style.Italic || style.Underline || style.FontColor != "" {
		b.WriteString(`<font>`)
		if style.Bold {
			b.WriteString(`<b/>`)
		}
		if style.Italic {
			b.WriteString(`<i/>`)
		}
		if style.Underline {
			b.WriteString(`<u/>`)
		}
		if style.FontColor != "" {
			fmt.Fprintf(&b, `<color rgb="%s"/>`, esc(engineColorToARGB(style.FontColor)))
		}
		b.WriteString(`</font>`)
	}
	if style.FillColor != "" {
		fmt.Fprintf(&b, `<fill><patternFill patternType="solid"><fgColor rgb="%s"/><bgColor rgb="%s"/></patternFill></fill>`,
			esc(engineColorToARGB(style.FillColor)), esc(engineColorToARGB(style.FillColor)))
	}
	b.WriteString(`</dxf>`)
	return b.String()
}

func cfvoXML(kind, val string) string {
	kind = strings.TrimSpace(kind)
	if kind == "" {
		kind = "min"
	}
	if kind == "min" || kind == "max" {
		return fmt.Sprintf(`<cfvo type="%s"/>`, esc(kind))
	}
	if val == "" {
		val = "0"
	}
	return fmt.Sprintf(`<cfvo type="%s" val="%s"/>`, esc(kind), esc(val))
}

func cfFormulaCellRef(cf engine.ConditionalFormat) string {
	return cell.ColumnName(cf.C1) + strconv.FormatUint(uint64(cf.R1)+1, 10)
}

func cfRuleXML(cf engine.ConditionalFormat, dxfID int, hasDxf bool) string {
	var b strings.Builder
	cfType := ""
	operator := ""
	switch cf.Type {
	case engine.ConditionalCellValue:
		cfType = "cellIs"
		operator = string(cf.Operator)
	case engine.ConditionalExpression:
		cfType = "expression"
	case engine.ConditionalTextContains:
		cfType = "containsText"
		operator = "containsText"
	case engine.ConditionalTextNotContains:
		cfType = "notContainsText"
		operator = "notContains"
	case engine.ConditionalBeginsWith:
		cfType = "beginsWith"
		operator = "beginsWith"
	case engine.ConditionalEndsWith:
		cfType = "endsWith"
		operator = "endsWith"
	case engine.ConditionalColorScale:
		cfType = "colorScale"
	case engine.ConditionalFormatDataBar:
		cfType = "dataBar"
	case engine.ConditionalTop10:
		cfType = "top10"
	case engine.ConditionalAboveAverage:
		cfType = "aboveAverage"
	case engine.ConditionalDuplicateValues:
		cfType = "duplicateValues"
	case engine.ConditionalUniqueValues:
		cfType = "uniqueValues"
	case engine.ConditionalContainsBlanks:
		cfType = "containsBlanks"
	case engine.ConditionalNotContainsBlanks:
		cfType = "notContainsBlanks"
	case engine.ConditionalContainsErrors:
		cfType = "containsErrors"
	case engine.ConditionalNotContainsErrors:
		cfType = "notContainsErrors"
	case engine.ConditionalIconSet:
		cfType = "iconSet"
	case engine.ConditionalTimePeriod:
		cfType = "timePeriod"
	default:
		return ""
	}
	fmt.Fprintf(&b, `<cfRule type="%s" priority="%d"`, esc(cfType), cf.Priority)
	if operator != "" {
		fmt.Fprintf(&b, ` operator="%s"`, esc(operator))
	}
	switch cf.Type {
	case engine.ConditionalTop10:
		rank := cf.Rank
		if rank <= 0 {
			rank = 10
		}
		fmt.Fprintf(&b, ` rank="%d"`, rank)
		if cf.Percent {
			b.WriteString(` percent="1"`)
		}
		if cf.Bottom {
			b.WriteString(` bottom="1"`)
		}
	case engine.ConditionalAboveAverage:
		if cf.BelowAverage {
			b.WriteString(` aboveAverage="0"`)
		}
		if cf.EqualAverage {
			b.WriteString(` equalAverage="1"`)
		}
		if cf.StdDev != 0 {
			fmt.Fprintf(&b, ` stdDev="%d"`, cf.StdDev)
		}
	case engine.ConditionalTimePeriod:
		if cf.TimePeriod != "" {
			fmt.Fprintf(&b, ` timePeriod="%s"`, esc(cf.TimePeriod))
		}
	}
	if cf.StopIfTrue {
		b.WriteString(` stopIfTrue="1"`)
	}
	if hasDxf {
		fmt.Fprintf(&b, ` dxfId="%d"`, dxfID)
	}
	if cf.Text != "" {
		fmt.Fprintf(&b, ` text="%s"`, esc(encodeOOXMLText(cf.Text)))
	}
	b.WriteString(`>`)
	switch cf.Type {
	case engine.ConditionalCellValue, engine.ConditionalExpression:
		if f := engineFormulaToOOXML(cf.Formula1); f != "" {
			fmt.Fprintf(&b, `<formula>%s</formula>`, esc(encodeOOXMLText(f)))
		}
		if f := engineFormulaToOOXML(cf.Formula2); f != "" {
			fmt.Fprintf(&b, `<formula>%s</formula>`, esc(encodeOOXMLText(f)))
		}
	case engine.ConditionalTextContains, engine.ConditionalTextNotContains,
		engine.ConditionalBeginsWith, engine.ConditionalEndsWith:
		cellRef := cfFormulaCellRef(cf)
		quoted := strings.ReplaceAll(cf.Text, `"`, `""`)
		fmt.Fprintf(&b, `<formula>NOT(ISERROR(SEARCH("%s",%s)))</formula>`, esc(quoted), cellRef)
	case engine.ConditionalColorScale:
		rule := cf.ColorScale
		if rule == nil {
			return ""
		}
		b.WriteString(`<colorScale>`)
		b.WriteString(cfvoXML(rule.MinType, rule.MinValue))
		if rule.MidColor != "" {
			b.WriteString(cfvoXML(rule.MidType, rule.MidValue))
		}
		b.WriteString(cfvoXML(rule.MaxType, rule.MaxValue))
		minColor := rule.MinColor
		if minColor == "" {
			minColor = "#F8696B"
		}
		maxColor := rule.MaxColor
		if maxColor == "" {
			maxColor = "#63BE7B"
		}
		if rule.MidColor != "" {
			fmt.Fprintf(&b, `<color rgb="%s"/>`, esc(engineColorToARGB(rule.MinColor)))
			fmt.Fprintf(&b, `<color rgb="%s"/>`, esc(engineColorToARGB(rule.MidColor)))
			fmt.Fprintf(&b, `<color rgb="%s"/>`, esc(engineColorToARGB(maxColor)))
		} else {
			fmt.Fprintf(&b, `<color rgb="%s"/>`, esc(engineColorToARGB(minColor)))
			fmt.Fprintf(&b, `<color rgb="%s"/>`, esc(engineColorToARGB(maxColor)))
		}
		b.WriteString(`</colorScale>`)
	case engine.ConditionalFormatDataBar:
		rule := cf.DataBar
		if rule == nil {
			return ""
		}
		if !rule.ShowValue {
			b.WriteString(`<dataBar showValue="0">`)
		} else {
			b.WriteString(`<dataBar>`)
		}
		b.WriteString(cfvoXML(rule.MinType, rule.MinValue))
		b.WriteString(cfvoXML(rule.MaxType, rule.MaxValue))
		color := rule.Color
		if color == "" {
			color = "#638EC6"
		}
		fmt.Fprintf(&b, `<color rgb="%s"/>`, esc(engineColorToARGB(color)))
		b.WriteString(`</dataBar>`)
	case engine.ConditionalIconSet:
		rule := cf.IconSet
		if rule == nil {
			return ""
		}
		name := strings.TrimSpace(rule.IconSet)
		if name == "" {
			name = "3TrafficLights1"
		}
		fmt.Fprintf(&b, `<iconSet iconSet="%s"`, esc(name))
		if !rule.ShowValue {
			b.WriteString(` showValue="0"`)
		}
		if rule.Reverse {
			b.WriteString(` reverse="1"`)
		}
		if rule.Percent {
			b.WriteString(` percent="1"`)
		}
		b.WriteString(`>`)
		for _, th := range rule.Thresholds {
			b.WriteString(cfvoXML(th.Type, th.Value))
		}
		b.WriteString(`</iconSet>`)
	}
	b.WriteString(`</cfRule>`)
	return b.String()
}

func conditionalFormattingXML(snap *engine.Snapshot, sheetID uint16, dxfIDs map[uint32]int) string {
	rules := make([]engine.ConditionalFormat, 0)
	for _, cf := range snap.ConditionalFormats {
		if cf.Sheet == sheetID {
			rules = append(rules, cf)
		}
	}
	if len(rules) == 0 {
		return ""
	}
	sort.SliceStable(rules, func(i, j int) bool {
		if rules[i].Priority != rules[j].Priority {
			return rules[i].Priority < rules[j].Priority
		}
		return rules[i].ID < rules[j].ID
	})
	var b strings.Builder
	for _, cf := range rules {
		dxfID, hasDxf := dxfIDs[cf.ID]
		ruleXML := cfRuleXML(cf, dxfID, hasDxf)
		if ruleXML == "" {
			continue
		}
		fmt.Fprintf(&b, `<conditionalFormatting sqref="%s">%s</conditionalFormatting>`,
			rangeRef(cf.R1, cf.C1, cf.R2, cf.C2), ruleXML)
	}
	return b.String()
}
