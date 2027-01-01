package engine

import (
	"reflect"
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestSubtotalSkipsFilterHiddenRows(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, cell.MakeCoord(0, 0, 0), cell.NewString(wb.Intern("Color")))
	mustSetValue(t, wb, cell.MakeCoord(0, 0, 1), cell.NewString(wb.Intern("Value")))
	colors := []string{"Purple", "Blue", "Green", "Purple"}
	for i, c := range colors {
		mustSetValue(t, wb, cell.MakeCoord(0, uint32(i+1), 0), cell.NewString(wb.Intern(c)))
		mustSetValue(t, wb, cell.MakeCoord(0, uint32(i+1), 1), cell.NewNumber(float64(i+1)))
	}
	id, err := wb.SetAutoFilter(AutoFilter{
		Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 1, HasHeader: true,
		Columns: []AutoFilterColumn{{
			Column:     0,
			Conditions: []FilterCondition{{Operator: FilterEqual, Value: "Purple"}},
		}},
	})
	if err != nil {
		t.Fatalf("SetAutoFilter: %v", err)
	}
	if err := wb.ApplyAutoFilter(id); err != nil {
		t.Fatalf("ApplyAutoFilter: %v", err)
	}
	// Row 2 (Purple) is hidden manually; rows 3 and 4 are hidden by the filter.
	if err := wb.SetRowHidden(0, 1, true); err != nil {
		t.Fatalf("SetRowHidden: %v", err)
	}
	mustSetFormula(t, wb, cell.MakeCoord(0, 0, 3), "=SUBTOTAL(3,A2:A5)")   // D1: skips only filter-hidden rows -> 2
	mustSetFormula(t, wb, cell.MakeCoord(0, 1, 3), "=SUBTOTAL(103,A2:A5)") // D2: skips all hidden rows -> 1
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, cell.MakeCoord(0, 0, 3), 2)
	wantNumber(t, wb, cell.MakeCoord(0, 1, 3), 1)
}

func TestAutoFilterEvaluationMaterializeAndCalcBin(t *testing.T) {
	wb := New()
	header := []string{"Name", "Score"}
	for i, h := range header {
		_ = wb.SetValue(cell.MakeCoord(0, 0, uint32(i)), cell.NewString(wb.Intern(h)))
	}
	rows := [][2]string{{"Alice", "10"}, {"Bob", "20"}, {"Carol", "30"}, {"Dave", "5"}}
	scores := []float64{10, 20, 30, 5}
	for r, row := range rows {
		_ = wb.SetValue(cell.MakeCoord(0, uint32(r+1), 0), cell.NewString(wb.Intern(row[0])))
		_ = wb.SetValue(cell.MakeCoord(0, uint32(r+1), 1), cell.NewNumber(scores[r]))
	}

	listID, err := wb.SetAutoFilter(AutoFilter{
		Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 1, HasHeader: true,
		Columns: []AutoFilterColumn{{Column: 0, Values: []string{"Alice", "Carol"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := wb.EvaluateAutoFilter(listID)
	if err != nil {
		t.Fatal(err)
	}
	if !res.HasHeader || res.HeaderRow != 0 || len(res.Rows) != 2 || res.Rows[0] != 1 || res.Rows[1] != 3 {
		t.Fatalf("list filter result = %+v", res)
	}
	if len(res.HiddenRows) != 2 || res.HiddenRows[0] != 2 || res.HiddenRows[1] != 4 {
		t.Fatalf("list filter hidden = %+v", res.HiddenRows)
	}

	// Snapshot evaluation parity.
	snap := wb.PublishSnapshot()
	sres, err := snap.EvaluateAutoFilter(listID)
	if err != nil || len(sres.Rows) != 2 || sres.Rows[1] != 3 {
		t.Fatalf("snapshot filter result = %+v err=%v", sres, err)
	}

	if err := wb.ApplyAutoFilter(listID); err != nil {
		t.Fatal(err)
	}
	meta := wb.SheetMeta(0)
	if !meta.HiddenRows[2] || !meta.HiddenRows[4] || meta.HiddenRows[1] || meta.HiddenRows[3] {
		t.Fatalf("hidden rows after apply = %+v", meta.HiddenRows)
	}
	if err := wb.ClearAutoFilter(listID); err != nil {
		t.Fatal(err)
	}
	if len(wb.SheetMeta(0).HiddenRows) != 0 {
		t.Fatalf("hidden rows after clear = %+v", wb.SheetMeta(0).HiddenRows)
	}

	// Custom condition (two between-style conditions with And).
	customID, err := wb.SetAutoFilter(AutoFilter{
		Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 1, HasHeader: true,
		Columns: []AutoFilterColumn{{
			Column: 1, And: true,
			Conditions: []FilterCondition{
				{Operator: FilterGreaterThanOrEqual, Value: "10"},
				{Operator: FilterLessThanOrEqual, Value: "20"},
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cres, err := wb.EvaluateAutoFilter(customID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cres.Rows) != 2 || cres.Rows[0] != 1 || cres.Rows[1] != 2 {
		t.Fatalf("custom filter rows = %+v", cres.Rows)
	}

	// Undo removes the second filter and calcbin persists the first.
	if !wb.Undo() {
		t.Fatal("undo failed")
	}
	if _, ok := wb.AutoFilter(customID); ok {
		t.Fatal("custom filter survived undo")
	}
	if len(wb.AutoFilters()) != 1 {
		t.Fatalf("auto filters after undo = %+v", wb.AutoFilters())
	}
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	filters := got.AutoFilters()
	if len(filters) != 1 || filters[0].ID != listID || len(filters[0].Columns) != 1 ||
		len(filters[0].Columns[0].Values) != 2 || filters[0].Columns[0].Values[1] != "Carol" {
		t.Fatalf("reloaded auto filters = %+v", filters)
	}
}

func TestAutoFilterExtendedShapesEvaluationAndCalcBin(t *testing.T) {
	wb := New()
	fixed := time.Date(2024, 3, 15, 12, 0, 0, 0, time.UTC)
	wb.SetClock(func() time.Time { return fixed })
	for i, h := range []string{"Num", "Date", "Text", "Icon"} {
		mustSetValue(t, wb, cell.MakeCoord(0, 0, uint32(i)), cell.NewString(wb.Intern(h)))
	}
	nums := []float64{10, 20, 30, 20}
	dates := [][3]int{{2024, 3, 15}, {2024, 3, 14}, {2024, 3, 1}, {2024, 4, 1}}
	for i := 0; i < 4; i++ {
		row := uint32(i + 1)
		mustSetValue(t, wb, cell.MakeCoord(0, row, 0), cell.NewNumber(nums[i]))
		serial, ec := cell.DateToSerial(dates[i][0], dates[i][1], dates[i][2])
		if ec != cell.ErrNone {
			t.Fatalf("DateToSerial(%v) = %v", dates[i], ec)
		}
		mustSetValue(t, wb, cell.MakeCoord(0, row, 1), cell.NewNumber(float64(serial)))
		mustSetValue(t, wb, cell.MakeCoord(0, row, 3), cell.NewNumber(nums[i]))
	}
	mustSetValue(t, wb, cell.MakeCoord(0, 1, 2), cell.NewString(wb.Intern("x")))
	mustSetValue(t, wb, cell.MakeCoord(0, 3, 2), cell.NewString(wb.Intern("y")))
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 3, 0), CellStyleSpec{FillColor: "#FF0000"}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 4, 0), CellStyleSpec{FontColor: "#0000FF"}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 1, C1: 3, R2: 4, C2: 3,
		Type: ConditionalIconSet,
		IconSet: &IconSetRule{
			IconSet: "3Arrows", ShowValue: true,
			Thresholds: []IconThreshold{
				{Type: "percent", Value: "0"},
				{Type: "percent", Value: "50"},
				{Type: "percent", Value: "100"},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	makeFilter := func(col AutoFilterColumn) uint32 {
		id, err := wb.SetAutoFilter(AutoFilter{
			Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 3, HasHeader: true,
			Columns: []AutoFilterColumn{col},
		})
		if err != nil {
			t.Fatalf("SetAutoFilter(%+v): %v", col, err)
		}
		return id
	}
	topID := makeFilter(AutoFilterColumn{Column: 0, Top10: &AutoFilterTop10{Rank: 2, FilterVal: "20"}})
	bottomID := makeFilter(AutoFilterColumn{Column: 0, Top10: &AutoFilterTop10{Rank: 2, Bottom: true}})
	pctID := makeFilter(AutoFilterColumn{Column: 0, Top10: &AutoFilterTop10{Rank: 25, Percent: true}})
	aboveID := makeFilter(AutoFilterColumn{Column: 0, DynamicFilter: &AutoFilterDynamicFilter{Type: "aboveAverage"}})
	nullID := makeFilter(AutoFilterColumn{Column: 2, DynamicFilter: &AutoFilterDynamicFilter{Type: "null"}})
	todayID := makeFilter(AutoFilterColumn{Column: 1, DynamicFilter: &AutoFilterDynamicFilter{Type: "today"}})
	q1ID := makeFilter(AutoFilterColumn{Column: 1, DynamicFilter: &AutoFilterDynamicFilter{Type: "Q1"}})
	fillID := makeFilter(AutoFilterColumn{Column: 0, ColorFilter: &AutoFilterColorFilter{Color: "#FF0000"}})
	fontID := makeFilter(AutoFilterColumn{Column: 0, ColorFilter: &AutoFilterColorFilter{Color: "#0000FF", FontColor: true}})
	iconID := makeFilter(AutoFilterColumn{Column: 3, IconFilter: &AutoFilterIconFilter{IconSet: "3Arrows", IconID: 2}})

	checks := []struct {
		name string
		id   uint32
		want []uint32
	}{
		{"top2", topID, []uint32{2, 3, 4}},
		{"bottom2", bottomID, []uint32{1, 2, 4}},
		{"top25pct", pctID, []uint32{3}},
		{"aboveAverage", aboveID, []uint32{3}},
		{"null", nullID, []uint32{2, 4}},
		{"today", todayID, []uint32{1}},
		{"Q1", q1ID, []uint32{1, 2, 3}},
		{"fillColor", fillID, []uint32{3}},
		{"fontColor", fontID, []uint32{4}},
		{"icon2", iconID, []uint32{3}},
	}
	for _, c := range checks {
		res, err := wb.EvaluateAutoFilter(c.id)
		if err != nil {
			t.Fatalf("%s EvaluateAutoFilter: %v", c.name, err)
		}
		if !reflect.DeepEqual(res.Rows, c.want) {
			t.Fatalf("%s rows = %v, want %v", c.name, res.Rows, c.want)
		}
	}
	snap := wb.PublishSnapshot()
	for _, c := range checks {
		if c.name == "today" || c.name == "Q1" {
			continue
		}
		res, err := snap.EvaluateAutoFilter(c.id)
		if err != nil || !reflect.DeepEqual(res.Rows, c.want) {
			t.Fatalf("snapshot %s rows = %v err=%v, want %v", c.name, res.Rows, err, c.want)
		}
	}

	// Validation errors for malformed extended shapes.
	badCols := []AutoFilterColumn{
		{Column: 0, Values: []string{"10"}, Top10: &AutoFilterTop10{Rank: 1}},
		{Column: 0, Top10: &AutoFilterTop10{Rank: 1001}},
		{Column: 0, DynamicFilter: &AutoFilterDynamicFilter{Type: "someday"}},
		{Column: 0, ColorFilter: &AutoFilterColorFilter{}},
		{Column: 0, IconFilter: &AutoFilterIconFilter{IconSet: "bogus"}},
		{Column: 0, IconFilter: &AutoFilterIconFilter{IconSet: "3Arrows", IconID: 3}},
		{Column: 0},
	}
	for i, col := range badCols {
		if _, err := wb.SetAutoFilter(AutoFilter{
			Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 3, HasHeader: true,
			Columns: []AutoFilterColumn{col},
		}); err == nil {
			t.Fatalf("malformed auto filter column %d accepted: %+v", i, col)
		}
	}

	// calcbin round-trip preserves extended filter columns and evaluation.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	reloaded.SetClock(func() time.Time { return fixed })
	gotTop, ok := reloaded.AutoFilter(topID)
	if !ok || len(gotTop.Columns) != 1 || gotTop.Columns[0].Top10 == nil ||
		gotTop.Columns[0].Top10.Rank != 2 || gotTop.Columns[0].Top10.FilterVal != "20" {
		t.Fatalf("reloaded top filter = %+v ok=%v", gotTop, ok)
	}
	gotFill, ok := reloaded.AutoFilter(fillID)
	if !ok || len(gotFill.Columns) != 1 || gotFill.Columns[0].ColorFilter == nil ||
		gotFill.Columns[0].ColorFilter.Color != "#FF0000" || gotFill.Columns[0].ColorFilter.FontColor {
		t.Fatalf("reloaded color filter = %+v ok=%v", gotFill, ok)
	}
	gotIconFilter, ok := reloaded.AutoFilter(iconID)
	if !ok || len(gotIconFilter.Columns) != 1 || gotIconFilter.Columns[0].IconFilter == nil ||
		gotIconFilter.Columns[0].IconFilter.IconSet != "3Arrows" || gotIconFilter.Columns[0].IconFilter.IconID != 2 {
		t.Fatalf("reloaded icon filter = %+v ok=%v", gotIconFilter, ok)
	}
	for _, c := range checks {
		res, err := reloaded.EvaluateAutoFilter(c.id)
		if err != nil || !reflect.DeepEqual(res.Rows, c.want) {
			t.Fatalf("reloaded %s rows = %v err=%v, want %v", c.name, res.Rows, err, c.want)
		}
	}
}

func TestTableCalculatedColumnsStyleAndAutoFill(t *testing.T) {
	wb := New()
	wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewString(wb.Intern("Item")))
	wb.SetValue(cell.MakeCoord(0, 0, 1), cell.NewString(wb.Intern("Qty")))
	wb.SetValue(cell.MakeCoord(0, 0, 2), cell.NewString(wb.Intern("Price")))
	wb.SetValue(cell.MakeCoord(0, 0, 3), cell.NewString(wb.Intern("Total")))
	wb.SetValue(cell.MakeCoord(0, 1, 0), cell.NewString(wb.Intern("Apple")))
	wb.SetValue(cell.MakeCoord(0, 1, 1), cell.NewNumber(2))
	wb.SetValue(cell.MakeCoord(0, 1, 2), cell.NewNumber(10))
	wb.SetValue(cell.MakeCoord(0, 2, 0), cell.NewString(wb.Intern("Banana")))
	wb.SetValue(cell.MakeCoord(0, 2, 1), cell.NewNumber(3))
	wb.SetValue(cell.MakeCoord(0, 2, 2), cell.NewNumber(5))

	if err := wb.SetTable(Table{
		Name: "Sales", Sheet: 0, R1: 0, C1: 0, R2: 3, C2: 3,
		HeaderRows: 1,
		Columns:    []string{"Item", "Qty", "Price", "Total"},
		CalculatedColumns: map[string]string{
			"Total": "=[@Qty]*[@Price]",
		},
		Style: TableStyle{Name: "TableStyleMedium2", ShowRowStripes: true},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(cell.MakeCoord(0, 1, 3)); v.Type != cell.TypeNumber || v.Num != 20 {
		t.Fatalf("D2 = %+v, want 20", v)
	}
	if v := wb.Get(cell.MakeCoord(0, 2, 3)); v.Type != cell.TypeNumber || v.Num != 15 {
		t.Fatalf("D3 = %+v, want 15", v)
	}

	if _, err := wb.AppendTableRow("Sales", TableRow{
		"Item": cell.NewString(wb.Intern("Cherry")), "Qty": cell.NewNumber(4), "Price": cell.NewNumber(2.5),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(cell.MakeCoord(0, 4, 3)); v.Type != cell.TypeNumber || v.Num != 10 {
		t.Fatalf("D5 = %+v, want 10", v)
	}
	if _, err := wb.AppendTableRow("Sales", TableRow{
		"Item":  cell.NewString(wb.Intern("Date")),
		"Total": cell.NewNumber(99),
	}); err == nil {
		t.Fatal("AppendTableRow accepted an explicit calculated column value")
	}
	if err := wb.UpdateTableRow("Sales", 1, TableRow{"Total": cell.NewNumber(99)}); err == nil {
		t.Fatal("UpdateTableRow accepted an explicit calculated column value")
	}

	tbl, _ := wb.Table("Sales")
	if tbl.Style.Name != "TableStyleMedium2" || !tbl.Style.ShowRowStripes {
		t.Fatalf("table style = %+v", tbl.Style)
	}
	if tbl.CalculatedColumns["Total"] != "[@Qty]*[@Price]" {
		t.Fatalf("calculated columns = %+v", tbl.CalculatedColumns)
	}
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	gtbl, ok := got.Table("Sales")
	if !ok || gtbl.Style.Name != "TableStyleMedium2" || gtbl.CalculatedColumns["Total"] != "[@Qty]*[@Price]" {
		t.Fatalf("reloaded table = %+v ok=%v", gtbl, ok)
	}
}
