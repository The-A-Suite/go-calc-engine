package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestAutoFilterXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	wb.SetValue(coord(0, 0, 0), cell.NewString(wb.Intern("Name")))
	wb.SetValue(coord(0, 0, 1), cell.NewString(wb.Intern("Score")))
	wb.SetValue(coord(0, 1, 0), cell.NewString(wb.Intern("Alice")))
	wb.SetValue(coord(0, 1, 1), cell.NewNumber(10))
	wb.SetValue(coord(0, 2, 0), cell.NewString(wb.Intern("Bob")))
	wb.SetValue(coord(0, 2, 1), cell.NewNumber(20))
	wb.SetValue(coord(0, 3, 0), cell.NewString(wb.Intern("Carol")))
	wb.SetValue(coord(0, 3, 1), cell.NewNumber(30))
	id, err := wb.SetAutoFilter(engine.AutoFilter{
		Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 1, HasHeader: true,
		Columns: []engine.AutoFilterColumn{
			{Column: 0, Values: []string{"Alice", "Carol"}},
			{Column: 1, Conditions: []engine.FilterCondition{{
				Operator: engine.FilterGreaterThanOrEqual, Value: "20",
			}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	sheet := zipPart(t, data, "xl/worksheets/sheet1.xml")
	for _, want := range []string{
		`<autoFilter ref="A1:B5">`,
		`<filterColumn colId="0"><filters><filter val="Alice"/><filter val="Carol"/></filters></filterColumn>`,
		`<filterColumn colId="1"><customFilters><customFilter operator="greaterThanOrEqual" val="20"/></customFilters></filterColumn>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet XML missing %q:\n%s", want, sheet)
		}
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	filters := reloaded.AutoFilters()
	if len(filters) != 1 || filters[0].ID != id || len(filters[0].Columns) != 2 {
		t.Fatalf("reloaded auto filters = %+v", filters)
	}
	res, err := reloaded.EvaluateAutoFilter(id)
	if err != nil {
		t.Fatal(err)
	}
	// Carol has score 30 and is in the list; Alice has score 10 and fails col 1.
	if len(res.Rows) != 1 || res.Rows[0] != 3 {
		t.Fatalf("reloaded filter rows = %+v", res)
	}
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	sheet2 := zipPart(t, data2, "xl/worksheets/sheet1.xml")
	if strings.Count(sheet2, "<autoFilter") != 1 {
		t.Fatalf("duplicate autoFilter XML:\n%s", sheet2)
	}
}

func TestAutoFilterUnsupportedPreservedVerbatim(t *testing.T) {
	sheet := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
		`<row r="1"><c r="A1" t="str"><v>Name</v></c><c r="B1" t="str"><v>Score</v></c></row>` +
		`<row r="2"><c r="A2" t="str"><v>Alice</v></c><c r="B2"><v>10</v></c></row>` +
		`</sheetData><autoFilter ref="A1:B2"><filterColumn colId="1"><filters>` +
		`<dateGroupItem year="2024" month="1" dateTimeGrouping="month"/></filters></filterColumn></autoFilter></worksheet>`
	parts := minimalWorkbookParts(sheet, nil)
	raw := buildZip(t, parts)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.AutoFilters()) != 0 {
		t.Fatalf("unsupported dateGroupItem filter should not be modeled: %+v", wb.AutoFilters())
	}
	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outSheet := zipPart(t, out, "xl/worksheets/sheet1.xml")
	if !strings.Contains(outSheet, `<dateGroupItem year="2024" month="1" dateTimeGrouping="month"/>`) {
		t.Fatalf("unsupported autoFilter XML not preserved:\n%s", outSheet)
	}
}

func TestAutoFilterEmptyExtLstModeled(t *testing.T) {
	sheet := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
		`<row r="1"><c r="A1" t="str"><v>Name</v></c><c r="B1" t="str"><v>Score</v></c></row>` +
		`<row r="2"><c r="A2" t="str"><v>Alice</v></c><c r="B2"><v>10</v></c></row>` +
		`<row r="3"><c r="A3" t="str"><v>Bob</v></c><c r="B3"><v>20</v></c></row>` +
		`</sheetData><autoFilter ref="A1:B3"><filterColumn colId="1"><customFilters>` +
		`<customFilter operator="equal" val="10"/></customFilters></filterColumn><extLst/></autoFilter></worksheet>`
	parts := minimalWorkbookParts(sheet, nil)
	raw := buildZip(t, parts)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	filters := wb.AutoFilters()
	if len(filters) != 1 || len(filters[0].Columns) != 1 || len(filters[0].Columns[0].Conditions) != 1 {
		t.Fatalf("empty extLst autoFilter not modeled: %+v", filters)
	}
	cond := filters[0].Columns[0].Conditions[0]
	if cond.Operator != engine.FilterEqual || cond.Value != "10" {
		t.Fatalf("condition = %+v", cond)
	}
}

func TestAutoFilterExtendedShapesXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	for i, h := range []string{"Top", "Avg", "Color", "Icon"} {
		if err := wb.SetValue(coord(0, 0, uint32(i)), cell.NewString(wb.Intern(h))); err != nil {
			t.Fatal(err)
		}
	}
	for i, v := range []float64{10, 20, 30} {
		row := uint32(i + 1)
		for col := uint32(0); col < 4; col++ {
			if err := wb.SetValue(coord(0, row, col), cell.NewNumber(v)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := wb.SetCellStyleSpec(coord(0, 3, 2), engine.CellStyleSpec{FillColor: "#FF0000"}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 1, C1: 3, R2: 3, C2: 3,
		Type: engine.ConditionalIconSet,
		IconSet: &engine.IconSetRule{
			IconSet: "3Arrows", ShowValue: true,
			Thresholds: []engine.IconThreshold{
				{Type: "percent", Value: "0"},
				{Type: "percent", Value: "50"},
				{Type: "percent", Value: "100"},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	id, err := wb.SetAutoFilter(engine.AutoFilter{
		Sheet: 0, R1: 0, C1: 0, R2: 3, C2: 3, HasHeader: true,
		Columns: []engine.AutoFilterColumn{
			{Column: 0, Top10: &engine.AutoFilterTop10{Rank: 1}},
			{Column: 1, DynamicFilter: &engine.AutoFilterDynamicFilter{Type: "aboveAverage"}},
			{Column: 2, ColorFilter: &engine.AutoFilterColorFilter{Color: "#FF0000"}},
			{Column: 3, IconFilter: &engine.AutoFilterIconFilter{IconSet: "3Arrows", IconID: 2}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	for _, want := range []string{
		`<autoFilter ref="A1:D4">`,
		`<filterColumn colId="0"><top10 val="1"/></filterColumn>`,
		`<filterColumn colId="1"><dynamicFilter type="aboveAverage"/></filterColumn>`,
		`<filterColumn colId="2"><colorFilter dxfId="0"/></filterColumn>`,
		`<filterColumn colId="3"><iconFilter iconSet="3Arrows" iconId="2"/></filterColumn>`,
		`type="iconSet"`,
		`<iconSet iconSet="3Arrows">`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet XML missing %q:\n%s", want, sheet)
		}
	}
	styles := string(parts["xl/styles.xml"])
	if !strings.Contains(styles, `<dxfs`) || !strings.Contains(styles, `FF0000`) {
		t.Fatalf("styles.xml missing color filter dxf:\n%s", styles)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	filters := reloaded.AutoFilters()
	if len(filters) != 1 || filters[0].ID != id || len(filters[0].Columns) != 4 {
		t.Fatalf("reloaded auto filters = %+v", filters)
	}
	cols := filters[0].Columns
	if cols[0].Top10 == nil || cols[0].Top10.Rank != 1 || cols[0].Top10.Bottom || cols[0].Top10.Percent {
		t.Fatalf("reloaded top10 column = %+v", cols[0])
	}
	if cols[1].DynamicFilter == nil || cols[1].DynamicFilter.Type != "aboveAverage" {
		t.Fatalf("reloaded dynamic column = %+v", cols[1])
	}
	if cols[2].ColorFilter == nil || cols[2].ColorFilter.Color != "#FF0000" || cols[2].ColorFilter.FontColor {
		t.Fatalf("reloaded color column = %+v", cols[2])
	}
	if cols[3].IconFilter == nil || cols[3].IconFilter.IconSet != "3Arrows" || cols[3].IconFilter.IconID != 2 {
		t.Fatalf("reloaded icon column = %+v", cols[3])
	}
	res, err := reloaded.EvaluateAutoFilter(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 1 || res.Rows[0] != 3 {
		t.Fatalf("reloaded extended filter rows = %+v", res)
	}
	var iconRule *engine.IconSetRule
	for _, cf := range reloaded.ConditionalFormats() {
		if cf.Type == engine.ConditionalIconSet {
			iconRule = cf.IconSet
		}
	}
	if iconRule == nil || iconRule.IconSet != "3Arrows" || !iconRule.ShowValue || len(iconRule.Thresholds) != 3 {
		t.Fatalf("reloaded iconSet rule = %+v", iconRule)
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	styles2 := string(unzipAll(t, data2)["xl/styles.xml"])
	if strings.Count(styles2, "<dxf>") != strings.Count(styles, "<dxf>") {
		t.Fatalf("dxfs duplicated on second save:\nfirst=%s\nsecond=%s", styles, styles2)
	}
	reloaded2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded2.AutoFilters()) != 1 || len(reloaded2.AutoFilters()[0].Columns) != 4 {
		t.Fatalf("second reload auto filters = %+v", reloaded2.AutoFilters())
	}
}

func TestAutoFilterExtendedShapeAttrsRoundTrip(t *testing.T) {
	sheet := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
		`<row r="1"><c r="A1" t="str"><v>Score</v></c></row>` +
		`<row r="2"><c r="A2"><v>10</v></c></row>` +
		`</sheetData><autoFilter ref="A1:A2"><filterColumn colId="0" hiddenButton="1" showButton="0">` +
		`<top10 val="5" top="0" percent="1" filterVal="25"/></filterColumn></autoFilter></worksheet>`
	parts := minimalWorkbookParts(sheet, nil)
	raw := buildZip(t, parts)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	filters := wb.AutoFilters()
	if len(filters) != 1 || len(filters[0].Columns) != 1 {
		t.Fatalf("modeled imported top10 filter = %+v", filters)
	}
	col := filters[0].Columns[0]
	if col.Top10 == nil || col.Top10.Rank != 5 || !col.Top10.Bottom || !col.Top10.Percent ||
		col.Top10.FilterVal != "25" || !col.HiddenButton || !col.HideButton {
		t.Fatalf("imported top10 column = %+v", col)
	}
	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outSheet := zipPart(t, out, "xl/worksheets/sheet1.xml")
	for _, want := range []string{
		`colId="0" hiddenButton="1" showButton="0"`,
		`<top10 val="5" top="0" percent="1" filterVal="25"/>`,
	} {
		if !strings.Contains(outSheet, want) {
			t.Fatalf("out sheet missing %q:\n%s", want, outSheet)
		}
	}
}

func TestTableCalculatedColumnsStyleAndAutoFilterXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	wb.SetValue(coord(0, 0, 0), cell.NewString(wb.Intern("Item")))
	wb.SetValue(coord(0, 0, 1), cell.NewString(wb.Intern("Qty")))
	wb.SetValue(coord(0, 0, 2), cell.NewString(wb.Intern("Price")))
	wb.SetValue(coord(0, 0, 3), cell.NewString(wb.Intern("Total")))
	wb.SetValue(coord(0, 1, 0), cell.NewString(wb.Intern("Apple")))
	wb.SetValue(coord(0, 1, 1), cell.NewNumber(2))
	wb.SetValue(coord(0, 1, 2), cell.NewNumber(10))
	wb.SetValue(coord(0, 2, 0), cell.NewString(wb.Intern("Banana")))
	wb.SetValue(coord(0, 2, 1), cell.NewNumber(3))
	wb.SetValue(coord(0, 2, 2), cell.NewNumber(5))
	if err := wb.SetTable(engine.Table{
		Name: "Sales", Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 3,
		HeaderRows: 1,
		Columns:    []string{"Item", "Qty", "Price", "Total"},
		CalculatedColumns: map[string]string{
			"Total": "[@Qty]*[@Price]",
		},
		Style: engine.TableStyle{Name: "TableStyleMedium2", ShowRowStripes: true},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.AppendTableRow("Sales", engine.TableRow{
		"Item": cell.NewString(wb.Intern("Cherry")), "Qty": cell.NewNumber(4), "Price": cell.NewNumber(2.5),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetAutoFilter(engine.AutoFilter{
		Sheet: 0, Table: "Sales", HasHeader: true,
		Columns: []engine.AutoFilterColumn{{Column: 0, Values: []string{"Apple"}}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	tblXML := zipPart(t, data, "xl/tables/table1.xml")
	for _, want := range []string{
		`ref="A1:D4"`,
		`<autoFilter ref="A1:D4"><filterColumn colId="0"><filters><filter val="Apple"/></filters></filterColumn></autoFilter>`,
		`<tableColumn id="4" name="Total"><calculatedColumnFormula>[@Qty]*[@Price]</calculatedColumnFormula></tableColumn>`,
		`<tableStyleInfo name="TableStyleMedium2" showRowStripes="1"/>`,
	} {
		if !strings.Contains(tblXML, want) {
			t.Errorf("table XML missing %q:\n%s", want, tblXML)
		}
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	tbl, ok := reloaded.Table("Sales")
	if !ok || tbl.Style.Name != "TableStyleMedium2" || !tbl.Style.ShowRowStripes ||
		tbl.CalculatedColumns["Total"] != "[@Qty]*[@Price]" {
		t.Fatalf("reloaded table = %+v ok=%v", tbl, ok)
	}
	filters := reloaded.AutoFilters()
	if len(filters) != 1 || filters[0].Table != "Sales" {
		t.Fatalf("reloaded auto filters = %+v", filters)
	}
	res, err := reloaded.EvaluateAutoFilter(filters[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 1 || res.Rows[0] != 1 {
		t.Fatalf("table filter rows = %+v", res)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := reloaded.Get(coord(0, 3, 3)); v.Type != cell.TypeNumber || v.Num != 10 {
		t.Fatalf("reloaded D4 = %+v, want 10", v)
	}

	// Editing modeled table metadata regenerates the table part.
	tbl.Style = engine.TableStyle{Name: "TableStyleLight1"}
	tbl.CalculatedColumns = nil
	if err := reloaded.SetTable(tbl); err != nil {
		t.Fatal(err)
	}
	if !reloaded.DeleteAutoFilter(filters[0].ID) {
		t.Fatal("DeleteAutoFilter failed")
	}
	out, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	outTable := zipPart(t, out, "xl/tables/table1.xml")
	if !strings.Contains(outTable, `<tableStyleInfo name="TableStyleLight1"/>`) {
		t.Fatalf("updated style missing:\n%s", outTable)
	}
	if strings.Contains(outTable, "calculatedColumnFormula") || strings.Contains(outTable, "<filterColumn") {
		t.Fatalf("stale table metadata present:\n%s", outTable)
	}
}
