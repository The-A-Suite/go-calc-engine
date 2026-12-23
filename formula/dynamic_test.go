package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestDynamicDepRecording(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1), // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2), // A2
	}

	runProgram := func(f string) []RangeRect {
		n, err := Parse(f, 0)
		if err != nil {
			t.Fatalf("Parse(%q): %v", f, err)
		}
		p, err := Compile(n)
		if err != nil {
			t.Fatalf("Compile(%q): %v", f, err)
		}
		vm := NewVM(in, src)
		vm.SetCurrentCell(cell.MakeCoord(0, 0, 0))
		if _, err := vm.Run(p); err != nil {
			t.Fatalf("Run(%q): %v", f, err)
		}
		return vm.DynamicDeps()
	}

	deps := runProgram("=OFFSET(A1,0,0,2,2)")
	if len(deps) != 1 {
		t.Fatalf("OFFSET deps = %+v, want 1", deps)
	}
	want := RangeRect{Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 1}
	if deps[0] != want {
		t.Errorf("OFFSET dep = %+v, want %+v", deps[0], want)
	}

	deps = runProgram(`=INDIRECT("A2")`)
	if len(deps) != 1 || deps[0].R1 != 1 || deps[0].R2 != 1 {
		t.Errorf("INDIRECT deps = %+v", deps)
	}

	if deps := runProgram("=1+1"); len(deps) != 0 {
		t.Errorf("static formula recorded dynamic deps: %+v", deps)
	}
}
