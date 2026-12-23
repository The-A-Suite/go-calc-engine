package formula

import (
	"math"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

// wantFin compares a financial result with a relative tolerance, since the
// iterative RATE/IRR solvers converge to within a small epsilon.
func wantFin(t *testing.T, v cell.CellValue, want float64) {
	t.Helper()
	if v.Type != cell.TypeNumber || math.Abs(v.Num-want) > 1e-9*math.Max(1, math.Abs(want)) {
		t.Errorf("got %+v, want number %v", v, want)
	}
}

func TestFinancialCore(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantFin(t, run(t, in, src, "=PMT(0.08/12,10,10000)"), -1037.03208935915)
	wantFin(t, run(t, in, src, "=FV(0.06/12,10,-200,-500,1)"), 2581.40337406014)
	wantFin(t, run(t, in, src, "=PV(0.08/12,240,500,0,0)"), -59777.1458511878)
	wantFin(t, run(t, in, src, "=NPER(0.12/12,-100,-1000,10000,1)"), 59.6738656742946)
	wantFin(t, run(t, in, src, "=RATE(48,-200,8000)"), 0.00770147248823279)
	wantFin(t, run(t, in, src, "=NPV(0.1,-10000,3000,4200,6800)"), 1188.44341233522)

	wantErr(t, run(t, in, src, "=PMT(0.1,0,1000)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=RATE(10,0,1000)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=PMT(0.1,10,1000,0,2)"), cell.ErrNum)
}

func TestFinancialAmortization(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantFin(t, run(t, in, src, "=IPMT(0.1/12,1,36,8000)"), -66.6666666666667)
	wantFin(t, run(t, in, src, "=IPMT(0.1/12,36,36,8000)"), -2.13336774835293)
	wantFin(t, run(t, in, src, "=PPMT(0.1/12,1,36,8000)"), -191.470830884034)

	// With payments at the beginning of the period, period 1 carries no
	// interest and later periods shift by one.
	wantNum(t, run(t, in, src, "=IPMT(0.1/12,1,36,8000,0,1)"), 0)
	wantFin(t, run(t, in, src, "=IPMT(0.1/12,2,36,8000,0,1)"), -64.5332989183138)
	wantFin(t, run(t, in, src, "=PPMT(0.1/12,1,36,8000,0,1)"), -256.004129802348)

	wantErr(t, run(t, in, src, "=IPMT(0.1/12,0,36,8000)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=IPMT(0.1/12,37,36,8000)"), cell.ErrNum)
}

func TestIrr(t *testing.T) {
	in := intern.New()
	flows := []float64{-70000, 12000, 15000, 18000, 21000, 26000}
	src := mapSource{}
	for i, f := range flows {
		src[cell.MakeCoord(0, uint32(i), 0)] = cell.NewNumber(f)
	}
	wantFin(t, run(t, in, src, "=IRR(A1:A6)"), 0.08663094803653158)

	allPositive := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),
	}
	wantErr(t, run(t, in, allPositive, "=IRR(A1:A2)"), cell.ErrNum)
}
