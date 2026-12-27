package engine

import (
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func cloneCellStyles(m map[cell.Coord]uint32) map[cell.Coord]uint32 {
	out := make(map[cell.Coord]uint32, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func TestStyleDeltaUndoExactness(t *testing.T) {
	wb := New()
	boldIdx, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 0, 0), CellStyleSpec{Bold: true})
	if err != nil {
		t.Fatal(err)
	}
	italicIdx, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 1, 0), CellStyleSpec{Italic: true})
	if err != nil {
		t.Fatal(err)
	}
	wb.ClearHistory()
	before := wb.PublishSnapshot()
	beforeCells := cloneCellStyles(before.CellStyles)
	beforeSpecs := cloneStyleSpecs(before.StyleSpecs)

	applied, err := wb.SetCellStyleSpecRect(0, 0, 0, 1, 1, func(coord cell.Coord, existing CellStyleSpec) CellStyleSpec {
		if coord.Row() == 1 && coord.Col() == 1 {
			return CellStyleSpec{}
		}
		existing.FillColor = "#FFEE00"
		return existing
	})
	if err != nil || applied != 4 {
		t.Fatalf("SetCellStyleSpecRect = %d err=%v", applied, err)
	}
	after := wb.PublishSnapshot()
	afterCells := cloneCellStyles(after.CellStyles)
	afterSpecs := cloneStyleSpecs(after.StyleSpecs)
	if len(afterSpecs) <= len(beforeSpecs) {
		t.Fatalf("rect did not allocate new style specs: before=%d after=%d", len(beforeSpecs), len(afterSpecs))
	}
	if afterCells[cell.MakeCoord(0, 0, 0)] == boldIdx || afterCells[cell.MakeCoord(0, 1, 0)] == italicIdx {
		t.Fatal("styled cells did not get new style indices")
	}

	// Undo removes newly allocated specs and restores exact cell overrides.
	if !wb.Undo() {
		t.Fatal("undo failed")
	}
	undone := wb.PublishSnapshot()
	if !reflect.DeepEqual(undone.CellStyles, beforeCells) {
		t.Fatalf("cell styles after undo = %+v, want %+v", undone.CellStyles, beforeCells)
	}
	if !reflect.DeepEqual(undone.StyleSpecs, beforeSpecs) {
		t.Fatalf("style specs after undo = %+v, want %+v", undone.StyleSpecs, beforeSpecs)
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 0, 0)); !ok || !got.Bold || got.FillColor != "" {
		t.Fatalf("A1 after undo = %+v ok=%v", got, ok)
	}

	// Redo restores the same indices and specs.
	if !wb.Redo() {
		t.Fatal("redo failed")
	}
	redone := wb.PublishSnapshot()
	if !reflect.DeepEqual(redone.CellStyles, afterCells) {
		t.Fatalf("cell styles after redo = %+v, want %+v", redone.CellStyles, afterCells)
	}
	if !reflect.DeepEqual(redone.StyleSpecs, afterSpecs) {
		t.Fatalf("style specs after redo = %+v, want %+v", redone.StyleSpecs, afterSpecs)
	}

	// After undoing again, a new edit reuses the freed index with the correct spec.
	if !wb.Undo() {
		t.Fatal("second undo failed")
	}
	reused, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 5, 0), CellStyleSpec{Bold: true, FillColor: "#FFEE00"})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := wb.StyleSpec(reused); !ok || !got.Bold || got.FillColor != "#FFEE00" {
		t.Fatalf("reused style %d = %+v ok=%v", reused, got, ok)
	}

	// Single-cell SetCellStyleSpec undo/redo removes and restores new specs too.
	idx, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 6, 0), CellStyleSpec{Underline: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := wb.StyleSpec(idx); !ok {
		t.Fatalf("style %d missing after edit", idx)
	}
	if !wb.Undo() {
		t.Fatal("undo single style failed")
	}
	if _, ok := wb.StyleSpec(idx); ok {
		t.Fatalf("style %d survived single-cell undo", idx)
	}
	if _, ok := wb.StyleSpecAt(cell.MakeCoord(0, 6, 0)); ok {
		t.Fatal("single-cell style survived undo")
	}
	if !wb.Redo() {
		t.Fatal("redo single style failed")
	}
	if got, ok := wb.StyleSpec(idx); !ok || !got.Underline {
		t.Fatalf("style %d after redo = %+v ok=%v", idx, got, ok)
	}
}

func TestClearFormatsDeltaUndoExactness(t *testing.T) {
	wb := New()
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 0, 0), CellStyleSpec{Bold: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 0, 1), CellStyleSpec{Italic: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetColumnStyle(0, 1, 1, CellStyleSpec{Underline: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetRowStyle(0, 0, 0, CellStyleSpec{Strike: true}); err != nil {
		t.Fatal(err)
	}
	wb.ClearHistory()
	before := wb.PublishSnapshot()
	beforeCells := cloneCellStyles(before.CellStyles)
	beforeCols := cloneSheetStyleMap(before.ColStyles)
	beforeRows := cloneSheetStyleMap(before.RowStyles)

	if err := wb.ClearFormats(0, 0, 0, 0, 1); err != nil {
		t.Fatalf("ClearFormats: %v", err)
	}
	if d, _ := wb.UndoDepth(); d != 1 {
		t.Fatalf("undo depth = %d, want 1", d)
	}
	if len(wb.PublishSnapshot().CellStyles) != 0 || len(wb.ColumnStyles(0)) != 0 || len(wb.RowStyles(0)) != 0 {
		t.Fatal("ClearFormats left styles behind")
	}
	// A no-op clear records no undo command.
	if err := wb.ClearFormats(0, 0, 0, 0, 1); err != nil {
		t.Fatal(err)
	}
	if d, _ := wb.UndoDepth(); d != 1 {
		t.Fatalf("no-op ClearFormats changed undo depth: %d", d)
	}

	if !wb.Undo() {
		t.Fatal("undo failed")
	}
	undone := wb.PublishSnapshot()
	if !reflect.DeepEqual(undone.CellStyles, beforeCells) ||
		!reflect.DeepEqual(undone.ColStyles, beforeCols) ||
		!reflect.DeepEqual(undone.RowStyles, beforeRows) {
		t.Fatalf("state after ClearFormats undo = cells %+v cols %+v rows %+v",
			undone.CellStyles, undone.ColStyles, undone.RowStyles)
	}
	if !wb.Redo() {
		t.Fatal("redo failed")
	}
	if len(wb.PublishSnapshot().CellStyles) != 0 || len(wb.ColumnStyles(0)) != 0 || len(wb.RowStyles(0)) != 0 {
		t.Fatal("redo did not re-clear formats")
	}
	// Undo again after redo still restores everything.
	if !wb.Undo() {
		t.Fatal("second undo failed")
	}
	if !reflect.DeepEqual(wb.PublishSnapshot().CellStyles, beforeCells) {
		t.Fatalf("cell styles after second undo = %+v, want %+v", wb.PublishSnapshot().CellStyles, beforeCells)
	}
}

func TestClearContentsDeltaUndo(t *testing.T) {
	wb := New()
	str := wb.Intern("keep me")
	if err := wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewString(str)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(cell.MakeCoord(0, 1, 0), cell.NewNumber(12.5)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(cell.MakeCoord(0, 2, 0), "=A2*2"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(cell.MakeCoord(0, 0, 1), "=SEQUENCE(1,3)"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(cell.MakeCoord(0, 5, 3), "=A2*3"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wb.ClearHistory()
	before := wb.PublishSnapshot()
	if beforeSpill := before.CellAt(cell.MakeCoord(0, 0, 2)); beforeSpill.Type != cell.TypeNumber || beforeSpill.Num != 2 {
		t.Fatalf("spill C1 = %+v, want 2", beforeSpill)
	}
	if beforeSpill := before.CellAt(cell.MakeCoord(0, 0, 3)); beforeSpill.Type != cell.TypeNumber || beforeSpill.Num != 3 {
		t.Fatalf("spill D1 = %+v, want 3", beforeSpill)
	}
	if _, ok := before.Spills[cell.MakeCoord(0, 0, 1)]; !ok {
		t.Fatal("missing spill record before clear")
	}
	before = nil

	if err := wb.ClearContents(0, 0, 0, 2, 1); err != nil {
		t.Fatalf("ClearContents: %v", err)
	}
	if d, _ := wb.UndoDepth(); d != 1 {
		t.Fatalf("undo depth = %d, want 1", d)
	}
	snap := wb.PublishSnapshot()
	if snap.CellAt(cell.MakeCoord(0, 0, 0)).Type != cell.TypeEmpty ||
		snap.CellAt(cell.MakeCoord(0, 1, 0)).Type != cell.TypeEmpty ||
		snap.CellAt(cell.MakeCoord(0, 2, 0)).Type != cell.TypeEmpty {
		t.Fatal("ClearContents left cell values behind")
	}
	if _, ok := snap.FormulaText(cell.MakeCoord(0, 2, 0)); ok {
		t.Fatal("ClearContents left a formula behind")
	}
	if _, ok := snap.FormulaText(cell.MakeCoord(0, 0, 1)); ok {
		t.Fatal("ClearContents left the spill anchor formula behind")
	}
	if _, ok := snap.Spills[cell.MakeCoord(0, 0, 1)]; ok {
		t.Fatal("ClearContents left the spill record behind")
	}
	if snap.CellAt(cell.MakeCoord(0, 0, 2)).Type != cell.TypeEmpty {
		t.Fatal("ClearContents left a spill ghost behind")
	}
	if got := snap.CellAt(cell.MakeCoord(0, 5, 3)); got.Type != cell.TypeNumber || got.Num != 0 {
		t.Fatalf("dependent D6 after clear = %+v, want 0", got)
	}
	snap = nil
	runtime.GC()

	// Sweeping the interner while cleared must keep the undo record's strings live.
	wb.SweepInterner()

	if !wb.Undo() {
		t.Fatal("undo failed")
	}
	undone := wb.PublishSnapshot()
	if got := undone.CellAt(cell.MakeCoord(0, 0, 0)); got.Type != cell.TypeString || wb.String(got.Handle) != "keep me" {
		t.Fatalf("A1 after undo = %+v %q", got, wb.String(got.Handle))
	}
	if got := undone.CellAt(cell.MakeCoord(0, 1, 0)); got.Type != cell.TypeNumber || got.Num != 12.5 {
		t.Fatalf("A2 after undo = %+v", got)
	}
	if txt, ok := undone.FormulaText(cell.MakeCoord(0, 2, 0)); !ok || txt != "=A2*2" {
		t.Fatalf("A3 formula after undo = %q ok=%v", txt, ok)
	}
	if got := undone.CellAt(cell.MakeCoord(0, 2, 0)); got.Type != cell.TypeNumber || got.Num != 25 {
		t.Fatalf("A3 value after undo = %+v, want 25", got)
	}
	if txt, ok := undone.FormulaText(cell.MakeCoord(0, 0, 1)); !ok || txt != "=SEQUENCE(1,3)" {
		t.Fatalf("B1 formula after undo = %q ok=%v", txt, ok)
	}
	if _, ok := undone.Spills[cell.MakeCoord(0, 0, 1)]; !ok {
		t.Fatal("spill record missing after undo")
	}
	if got := undone.CellAt(cell.MakeCoord(0, 0, 2)); got.Type != cell.TypeNumber || got.Num != 2 {
		t.Fatalf("C1 spill value after undo = %+v, want 2", got)
	}
	if got := undone.CellAt(cell.MakeCoord(0, 5, 3)); got.Type != cell.TypeNumber || got.Num != 37.5 {
		t.Fatalf("D6 value after undo = %+v, want 37.5", got)
	}

	// Redo clears everything again.
	if !wb.Redo() {
		t.Fatal("redo failed")
	}
	redone := wb.PublishSnapshot()
	if redone.CellAt(cell.MakeCoord(0, 0, 0)).Type != cell.TypeEmpty ||
		redone.CellAt(cell.MakeCoord(0, 1, 0)).Type != cell.TypeEmpty {
		t.Fatal("redo did not re-clear values")
	}
	if _, ok := redone.FormulaText(cell.MakeCoord(0, 2, 0)); ok {
		t.Fatal("redo did not re-clear formula A3")
	}
	if _, ok := redone.Spills[cell.MakeCoord(0, 0, 1)]; ok {
		t.Fatal("redo did not re-clear spill record")
	}
	if redone.CellAt(cell.MakeCoord(0, 0, 2)).Type != cell.TypeEmpty {
		t.Fatal("redo did not clear spill ghost")
	}
	if got := redone.CellAt(cell.MakeCoord(0, 5, 3)); got.Type != cell.TypeNumber || got.Num != 0 {
		t.Fatalf("dependent D6 after redo = %+v, want 0", got)
	}
	// Undo again after redo.
	if !wb.Undo() {
		t.Fatal("second undo failed")
	}
	if got := wb.PublishSnapshot().CellAt(cell.MakeCoord(0, 0, 0)); got.Type != cell.TypeString {
		t.Fatalf("A1 after second undo = %+v", got)
	}
}

func TestStyleDeltaHistoryWindowAndGroups(t *testing.T) {
	wb := New()
	wb.SetUndoDepthLimit(3)
	for i := 0; i < 5; i++ {
		format := "0." + strings.Repeat("0", i+1)
		if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, uint32(i), 0), CellStyleSpec{NumberFormat: format}); err != nil {
			t.Fatal(err)
		}
	}
	if undo, _ := wb.UndoDepth(); undo != 3 {
		t.Fatalf("undo depth = %d, want 3 (limit)", undo)
	}
	for i := 0; i < 3; i++ {
		if !wb.Undo() {
			t.Fatalf("undo %d failed", i)
		}
	}
	for _, row := range []uint32{0, 1} {
		if _, ok := wb.StyleSpecAt(cell.MakeCoord(0, row, 0)); !ok {
			t.Fatalf("trimmed edit row %d was undone", row)
		}
	}
	for _, row := range []uint32{2, 3, 4} {
		if _, ok := wb.StyleSpecAt(cell.MakeCoord(0, row, 0)); ok {
			t.Fatalf("kept edit row %d was not undone", row)
		}
	}
	// New edit truncates the redo tail.
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 9, 0), CellStyleSpec{Bold: true}); err != nil {
		t.Fatal(err)
	}
	if _, redo := wb.UndoDepth(); redo != 0 {
		t.Fatalf("redo depth = %d after new edit, want 0", redo)
	}

	// Undo groups still coalesce delta commands into one full-state command.
	groupWB := New()
	if err := groupWB.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(7)); err != nil {
		t.Fatal(err)
	}
	groupWB.ClearHistory()
	groupWB.BeginUndoGroup("combo")
	if _, err := groupWB.SetCellStyleSpecRect(0, 0, 0, 0, 1, func(_ cell.Coord, _ CellStyleSpec) CellStyleSpec {
		return CellStyleSpec{Bold: true}
	}); err != nil {
		t.Fatal(err)
	}
	if err := groupWB.ClearContents(0, 0, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if !groupWB.EndUndoGroup() {
		t.Fatal("EndUndoGroup reported no command")
	}
	if undo, _ := groupWB.UndoDepth(); undo != 1 {
		t.Fatalf("undo depth after group = %d, want 1", undo)
	}
	if got := groupWB.Get(cell.MakeCoord(0, 0, 0)); got.Type != cell.TypeEmpty {
		t.Fatalf("A1 after group = %+v, want empty", got)
	}
	if !groupWB.Undo() {
		t.Fatal("group undo failed")
	}
	if got := groupWB.Get(cell.MakeCoord(0, 0, 0)); got.Type != cell.TypeNumber || got.Num != 7 {
		t.Fatalf("A1 after group undo = %+v, want 7", got)
	}
	if _, ok := groupWB.StyleSpecAt(cell.MakeCoord(0, 0, 1)); ok {
		t.Fatal("group undo left style")
	}
	if !groupWB.Redo() {
		t.Fatal("group redo failed")
	}
	if got := groupWB.Get(cell.MakeCoord(0, 0, 0)); got.Type != cell.TypeEmpty {
		t.Fatal("group redo did not re-clear A1")
	}
	if got, ok := groupWB.StyleSpecAt(cell.MakeCoord(0, 0, 1)); !ok || !got.Bold {
		t.Fatalf("group redo style = %+v ok=%v", got, ok)
	}
}

func TestStyleDeltaInterleavedEdits(t *testing.T) {
	wb := New()
	if err := wb.SetValue(cell.MakeCoord(0, 5, 5), cell.NewNumber(1)); err != nil {
		t.Fatal(err)
	}
	wb.ClearHistory()
	style := CellStyleSpec{Italic: true}
	if _, err := wb.SetCellStyleSpecRect(0, 0, 0, 0, 0, func(_ cell.Coord, _ CellStyleSpec) CellStyleSpec { return style }); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(cell.MakeCoord(0, 5, 5), cell.NewNumber(2)); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 0, 0), CellStyleSpec{Bold: true}); err != nil {
		t.Fatal(err)
	}
	// Undo style override → rect italic; undo value → 1; undo rect → no style.
	if !wb.Undo() || !wb.Undo() || !wb.Undo() {
		t.Fatal("interleaved undo failed")
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 0, 0)); ok {
		t.Fatalf("A1 style after 3 undos = %+v", got)
	}
	if got := wb.Get(cell.MakeCoord(0, 5, 5)); got.Num != 1 {
		t.Fatalf("F6 after 3 undos = %+v, want 1", got)
	}
	// Redo all three.
	if !wb.Redo() || !wb.Redo() || !wb.Redo() {
		t.Fatal("interleaved redo failed")
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 0, 0)); !ok || !got.Bold || got.Italic {
		t.Fatalf("A1 after 3 redos = %+v ok=%v, want bold", got, ok)
	}
	if got := wb.Get(cell.MakeCoord(0, 5, 5)); got.Num != 2 {
		t.Fatalf("F6 after 3 redos = %+v, want 2", got)
	}
	// Undo two, branch with a clear-formats edit.
	if !wb.Undo() || !wb.Undo() {
		t.Fatal("interleaved undo 2 failed")
	}
	if err := wb.ClearFormats(0, 0, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, ok := wb.StyleSpecAt(cell.MakeCoord(0, 0, 0)); ok {
		t.Fatal("A1 style survived ClearFormats")
	}
	if got := wb.Get(cell.MakeCoord(0, 5, 5)); got.Num != 1 {
		t.Fatalf("F6 after branch = %+v, want 1", got)
	}
	if _, redo := wb.UndoDepth(); redo != 0 {
		t.Fatalf("redo depth = %d after branch, want 0", redo)
	}
	if !wb.Undo() {
		t.Fatal("undo branch failed")
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 0, 0)); !ok || !got.Italic {
		t.Fatalf("A1 after undoing branch = %+v ok=%v, want italic", got, ok)
	}
}
