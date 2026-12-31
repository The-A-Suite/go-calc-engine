package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestFormulaBlankResultIsZero(t *testing.T) {
	wb := New()
	at := cell.MakeCoord(0, 0, 0) // A1
	if err := wb.SetFormula(at, "=B1"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(cell.MakeCoord(0, 1, 0), `=IF(TRUE,B1,"")`); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(cell.MakeCoord(0, 2, 0), `=IF(TRUE,"","x")`); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	// A scalar formula returning a blank reference evaluates to numeric 0.
	if got := wb.Get(at); got.Type != cell.TypeNumber || got.Num != 0 {
		t.Fatalf("=B1 (blank B1) = %+v, want number 0", got)
	}
	if got := wb.Get(cell.MakeCoord(0, 1, 0)); got.Type != cell.TypeNumber || got.Num != 0 {
		t.Fatalf(`=IF(TRUE,B1,"") = %+v, want number 0`, got)
	}
	// An explicit empty string stays text.
	got := wb.Get(cell.MakeCoord(0, 2, 0))
	if got.Type != cell.TypeString || wb.in.Get(got.Handle) != "" {
		t.Fatalf(`=IF(TRUE,"","x") = %+v, want empty string`, got)
	}
}
