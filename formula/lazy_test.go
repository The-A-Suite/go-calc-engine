package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func wantString(t *testing.T, in *intern.Interner, v cell.CellValue, want string) {
	t.Helper()
	if v.Type != cell.TypeString || in.Get(v.Handle) != want {
		t.Errorf("got %+v (%q), want string %q", v, in.Get(v.Handle), want)
	}
}

func wantBool(t *testing.T, v cell.CellValue, want bool) {
	t.Helper()
	if v.Type != cell.TypeBool || v.Bool != want {
		t.Errorf("got %+v, want bool %v", v, want)
	}
}

func TestLazyIF(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=IF(TRUE,1,1/0)"), 1)  // false branch never runs
	wantNum(t, run(t, in, src, "=IF(FALSE,1/0,2)"), 2) // true branch never runs
	wantString(t, in, run(t, in, src, `=IF(1<2,"yes","no")`), "yes")
	wantBool(t, run(t, in, src, "=IF(FALSE,1)"), false)
	wantNum(t, run(t, in, src, "=IF(TRUE,1,2)+10"), 11)
	wantNum(t, run(t, in, src, "=IF(FALSE,1/0,IF(TRUE,5,1/0))"), 5) // nested lazy
}

func TestIFERRORAndIFNA(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=IFERROR(1/0,42)"), 42)
	wantNum(t, run(t, in, src, "=IFERROR(1,42)"), 1)
	wantNum(t, run(t, in, src, "=IFNA(#N/A,7)"), 7)
	wantErr(t, run(t, in, src, "=IFNA(1/0,7)"), cell.ErrDiv0)
	// IFERROR does not trigger on non-errors, and error values propagate lazily.
	wantErr(t, run(t, in, src, "=IFERROR(1/0,2/0)"), cell.ErrDiv0)
}

func TestIFSChooseSwitch(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=IFS(FALSE,1,TRUE,2)"), 2)
	wantErr(t, run(t, in, src, "=IFS(FALSE,1)"), cell.ErrNA)

	wantString(t, in, run(t, in, src, `=CHOOSE(2,"a","b")`), "b")
	wantErr(t, run(t, in, src, `=CHOOSE(5,"a")`), cell.ErrValue)

	wantString(t, in, run(t, in, src, `=SWITCH(2,1,"one",2,"two","other")`), "two")
	wantString(t, in, run(t, in, src, `=SWITCH(9,1,"one","other")`), "other")
	wantErr(t, run(t, in, src, `=SWITCH(9,1,"one")`), cell.ErrNA)
}
