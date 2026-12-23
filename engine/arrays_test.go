package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestArrayFormulasInWorkbook(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2))
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(3))
	mustSetFormula(t, wb, at(0, 1), "=SUM(A1:A3+1)")
	mustSetFormula(t, wb, at(1, 1), "=SUM(ABS(A1:A3))")
	mustSetFormula(t, wb, at(2, 1), "=SUM(IF(A1:A3>1,A1:A3,0))")
	mustSetFormula(t, wb, at(3, 1), "=SUM(MMULT({1,2;3,4},{5,6;7,8}))")
	mustSetFormula(t, wb, at(4, 1), "=SUM(TRANSPOSE({1,2,3}))")

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 1), 9)
	wantNumber(t, wb, at(1, 1), 6)
	wantNumber(t, wb, at(2, 1), 5)
	wantNumber(t, wb, at(3, 1), 134)
	wantNumber(t, wb, at(4, 1), 6)
}
