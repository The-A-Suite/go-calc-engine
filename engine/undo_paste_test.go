package engine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestPasteDeltaUndoRedoExactness(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2))
	mustSetFormula(t, wb, at(0, 1), "=A1*10")
	mustSetFormula(t, wb, at(1, 1), "=A2*10")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(at(0, 0), CellStyleSpec{Bold: true}); err != nil {
		t.Fatal(err)
	}
	// Pre-existing destination state: a value, a formula, and a style.
	mustSetValue(t, wb, at(0, 3), cell.NewNumber(99))
	mustSetFormula(t, wb, at(1, 3), "=D1+1")
	italic, err := wb.SetCellStyleSpec(at(0, 4), CellStyleSpec{Italic: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wb.ClearHistory()
	beforeSnap := wb.PublishSnapshot()
	beforeStyles := cloneCellStyles(beforeSnap.CellStyles)
	beforeD1 := beforeSnap.CellAt(at(0, 3))
	beforeD2 := beforeSnap.CellAt(at(1, 3))
	beforeD2Formula, _ := beforeSnap.FormulaText(at(1, 3))

	// Overlapping-ish paste of A1:B2 onto D1:E2 (PasteAll).
	if err := wb.PasteSpecial(0, 0, 0, 1, 1, at(0, 3), PasteAll); err != nil {
		t.Fatalf("paste all: %v", err)
	}
	if got := wb.LastCommand(); got != "Paste" {
		t.Fatalf("last command = %q", got)
	}
	afterSnap := wb.PublishSnapshot()
	if got := afterSnap.CellAt(at(0, 3)); got.Type != cell.TypeNumber || got.Num != 1 {
		t.Fatalf("pasted D1 = %+v", got)
	}
	if txt, ok := afterSnap.FormulaText(at(0, 4)); !ok || txt != "=D1*10" {
		t.Fatalf("pasted E1 formula = %q ok=%v", txt, ok)
	}
	if txt, ok := afterSnap.FormulaText(at(1, 4)); !ok || txt != "=D2*10" {
		t.Fatalf("pasted E2 formula = %q ok=%v", txt, ok)
	}
	afterStyles := cloneCellStyles(afterSnap.CellStyles)

	if !wb.Undo() {
		t.Fatal("undo paste failed")
	}
	undone := wb.PublishSnapshot()
	if got := undone.CellAt(at(0, 3)); got != beforeD1 {
		t.Fatalf("D1 after undo = %+v, want %+v", got, beforeD1)
	}
	if got := undone.CellAt(at(1, 3)); got != beforeD2 {
		t.Fatalf("D2 after undo = %+v, want %+v", got, beforeD2)
	}
	if txt, ok := undone.FormulaText(at(1, 3)); !ok || txt != beforeD2Formula {
		t.Fatalf("D2 formula after undo = %q ok=%v, want %q", txt, ok, beforeD2Formula)
	}
	if txt, _ := undone.FormulaText(at(0, 4)); txt != "" {
		t.Fatalf("E1 formula survived undo: %q", txt)
	}
	if got := undone.CellAt(at(1, 4)); got.Type != cell.TypeEmpty {
		t.Fatalf("E2 survived undo: %+v", got)
	}
	if !reflect.DeepEqual(cloneCellStyles(undone.CellStyles), beforeStyles) {
		t.Fatalf("styles after undo = %+v, want %+v", undone.CellStyles, beforeStyles)
	}
	if got, ok := wb.StyleSpecAt(at(0, 4)); !ok || !got.Italic {
		t.Fatalf("E1 pre-style after undo = %+v ok=%v", got, ok)
	}
	_ = italic

	if !wb.Redo() {
		t.Fatal("redo paste failed")
	}
	redone := wb.PublishSnapshot()
	if got := redone.CellAt(at(0, 3)); got.Type != cell.TypeNumber || got.Num != 1 {
		t.Fatalf("D1 after redo = %+v", got)
	}
	if txt, ok := redone.FormulaText(at(0, 4)); !ok || txt != "=D1*10" {
		t.Fatalf("E1 formula after redo = %q ok=%v", txt, ok)
	}
	if got := redone.CellAt(at(1, 4)); got.Type != cell.TypeNumber || got.Num != 20 {
		txt, ok := redone.FormulaText(at(1, 4))
		t.Fatalf("E2 after redo = %+v formula=%q ok=%v D2=%+v", got, txt, ok, redone.CellAt(at(1, 3)))
	}
	if !reflect.DeepEqual(cloneCellStyles(redone.CellStyles), afterStyles) {
		t.Fatalf("styles after redo = %+v, want %+v", redone.CellStyles, afterStyles)
	}

	// A second undo/redo cycle stays exact.
	if !wb.Undo() {
		t.Fatal("second undo failed")
	}
	if got := wb.PublishSnapshot().CellAt(at(0, 3)); got != beforeD1 {
		t.Fatalf("D1 after second undo = %+v", got)
	}
	if !wb.Redo() {
		t.Fatal("second redo failed")
	}
	if got := wb.PublishSnapshot().CellAt(at(0, 3)); got.Type != cell.TypeNumber || got.Num != 1 {
		t.Fatalf("D1 after second redo = %+v", got)
	}
}

func TestPasteDeltaRestoresSpillAndMerge(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(5))
	mustSetFormula(t, wb, at(0, 1), "=SEQUENCE(A1)") // B1 spills B1:B5
	mustSetFormula(t, wb, at(0, 3), "=SEQUENCE(3)")  // D1 spills D1:D3
	mustSetValue(t, wb, at(0, 2), cell.NewNumber(7))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	// Merge G1:H1 and give the anchor a value.
	if err := wb.MergeCells(0, 0, 6, 0, 7); err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(0, 6), cell.NewNumber(42))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	before := wb.PublishSnapshot()
	beforeD2 := before.CellAt(at(1, 3))
	beforeD3 := before.CellAt(at(2, 3))
	beforeG1 := before.CellAt(at(0, 6))
	beforeSpills := len(wb.spills)
	beforeArrays := len(wb.arrayRects)

	// Paste C1 over spill anchor D1 and over merged anchor G1.
	if err := wb.PasteSpecial(0, 0, 2, 0, 2, at(0, 3), PasteValues); err != nil {
		t.Fatalf("paste over spill anchor: %v", err)
	}
	if got := wb.Get(at(0, 3)); got.Type != cell.TypeNumber || got.Num != 7 {
		t.Fatalf("D1 after paste = %+v", got)
	}
	if _, ok := wb.spills[at(0, 3)]; ok {
		t.Fatal("paste did not clear D1 spill")
	}
	if got := wb.Get(at(1, 3)); got.Type != cell.TypeEmpty {
		t.Fatalf("D2 ghost survived paste: %+v", got)
	}
	if err := wb.PasteSpecial(0, 0, 2, 0, 2, at(0, 6), PasteValues); err != nil {
		t.Fatalf("paste over merged anchor: %v", err)
	}
	if got := wb.Get(at(0, 6)); got.Type != cell.TypeNumber || got.Num != 7 {
		t.Fatalf("G1 after paste = %+v", got)
	}

	if !wb.Undo() {
		t.Fatal("undo merged paste failed")
	}
	if got := wb.Get(at(0, 6)); got != beforeG1 {
		t.Fatalf("G1 after undo = %+v, want %+v", got, beforeG1)
	}
	merged := false
	for _, m := range wb.sheetMeta[0].Merges {
		if m.R1 == 0 && m.C1 == 6 && m.R2 == 0 && m.C2 == 7 {
			merged = true
		}
	}
	if !merged {
		t.Fatalf("merge metadata lost after undo: %+v", wb.sheetMeta[0].Merges)
	}

	if !wb.Undo() {
		t.Fatal("undo spill paste failed")
	}
	undone := wb.PublishSnapshot()
	if got, ok := undone.FormulaText(at(0, 3)); !ok || !strings.HasPrefix(got, "=SEQUENCE") {
		t.Fatalf("D1 formula after undo = %q ok=%v", got, ok)
	}
	if got := undone.CellAt(at(1, 3)); got != beforeD2 {
		t.Fatalf("D2 after undo = %+v, want %+v", got, beforeD2)
	}
	if got := undone.CellAt(at(2, 3)); got != beforeD3 {
		t.Fatalf("D3 after undo = %+v, want %+v", got, beforeD3)
	}
	if len(wb.spills) != beforeSpills || len(wb.arrayRects) != beforeArrays {
		t.Fatalf("spills=%d arrays=%d, want %d/%d", len(wb.spills), len(wb.arrayRects), beforeSpills, beforeArrays)
	}

	if !wb.Redo() {
		t.Fatal("redo spill paste failed")
	}
	if got := wb.Get(at(0, 3)); got.Type != cell.TypeNumber || got.Num != 7 {
		t.Fatalf("D1 after redo = %+v", got)
	}
	if _, ok := wb.spills[at(0, 3)]; ok {
		t.Fatal("spill present after redo")
	}
}

func TestPasteDeltaSparseUndoRecord(t *testing.T) {
	wb := New()
	wb.SetUndoEnabled(false)
	const rows = 50000
	for r := uint32(0); r < rows; r++ {
		mustSetValue(t, wb, at(r, 0), cell.NewNumber(float64(r)))
	}
	wb.ClearHistory()
	wb.SetUndoEnabled(true)

	if err := wb.PasteSpecial(0, 0, 0, rows-1, 0, at(0, 1), PasteValues); err != nil {
		t.Fatalf("large paste: %v", err)
	}
	if _, ok := wb.spills[at(0, 1)]; ok {
		t.Fatal("unexpected spill after paste")
	}
	undo, _ := wb.UndoDepth()
	if undo != 1 {
		t.Fatalf("undo depth = %d, want 1", undo)
	}
	cmd := wb.undoStack[len(wb.undoStack)-1]
	if cmd.preState != nil || cmd.postState != nil {
		t.Fatal("paste recorded a full workbook-state snapshot")
	}
	if cmd.preDelta == nil {
		t.Fatal("paste missing sparse pre delta")
	}
	if got := len(cmd.preDelta.cells); got != 0 || cmd.preDelta.spills != nil || cmd.preDelta.arrays != nil {
		t.Fatalf("empty destination captured %d cells, spills=%v arrays=%v",
			got, cmd.preDelta.spills, cmd.preDelta.arrays)
	}

	if wb.Get(at(rows-1, 1)).Type != cell.TypeNumber || wb.Get(at(rows-1, 1)).Num != float64(rows-1) {
		t.Fatalf("large paste tail = %+v", wb.Get(at(rows-1, 1)))
	}
	if !wb.Undo() {
		t.Fatal("undo large paste failed")
	}
	if got := wb.Get(at(rows-1, 1)); got.Type != cell.TypeEmpty {
		t.Fatalf("B tail survived undo: %+v", got)
	}
	if !wb.Redo() {
		t.Fatal("redo large paste failed")
	}
	if got := wb.Get(at(rows-1, 1)); got.Type != cell.TypeNumber || got.Num != float64(rows-1) {
		t.Fatalf("B tail after redo = %+v", got)
	}

	// Pasting over existing cells only captures those populated cells.
	wb.ClearHistory()
	if err := wb.PasteSpecial(0, 0, 0, 9, 0, at(0, 1), PasteValues); err != nil {
		t.Fatalf("overwrite paste: %v", err)
	}
	cmd = wb.undoStack[len(wb.undoStack)-1]
	if got := len(cmd.preDelta.cells); got != 10 {
		t.Fatalf("overwrite capture = %d cells, want 10", got)
	}
}

func TestPasteColumnWidthsStillUndoable(t *testing.T) {
	wb := New()
	if err := wb.SetSheetMeta(0, SheetMeta{ColWidths: map[uint32]float64{0: 33}}); err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(8))
	wb.ClearHistory()
	if err := wb.PasteSpecial(0, 0, 0, 0, 0, at(0, 2), PasteOptions{Values: true, ColumnWidths: true}); err != nil {
		t.Fatalf("paste with widths: %v", err)
	}
	if got := wb.sheetMeta[0].ColWidths[2]; got != 33 {
		t.Fatalf("pasted column width = %v, want 33", got)
	}
	if !wb.Undo() {
		t.Fatal("undo width paste failed")
	}
	if got := wb.sheetMeta[0].ColWidths[2]; got != 0 {
		t.Fatalf("column width survived undo: %v", got)
	}
	if got := wb.Get(at(0, 2)); got.Type != cell.TypeEmpty {
		t.Fatalf("pasted value survived undo: %+v", got)
	}
	if !wb.Redo() {
		t.Fatal("redo width paste failed")
	}
	if got := wb.sheetMeta[0].ColWidths[2]; got != 33 {
		t.Fatalf("column width after redo = %v, want 33", got)
	}
}
