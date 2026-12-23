package formula

import (
	"math"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestMathParityExtensions(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantNum(t, run(t, in, src, "=QUOTIENT(10,3)"), 3)
	wantNum(t, run(t, in, src, "=QUOTIENT(-10,3)"), -3)
	wantErr(t, run(t, in, src, "=QUOTIENT(5,0)"), cell.ErrDiv0)
	wantNum(t, run(t, in, src, "=EVEN(1.5)"), 2)
	wantNum(t, run(t, in, src, "=EVEN(-1.5)"), -2)
	wantNum(t, run(t, in, src, "=ODD(1.5)"), 3)
	wantNum(t, run(t, in, src, "=ODD(0)"), 1)
	wantNum(t, run(t, in, src, "=FACTDOUBLE(6)"), 48)
	wantNum(t, run(t, in, src, "=FACTDOUBLE(7)"), 105)
	wantNum(t, run(t, in, src, "=COMBIN(8,2)"), 28)
	wantNum(t, run(t, in, src, "=PERMUT(8,2)"), 56)
	wantErr(t, run(t, in, src, "=COMBIN(2,3)"), cell.ErrNum)
	wantApprox(t, run(t, in, src, "=RADIANS(180)"), math.Pi, 1e-12)
	wantApprox(t, run(t, in, src, "=DEGREES(PI())"), 180, 1e-12)
	wantApprox(t, run(t, in, src, "=SIN(PI()/2)"), 1, 1e-12)
	wantApprox(t, run(t, in, src, "=COS(PI())"), -1, 1e-12)
	wantApprox(t, run(t, in, src, "=ATAN2(1,1)"), math.Pi/4, 1e-12)
	wantApprox(t, run(t, in, src, "=ATAN2(0,1)"), math.Pi/2, 1e-12)
	wantErr(t, run(t, in, src, "=ATAN2(0,0)"), cell.ErrDiv0)
	wantErr(t, run(t, in, src, "=ASIN(2)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=ACOS(-2)"), cell.ErrNum)
}

func TestStatsTextAndLookupExtensions(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 5):  cell.NewNumber(1),
		cell.MakeCoord(0, 1, 5):  cell.NewNumber(2),
		cell.MakeCoord(0, 2, 5):  cell.NewNumber(3),
		cell.MakeCoord(0, 3, 5):  cell.NewNumber(4),
		cell.MakeCoord(0, 4, 5):  cell.NewNumber(5),
		cell.MakeCoord(0, 0, 17): cell.NewNumber(10),
		cell.MakeCoord(0, 1, 17): cell.NewNumber(20),
		cell.MakeCoord(0, 2, 17): cell.NewNumber(30),
		cell.MakeCoord(0, 3, 17): cell.NewNumber(40),
		cell.MakeCoord(0, 0, 16): cell.NewString(in.Intern("apple")),
		cell.MakeCoord(0, 1, 16): cell.NewString(in.Intern("banana")),
		cell.MakeCoord(0, 2, 16): cell.NewString(in.Intern("cherry")),
		cell.MakeCoord(0, 3, 16): cell.NewString(in.Intern("date")),
		cell.MakeCoord(0, 0, 12): cell.NewNumber(1), cell.MakeCoord(0, 0, 13): cell.NewNumber(2),
		cell.MakeCoord(0, 1, 12): cell.NewNumber(10), cell.MakeCoord(0, 1, 13): cell.NewNumber(20),
		cell.MakeCoord(0, 2, 12): cell.NewNumber(100), cell.MakeCoord(0, 2, 13): cell.NewNumber(200),
	}
	wantNum(t, run(t, in, src, "=AVEDEV(F1:F5)"), 1.2)
	wantNum(t, run(t, in, src, "=DEVSQ(F1:F5)"), 10)
	wantErr(t, run(t, in, src, "=AVEDEV(X99:X99)"), cell.ErrNum)
	// LEFT/RIGHT default num_chars to 1; INDEX accepts 0 on a single-dimension axis.
	wantString(t, in, run(t, in, src, `=LEFT("alpha")`), "a")
	wantString(t, in, run(t, in, src, `=RIGHT("alpha")`), "a")
	wantNum(t, run(t, in, src, "=INDEX(F1:F5,3,0)"), 3)
	// LOOKUP vector, result-vector, and array forms.
	wantString(t, in, run(t, in, src, "=LOOKUP(25,R1:R4,Q1:Q4)"), "banana")
	wantNum(t, run(t, in, src, "=LOOKUP(25,R1:R4)"), 20)
	wantNum(t, run(t, in, src, "=LOOKUP(20,M1:N3)"), 20)
	wantErr(t, run(t, in, src, "=LOOKUP(5,R1:R4)"), cell.ErrNA)
	// YEARFRAC actual/actual basis 1 averages all years spanned inclusive.
	wantApprox(t, run(t, in, src, "=YEARFRAC(DATE(2020,1,1),DATE(2024,1,1),1)"), 3.99835796387521, 1e-12)
}
