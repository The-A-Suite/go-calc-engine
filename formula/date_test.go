package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestDateConstructor(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=DATE(2024,1,1)"), 45292)
	wantNum(t, run(t, in, src, "=DATE(1900,1,1)"), 1)
	wantNum(t, run(t, in, src, "=DATE(1900,3,1)"), 61)
	wantNum(t, run(t, in, src, "=DATE(9999,12,31)"), 2958465)
	wantNum(t, run(t, in, src, "=DATE(2024,1,0)"), 45291)    // day underflow
	wantNum(t, run(t, in, src, "=DATE(2024,13,1)"), 45658)   // month overflow
	wantNum(t, run(t, in, src, "=DATE(2024.9,1,1)"), 45292)  // truncates
	wantNum(t, run(t, in, src, "=YEAR(DATE(24,1,1))"), 1924) // years 0..1899 get +1900

	wantErr(t, run(t, in, src, "=DATE(1900,2,29)"), cell.ErrValue) // phantom leap day
	wantErr(t, run(t, in, src, "=DATE(1900,1,0)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=DATE(9999,12,32)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=DATE(10000,1,1)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=DATE(-1,1,1)"), cell.ErrNum)

	// Excel limits DATE's month argument to -32767..32766 (#NUM! outside) and
	// clamps day arguments outside -32768..32767 to 32767.
	wantErr(t, run(t, in, src, "=DATE(2025,32767,1)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=DATE(2025,-32768,1)"), cell.ErrNum)
	dayClamp := run(t, in, src, "=DATE(2025,1,32767)")
	if dayClamp.Type != cell.TypeNumber {
		t.Fatalf("DATE(2025,1,32767) = %+v, want number", dayClamp)
	}
	wantNum(t, run(t, in, src, "=DATE(2025,1,32768)"), dayClamp.Num)
	wantNum(t, run(t, in, src, "=DATE(2025,1,-32769)"), dayClamp.Num)
}

func TestDateParts(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=YEAR(45292)"), 2024)
	wantNum(t, run(t, in, src, "=MONTH(45292)"), 1)
	wantNum(t, run(t, in, src, "=DAY(45292)"), 1)

	wantNum(t, run(t, in, src, "=YEAR(61)"), 1900)
	wantNum(t, run(t, in, src, "=MONTH(61)"), 3)
	wantNum(t, run(t, in, src, "=DAY(61)"), 1)

	// Raw serials expose Excel's quirks: serial 60 is the phantom leap day and
	// serial 0 is 1900-01-00.
	wantNum(t, run(t, in, src, "=YEAR(60)"), 1900)
	wantNum(t, run(t, in, src, "=MONTH(60)"), 2)
	wantNum(t, run(t, in, src, "=DAY(60)"), 29)
	wantNum(t, run(t, in, src, "=YEAR(0)"), 1900)
	wantNum(t, run(t, in, src, "=MONTH(0)"), 1)
	wantNum(t, run(t, in, src, "=DAY(0)"), 0)

	wantNum(t, run(t, in, src, "=DAY(59)"), 28)
	wantNum(t, run(t, in, src, "=DAY(2958465)"), 31)

	wantErr(t, run(t, in, src, "=YEAR(-1)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=YEAR(2958466)"), cell.ErrNum)
	wantErr(t, run(t, in, src, `=YEAR("abc")`), cell.ErrValue)
}
