package xlsx

import (
	"encoding/xml"
	"fmt"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

type xmlSortState struct {
	Ref           string             `xml:"ref,attr"`
	CaseSensitive string             `xml:"caseSensitive,attr"`
	Condition     []xmlSortCondition `xml:"sortCondition"`
}

type xmlSortCondition struct {
	Ref        string `xml:"ref,attr"`
	Descending string `xml:"descending,attr"`
}

func parseSortState(sheet uint16, table string, xss *xmlSortState) (engine.SortState, bool) {
	if xss == nil {
		return engine.SortState{}, false
	}
	rect, ok := parseMergeRef(sheet, xss.Ref)
	if !ok {
		return engine.SortState{}, false
	}
	ss := engine.SortState{
		Sheet:         sheet,
		Table:         strings.TrimSpace(table),
		R1:            rect.R1,
		C1:            rect.C1,
		R2:            rect.R2,
		C2:            rect.C2,
		CaseSensitive: parseXMLBool(xss.CaseSensitive),
	}
	for _, c := range xss.Condition {
		cr, ok := parseMergeRef(sheet, c.Ref)
		if !ok {
			return engine.SortState{}, false
		}
		ss.Conditions = append(ss.Conditions, engine.SortCondition{
			R1: cr.R1, C1: cr.C1, R2: cr.R2, C2: cr.C2,
			Descending: parseXMLBool(c.Descending),
		})
	}
	return ss, true
}

func applySheetSortState(wb *engine.Workbook, sheet uint16, raw string) (bool, error) {
	var xss xmlSortState
	if err := xml.Unmarshal([]byte(raw), &xss); err != nil {
		return false, nil
	}
	ss, ok := parseSortState(sheet, "", &xss)
	if !ok {
		return false, nil
	}
	if err := wb.SetSortState(ss); err != nil {
		return false, nil
	}
	return true, nil
}

func applyTableSortState(wb *engine.Workbook, sheet uint16, tableName string, xss *xmlSortState) bool {
	if xss == nil {
		return true
	}
	ss, ok := parseSortState(sheet, tableName, xss)
	if !ok {
		return false
	}
	return wb.SetSortState(ss) == nil
}

func sheetSortStateElement(snap *engine.Snapshot, sheetID uint16) string {
	ss, ok := snap.SortState(sheetID, "")
	if !ok {
		return ""
	}
	return sortStateElement(ss)
}

func tableSortState(snap *engine.Snapshot, t engine.Table) *engine.SortState {
	if ss, ok := snap.SortState(t.Sheet, t.Name); ok {
		return &ss
	}
	return nil
}

func sortStateElement(ss engine.SortState) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<sortState ref="%s"`, rangeRef(ss.R1, ss.C1, ss.R2, ss.C2))
	if ss.CaseSensitive {
		b.WriteString(` caseSensitive="1"`)
	}
	if len(ss.Conditions) == 0 {
		b.WriteString(`/>`)
		return b.String()
	}
	b.WriteString(`>`)
	for _, c := range ss.Conditions {
		fmt.Fprintf(&b, `<sortCondition ref="%s"`, rangeRef(c.R1, c.C1, c.R2, c.C2))
		if c.Descending {
			b.WriteString(` descending="1"`)
		}
		b.WriteString(`/>`)
	}
	b.WriteString(`</sortState>`)
	return b.String()
}

func sortStatesEqual(a, b engine.SortState) bool {
	if a.Sheet != b.Sheet || !strings.EqualFold(strings.TrimSpace(a.Table), strings.TrimSpace(b.Table)) ||
		a.R1 != b.R1 || a.C1 != b.C1 || a.R2 != b.R2 || a.C2 != b.C2 ||
		a.CaseSensitive != b.CaseSensitive || len(a.Conditions) != len(b.Conditions) {
		return false
	}
	for i := range a.Conditions {
		if a.Conditions[i] != b.Conditions[i] {
			return false
		}
	}
	return true
}
