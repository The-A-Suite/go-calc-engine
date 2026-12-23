package formula

import (
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

type metaSource struct {
	cells      mapSource
	formulas   map[cell.Coord]string
	widths     map[uint32]float64
	formats    map[cell.Coord]string
	sheetNames map[string]uint16
	sheetList  []string
	sheetCount int
	fileName   string
}

func (m *metaSource) CellAt(c cell.Coord) cell.CellValue { return m.cells.CellAt(c) }
func (m *metaSource) SheetCount() int                    { return m.sheetCount }

func (m *metaSource) FormulaText(c cell.Coord) (string, bool) {
	s, ok := m.formulas[c]
	return s, ok
}

func (m *metaSource) ColumnWidth(sheet uint16, col uint32) (float64, bool) {
	w, ok := m.widths[col]
	return w, ok
}

func (m *metaSource) CellFormat(c cell.Coord) string { return m.formats[c] }

func (m *metaSource) FileName() string { return m.fileName }

func (m *metaSource) SheetName(sheet uint16) string {
	if int(sheet) < len(m.sheetList) {
		return m.sheetList[sheet]
	}
	return ""
}

func (m *metaSource) SheetID(name string) (uint16, bool) {
	id, ok := m.sheetNames[strings.ToLower(name)]
	return id, ok
}

func runMetaAt(t *testing.T, in *intern.Interner, src *metaSource, at cell.Coord, f string) cell.CellValue {
	t.Helper()
	n, err := ParseWithSheets(f, at.Sheet(), src)
	if err != nil {
		t.Fatalf("Parse(%q): %v", f, err)
	}
	p, err := Compile(n)
	if err != nil {
		t.Fatalf("Compile(%q): %v", f, err)
	}
	vm := NewVM(in, src)
	vm.SetMeta(src)
	vm.SetCurrentCell(at)
	v, err := vm.Run(p)
	if err != nil {
		t.Fatalf("Run(%q): %v", f, err)
	}
	cell.AssertValid(v)
	return v
}

func TestMetaFunctions(t *testing.T) {
	in := intern.New()
	src := &metaSource{
		cells: mapSource{
			cell.MakeCoord(0, 0, 0): cell.NewNumber(42),
			cell.MakeCoord(0, 1, 1): cell.NewString(in.Intern("hi")),
		},
		formulas: map[cell.Coord]string{
			cell.MakeCoord(0, 0, 3): "=1+2",
			cell.MakeCoord(0, 1, 3): "SUM(A1:A2)",
		},
		widths:     map[uint32]float64{0: 20.2},
		formats:    map[cell.Coord]string{cell.MakeCoord(0, 0, 0): "0.00"},
		sheetNames: map[string]uint16{"sheet1": 0, "data": 1},
		sheetCount: 3,
	}
	at := cell.MakeCoord(0, 0, 0)

	wantNum(t, runMetaAt(t, in, src, at, "=SHEET()"), 1)
	wantNum(t, runMetaAt(t, in, src, at, `=SHEET("Data")`), 2)
	wantErr(t, runMetaAt(t, in, src, at, `=SHEET("Nope")`), cell.ErrNA)
	wantNum(t, runMetaAt(t, in, src, at, "=SHEET(Data!A1)"), 2)
	wantNum(t, runMetaAt(t, in, src, at, "=SHEETS()"), 3)
	wantNum(t, runMetaAt(t, in, src, at, "=SHEETS(A1:B2)"), 1)

	wantString(t, in, runMetaAt(t, in, src, at, "=FORMULATEXT(D1)"), "=1+2")
	wantString(t, in, runMetaAt(t, in, src, at, "=FORMULATEXT(D2)"), "=SUM(A1:A2)")
	wantErr(t, runMetaAt(t, in, src, at, "=FORMULATEXT(A1)"), cell.ErrNA)
	wantErr(t, runMetaAt(t, in, src, at, "=FORMULATEXT(5)"), cell.ErrValue)
	if v := runMetaAt(t, in, src, at, "=ISFORMULA(D1)"); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("ISFORMULA(D1) = %+v, want TRUE", v)
	}
	if v := runMetaAt(t, in, src, at, "=ISFORMULA(A1)"); v.Type != cell.TypeBool || v.Bool {
		t.Errorf("ISFORMULA(A1) = %+v, want FALSE", v)
	}
	wantErr(t, runMetaAt(t, in, src, at, "=ISFORMULA(5)"), cell.ErrValue)

	wantString(t, in, runMetaAt(t, in, src, at, `=CELL("address",A1)`), "$A$1")
	wantString(t, in, runMetaAt(t, in, src, at, `=CELL("address",B2)`), "$B$2")
	wantString(t, in, runMetaAt(t, in, src, cell.MakeCoord(0, 1, 1), `=CELL("address")`), "$B$2")
	wantString(t, in, runMetaAt(t, in, src, at, `=CELL("address",A1:B2)`), "$A$1")
	wantNum(t, runMetaAt(t, in, src, at, `=CELL("col",B2)`), 2)
	wantNum(t, runMetaAt(t, in, src, at, `=CELL("row",B2)`), 2)
	wantNum(t, runMetaAt(t, in, src, at, `=CELL("contents",A1)`), 42)
	wantNum(t, runMetaAt(t, in, src, at, `=CELL("contents",C3)`), 0)
	wantString(t, in, runMetaAt(t, in, src, at, `=CELL("type",A1)`), "v")
	wantString(t, in, runMetaAt(t, in, src, at, `=CELL("type",B2)`), "l")
	wantString(t, in, runMetaAt(t, in, src, at, `=CELL("type",C3)`), "b")
	wantNum(t, runMetaAt(t, in, src, at, `=CELL("width",A1)`), 20)
	wantString(t, in, runMetaAt(t, in, src, at, `=CELL("format",A1)`), "F2")
	wantString(t, in, runMetaAt(t, in, src, at, `=CELL("format",B2)`), "G")
	wantString(t, in, runMetaAt(t, in, src, at, `=CELL("format",D2)`), "G")
	wantNum(t, runMetaAt(t, in, src, at, `=CELL("protect",A1)`), 1)
	wantNum(t, runMetaAt(t, in, src, at, `=CELL("color",A1)`), 0)
	wantNum(t, runMetaAt(t, in, src, at, `=CELL("parentheses",A1)`), 0)
	wantErr(t, runMetaAt(t, in, src, at, `=CELL("bogus",A1)`), cell.ErrValue)
	wantErr(t, runMetaAt(t, in, src, at, `=CELL("address",5)`), cell.ErrValue)
}

func TestCellFormatCode(t *testing.T) {
	cases := map[string]string{
		"":                           "G",
		"General":                    "G",
		"0.00":                       "F2",
		"0":                          "F0",
		"0%":                         "P0",
		"0.00%":                      "P2",
		"$#,##0.00":                  "C2",
		"#,##0":                      ",0",
		"#,##0.00":                   ",2",
		"# ?/?":                      "G",
		"$#,##0_);[Red]($#,##0)":     "C0-",
		"#,##0.00_);[Red](#,##0.00)": ",2-",
		"#,##0;(#,##0)":              ",0",
		"(#,##0);(#,##0)":            ",0()",
		"(0.00)":                     "F2()",
		"0.00E+00":                   "S2",
		"yyyy-mm-dd":                 "D4",
		"mm/dd/yyyy":                 "D4",
		"dd-mmm-yy":                  "D1",
		"d-mmm":                      "D2",
		"mmm-yy":                     "D3",
		"mm-dd-yy":                   "D5",
		"h:mm:ss AM/PM":              "D6",
		"h:mm AM/PM":                 "D7",
		"h:mm:ss":                    "D8",
		"h:mm":                       "D9",
		"yyyy-mm-dd h:mm":            "D4",
	}
	for format, want := range cases {
		if got := cellFormatCode(format); got != want {
			t.Errorf("cellFormatCode(%q) = %q, want %q", format, got, want)
		}
	}
}
