package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestCancellationDuringArrayGeneration(t *testing.T) {
	wb := New()
	if err := wb.SetValue(at(0, 0), cell.NewNumber(1)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(at(0, 1), "=SEQUENCE(500000)+A1*0"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := wb.CalculateContext(ctx)
	elapsed := time.Since(start)
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		t.Fatalf("CalculateContext err = %v, want cancellation", err)
	}
	if elapsed > 100*time.Millisecond {
		t.Fatalf("cancellation took %v, want < 100ms", elapsed)
	}
}

func TestUndoOverlappingArrayKeepsOtherFormula(t *testing.T) {
	wb := New()
	if err := wb.SetArrayFormula(at(0, 1), "=TODAY()", 2, 3); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetArrayFormula(at(0, 0), "=TODAY()", 1, 3); err != nil {
		t.Fatal(err)
	}
	if !wb.Undo() {
		t.Fatal("Undo returned false")
	}
	if _, ok := wb.FormulaText(at(0, 1)); !ok {
		t.Fatal("B1 formula was lost when undoing an overlapping array footprint")
	}
	if err := wb.SetArrayFormula(at(7, 0), "=A1+B1", 1, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after overlapping array undo: %v", err)
	}
}

func TestRedoFormulaAfterStructuralUndoRestoresProgram(t *testing.T) {
	wb := New()
	if err := wb.SetValue(at(0, 0), cell.NewNumber(2)); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if err := wb.InsertCols(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(at(8, 0), "=A1+1"); err != nil {
		t.Fatal(err)
	}
	if !wb.Undo() {
		t.Fatal("undo formula")
	}
	if !wb.Undo() {
		t.Fatal("undo insert")
	}
	if !wb.Redo() {
		t.Fatal("redo insert")
	}
	if !wb.Redo() {
		t.Fatal("redo formula")
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after structural undo/redo: %v", err)
	}
}

func TestSetArrayFormulaInvalidFormulaPreservesFootprint(t *testing.T) {
	wb := New()
	if err := wb.SetArrayFormula(at(1, 0), "=SEQUENCE(2,1)", 1, 2); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetArrayFormula(at(1, 0), "=IF(", 1, 2); err == nil {
		t.Fatal("expected parse error for invalid array formula")
	}
	if _, ok := wb.FormulaText(at(1, 0)); !ok {
		t.Fatal("existing array formula was cleared by a failed replacement")
	}
	if _, ok := wb.PublishSnapshot().ArrayRefs[at(1, 0)]; !ok {
		t.Fatal("existing array footprint was cleared by a failed replacement")
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
}

func TestSpillBlockerWithCSEArrayIsOrderIndependent(t *testing.T) {
	wb := New()
	if err := wb.SetArrayFormula(at(1, 0), "=SORT(SEQUENCE(4,1),1,-1)", 1, 3); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(at(0, 1), "=SORT(SEQUENCE(4,1),1,-1)"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(at(2, 1), cell.NewBool(false)); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	blocker1, ok1 := wb.SpillBlocker(at(0, 1))
	if _, err := wb.RecalculateTables(); err != nil {
		t.Fatal(err)
	}
	blocker2, ok2 := wb.SpillBlocker(at(0, 1))
	if !ok1 || !ok2 || blocker1 != blocker2 || blocker1 != at(1, 1) {
		t.Fatalf("spill blockers = (%v,%v) then (%v,%v), want both %v", blocker1, ok1, blocker2, ok2, at(1, 1))
	}
}

func TestSpillCleanupPreservesCSEArrayFootprint(t *testing.T) {
	wb := New()
	if err := wb.SetFormula(at(8, 2), "=FILTER(SEQUENCE(6,1),SEQUENCE(6,1)>2)"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	// The old spill footprint reaches C10. A CSE array footprint C8:C10 now
	// overlaps it; re-evaluation must not erase the CSE #N/A in C10.
	if err := wb.SetArrayFormula(at(7, 2), "=A1+B1", 3, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(9, 2)); v.Type != cell.TypeError || v.Err != cell.ErrNA {
		t.Fatalf("C10 = %+v, want #N/A", v)
	}
	if blocker, ok := wb.SpillBlocker(at(8, 2)); !ok || blocker != at(9, 2) {
		t.Fatalf("C9 blocker = (%v,%v), want C10", blocker, ok)
	}
	before := wb.PublishSnapshot()
	if _, err := wb.RecalculateTables(); err != nil {
		t.Fatal(err)
	}
	after := wb.PublishSnapshot()
	if diff := prodFuzzSnapshotDiff(before, after); diff != "" {
		t.Fatalf("incremental vs cold mismatch: %s", diff)
	}
}
