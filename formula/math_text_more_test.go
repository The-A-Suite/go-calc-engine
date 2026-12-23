package formula

import (
	"math"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func wantCloseNum(t *testing.T, v cell.CellValue, want float64) {
	t.Helper()
	if v.Type != cell.TypeNumber || math.Abs(v.Num-want) > 1e-12 {
		t.Errorf("got %+v, want number ~%v", v, want)
	}
}

func TestLogExp(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=EXP(0)"), 1)
	wantCloseNum(t, run(t, in, src, "=EXP(1)"), math.E)
	wantNum(t, run(t, in, src, "=LN(1)"), 0)
	wantErr(t, run(t, in, src, "=LN(0)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=LN(-1)"), cell.ErrNum)
	wantCloseNum(t, run(t, in, src, "=LOG(100)"), 2)
	wantCloseNum(t, run(t, in, src, "=LOG(8,2)"), 3)
	wantCloseNum(t, run(t, in, src, "=LOG10(1000)"), 3)
	wantErr(t, run(t, in, src, "=LOG(8,0)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=LOG(1,1)"), cell.ErrDiv0)
}

func TestCeilingFloorMRound(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=CEILING(2.5,2)"), 4)
	wantNum(t, run(t, in, src, "=CEILING(-2.5,2)"), -2)
	wantNum(t, run(t, in, src, "=CEILING(-2.5,-2)"), -4)
	wantNum(t, run(t, in, src, "=CEILING(2.5,0)"), 0)
	wantErr(t, run(t, in, src, "=CEILING(2.5,-1)"), cell.ErrNum)

	wantNum(t, run(t, in, src, "=FLOOR(2.5,2)"), 2)
	wantNum(t, run(t, in, src, "=FLOOR(-2.5,2)"), -4)
	wantNum(t, run(t, in, src, "=FLOOR(-2.5,-2)"), -2)
	wantErr(t, run(t, in, src, "=FLOOR(2.5,0)"), cell.ErrDiv0)
	wantErr(t, run(t, in, src, "=FLOOR(2.5,-1)"), cell.ErrNum)

	wantNum(t, run(t, in, src, "=MROUND(10,3)"), 9)
	wantNum(t, run(t, in, src, "=MROUND(11,3)"), 12)
	wantNum(t, run(t, in, src, "=MROUND(-10,-3)"), -9)
	wantNum(t, run(t, in, src, "=MROUND(5,0)"), 0)
	wantErr(t, run(t, in, src, "=MROUND(10,-3)"), cell.ErrNum)
}

func TestRoundSnapping(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=ROUND(2.675,2)"), 2.68)
	wantNum(t, run(t, in, src, "=ROUNDUP(2.671,2)"), 2.68)
	wantNum(t, run(t, in, src, "=ROUNDDOWN(2.679,2)"), 2.67)
	wantCloseNum(t, run(t, in, src, "=MROUND(2.675,0.01)"), 2.68)
}

func TestCeilingFloorMath(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=CEILING.MATH(2.5)"), 3)
	wantNum(t, run(t, in, src, "=CEILING.MATH(2.5,2)"), 4)
	wantNum(t, run(t, in, src, "=CEILING.MATH(-2.5)"), -2)
	wantNum(t, run(t, in, src, "=CEILING.MATH(-2.5,2)"), -2)
	wantNum(t, run(t, in, src, "=CEILING.MATH(-2.5,2,-1)"), -4)
	wantNum(t, run(t, in, src, "=CEILING.MATH(2.5,0)"), 0)

	wantNum(t, run(t, in, src, "=FLOOR.MATH(2.5)"), 2)
	wantNum(t, run(t, in, src, "=FLOOR.MATH(2.5,2)"), 2)
	wantNum(t, run(t, in, src, "=FLOOR.MATH(-2.5)"), -3)
	wantNum(t, run(t, in, src, "=FLOOR.MATH(-2.5,2)"), -4)
	wantNum(t, run(t, in, src, "=FLOOR.MATH(-2.5,2,-1)"), -2)
	wantNum(t, run(t, in, src, "=FLOOR.MATH(2.5,0)"), 0)
}

func TestProperReptExact(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantString(t, in, run(t, in, src, `=PROPER("this is a TITLE")`), "This Is A Title")
	wantString(t, in, run(t, in, src, `=PROPER("don't")`), "Don'T") // Excel treats ' as a separator
	wantString(t, in, run(t, in, src, `=PROPER("76BudGet")`), "76Budget")

	wantString(t, in, run(t, in, src, `=REPT("ab",3)`), "ababab")
	wantString(t, in, run(t, in, src, `=REPT("x",0)`), "")
	wantErr(t, run(t, in, src, `=REPT("x",-1)`), cell.ErrValue)

	wantBool(t, run(t, in, src, `=EXACT("a","a")`), true)
	wantBool(t, run(t, in, src, `=EXACT("a","A")`), false)
	wantBool(t, run(t, in, src, `=EXACT(1,"1")`), true)
}

func TestCharCode(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantString(t, in, run(t, in, src, "=CHAR(65)"), "A")
	wantString(t, in, run(t, in, src, "=CHAR(128)"), "€") // Windows-1252
	wantErr(t, run(t, in, src, "=CHAR(0)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=CHAR(256)"), cell.ErrValue)

	wantNum(t, run(t, in, src, `=CODE("A")`), 65)
	wantNum(t, run(t, in, src, `=CODE("€")`), 128)
	wantErr(t, run(t, in, src, `=CODE("")`), cell.ErrValue)
}
