package formula

import (
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestWeekday(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=WEEKDAY(1)"), 1) // Excel's 1900 quirk: serial 1 is Sunday
	wantNum(t, run(t, in, src, "=WEEKDAY(45292)"), 2)
	wantNum(t, run(t, in, src, "=WEEKDAY(45292,2)"), 1)
	wantNum(t, run(t, in, src, "=WEEKDAY(45292,3)"), 0)
	wantNum(t, run(t, in, src, "=WEEKDAY(45292,11)"), 1)
	wantNum(t, run(t, in, src, "=WEEKDAY(45292,12)"), 7) // Tuesday-first: Monday is last
	wantErr(t, run(t, in, src, "=WEEKDAY(45292,4)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=WEEKDAY(-1)"), cell.ErrNum)
}

func TestMonthArithmetic(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=EDATE(45292,1)"), 45323)
	wantNum(t, run(t, in, src, "=EDATE(45292,12)"), 45658)
	wantNum(t, run(t, in, src, "=EDATE(45292,-1)"), 45261)
	wantNum(t, run(t, in, src, "=EDATE(45322,1)"), 45351) // Jan 31 clamps to Feb 29

	wantNum(t, run(t, in, src, "=EOMONTH(45292,0)"), 45322)
	wantNum(t, run(t, in, src, "=EOMONTH(45292,1)"), 45351)
	wantNum(t, run(t, in, src, "=EOMONTH(45292,-1)"), 45291)

	wantNum(t, run(t, in, src, "=DAYS(45323,45292)"), 31)
	wantNum(t, run(t, in, src, "=DAYS(45292,45323)"), -31)
}

func TestNetworkDaysWorkday(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 7): cell.NewNumber(45292), // H1: Jan 1 2024
		cell.MakeCoord(0, 1, 7): cell.NewNumber(45293), // H2: Jan 2 2024
	}

	wantNum(t, run(t, in, src, "=NETWORKDAYS(45292,45323)"), 24)
	wantNum(t, run(t, in, src, "=NETWORKDAYS(45323,45292)"), -24)
	wantNum(t, run(t, in, src, "=NETWORKDAYS(45292,45323,H1)"), 23)

	wantNum(t, run(t, in, src, "=WORKDAY(45292,1)"), 45293)
	wantNum(t, run(t, in, src, "=WORKDAY(45292,5)"), 45299)
	wantNum(t, run(t, in, src, "=WORKDAY(45322,1)"), 45323)
	wantNum(t, run(t, in, src, "=WORKDAY(45292,-1)"), 45289)
	wantNum(t, run(t, in, src, "=WORKDAY(45292,1,H1)"), 45293)
	wantErr(t, run(t, in, src, "=WORKDAY(45292,3000000)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=WORKDAY(1,-2)"), cell.ErrNum)
}

func TestTimeParts(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=TIME(12,0,0)"), 0.5)
	wantNum(t, run(t, in, src, "=TIME(27,0,0)"), 0.125)
	wantCloseNum(t, run(t, in, src, "=TIME(0,60,0)"), 1.0/24.0)
	wantNum(t, run(t, in, src, "=TIME(0,0,0)"), 0)
	wantErr(t, run(t, in, src, "=TIME(-1,0,0)"), cell.ErrNum)

	wantNum(t, run(t, in, src, "=HOUR(0.5)"), 12)
	wantNum(t, run(t, in, src, "=MINUTE(0.5)"), 0)
	wantNum(t, run(t, in, src, "=SECOND(0.5)"), 0)
	wantNum(t, run(t, in, src, "=HOUR(1.5)"), 12)
	wantNum(t, run(t, in, src, "=HOUR(0.5732638888888889)"), 13)
	wantNum(t, run(t, in, src, "=MINUTE(0.5732638888888889)"), 45)
	wantNum(t, run(t, in, src, "=SECOND(0.5732638888888889)"), 30)
	wantErr(t, run(t, in, src, "=HOUR(-0.5)"), cell.ErrNum)
}

func TestClockFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	fixed := time.Date(2024, 1, 1, 13, 45, 30, 0, time.UTC)

	runClock := func(f string) cell.CellValue {
		t.Helper()
		n, err := Parse(f, 0)
		if err != nil {
			t.Fatalf("Parse(%q): %v", f, err)
		}
		p, err := Compile(n)
		if err != nil {
			t.Fatalf("Compile(%q): %v", f, err)
		}
		vm := NewVM(in, src)
		vm.SetClock(func() time.Time { return fixed })
		v, err := vm.Run(p)
		if err != nil {
			t.Fatalf("Run(%q): %v", f, err)
		}
		return v
	}

	wantNum(t, runClock("=TODAY()"), 45292)
	wantCloseNum(t, runClock("=NOW()"), 45292+float64(13*3600+45*60+30)/86400)
}

func TestDateSerialOverflow(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	// 9999-12-31 plus one month is out of range.
	wantErr(t, run(t, in, src, "=EDATE(2958465,1)"), cell.ErrNum)
}
