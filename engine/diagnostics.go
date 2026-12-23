package engine

import (
	"sort"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// Precedents returns the direct cell precedents referenced by the formula at
// coord, including cells read through ranges, structured references, defined
// names, and lambda bodies. Whole-column/row ranges contribute their populated
// cells rather than every coordinate in the sheet dimension. Results are
// sorted and unique.
func (wb *Workbook) Precedents(coord cell.Coord) []cell.Coord {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	id, ok := wb.formulas[coord]
	if !ok {
		return nil
	}
	prog := wb.programs[progKey{id: id, sheet: coord.Sheet()}]
	if prog == nil {
		return nil
	}
	set := make(map[cell.Coord]struct{})
	visited := make(map[string]bool)
	wb.collectPrecedentCellsLocked(coord.Sheet(), coord, prog, set, visited)
	out := make([]cell.Coord, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (wb *Workbook) collectPrecedentCellsLocked(nameSheet uint16, at cell.Coord, prog *formula.Program, set map[cell.Coord]struct{}, visited map[string]bool) {
	if prog == nil {
		return
	}
	for _, ref := range prog.Refs {
		set[ref] = struct{}{}
	}
	for _, r := range prog.Ranges {
		wb.addPrecedentRangeCellsLocked(r, set)
	}
	for _, r := range prog.Ranges3D {
		for _, rect := range r.Rects() {
			wb.addPrecedentRangeCellsLocked(rect, set)
		}
	}
	for _, sr := range prog.StructRefs {
		if rect, ec := formula.ResolveStructRef(tableSource{wb}, sr, at, true); ec == cell.ErrNone {
			wb.addPrecedentRangeCellsLocked(rect, set)
		}
	}
	for _, nr := range prog.Names {
		target := nameSheet
		if nr.Sheet >= 0 {
			target = uint16(nr.Sheet)
		}
		if _, entry, ok := wb.resolveNameLocked(target, nr.Name); ok {
			if visited[entry.key] {
				continue
			}
			visited[entry.key] = true
			ctx := wb.nameContextFor(entry, target)
			wb.collectPrecedentCellsLocked(ctx, at, wb.nameProgFor(entry, target), set, visited)
			continue
		}
		if t, ok := wb.tableLocked(nr.Name); ok {
			if rect, ok := formula.ResolveTableData(tableBinding(t)); ok {
				wb.addPrecedentRangeCellsLocked(rect, set)
			}
		}
	}
	for i := range prog.Lambdas {
		if body := prog.Lambdas[i].Body; body != nil {
			wb.collectPrecedentCellsLocked(nameSheet, at, body, set, visited)
		}
	}
}

func (wb *Workbook) addPrecedentRangeCellsLocked(rect formula.RangeRect, set map[cell.Coord]struct{}) {
	wholeCol := rect.R1 == 0 && rect.R2 == cell.MaxRows-1
	wholeRow := rect.C1 == 0 && rect.C2 == cell.MaxCols-1
	if wholeCol || wholeRow {
		// Avoid expanding a million-cell dimension; include existing populated
		// and formula cells inside the range.
		for key, tile := range wb.tiles {
			if key.Sheet() != rect.Sheet {
				continue
			}
			baseRow := key.TileRow() * storage.TileSize
			baseCol := key.TileCol() * storage.TileSize
			if baseRow > rect.R2 || baseRow+storage.TileSize-1 < rect.R1 ||
				baseCol > rect.C2 || baseCol+storage.TileSize-1 < rect.C1 {
				continue
			}
			for idx := 0; idx < storage.CellsPerTile; idx++ {
				if tile.PopulatedMask[idx>>6]&(uint64(1)<<(uint(idx)&63)) == 0 {
					continue
				}
				row := baseRow + uint32(idx/storage.TileSize)
				col := baseCol + uint32(idx%storage.TileSize)
				coord := cell.MakeCoord(rect.Sheet, row, col)
				if coordInRect(coord, rect) {
					set[coord] = struct{}{}
				}
			}
		}
		for c := range wb.formulas {
			if coordInRect(c, rect) {
				set[c] = struct{}{}
			}
		}
		for c := range wb.opaqueFormulas {
			if coordInRect(c, rect) {
				set[c] = struct{}{}
			}
		}
		return
	}
	for r := rect.R1; r <= rect.R2; r++ {
		for c := rect.C1; c <= rect.C2; c++ {
			set[cell.MakeCoord(rect.Sheet, r, c)] = struct{}{}
		}
	}
}

// Dependents returns the formula cells that directly reference coord, including
// readers through ranges, defined names, structured references, and spill/CSE
// footprints anchored at coord. Results are sorted and unique.
func (wb *Workbook) Dependents(coord cell.Coord) []cell.Coord {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	idx := wb.ensureDepIndexLocked()
	readers := idx.readersOf(coord)
	if rec, ok := wb.spills[coord]; ok {
		readers = append(readers, idx.readersOfRect(rec.rect)...)
	}
	if rect, ok := wb.arrayRects[coord]; ok {
		readers = append(readers, idx.readersOfRect(rect)...)
	}
	set := make(map[cell.Coord]struct{}, len(readers))
	for _, r := range readers {
		if _, ok := wb.formulas[r]; ok {
			set[r] = struct{}{}
		}
	}
	out := make([]cell.Coord, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
