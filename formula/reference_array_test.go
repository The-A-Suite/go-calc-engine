package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestRowColumnArrays(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	// ROW(range) and COLUMN(range) produce arrays over multi-cell references.
	wantNum(t, run(t, in, src, `=SUM(ROW(A1:A3))`), 6)
	wantNum(t, run(t, in, src, `=INDEX(ROW(A5:A8),3)`), 7)
	wantNum(t, run(t, in, src, `=SMALL(ROW(A3:A5),2)`), 4)
	wantNum(t, run(t, in, src, `=SUM(COLUMN(C1:F1))`), 18)
	wantNum(t, run(t, in, src, `=INDEX(COLUMN(C1:F1),4)`), 6)
	wantNum(t, run(t, in, src, `=SUM(ROW(B2:C3))`), 10) // rows repeated across columns
	wantNum(t, run(t, in, src, `=SUM(COLUMN(B2:C3))`), 10)
	wantNum(t, run(t, in, src, `=ROW(B4)`), 4)
}

func TestMatchSkipsErrorElements(t *testing.T) {
	in := intern.New()
	str := func(s string) cell.CellValue { return cell.NewString(in.Intern(s)) }
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewError(cell.ErrDiv0), // A1
		cell.MakeCoord(0, 1, 0): str("z"),                    // A2
		cell.MakeCoord(0, 0, 1): str("Field Name"),           // B1
		cell.MakeCoord(0, 1, 1): cell.NewNumber(43831),       // B2
	}
	wantNum(t, run(t, in, src, `=MATCH("z",A1:A2,0)`), 2)
	wantNum(t, run(t, in, src, `=MATCH(1,MONTH(B1:B2),0)`), 2)
	wantNum(t, run(t, in, src, `=MATCH("z",A1:A2,1)`), 2)
	wantErr(t, run(t, in, src, `=MATCH(2,MONTH(B1:B2),0)`), cell.ErrNA)
}
