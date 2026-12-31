package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

// TestLookupBlankSemantics pins Excel's blank-cell lookup behavior, verified
// against Excel 365 ground truth: blank cells never match 0, "" or FALSE in
// exact lookup; a blank lookup value matches numeric 0 in MATCH/VLOOKUP but
// matches only blank cells in XLOOKUP.
func TestLookupBlankSemantics(t *testing.T) {
	in := intern.New()
	str := func(s string) cell.CellValue { return cell.NewString(in.Intern(s)) }
	src := mapSource{
		// B2:C4 keys: "a", blank, "b".
		cell.MakeCoord(0, 1, 1): str("a"),
		cell.MakeCoord(0, 1, 2): str("one"),
		cell.MakeCoord(0, 2, 2): str("blankresult"),
		cell.MakeCoord(0, 3, 1): str("b"),
		cell.MakeCoord(0, 3, 2): str("two"),
		// D2:D3 numeric keys 0, 5.
		cell.MakeCoord(0, 1, 3): cell.NewNumber(0),
		cell.MakeCoord(0, 2, 3): cell.NewNumber(5),
		// H2:H4: formula-style empty text, blank, "z".
		cell.MakeCoord(0, 1, 7): str(""),
		cell.MakeCoord(0, 1, 8): str("formulaempty"),
		cell.MakeCoord(0, 2, 8): str("blank2"),
		cell.MakeCoord(0, 3, 7): str("z"),
		cell.MakeCoord(0, 3, 8): str("zed"),
	}

	// VLOOKUP exact: blank lookup coerces to numeric 0; blank/empty-text keys
	// are not matched.
	wantErr(t, run(t, in, src, `=VLOOKUP(A1,B2:C4,2,FALSE)`), cell.ErrNA)
	wantErr(t, run(t, in, src, `=VLOOKUP("",B2:C4,2,FALSE)`), cell.ErrNA)
	wantString(t, in, run(t, in, src, `=VLOOKUP("",H2:I4,2,FALSE)`), "formulaempty")
	wantErr(t, run(t, in, src, `=HLOOKUP(A1,B1:C3,2,FALSE)`), cell.ErrNA)

	// MATCH exact: blank lookup matches numeric 0 only.
	wantErr(t, run(t, in, src, `=MATCH(A1,B2:B4,0)`), cell.ErrNA)
	wantErr(t, run(t, in, src, `=MATCH("",B2:B4,0)`), cell.ErrNA)
	wantNum(t, run(t, in, src, `=MATCH(A1,D2:D3,0)`), 1)
	wantNum(t, run(t, in, src, `=MATCH("",H2:H4,0)`), 1)

	// XLOOKUP: blank matches only truly blank cells; "" matches only empty text.
	wantString(t, in, run(t, in, src, `=_xlfn.XLOOKUP(A1,B2:B4,C2:C4)`), "blankresult")
	wantErr(t, run(t, in, src, `=_xlfn.XLOOKUP("",B2:B4,C2:C4)`), cell.ErrNA)
	wantString(t, in, run(t, in, src, `=_xlfn.XLOOKUP("",H2:H4,I2:I4)`), "formulaempty")
	wantString(t, in, run(t, in, src, `=_xlfn.XLOOKUP(A1,H2:H4,I2:I4)`), "blank2")
	wantErr(t, run(t, in, src, `=_xlfn.XLOOKUP(A1,D2:D3,H2:H3)`), cell.ErrNA)

	// COUNTIF: blank criteria cell behaves like criterion 0, not "".
	wantNum(t, run(t, in, src, `=COUNTIF(B2:B4,A1)`), 0)
	wantNum(t, run(t, in, src, `=COUNTIF(H2:H4,A1)`), 0)
	wantNum(t, run(t, in, src, `=COUNTIF(H2:H4,"")`), 2)
	wantNum(t, run(t, in, src, `=COUNTIF(D2:D3,A1)`), 1)
}
