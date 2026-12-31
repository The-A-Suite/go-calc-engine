package engine

import (
	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// SpillRange implements formula.SpillResolver for the live workbook source.
// CSE array formulas also expose their fixed footprint to the `#` operator.
// SpillBlocker reports the cell blocking anchor's spilled array when anchor
// holds #SPILL!. It returns false when anchor is not a blocked spill anchor.
func (wb *Workbook) SpillBlocker(anchor cell.Coord) (cell.Coord, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	blocker, ok := wb.spillBlockers[anchor]
	return blocker, ok
}

// SpillBlocker reports the blocking cell for a blocked spill anchor from the
// snapshot.
func (s *Snapshot) SpillBlocker(anchor cell.Coord) (cell.Coord, bool) {
	blocker, ok := s.SpillBlockers[anchor]
	return blocker, ok
}

func (s liveSource) SpillRange(c cell.Coord) (formula.RangeRect, bool) {
	if rec, ok := s.wb.spills[c]; ok {
		return rec.rect, true
	}
	if rect, ok := s.wb.arrayRects[c]; ok {
		return rect, true
	}
	return formula.RangeRect{}, false
}

func rectsIntersect(a, b formula.RangeRect) bool {
	if a.Sheet != b.Sheet {
		return false
	}
	return a.R1 <= b.R2 && b.R1 <= a.R2 && a.C1 <= b.C2 && b.C1 <= a.C2
}

func coordInRect(c cell.Coord, r formula.RangeRect) bool {
	return c.Sheet() == r.Sheet && c.Row() >= r.R1 && c.Row() <= r.R2 && c.Col() >= r.C1 && c.Col() <= r.C2
}

// isGhostLocked reports whether c is an active spill ghost cell.
func (wb *Workbook) isGhostLocked(c cell.Coord) bool {
	t := wb.tiles[storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())]
	return t != nil && t.IsGhost(c.Row(), c.Col())
}

// spillOwnerLocked returns the anchor whose active spill covers c, if any.
func (wb *Workbook) spillOwnerLocked(c cell.Coord) (cell.Coord, bool) {
	for anchor, rec := range wb.spills {
		if coordInRect(c, rec.rect) {
			return anchor, true
		}
	}
	return 0, false
}

// checkMoveSourceGhostsLocked rejects moving spill ghost cells unless their
// anchor is also inside the moved rectangle. Moving a whole spill moves the
// anchor formula, which recreates the ghosts at the destination; moving only
// part of a spill cannot cut the source values because the anchor keeps
// spilling them.
func (wb *Workbook) checkMoveSourceGhostsLocked(sheet uint16, r1, c1, r2, c2 uint32) error {
	for r := r1; r <= r2; r++ {
		for c := c1; c <= c2; c++ {
			coord := cell.MakeCoord(sheet, r, c)
			if !wb.isGhostLocked(coord) {
				continue
			}
			owner, ok := wb.spillOwnerLocked(coord)
			if !ok || !inRect(sheet, r1, c1, r2, c2, owner) {
				return ErrSpillProtected
			}
		}
	}
	return nil
}

// clearSpillLocked removes the spill owned by anchor and clears its ghost
// cells back to Empty. Cells now owned by another active CSE array footprint or
// spill record only lose their ghost bit so the other record's value survives.
func (wb *Workbook) clearSpillLocked(anchor cell.Coord) {
	delete(wb.spillBlockers, anchor)
	rec, ok := wb.spills[anchor]
	if !ok {
		return
	}
	delete(wb.spills, anchor)
	rect := rec.rect
	for r := rect.R1; r <= rect.R2; r++ {
		for c := rect.C1; c <= rect.C2; c++ {
			coord := cell.MakeCoord(rect.Sheet, r, c)
			if coord == anchor {
				continue
			}
			key := storage.MakeTileKey(coord.Sheet(), coord.Row(), coord.Col())
			if wb.tiles[key] == nil {
				continue
			}
			tw := wb.tileForWrite(coord)
			if !tw.IsGhost(coord.Row(), coord.Col()) {
				continue
			}
			tw.ClearGhost(coord.Row(), coord.Col())
			ownedElsewhere := false
			for other, ar := range wb.arrayRects {
				if other != anchor && coordInRect(coord, ar) {
					ownedElsewhere = true
					break
				}
			}
			if !ownedElsewhere {
				for other, otherRec := range wb.spills {
					if other != anchor && coordInRect(coord, otherRec.rect) {
						ownedElsewhere = true
						break
					}
				}
			}
			if !ownedElsewhere {
				tw.Set(coord.Row(), coord.Col(), cell.NewEmpty())
			}
		}
	}
}

// writeGhostLocked writes a ghost cell value and marks it as spill-owned.
func (wb *Workbook) writeGhostLocked(coord cell.Coord, v cell.CellValue) {
	if v.Type == cell.TypeNumber {
		v = wb.applyPrecisionLocked(coord, v)
	}
	tw := wb.tileForWrite(coord)
	tw.Set(coord.Row(), coord.Col(), v)
	tw.SetGhost(coord.Row(), coord.Col())
}

func normalizeStored(v cell.CellValue) cell.CellValue {
	if v.Type == cell.TypeOmitted {
		return cell.NewEmpty()
	}
	if v.Type == cell.TypeNumber && v.Num == 0 {
		v.Num = 0
	}
	return v
}

// commitScalarLocked stores a scalar formula result at anchor, clearing any
// previous spill footprint.
func (wb *Workbook) commitScalarLocked(anchor cell.Coord, v cell.CellValue) {
	if len(wb.spills) > 0 || len(wb.spillBlockers) > 0 {
		wb.clearSpillLocked(anchor)
	}
	switch v.Type {
	case cell.TypeArray, cell.TypeReference, cell.TypeLambda, cell.TypeEntity:
		v = cell.NewError(cell.ErrValue)
	case cell.TypeEmpty:
		// A scalar formula whose result is a reference to a blank cell
		// (=A1, =IF(TRUE,A1,"") with blank A1, =INDEX(x,1) over a blank)
		// evaluates to numeric 0 in Excel rather than a blank cell.
		v = cell.NewNumber(0)
	}
	wb.setCellValueLocked(anchor, normalizeStored(v))
}

// commitArrayLocked commits a dynamic array result at anchor. Overlapping
// anchors resolve upper-left-first; a blocked anchor receives #SPILL! and
// creates no ghost cells.
func (wb *Workbook) commitArrayLocked(anchor cell.Coord, rows, cols int, data []cell.CellValue) {
	wb.clearSpillLocked(anchor)
	if rows <= 0 || cols <= 0 {
		wb.setCellValueLocked(anchor, cell.NewError(cell.ErrCalc))
		return
	}
	for _, el := range data {
		if el.Type == cell.TypeArray {
			wb.setCellValueLocked(anchor, cell.NewError(cell.ErrCalc))
			return
		}
		if el.Type == cell.TypeReference || el.Type == cell.TypeLambda || el.Type == cell.TypeEntity {
			wb.setCellValueLocked(anchor, cell.NewError(cell.ErrValue))
			return
		}
	}
	r2 := int64(anchor.Row()) + int64(rows) - 1
	c2 := int64(anchor.Col()) + int64(cols) - 1
	if r2 >= int64(cell.MaxRows) || c2 >= int64(cell.MaxCols) {
		delete(wb.spillBlockers, anchor)
		wb.setCellValueLocked(anchor, cell.NewError(cell.ErrSpill))
		return
	}
	rect := formula.RangeRect{
		Sheet: anchor.Sheet(),
		R1:    anchor.Row(), C1: anchor.Col(),
		R2: uint32(r2), C2: uint32(c2),
	}

	blocked := false
	var blocker cell.Coord
	hasBlocker := false
	var evict []cell.Coord
	for other, rec := range wb.spills {
		if other == anchor || !rectsIntersect(rect, rec.rect) {
			continue
		}
		if other < anchor {
			blocked = true
			blocker = other
			hasBlocker = true
			break
		}
		evict = append(evict, other)
	}
	if blocked {
		delete(wb.spillBlockers, anchor)
		if hasBlocker {
			wb.spillBlockers[anchor] = blocker
		}
		wb.setCellValueLocked(anchor, cell.NewError(cell.ErrSpill))
		return
	}

	// Blockers: formula cells anywhere in the target rect and non-empty cells
	// not owned by spill records we are about to evict.
	for r := rect.R1; r <= rect.R2 && !blocked; r++ {
		for c := rect.C1; c <= rect.C2; c++ {
			coord := cell.MakeCoord(rect.Sheet, r, c)
			if coord == anchor {
				continue
			}
			if _, isFormula := wb.formulas[coord]; isFormula {
				blocked = true
				blocker = coord
				hasBlocker = true
				break
			}
			// A CSE array footprint always blocks a spill, independent of
			// whether its result has been committed yet in this wave.
			inArrayRect := false
			for _, ar := range wb.arrayRects {
				if coordInRect(coord, ar) {
					inArrayRect = true
					break
				}
			}
			if inArrayRect {
				blocked = true
				blocker = coord
				hasBlocker = true
				break
			}
			if v := wb.cellLocked(coord); v.Type != cell.TypeEmpty {
				ownedByEvict := false
				for _, o := range evict {
					if coordInRect(coord, wb.spills[o].rect) {
						ownedByEvict = true
						break
					}
				}
				if !ownedByEvict {
					blocked = true
					blocker = coord
					hasBlocker = true
					break
				}
			}
		}
	}
	if blocked {
		delete(wb.spillBlockers, anchor)
		if hasBlocker {
			wb.spillBlockers[anchor] = blocker
		}
		wb.setCellValueLocked(anchor, cell.NewError(cell.ErrSpill))
		return
	}

	wb.blockSegmentsForRectLocked(rect)
	for _, o := range evict {
		wb.clearSpillLocked(o)
		wb.spillBlockers[o] = anchor
		wb.setCellValueLocked(o, cell.NewError(cell.ErrSpill))
	}

	for i, val := range data {
		val = normalizeStored(val)
		r := anchor.Row() + uint32(i/cols)
		c := anchor.Col() + uint32(i%cols)
		coord := cell.MakeCoord(anchor.Sheet(), r, c)
		if i == 0 {
			wb.setCellValueLocked(coord, val)
			continue
		}
		wb.writeGhostLocked(coord, val)
	}
	var arrayHandle storage.Handle
	if wb.durable != nil && len(data) > 0 {
		copied := make([]cell.CellValue, len(data))
		for i, v := range data {
			copied[i] = normalizeStored(v)
		}
		arrayHandle = wb.durable.Alloc(&formula.ArrayMatrix{Rows: rows, Cols: cols, Data: copied})
		if wb.spillSlabHandles == nil {
			wb.spillSlabHandles = make(map[storage.Handle]struct{})
		}
		wb.spillSlabHandles[arrayHandle] = struct{}{}
	}
	wb.spills[anchor] = &spillRecord{rect: rect, arrayHandle: arrayHandle}
}

// passSnapshot captures pre-pass values for the formula nodes (in node order)
// plus any spill/CSE/data-table footprint cells not in nodes.
type passSnapshot struct {
	nodes []cell.Coord
	vals  []cell.CellValue
	extra map[cell.Coord]cell.CellValue
}

// cellValsLocked reads the values of coords in order, reusing the last tile
// pointer (and column segment) so sorted coordinate runs stay cache-local.
func (wb *Workbook) cellValsLocked(coords []cell.Coord, out []cell.CellValue) {
	var reader cellValueReader
	reader.reset(wb)
	for i, c := range coords {
		out[i] = reader.at(c)
	}
}

// cellValueReader reads cell values with single-entry tile and column-segment
// caches for coordinate-ordered scans.
type cellValueReader struct {
	wb       *Workbook
	tileKey  storage.TileKey
	tile     *storage.Tile
	tileGen  uint64
	haveTile bool

	hasSegs bool
	segKey  storage.ColumnKey
	segList []*storage.ColumnSegment
	segLast *storage.ColumnSegment
	segGen  uint64
	haveSeg bool
}

func (r *cellValueReader) reset(wb *Workbook) {
	r.wb = wb
	r.hasSegs = len(wb.segments) > 0
	r.haveTile = false
	r.haveSeg = false
	r.segGen = wb.segGen
}

func (r *cellValueReader) at(c cell.Coord) cell.CellValue {
	if r.hasSegs {
		ck := storage.ColumnKey{Sheet: c.Sheet(), Col: c.Col()}
		if !r.haveSeg || r.segKey != ck || r.segGen != r.wb.segGen {
			r.segKey = ck
			r.segList = r.wb.segments[ck]
			r.segGen = r.wb.segGen
			r.segLast = nil
			r.haveSeg = true
		}
		if len(r.segList) > 0 {
			var seg *storage.ColumnSegment
			row := c.Row()
			if last := r.segLast; last != nil && last.ContainsRow(row) {
				seg = last
			} else if idx := findSegmentIndex(r.segList, row); idx >= 0 {
				seg = r.segList[idx]
				r.segLast = seg
			}
			if seg != nil {
				j := seg.Index(row)
				if seg.ValidMask[j>>6]&(uint64(1)<<uint(j&63)) != 0 {
					return cell.NewNumber(seg.Values[j])
				}
				return cell.NewEmpty()
			}
		}
	}
	key := storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())
	if !r.haveTile || r.tileKey != key || r.tileGen != r.wb.tileGen {
		r.tileKey = key
		r.tile = r.wb.tiles[key]
		r.tileGen = r.wb.tileGen
		r.haveTile = true
	}
	if r.tile == nil {
		return cell.NewEmpty()
	}
	return r.tile.Get(c.Row(), c.Col())
}

// passCellsLocked lists every cell whose value a recalculation pass can write:
// formula cells, spill ghosts, and CSE array footprints.
func (wb *Workbook) passCellsLocked(nodes []cell.Coord) passSnapshot {
	return wb.passCellsIntoLocked(nodes, make([]cell.CellValue, len(nodes)))
}

// capturePassCellsLocked is passCellsLocked with a reused value buffer for
// the wave's initial snapshot (valid until the next capture under wb.mu).
func (wb *Workbook) capturePassCellsLocked(nodes []cell.Coord) passSnapshot {
	buf := wb.initialValsBuf
	if cap(buf) < len(nodes) {
		buf = make([]cell.CellValue, len(nodes))
	} else {
		buf = buf[:len(nodes)]
	}
	wb.initialValsBuf = buf
	return wb.passCellsIntoLocked(nodes, buf)
}

func (wb *Workbook) passCellsIntoLocked(nodes []cell.Coord, vals []cell.CellValue) passSnapshot {
	ps := passSnapshot{
		nodes: nodes,
		vals:  vals,
	}
	wb.cellValsLocked(nodes, ps.vals)
	if len(wb.spills) == 0 && len(wb.arrayRects) == 0 && len(wb.dataTables) == 0 {
		return ps
	}
	nodeSet := make(map[cell.Coord]struct{}, len(nodes))
	for _, c := range nodes {
		nodeSet[c] = struct{}{}
	}
	extra := make(map[cell.Coord]cell.CellValue)
	addRect := func(rect formula.RangeRect) {
		for r := rect.R1; r <= rect.R2; r++ {
			for c := rect.C1; c <= rect.C2; c++ {
				coord := cell.MakeCoord(rect.Sheet, r, c)
				if _, ok := nodeSet[coord]; ok {
					continue
				}
				if _, ok := extra[coord]; !ok {
					extra[coord] = wb.cellLocked(coord)
				}
			}
		}
	}
	for _, rec := range wb.spills {
		addRect(rec.rect)
	}
	for _, rect := range wb.arrayRects {
		addRect(rect)
	}
	for _, dt := range wb.dataTables {
		addRect(dt.bodyRect())
	}
	if len(extra) > 0 {
		ps.extra = extra
	}
	return ps
}

// programReadsRect reports whether prog (including closure bodies) directly
// references any cell inside r.
func (wb *Workbook) programReadsRect(prog *formula.Program, at cell.Coord, r formula.RangeRect) bool {
	for _, ref := range prog.Refs {
		if coordInRect(ref, r) {
			return true
		}
	}
	for _, rr := range prog.Ranges {
		if rectsIntersect(rr, r) {
			return true
		}
	}
	for _, rr := range prog.Ranges3D {
		for _, rect := range rr.Rects() {
			if rectsIntersect(rect, r) {
				return true
			}
		}
	}
	for _, sr := range prog.StructRefs {
		rect, ec := formula.ResolveStructRef(tableSource{wb}, sr, at, true)
		if ec == cell.ErrNone && rectsIntersect(rect, r) {
			return true
		}
	}
	for i := range prog.Lambdas {
		if body := prog.Lambdas[i].Body; body != nil && wb.programReadsRect(body, at, r) {
			return true
		}
	}
	return false
}

// spillDependentsLocked returns formula cells whose programs read any cell in
// the spill rectangle.
func (wb *Workbook) spillDependentsLocked(anchor cell.Coord, rect formula.RangeRect, nodes []cell.Coord) []cell.Coord {
	var out []cell.Coord
	for _, f := range nodes {
		if f == anchor {
			continue
		}
		prog := wb.programs[progKey{id: wb.formulas[f], sheet: f.Sheet()}]
		if prog == nil {
			continue
		}
		if wb.programReadsRect(prog, f, rect) {
			out = append(out, f)
		}
	}
	return out
}

// clearArrayRectsLocked removes a CSE array formula ownership record and
// clears its non-anchor footprint cells.
func (wb *Workbook) clearArrayRectsLocked(anchor cell.Coord) {
	rect, ok := wb.arrayRects[anchor]
	if !ok {
		return
	}
	delete(wb.arrayRects, anchor)
	for r := rect.R1; r <= rect.R2; r++ {
		for c := rect.C1; c <= rect.C2; c++ {
			coord := cell.MakeCoord(rect.Sheet, r, c)
			if coord == anchor {
				continue
			}
			if _, isFormula := wb.formulas[coord]; isFormula {
				continue
			}
			wb.setCellValueLocked(coord, cell.NewEmpty())
		}
	}
}

// commitCSEArrayDataLocked writes an already-materialized result into a CSE
// footprint, filling unfilled cells with #N/A and rejecting nested arrays.
func (wb *Workbook) commitCSEArrayDataLocked(anchor cell.Coord, rect formula.RangeRect, rows, cols int, data []cell.CellValue) {
	wb.clearSpillLocked(anchor)
	rectRows := int(rect.R2-rect.R1) + 1
	rectCols := int(rect.C2-rect.C1) + 1
	var nestedErr cell.CellValue
	hasNestedErr := false
	for _, el := range data {
		if el.Type == cell.TypeArray {
			nestedErr, hasNestedErr = cell.NewError(cell.ErrCalc), true
			break
		}
		if el.Type == cell.TypeReference || el.Type == cell.TypeLambda || el.Type == cell.TypeEntity {
			nestedErr, hasNestedErr = cell.NewError(cell.ErrValue), true
			break
		}
	}
	for r := range rectRows {
		for c := range rectCols {
			coord := cell.MakeCoord(rect.Sheet, rect.R1+uint32(r), rect.C1+uint32(c))
			var v cell.CellValue
			switch {
			case hasNestedErr:
				if r == 0 && c == 0 {
					v = nestedErr
				} else {
					v = cell.NewError(cell.ErrNA)
				}
			case r < rows && c < cols:
				v = data[r*cols+c]
			default:
				v = cell.NewError(cell.ErrNA)
			}
			wb.setCellValueLocked(coord, normalizeStored(v))
		}
	}
}
