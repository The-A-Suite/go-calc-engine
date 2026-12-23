package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestTextFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewString(in.Intern("x")),
		cell.MakeCoord(0, 1, 0): cell.NewString(in.Intern("y")),
	}

	wantNum(t, run(t, in, src, `=LEN("abc")`), 3)
	wantNum(t, run(t, in, src, `=LEN("😀")`), 2) // astral char = 2 UTF-16 units

	wantString(t, in, run(t, in, src, `=LEFT("😀ab",2)`), "😀") // 2 UTF-16 units
	wantString(t, in, run(t, in, src, `=LEFT("abc",10)`), "abc")
	wantErr(t, run(t, in, src, `=LEFT("abc",-1)`), cell.ErrValue)

	wantString(t, in, run(t, in, src, `=RIGHT("abcdef",2)`), "ef")
	wantString(t, in, run(t, in, src, `=MID("abcdef",2,3)`), "bcd")
	wantErr(t, run(t, in, src, `=MID("abc",0,1)`), cell.ErrValue)

	wantString(t, in, run(t, in, src, `=TRIM("  a   b  ")`), "a b")
	wantString(t, in, run(t, in, src, `=UPPER("aBc")`), "ABC")
	wantString(t, in, run(t, in, src, `=LOWER("AbC")`), "abc")

	wantString(t, in, run(t, in, src, `=CONCAT("a",1,TRUE)`), "a1TRUE")
	wantString(t, in, run(t, in, src, `=CONCAT(A1:A2)`), "xy")
}

func TestLogicalFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantBool(t, run(t, in, src, "=AND(TRUE,1)"), true)
	wantBool(t, run(t, in, src, "=AND(TRUE,0)"), false)
	wantBool(t, run(t, in, src, "=OR(FALSE,0)"), false)
	wantBool(t, run(t, in, src, "=OR(FALSE,1)"), true)
	wantErr(t, run(t, in, src, `=AND(TRUE,"abc")`), cell.ErrValue)
	wantBool(t, run(t, in, src, "=NOT(FALSE)"), true)
	wantBool(t, run(t, in, src, "=TRUE()"), true)
	wantBool(t, run(t, in, src, "=FALSE()"), false)
}

func TestInfoFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantBool(t, run(t, in, src, "=ISBLANK(Z99)"), true)
	wantBool(t, run(t, in, src, `=ISBLANK("")`), false)
	wantBool(t, run(t, in, src, "=ISNUMBER(1)"), true)
	wantBool(t, run(t, in, src, `=ISTEXT("a")`), true)
	wantBool(t, run(t, in, src, "=ISLOGICAL(TRUE)"), true)
	wantBool(t, run(t, in, src, "=ISERROR(1/0)"), true)
	wantBool(t, run(t, in, src, "=ISERR(#N/A)"), false)
	wantBool(t, run(t, in, src, "=ISNA(#N/A)"), true)
	wantBool(t, run(t, in, src, "=ISNA(1/0)"), false)
}

func TestMathFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=ROUND(2.5,0)"), 3) // half away from zero
	wantNum(t, run(t, in, src, "=ROUND(-2.5,0)"), -3)
	wantNum(t, run(t, in, src, "=ROUND(1.2345,2)"), 1.23)
	wantNum(t, run(t, in, src, "=INT(-1.5)"), -2) // floor toward -infinity
	wantNum(t, run(t, in, src, "=MOD(-3,2)"), 1)  // sign follows divisor
	wantErr(t, run(t, in, src, "=MOD(3,0)"), cell.ErrDiv0)
	wantNum(t, run(t, in, src, "=POWER(2,10)"), 1024)
	wantNum(t, run(t, in, src, "=SQRT(9)"), 3)
	wantErr(t, run(t, in, src, "=SQRT(-1)"), cell.ErrNum)
	wantNum(t, run(t, in, src, "=SIGN(-5)"), -1)
}
