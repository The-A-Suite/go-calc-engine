package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestRewriteInsertRows(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "sheet2": 1}
	cases := []struct {
		src  string
		at   uint32
		n    uint32
		want string
	}{
		{"=A1+$B$2", 1, 2, "=A1+$B$4"},
		{"=SUM(A1:A3)", 1, 1, "=SUM(A1:A4)"},
		{"=SUM(A2:A3)", 1, 1, "=SUM(A3:A4)"},
		{"=SUM(A1:A2)", 2, 1, "=SUM(A1:A2)"},
		{"=SUM(Sheet1!A1:A3)", 0, 1, "=SUM(Sheet1!A2:A4)"},
		{"=Sheet2!A1+A1", 0, 2, "=Sheet2!A1+A3"},
		{`={"A1",A2}`, 0, 1, `={"A1",A3}`},
	}
	for _, tc := range cases {
		got, err := RewriteInsert(tc.src, 0, 0, sheets, AxisRow, tc.at, tc.n)
		if err != nil {
			t.Fatalf("RewriteInsert(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RewriteInsert(%q, at=%d n=%d) = %q, want %q", tc.src, tc.at, tc.n, got, tc.want)
		}
	}
}

func TestRewriteDeleteRowsAndCols(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "sheet2": 1}
	rows := []struct {
		src  string
		at   uint32
		n    uint32
		want string
	}{
		{"=A1+A2+A3", 1, 1, "=A1+#REF!+A2"},
		{"=SUM(A1:A5)", 2, 2, "=SUM(A1:A3)"},
		{"=SUM(A2:A5)", 0, 2, "=SUM(A1:A3)"},
		{"=SUM(A1:A2)", 0, 2, "=SUM(#REF!)"},
		{"=SUM(A1:A5)", 3, 2, "=SUM(A1:A3)"},
		{"=Sheet1!A3+Sheet2!A3", 2, 1, "=#REF!+Sheet2!A3"},
		{"=SUM(A1:A5)+B4", 3, 1, "=SUM(A1:A4)+#REF!"},
	}
	for _, tc := range rows {
		got, err := RewriteDelete(tc.src, 0, 0, sheets, AxisRow, tc.at, tc.n)
		if err != nil {
			t.Fatalf("RewriteDelete(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RewriteDelete(%q, at=%d n=%d) = %q, want %q", tc.src, tc.at, tc.n, got, tc.want)
		}
	}
	colCases := []struct {
		src  string
		at   uint32
		n    uint32
		want string
	}{
		{"=B1+D1", 1, 1, "=#REF!+C1"},
		{"=SUM(B1:F1)", 2, 2, "=SUM(B1:D1)"},
		{"=SUM($B$1:$F$1)", 2, 2, "=SUM($B$1:$D$1)"},
	}
	for _, tc := range colCases {
		got, err := RewriteDelete(tc.src, 0, 0, sheets, AxisCol, tc.at, tc.n)
		if err != nil {
			t.Fatalf("RewriteDelete col(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RewriteDelete col(%q, at=%d n=%d) = %q, want %q", tc.src, tc.at, tc.n, got, tc.want)
		}
	}
	got, err := RewriteInsert("=SUM(B1:F1)+$B$1", 0, 0, sheets, AxisCol, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if want := "=SUM(C1:G1)+$C$1"; got != want {
		t.Errorf("RewriteInsert col = %q, want %q", got, want)
	}
}

func TestRewriteDeleteSheet(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "sheet2": 1, "my sheet": 2}
	cases := []struct {
		src     string
		deleted uint16
		want    string
	}{
		{"=Sheet2!A1+5", 1, "=#REF!+5"},
		{"=SUM(Sheet2!A1#)", 1, "=SUM(#REF!)"},
		{"=SUM('my sheet'!A1:B2)", 2, "=SUM(#REF!)"},
		{"=SUM('my sheet'!A1:B2)+Sheet1!A1", 2, "=SUM(#REF!)+Sheet1!A1"},
		{"=Sheet1!A1+Sheet2!B2", 1, "=Sheet1!A1+#REF!"},
		{"=A1+Sheet1!B2", 1, "=A1+Sheet1!B2"},
	}
	for _, tc := range cases {
		got, err := RewriteDeleteSheet(tc.src, 0, tc.deleted, sheets)
		if err != nil {
			t.Fatalf("RewriteDeleteSheet(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RewriteDeleteSheet(%q, del=%d) = %q, want %q", tc.src, tc.deleted, got, tc.want)
		}
	}
}

func TestRewriteRenameSheet(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "sheet2": 1, "my sheet": 2}
	cases := []struct {
		src      string
		renamed  uint16
		newName  string
		want     string
	}{
		{"=Sheet2!A1+5", 1, "Data", "=Data!A1+5"},
		{"=SUM('my sheet'!A1:B2)", 2, "My Data", "=SUM('My Data'!A1:B2)"},
		{"=A1+Sheet1!B2", 0, "Renamed", "=A1+Renamed!B2"},
		{"=SUM(Sheet2!A1:A3)+Sheet2!$C$4", 1, "S 2", "=SUM('S 2'!A1:A3)+'S 2'!$C$4"},
		{"=SUM(Sheet2!A1:B2)", 1, "New", "=SUM(New!A1:B2)"},
		{"=Sheet2!A:B", 1, "New", "=New!A:B"},
		{"=Sheet2!LocalRate+MyName", 1, "Data", "=Data!LocalRate+MyName"},
		{"=SUM(A1:A3)+A1", 0, "Renamed", "=SUM(A1:A3)+A1"},
		{`="Sheet2!A1"`, 1, "Data", `="Sheet2!A1"`},
		{"=[Book.xlsx]Sheet2!A1", 1, "Data", "=[Book.xlsx]Sheet2!A1"},
	}
	for _, tc := range cases {
		got, err := RewriteRenameSheet(tc.src, 0, tc.renamed, tc.newName, sheets)
		if err != nil {
			t.Fatalf("RewriteRenameSheet(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RewriteRenameSheet(%q, id=%d -> %q) = %q, want %q", tc.src, tc.renamed, tc.newName, got, tc.want)
		}
	}

	spans := newSpanSheets("Sheet1", "Sheet1", "Sheet2", "Sheet2", "Sheet3", "Sheet3")
	spanCases := []struct {
		src     string
		renamed uint16
		newName string
		want    string
	}{
		{"=SUM(Sheet1:Sheet3!A1)", 0, "First", "=SUM(First:Sheet3!A1)"},
		{"=SUM(Sheet1:Sheet3!A1)", 1, "Middle", "=SUM(Sheet1:Sheet3!A1)"},
		{"=SUM(Sheet1:Sheet3!A1)", 2, "Last", "=SUM(Sheet1:Last!A1)"},
		{"=SUM('Sheet1:Sheet3'!A1)", 2, "Last Sheet", "=SUM('Sheet1:Last Sheet'!A1)"},
	}
	for _, tc := range spanCases {
		got, err := RewriteRenameSheet(tc.src, 0, tc.renamed, tc.newName, spans)
		if err != nil {
			t.Fatalf("RewriteRenameSheet span(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RewriteRenameSheet span(%q, id=%d -> %q) = %q, want %q", tc.src, tc.renamed, tc.newName, got, tc.want)
		}
	}
}

func TestRewriteStructuredAndQualifiedNames(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "sheet2": 1, "my sheet": 2}
	ctx := RewriteContext{
		RemovedColumns: map[string]map[string]bool{"sales": {"qty": true}},
		ActiveTable:    "Sales",
	}
	got, err := RewriteDelete("=SUM(Sales[Qty])+Sales[[#Data],[Qty]:[Price]]+[@Qty]+SUM(Sales[Price])+SUM(Sales)",
		0, 0, sheets, AxisCol, 1, 1, WithStructContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	want := "=SUM(#REF!)+#REF!+#REF!+SUM(Sales[Price])+SUM(Sales)"
	if got != want {
		t.Errorf("structured delete = %q, want %q", got, want)
	}
	removedCtx := RewriteContext{RemovedTables: map[string]bool{"ledger": true}}
	got, err = RewriteDeleteSheet("=Sheet2!LocalRate+SUM(Sheet2!A1)+Ledger[Amount]+SUM(Ledger)+A1", 0, 1, sheets, WithStructContext(removedCtx))
	if err != nil {
		t.Fatal(err)
	}
	want = "=#REF!+SUM(#REF!)+#REF!+SUM(#REF!)+A1"
	if got != want {
		t.Errorf("structured delete sheet = %q, want %q", got, want)
	}
	got, err = RewriteDeleteSheetKeepRelative("=Sheet2!LocalRate+A1", 1, sheets, WithStructContext(removedCtx))
	if err != nil {
		t.Fatal(err)
	}
	if want := "=#REF!+A1"; got != want {
		t.Errorf("keep relative delete sheet = %q, want %q", got, want)
	}
}

func TestRewriteMovedFormulaContext(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "sheet2": 1}
	ctx := RewriteContext{
		QualifyTable:    "Sales",
		LocalNames:      map[string]bool{"rate": true},
		SourceSheetName: "Sheet1",
	}
	got, err := RewriteMovedFormula("=[@Qty]*Rate+Other", 0, 1, "Sheet1", "Sheet2", sheets, 0, 0, 1, 1, 0, 0, WithStructContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	if want := "=Sales[@Qty]*Sheet1!Rate+Other"; got != want {
		t.Errorf("moved formula context = %q, want %q", got, want)
	}
}

func TestRewriteTolerantOpaque(t *testing.T) {
	sheets := testSheets{"sheet1": 0}
	src := "=A1~B1+FOO(C1)"
	if _, err := RewriteInsert(src, 0, 0, sheets, AxisRow, 0, 1); err == nil {
		t.Fatal("strict rewrite accepted unsupported syntax")
	}
	got, err := RewriteInsert(src, 0, 0, sheets, AxisRow, 0, 1, WithTolerant())
	if err != nil {
		t.Fatal(err)
	}
	if want := "=A2~B2+FOO(C2)"; got != want {
		t.Errorf("tolerant rewrite = %q, want %q", got, want)
	}
	ctx := RewriteContext{RemovedColumns: map[string]map[string]bool{"sales": {"qty": true}}}
	got, err = RewriteDelete("=FOO(~)+SUM(Sales[Qty])", 0, 0, sheets, AxisCol, 2, 1, WithStructContext(ctx), WithTolerant())
	if err != nil {
		t.Fatal(err)
	}
	if want := "=FOO(~)+SUM(#REF!)"; got != want {
		t.Errorf("tolerant structured rewrite = %q, want %q", got, want)
	}
}

func TestRewriteMove(t *testing.T) {
	sheets := testSheets{"sheet1": 0}
	cases := []struct {
		src            string
		r1, c1, r2, c2 uint32
		dr, dc         int
		want           string
	}{
		{"=A1+B2", 0, 0, 1, 1, 2, 0, "=A3+B4"},
		{"=SUM(A1:A2)+C1", 0, 0, 1, 0, 0, 2, "=SUM(C1:C2)+C1"},
		{"=SUM(A1:A3)", 0, 0, 1, 0, 0, 1, "=SUM(A1:B3)"},
		{"=Z99+$A$1", 0, 0, 0, 0, 1, 1, "=Z99+$B$2"},
	}
	for _, tc := range cases {
		got, err := RewriteMove(tc.src, 0, 0, sheets, tc.r1, tc.c1, tc.r2, tc.c2, tc.dr, tc.dc)
		if err != nil {
			t.Fatalf("RewriteMove(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RewriteMove(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}
}

func TestRewriteMovePartialOverlap(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "sheet2": 1}
	cases := []struct {
		name           string
		src            string
		formulaSheet   uint16
		r1, c1, r2, c2 uint32
		dr, dc         int
		want           string
	}{
		{"expand right", "=SUM(A1:A3)", 0, 0, 0, 1, 0, 0, 2, "=SUM(A1:C3)"},
		{"bottom-right endpoint abs", "=SUM(A1:$A$2)", 0, 1, 0, 1, 0, 1, 0, "=SUM(A1:$A$3)"},
		{"swapped endpoints normalized", "=SUM(A3:A1)", 0, 0, 0, 0, 0, 0, 1, "=SUM(A1:B3)"},
		{"interior move unchanged", "=SUM(A1:C3)", 0, 1, 1, 1, 1, 3, 0, "=SUM(A1:C3)"},
		{"endpoint out of bounds", "=SUM(A1:A3)", 0, 0, 0, 0, 0, -1, 0, "=SUM(#REF!)"},
		{"qualified source sheet", "=SUM(Sheet1!A1:A3)", 1, 0, 0, 1, 0, 0, 1, "=SUM(Sheet1!A1:B3)"},
		{"whole column partial", "=SUM(A:C)", 0, 0, 0, cell.MaxRows - 1, 1, 0, 1, "=SUM(B:C)"},
		{"whole column reversed abs", "=SUM(C:$A)", 0, 0, 0, cell.MaxRows - 1, 1, 0, 1, "=SUM($B:C)"},
		{"whole row partial", "=SUM(1:3)", 0, 0, 0, 1, cell.MaxCols - 1, 1, 0, "=SUM(2:3)"},
		{"whole row move not full width", "=SUM(1:3)", 0, 0, 0, 1, 2, 1, 0, "=SUM(1:3)"},
	}
	for _, tc := range cases {
		got, err := RewriteMove(tc.src, tc.formulaSheet, 0, sheets, tc.r1, tc.c1, tc.r2, tc.c2, tc.dr, tc.dc)
		if err != nil {
			t.Fatalf("%s: RewriteMove(%q): %v", tc.name, tc.src, err)
		}
		if got != tc.want {
			t.Errorf("%s: RewriteMove(%q) = %q, want %q", tc.name, tc.src, got, tc.want)
		}
	}
}

func TestRewriteMoveCrossSheet(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "data set": 1, "my sheet": 0}
	// External formula on Sheet1 referencing moved cells.
	got, err := RewriteMoveTo("=A1+A2+Z1", 0, 0, 1, "Data Set", sheets, 0, 0, 0, 0, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != "='Data Set'!C3+A2+Z1" {
		t.Errorf("RewriteMoveTo external = %q", got)
	}
	// Formula on destination sheet strips the now-redundant qualifier.
	got, err = RewriteMoveTo("=Sheet1!A1", 1, 0, 1, "Data Set", sheets, 0, 0, 0, 0, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != "=C3" {
		t.Errorf("RewriteMoveTo destination = %q", got)
	}
	// Moved formula: inside refs become destination, outside src refs gain a
	// qualifier (quoted when the source name has spaces), other-sheet refs stay.
	got, err = RewriteMovedFormula("=A1+$A$1+Z1+'Data Set'!E1", 0, 1, "My Sheet", "Data Set", sheets, 0, 0, 0, 0, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != "=C3+$C$3+'My Sheet'!Z1+'Data Set'!E1" {
		t.Errorf("RewriteMovedFormula single = %q", got)
	}
	got, err = RewriteMovedFormula("=SUM(A1:B2)+SUM(Z1:Z2)", 0, 1, "My Sheet", "Data Set", sheets, 0, 0, 1, 1, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != "=SUM(C3:D4)+SUM('My Sheet'!Z1:Z2)" {
		t.Errorf("RewriteMovedFormula ranges = %q", got)
	}
	// Cross-sheet rewrites only translate fully contained ranges; partially
	// overlapping ranges stay on the source sheet.
	got, err = RewriteMoveTo("=SUM(Sheet1!A1:A3)+SUM(Sheet1!A1:A2)", 1, 0, 1, "Data Set", sheets, 0, 0, 1, 0, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != "=SUM(Sheet1!A1:A3)+SUM(C3:C4)" {
		t.Errorf("RewriteMoveTo partial range = %q", got)
	}
	got, err = RewriteMoveTo("=SUM(A1:A3)", 0, 0, 1, "Data Set", sheets, 0, 0, 1, 0, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != "=SUM(A1:A3)" {
		t.Errorf("RewriteMoveTo source partial range = %q", got)
	}
}

func TestRestoreFuturePrefixes(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "sheet2": 1}
	cases := []struct {
		src  string
		want string
	}{
		{"=XLOOKUP(1,A1:A2,B1:B2)", "=_xlfn.XLOOKUP(1,A1:A2,B1:B2)"},
		{"=FILTER(A1:B2,C1:C2)", "=_xlfn._xlws.FILTER(A1:B2,C1:C2)"},
		{"=LET(x,1,x+1)", "=_xlfn.LET(x,1,x+1)"},
		{"=SUM(A1:A2)", "=SUM(A1:A2)"},
		{"=_xlfn.XLOOKUP(1,A1:A2,B1:B2)", "=_xlfn.XLOOKUP(1,A1:A2,B1:B2)"},
		{"=Sheet2!A1+IFNA(A1,0)", "=Sheet2!A1+_xlfn.IFNA(A1,0)"},
		{"=NORM.DIST(0,0,1,TRUE)", "=_xlfn.NORM.DIST(0,0,1,TRUE)"},
	}
	for _, tc := range cases {
		got, err := RestoreFuturePrefixes(tc.src, 0, sheets)
		if err != nil {
			t.Fatalf("RestoreFuturePrefixes(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RestoreFuturePrefixes(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}
}

func TestFuncTableMetadata(t *testing.T) {
	if FuncCount() < 200 {
		t.Fatalf("FuncCount() = %d, want >= 200", FuncCount())
	}
	h1 := FuncTableHash()
	h2 := FuncTableHash()
	if h1 == 0 || h1 != h2 {
		t.Fatalf("FuncTableHash unstable: %d %d", h1, h2)
	}
}
