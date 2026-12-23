package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestFilterViews(t *testing.T) {
	wb := New()
	setText := func(r, c uint32, s string) {
		t.Helper()
		if err := wb.SetValue(at(r, c), cell.NewString(wb.Intern(s))); err != nil {
			t.Fatal(err)
		}
	}
	setText(0, 0, "Name")
	setText(0, 1, "Score")
	setText(0, 2, "Region")
	rows := [][3]interface{}{
		{"Alice", 20.0, "East"},
		{"Bob", 10.0, "West"},
		{"Alice", 30.0, "East"},
		{"Carol", 40.0, "West"},
	}
	for i, row := range rows {
		r := uint32(i + 1)
		setText(r, 0, row[0].(string))
		_ = wb.SetValue(at(r, 1), cell.NewNumber(row[1].(float64)))
		setText(r, 2, row[2].(string))
	}

	id, err := wb.SetFilterView(FilterView{
		Name: "EastOnly", Sheet: 0,
		R1: 0, C1: 0, R2: 4, C2: 2, HasHeader: true,
		Conditions: []FilterCondition{{Column: 2, Operator: FilterEqual, Value: "East"}},
	})
	if err != nil {
		t.Fatalf("SetFilterView: %v", err)
	}
	res, err := wb.EvaluateFilterView(id)
	if err != nil {
		t.Fatalf("EvaluateFilterView: %v", err)
	}
	if !res.HasHeader || res.HeaderRow != 0 || len(res.Rows) != 2 || res.Rows[0] != 1 || res.Rows[1] != 3 ||
		len(res.HiddenRows) != 2 || res.HiddenRows[0] != 2 || res.HiddenRows[1] != 4 {
		t.Fatalf("filter result = %+v", res)
	}

	// Multiple conditions plus descending sort.
	id2, err := wb.SetFilterView(FilterView{
		Name: "HighScores", Sheet: 0,
		R1: 0, C1: 0, R2: 4, C2: 2, HasHeader: true,
		Conditions: []FilterCondition{
			{Column: 1, Operator: FilterGreaterThanOrEqual, Value: "20"},
			{Column: 0, Operator: FilterContains, Value: "ali"},
		},
		SortKeys: []SortKey{{Col: 1, Descending: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err = wb.EvaluateFilterView(id2)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 2 || res.Rows[0] != 3 || res.Rows[1] != 1 {
		t.Fatalf("sorted filtered rows = %+v", res.Rows)
	}

	// Custom formula filter relative to the first data row: Score >= 30.
	id3, err := wb.SetFilterView(FilterView{
		Name: "Custom", Sheet: 0,
		R1: 0, C1: 0, R2: 4, C2: 2, HasHeader: true,
		Conditions: []FilterCondition{{Column: 0, Operator: FilterCustom, Formula: "=B2>=30"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err = wb.EvaluateFilterView(id3)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 2 || res.Rows[0] != 3 || res.Rows[1] != 4 {
		t.Fatalf("custom filtered rows = %+v", res.Rows)
	}

	// Snapshot parity.
	snap := wb.PublishSnapshot()
	sres, err := snap.EvaluateFilterView(id3)
	if err != nil {
		t.Fatal(err)
	}
	if len(sres.Rows) != 2 || sres.Rows[0] != 3 || sres.Rows[1] != 4 {
		t.Fatalf("snapshot filtered rows = %+v", sres.Rows)
	}
	if len(snap.FilterViews) != 3 {
		t.Fatalf("snapshot FilterViews = %+v", snap.FilterViews)
	}

	// Table-scoped filter view.
	if err := wb.SetTable(Table{
		Name: "Sales", Sheet: 0,
		R1: 0, C1: 0, R2: 4, C2: 2, HeaderRows: 1,
		Columns: []string{"Name", "Score", "Region"},
	}); err != nil {
		t.Fatal(err)
	}
	id4, err := wb.SetFilterView(FilterView{
		Name: "TableEast", Sheet: 0, Table: "Sales",
		Conditions: []FilterCondition{{Column: 2, Operator: FilterEqual, Value: "East"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err = wb.EvaluateFilterView(id4)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 2 || res.Rows[0] != 1 || res.Rows[1] != 3 {
		t.Fatalf("table filter rows = %+v", res.Rows)
	}

	// calcbin round-trip and undo.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.FilterViews()) != 4 {
		t.Fatalf("reloaded filter views = %+v", reloaded.FilterViews())
	}
	rres, err := reloaded.EvaluateFilterView(id2)
	if err != nil || len(rres.Rows) != 2 || rres.Rows[0] != 3 {
		t.Fatalf("reloaded filter result = %+v err=%v", rres, err)
	}
	if !wb.DeleteFilterView(id) || wb.DeleteFilterView(id) {
		t.Fatal("DeleteFilterView existence mismatch")
	}
	if !wb.Undo() {
		t.Fatal("undo DeleteFilterView failed")
	}
	if _, ok := wb.FilterView(id); !ok {
		t.Fatal("filter view missing after undo")
	}
}

func TestPivotRefreshAndGrid(t *testing.T) {
	wb := New()
	setText := func(r, c uint32, s string) {
		t.Helper()
		if err := wb.SetValue(at(r, c), cell.NewString(wb.Intern(s))); err != nil {
			t.Fatal(err)
		}
	}
	// Source A1:C5: headers Region, Product, Sales.
	setText(0, 0, "Region")
	setText(0, 1, "Product")
	setText(0, 2, "Sales")
	data := []struct {
		region, product string
		sales           float64
	}{
		{"East", "Widget", 100},
		{"East", "Gadget", 50},
		{"West", "Widget", 200},
		{"West", "Gadget", 20},
	}
	for i, row := range data {
		r := uint32(i + 1)
		setText(r, 0, row.region)
		setText(r, 1, row.product)
		_ = wb.SetValue(at(r, 2), cell.NewNumber(row.sales))
	}

	if err := wb.SetPivotTable(PivotTable{
		Name:  "Pivot1",
		Sheet: 0,
		R1:    6, C1: 0, R2: 9, C2: 3,
		RowFields: []string{"Region"},
		ColFields: []string{"Product"},
		DataFields: []PivotDataField{
			{Name: "Sum of Sales", Field: "Sales", Aggregation: "sum"},
			{Name: "Count", Field: "Region", Aggregation: "count"},
			{Name: "Sum of Tax", Field: "Tax", Aggregation: "sum"},
		},
		Source: &PivotSource{
			Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 2, HasHeader: true,
		},
		CalculatedFields: []PivotCalculatedField{
			{Name: "Tax", Formula: "=Sales*0.1"},
		},
	}); err != nil {
		t.Fatalf("SetPivotTable: %v", err)
	}
	refreshed, err := wb.RefreshPivot("Pivot1")
	if err != nil {
		t.Fatalf("RefreshPivot: %v", err)
	}
	if len(refreshed.Records) != 4 {
		t.Fatalf("pivot records = %+v", refreshed.Records)
	}
	wantFields := []string{"Region", "Product", "Sales", "Tax"}
	if len(refreshed.Fields) != len(wantFields) {
		t.Fatalf("pivot fields = %+v", refreshed.Fields)
	}
	for i, f := range wantFields {
		if refreshed.Fields[i] != f {
			t.Fatalf("pivot fields = %+v", refreshed.Fields)
		}
	}

	// GETPIVOTDATA reflects refreshed records and calculated fields.
	_ = wb.SetFormula(at(11, 0), `=GETPIVOTDATA("Sum of Sales",$A$7,"Region","East")`)
	_ = wb.SetFormula(at(11, 1), `=GETPIVOTDATA("Sum of Tax",$A$7,"Region","West")`)
	_ = wb.SetFormula(at(11, 2), `=GETPIVOTDATA("Count",$A$7,"Region","East")`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if wb.Get(at(11, 0)).Num != 150 || wb.Get(at(11, 1)).Num != 22 || wb.Get(at(11, 2)).Num != 2 {
		t.Fatalf("GETPIVOTDATA = %v %v %v", wb.Get(at(11, 0)).Num, wb.Get(at(11, 1)).Num, wb.Get(at(11, 2)).Num)
	}

	grid, err := wb.PivotGrid("Pivot1")
	if err != nil {
		t.Fatalf("PivotGrid: %v", err)
	}
	if len(grid.RowKeys) != 2 || len(grid.ColKeys) != 2 || len(grid.Values) != 3 {
		t.Fatalf("grid shape rows=%v cols=%v values=%d", grid.RowKeys, grid.ColKeys, len(grid.Values))
	}
	if grid.RowKeys[0][0] != "East" || grid.RowKeys[1][0] != "West" {
		t.Fatalf("row keys = %v", grid.RowKeys)
	}
	if grid.ColKeys[0][0] != "Gadget" || grid.ColKeys[1][0] != "Widget" {
		t.Fatalf("col keys = %v", grid.ColKeys)
	}
	// Sum of Sales: [East][Gadget]=50, [East][Widget]=100, [West][Gadget]=20, [West][Widget]=200.
	if grid.Values[0][0][0].Num != 50 || grid.Values[0][0][1].Num != 100 ||
		grid.Values[0][1][0].Num != 20 || grid.Values[0][1][1].Num != 200 {
		t.Fatalf("sales grid = %+v", grid.Values[0])
	}
	// Sum of Tax: East 15, West 22.
	if grid.Values[2][0][0].Num != 5 || grid.Values[2][0][1].Num != 10 ||
		grid.Values[2][1][0].Num != 2 || grid.Values[2][1][1].Num != 20 {
		t.Fatalf("tax grid = %+v", grid.Values[2])
	}
	// Snapshot grid parity.
	sgrid, err := wb.PublishSnapshot().PivotGrid("pivot1")
	if err != nil || sgrid.Values[0][1][1].Num != 200 {
		t.Fatalf("snapshot grid = %+v err=%v", sgrid, err)
	}

	// RefreshPivots refreshes all sourced pivots and updates records.
	_ = wb.SetValue(at(1, 2), cell.NewNumber(250)) // East Widget 250
	n, err := wb.RefreshPivots()
	if err != nil || n != 1 {
		t.Fatalf("RefreshPivots = %d, %v", n, err)
	}
	grid, _ = wb.PivotGrid("Pivot1")
	if grid.Values[0][0][1].Num != 250 {
		t.Fatalf("refreshed grid sales = %+v", grid.Values[0])
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if wb.Get(at(11, 0)).Num != 300 {
		t.Fatalf("GETPIVOTDATA after refresh = %v", wb.Get(at(11, 0)).Num)
	}

	// calcbin round-trip preserves source, calculated fields, and records.
	dataBin, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(dataBin)
	if err != nil {
		t.Fatal(err)
	}
	rp, ok := reloaded.PivotTable("pivot1")
	if !ok || rp.Source == nil || len(rp.CalculatedFields) != 1 {
		t.Fatalf("reloaded pivot source/calc = %+v ok=%v", rp, ok)
	}
	if _, err := reloaded.RefreshPivot("Pivot1"); err != nil {
		t.Fatalf("reloaded RefreshPivot: %v", err)
	}
	rgrid, err := reloaded.PivotGrid("Pivot1")
	if err != nil || rgrid.Values[0][0][1].Num != 250 {
		t.Fatalf("reloaded grid = %+v err=%v", rgrid, err)
	}
}
