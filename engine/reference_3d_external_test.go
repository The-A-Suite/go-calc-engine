package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

func TestEngineThreeDReferences(t *testing.T) {
	wb := New()
	jan, err := wb.AddSheet("Jan")
	if err != nil {
		t.Fatal(err)
	}
	feb, err := wb.AddSheet("Feb")
	if err != nil {
		t.Fatal(err)
	}
	mar, err := wb.AddSheet("Mar")
	if err != nil {
		t.Fatal(err)
	}
	for i, sheet := range []uint16{jan, feb, mar} {
		mustSetValue(t, wb, sheetCoord(sheet, 0, 0), cell.NewNumber(float64(i+1)))
		mustSetValue(t, wb, sheetCoord(sheet, 0, 1), cell.NewNumber(float64((i+1)*10)))
	}
	mustSetFormula(t, wb, at(0, 0), "=SUM(Jan:Mar!A1)")
	mustSetFormula(t, wb, at(0, 1), "=SUM(Jan:Mar!A1:B1)")
	mustSetFormula(t, wb, at(0, 2), "=AVERAGE(Jan:Mar!A1:A1)")
	mustSetFormula(t, wb, at(0, 3), "=SUM(Jan:Mar!A:A)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 6)
	wantNumber(t, wb, at(0, 1), 66)
	wantNumber(t, wb, at(0, 2), 2)
	wantNumber(t, wb, at(0, 3), 6)

	// Static and incrementally dirty precedents cover every sheet in the span.
	precs := wb.Precedents(at(0, 0))
	if len(precs) != 3 {
		t.Fatalf("Precedents = %v, want cells on Jan/Feb/Mar", precs)
	}

	// Incremental recalculation after editing a sheet inside the span.
	mustSetValue(t, wb, sheetCoord(feb, 0, 0), cell.NewNumber(20))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 24)
	wantNumber(t, wb, at(0, 1), 84) // A1 sum 24 + B1 sum 60

	// Deleting an interior sheet keeps the span name text valid and shrinks
	// the evaluated set.
	if err := wb.DeleteSheet(feb); err != nil {
		t.Fatalf("DeleteSheet(Feb): %v", err)
	}
	if txt, ok := wb.FormulaText(at(0, 0)); !ok || txt != "=SUM(Jan:Mar!A1)" {
		t.Fatalf("formula after interior delete = %q (%v)", txt, ok)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 4) // Jan=1, Mar=3

	// Deleting the span's start sheet retargets the qualifier to the next sheet.
	if err := wb.DeleteSheet(jan); err != nil {
		t.Fatalf("DeleteSheet(Jan): %v", err)
	}
	if txt, ok := wb.FormulaText(at(0, 0)); !ok || txt != "=SUM(Mar!A1)" {
		t.Fatalf("formula after endpoint delete = %q (%v)", txt, ok)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 3)

	// Inserting rows in a sheet inside the span shifts the 3D coordinates.
	wb2 := New()
	s1, _ := wb2.AddSheet("S1")
	s2, _ := wb2.AddSheet("S2")
	s3, _ := wb2.AddSheet("S3")
	for _, s := range []uint16{s1, s2, s3} {
		mustSetValue(t, wb2, sheetCoord(s, 0, 0), cell.NewNumber(1))
		mustSetValue(t, wb2, sheetCoord(s, 1, 0), cell.NewNumber(2))
	}
	mustSetFormula(t, wb2, at(0, 0), "=SUM(S1:S3!A1:A2)")
	if _, err := wb2.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb2, at(0, 0), 9)
	if err := wb2.InsertRows(s2, 1, 1); err != nil {
		t.Fatalf("InsertRows: %v", err)
	}
	if txt, _ := wb2.FormulaText(at(0, 0)); txt != "=SUM(S1:S3!A1:A3)" {
		t.Fatalf("formula after insert = %q", txt)
	}
}

func TestEngineThreeDNameAndStacking(t *testing.T) {
	wb := New()
	jan, err := wb.AddSheet("Jan")
	if err != nil {
		t.Fatal(err)
	}
	feb, err := wb.AddSheet("Feb")
	if err != nil {
		t.Fatal(err)
	}
	mar, err := wb.AddSheet("Mar")
	if err != nil {
		t.Fatal(err)
	}
	for i, sheet := range []uint16{jan, feb, mar} {
		mustSetValue(t, wb, sheetCoord(sheet, 0, 0), cell.NewNumber(float64(i+1)))
		mustSetValue(t, wb, sheetCoord(sheet, 1, 0), cell.NewNumber(float64((i+1)*10)))
	}
	if err := wb.SetName(DefinedName{Name: "SpanCol", Sheet: -1, Formula: "Jan:Mar!A1:A2"}); err != nil {
		t.Fatalf("SetName 3D span: %v", err)
	}
	mustSetFormula(t, wb, at(0, 0), "=SUM(SpanCol)")
	mustSetFormula(t, wb, at(2, 0), "=HSTACK(Jan:Mar!A1:A2)")
	mustSetFormula(t, wb, at(5, 0), "=VSTACK(Jan:Mar!A1:A2)")
	mustSetFormula(t, wb, at(12, 0), "=Jan:Mar!A1+1")
	mustSetFormula(t, wb, at(13, 0), "=Jan:Mar!A1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 66)
	for r := uint32(0); r < 2; r++ {
		for c := uint32(0); c < 3; c++ {
			wantNumber(t, wb, at(2+r, c), float64((c+1)*(1+r*9)))
		}
	}
	for i, want := range []float64{1, 10, 2, 20, 3, 30} {
		wantNumber(t, wb, at(5+uint32(i), 0), want)
	}
	for _, c := range []cell.Coord{at(12, 0), at(13, 0)} {
		if v := wb.Get(c); v.Type != cell.TypeError || v.Err != cell.ErrValue {
			t.Fatalf("scalar 3D context %v = %+v, want #VALUE!", c, v)
		}
	}
}

type engineExtResolver struct {
	book, sheet    string
	r1, c1, r2, c2 uint32
	calls          int
	value          formula.ValueSpec
	rows           [][]formula.ValueSpec
	err            error
	extValue       formula.ValueSpec
}

func (r *engineExtResolver) ResolveExternalRef(book, sheet string, r1, c1, r2, c2 uint32) (formula.ExternalResult, error) {
	r.calls++
	r.book, r.sheet, r.r1, r.c1, r.r2, r.c2 = book, sheet, r1, c1, r2, c2
	if r.err != nil {
		return formula.ExternalResult{}, r.err
	}
	if r.rows != nil {
		return formula.ExternalResult{Rows: r.rows}, nil
	}
	return formula.ExternalResult{Value: r.value}, nil
}

func (r *engineExtResolver) ResolveExternal(function string, args []string) (formula.ExternalResult, error) {
	return formula.ExternalResult{Value: r.extValue}, nil
}

func TestEngineExternalReferences(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=[Book1.xlsx]Sheet1!A1*2")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("without resolver = %+v, want #REF!", v)
	}

	res := &engineExtResolver{value: formula.SpecNumber(21)}
	wb.SetExternalRefResolver(res)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 42)
	if res.book != "Book1.xlsx" || res.sheet != "Sheet1" || res.r1 != 0 || res.c1 != 0 || res.r2 != 0 || res.c2 != 0 {
		t.Fatalf("resolver call = %+v", res)
	}

	// Updating the resolver and re-installing it dirties external formulas.
	res.value = formula.SpecNumber(5)
	wb.SetExternalRefResolver(res)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 10)

	// External rectangular ranges.
	wbRange := New()
	mustSetFormula(t, wbRange, at(0, 0), "=SUM([Book1.xlsx]Sheet1!A1:B2)")
	rangeRes := &engineExtResolver{rows: [][]formula.ValueSpec{
		{formula.SpecNumber(1), formula.SpecNumber(2)},
		{formula.SpecNumber(3), formula.SpecNumber(4)},
	}}
	wbRange.SetExternalRefResolver(rangeRes)
	if _, err := wbRange.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wbRange, at(0, 0), 10)
	if rangeRes.r1 != 0 || rangeRes.c1 != 0 || rangeRes.r2 != 1 || rangeRes.c2 != 1 {
		t.Fatalf("range resolver call = %+v", rangeRes)
	}

	// A resolver implementing both interfaces can be installed through the
	// external-data setter.
	wb2 := New()
	mustSetFormula(t, wb2, at(0, 0), "=[Book2.xlsx]Data!A1")
	combined := &engineExtResolver{value: formula.SpecNumber(7), extValue: formula.SpecNumber(7)}
	wb2.SetExternalResolver(combined)
	if _, err := wb2.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb2, at(0, 0), 7)
}

func TestEngineExternalBookCacheFallback(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=[Book1.xlsx]Sheet1!A1*2")
	mustSetFormula(t, wb, at(0, 1), "=SUM([Book1.xlsx]Sheet1!A1:B2)")
	mustSetFormula(t, wb, at(0, 2), "=[Book1.xlsx]Sheet1!C3+1")
	mustSetFormula(t, wb, at(0, 3), "=[Book1.xlsx]Missing!A1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []cell.Coord{at(0, 0), at(0, 1), at(0, 2), at(0, 3)} {
		if v := wb.Get(c); v.Type != cell.TypeError || v.Err != cell.ErrRef {
			t.Fatalf("without resolver/cache %v = %+v, want #REF!", c, v)
		}
	}

	cache := ExternalBookCache{
		Book: `C:\tmp\Book1.xlsx`,
		Sheets: []ExternalSheetCache{{
			Name: "Sheet1",
			Cells: []ExternalCell{
				{Row: 0, Col: 0, Value: formula.SpecNumber(21)},
				{Row: 0, Col: 1, Value: formula.SpecNumber(2)},
				{Row: 1, Col: 0, Value: formula.SpecNumber(3)},
				{Row: 1, Col: 1, Value: formula.SpecNumber(4)},
			},
		}},
	}
	if err := wb.SetExternalBookCache(cache); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 42)
	wantNumber(t, wb, at(0, 1), 30)
	wantNumber(t, wb, at(0, 2), 1) // cached missing cell resolves as empty
	if v := wb.Get(at(0, 3)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("uncached sheet = %+v, want #REF!", v)
	}

	// Book lookup ignores path components; returned copies are defensive.
	got, ok := wb.ExternalBookCache("Book1.xlsx")
	if !ok || got.Book != `C:\tmp\Book1.xlsx` || len(got.Sheets) != 1 || len(got.Sheets[0].Cells) != 4 {
		t.Fatalf("ExternalBookCache = %+v ok=%v", got, ok)
	}
	got.Sheets[0].Cells[0].Value = formula.SpecNumber(999)
	if again, _ := wb.ExternalBookCache("Book1.xlsx"); again.Sheets[0].Cells[0].Value.Num != 21 {
		t.Fatalf("cache mutation leaked: %+v", again)
	}
	snap := wb.PublishSnapshot()
	if len(snap.ExternalBookCaches) != 1 || snap.ExternalBookCaches[0].Book != `C:\tmp\Book1.xlsx` {
		t.Fatalf("snapshot caches = %+v", snap.ExternalBookCaches)
	}

	// An installed resolver takes precedence over cached data.
	res := &engineExtResolver{value: formula.SpecNumber(5)}
	wb.SetExternalRefResolver(res)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 10)

	// Cached data persists through .calcbin and resolves without the resolver.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, reloaded, at(0, 0), 42)
	if got, ok := reloaded.ExternalBookCache("Book1.xlsx"); !ok || len(got.Sheets[0].Cells) != 4 {
		t.Fatalf("reloaded cache = %+v ok=%v", got, ok)
	}

	// Cache edits and deletion are undoable and dirty external formulas.
	wb2 := New()
	mustSetFormula(t, wb2, at(0, 0), "=[B.xlsx]S!A1")
	small := ExternalBookCache{Book: "B.xlsx", Sheets: []ExternalSheetCache{{
		Name:  "S",
		Cells: []ExternalCell{{Row: 0, Col: 0, Value: formula.SpecNumber(7)}},
	}}}
	if err := wb2.SetExternalBookCache(small); err != nil {
		t.Fatal(err)
	}
	if _, err := wb2.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb2, at(0, 0), 7)
	small.Sheets[0].Cells[0].Value = formula.SpecNumber(9)
	if err := wb2.SetExternalBookCache(small); err != nil {
		t.Fatal(err)
	}
	if _, err := wb2.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb2, at(0, 0), 9)
	if !wb2.Undo() {
		t.Fatal("Undo SetExternalBookCache failed")
	}
	if _, err := wb2.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb2, at(0, 0), 7)
	if !wb2.DeleteExternalBookCache("B.xlsx") {
		t.Fatal("DeleteExternalBookCache failed")
	}
	if _, err := wb2.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb2.Get(at(0, 0)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("after delete = %+v, want #REF!", v)
	}
	if !wb2.Undo() {
		t.Fatal("Undo DeleteExternalBookCache failed")
	}
	if _, err := wb2.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb2, at(0, 0), 7)

	for _, bad := range []ExternalBookCache{
		{},
		{Book: "B.xlsx", Sheets: []ExternalSheetCache{{Name: "S"}, {Name: "s"}}},
		{Book: "B.xlsx", Sheets: []ExternalSheetCache{{Name: "S", Cells: []ExternalCell{{Row: cell.MaxRows}}}}},
		{Book: "B.xlsx", Sheets: []ExternalSheetCache{{Name: "S", Cells: []ExternalCell{{Value: formula.ValueSpec{Type: cell.TypeArray}}}}}},
	} {
		if err := wb2.SetExternalBookCache(bad); err == nil {
			t.Fatalf("SetExternalBookCache(%+v) succeeded, want error", bad)
		}
	}
}
