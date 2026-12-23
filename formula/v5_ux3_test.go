package formula

import (
	"errors"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

func TestUX3WholeColumnRowEvaluation(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),  // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),  // A2
		cell.MakeCoord(0, 0, 1): cell.NewNumber(10), // B1
		cell.MakeCoord(0, 4, 0): cell.NewNumber(5),  // A5
	}

	wantNum(t, run(t, in, src, "=SUM(A:A)"), 8)
	wantNum(t, run(t, in, src, "=SUM(1:1)"), 11)
	wantNum(t, run(t, in, src, "=COUNT(1:1)"), 2)
	wantNum(t, run(t, in, src, "=ROWS($A:$A)"), float64(cell.MaxRows))
	wantNum(t, run(t, in, src, "=ROWS(A:A)"), float64(cell.MaxRows))
	wantNum(t, run(t, in, src, "=COLUMNS(A:B)"), 2)
	wantNum(t, run(t, in, src, "=ROWS(1:2)"), 2)
	wantNum(t, run(t, in, src, "=COLUMNS(1:1)"), float64(cell.MaxCols))
}

func TestUX3WholeColumnRowRewritingAndShift(t *testing.T) {
	sheets := testSheets{"sheet2": 1, "data": 2}
	rewriteCases := []struct {
		name string
		got  func() (string, error)
		want string
	}{
		{
			"insert column before A",
			func() (string, error) {
				return RewriteInsert("=SUM(A:A)", 0, 0, sheets, AxisCol, 0, 1)
			},
			"=SUM(B:B)",
		},
		{
			"insert row does not move columns",
			func() (string, error) {
				return RewriteInsert("=SUM(A:A)", 0, 0, sheets, AxisRow, 0, 1)
			},
			"=SUM(A:A)",
		},
		{
			"insert column preserves qualifier",
			func() (string, error) {
				return RewriteInsert("=SUM(Sheet2!A:B)", 0, 1, sheets, AxisCol, 0, 1)
			},
			"=SUM(Sheet2!B:C)",
		},
		{
			"insert rows shifts whole rows",
			func() (string, error) {
				return RewriteInsert("=SUM(2:3)", 0, 0, sheets, AxisRow, 0, 2)
			},
			"=SUM(4:5)",
		},
		{
			"delete covered column becomes #REF!",
			func() (string, error) {
				return RewriteDelete("=SUM(A:A)", 0, 0, sheets, AxisCol, 0, 1)
			},
			"=SUM(#REF!)",
		},
		{
			"delete prior column shifts range",
			func() (string, error) {
				return RewriteDelete("=SUM(B:B)", 0, 0, sheets, AxisCol, 0, 1)
			},
			"=SUM(A:A)",
		},
		{
			"delete column shrinks spanning range",
			func() (string, error) {
				return RewriteDelete("=SUM(A:B)", 0, 0, sheets, AxisCol, 0, 1)
			},
			"=SUM(A:A)",
		},
		{
			"delete sheet drops whole range",
			func() (string, error) {
				return RewriteDeleteSheet("=SUM(Sheet2!A:A)", 0, 1, sheets)
			},
			"=SUM(#REF!)",
		},
		{
			"move whole column inside rect",
			func() (string, error) {
				return RewriteMove("=SUM(A:A)", 0, 0, sheets, 0, 0, cell.MaxRows-1, 0, 0, 1)
			},
			"=SUM(B:B)",
		},
		{
			"move whole column outside rect unchanged",
			func() (string, error) {
				return RewriteMove("=SUM(A:A)", 0, 0, sheets, 0, 1, cell.MaxRows-1, 1, 0, -1)
			},
			"=SUM(A:A)",
		},
		{
			"cross-sheet move qualifies whole column",
			func() (string, error) {
				return RewriteMoveTo("=SUM(A:A)", 0, 0, 1, "Data", sheets,
					0, 0, cell.MaxRows-1, 0, 0, 0)
			},
			"=SUM(Data!A:A)",
		},
		{
			"moved formula qualifies external whole range",
			func() (string, error) {
				return RewriteMovedFormula("=SUM(A:A)", 0, 1, "Sheet1", "Data", sheets,
					0, 0, 0, 0, 0, 0)
			},
			"=SUM(Sheet1!A:A)",
		},
	}
	for _, tc := range rewriteCases {
		got, err := tc.got()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}

	shiftCases := []struct {
		src        string
		dRow, dCol int
		want       string
	}{
		{"=SUM(A:B)", 0, 1, "=SUM(B:C)"},
		{"=SUM($A:$B)", 0, 1, "=SUM($A:$B)"},
		{"=SUM(1:2)", 1, 0, "=SUM(2:3)"},
		{"=SUM($1:$2)", 1, 0, "=SUM($1:$2)"},
		{"=SUM(A:A)", 0, -1, "=SUM(#REF!)"},
	}
	for _, tc := range shiftCases {
		got, err := ShiftFormula(tc.src, 0, nil, tc.dRow, tc.dCol)
		if err != nil {
			t.Fatalf("ShiftFormula(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("ShiftFormula(%q, %d, %d) = %q, want %q", tc.src, tc.dRow, tc.dCol, got, tc.want)
		}
	}
}

func TestUX3ParseErrors(t *testing.T) {
	cases := []struct {
		src     string
		msg     string
		pos     int
		line    int
		col     int
		context string
	}{
		{"=1+*2", "unexpected token", 3, 1, 4, "=1+*2"},
		{"=1+2+\n*3", "unexpected token", 6, 2, 1, "*3"},
		{`="unterminated`, "unterminated string", 1, 1, 2, `="unterminated`},
		{"=A:1", "matching whole row/column", 2, 1, 3, "=A:1"},
	}
	for _, tc := range cases {
		_, err := Parse(tc.src, 0)
		if err == nil {
			t.Fatalf("Parse(%q) succeeded, want error", tc.src)
		}
		var pe *ParseError
		if !errors.As(err, &pe) {
			t.Fatalf("Parse(%q) error type %T, want *ParseError", tc.src, err)
		}
		if !strings.Contains(pe.Message, tc.msg) {
			t.Errorf("Parse(%q) message = %q, want substring %q", tc.src, pe.Message, tc.msg)
		}
		if pe.Pos != tc.pos || pe.Line != tc.line || pe.Col != tc.col || pe.Context != tc.context {
			t.Errorf("Parse(%q) position = pos %d line %d col %d context %q, want pos %d line %d col %d context %q",
				tc.src, pe.Pos, pe.Line, pe.Col, pe.Context, tc.pos, tc.line, tc.col, tc.context)
		}
		if pe.Source != tc.src {
			t.Errorf("Parse(%q) source = %q", tc.src, pe.Source)
		}
		if !strings.Contains(pe.Error(), "line") || !strings.Contains(pe.Error(), "col") {
			t.Errorf("ParseError.Error() = %q, want position details", pe.Error())
		}
	}

	if _, err := Parse("=A:A\n", 0); err != nil {
		t.Fatalf("trailing newline parse: %v", err)
	}
}

func TestUX3LocalizedErrorsAndAliases(t *testing.T) {
	cases := []struct {
		src  string
		loc  format.InputLocale
		want string
	}{
		{"=WENN(#WERT!;1;2)", format.InputDE, "=IF(#VALUE!,1,2)"},
		{"=#BEZUG!", format.InputDE, "=#REF!"},
		{"=#ZAHL!", format.InputDE, "=#NUM!"},
		{"=#NV", format.InputDE, "=#N/A"},
		{"=#ÜBERLAUF!", format.InputDE, "=#SPILL!"},
		{"=SI(#VALEUR!;1;2)", format.InputFR, "=IF(#VALUE!,1,2)"},
		{"=#NOM?", format.InputFR, "=#NAME?"},
		{"=#NOMBRE!", format.InputFR, "=#NUM!"},
		{`=VERKETTEN("#WERT!";1)`, format.InputDE, `=CONCATENATE("#WERT!",1)`},
		{"=A1#", format.InputDE, "=A1#"},
		{"=KGRÖSSTE(A1:A3;1)", format.InputDE, "=LARGE(A1:A3,1)"},
		{"=OBERGRENZE(2,3;1)", format.InputDE, "=CEILING(2.3,1)"},
		{"=GGT(12;18)", format.InputDE, "=GCD(12,18)"},
		{"=TEXTVOR(\"a-b\";\"-\")", format.InputDE, `=TEXTBEFORE("a-b","-")`},
		{"=PLAFOND(2,3;1)", format.InputFR, "=CEILING(2.3,1)"},
		{"=GRANDE.VALEUR(A1:A3;1)", format.InputFR, "=LARGE(A1:A3,1)"},
		{"=FEUILLE()", format.InputFR, "=SHEET()"},
		{"=ZONES((A1:A2;B1:B2))", format.InputFR, "=AREAS((A1:A2,B1:B2))"},
	}
	for _, tc := range cases {
		got, err := TranslateLocalized(tc.src, tc.loc)
		if err != nil {
			t.Fatalf("TranslateLocalized(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("TranslateLocalized(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}

	for _, tc := range []struct {
		canonical string
		loc       format.InputLocale
		want      string
	}{
		{"=IFERROR(#VALUE!,0)", format.InputDE, "=WENNFEHLER(#WERT!;0)"},
		{"=#REF!", format.InputDE, "=#BEZUG!"},
		{"=#NUM!", format.InputFR, "=#NOMBRE!"},
	} {
		got, err := ToLocalized(tc.canonical, 0, nil, tc.loc)
		if err != nil {
			t.Fatalf("ToLocalized(%q): %v", tc.canonical, err)
		}
		if got != tc.want {
			t.Errorf("ToLocalized(%q) = %q, want %q", tc.canonical, got, tc.want)
		}
		back, err := TranslateLocalized(got, tc.loc)
		if err != nil {
			t.Fatalf("TranslateLocalized(%q): %v", got, err)
		}
		if back != tc.canonical {
			t.Errorf("localized round trip %q -> %q -> %q", tc.canonical, got, back)
		}
	}
}

func TestUX3AreasUnionReferences(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),  // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),  // A2
		cell.MakeCoord(0, 0, 1): cell.NewNumber(10), // B1
		cell.MakeCoord(0, 1, 1): cell.NewNumber(20), // B2
	}

	wantNum(t, run(t, in, src, "=AREAS(A1:B2)"), 1)
	wantNum(t, run(t, in, src, "=AREAS((A1:A2,B1:B2))"), 2)
	wantNum(t, run(t, in, src, "=AREAS((A1:A2,B1:B2,C1))"), 3)
	wantNum(t, run(t, in, src, "=AREAS((A:A,1:1))"), 2)
	wantNum(t, run(t, in, src, "=SUM((A1:A2,B1:B2))"), 33)
	wantNum(t, run(t, in, src, "=SUM((A1:A2,A1:A2))"), 6)
	if v := run(t, in, src, "=ISREF((A1,B1))"); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("ISREF((A1,B1)) = %+v, want TRUE", v)
	}
	wantErr(t, run(t, in, src, "=AREAS((1,2))"), cell.ErrValue)

	_, err := Parse("=SUM((A1:A2,))", 0)
	var pe *ParseError
	if !errors.As(err, &pe) || !strings.Contains(pe.Message, "missing reference") {
		t.Fatalf("trailing union comma error = %v, want ParseError", err)
	}
}

func TestUX3IndirectWholeReferences(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),  // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),  // A2
		cell.MakeCoord(0, 0, 1): cell.NewNumber(10), // B1
		cell.MakeCoord(0, 4, 0): cell.NewNumber(5),  // A5
	}

	wantNum(t, run(t, in, src, `=SUM(INDIRECT("A:A"))`), 8)
	wantNum(t, run(t, in, src, `=SUM(INDIRECT("1:1"))`), 11)
	wantNum(t, run(t, in, src, `=COLUMNS(INDIRECT("$A:$B"))`), 2)
	wantNum(t, run(t, in, src, `=ROWS(INDIRECT("C1:C1",FALSE))`), float64(cell.MaxRows))
	wantNum(t, run(t, in, src, `=SUM(INDIRECT("R1:R1",FALSE))`), 11)
	wantErr(t, run(t, in, src, `=SUM(INDIRECT("A:1"))`), cell.ErrRef)
}

func TestUX3CellFilename(t *testing.T) {
	in := intern.New()
	src := &metaSource{
		cells:      mapSource{},
		sheetList:  []string{"Sheet1", "Data"},
		sheetCount: 2,
		fileName:   `C:\books\demo.xlsx`,
	}
	at := cell.MakeCoord(1, 0, 0) // sheet Data
	wantString(t, in, runMetaAt(t, in, src, at, `=CELL("filename")`), `C:\books\[demo.xlsx]Data`)

	src.fileName = "/tmp/data/book.xlsx"
	wantString(t, in, runMetaAt(t, in, src, at, `=CELL("filename")`), "/tmp/data/[book.xlsx]Data")

	src.fileName = ""
	wantString(t, in, runMetaAt(t, in, src, at, `=CELL("filename")`), "Data")
}
