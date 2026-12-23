package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestUnionReferenceFidelity(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),  // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),  // A2
		cell.MakeCoord(0, 0, 1): cell.NewNumber(10), // B1
		cell.MakeCoord(0, 1, 1): cell.NewNumber(20), // B2
	}

	// INDEX area_num selects an area from a union.
	wantNum(t, run(t, in, src, "=INDEX((A1:A2,B1:B2),2,1,1)"), 2)
	wantNum(t, run(t, in, src, "=INDEX((A1:A2,B1:B2),2,1,2)"), 20)
	wantNum(t, run(t, in, src, "=INDEX((A1:A2,B1:B2),2,1)"), 2)
	wantNum(t, run(t, in, src, "=SUM(INDEX((A1:A2,B1:B2),0,0,2))"), 30)
	wantErr(t, run(t, in, src, "=INDEX((A1:A2,B1:B2),1,1,3)"), cell.ErrRef)
	wantErr(t, run(t, in, src, "=INDEX((A1:A2,B1:B2),1,1,0)"), cell.ErrRef)

	// Functions that require a single area reject unions with #VALUE!.
	for _, f := range []string{
		"=ROWS((A1:A2,B1:B2))",
		"=COLUMNS((A1:A2,B1:B2))",
		"=ROW((A1:A2,B1:B2))",
		"=COLUMN((A1:A2,B1:B2))",
		"=OFFSET((A1:A2,B1:B2),0,0)",
		"=SINGLE((A1:A2,B1:B2))",
		`=CELL("row",(A1:A2,B1:B2))`,
		"=MATCH(20,(A1:A2,B1:B2),0)",
		"=VLOOKUP(1,(A1:A2,B1:B2),1,FALSE)",
		"=HLOOKUP(1,(A1:A2,B1:B2),1,FALSE)",
		"=LOOKUP(1,(A1:A2,B1:B2))",
		"=XLOOKUP(1,(A1:A2,B1:B2),(A1:A2,B1:B2))",
		"=XMATCH(1,(A1:A2,B1:B2))",
	} {
		wantErr(t, run(t, in, src, f), cell.ErrValue)
	}

	// Existing iteration-based union behavior remains intact.
	wantNum(t, run(t, in, src, "=SUM((A1:A2,B1:B2))"), 33)
	wantNum(t, run(t, in, src, "=AREAS((A1:A2,B1:B2))"), 2)
	if v := run(t, in, src, "=ISREF((A1,B1))"); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("ISREF((A1,B1)) = %+v, want TRUE", v)
	}

	// Cross-sheet unions evaluate across areas and select with INDEX area_num.
	span := newSpanSource("Sheet1", "Data")
	span.vals[cell.MakeCoord(0, 0, 0)] = cell.NewNumber(1)
	span.vals[cell.MakeCoord(0, 1, 0)] = cell.NewNumber(2)
	span.vals[cell.MakeCoord(1, 0, 0)] = cell.NewNumber(10)
	span.vals[cell.MakeCoord(1, 1, 0)] = cell.NewNumber(20)
	wantNum(t, runSheets(t, in, span, span, "=SUM((A1:A2,Data!A1:A2))"), 33)
	wantNum(t, runSheets(t, in, span, span, "=AREAS((A1,Data!A1))"), 2)
	wantNum(t, runSheets(t, in, span, span, "=INDEX((A1:A2,Data!A1:A2),2,1,2)"), 20)
	wantErr(t, runSheets(t, in, span, span, "=ROWS((A1:A2,Data!A1:A2))"), cell.ErrValue)
}

func TestUnionTopLevelDefinitionAndThreeD(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),  // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),  // A2
		cell.MakeCoord(0, 0, 1): cell.NewNumber(10), // B1
		cell.MakeCoord(0, 1, 1): cell.NewNumber(20), // B2
	}

	// Top-level comma lists (as Excel writes in multi-area defined names)
	// parse into a union node and evaluate like parenthesized unions.
	n, err := Parse("A1:A2,B1:B2", 0)
	if err != nil {
		t.Fatalf("Parse top-level union: %v", err)
	}
	u, ok := n.(*UnionNode)
	if !ok || len(u.Areas) != 2 {
		t.Fatalf("Parse top-level union = %#v, want UnionNode with 2 areas", n)
	}
	wantNum(t, run(t, in, src, "=A1:A2,B1:B2"), 1)
	if _, err := Parse("A1:A2,", 0); err == nil {
		t.Fatal("expected top-level trailing union comma error")
	}

	// 3D spans expand to one area per sheet inside a union.
	src3 := newSpanSource("Jan", "Feb", "Mar")
	for sheet := 0; sheet < 3; sheet++ {
		base := float64(sheet + 1)
		src3.vals[cell.MakeCoord(uint16(sheet), 0, 0)] = cell.NewNumber(base)
		src3.vals[cell.MakeCoord(uint16(sheet), 1, 0)] = cell.NewNumber(base * 10)
		src3.vals[cell.MakeCoord(uint16(sheet), 0, 1)] = cell.NewNumber(base * 100)
	}
	wantNum(t, runSheets(t, in, src3, src3, "=SUM((Jan:Mar!A1,Jan!B1))"), 106)
	wantNum(t, runSheets(t, in, src3, src3, "=AREAS((Jan:Mar!A1,Jan!B1))"), 4)
	wantNum(t, runSheets(t, in, src3, src3, "=INDEX((Jan:Mar!A1,Jan!B1),1,1,4)"), 100)
	wantNum(t, runSheets(t, in, src3, src3, "=SUM((Jan:Feb!A1,Mar!A1))"), 6)
}
