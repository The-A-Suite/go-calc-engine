package formula

import (
	"math"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func statsSource(in *intern.Interner) mapSource {
	return mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewString(in.Intern("x")), // A1
		cell.MakeCoord(0, 0, 1): cell.NewNumber(1),              // B1
		cell.MakeCoord(0, 1, 1): cell.NewNumber(2),              // B2
		cell.MakeCoord(0, 2, 1): cell.NewNumber(3),              // B3
		cell.MakeCoord(0, 3, 1): cell.NewNumber(4),              // B4
		cell.MakeCoord(0, 0, 2): cell.NewNumber(0.3),            // C1
		cell.MakeCoord(0, 1, 2): cell.NewNumber(0.5),            // C2
		cell.MakeCoord(0, 2, 2): cell.NewNumber(0.75),           // C3
	}
}

func TestMedian(t *testing.T) {
	in := intern.New()
	src := statsSource(in)

	wantNum(t, run(t, in, src, "=MEDIAN(1,2,3,4)"), 2.5)
	wantNum(t, run(t, in, src, "=MEDIAN(1,2,3)"), 2)
	wantNum(t, run(t, in, src, "=MEDIAN(B1:B4)"), 2.5)
	wantErr(t, run(t, in, src, "=MEDIAN(A1:A1)"), cell.ErrNum) // no numeric values
	wantErr(t, run(t, in, src, `=MEDIAN("abc")`), cell.ErrValue)
}

func TestModeSingle(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=MODE.SNGL(1,2,2,3,3)"), 2)
	wantNum(t, run(t, in, src, "=MODE.SNGL(1,1,2,2,3)"), 1)
	wantNum(t, run(t, in, src, "=MODE.SNGL(3,3,2,2)"), 3) // ties return the first value seen
	wantErr(t, run(t, in, src, "=MODE.SNGL(1,2,3)"), cell.ErrNA)
}

func TestStdevVar(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantCloseNum(t, run(t, in, src, "=VAR.S(1,2,3,4)"), 5.0/3.0)
	wantCloseNum(t, run(t, in, src, "=VAR.P(1,2,3,4)"), 1.25)
	wantCloseNum(t, run(t, in, src, "=STDEV.S(1,2,3,4)"), math.Sqrt(5.0/3.0))
	wantCloseNum(t, run(t, in, src, "=STDEV.P(1,2,3,4)"), math.Sqrt(1.25))

	wantNum(t, run(t, in, src, "=STDEV.P(5)"), 0)
	wantErr(t, run(t, in, src, "=STDEV.S(5)"), cell.ErrDiv0)
	wantErr(t, run(t, in, src, "=VAR.S(5)"), cell.ErrDiv0)
}

func TestLargeSmall(t *testing.T) {
	in := intern.New()
	src := statsSource(in)

	wantNum(t, run(t, in, src, "=LARGE(B1:B4,1)"), 4)
	wantNum(t, run(t, in, src, "=LARGE(B1:B4,2)"), 3)
	wantNum(t, run(t, in, src, "=SMALL(B1:B4,1)"), 1)
	wantNum(t, run(t, in, src, "=SMALL(B1:B4,3)"), 3)
	wantErr(t, run(t, in, src, "=LARGE(B1:B4,0)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=LARGE(B1:B4,5)"), cell.ErrNum)
}

func TestRankEq(t *testing.T) {
	in := intern.New()
	src := statsSource(in)

	wantNum(t, run(t, in, src, "=RANK.EQ(3,B1:B4)"), 2)   // descending default
	wantNum(t, run(t, in, src, "=RANK.EQ(3,B1:B4,1)"), 3) // ascending
	wantNum(t, run(t, in, src, "=RANK.EQ(2,B1:B4)"), 3)
	wantErr(t, run(t, in, src, "=RANK.EQ(5,B1:B4)"), cell.ErrNA)
	// Comparisons are exact: 0.1+0.2 is not the same double as 0.3, so Excel
	// (and LibreOffice) return #N/A rather than snapping to 15 digits.
	wantErr(t, run(t, in, src, "=RANK.EQ(0.1+0.2,C1:C1)"), cell.ErrNA)
}

func TestPercentileQuartile(t *testing.T) {
	in := intern.New()
	src := statsSource(in)

	wantNum(t, run(t, in, src, "=PERCENTILE.INC(B1:B4,0.5)"), 2.5)
	wantNum(t, run(t, in, src, "=PERCENTILE.INC(B1:B4,0)"), 1)
	wantNum(t, run(t, in, src, "=PERCENTILE.INC(B1:B4,1)"), 4)
	wantErr(t, run(t, in, src, "=PERCENTILE.INC(B1:B4,-0.1)"), cell.ErrNum)

	// Engine is scalar-only until dynamic arrays land (v3): a multi-cell k uses
	// its top-left value, matching pre-spill implicit intersection.
	wantNum(t, run(t, in, src, "=PERCENTILE.INC(B1:B4,C2:C3)"), 2.5)

	wantNum(t, run(t, in, src, "=QUARTILE.INC(B1:B4,1)"), 1.75)
	wantNum(t, run(t, in, src, "=QUARTILE.INC(B1:B4,2)"), 2.5)
	wantNum(t, run(t, in, src, "=QUARTILE.INC(B1:B4,3)"), 3.25)
	wantNum(t, run(t, in, src, "=QUARTILE.INC(B1:B4,4)"), 4)
	wantErr(t, run(t, in, src, "=QUARTILE.INC(B1:B4,5)"), cell.ErrNum)
}
