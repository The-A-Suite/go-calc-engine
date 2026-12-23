package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestIncrementalVolatileAndDynamicDeps(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1)) // A1
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2)) // A2
	mustSetValue(t, wb, at(0, 2), cell.NewNumber(1)) // C1
	mustSetFormula(t, wb, at(0, 3), "=SUM(OFFSET($A$1,0,0,C1,1))")
	mustSetFormula(t, wb, at(0, 4), "=D1*10")
	mustSetFormula(t, wb, at(0, 5), "=1+1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 3), 1)
	wantNumber(t, wb, at(0, 4), 10)

	mustSetValue(t, wb, at(0, 2), cell.NewNumber(2))
	if p := wb.Stats().PendingDirtyCount; p != 2 {
		t.Fatalf("PendingDirtyCount = %d, want 2 (D1 volatile + E1 reader)", p)
	}
	patch, err := wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 2 || patch.EvalCount != 2 {
		t.Fatalf("patch metadata = %+v, want 2 dirty/2 eval", patch)
	}
	wantNumber(t, wb, at(0, 3), 3)
	wantNumber(t, wb, at(0, 4), 30)
	wantNumber(t, wb, at(0, 5), 2) // unrelated formula stayed clean
}

func TestIncrementalSpillGrowthExpandsReaders(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2)) // A1
	mustSetFormula(t, wb, at(0, 1), "=SEQUENCE(A1)") // B1 spills B1:B2
	mustSetFormula(t, wb, at(0, 2), "=B3+0")         // C1 reads a would-be ghost
	mustSetFormula(t, wb, at(0, 3), "=1+1")          // D1 unrelated
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 2), 0)

	mustSetValue(t, wb, at(0, 0), cell.NewNumber(3))
	patch, err := wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 2 {
		t.Fatalf("spill growth patch = %+v, want 2 dirty formulas", patch)
	}
	wantNumber(t, wb, at(1, 1), 2)
	wantNumber(t, wb, at(2, 1), 3)
	wantNumber(t, wb, at(0, 2), 3)
	wantNumber(t, wb, at(0, 3), 2)
}

func TestIncrementalDataTableMarginAndReader(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2))  // A1
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(3))  // B1
	mustSetFormula(t, wb, at(2, 2), "=A1*10+B1")      // C3 corner
	mustSetValue(t, wb, at(2, 3), cell.NewNumber(10)) // D3 row margin
	mustSetValue(t, wb, at(2, 4), cell.NewNumber(20)) // E3 row margin
	mustSetValue(t, wb, at(3, 2), cell.NewNumber(1))  // C4 col margin
	mustSetValue(t, wb, at(4, 2), cell.NewNumber(2))  // C5 col margin
	if err := wb.SetArrayFormula(at(3, 3), "=TABLE(A1,B1)", 2, 2); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, at(0, 6), "=SUM(D4:E5)") // G1 table reader
	mustSetFormula(t, wb, at(0, 7), "=1+1")        // H1 unrelated
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 6), 606)

	mustSetValue(t, wb, at(2, 3), cell.NewNumber(30)) // D3 margin
	patch, err := wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.DirtyCount != 2 {
		t.Fatalf("data table patch = %+v, want 2 dirty (corner + reader)", patch)
	}
	wantNumber(t, wb, at(3, 3), 301)
	wantNumber(t, wb, at(4, 3), 302)
	wantNumber(t, wb, at(0, 6), 1006)
	wantNumber(t, wb, at(0, 7), 2)
}

func TestIncrementalCSEFootprintAndDataTableBodyEdits(t *testing.T) {
	// Editing a cell inside a CSE footprint or data-table body is overwritten
	// on the next calculation; the incremental closure must dirty the owner.
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=1+2*3")
	if err := wb.SetArrayFormula(at(0, 0), "=1+2*3", 2, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeError || v.Err != cell.ErrNA {
		t.Fatalf("B1 inside CSE footprint = %+v, want #N/A", v)
	}
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(42))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeError || v.Err != cell.ErrNA {
		t.Fatalf("B1 after incremental recalc = %+v, want #N/A restored", v)
	}

	dt := New()
	mustSetValue(t, dt, at(0, 0), cell.NewNumber(2))  // A1
	mustSetValue(t, dt, at(0, 1), cell.NewNumber(3))  // B1
	mustSetFormula(t, dt, at(2, 2), "=A1*10+B1")      // C3 corner
	mustSetValue(t, dt, at(2, 3), cell.NewNumber(10)) // D3 row margin
	mustSetValue(t, dt, at(3, 2), cell.NewNumber(1))  // C4 col margin
	if err := dt.SetArrayFormula(at(3, 3), "=TABLE(A1,B1)", 1, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := dt.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, dt, at(3, 3), 101)
	mustSetValue(t, dt, at(3, 3), cell.NewNumber(99))
	if _, err := dt.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, dt, at(3, 3), 101)
}

func TestIncrementalBlockedSpillNewBlocker(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 1), "=SEQUENCE(3,2)") // B1 would spill B1:C3
	if err := wb.SetArrayFormula(at(2, 0), "=SEQUENCE(3,1)", 1, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if blocker, ok := wb.SpillBlocker(at(0, 1)); !ok || blocker != at(2, 1) {
		t.Fatalf("initial B1 blocker = (%v,%v), want B3", blocker, ok)
	}
	// C1 lies earlier in B1's would-be spill rectangle and becomes the new
	// first blocker; the blocked anchor must be retried incrementally.
	mustSetValue(t, wb, at(0, 2), cell.NewNumber(8))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if blocker, ok := wb.SpillBlocker(at(0, 1)); !ok || blocker != at(0, 2) {
		t.Fatalf("updated B1 blocker = (%v,%v), want C1", blocker, ok)
	}
}
