package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/columnar"
)

func TestSnapshotColumnarTable(t *testing.T) {
	wb := New()
	set := func(c cell.Coord, v cell.CellValue) {
		t.Helper()
		if err := wb.SetValue(c, v); err != nil {
			t.Fatal(err)
		}
	}
	// Columns A: Amount (number + empty), B: Region (string),
	// C: Active (bool), D: Note (mixed error/number/string).
	set(cell.MakeCoord(0, 0, 0), cell.NewNumber(10))
	set(cell.MakeCoord(0, 1, 0), cell.NewNumber(20))
	set(cell.MakeCoord(0, 0, 1), cell.NewString(wb.Intern("East")))
	set(cell.MakeCoord(0, 1, 1), cell.NewString(wb.Intern("West")))
	set(cell.MakeCoord(0, 2, 1), cell.NewString(wb.Intern("East")))
	set(cell.MakeCoord(0, 0, 2), cell.NewBool(true))
	set(cell.MakeCoord(0, 1, 2), cell.NewBool(false))
	set(cell.MakeCoord(0, 2, 2), cell.NewBool(true))
	set(cell.MakeCoord(0, 0, 3), cell.NewError(cell.ErrDiv0))
	set(cell.MakeCoord(0, 1, 3), cell.NewNumber(5))
	if err := wb.SetFormula(cell.MakeCoord(0, 2, 3), `="x"`); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	snap := wb.PublishSnapshot()

	headers := []string{"Amount", "Region", "Active", "Note"}
	tbl, err := snap.ColumnarTable(0, 0, 0, 2, 3, headers)
	if err != nil {
		t.Fatalf("ColumnarTable: %v", err)
	}
	if tbl.Len() != 3 || tbl.NumColumns() != 4 || tbl.Name() != "Sheet1" {
		t.Fatalf("table metadata = %+v", tbl)
	}
	amount, _ := tbl.Column("Amount")
	if amount.Kind() != columnar.KindNumber || amount.Len() != 3 || amount.NullCount() != 1 {
		t.Errorf("Amount column = %+v", amount)
	}
	if v, ok := amount.Number(0); !ok || v != 10 {
		t.Errorf("Amount[0] = %v,%v", v, ok)
	}
	if _, ok := amount.Number(2); ok {
		t.Errorf("Amount[2] should be null")
	}
	region, _ := tbl.Column("Region")
	if region.Kind() != columnar.KindString {
		t.Errorf("Region kind = %v", region.Kind())
	}
	if v, _ := region.String(2); v != "East" {
		t.Errorf("Region[2] = %q", v)
	}
	active, _ := tbl.Column("Active")
	if active.Kind() != columnar.KindBool {
		t.Errorf("Active kind = %v", active.Kind())
	}
	if v, ok := active.Bool(1); !ok || v {
		t.Errorf("Active[1] = %v,%v", v, ok)
	}
	note, _ := tbl.Column("Note")
	if note.Kind() != columnar.KindString {
		t.Errorf("Note kind = %v, want string for mixed column", note.Kind())
	}
	if v, _ := note.String(0); v != "#DIV/0!" {
		t.Errorf("Note[0] = %q", v)
	}
	if v, _ := note.String(1); v != "5" {
		t.Errorf("Note[1] = %q", v)
	}
	if v, _ := note.String(2); v != "x" {
		t.Errorf("Note[2] = %q", v)
	}

	// Default headers use column letters.
	def, err := snap.ColumnarTable(0, 0, 0, 1, 1, nil)
	if err != nil {
		t.Fatalf("default headers: %v", err)
	}
	if got := def.Names(); len(got) != 2 || got[0] != "A" || got[1] != "B" {
		t.Errorf("default names = %v", got)
	}

	if _, err := snap.ColumnarTable(0, 0, 0, 1, 1, []string{"OnlyOne"}); err == nil {
		t.Error("header count mismatch should fail")
	}
	if _, err := snap.ColumnarTable(0, 0, 0, 1, 1, []string{"Dup", "Dup"}); err == nil {
		t.Error("duplicate headers should fail")
	}
	if _, err := snap.ColumnarTable(1, 0, 0, 1, 1, nil); err == nil {
		t.Error("missing sheet should fail")
	}
	if _, err := snap.ColumnarTable(0, 2, 0, 1, 1, nil); err == nil {
		t.Error("inverted range should fail")
	}
}

func mustColumnarSales(t *testing.T, amount1, amount2 float64) *columnar.Table {
	t.Helper()
	region := columnar.NewStringBuilder("Region")
	region.AppendString("East")
	region.AppendString("West")
	region.AppendString("East")
	amount := columnar.NewNumberBuilder("Amount")
	amount.AppendNumber(amount1)
	amount.AppendNull()
	amount.AppendNumber(amount2)
	active := columnar.NewBoolBuilder("Active")
	active.AppendBool(true)
	active.AppendBool(false)
	active.AppendBool(true)
	tbl, err := columnar.NewTable("Sales", region.Build(), amount.Build(), active.Build())
	if err != nil {
		t.Fatalf("NewTable: %v", err)
	}
	return tbl
}

func assertColumnarTablesEqual(t *testing.T, want, got *columnar.Table) {
	t.Helper()
	if want.Name() != got.Name() || want.Len() != got.Len() ||
		want.NumColumns() != got.NumColumns() {
		t.Fatalf("table metadata = (%q,%d,%d), want (%q,%d,%d)",
			got.Name(), got.Len(), got.NumColumns(), want.Name(), want.Len(), want.NumColumns())
	}
	wantNames, gotNames := want.Names(), got.Names()
	for i := range wantNames {
		if wantNames[i] != gotNames[i] {
			t.Fatalf("column %d name = %q, want %q", i, gotNames[i], wantNames[i])
		}
	}
	wantCols, gotCols := want.Columns(), got.Columns()
	for j := range wantCols {
		w, g := wantCols[j], gotCols[j]
		if w.Kind() != g.Kind() {
			t.Fatalf("column %q kind = %v, want %v", w.Name(), g.Kind(), w.Kind())
		}
		for r := 0; r < want.Len(); r++ {
			if w.IsNull(r) != g.IsNull(r) {
				t.Fatalf("column %q row %d null = %v, want %v", w.Name(), r, g.IsNull(r), w.IsNull(r))
			}
			if w.IsNull(r) {
				continue
			}
			switch w.Kind() {
			case columnar.KindNumber:
				wv, _ := w.Number(r)
				gv, ok := g.Number(r)
				if !ok || gv != wv {
					t.Fatalf("column %q row %d = %v,%v, want %v", w.Name(), r, gv, ok, wv)
				}
			case columnar.KindBool:
				wv, _ := w.Bool(r)
				gv, ok := g.Bool(r)
				if !ok || gv != wv {
					t.Fatalf("column %q row %d = %v,%v, want %v", w.Name(), r, gv, ok, wv)
				}
			default:
				wv, _ := w.String(r)
				gv, ok := g.String(r)
				if !ok || gv != wv {
					t.Fatalf("column %q row %d = %q,%v, want %q", w.Name(), r, gv, ok, wv)
				}
			}
		}
	}
}

func TestWorkbookColumnarTableFormulaAddressing(t *testing.T) {
	wb := New()
	original := mustColumnarSales(t, 10, 5)
	if err := wb.SetColumnarTable(original); err != nil {
		t.Fatalf("SetColumnarTable: %v", err)
	}
	if got := wb.ColumnarTables(); len(got) != 1 || got[0].Name() != "Sales" {
		t.Fatalf("ColumnarTables = %+v", got)
	}
	if _, ok := wb.ColumnarTableByName("sales"); !ok {
		t.Fatal("ColumnarTableByName should be case-insensitive")
	}
	snap := wb.PublishSnapshot()
	if len(snap.ColumnarTables) != 1 {
		t.Fatalf("snapshot columnar tables = %d, want 1", len(snap.ColumnarTables))
	}
	if _, ok := snap.ColumnarTableByName("SALES"); !ok {
		t.Fatal("snapshot ColumnarTableByName should find Sales")
	}

	setFormula := func(c cell.Coord, f string) {
		t.Helper()
		if err := wb.SetFormula(c, f); err != nil {
			t.Fatalf("SetFormula(%s): %v", f, err)
		}
	}
	sumCell := cell.MakeCoord(0, 10, 0)
	countCell := cell.MakeCoord(0, 11, 0)
	headerCell := cell.MakeCoord(0, 12, 0)
	bareCell := cell.MakeCoord(0, 13, 0)
	joinCell := cell.MakeCoord(0, 20, 0)
	spillCell := cell.MakeCoord(0, 30, 0)
	setFormula(sumCell, "=SUM(Sales[Amount])")
	setFormula(countCell, "=COUNTA(Sales[Region])")
	setFormula(headerCell, "=Sales[[#Headers],[Amount]]")
	setFormula(bareCell, "=SUM(Sales)")
	setFormula(joinCell, `=TABLEJOIN("Sales",TRUE,"Region","Amount")`)
	setFormula(spillCell, "=Sales[Amount]")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(sumCell); v.Type != cell.TypeNumber || v.Num != 15 {
		t.Fatalf("SUM(Sales[Amount]) = %+v, want 15", v)
	}
	if v := wb.Get(countCell); v.Type != cell.TypeNumber || v.Num != 3 {
		t.Fatalf("COUNTA(Sales[Region]) = %+v, want 3", v)
	}
	if v := wb.Get(headerCell); v.Type != cell.TypeString || wb.String(v.Handle) != "Amount" {
		t.Fatalf("Sales[[#Headers],[Amount]] = %+v", v)
	}
	if v := wb.Get(bareCell); v.Type != cell.TypeNumber || v.Num != 15 {
		t.Fatalf("SUM(Sales) = %+v, want 15", v)
	}
	if v := wb.Get(joinCell); v.Type != cell.TypeString || wb.String(v.Handle) != "Region" {
		t.Fatalf("TABLEJOIN header = %+v", v)
	}
	if v := wb.Get(cell.MakeCoord(0, 21, 1)); v.Type != cell.TypeNumber || v.Num != 10 {
		t.Fatalf("TABLEJOIN first Amount = %+v, want 10", v)
	}
	if v := wb.Get(cell.MakeCoord(0, 23, 1)); v.Type != cell.TypeNumber || v.Num != 5 {
		t.Fatalf("TABLEJOIN last Amount = %+v, want 5", v)
	}
	if v := wb.Get(spillCell); v.Type != cell.TypeNumber || v.Num != 10 {
		t.Fatalf("Sales[Amount] anchor = %+v, want 10", v)
	}
	if v := wb.Get(cell.MakeCoord(0, 31, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("Sales[Amount] null row = %+v, want empty", v)
	}
	if v := wb.Get(cell.MakeCoord(0, 32, 0)); v.Type != cell.TypeNumber || v.Num != 5 {
		t.Fatalf("Sales[Amount] last row = %+v, want 5", v)
	}

	// Replacing a table recalculates dependent formulas.
	updated := mustColumnarSales(t, 20, 5)
	if err := wb.SetColumnarTable(updated); err != nil {
		t.Fatalf("SetColumnarTable(update): %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(sumCell); v.Type != cell.TypeNumber || v.Num != 25 {
		t.Fatalf("SUM after update = %+v, want 25", v)
	}
	if v := wb.Get(cell.MakeCoord(0, 21, 1)); v.Type != cell.TypeNumber || v.Num != 20 {
		t.Fatalf("TABLEJOIN after update = %+v, want 20", v)
	}

	// Undo/redo restore table contents and recalculated results.
	if !wb.Undo() {
		t.Fatal("Undo should succeed")
	}
	if v := wb.Get(sumCell); v.Type != cell.TypeNumber || v.Num != 15 {
		t.Fatalf("SUM after undo = %+v, want 15", v)
	}
	if tbl, ok := wb.ColumnarTableByName("Sales"); !ok {
		t.Fatal("Sales table missing after undo")
	} else {
		assertColumnarTablesEqual(t, original, tbl)
	}
	if !wb.Redo() {
		t.Fatal("Redo should succeed")
	}
	if v := wb.Get(sumCell); v.Type != cell.TypeNumber || v.Num != 25 {
		t.Fatalf("SUM after redo = %+v, want 25", v)
	}

	// Deleting the table makes references #NAME? until undo restores it.
	if !wb.DeleteColumnarTable("sales") {
		t.Fatal("DeleteColumnarTable should report true")
	}
	if wb.DeleteColumnarTable("Sales") {
		t.Fatal("DeleteColumnarTable should report false when missing")
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(sumCell); v.Type != cell.TypeError || v.Err != cell.ErrName {
		t.Fatalf("SUM after delete = %+v, want #NAME?", v)
	}
	if !wb.Undo() {
		t.Fatal("Undo delete should succeed")
	}
	if v := wb.Get(sumCell); v.Type != cell.TypeNumber || v.Num != 25 {
		t.Fatalf("SUM after undo delete = %+v, want 25", v)
	}

	// Name collisions with Excel tables are rejected in both directions.
	if err := wb.SetTable(Table{
		Name: "Sales", Sheet: 0, R1: 40, C1: 0, R2: 41, C2: 0,
		HeaderRows: 1, Columns: []string{"Value"},
	}); err == nil {
		t.Fatal("SetTable should reject a name used by a columnar table")
	}
	if err := wb.SetColumnarTable(nil); err == nil {
		t.Fatal("SetColumnarTable should reject nil")
	}
	invalid, err := columnar.NewTable("", columnar.NewNumberBuilder("X").Build())
	if err != nil {
		t.Fatal(err)
	}
	if err := wb.SetColumnarTable(invalid); err == nil {
		t.Fatal("SetColumnarTable should reject an empty/invalid name")
	}
	other := New()
	if err := other.SetTable(Table{
		Name: "Sales", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 0,
		HeaderRows: 1, Columns: []string{"Value"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := other.SetColumnarTable(mustColumnarSales(t, 1, 2)); err == nil {
		t.Fatal("SetColumnarTable should reject a name used by an Excel table")
	}
}

func TestWorkbookColumnarTableCalcBinRoundTrip(t *testing.T) {
	wb := New()
	tbl := mustColumnarSales(t, 10, 5)
	if err := wb.SetColumnarTable(tbl); err != nil {
		t.Fatal(err)
	}
	sumCell := cell.MakeCoord(0, 5, 0)
	if err := wb.SetFormula(sumCell, "=SUM(Sales[Amount])"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatalf("MarshalCalcBin: %v", err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatalf("UnmarshalCalcBin: %v", err)
	}
	got, ok := reloaded.ColumnarTableByName("sales")
	if !ok {
		t.Fatal("reloaded workbook is missing columnar table Sales")
	}
	assertColumnarTablesEqual(t, tbl, got)
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := reloaded.Get(sumCell); v.Type != cell.TypeNumber || v.Num != 15 {
		t.Fatalf("SUM after calcbin reload = %+v, want 15", v)
	}
	if snap := reloaded.PublishSnapshot(); len(snap.ColumnarTables) != 1 {
		t.Fatalf("reloaded snapshot columnar tables = %d, want 1", len(snap.ColumnarTables))
	}
}

func TestSnapshotColumnarTableFromTable(t *testing.T) {
	wb := New()
	// Table A1:B5: header row 0, data rows 1..3, totals row 4.
	tbl := Table{
		Name: "Sales", Sheet: 0,
		R1: 0, C1: 0, R2: 4, C2: 1,
		HeaderRows: 1, TotalsRows: 1,
		Columns: []string{"Item", "Value"},
	}
	if err := wb.SetTable(tbl); err != nil {
		t.Fatal(err)
	}
	put := func(r, c uint32, s string) {
		t.Helper()
		if err := wb.SetValue(cell.MakeCoord(0, r, c), cell.NewString(wb.Intern(s))); err != nil {
			t.Fatal(err)
		}
	}
	put(0, 0, "Item")
	put(0, 1, "Value")
	// Data rows: column A strings, column B numbers; use SetValue directly for numbers.
	if err := wb.SetValue(cell.MakeCoord(0, 1, 0), cell.NewString(wb.Intern("Pen"))); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(cell.MakeCoord(0, 1, 1), cell.NewNumber(2)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(cell.MakeCoord(0, 2, 0), cell.NewString(wb.Intern("Book"))); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(cell.MakeCoord(0, 2, 1), cell.NewNumber(5)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(cell.MakeCoord(0, 3, 0), cell.NewString(wb.Intern("Bag"))); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(cell.MakeCoord(0, 3, 1), cell.NewNumber(3)); err != nil {
		t.Fatal(err)
	}
	put(4, 0, "Total")
	if err := wb.SetValue(cell.MakeCoord(0, 4, 1), cell.NewNumber(10)); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	snap := wb.PublishSnapshot()

	got, err := snap.ColumnarTableFromTable("sales")
	if err != nil {
		t.Fatalf("ColumnarTableFromTable: %v", err)
	}
	if got.Len() != 3 || got.Name() != "Sales" {
		t.Fatalf("table = %+v", got)
	}
	item, _ := got.Column("Item")
	if v, _ := item.String(1); v != "Book" {
		t.Errorf("Item[1] = %q, want Book", v)
	}
	value, _ := got.Column("Value")
	if v, ok := value.Number(2); !ok || v != 3 {
		t.Errorf("Value[2] = %v,%v, want 3", v, ok)
	}

	if _, err := snap.ColumnarTableFromTable("Missing"); err == nil {
		t.Error("missing table should fail")
	}
}
