package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestLegacyOperatorImplicitIntersection(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2))
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(3))
	wb.SetLegacyFormulaOps(true)

	// Plain formula: range operands implicit-intersect at the formula cell.
	mustSetFormula(t, wb, at(0, 1), "=A1:A3+1")                              // B1 -> A1+1 = 2
	mustSetFormula(t, wb, at(4, 1), "=A1:A3+1")                              // B5 outside rows 1..3 -> #VALUE!
	mustSetFormula(t, wb, at(0, 3), "=MATCH(1,IF(A1:A3=2,IF(A1:A3=2,1)),0)") // D1: row 1 -> #N/A
	mustSetFormula(t, wb, at(1, 3), "=MATCH(1,IF(A1:A3=2,IF(A1:A3=2,1)),0)") // D2: row 2 -> 1

	// CSE array formulas are exempt from legacy intersection.
	if err := wb.SetArrayFormula(at(5, 0), "=A1:A3+1", 3, 1); err != nil {
		t.Fatalf("SetArrayFormula: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 1), 2)
	wantErrCode(t, wb, at(4, 1), cell.ErrValue)
	wantErrCode(t, wb, at(0, 3), cell.ErrNA)
	wantNumber(t, wb, at(1, 3), 1)
	wantNumber(t, wb, at(5, 0), 2)
	wantNumber(t, wb, at(6, 0), 3)
	wantNumber(t, wb, at(7, 0), 4)
}

func TestLegacyArrayContextFunctionArgs(t *testing.T) {
	wb := New()
	for i, v := range []float64{1, 2, 3} {
		mustSetValue(t, wb, cell.MakeCoord(0, uint32(i), 0), cell.NewNumber(v))
	}
	wb.SetLegacyFormulaOps(true)

	// SUMPRODUCT, LOOKUP, and the INDEX(array,) array-context idiom evaluate
	// their arguments as arrays even in legacy formulas, so ranges that do
	// not intersect the formula row must not implicit-intersect.
	mustSetFormula(t, wb, at(9, 1), "=SUMPRODUCT((A1:A3>2)*A1:A3)")     // B10 -> 3
	mustSetFormula(t, wb, at(9, 2), "=LOOKUP(2,1/(A1:A3<>\"\"),A1:A3)") // C10 -> 3
	mustSetFormula(t, wb, at(9, 3), "=MATCH(TRUE,INDEX(A1:A3>2,),0)")   // D10 -> 3
	mustSetFormula(t, wb, at(9, 4), "=INDEX(A1:A3,MATCH(2,A1:A3,0))")   // E10 -> 2
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(9, 1), 3)
	wantNumber(t, wb, at(9, 2), 3)
	wantNumber(t, wb, at(9, 3), 3)
	wantNumber(t, wb, at(9, 4), 2)
}

func TestLegacyDynamicArrayAnchorExempt(t *testing.T) {
	wb := New()
	for i, v := range []float64{1, 2, 3} {
		mustSetValue(t, wb, cell.MakeCoord(0, uint32(i), 0), cell.NewNumber(v))
	}
	wb.SetLegacyFormulaOps(true)
	mustSetFormula(t, wb, at(0, 1), "=A1:A3+1") // B1: dynamic array spills B1:B3
	wb.MarkDynamicArrayAnchor(at(0, 1))
	mustSetFormula(t, wb, at(0, 3), "=A1:A3+1") // D1: plain legacy formula intersects at row 1
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 1), 2)
	wantNumber(t, wb, at(1, 1), 3)
	wantNumber(t, wb, at(2, 1), 4)
	wantNumber(t, wb, at(0, 3), 2)
}

func TestLegacyCriteriaRefImplicitIntersection(t *testing.T) {
	wb := New()
	colors := []string{"B", "B", "A", "C"}
	for i, c := range colors {
		mustSetValue(t, wb, cell.MakeCoord(0, uint32(i), 2), cell.NewString(wb.Intern(c)))
		mustSetValue(t, wb, cell.MakeCoord(0, uint32(i), 3), cell.NewNumber(10))
	}
	mustSetValue(t, wb, cell.MakeCoord(0, 0, 5), cell.NewString(wb.Intern("A")))
	mustSetValue(t, wb, cell.MakeCoord(0, 1, 5), cell.NewString(wb.Intern("C")))
	wb.SetLegacyFormulaOps(true)

	// G1 row 1 intersects F1:F3 -> criterion F1 = "A" -> row 3 matches (10).
	mustSetFormula(t, wb, cell.MakeCoord(0, 0, 6), "=SUMIFS(D1:D4,C1:C4,F1:F3)")
	// G6 row 6 does not intersect F1:F3 -> implicit intersection fails, which
	// becomes an error criterion matching no ordinary cell -> 0.
	mustSetFormula(t, wb, cell.MakeCoord(0, 5, 6), "=SUMIFS(D1:D4,C1:C4,F1:F3)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, cell.MakeCoord(0, 0, 6), 10)
	wantNumber(t, wb, cell.MakeCoord(0, 5, 6), 0)
}
