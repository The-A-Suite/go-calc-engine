package xlsx

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

// xmlExtLst captures an extension list; Excel writes an empty <extLst/>
// routinely, which is harmless, while a populated one carries features the
// model does not understand.
type xmlExtLst struct {
	Inner string `xml:",innerxml"`
}

func (x *xmlExtLst) hasContent() bool {
	return x != nil && strings.TrimSpace(x.Inner) != ""
}

type xmlAutoFilter struct {
	Ref           string            `xml:"ref,attr"`
	FilterColumn  []xmlFilterColumn `xml:"filterColumn"`
	SortState     *xmlSortState     `xml:"sortState"`
	Top10         *struct{}         `xml:"top10"`
	DynamicFilter *struct{}         `xml:"dynamicFilter"`
	ColorFilter   *struct{}         `xml:"colorFilter"`
	IconFilter    *struct{}         `xml:"iconFilter"`
	ExtLst        *xmlExtLst        `xml:"extLst"`
}

type xmlFilterColumn struct {
	ColID         string            `xml:"colId,attr"`
	HiddenButton  string            `xml:"hiddenButton,attr"`
	ShowButton    string            `xml:"showButton,attr"`
	Filters       *xmlFilters       `xml:"filters"`
	CustomFilters *xmlCustomFilters `xml:"customFilters"`
	Top10         *xmlTop10         `xml:"top10"`
	DynamicFilter *xmlDynamicFilter `xml:"dynamicFilter"`
	ColorFilter   *xmlColorFilter   `xml:"colorFilter"`
	IconFilter    *xmlIconFilter    `xml:"iconFilter"`
	ExtLst        *xmlExtLst        `xml:"extLst"`
}

type xmlTop10 struct {
	Val       string `xml:"val,attr"`
	Top       string `xml:"top,attr"`
	Percent   string `xml:"percent,attr"`
	FilterVal string `xml:"filterVal,attr"`
}

type xmlDynamicFilter struct {
	Type   string `xml:"type,attr"`
	Val    string `xml:"val,attr"`
	MaxVal string `xml:"maxVal,attr"`
}

type xmlColorFilter struct {
	DxfID     string `xml:"dxfId,attr"`
	CellColor string `xml:"cellColor,attr"`
}

type xmlIconFilter struct {
	IconSet string `xml:"iconSet,attr"`
	IconID  string `xml:"iconId,attr"`
}

type xmlFilters struct {
	Blank         string             `xml:"blank,attr"`
	Filter        []xmlFilterElement `xml:"filter"`
	DateGroupItem []xmlDateGroupItem `xml:"dateGroupItem"`
}

type xmlDateGroupItem struct {
	Year string `xml:"year,attr"`
}

type xmlFilterElement struct {
	Val string `xml:"val,attr"`
}

var xlsxAutoFilterDynamicTypes = map[string]bool{
	"null": true, "notNull": true,
	"aboveAverage": true, "belowAverage": true,
	"tomorrow": true, "today": true, "yesterday": true,
	"nextWeek": true, "thisWeek": true, "lastWeek": true,
	"nextMonth": true, "thisMonth": true, "lastMonth": true,
	"nextQuarter": true, "thisQuarter": true, "lastQuarter": true,
	"nextYear": true, "thisYear": true, "lastYear": true,
	"yearToDate": true,
	"Q1":         true, "Q2": true, "Q3": true, "Q4": true,
	"M1": true, "M2": true, "M3": true, "M4": true, "M5": true, "M6": true,
	"M7": true, "M8": true, "M9": true, "M10": true, "M11": true, "M12": true,
}

func autoFilterColorDxfStyle(filter *engine.AutoFilterColorFilter) engine.ConditionalFormatStyle {
	var st engine.ConditionalFormatStyle
	if filter.FontColor {
		st.FontColor = filter.Color
	} else {
		st.FillColor = filter.Color
	}
	return st
}

func autoFilterColorDxfKey(filter *engine.AutoFilterColorFilter) string {
	return fmt.Sprintf("%t:%s", filter.FontColor, strings.ToUpper(strings.TrimSpace(filter.Color)))
}

type xmlCustomFilters struct {
	And          string              `xml:"and,attr"`
	CustomFilter []xmlCustomFilterEl `xml:"customFilter"`
}

type xmlCustomFilterEl struct {
	Operator string `xml:"operator,attr"`
	Val      string `xml:"val,attr"`
}

type xmlTableStyleInfo struct {
	Name              string `xml:"name,attr"`
	ShowFirstColumn   string `xml:"showFirstColumn,attr"`
	ShowLastColumn    string `xml:"showLastColumn,attr"`
	ShowRowStripes    string `xml:"showRowStripes,attr"`
	ShowColumnStripes string `xml:"showColumnStripes,attr"`
}

func parseTableStyleInfo(info *xmlTableStyleInfo) engine.TableStyle {
	if info == nil {
		return engine.TableStyle{}
	}
	return engine.TableStyle{
		Name:              strings.TrimSpace(info.Name),
		ShowFirstColumn:   parseXMLBool(info.ShowFirstColumn),
		ShowLastColumn:    parseXMLBool(info.ShowLastColumn),
		ShowRowStripes:    parseXMLBool(info.ShowRowStripes),
		ShowColumnStripes: parseXMLBool(info.ShowColumnStripes),
	}
}

func autoFilterOperatorFromOOXML(s string) (engine.FilterOperator, bool) {
	switch strings.TrimSpace(s) {
	case "", "equal":
		return engine.FilterEqual, true
	case "notEqual":
		return engine.FilterNotEqual, true
	case "lessThan":
		return engine.FilterLessThan, true
	case "lessThanOrEqual":
		return engine.FilterLessThanOrEqual, true
	case "greaterThan":
		return engine.FilterGreaterThan, true
	case "greaterThanOrEqual":
		return engine.FilterGreaterThanOrEqual, true
	default:
		return "", false
	}
}

func autoFilterOperatorToOOXML(op engine.FilterOperator) string {
	switch op {
	case engine.FilterNotEqual:
		return "notEqual"
	case engine.FilterLessThan:
		return "lessThan"
	case engine.FilterLessThanOrEqual:
		return "lessThanOrEqual"
	case engine.FilterGreaterThan:
		return "greaterThan"
	case engine.FilterGreaterThanOrEqual:
		return "greaterThanOrEqual"
	default:
		return "equal"
	}
}

func parseAutoFilterColumns(xaf *xmlAutoFilter, dxfs []engine.ConditionalFormatStyle) ([]engine.AutoFilterColumn, bool) {
	if xaf == nil {
		return nil, false
	}
	if xaf.Top10 != nil || xaf.DynamicFilter != nil || xaf.ColorFilter != nil ||
		xaf.IconFilter != nil || xaf.ExtLst.hasContent() || xaf.SortState != nil {
		return nil, false
	}
	cols := make([]engine.AutoFilterColumn, 0, len(xaf.FilterColumn))
	for _, fc := range xaf.FilterColumn {
		if fc.ExtLst.hasContent() {
			return nil, false
		}
		colID := uint32(0)
		if s := strings.TrimSpace(fc.ColID); s != "" {
			n, err := strconv.ParseUint(s, 10, 32)
			if err != nil {
				return nil, false
			}
			colID = uint32(n)
		}
		shapes := 0
		if fc.Filters != nil {
			shapes++
		}
		if fc.CustomFilters != nil {
			shapes++
		}
		if fc.Top10 != nil {
			shapes++
		}
		if fc.DynamicFilter != nil {
			shapes++
		}
		if fc.ColorFilter != nil {
			shapes++
		}
		if fc.IconFilter != nil {
			shapes++
		}
		if shapes != 1 {
			return nil, false
		}
		col := engine.AutoFilterColumn{
			Column:       colID,
			HiddenButton: parseXMLBool(fc.HiddenButton),
			HideButton:   strings.TrimSpace(fc.ShowButton) != "" && !parseXMLBool(fc.ShowButton),
		}
		switch {
		case fc.Filters != nil:
			if len(fc.Filters.DateGroupItem) > 0 {
				return nil, false
			}
			col.IncludeBlank = parseXMLBool(fc.Filters.Blank)
			for _, f := range fc.Filters.Filter {
				col.Values = append(col.Values, f.Val)
			}
			if len(col.Values) == 0 && !col.IncludeBlank {
				return nil, false
			}
			cols = append(cols, col)
		case fc.CustomFilters != nil:
			if len(fc.CustomFilters.CustomFilter) == 0 || len(fc.CustomFilters.CustomFilter) > 2 {
				return nil, false
			}
			col.And = parseXMLBool(fc.CustomFilters.And)
			for _, cf := range fc.CustomFilters.CustomFilter {
				op, ok := autoFilterOperatorFromOOXML(cf.Operator)
				if !ok {
					return nil, false
				}
				col.Conditions = append(col.Conditions, engine.FilterCondition{
					Column:   colID,
					Operator: op,
					Value:    cf.Val,
				})
			}
			cols = append(cols, col)
		case fc.Top10 != nil:
			val := strings.TrimSpace(fc.Top10.Val)
			if val == "" {
				return nil, false
			}
			rank, err := strconv.Atoi(val)
			if err != nil || rank < 1 || rank > 1000 {
				return nil, false
			}
			col.Top10 = &engine.AutoFilterTop10{
				Rank:      rank,
				Percent:   parseXMLBool(fc.Top10.Percent),
				Bottom:    strings.TrimSpace(fc.Top10.Top) != "" && !parseXMLBool(fc.Top10.Top),
				FilterVal: fc.Top10.FilterVal,
			}
			cols = append(cols, col)
		case fc.DynamicFilter != nil:
			typ := strings.TrimSpace(fc.DynamicFilter.Type)
			if !xlsxAutoFilterDynamicTypes[typ] {
				return nil, false
			}
			col.DynamicFilter = &engine.AutoFilterDynamicFilter{
				Type:     typ,
				Value:    fc.DynamicFilter.Val,
				MaxValue: fc.DynamicFilter.MaxVal,
			}
			cols = append(cols, col)
		case fc.ColorFilter != nil:
			dxfID := strings.TrimSpace(fc.ColorFilter.DxfID)
			if dxfID == "" {
				return nil, false
			}
			id, err := strconv.Atoi(dxfID)
			if err != nil || id < 0 || id >= len(dxfs) {
				return nil, false
			}
			fontColor := strings.TrimSpace(fc.ColorFilter.CellColor) != "" && !parseXMLBool(fc.ColorFilter.CellColor)
			var color string
			if fontColor {
				color = dxfs[id].FontColor
			} else {
				color = dxfs[id].FillColor
			}
			if color == "" {
				return nil, false
			}
			col.ColorFilter = &engine.AutoFilterColorFilter{Color: color, FontColor: fontColor}
			cols = append(cols, col)
		case fc.IconFilter != nil:
			iconSet := strings.TrimSpace(fc.IconFilter.IconSet)
			count, ok := xlsxIconSetCounts[iconSet]
			if !ok {
				return nil, false
			}
			iconID := 0
			if s := strings.TrimSpace(fc.IconFilter.IconID); s != "" {
				n, err := strconv.Atoi(s)
				if err != nil || n < 0 || n >= count {
					return nil, false
				}
				iconID = n
			}
			col.IconFilter = &engine.AutoFilterIconFilter{IconSet: iconSet, IconID: iconID}
			cols = append(cols, col)
		}
	}
	return cols, true
}

func applySheetAutoFilter(wb *engine.Workbook, sheet uint16, raw string, dxfs []engine.ConditionalFormatStyle) (bool, error) {
	var xaf xmlAutoFilter
	if err := xml.Unmarshal([]byte(raw), &xaf); err != nil {
		return false, nil
	}
	cols, ok := parseAutoFilterColumns(&xaf, dxfs)
	if !ok {
		return false, nil
	}
	rect, ok := parseMergeRef(sheet, xaf.Ref)
	if !ok {
		return false, nil
	}
	if _, err := wb.SetAutoFilter(engine.AutoFilter{
		Sheet:     sheet,
		R1:        rect.R1,
		C1:        rect.C1,
		R2:        rect.R2,
		C2:        rect.C2,
		HasHeader: true,
		Columns:   cols,
	}); err != nil {
		return false, nil
	}
	return true, nil
}

func applyTableAutoFilter(wb *engine.Workbook, sheet uint16, tableName string, xaf *xmlAutoFilter, dxfs []engine.ConditionalFormatStyle) bool {
	if xaf == nil || len(xaf.FilterColumn) == 0 {
		return true
	}
	cols, ok := parseAutoFilterColumns(xaf, dxfs)
	if !ok {
		return false
	}
	_, err := wb.SetAutoFilter(engine.AutoFilter{
		Sheet:     sheet,
		Table:     tableName,
		HasHeader: true,
		Columns:   cols,
	})
	return err == nil
}

func autoFilterElement(af *engine.AutoFilter, ref string, colorDxfIDs map[string]int) string {
	if af == nil || len(af.Columns) == 0 {
		return fmt.Sprintf(`<autoFilter ref="%s"/>`, ref)
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<autoFilter ref="%s">`, ref)
	for _, col := range af.Columns {
		fmt.Fprintf(&b, `<filterColumn colId="%d"`, col.Column)
		if col.HiddenButton {
			b.WriteString(` hiddenButton="1"`)
		}
		if col.HideButton {
			b.WriteString(` showButton="0"`)
		}
		b.WriteString(`>`)
		switch {
		case len(col.Conditions) > 0:
			b.WriteString(`<customFilters`)
			if col.And {
				b.WriteString(` and="1"`)
			}
			b.WriteString(`>`)
			for _, cond := range col.Conditions {
				fmt.Fprintf(&b, `<customFilter operator="%s" val="%s"/>`,
					autoFilterOperatorToOOXML(cond.Operator), esc(encodeOOXMLText(cond.Value)))
			}
			b.WriteString(`</customFilters>`)
		case col.Top10 != nil:
			rank := col.Top10.Rank
			if rank <= 0 {
				rank = 10
			}
			fmt.Fprintf(&b, `<top10 val="%d"`, rank)
			if col.Top10.Bottom {
				b.WriteString(` top="0"`)
			}
			if col.Top10.Percent {
				b.WriteString(` percent="1"`)
			}
			if col.Top10.FilterVal != "" {
				fmt.Fprintf(&b, ` filterVal="%s"`, esc(col.Top10.FilterVal))
			}
			b.WriteString(`/>`)
		case col.DynamicFilter != nil:
			fmt.Fprintf(&b, `<dynamicFilter type="%s"`, esc(col.DynamicFilter.Type))
			if col.DynamicFilter.Value != "" {
				fmt.Fprintf(&b, ` val="%s"`, esc(col.DynamicFilter.Value))
			}
			if col.DynamicFilter.MaxValue != "" {
				fmt.Fprintf(&b, ` maxVal="%s"`, esc(col.DynamicFilter.MaxValue))
			}
			b.WriteString(`/>`)
		case col.ColorFilter != nil:
			b.WriteString(`<colorFilter`)
			if dxfID, ok := colorDxfIDs[autoFilterColorDxfKey(col.ColorFilter)]; ok {
				fmt.Fprintf(&b, ` dxfId="%d"`, dxfID)
			}
			if col.ColorFilter.FontColor {
				b.WriteString(` cellColor="0"`)
			}
			b.WriteString(`/>`)
		case col.IconFilter != nil:
			fmt.Fprintf(&b, `<iconFilter iconSet="%s" iconId="%d"/>`,
				esc(col.IconFilter.IconSet), col.IconFilter.IconID)
		default:
			b.WriteString(`<filters`)
			if col.IncludeBlank {
				b.WriteString(` blank="1"`)
			}
			b.WriteString(`>`)
			for _, v := range col.Values {
				fmt.Fprintf(&b, `<filter val="%s"/>`, esc(encodeOOXMLText(v)))
			}
			b.WriteString(`</filters>`)
		}
		b.WriteString(`</filterColumn>`)
	}
	b.WriteString(`</autoFilter>`)
	return b.String()
}

func sheetAutoFilter(snap *engine.Snapshot, sheetID uint16) *engine.AutoFilter {
	for i := range snap.AutoFilters {
		af := snap.AutoFilters[i]
		if af.Sheet == sheetID && strings.TrimSpace(af.Table) == "" {
			return &af
		}
	}
	return nil
}

func autoFilterXML(snap *engine.Snapshot, sheetID uint16, colorDxfIDs map[string]int) string {
	af := sheetAutoFilter(snap, sheetID)
	if af == nil {
		return ""
	}
	return autoFilterElement(af, rangeRef(af.R1, af.C1, af.R2, af.C2), colorDxfIDs)
}

func tableAutoFilter(snap *engine.Snapshot, t engine.Table) *engine.AutoFilter {
	for i := range snap.AutoFilters {
		af := snap.AutoFilters[i]
		if af.Sheet == t.Sheet && strings.TrimSpace(af.Table) != "" &&
			strings.EqualFold(strings.TrimSpace(af.Table), t.Name) {
			return &af
		}
	}
	return nil
}

func rawAutoFilterColumns(xaf *xmlAutoFilter, dxfs []engine.ConditionalFormatStyle) ([]engine.AutoFilterColumn, bool) {
	if xaf == nil {
		return nil, true
	}
	if len(xaf.FilterColumn) == 0 {
		if xaf.Top10 != nil || xaf.DynamicFilter != nil || xaf.ColorFilter != nil ||
			xaf.IconFilter != nil || xaf.ExtLst.hasContent() || xaf.SortState != nil {
			return nil, false
		}
		return nil, true
	}
	return parseAutoFilterColumns(xaf, dxfs)
}

func autoFilterColumnsEqual(a, b []engine.AutoFilterColumn) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Column != b[i].Column || a[i].IncludeBlank != b[i].IncludeBlank || a[i].And != b[i].And ||
			a[i].HiddenButton != b[i].HiddenButton || a[i].HideButton != b[i].HideButton {
			return false
		}
		if len(a[i].Values) != len(b[i].Values) {
			return false
		}
		for j := range a[i].Values {
			if a[i].Values[j] != b[i].Values[j] {
				return false
			}
		}
		if len(a[i].Conditions) != len(b[i].Conditions) {
			return false
		}
		for j := range a[i].Conditions {
			if a[i].Conditions[j].Operator != b[i].Conditions[j].Operator ||
				a[i].Conditions[j].Value != b[i].Conditions[j].Value {
				return false
			}
		}
		if !autoFilterTop10Equal(a[i].Top10, b[i].Top10) ||
			!autoFilterDynamicEqual(a[i].DynamicFilter, b[i].DynamicFilter) ||
			!autoFilterColorEqual(a[i].ColorFilter, b[i].ColorFilter) ||
			!autoFilterIconEqual(a[i].IconFilter, b[i].IconFilter) {
			return false
		}
	}
	return true
}

func autoFilterTop10Equal(a, b *engine.AutoFilterTop10) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func autoFilterDynamicEqual(a, b *engine.AutoFilterDynamicFilter) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func autoFilterColorEqual(a, b *engine.AutoFilterColorFilter) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.FontColor == b.FontColor && strings.EqualFold(strings.TrimSpace(a.Color), strings.TrimSpace(b.Color))
}

func autoFilterIconEqual(a, b *engine.AutoFilterIconFilter) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
