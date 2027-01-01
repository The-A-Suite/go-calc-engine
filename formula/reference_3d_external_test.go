package formula

import (
	"errors"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

// spanSheets implements SheetResolver and SheetNameResolver for 3D rewrite
// tests. display maps ids back to their original-case sheet names.
type spanSheets struct {
	ids     map[string]uint16
	display map[uint16]string
}

func newSpanSheets(pairs ...string) spanSheets {
	s := spanSheets{ids: map[string]uint16{}, display: map[uint16]string{}}
	for i := 0; i+1 < len(pairs); i += 2 {
		id := uint16(i / 2)
		s.ids[strings.ToLower(pairs[i])] = id
		s.display[id] = pairs[i+1]
	}
	return s
}

func (s spanSheets) SheetID(name string) (uint16, bool) {
	id, ok := s.ids[strings.ToLower(name)]
	return id, ok
}

func (s spanSheets) SheetName(id uint16) string {
	return s.display[id]
}

type spanSource struct {
	vals  mapSource
	names map[string]uint16
	rev   map[uint16]string
}

func newSpanSource(names ...string) spanSource {
	s := spanSource{vals: mapSource{}, names: map[string]uint16{}, rev: map[uint16]string{}}
	for i, n := range names {
		s.names[strings.ToLower(n)] = uint16(i)
		s.rev[uint16(i)] = n
	}
	return s
}

func (s spanSource) CellAt(c cell.Coord) cell.CellValue { return s.vals.CellAt(c) }

func (s spanSource) SheetID(name string) (uint16, bool) {
	id, ok := s.names[strings.ToLower(name)]
	return id, ok
}

func (s spanSource) SheetName(id uint16) string {
	if n, ok := s.rev[id]; ok {
		return n
	}
	return ""
}

func runSheets(t *testing.T, in *intern.Interner, src CellSource, sheets SheetResolver, f string) cell.CellValue {
	t.Helper()
	n, err := ParseWithSheets(f, 0, sheets)
	if err != nil {
		t.Fatalf("ParseWithSheets(%q): %v", f, err)
	}
	p, err := Compile(n)
	if err != nil {
		t.Fatalf("Compile(%q): %v", f, err)
	}
	vm := NewVM(in, src)
	vm.SetCurrentCell(cell.MakeCoord(0, 0, 0))
	v, err := vm.Run(p)
	if err != nil {
		t.Fatalf("Run(%q): %v", f, err)
	}
	cell.AssertValid(v)
	return v
}

func TestThreeDReferenceEvaluation(t *testing.T) {
	in := intern.New()
	src := newSpanSource("Jan", "Feb", "Mar")
	// A1 on Jan/Feb/Mar = 1,2,3; A2 = 10,20,30; B1 = 100,200,300.
	for sheet := 0; sheet < 3; sheet++ {
		base := float64(sheet + 1)
		src.vals[cell.MakeCoord(uint16(sheet), 0, 0)] = cell.NewNumber(base)
		src.vals[cell.MakeCoord(uint16(sheet), 1, 0)] = cell.NewNumber(base * 10)
		src.vals[cell.MakeCoord(uint16(sheet), 0, 1)] = cell.NewNumber(base * 100)
	}

	wantNum(t, runSheets(t, in, src, src, "=SUM(Jan:Mar!A1)"), 6)
	wantNum(t, runSheets(t, in, src, src, "=SUM(Jan:Mar!A1:A2)"), 66)
	wantNum(t, runSheets(t, in, src, src, "=AVERAGE(Jan:Mar!A1:A2)"), 11)
	wantNum(t, runSheets(t, in, src, src, "=COUNT(Jan:Mar!A1:A2)"), 6)
	wantNum(t, runSheets(t, in, src, src, "=MAX(Jan:Mar!A1:A2)"), 30)
	wantNum(t, runSheets(t, in, src, src, "=MIN(Jan:Mar!A1:B1)"), 1)
	wantNum(t, runSheets(t, in, src, src, "=SUM(Jan:Mar!A:A)"), 66)
	wantNum(t, runSheets(t, in, src, src, "=SUM(Jan:Mar!1:1)"), 6+600)
	wantNum(t, runSheets(t, in, src, src, "=SUM(Jan:Mar!A1:B1)"), 6+600)
	wantNum(t, runSheets(t, in, src, src, "=SUM('Jan:Mar'!A1)"), 6)
	wantNum(t, runSheets(t, in, src, src, "=SUM('Jan':'Mar'!A1)"), 6)
	wantNum(t, runSheets(t, in, src, src, "=SUM(Mar:Jan!A1)"), 6)
	wantNum(t, runSheets(t, in, src, src, "=SUM(Jan:Mar!A1)+1"), 7)
	wantNum(t, runSheets(t, in, src, src, `=COUNTIF(Jan:Mar!A1:A2,">5")`), 3)
	wantNum(t, runSheets(t, in, src, src, "=SUBTOTAL(9,Jan:Mar!A1:A2)"), 66)
	wantNum(t, runSheets(t, in, src, src, "=AREAS(Jan:Mar!A1)"), 1)

	// A bare 3D reference outside a reference-taking function is #VALUE!.
	wantErr(t, runSheets(t, in, src, src, "=Jan:Mar!A1"), cell.ErrValue)
	wantErr(t, runSheets(t, in, src, src, "=@Jan:Mar!A1"), cell.ErrValue)
	wantErr(t, runSheets(t, in, src, src, "=SINGLE(Jan:Mar!A1)"), cell.ErrValue)

	// Errors propagate from any sheet in the span.
	src.vals[cell.MakeCoord(2, 0, 0)] = cell.NewError(cell.ErrDiv0)
	wantErr(t, runSheets(t, in, src, src, "=SUM(Jan:Mar!A1)"), cell.ErrDiv0)

	// Quoted sheet names (with spaces) resolve as spans too.
	spaced := newSpanSource("Sheet 1", "Sheet 2")
	spaced.vals[cell.MakeCoord(0, 0, 0)] = cell.NewNumber(4)
	spaced.vals[cell.MakeCoord(1, 0, 0)] = cell.NewNumber(5)
	wantNum(t, runSheets(t, in, spaced, spaced, "=SUM('Sheet 1:Sheet 2'!A1)"), 9)
	wantNum(t, runSheets(t, in, spaced, spaced, "=SUM('Sheet 1':'Sheet 2'!A1)"), 9)

	if _, err := ParseWithSheets("=SUM(Jan:Missing!A1)", 0, src); err == nil {
		t.Fatal("expected unknown sheet error")
	}
	if _, err := Parse("=SUM(Jan:Mar!A1)", 0); err == nil {
		t.Fatal("expected error for 3D span without a sheet table")
	}
}

func runSheetsRaw(t *testing.T, in *intern.Interner, src CellSource, sheets SheetResolver, f string) (*VM, Value) {
	t.Helper()
	n, err := ParseWithSheets(f, 0, sheets)
	if err != nil {
		t.Fatalf("ParseWithSheets(%q): %v", f, err)
	}
	p, err := Compile(n)
	if err != nil {
		t.Fatalf("Compile(%q): %v", f, err)
	}
	vm := NewVM(in, src)
	vm.SetCurrentCell(cell.MakeCoord(0, 0, 0))
	v, err := vm.RunRaw(p)
	if err != nil {
		t.Fatalf("RunRaw(%q): %v", f, err)
	}
	return vm, v
}

func TestThreeDStackingAndLiftedContexts(t *testing.T) {
	in := intern.New()
	src := newSpanSource("Jan", "Feb", "Mar")
	for sheet := 0; sheet < 3; sheet++ {
		base := float64(sheet + 1)
		src.vals[cell.MakeCoord(uint16(sheet), 0, 0)] = cell.NewNumber(base)
		src.vals[cell.MakeCoord(uint16(sheet), 1, 0)] = cell.NewNumber(base * 10)
	}

	// VSTACK stacks each sheet's rows vertically; HSTACK places sheets side by side.
	vm, v := runSheetsRaw(t, in, src, src, "=VSTACK(Jan:Mar!A1:A2)")
	if v.Ref != nil || v.Val.Type != cell.TypeArray {
		t.Fatalf("VSTACK did not produce an array: %+v", v)
	}
	wantArrayNums(t, vm.ArrayMatrixOf(v.Val), 6, 1, []float64{1, 10, 2, 20, 3, 30})
	vm, v = runSheetsRaw(t, in, src, src, "=HSTACK(Jan:Mar!A1:A2)")
	if v.Ref != nil || v.Val.Type != cell.TypeArray {
		t.Fatalf("HSTACK did not produce an array: %+v", v)
	}
	wantArrayNums(t, vm.ArrayMatrixOf(v.Val), 2, 3, []float64{1, 2, 3, 10, 20, 30})
	vm, v = runSheetsRaw(t, in, src, src, "=HSTACK(Jan:Mar!A1,{99})")
	if v.Ref != nil || v.Val.Type != cell.TypeArray {
		t.Fatalf("mixed HSTACK did not produce an array: %+v", v)
	}
	wantArrayNums(t, vm.ArrayMatrixOf(v.Val), 1, 4, []float64{1, 2, 3, 99})

	// TEXTJOIN iterates every sheet in the span.
	wantString(t, in, runSheets(t, in, src, src, `=TEXTJOIN(",",TRUE,Jan:Mar!A1)`), "1,2,3")

	// Direct arithmetic, comparison, string, and lifted scalar calls on a 3D span
	// fail consistently with #VALUE! instead of using the first sheet.
	for _, f := range []string{
		"=Jan:Mar!A1+1",
		"=SUM(Jan:Mar!A1:A2*2)",
		"=ABS(Jan:Mar!A1)",
		`=Jan:Mar!A1&"x"`,
		"=Jan:Mar!A1=1",
	} {
		wantErr(t, runSheets(t, in, src, src, f), cell.ErrValue)
	}
}

type extRefStub struct {
	book, sheet    string
	r1, c1, r2, c2 uint32
	calls          int
	result         ExternalResult
	err            error
	externalResult ExternalResult
}

func (e *extRefStub) ResolveExternalRef(book, sheet string, r1, c1, r2, c2 uint32) (ExternalResult, error) {
	e.calls++
	e.book, e.sheet, e.r1, e.c1, e.r2, e.c2 = book, sheet, r1, c1, r2, c2
	return e.result, e.err
}

func (e *extRefStub) ResolveExternal(function string, args []string) (ExternalResult, error) {
	return e.externalResult, nil
}

func runExternal(t *testing.T, in *intern.Interner, resolver ExternalRefResolver, f string) cell.CellValue {
	t.Helper()
	n, err := ParseWithSheets(f, 0, nil)
	if err != nil {
		t.Fatalf("ParseWithSheets(%q): %v", f, err)
	}
	p, err := Compile(n)
	if err != nil {
		t.Fatalf("Compile(%q): %v", f, err)
	}
	vm := NewVM(in, mapSource{})
	if resolver != nil {
		vm.SetExternalRefResolver(resolver)
	}
	v, err := vm.Run(p)
	if err != nil {
		t.Fatalf("Run(%q): %v", f, err)
	}
	cell.AssertValid(v)
	return v
}

func TestExternalWorkbookReferenceEvaluation(t *testing.T) {
	in := intern.New()
	scalar := &extRefStub{result: ExternalResult{Value: SpecNumber(41)}}
	wantNum(t, runExternal(t, in, scalar, "=[Book1.xlsx]Sheet1!A1+1"), 42)
	if scalar.book != "Book1.xlsx" || scalar.sheet != "Sheet1" ||
		scalar.r1 != 0 || scalar.c1 != 0 || scalar.r2 != 0 || scalar.c2 != 0 || scalar.calls != 1 {
		t.Fatalf("unexpected resolver call: %+v", scalar)
	}

	rows := &extRefStub{result: ExternalResult{Rows: [][]ValueSpec{
		{SpecNumber(1), SpecNumber(2)},
		{SpecNumber(3), SpecNumber(4)},
	}}}
	wantNum(t, runExternal(t, in, rows, "=SUM([Book1.xlsx]Sheet1!A1:B2)"), 10)
	if rows.r1 != 0 || rows.c1 != 0 || rows.r2 != 1 || rows.c2 != 1 {
		t.Fatalf("range resolver call = %+v", rows)
	}

	quoted := &extRefStub{result: ExternalResult{Value: SpecNumber(5)}}
	wantNum(t, runExternal(t, in, quoted, "='[Book1.xlsx]My Sheet'!B2*2"), 10)
	if quoted.book != "Book1.xlsx" || quoted.sheet != "My Sheet" || quoted.r1 != 1 || quoted.c1 != 1 {
		t.Fatalf("quoted resolver call = %+v", quoted)
	}

	path := &extRefStub{result: ExternalResult{Value: SpecNumber(7)}}
	wantNum(t, runExternal(t, in, path, `='C:\dir\[Book1.xlsx]Data'!A1`), 7)
	if path.book != "Book1.xlsx" || path.sheet != "Data" {
		t.Fatalf("path resolver call = %+v", path)
	}

	whole := &extRefStub{result: ExternalResult{Rows: [][]ValueSpec{{SpecNumber(3)}}}}
	wantNum(t, runExternal(t, in, whole, "=SUM([Book1.xlsx]Sheet1!A:A)"), 3)
	if whole.r1 != 0 || whole.r2 != cell.MaxRows-1 {
		t.Fatalf("whole-column resolver call = %+v", whole)
	}

	// No resolver and resolver failures surface as #REF!.
	wantErr(t, runExternal(t, in, nil, "=[Book1.xlsx]Sheet1!A1"), cell.ErrRef)
	bad := &extRefStub{err: errors.New("missing")}
	wantErr(t, runExternal(t, in, bad, "=[Book1.xlsx]Sheet1!A1"), cell.ErrRef)

	// Excel's criteria functions cannot use a range from a closed workbook:
	// results served from the external-link cache (FromCache) make SUMIF and
	// friends return #VALUE!, while live resolver results and plain
	// references keep working.
	live := &extRefStub{result: ExternalResult{Rows: [][]ValueSpec{
		{SpecNumber(1)}, {SpecNumber(3)},
	}}}
	wantNum(t, runExternal(t, in, live, `=SUMIF([Book1.xlsx]Sheet1!A1:A2,">1")`), 3)
	cached := &extRefStub{result: ExternalResult{Rows: [][]ValueSpec{
		{SpecNumber(1)}, {SpecNumber(3)},
	}, FromCache: true}}
	wantErr(t, runExternal(t, in, cached, `=SUMIF([Book1.xlsx]Sheet1!A1:A2,">1")`), cell.ErrValue)
	wantErr(t, runExternal(t, in, cached, `=COUNTIF([Book1.xlsx]Sheet1!A1:A2,">1")`), cell.ErrValue)
	wantNum(t, runExternal(t, in, cached, `=SUM([Book1.xlsx]Sheet1!A1:A2)`), 4)

	// ROW/COLUMN over a closed-workbook range report the reference's own
	// geometry even though the values come from the cached array.
	geomRows := &extRefStub{result: ExternalResult{Rows: [][]ValueSpec{
		{SpecNumber(1)}, {SpecNumber(2)}, {SpecNumber(3)},
	}, FromCache: true}}
	wantNum(t, runExternal(t, in, geomRows, `=SUM(ROW([Book1.xlsx]Sheet1!D5:D7))`), 18)
	geomCols := &extRefStub{result: ExternalResult{Rows: [][]ValueSpec{
		{SpecNumber(1), SpecNumber(2), SpecNumber(3)},
	}, FromCache: true}}
	wantNum(t, runExternal(t, in, geomCols, `=SUM(COLUMN([Book1.xlsx]Sheet1!B5:D5))`), 9)

	// A resolver installed through SetExternalResolver is used when it also
	// implements ExternalRefResolver.
	n, err := Parse("=[Book1.xlsx]Sheet1!A1", 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Compile(n)
	if err != nil {
		t.Fatal(err)
	}
	vm := NewVM(in, mapSource{})
	combined := &extRefStub{result: ExternalResult{Value: SpecNumber(9)}}
	vm.SetExternalResolver(combined)
	v, err := vm.Run(p)
	if err != nil {
		t.Fatal(err)
	}
	wantNum(t, v, 9)
	if combined.calls != 1 {
		t.Fatalf("combined resolver calls = %d", combined.calls)
	}

	// Mixed external/local ranges and malformed qualifiers are rejected.
	for _, f := range []string{
		"=[Book1.xlsx]Sheet1!A1:Sheet1!B2",
		"=SUM([Book1.xlsx]Sheet1!A1:[Other.xlsx]Sheet1!B2)",
	} {
		if _, err := Parse(f, 0); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", f)
		}
	}
}

func TestThreeDAndExternalRewrite(t *testing.T) {
	sheets := newSpanSheets(
		"S1", "S1", "S2", "S2", "S3", "S3", "S4", "S4",
		"My Sheet", "My Sheet", "Other", "Other",
	)

	shiftCases := []struct {
		src        string
		dRow, dCol int
		want       string
	}{
		{"=SUM(S1:S4!A1:B2)", 1, 1, "=SUM(S1:S4!B2:C3)"},
		{"=SUM(S1:S4!A:C)", 0, 1, "=SUM(S1:S4!B:D)"},
		{"=[Book.xlsx]Sheet1!A1+1", 2, 2, "=[Book.xlsx]Sheet1!A1+1"},
		{"=SUM([Book.xlsx]Sheet1!A1:B2)+A1", 1, 1, "=SUM([Book.xlsx]Sheet1!A1:B2)+B2"},
	}
	for _, tc := range shiftCases {
		got, err := ShiftFormula(tc.src, 0, sheets, tc.dRow, tc.dCol)
		if err != nil {
			t.Fatalf("ShiftFormula(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("ShiftFormula(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}

	// Inserts inside the span update coordinates; external refs stay verbatim.
	got, err := RewriteInsert("=SUM(S1:S4!A1:A3)", 0, 2, sheets, AxisRow, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got != "=SUM(S1:S4!A1:A4)" {
		t.Errorf("RewriteInsert 3D = %q", got)
	}
	got, err = RewriteInsert("=[Book.xlsx]Sheet1!A1+B1", 0, 0, sheets, AxisRow, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got != "=[Book.xlsx]Sheet1!A1+B2" {
		t.Errorf("RewriteInsert external = %q", got)
	}
	got, err = RewriteDelete("=[Book.xlsx]Sheet1!A1+SUM([Book.xlsx]Sheet1!A1:A2)", 0, 0, sheets, AxisRow, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got != "=[Book.xlsx]Sheet1!A1+SUM([Book.xlsx]Sheet1!A1:A2)" {
		t.Errorf("RewriteDelete external = %q", got)
	}

	deleteCases := []struct {
		src     string
		deleted uint16
		want    string
	}{
		{"=SUM(S1:S4!A1)", 1, "=SUM(S1:S4!A1)"}, // interior deletion keeps names
		{"=SUM(S1:S4!A1)", 0, "=SUM(S2:S4!A1)"},
		{"=SUM(S1:S4!A1)", 3, "=SUM(S1:S3!A1)"},
		{"=SUM(S1:S2!A1)", 0, "=SUM(S2!A1)"},
		{"=SUM(S1:S4!A:A)", 0, "=SUM(S2:S4!A:A)"},
		{"=SUM('My Sheet:Other'!A1)", 4, "=SUM(Other!A1)"},
		{"=SUM(S2:S4!A1)+S2!B1", 1, "=SUM(S3:S4!A1)+#REF!"},
		{"=SUM(S1:S2!A1)", 2, "=SUM(S1:S2!A1)"},
		{"=[Book.xlsx]Sheet1!A1+S2!A1", 1, "=[Book.xlsx]Sheet1!A1+#REF!"},
		{"=SUM([Book.xlsx]Sheet1!A1:A2)", 1, "=SUM([Book.xlsx]Sheet1!A1:A2)"},
	}
	for _, tc := range deleteCases {
		got, err := RewriteDeleteSheet(tc.src, 0, tc.deleted, sheets)
		if err != nil {
			t.Fatalf("RewriteDeleteSheet(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RewriteDeleteSheet(%q, del=%d) = %q, want %q", tc.src, tc.deleted, got, tc.want)
		}
	}
	if got, err := RewriteMove("=SUM(S1:S2!A1:B2)", 0, 0, sheets, 0, 0, 0, 0, 1, 1); err != nil || got != "=SUM(S1:S2!A1:B2)" {
		t.Errorf("RewriteMove 3D = %q, %v", got, err)
	}
}

func TestExternalTableAndBrokenSheetRefs(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	// A closed workbook's table definitions are not part of the link cache,
	// so [Book]!Table[...] evaluates to #REF! inside the expression, which
	// IFERROR can catch (Excel: IFERROR(VLOOKUP(...),[1]!T[#Data],...),"") is "").
	wantErr(t, run(t, in, src, "=[1]!BinLookup[#Data]"), cell.ErrRef)
	wantString(t, in, run(t, in, src, `=IFERROR([1]!BinLookup[#Data],"")`), "")
	wantString(t, in, run(t, in, src, `=IFERROR(VLOOKUP("x",[1]!BinLookup[#Data],3,FALSE),"")`), "")
	wantErr(t, run(t, in, src, "=[1]!Table1[[#This Row],[Col]]"), cell.ErrRef)
	// A broken external sheet reference ('[1]Book'!#REF!) is an error value;
	// COUNTA counts error values as one non-empty cell.
	wantNum(t, run(t, in, src, "=COUNTA('[1]MSI-Charleston CMM Porgram Find'!#REF!)"), 1)
}
