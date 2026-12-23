package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestPivotLayoutEditing(t *testing.T) {
	wb := New()
	str := func(s string) cell.CellValue { return cell.NewString(wb.Intern(s)) }
	recs := []PivotRecord{
		{"Region": str("East"), "Product": str("Widget"), "Sales": cell.NewNumber(100), "Units": cell.NewNumber(2)},
		{"Region": str("East"), "Product": str("Gadget"), "Sales": cell.NewNumber(50), "Units": cell.NewNumber(1)},
		{"Region": str("West"), "Product": str("Widget"), "Sales": cell.NewNumber(200), "Units": cell.NewNumber(4)},
	}
	if err := wb.SetPivotTable(PivotTable{
		Name: "Pivot1", Sheet: 0, R1: 2, C1: 0, R2: 6, C2: 2,
		Fields:     []string{"Region", "Product", "Sales", "Units"},
		RowFields:  []string{"Region"},
		ColFields:  []string{"Product"},
		DataFields: []PivotDataField{{Name: "Sum of Sales", Field: "Sales", Aggregation: "sum"}},
		Records:    recs,
	}); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, at(9, 0), `=GETPIVOTDATA("Avg Sales",$A$3,"Region","East")`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(9, 0)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("unknown data field before layout edit = %+v, want #REF!", v)
	}

	updated, err := wb.SetPivotLayout("pivot1", PivotLayout{
		RowFields: []string{"product"},
		ColFields: []string{"region"},
		DataFields: []PivotDataField{
			{Name: "Avg Sales", Field: "sales", Aggregation: "average"},
			{Field: "SALES", Aggregation: "sum"},
		},
	})
	if err != nil {
		t.Fatalf("SetPivotLayout: %v", err)
	}
	if len(updated.RowFields) != 1 || updated.RowFields[0] != "Product" ||
		len(updated.ColFields) != 1 || updated.ColFields[0] != "Region" ||
		len(updated.DataFields) != 2 ||
		updated.DataFields[0].Field != "Sales" || updated.DataFields[0].Name != "Avg Sales" ||
		updated.DataFields[1].Field != "Sales" || updated.DataFields[1].Name != "Sales" ||
		updated.DataFields[1].Aggregation != "sum" {
		t.Fatalf("updated pivot layout = %+v", updated)
	}
	if len(updated.Records) != 3 {
		t.Fatalf("layout edit replaced records: %+v", updated.Records)
	}
	if sp, ok := wb.PublishSnapshot().PivotTable("pivot1"); !ok ||
		len(sp.RowFields) != 1 || sp.RowFields[0] != "Product" ||
		len(sp.ColFields) != 1 || sp.ColFields[0] != "Region" {
		t.Fatalf("snapshot pivot after layout edit = %+v ok=%v", sp, ok)
	}

	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(9, 0), 75)
	grid, err := wb.PivotGrid("Pivot1")
	if err != nil {
		t.Fatal(err)
	}
	if len(grid.RowKeys) != 2 || grid.RowKeys[0][0] != "Gadget" || grid.RowKeys[1][0] != "Widget" ||
		len(grid.ColKeys) != 2 || grid.ColKeys[0][0] != "East" || grid.ColKeys[1][0] != "West" {
		t.Fatalf("grid keys rows=%v cols=%v", grid.RowKeys, grid.ColKeys)
	}
	if grid.Values[0][0][0].Num != 50 || grid.Values[1][1][1].Num != 200 {
		t.Fatalf("grid values after layout edit = %+v", grid.Values)
	}

	if !wb.Undo() {
		t.Fatal("Undo SetPivotLayout failed")
	}
	old, ok := wb.PivotTable("Pivot1")
	if !ok || len(old.RowFields) != 1 || old.RowFields[0] != "Region" ||
		len(old.ColFields) != 1 || old.ColFields[0] != "Product" ||
		len(old.DataFields) != 1 || old.DataFields[0].Name != "Sum of Sales" {
		t.Fatalf("pivot after undo = %+v ok=%v", old, ok)
	}
	if v := wb.Get(at(9, 0)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("formula after undo = %+v, want #REF!", v)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(9, 0)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("recalculated formula after undo = %+v, want #REF!", v)
	}
	if !wb.Redo() {
		t.Fatal("Redo SetPivotLayout failed")
	}
	if p, _ := wb.PivotTable("Pivot1"); len(p.RowFields) != 1 || p.RowFields[0] != "Product" {
		t.Fatalf("pivot after redo = %+v", p)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(9, 0), 75)

	badLayouts := []struct {
		name   string
		layout PivotLayout
	}{
		{"unknown row", PivotLayout{RowFields: []string{"Nope"}, DataFields: []PivotDataField{{Field: "Sales"}}}},
		{"unknown column", PivotLayout{ColFields: []string{"Nope"}, DataFields: []PivotDataField{{Field: "Sales"}}}},
		{"duplicate row", PivotLayout{RowFields: []string{"Region", "region"}, DataFields: []PivotDataField{{Field: "Sales"}}}},
		{"row and column", PivotLayout{RowFields: []string{"Region"}, ColFields: []string{"region"}, DataFields: []PivotDataField{{Field: "Sales"}}}},
		{"unknown data", PivotLayout{DataFields: []PivotDataField{{Field: "Nope"}}}},
		{"empty data", PivotLayout{RowFields: []string{"Region"}}},
		{"missing data source", PivotLayout{DataFields: []PivotDataField{{Name: "Blank"}}}},
	}
	for _, tc := range badLayouts {
		if _, err := wb.SetPivotLayout("Pivot1", tc.layout); err == nil {
			t.Fatalf("%s layout edit succeeded, want error", tc.name)
		}
	}
	if p, _ := wb.PivotTable("Pivot1"); len(p.RowFields) != 1 || p.RowFields[0] != "Product" ||
		len(p.ColFields) != 1 || p.ColFields[0] != "Region" || len(p.DataFields) != 2 {
		t.Fatalf("failed layout edit modified pivot: %+v", p)
	}
	if _, err := wb.SetPivotLayout("Missing", PivotLayout{DataFields: []PivotDataField{{Field: "Sales"}}}); err == nil {
		t.Fatal("SetPivotLayout on missing pivot succeeded")
	}
}

func TestGetPivotDataUsesCachedRecordsNotRenderedCells(t *testing.T) {
	wb := New()
	str := func(s string) cell.CellValue { return cell.NewString(wb.Intern(s)) }
	// Source A1:C4: headers Region, Product, Sales.
	mustSetValue(t, wb, at(0, 0), str("Region"))
	mustSetValue(t, wb, at(0, 1), str("Product"))
	mustSetValue(t, wb, at(0, 2), str("Sales"))
	mustSetValue(t, wb, at(1, 0), str("East"))
	mustSetValue(t, wb, at(1, 1), str("Widget"))
	mustSetValue(t, wb, at(1, 2), cell.NewNumber(100))
	mustSetValue(t, wb, at(2, 0), str("East"))
	mustSetValue(t, wb, at(2, 1), str("Gadget"))
	mustSetValue(t, wb, at(2, 2), cell.NewNumber(50))
	mustSetValue(t, wb, at(3, 0), str("West"))
	mustSetValue(t, wb, at(3, 1), str("Widget"))
	mustSetValue(t, wb, at(3, 2), cell.NewNumber(200))
	if err := wb.SetPivotTable(PivotTable{
		Name: "Pivot1", Sheet: 0, R1: 5, C1: 0, R2: 10, C2: 2,
		RowFields:        []string{"Region"},
		ColFields:        []string{"Product"},
		DataFields:       []PivotDataField{{Name: "Sales", Field: "Sales", Aggregation: "sum"}, {Name: "Tax", Field: "Tax", Aggregation: "sum"}},
		Source:           &PivotSource{Sheet: 0, R1: 0, C1: 0, R2: 3, C2: 2, HasHeader: true},
		CalculatedFields: []PivotCalculatedField{{Name: "Tax", Formula: "=Sales*0.1"}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.RefreshPivot("Pivot1"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.RenderPivot("Pivot1", MaterializeOptions{}); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, at(20, 0), `=GETPIVOTDATA("Sales",$A$6,"Region","East","Product","Widget")`)
	mustSetFormula(t, wb, at(20, 1), `=GETPIVOTDATA("Sales",$A$6,"Region","East")`)
	mustSetFormula(t, wb, at(20, 2), `=GETPIVOTDATA("Tax",$A$6,"Region","West","Product","Widget")`)
	mustSetFormula(t, wb, at(20, 3), `=GETPIVOTDATA("Sales",$A$6,"Region","West","Product","Gadget")`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(20, 0), 100)
	wantNumber(t, wb, at(20, 1), 150) // filter total not present as a rendered grid cell
	wantNumber(t, wb, at(20, 2), 20)  // calculated field from refreshed records
	if v := wb.Get(at(20, 3)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("unmatched pivot filter = %+v, want #REF!", v)
	}
	wantNumber(t, wb, at(7, 2), 100) // rendered East/Widget Sales cell matches records

	// Changing the source does not affect GETPIVOTDATA until RefreshPivot,
	// and a refresh updates GETPIVOTDATA immediately even while rendered cells
	// remain stale until the next RenderPivot.
	mustSetValue(t, wb, at(1, 2), cell.NewNumber(250))
	if _, err := wb.RefreshPivot("Pivot1"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(20, 0), 250)
	wantNumber(t, wb, at(20, 1), 300)
	wantNumber(t, wb, at(7, 2), 100) // rendered cell still stale
	if _, err := wb.RenderPivot("Pivot1", MaterializeOptions{}); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(7, 2), 250)

	// Editing a rendered pivot output cell does not change model records.
	mustSetValue(t, wb, at(7, 2), cell.NewNumber(999))
	mustSetFormula(t, wb, at(20, 0), `=GETPIVOTDATA("Sales",$A$6,"Region","East","Product","Widget")`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(20, 0), 250)
	if _, err := wb.RenderPivot("Pivot1", MaterializeOptions{}); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(7, 2), 250)
}

func TestGetPivotDataWorkbook(t *testing.T) {
	wb := New()
	str := func(s string) cell.CellValue { return cell.NewString(wb.Intern(s)) }
	recs := []PivotRecord{
		{"Region": str("East"), "Product": str("Widget"), "Sales": cell.NewNumber(100), "Units": cell.NewNumber(2)},
		{"Region": str("East"), "Product": str("Gadget"), "Sales": cell.NewNumber(50), "Units": cell.NewNumber(1)},
		{"Region": str("West"), "Product": str("Widget"), "Sales": cell.NewNumber(200), "Units": cell.NewNumber(4)},
	}
	if err := wb.SetPivotTable(PivotTable{
		Name:  "Pivot1",
		Sheet: 0,
		R1:    2, C1: 0, R2: 6, C2: 2,
		Fields:    []string{"Region", "Product", "Sales", "Units"},
		RowFields: []string{"Region"},
		ColFields: []string{"Product"},
		DataFields: []PivotDataField{
			{Name: "Sum of Sales", Field: "Sales", Aggregation: "sum"},
			{Name: "Avg Units", Field: "Units", Aggregation: "average"},
			{Name: "Count", Field: "Region", Aggregation: "count"},
			{Name: "Count Units", Field: "Units", Aggregation: "countNums"},
		},
		Records: recs,
	}); err != nil {
		t.Fatal(err)
	}
	formulas := []struct {
		cell cell.Coord
		text string
	}{
		{at(9, 0), `=GETPIVOTDATA("Sum of Sales",$A$3)`},
		{at(9, 1), `=GETPIVOTDATA("Sum of Sales",$A$3,"Region","East")`},
		{at(9, 2), `=GETPIVOTDATA("Sum of Sales",$A$3,"Region","East","Product","Widget")`},
		{at(9, 3), `=GETPIVOTDATA("Sum of Sales",$A$3,"Region","(All)")`},
		{at(9, 4), `=GETPIVOTDATA("Sum of Sales",$A$3,"Region","Nope")`},
		{at(9, 5), `=GETPIVOTDATA("Avg Units",$A$3,"Region","West")`},
		{at(9, 6), `=GETPIVOTDATA("Count",$A$3,"Region","East")`},
		{at(9, 7), `=GETPIVOTDATA("Count Units",$A$3,"Region","East")`},
		{at(9, 8), `=GETPIVOTDATA("Unknown",$A$3)`},
		{at(9, 9), `=GETPIVOTDATA("Sum of Sales","Pivot1","Region","West")`},
		{at(9, 10), `=GETPIVOTDATA("Sales",$A$3)`},
	}
	for _, f := range formulas {
		mustSetFormula(t, wb, f.cell, f.text)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(9, 0), 350)
	wantNumber(t, wb, at(9, 1), 150)
	wantNumber(t, wb, at(9, 2), 100)
	wantNumber(t, wb, at(9, 3), 350)
	if v := wb.Get(at(9, 4)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("unknown item = %+v, want #REF!", v)
	}
	wantNumber(t, wb, at(9, 5), 4)
	wantNumber(t, wb, at(9, 6), 2)
	wantNumber(t, wb, at(9, 7), 2)
	if v := wb.Get(at(9, 8)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("unknown data field = %+v, want #REF!", v)
	}
	wantNumber(t, wb, at(9, 9), 200)
	wantNumber(t, wb, at(9, 10), 350) // source field name accepted
	if got := wb.PivotTables(); len(got) != 1 || got[0].Name != "Pivot1" {
		t.Fatalf("PivotTables = %+v", got)
	}
	snap := wb.PublishSnapshot()
	if len(snap.Pivots) != 1 {
		t.Fatalf("snapshot pivots = %+v", snap.Pivots)
	}
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, reloaded, at(9, 1), 150)
	if piv, ok := reloaded.PivotTable("pivot1"); !ok || len(piv.Records) != 3 {
		t.Fatalf("calcbin pivot = %+v ok=%v", piv, ok)
	}
	if !wb.DeletePivotTable("pivot1") {
		t.Fatal("DeletePivotTable returned false")
	}
	if _, ok := wb.PivotTable("Pivot1"); ok {
		t.Fatal("pivot table still present after delete")
	}
}
