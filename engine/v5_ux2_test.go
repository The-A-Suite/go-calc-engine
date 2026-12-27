package engine

import (
	"errors"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func sheetCoord(sheet uint16, row, col uint32) cell.Coord {
	return cell.MakeCoord(sheet, row, col)
}

func cellText(t *testing.T, wb *Workbook, c cell.Coord) string {
	t.Helper()
	v := wb.Get(c)
	if v.Type != cell.TypeString {
		t.Fatalf("cell %v = %+v, want string", c, v)
	}
	return wb.String(v.Handle)
}

func TestPasteSpecialOptions(t *testing.T) {
	wb := New()
	wb.SetStyles(nil, []string{"General", "0.00", "0.0%"})
	if err := wb.SetSheetMeta(0, SheetMeta{ColWidths: map[uint32]float64{0: 20}}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(at(0, 0), 1); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(at(0, 1), 2); err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2))
	mustSetFormula(t, wb, at(1, 0), "=A1*3")
	mustSetValue(t, wb, at(0, 1), cell.NewString(wb.Intern("hi")))
	if err := wb.SetCellStyle(at(0, 2), 1); err != nil { // C1 keeps style under paste values
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(1, 0), 6)

	// Values only: formulas become cached constants; destination styles are
	// preserved when Formats is not selected.
	if err := wb.PasteSpecial(0, 0, 0, 1, 0, at(0, 2), PasteValues); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 2), 2)
	wantNumber(t, wb, at(1, 2), 6)
	if _, ok := wb.FormulaText(at(1, 2)); ok {
		t.Fatal("values paste left a formula in C2")
	}
	if wb.CellStyle(at(0, 2)) != 1 {
		t.Fatalf("C1 style = %d, want preserved 1", wb.CellStyle(at(0, 2)))
	}

	// Formulas only: formula cells translate; constants are skipped.
	if err := wb.PasteSpecial(0, 0, 0, 1, 0, at(0, 3), PasteFormulas); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(0, 3)); v.Type != cell.TypeEmpty {
		t.Fatalf("formulas-only D1 = %+v, want empty", v)
	}
	txt, ok := wb.FormulaText(at(1, 3))
	if !ok || txt != "=D1*3" {
		t.Fatalf("formulas-only D2 = %q ok=%v, want =D1*3", txt, ok)
	}
	mustSetValue(t, wb, at(0, 3), cell.NewNumber(4))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(1, 3), 12)

	// All: values, formulas, and styles.
	if err := wb.PasteSpecial(0, 0, 0, 1, 0, at(0, 4), PasteAll); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 4), 2)
	if txt, _ := wb.FormulaText(at(1, 4)); txt != "=E1*3" {
		t.Fatalf("E2 formula = %q", txt)
	}
	if wb.CellStyle(at(0, 4)) != 1 || wb.CellStyle(at(0, 1)) != 2 {
		t.Fatalf("styles A1=%d B1=%d E1=%d", wb.CellStyle(at(0, 0)), wb.CellStyle(at(0, 1)), wb.CellStyle(at(0, 4)))
	}

	// Formats only leaves contents alone.
	mustSetValue(t, wb, at(0, 5), cell.NewNumber(5))
	if err := wb.PasteSpecial(0, 0, 1, 0, 1, at(0, 5), PasteFormats); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 5), 5)
	if wb.CellStyle(at(0, 5)) != 2 {
		t.Fatalf("F1 style = %d, want 2", wb.CellStyle(at(0, 5)))
	}

	// Transpose values (2 rows x 1 col -> 1 row x 2 cols).
	if err := wb.PasteSpecial(0, 0, 0, 1, 0, at(0, 7), PasteOptions{Values: true, Transpose: true}); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 7), 2)
	wantNumber(t, wb, at(0, 8), 6)
	if v := wb.Get(at(1, 7)); v.Type != cell.TypeEmpty {
		t.Fatalf("H2 = %+v, want empty", v)
	}
	if err := wb.PasteSpecial(0, 0, 0, 1, 0, at(0, 14), PasteOptions{Formulas: true, Transpose: true}); err != nil {
		t.Fatalf("transpose formulas: %v", err)
	}
	if txt, ok := wb.FormulaText(at(0, 15)); !ok || txt != "=O1*3" {
		t.Fatalf("transposed P1 formula = %q ok=%v, want =O1*3", txt, ok)
	}
	// Formulas-only does not copy the source constant A1, so O1 is empty.
	if v := wb.Get(at(0, 14)); v.Type != cell.TypeEmpty {
		t.Fatalf("O1 = %+v, want empty", v)
	}
	wantNumber(t, wb, at(0, 15), 0)

	// Skip blanks preserves destination cells where the source is blank.
	mustSetValue(t, wb, at(0, 10), cell.NewString(wb.Intern("x"))) // K1
	mustSetValue(t, wb, at(0, 11), cell.NewNumber(99))             // L1
	mustSetValue(t, wb, at(1, 11), cell.NewNumber(88))             // L2
	if err := wb.PasteSpecial(0, 0, 10, 1, 10, at(0, 11), PasteOptions{Values: true, SkipBlanks: true}); err != nil {
		t.Fatal(err)
	}
	if got := cellText(t, wb, at(0, 11)); got != "x" {
		t.Fatalf("L1 = %q", got)
	}
	wantNumber(t, wb, at(1, 11), 88)
	mustSetValue(t, wb, at(0, 12), cell.NewNumber(1)) // M1
	mustSetValue(t, wb, at(1, 12), cell.NewNumber(2)) // M2
	if err := wb.PasteSpecial(0, 0, 10, 1, 10, at(0, 12), PasteValues); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(1, 12)); v.Type != cell.TypeEmpty {
		t.Fatalf("non-skip-blank M2 = %+v, want cleared", v)
	}

	// Column widths copy and undo restores them.
	if err := wb.PasteSpecial(0, 0, 0, 0, 0, at(0, 13), PasteOptions{Values: true, ColumnWidths: true}); err != nil {
		t.Fatal(err)
	}
	if w, ok := wb.ColumnWidth(0, 13); !ok || w != 20 {
		t.Fatalf("N column width = %v, %v; want 20", w, ok)
	}
	if wb.LastCommand() != "Paste" {
		t.Fatalf("last command = %q, want Paste", wb.LastCommand())
	}
	if !wb.Undo() {
		t.Fatal("undo paste failed")
	}
	if _, ok := wb.ColumnWidth(0, 13); ok {
		t.Fatal("undo did not restore missing column width")
	}
	if v := wb.Get(at(0, 13)); v.Type != cell.TypeEmpty {
		t.Fatalf("N1 after undo = %+v, want empty", v)
	}
}

func TestClearContentsAndFormats(t *testing.T) {
	wb := New()
	wb.SetStyles(nil, []string{"General", "0.00"})
	if err := wb.SetCellStyle(at(0, 0), 1); err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb, at(1, 0), "=A1+1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(1, 0), 2)

	if err := wb.ClearContents(0, 0, 0, 1, 0); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("A1 = %+v", v)
	}
	if v := wb.Get(at(1, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("A2 = %+v", v)
	}
	if _, ok := wb.FormulaText(at(1, 0)); ok {
		t.Fatal("A2 formula remained after ClearContents")
	}
	if wb.CellStyle(at(0, 0)) != 1 {
		t.Fatal("ClearContents removed style")
	}
	if wb.LastCommand() != "Clear" || !wb.Undo() {
		t.Fatalf("last=%q undo failed", wb.LastCommand())
	}
	wantNumber(t, wb, at(0, 0), 1)
	wantNumber(t, wb, at(1, 0), 2)
	if txt, _ := wb.FormulaText(at(1, 0)); txt != "=A1+1" {
		t.Fatalf("restored A2 formula = %q", txt)
	}

	if err := wb.ClearFormats(0, 0, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if wb.CellStyle(at(0, 0)) != 0 {
		t.Fatal("ClearFormats did not remove style")
	}
	wantNumber(t, wb, at(0, 0), 1)
	if !wb.Undo() || wb.CellStyle(at(0, 0)) != 1 {
		t.Fatal("undo ClearFormats failed")
	}
}

func TestFillSeriesModes(t *testing.T) {
	wb := New()
	// Auto linear.
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(3))
	if err := wb.FillSeries(0, 0, 0, 1, 0, at(4, 0), FillOptions{}); err != nil {
		t.Fatal(err)
	}
	for r, want := range []float64{1, 3, 5, 7, 9} {
		wantNumber(t, wb, at(uint32(r), 0), want)
	}

	// Copy formulas with relative translation.
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(10))
	mustSetValue(t, wb, at(1, 1), cell.NewNumber(20))
	mustSetValue(t, wb, at(2, 1), cell.NewNumber(30))
	mustSetFormula(t, wb, at(0, 2), "=B1*2")
	if err := wb.FillSeries(0, 0, 2, 0, 2, at(2, 2), FillOptions{Type: FillCopy}); err != nil {
		t.Fatal(err)
	}
	if txt, _ := wb.FormulaText(at(1, 2)); txt != "=B2*2" {
		t.Fatalf("C2 formula = %q", txt)
	}
	if txt, _ := wb.FormulaText(at(2, 2)); txt != "=B3*2" {
		t.Fatalf("C3 formula = %q", txt)
	}
	wantNumber(t, wb, at(1, 2), 40)
	wantNumber(t, wb, at(2, 2), 60)

	// Month names auto detection.
	mustSetValue(t, wb, at(0, 3), cell.NewString(wb.Intern("Jan")))
	if err := wb.FillSeries(0, 0, 3, 0, 3, at(3, 3), FillOptions{}); err != nil {
		t.Fatal(err)
	}
	for r, want := range []string{"Jan", "Feb", "Mar", "Apr"} {
		if got := cellText(t, wb, at(uint32(r), 3)); got != want {
			t.Errorf("D%d = %q, want %q", r+1, got, want)
		}
	}

	// Date serials with FillMonths (day clamped to month end).
	jan31, ec := cell.DateToSerial(2024, 1, 31)
	if ec != cell.ErrNone {
		t.Fatal(ec)
	}
	feb29, _ := cell.DateToSerial(2024, 2, 29)
	mar31, _ := cell.DateToSerial(2024, 3, 31)
	mustSetValue(t, wb, at(0, 4), cell.NewNumber(float64(jan31)))
	if err := wb.FillSeries(0, 0, 4, 0, 4, at(2, 4), FillOptions{Type: FillMonths}); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(1, 4), float64(feb29))
	wantNumber(t, wb, at(2, 4), float64(mar31))

	// Weekdays skip Saturday/Sunday.
	fri, _ := cell.DateToSerial(2024, 1, 5)
	mon, _ := cell.DateToSerial(2024, 1, 8)
	tue, _ := cell.DateToSerial(2024, 1, 9)
	wed, _ := cell.DateToSerial(2024, 1, 10)
	mustSetValue(t, wb, at(0, 5), cell.NewNumber(float64(fri)))
	if err := wb.FillSeries(0, 0, 5, 0, 5, at(3, 5), FillOptions{Type: FillWeekdays}); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(1, 5), float64(mon))
	wantNumber(t, wb, at(2, 5), float64(tue))
	wantNumber(t, wb, at(3, 5), float64(wed))
	if wb.LastCommand() != "Fill" {
		t.Fatalf("last command = %q, want Fill", wb.LastCommand())
	}
	if !wb.Undo() {
		t.Fatal("undo fill failed")
	}
	if v := wb.Get(at(3, 5)); v.Type != cell.TypeEmpty {
		t.Fatalf("F4 after undo = %+v, want empty", v)
	}
}

func TestSortRangeValuesFormulasAndUndo(t *testing.T) {
	wb := New()
	setStr := func(r, c uint32, s string) {
		mustSetValue(t, wb, at(r, c), cell.NewString(wb.Intern(s)))
	}
	setStr(0, 0, "Name")
	setStr(0, 1, "Score")
	setStr(1, 0, "b")
	mustSetValue(t, wb, at(1, 1), cell.NewNumber(20))
	mustSetFormula(t, wb, at(1, 2), "=B2*2")
	setStr(2, 0, "a")
	mustSetValue(t, wb, at(2, 1), cell.NewNumber(10))
	mustSetFormula(t, wb, at(2, 2), "=B3*2")
	setStr(3, 0, "c")
	mustSetValue(t, wb, at(3, 1), cell.NewNumber(30))
	mustSetFormula(t, wb, at(3, 2), "=B4*2")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}

	asc := SortOptions{HasHeader: true, Keys: []SortKey{{Col: 1}}}
	if err := wb.SortRange(0, 0, 0, 3, 2, asc); err != nil {
		t.Fatal(err)
	}
	if got := cellText(t, wb, at(0, 0)); got != "Name" {
		t.Fatalf("header moved: %q", got)
	}
	for r, want := range []struct {
		name  string
		score float64
		calc  float64
	}{{"a", 10, 20}, {"b", 20, 40}, {"c", 30, 60}} {
		row := uint32(r + 1)
		if got := cellText(t, wb, at(row, 0)); got != want.name {
			t.Errorf("row %d name = %q, want %q", row+1, got, want.name)
		}
		wantNumber(t, wb, at(row, 1), want.score)
		if txt, _ := wb.FormulaText(at(row, 2)); txt != "=B"+string(rune('2'+r))+"*2" {
			t.Errorf("row %d formula = %q", row+1, txt)
		}
		wantNumber(t, wb, at(row, 2), want.calc)
	}

	desc := SortOptions{HasHeader: true, Keys: []SortKey{{Col: 1, Descending: true}}}
	if err := wb.SortRange(0, 0, 0, 3, 2, desc); err != nil {
		t.Fatal(err)
	}
	if got := cellText(t, wb, at(1, 0)); got != "c" {
		t.Fatalf("descending first = %q, want c", got)
	}
	wantNumber(t, wb, at(1, 2), 60)
	if wb.LastCommand() != "Sort" {
		t.Fatalf("last command = %q, want Sort", wb.LastCommand())
	}
	if !wb.Undo() {
		t.Fatal("undo sort failed")
	}
	if got := cellText(t, wb, at(1, 0)); got != "a" {
		t.Fatalf("undo sort first = %q, want a", got)
	}
	if err := wb.SortRange(0, 0, 0, 3, 2, SortOptions{}); err == nil {
		t.Fatal("expected error for empty sort keys")
	}
}

func TestFindReplaceValuesFormulasAndRollback(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewString(wb.Intern("hello world")))
	mustSetValue(t, wb, at(1, 0), cell.NewString(wb.Intern("Hello")))
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(42))
	mustSetFormula(t, wb, at(0, 1), "=LEN(A1)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}

	matches := wb.FindAll("hello", FindOptions{})
	if len(matches) != 2 || matches[0].Coord != at(0, 0) || matches[1].Coord != at(1, 0) {
		t.Fatalf("FindAll(hello) = %+v", matches)
	}
	if m := wb.FindAll("hello", FindOptions{MatchCase: true}); len(m) != 1 || m[0].Coord != at(0, 0) {
		t.Fatalf("FindAll case-sensitive = %+v", m)
	}
	if m := wb.FindAll("hello", FindOptions{WholeCell: true}); len(m) != 1 || m[0].Coord != at(1, 0) {
		t.Fatalf("FindAll whole-cell = %+v", m)
	}
	if m := wb.FindAll("LEN", FindOptions{IncludeFormulas: true}); len(m) != 1 || m[0].Coord != at(0, 1) || !m[0].IsFormula {
		t.Fatalf("FindAll formula = %+v", m)
	}

	count, err := wb.FindReplace("hello", "hi", FindOptions{})
	if err != nil || count != 2 {
		t.Fatalf("FindReplace count=%d err=%v", count, err)
	}
	if got := cellText(t, wb, at(0, 0)); got != "hi world" {
		t.Fatalf("A1 = %q", got)
	}
	if got := cellText(t, wb, at(1, 0)); got != "hi" {
		t.Fatalf("A2 = %q", got)
	}
	wantNumber(t, wb, at(0, 1), 8)
	if wb.LastCommand() != "Replace" || !wb.Undo() {
		t.Fatalf("last=%q undo failed", wb.LastCommand())
	}
	if got := cellText(t, wb, at(0, 0)); got != "hello world" {
		t.Fatalf("after undo A1 = %q", got)
	}
	wantNumber(t, wb, at(0, 1), 11)

	// Replace inside formulas (B1 =LEN(A1), C1 =LEN(A1), D1 =A1 all match).
	mustSetFormula(t, wb, at(0, 2), "=LEN(A1)")
	mustSetFormula(t, wb, at(0, 3), "=A1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	count, err = wb.FindReplace("A1", "A2", FindOptions{IncludeFormulas: true})
	if err != nil || count != 3 {
		t.Fatalf("formula replace count=%d err=%v", count, err)
	}
	if txt, _ := wb.FormulaText(at(0, 1)); txt != "=LEN(A2)" {
		t.Fatalf("B1 formula = %q", txt)
	}
	if txt, _ := wb.FormulaText(at(0, 2)); txt != "=LEN(A2)" {
		t.Fatalf("C1 formula = %q", txt)
	}
	if txt, _ := wb.FormulaText(at(0, 3)); txt != "=A2" {
		t.Fatalf("D1 formula = %q", txt)
	}
	wantNumber(t, wb, at(0, 2), 5)
	if got := cellText(t, wb, at(0, 3)); got != "Hello" {
		t.Fatalf("D1 = %q", got)
	}

	// Invalid replacement in a formula rolls back.
	mustSetFormula(t, wb, at(0, 4), "=SUM(A1:A2)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.FindReplace("SUM", "NO_SUCH_FUNC(", FindOptions{IncludeFormulas: true}); err == nil {
		t.Fatal("expected formula replacement parse error")
	}
	if txt, _ := wb.FormulaText(at(0, 4)); txt != "=SUM(A1:A2)" {
		t.Fatalf("E1 formula after rollback = %q", txt)
	}
}

func TestFindReplaceSkipHiddenSheets(t *testing.T) {
	wb := New()
	if _, err := wb.AddSheet("Hidden"); err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(0, 0), cell.NewString(wb.Intern("alpha")))
	hiddenA1 := cell.MakeCoord(1, 0, 0)
	mustSetValue(t, wb, hiddenA1, cell.NewString(wb.Intern("alpha")))
	if err := wb.SetSheetVisibility(1, SheetHidden); err != nil {
		t.Fatal(err)
	}
	if m := wb.FindAll("alpha", FindOptions{}); len(m) != 2 {
		t.Fatalf("FindAll default = %+v", m)
	}
	if m := wb.FindAll("alpha", FindOptions{SkipHiddenSheets: true}); len(m) != 1 || m[0].Coord.Sheet() != 0 {
		t.Fatalf("FindAll visible = %+v", m)
	}
	count, err := wb.FindReplace("alpha", "beta", FindOptions{SkipHiddenSheets: true})
	if err != nil || count != 1 {
		t.Fatalf("FindReplace visible count=%d err=%v", count, err)
	}
	if got := cellText(t, wb, at(0, 0)); got != "beta" {
		t.Fatalf("visible A1 = %q", got)
	}
	if got := cellText(t, wb, hiddenA1); got != "alpha" {
		t.Fatalf("hidden A1 changed to %q", got)
	}
	count, err = wb.FindReplace("alpha", "gamma", FindOptions{})
	if err != nil || count != 1 {
		t.Fatalf("FindReplace default count=%d err=%v", count, err)
	}
	if got := cellText(t, wb, hiddenA1); got != "gamma" {
		t.Fatalf("hidden A1 = %q", got)
	}
}

func TestCrossSheetMoveRange(t *testing.T) {
	wb := New()
	if _, err := wb.AddSheet("Data Set"); err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(0, 25), cell.NewNumber(5)) // Z1
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(10)) // A1
	mustSetFormula(t, wb, at(0, 1), "=A1+Z1")         // B1 on Sheet1
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(20)) // A2
	mustSetFormula(t, wb, at(0, 2), "=B1+1")          // C1 on Sheet1
	mustSetFormula(t, wb, at(0, 3), "=A1+A2")         // D1 on Sheet1
	mustSetFormula(t, wb, sheetCoord(1, 0, 4), "=Sheet1!A1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 15)
	wantNumber(t, wb, at(0, 2), 16)
	wantNumber(t, wb, at(0, 3), 30)
	wantNumber(t, wb, sheetCoord(1, 0, 4), 10)

	// Move A1:B1 from Sheet1 to C3:D3 on "Data Set".
	if err := wb.MoveRange(0, 0, 0, 0, 1, sheetCoord(1, 2, 2)); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, sheetCoord(1, 2, 2), 10)
	if txt, _ := wb.FormulaText(sheetCoord(1, 2, 3)); txt != "=C3+Sheet1!Z1" {
		t.Fatalf("moved formula = %q, want =C3+Sheet1!Z1", txt)
	}
	wantNumber(t, wb, sheetCoord(1, 2, 3), 15)
	if txt, _ := wb.FormulaText(at(0, 2)); txt != "='Data Set'!D3+1" {
		t.Fatalf("external formula C1 = %q", txt)
	}
	wantNumber(t, wb, at(0, 2), 16)
	if txt, _ := wb.FormulaText(at(0, 3)); txt != "='Data Set'!C3+A2" {
		t.Fatalf("partial reference formula D1 = %q", txt)
	}
	wantNumber(t, wb, at(0, 3), 30)
	if txt, _ := wb.FormulaText(sheetCoord(1, 0, 4)); txt != "=C3" {
		t.Fatalf("same-destination formula E1 = %q", txt)
	}
	wantNumber(t, wb, sheetCoord(1, 0, 4), 10)
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("source A1 = %+v, want empty", v)
	}

	if wb.LastCommand() != "MoveRange" || !wb.Undo() {
		t.Fatalf("last=%q undo failed", wb.LastCommand())
	}
	wantNumber(t, wb, at(0, 0), 10)
	if txt, _ := wb.FormulaText(at(0, 1)); txt != "=A1+Z1" {
		t.Fatalf("restored B1 = %q", txt)
	}
	if v := wb.Get(sheetCoord(1, 2, 2)); v.Type != cell.TypeEmpty {
		t.Fatalf("destination C3 after undo = %+v", v)
	}
	if txt, _ := wb.FormulaText(sheetCoord(1, 0, 4)); txt != "=Sheet1!A1" {
		t.Fatalf("restored Data Set E1 = %q", txt)
	}
}

func TestPasteSpecialTransposeMixedReferences(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=$B$3+$B3+B$3+C2+B1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if err := wb.PasteSpecial(0, 0, 0, 0, 0, at(9, 3), PasteOptions{
		Formulas: true, Transpose: true,
	}); err != nil {
		t.Fatal(err)
	}
	if txt, ok := wb.FormulaText(at(9, 3)); !ok || txt != "=$B$3+$B12+E$3+E12+D11" {
		t.Fatalf("transposed formula = %q ok=%v, want =$B$3+$B12+E$3+E12+D11", txt, ok)
	}
}

func TestPasteSpecialSpillGhosts(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(3,1)") // A1:A3
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}

	// Values paste of the whole spill copies every cached spill value.
	if err := wb.PasteSpecial(0, 0, 0, 2, 0, at(0, 4), PasteValues); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 4), 1)
	wantNumber(t, wb, at(1, 4), 2)
	wantNumber(t, wb, at(2, 4), 3)
	for r := uint32(0); r < 3; r++ {
		if _, ok := wb.FormulaText(at(r, 4)); ok {
			t.Fatalf("values paste at row %d left a formula", r+1)
		}
	}

	// Values paste of ghost cells only copies their cached values.
	if err := wb.PasteSpecial(0, 1, 0, 2, 0, at(0, 6), PasteValues); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 6), 2)
	wantNumber(t, wb, at(1, 6), 3)

	// Paste-all of the whole spill copies the anchor formula and re-spills.
	if err := wb.PasteSpecial(0, 0, 0, 2, 0, at(0, 8), PasteAll); err != nil {
		t.Fatal(err)
	}
	if txt, _ := wb.FormulaText(at(0, 8)); txt != "=SEQUENCE(3,1)" {
		t.Fatalf("paste-all spill I1 formula = %q", txt)
	}
	wantNumber(t, wb, at(0, 8), 1)
	wantNumber(t, wb, at(1, 8), 2)
	wantNumber(t, wb, at(2, 8), 3)
}

func TestUndoGroupsAndDepthLimit(t *testing.T) {
	wb := New()
	wb.BeginUndoGroup("Batch")
	if !wb.InUndoGroup() {
		t.Fatal("InUndoGroup = false")
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb, at(0, 1), "=A1+1")
	mustSetValue(t, wb, at(0, 2), cell.NewNumber(3))
	wb.BeginUndoGroup("Inner")
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(4))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if wb.EndUndoGroup() {
		t.Fatal("nested EndUndoGroup should not record a command")
	}
	if !wb.EndUndoGroup() {
		t.Fatal("outer EndUndoGroup did not record a command")
	}
	if wb.InUndoGroup() {
		t.Fatal("still in group")
	}
	if wb.LastCommand() != "Batch" {
		t.Fatalf("last command = %q, want Batch", wb.LastCommand())
	}
	if u, r := wb.UndoDepth(); u != 1 || r != 0 {
		t.Fatalf("depth = (%d,%d), want (1,0)", u, r)
	}
	wantNumber(t, wb, at(0, 0), 1)
	wantNumber(t, wb, at(0, 1), 2)
	wantNumber(t, wb, at(0, 2), 3)
	wantNumber(t, wb, at(1, 0), 4)
	if !wb.Undo() {
		t.Fatal("undo batch failed")
	}
	if v := wb.Get(at(0, 7)); v.Type != cell.TypeEmpty {
		t.Fatalf("unexpected cell H1 = %+v", v)
	}
	if v := wb.Get(at(0, 2)); v.Type != cell.TypeEmpty {
		t.Fatalf("C1 after undo = %+v", v)
	}
	if !wb.Redo() {
		t.Fatal("redo batch failed")
	}
	wantNumber(t, wb, at(0, 1), 2)
	wantNumber(t, wb, at(1, 0), 4)

	wb.ClearHistory()
	wb.SetUndoDepthLimit(2)
	if wb.UndoDepthLimit() != 2 {
		t.Fatal("UndoDepthLimit mismatch")
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(10))
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(20))
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(30))
	if u, _ := wb.UndoDepth(); u != 2 {
		t.Fatalf("capped undo depth = %d, want 2", u)
	}
	if !wb.Undo() {
		t.Fatal("undo 1 failed")
	}
	wantNumber(t, wb, at(0, 0), 20)
	if !wb.Undo() {
		t.Fatal("undo 2 failed")
	}
	wantNumber(t, wb, at(0, 0), 10)
	if wb.Undo() {
		t.Fatal("undo beyond depth cap should fail")
	}
	wb.SetUndoDepthLimit(0)
	if wb.UndoDepthLimit() != 0 {
		t.Fatal("UndoDepthLimit reset failed")
	}
}

func TestMergedCellWriteSemantics(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(2))
	if err := wb.MergeCells(0, 0, 0, 0, 1); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 1)
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeEmpty {
		t.Fatalf("merged non-anchor B1 = %+v, want empty", v)
	}
	if err := wb.MergeCells(0, 0, 1, 1, 2); err == nil {
		t.Fatal("expected overlap error")
	}
	if err := wb.SetValue(at(0, 1), cell.NewNumber(9)); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 9)
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeEmpty {
		t.Fatalf("B1 after redirected write = %+v", v)
	}
	if err := wb.SetFormula(at(0, 1), "=5+5"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if txt, _ := wb.FormulaText(at(0, 0)); txt != "=5+5" {
		t.Fatalf("anchor formula = %q", txt)
	}
	wantNumber(t, wb, at(0, 0), 10)
	if err := wb.UnmergeCells(0, 0, 0, 0, 1); err != nil {
		t.Fatal(err)
	}
	if len(wb.Merges(0)) != 0 {
		t.Fatal("merge remained after UnmergeCells")
	}
	if err := wb.SetValue(at(0, 1), cell.NewNumber(3)); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 3)

	// Undo restores the pre-merge non-anchor value.
	wb2 := New()
	mustSetValue(t, wb2, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb2, at(0, 1), cell.NewNumber(2))
	if err := wb2.MergeCells(0, 0, 0, 0, 1); err != nil {
		t.Fatal(err)
	}
	if !wb2.Undo() {
		t.Fatal("undo merge failed")
	}
	if len(wb2.Merges(0)) != 0 {
		t.Fatal("merge survived undo")
	}
	wantNumber(t, wb2, at(0, 1), 2)
}

func TestHiddenRowsSubtotalAggregateAndVisibility(t *testing.T) {
	wb := New()
	if _, err := wb.AddSheet("Other"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetVisibility(0, SheetHidden); err != nil {
		t.Fatal(err)
	}
	if v, ok := wb.SheetVisibility(0); !ok || v != SheetHidden {
		t.Fatalf("SheetVisibility(0) = %v, %v", v, ok)
	}
	if wb.PublishSnapshot().Sheets[0].Visibility != SheetHidden {
		t.Fatal("snapshot sheet visibility mismatch")
	}
	if err := wb.SetSheetVisibility(1, SheetHidden); err == nil {
		t.Fatal("hiding the last visible sheet should fail")
	}
	if err := wb.SetSheetVisibility(0, SheetVisible); err != nil {
		t.Fatal(err)
	}

	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2))
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(3))
	mustSetValue(t, wb, at(3, 0), cell.NewNumber(4))
	mustSetFormula(t, wb, at(0, 1), "=SUBTOTAL(9,A1:A4)")
	mustSetFormula(t, wb, at(1, 1), "=SUBTOTAL(109,A1:A4)")
	mustSetFormula(t, wb, at(2, 1), "=AGGREGATE(9,4,A1:A4)")
	mustSetFormula(t, wb, at(3, 1), "=AGGREGATE(9,5,A1:A4)")
	mustSetValue(t, wb, at(0, 3), cell.NewNumber(1))
	mustSetValue(t, wb, at(1, 3), cell.NewNumber(2))
	mustSetFormula(t, wb, at(2, 3), "=SUBTOTAL(9,D1:D2)")
	mustSetFormula(t, wb, at(3, 3), "=SUBTOTAL(9,D1:D3)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	for r := uint32(0); r < 4; r++ {
		wantNumber(t, wb, at(r, 1), 10)
	}
	wantNumber(t, wb, at(2, 3), 3)
	wantNumber(t, wb, at(3, 3), 3) // nested SUBTOTAL D3 skipped

	if err := wb.SetRowHidden(0, 1, true); err != nil {
		t.Fatal(err)
	}
	if !wb.RowHidden(0, 1) || !wb.PublishSnapshot().RowHidden(0, 1) {
		t.Fatal("hidden row not recorded")
	}
	if err := wb.SetColHidden(0, 2, true); err != nil {
		t.Fatal(err)
	}
	if !wb.ColHidden(0, 2) || !wb.PublishSnapshot().ColHidden(0, 2) {
		t.Fatal("hidden column not recorded")
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 10) // 9 includes hidden
	wantNumber(t, wb, at(1, 1), 8)  // 109 ignores hidden row A2=2
	wantNumber(t, wb, at(2, 1), 10) // option 4 includes hidden
	wantNumber(t, wb, at(3, 1), 8)  // option 5 ignores hidden
	if err := wb.SetRowHidden(0, 1, false); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(1, 1), 10)
	wantNumber(t, wb, at(3, 1), 10)
}

func TestProtectionSemanticsAndCalcBin(t *testing.T) {
	wb := New()
	if err := wb.SetSheetProtected(0, true); err != nil {
		t.Fatal(err)
	}
	if !wb.SheetProtected(0) || !wb.PublishSnapshot().SheetProtected(0) {
		t.Fatal("sheet protection flag not stored")
	}
	if err := wb.SetValue(at(0, 0), cell.NewNumber(1)); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("SetValue on protected sheet err = %v", err)
	}
	if err := wb.SetFormula(at(0, 0), "=1+1"); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("SetFormula on protected sheet err = %v", err)
	}
	if err := wb.InsertRows(0, 0, 1); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("InsertRows on protected sheet err = %v", err)
	}
	if err := wb.SetRowHidden(0, 0, true); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("SetRowHidden on protected sheet err = %v", err)
	}
	if err := wb.SetCellStyle(at(0, 0), 0); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("SetCellStyle on protected sheet err = %v", err)
	}
	if err := wb.SetSheetProtected(0, false); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(at(0, 0), cell.NewNumber(1)); err != nil {
		t.Fatalf("SetValue after unprotect: %v", err)
	}

	wb.SetWorkbookStructureProtected(true)
	if !wb.WorkbookStructureProtected() || !wb.PublishSnapshot().StructureProtected {
		t.Fatal("workbook structure protection not stored")
	}
	if _, err := wb.AddSheet("Blocked"); !errors.Is(err, ErrWorkbookProtected) {
		t.Fatalf("AddSheet err = %v", err)
	}
	if err := wb.DeleteSheet(0); !errors.Is(err, ErrWorkbookProtected) {
		t.Fatalf("DeleteSheet err = %v", err)
	}
	wb.SetWorkbookStructureProtected(false)
	if _, err := wb.AddSheet("Allowed"); err != nil {
		t.Fatalf("AddSheet after unprotect: %v", err)
	}

	// calcbin round-trips visibility, hidden metadata, and protection flags.
	wb2 := New()
	if _, err := wb2.AddSheet("Hidden"); err != nil {
		t.Fatal(err)
	}
	if err := wb2.SetSheetVisibility(1, SheetVeryHidden); err != nil {
		t.Fatal(err)
	}
	if err := wb2.SetRowHidden(0, 1, true); err != nil {
		t.Fatal(err)
	}
	if err := wb2.SetColHidden(0, 2, true); err != nil {
		t.Fatal(err)
	}
	if err := wb2.SetSheetProtected(0, true); err != nil {
		t.Fatal(err)
	}
	wb2.SetWorkbookStructureProtected(true)
	data, err := MarshalCalcBin(wb2)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if vis, _ := got.SheetVisibility(1); vis != SheetVeryHidden {
		t.Fatalf("calcbin sheet visibility = %v", vis)
	}
	if !got.RowHidden(0, 1) || !got.ColHidden(0, 2) || !got.SheetProtected(0) || !got.WorkbookStructureProtected() {
		t.Fatal("calcbin did not preserve hidden/protection metadata")
	}
}

func TestSortBlankLastAndRejectsMerge(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2))
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(1)) // A2 stays blank
	if err := wb.SortRange(0, 0, 0, 2, 0, SortOptions{Keys: []SortKey{{Col: 0}}}); err != nil {
		t.Fatal(err)
	}
	// Blank sorts last; numeric ascending otherwise.
	wantNumber(t, wb, at(0, 0), 1)
	wantNumber(t, wb, at(1, 0), 2)
	if v := wb.Get(at(2, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("last row key = %+v, want empty (blank cell moved)", v)
	}

	// Sorting across a merged range is rejected.
	mustSetValue(t, wb, at(0, 2), cell.NewNumber(1))
	mustSetValue(t, wb, at(1, 2), cell.NewNumber(2))
	if err := wb.MergeCells(0, 0, 3, 0, 4); err != nil {
		t.Fatal(err)
	}
	if err := wb.SortRange(0, 0, 2, 1, 4, SortOptions{Keys: []SortKey{{Col: 0}}}); err == nil {
		t.Fatal("expected merged-range sort error")
	}
}
