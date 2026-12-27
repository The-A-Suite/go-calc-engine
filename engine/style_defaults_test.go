package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

func TestColumnRowStyleDefaultsResolution(t *testing.T) {
	wb := New()
	if err := wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(3.14159)); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetColumnStyle(0, 1, 2, CellStyleSpec{Bold: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetRowStyle(0, 1, 1, CellStyleSpec{Italic: true}); err != nil {
		t.Fatal(err)
	}

	// Column default applies to cells without an override.
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 0, 1)); !ok || !got.Bold || got.Italic {
		t.Fatalf("B1 = %+v ok=%v, want bold", got, ok)
	}
	// Row default wins over the column default.
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 1, 1)); !ok || got.Bold || !got.Italic {
		t.Fatalf("B2 = %+v ok=%v, want italic", got, ok)
	}
	// Unstyled cell outside both defaults resolves to nothing.
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 5, 5)); ok {
		t.Fatalf("F6 = %+v, want no style", got)
	}
	// Effective style index matches CellStyle / EffectiveStyle.
	colIdx, _, ok := wb.ColumnStyle(0, 1)
	if !ok || colIdx == 0 {
		t.Fatalf("ColumnStyle = %d ok=%v", colIdx, ok)
	}
	if wb.CellStyle(cell.MakeCoord(0, 0, 1)) != colIdx {
		t.Fatalf("CellStyle(B1) = %d, want %d", wb.CellStyle(cell.MakeCoord(0, 0, 1)), colIdx)
	}
	if wb.EffectiveStyle(cell.MakeCoord(0, 0, 1)) != colIdx {
		t.Fatalf("EffectiveStyle(B1) = %d, want %d", wb.EffectiveStyle(cell.MakeCoord(0, 0, 1)), colIdx)
	}

	// Cell override wins over both defaults.
	override, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 1, 1), CellStyleSpec{Underline: true})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 1, 1)); !ok || got.Bold || got.Italic || !got.Underline {
		t.Fatalf("B2 override = %+v ok=%v, want underline only", got, ok)
	}
	if wb.CellStyle(cell.MakeCoord(0, 1, 1)) != override {
		t.Fatalf("CellStyle(B2) = %d, want %d", wb.CellStyle(cell.MakeCoord(0, 1, 1)), override)
	}

	// Clearing the override exposes the row default again.
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 1, 1), CellStyleSpec{}); err != nil {
		t.Fatal(err)
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 1, 1)); !ok || got.Underline || !got.Italic {
		t.Fatalf("B2 after clear = %+v ok=%v, want row italic", got, ok)
	}

	// Snapshot resolves the same way.
	snap := wb.PublishSnapshot()
	if got, ok := snap.StyleSpecAt(cell.MakeCoord(0, 0, 1)); !ok || !got.Bold {
		t.Fatalf("snapshot B1 = %+v ok=%v", got, ok)
	}
	if got, ok := snap.StyleSpecAt(cell.MakeCoord(0, 1, 1)); !ok || !got.Italic {
		t.Fatalf("snapshot B2 = %+v ok=%v", got, ok)
	}
	if snap.CellStyle(cell.MakeCoord(0, 0, 1)) != colIdx {
		t.Fatalf("snapshot CellStyle(B1) = %d, want %d", snap.CellStyle(cell.MakeCoord(0, 0, 1)), colIdx)
	}
	if _, _, ok := snap.ColumnStyle(0, 1); !ok {
		t.Fatal("snapshot ColumnStyle missing")
	}
	if _, _, ok := snap.RowStyle(0, 1); !ok {
		t.Fatal("snapshot RowStyle missing")
	}

	// Number formats from defaults apply to display.
	if _, err := wb.SetColumnStyle(0, 0, 0, CellStyleSpec{NumberFormat: "0.00"}); err != nil {
		t.Fatal(err)
	}
	res, err := wb.Display(cell.MakeCoord(0, 0, 0))
	if err != nil || res.Text != "3.14" {
		t.Fatalf("Display(A1) = %+v err=%v, want 3.14", res, err)
	}
	if res, err := wb.PublishSnapshot().Display(cell.MakeCoord(0, 0, 0)); err != nil || res.Text != "3.14" {
		t.Fatalf("snapshot Display(A1) = %+v err=%v, want 3.14", res, err)
	}

	// Blank cells inside a styled default are returned by ViewportCells.
	cells, err := wb.PublishSnapshot().ViewportCells(0, 0, 1, 0, 1, format.DisplayOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(cells) != 1 || cells[0].Col != 1 || cells[0].Display != "" {
		t.Fatalf("viewport = %+v, want the styled blank B1 cell", cells)
	}

	// Merged cells keep anchor semantics: a style set on a covered cell lands
	// on the anchor, overriding the column default there.
	if err := wb.MergeCells(0, 6, 1, 6, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 6, 2), CellStyleSpec{Underline: true}); err != nil {
		t.Fatal(err)
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 6, 1)); !ok || got.Bold || !got.Underline {
		t.Fatalf("merged anchor = %+v ok=%v, want underline override", got, ok)
	}
}

func TestColumnRowStyleDefaultsUndoAndValidation(t *testing.T) {
	wb := New()
	undoBefore, _ := wb.UndoDepth()

	// SetColumnStyle: one publish/undo record, returns the column count.
	cols, err := wb.SetColumnStyle(0, 1, 3, CellStyleSpec{Bold: true})
	if err != nil {
		t.Fatalf("SetColumnStyle: %v", err)
	}
	if cols != 3 {
		t.Fatalf("SetColumnStyle count = %d, want 3", cols)
	}
	if d, _ := wb.UndoDepth(); d != undoBefore+1 {
		t.Fatalf("undo depth = %d, want %d", d, undoBefore+1)
	}
	colIdx, spec, ok := wb.ColumnStyle(0, 2)
	if !ok || !spec.Bold || colIdx == 0 {
		t.Fatalf("ColumnStyle = %d %+v ok=%v", colIdx, spec, ok)
	}
	if got := wb.ColumnStyles(0); len(got) != 3 || got[1] != colIdx || got[3] != colIdx {
		t.Fatalf("ColumnStyles = %+v", got)
	}
	// Returned map is a copy.
	got := wb.ColumnStyles(0)
	got[1] = 999
	if idx, _, _ := wb.ColumnStyle(0, 1); idx != colIdx {
		t.Fatalf("mutating ColumnStyles changed workbook: %d", idx)
	}

	// Undo clears the defaults; redo restores them.
	if !wb.Undo() {
		t.Fatal("undo failed")
	}
	if _, _, ok := wb.ColumnStyle(0, 2); ok {
		t.Fatal("column default survived undo")
	}
	if !wb.Redo() {
		t.Fatal("redo failed")
	}
	if _, spec, ok := wb.ColumnStyle(0, 2); !ok || !spec.Bold {
		t.Fatalf("column default after redo = %+v ok=%v", spec, ok)
	}
	// Equal specs share a style index with authored cell styles.
	cellIdx, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 10, 10), CellStyleSpec{Bold: true})
	if err != nil {
		t.Fatal(err)
	}
	if colIdx != cellIdx {
		t.Fatalf("equal spec allocated %d and %d", colIdx, cellIdx)
	}

	// Zero spec clears.
	if _, err := wb.SetColumnStyle(0, 2, 2, CellStyleSpec{}); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := wb.ColumnStyle(0, 2); ok {
		t.Fatal("zero spec did not clear column default")
	}
	if _, _, ok := wb.ColumnStyle(0, 1); !ok {
		t.Fatal("zero spec cleared neighbor column")
	}

	// SetRowStyle dedupes equal specs and clears with zero.
	rows, err := wb.SetRowStyle(0, 4, 5, CellStyleSpec{Bold: true})
	if err != nil || rows != 2 {
		t.Fatalf("SetRowStyle = %d err=%v, want 2", rows, err)
	}
	rowIdx, _, ok := wb.RowStyle(0, 5)
	if !ok || rowIdx != colIdx {
		t.Fatalf("row style index = %d ok=%v, want shared %d", rowIdx, ok, colIdx)
	}
	if got := wb.RowStyles(0); len(got) != 2 {
		t.Fatalf("RowStyles = %+v", got)
	}
	if _, err := wb.SetRowStyle(0, 4, 5, CellStyleSpec{}); err != nil {
		t.Fatal(err)
	}
	if len(wb.RowStyles(0)) != 0 {
		t.Fatal("zero spec did not clear row defaults")
	}

	// Invalid spec rejected atomically with no undo record.
	undoBefore, _ = wb.UndoDepth()
	if _, err := wb.SetColumnStyle(0, 0, 0, CellStyleSpec{FontColor: "nope"}); err == nil {
		t.Fatal("invalid column style accepted")
	}
	if _, err := wb.SetRowStyle(0, 0, 0, CellStyleSpec{HAlign: "diagonal"}); err == nil {
		t.Fatal("invalid row style accepted")
	}
	if _, _, ok := wb.ColumnStyle(0, 0); ok {
		t.Fatal("invalid spec changed column default")
	}
	if d, _ := wb.UndoDepth(); d != undoBefore {
		t.Fatalf("undo depth changed on invalid defaults: %d → %d", undoBefore, d)
	}

	// Out-of-bounds rejected.
	if _, err := wb.SetColumnStyle(0, 0, cell.MaxCols, CellStyleSpec{Bold: true}); err == nil {
		t.Fatal("out-of-bounds column accepted")
	}
	if _, err := wb.SetRowStyle(0, 0, cell.MaxRows, CellStyleSpec{Bold: true}); err == nil {
		t.Fatal("out-of-bounds row accepted")
	}

	// Invalid style index rejected for bulk index setters.
	if err := wb.SetColumnStyleIndices(0, map[uint32]uint32{7: 9999}); err == nil {
		t.Fatal("unknown style index accepted")
	}

	// Protected range rejects defaults touching it atomically.
	if _, err := wb.SetProtectedRange(ProtectedRange{Sheet: 0, R1: 3, C1: 0, R2: 3, C2: 0}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetColumnStyle(0, 0, 0, CellStyleSpec{Italic: true}); err != ErrRangeProtected {
		t.Fatalf("protected column err = %v, want ErrRangeProtected", err)
	}
	if _, _, ok := wb.ColumnStyle(0, 0); ok {
		t.Fatal("protected column default was applied")
	}
	if _, err := wb.SetRowStyle(0, 3, 3, CellStyleSpec{Italic: true}); err != ErrRangeProtected {
		t.Fatalf("protected row err = %v, want ErrRangeProtected", err)
	}

	// Sheet protection without FormatCells rejects default style edits.
	if err := wb.SetSheetProtectionOptions(0, nil); err != nil {
		t.Fatal(err)
	}
	meta := wb.SheetMeta(0)
	meta.Protected = true
	if err := wb.SetSheetMeta(0, meta); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetColumnStyle(0, 9, 9, CellStyleSpec{Bold: true}); err != ErrSheetProtected {
		t.Fatalf("protected sheet err = %v, want ErrSheetProtected", err)
	}
}

func TestColumnRowStyleBulkSettersAndProtectionResolution(t *testing.T) {
	wb := New()
	styles := map[uint32]CellStyleSpec{
		2: {Bold: true},
		4: {Unlocked: true},
		6: {},
	}
	if err := wb.SetColumnStyleSpecs(0, styles); err != nil {
		t.Fatalf("SetColumnStyleSpecs: %v", err)
	}
	if len(wb.ColumnStyles(0)) != 2 {
		t.Fatalf("ColumnStyles = %+v", wb.ColumnStyles(0))
	}
	if err := wb.SetRowStyleSpecs(0, map[uint32]CellStyleSpec{3: {Unlocked: true, Hidden: true}}); err != nil {
		t.Fatalf("SetRowStyleSpecs: %v", err)
	}
	// Unlocked column default marks cells editable; row default wins.
	c := cell.MakeCoord(0, 0, 4)
	if wb.CellLocked(c) {
		t.Fatal("column default Unlocked did not unlock cell")
	}
	if wb.PublishSnapshot().CellLocked(c) {
		t.Fatal("snapshot column default Unlocked did not unlock cell")
	}
	rowCell := cell.MakeCoord(0, 3, 2)
	if wb.CellLocked(rowCell) {
		t.Fatal("row default Unlocked did not unlock cell")
	}
	if !wb.FormulaHidden(rowCell) || !wb.PublishSnapshot().FormulaHidden(rowCell) {
		t.Fatal("row default Hidden not reflected")
	}
	// A locked override on an unlocked column locks the cell again.
	if _, err := wb.SetCellStyleSpec(c, CellStyleSpec{}); err != nil {
		t.Fatal(err)
	}

	// Imported-index bulk setter preserves indices without new specs.
	wb.SetStyles(nil, []string{"", "0.00"})
	if err := wb.SetColumnStyleIndices(0, map[uint32]uint32{7: 1, 8: 0}); err != nil {
		t.Fatalf("SetColumnStyleIndices: %v", err)
	}
	if idx, _, ok := wb.ColumnStyle(0, 7); !ok || idx != 1 {
		t.Fatalf("imported column style = %d ok=%v, want 1", idx, ok)
	}
	if err := wb.SetRowStyleIndices(0, map[uint32]uint32{9: 1}); err != nil {
		t.Fatalf("SetRowStyleIndices: %v", err)
	}
	if idx, _, ok := wb.RowStyle(0, 9); !ok || idx != 1 {
		t.Fatalf("imported row style = %d ok=%v, want 1", idx, ok)
	}
}

func TestColumnRowStyleSheetAndStructuralOps(t *testing.T) {
	wb := New()
	if _, err := wb.SetColumnStyle(0, 1, 1, CellStyleSpec{Bold: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetRowStyle(0, 5, 5, CellStyleSpec{Italic: true}); err != nil {
		t.Fatal(err)
	}

	// Inserting a column shifts column defaults right; inserting rows shifts row defaults down.
	if err := wb.InsertCols(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := wb.ColumnStyle(0, 2); !ok {
		t.Fatal("column default did not shift right after InsertCols")
	}
	if _, _, ok := wb.ColumnStyle(0, 1); ok {
		t.Fatal("stale column default after InsertCols")
	}
	if err := wb.InsertRows(0, 0, 2); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := wb.RowStyle(0, 7); !ok {
		t.Fatal("row default did not shift down after InsertRows")
	}
	// Deleting the column removes its default.
	if err := wb.DeleteCols(0, 2, 1); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := wb.ColumnStyle(0, 2); ok {
		t.Fatal("column default survived DeleteCols")
	}

	// DuplicateSheet copies defaults; DeleteSheet drops them and shifts sheet indices.
	if _, err := wb.SetColumnStyle(0, 4, 4, CellStyleSpec{Bold: true}); err != nil {
		t.Fatal(err)
	}
	newID, err := wb.DuplicateSheet(0, "Copy")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := wb.ColumnStyle(newID, 4); !ok {
		t.Fatal("DuplicateSheet did not copy column default")
	}
	if _, _, ok := wb.RowStyle(newID, 7); !ok {
		t.Fatal("DuplicateSheet did not copy row default")
	}
	if err := wb.DeleteSheet(0); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := wb.ColumnStyle(0, 4); !ok {
		t.Fatal("DeleteSheet did not shift column defaults to the new sheet index")
	}
}

func TestColumnRowStyleClearFormats(t *testing.T) {
	wb := New()
	if _, err := wb.SetColumnStyle(0, 1, 1, CellStyleSpec{Bold: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetColumnStyle(0, 2, 2, CellStyleSpec{Italic: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetRowStyle(0, 5, 5, CellStyleSpec{Underline: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetRowStyle(0, 9, 9, CellStyleSpec{Underline: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 5, 1), CellStyleSpec{FillColor: "#FF0000"}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 5, 3), CellStyleSpec{FillColor: "#00FF00"}); err != nil {
		t.Fatal(err)
	}
	undoBefore, _ := wb.UndoDepth()
	if err := wb.ClearFormats(0, 4, 1, 5, 1); err != nil {
		t.Fatalf("ClearFormats: %v", err)
	}
	if d, _ := wb.UndoDepth(); d != undoBefore+1 {
		t.Fatalf("undo depth = %d, want %d", d, undoBefore+1)
	}
	if _, _, ok := wb.ColumnStyle(0, 1); ok {
		t.Fatal("ClearFormats did not clear intersecting column default")
	}
	if _, _, ok := wb.ColumnStyle(0, 2); !ok {
		t.Fatal("ClearFormats cleared non-intersecting column default")
	}
	if _, _, ok := wb.RowStyle(0, 5); ok {
		t.Fatal("ClearFormats did not clear intersecting row default")
	}
	if _, _, ok := wb.RowStyle(0, 9); !ok {
		t.Fatal("ClearFormats cleared non-intersecting row default")
	}
	if _, ok := wb.StyleSpecAt(cell.MakeCoord(0, 5, 1)); ok {
		t.Fatal("ClearFormats left per-cell style in rectangle")
	}
	if _, ok := wb.StyleSpecAt(cell.MakeCoord(0, 5, 3)); !ok {
		t.Fatal("ClearFormats cleared per-cell style outside rectangle")
	}
	// Undo restores both defaults and the cleared cell style.
	if !wb.Undo() {
		t.Fatal("undo failed")
	}
	if _, spec, ok := wb.ColumnStyle(0, 1); !ok || !spec.Bold {
		t.Fatalf("column default after undo = %+v ok=%v", spec, ok)
	}
	if _, spec, ok := wb.RowStyle(0, 5); !ok || !spec.Underline {
		t.Fatalf("row default after undo = %+v ok=%v", spec, ok)
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 5, 1)); !ok || got.FillColor != "#FF0000" {
		t.Fatalf("cell style after undo = %+v ok=%v", got, ok)
	}
}

func TestColumnRowStyleCalcBinRoundTrip(t *testing.T) {
	wb := New()
	if _, err := wb.SetColumnStyle(0, 1, 2, CellStyleSpec{Bold: true, NumberFormat: "0.00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetRowStyle(0, 3, 3, CellStyleSpec{Italic: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 3, 1), CellStyleSpec{Underline: true}); err != nil {
		t.Fatal(err)
	}
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, spec, ok := reloaded.ColumnStyle(0, 2); !ok || !spec.Bold || spec.NumberFormat != "0.00" {
		t.Fatalf("reloaded column style = %+v ok=%v", spec, ok)
	}
	if _, spec, ok := reloaded.RowStyle(0, 3); !ok || !spec.Italic {
		t.Fatalf("reloaded row style = %+v ok=%v", spec, ok)
	}
	if got, ok := reloaded.StyleSpecAt(cell.MakeCoord(0, 0, 1)); !ok || !got.Bold {
		t.Fatalf("reloaded default resolution = %+v ok=%v", got, ok)
	}
	if got, ok := reloaded.StyleSpecAt(cell.MakeCoord(0, 3, 1)); !ok || got.Bold || got.Italic || !got.Underline {
		t.Fatalf("reloaded override resolution = %+v ok=%v, want underline only", got, ok)
	}
	if got, ok := reloaded.PublishSnapshot().StyleSpecAt(cell.MakeCoord(0, 3, 1)); !ok || !got.Underline {
		t.Fatalf("reloaded snapshot override = %+v ok=%v", got, ok)
	}
}

func BenchmarkSetColumnStyleDefault500K(b *testing.B) {
	wb := New()
	for r := uint32(0); r < 500_000; r++ {
		_ = wb.SetValue(cell.MakeCoord(0, r, 0), cell.NewNumber(float64(r)))
	}
	spec := CellStyleSpec{Bold: true}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := wb.SetColumnStyle(0, 0, 0, spec); err != nil {
			b.Fatal(err)
		}
	}
}
