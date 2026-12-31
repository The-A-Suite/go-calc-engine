package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestRowColumnArrays(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	// ROW(range) returns a vertical array (one per row) and COLUMN(range) a
	// horizontal array (one per column), as Excel does.
	wantNum(t, run(t, in, src, `=SUM(ROW(A1:A3))`), 6)
	wantNum(t, run(t, in, src, `=INDEX(ROW(A5:A8),3)`), 7)
	wantNum(t, run(t, in, src, `=SMALL(ROW(A3:A5),2)`), 4)
	wantNum(t, run(t, in, src, `=SUM(COLUMN(C1:F1))`), 18)
	wantNum(t, run(t, in, src, `=INDEX(COLUMN(C1:F1),4)`), 6)
	wantNum(t, run(t, in, src, `=SUM(ROW(B2:C3))`), 5)
	wantNum(t, run(t, in, src, `=SUM(COLUMN(B2:C3))`), 5)
	wantNum(t, run(t, in, src, `=ROW(B4)`), 4)
}

// OFFSET accepts omitted middle arguments (Excel defaults rows/cols to 0 and
// height/width to the reference size) and lifts array arguments into a grid
// of references that SUBTOTAL evaluates per area.
func TestOffsetOmittedAndArrayArgs(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1), // A1
		cell.MakeCoord(0, 0, 1): cell.NewNumber(2), // B1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(3), // A2
		cell.MakeCoord(0, 1, 1): cell.NewNumber(4), // B2
		cell.MakeCoord(0, 2, 0): cell.NewNumber(5), // A3
		cell.MakeCoord(0, 2, 1): cell.NewNumber(6), // B3
	}
	wantNum(t, run(t, in, src, `=ROWS(OFFSET(A1,1,,2,1))`), 2)
	wantNum(t, run(t, in, src, `=SUM(OFFSET(A1,1,,2,1))`), 8)
	wantNum(t, run(t, in, src, `=SUM(OFFSET(A1,1,0,2,1))`), 8)
	// COLUMN(A1:B1)-1 = {0,1}: two areas A1:A2 and B1:B2 with maxima 3 and 4.
	wantNum(t, run(t, in, src, `=SUM(SUBTOTAL(4,OFFSET(A1,0,COLUMN(A1:B1)-1,2,1)))`), 7)
	// A vertical offset array yields one area per row; COUNTA of each 1x1 area is 1.
	wantNum(t, run(t, in, src, `=SUM(SUBTOTAL(3,OFFSET(A1,ROW(A1:A3)-1,0,1,1)))`), 3)
	wantNum(t, run(t, in, src, `=INDEX(SUBTOTAL(4,OFFSET(A1,0,COLUMN(A1:B1)-1,2,1)),2)`), 4)
}

func TestMatchWith2DArrays(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1), // A1
		cell.MakeCoord(0, 0, 1): cell.NewNumber(2), // B1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(3), // A2
		cell.MakeCoord(0, 1, 1): cell.NewNumber(4), // B2
	}
	// ROW returns a vertical array and COLUMN a horizontal array.
	wantNum(t, run(t, in, src, `=MATCH(7,ROW($A$6:$H$8),0)`), 2)
	wantNum(t, run(t, in, src, `=MATCH(7,ROW($A$6:$H$8),1)`), 2)
	wantNum(t, run(t, in, src, `=MATCH(3,ROW($A$1:$C$5),0)`), 3)
	wantNum(t, run(t, in, src, `=MATCH(5,ROW($A$1:$B$5),0)`), 5)
	wantNum(t, run(t, in, src, `=MATCH(2,COLUMN($A$1:$B$3),0)`), 2)
	wantNum(t, run(t, in, src, `=MATCH(3,COLUMN($A$1:$C$5),0)`), 3)
	wantNum(t, run(t, in, src, `=MATCH(2.5,ROW($A$1:$C$3),1)`), 2)
	// Array lookup values are matched element-wise.
	wantNum(t, run(t, in, src, `=SUM(N(ISNUMBER(MATCH(A1:B2,A1:A2,0))))`), 2)
	wantNum(t, run(t, in, src, `=SUM(MATCH(ROW($A$1:$C$3),ROW($A$1:$C$3),0))`), 6)
	wantNum(t, run(t, in, src, `=MIN(MATCH(ROW($A$6:$H$8),ROW($A$6:$H$8),0))`), 1)
	// Approximate MATCH skips entries of a different type.
	wantNum(t, run(t, in, src, `=MATCH(44938,{FALSE,FALSE,44936,44967,FALSE},1)`), 3)
	wantNum(t, run(t, in, src, `=MATCH(5,{FALSE,1,3,10},1)`), 3)
	wantNum(t, run(t, in, src, `=MATCH("b",{"a",FALSE,"b","c"},1)`), 3)
	wantNum(t, run(t, in, src, `=MATCH("b",{"a",1,"c"},1)`), 1)
	// Non-uniform 2-D arrays and 2-D references are rejected.
	wantErr(t, run(t, in, src, `=MATCH(12,ROW($A$1:$B$3)+COLUMN($A$1:$B$3)*10,0)`), cell.ErrNA)
	wantErr(t, run(t, in, src, `=MATCH(1,A1:B2,0)`), cell.ErrNA)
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
