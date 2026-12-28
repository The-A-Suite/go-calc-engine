package engine

import (
	"context"
	"sort"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// CalcMode selects when dirty cells are recalculated.
type CalcMode uint8

const (
	// CalcManual marks edits dirty and recalculates only on an explicit
	// Calculate call. It is the default and preserves explicit-calculation
	// behavior.
	CalcManual CalcMode = iota
	// CalcAuto recalculates pending dirty cells automatically after edits
	// (and before reads).
	CalcAuto
	// CalcAutoExceptTables behaves like CalcAuto but defers data-table bodies
	// until RecalculateTables or an explicit full Calculate.
	CalcAutoExceptTables
)

// SetCalcMode changes the workbook calculation mode. Pending dirty state is
// retained, so switching to an automatic mode may trigger recalculation on the
// next read or mutation commit. Mode changes participate in undo/redo and are
// persisted in snapshots, .calcbin, and .xlsx calcPr.
func (wb *Workbook) SetCalcMode(mode CalcMode) {
	if mode > CalcAutoExceptTables {
		mode = CalcManual
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if wb.calcMode == mode {
		return
	}
	pre := wb.beginFullEditLocked()
	wb.calcMode = mode
	wb.publishLocked()
	wb.commitFullEditLocked("SetCalcMode", pre)
}

// CalcMode reports the active calculation mode.
func (wb *Workbook) CalcMode() CalcMode {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.calcMode
}

// BeginBatch increments the batch depth. While the depth is positive,
// automatic recalculation is deferred so bulk edits coalesce into one wave.
// Calls must be balanced with CommitBatch.
func (wb *Workbook) BeginBatch() {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.batchDepth++
}

// CommitBatch decrements the batch depth and, when the outermost batch closes
// in an automatic calculation mode, runs one coalesced recalculation wave.
func (wb *Workbook) CommitBatch() error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if wb.batchDepth > 0 {
		wb.batchDepth--
	}
	if wb.batchDepth == 0 && wb.calcMode != CalcManual {
		skipTables := wb.skipTablesForAutoLocked()
		if wb.hasPendingAutoWorkLocked(skipTables) {
			_, err := wb.calculateLockedOpts(context.Background(), skipTables)
			return err
		}
	}
	return nil
}

// BatchDepth reports the current batch nesting depth.
func (wb *Workbook) BatchDepth() int {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.batchDepth
}

// RecalculateTables flushes deferred data-table work and pending dirty cells
// with a full recalculation wave. In CalcAutoExceptTables, automatic waves
// defer table bodies until this method or an explicit Calculate runs.
func (wb *Workbook) RecalculateTables() (Patch, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.markAllDirtyLocked()
	return wb.calculateLocked(context.Background())
}

// SetPrecisionAsDisplayed enables or disables Precision As Displayed. When
// enabled, previously stored numeric input values are immediately rounded to
// the precision shown by their cell number formats, and subsequent numeric
// inputs, formula results, and spill ghosts are rounded at commit. Disabling
// leaves already-rounded values as stored. The change is undoable.
func (wb *Workbook) SetPrecisionAsDisplayed(on bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if wb.precisionAsDisplayed == on {
		return
	}
	pre := wb.beginFullEditLocked()
	wb.precisionAsDisplayed = on
	if on {
		wb.roundStoredInputsLocked()
	}
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetPrecisionAsDisplayed", pre)
}

// roundStoredInputsLocked rounds numeric cells already stored on the workbook
// to their format precision. Formula cells, opaque formulas, spill ghosts, and
// CSE/data-table footprint result cells are skipped; their values are refreshed
// by calculation waves or table evaluation with precision applied.
func (wb *Workbook) roundStoredInputsLocked() {
	for key, tile := range wb.tiles {
		sheet := key.Sheet()
		baseRow := key.TileRow() * storage.TileSize
		baseCol := key.TileCol() * storage.TileSize
		for idx := 0; idx < storage.CellsPerTile; idx++ {
			if !tile.IsPopulatedLocal(idx) {
				continue
			}
			v := tile.Cells[idx]
			if v.Type != cell.TypeNumber {
				continue
			}
			row := baseRow + uint32(idx/storage.TileSize)
			col := baseCol + uint32(idx%storage.TileSize)
			if tile.IsGhost(row, col) {
				continue
			}
			c := cell.MakeCoord(sheet, row, col)
			if _, ok := wb.formulas[c]; ok {
				continue
			}
			if _, ok := wb.opaqueFormulas[c]; ok {
				continue
			}
			skip := false
			for _, rect := range wb.arrayRects {
				if coordInRect(c, rect) {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
			for _, dt := range wb.dataTables {
				if coordInRect(c, dt.bodyRect()) {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
			rounded := wb.applyPrecisionLocked(c, v)
			if rounded == v {
				continue
			}
			wb.setValueLocked(c, rounded)
		}
	}
}

// PrecisionAsDisplayed reports whether Precision As Displayed is enabled.
func (wb *Workbook) PrecisionAsDisplayed() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.precisionAsDisplayed
}

// markCellDirtyLocked records that a cell's input value changed so readers of
// that coordinate are scheduled for the next recalculation wave.
func (wb *Workbook) markCellDirtyLocked(c cell.Coord) {
	if wb.dirtyAll {
		return
	}
	wb.dirtyCells[c] = struct{}{}
}

// markFormulaDirtyLocked records that a formula cell must be reevaluated and
// propagated to its dependents.
func (wb *Workbook) markFormulaDirtyLocked(c cell.Coord) {
	if wb.dirtyAll {
		return
	}
	wb.dirtyFormulas[c] = struct{}{}
}

// markAllDirtyLocked forces the next recalculation to be a full workbook wave.
// Cached dynamic reference targets are discarded because every formula will
// be re-evaluated.
func (wb *Workbook) markAllDirtyLocked() {
	if len(wb.dynamicDeps) > 0 {
		wb.dynamicDeps = nil
		wb.depIndex = nil
	}
	if wb.dirtyAll {
		return
	}
	wb.dirtyAll = true
	wb.dirtyCells = make(map[cell.Coord]struct{})
	wb.dirtyFormulas = make(map[cell.Coord]struct{})
}

// clearDirtyLocked resets pending dirty state after a successful wave.
func (wb *Workbook) clearDirtyLocked() {
	wb.dirtyAll = false
	clear(wb.dirtyCells)
	clear(wb.dirtyFormulas)
}

func (wb *Workbook) hasPendingDirtyLocked() bool {
	return wb.dirtyAll || len(wb.dirtyCells) > 0 || len(wb.dirtyFormulas) > 0
}

// hasPendingAutoWorkLocked reports whether an automatic wave has work to do.
// Deferred data-table work counts unless the active mode skips table bodies.
func (wb *Workbook) hasPendingAutoWorkLocked(skipTables bool) bool {
	return wb.hasPendingDirtyLocked() || (!skipTables && wb.tablesDirty)
}

// hasVolatileLocked reports whether any active formula or defined name
// program calls a volatile or dynamic-reference function. The result is
// cached until the formula graph changes.
func (wb *Workbook) hasVolatileLocked() bool {
	if wb.volatileKnown {
		return wb.volatileFlag
	}
	volatile := false
	for c, id := range wb.formulas {
		if p := wb.programs[progKey{id: id, sheet: c.Sheet()}]; p != nil && p.Volatile {
			volatile = true
			break
		}
	}
	if !volatile {
		for _, e := range wb.names {
			if e.prog != nil && e.prog.Volatile {
				volatile = true
				break
			}
		}
	}
	wb.volatileFlag = volatile
	wb.volatileKnown = true
	return volatile
}

// shouldFullRecalcLocked reports whether incremental evaluation is unsafe and
// a full workbook wave is required. Individual volatile/dynamic formulas,
// array/spill footprints, and data tables are handled incrementally by
// dirtyClosureLocked; only an explicit dirty-all state forces a full wave.
func (wb *Workbook) shouldFullRecalcLocked() bool {
	return wb.dirtyAll
}

func (wb *Workbook) skipTablesForAutoLocked() bool {
	return wb.calcMode == CalcAutoExceptTables && len(wb.dataTables) > 0
}

// maybeAutoCalcLocked runs a pending wave in automatic modes when no batch is
// open. Errors are left for explicit Calculate callers.
func (wb *Workbook) maybeAutoCalcLocked() {
	if wb.calcMode == CalcManual || wb.batchDepth > 0 {
		return
	}
	skipTables := wb.skipTablesForAutoLocked()
	if !wb.hasPendingAutoWorkLocked(skipTables) {
		return
	}
	_, _ = wb.calculateLockedOpts(context.Background(), skipTables)
}

// pendingDirtyCountLocked reports how many formula cells are pending
// reevaluation under the current dirty state, including deferred data tables
// whose corners are not already part of the dirty closure.
func (wb *Workbook) pendingDirtyCountLocked() int {
	if wb.dirtyAll {
		return len(wb.formulas)
	}
	count := 0
	var closure dirtyClosure
	hasClosure := false
	if len(wb.dirtyCells) > 0 || len(wb.dirtyFormulas) > 0 {
		closure = wb.dirtyClosureLocked()
		count = closure.count
		hasClosure = true
	}
	if wb.tablesDirty {
		for corner := range wb.dataTables {
			if hasClosure && closure.contains(corner) {
				continue
			}
			count++
		}
	}
	return count
}

// applyPrecisionLocked rounds a numeric value to the displayed precision of
// cell c when Precision As Displayed is active.
func (wb *Workbook) applyPrecisionLocked(c cell.Coord, v cell.CellValue) cell.CellValue {
	if !wb.precisionAsDisplayed || v.Type != cell.TypeNumber {
		return v
	}
	pattern := wb.formatForStyleLocked(wb.effectiveStyleLocked(c))
	rounded, ok := format.RoundToFormat(v.Num, pattern)
	if !ok {
		return v
	}
	if rounded == 0 {
		rounded = 0
	}
	v.Num = rounded
	return v
}

// rectReader records that readerID (a formula cell) reads range rect.
type rectReader struct {
	id   uint32
	rect formula.RangeRect
}

// refEdge is a temporary direct-reference edge collected while building the
// reverse dependency index.
type refEdge struct {
	target cell.Coord
	reader uint32
}

// refSpan maps a tile-local cell index to a run of reader ids sharing it.
type refSpan struct {
	local uint16
	start uint32
	n     uint32
}

// tileRefBucket groups direct-reference readers by tile so closure lookups
// touch a contiguous bucket instead of a coordinate-keyed map per cell.
type tileRefBucket struct {
	spans []refSpan // sorted by local cell index
	ids   []uint32
}

// depIndex is a lazily built reverse precedence index from cell coordinates to
// the formula cells that read them. Ranges are bucketed by 64x64 storage tile
// so small edits only touch intersecting readers. Readers are dense integer
// ids over coordByID so dirty closure BFS uses generation-stamped arrays
// instead of coordinate-keyed maps.
type depIndex struct {
	tileRefs    map[storage.TileKey]*tileRefBucket
	tileReaders map[storage.TileKey][]rectReader
	bigRects    []rectReader
	formulaID   map[cell.Coord]uint32
	coordByID   []cell.Coord
	volatileIDs []uint32 // formula reader ids whose programs are volatile
	volatile    bool
	owners      []footprintOwner        // formula cells overwritten when a footprint cell is edited
	inner       map[cell.Coord][]uint32 // formula ids inside a footprint anchor's rectangle
	stamps      []uint32
	gen         uint32
	edges       []refEdge // builder scratch
}

// footprintOwner associates a CSE array footprint or data-table body with the
// formula cell that rewrites its contents on the next evaluation.
type footprintOwner struct {
	id   uint32
	rect formula.RangeRect
}

// programUsesVolatileLocked reports whether prog calls a volatile/dynamic
// function directly or through referenced defined names / closure bodies.
func (wb *Workbook) programUsesVolatileLocked(nameSheet uint16, prog *formula.Program, visited map[string]bool) bool {
	if prog == nil {
		return false
	}
	if prog.Volatile {
		return true
	}
	for _, nr := range prog.Names {
		target := nameSheet
		if nr.Sheet >= 0 {
			target = uint16(nr.Sheet)
		}
		_, entry, ok := wb.resolveNameLocked(target, nr.Name)
		if !ok {
			continue
		}
		if visited[entry.key] {
			continue
		}
		visited[entry.key] = true
		ctx := wb.nameContextFor(entry, target)
		if wb.programUsesVolatileLocked(ctx, wb.nameProgFor(entry, target), visited) {
			return true
		}
	}
	for i := range prog.Lambdas {
		if body := prog.Lambdas[i].Body; body != nil {
			if wb.programUsesVolatileLocked(nameSheet, body, visited) {
				return true
			}
		}
	}
	return false
}

const maxIndexedRangeTiles = 4096

func (wb *Workbook) ensureDepIndexLocked() *depIndex {
	if wb.depIndex != nil {
		return wb.depIndex
	}
	idx := &depIndex{
		tileReaders: make(map[storage.TileKey][]rectReader),
		formulaID:   make(map[cell.Coord]uint32, len(wb.formulas)),
		coordByID:   make([]cell.Coord, 0, len(wb.formulas)),
	}
	var coords []cell.Coord
	if !wb.graphDirty && wb.nodesCache != nil {
		coords = wb.nodesCache
	} else {
		coords = wb.sortedFormulaCells()
	}
	for _, c := range coords {
		id, ok := wb.formulas[c]
		if !ok {
			continue
		}
		prog := wb.programs[progKey{id: id, sheet: c.Sheet()}]
		if prog == nil {
			continue
		}
		rid := uint32(len(idx.coordByID))
		idx.formulaID[c] = rid
		idx.coordByID = append(idx.coordByID, c)
		if wb.programUsesVolatileLocked(c.Sheet(), prog, make(map[string]bool)) {
			idx.volatileIDs = append(idx.volatileIDs, rid)
		}
		idx.addProgram(wb, rid, c, c.Sheet(), prog, make(map[string]bool))
		// Cached OFFSET/INDIRECT targets are ordinary readers of every cell in
		// their resolved rectangles, including constant cells.
		for _, rect := range wb.dynamicDeps[c] {
			idx.addRangeReader(rect, rid)
		}
	}
	for _, e := range wb.names {
		if e.prog != nil && e.prog.Volatile {
			idx.volatile = true
		}
	}
	// Blocked spill anchors must be retried whenever a dirty closure runs:
	// any cell inside their would-be footprint can become the new first blocker
	// (or clear the old one), so re-evaluate them like volatile cells instead
	// of only tracking the last recorded blocker.
	for anchor := range wb.spillBlockers {
		if id, ok := idx.formulaID[anchor]; ok {
			idx.volatileIDs = append(idx.volatileIDs, id)
		}
	}
	// Data table body results depend on their margin values in addition to the
	// corner formula's own precedents; associate margin reads with the corner
	// formula reader so edits dirty the table and its body readers.
	for _, dt := range wb.dataTables {
		id, ok := idx.formulaID[dt.Formula]
		if !ok {
			continue
		}
		sheet := dt.Formula.Sheet()
		if dt.HasRowInput && dt.R1 > 0 {
			idx.addRangeReader(formula.RangeRect{
				Sheet: sheet, R1: dt.R1 - 1, C1: dt.C1,
				R2: dt.R1 - 1, C2: dt.C2,
			}, id)
		}
		if dt.HasColInput && dt.C1 > 0 {
			idx.addRangeReader(formula.RangeRect{
				Sheet: sheet, R1: dt.R1, C1: dt.C1 - 1,
				R2: dt.R2, C2: dt.C1 - 1,
			}, id)
		}
		// Body cells are overwritten by the next table evaluation, so an edit
		// inside the body must dirty the corner formula to refresh the table.
		idx.owners = append(idx.owners, footprintOwner{id: id, rect: dt.bodyRect()})
	}
	// CSE array footprint cells are overwritten by the anchor's next
	// evaluation; editing one must dirty the anchor so incremental waves match
	// full recalculation.
	for anchor, rect := range wb.arrayRects {
		if id, ok := idx.formulaID[anchor]; ok {
			idx.owners = append(idx.owners, footprintOwner{id: id, rect: rect})
		}
	}
	idx.inner = make(map[cell.Coord][]uint32)
	addInner := func(anchor cell.Coord, rect formula.RangeRect) {
		if _, ok := idx.formulaID[anchor]; !ok {
			return
		}
		var inner []uint32
		for id, c := range idx.coordByID {
			if coordInRect(c, rect) {
				if c != anchor {
					inner = append(inner, uint32(id))
				}
			}
		}
		if len(inner) > 0 {
			idx.inner[anchor] = inner
		}
	}
	for anchor, rect := range wb.arrayRects {
		addInner(anchor, rect)
	}
	for _, dt := range wb.dataTables {
		addInner(dt.Formula, dt.bodyRect())
	}
	idx.buildRefIndex()
	wb.depIndex = idx
	return idx
}

func (idx *depIndex) addCellReader(target cell.Coord, reader uint32) {
	idx.edges = append(idx.edges, refEdge{target: target, reader: reader})
}

// buildRefIndex converts collected direct-reference edges into tile-bucketed
// sorted span tables.
func (idx *depIndex) buildRefIndex() {
	edges := idx.edges
	idx.edges = nil
	if len(edges) == 0 {
		return
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].target < edges[j].target })
	buckets := make(map[storage.TileKey]*tileRefBucket)
	for _, e := range edges {
		key := storage.MakeTileKey(e.target.Sheet(), e.target.Row(), e.target.Col())
		b := buckets[key]
		if b == nil {
			b = &tileRefBucket{}
			buckets[key] = b
		}
		local := uint16(storage.LocalIndex(e.target.Row(), e.target.Col()))
		n := len(b.spans)
		if n > 0 && b.spans[n-1].local == local {
			b.spans[n-1].n++
		} else {
			b.spans = append(b.spans, refSpan{local: local, start: uint32(len(b.ids)), n: 1})
		}
		b.ids = append(b.ids, e.reader)
	}
	idx.tileRefs = buckets
}

// refReaders returns the formula ids directly referencing x.
func (idx *depIndex) refReaders(x cell.Coord) []uint32 {
	if idx.tileRefs == nil {
		return nil
	}
	b := idx.tileRefs[storage.MakeTileKey(x.Sheet(), x.Row(), x.Col())]
	if b == nil {
		return nil
	}
	local := uint16(storage.LocalIndex(x.Row(), x.Col()))
	lo, hi := 0, len(b.spans)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if b.spans[mid].local < local {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(b.spans) && b.spans[lo].local == local {
		s := b.spans[lo]
		return b.ids[s.start : s.start+s.n]
	}
	return nil
}

func (idx *depIndex) addRangeReader(rect formula.RangeRect, reader uint32) {
	rr := rectReader{id: reader, rect: rect}
	tr1, tr2 := rect.R1>>storage.TileBits, rect.R2>>storage.TileBits
	tc1, tc2 := rect.C1>>storage.TileBits, rect.C2>>storage.TileBits
	tiles := int64(tr2-tr1+1) * int64(tc2-tc1+1)
	if tiles > maxIndexedRangeTiles {
		idx.bigRects = append(idx.bigRects, rr)
		return
	}
	for tr := tr1; tr <= tr2; tr++ {
		for tc := tc1; tc <= tc2; tc++ {
			key := storage.MakeTileKey(rect.Sheet, tr<<storage.TileBits, tc<<storage.TileBits)
			idx.tileReaders[key] = append(idx.tileReaders[key], rr)
		}
	}
}

// addProgram registers all precedents read by prog on behalf of reader. at is
// the formula cell coordinate (for implicit table context), while nameSheet is
// the sheet context used to resolve unqualified defined names.
func (idx *depIndex) addProgram(wb *Workbook, reader uint32, at cell.Coord, nameSheet uint16, prog *formula.Program, visited map[string]bool) {
	if prog == nil {
		return
	}
	if prog.Volatile {
		idx.volatile = true
	}
	for _, ref := range prog.Refs {
		idx.addCellReader(ref, reader)
	}
	for _, r := range prog.Ranges {
		idx.addRangeReader(r, reader)
	}
	for _, r := range prog.Ranges3D {
		for _, rect := range r.Rects() {
			idx.addRangeReader(rect, reader)
		}
	}
	for _, sr := range prog.StructRefs {
		if rect, ec := formula.ResolveStructRef(tableSource{wb}, sr, at, true); ec == cell.ErrNone {
			idx.addRangeReader(rect, reader)
		}
	}
	for _, nr := range prog.Names {
		target := nameSheet
		if nr.Sheet >= 0 {
			target = uint16(nr.Sheet)
		}
		_, entry, ok := wb.resolveNameLocked(target, nr.Name)
		if ok {
			if visited[entry.key] {
				continue
			}
			visited[entry.key] = true
			ctx := wb.nameContextFor(entry, target)
			idx.addProgram(wb, reader, at, ctx, wb.nameProgFor(entry, target), visited)
			continue
		}
		if t, ok := wb.tableLocked(nr.Name); ok {
			if rect, ok := formula.ResolveTableData(tableBinding(t)); ok {
				idx.addRangeReader(rect, reader)
			}
		}
	}
	for i := range prog.Lambdas {
		if body := prog.Lambdas[i].Body; body != nil {
			idx.addProgram(wb, reader, at, nameSheet, body, visited)
		}
	}
}

// readersOf returns formula cells whose programs read coordinate x.
func (idx *depIndex) readersOf(x cell.Coord) []cell.Coord {
	var out []cell.Coord
	for _, id := range idx.refReaders(x) {
		out = append(out, idx.coordByID[id])
	}
	key := storage.MakeTileKey(x.Sheet(), (x.Row()>>storage.TileBits)<<storage.TileBits, (x.Col()>>storage.TileBits)<<storage.TileBits)
	for _, rr := range idx.tileReaders[key] {
		if coordInRect(x, rr.rect) {
			out = append(out, idx.coordByID[rr.id])
		}
	}
	for _, rr := range idx.bigRects {
		if coordInRect(x, rr.rect) {
			out = append(out, idx.coordByID[rr.id])
		}
	}
	return out
}

// readersOfRect returns formula cells whose programs read any cell in rect.
func (idx *depIndex) readersOfRect(rect formula.RangeRect) []cell.Coord {
	var out []cell.Coord
	for tr := rect.R1 >> storage.TileBits; tr <= rect.R2>>storage.TileBits; tr++ {
		for tc := rect.C1 >> storage.TileBits; tc <= rect.C2>>storage.TileBits; tc++ {
			key := storage.MakeTileKey(rect.Sheet, tr<<storage.TileBits, tc<<storage.TileBits)
			for _, rr := range idx.tileReaders[key] {
				if rectsIntersect(rect, rr.rect) {
					out = append(out, idx.coordByID[rr.id])
				}
			}
		}
	}
	for _, rr := range idx.bigRects {
		if rectsIntersect(rect, rr.rect) {
			out = append(out, idx.coordByID[rr.id])
		}
	}
	area := int64(rect.R2-rect.R1+1) * int64(rect.C2-rect.C1+1)
	if area <= 4096 {
		for r := rect.R1; r <= rect.R2; r++ {
			for c := rect.C1; c <= rect.C2; c++ {
				coord := cell.MakeCoord(rect.Sheet, r, c)
				for _, id := range idx.refReaders(coord) {
					out = append(out, idx.coordByID[id])
				}
			}
		}
	}
	return out
}

// dirtyClosure is the result of a dirty-dependency BFS. count is the number of
// dirty formula cells; nodes returns them on demand in dep-index order.
type dirtyClosure struct {
	idx   *depIndex
	gen   uint32
	count int
}

// contains reports whether the closure includes formula cell c.
func (d dirtyClosure) contains(c cell.Coord) bool {
	if d.idx == nil {
		return false
	}
	id, ok := d.idx.formulaID[c]
	return ok && d.idx.stamps[id] == d.gen
}

func (d dirtyClosure) nodes() []cell.Coord {
	if d.count == 0 {
		if d.idx != nil {
			return nil
		}
		return make([]cell.Coord, 0)
	}
	if d.idx == nil {
		return nil
	}
	out := make([]cell.Coord, 0, d.count)
	for id, c := range d.idx.coordByID {
		if d.idx.stamps[id] == d.gen {
			out = append(out, c)
		}
	}
	return out
}

// dirtyClosureLocked returns the formula cells that must be reevaluated to
// reflect pending edits, including transitive readers through direct refs,
// ranges, names, structured references, and spill/CSE anchors.
func (wb *Workbook) dirtyClosureLocked() dirtyClosure {
	if wb.dirtyAll {
		return dirtyClosure{count: len(wb.formulas)}
	}
	if len(wb.dirtyCells) == 0 && len(wb.dirtyFormulas) == 0 && !wb.hasVolatileLocked() {
		return dirtyClosure{}
	}
	idx := wb.ensureDepIndexLocked()
	idx.gen++
	if idx.gen == 0 {
		clear(idx.stamps)
		idx.gen = 1
	}
	gen := idx.gen
	if len(idx.stamps) < len(idx.coordByID) {
		ns := make([]uint32, len(idx.coordByID))
		copy(ns, idx.stamps)
		idx.stamps = ns
	}
	stamps := idx.stamps
	queue := wb.closureQueueBuf[:0]
	count := 0
	mark := func(id uint32) {
		if stamps[id] == gen {
			return
		}
		stamps[id] = gen
		count++
		queue = append(queue, id)
	}
	for _, id := range idx.volatileIDs {
		mark(id)
	}
	hasTileReaders := len(idx.tileReaders) > 0
	hasBigRects := len(idx.bigRects) > 0
	var lastRefKey storage.TileKey
	var lastRefBucket *tileRefBucket
	haveRefBucket := false
	expandCoord := func(x cell.Coord) {
		if idx.tileRefs != nil {
			key := storage.MakeTileKey(x.Sheet(), x.Row(), x.Col())
			if !haveRefBucket || key != lastRefKey {
				lastRefKey = key
				lastRefBucket = idx.tileRefs[key]
				haveRefBucket = true
			}
			if b := lastRefBucket; b != nil {
				local := uint16(storage.LocalIndex(x.Row(), x.Col()))
				lo, hi := 0, len(b.spans)
				for lo < hi {
					mid := int(uint(lo+hi) >> 1)
					if b.spans[mid].local < local {
						lo = mid + 1
					} else {
						hi = mid
					}
				}
				if lo < len(b.spans) && b.spans[lo].local == local {
					s := b.spans[lo]
					for _, id := range b.ids[s.start : s.start+s.n] {
						mark(id)
					}
				}
			}
		}
		if hasTileReaders || hasBigRects {
			key := storage.MakeTileKey(x.Sheet(), (x.Row()>>storage.TileBits)<<storage.TileBits, (x.Col()>>storage.TileBits)<<storage.TileBits)
			for _, rr := range idx.tileReaders[key] {
				if coordInRect(x, rr.rect) {
					mark(rr.id)
				}
			}
			for _, rr := range idx.bigRects {
				if coordInRect(x, rr.rect) {
					mark(rr.id)
				}
			}
		}
	}
	markRectReaders := func(rect formula.RangeRect) {
		for _, r := range idx.readersOfRect(rect) {
			if id, ok := idx.formulaID[r]; ok {
				mark(id)
			}
		}
	}
	markFootprintReaders := func(x cell.Coord) {
		if rec, ok := wb.spills[x]; ok {
			markRectReaders(rec.rect)
		}
		if rect, ok := wb.arrayRects[x]; ok {
			markRectReaders(rect)
			// Overlapping CSE footprints overwrite shared cells in schedule
			// order; dirty the overlapping anchors too so the partial wave
			// reproduces cold ordering.
			for other, orect := range wb.arrayRects {
				if other == x || !rectsIntersect(rect, orect) {
					continue
				}
				if id, ok := idx.formulaID[other]; ok {
					mark(id)
				}
			}
		}
		if dt, ok := wb.dataTables[x]; ok {
			markRectReaders(dt.bodyRect())
		}
		for _, innerID := range idx.inner[x] {
			mark(innerID)
		}
	}
	markFootprintOwners := func(x cell.Coord) {
		for _, o := range idx.owners {
			if coordInRect(x, o.rect) {
				mark(o.id)
			}
		}
	}
	for c := range wb.dirtyCells {
		expandCoord(c)
		markFootprintReaders(c)
		markFootprintOwners(c)
	}
	for c := range wb.dirtyFormulas {
		if id, ok := idx.formulaID[c]; ok {
			mark(id)
		} else {
			expandCoord(c)
		}
		markFootprintReaders(c)
		markFootprintOwners(c)
	}
	for i := 0; i < len(queue); i++ {
		id := queue[i]
		x := idx.coordByID[id]
		expandCoord(x)
		markFootprintReaders(x)
		markFootprintOwners(x)
	}
	wb.closureQueueBuf = queue
	return dirtyClosure{idx: idx, gen: gen, count: count}
}
