package engine

import (
	"math"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

func colKey(sheet uint16, col uint32) storage.ColumnKey {
	return storage.ColumnKey{Sheet: sheet, Col: col}
}

func firstSegment(wb *Workbook, key storage.ColumnKey) *storage.ColumnSegment {
	list := wb.segments[key]
	if len(list) == 0 {
		return nil
	}
	return list[0]
}

func TestColumnSegmentPromotionAndVectorizedStats(t *testing.T) {
	wb := New()
	const rows = 1000
	wantSum := 0.0
	wantCount := 0
	wantMin, wantMax := math.Inf(1), math.Inf(-1)
	for r := uint32(0); r < rows; r++ {
		if r%100 == 50 {
			continue
		}
		v := float64(r + 1)
		mustSetValue(t, wb, at(r, 0), cell.NewNumber(v))
		wantSum += v
		wantCount++
		if v < wantMin {
			wantMin = v
		}
		if v > wantMax {
			wantMax = v
		}
	}
	mustSetFormula(t, wb, at(0, 1), "=SUM(A1:A1000)")
	mustSetFormula(t, wb, at(1, 1), "=AVERAGE(A1:A1000)")
	mustSetFormula(t, wb, at(2, 1), "=MIN(A1:A1000)")
	mustSetFormula(t, wb, at(3, 1), "=MAX(A1:A1000)")
	mustSetFormula(t, wb, at(4, 1), "=COUNT(A1:A1000)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 1), wantSum)
	wantNumber(t, wb, at(1, 1), wantSum/float64(wantCount))
	wantNumber(t, wb, at(2, 1), wantMin)
	wantNumber(t, wb, at(3, 1), wantMax)
	wantNumber(t, wb, at(4, 1), float64(wantCount))

	snap := wb.PublishSnapshot()
	segs := snap.ColumnSegments[colKey(0, 0)]
	if len(segs) != 1 {
		t.Fatalf("expected 1 promoted segment, got %d", len(segs))
	}
	seg := segs[0]
	if seg.StartRow != 0 || seg.EndRow != rows-1 {
		t.Fatalf("segment bounds = [%d,%d], want [0,%d]", seg.StartRow, seg.EndRow, rows-1)
	}
	if seg.NumericCount() != wantCount {
		t.Fatalf("NumericCount = %d, want %d", seg.NumericCount(), wantCount)
	}
	st := snap.RangeStats(0, 0, 0, rows-1, 0)
	if st.Count != wantCount || st.Sum != wantSum || st.Min != wantMin || st.Max != wantMax || st.HasErr {
		t.Fatalf("RangeStats = %+v, want sum=%v count=%d min=%v max=%v", st, wantSum, wantCount, wantMin, wantMax)
	}
	// ScanRange must agree cell-for-cell with the segment mask.
	scanSum, scanCount := 0.0, 0
	snap.ScanRange(0, 0, 0, rows-1, 0, func(v cell.CellValue) {
		switch v.Type {
		case cell.TypeNumber:
			scanSum += v.Num
			scanCount++
		case cell.TypeEmpty:
		default:
			t.Fatalf("unexpected ScanRange value %+v", v)
		}
	})
	if scanCount != wantCount || scanSum != wantSum {
		t.Fatalf("ScanRange = sum %v count %d, want %v/%d", scanSum, scanCount, wantSum, wantCount)
	}
}

func TestColumnSegmentStringHeavySkippedThenPromoted(t *testing.T) {
	const rows = 128
	wb := New()
	for r := uint32(0); r < rows; r++ {
		mustSetValue(t, wb, at(r, 0), cell.NewString(wb.Intern("text")))
	}
	mustSetFormula(t, wb, at(0, 1), "=SUM(A1:A128)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if seg := firstSegment(wb, colKey(0, 0)); seg != nil {
		t.Fatalf("string-heavy column promoted unexpectedly: %+v", seg)
	}

	// Replacing the string cells with numeric values lets the next wave
	// promote the column for vectorized scans.
	for r := uint32(0); r < rows; r++ {
		mustSetValue(t, wb, at(r, 0), cell.NewNumber(float64(r+1)))
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after numeric rewrite: %v", err)
	}
	if seg := firstSegment(wb, colKey(0, 0)); seg == nil || seg.NumericCount() != rows {
		t.Fatalf("segment after numeric rewrite = %+v", seg)
	}

	// A formula-graph change that turns the same column numeric is retried
	// after the wave as well.
	wb2 := New()
	for r := uint32(0); r < rows; r++ {
		mustSetValue(t, wb2, at(r, 0), cell.NewString(wb2.Intern("text")))
	}
	mustSetFormula(t, wb2, at(0, 1), "=SUM(A1:A128)")
	if _, err := wb2.Calculate(); err != nil {
		t.Fatalf("Calculate wb2: %v", err)
	}
	if seg := firstSegment(wb2, colKey(0, 0)); seg != nil {
		t.Fatalf("wb2 string-heavy column promoted unexpectedly: %+v", seg)
	}
	for r := uint32(0); r < rows; r++ {
		mustSetFormula(t, wb2, at(r, 0), "=1")
	}
	if _, err := wb2.Calculate(); err != nil {
		t.Fatalf("Calculate wb2 after formula rewrite: %v", err)
	}
	if seg := firstSegment(wb2, colKey(0, 0)); seg == nil || seg.NumericCount() != rows {
		t.Fatalf("wb2 segment after formula rewrite = %+v", seg)
	}
}

func TestColumnSegmentDemotionAndSpillBlocking(t *testing.T) {
	wb := New()
	const rows = 1000
	sum := 0.0
	for r := uint32(0); r < rows; r++ {
		if r >= 20 && r <= 24 {
			continue // empty holes later filled by a dynamic-array spill
		}
		v := float64(r + 1)
		mustSetValue(t, wb, at(r, 0), cell.NewNumber(v))
		sum += v
	}
	mustSetFormula(t, wb, at(0, 1), "=SUM(A1:A1000)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if seg := firstSegment(wb, colKey(0, 0)); seg == nil || seg.StartRow != 0 || seg.EndRow != rows-1 {
		t.Fatalf("initial segment = %+v", seg)
	}

	// Non-numeric write splits/demotes the segment around the edited row.
	mustSetValue(t, wb, at(5, 0), cell.NewString(wb.Intern("text")))
	segs := wb.segments[colKey(0, 0)]
	if len(segs) != 1 || segs[0].StartRow != 6 {
		t.Fatalf("after string write segments = %+v, want single segment starting at row 6", segs)
	}

	// Restoring the numeric value marks the column for re-promotion.
	mustSetValue(t, wb, at(5, 0), cell.NewNumber(6))
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if seg := firstSegment(wb, colKey(0, 0)); seg == nil || !seg.ContainsRow(5) {
		t.Fatalf("segment after restore = %+v, want coverage of row 5", seg)
	}

	// A spill expands into rows 20..24 of the promoted column and must split
	// the segment so columnar scans never skip virtual ghost values.
	mustSetFormula(t, wb, at(20, 0), "=SEQUENCE(5,1)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after spill: %v", err)
	}
	snap := wb.PublishSnapshot()
	for _, seg := range snap.ColumnSegments[colKey(0, 0)] {
		if seg.ContainsRow(20) || seg.ContainsRow(24) || (seg.StartRow < 25 && seg.EndRow > 19) {
			t.Fatalf("segment %+v overlaps spill rows 20..24", seg)
		}
	}
	// Expected sum: original sum (holes excluded) plus SEQUENCE(5,1) = 1..5.
	expected := sum + 15
	wantNumber(t, wb, at(0, 1), expected)
	st := snap.RangeStats(0, 0, 0, rows-1, 0)
	if st.Sum != expected || st.Count != rows-5+5 {
		t.Fatalf("RangeStats after spill = %+v, want sum=%v count=%d", st, expected, rows)
	}
}

func TestColumnSegmentStructuralEditsAndUndo(t *testing.T) {
	wb := New()
	const rows = 500
	wantSum := 0.0
	for r := uint32(0); r < rows; r++ {
		v := float64(r + 1)
		mustSetValue(t, wb, at(r, 0), cell.NewNumber(v))
		wantSum += v
	}
	mustSetFormula(t, wb, at(0, 1), "=SUM(A1:A500)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if seg := firstSegment(wb, colKey(0, 0)); seg == nil || seg.StartRow != 0 || seg.EndRow != rows-1 {
		t.Fatalf("initial segment = %+v", seg)
	}

	if err := wb.InsertRows(0, 10, 5); err != nil {
		t.Fatalf("InsertRows: %v", err)
	}
	segs := wb.segments[colKey(0, 0)]
	if len(segs) != 1 || segs[0].StartRow != 15 || segs[0].EndRow != rows-1+5 {
		t.Fatalf("segments after InsertRows = %+v, want [15,%d]", segs, rows-1+5)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after insert: %v", err)
	}
	wantNumber(t, wb, at(0, 1), wantSum)

	if !wb.Undo() {
		t.Fatal("Undo returned false")
	}
	segs = wb.segments[colKey(0, 0)]
	if len(segs) != 1 || segs[0].StartRow != 0 || segs[0].EndRow != rows-1 {
		t.Fatalf("segments after Undo = %+v, want restored [0,%d]", segs, rows-1)
	}
	wantNumber(t, wb, at(0, 1), wantSum)

	if !wb.Redo() {
		t.Fatal("Redo returned false")
	}
	segs = wb.segments[colKey(0, 0)]
	if len(segs) != 1 || segs[0].StartRow != 15 || segs[0].EndRow != rows-1+5 {
		t.Fatalf("segments after Redo = %+v, want [15,%d]", segs, rows-1+5)
	}

	// Deleting rows until fewer than minSegmentRows numerics remain demotes.
	if err := wb.DeleteRows(0, 5, 480); err != nil {
		t.Fatalf("DeleteRows: %v", err)
	}
	if len(wb.segments[colKey(0, 0)]) != 0 {
		t.Fatalf("segments after mass delete = %+v, want demoted", wb.segments[colKey(0, 0)])
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after delete: %v", err)
	}
	wantRemaining := 0.0
	for v := 1.0; v <= 5; v++ {
		wantRemaining += v
	}
	for v := 481.0; v <= 500; v++ {
		wantRemaining += v
	}
	wantNumber(t, wb, at(0, 1), wantRemaining)
}

func TestColumnSegmentColumnAndSheetReindex(t *testing.T) {
	wb := New()
	const rows = 200
	wantSum := 0.0
	for r := uint32(0); r < rows; r++ {
		v := float64(r + 1)
		mustSetValue(t, wb, at(r, 1), cell.NewNumber(v)) // column B
		wantSum += v
	}
	mustSetFormula(t, wb, at(0, 2), "=SUM(B1:B200)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if len(wb.segments[colKey(0, 1)]) == 0 {
		t.Fatal("expected segment in column B")
	}
	if err := wb.InsertCols(0, 0, 1); err != nil {
		t.Fatalf("InsertCols: %v", err)
	}
	if len(wb.segments[colKey(0, 1)]) != 0 || len(wb.segments[colKey(0, 2)]) == 0 {
		t.Fatalf("segments after InsertCols: col1=%d col2=%d", len(wb.segments[colKey(0, 1)]), len(wb.segments[colKey(0, 2)]))
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after InsertCols: %v", err)
	}
	wantNumber(t, wb, at(0, 3), wantSum)

	if err := wb.DeleteCols(0, 0, 1); err != nil {
		t.Fatalf("DeleteCols: %v", err)
	}
	if len(wb.segments[colKey(0, 2)]) != 0 || len(wb.segments[colKey(0, 1)]) == 0 {
		t.Fatalf("segments after DeleteCols: col2=%d col1=%d", len(wb.segments[colKey(0, 2)]), len(wb.segments[colKey(0, 1)]))
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after DeleteCols: %v", err)
	}
	wantNumber(t, wb, at(0, 2), wantSum)

	// A second sheet's segments renumber when the first sheet is deleted.
	if _, err := wb.AddSheet("S2"); err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	for r := uint32(0); r < 150; r++ {
		mustSetValue(t, wb, cell.MakeCoord(1, r, 0), cell.NewNumber(float64(r+1)))
	}
	mustSetFormula(t, wb, cell.MakeCoord(1, 0, 1), "=SUM(A1:A150)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate sheet2: %v", err)
	}
	if len(wb.segments[colKey(1, 0)]) == 0 {
		t.Fatal("expected segment on sheet 1")
	}
	if err := wb.DeleteSheet(0); err != nil {
		t.Fatalf("DeleteSheet: %v", err)
	}
	if len(wb.segments[colKey(1, 0)]) != 0 || len(wb.segments[colKey(0, 0)]) == 0 {
		t.Fatalf("segments after DeleteSheet: sheet1=%d sheet0=%d", len(wb.segments[colKey(1, 0)]), len(wb.segments[colKey(0, 0)]))
	}
}

func TestColumnSegmentSnapshotCoWAndUndo(t *testing.T) {
	wb := New()
	sum := 0.0
	for r := uint32(0); r < 200; r++ {
		v := float64(r + 1)
		mustSetValue(t, wb, at(r, 0), cell.NewNumber(v))
		sum += v
	}
	mustSetFormula(t, wb, at(0, 1), "=SUM(A1:A200)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	snap1 := wb.PublishSnapshot()
	oldSeg := snap1.ColumnSegments[colKey(0, 0)][0]
	oldStats := snap1.RangeStats(0, 0, 0, 199, 0)
	if oldStats.Sum != sum {
		t.Fatalf("old sum = %v, want %v", oldStats.Sum, sum)
	}

	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1000))
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	// The previously published snapshot must be unaffected (CoW clone).
	if got := snap1.RangeStats(0, 0, 0, 199, 0); got.Sum != sum {
		t.Fatalf("snapshot1 sum = %v, want %v", got.Sum, sum)
	}
	if v, ok := oldSeg.At(0); !ok || v != 1 {
		t.Fatalf("snapshot1 segment row0 = %v/%v, want 1", v, ok)
	}
	wantNumber(t, wb, at(0, 1), sum-1+1000)
	snap2 := wb.PublishSnapshot()
	if snap2.ColumnSegments[colKey(0, 0)][0] == oldSeg {
		t.Fatal("segment was mutated in place while shared by a snapshot")
	}

	if !wb.Undo() {
		t.Fatal("Undo returned false")
	}
	wantNumber(t, wb, at(0, 0), 1)
	wantNumber(t, wb, at(0, 1), sum)
	if !wb.Redo() {
		t.Fatal("Redo returned false")
	}
	wantNumber(t, wb, at(0, 0), 1000)
	wantNumber(t, wb, at(0, 1), sum-1+1000)
}

func TestRangeViewForEachBlockAndSegOffsetInvariant(t *testing.T) {
	wb := New()
	for r := uint32(0); r < 200; r++ {
		mustSetValue(t, wb, at(r, 0), cell.NewNumber(float64(r+1)))
	}
	for r := uint32(0); r < 10; r++ {
		mustSetValue(t, wb, at(r, 1), cell.NewNumber(float64(r)))
	}
	mustSetFormula(t, wb, at(0, 2), "=SUM(A1:A200)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	snap := wb.PublishSnapshot()

	rv := &RangeView{Areas: []RefNode{{
		SheetStart: 0, SheetEnd: 0,
		Row1: 10, Col1: 0, Row2: 60, Col2: 1,
	}}}
	if rv.IsMultiArea() || rv.Is3D() {
		t.Fatal("single-area 2D view misclassified")
	}
	if rows, cols := rv.Shape(); rows != 51 || cols != 2 {
		t.Fatalf("Shape = (%d,%d), want (51,2)", rows, cols)
	}
	seen := make(map[[2]int32]int)
	lastKey := [2]int32{-1, -1}
	if !rv.ForEachBlock(snap, func(blk RangeBlock) bool {
		key := [2]int32{blk.C1, blk.R1}
		if lastKey[0] > key[0] || (lastKey[0] == key[0] && lastKey[1] > key[1]) {
			t.Errorf("blocks out of deterministic order: %v after %v", key, lastKey)
		}
		lastKey = key
		switch blk.Kind {
		case BlockColumnSegment:
			if blk.Segment == nil || blk.C1 != blk.C2 {
				t.Fatalf("invalid segment block: %+v", blk)
			}
			need := int32(blk.R2 - blk.R1 + 1)
			if blk.SegOffset < 0 || int(blk.SegOffset)+int(need) > len(blk.Segment.Values) {
				t.Fatalf("SegOffset invariant violated: %+v (len=%d)", blk, len(blk.Segment.Values))
			}
			_ = blk.Segment.Values[blk.SegOffset : blk.SegOffset+need]
		case BlockTileSpan:
			if blk.Tile == nil {
				t.Fatalf("tile span without tile: %+v", blk)
			}
		default:
			t.Fatalf("unknown block kind %d", blk.Kind)
		}
		for r := blk.R1; r <= blk.R2; r++ {
			for c := blk.C1; c <= blk.C2; c++ {
				seen[[2]int32{r, c}]++
			}
		}
		return true
	}) {
		t.Fatal("ForEachBlock aborted")
	}
	for r := int32(10); r <= 60; r++ {
		for c := int32(0); c <= 1; c++ {
			if got := seen[[2]int32{r, c}]; got != 1 {
				t.Fatalf("cell (%d,%d) covered %d times, want 1", r, c, got)
			}
		}
	}
	if v := rv.At(snap, 0, 15, 0); v.Type != cell.TypeNumber || v.Num != 16 {
		t.Fatalf("At(15,0) = %+v, want 16", v)
	}
	if v := rv.At(snap, 0, 15, 2); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("At outside areas = %+v, want #REF!", v)
	}

	// Multi-area unions visit every area (double counting overlaps).
	rv2 := &RangeView{Areas: []RefNode{
		{SheetStart: 0, SheetEnd: 0, Row1: 0, Col1: 0, Row2: 0, Col2: 0},
		{SheetStart: 0, SheetEnd: 0, Row1: 0, Col1: 0, Row2: 0, Col2: 0},
	}}
	if !rv2.IsMultiArea() {
		t.Fatal("multi-area view not detected")
	}
	blocks := 0
	rv2.ForEachBlock(snap, func(blk RangeBlock) bool {
		blocks++
		return true
	})
	if blocks != 2 {
		t.Fatalf("multi-area blocks = %d, want 2", blocks)
	}
}

func TestDurableSlabSpillPinsAndReclamation(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(3,1)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	rec, ok := wb.spills[at(0, 0)]
	if !ok || rec.arrayHandle == 0 {
		t.Fatalf("spill rec = %+v, want durable array handle", rec)
	}
	h := rec.arrayHandle
	if _, ok := wb.durable.TryGet(h); !ok {
		t.Fatal("durable handle missing after spill commit")
	}
	if wb.durable.Live() != 1 {
		t.Fatalf("durable Live = %d, want 1", wb.durable.Live())
	}
	// Unrelated edit does not free the active spill handle.
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(1))
	if _, ok := wb.durable.TryGet(h); !ok {
		t.Fatal("active spill handle freed by unrelated edit")
	}
	// Overwriting the anchor clears the spill; undo pins must retain the handle.
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(5))
	if _, ok := wb.durable.TryGet(h); !ok {
		t.Fatal("spill handle freed while pinned by an undo command")
	}
	if !wb.Undo() {
		t.Fatal("Undo returned false")
	}
	rec2, ok := wb.spills[at(0, 0)]
	if !ok || rec2.arrayHandle == 0 {
		t.Fatalf("spill not restored after Undo: %+v", rec2)
	}
	h2 := rec2.arrayHandle
	if _, ok := wb.durable.TryGet(h); !ok {
		t.Fatal("old handle freed while still pinned on the redo stack")
	}
	if _, ok := wb.durable.TryGet(h2); !ok {
		t.Fatal("new active spill handle missing")
	}
	// A new edit truncates the redo tail, dropping its pins and freeing h.
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(2))
	if _, ok := wb.durable.TryGet(h); ok {
		t.Fatal("unpinned handle was not reclaimed after redo-tail truncation")
	}
	if _, ok := wb.durable.TryGet(h2); !ok {
		t.Fatal("active spill handle reclaimed after redo-tail truncation")
	}
}

func TestWorkStealingStatsAndDeterminism(t *testing.T) {
	build := func(workers int) *Workbook {
		wb := New()
		wb.SetWorkers(workers)
		mustSetValue(t, wb, at(0, 0), cell.NewNumber(2))
		// Row 0 is much slower than the rest so idle workers must steal the
		// slow worker's remaining chunks.
		mustSetFormula(t, wb, at(0, 1), "=REDUCE(0,SEQUENCE(200000),LAMBDA(a,b,a+b))+A$1*0")
		for r := uint32(1); r < 512; r++ {
			mustSetFormula(t, wb, at(r, 1), "=A$1*ROW()")
		}
		return wb
	}
	wb1 := build(1)
	p1, err := wb1.Calculate()
	if err != nil {
		t.Fatalf("workers=1 Calculate: %v", err)
	}
	wb4 := build(4)
	p4, err := wb4.Calculate()
	if err != nil {
		t.Fatalf("workers=4 Calculate: %v", err)
	}
	if len(p1.Cells) != len(p4.Cells) {
		t.Fatalf("patch lengths differ: %d vs %d", len(p1.Cells), len(p4.Cells))
	}
	for i := range p1.Cells {
		if p1.Cells[i] != p4.Cells[i] {
			t.Fatalf("patch[%d] differs: %+v vs %+v", i, p1.Cells[i], p4.Cells[i])
		}
	}
	for r := uint32(1); r < 512; r++ {
		want := float64(2 * (r + 1))
		if got := wb4.Get(at(r, 1)); got.Type != cell.TypeNumber || got.Num != want {
			t.Fatalf("cell row %d = %+v, want %v", r, got, want)
		}
	}
	st := wb4.Stats()
	if st.Workers != 4 {
		t.Fatalf("Stats.Workers = %d, want 4", st.Workers)
	}
	if st.WorkerSteals == 0 {
		t.Error("expected lock-free work stealing to report at least one steal")
	}
	if st.AllocBytesPerRecalc == 0 {
		t.Error("AllocBytesPerRecalc was not populated")
	}
	if st.CellsEvaluated == 0 || st.LookupCacheHits > 0 && st.CellsEvaluated == 0 {
		t.Fatalf("unexpected stats: %+v", st)
	}
}

func TestStatsPlumbingForSequentialWave(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb, at(0, 1), "=A1+1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	st := wb.Stats()
	if st.AllocBytesPerRecalc == 0 {
		t.Error("AllocBytesPerRecalc not populated")
	}
	if st.CellsEvaluated != 1 || st.DirtyNodesMarked != 1 || st.Passes != 1 {
		t.Fatalf("stats = %+v", st)
	}
}
