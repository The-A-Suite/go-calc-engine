package formula

import (
	"math"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestMoreAggregates(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(2),              // A1
		cell.MakeCoord(0, 1, 0): cell.NewString(in.Intern("x")), // A2
		cell.MakeCoord(0, 2, 0): cell.NewBool(true),             // A3
		cell.MakeCoord(0, 3, 0): cell.NewNumber(4),              // A4
		cell.MakeCoord(0, 0, 1): cell.NewNumber(4),              // B1
		cell.MakeCoord(0, 1, 1): cell.NewNumber(5),              // B2
		cell.MakeCoord(0, 2, 1): cell.NewNumber(6),              // B3
	}

	wantNum(t, run(t, in, src, "=PRODUCT()"), 0)
	wantNum(t, run(t, in, src, "=PRODUCT(2,3,4)"), 24)
	wantNum(t, run(t, in, src, "=PRODUCT(2,3,\"4\")"), 24)
	wantNum(t, run(t, in, src, "=PRODUCT(A1:A4)"), 8) // text/logical ignored

	wantNum(t, run(t, in, src, "=SUMPRODUCT(A1:A3,B1:B3)"), 14) // 2*4 + 1*5 + 0*6
	wantNum(t, run(t, in, src, "=SUMPRODUCT(A1:A3)"), 3)
	wantNum(t, run(t, in, src, "=SUMPRODUCT(2,3)"), 6)
	wantNum(t, run(t, in, src, `=SUMPRODUCT("3")`), 3)
	wantErr(t, run(t, in, src, `=SUMPRODUCT("x")`), cell.ErrValue)
	wantErr(t, run(t, in, src, "=SUMPRODUCT(A1:A3,B1:B2)"), cell.ErrValue)

	wantNum(t, run(t, in, src, "=SUBTOTAL(9,A1:A4)"), 6)   // SUM ignores the logical
	wantNum(t, run(t, in, src, "=SUBTOTAL(2,A1:A4)"), 2)   // COUNT
	wantNum(t, run(t, in, src, "=SUBTOTAL(3,A1:A4)"), 4)   // COUNTA
	wantNum(t, run(t, in, src, "=SUBTOTAL(1,A1:A4)"), 3)   // AVERAGE
	wantNum(t, run(t, in, src, "=SUBTOTAL(109,A1:A4)"), 6) // 100-series hides nothing here
	wantErr(t, run(t, in, src, "=SUBTOTAL(0,A1:A4)"), cell.ErrValue)

	wantCloseNum(t, run(t, in, src, "=PI()"), math.Pi)
	wantNum(t, run(t, in, src, "=GCD(12,8)"), 4)
	wantNum(t, run(t, in, src, "=GCD(12.9,8.1)"), 4)
	wantNum(t, run(t, in, src, "=GCD(0,0)"), 0)
	wantErr(t, run(t, in, src, "=GCD(12,-8)"), cell.ErrNum)
	wantNum(t, run(t, in, src, "=LCM(4,6)"), 12)
	wantNum(t, run(t, in, src, "=LCM(0,5)"), 0)
	wantNum(t, run(t, in, src, "=LCM(1000000000,3)"), 3000000000)
	wantErr(t, run(t, in, src, "=LCM(4000000000000000000,3)"), cell.ErrNum)
	wantNum(t, run(t, in, src, "=FACT(0)"), 1)
	wantNum(t, run(t, in, src, "=FACT(5)"), 120)
	wantNum(t, run(t, in, src, "=FACT(2.5)"), 2)
	wantErr(t, run(t, in, src, "=FACT(171)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=FACT(-1)"), cell.ErrNum)
}

func TestMoreInformation(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantBool(t, run(t, in, src, "=ISEVEN(0)"), true)
	wantBool(t, run(t, in, src, "=ISEVEN(-2.5)"), true)
	wantBool(t, run(t, in, src, "=ISODD(3.9)"), true)
	wantBool(t, run(t, in, src, "=ISEVEN(\"2\")"), true)
	wantErr(t, run(t, in, src, "=ISEVEN(\"a\")"), cell.ErrValue)

	wantNum(t, run(t, in, src, "=N(TRUE)"), 1)
	wantNum(t, run(t, in, src, "=N(FALSE)"), 0)
	wantNum(t, run(t, in, src, "=N(\"5\")"), 0)
	wantNum(t, run(t, in, src, "=N(42)"), 42)
	wantErr(t, run(t, in, src, "=N(1/0)"), cell.ErrDiv0)

	wantNum(t, run(t, in, src, "=TYPE(1)"), 1)
	wantNum(t, run(t, in, src, "=TYPE(\"a\")"), 2)
	wantNum(t, run(t, in, src, "=TYPE(TRUE)"), 4)
	wantNum(t, run(t, in, src, "=TYPE(1/0)"), 16)
	wantNum(t, run(t, in, src, "=TYPE(A1:B2)"), 64)
	wantNum(t, run(t, in, src, "=TYPE(Z99)"), 1)
	wantNum(t, run(t, in, src, "=TYPE(A1)"), 1)
	wantNum(t, run(t, in, src, "=TYPE({1,2})"), 64)
	wantNum(t, run(t, in, src, "=TYPE(SEQUENCE(1,2))"), 64)
	wantNum(t, run(t, in, src, "=TYPE((A1,A2))"), 64)
	wantNum(t, run(t, in, src, "=TYPE(LAMBDA(x,x))"), 128)
	wantNum(t, run(t, in, src, "=TYPE(LET(f,LAMBDA(x,x),f))"), 128)
	runtimeSrc := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewSlabValue(cell.TypeArray, 1),
		cell.MakeCoord(0, 0, 1): cell.NewSlabValue(cell.TypeLambda, 1),
		cell.MakeCoord(0, 0, 2): cell.NewSlabValue(cell.TypeEntity, 1),
	}
	wantNum(t, run(t, in, runtimeSrc, "=TYPE(A1)"), 64)
	wantNum(t, run(t, in, runtimeSrc, "=TYPE(B1)"), 128)
	wantNum(t, run(t, in, runtimeSrc, "=TYPE(C1)"), 128)

	wantNum(t, run(t, in, src, "=ERROR.TYPE(#REF!)"), 4)
	wantNum(t, run(t, in, src, "=ERROR.TYPE(1/0)"), 2)
	wantErr(t, run(t, in, src, "=ERROR.TYPE(1)"), cell.ErrNA)
	wantErr(t, run(t, in, src, "=NA()"), cell.ErrNA)

	wantBool(t, run(t, in, src, "=XOR(TRUE,FALSE,TRUE)"), false)
	wantBool(t, run(t, in, src, "=XOR(TRUE,FALSE)"), true)
	wantBool(t, run(t, in, src, "=XOR(FALSE,FALSE)"), false)
}

func TestReplaceAndNumberValue(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantString(t, in, run(t, in, src, `=REPLACE("abcdef",2,3,"XY")`), "aXYef")
	wantString(t, in, run(t, in, src, `=REPLACE("abc",5,2,"X")`), "abcX")
	wantString(t, in, run(t, in, src, `=REPLACE("abc",2,0,"X")`), "aXbc")
	wantErr(t, run(t, in, src, `=REPLACE("abc",0,1,"x")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=REPLACE("abc",2,-1,"x")`), cell.ErrValue)

	wantNum(t, run(t, in, src, `=NUMBERVALUE("1,234.56")`), 1234.56)
	wantNum(t, run(t, in, src, `=NUMBERVALUE("1.234,56",",",".")`), 1234.56)
	wantNum(t, run(t, in, src, `=NUMBERVALUE("12%")`), 0.12)
	wantNum(t, run(t, in, src, `=NUMBERVALUE("12%%")`), 0.0012)
	wantNum(t, run(t, in, src, `=NUMBERVALUE(" 1 234 ")`), 1234)
	wantNum(t, run(t, in, src, `=NUMBERVALUE("1,23",".",",")`), 123)
	wantNum(t, run(t, in, src, `=NUMBERVALUE("-1.5")`), -1.5)
	wantErr(t, run(t, in, src, `=NUMBERVALUE("1.2.3")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=NUMBERVALUE("")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=NUMBERVALUE("1,2",",",",")`), cell.ErrValue)
}

func TestDatedif(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	// Expectations verified against LibreOffice (which mirrors Excel's
	// DATEDIF quirks, including possibly negative "MD" results).
	cases := []struct {
		f    string
		want float64
	}{
		{`=DATEDIF(DATE(2020,1,31),DATE(2024,3,1),"Y")`, 4},
		{`=DATEDIF(DATE(2020,1,31),DATE(2024,3,1),"M")`, 49},
		{`=DATEDIF(DATE(2020,1,31),DATE(2024,3,1),"D")`, 1491},
		{`=DATEDIF(DATE(2020,1,31),DATE(2024,3,1),"MD")`, -1},
		{`=DATEDIF(DATE(2020,1,31),DATE(2024,3,1),"YM")`, 1},
		{`=DATEDIF(DATE(2020,1,31),DATE(2024,3,1),"YD")`, 30},
		{`=DATEDIF(DATE(2024,2,29),DATE(2025,2,28),"Y")`, 0},
		{`=DATEDIF(DATE(2024,2,29),DATE(2025,2,28),"M")`, 11},
		{`=DATEDIF(DATE(2024,2,29),DATE(2025,2,28),"D")`, 365},
		{`=DATEDIF(DATE(2024,2,29),DATE(2025,2,28),"MD")`, 30},
		{`=DATEDIF(DATE(2024,2,29),DATE(2025,2,28),"YM")`, 11},
		{`=DATEDIF(DATE(2024,2,29),DATE(2025,2,28),"YD")`, 365},
		{`=DATEDIF(DATE(2023,1,31),DATE(2023,3,1),"MD")`, -2},
		{`=DATEDIF(DATE(2023,1,31),DATE(2023,3,1),"YD")`, 29},
		{`=DATEDIF(DATE(2023,5,31),DATE(2023,6,1),"MD")`, 1},
		{`=DATEDIF(DATE(2023,1,15),DATE(2023,3,14),"MD")`, 27},
		{`=DATEDIF(DATE(2023,1,15),DATE(2023,3,15),"MD")`, 0},
		{`=DATEDIF(DATE(2023,1,15),DATE(2023,3,15),"YM")`, 2},
		{`=DATEDIF(DATE(2024,3,31),DATE(2024,4,30),"MD")`, 30},
		{`=DATEDIF(DATE(2024,3,31),DATE(2024,4,30),"M")`, 0},
	}
	for _, c := range cases {
		wantNum(t, run(t, in, src, c.f), c.want)
	}
	wantErr(t, run(t, in, src, `=DATEDIF(DATE(2024,3,1),DATE(2024,1,1),"D")`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=DATEDIF(DATE(2024,1,1),DATE(2024,3,1),"Q")`), cell.ErrNum)
}
