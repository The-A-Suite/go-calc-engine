package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestArrayConstantsAndLifting(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3),
	}

	wantNum(t, run(t, in, src, "=SUM({1,2;3,4})"), 10)
	wantNum(t, run(t, in, src, "=COUNT({1,\"x\",TRUE;4,5,6})"), 4)
	wantNum(t, run(t, in, src, "=SUM({1,2}+1)"), 5)
	wantNum(t, run(t, in, src, "=SUM(ABS({-1,2}))"), 3)
	wantNum(t, run(t, in, src, "=SUM({1,2}*{10;20})"), 90)
	// Differently sized arrays pair by position; uncovered positions are #N/A.
	wantNum(t, run(t, in, src, "=AGGREGATE(15,6,{1;2;3;4}*{1;2},1)"), 1)
	wantNum(t, run(t, in, src, "=AGGREGATE(15,6,{1;2;3;4}*{1;2},2)"), 4)
	wantErr(t, run(t, in, src, "=SUM({1;2;3}*{1;2;3;4})"), cell.ErrNA)
	wantNum(t, run(t, in, src, "=SUM(ABS(A1:A3))"), 6)
	wantString(t, in, run(t, in, src, `=INDEX({"a","b"}&{1,2},1,2)`), "b2")
	wantErr(t, run(t, in, src, "=INDEX({1,2}+{10,20,30},1,3)"), cell.ErrNA)
	wantErr(t, run(t, in, src, "=SUM({1,2}+{10,20,30})"), cell.ErrNA)
	wantErr(t, run(t, in, src, "=SUM(ABS(A1:XFD1048576))"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=@ABS({1,2})"), cell.ErrValue)
}

func TestArrayIFAndErrorLifting(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3),
	}

	wantNum(t, run(t, in, src, "=SUM(IF({TRUE,FALSE,TRUE},{1,2,3},{10,20,30}))"), 24)
	wantNum(t, run(t, in, src, "=SUM(IF(TRUE,{1,2},0))"), 3)
	wantNum(t, run(t, in, src, "=SUM(IF(A1:A3>1,A1:A3,0))"), 5)
	wantNum(t, run(t, in, src, "=SUM(IF(A1:A3>1,1,0))"), 2)
	wantNum(t, run(t, in, src, "=SUM(IFERROR({1,#DIV/0!,3},0))"), 4)
	wantNum(t, run(t, in, src, "=INDEX(IFERROR({1,#DIV/0!,3},0),1,2)"), 0)
	wantNum(t, run(t, in, src, "=SUM(IFNA({1,#N/A,3},0))"), 4)
	wantNum(t, run(t, in, src, "=SUM(IFERROR(1/0,{4,5}))"), 9)
	wantNum(t, run(t, in, src, "=SUM(IFERROR({1,#DIV/0!},{10,20}))"), 21)
	wantNum(t, run(t, in, src, "=SUM(CHOOSE(1,{1,2}))"), 3)
	wantErr(t, run(t, in, src, "=SUM(IFS({TRUE,FALSE},{1,2}))"), cell.ErrValue)
	wantNum(t, run(t, in, src, "=IF(TRUE,1,1/0)"), 1)
	wantNum(t, run(t, in, src, "=IF(FALSE,1/0,2)"), 2)
}

func TestArrayAwareAggregatesAndFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1), // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2), // A2
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3), // A3
		cell.MakeCoord(0, 0, 1): cell.NewNumber(4), // B1
		cell.MakeCoord(0, 1, 1): cell.NewNumber(5), // B2
		cell.MakeCoord(0, 2, 1): cell.NewNumber(6), // B3
		cell.MakeCoord(0, 0, 2): cell.NewNumber(4), // C1
		cell.MakeCoord(0, 1, 2): cell.NewString(in.Intern("")),
		cell.MakeCoord(0, 2, 2): cell.NewString(in.Intern("x")),
	}

	if v := run(t, in, src, "=AND({TRUE,TRUE},{1,1})"); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("AND = %+v, want TRUE", v)
	}
	if v := run(t, in, src, "=AND({TRUE,0})"); v.Type != cell.TypeBool || v.Bool {
		t.Errorf("AND = %+v, want FALSE", v)
	}
	if v := run(t, in, src, "=OR({FALSE,0},{0,1})"); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("OR = %+v, want TRUE", v)
	}
	if v := run(t, in, src, "=XOR({1,0,0})"); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("XOR = %+v, want TRUE", v)
	}
	if v := run(t, in, src, "=XOR({1,0,1,0})"); v.Type != cell.TypeBool || v.Bool {
		t.Errorf("XOR = %+v, want FALSE", v)
	}
	wantString(t, in, run(t, in, src, `=CONCAT({"a","b";"c","d"})`), "abcd")
	wantString(t, in, run(t, in, src, `=TEXTJOIN("-",TRUE,{"a","";"b","c"})`), "a-b-c")

	wantNum(t, run(t, in, src, "=SUMPRODUCT({1,2,3},{4,5,6})"), 32)
	wantErr(t, run(t, in, src, "=SUMPRODUCT({1,2,3},{4,5})"), cell.ErrValue)
	wantNum(t, run(t, in, src, "=TYPE({1,2})"), 64)
	wantNum(t, run(t, in, src, "=ROWS({1,2;3,4})"), 2)
	wantNum(t, run(t, in, src, "=COLUMNS({1,2;3,4})"), 2)
	wantNum(t, run(t, in, src, "=COUNTBLANK(C1:C3)"), 1)
	wantNum(t, run(t, in, src, `=COUNTBLANK({"",1})`), 1)

	wantNum(t, run(t, in, src, "=SUM(TRANSPOSE({1,2,3}))"), 6)
	wantNum(t, run(t, in, src, "=INDEX(TRANSPOSE({1,2;3,4}),2,1)"), 2)
	wantNum(t, run(t, in, src, "=ROWS(TRANSPOSE({1,2,3}))"), 3)
	wantNum(t, run(t, in, src, "=COLUMNS(TRANSPOSE({1,2,3}))"), 1)
	wantNum(t, run(t, in, src, "=INDEX(TRANSPOSE(A1:B2),2,1)"), 4)
	wantNum(t, run(t, in, src, "=INDEX(TRANSPOSE(A1:A4),1,4)"), 0) // blank becomes 0

	wantNum(t, run(t, in, src, "=SUM(MMULT({1,2;3,4},{5,6;7,8}))"), 134)
	wantNum(t, run(t, in, src, "=INDEX(MMULT({1,2;3,4},{5,6;7,8}),2,2)"), 50)
	wantNum(t, run(t, in, src, "=SUM(MMULT({1,2,3},{1;1;1}))"), 6)
	wantNum(t, run(t, in, src, "=INDEX(MMULT(A1:B2,{1;1}),2,1)"), 7)
	wantErr(t, run(t, in, src, "=MMULT({1,2},{1,2})"), cell.ErrValue)
}

func TestArrayConstantParseErrors(t *testing.T) {
	bad := []string{
		"={}",
		"={1,2;3}",
		"={1,2;}",
		"={1,2",
	}
	for _, f := range bad {
		if _, err := Parse(f, 0); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", f)
		}
	}
}
