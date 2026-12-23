package formula

import (
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

type mapSource map[cell.Coord]cell.CellValue

func (m mapSource) CellAt(c cell.Coord) cell.CellValue {
	if v, ok := m[c]; ok {
		return v
	}
	return cell.NewEmpty()
}

// SheetID lets INDIRECT resolve the single "Sheet1" sheet in golden fixtures.
func (m mapSource) SheetID(name string) (uint16, bool) {
	if strings.EqualFold(name, "Sheet1") {
		return 0, true
	}
	return 0, false
}

func run(t *testing.T, in *intern.Interner, src CellSource, f string) cell.CellValue {
	t.Helper()
	v, err := Evaluate(f, 0, src, in)
	if err != nil {
		t.Fatalf("Evaluate(%q): %v", f, err)
	}
	cell.AssertValid(v)
	return v
}

func wantNum(t *testing.T, v cell.CellValue, want float64) {
	t.Helper()
	if v.Type != cell.TypeNumber || v.Num != want {
		t.Errorf("got %+v, want number %v", v, want)
	}
}

func wantErr(t *testing.T, v cell.CellValue, want cell.ErrorCode) {
	t.Helper()
	if v.Type != cell.TypeError || v.Err != want {
		t.Errorf("got %+v, want error %s", v, want)
	}
}

func TestArithmeticPrecedence(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	cases := []struct {
		f    string
		want float64
	}{
		{"=1+2*3", 7},
		{"=(1+2)*3", 9},
		{"=2^3^2", 64}, // left-associative exponentiation quirk
		{"=-2^2", 4},   // unary binds tighter than ^
		{"=0-2^2", -4}, // subtraction binds looser than ^
		{"=50%", 0.5},  // postfix percent
		{"=200*50%", 100},
		{"=--3", 3}, // chained unary
	}
	for _, c := range cases {
		wantNum(t, run(t, in, src, c.f), c.want)
	}
}

func TestErrorPropagation(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantErr(t, run(t, in, src, "=1/0"), cell.ErrDiv0)
	wantErr(t, run(t, in, src, "=#N/A"), cell.ErrNA)
	wantErr(t, run(t, in, src, `=1+"abc"`), cell.ErrValue)
	wantErr(t, run(t, in, src, "=#REF!+1"), cell.ErrRef)
}

func TestTextAndComparison(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	v := run(t, in, src, `="a"&"b"`)
	if v.Type != cell.TypeString || in.Get(v.Handle) != "ab" {
		t.Errorf(`"a"&"b" = %+v`, v)
	}

	v = run(t, in, src, `="a"&1`)
	if v.Type != cell.TypeString || in.Get(v.Handle) != "a1" {
		t.Errorf(`"a"&1 = %+v`, v)
	}

	if v := run(t, in, src, `="Apple"="apple"`); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf(`"Apple"="apple" = %+v, want TRUE`, v)
	}
	if v := run(t, in, src, "=1<2"); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("1<2 = %+v, want TRUE", v)
	}
	if v := run(t, in, src, `=1<"a"`); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf(`1<"a" = %+v, want TRUE (number < text)`, v)
	}
	if v := run(t, in, src, "=1<>1"); v.Type != cell.TypeBool || v.Bool {
		t.Errorf("1<>1 = %+v, want FALSE", v)
	}
}

func TestReferencesAndAggregates(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1), // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2), // A2
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3), // A3
		cell.MakeCoord(0, 0, 1): cell.NewString(in.Intern("x")),
		cell.MakeCoord(0, 0, 2): cell.NewError(cell.ErrDiv0),
	}

	wantNum(t, run(t, in, src, "=A1+1"), 2)
	wantNum(t, run(t, in, src, "=SUM(A1:A3)"), 6)
	wantNum(t, run(t, in, src, "=SUM(A1:A3, 10)"), 16)
	wantNum(t, run(t, in, src, "=AVERAGE(A1:A3)"), 2)
	wantNum(t, run(t, in, src, "=MIN(A1:A3)"), 1)
	wantNum(t, run(t, in, src, "=MAX(A1:A3)"), 3)
	wantNum(t, run(t, in, src, "=COUNT(A1:B1)"), 1)  // B1 is text
	wantNum(t, run(t, in, src, "=COUNTA(A1:B1)"), 2) // B1 counts
	wantNum(t, run(t, in, src, "=ABS(-3)"), 3)
	wantNum(t, run(t, in, src, `=SUM("2",3)`), 5) // direct scalar coercion

	wantErr(t, run(t, in, src, "=SUM(A1:C1)"), cell.ErrDiv0)
}

func TestEmptyRefArithmetic(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantNum(t, run(t, in, src, "=Z99+1"), 1)
}

func TestCompileErrors(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	if _, err := Evaluate("=NOPE(1)", 0, src, in); err == nil {
		t.Error("expected unknown function error")
	}
	if _, err := Evaluate("=1+", 0, src, in); err == nil {
		t.Error("expected syntax error")
	}
	if _, err := Evaluate("=SUM()", 0, src, in); err == nil {
		t.Error("expected arity error for SUM()")
	}
}

func TestInternerCeilingErrors(t *testing.T) {
	src := mapSource{}

	in1 := intern.New()
	in1.SetMaxBytes(3)
	wantErr(t, run(t, in1, src, `="abcd"`), cell.ErrNum)

	in2 := intern.New()
	in2.SetMaxBytes(5)
	wantErr(t, run(t, in2, src, `="ab"&"cd"`), cell.ErrNum)

	in3 := intern.New()
	in3.SetMaxBytes(6)
	wantErr(t, run(t, in3, src, `=UPPER("abcd")`), cell.ErrNum)
}
