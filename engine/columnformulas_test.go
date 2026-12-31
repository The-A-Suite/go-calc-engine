package engine

import (
	"math"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func setNum(t *testing.T, wb *Workbook, sheet uint16, row, col uint32, n float64) {
	t.Helper()
	mustSetValue(t, wb, cell.MakeCoord(sheet, row, col), cell.NewNumber(n))
}

func formulaAt(wb *Workbook, sheet uint16, row, col uint32) string {
	text, ok := wb.FormulaText(cell.MakeCoord(sheet, row, col))
	if !ok {
		return ""
	}
	return text
}

func TestColumnFormulaAutoExtendOverrideAndShrink(t *testing.T) {
	wb := New()
	setNum(t, wb, 0, 1, 0, 2)
	setNum(t, wb, 0, 1, 1, 3)
	setNum(t, wb, 0, 2, 0, 4)
	setNum(t, wb, 0, 2, 1, 5)

	if err := wb.SetColumnFormula(ColumnFormula{
		Sheet: 0, Col: 2, Formula: "=CELL!A*CELL!B", AnchorRow: 1, StartRow: 1, AutoExtend: true,
	}); err != nil {
		t.Fatalf("SetColumnFormula: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := wb.Get(cell.MakeCoord(0, 1, 2)); got.Type != cell.TypeNumber || got.Num != 6 {
		t.Fatalf("C2 = %+v, want 6", got)
	}
	if got := wb.Get(cell.MakeCoord(0, 2, 2)); got.Type != cell.TypeNumber || got.Num != 20 {
		t.Fatalf("C3 = %+v, want 20", got)
	}
	if got := formulaAt(wb, 0, 2, 2); got != "A3*B3" {
		t.Fatalf("C3 formula = %q, want A3*B3", got)
	}
	if got := formulaAt(wb, 0, 0, 2); got != "" {
		t.Fatalf("header should not get formula, got %q", got)
	}

	// Excel-style override is preserved and reported.
	if err := wb.SetValue(cell.MakeCoord(0, 1, 2), cell.NewNumber(100)); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := wb.Get(cell.MakeCoord(0, 1, 2)); got.Num != 100 {
		t.Fatalf("override C2 = %+v", got)
	}
	overrides := wb.ColumnFormulaOverrides(0)
	if len(overrides) != 1 || overrides[0].Row != 1 || overrides[0].Col != 2 || overrides[0].Expected != "A2*B2" || overrides[0].HasFormula {
		t.Fatalf("overrides = %+v", overrides)
	}

	// Adding a data row auto-extends the formula in the same undo step.
	wb.BeginUndoGroup("Add row")
	setNum(t, wb, 0, 3, 0, 10)
	setNum(t, wb, 0, 3, 1, 7)
	wb.EndUndoGroup()
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := formulaAt(wb, 0, 3, 2); got != "A4*B4" {
		t.Fatalf("C4 formula = %q", got)
	}
	if got := wb.Get(cell.MakeCoord(0, 3, 2)); got.Num != 70 {
		t.Fatalf("C4 = %+v", got)
	}
	if !wb.Undo() {
		t.Fatal("undo failed")
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := wb.Get(cell.MakeCoord(0, 3, 0)); got.Type != cell.TypeEmpty {
		t.Fatalf("A4 after undo = %+v", got)
	}
	if got := formulaAt(wb, 0, 3, 2); got != "" {
		t.Fatalf("C4 formula after undo = %q, want empty", got)
	}

	// Clearing the row data removes its managed formula.
	if err := wb.ClearContents(0, 2, 0, 2, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := formulaAt(wb, 0, 2, 2); got != "" {
		t.Fatalf("C3 formula after clearing inputs = %q, want empty", got)
	}
	if got := wb.Get(cell.MakeCoord(0, 2, 2)); got.Type != cell.TypeEmpty {
		t.Fatalf("C3 after clear = %+v", got)
	}
	if got := wb.Get(cell.MakeCoord(0, 1, 2)); got.Num != 100 {
		t.Fatalf("C2 override should remain after clearing its inputs: %+v", got)
	}
}

func TestColumnFormulaExplicitRangeAndRuleChange(t *testing.T) {
	wb := New()
	for row := uint32(1); row <= 5; row++ {
		setNum(t, wb, 0, row, 0, float64(row))
	}
	if err := wb.SetValue(cell.MakeCoord(0, 1, 2), cell.NewNumber(99)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetColumnFormula(ColumnFormula{
		Sheet: 0, Col: 2, Formula: "=CELL!A+1", AnchorRow: 1, StartRow: 1, EndRow: 3,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := formulaAt(wb, 0, 1, 2); got != "" {
		t.Fatalf("C2 override replaced: %q", got)
	}
	if got := wb.Get(cell.MakeCoord(0, 1, 2)); got.Num != 99 {
		t.Fatalf("C2 override = %+v", got)
	}
	if got := formulaAt(wb, 0, 2, 2); got != "A3+1" {
		t.Fatalf("C3 formula = %q", got)
	}
	if got := formulaAt(wb, 0, 4, 2); got != "" {
		t.Fatalf("C4 beyond explicit range got formula %q", got)
	}

	// Changing the rule updates managed formulas but keeps overrides.
	if err := wb.SetColumnFormula(ColumnFormula{
		Sheet: 0, Col: 2, Formula: "=CELL!A*2", AnchorRow: 1, StartRow: 1, EndRow: 3,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := wb.Get(cell.MakeCoord(0, 1, 2)); got.Num != 99 {
		t.Fatalf("override after rule change = %+v", got)
	}
	if got := wb.Get(cell.MakeCoord(0, 2, 2)); got.Num != 4 {
		t.Fatalf("C3 after rule change = %+v", got)
	}
	if got := formulaAt(wb, 0, 2, 2); got != "A3*2" {
		t.Fatalf("C3 formula after change = %q", got)
	}
	if !wb.Undo() {
		t.Fatal("undo rule change failed")
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := formulaAt(wb, 0, 2, 2); got != "A3+1" {
		t.Fatalf("C3 after undo = %q", got)
	}
}

func TestColumnFormulaStructureAndSheets(t *testing.T) {
	wb := New()
	setNum(t, wb, 0, 1, 0, 2)
	setNum(t, wb, 0, 1, 1, 3)
	if err := wb.SetColumnFormula(ColumnFormula{
		Sheet: 0, Col: 2, Formula: "=A2*B2", AnchorRow: 1, StartRow: 1, EndRow: 2,
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.InsertCols(0, 1, 1); err != nil {
		t.Fatalf("InsertCols: %v", err)
	}
	cf, ok := wb.ColumnFormulaAt(0, 3)
	if !ok {
		t.Fatalf("rule did not shift to column D: %+v", wb.ColumnFormulas())
	}
	if cf.Formula != "A2*C2" {
		t.Fatalf("rewritten formula = %q, want A2*C2", cf.Formula)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := wb.Get(cell.MakeCoord(0, 1, 3)); got.Type != cell.TypeNumber || math.Abs(got.Num-6) > 1e-9 {
		t.Fatalf("D2 = %+v", got)
	}
	if err := wb.InsertRows(0, 1, 2); err != nil {
		t.Fatalf("InsertRows: %v", err)
	}
	cf, _ = wb.ColumnFormulaAt(0, 3)
	if cf.StartRow != 3 || cf.EndRow != 4 || cf.AnchorRow != 3 {
		t.Fatalf("rule rows after insert = %+v", cf)
	}
	if err := wb.DeleteRows(0, 1, 2); err != nil {
		t.Fatalf("DeleteRows: %v", err)
	}
	cf, _ = wb.ColumnFormulaAt(0, 3)
	if cf.StartRow != 1 || cf.EndRow != 2 || cf.AnchorRow != 1 {
		t.Fatalf("rule rows after delete = %+v", cf)
	}

	newID, err := wb.DuplicateSheet(0, "Copy")
	if err != nil {
		t.Fatalf("DuplicateSheet: %v", err)
	}
	if _, ok := wb.ColumnFormulaAt(newID, 3); !ok {
		t.Fatal("duplicate sheet did not copy column formula")
	}
	if err := wb.DeleteSheet(0); err != nil {
		t.Fatalf("DeleteSheet: %v", err)
	}
	if _, ok := wb.ColumnFormulaAt(0, 3); !ok {
		t.Fatalf("rule missing after sheet delete shift: %+v", wb.ColumnFormulas())
	}
}
