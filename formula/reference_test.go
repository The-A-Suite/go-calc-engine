package formula

import (
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestRowsColumns(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1), // A1
	}

	wantNum(t, run(t, in, src, "=ROWS(B2:D4)"), 3)
	wantNum(t, run(t, in, src, "=COLUMNS(B2:D4)"), 3)
	wantNum(t, run(t, in, src, "=ROWS(A1)"), 1)
	wantNum(t, run(t, in, src, "=COLUMNS(A1)"), 1)
	wantNum(t, run(t, in, src, "=ROWS(5)"), 1)
	wantNum(t, run(t, in, src, `=COLUMNS("x")`), 1)
}

func TestRowColumn(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=ROW(B2)"), 2)
	wantNum(t, run(t, in, src, "=COLUMN(C1)"), 3)
	wantNum(t, run(t, in, src, "=ROW(B2:D4)"), 2)
	wantNum(t, run(t, in, src, "=COLUMN(B2:D4)"), 2)

	wantErr(t, run(t, in, src, "=ROW(5)"), cell.ErrValue)
	wantErr(t, run(t, in, src, `=COLUMN("A1")`), cell.ErrValue)
}

func TestAddress(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	cases := []struct{ formula, want string }{
		{`=ADDRESS(2,3)`, "$C$2"},
		{`=ADDRESS(2,3,1)`, "$C$2"},
		{`=ADDRESS(2,3,2)`, "C$2"},
		{`=ADDRESS(2,3,3)`, "$C2"},
		{`=ADDRESS(2,3,4)`, "C2"},
		{`=ADDRESS(2,3,1,FALSE)`, "R2C3"},
		{`=ADDRESS(2,3,2,FALSE)`, "R2C[3]"},
		{`=ADDRESS(2,3,3,FALSE)`, "R[2]C3"},
		{`=ADDRESS(2,3,4,FALSE)`, "R[2]C[3]"},
		{`=ADDRESS(1,1,4,TRUE,"Sheet1")`, "Sheet1!A1"},
		{`=ADDRESS(1,1,4,TRUE,"")`, "A1"},
		{`=ADDRESS(1,27)`, "$AA$1"},
		{`=ADDRESS(1048576,16384)`, "$XFD$1048576"},
	}
	for _, tc := range cases {
		wantString(t, in, run(t, in, src, tc.formula), tc.want)
	}

	wantErr(t, run(t, in, src, "=ADDRESS(0,1)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=ADDRESS(1,0)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=ADDRESS(1048577,1)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=ADDRESS(1,16385)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=ADDRESS(1,1,0)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=ADDRESS(1,1,5)"), cell.ErrValue)
}

// runAt evaluates a formula in a known cell, giving zero-argument ROW/COLUMN
// and relative R1C1 references a current-cell context.
func runAt(t *testing.T, in *intern.Interner, src CellSource, at cell.Coord, f string) cell.CellValue {
	t.Helper()
	n, err := Parse(f, at.Sheet())
	if err != nil {
		t.Fatalf("Parse(%q): %v", f, err)
	}
	p, err := Compile(n)
	if err != nil {
		t.Fatalf("Compile(%q): %v", f, err)
	}
	vm := NewVM(in, src)
	vm.SetCurrentCell(at)
	v, err := vm.Run(p)
	if err != nil {
		t.Fatalf("Run(%q): %v", f, err)
	}
	cell.AssertValid(v)
	return v
}

func TestRowColumnCurrentCell(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	at := cell.MakeCoord(0, 2, 1) // B3

	wantNum(t, runAt(t, in, src, at, "=ROW()"), 3)
	wantNum(t, runAt(t, in, src, at, "=COLUMN()"), 2)
}

func TestOffset(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1), // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2), // A2
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3), // A3
		cell.MakeCoord(0, 0, 1): cell.NewNumber(4), // B1
	}

	wantNum(t, run(t, in, src, "=OFFSET(A1,1,0)"), 2)
	wantNum(t, run(t, in, src, "=SUM(OFFSET(A1,0,0,3,1))"), 6)
	wantNum(t, run(t, in, src, "=ROWS(OFFSET(A1,1,0,2,3))"), 2)
	wantNum(t, run(t, in, src, "=COLUMNS(OFFSET(A1,1,0,2,3))"), 3)
	wantNum(t, run(t, in, src, "=SUM(OFFSET(A3,0,0,-2,1))"), 5)   // negative height grows up
	wantNum(t, run(t, in, src, "=SUM(OFFSET(B1,0,0,1,-2))"), 5)   // negative width grows left
	wantNum(t, run(t, in, src, "=ROWS(OFFSET(A1:A2,0,0))"), 2)    // defaults to base size
	wantNum(t, run(t, in, src, "=COLUMNS(OFFSET(A1:A2,0,0))"), 1) // defaults to base size

	wantErr(t, run(t, in, src, "=OFFSET(A1,-1,0)"), cell.ErrRef)
	wantErr(t, run(t, in, src, "=OFFSET(A1,0,0,0,1)"), cell.ErrRef)
	wantErr(t, run(t, in, src, "=OFFSET(5,0,0)"), cell.ErrValue)
}

func TestIndirect(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(10), // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(20), // A2
		cell.MakeCoord(0, 2, 0): cell.NewNumber(30), // A3
	}

	wantNum(t, run(t, in, src, `=INDIRECT("A2")`), 20)
	wantNum(t, run(t, in, src, `=INDIRECT("a2")`), 20)
	wantNum(t, run(t, in, src, `=INDIRECT("$A$3")`), 30)
	wantNum(t, run(t, in, src, `=SUM(INDIRECT("A1:A3"))`), 60)
	wantNum(t, run(t, in, src, `=SUM(INDIRECT("A3:A1"))`), 60) // reversed range normalizes

	wantErr(t, run(t, in, src, `=INDIRECT("A0")`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=INDIRECT("1A")`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=INDIRECT("")`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=INDIRECT("A1:B2:C3")`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=INDIRECT("XFE1")`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=INDIRECT("A1048577")`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=INDIRECT(5)`), cell.ErrRef)
}

func TestIndirectR1C1(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(10), // A1
		cell.MakeCoord(0, 0, 1): cell.NewNumber(25), // B1
		cell.MakeCoord(0, 1, 1): cell.NewNumber(20), // B2
		cell.MakeCoord(0, 2, 2): cell.NewNumber(99), // C3
	}
	at := cell.MakeCoord(0, 1, 1) // B2

	wantNum(t, runAt(t, in, src, at, `=INDIRECT("R[-1]C[-1]",FALSE)`), 10)
	wantNum(t, runAt(t, in, src, at, `=INDIRECT("RC",FALSE)`), 20)
	wantNum(t, runAt(t, in, src, at, `=INDIRECT("R1C1",FALSE)`), 10)
	wantNum(t, runAt(t, in, src, at, `=INDIRECT("R[1]C[1]",FALSE)`), 99)
	wantNum(t, runAt(t, in, src, at, `=INDIRECT("R[-1]C",FALSE)`), 25)
	wantErr(t, runAt(t, in, src, at, `=INDIRECT("R0C1",FALSE)`), cell.ErrRef)
	wantErr(t, runAt(t, in, src, at, `=INDIRECT("R[-2]C",FALSE)`), cell.ErrRef)
}

// sheetSource adds sheet-name resolution to a value map, standing in for the
// engine's liveSource.
type sheetSource struct {
	vals   mapSource
	sheets map[string]uint16
}

func (s sheetSource) CellAt(c cell.Coord) cell.CellValue { return s.vals.CellAt(c) }

func (s sheetSource) SheetID(name string) (uint16, bool) {
	for n, id := range s.sheets {
		if strings.EqualFold(n, name) {
			return id, true
		}
	}
	return 0, false
}

func TestIndirectSheetQualified(t *testing.T) {
	in := intern.New()
	src := sheetSource{
		vals: mapSource{
			cell.MakeCoord(0, 0, 0): cell.NewNumber(1), // Sheet1!A1
			cell.MakeCoord(1, 0, 0): cell.NewNumber(7), // Data!A1
		},
		sheets: map[string]uint16{"Sheet1": 0, "Data": 1},
	}

	wantNum(t, run(t, in, src, `=INDIRECT("Data!A1")`), 7)
	wantNum(t, run(t, in, src, `=INDIRECT("data!A1")`), 7)
	wantNum(t, run(t, in, src, `=INDIRECT("'Data'!A1")`), 7)
	wantNum(t, run(t, in, src, `=INDIRECT("Sheet1!A1")`), 1)
	wantErr(t, run(t, in, src, `=INDIRECT("Missing!A1")`), cell.ErrRef)
}
