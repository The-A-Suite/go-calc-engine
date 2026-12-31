package engine

import (
	"math/bits"
	"sort"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// minSegmentRows is the minimum vertical run length and numeric count required
// to promote a column run into a ColumnSegment.
const minSegmentRows = 64

// segmentsForLocked returns the promoted segments for a column, using a
// single-entry cache because evaluation walks one column at a time.
func (wb *Workbook) segmentsForLocked(sheet uint16, col uint32) []*storage.ColumnSegment {
	if len(wb.segments) == 0 {
		return nil
	}
	key := storage.ColumnKey{Sheet: sheet, Col: col}
	if wb.segCacheOK && wb.segCacheKey == key && wb.segCacheGen == wb.segGen {
		return wb.segCacheList
	}
	list := wb.segments[key]
	wb.segCacheKey = key
	wb.segCacheList = list
	wb.segCacheGen = wb.segGen
	wb.segCacheOK = true
	return list
}

// findSegmentIndex returns the index of the segment covering row, or -1.
func findSegmentIndex(list []*storage.ColumnSegment, row uint32) int {
	if len(list) == 0 {
		return -1
	}
	if len(list) == 1 {
		if list[0].ContainsRow(row) {
			return 0
		}
		return -1
	}
	// Binary search for the last segment whose StartRow <= row.
	lo, hi := 0, len(list)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if int64(list[mid].StartRow) <= int64(row) {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo > 0 && list[lo-1].ContainsRow(row) {
		return lo - 1
	}
	return -1
}

// makeSegmentWritableLocked returns a mutable copy of the segment at list
// index idx, cloning it when a published snapshot or undo state shares it.
func (wb *Workbook) makeSegmentWritableLocked(key storage.ColumnKey, idx int, seg *storage.ColumnSegment) *storage.ColumnSegment {
	list := wb.segments[key]
	if len(wb.segShared) > 0 && wb.segShared[seg] {
		clone := seg.Clone()
		// Keep the old segment marked shared: snapshots/undo states may still
		// hold it, and even after it leaves the live list those states remain
		// immutable.
		newList := make([]*storage.ColumnSegment, len(list))
		copy(newList, list)
		newList[idx] = clone
		wb.segments[key] = newList
		wb.segGen++
		return clone
	}
	return seg
}

// syncSegmentCellLocked mirrors a cell write into promoted column segments,
// promoting/splitting/demoting per the columnar storage rules. It is a no-op
// when the workbook has no segments.
func (wb *Workbook) syncSegmentCellLocked(coord cell.Coord, v cell.CellValue) {
	if len(wb.segments) == 0 {
		return
	}
	key := storage.ColumnKey{Sheet: coord.Sheet(), Col: coord.Col()}
	row := coord.Row()
	if wb.segWriteOK && wb.segWriteKey == key && wb.segWriteGen == wb.segGen {
		seg := wb.segWriteSeg
		if seg != nil && seg.ContainsRow(row) {
			if v.Type == cell.TypeNumber || v.Type == cell.TypeEmpty {
				if len(wb.segShared) == 0 || !wb.segShared[seg] {
					idx := int(int64(row) - int64(seg.StartRow))
					if v.Type == cell.TypeNumber {
						seg.Values[idx] = v.Num
						seg.ValidMask[idx>>6] |= uint64(1) << uint(idx&63)
					} else {
						seg.Values[idx] = 0
						seg.ValidMask[idx>>6] &^= uint64(1) << uint(idx&63)
					}
					return
				}
			}
		}
	}
	list := wb.segmentsForLocked(coord.Sheet(), coord.Col())
	if len(list) == 0 {
		return
	}
	idx := findSegmentIndex(list, row)
	if idx >= 0 {
		var seg *storage.ColumnSegment
		switch v.Type {
		case cell.TypeNumber:
			seg = wb.makeSegmentWritableLocked(key, idx, list[idx])
			seg.SetNumeric(row, v.Num)
		case cell.TypeEmpty:
			seg = wb.makeSegmentWritableLocked(key, idx, list[idx])
			seg.ClearRow(row)
		default:
			wb.splitOrDemoteSegmentLocked(key, idx, row)
			wb.segWriteOK = false
			return
		}
		wb.segWriteKey = key
		wb.segWriteSeg = seg
		wb.segWriteGen = wb.segGen
		wb.segWriteOK = true
		return
	}
	// Row is outside every segment in a promoted column: mark for re-promotion
	// on the next wave so contiguous growth is picked up.
	wb.markSegColumnDirtyLocked(key)
}

// syncSegmentNumberFastLocked is the numeric-only fast path of
// syncSegmentCellLocked used by scalar formula commits.
func (wb *Workbook) syncSegmentNumberFastLocked(coord cell.Coord, num float64) {
	if len(wb.segments) == 0 {
		return
	}
	key := storage.ColumnKey{Sheet: coord.Sheet(), Col: coord.Col()}
	row := coord.Row()
	if wb.segWriteOK && wb.segWriteKey == key && wb.segWriteGen == wb.segGen {
		seg := wb.segWriteSeg
		if seg != nil && seg.ContainsRow(row) && (len(wb.segShared) == 0 || !wb.segShared[seg]) {
			idx := int(int64(row) - int64(seg.StartRow))
			seg.Values[idx] = num
			seg.ValidMask[idx>>6] |= uint64(1) << uint(idx&63)
			return
		}
	}
	wb.syncSegmentCellLocked(coord, cell.CellValue{Type: cell.TypeNumber, Num: num})
}

func (wb *Workbook) markSegColumnDirtyLocked(key storage.ColumnKey) {
	if wb.segDirtyCols == nil {
		wb.segDirtyCols = make(map[storage.ColumnKey]struct{})
	}
	wb.segDirtyCols[key] = struct{}{}
}

// splitOrDemoteSegmentLocked splits a segment around a non-numeric write at
// row, keeping left/right sub-segments that still have at least minSegmentRows
// cells and numerics, or removes the segment entirely.
func (wb *Workbook) splitOrDemoteSegmentLocked(key storage.ColumnKey, idx int, row uint32) {
	list := wb.segments[key]
	seg := list[idx]
	var pieces []*storage.ColumnSegment
	if int64(row) > int64(seg.StartRow) {
		if left := segmentKeep(seg.Slice(seg.StartRow, int32(row)-1)); left != nil {
			pieces = append(pieces, left)
		}
	}
	if int64(row) < int64(seg.EndRow) {
		if right := segmentKeep(seg.Slice(int32(row)+1, seg.EndRow)); right != nil {
			pieces = append(pieces, right)
		}
	}
	newList := make([]*storage.ColumnSegment, 0, len(list)-1+len(pieces))
	newList = append(newList, list[:idx]...)
	newList = append(newList, pieces...)
	newList = append(newList, list[idx+1:]...)
	if len(newList) == 0 {
		delete(wb.segments, key)
	} else {
		wb.segments[key] = newList
	}
	wb.segGen++
}

// segmentKeep returns seg when it still meets promotion thresholds.
func segmentKeep(seg *storage.ColumnSegment) *storage.ColumnSegment {
	if seg == nil || seg.Len() < minSegmentRows || seg.NumericCount() < minSegmentRows {
		return nil
	}
	return seg
}

// blockSegmentsForRectLocked splits/demotes any segment overlapping a spill
// footprint so columnar scans never skip virtual ghost values.
func (wb *Workbook) blockSegmentsForRectLocked(rect formula.RangeRect) {
	if len(wb.segments) == 0 {
		return
	}
	for col := rect.C1; col <= rect.C2; col++ {
		key := storage.ColumnKey{Sheet: rect.Sheet, Col: col}
		list := wb.segments[key]
		if len(list) == 0 {
			continue
		}
		var newList []*storage.ColumnSegment
		changed := false
		for _, seg := range list {
			if int64(seg.EndRow) < int64(rect.R1) || int64(seg.StartRow) > int64(rect.R2) {
				newList = append(newList, seg)
				continue
			}
			changed = true
			if int64(rect.R1) > int64(seg.StartRow) {
				if left := segmentKeep(seg.Slice(seg.StartRow, int32(rect.R1)-1)); left != nil {
					newList = append(newList, left)
				}
			}
			if int64(rect.R2) < int64(seg.EndRow) {
				if right := segmentKeep(seg.Slice(int32(rect.R2)+1, seg.EndRow)); right != nil {
					newList = append(newList, right)
				}
			}
		}
		if !changed {
			continue
		}
		if len(newList) == 0 {
			delete(wb.segments, key)
		} else {
			wb.segments[key] = newList
		}
		wb.segGen++
	}
}

// promoteColumnRangeLocked scans a single column range for contiguous runs of
// numeric/empty cells (>= minSegmentRows cells and numerics) free of spill
// anchors and ghosts, replacing any existing segments in [r1, r2] with the
// freshly promoted set.
func (wb *Workbook) promoteColumnRangeLocked(sheet uint16, col uint32, r1, r2 uint32) {
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if int64(r2-r1)+1 < minSegmentRows {
		return
	}
	key := storage.ColumnKey{Sheet: sheet, Col: col}
	oldList := wb.segments[key]
	// Remove existing segments overlapping the promoted span; they are rebuilt.
	var keep []*storage.ColumnSegment
	for _, seg := range oldList {
		if int64(seg.EndRow) < int64(r1) || int64(seg.StartRow) > int64(r2) {
			keep = append(keep, seg)
		}
	}
	// Spill anchors in this column block promotion at their rows.
	var anchorRows map[uint32]bool
	for anchor := range wb.spills {
		if anchor.Sheet() == sheet && anchor.Col() == col {
			if anchor.Row() >= r1 && anchor.Row() <= r2 {
				if anchorRows == nil {
					anchorRows = make(map[uint32]bool)
				}
				anchorRows[anchor.Row()] = true
			}
		}
	}
	var promoted []*storage.ColumnSegment
	runStart := int64(-1)
	runNumeric := 0
	runLen := 0
	var vals []float64
	var mask []uint64
	spanCap := int(r2-r1) + 1
	if spanCap > 1024 {
		spanCap = 1024
	}
	flush := func(endRow uint32) {
		if runStart >= 0 && runLen >= minSegmentRows && runNumeric >= minSegmentRows {
			promoted = append(promoted, &storage.ColumnSegment{
				StartRow:  int32(runStart),
				EndRow:    int32(endRow),
				Values:    vals,
				ValidMask: mask,
			})
		}
		runStart = -1
		runNumeric = 0
		runLen = 0
		vals = nil
		mask = nil
	}
	startRun := func(row uint32) {
		runStart = int64(row)
		runNumeric = 0
		runLen = 0
		vals = make([]float64, 0, spanCap)
		mask = make([]uint64, 0, (spanCap+63)/64)
	}
	appendVal := func(v float64, numeric bool) {
		idx := runLen
		runLen++
		vals = append(vals, v)
		word := idx >> 6
		for len(mask) <= word {
			mask = append(mask, 0)
		}
		if numeric {
			mask[word] |= uint64(1) << uint(idx&63)
			runNumeric++
		}
	}
	colTile := col &^ uint32(storage.TileSize-1)
	colOff := int(col & (storage.TileSize - 1))
	for tr := r1 >> storage.TileBits; tr <= r2>>storage.TileBits; tr++ {
		tileRowStart := tr << storage.TileBits
		rStart := tileRowStart
		if rStart < r1 {
			rStart = r1
		}
		rEnd := tileRowStart + storage.TileSize - 1
		if rEnd > r2 {
			rEnd = r2
		}
		tile := wb.tiles[storage.MakeTileKey(sheet, tileRowStart, colTile)]
		for r := rStart; r <= rEnd; r++ {
			blocked := anchorRows[r]
			if !blocked && tile != nil && tile.IsGhost(r, col) {
				blocked = true
			}
			var v cell.CellValue
			if !blocked && tile != nil {
				v = tile.Cells[storage.LocalIndex(r, 0)|colOff]
			}
			if blocked || (v.Type != cell.TypeNumber && v.Type != cell.TypeEmpty) {
				if runStart >= 0 {
					flush(r - 1)
				}
				continue
			}
			if runStart < 0 {
				startRun(r)
			}
			numeric := v.Type == cell.TypeNumber
			appendVal(v.Num, numeric)
		}
	}
	if runStart >= 0 {
		flush(r2)
	}
	if len(promoted) == 0 && len(keep) == len(oldList) {
		return
	}
	merged := append(keep, promoted...)
	sort.Slice(merged, func(i, j int) bool { return merged[i].StartRow < merged[j].StartRow })
	if len(merged) == 0 {
		delete(wb.segments, key)
	} else {
		wb.segments[key] = merged
	}
	wb.segGen++
}

// promoteColumnExtentLocked promotes the row extent currently spanned by tiles
// in a column (used after a wave computes new numeric columns).
func (wb *Workbook) promoteColumnExtentLocked(sheet uint16, col uint32) {
	tileCol := col >> storage.TileBits
	lo := int64(-1)
	hi := int64(-1)
	for k := range wb.tiles {
		if k.Sheet() != sheet || k.TileCol() != tileCol {
			continue
		}
		start := int64(k.TileRow()) << storage.TileBits
		end := start + storage.TileSize - 1
		if lo < 0 || start < lo {
			lo = start
		}
		if end > hi {
			hi = end
		}
	}
	if lo < 0 {
		return
	}
	if hi >= int64(cell.MaxRows) {
		hi = int64(cell.MaxRows) - 1
	}
	if hi-lo+1 < minSegmentRows {
		return
	}
	wb.promoteColumnRangeLocked(sheet, col, uint32(lo), uint32(hi))
}

// promoteReferencedColumnsLocked promotes columns read by large vertical ranges
// in the dependency index (e.g. SUM over a whole data column) before
// evaluation so the wave can use vectorized segment paths. Each referenced
// column is promoted at most once per call and only over its tile extent, so
// thousands of COUNTIF(B:B, ...) readers do not rescan a million empty rows.
func (wb *Workbook) promoteReferencedColumnsLocked() {
	idx := wb.ensureDepIndexLocked()
	seen := make(map[storage.ColumnKey]bool)
	promote := func(rect formula.RangeRect) {
		if rect.C1 != rect.C2 || int64(rect.R2-rect.R1)+1 < minSegmentRows {
			return
		}
		key := storage.ColumnKey{Sheet: rect.Sheet, Col: rect.C1}
		if seen[key] {
			return
		}
		seen[key] = true
		if len(wb.segments[key]) != 0 {
			return
		}
		if rect.R2 == cell.MaxRows-1 {
			// Whole-column reference: promote only the tile extent so the
			// segment does not span a million empty rows.
			wb.promoteColumnExtentLocked(rect.Sheet, rect.C1)
			return
		}
		wb.promoteColumnRangeLocked(rect.Sheet, rect.C1, rect.R1, rect.R2)
	}
	for _, rr := range idx.bigRects {
		promote(rr.rect)
	}
	for _, list := range idx.tileReaders {
		for _, rr := range list {
			promote(rr.rect)
		}
	}
}

// promoteDirtyColumnsLocked re-promotes columns whose cells were written
// outside their promoted segments.
func (wb *Workbook) promoteDirtyColumnsLocked() {
	if len(wb.segDirtyCols) == 0 {
		return
	}
	dirty := wb.segDirtyCols
	wb.segDirtyCols = nil
	for key := range dirty {
		wb.promoteColumnExtentLocked(key.Sheet, key.Col)
	}
}

// colCount records how many formula cells live in one worksheet column.
type colCount struct {
	key storage.ColumnKey
	n   int
}

// promoteAfterWaveLocked promotes columns containing at least minSegmentRows
// numeric formula results unless the column already has up-to-date segments.
func (wb *Workbook) promoteAfterWaveLocked() {
	for _, cc := range wb.formulaCols {
		if cc.n < minSegmentRows {
			continue
		}
		key := cc.key
		if len(wb.segments[key]) > 0 {
			// Segments exist and writes synced them; only scan if rows were
			// observed outside the promoted spans.
			if _, dirty := wb.segDirtyCols[key]; !dirty {
				continue
			}
			delete(wb.segDirtyCols, key)
		}
		wb.promoteColumnExtentLocked(key.Sheet, key.Col)
	}
}

// resetSegmentsLocked clears all promoted segments.
func (wb *Workbook) resetSegmentsLocked() {
	if len(wb.segments) == 0 && len(wb.segShared) == 0 {
		return
	}
	wb.segments = make(map[storage.ColumnKey][]*storage.ColumnSegment, len(wb.segments))
	wb.segShared = make(map[*storage.ColumnSegment]bool)
	wb.segDirtyCols = nil
	wb.segGen++
}

// shiftSegment clones seg with row bounds shifted by delta rows.
func shiftSegment(seg *storage.ColumnSegment, delta int32) *storage.ColumnSegment {
	cp := &storage.ColumnSegment{
		StartRow:  seg.StartRow + delta,
		EndRow:    seg.EndRow + delta,
		Values:    append([]float64(nil), seg.Values...),
		ValidMask: append([]uint64(nil), seg.ValidMask...),
	}
	return cp
}

// reindexSegmentsForEditLocked updates segment descriptors after a row or
// column insert/delete on sheet, splicing or shifting runs and demoting any
// resulting piece below promotion thresholds.
func (wb *Workbook) reindexSegmentsForEditLocked(sheet uint16, axis formula.Axis, at, count uint32, insert bool) {
	if len(wb.segments) == 0 {
		return
	}
	out := make(map[storage.ColumnKey][]*storage.ColumnSegment, len(wb.segments))
	if axis == formula.AxisCol {
		delHi := int64(at) + int64(count) - 1
		for key, list := range wb.segments {
			if key.Sheet != sheet {
				out[key] = list
				continue
			}
			col := int64(key.Col)
			if insert {
				if col >= int64(at) {
					col += int64(count)
				}
			} else {
				if col >= int64(at) && col <= delHi {
					continue
				}
				if col > delHi {
					col -= int64(count)
				}
			}
			if col < 0 || col >= int64(cell.MaxCols) {
				continue
			}
			out[storage.ColumnKey{Sheet: sheet, Col: uint32(col)}] = list
		}
		wb.segments = out
		wb.segGen++
		return
	}
	delLo := int64(at)
	delHi := int64(at) + int64(count) - 1
	for key, list := range wb.segments {
		if key.Sheet != sheet {
			out[key] = list
			continue
		}
		var next []*storage.ColumnSegment
		for _, seg := range list {
			if insert {
				if int64(seg.EndRow) < int64(at) {
					next = append(next, seg)
					continue
				}
				if int64(seg.StartRow) >= int64(at) {
					cp := shiftSegment(seg, int32(count))
					if int64(cp.EndRow) < int64(cell.MaxRows) {
						next = append(next, cp)
					}
					continue
				}
				// Segment straddles the insertion point.
				if top := segmentKeep(seg.Slice(seg.StartRow, int32(at)-1)); top != nil {
					next = append(next, top)
				}
				if bot := seg.Slice(int32(at), seg.EndRow); bot != nil {
					bot = shiftSegment(bot, int32(count))
					if int64(bot.EndRow) < int64(cell.MaxRows) {
						if keep := segmentKeep(bot); keep != nil {
							next = append(next, keep)
						}
					}
				}
				continue
			}
			if int64(seg.EndRow) < delLo {
				next = append(next, seg)
				continue
			}
			if int64(seg.StartRow) > delHi {
				cp := shiftSegment(seg, -int32(count))
				if cp.StartRow >= 0 {
					if keep := segmentKeep(cp); keep != nil {
						next = append(next, keep)
					}
				}
				continue
			}
			if int64(seg.StartRow) < delLo {
				if top := segmentKeep(seg.Slice(seg.StartRow, int32(delLo)-1)); top != nil {
					next = append(next, top)
				}
			}
			if int64(seg.EndRow) > delHi {
				if bot := seg.Slice(int32(delHi)+1, seg.EndRow); bot != nil {
					bot = shiftSegment(bot, -int32(count))
					if bot.StartRow >= 0 {
						if keep := segmentKeep(bot); keep != nil {
							next = append(next, keep)
						}
					}
				}
			}
		}
		if len(next) > 0 {
			sort.Slice(next, func(i, j int) bool { return next[i].StartRow < next[j].StartRow })
			out[key] = next
		}
	}
	wb.segments = out
	wb.segDirtyCols = nil
	wb.segGen++
}

// accumulateSegment adds the numeric values of seg within rows [r1, r2] to st.
func accumulateSegment(seg *storage.ColumnSegment, r1, r2 uint32, st *formula.RangeStats) {
	if int64(seg.EndRow) < int64(r1) || int64(seg.StartRow) > int64(r2) {
		return
	}
	from := r1
	if int64(from) < int64(seg.StartRow) {
		from = uint32(seg.StartRow)
	}
	to := r2
	if int64(to) > int64(seg.EndRow) {
		to = uint32(seg.EndRow)
	}
	start := int(from) - int(seg.StartRow)
	end := int(to) - int(seg.StartRow)
	values := seg.Values
	if seg.AllValidInRange(start, end) {
		vals := values[start : end+1]
		sum := st.Sum
		count := st.Count
		mn, mx := st.Min, st.Max
		for _, v := range vals {
			if count == 0 || v < mn {
				mn = v
			}
			if count == 0 || v > mx {
				mx = v
			}
			sum += v
			count++
		}
		st.Sum, st.Count, st.Min, st.Max = sum, count, mn, mx
		return
	}
	mask := seg.ValidMask
	for i := start; i <= end; {
		wordIdx := i >> 6
		base := wordIdx << 6
		w := mask[wordIdx]
		lo := uint(i & 63)
		if lo > 0 {
			w &= ^uint64(0) << lo
		}
		if end-base < 63 {
			hi := uint(end - base)
			w &= (uint64(1) << (hi + 1)) - 1
		}
		for w != 0 {
			b := bits.TrailingZeros64(w)
			w &= w - 1
			v := values[base+b]
			if st.Count == 0 || v < st.Min {
				st.Min = v
			}
			if st.Count == 0 || v > st.Max {
				st.Max = v
			}
			st.Sum += v
			st.Count++
		}
		i = base + 64
	}
}
