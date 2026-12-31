package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func hlookupSource(in *intern.Interner) mapSource {
	c := func(row, col uint32) cell.Coord { return cell.MakeCoord(0, row, col) }
	return mapSource{
		c(0, 1): cell.NewNumber(1), // B1
		c(0, 2): cell.NewNumber(2), // C1
		c(0, 3): cell.NewNumber(3), // D1
		c(1, 1): cell.NewString(in.Intern("one")),
		c(1, 2): cell.NewString(in.Intern("two")),
		c(1, 3): cell.NewString(in.Intern("three")),
	}
}

func TestHLookup(t *testing.T) {
	in := intern.New()
	src := hlookupSource(in)

	wantString(t, in, run(t, in, src, `=HLOOKUP(2,B1:D2,2,FALSE)`), "two")
	wantString(t, in, run(t, in, src, `=HLOOKUP(2.5,B1:D2,2,TRUE)`), "two")
	wantString(t, in, run(t, in, src, `=HLOOKUP(2.5,B1:D2,2)`), "two")
	wantErr(t, run(t, in, src, `=HLOOKUP(4,B1:D2,2,FALSE)`), cell.ErrNA)
	wantErr(t, run(t, in, src, `=HLOOKUP(2,B1:D2,3,FALSE)`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=HLOOKUP(2,B1:D2,0,FALSE)`), cell.ErrValue)
}

func TestXLookup(t *testing.T) {
	in := intern.New()
	src := lookupSource(in)

	wantString(t, in, run(t, in, src, `=XLOOKUP(2,E1:E3,F1:F3)`), "two")
	wantString(t, in, run(t, in, src, `=XLOOKUP(2.5,E1:E3,F1:F3,"none",-1)`), "two")
	wantString(t, in, run(t, in, src, `=XLOOKUP(2.5,E1:E3,F1:F3,"none",1)`), "three")
	wantString(t, in, run(t, in, src, `=XLOOKUP(9,E1:E3,F1:F3,"missing")`), "missing")
	wantString(t, in, run(t, in, src, `=XLOOKUP("ap*",G1:G3,F1:F3,"no",2)`), "one")
	wantString(t, in, run(t, in, src, `=XLOOKUP(2,E1:E3,F1:F3,"no",0,-1)`), "two")
	wantErr(t, run(t, in, src, `=XLOOKUP(9,E1:E3,F1:F3)`), cell.ErrNA)
	// An omitted if_not_found is the default #N/A (not a blank).
	wantErr(t, run(t, in, src, `=XLOOKUP(9,E1:E3,F1:F3,,2)`), cell.ErrNA)
	// A not-found lookup reports #N/A before a return-array size mismatch.
	wantErr(t, run(t, in, src, `=XLOOKUP(9,E1:E3,F1:F1)`), cell.ErrNA)
	wantErr(t, run(t, in, src, `=XLOOKUP(2,E1:E3,F1:F1)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=XLOOKUP(2,E1:F3,F1:F3)`), cell.ErrValue)
}
