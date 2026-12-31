package engine

import (
	"errors"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestDynamicArraySpillAndSpillRef(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(3,2)")
	mustSetFormula(t, wb, at(0, 3), "=SUM(A1#)") // D1
	mustSetFormula(t, wb, at(0, 4), "=SUM(ANCHORARRAY(A1))")
	mustSetFormula(t, wb, at(1, 4), "=INDEX(ANCHORARRAY(A1),2,1)")
	mustSetFormula(t, wb, at(2, 4), "=ANCHORARRAY(42)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 1)
	wantNumber(t, wb, at(0, 1), 2)
	wantNumber(t, wb, at(1, 0), 3)
	wantNumber(t, wb, at(2, 1), 6)
	wantNumber(t, wb, at(0, 3), 21)
	wantNumber(t, wb, at(0, 4), 21)
	wantNumber(t, wb, at(1, 4), 3)
	if v := wb.Get(at(2, 4)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("ANCHORARRAY non-reference = %+v, want #REF!", v)
	}

	snap := wb.PublishSnapshot()
	rect, ok := snap.Spills[at(0, 0)]
	if !ok || rect.R1 != 0 || rect.R2 != 2 || rect.C1 != 0 || rect.C2 != 1 {
		t.Fatalf("snapshot spill rect = %+v, %v", rect, ok)
	}
	if _, isFormula := snap.Formulas[at(1, 0)]; isFormula {
		t.Error("spill ghost must not be recorded as a formula")
	}
	if v := snap.CellAt(at(1, 0)); v.Type != cell.TypeNumber || v.Num != 3 {
		t.Errorf("snapshot ghost value = %+v, want 3", v)
	}
}

func TestSpillBlockedAnchor(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(5)) // A2 blocks A1:A3
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(3)")
	mustSetFormula(t, wb, at(0, 1), "=A1#")
	mustSetFormula(t, wb, at(0, 2), "=ISBLANK(A3)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	v := wb.Get(at(0, 0))
	if v.Type != cell.TypeError || v.Err != cell.ErrSpill {
		t.Fatalf("A1 = %+v, want #SPILL!", v)
	}
	wantNumber(t, wb, at(1, 0), 5)
	if v := wb.Get(at(2, 0)); v.Type != cell.TypeEmpty {
		t.Errorf("blocked would-be ghost A3 = %+v, want empty", v)
	}
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeError || v.Err != cell.ErrSpill {
		t.Errorf("A1# = %+v, want #SPILL!", v)
	}
	if v := wb.Get(at(0, 2)); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("ISBLANK(A3) = %+v, want TRUE", v)
	}

	// Removing the blocker lets the anchor spill on the next calculate.
	if err := wb.Clear(at(1, 0)); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 1)
	wantNumber(t, wb, at(1, 0), 2)
	wantNumber(t, wb, at(2, 0), 3)
}

func TestSpillGhostWriteProtection(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(3)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if err := wb.SetValue(at(1, 0), cell.NewNumber(9)); !errors.Is(err, ErrSpillProtected) {
		t.Errorf("SetValue ghost err = %v, want ErrSpillProtected", err)
	}
	if err := wb.SetFormula(at(2, 0), "=1+1"); !errors.Is(err, ErrSpillProtected) {
		t.Errorf("SetFormula ghost err = %v, want ErrSpillProtected", err)
	}

	// Overwriting the anchor clears the old footprint immediately.
	if err := wb.SetValue(at(0, 0), cell.NewNumber(7)); err != nil {
		t.Fatalf("SetValue anchor: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 7)
	if v := wb.Get(at(1, 0)); v.Type != cell.TypeEmpty {
		t.Errorf("old ghost A2 = %+v, want empty", v)
	}

	// Shrinking a spill clears the removed ghost cells.
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(3)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(2)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(1, 0), 2)
	if v := wb.Get(at(2, 0)); v.Type != cell.TypeEmpty {
		t.Errorf("shrunk ghost A3 = %+v, want empty", v)
	}
}

func TestSpillDependencyOrdering(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 1), "=C2+1") // B1 sorts before anchor C1
	mustSetFormula(t, wb, at(0, 2), "=SEQUENCE(3)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 2), 1)
	wantNumber(t, wb, at(1, 2), 2)
	wantNumber(t, wb, at(0, 1), 3)
}

func TestSpillBlockedByFormulaCell(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 1), "=1+1") // B1 formula blocks A1's 1x2 spill
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(1,2)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeError || v.Err != cell.ErrSpill {
		t.Errorf("A1 = %+v, want #SPILL!", v)
	}
	wantNumber(t, wb, at(0, 1), 2)
}

func TestNestedArrayAndLambdaRejectedAtCommit(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=MAKEARRAY(2,2,LAMBDA(r,c,SEQUENCE(2)))")
	mustSetFormula(t, wb, at(0, 2), "=LAMBDA(x,x)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeError || v.Err != cell.ErrCalc {
		t.Errorf("nested array = %+v, want #CALC!", v)
	}
	if v := wb.Get(at(0, 2)); v.Type != cell.TypeError || v.Err != cell.ErrValue {
		t.Errorf("bare lambda = %+v, want #VALUE!", v)
	}
}

func TestDefinedNameLambdaRecursion(t *testing.T) {
	wb := New()
	if err := wb.SetName(DefinedName{Name: "Fact", Sheet: -1, Formula: "=LAMBDA(n, IF(n<=1, 1, n*Fact(n-1)))"}); err != nil {
		t.Fatalf("SetName: %v", err)
	}
	mustSetFormula(t, wb, at(0, 0), "=Fact(5)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 120)

	// A non-tail recursive defined-name lambda reaches past the parser nesting
	// cap through the heap-backed VM call stack.
	if err := wb.SetName(DefinedName{Name: "Recur", Sheet: -1, Formula: "=LAMBDA(n, IF(n=0, 0, 1+Recur(n-1)))"}); err != nil {
		t.Fatalf("SetName Recur: %v", err)
	}
	mustSetFormula(t, wb, at(1, 0), "=Recur(1000)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(1, 0), 1000)
}

func TestSpillPatchIncludesGhosts(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(3)")
	patch, err := wb.Calculate()
	if err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	seen := map[cell.Coord]bool{}
	for _, pc := range patch.Cells {
		seen[pc.Coord] = true
	}
	for _, c := range []cell.Coord{at(0, 0), at(1, 0), at(2, 0)} {
		if !seen[c] {
			t.Errorf("patch missing spill cell %v", c)
		}
	}
}

func TestArrayCriteriaSpill(t *testing.T) {
	wb := New()
	for r := uint32(0); r < 4; r++ {
		mustSetValue(t, wb, at(r, 1), cell.NewNumber(float64(r+1))) // B1:B4 = 1..4
	}
	mustSetValue(t, wb, at(0, 2), cell.NewString(wb.Intern(">1"))) // C1
	mustSetValue(t, wb, at(1, 2), cell.NewString(wb.Intern("<3"))) // C2
	mustSetFormula(t, wb, at(0, 0), "=COUNTIF(B1:B4, C1:C2)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 3)
	wantNumber(t, wb, at(1, 0), 2)
}

func TestCSEArrayFormula(t *testing.T) {
	wb := New()
	if err := wb.SetArrayFormula(at(0, 0), "=SEQUENCE(2,2)", 3, 3); err != nil {
		t.Fatalf("SetArrayFormula: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 1)
	wantNumber(t, wb, at(0, 1), 2)
	wantNumber(t, wb, at(1, 0), 3)
	wantNumber(t, wb, at(1, 1), 4)
	// Unfilled footprint cells receive #N/A; the anchor never reports #SPILL!.
	if v := wb.Get(at(0, 2)); v.Type != cell.TypeError || v.Err != cell.ErrNA {
		t.Errorf("CSE unfilled C1 = %+v, want #N/A", v)
	}
	if v := wb.Get(at(2, 2)); v.Type != cell.TypeError || v.Err != cell.ErrNA {
		t.Errorf("CSE unfilled C3 = %+v, want #N/A", v)
	}
	snap := wb.PublishSnapshot()
	rect, ok := snap.ArrayRefs[at(0, 0)]
	if !ok || rect.R2 != 2 || rect.C2 != 2 {
		t.Errorf("snapshot array ref = %+v, %v", rect, ok)
	}
}

func TestCSEArrayReferenceBody(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 3), cell.NewNumber(7))
	mustSetValue(t, wb, at(1, 3), cell.NewNumber(8))
	// A CSE array whose body is a plain reference materializes the referenced
	// rectangle instead of collapsing to a scalar: {=D1:D2} fills both cells.
	if err := wb.SetArrayFormula(at(0, 0), "=D1:D2", 2, 1); err != nil {
		t.Fatalf("SetArrayFormula: %v", err)
	}
	// A referenced blank contributes 0, and a result larger than the footprint
	// is clipped to the footprint rather than filled with #N/A.
	if err := wb.SetArrayFormula(at(0, 1), "=D1:E2", 2, 1); err != nil {
		t.Fatalf("SetArrayFormula truncate: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 7)
	wantNumber(t, wb, at(1, 0), 8)
	wantNumber(t, wb, at(0, 1), 7)
	wantNumber(t, wb, at(1, 1), 8)
}

func TestSpillRefOnFootprintRange(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(3,2)")
	mustSetFormula(t, wb, at(0, 3), "=SUM((A1:B3)#)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 3), 21)
}

func TestSpillRefOnScalarIsRefError(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(5))
	mustSetFormula(t, wb, at(0, 1), "=A1#")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Errorf("A1# on scalar = %+v, want #REF!", v)
	}
}

func TestImplicitIntersectionOnSpillRef(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(3)")
	mustSetFormula(t, wb, at(0, 1), "=@A1#")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 1), 1)
}

func BenchmarkDynamicArraySpill_10k(b *testing.B) {
	wb := New()
	if err := wb.SetFormula(at(0, 0), "=SEQUENCE(10000,1)"); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := wb.Calculate(); err != nil {
			b.Fatal(err)
		}
	}
}
