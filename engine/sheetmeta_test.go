package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestSheetMetaAPI(t *testing.T) {
	wb := New()
	err := wb.SetSheetMeta(0, SheetMeta{
		Merges:     []MergeRange{{R1: 1, C1: 1, R2: 0, C2: 0}},
		ColWidths:  map[uint32]float64{2: 20},
		RowHeights: map[uint32]float64{1: 30},
		FreezeRows: 1,
		FreezeCols: 2,
	})
	if err != nil {
		t.Fatalf("SetSheetMeta: %v", err)
	}

	merges := wb.Merges(0)
	if len(merges) != 1 || merges[0] != (MergeRange{R1: 0, C1: 0, R2: 1, C2: 1}) {
		t.Errorf("Merges() = %+v", merges)
	}
	if w, ok := wb.ColumnWidth(0, 2); !ok || w != 20 {
		t.Errorf("ColumnWidth = (%v,%v)", w, ok)
	}
	if h, ok := wb.RowHeight(0, 1); !ok || h != 30 {
		t.Errorf("RowHeight = (%v,%v)", h, ok)
	}
	if rows, cols := wb.Freeze(0); rows != 1 || cols != 2 {
		t.Errorf("Freeze = (%d,%d)", rows, cols)
	}

	snap := wb.PublishSnapshot()
	if w, ok := snap.ColumnWidth(0, 2); !ok || w != 20 {
		t.Errorf("snapshot ColumnWidth = (%v,%v)", w, ok)
	}
	if rows, cols := snap.Freeze(0); rows != 1 || cols != 2 {
		t.Errorf("snapshot Freeze = (%d,%d)", rows, cols)
	}

	if err := wb.SetSheetMeta(0, SheetMeta{ColWidths: map[uint32]float64{cell.MaxCols: 10}}); err == nil {
		t.Error("out-of-range column should fail")
	}
	if err := wb.SetSheetMeta(0, SheetMeta{RowHeights: map[uint32]float64{1: 0}}); err == nil {
		t.Error("zero row height should fail")
	}
	if err := wb.SetSheetMeta(9, SheetMeta{}); err == nil {
		t.Error("missing sheet should fail")
	}
}

func TestSetSheetMetaUndoRedoAndTabColor(t *testing.T) {
	wb := New()
	if err := wb.SetSheetMeta(0, SheetMeta{ColWidths: map[uint32]float64{0: 18}, TabColor: "#1b4d3e"}); err != nil {
		t.Fatal(err)
	}
	meta := wb.SheetMeta(0)
	if meta.TabColor != "#1B4D3E" || meta.ColWidths[0] != 18 {
		t.Fatalf("meta = %+v", meta)
	}
	if err := wb.SetSheetMeta(0, SheetMeta{TabColor: "not-a-color"}); err == nil {
		t.Fatal("invalid tab color accepted")
	}
	if err := wb.SetSheetMeta(0, SheetMeta{}); err != nil {
		t.Fatal(err)
	}
	if got := wb.SheetMeta(0); got.TabColor != "" || len(got.ColWidths) != 0 {
		t.Fatalf("cleared meta = %+v", got)
	}
	if wb.LastCommand() != "SetSheetMeta" {
		t.Fatalf("last command = %q", wb.LastCommand())
	}
	if !wb.Undo() {
		t.Fatal("undo SetSheetMeta failed")
	}
	restored := wb.SheetMeta(0)
	if restored.TabColor != "#1B4D3E" || restored.ColWidths[0] != 18 {
		t.Fatalf("after undo meta = %+v", restored)
	}
	if !wb.Redo() {
		t.Fatal("redo SetSheetMeta failed")
	}
	if after := wb.SheetMeta(0); after.TabColor != "" || len(after.ColWidths) != 0 {
		t.Fatalf("after redo meta = %+v", after)
	}
}
