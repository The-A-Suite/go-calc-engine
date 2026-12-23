package formula

import (
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

// runSys evaluates a formula with an explicit workbook date system.
func runSys(t *testing.T, in *intern.Interner, src CellSource, sys cell.DateSystem, f string) cell.CellValue {
	t.Helper()
	node, err := Parse(f, 0)
	if err != nil {
		t.Fatalf("Parse(%q): %v", f, err)
	}
	prog, err := Compile(node)
	if err != nil {
		t.Fatalf("Compile(%q): %v", f, err)
	}
	vm := NewVM(in, src)
	vm.SetDateSystem(sys)
	v, err := vm.Run(prog)
	if err != nil {
		t.Fatalf("Run(%q): %v", f, err)
	}
	cell.AssertValid(v)
	return v
}

func TestDateFunctions1904(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	sys := cell.Date1904

	wantNum(t, runSys(t, in, src, sys, "=DATE(1904,1,1)"), 0)
	wantNum(t, runSys(t, in, src, sys, "=DATE(2024,1,1)"), 43830)
	wantNum(t, runSys(t, in, src, sys, "=YEAR(0)"), 1904)
	wantNum(t, runSys(t, in, src, sys, "=MONTH(0)"), 1)
	wantNum(t, runSys(t, in, src, sys, "=DAY(0)"), 1)
	wantErr(t, runSys(t, in, src, sys, "=YEAR(-1)"), cell.ErrNum)

	wantNum(t, runSys(t, in, src, sys, "=WEEKDAY(0)"), 6)    // 1904-01-01 was a Friday
	wantNum(t, runSys(t, in, src, sys, "=WEEKDAY(0,2)"), 5)  // Monday = 1
	wantNum(t, runSys(t, in, src, sys, "=EDATE(0,1)"), 31)   // 1904-02-01
	wantNum(t, runSys(t, in, src, sys, "=EOMONTH(0,0)"), 30) // 1904-01-31
	wantNum(t, runSys(t, in, src, sys, `=DATEDIF(DATE(1904,1,1),DATE(2024,1,1),"Y")`), 120)

	wantString(t, in, runSys(t, in, src, sys, `=TEXT(0,"yyyy-mm-dd")`), "1904-01-01")
	wantString(t, in, runSys(t, in, src, sys, `=TEXT(0,"dddd")`), "Friday")
	wantNum(t, runSys(t, in, src, sys, `=VALUE("1904-01-01")`), 0)
	wantNum(t, runSys(t, in, src, sys, `=VALUE("2024-01-01")`), 43830)

	wantErr(t, runSys(t, in, src, sys, "=DATE(1903,12,31)"), cell.ErrValue)
	wantErr(t, runSys(t, in, src, sys, "=DATE(1900,2,29)"), cell.ErrValue)
}

func TestTodayNow1904(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	clock := func() time.Time { return time.Date(2024, 1, 1, 13, 45, 30, 0, time.UTC) }

	node, err := Parse("=TODAY()", 0)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := Compile(node)
	if err != nil {
		t.Fatal(err)
	}
	vm := NewVM(in, src)
	vm.SetDateSystem(cell.Date1904)
	vm.SetClock(clock)
	v, err := vm.Run(prog)
	if err != nil {
		t.Fatal(err)
	}
	wantNum(t, v, 43830)

	node, err = Parse("=NOW()", 0)
	if err != nil {
		t.Fatal(err)
	}
	prog, err = Compile(node)
	if err != nil {
		t.Fatal(err)
	}
	v, err = vm.Run(prog)
	if err != nil {
		t.Fatal(err)
	}
	wantCloseNum(t, v, 43830+float64(13*3600+45*60+30)/86400)
}
