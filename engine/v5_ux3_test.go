package engine

import (
	"errors"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

func assertCoordSet(t *testing.T, label string, got []cell.Coord, want ...cell.Coord) {
	t.Helper()
	set := make(map[cell.Coord]bool, len(got))
	for _, c := range got {
		set[c] = true
	}
	if len(set) != len(got) {
		t.Fatalf("%s contains duplicates: %v", label, got)
	}
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", label, got, want)
	}
	for _, c := range want {
		if !set[c] {
			t.Fatalf("%s = %v, missing %v", label, got, c)
		}
	}
}

func TestUX3WholeColumnRowRecalcAndDiagnostics(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))  // A1
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2))  // A2
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(10)) // B1
	mustSetFormula(t, wb, at(0, 2), "=SUM(A:A)")      // C1
	mustSetFormula(t, wb, at(1, 2), "=SUM(1:1)")      // C2
	mustSetFormula(t, wb, at(0, 3), "=C1*2")          // D1

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 2), 3)
	wantNumber(t, wb, at(0, 3), 6)
	wantNumber(t, wb, at(1, 2), 20)

	assertCoordSet(t, "Precedents(C1)", wb.Precedents(at(0, 2)), at(0, 0), at(1, 0))
	assertCoordSet(t, "Precedents(C2)", wb.Precedents(at(1, 2)), at(0, 0), at(0, 1), at(0, 2), at(0, 3))
	assertCoordSet(t, "Precedents(D1)", wb.Precedents(at(0, 3)), at(0, 2))
	assertCoordSet(t, "Dependents(A1)", wb.Dependents(at(0, 0)), at(0, 2), at(1, 2))
	assertCoordSet(t, "Dependents(C1)", wb.Dependents(at(0, 2)), at(1, 2), at(0, 3))

	// Incremental recalculation propagates through whole-row/column readers.
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(5))
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after edit: %v", err)
	}
	wantNumber(t, wb, at(0, 2), 6)
	wantNumber(t, wb, at(0, 3), 12)
	wantNumber(t, wb, at(1, 2), 29)
}

func TestUX3WholeRefStructuralRewrite(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1)) // A1
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2)) // A2
	mustSetFormula(t, wb, at(0, 2), "=SUM(A:A)")     // C1
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 2), 3)

	if err := wb.InsertCols(0, 0, 1); err != nil {
		t.Fatalf("InsertCols: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after insert: %v", err)
	}
	txt, ok := wb.FormulaText(at(0, 3)) // C1 moved to D1
	if !ok || txt != "=SUM(B:B)" {
		t.Fatalf("D1 formula = %q ok=%v, want =SUM(B:B)", txt, ok)
	}
	wantNumber(t, wb, at(0, 1), 1)
	wantNumber(t, wb, at(1, 1), 2)
	wantNumber(t, wb, at(0, 3), 3)

	if err := wb.DeleteCols(0, 0, 1); err != nil {
		t.Fatalf("DeleteCols: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after delete: %v", err)
	}
	if txt, ok := wb.FormulaText(at(0, 2)); !ok || txt != "=SUM(A:A)" {
		t.Fatalf("C1 formula = %q ok=%v, want =SUM(A:A)", txt, ok)
	}
	wantNumber(t, wb, at(0, 2), 3)
}

func TestUX3SpillBlockerDiagnostics(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(5)) // A2 blocks A1:A3
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(3)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeError || v.Err != cell.ErrSpill {
		t.Fatalf("A1 = %+v, want #SPILL!", v)
	}
	blocker, ok := wb.SpillBlocker(at(0, 0))
	if !ok || blocker != at(1, 0) {
		t.Fatalf("SpillBlocker(A1) = %v, %v; want A2", blocker, ok)
	}
	snap := wb.PublishSnapshot()
	if blocker, ok := snap.SpillBlocker(at(0, 0)); !ok || blocker != at(1, 0) {
		t.Fatalf("snapshot SpillBlocker(A1) = %v, %v; want A2", blocker, ok)
	}
	if _, ok := wb.SpillBlocker(at(0, 1)); ok {
		t.Fatal("SpillBlocker on non-anchor B1 reported true")
	}

	// A formula cell in the spill footprint is also reported as the blocker.
	if err := wb.Clear(at(1, 0)); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	mustSetFormula(t, wb, at(1, 0), "=1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after formula blocker: %v", err)
	}
	if blocker, ok := wb.SpillBlocker(at(0, 0)); !ok || blocker != at(1, 0) {
		t.Fatalf("SpillBlocker(A1) with formula blocker = %v, %v; want A2", blocker, ok)
	}

	// Removing the blocker clears the diagnostic and restores the spill.
	if err := wb.Clear(at(1, 0)); err != nil {
		t.Fatalf("Clear formula blocker: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after clearing blocker: %v", err)
	}
	if _, ok := wb.SpillBlocker(at(0, 0)); ok {
		t.Fatal("SpillBlocker(A1) still reported after clearing blocker")
	}
	wantNumber(t, wb, at(0, 0), 1)
	wantNumber(t, wb, at(1, 0), 2)
	wantNumber(t, wb, at(2, 0), 3)
}

func TestUX3CellFilenameAndParseError(t *testing.T) {
	wb := New()
	wb.SetFileName(`C:\books\demo.xlsx`)
	mustSetFormula(t, wb, at(0, 0), `=CELL("filename")`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if got := cellText(t, wb, at(0, 0)); got != `C:\books\[demo.xlsx]Sheet1` {
		t.Fatalf(`CELL("filename") = %q`, got)
	}
	snap := wb.PublishSnapshot()
	if snap.FileName() != `C:\books\demo.xlsx` {
		t.Fatalf("snapshot FileName = %q", snap.FileName())
	}
	if snap.SheetName(0) != "Sheet1" {
		t.Fatalf("snapshot SheetName(0) = %q", snap.SheetName(0))
	}

	wb.SetFileName("/tmp/data/book.xlsx")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after SetFileName: %v", err)
	}
	if got := cellText(t, wb, at(0, 0)); got != "/tmp/data/[book.xlsx]Sheet1" {
		t.Fatalf(`CELL("filename") after rename = %q`, got)
	}
	wb.SetFileName("")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after clearing filename: %v", err)
	}
	if got := cellText(t, wb, at(0, 0)); got != "Sheet1" {
		t.Fatalf(`CELL("filename") without path = %q`, got)
	}

	err := wb.SetFormula(at(1, 0), "=1+*2")
	var pe *formula.ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("SetFormula parse error = %v (%T), want *formula.ParseError", err, err)
	}
	if pe.Line != 1 || pe.Col != 4 || pe.Context != "=1+*2" || pe.Source != "=1+*2" {
		t.Fatalf("ParseError = %+v", pe)
	}
}

func TestUX3LocalizedErrorLiteralsInWorkbook(t *testing.T) {
	wb := New()
	wb.SetInputLocale(format.InputDE)
	if err := wb.SetLocalizedFormula(at(0, 0), `=WENN(#WERT!;1;2)`); err != nil {
		t.Fatalf("SetLocalizedFormula: %v", err)
	}
	if txt, ok := wb.FormulaText(at(0, 0)); !ok || txt != "=IF(#VALUE!,1,2)" {
		t.Fatalf("stored formula = %q ok=%v, want =IF(#VALUE!,1,2)", txt, ok)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeError || v.Err != cell.ErrValue {
		t.Fatalf("A1 = %+v, want #VALUE!", v)
	}
}

func TestR1C1WorkbookInputReferenceStyleAndPersistence(t *testing.T) {
	wb := New()
	data, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(10))                  // A1
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(20))                  // B1
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(7))                   // A2
	mustSetValue(t, wb, cell.MakeCoord(data, 0, 0), cell.NewNumber(5)) // Data!A1

	c1 := at(0, 2)
	if err := wb.SetR1C1Formula(c1, "=RC[-2]+RC[-1]"); err != nil {
		t.Fatalf("SetR1C1Formula: %v", err)
	}
	if txt, ok := wb.FormulaText(c1); !ok || txt != "=A1+B1" {
		t.Fatalf("stored formula = %q ok=%v, want =A1+B1", txt, ok)
	}
	if txt, ok := wb.R1C1FormulaText(c1); !ok || txt != "=RC[-2]+RC[-1]" {
		t.Fatalf("R1C1FormulaText = %q ok=%v", txt, ok)
	}
	c2 := at(1, 2)
	if err := wb.SetR1C1Formula(c2, "=Data!R1C1+RC[-2]"); err != nil {
		t.Fatalf("SetR1C1Formula qualified: %v", err)
	}
	if txt, ok := wb.FormulaText(c2); !ok || txt != "=Data!$A$1+A2" {
		t.Fatalf("qualified stored formula = %q ok=%v", txt, ok)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, c1, 30)
	wantNumber(t, wb, c2, 12)
	snap := wb.PublishSnapshot()
	if txt, ok := snap.R1C1FormulaText(c1); !ok || txt != "=RC[-2]+RC[-1]" {
		t.Fatalf("snapshot R1C1FormulaText = %q ok=%v", txt, ok)
	}
	if _, ok := wb.R1C1FormulaText(at(0, 0)); ok {
		t.Fatal("value cell reported an R1C1 formula")
	}
	if wb.ReferenceStyle() != ReferenceStyleA1 || snap.ReferenceStyle != ReferenceStyleA1 {
		t.Fatalf("initial reference style = %v snapshot=%v", wb.ReferenceStyle(), snap.ReferenceStyle)
	}

	if err := wb.SetR1C1Formula(c1, "=1+"); err == nil {
		t.Fatal("SetR1C1Formula accepted invalid formula")
	}
	if txt, ok := wb.FormulaText(c1); !ok || txt != "=A1+B1" {
		t.Fatalf("formula after failed R1C1 edit = %q ok=%v", txt, ok)
	}

	wb.SetReferenceStyle(ReferenceStyleR1C1)
	if wb.ReferenceStyle() != ReferenceStyleR1C1 || wb.PublishSnapshot().ReferenceStyle != ReferenceStyleR1C1 {
		t.Fatalf("reference style = %v snapshot=%v", wb.ReferenceStyle(), wb.PublishSnapshot().ReferenceStyle)
	}
	if txt, ok := wb.FormulaText(c1); !ok || txt != "=A1+B1" {
		t.Fatalf("stored formula changed with reference style: %q ok=%v", txt, ok)
	}
	if !wb.Undo() {
		t.Fatal("Undo reference style failed")
	}
	if wb.ReferenceStyle() != ReferenceStyleA1 || wb.PublishSnapshot().ReferenceStyle != ReferenceStyleA1 {
		t.Fatalf("reference style after undo = %v", wb.ReferenceStyle())
	}
	if !wb.Redo() {
		t.Fatal("Redo reference style failed")
	}
	if wb.ReferenceStyle() != ReferenceStyleR1C1 {
		t.Fatalf("reference style after redo = %v", wb.ReferenceStyle())
	}
	wb.SetReferenceStyle(ReferenceStyle(99))
	if wb.ReferenceStyle() != ReferenceStyleA1 {
		t.Fatalf("invalid reference style normalized to %v", wb.ReferenceStyle())
	}
	wb.SetReferenceStyle(ReferenceStyleR1C1)

	raw, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(raw)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.ReferenceStyle() != ReferenceStyleR1C1 || reloaded.PublishSnapshot().ReferenceStyle != ReferenceStyleR1C1 {
		t.Fatalf("reloaded reference style = %v", reloaded.ReferenceStyle())
	}
	if txt, ok := reloaded.FormulaText(c1); !ok || txt != "=A1+B1" {
		t.Fatalf("reloaded stored formula = %q ok=%v", txt, ok)
	}
	if txt, ok := reloaded.R1C1FormulaText(c1); !ok || txt != "=RC[-2]+RC[-1]" {
		t.Fatalf("reloaded R1C1FormulaText = %q ok=%v", txt, ok)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatalf("reloaded Calculate: %v", err)
	}
	wantNumber(t, reloaded, c1, 30)
	wantNumber(t, reloaded, c2, 12)
}
