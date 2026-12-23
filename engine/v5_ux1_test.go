package engine

import (
	"math"
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func buildParityWorkbook(t *testing.T, a1, a2, d1 float64) *Workbook {
	t.Helper()
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(a1))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(a2))
	mustSetValue(t, wb, at(0, 3), cell.NewNumber(d1))
	mustSetFormula(t, wb, at(0, 1), "=A1+1")
	mustSetFormula(t, wb, at(0, 2), "=B1+1")
	mustSetFormula(t, wb, at(0, 4), "=D1+1")
	mustSetFormula(t, wb, at(0, 5), "=SUM(A1:A2)")
	return wb
}

func TestIncrementalDirtyClosureMatchesColdRecalc(t *testing.T) {
	wb := buildParityWorkbook(t, 1, 2, 10)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	st := wb.Stats()
	if st.DirtyNodesMarked != 4 || st.CellsEvaluated != 4 || st.PendingDirtyCount != 0 {
		t.Fatalf("initial stats = %+v", st)
	}
	wantNumber(t, wb, at(0, 1), 2)
	wantNumber(t, wb, at(0, 2), 3)
	wantNumber(t, wb, at(0, 4), 11)
	wantNumber(t, wb, at(0, 5), 3)

	// A2 is only read by the F1 range; only F1 should be dirty.
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(5))
	if p := wb.Stats().PendingDirtyCount; p != 1 {
		t.Fatalf("PendingDirtyCount after A2 edit = %d, want 1", p)
	}
	patch, err := wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 1 || patch.EvalCount != 1 {
		t.Fatalf("A2 patch metadata = %+v", patch)
	}
	if st = wb.Stats(); st.DirtyNodesMarked != 1 || st.CellsEvaluated != 1 {
		t.Fatalf("A2 stats = %+v", st)
	}
	wantNumber(t, wb, at(0, 5), 6)

	// A1 feeds B1 -> C1 transitively and F1 through its range.
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(4))
	if p := wb.Stats().PendingDirtyCount; p != 3 {
		t.Fatalf("PendingDirtyCount after A1 edit = %d, want 3", p)
	}
	patch, err = wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 3 || patch.EvalCount != 3 {
		t.Fatalf("A1 patch metadata = %+v", patch)
	}
	wantNumber(t, wb, at(0, 1), 5)
	wantNumber(t, wb, at(0, 2), 6)
	wantNumber(t, wb, at(0, 4), 11)
	wantNumber(t, wb, at(0, 5), 9)

	// A3 lies outside SUM(A1:A2) and has no readers.
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(99))
	if p := wb.Stats().PendingDirtyCount; p != 0 {
		t.Fatalf("PendingDirtyCount after unrelated A3 edit = %d, want 0", p)
	}
	patch, err = wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 0 || patch.EvalCount != 0 || len(patch.Cells) != 0 {
		t.Fatalf("unrelated edit patch = %+v", patch)
	}

	// D1 feeds only E1.
	mustSetValue(t, wb, at(0, 3), cell.NewNumber(20))
	patch, err = wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 1 || patch.EvalCount != 1 {
		t.Fatalf("D1 patch metadata = %+v", patch)
	}
	wantNumber(t, wb, at(0, 4), 21)

	// Cold full recalculation produces identical values.
	cold := buildParityWorkbook(t, 4, 5, 20)
	mustSetValue(t, cold, at(2, 0), cell.NewNumber(99))
	if _, err := cold.Calculate(); err != nil {
		t.Fatal(err)
	}
	coords := []cell.Coord{
		at(0, 0), at(1, 0), at(2, 0), at(0, 3),
		at(0, 1), at(0, 2), at(0, 4), at(0, 5),
	}
	for _, c := range coords {
		if got, want := wb.Get(c), cold.Get(c); got != want {
			t.Errorf("coord %v = %+v, cold = %+v", c, got, want)
		}
	}
}

func TestUnchangedValueWriteSkipsDirtyPropagation(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb, at(0, 1), "=A1*0") // stays 0 when A1 changes
	mustSetFormula(t, wb, at(0, 2), "=B1+1") // reads B1
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 0)
	wantNumber(t, wb, at(0, 2), 1)

	// Rewriting the same constant value leaves readers clean and does not
	// schedule an evaluation wave.
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	if p := wb.Stats().PendingDirtyCount; p != 0 {
		t.Fatalf("PendingDirtyCount after identical A1 write = %d, want 0", p)
	}
	patch, err := wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 0 || patch.EvalCount != 0 {
		t.Fatalf("identical write patch = %+v", patch)
	}

	// A genuinely changed value still propagates conservatively through the
	// reverse precedence index even though B1's result remains 0.
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(5))
	if p := wb.Stats().PendingDirtyCount; p != 2 {
		t.Fatalf("PendingDirtyCount after changed A1 = %d, want 2", p)
	}
	patch, err = wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 2 || patch.EvalCount != 2 {
		t.Fatalf("changed write patch = %+v", patch)
	}
	wantNumber(t, wb, at(0, 1), 0)
	wantNumber(t, wb, at(0, 2), 1)
}

func TestIncrementalDefinedNameAndFormulaRewire(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2)) // A1
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(4)) // A2
	if err := wb.SetName(DefinedName{Name: "Rate", Sheet: -1, Formula: "=A1*3"}); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, at(0, 1), "=Rate+1")     // B1
	mustSetFormula(t, wb, at(0, 2), "=SUM(A1:A3)") // C1
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 7)
	wantNumber(t, wb, at(0, 2), 6)

	// Name-based precedent and range precedent both invalidate on A1.
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(5))
	if p := wb.Stats().PendingDirtyCount; p != 2 {
		t.Fatalf("PendingDirtyCount after A1 = %d, want 2", p)
	}
	patch, err := wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 2 || patch.EvalCount != 2 {
		t.Fatalf("A1 patch metadata = %+v", patch)
	}
	wantNumber(t, wb, at(0, 1), 16)
	wantNumber(t, wb, at(0, 2), 9)

	// Rewiring B1 to read A2 recalculates B1 -> C1? C1 does not read B1; only
	// B1 should evaluate. After that, editing A1 must no longer dirty B1.
	mustSetFormula(t, wb, at(0, 1), "=A2+1")
	patch, err = wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 1 || patch.EvalCount != 1 {
		t.Fatalf("rewire patch metadata = %+v", patch)
	}
	wantNumber(t, wb, at(0, 1), 5)
	// C1 still reads A1 via SUM(A1:A3), so only C1 is dirty.
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(6))
	patch, err = wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 1 || patch.EvalCount != 1 {
		t.Fatalf("post-rewire A1 patch metadata = %+v", patch)
	}
	wantNumber(t, wb, at(0, 1), 5)
	wantNumber(t, wb, at(0, 2), 10)
}

func TestVolatileAndDynamicFormulasIncremental(t *testing.T) {
	wb := New()
	wb.SetClock(func() time.Time { return time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC) })
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb, at(0, 1), "=A1+1")
	mustSetFormula(t, wb, at(0, 2), "=NOW()")
	mustSetFormula(t, wb, at(0, 3), "=1+1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if st := wb.Stats(); st.DirtyNodesMarked != 3 || st.CellsEvaluated != 3 {
		t.Fatalf("volatile initial stats = %+v", st)
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2))
	// Incremental closure includes the edited cell's reader plus the volatile
	// NOW() cell; the unrelated constant formula D1 stays clean.
	if p := wb.Stats().PendingDirtyCount; p != 2 {
		t.Fatalf("volatile PendingDirtyCount = %d, want 2", p)
	}
	patch, err := wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 2 || patch.EvalCount != 2 {
		t.Fatalf("volatile patch metadata = %+v", patch)
	}
	wantNumber(t, wb, at(0, 1), 3)

	// OFFSET is dynamic/volatile and is also scheduled incrementally.
	wb2 := New()
	mustSetValue(t, wb2, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb2, at(1, 0), cell.NewNumber(2))
	mustSetFormula(t, wb2, at(0, 1), "=SUM(OFFSET(A1,0,0,2,1))")
	if _, err := wb2.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb2, at(0, 1), 3)
	mustSetValue(t, wb2, at(1, 0), cell.NewNumber(5))
	patch, err = wb2.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 1 || patch.EvalCount != 1 {
		t.Fatalf("OFFSET patch metadata = %+v", patch)
	}
	wantNumber(t, wb2, at(0, 1), 6)
}

func TestDynamicArraySpillInvalidation(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(3))
	mustSetFormula(t, wb, at(0, 1), "=SEQUENCE(A1)")
	mustSetFormula(t, wb, at(0, 2), "=SUM(B1#)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 1)
	wantNumber(t, wb, at(1, 1), 2)
	wantNumber(t, wb, at(2, 1), 3)
	wantNumber(t, wb, at(0, 2), 6)

	// Shrinking the spill must clear the old ghost and update the # reader.
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 1)
	wantNumber(t, wb, at(1, 1), 2)
	if v := wb.Get(at(2, 1)); v.Type != cell.TypeEmpty {
		t.Fatalf("old spill ghost B3 = %+v, want empty", v)
	}
	wantNumber(t, wb, at(0, 2), 3)
}

func TestCalcModesManualAutoAndBatch(t *testing.T) {
	wb := New()
	if wb.CalcMode() != CalcManual {
		t.Fatalf("default CalcMode = %v, want CalcManual", wb.CalcMode())
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2))
	mustSetFormula(t, wb, at(0, 1), "=A1*3")
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeEmpty {
		t.Fatalf("manual Get before Calculate = %+v, want empty", v)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 6)

	wb.SetCalcMode(CalcAuto)
	if wb.CalcMode() != CalcAuto {
		t.Fatalf("CalcMode = %v, want CalcAuto", wb.CalcMode())
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(4))
	wantNumber(t, wb, at(0, 1), 12)

	epoch := wb.Epoch()
	wb.BeginBatch()
	if wb.BatchDepth() != 1 {
		t.Fatalf("BatchDepth = %d, want 1", wb.BatchDepth())
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(5))
	mustSetFormula(t, wb, at(0, 2), "=A1+1")
	if wb.Epoch() != epoch {
		t.Fatalf("batch edits recalculated early: epoch %d -> %d", epoch, wb.Epoch())
	}
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeNumber || v.Num != 12 {
		t.Fatalf("batch Get = %+v, want stale 12", v)
	}
	if err := wb.CommitBatch(); err != nil {
		t.Fatal(err)
	}
	if wb.BatchDepth() != 0 {
		t.Fatalf("BatchDepth after commit = %d", wb.BatchDepth())
	}
	if wb.Epoch() != epoch+1 {
		t.Fatalf("batch epoch = %d, want %d (one coalesced wave)", wb.Epoch(), epoch+1)
	}
	wantNumber(t, wb, at(0, 1), 15)
	wantNumber(t, wb, at(0, 2), 6)
	if err := wb.CommitBatch(); err != nil {
		t.Fatalf("unbalanced CommitBatch: %v", err)
	}

	wb.SetCalcMode(CalcAutoExceptTables)
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(7))
	wantNumber(t, wb, at(0, 1), 21)
	if _, err := wb.RecalculateTables(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 21)

	// Switching from manual to auto flushes pending dirty state on the next read.
	wb2 := New()
	mustSetValue(t, wb2, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb2, at(0, 1), "=A1+1")
	wb2.SetCalcMode(CalcAuto)
	wantNumber(t, wb2, at(0, 1), 2)
}

func TestPrecisionAsDisplayedRounding(t *testing.T) {
	wb := New()
	wb.SetStyles(nil, []string{"General", "0.00", "0", "0%"})
	if err := wb.SetCellStyle(at(0, 0), 1); err != nil { // 0.00
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(at(0, 1), 2); err != nil { // 0
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(at(0, 2), 3); err != nil { // 0%
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(at(0, 3), 3); err != nil { // 0%
		t.Fatal(err)
	}
	wb.SetPrecisionAsDisplayed(true)
	if !wb.PrecisionAsDisplayed() || !wb.PublishSnapshot().PrecisionAsDisplayed {
		t.Fatal("PrecisionAsDisplayed flag not set")
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1.236))  // rounds to 1.24
	mustSetValue(t, wb, at(0, 3), cell.NewNumber(0.1234)) // 0% -> 0.12
	mustSetFormula(t, wb, at(0, 1), "=A1*3.333")          // 4.13292 -> 4
	mustSetFormula(t, wb, at(0, 2), "=A1/3")              // 0.413333 -> 0.41
	mustSetFormula(t, wb, at(0, 4), "=A1/7")              // General, unrounded
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 1.24)
	wantNumber(t, wb, at(0, 3), 0.12)
	wantNumber(t, wb, at(0, 1), 4)
	wantNumber(t, wb, at(0, 2), 0.41)
	if v := wb.Get(at(0, 4)); v.Type != cell.TypeNumber || math.Abs(v.Num-1.24/7) > 1e-12 {
		t.Fatalf("General cell E1 = %+v, want unrounded %v", v, 1.24/7)
	}

	wb.SetPrecisionAsDisplayed(false)
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1.236))
	wantNumber(t, wb, at(0, 0), 1.236)
}

func TestPrecisionAsDisplayedEnableRoundsExistingInputs(t *testing.T) {
	wb := New()
	wb.SetStyles(nil, []string{"General", "0.00", "0%", "0"})
	if err := wb.SetCellStyle(at(0, 0), 1); err != nil { // A1: 0.00
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(at(1, 0), 2); err != nil { // A2: 0%
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(at(0, 1), 3); err != nil { // B1: 0
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1.236))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(0.1234))
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(1.236)) // A3: General
	mustSetFormula(t, wb, at(0, 1), "=A1*3.333")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 1.236)
	wantNumber(t, wb, at(1, 0), 0.1234)
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeNumber || math.Abs(v.Num-4.119588) > 1e-9 {
		t.Fatalf("unrounded B1 = %+v, want 4.119588", v)
	}

	wb.SetPrecisionAsDisplayed(true)
	wantNumber(t, wb, at(0, 0), 1.24)
	wantNumber(t, wb, at(1, 0), 0.12)
	wantNumber(t, wb, at(2, 0), 1.236)
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeNumber || math.Abs(v.Num-4.119588) > 1e-9 {
		t.Fatalf("enabling precision rewrote formula cell before calculation: %+v", v)
	}

	if !wb.Undo() {
		t.Fatal("Undo SetPrecisionAsDisplayed failed")
	}
	if wb.PrecisionAsDisplayed() {
		t.Fatal("Undo did not restore PrecisionAsDisplayed false")
	}
	wantNumber(t, wb, at(0, 0), 1.236)
	wantNumber(t, wb, at(1, 0), 0.1234)
	if !wb.Redo() {
		t.Fatal("Redo SetPrecisionAsDisplayed failed")
	}
	if !wb.PrecisionAsDisplayed() {
		t.Fatal("Redo did not restore PrecisionAsDisplayed true")
	}
	wantNumber(t, wb, at(0, 0), 1.24)
	wantNumber(t, wb, at(1, 0), 0.12)

	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 4)

	wb.SetPrecisionAsDisplayed(false)
	wantNumber(t, wb, at(0, 0), 1.24)
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1.236))
	wantNumber(t, wb, at(0, 0), 1.236)
}

func TestCalcBinPrecisionRoundTrip(t *testing.T) {
	wb := New()
	wb.SetPrecisionAsDisplayed(true)
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if !got.PrecisionAsDisplayed() || !got.PublishSnapshot().PrecisionAsDisplayed {
		t.Fatal("PrecisionAsDisplayed did not survive calcbin round-trip")
	}
}
