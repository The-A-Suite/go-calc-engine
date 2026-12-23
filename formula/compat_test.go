package formula

import (
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestFutureFunctionPrefix(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=_xlfn.SUM(1,2)"), 3)
	wantNum(t, run(t, in, src, "=_xlfn.ABS(-3)"), 3)
	wantString(t, in, run(t, in, src, `=_xlfn._xlws.CONCAT("a","b")`), "ab")
	wantString(t, in, run(t, in, src, `=_xlws.CONCAT("x","y")`), "xy")

	n, err := Parse("=_xlfn.NOT_A_FUNCTION(1)", 0)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Compile(n); err == nil {
		t.Fatal("unknown prefixed function should fail to compile")
	}
}

func TestImplicitIntersection(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),  // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),  // A2
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3),  // A3
		cell.MakeCoord(0, 0, 1): cell.NewNumber(10), // B1
		cell.MakeCoord(0, 1, 1): cell.NewNumber(4),  // B2
		cell.MakeCoord(0, 0, 2): cell.NewNumber(20), // C1
	}
	at := cell.MakeCoord(0, 1, 1)  // B2
	far := cell.MakeCoord(0, 3, 3) // D4

	wantNum(t, runAt(t, in, src, at, "=@A1:A3"), 2)  // column range intersects row 2
	wantNum(t, runAt(t, in, src, at, "=@A1:C1"), 10) // row range intersects column B
	wantNum(t, runAt(t, in, src, at, "=@A1:B2"), 4)  // 2D range contains B2
	wantNum(t, runAt(t, in, src, at, "=@A2"), 2)     // single-cell reference
	wantNum(t, runAt(t, in, src, at, "=@5"), 5)      // scalar passes through
	wantNum(t, runAt(t, in, src, at, "=@A1:A3*10"), 20)
	wantNum(t, runAt(t, in, src, at, "=@SUM(A1:A3)"), 6)

	wantErr(t, runAt(t, in, src, far, "=@A1:A3"), cell.ErrValue)
	wantErr(t, runAt(t, in, src, far, "=@A1:B2"), cell.ErrValue)

	// Standalone Evaluate has no formula cell; fall back to the top-left cell.
	wantNum(t, run(t, in, src, "=@A1:A3"), 1)
}

type testSheets map[string]uint16

func (s testSheets) SheetID(name string) (uint16, bool) {
	id, ok := s[strings.ToLower(name)]
	return id, ok
}

func TestShiftFormula(t *testing.T) {
	cases := []struct {
		src        string
		sheets     SheetResolver
		dRow, dCol int
		want       string
	}{
		{"=A1+$B$2+C$3+$D4", nil, 1, 2, "=C2+$B$2+E$3+$D5"},
		{"SUM(A1:B2)", nil, 2, 1, "SUM(B3:C4)"},
		{"A1", nil, -1, 0, "#REF!"},
		{"=A1", nil, 0, -1, "=#REF!"},
		{"F1", nil, 0, -6, "#REF!"},
		{"A1048576", nil, 1, 0, "#REF!"},
		{"XFD1", nil, 0, 1, "#REF!"},
		{`="A1"&A1`, nil, 1, 1, `="A1"&B2`},
		{"_xlfn.ABS(A1)", nil, 1, 0, "_xlfn.ABS(A2)"},
		{"$A1:A$2", nil, 1, 1, "$A2:B$2"},
		{"=A1", nil, 0, 0, "=A1"},
		{
			"Sheet2!A1+'My Sheet'!B2",
			testSheets{"sheet2": 1, "my sheet": 2},
			1, 1,
			"Sheet2!B2+'My Sheet'!C3",
		},
	}
	for _, tc := range cases {
		got, err := ShiftFormula(tc.src, 0, tc.sheets, tc.dRow, tc.dCol)
		if err != nil {
			t.Fatalf("ShiftFormula(%q, %d, %d): %v", tc.src, tc.dRow, tc.dCol, err)
		}
		if got != tc.want {
			t.Errorf("ShiftFormula(%q, %d, %d) = %q, want %q", tc.src, tc.dRow, tc.dCol, got, tc.want)
		}
	}

	got, err := ShiftFormula("=SUM(Table1[Amount],Table1[@Qty])", 0, nil, 1, 0)
	if err != nil {
		t.Fatalf("ShiftFormula with structured refs: %v", err)
	}
	if got != "=SUM(Table1[Amount],Table1[@Qty])" {
		t.Errorf("structured refs should pass through unchanged, got %q", got)
	}
}
