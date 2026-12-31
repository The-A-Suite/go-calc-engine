package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestCircularReferencesFindsCycles(t *testing.T) {
	wb := New()
	at := func(row, col uint32) cell.Coord { return cell.MakeCoord(0, row, col) }
	if err := wb.SetFormula(at(0, 0), "=B1"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(at(0, 1), "=A1"); err != nil {
		t.Fatal(err)
	}
	// C1 depends on the cycle but is not part of it.
	if err := wb.SetFormula(at(0, 2), "=A1+1"); err != nil {
		t.Fatal(err)
	}
	// Self-reference is a cycle of one cell.
	if err := wb.SetFormula(at(1, 0), "=A2+1"); err != nil {
		t.Fatal(err)
	}
	// D1 is a normal formula with no cycle.
	if err := wb.SetFormula(at(0, 3), "=1+1"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	cycles := wb.CircularReferences()
	if len(cycles) != 2 {
		t.Fatalf("got %d cycle(s): %+v, want 2", len(cycles), cycles)
	}
	if len(cycles[0]) != 2 || cycles[0][0] != at(0, 0) || cycles[0][1] != at(0, 1) {
		t.Fatalf("first cycle = %+v, want [A1 B1]", cycles[0])
	}
	if len(cycles[1]) != 1 || cycles[1][0] != at(1, 0) {
		t.Fatalf("second cycle = %+v, want [A2]", cycles[1])
	}

	// Geometry-only references (ROW/COLUMN/ROWS/COLUMNS) do not create value
	// dependencies, so a self-overlapping geometry range is not circular.
	wbGeom := New()
	if err := wbGeom.SetFormula(cell.MakeCoord(0, 0, 0), "=COLUMNS(A1:A5)+ROW(A1)"); err != nil {
		t.Fatal(err)
	}
	if err := wbGeom.SetFormula(cell.MakeCoord(0, 0, 1), "=ROWS($B$1:B1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := wbGeom.Calculate(); err != nil {
		t.Fatalf("Calculate geometry: %v", err)
	}
	if cycles := wbGeom.CircularReferences(); len(cycles) != 0 {
		t.Fatalf("geometry references reported as cycles: %+v", cycles)
	}
	if got := wbGeom.Get(cell.MakeCoord(0, 0, 0)); got.Type != cell.TypeNumber || got.Num != 2 {
		t.Fatalf("A1 = %+v, want 2", got)
	}
	if got := wbGeom.Get(cell.MakeCoord(0, 0, 1)); got.Type != cell.TypeNumber || got.Num != 1 {
		t.Fatalf("B1 = %+v, want 1", got)
	}

	// Breaking the cycle clears it from the report.
	if err := wb.SetValue(at(0, 1), cell.NewNumber(5)); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	cycles = wb.CircularReferences()
	if len(cycles) != 1 || len(cycles[0]) != 1 || cycles[0][0] != at(1, 0) {
		t.Fatalf("after breaking cycle got %+v, want only A2", cycles)
	}
}
