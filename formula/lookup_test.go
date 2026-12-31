package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func lookupSource(in *intern.Interner) mapSource {
	c := func(row, col uint32) cell.Coord { return cell.MakeCoord(0, row, col) }
	return mapSource{
		c(0, 4): cell.NewNumber(1),                  // E1
		c(1, 4): cell.NewNumber(2),                  // E2
		c(2, 4): cell.NewNumber(3),                  // E3
		c(0, 5): cell.NewString(in.Intern("one")),   // F1
		c(1, 5): cell.NewString(in.Intern("two")),   // F2
		c(2, 5): cell.NewString(in.Intern("three")), // F3
		c(0, 6): cell.NewString(in.Intern("apple")), // G1
		c(1, 6): cell.NewString(in.Intern("banana")),
		c(2, 6): cell.NewString(in.Intern("apricot")),
		c(0, 7): cell.NewNumber(3), // H1
		c(1, 7): cell.NewNumber(2), // H2
		c(2, 7): cell.NewNumber(1), // H3
	}
}

func TestVLookup(t *testing.T) {
	in := intern.New()
	src := lookupSource(in)

	wantString(t, in, run(t, in, src, `=VLOOKUP(2,E1:F3,2,FALSE)`), "two")
	wantString(t, in, run(t, in, src, `=VLOOKUP(2.5,E1:F3,2,TRUE)`), "two") // approximate
	wantString(t, in, run(t, in, src, `=VLOOKUP(3,E1:F3,2)`), "three")      // default TRUE
	wantErr(t, run(t, in, src, `=VLOOKUP(0.5,E1:F3,2,TRUE)`), cell.ErrNA)
	wantErr(t, run(t, in, src, `=VLOOKUP(5,E1:F3,2,FALSE)`), cell.ErrNA)
	wantErr(t, run(t, in, src, `=VLOOKUP(2,E1:F3,0,FALSE)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=VLOOKUP(2,E1:F3,3,FALSE)`), cell.ErrRef)
}

func TestIndex(t *testing.T) {
	in := intern.New()
	src := lookupSource(in)

	wantString(t, in, run(t, in, src, `=INDEX(E1:F3,2,2)`), "two")
	wantNum(t, run(t, in, src, `=INDEX(E1:F3,3,1)`), 3)
	wantNum(t, run(t, in, src, `=INDEX(E1:E3,2)`), 2) // single column
	wantString(t, in, run(t, in, src, `=INDEX(F1:F3,2)`), "two")
	wantString(t, in, run(t, in, src, `=INDEX(E1:F1,2)`), "one") // single row
	wantErr(t, run(t, in, src, `=INDEX(E1:F3,4,1)`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=INDEX(E1:F3,-1,1)`), cell.ErrValue)
	// A single index into a 2-D range selects the whole row.
	wantNum(t, run(t, in, src, `=SUM(INDEX(E1:F3,2))`), 2)
	wantNum(t, run(t, in, src, `=SUM(INDEX({1,2;3,4},2))`), 7)
}

func TestMatch(t *testing.T) {
	in := intern.New()
	src := lookupSource(in)

	wantNum(t, run(t, in, src, `=MATCH(2,E1:E3,0)`), 2)
	wantNum(t, run(t, in, src, `=MATCH("banana",G1:G3,0)`), 2)
	wantNum(t, run(t, in, src, `=MATCH("ap*",G1:G3,0)`), 1) // wildcard
	wantNum(t, run(t, in, src, `=MATCH(2.5,E1:E3,1)`), 2)   // approximate ascending
	wantNum(t, run(t, in, src, `=MATCH(2.5,E1:E3)`), 2)     // default is 1
	wantNum(t, run(t, in, src, `=MATCH(3.5,E1:E3,1)`), 3)
	wantNum(t, run(t, in, src, `=MATCH(2,H1:H3,-1)`), 2) // approximate descending
	wantNum(t, run(t, in, src, `=MATCH(2.5,H1:H3,-1)`), 1)
	wantErr(t, run(t, in, src, `=MATCH(0.5,E1:E3,1)`), cell.ErrNA)
	wantErr(t, run(t, in, src, `=MATCH(2,G1:G3,0)`), cell.ErrNA)
	wantErr(t, run(t, in, src, `=MATCH(2,E1:F3,0)`), cell.ErrNA) // 2-D array
}

func TestFind(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, `=FIND("b","abcd")`), 2)
	wantNum(t, run(t, in, src, `=FIND("cd","abcd")`), 3)
	wantNum(t, run(t, in, src, `=FIND("a","abc",1)`), 1)
	wantNum(t, run(t, in, src, `=FIND("","abc")`), 1)
	wantErr(t, run(t, in, src, `=FIND("B","abcd")`), cell.ErrValue)   // case-sensitive
	wantErr(t, run(t, in, src, `=FIND("a","abcd",2)`), cell.ErrValue) // not found
	wantErr(t, run(t, in, src, `=FIND("a","abc",0)`), cell.ErrValue)
}

// LOOKUP pairs the lookup vector and result vector positionally even when the
// result vector is shorter or longer; an index past its end is #N/A.
func TestLookupMismatchedVectorLengths(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantNum(t, run(t, in, src, `=LOOKUP(1,{1,2,3},{10,20})`), 10)
	wantNum(t, run(t, in, src, `=LOOKUP(1,{1,2},{10,20,30})`), 10)
	wantNum(t, run(t, in, src, `=LOOKUP(2.5,{1,2,3},{10,20})`), 20)
	wantErr(t, run(t, in, src, `=LOOKUP(3,{1,2,3},{10,20})`), cell.ErrNA)
	wantErr(t, run(t, in, src, `=LOOKUP(3,{1,2,3},{10})`), cell.ErrNA)
	wantString(t, in, run(t, in, src, `=LOOKUP(1,{1,2,3},"abc")`), "abc")
	// Error elements in the lookup vector are skipped.
	wantNum(t, run(t, in, src, `=LOOKUP(1,{1,#DIV/0!,2},{10,20,30})`), 10)
}
