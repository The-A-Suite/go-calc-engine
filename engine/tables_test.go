package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestTableAPI(t *testing.T) {
	wb := New()
	tbl := Table{
		Name:       "Sales",
		Sheet:      0,
		R1:         0,
		C1:         0,
		R2:         3,
		C2:         1,
		HeaderRows: 1,
		Columns:    []string{"Item", "Amount"},
	}
	if err := wb.SetTable(tbl); err != nil {
		t.Fatalf("SetTable: %v", err)
	}
	got, ok := wb.Table("sales")
	if !ok || got.Name != "Sales" || len(got.Columns) != 2 {
		t.Fatalf("Table(sales) = %+v, %v", got, ok)
	}
	if all := wb.Tables(); len(all) != 1 || all[0].Name != "Sales" {
		t.Errorf("Tables() = %+v", all)
	}
	snap := wb.PublishSnapshot()
	if st, ok := snap.Table("SALES"); !ok || st.R2 != 3 {
		t.Errorf("Snapshot.Table = %+v, %v", st, ok)
	}

	bad := []Table{
		{Name: "A1", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 0, Columns: []string{"X"}},
		{Name: "Bad Name", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 0, Columns: []string{"X"}},
		{Name: "MissingSheet", Sheet: 4, R1: 0, C1: 0, R2: 1, C2: 0, Columns: []string{"X"}},
		{Name: "Width", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 1, Columns: []string{"X"}},
		{Name: "Dup", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 1, Columns: []string{"X", "x"}},
		{Name: "EmptyCol", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 0, Columns: []string{" "}},
		{Name: "Tall", Sheet: 0, R1: 0, C1: 0, R2: 0, C2: 0, HeaderRows: 1, TotalsRows: 1, Columns: []string{"X"}},
	}
	for _, b := range bad {
		if err := wb.SetTable(b); err == nil {
			t.Errorf("SetTable(%+v) succeeded, want error", b)
		}
	}

	if !wb.DeleteTable("SALES") || wb.DeleteTable("Sales") {
		t.Error("DeleteTable should report existence")
	}
	if _, ok := wb.Table("Sales"); ok {
		t.Error("deleted table still present")
	}
}

func TestTableStructuralEditsRewriteStructuredRefs(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewString(wb.Intern("Item")))
	mustSetValue(t, wb, at(0, 1), cell.NewString(wb.Intern("Qty")))
	mustSetValue(t, wb, at(0, 2), cell.NewString(wb.Intern("Price")))
	mustSetValue(t, wb, at(0, 3), cell.NewString(wb.Intern("Total")))
	for i, vals := range [][2]float64{{2, 3}, {4, 5}, {6, 7}} {
		row := uint32(i + 1)
		mustSetValue(t, wb, at(row, 0), cell.NewString(wb.Intern("item")))
		mustSetValue(t, wb, at(row, 1), cell.NewNumber(vals[0]))
		mustSetValue(t, wb, at(row, 2), cell.NewNumber(vals[1]))
	}
	if err := wb.SetTable(Table{
		Name:              "Sales",
		Sheet:             0,
		R1:                0,
		C1:                0,
		R2:                3,
		C2:                3,
		HeaderRows:        1,
		Columns:           []string{"Item", "Qty", "Price", "Total"},
		PrimaryKey:        "Item",
		RequiredColumns:   []string{"Qty"},
		ColumnTypes:       map[string]TableColumnType{"Qty": TableColumnNumber, "Price": TableColumnNumber},
		CalculatedColumns: map[string]string{"Total": "[@Qty]*[@Price]"},
	}); err != nil {
		t.Fatalf("SetTable: %v", err)
	}
	mustSetFormula(t, wb, at(0, 5), "=SUM(Sales[Total])")
	mustSetFormula(t, wb, at(1, 5), "=Sales[[#Headers],[Qty]]")
	mustSetFormula(t, wb, at(2, 5), "=SUM(Sales[[#Data],[Qty]:[Price]])")
	mustSetFormula(t, wb, at(3, 5), "=SUM(Sales)")
	if err := wb.SetOpaqueFormula(at(4, 5), "=FOO(~)+SUM(Sales[Qty])", cell.NewNumber(0)); err != nil {
		t.Fatal(err)
	}

	if err := wb.DeleteCols(0, 2, 1); err != nil {
		t.Fatal(err)
	}
	tbl, ok := wb.Table("Sales")
	if !ok || tbl.PrimaryKey != "Item" || len(tbl.RequiredColumns) != 1 || tbl.RequiredColumns[0] != "Qty" {
		t.Fatalf("table metadata after Price delete = %+v, %v", tbl, ok)
	}
	if len(tbl.Columns) != 3 || tbl.Columns[0] != "Item" || tbl.Columns[1] != "Qty" || tbl.Columns[2] != "Total" || tbl.C2 != 2 {
		t.Fatalf("table columns after Price delete = %+v", tbl)
	}
	if _, exists := tbl.ColumnTypes["Price"]; exists {
		t.Fatalf("deleted column type retained: %+v", tbl.ColumnTypes)
	}
	if got := tbl.CalculatedColumns["Total"]; got != "[@Qty]*#REF!" {
		t.Fatalf("calculated column after Price delete = %q", got)
	}
	if txt, _ := wb.FormulaText(at(1, 2)); txt != "[@Qty]*#REF!" {
		t.Fatalf("table cell formula after Price delete = %q", txt)
	}
	if txt, _ := wb.FormulaText(at(0, 4)); txt != "=SUM(Sales[Total])" {
		t.Fatalf("surviving column formula = %q", txt)
	}
	if txt, _ := wb.FormulaText(at(1, 4)); txt != "=Sales[[#Headers],[Qty]]" {
		t.Fatalf("header formula = %q", txt)
	}
	if txt, _ := wb.FormulaText(at(2, 4)); txt != "=SUM(#REF!)" {
		t.Fatalf("deleted column range formula = %q", txt)
	}
	if txt, _ := wb.FormulaText(at(3, 4)); txt != "=SUM(Sales)" {
		t.Fatalf("whole table formula = %q", txt)
	}
	if txt, _ := wb.FormulaText(at(4, 4)); txt != "=FOO(~)+SUM(Sales[Qty])" {
		t.Fatalf("opaque table formula before Qty delete = %q", txt)
	}

	if err := wb.DeleteCols(0, 1, 1); err != nil {
		t.Fatal(err)
	}
	tbl, _ = wb.Table("Sales")
	if len(tbl.Columns) != 2 || tbl.Columns[0] != "Item" || tbl.Columns[1] != "Total" || len(tbl.RequiredColumns) != 0 || len(tbl.ColumnTypes) != 0 {
		t.Fatalf("table metadata after Qty delete = %+v", tbl)
	}
	if got := tbl.CalculatedColumns["Total"]; got != "#REF!*#REF!" {
		t.Fatalf("calculated column after Qty delete = %q", got)
	}
	if txt, _ := wb.FormulaText(at(1, 3)); txt != "=#REF!" {
		t.Fatalf("deleted header formula = %q", txt)
	}
	if txt, _ := wb.FormulaText(at(4, 3)); txt != "=FOO(~)+SUM(#REF!)" {
		t.Fatalf("opaque table formula after Qty delete = %q", txt)
	}
}

func TestTableColumnInsertAndDeleteTable(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewString(wb.Intern("Item")))
	mustSetValue(t, wb, at(0, 1), cell.NewString(wb.Intern("Qty")))
	mustSetValue(t, wb, at(0, 2), cell.NewString(wb.Intern("Price")))
	if err := wb.SetTable(Table{
		Name: "Sales", Sheet: 0, R1: 0, C1: 0, R2: 3, C2: 2, HeaderRows: 1,
		Columns: []string{"Item", "Qty", "Price"},
	}); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, at(4, 5), "=SUM(Sales[Qty])")
	mustSetFormula(t, wb, at(5, 5), "=SUM(Sales)")

	if err := wb.InsertCols(0, 2, 1); err != nil {
		t.Fatal(err)
	}
	tbl, _ := wb.Table("Sales")
	if tbl.C2 != 3 || len(tbl.Columns) != 4 || tbl.Columns[2] != "Column1" || tbl.Columns[3] != "Price" {
		t.Fatalf("table columns after insert = %+v", tbl)
	}
	if txt, _ := wb.FormulaText(at(4, 6)); txt != "=SUM(Sales[Qty])" {
		t.Fatalf("formula after column insert = %q", txt)
	}

	if err := wb.DeleteCols(0, 0, 5); err != nil {
		t.Fatal(err)
	}
	if _, ok := wb.Table("Sales"); ok {
		t.Fatal("table should be removed when all columns are deleted")
	}
	if txt, _ := wb.FormulaText(at(4, 1)); txt != "=SUM(#REF!)" {
		t.Fatalf("structured ref to deleted table = %q", txt)
	}
	if txt, _ := wb.FormulaText(at(5, 1)); txt != "=SUM(#REF!)" {
		t.Fatalf("bare table ref to deleted table = %q", txt)
	}
}

func TestDeleteRowsRemovesTableAndRewritesRefs(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewString(wb.Intern("Item")))
	mustSetValue(t, wb, at(0, 1), cell.NewString(wb.Intern("Price")))
	if err := wb.SetTable(Table{
		Name: "Sales", Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 1, HeaderRows: 1,
		Columns: []string{"Item", "Price"},
	}); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, at(4, 4), "=SUM(Sales[Price])")
	mustSetFormula(t, wb, at(5, 4), "=SUM(Sales)")
	if err := wb.DeleteRows(0, 0, 3); err != nil {
		t.Fatal(err)
	}
	if _, ok := wb.Table("Sales"); ok {
		t.Fatal("table should be removed when all rows are deleted")
	}
	if txt, _ := wb.FormulaText(at(1, 4)); txt != "=SUM(#REF!)" {
		t.Fatalf("structured ref after row delete = %q", txt)
	}
	if txt, _ := wb.FormulaText(at(2, 4)); txt != "=SUM(#REF!)" {
		t.Fatalf("bare table ref after row delete = %q", txt)
	}
}

func TestStructuredReferencesWorkbook(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewString(wb.Intern("Item")))
	mustSetValue(t, wb, at(0, 1), cell.NewString(wb.Intern("Qty")))
	mustSetValue(t, wb, at(0, 2), cell.NewString(wb.Intern("Price")))
	mustSetValue(t, wb, at(0, 3), cell.NewString(wb.Intern("Total")))

	rows := [][3]float64{{2, 3}, {4, 5}, {6, 7}}
	for i, r := range rows {
		row := uint32(i + 1)
		mustSetValue(t, wb, at(row, 0), cell.NewString(wb.Intern("item")))
		mustSetValue(t, wb, at(row, 1), cell.NewNumber(r[0]))
		mustSetValue(t, wb, at(row, 2), cell.NewNumber(r[1]))
	}
	if err := wb.SetTable(Table{
		Name:       "Sales",
		Sheet:      0,
		R1:         0,
		C1:         0,
		R2:         3,
		C2:         3,
		HeaderRows: 1,
		Columns:    []string{"Item", "Qty", "Price", "Total"},
	}); err != nil {
		t.Fatalf("SetTable: %v", err)
	}

	// Table column formulas use implicit/this-row references to other columns.
	for row := uint32(1); row <= 3; row++ {
		mustSetFormula(t, wb, at(row, 3), "=[@Qty]*[@Price]")
	}
	mustSetFormula(t, wb, at(0, 5), "=SUM(Sales[Total])")
	mustSetFormula(t, wb, at(1, 5), "=Sales[[#Headers],[Price]]")
	mustSetFormula(t, wb, at(2, 5), "=SUM(Sales)")
	mustSetFormula(t, wb, at(3, 5), "=SUM(Sales[[#Data],[Qty]:[Price]])")
	mustSetFormula(t, wb, at(4, 5), "=[@Qty]") // outside any table
	if err := wb.SetName(DefinedName{Name: "Grand", Sheet: -1, Formula: "SUM(Sales[Total])"}); err != nil {
		t.Fatalf("SetName: %v", err)
	}
	mustSetFormula(t, wb, at(5, 5), "=Grand")

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(1, 3), 6)
	wantNumber(t, wb, at(2, 3), 20)
	wantNumber(t, wb, at(3, 3), 42)
	wantNumber(t, wb, at(0, 5), 68)
	if v := wb.Get(at(1, 5)); v.Type != cell.TypeString || wb.String(v.Handle) != "Price" {
		t.Errorf("F2 = %+v, want \"Price\"", v)
	}
	wantNumber(t, wb, at(2, 5), 95) // Qty + Price + Total data bodies
	wantNumber(t, wb, at(3, 5), 27)
	if v := wb.Get(at(4, 5)); v.Type != cell.TypeError || v.Err != cell.ErrName {
		t.Errorf("F5 = %+v, want #NAME?", v)
	}
	wantNumber(t, wb, at(5, 5), 68)

	snap := wb.PublishSnapshot()
	if got, ok := snap.Table("Sales"); !ok || got.Name != "Sales" {
		t.Errorf("snapshot table = %+v, %v", got, ok)
	}
	if formula, ok := snap.FormulaText(at(1, 3)); !ok || formula != "=[@Qty]*[@Price]" {
		t.Errorf("table formula round-trip = %q, %v", formula, ok)
	}
}
