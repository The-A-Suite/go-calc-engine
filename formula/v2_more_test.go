package formula

import (
	"math"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func wantApprox(t *testing.T, v cell.CellValue, want, eps float64) {
	t.Helper()
	if v.Type != cell.TypeNumber || math.Abs(v.Num-want) > eps {
		t.Errorf("got %+v, want number %v (eps %g)", v, want, eps)
	}
}

func TestTextAndInfoV2More(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantString(t, in, run(t, in, src, `=CLEAN("a"&CHAR(7)&"b"&CHAR(10)&"c")`), "abc")
	wantString(t, in, run(t, in, src, "=UNICHAR(9731)"), "☃")
	wantNum(t, run(t, in, src, `=UNICODE("☃")`), 9731)
	wantNum(t, run(t, in, src, `=UNICODE("abc")`), 97)
	wantErr(t, run(t, in, src, "=UNICHAR(0)"), cell.ErrValue)
	wantErr(t, run(t, in, src, `=UNICODE("")`), cell.ErrValue)

	if v := run(t, in, src, "=ISNONTEXT(1)"); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("ISNONTEXT(1) = %+v, want TRUE", v)
	}
	if v := run(t, in, src, `=ISNONTEXT("x")`); v.Type != cell.TypeBool || v.Bool {
		t.Errorf("ISNONTEXT(x) = %+v, want FALSE", v)
	}
	wantString(t, in, run(t, in, src, `=T("abc")`), "abc")
	wantString(t, in, run(t, in, src, "=T(123)"), "")
	wantErr(t, run(t, in, src, "=T(#N/A)"), cell.ErrNA)
}

func TestDateTimeV2More(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 7): cell.NewNumber(45293), // H1 = 2024-01-02
	}

	// DAYS360
	wantNum(t, run(t, in, src, "=DAYS360(DATE(2024,1,1),DATE(2024,12,31))"), 360)
	wantNum(t, run(t, in, src, "=DAYS360(DATE(2024,1,1),DATE(2024,12,31),TRUE)"), 359)
	wantNum(t, run(t, in, src, "=DAYS360(DATE(2024,1,31),DATE(2024,3,31))"), 60)

	// WEEKNUM / ISOWEEKNUM
	wantNum(t, run(t, in, src, "=WEEKNUM(45292,1)"), 1)
	wantNum(t, run(t, in, src, "=WEEKNUM(45298,1)"), 2)
	wantNum(t, run(t, in, src, "=WEEKNUM(45298,2)"), 1)
	wantNum(t, run(t, in, src, "=ISOWEEKNUM(45292)"), 1)
	wantNum(t, run(t, in, src, "=ISOWEEKNUM(45291)"), 52)
	wantNum(t, run(t, in, src, "=WEEKNUM(45291,21)"), 52)
	wantErr(t, run(t, in, src, "=WEEKNUM(45292,99)"), cell.ErrNum)

	// DATEVALUE / TIMEVALUE
	wantNum(t, run(t, in, src, `=DATEVALUE("2024-01-01")`), 45292)
	wantNum(t, run(t, in, src, `=DATEVALUE("1/1/2024")`), 45292)
	wantNum(t, run(t, in, src, `=DATEVALUE("2024-01-01 12:00")`), 45292)
	wantErr(t, run(t, in, src, `=DATEVALUE("nope")`), cell.ErrValue)
	wantNum(t, run(t, in, src, `=TIMEVALUE("12:00")`), 0.5)
	wantNum(t, run(t, in, src, `=TIMEVALUE("6:00 PM")`), 0.75)
	wantNum(t, run(t, in, src, `=TIMEVALUE("2024-01-01 06:00")`), 0.25)
	wantErr(t, run(t, in, src, `=TIMEVALUE("nope")`), cell.ErrValue)

	// YEARFRAC
	wantNum(t, run(t, in, src, "=YEARFRAC(DATE(2023,1,1),DATE(2023,7,1))"), 0.5)
	wantNum(t, run(t, in, src, "=YEARFRAC(DATE(2023,1,1),DATE(2023,7,1),4)"), 0.5)
	wantNum(t, run(t, in, src, "=YEARFRAC(DATE(2023,1,1),DATE(2024,1,1),1)"), 1)
	wantNum(t, run(t, in, src, "=YEARFRAC(DATE(2024,1,1),DATE(2025,1,1),1)"), 1)
	wantNum(t, run(t, in, src, "=YEARFRAC(DATE(2023,1,1),DATE(2024,1,1),3)"), 1)
	wantApprox(t, run(t, in, src, "=YEARFRAC(DATE(2023,1,1),DATE(2024,1,1),2)"), 365.0/360, 1e-12)
	wantErr(t, run(t, in, src, "=YEARFRAC(DATE(2023,1,1),DATE(2023,7,1),5)"), cell.ErrNum)

	// NETWORKDAYS.INTL / WORKDAY.INTL
	wantNum(t, run(t, in, src, "=NETWORKDAYS.INTL(45292,45298)"), 5)
	wantNum(t, run(t, in, src, "=NETWORKDAYS.INTL(45292,45298,11)"), 6)
	wantNum(t, run(t, in, src, "=NETWORKDAYS.INTL(45292,45298,7)"), 5)
	wantNum(t, run(t, in, src, `=NETWORKDAYS.INTL(45292,45298,"0000011")`), 5)
	wantNum(t, run(t, in, src, "=NETWORKDAYS.INTL(45292,45298,1,H1)"), 4)
	wantErr(t, run(t, in, src, "=NETWORKDAYS.INTL(45292,45298,8)"), cell.ErrNum)
	wantErr(t, run(t, in, src, `=NETWORKDAYS.INTL(45292,45298,"abc")`), cell.ErrValue)
	wantNum(t, run(t, in, src, "=WORKDAY.INTL(45292,5)"), 45299)
	wantNum(t, run(t, in, src, "=WORKDAY.INTL(45292,5,11)"), 45297)
	wantNum(t, run(t, in, src, "=WORKDAY.INTL(45292,-1)"), 45289)
	wantNum(t, run(t, in, src, "=WORKDAY.INTL(45292,1,1,H1)"), 45294)
}

func TestStatsV2More(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1), // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2), // A2
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3), // A3
		cell.MakeCoord(0, 3, 0): cell.NewNumber(4), // A4
		cell.MakeCoord(0, 0, 1): cell.NewString(in.Intern("a")),
		cell.MakeCoord(0, 1, 1): cell.NewString(in.Intern("b")),
		cell.MakeCoord(0, 2, 1): cell.NewString(in.Intern("a")),
		cell.MakeCoord(0, 3, 1): cell.NewString(in.Intern("b")),
	}

	wantNum(t, run(t, in, src, `=MINIFS(A1:A4,B1:B4,"a")`), 1)
	wantNum(t, run(t, in, src, `=MAXIFS(A1:A4,B1:B4,"a")`), 3)
	wantNum(t, run(t, in, src, `=MINIFS(A1:A4,B1:B4,"b",A1:A4,">2")`), 4)
	wantNum(t, run(t, in, src, `=MAXIFS(A1:A4,B1:B4,"b")`), 4)
	wantNum(t, run(t, in, src, `=MINIFS(A1:A4,B1:B4,"z")`), 0)
	wantErr(t, run(t, in, src, `=MINIFS(A1:A4,B1:B3,"a")`), cell.ErrValue)

	wantNum(t, run(t, in, src, "=SUM(MODE.MULT({1,2,2,3,3,4}))"), 5)
	wantNum(t, run(t, in, src, "=INDEX(MODE.MULT({1,2,2,3,3,4}),2,1)"), 3)
	wantErr(t, run(t, in, src, "=MODE.MULT({1,2,3})"), cell.ErrNA)

	wantNum(t, run(t, in, src, "=RANK.AVG(2,{1,2,2,3},0)"), 2.5)
	wantNum(t, run(t, in, src, "=RANK.AVG(2,{1,2,2,3},1)"), 2.5)
	wantNum(t, run(t, in, src, "=RANK.AVG(3,{1,2,3},0)"), 1)

	wantNum(t, run(t, in, src, "=PERCENTILE.EXC({1,2,3,4},0.25)"), 1.25)
	wantNum(t, run(t, in, src, "=PERCENTILE.EXC({1,2,3,4},0.5)"), 2.5)
	wantNum(t, run(t, in, src, "=PERCENTILE.EXC({1,2,3,4},0.75)"), 3.75)
	wantNum(t, run(t, in, src, "=QUARTILE.EXC({1,2,3,4},1)"), 1.25)
	wantNum(t, run(t, in, src, "=QUARTILE.EXC({1,2,3,4},3)"), 3.75)
	wantErr(t, run(t, in, src, "=PERCENTILE.EXC({1,2,3,4},0)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=QUARTILE.EXC({1,2,3,4},0)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=PERCENTILE.EXC({1,2},0.25)"), cell.ErrNum)

	wantNum(t, run(t, in, src, "=CORREL({2,4,6,8},{1,2,3,4})"), 1)
	wantNum(t, run(t, in, src, "=SLOPE({2,4,6,8},{1,2,3,4})"), 2)
	wantNum(t, run(t, in, src, "=INTERCEPT({2,4,6,8},{1,2,3,4})"), 0)
	wantNum(t, run(t, in, src, "=RSQ({2,4,6,8},{1,2,3,4})"), 1)
	wantNum(t, run(t, in, src, "=FORECAST.LINEAR(5,{2,4,6,8},{1,2,3,4})"), 10)
	wantNum(t, run(t, in, src, "=COVARIANCE.P({1,2,3,4},{2,4,6,8})"), 2.5)
	wantNum(t, run(t, in, src, "=COVARIANCE.S({0,1,2},{0,1,2})"), 1)
	wantErr(t, run(t, in, src, "=CORREL({1,2},{1,2,3})"), cell.ErrNA)
	wantErr(t, run(t, in, src, "=SLOPE({1,2,3},{1,1,1})"), cell.ErrDiv0)
}

func TestFinancialAndLookupV2More(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=SLN(10000,1000,5)"), 1800)
	wantErr(t, run(t, in, src, "=SLN(1000,100,0)"), cell.ErrDiv0)
	wantNum(t, run(t, in, src, "=SYD(10000,1000,5,1)"), 3000)
	wantNum(t, run(t, in, src, "=SYD(10000,1000,5,2)"), 2400)
	wantErr(t, run(t, in, src, "=SYD(10000,1000,5,6)"), cell.ErrNum)
	wantApprox(t, run(t, in, src, "=EFFECT(0.12,12)"), 0.12682503013196977, 1e-12)
	wantApprox(t, run(t, in, src, "=NOMINAL(EFFECT(0.12,12),12)"), 0.12, 1e-12)
	wantErr(t, run(t, in, src, "=EFFECT(0.12,0)"), cell.ErrNum)
	wantApprox(t,
		run(t, in, src, `=MIRR({-120000,39000,30000,21000,37000,46000},0.1,0.12)`),
		0.1260941303659051, 1e-9)
	wantErr(t, run(t, in, src, `=MIRR({1,2,3},0.1,0.1)`), cell.ErrDiv0)

	const xnpv = `=XNPV(0.1,{-10000,2750,4250,3250,2750},{0,365,730,1095,1460})`
	wantApprox(t, run(t, in, src, xnpv), 332.4567993989465, 1e-9)
	wantApprox(t,
		run(t, in, src, `=XIRR({-10000,2750,4250,3250,2750},{0,365,730,1095,1460},0.1)`),
		0.11541278310055858, 1e-6)
	wantErr(t, run(t, in, src, `=XNPV(0.1,{1,2},{0})`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=XIRR({100,200},{0,365})`), cell.ErrNum)

	wantNum(t, run(t, in, src, "=SUM(MUNIT(3))"), 3)
	wantNum(t, run(t, in, src, "=INDEX(MUNIT(2),1,2)"), 0)
	wantNum(t, run(t, in, src, "=INDEX(MUNIT(2),2,2)"), 1)
	wantErr(t, run(t, in, src, "=MUNIT(0)"), cell.ErrValue)

	wantNum(t, run(t, in, src, `=XMATCH("b",{"a","b","c"})`), 2)
	wantNum(t, run(t, in, src, `=XMATCH("b",{"a","b","b","c"},0,-1)`), 3)
	wantNum(t, run(t, in, src, "=XMATCH(2.5,{1,2,3,4},-1)"), 2)
	wantNum(t, run(t, in, src, "=XMATCH(2.5,{1,2,3,4},1)"), 3)
	wantNum(t, run(t, in, src, `=XMATCH("b*",{"a","ba","bb"},2)`), 2)
	wantErr(t, run(t, in, src, `=XMATCH("z",{"a","b"})`), cell.ErrNA)
}
