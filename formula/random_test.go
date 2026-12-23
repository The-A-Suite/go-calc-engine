package formula

import (
	"math"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func runRandomAt(t *testing.T, in *intern.Interner, src CellSource, at cell.Coord, seed, epoch uint64, f string) cell.CellValue {
	t.Helper()
	n, err := Parse(f, at.Sheet())
	if err != nil {
		t.Fatalf("Parse(%q): %v", f, err)
	}
	p, err := Compile(n)
	if err != nil {
		t.Fatalf("Compile(%q): %v", f, err)
	}
	vm := NewVM(in, src)
	vm.SetCurrentCell(at)
	vm.SetRandomSeed(seed, epoch)
	v, err := vm.Run(p)
	if err != nil {
		t.Fatalf("Run(%q): %v", f, err)
	}
	cell.AssertValid(v)
	return v
}

func TestRandAndRandBetween(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	at := cell.MakeCoord(0, 0, 0)

	v1 := runRandomAt(t, in, src, at, 42, 1, "=RAND()")
	if v1.Type != cell.TypeNumber || v1.Num < 0 || v1.Num >= 1 {
		t.Fatalf("RAND() = %+v, want number in [0,1)", v1)
	}
	v2 := runRandomAt(t, in, src, at, 42, 1, "=RAND()")
	if v1.Num != v2.Num {
		t.Errorf("RAND() not deterministic: %v vs %v", v1.Num, v2.Num)
	}
	v3 := runRandomAt(t, in, src, cell.MakeCoord(0, 0, 1), 42, 1, "=RAND()")
	if v3.Num == v1.Num {
		t.Errorf("different anchor produced same RAND value %v", v3.Num)
	}
	v4 := runRandomAt(t, in, src, at, 42, 2, "=RAND()")
	if v4.Num == v1.Num {
		t.Errorf("different epoch produced same RAND value %v", v4.Num)
	}

	rb := runRandomAt(t, in, src, at, 7, 1, "=RANDBETWEEN(1,10)")
	if rb.Type != cell.TypeNumber || rb.Num < 1 || rb.Num > 10 || math.Trunc(rb.Num) != rb.Num {
		t.Fatalf("RANDBETWEEN(1,10) = %+v", rb)
	}
	rb2 := runRandomAt(t, in, src, at, 7, 1, "=RANDBETWEEN(1,10)")
	if rb.Num != rb2.Num {
		t.Errorf("RANDBETWEEN not deterministic: %v vs %v", rb.Num, rb2.Num)
	}
	fixed := runRandomAt(t, in, src, at, 7, 1, "=RANDBETWEEN(5,5)")
	if fixed.Type != cell.TypeNumber || fixed.Num != 5 {
		t.Errorf("RANDBETWEEN(5,5) = %+v, want 5", fixed)
	}
	rounded := runRandomAt(t, in, src, at, 7, 1, "=RANDBETWEEN(1.2,3.8)")
	if rounded.Type != cell.TypeNumber || rounded.Num < 2 || rounded.Num > 3 {
		t.Errorf("RANDBETWEEN(1.2,3.8) = %+v, want 2 or 3", rounded)
	}
	wantErr(t, runRandomAt(t, in, src, at, 7, 1, "=RANDBETWEEN(5,1)"), cell.ErrNum)
	wantErr(t, runRandomAt(t, in, src, at, 7, 1, "=RANDBETWEEN(1.2,1.8)"), cell.ErrNum)
}
