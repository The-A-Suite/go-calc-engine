package engine

import (
	"sort"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// RangeBlockKind distinguishes promoted columnar blocks from tile spans.
type RangeBlockKind uint8

const (
	// BlockColumnSegment is a contiguous float64 slice plus ValidMask.
	BlockColumnSegment RangeBlockKind = iota
	// BlockTileSpan is a tile-aligned sub-rectangle inside one Tile.
	BlockTileSpan
)

// RangeBlock describes either a promoted ColumnSegment overlap or a Tile
// sub-rectangle. SegOffset satisfies the slice-bound invariant
// Segment.Values[SegOffset : SegOffset+(R2-R1+1)] mapping 1:1 to rows R1..R2.
type RangeBlock struct {
	Kind      RangeBlockKind
	SheetID   uint16
	R1, C1    int32
	R2, C2    int32
	Segment   *storage.ColumnSegment
	SegOffset int32
	Tile      *storage.Tile
}

// RefNode is a reference area; SheetStart differs from SheetEnd for 3D spans.
type RefNode struct {
	SheetStart       uint16
	SheetEnd         uint16
	Row1, Col1       int32
	Row2, Col2       int32
	Row1Rel, Col1Rel bool
	Row2Rel, Col2Rel bool
	IsSpillRef       bool
}

// RangeView is the first-class reference representation iterated by
// ForEachBlock and dereferenced by At.
type RangeView struct {
	Areas []RefNode
}

// IsMultiArea reports whether the view contains a union of multiple areas.
func (rv *RangeView) IsMultiArea() bool { return len(rv.Areas) > 1 }

// Is3D reports whether the view is a 3D sheet span.
func (rv *RangeView) Is3D() bool {
	return len(rv.Areas) == 1 && rv.Areas[0].SheetStart != rv.Areas[0].SheetEnd
}

// Shape returns (rows, cols) for a single-area 2D reference.
func (rv *RangeView) Shape() (rows, cols int32) {
	if len(rv.Areas) == 0 {
		return 0, 0
	}
	a := rv.Areas[0]
	return a.Row2 - a.Row1 + 1, a.Col2 - a.Col1 + 1
}

// At reads the first containing area at absolute coordinates, returning #REF!
// when the coordinate lies outside the view or worksheet bounds.
func (rv *RangeView) At(snap *Snapshot, sheetID uint16, r, c int32) cell.CellValue {
	if r < 0 || c < 0 || r >= int32(cell.MaxRows) || c >= int32(cell.MaxCols) {
		return cell.NewError(cell.ErrRef)
	}
	for i := range rv.Areas {
		a := rv.Areas[i]
		s0, s1 := a.SheetStart, a.SheetEnd
		if s0 > s1 {
			s0, s1 = s1, s0
		}
		if sheetID < s0 || sheetID > s1 {
			continue
		}
		if r < a.Row1 || r > a.Row2 || c < a.Col1 || c > a.Col2 {
			continue
		}
		key := storage.MakeTileKey(sheetID, uint32(r), uint32(c))
		t := snap.Tiles[key]
		if t != nil {
			return t.Get(uint32(r), uint32(c))
		}
		if list := snap.ColumnSegments[storage.ColumnKey{Sheet: sheetID, Col: uint32(c)}]; len(list) > 0 {
			if idx := findSegmentIndex(list, uint32(r)); idx >= 0 {
				seg := list[idx]
				if v, ok := seg.At(uint32(r)); ok {
					return cell.NewNumber(v)
				}
				return cell.NewEmpty()
			}
		}
		return cell.NewEmpty()
	}
	return cell.NewError(cell.ErrRef)
}

// sheetIDsInRange returns sheet ids in workbook tab order within [s0, s1].
func sheetIDsInRange(snap *Snapshot, s0, s1 uint16) []uint16 {
	if s0 > s1 {
		s0, s1 = s1, s0
	}
	out := make([]uint16, 0, s1-s0+1)
	for _, sh := range snap.Sheets {
		if sh.ID >= s0 && sh.ID <= s1 {
			out = append(out, sh.ID)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// ForEachBlock yields every non-empty ColumnSegment and Tile sub-rectangle
// across all areas and 3D sheets in deterministic (AreaIdx, SheetTabOrder, Col,
// Row) order. Returning false from fn stops iteration immediately and returns
// false.
func (rv *RangeView) ForEachBlock(snap *Snapshot, fn func(blk RangeBlock) bool) bool {
	for ai := range rv.Areas {
		a := rv.Areas[ai]
		r1, r2 := a.Row1, a.Row2
		if r1 > r2 {
			r1, r2 = r2, r1
		}
		c1, c2 := a.Col1, a.Col2
		if c1 > c2 {
			c1, c2 = c2, c1
		}
		for _, sheet := range sheetIDsInRange(snap, a.SheetStart, a.SheetEnd) {
			for col := c1; col <= c2; col++ {
				if !forEachColumnBlock(snap, sheet, uint32(col), r1, r2, fn) {
					return false
				}
			}
		}
	}
	return true
}

// ForEachBlock yields blocks for a single rectangle on sheet.
func (s *Snapshot) ForEachBlock(sheet uint16, r1, c1, r2, c2 uint32, fn func(blk RangeBlock) bool) bool {
	rv := RangeView{Areas: []RefNode{{
		SheetStart: sheet, SheetEnd: sheet,
		Row1: int32(r1), Col1: int32(c1), Row2: int32(r2), Col2: int32(c2),
	}}}
	return rv.ForEachBlock(s, fn)
}

func forEachColumnBlock(snap *Snapshot, sheet uint16, col uint32, r1, r2 int32, fn func(blk RangeBlock) bool) bool {
	segList := snap.ColumnSegments[storage.ColumnKey{Sheet: sheet, Col: col}]
	var clipped []*storage.ColumnSegment
	hasSeg := false
	for _, seg := range segList {
		if int64(seg.EndRow) < int64(r1) || int64(seg.StartRow) > int64(r2) {
			continue
		}
		hasSeg = true
		clipped = append(clipped, seg)
	}
	emitTiles := func(start, end int32) bool {
		if start > end {
			return true
		}
		tileCol := col &^ uint32(storage.TileSize-1)
		for tr := start >> storage.TileBits; tr <= end>>storage.TileBits; tr++ {
			tileRowStart := int32(tr) << storage.TileBits
			spanStart := tileRowStart
			if spanStart < start {
				spanStart = start
			}
			spanEnd := tileRowStart + storage.TileSize - 1
			if spanEnd > end {
				spanEnd = end
			}
			tile := snap.Tiles[storage.MakeTileKey(sheet, uint32(tileRowStart), tileCol)]
			if tile == nil {
				continue
			}
			blk := RangeBlock{
				Kind:    BlockTileSpan,
				SheetID: sheet,
				R1:      spanStart, C1: int32(col),
				R2: spanEnd, C2: int32(col),
				Tile: tile,
			}
			if !fn(blk) {
				return false
			}
		}
		return true
	}
	if !hasSeg {
		return emitTiles(r1, r2)
	}
	pos := r1
	for _, seg := range clipped {
		segStart := int32(seg.StartRow)
		segEnd := int32(seg.EndRow)
		if segStart > pos {
			gapEnd := segStart - 1
			if gapEnd > r2 {
				gapEnd = r2
			}
			if !emitTiles(pos, gapEnd) {
				return false
			}
		}
		start := pos
		if segStart > start {
			start = segStart
		}
		end := segEnd
		if end > r2 {
			end = r2
		}
		if start <= end {
			blk := RangeBlock{
				Kind:    BlockColumnSegment,
				SheetID: sheet,
				R1:      start, C1: int32(col),
				R2: end, C2: int32(col),
				Segment:   seg,
				SegOffset: start - seg.StartRow,
			}
			if !fn(blk) {
				return false
			}
		}
		if segEnd+1 > pos {
			pos = segEnd + 1
		}
		if pos > r2 {
			return true
		}
	}
	if pos <= r2 {
		return emitTiles(pos, r2)
	}
	return true
}
