package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestDatabaseFunctions(t *testing.T) {
	in := intern.New()
	str := func(s string) cell.CellValue { return cell.NewString(in.Intern(s)) }
	src := mapSource{
		cell.MakeCoord(0, 0, 0): str("Name"), cell.MakeCoord(0, 0, 1): str("Region"), cell.MakeCoord(0, 0, 2): str("Sales"),
		cell.MakeCoord(0, 1, 0): str("Apple"), cell.MakeCoord(0, 1, 1): str("East"), cell.MakeCoord(0, 1, 2): cell.NewNumber(10),
		cell.MakeCoord(0, 2, 0): str("Banana"), cell.MakeCoord(0, 2, 1): str("West"), cell.MakeCoord(0, 2, 2): cell.NewNumber(20),
		cell.MakeCoord(0, 3, 0): str("Cherry"), cell.MakeCoord(0, 3, 1): str("East"), cell.MakeCoord(0, 3, 2): cell.NewNumber(30),
		// Criteria E1:F2: Region = East, Sales > 15.
		cell.MakeCoord(0, 0, 4): str("Region"), cell.MakeCoord(0, 0, 5): str("Sales"),
		cell.MakeCoord(0, 1, 4): str("East"), cell.MakeCoord(0, 1, 5): str(">15"),
	}
	wantNum(t, run(t, in, src, `=DSUM(A1:C4,"Sales",E1:F2)`), 30)
	wantNum(t, run(t, in, src, `=DSUM(A1:C4,3,E1:F2)`), 30)
	wantNum(t, run(t, in, src, `=DAVERAGE(A1:C4,"Sales",E1:F2)`), 30)
	wantNum(t, run(t, in, src, `=DCOUNT(A1:C4,"Sales",E1:F2)`), 1)
	wantNum(t, run(t, in, src, `=DCOUNTA(A1:C4,"Name",E1:F2)`), 1)
	wantString(t, in, run(t, in, src, `=DGET(A1:C4,"Name",E1:F2)`), "Cherry")
	wantNum(t, run(t, in, src, `=DMAX(A1:C4,"Sales",E1:F2)`), 30)
	wantNum(t, run(t, in, src, `=DMIN(A1:C4,"Sales",E1:F2)`), 30)
	wantNum(t, run(t, in, src, `=DPRODUCT(A1:C4,"Sales",E1:F2)`), 30)
	wantErr(t, run(t, in, src, `=DSTDEV(A1:C4,"Sales",E1:F2)`), cell.ErrDiv0)
	wantErr(t, run(t, in, src, `=DVAR(A1:C4,"Sales",E1:F2)`), cell.ErrDiv0)
	wantNum(t, run(t, in, src, `=DVARP(A1:C4,"Sales",E1:F2)`), 0)

	src[cell.MakeCoord(0, 1, 5)] = str(">5")
	wantNum(t, run(t, in, src, `=DSUM(A1:C4,"Sales",E1:F2)`), 40)
	wantNum(t, run(t, in, src, `=DSTDEVP(A1:C4,"Sales",E1:F2)`), 10)
	wantErr(t, run(t, in, src, `=DGET(A1:C4,"Name",E1:F2)`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=DSUM(A1:C4,"Nope",E1:F2)`), cell.ErrValue)
}

func TestMoreFunctionsTextMathModern(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantString(t, in, run(t, in, src, `=ROMAN(1994)`), "MCMXCIV")
	wantNum(t, run(t, in, src, `=ARABIC("MCMXCIV")`), 1994)
	wantString(t, in, run(t, in, src, `=ROMAN(0)`), "")
	wantErr(t, run(t, in, src, `=ROMAN(4000)`), cell.ErrValue)
	wantString(t, in, run(t, in, src, `=BASE(255,16,4)`), "00FF")
	wantNum(t, run(t, in, src, `=DECIMAL("FF",16)`), 255)
	wantErr(t, run(t, in, src, `=DECIMAL("G",16)`), cell.ErrNum)
	wantString(t, in, run(t, in, src, `=FIXED(1234.567,1)`), "1,234.6")
	wantString(t, in, run(t, in, src, `=FIXED(1234.567,1,TRUE)`), "1234.6")
	wantString(t, in, run(t, in, src, `=DOLLAR(-1234.567,2)`), "($1,234.57)")
	wantBool(t, run(t, in, src, `=REGEXTEST("abc123","\d+")`), true)
	wantBool(t, run(t, in, src, `=REGEXTEST("abc","\d+")`), false)
	wantBool(t, run(t, in, src, `=REGEXTEST("ABC","abc",1)`), true)
	wantErr(t, run(t, in, src, `=REGEXTEST("a","(")`), cell.ErrValue)
	wantApprox(t, run(t, in, src, `=DOLLARDE(1.02,16)`), 1.125, 1e-12)
	wantApprox(t, run(t, in, src, `=DOLLARFR(1.125,16)`), 1.02, 1e-12)
	wantApprox(t, run(t, in, src, `=PRICEDISC(DATE(2020,1,1),DATE(2020,7,1),0.05,100,0)`), 97.5, 1e-9)
	wantApprox(t, run(t, in, src, `=DISC(DATE(2020,1,1),DATE(2020,7,1),97.5,100,0)`), 0.05, 1e-9)
	wantApprox(t, run(t, in, src, `=YIELDDISC(DATE(2020,1,1),DATE(2020,7,1),97.5,100,0)`), 2.5/97.5/0.5, 1e-9)
	wantApprox(t, run(t, in, src, `=INTRATE(DATE(2020,1,1),DATE(2020,7,1),100,103,0)`), 0.06, 1e-9)
	wantApprox(t, run(t, in, src, `=RECEIVED(DATE(2020,1,1),DATE(2020,7,1),100,0.05,0)`), 100/(1-0.05*0.5), 1e-9)

	src2 := mapSource{
		cell.MakeCoord(0, 9, 0):  cell.NewNumber(1),
		cell.MakeCoord(0, 10, 0): cell.NewNumber(2),
		cell.MakeCoord(0, 11, 0): cell.NewNumber(3),
		cell.MakeCoord(0, 12, 0): cell.NewNumber(4),
	}
	wantApprox(t, run(t, in, src2, `=PERCENTOF(A10:A11,A10:A13)`), 0.3, 1e-12)
	wantErr(t, run(t, in, src2, `=PERCENTOF(A10,0)`), cell.ErrDiv0)
}

func TestGroupByAndPivotBy(t *testing.T) {
	in := intern.New()
	str := func(s string) cell.CellValue { return cell.NewString(in.Intern(s)) }
	src := mapSource{
		// A1:B4 group + values.
		cell.MakeCoord(0, 0, 0): str("East"), cell.MakeCoord(0, 0, 1): cell.NewNumber(10),
		cell.MakeCoord(0, 1, 0): str("West"), cell.MakeCoord(0, 1, 1): cell.NewNumber(20),
		cell.MakeCoord(0, 2, 0): str("East"), cell.MakeCoord(0, 2, 1): cell.NewNumber(30),
		cell.MakeCoord(0, 3, 0): str("West"), cell.MakeCoord(0, 3, 1): cell.NewNumber(40),
		// H1:J4 row field, col field, value.
		cell.MakeCoord(0, 0, 7): str("East"), cell.MakeCoord(0, 0, 8): str("A"), cell.MakeCoord(0, 0, 9): cell.NewNumber(1),
		cell.MakeCoord(0, 1, 7): str("West"), cell.MakeCoord(0, 1, 8): str("A"), cell.MakeCoord(0, 1, 9): cell.NewNumber(2),
		cell.MakeCoord(0, 2, 7): str("East"), cell.MakeCoord(0, 2, 8): str("B"), cell.MakeCoord(0, 2, 9): cell.NewNumber(3),
		cell.MakeCoord(0, 3, 7): str("West"), cell.MakeCoord(0, 3, 8): str("B"), cell.MakeCoord(0, 3, 9): cell.NewNumber(4),
	}
	vm, v := evalRaw(t, in, src, `=GROUPBY(A1:A4,B1:B4,LAMBDA(x,SUM(x)))`)
	arr := vm.ArrayMatrixOf(v.Val)
	if arr == nil || arr.Rows != 2 || arr.Cols != 2 {
		t.Fatalf("GROUPBY array = %+v", arr)
	}
	if vm.resolve(arr.Data[0].Handle) != "East" || arr.Data[1].Num != 40 ||
		vm.resolve(arr.Data[2].Handle) != "West" || arr.Data[3].Num != 60 {
		t.Fatalf("GROUPBY values = %+v", arr.Data)
	}

	vm2, v2 := evalRaw(t, in, src, `=GROUPBY(A1:B3,A1:B3,LAMBDA(x,COUNTA(x)),TRUE)`)
	arr2 := vm2.ArrayMatrixOf(v2.Val)
	if arr2 == nil || arr2.Rows != 3 || arr2.Cols != 4 {
		t.Fatalf("GROUPBY headers array = %+v", arr2)
	}

	vm3, v3 := evalRaw(t, in, src, `=PIVOTBY(H1:H4,I1:I4,J1:J4,LAMBDA(x,SUM(x)))`)
	arr3 := vm3.ArrayMatrixOf(v3.Val)
	if arr3 == nil || arr3.Rows != 3 || arr3.Cols != 3 {
		t.Fatalf("PIVOTBY array = %+v", arr3)
	}
	if vm3.resolve(arr3.Data[1].Handle) != "A" || vm3.resolve(arr3.Data[2].Handle) != "B" {
		t.Fatalf("PIVOTBY headers = %q %q", vm3.resolve(arr3.Data[1].Handle), vm3.resolve(arr3.Data[2].Handle))
	}
	if vm3.resolve(arr3.Data[3].Handle) != "East" || arr3.Data[4].Num != 1 || arr3.Data[5].Num != 3 ||
		vm3.resolve(arr3.Data[6].Handle) != "West" || arr3.Data[7].Num != 2 || arr3.Data[8].Num != 4 {
		t.Fatalf("PIVOTBY body = %+v", arr3.Data)
	}
}
