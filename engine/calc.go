package engine

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// PatchCell records a single cell whose value changed during a recalculation.
type PatchCell struct {
	Coord cell.Coord
	Old   cell.CellValue
	New   cell.CellValue
}

// Patch is a deterministic, coordinate-sorted set of changes plus wave
// metadata.
type Patch struct {
	SchemaVersion uint16
	Epoch         uint64
	DurationNs    int64
	DirtyCount    int
	EvalCount     int
	Cells         []PatchCell
}

// RecalcPatch is the exported recalculation-diff type.
type RecalcPatch = Patch

// CellPatch is one changed cell in a RecalcPatch.
type CellPatch = PatchCell

// tileReadCache remembers the tile of the most recent cell read. Coordinate
// runs from a single evaluation loop usually hit the same 64x64 tile, avoiding
// a map lookup per operand. The cache is refreshed whenever a tile map entry
// is replaced (tileGen changes).
type tileReadCache struct {
	key  storage.TileKey
	tile *storage.Tile
	gen  uint64
	ok   bool

	segKey  storage.ColumnKey
	segList []*storage.ColumnSegment
	segGen  uint64
	segLast *storage.ColumnSegment
	segOK   bool
}

// liveSource reads the mutable tile grid during a single-threaded calculation.
type liveSource struct {
	wb    *Workbook
	cache *tileReadCache
}

func (s liveSource) CellAt(c cell.Coord) cell.CellValue {
	if len(s.wb.calcWatch) != 0 {
		if _, watched := s.wb.calcWatch[c]; watched {
			s.wb.calcWatchHits[c] = struct{}{}
		}
	}
	if s.cache != nil && len(s.wb.segments) > 0 {
		ck := storage.ColumnKey{Sheet: c.Sheet(), Col: c.Col()}
		if !s.cache.segOK || s.cache.segKey != ck || s.cache.segGen != s.wb.segGen {
			s.cache.segKey = ck
			s.cache.segList = s.wb.segments[ck]
			s.cache.segGen = s.wb.segGen
			s.cache.segLast = nil
			s.cache.segOK = true
		}
		list := s.cache.segList
		if len(list) > 0 {
			row := c.Row()
			var seg *storage.ColumnSegment
			if last := s.cache.segLast; last != nil && last.ContainsRow(row) {
				seg = last
			} else if idx := findSegmentIndex(list, row); idx >= 0 {
				seg = list[idx]
				s.cache.segLast = seg
			}
			if seg != nil {
				i := seg.Index(row)
				if seg.ValidMask[i>>6]&(uint64(1)<<uint(i&63)) != 0 {
					return cell.NewNumber(seg.Values[i])
				}
				return cell.NewEmpty()
			}
		}
	}
	key := storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())
	var t *storage.Tile
	if s.cache != nil && s.cache.ok && s.cache.key == key && s.cache.gen == s.wb.tileGen {
		t = s.cache.tile
	} else {
		t = s.wb.tiles[key]
		if s.cache != nil {
			s.cache.key = key
			s.cache.tile = t
			s.cache.gen = s.wb.tileGen
			s.cache.ok = true
		}
	}
	if t == nil {
		return cell.NewEmpty()
	}
	return t.Get(c.Row(), c.Col())
}

// SheetID resolves a sheet name for INDIRECT's sheet-qualified text.
func (s liveSource) SheetID(name string) (uint16, bool) { return s.wb.sheetIDLocked(name) }

func (s liveSource) SheetCount() int { return len(s.wb.sheets) }

func (s liveSource) FileName() string { return s.wb.fileName }

func (s liveSource) SheetName(sheet uint16) string {
	if int(sheet) < len(s.wb.sheets) {
		return s.wb.sheets[sheet].Name
	}
	return ""
}

func (s liveSource) FormulaText(c cell.Coord) (string, bool) {
	if id, ok := s.wb.formulas[c]; ok {
		return s.wb.in.Get(id), true
	}
	if id, ok := s.wb.opaqueFormulas[c]; ok {
		return s.wb.in.Get(id), true
	}
	return "", false
}

func (s liveSource) ColumnWidth(sheet uint16, col uint32) (float64, bool) {
	w, ok := s.wb.sheetMeta[sheet].ColWidths[col]
	return w, ok
}

func (s liveSource) CellFormat(c cell.Coord) string {
	return s.wb.formatForStyleLocked(s.wb.effectiveStyleLocked(c))
}

func (s liveSource) CellInfo(c cell.Coord) formula.CellInfo {
	return s.wb.cellInfoLocked(c)
}

// AggregateFormula implements formula.AggregateFormulaResolver from compiled
// formula programs.
func (s liveSource) AggregateFormula(c cell.Coord) formula.AggregateSet {
	return s.wb.aggregateFormulaLocked(c)
}

func (s liveSource) RowHidden(sheet uint16, row uint32) bool {
	return s.wb.sheetMeta[sheet].HiddenRows[row]
}

// FilterHiddenRows exposes rows hidden specifically by an active AutoFilter
// for SUBTOTAL/AGGREGATE filter-hidden row semantics.
func (s liveSource) FilterHiddenRows(sheet uint16) map[uint32]bool {
	return s.wb.filterHidden[sheet]
}

func (s liveSource) ColHidden(sheet uint16, col uint32) bool {
	return s.wb.sheetMeta[sheet].HiddenCols[col]
}

// RangeVersion combines the mutation versions of all tiles intersecting the
// rectangle so lookup caches invalidate when any key cell changes.
func (s liveSource) RangeVersion(sheet uint16, r1, c1, r2, c2 uint32) uint64 {
	return tileRangeVersion(s.wb.tiles, sheet, r1, c1, r2, c2)
}

// RangeVersion combines the mutation versions of the snapshot tiles
// intersecting the rectangle. Published snapshot tiles are immutable, so
// lookup indices stay valid across runs against the same snapshot.
func (s *Snapshot) RangeVersion(sheet uint16, r1, c1, r2, c2 uint32) uint64 {
	return tileRangeVersion(s.Tiles, sheet, r1, c1, r2, c2)
}

func tileRangeVersion(tiles map[storage.TileKey]*storage.Tile, sheet uint16, r1, c1, r2, c2 uint32) uint64 {
	var h uint64 = 14695981039346656037
	for tr := r1 >> storage.TileBits; tr <= r2>>storage.TileBits; tr++ {
		for tc := c1 >> storage.TileBits; tc <= c2>>storage.TileBits; tc++ {
			var v uint64
			if t := tiles[storage.MakeTileKey(sheet, tr<<storage.TileBits, tc<<storage.TileBits)]; t != nil {
				v = t.MutationVersion
			}
			h ^= v + 0x9e3779b97f4a7c15 + (h << 6) + (h >> 2)
		}
	}
	return h
}

// Calculate recalculates every formula cell in dependency order and returns
// the changed cells. Call PublishSnapshot to materialize an immutable snapshot
// of the resulting state on demand; previously published snapshots stay
// immutable via copy-on-write tiles and column segments.
func (wb *Workbook) Calculate() (Patch, error) {
	return wb.CalculateContext(context.Background())
}

// CalculateContext recalculates every formula cell in dependency order. Cyclic
// strongly-connected components are zeroed in non-iterative mode or solved to
// convergence / #NUM! in iterative mode. Cancellation rolls the live workbook
// state back to the pre-wave values and leaves the published snapshot intact.
func (wb *Workbook) CalculateContext(ctx context.Context) (Patch, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.calculateLocked(ctx)
}

// calculateLocked performs a recalculation wave; callers must hold wb.mu.
func (wb *Workbook) calculateLocked(ctx context.Context) (Patch, error) {
	return wb.calculateLockedOpts(ctx, false)
}

// calculateLockedOpts recalculates the workbook, optionally skipping data
// tables (CalcAutoExceptTables automatic waves defer them until
// RecalculateTables or an explicit Calculate).
func (wb *Workbook) calculateLockedOpts(ctx context.Context, skipTables bool) (Patch, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	startTime := time.Now()
	if err := ctx.Err(); err != nil {
		return Patch{}, err
	}
	if len(wb.columnFormulas) > 0 {
		wb.syncColumnFormulasLocked()
	}

	wb.epoch++
	if wb.randomEntropy {
		wb.rngSalt = randomEntropyUint64()
	} else {
		wb.rngSalt = 0
	}
	wb.in.SetEpoch(wb.epoch)
	if wb.in.NeedsSweep() {
		wb.sweepInternerLocked(wb.epoch)
	}
	wb.rebuildFilterHiddenLocked()
	if !skipTables && wb.tablesDirty {
		wb.tablesDirty = false
		wb.markAllDirtyLocked()
	}
	var patch Patch
	var nodes []cell.Coord
	var staticAdj map[cell.Coord][]cell.Coord
	var schedule []passTask
	var partialRank map[cell.Coord]int
	var partialComps [][]cell.Coord
	var ws waveState
	var acct *calcAccounting
	var mainVM *formula.VM
	partial := false
	passes := 0
	converged := false
	var finalDynamicRanges map[cell.Coord][]formula.RangeRect
	var waveNow time.Time
	waveNowReady := false

	// A partial wave can change spill/array footprints and thereby make new
	// formula readers dirty. Retry the partial wave with those readers added
	// instead of falling back to a full workbook recalculation.
	for attempt := 0; ; attempt++ {
		nodes = nil
		staticAdj = nil
		schedule = nil
		partialRank = nil
		partialComps = nil
		partial = false

		if wb.shouldFullRecalcLocked() {
			var err error
			nodes, staticAdj, err = wb.ensureFullGraphLocked()
			if err != nil {
				return patch, err
			}
			schedule = wb.staticSchedule
		} else {
			closure := wb.dirtyClosureLocked()
			if closure.count > 0 {
				if closure.count == len(wb.formulas) {
					// Every formula is dirty: reuse the full cached graph/schedule.
					var err error
					nodes, staticAdj, err = wb.ensureFullGraphLocked()
					if err != nil {
						return patch, err
					}
					schedule = wb.staticSchedule
				} else {
					partial = true
					nodes = closure.nodes()
					sort.Slice(nodes, func(i, j int) bool { return nodes[i] < nodes[j] })
					if _, _, err := wb.ensureFullGraphLocked(); err != nil {
						return patch, err
					}
					// Restrict the static precedence graph to the dirty closure:
					// clean formula precedents already hold correct values and
					// impose no ordering constraint inside the partial wave.
					staticAdj = make(map[cell.Coord][]cell.Coord, len(nodes))
					for _, c := range nodes {
						prec := wb.staticAdjCache[c]
						if len(prec) == 0 {
							continue
						}
						for _, dep := range prec {
							if id, ok := closure.idx.formulaID[dep]; !ok || closure.idx.stamps[id] != closure.gen {
								continue
							}
							staticAdj[c] = append(staticAdj[c], dep)
						}
					}
					partialComps = stronglyConnected(nodes, staticAdj)
					// Evaluate the dirty subset in the same task order as the
					// full static schedule so side-effecting overlapping
					// footprints keep cold-recalculation parity.
					nodeSet := make(map[cell.Coord]struct{}, len(nodes))
					for _, c := range nodes {
						nodeSet[c] = struct{}{}
					}
					schedule = filterPassTasks(wb.staticSchedule, nodeSet)
					partialRank = partialScheduleRank(wb.staticSchedule)
				}
			}
		}
		if len(nodes) == 0 {
			wb.clearDirtyLocked()
			wb.finishCalcStatsLocked(newCalcAccounting(), nodes, 0, time.Since(startTime), false)
			patch.SchemaVersion = statsSchemaVersion
			patch.Epoch = wb.epoch
			patch.DurationNs = time.Since(startTime).Nanoseconds()
			return patch, nil
		}
		if len(wb.segDirtyCols) > 0 {
			wb.promoteDirtyColumnsLocked()
		}
		if len(wb.formulas) > 0 {
			wb.promoteReferencedColumnsLocked()
		}
		ws = wb.captureWaveStateLocked(nodes)
		if !waveNowReady {
			if wb.clock != nil {
				waveNow = wb.clock()
			}
			waveNowReady = true
		}
		mainVM = wb.newCalcVM(ctx, waveNow)
		mainVM.EnableLocalInterning()
		acct = newCalcAccounting()
		if partial {
			for _, comp := range partialComps {
				acct.noteSCC(len(comp))
			}
		} else if wb.staticMaxSCC > 0 {
			acct.noteSCC(wb.staticMaxSCC)
		}
		passes = 0
		var nodeSet map[cell.Coord]struct{}
		ensureNodeSet := func() map[cell.Coord]struct{} {
			if nodeSet == nil {
				nodeSet = make(map[cell.Coord]struct{}, len(nodes))
				for _, c := range nodes {
					nodeSet[c] = struct{}{}
				}
			}
			return nodeSet
		}

		// Dynamic references (OFFSET/INDIRECT) and dynamic array spill
		// footprints are discovered while evaluating. Cached dynamic targets
		// seed the first pass so unchanged waves reuse the previous edges
		// instead of rediscovering them; extra passes then run only while
		// values or edges still change.
		converged = false
		dynamicAdj := wb.seedDynamicEdgesLocked(nodes)
		finalDynamicRanges = wb.seedDynamicRangesLocked(nodes)
		maxPasses := wb.dynamicPassBudget(len(nodes))
		for pass := 0; pass < maxPasses; pass++ {
			passes++
			if err := ctx.Err(); err != nil {
				wb.finishCalcStatsLocked(acct, nodes, passes, time.Since(startTime), true)
				wb.rollbackWaveStateLocked(ws)
				return Patch{}, err
			}
			adj := staticAdj
			comps := partialComps
			if len(dynamicAdj) > 0 || (comps == nil && schedule == nil) {
				adj = mergeAdjacency(staticAdj, dynamicAdj, nodes)
				comps = stronglyConnected(nodes, adj)
				for _, comp := range comps {
					acct.noteSCC(len(comp))
				}
			}
			passBefore := ws.initial
			if pass > 0 {
				passBefore = wb.passCellsLocked(nodes)
			}
			nextDynamic := make(map[cell.Coord][]cell.Coord)

			if err := wb.runPassLocked(ctx, nodes, adj, comps, schedule, partialRank, dynamicAdj, nextDynamic, finalDynamicRanges, mainVM, waveNow, acct); err != nil {
				wb.finishCalcStatsLocked(acct, nodes, passes, time.Since(startTime), ctx.Err() != nil)
				wb.rollbackWaveStateLocked(ws)
				if ctxErr := ctx.Err(); ctxErr != nil {
					return Patch{}, ctxErr
				}
				return Patch{}, err
			}
			if !skipTables && len(wb.dataTables) > 0 {
				if err := wb.computeDataTablesLocked(ctx, waveNow); err != nil {
					wb.finishCalcStatsLocked(acct, nodes, passes, time.Since(startTime), ctx.Err() != nil)
					wb.rollbackWaveStateLocked(ws)
					if ctxErr := ctx.Err(); ctxErr != nil {
						return Patch{}, ctxErr
					}
					return Patch{}, err
				}
				ns := ensureNodeSet()
				for formulaCoord, dt := range wb.dataTables {
					if _, inNodes := ns[formulaCoord]; !inNodes {
						continue
					}
					for _, dep := range wb.spillDependentsLocked(formulaCoord, dt.bodyRect(), nodes) {
						addDynamicDep(nextDynamic, dep, formulaCoord)
					}
				}
			}

			// Formula cells that read a spill or CSE footprint depend on its
			// anchor so later passes order them after the anchor.
			if len(wb.spills) > 0 {
				ns := ensureNodeSet()
				for anchor, rec := range wb.spills {
					if _, inNodes := ns[anchor]; !inNodes {
						continue
					}
					for _, dep := range wb.spillDependentsLocked(anchor, rec.rect, nodes) {
						addDynamicDep(nextDynamic, dep, anchor)
					}
				}
			}
			if len(wb.arrayRects) > 0 {
				ns := ensureNodeSet()
				for anchor, rect := range wb.arrayRects {
					if _, inNodes := ns[anchor]; !inNodes {
						continue
					}
					readers := wb.spillDependentsLocked(anchor, rect, nodes)
					for _, dep := range readers {
						addDynamicDep(nextDynamic, dep, anchor)
					}
					// A non-reading formula inside a CSE footprint is overwritten
					// by the anchor's result. Order it before the anchor so
					// partial waves match full-recalculation ordering.
					for _, f := range nodes {
						if f == anchor || !coordInRect(f, rect) {
							continue
						}
						isReader := false
						for _, r := range readers {
							if r == f {
								isReader = true
								break
							}
						}
						if !isReader {
							addDynamicDep(nextDynamic, anchor, f)
						}
					}
				}
			}
			// Overlapping CSE footprints overwrite shared cells in evaluation
			// order; order overlapping anchors by coordinate so partial and
			// full waves agree regardless of unrelated dependency layers.
			if len(wb.arrayRects) > 1 {
				ns := ensureNodeSet()
				anchors := make([]cell.Coord, 0, len(wb.arrayRects))
				for anchor := range wb.arrayRects {
					if _, inNodes := ns[anchor]; inNodes {
						anchors = append(anchors, anchor)
					}
				}
				sort.Slice(anchors, func(i, j int) bool { return anchors[i] < anchors[j] })
				for i := 0; i < len(anchors); i++ {
					for j := 0; j < i; j++ {
						if rectsIntersect(wb.arrayRects[anchors[i]], wb.arrayRects[anchors[j]]) {
							addDynamicDep(nextDynamic, anchors[i], anchors[j])
						}
					}
				}
			}

			if len(nextDynamic) == 0 {
				converged = true
				break
			}
			depsChanged := !dynamicAdjEqual(dynamicAdj, nextDynamic)
			changed := false
			if !depsChanged {
				changed = wb.passChangedLocked(passBefore)
			}
			dynamicAdj = nextDynamic
			if !changed && !depsChanged {
				converged = true
				break
			}
		}
		if err := ctx.Err(); err != nil {
			wb.finishCalcStatsLocked(acct, nodes, passes, time.Since(startTime), true)
			wb.rollbackWaveStateLocked(ws)
			return Patch{}, err
		}
		if partial {
			extra := wb.spillExpansionReadersLocked(ws, nodes)
			if len(extra) > 0 {
				wb.rollbackWaveStateLocked(ws)
				if attempt >= 8 {
					wb.markAllDirtyLocked()
					continue
				}
				for _, r := range extra {
					wb.markFormulaDirtyLocked(r)
				}
				continue
			}
		}
		break
	}
	if skipTables && len(wb.dataTables) > 0 {
		wb.tablesDirty = true
	}
	if wb.applyDynamicDepsLocked(nodes, finalDynamicRanges) {
		wb.depIndex = nil
	}
	if wb.footprintMetadataChangedLocked(ws) {
		wb.depIndex = nil
	}
	wb.clearDirtyLocked()
	if !converged {
		for _, c := range nodes {
			if _, ok := wb.formulas[c]; ok {
				wb.dirtyFormulas[c] = struct{}{}
			}
		}
	}
	wb.promoteAfterWaveLocked()
	wb.sweepDurableHandlesLocked()
	duration := time.Since(startTime)
	wb.finishCalcStatsLocked(acct, nodes, passes, duration, false)
	patch.SchemaVersion = statsSchemaVersion
	patch.Epoch = wb.epoch
	patch.DurationNs = duration.Nanoseconds()
	patch.DirtyCount = len(nodes)
	patch.EvalCount = acct.cellsEvaluated

	patch.Cells = make([]PatchCell, 0, len(nodes))
	{
		var reader cellValueReader
		reader.reset(wb)
		for i, c := range nodes {
			final := reader.at(c)
			old := ws.initial.vals[i]
			if final != old {
				patch.Cells = append(patch.Cells, PatchCell{Coord: c, Old: old, New: final})
			}
		}
	}
	hasFootprints := ws.initial.extra != nil || len(wb.spills) > 0 || len(wb.arrayRects) > 0 || len(wb.dataTables) > 0
	if hasFootprints {
		seen := make(map[cell.Coord]struct{}, len(nodes)+len(ws.initial.extra))
		for _, c := range nodes {
			seen[c] = struct{}{}
		}
		for c, old := range ws.initial.extra {
			seen[c] = struct{}{}
			final := wb.cellLocked(c)
			if final != old {
				patch.Cells = append(patch.Cells, PatchCell{Coord: c, Old: old, New: final})
			}
		}
		addFootprint := func(rect formula.RangeRect) {
			for r := rect.R1; r <= rect.R2; r++ {
				for cc := rect.C1; cc <= rect.C2; cc++ {
					c := cell.MakeCoord(rect.Sheet, r, cc)
					if _, ok := seen[c]; ok {
						continue
					}
					seen[c] = struct{}{}
					old := cell.NewEmpty()
					if v, ok := ws.initial.extra[c]; ok {
						old = v
					}
					final := wb.cellLocked(c)
					if final != old {
						patch.Cells = append(patch.Cells, PatchCell{Coord: c, Old: old, New: final})
					}
				}
			}
		}
		for _, rec := range wb.spills {
			addFootprint(rec.rect)
		}
		for _, rect := range wb.arrayRects {
			addFootprint(rect)
		}
		for _, dt := range wb.dataTables {
			addFootprint(dt.bodyRect())
		}
		sort.Slice(patch.Cells, func(i, j int) bool {
			return patch.Cells[i].Coord < patch.Cells[j].Coord
		})
	}
	if wb.in.NeedsSweep() {
		wb.sweepInternerLocked(wb.epoch)
	}
	return patch, nil
}

// ensureFullGraphLocked builds (or returns cached) full-workbook precedence
// adjacency and static pass schedule. It is shared by full waves and partial
// waves that need precedents for their dirty subset.
func (wb *Workbook) ensureFullGraphLocked() ([]cell.Coord, map[cell.Coord][]cell.Coord, error) {
	if !wb.graphDirty && wb.staticAdjCache != nil {
		return wb.nodesCache, wb.staticAdjCache, nil
	}
	nodes := wb.sortedFormulaCells()
	adj := make(map[cell.Coord][]cell.Coord, len(nodes))
	volatile := false
	for _, c := range nodes {
		prog := wb.programs[progKey{id: wb.formulas[c], sheet: c.Sheet()}]
		if prog == nil {
			return nil, nil, fmt.Errorf("engine: missing compiled program for formula cell")
		}
		if prog.Volatile {
			volatile = true
		}
		adj[c] = wb.precedentsLocked(c, prog)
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
	if len(nodes) > 0 {
		comps := stronglyConnected(nodes, adj)
		sched, err := buildPassTasks(nodes, adj, comps)
		if err != nil {
			return nil, nil, err
		}
		if err := wb.fillScheduleProgramsLocked(sched); err != nil {
			return nil, nil, err
		}
		wb.staticSchedule = sched
		wb.staticMaxSCC = 0
		for _, comp := range comps {
			if len(comp) > wb.staticMaxSCC {
				wb.staticMaxSCC = len(comp)
			}
		}
	}
	wb.staticAdjCache = adj
	wb.nodesCache = nodes
	colCounts := make(map[storage.ColumnKey]int)
	for _, c := range nodes {
		colCounts[storage.ColumnKey{Sheet: c.Sheet(), Col: c.Col()}]++
	}
	cols := make([]colCount, 0, len(colCounts))
	for k, n := range colCounts {
		cols = append(cols, colCount{key: k, n: n})
	}
	sort.Slice(cols, func(i, j int) bool {
		if cols[i].key.Sheet != cols[j].key.Sheet {
			return cols[i].key.Sheet < cols[j].key.Sheet
		}
		return cols[i].key.Col < cols[j].key.Col
	})
	wb.formulaCols = cols
	wb.graphDirty = false
	return nodes, adj, nil
}

// precedentsLocked returns the formula cells that a cell's program depends on,
// expanding defined names recursively.
func (wb *Workbook) precedentsLocked(c cell.Coord, prog *formula.Program) []cell.Coord {
	set := make(map[cell.Coord]struct{})
	visited := make(map[string]bool)
	wb.collectPrecedents(c.Sheet(), c, prog, set, visited)

	out := make([]cell.Coord, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// collectPrecedents adds direct, table-structured, and named precedents to set.
// nameSheet is the context used to resolve unqualified names inside prog; at is
// the formula cell whose row/sheet resolves implicit and this-row table refs.
func (wb *Workbook) collectPrecedents(nameSheet uint16, at cell.Coord, prog *formula.Program, set map[cell.Coord]struct{}, visited map[string]bool) {
	if prog == nil {
		return
	}
	for _, ref := range prog.Refs {
		if _, ok := wb.formulas[ref]; ok {
			set[ref] = struct{}{}
		}
	}
	for _, r := range prog.Ranges {
		wb.addRangePrecedentsLocked(r, set)
	}
	for _, r := range prog.Ranges3D {
		for _, rect := range r.Rects() {
			wb.addRangePrecedentsLocked(rect, set)
		}
	}
	for _, sr := range prog.StructRefs {
		if r, ec := formula.ResolveStructRef(tableSource{wb}, sr, at, true); ec == cell.ErrNone {
			wb.addRangePrecedentsLocked(r, set)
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
			wb.collectPrecedents(ctx, at, wb.nameProgFor(entry, target), set, visited)
			continue
		}
		// A bare table name refers to the table's data body.
		if t, ok := wb.tableLocked(nr.Name); ok {
			if r, ok := formula.ResolveTableData(tableBinding(t)); ok {
				wb.addRangePrecedentsLocked(r, set)
			}
		}
	}
	// Closure bodies capture cell references used by LET/LAMBDA formulas.
	for i := range prog.Lambdas {
		if body := prog.Lambdas[i].Body; body != nil {
			wb.collectPrecedents(nameSheet, at, body, set, visited)
		}
	}
}

// formulaRangeIndex maps each formula column to its sorted formula rows so
// range-precedent lookups only touch formula columns intersected by a range.
type formulaRangeIndex struct {
	byCol map[storage.ColumnKey][]uint32
	cols  []storage.ColumnKey
}

func (wb *Workbook) ensureFormulaRangeIndexLocked() *formulaRangeIndex {
	if wb.formulaRangeIdx != nil {
		return wb.formulaRangeIdx
	}
	idx := &formulaRangeIndex{byCol: make(map[storage.ColumnKey][]uint32)}
	for c := range wb.formulas {
		key := storage.ColumnKey{Sheet: c.Sheet(), Col: c.Col()}
		idx.byCol[key] = append(idx.byCol[key], c.Row())
	}
	idx.cols = make([]storage.ColumnKey, 0, len(idx.byCol))
	for key, rows := range idx.byCol {
		sort.Slice(rows, func(i, j int) bool { return rows[i] < rows[j] })
		idx.cols = append(idx.cols, key)
	}
	sort.Slice(idx.cols, func(i, j int) bool {
		if idx.cols[i].Sheet != idx.cols[j].Sheet {
			return idx.cols[i].Sheet < idx.cols[j].Sheet
		}
		return idx.cols[i].Col < idx.cols[j].Col
	})
	wb.formulaRangeIdx = idx
	return idx
}

func (wb *Workbook) addRangePrecedentsLocked(r formula.RangeRect, set map[cell.Coord]struct{}) {
	if len(wb.formulas) == 0 {
		return
	}
	if r.R1 > r.R2 {
		r.R1, r.R2 = r.R2, r.R1
	}
	if r.C1 > r.C2 {
		r.C1, r.C2 = r.C2, r.C1
	}
	idx := wb.ensureFormulaRangeIndexLocked()
	addColumn := func(key storage.ColumnKey, rows []uint32) {
		i := sort.Search(len(rows), func(i int) bool { return rows[i] >= r.R1 })
		for ; i < len(rows) && rows[i] <= r.R2; i++ {
			set[cell.MakeCoord(key.Sheet, rows[i], key.Col)] = struct{}{}
		}
	}
	width := uint64(r.C2-r.C1) + 1
	if width <= uint64(len(idx.cols)) {
		for col := r.C1; col <= r.C2; col++ {
			key := storage.ColumnKey{Sheet: r.Sheet, Col: col}
			if rows := idx.byCol[key]; len(rows) > 0 {
				addColumn(key, rows)
			}
		}
		return
	}
	start := sort.Search(len(idx.cols), func(i int) bool {
		k := idx.cols[i]
		return k.Sheet > r.Sheet || (k.Sheet == r.Sheet && k.Col >= r.C1)
	})
	for i := start; i < len(idx.cols); i++ {
		key := idx.cols[i]
		if key.Sheet != r.Sheet || key.Col > r.C2 {
			break
		}
		addColumn(key, idx.byCol[key])
	}
}

// setCellValueLocked stores a computed value, normalizing top-level TypeOmitted
// and negative zero, and reports whether the stored value changed.
func (wb *Workbook) setCellValueLocked(c cell.Coord, v cell.CellValue) bool {
	if v.Type == cell.TypeOmitted {
		v = cell.NewEmpty()
	}
	if v.Type == cell.TypeNumber && v.Num == 0 {
		v.Num = 0 // normalize -0.0
	}
	if v.Type == cell.TypeNumber {
		v = wb.applyPrecisionLocked(c, v)
	}
	key := storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())
	var t *storage.Tile
	if wb.writeTile != nil && wb.writeTileKey == key && wb.writeTileGen == wb.tileGen {
		t = wb.writeTile
	} else {
		t = wb.tiles[key]
		if t == nil {
			t = &storage.Tile{}
			wb.tiles[key] = t
			wb.tileGen++
		} else if wb.shared[key] {
			clone := *t
			wb.tiles[key] = &clone
			delete(wb.shared, key)
			t = &clone
			wb.tileGen++
		}
		wb.writeTileKey = key
		wb.writeTile = t
		wb.writeTileGen = wb.tileGen
	}
	old := t.Get(c.Row(), c.Col())
	if old == v {
		return false
	}
	t.Set(c.Row(), c.Col(), v)
	wb.syncSegmentCellLocked(c, v)
	return true
}

// mergeAdjacency combines static and discovered dynamic precedents for every
// formula cell in sorted order.
func mergeAdjacency(static, dynamic map[cell.Coord][]cell.Coord, nodes []cell.Coord) map[cell.Coord][]cell.Coord {
	out := make(map[cell.Coord][]cell.Coord, len(nodes))
	for _, c := range nodes {
		s := static[c]
		d := dynamic[c]
		if len(d) == 0 {
			out[c] = s
			continue
		}
		set := make(map[cell.Coord]struct{}, len(s)+len(d))
		for _, x := range s {
			set[x] = struct{}{}
		}
		for _, x := range d {
			set[x] = struct{}{}
		}
		merged := make([]cell.Coord, 0, len(set))
		for x := range set {
			merged = append(merged, x)
		}
		sort.Slice(merged, func(i, j int) bool { return merged[i] < merged[j] })
		out[c] = merged
	}
	return out
}

// addDynamicDep inserts dep into the sorted deduplicated dependency list.
func addDynamicDep(m map[cell.Coord][]cell.Coord, cellCoord, dep cell.Coord) {
	deps := m[cellCoord]
	i := sort.Search(len(deps), func(i int) bool { return deps[i] >= dep })
	if i < len(deps) && deps[i] == dep {
		return
	}
	deps = append(deps, 0)
	copy(deps[i+1:], deps[i:])
	deps[i] = dep
	m[cellCoord] = deps
}

// passChangedLocked reports whether any cell writable during the pass changed
// relative to its pre-pass snapshot.
func (wb *Workbook) passChangedLocked(before passSnapshot) bool {
	for i, coord := range before.nodes {
		if wb.cellLocked(coord) != before.vals[i] {
			return true
		}
	}
	for coord, old := range before.extra {
		if wb.cellLocked(coord) != old {
			return true
		}
	}
	if len(wb.spills) == 0 && len(wb.arrayRects) == 0 && len(wb.dataTables) == 0 {
		return false
	}
	lookup := make(map[cell.Coord]cell.CellValue, len(before.nodes)+len(before.extra))
	for i, c := range before.nodes {
		lookup[c] = before.vals[i]
	}
	for c, v := range before.extra {
		lookup[c] = v
	}
	checkRect := func(rect formula.RangeRect) bool {
		for r := rect.R1; r <= rect.R2; r++ {
			for c := rect.C1; c <= rect.C2; c++ {
				coord := cell.MakeCoord(rect.Sheet, r, c)
				old, ok := lookup[coord]
				if !ok {
					old = cell.NewEmpty()
				}
				if wb.cellLocked(coord) != old {
					return true
				}
			}
		}
		return false
	}
	for _, rec := range wb.spills {
		if checkRect(rec.rect) {
			return true
		}
	}
	for _, rect := range wb.arrayRects {
		if checkRect(rect) {
			return true
		}
	}
	for _, dt := range wb.dataTables {
		if checkRect(dt.bodyRect()) {
			return true
		}
	}
	return false
}

// footprintMetadataChangedLocked reports whether spill/array/blocker metadata
// changed relative to the captured pre-wave state; the dep index embeds those
// dynamic edges and must be rebuilt when they move.
func (wb *Workbook) footprintMetadataChangedLocked(ws waveState) bool {
	if len(wb.spills) != len(ws.spills) || len(wb.spillBlockers) != len(ws.blockers) ||
		len(wb.arrayRects) != len(ws.arrayRects) {
		return true
	}
	for k, rec := range wb.spills {
		old, ok := ws.spills[k]
		if !ok || old.rect != rec.rect {
			return true
		}
	}
	for k, v := range wb.spillBlockers {
		old, ok := ws.blockers[k]
		if !ok || old != v {
			return true
		}
	}
	for k, r := range wb.arrayRects {
		old, ok := ws.arrayRects[k]
		if !ok || old != r {
			return true
		}
	}
	return false
}

// spillExpansionReadersLocked returns formula cells outside nodes that read a
// spill or CSE footprint whose rectangle was created, resized, or removed by
// the partial wave.
func (wb *Workbook) spillExpansionReadersLocked(ws waveState, nodes []cell.Coord) []cell.Coord {
	changed := false
	var rects []formula.RangeRect
	for anchor, rec := range wb.spills {
		old, ok := ws.spills[anchor]
		if !ok || old.rect != rec.rect {
			changed = true
		}
		rects = append(rects, rec.rect)
	}
	for anchor := range ws.spills {
		if _, ok := wb.spills[anchor]; !ok {
			changed = true
		}
	}
	if len(wb.spills) != len(ws.spills) {
		changed = true
	}
	for anchor, rect := range wb.arrayRects {
		old, ok := ws.arrayRects[anchor]
		if !ok || old != rect {
			changed = true
		}
		rects = append(rects, rect)
	}
	for anchor := range ws.arrayRects {
		if _, ok := wb.arrayRects[anchor]; !ok {
			changed = true
		}
	}
	if len(wb.arrayRects) != len(ws.arrayRects) {
		changed = true
	}
	if !changed {
		return nil
	}
	for _, rec := range ws.spills {
		rects = append(rects, rec.rect)
	}
	for _, rect := range ws.arrayRects {
		rects = append(rects, rect)
	}
	idx := wb.ensureDepIndexLocked()
	nodeSet := make(map[cell.Coord]bool, len(nodes))
	for _, c := range nodes {
		nodeSet[c] = true
	}
	seen := make(map[cell.Coord]bool)
	var out []cell.Coord
	for _, rect := range rects {
		for _, r := range idx.readersOfRect(rect) {
			if nodeSet[r] || seen[r] {
				continue
			}
			if _, ok := wb.formulas[r]; !ok {
				continue
			}
			seen[r] = true
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (wb *Workbook) hasDynamicDepsLocked(c cell.Coord) bool {
	if len(wb.dynamicDeps) == 0 {
		return false
	}
	_, ok := wb.dynamicDeps[c]
	return ok
}

// dynamicPassBudget returns the configured pass budget or the automatic
// max(8, 2*len(nodes)+4) convergence budget.
func (wb *Workbook) dynamicPassBudget(nodeCount int) int {
	if wb.maxCalcPasses > 0 {
		return wb.maxCalcPasses
	}
	budget := nodeCount*2 + 4
	if budget < 8 {
		budget = 8
	}
	return budget
}

func normalizeRangeRects(rs []formula.RangeRect) []formula.RangeRect {
	if len(rs) == 0 {
		return nil
	}
	out := append([]formula.RangeRect(nil), rs...)
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Sheet != b.Sheet {
			return a.Sheet < b.Sheet
		}
		if a.R1 != b.R1 {
			return a.R1 < b.R1
		}
		if a.C1 != b.C1 {
			return a.C1 < b.C1
		}
		if a.R2 != b.R2 {
			return a.R2 < b.R2
		}
		return a.C2 < b.C2
	})
	n := 0
	for _, r := range out {
		if n > 0 && out[n-1] == r {
			continue
		}
		out[n] = r
		n++
	}
	return out[:n]
}

func rangeRectsEqual(a, b []formula.RangeRect) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// seedDynamicRangesLocked copies cached dynamic targets for the wave's nodes
// so unevaluated (for example zeroed cyclic) cells keep their prior targets.
func (wb *Workbook) seedDynamicRangesLocked(nodes []cell.Coord) map[cell.Coord][]formula.RangeRect {
	if len(wb.dynamicDeps) == 0 {
		return make(map[cell.Coord][]formula.RangeRect)
	}
	out := make(map[cell.Coord][]formula.RangeRect)
	for _, c := range nodes {
		if rs := wb.dynamicDeps[c]; len(rs) > 0 {
			out[c] = append([]formula.RangeRect(nil), rs...)
		}
	}
	return out
}

// seedDynamicEdgesLocked converts cached dynamic reference targets into
// formula-precedent edges for the wave's nodes.
func (wb *Workbook) seedDynamicEdgesLocked(nodes []cell.Coord) map[cell.Coord][]cell.Coord {
	if len(wb.dynamicDeps) == 0 {
		return nil
	}
	nodeSet := make(map[cell.Coord]struct{}, len(nodes))
	for _, c := range nodes {
		nodeSet[c] = struct{}{}
	}
	out := make(map[cell.Coord][]cell.Coord)
	for _, c := range nodes {
		rs := wb.dynamicDeps[c]
		if len(rs) == 0 {
			continue
		}
		set := make(map[cell.Coord]struct{})
		for _, r := range rs {
			wb.addRangePrecedentsLocked(r, set)
		}
		deps := make([]cell.Coord, 0, len(set))
		for d := range set {
			if _, ok := nodeSet[d]; ok {
				deps = append(deps, d)
			}
		}
		if len(deps) == 0 {
			continue
		}
		sort.Slice(deps, func(i, j int) bool { return deps[i] < deps[j] })
		out[c] = deps
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// applyDynamicDepsLocked stores the wave's final per-formula dynamic targets
// and reports whether the cache changed.
func (wb *Workbook) applyDynamicDepsLocked(nodes []cell.Coord, ranges map[cell.Coord][]formula.RangeRect) bool {
	if ranges == nil {
		return false
	}
	changed := false
	for _, c := range nodes {
		rs, ok := ranges[c]
		if !ok {
			continue
		}
		old, had := wb.dynamicDeps[c]
		if len(rs) == 0 {
			if had {
				delete(wb.dynamicDeps, c)
				changed = true
			}
			continue
		}
		if had && rangeRectsEqual(old, rs) {
			continue
		}
		if wb.dynamicDeps == nil {
			wb.dynamicDeps = make(map[cell.Coord][]formula.RangeRect)
		}
		wb.dynamicDeps[c] = append([]formula.RangeRect(nil), rs...)
		changed = true
	}
	return changed
}

func dynamicAdjEqual(a, b map[cell.Coord][]cell.Coord) bool {
	if len(a) != len(b) {
		return false
	}
	for c, av := range a {
		bv, ok := b[c]
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if av[i] != bv[i] {
				return false
			}
		}
	}
	return true
}

// rangesToPrecedents maps dynamic rectangles to formula-cell precedents.
func (wb *Workbook) rangesToPrecedents(ranges []formula.RangeRect) []cell.Coord {
	set := make(map[cell.Coord]struct{})
	for _, r := range ranges {
		wb.addRangePrecedentsLocked(r, set)
	}
	if len(set) == 0 {
		return nil
	}
	out := make([]cell.Coord, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// stronglyConnected runs an iterative Tarjan SCC over the formula graph and
// returns components in dependency-first (reverse-topological) order.
func stronglyConnected(nodes []cell.Coord, adj map[cell.Coord][]cell.Coord) [][]cell.Coord {
	index := make(map[cell.Coord]int, len(nodes))
	low := make(map[cell.Coord]int, len(nodes))
	onStack := make(map[cell.Coord]bool, len(nodes))
	inNodes := make(map[cell.Coord]bool, len(nodes))
	for _, n := range nodes {
		inNodes[n] = true
	}
	var stack []cell.Coord
	next := 0
	var comps [][]cell.Coord

	type frame struct {
		v  cell.Coord
		ei int
	}

	for _, root := range nodes {
		if _, seen := index[root]; seen {
			continue
		}
		index[root] = next
		low[root] = next
		next++
		stack = append(stack, root)
		onStack[root] = true

		call := []frame{{v: root}}
		for len(call) > 0 {
			top := &call[len(call)-1]
			v := top.v
			if top.ei < len(adj[v]) {
				w := adj[v][top.ei]
				top.ei++
				if !inNodes[w] {
					continue
				}
				if _, seen := index[w]; !seen {
					index[w] = next
					low[w] = next
					next++
					stack = append(stack, w)
					onStack[w] = true
					call = append(call, frame{v: w})
				} else if onStack[w] && index[w] < low[v] {
					low[v] = index[w]
				}
				continue
			}

			call = call[:len(call)-1]
			if len(call) > 0 {
				p := &call[len(call)-1]
				if low[v] < low[p.v] {
					low[p.v] = low[v]
				}
			}
			if low[v] == index[v] {
				var comp []cell.Coord
				for {
					w := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					onStack[w] = false
					comp = append(comp, w)
					if w == v {
						break
					}
				}
				sort.Slice(comp, func(i, j int) bool { return comp[i] < comp[j] })
				comps = append(comps, comp)
			}
		}
	}
	return comps
}
