package engine

import (
	"sort"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

type formulaRangeStats = formula.RangeStats

// ScanRange implements formula.RangeScanner for the live workbook source.
func (s liveSource) ScanRange(sheet uint16, r1, c1, r2, c2 uint32, visit func(cell.CellValue)) {
	scanTiles(s.wb.tiles, s.wb.segments, sheet, r1, c1, r2, c2, visit)
}

// ScanRange implements formula.RangeScanner for immutable snapshots.
func (s *Snapshot) ScanRange(sheet uint16, r1, c1, r2, c2 uint32, visit func(cell.CellValue)) {
	scanTiles(s.Tiles, s.ColumnSegments, sheet, r1, c1, r2, c2, visit)
}

// RangeStats implements formula.RangeStatsSource for the live source.
func (s liveSource) RangeStats(sheet uint16, r1, c1, r2, c2 uint32) formulaRangeStats {
	return scanRangeStats(s.wb.tiles, s.wb.segments, sheet, r1, c1, r2, c2)
}

// RangeStats implements formula.RangeStatsSource for snapshots.
func (s *Snapshot) RangeStats(sheet uint16, r1, c1, r2, c2 uint32) formulaRangeStats {
	return scanRangeStats(s.Tiles, s.ColumnSegments, sheet, r1, c1, r2, c2)
}

// scanRangeStats aggregates numeric cells and records the first error in
// row-major order, skipping tile-level empty regions. Promoted ColumnSegments
// feed numeric runs through a tight masked loop.
func scanRangeStats(tiles map[storage.TileKey]*storage.Tile, segments map[storage.ColumnKey][]*storage.ColumnSegment, sheet uint16, r1, c1, r2, c2 uint32) formulaRangeStats {
	var st formulaRangeStats
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	acc := func(v cell.CellValue) {
		switch v.Type {
		case cell.TypeNumber:
			if st.Count == 0 || v.Num < st.Min {
				st.Min = v.Num
			}
			if st.Count == 0 || v.Num > st.Max {
				st.Max = v.Num
			}
			st.Sum += v.Num
			st.Count++
		case cell.TypeError:
			if !st.HasErr {
				st.HasErr = true
				st.Err = v
			}
		}
	}
	if c1 == c2 {
		if len(segments) > 0 {
			if list := segments[storage.ColumnKey{Sheet: sheet, Col: c1}]; len(list) > 0 {
				scanColumnStatsWithSegments(tiles, list, sheet, c1, r1, r2, &st, acc)
				return st
			}
		}
		scanTileColumnStats(tiles, sheet, c1, r1, r2, acc)
		return st
	}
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
		for tc := c1 >> storage.TileBits; tc <= c2>>storage.TileBits; tc++ {
			tileColStart := tc << storage.TileBits
			cStart := tileColStart
			if cStart < c1 {
				cStart = c1
			}
			cEnd := tileColStart + storage.TileSize - 1
			if cEnd > c2 {
				cEnd = c2
			}
			t := tiles[storage.MakeTileKey(sheet, tileRowStart, tileColStart)]
			if t == nil {
				continue
			}
			for r := rStart; r <= rEnd; r++ {
				base := storage.LocalIndex(r, 0)
				for c := cStart; c <= cEnd; c++ {
					acc(t.Cells[base+int(c&(storage.TileSize-1))])
				}
			}
		}
	}
	return st
}

// scanColumnStatsWithSegments walks a single column combining promoted segment
// runs with tile fallback for gaps.
func scanColumnStatsWithSegments(tiles map[storage.TileKey]*storage.Tile, list []*storage.ColumnSegment, sheet uint16, col, r1, r2 uint32, st *formulaRangeStats, acc func(cell.CellValue)) {
	row := r1
	for row <= r2 {
		idx := sort.Search(len(list), func(i int) bool { return int64(list[i].EndRow) >= int64(row) })
		if idx >= len(list) || int64(list[idx].StartRow) > int64(r2) {
			scanTileColumnStats(tiles, sheet, col, row, r2, acc)
			break
		}
		seg := list[idx]
		if int64(seg.StartRow) > int64(row) {
			gapEnd := uint32(int64(seg.StartRow) - 1)
			if gapEnd > r2 {
				gapEnd = r2
			}
			scanTileColumnStats(tiles, sheet, col, row, gapEnd, acc)
			row = gapEnd + 1
			if row > r2 {
				break
			}
		}
		end := uint32(seg.EndRow)
		if end > r2 {
			end = r2
		}
		accumulateSegment(seg, row, end, st)
		row = end + 1
	}
}

func scanTileColumnStats(tiles map[storage.TileKey]*storage.Tile, sheet uint16, c1, r1, r2 uint32, acc func(cell.CellValue)) {
	off := int(c1 & (storage.TileSize - 1))
	colTile := c1 &^ uint32(storage.TileSize-1)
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
		t := tiles[storage.MakeTileKey(sheet, tileRowStart, colTile)]
		if t == nil {
			continue
		}
		for r := rStart; r <= rEnd; r++ {
			acc(t.Cells[storage.LocalIndex(r, 0)+off])
		}
	}
}

// scanTiles visits every cell in the rectangle row-major, grouping work by
// tiles (or column segments for single-column ranges) to avoid per-cell map
// lookups.
func scanTiles(tiles map[storage.TileKey]*storage.Tile, segments map[storage.ColumnKey][]*storage.ColumnSegment, sheet uint16, r1, c1, r2, c2 uint32, visit func(cell.CellValue)) {
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if c1 == c2 && len(segments) > 0 {
		if list := segments[storage.ColumnKey{Sheet: sheet, Col: c1}]; len(list) > 0 {
			scanColumnTilesWithSegments(tiles, list, sheet, c1, r1, r2, visit)
			return
		}
	}
	empty := cell.NewEmpty()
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
		for tc := c1 >> storage.TileBits; tc <= c2>>storage.TileBits; tc++ {
			tileColStart := tc << storage.TileBits
			cStart := tileColStart
			if cStart < c1 {
				cStart = c1
			}
			cEnd := tileColStart + storage.TileSize - 1
			if cEnd > c2 {
				cEnd = c2
			}
			t := tiles[storage.MakeTileKey(sheet, tileRowStart, tileColStart)]
			if t == nil {
				for r := rStart; r <= rEnd; r++ {
					for c := cStart; c <= cEnd; c++ {
						visit(empty)
					}
				}
				continue
			}
			for r := rStart; r <= rEnd; r++ {
				base := storage.LocalIndex(r, 0)
				for c := cStart; c <= cEnd; c++ {
					visit(t.Cells[base+int(c&(storage.TileSize-1))])
				}
			}
		}
	}
}

func scanColumnTilesWithSegments(tiles map[storage.TileKey]*storage.Tile, list []*storage.ColumnSegment, sheet uint16, col, r1, r2 uint32, visit func(cell.CellValue)) {
	empty := cell.NewEmpty()
	row := r1
	for row <= r2 {
		idx := sort.Search(len(list), func(i int) bool { return int64(list[i].EndRow) >= int64(row) })
		if idx >= len(list) || int64(list[idx].StartRow) > int64(r2) {
			scanTileColumnValues(tiles, sheet, col, row, r2, visit)
			break
		}
		seg := list[idx]
		if int64(seg.StartRow) > int64(row) {
			gapEnd := uint32(int64(seg.StartRow) - 1)
			if gapEnd > r2 {
				gapEnd = r2
			}
			scanTileColumnValues(tiles, sheet, col, row, gapEnd, visit)
			row = gapEnd + 1
			if row > r2 {
				break
			}
		}
		end := uint32(seg.EndRow)
		if end > r2 {
			end = r2
		}
		start := int(row) - int(seg.StartRow)
		stop := int(end) - int(seg.StartRow) + 1
		values := seg.Values
		mask := seg.ValidMask
		for i := start; i < stop; i++ {
			if mask[i>>6]&(uint64(1)<<uint(i&63)) != 0 {
				visit(cell.NewNumber(values[i]))
			} else {
				visit(empty)
			}
		}
		row = end + 1
	}
}

func scanTileColumnValues(tiles map[storage.TileKey]*storage.Tile, sheet uint16, col, r1, r2 uint32, visit func(cell.CellValue)) {
	empty := cell.NewEmpty()
	off := int(col & (storage.TileSize - 1))
	colTile := col &^ uint32(storage.TileSize-1)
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
		t := tiles[storage.MakeTileKey(sheet, tileRowStart, colTile)]
		if t == nil {
			for r := rStart; r <= rEnd; r++ {
				visit(empty)
			}
			continue
		}
		for r := rStart; r <= rEnd; r++ {
			visit(t.Cells[storage.LocalIndex(r, 0)+off])
		}
	}
}
