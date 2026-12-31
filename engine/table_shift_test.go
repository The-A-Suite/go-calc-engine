package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestTableCalculatedColumnShiftsRelativeRows(t *testing.T) {
	wb := New()
	for c, name := range []string{"Item", "Qty", "Total"} {
		_ = wb.SetValue(cell.MakeCoord(0, 0, uint32(c)), cell.NewString(wb.Intern(name)))
	}
	_ = wb.SetValue(cell.MakeCoord(0, 1, 0), cell.NewString(wb.Intern("Apple")))
	_ = wb.SetValue(cell.MakeCoord(0, 1, 1), cell.NewNumber(2))
	_ = wb.SetValue(cell.MakeCoord(0, 2, 0), cell.NewString(wb.Intern("Banana")))
	_ = wb.SetValue(cell.MakeCoord(0, 2, 1), cell.NewNumber(3))
	if err := wb.SetTable(Table{
		Name: "Sales", Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 2,
		HeaderRows: 1,
		Columns:    []string{"Item", "Qty", "Total"},
		CalculatedColumns: map[string]string{
			"Total": "=B2*10",
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(cell.MakeCoord(0, 1, 2)); v.Type != cell.TypeNumber || v.Num != 20 {
		t.Fatalf("C2 = %+v, want 20", v)
	}
	if v := wb.Get(cell.MakeCoord(0, 2, 2)); v.Type != cell.TypeNumber || v.Num != 30 {
		t.Fatalf("C3 = %+v, want 30 (relative B2 should shift to B3)", v)
	}
	if _, err := wb.AppendTableRow("Sales", TableRow{"Item": cell.NewString(wb.Intern("Cherry")), "Qty": cell.NewNumber(4)}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(cell.MakeCoord(0, 3, 2)); v.Type != cell.TypeNumber || v.Num != 40 {
		t.Fatalf("C4 = %+v, want 40", v)
	}
}
