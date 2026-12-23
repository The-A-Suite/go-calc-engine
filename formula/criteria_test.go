package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func criteriaSource(in *intern.Interner) mapSource {
	num := func(row uint32, col uint32, _ float64) cell.Coord {
		return cell.MakeCoord(0, row, col)
	}
	text := func(row uint32, col uint32, _ string) cell.Coord {
		return cell.MakeCoord(0, row, col)
	}
	return mapSource{
		num(0, 0, 1):          cell.NewNumber(1), // A1
		num(1, 0, 2):          cell.NewNumber(2), // A2
		num(2, 0, 3):          cell.NewNumber(3), // A3
		text(0, 1, "apple"):   cell.NewString(in.Intern("apple")),
		text(1, 1, "banana"):  cell.NewString(in.Intern("banana")),
		text(2, 1, "apricot"): cell.NewString(in.Intern("apricot")),
		num(0, 2, 10):         cell.NewNumber(10), // C1
		num(1, 2, 20):         cell.NewNumber(20), // C2
		num(2, 2, 30):         cell.NewNumber(30), // C3
		text(0, 3, "a*"):      cell.NewString(in.Intern("a*")),
		text(0, 4, ">1"):      cell.NewString(in.Intern(">1")),
		num(0, 5, 0):          cell.NewError(cell.ErrNA), // F1
		text(0, 6, ""):        cell.NewString(in.Intern("")),
	}
}

func TestCountIf(t *testing.T) {
	in := intern.New()
	src := criteriaSource(in)

	wantNum(t, run(t, in, src, `=COUNTIF(A1:A3,">1")`), 2)
	wantNum(t, run(t, in, src, `=COUNTIF(A1:A3,">=2")`), 2)
	wantNum(t, run(t, in, src, `=COUNTIF(A1:A3,2)`), 1)
	wantNum(t, run(t, in, src, `=COUNTIF(A1:A3,"<=0")`), 0)
	wantNum(t, run(t, in, src, `=COUNTIF(B1:B3,"a*")`), 2)
	wantNum(t, run(t, in, src, `=COUNTIF(B1:B3,"?????")`), 1) // apple
	wantNum(t, run(t, in, src, `=COUNTIF(B1:B3,"<>apple")`), 2)
	wantNum(t, run(t, in, src, `=COUNTIF(B1:B3,"APPLE")`), 1) // case-insensitive
	wantNum(t, run(t, in, src, `=COUNTIF(D1,"a~*")`), 1)      // escaped wildcard
	wantNum(t, run(t, in, src, `=COUNTIF(A1:A3,E1)`), 2)      // criterion from a cell
	wantNum(t, run(t, in, src, `=COUNTIF(A1:A3,"<>")`), 3)    // non-blank
	wantNum(t, run(t, in, src, `=COUNTIF(A1:A3,"")`), 0)
	wantNum(t, run(t, in, src, `=COUNTIF(F1,#N/A)`), 1) // error criterion
	wantNum(t, run(t, in, src, `=COUNTIF(G1,"=")`), 1)  // empty-string cell
}

func TestSumIf(t *testing.T) {
	in := intern.New()
	src := criteriaSource(in)

	wantNum(t, run(t, in, src, `=SUMIF(A1:A3,">1",C1:C3)`), 50)
	wantNum(t, run(t, in, src, `=SUMIF(A1:A3,">1",C1:C1)`), 50) // anchored, then expanded
	wantNum(t, run(t, in, src, `=SUMIF(A1:A3,">1")`), 5)
	wantNum(t, run(t, in, src, `=SUMIF(A1:A3,"<>2",C1:C3)`), 40)
	wantNum(t, run(t, in, src, `=SUMIF(B1:B3,"a*",C1:C3)`), 40)
	wantNum(t, run(t, in, src, `=SUMIF(A1:A3,2,C1:C3)`), 20)
	wantNum(t, run(t, in, src, `=SUMIF(A1:A3,9,C1:C3)`), 0)
}

func TestCountIfs(t *testing.T) {
	in := intern.New()
	src := criteriaSource(in)

	wantNum(t, run(t, in, src, `=COUNTIFS(A1:A3,">1",B1:B3,"a*")`), 1)
	wantNum(t, run(t, in, src, `=COUNTIFS(A1:A3,">1",B1:B3,"<>apricot")`), 1)
	wantNum(t, run(t, in, src, `=COUNTIFS(A1:A3,">=1")`), 3)
	wantNum(t, run(t, in, src, `=COUNTIFS(A1:A3,">=1",B1:B3,"?????")`), 1)
	wantNum(t, run(t, in, src, `=COUNTIFS(A1:A3,E1)`), 2) // criterion from a cell

	wantErr(t, run(t, in, src, `=COUNTIFS(A1:A3,">1",B1:B3)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=COUNTIFS(A1:A3,">0",B1:B2,"a*")`), cell.ErrValue)
}

func TestSumIfs(t *testing.T) {
	in := intern.New()
	src := criteriaSource(in)

	wantNum(t, run(t, in, src, `=SUMIFS(C1:C3,A1:A3,">1",B1:B3,"a*")`), 30)
	wantNum(t, run(t, in, src, `=SUMIFS(C1:C3,A1:A3,">1")`), 50)
	wantNum(t, run(t, in, src, `=SUMIFS(C1:C3,A1:A3,">9")`), 0)
	wantNum(t, run(t, in, src, `=SUMIFS(C1:C3,A1:A3,">=1",B1:B3,"<>banana")`), 40)

	wantErr(t, run(t, in, src, `=SUMIFS(C1:C3,A1:A3,">0",B1:B3)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=SUMIFS(C1:C3,A1:A2,">0")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=SUMIFS(C1:C3,A1:A1,">0")`), cell.ErrValue)
}

func TestAverageIf(t *testing.T) {
	in := intern.New()
	src := criteriaSource(in)

	wantNum(t, run(t, in, src, `=AVERAGEIF(A1:A3,">1",C1:C3)`), 25)
	wantNum(t, run(t, in, src, `=AVERAGEIF(A1:A3,">1")`), 2.5)
	wantNum(t, run(t, in, src, `=AVERAGEIF(A1:A3,"<=2",C1:C3)`), 15)

	wantErr(t, run(t, in, src, `=AVERAGEIF(A1:A3,">9",C1:C3)`), cell.ErrDiv0)
}

func TestAverageIfs(t *testing.T) {
	in := intern.New()
	src := criteriaSource(in)

	wantNum(t, run(t, in, src, `=AVERAGEIFS(C1:C3,A1:A3,">1")`), 25)
	wantNum(t, run(t, in, src, `=AVERAGEIFS(C1:C3,A1:A3,">1",B1:B3,"a*")`), 30)

	wantErr(t, run(t, in, src, `=AVERAGEIFS(C1:C3,A1:A3,">9")`), cell.ErrDiv0)
	wantErr(t, run(t, in, src, `=AVERAGEIFS(C1:C3,A1:A2,">0")`), cell.ErrValue)
}
