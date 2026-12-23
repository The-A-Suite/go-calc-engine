package engine

import (
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestDynamicDependencies(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(10)) // A1
	mustSetFormula(t, wb, at(1, 0), "=3+4")           // A2 = 7
	mustSetFormula(t, wb, at(0, 2), "=1+1")           // C1 = 2
	mustSetFormula(t, wb, at(0, 1), `=INDIRECT("A"&C1)`)
	mustSetFormula(t, wb, at(0, 3), "=OFFSET(A1,1,0)")
	mustSetFormula(t, wb, at(0, 4), "=SUM(OFFSET(A1,1,0,1,1))")

	patch, err := wb.Calculate()
	if err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(1, 0), 7)
	wantNumber(t, wb, at(0, 2), 2)
	wantNumber(t, wb, at(0, 1), 7)
	wantNumber(t, wb, at(0, 3), 7)
	wantNumber(t, wb, at(0, 4), 7)

	seen := make(map[cell.Coord]bool)
	for _, p := range patch.Cells {
		if seen[p.Coord] {
			t.Errorf("duplicate patch entry for %v", p.Coord)
		}
		seen[p.Coord] = true
	}
	for i := 1; i < len(patch.Cells); i++ {
		if patch.Cells[i-1].Coord > patch.Cells[i].Coord {
			t.Fatalf("patch cells are not sorted")
		}
	}
}

func TestDynamicDependencyCacheIncrementalTracking(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1)) // A1
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2)) // A2
	mustSetValue(t, wb, at(0, 2), cell.NewNumber(1)) // C1
	mustSetFormula(t, wb, at(0, 3), "=SUM(OFFSET($A$1,0,0,C1,1))")
	mustSetFormula(t, wb, at(0, 4), "=D1*10")
	mustSetFormula(t, wb, at(0, 5), `=INDIRECT("A"&C1)`)
	mustSetFormula(t, wb, at(0, 6), "=1+1") // unrelated
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 3), 1)
	wantNumber(t, wb, at(0, 4), 10)
	wantNumber(t, wb, at(0, 5), 1)
	wantNumber(t, wb, at(0, 6), 2)

	// A2 lies outside both cached dynamic targets, so editing it dirties
	// nothing and the next wave is a no-op.
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(5))
	if p := wb.Stats().PendingDirtyCount; p != 0 {
		t.Fatalf("PendingDirtyCount after out-of-range A2 edit = %d, want 0", p)
	}
	if patch, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	} else if patch.DirtyCount != 0 {
		t.Fatalf("out-of-range A2 patch = %+v, want no dirty cells", patch)
	}
	wantNumber(t, wb, at(0, 3), 1)
	wantNumber(t, wb, at(0, 5), 1)

	// Editing A1 dirties both dynamic formulas (cached dynamic ranges) and
	// E1's static reader edge.
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(4))
	if p := wb.Stats().PendingDirtyCount; p != 3 {
		t.Fatalf("PendingDirtyCount after A1 edit = %d, want 3", p)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 3), 4)
	wantNumber(t, wb, at(0, 4), 40)
	wantNumber(t, wb, at(0, 5), 4)
	wantNumber(t, wb, at(0, 6), 2)

	// Growing OFFSET to two rows widens both formulas' cached targets.
	mustSetValue(t, wb, at(0, 2), cell.NewNumber(2))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 3), 9)
	wantNumber(t, wb, at(0, 4), 90)
	wantNumber(t, wb, at(0, 5), 5)

	mustSetValue(t, wb, at(1, 0), cell.NewNumber(7))
	if p := wb.Stats().PendingDirtyCount; p != 3 {
		t.Fatalf("PendingDirtyCount after in-range A2 edit = %d, want 3", p)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 3), 11)
	wantNumber(t, wb, at(0, 4), 110)
	wantNumber(t, wb, at(0, 5), 7)

	// Shrinking the target back to A1 drops A2 from the cached readers.
	mustSetValue(t, wb, at(0, 2), cell.NewNumber(1))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 3), 4)
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(100))
	if p := wb.Stats().PendingDirtyCount; p != 0 {
		t.Fatalf("PendingDirtyCount after shrink A2 edit = %d, want 0", p)
	}
}

func TestDynamicDependencyCacheFormulaEditReset(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))   // A1
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(2))   // B1
	mustSetFormula(t, wb, at(0, 2), `=INDIRECT("A1")`) // C1
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 2), 1)

	mustSetFormula(t, wb, at(0, 2), `=INDIRECT("B1")`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 2), 2)
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(10))
	if p := wb.Stats().PendingDirtyCount; p != 0 {
		t.Fatalf("old dynamic target still dirties C1: PendingDirtyCount = %d", p)
	}
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(20))
	if p := wb.Stats().PendingDirtyCount; p != 1 {
		t.Fatalf("new dynamic target PendingDirtyCount = %d, want 1", p)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 2), 20)

	// Replacing the formula with a value drops its dynamic target tracking.
	mustSetValue(t, wb, at(0, 2), cell.NewNumber(99))
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(30))
	if p := wb.Stats().PendingDirtyCount; p != 0 {
		t.Fatalf("PendingDirtyCount after formula removal = %d, want 0", p)
	}
}

func TestDynamicDependencyPassBudgetAndPersistence(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 1), `=INDIRECT("B2")`) // B1 evaluated before B2
	mustSetFormula(t, wb, at(1, 1), "=5+5")            // B2
	wb.SetMaxCalcPasses(1)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if st := wb.Stats(); st.Passes != 1 {
		t.Fatalf("Passes with budget 1 = %d, want 1", st.Passes)
	}
	if p := wb.Stats().PendingDirtyCount; p == 0 {
		t.Fatal("unconverged budget should leave the wave pending")
	}
	wb.SetMaxCalcPasses(0)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 10)
	wantNumber(t, wb, at(1, 1), 10)
	if p := wb.Stats().PendingDirtyCount; p != 0 {
		t.Fatalf("PendingDirtyCount after convergence = %d, want 0", p)
	}

	// The budget setting is undoable and persisted in .calcbin.
	wb.SetMaxCalcPasses(5)
	if wb.MaxCalcPasses() != 5 {
		t.Fatalf("MaxCalcPasses = %d, want 5", wb.MaxCalcPasses())
	}
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.MaxCalcPasses() != 5 {
		t.Fatalf("reloaded MaxCalcPasses = %d, want 5", reloaded.MaxCalcPasses())
	}
	if !wb.Undo() || wb.MaxCalcPasses() != 0 {
		t.Fatalf("undo MaxCalcPasses = %d, want 0", wb.MaxCalcPasses())
	}
	wb.SetMaxCalcPasses(-3)
	if wb.MaxCalcPasses() != 0 {
		t.Fatalf("negative MaxCalcPasses = %d, want 0", wb.MaxCalcPasses())
	}
}

func TestDynamicDependencyCycleZeroed(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), `=INDIRECT("A1")`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 0)
}

func TestWaveClockFrozen(t *testing.T) {
	wb := New()
	base := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	calls := 0
	wb.SetClock(func() time.Time {
		now := base.Add(time.Duration(calls) * time.Second)
		calls++
		return now
	})
	mustSetFormula(t, wb, at(0, 0), "=NOW()")
	mustSetFormula(t, wb, at(0, 1), "=NOW()")
	mustSetFormula(t, wb, at(1, 0), "=TODAY()")

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	first := wb.Get(at(0, 0))
	second := wb.Get(at(0, 1))
	if first.Type != cell.TypeNumber || second.Type != cell.TypeNumber {
		t.Fatalf("NOW results = %+v / %+v", first, second)
	}
	if first.Num != second.Num {
		t.Errorf("NOW values differ within one wave: %v vs %v", first.Num, second.Num)
	}
	if calls != 1 {
		t.Errorf("clock called %d times in one wave, want 1", calls)
	}
	if v := wb.Get(at(1, 0)); v.Type != cell.TypeNumber {
		t.Errorf("TODAY = %+v, want number", v)
	}

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if calls != 2 {
		t.Errorf("clock called %d times after two waves, want 2", calls)
	}
	next := wb.Get(at(0, 0))
	if next.Type != cell.TypeNumber || next.Num <= first.Num {
		t.Errorf("second wave NOW = %+v, want > %v", next, first.Num)
	}
	if other := wb.Get(at(0, 1)); other.Num != next.Num {
		t.Errorf("second wave NOW values differ: %v vs %v", next.Num, other.Num)
	}
}
