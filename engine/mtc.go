package engine

import (
	"context"
	"fmt"
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// parallelLayerThreshold is the minimum ready-layer size before worker
// goroutines are used.
const parallelLayerThreshold = 32

// workStealQueue is a lock-free FIFO of task chunk starts. pop atomically
// claims the next chunk; when a worker drains its own queue it steals from
// peers (each chunk is claimed by exactly one worker).
type workStealQueue struct {
	items []int
	head  atomic.Int64
}

func (q *workStealQueue) pop() (int, bool) {
	i := int(q.head.Add(1)) - 1
	if i < 0 || i >= len(q.items) {
		return 0, false
	}
	return q.items[i], true
}

// waveState captures the mutable calculation state needed to roll back a
// cancelled or failed wave to its consistent pre-wave state.
type waveState struct {
	initial     passSnapshot
	ghosts      map[cell.Coord]bool
	spills      map[cell.Coord]*spillRecord
	blockers    map[cell.Coord]cell.Coord
	arrayRects  map[cell.Coord]formula.RangeRect
	segments    map[storage.ColumnKey][]*storage.ColumnSegment
	renderHints map[cell.Coord]RenderHint
}

func (wb *Workbook) captureWaveStateLocked(nodes []cell.Coord) waveState {
	ws := waveState{initial: wb.capturePassCellsLocked(nodes)}
	if len(wb.spills) > 0 {
		ws.ghosts = make(map[cell.Coord]bool)
		ws.spills = make(map[cell.Coord]*spillRecord, len(wb.spills))
		for k, rec := range wb.spills {
			cp := *rec
			ws.spills[k] = &cp
			rect := rec.rect
			for r := rect.R1; r <= rect.R2; r++ {
				for c := rect.C1; c <= rect.C2; c++ {
					coord := cell.MakeCoord(rect.Sheet, r, c)
					ws.ghosts[coord] = coord != k
				}
			}
		}
	}
	if len(wb.spillBlockers) > 0 {
		ws.blockers = make(map[cell.Coord]cell.Coord, len(wb.spillBlockers))
		for k, v := range wb.spillBlockers {
			ws.blockers[k] = v
		}
	}
	if len(wb.arrayRects) > 0 {
		ws.arrayRects = make(map[cell.Coord]formula.RangeRect, len(wb.arrayRects))
		for k, r := range wb.arrayRects {
			ws.arrayRects[k] = r
		}
	}
	if len(wb.segments) > 0 {
		ws.segments = make(map[storage.ColumnKey][]*storage.ColumnSegment, len(wb.segments))
		for k, list := range wb.segments {
			ws.segments[k] = append([]*storage.ColumnSegment(nil), list...)
		}
	}
	if len(wb.renderHints) > 0 {
		ws.renderHints = wb.renderHintsCopyLocked()
	}
	return ws
}

func (wb *Workbook) rollbackWaveStateLocked(ws waveState) {
	// Restore the segment descriptors first so the cell restoration below
	// syncs values back into the pre-wave promoted segments.
	if ws.segments != nil {
		segs := make(map[storage.ColumnKey][]*storage.ColumnSegment, len(ws.segments))
		for k, list := range ws.segments {
			segs[k] = append([]*storage.ColumnSegment(nil), list...)
		}
		wb.segments = segs
		wb.segGen++
		wb.segWriteOK = false
	} else if len(wb.segments) > 0 {
		wb.resetSegmentsLocked()
	}
	restore := func(coord cell.Coord, val cell.CellValue) {
		wb.setCellValueLocked(coord, val)
		key := storage.MakeTileKey(coord.Sheet(), coord.Row(), coord.Col())
		if ws.ghosts[coord] {
			tw := wb.tileForWrite(coord)
			tw.SetGhost(coord.Row(), coord.Col())
		} else if wb.tiles[key] != nil {
			tw := wb.tileForWrite(coord)
			tw.ClearGhost(coord.Row(), coord.Col())
		}
	}
	for i, c := range ws.initial.nodes {
		restore(c, ws.initial.vals[i])
	}
	for c, v := range ws.initial.extra {
		restore(c, v)
	}
	hasFootprints := len(ws.spills) > 0 || len(ws.arrayRects) > 0 ||
		len(wb.spills) > 0 || len(wb.arrayRects) > 0 || len(wb.dataTables) > 0
	if hasFootprints {
		done := make(map[cell.Coord]struct{}, len(ws.initial.nodes)+len(ws.initial.extra))
		for _, c := range ws.initial.nodes {
			done[c] = struct{}{}
		}
		for c := range ws.initial.extra {
			done[c] = struct{}{}
		}
		addRect := func(rect formula.RangeRect) {
			for r := rect.R1; r <= rect.R2; r++ {
				for c := rect.C1; c <= rect.C2; c++ {
					coord := cell.MakeCoord(rect.Sheet, r, c)
					if _, ok := done[coord]; ok {
						continue
					}
					done[coord] = struct{}{}
					restore(coord, cell.NewEmpty())
				}
			}
		}
		for _, rec := range ws.spills {
			addRect(rec.rect)
		}
		for _, rect := range ws.arrayRects {
			addRect(rect)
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
	}
	spills := make(map[cell.Coord]*spillRecord, len(ws.spills))
	for k, rec := range ws.spills {
		cp := *rec
		spills[k] = &cp
	}
	wb.spills = spills
	blockers := make(map[cell.Coord]cell.Coord, len(ws.blockers))
	for k, v := range ws.blockers {
		blockers[k] = v
	}
	wb.spillBlockers = blockers
	ar := make(map[cell.Coord]formula.RangeRect, len(ws.arrayRects))
	for k, r := range ws.arrayRects {
		ar[k] = r
	}
	wb.arrayRects = ar
	wb.renderHints = make(map[cell.Coord]RenderHint, len(ws.renderHints))
	for k, v := range ws.renderHints {
		wb.renderHints[k] = cloneRenderHint(v)
	}
	wb.sweepDurableHandlesLocked()
}

// newCalcVM creates a VM configured for a calculation wave.
func (wb *Workbook) newCalcVM(ctx context.Context, waveNow time.Time) *formula.VM {
	return wb.newCalcVMWithSource(ctx, waveNow, liveSource{wb: wb, cache: &tileReadCache{}})
}

// newCalcVMWithSource creates a VM like newCalcVM but reads cells through src
// (used by data-table evaluation with trial input overrides).
func (wb *Workbook) newCalcVMWithSource(ctx context.Context, waveNow time.Time, src formula.CellSource) *formula.VM {
	vm := formula.NewVM(wb.in, src)
	vm.SetInputLocale(wb.inputLocale)
	vm.SetDateSystem(wb.dateSystemLocked())
	vm.SetNames(nameSource{wb})
	vm.SetTables(tableSource{wb})
	vm.SetColumnarTables(tableSource{wb})
	vm.SetPivots(pivotSource{wb})
	vm.SetRelationships(relationshipSource{wb})
	vm.SetJoins(joinSource{wb})
	vm.SetExternalResolver(wb.externalResolver)
	vm.SetExternalRefResolver(selectExternalRefResolver(wb.externalRefResolver, wb.externalResolver, wb.externalBookCachesListLocked()))
	vm.SetPhoneticResolver(wb.phoneticResolver)
	if mr, ok := src.(formula.MetaResolver); ok {
		vm.SetMeta(mr)
	} else {
		vm.SetMeta(liveSource{wb: wb})
	}
	if rv, ok := src.(formula.RowVisibilityResolver); ok {
		vm.SetRowVisibility(rv)
	} else {
		vm.SetRowVisibility(liveSource{wb: wb})
	}
	if cv, ok := src.(formula.ColumnVisibilityResolver); ok {
		vm.SetColumnVisibility(cv)
	} else {
		vm.SetColumnVisibility(liveSource{wb: wb})
	}
	vm.SetRandomSeed(wb.randomSeed^wb.rngSalt, wb.epoch)
	vm.SetClock(wb.clock)
	if !waveNow.IsZero() {
		vm.SetWaveNow(waveNow)
	}
	if ctx != nil {
		vm.SetContext(ctx)
	}
	return vm
}

// stagedResult is the worker-independent result of one formula evaluation.
type stagedResult struct {
	scalar  cell.CellValue
	isArray bool
	rows    int
	cols    int
	data    []cell.CellValue
}

// stageResultFor stages a formula result for a specific anchor cell. Plain
// formulas scalarize a reference result (implicit intersection), while a CSE
// array anchor materializes the whole referenced rectangle, matching Excel's
// {=Sheet1!A1:C3} behaviour.
func (wb *Workbook) stageResultFor(vm *formula.VM, anchor cell.Coord, raw formula.Value) stagedResult {
	if raw.Ref == nil {
		return stageResult(vm, raw)
	}
	if _, cse := wb.arrayRects[anchor]; cse {
		if rows, cols, data, ok := vm.ReferenceArray(raw); ok {
			return stagedResult{isArray: true, rows: rows, cols: cols, data: data}
		}
	}
	return stagedResult{scalar: vm.Resolve(raw)}
}

func stageResult(vm *formula.VM, raw formula.Value) stagedResult {
	if raw.Ref != nil {
		return stagedResult{scalar: vm.Resolve(raw)}
	}
	switch raw.Val.Type {
	case cell.TypeArray:
		arr := vm.ArrayMatrixOf(raw.Val)
		if arr == nil {
			return stagedResult{scalar: cell.NewError(cell.ErrValue)}
		}
		for _, el := range arr.Data {
			if el.Type == cell.TypeArray {
				return stagedResult{scalar: cell.NewError(cell.ErrCalc)}
			}
			if el.Type == cell.TypeReference || el.Type == cell.TypeLambda || el.Type == cell.TypeEntity {
				return stagedResult{scalar: cell.NewError(cell.ErrValue)}
			}
		}
		data := make([]cell.CellValue, len(arr.Data))
		copy(data, arr.Data)
		return stagedResult{isArray: true, rows: arr.Rows, cols: arr.Cols, data: data}
	case cell.TypeReference, cell.TypeLambda, cell.TypeEntity:
		return stagedResult{scalar: cell.NewError(cell.ErrValue)}
	case cell.TypeOmitted:
		return stagedResult{scalar: cell.NewEmpty()}
	default:
		return stagedResult{scalar: raw.Val}
	}
}

// canonicalizeStagedLocked translates worker-local string handles into shared
// interner handles in deterministic coordinator order.
func (wb *Workbook) canonicalizeStagedLocked(s *stagedResult, local []string) {
	if len(local) == 0 {
		return
	}
	intern := wb.in.TryIntern
	s.scalar = formula.CanonicalizeString(s.scalar, local, intern)
	for i := range s.data {
		s.data[i] = formula.CanonicalizeString(s.data[i], local, intern)
	}
}

// applyStagedLocked commits a staged result to the workbook.
func (wb *Workbook) applyStagedLocked(anchor cell.Coord, s stagedResult) {
	if len(wb.arrayRects) > 0 {
		if rect, ok := wb.arrayRects[anchor]; ok {
			if s.isArray {
				wb.commitCSEArrayDataLocked(anchor, rect, s.rows, s.cols, s.data)
			} else {
				wb.commitCSEArrayDataLocked(anchor, rect, 1, 1, []cell.CellValue{s.scalar})
			}
			return
		}
	}
	if s.isArray {
		wb.commitArrayLocked(anchor, s.rows, s.cols, s.data)
		return
	}
	wb.commitScalarLocked(anchor, s.scalar)
}

// applyScalarStagedLocked is the scalar fast path of applyStagedLocked.
func (wb *Workbook) applyScalarStagedLocked(anchor cell.Coord, v cell.CellValue) {
	if len(wb.arrayRects) == 0 && len(wb.spills) == 0 && len(wb.spillBlockers) == 0 &&
		!wb.precisionAsDisplayed && v.Type == cell.TypeNumber && v.Num != 0 {
		key := storage.MakeTileKey(anchor.Sheet(), anchor.Row(), anchor.Col())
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
		t.Set(anchor.Row(), anchor.Col(), cell.CellValue{Type: cell.TypeNumber, Num: v.Num})
		wb.syncSegmentNumberFastLocked(anchor, v.Num)
		return
	}
	if len(wb.arrayRects) > 0 {
		if rect, ok := wb.arrayRects[anchor]; ok {
			wb.commitCSEArrayDataLocked(anchor, rect, 1, 1, []cell.CellValue{v})
			return
		}
	}
	wb.commitScalarLocked(anchor, v)
}

// passTask is one deterministic scheduling step: either an independent
// acyclic layer evaluated together, or a cyclic SCC solved as a unit.
type passTask struct {
	layer      []cell.Coord
	progs      []*formula.Program // aligned with layer when precomputed
	sequential bool               // merged small layers must run in slice order
	cyclic     []cell.Coord
}

// fillScheduleProgramsLocked pre-resolves the compiled program for each layer
// cell so evaluation loops avoid two map lookups per cell.
func (wb *Workbook) fillScheduleProgramsLocked(tasks []passTask) error {
	for ti := range tasks {
		layer := tasks[ti].layer
		if len(layer) == 0 {
			continue
		}
		progs := make([]*formula.Program, len(layer))
		for i, c := range layer {
			prog := wb.programs[progKey{id: wb.formulas[c], sheet: c.Sheet()}]
			if prog == nil {
				return fmt.Errorf("engine: missing compiled program for %v (formula id %d, sheet %d, formulas=%v)", c, wb.formulas[c], c.Sheet(), wb.formulas)
			}
			progs[i] = prog
		}
		tasks[ti].progs = progs
	}
	return nil
}

// buildPassTasks turns an SCC decomposition into ordered evaluation tasks.
func buildPassTasks(nodes []cell.Coord, adj map[cell.Coord][]cell.Coord, comps [][]cell.Coord) ([]passTask, error) {
	return buildPassTasksWithRank(nodes, adj, comps, nil)
}

// buildPassTasksWithRank is buildPassTasks with an optional static-schedule
// rank map used to order independent cells consistently with the full static
// schedule during partial waves.
func buildPassTasksWithRank(nodes []cell.Coord, adj map[cell.Coord][]cell.Coord, comps [][]cell.Coord, rank map[cell.Coord]int) ([]passTask, error) {
	less := func(a, b cell.Coord) bool {
		if rank != nil {
			ra, oka := rank[a]
			rb, okb := rank[b]
			if oka && okb && ra != rb {
				return ra < rb
			}
		}
		return a < b
	}
	compID := make(map[cell.Coord]int, len(nodes))
	for i, comp := range comps {
		for _, c := range comp {
			compID[c] = i
		}
	}
	cyclic := make([]bool, len(comps))
	for i, comp := range comps {
		if len(comp) > 1 {
			cyclic[i] = true
			continue
		}
		for _, w := range adj[comp[0]] {
			if w == comp[0] {
				cyclic[i] = true
				break
			}
		}
	}
	indeg := make([]int, len(comps))
	dependents := make([][]int, len(comps))
	for i, comp := range comps {
		seen := make(map[int]bool, len(comp))
		for _, c := range comp {
			for _, w := range adj[c] {
				j, ok := compID[w]
				if !ok || j == i || seen[j] {
					continue
				}
				seen[j] = true
				indeg[i]++
				dependents[j] = append(dependents[j], i)
			}
		}
	}
	readyAcyc := make([]cell.Coord, 0)
	readyCyc := make([]int, 0)
	addReady := func(i int) {
		if cyclic[i] {
			readyCyc = append(readyCyc, i)
		} else {
			readyAcyc = append(readyAcyc, comps[i][0])
		}
	}
	for i := range comps {
		if indeg[i] == 0 {
			addReady(i)
		}
	}
	processed := 0
	var tasks []passTask
	for len(readyAcyc) > 0 || len(readyCyc) > 0 {
		if len(readyAcyc) > 0 {
			layer := readyAcyc
			readyAcyc = nil
			if len(layer) > 1 {
				sort.Slice(layer, func(i, j int) bool { return less(layer[i], layer[j]) })
			}
			tasks = append(tasks, passTask{layer: layer})
			for _, c := range layer {
				i := compID[c]
				processed++
				for _, dep := range dependents[i] {
					indeg[dep]--
					if indeg[dep] == 0 {
						addReady(dep)
					}
				}
			}
		}
		if len(readyCyc) > 0 {
			if len(readyCyc) > 1 {
				sort.Slice(readyCyc, func(a, b int) bool {
					return less(comps[readyCyc[a]][0], comps[readyCyc[b]][0])
				})
			}
			i := readyCyc[0]
			readyCyc = readyCyc[1:]
			tasks = append(tasks, passTask{cyclic: comps[i]})
			processed++
			for _, dep := range dependents[i] {
				indeg[dep]--
				if indeg[dep] == 0 {
					addReady(dep)
				}
			}
		}
	}
	if processed != len(comps) {
		return nil, fmt.Errorf("engine: dependency scheduling stalled (%d/%d components)", processed, len(comps))
	}
	return mergeSmallLayers(tasks), nil
}

// mergeSmallLayers concatenates consecutive acyclic layers that would each run
// sequentially anyway (fewer than parallelLayerThreshold cells) into one
// order-preserving sequential task. This keeps deep chains from paying a
// per-layer call and keeping the merged task sequential preserves dependent
// ordering.
func mergeSmallLayers(tasks []passTask) []passTask {
	out := make([]passTask, 0, len(tasks))
	var buf []cell.Coord
	flush := func() {
		if len(buf) == 0 {
			return
		}
		out = append(out, passTask{layer: buf, sequential: true})
		buf = nil
	}
	for _, t := range tasks {
		if t.layer != nil && len(t.layer) < parallelLayerThreshold {
			buf = append(buf, t.layer...)
			continue
		}
		flush()
		out = append(out, t)
	}
	flush()
	return out
}

// filterPassTasks restricts a full static schedule to the given node set,
// preserving the full schedule's task and cell ordering.
func filterPassTasks(tasks []passTask, nodeSet map[cell.Coord]struct{}) []passTask {
	out := make([]passTask, 0, len(tasks))
	for _, t := range tasks {
		if t.layer != nil {
			layer := make([]cell.Coord, 0, len(t.layer))
			for _, c := range t.layer {
				if _, ok := nodeSet[c]; ok {
					layer = append(layer, c)
				}
			}
			if len(layer) > 0 {
				out = append(out, passTask{layer: layer, sequential: t.sequential})
			}
			continue
		}
		cyclic := make([]cell.Coord, 0, len(t.cyclic))
		for _, c := range t.cyclic {
			if _, ok := nodeSet[c]; ok {
				cyclic = append(cyclic, c)
			}
		}
		if len(cyclic) > 0 {
			out = append(out, passTask{cyclic: cyclic})
		}
	}
	return out
}

// partialScheduleRank maps each formula to its position in the full static
// schedule so partial waves can preserve relative ordering when rebuilding
// tasks for dynamic edges.
func partialScheduleRank(tasks []passTask) map[cell.Coord]int {
	rank := make(map[cell.Coord]int)
	pos := 0
	for _, t := range tasks {
		if t.layer != nil {
			for _, c := range t.layer {
				rank[c] = pos
				pos++
			}
			continue
		}
		for _, c := range t.cyclic {
			rank[c] = pos
			pos++
		}
	}
	return rank
}

// runPassLocked executes one evaluation pass over the condensed component DAG.
// Uses the cached static schedule when no dynamic edges are merged.
func (wb *Workbook) runPassLocked(ctx context.Context, nodes []cell.Coord, adj map[cell.Coord][]cell.Coord, comps [][]cell.Coord, schedule []passTask, rank map[cell.Coord]int, dynamicAdj map[cell.Coord][]cell.Coord, nextDynamic map[cell.Coord][]cell.Coord, nextRanges map[cell.Coord][]formula.RangeRect, mainVM *formula.VM, waveNow time.Time, acct *calcAccounting) error {
	tasks := schedule
	if len(dynamicAdj) > 0 || tasks == nil {
		var err error
		tasks, err = buildPassTasksWithRank(nodes, adj, comps, rank)
		if err != nil {
			return err
		}
		if err := wb.fillScheduleProgramsLocked(tasks); err != nil {
			return err
		}
	}
	for _, task := range tasks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if task.layer != nil {
			if err := wb.evalLayerLocked(ctx, task.layer, task.progs, task.sequential, nextDynamic, nextRanges, mainVM, waveNow, acct); err != nil {
				return err
			}
			continue
		}
		acct.noteSCC(len(task.cyclic))
		if err := wb.solveCyclicCompLocked(ctx, task.cyclic, mainVM, dynamicAdj, nextDynamic, nextRanges, acct); err != nil {
			return err
		}
	}
	return nil
}

// evalLayerLocked evaluates an independent set of formula cells. Large layers
// run on worker VMs with local interning and deterministic coordinator commit.
func (wb *Workbook) evalLayerLocked(ctx context.Context, layer []cell.Coord, progs []*formula.Program, forcedSequential bool, nextDynamic map[cell.Coord][]cell.Coord, nextRanges map[cell.Coord][]formula.RangeRect, mainVM *formula.VM, waveNow time.Time, acct *calcAccounting) error {
	workers := wb.workers
	if workers < 1 {
		workers = 1
	}
	if len(progs) != len(layer) {
		progs = make([]*formula.Program, len(layer))
		for i, c := range layer {
			progs[i] = wb.programs[progKey{id: wb.formulas[c], sheet: c.Sheet()}]
		}
	}
	sequential := forcedSequential || len(layer) < parallelLayerThreshold || workers == 1
	if sequential {
		for i, c := range layer {
			if i&63 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			mainVM.ResetLocalStrings()
			mainVM.SetCurrentCell(c)
			mainVM.SetLegacyOps(wb.legacyOpsFor(c))
			prog := progs[i]
			if prog == nil {
				return fmt.Errorf("engine: missing compiled program for %v (formula id %d, sheet %d, formulas=%v)", c, wb.formulas[c], c.Sheet(), wb.formulas)
			}
			raw, err := mainVM.RunRaw(prog)
			if err != nil {
				return err
			}
			wb.setCalcRenderHintsLocked(c, mainVM.TakeRenderHints())
			deps := mainVM.DynamicDeps()
			trackDynamic := nextRanges != nil && (len(deps) > 0 || prog.Dynamic || wb.hasDynamicDepsLocked(c))
			if raw.Ref == nil {
				vt := raw.Val.Type
				if vt != cell.TypeArray && vt != cell.TypeReference && vt != cell.TypeLambda &&
					vt != cell.TypeEntity && vt != cell.TypeOmitted &&
					len(mainVM.LocalStrings()) == 0 && !trackDynamic {
					acct.noteEval(c, mainVM.LookupCacheHits())
					mainVM.ResetLookupCacheHits()
					wb.applyScalarStagedLocked(c, raw.Val)
					continue
				}
			}
			acct.noteEval(c, mainVM.LookupCacheHits())
			mainVM.ResetLookupCacheHits()
			staged := wb.stageResultFor(mainVM, c, raw)
			wb.canonicalizeStagedLocked(&staged, mainVM.LocalStrings())
			mainVM.ResetLocalStrings()
			wb.applyStagedLocked(c, staged)
			if trackDynamic {
				if len(deps) > 0 {
					nextRanges[c] = normalizeRangeRects(deps)
				} else {
					nextRanges[c] = nil
				}
			}
			if len(deps) > 0 {
				if prec := wb.rangesToPrecedents(deps); len(prec) > 0 {
					for _, d := range prec {
						addDynamicDep(nextDynamic, c, d)
					}
				}
			}
		}
		return nil
	}

	n := len(layer)
	vals := make([]cell.CellValue, n)
	type taskExtra struct {
		idx          int
		staged       stagedResult
		deps         []formula.RangeRect
		trackDynamic bool
		local        []string
		hints        []RenderHint
		err          error
	}
	type workerOut struct {
		extras    []taskExtra
		lookupHit uint64
		steals    uint64
	}
	nWorkers := workers
	if nWorkers > n {
		nWorkers = n
	}
	const taskChunk = 64
	// Phase 2: per-worker lock-free work-stealing queues of deterministic
	// chunk starts. Workers pop from their own queue and steal from peers when
	// idle; popped chunks cover disjoint index ranges so results are identical
	// to sequential evaluation after the coordinator's ordered commit.
	chunks := (n + taskChunk - 1) / taskChunk
	queues := make([]workStealQueue, nWorkers)
	for ci := 0; ci < chunks; ci++ {
		w := ci % nWorkers
		queues[w].items = append(queues[w].items, ci*taskChunk)
	}
	shards := make([]workerOut, nWorkers)
	var wg sync.WaitGroup
	for w := 0; w < nWorkers; w++ {
		wg.Add(1)
		go func(wi int) {
			defer wg.Done()
			vm := wb.newCalcVM(ctx, waveNow)
			vm.EnableLocalInterning()
			out := &shards[wi]
			var hits uint64
			var steals uint64
			process := func(start int) {
				end := start + taskChunk
				if end > n {
					end = n
				}
				for idx := start; idx < end; idx++ {
					if err := ctx.Err(); err != nil {
						out.extras = append(out.extras, taskExtra{idx: idx, err: err})
						continue
					}
					c := layer[idx]
					vm.ResetLocalStrings()
					vm.SetCurrentCell(c)
					vm.SetLegacyOps(wb.legacyOpsFor(c))
					raw, err := vm.RunRaw(progs[idx])
					if err != nil {
						out.extras = append(out.extras, taskExtra{idx: idx, err: err})
						continue
					}
					hits += vm.LookupCacheHits()
					vm.ResetLookupCacheHits()
					deps := vm.DynamicDeps()
					hints := vm.TakeRenderHints()
					var local []string
					if ls := vm.LocalStrings(); len(ls) > 0 {
						local = append([]string(nil), ls...)
					}
					staged := wb.stageResultFor(vm, c, raw)
					trackDynamic := nextRanges != nil && (len(deps) > 0 || progs[idx].Dynamic || wb.hasDynamicDepsLocked(c))
					if !staged.isArray && !trackDynamic && len(local) == 0 && len(hints) == 0 {
						vals[idx] = staged.scalar
						continue
					}
					out.extras = append(out.extras, taskExtra{idx: idx, staged: staged, deps: deps, trackDynamic: trackDynamic, local: local, hints: hints})
				}
			}
			own := &queues[wi]
			for {
				if start, ok := own.pop(); ok {
					process(start)
					continue
				}
				stolen := false
				for off := 1; off < nWorkers; off++ {
					victim := &queues[(wi+off)%nWorkers]
					if start, ok := victim.pop(); ok {
						steals++
						process(start)
						stolen = true
						break
					}
				}
				if !stolen {
					break
				}
			}
			out.lookupHit = hits
			out.steals = steals
		}(w)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	var extras map[int]*taskExtra
	for wi := range shards {
		acct.lookupHits += shards[wi].lookupHit
		acct.workerSteals += shards[wi].steals
		sh := shards[wi].extras
		for i := range sh {
			e := &sh[i]
			if e.err != nil {
				return e.err
			}
			if extras == nil {
				extras = make(map[int]*taskExtra)
			}
			extras[e.idx] = e
		}
	}
	for idx, c := range layer {
		acct.noteEval(c, 0)
		if extras != nil {
			if e, ok := extras[idx]; ok {
				res := e.staged
				wb.canonicalizeStagedLocked(&res, e.local)
				wb.applyStagedLocked(c, res)
				wb.setCalcRenderHintsLocked(c, e.hints)
				if e.trackDynamic {
					if len(e.deps) > 0 {
						nextRanges[c] = normalizeRangeRects(e.deps)
					} else {
						nextRanges[c] = nil
					}
				}
				if len(e.deps) > 0 {
					if prec := wb.rangesToPrecedents(e.deps); len(prec) > 0 {
						for _, d := range prec {
							addDynamicDep(nextDynamic, c, d)
						}
					}
				}
				continue
			}
		}
		wb.applyScalarStagedLocked(c, vals[idx])
		wb.setCalcRenderHintsLocked(c, nil)
	}
	return nil
}

// resolveLazyCycleLocked evaluates a statically cyclic component in
// coordinate order while watching which of its own cells each formula really
// reads. If the observed dependency graph is acyclic and the values settle,
// the settled values stand (Excel ignores circular references hidden in
// unselected IF branches); otherwise it reports false so the caller applies
// the non-iterative circular result (0).
func (wb *Workbook) resolveLazyCycleLocked(ctx context.Context, comp []cell.Coord, vm *formula.VM, nextDynamic map[cell.Coord][]cell.Coord, nextRanges map[cell.Coord][]formula.RangeRect, acct *calcAccounting) bool {
	if len(comp) == 0 {
		return false
	}
	coords := append([]cell.Coord(nil), comp...)
	sort.Slice(coords, func(i, j int) bool { return coords[i] < coords[j] })
	watch := make(map[cell.Coord]struct{}, len(coords))
	for _, c := range coords {
		watch[c] = struct{}{}
	}
	prevWatch, prevHits := wb.calcWatch, wb.calcWatchHits
	wb.calcWatch = watch
	wb.calcWatchHits = make(map[cell.Coord]struct{})
	defer func() {
		wb.calcWatch = prevWatch
		wb.calcWatchHits = prevHits
	}()

	maxIter := len(coords) + 2
	if maxIter > defaultIterateCount {
		maxIter = defaultIterateCount
	}
	tol := wb.iterateDelta
	if tol < 0 {
		tol = defaultIterateDelta
	}
	observed := make(map[cell.Coord][]cell.Coord, len(coords))
	finalHits := make(map[cell.Coord]uint64, len(coords))
	var lastRanges map[cell.Coord][]formula.RangeRect
	for iter := 0; iter < maxIter; iter++ {
		if err := ctx.Err(); err != nil {
			return false
		}
		for c := range observed {
			delete(observed, c)
		}
		for c := range finalHits {
			delete(finalHits, c)
		}
		lastRanges = make(map[cell.Coord][]formula.RangeRect)
		convergedThis := true
		for _, c := range coords {
			old := wb.cellLocked(c)
			for k := range wb.calcWatchHits {
				delete(wb.calcWatchHits, k)
			}
			vm.ResetLocalStrings()
			vm.SetCurrentCell(c)
			vm.SetLegacyOps(wb.legacyOpsFor(c))
			prog := wb.programs[progKey{id: wb.formulas[c], sheet: c.Sheet()}]
			raw, err := vm.RunRaw(prog)
			if err != nil {
				return false
			}
			wb.setCalcRenderHintsLocked(c, vm.TakeRenderHints())
			finalHits[c] = vm.LookupCacheHits()
			vm.ResetLookupCacheHits()
			val := formula.CanonicalizeString(vm.Resolve(raw), vm.LocalStrings(), wb.in.TryIntern)
			vm.ResetLocalStrings()
			deps := vm.DynamicDeps()
			if nextRanges != nil && (len(deps) > 0 || prog.Dynamic || wb.hasDynamicDepsLocked(c)) {
				if len(deps) > 0 {
					lastRanges[c] = normalizeRangeRects(deps)
				} else {
					lastRanges[c] = nil
				}
			}
			if len(wb.calcWatchHits) > 0 {
				list := make([]cell.Coord, 0, len(wb.calcWatchHits))
				for d := range wb.calcWatchHits {
					list = append(list, d)
				}
				if len(list) > 0 {
					sort.Slice(list, func(i, j int) bool { return list[i] < list[j] })
					observed[c] = list
				}
			}
			wb.commitScalarLocked(c, val)
			cur := wb.cellLocked(c)
			if cur == old {
				continue
			}
			if cur.Type == cell.TypeNumber && (old.Type == cell.TypeNumber || old.Type == cell.TypeEmpty) {
				oldNum := 0.0
				if old.Type == cell.TypeNumber {
					oldNum = old.Num
				}
				if math.Abs(cur.Num-oldNum) > tol {
					convergedThis = false
				}
				continue
			}
			convergedThis = false
		}
		if !convergedThis {
			continue
		}
		// Values settled; accept them only when the reads observed in this
		// final pass form a DAG (no cell reads itself or a cycle).
		if !hasCoordCycle(coords, observed) {
			for _, c := range coords {
				if acct != nil {
					acct.noteEval(c, finalHits[c])
				}
				for _, d := range observed[c] {
					addDynamicDep(nextDynamic, c, d)
				}
			}
			if nextRanges != nil {
				for _, c := range coords {
					if rs, ok := lastRanges[c]; ok {
						nextRanges[c] = rs
					}
				}
			}
			return true
		}
		return false
	}
	return false
}

// hasCoordCycle reports whether the observed adjacency contains a cycle.
func hasCoordCycle(nodes []cell.Coord, adj map[cell.Coord][]cell.Coord) bool {
	for _, n := range nodes {
		for _, d := range adj[n] {
			if d == n {
				return true
			}
		}
	}
	for _, comp := range stronglyConnected(nodes, adj) {
		if len(comp) > 1 {
			return true
		}
	}
	return false
}

// solveCyclicCompLocked handles one cyclic SCC: zeroed in non-iterative mode,
// or iterated in deterministic sorted coordinate order until convergence.
func (wb *Workbook) solveCyclicCompLocked(ctx context.Context, comp []cell.Coord, vm *formula.VM, dynamicAdj map[cell.Coord][]cell.Coord, nextDynamic map[cell.Coord][]cell.Coord, nextRanges map[cell.Coord][]formula.RangeRect, acct *calcAccounting) error {
	if !wb.iterate {
		// A static cycle often comes from a reference in an unselected IF
		// branch (e.g. =IF(x=1,1,INDEX(B:B,match)) in column B). Excel only
		// treats a dependency as circular when the formula actually reads it,
		// so probe convergence while observing real reads and keep the values
		// when the observed dependency graph is acyclic.
		if wb.resolveLazyCycleLocked(ctx, comp, vm, nextDynamic, nextRanges, acct) {
			return nil
		}
		for _, c := range comp {
			wb.commitScalarLocked(c, cell.NewNumber(0))
			if deps := dynamicAdj[c]; len(deps) > 0 {
				for _, d := range deps {
					addDynamicDep(nextDynamic, c, d)
				}
			}
		}
		return nil
	}
	maxIter := wb.iterateCount
	if maxIter <= 0 {
		maxIter = defaultIterateCount
	}
	tol := wb.iterateDelta
	if tol < 0 {
		tol = defaultIterateDelta
	}
	coords := append([]cell.Coord(nil), comp...)
	sort.Slice(coords, func(i, j int) bool { return coords[i] < coords[j] })
	converged := false
	lastDeps := make(map[cell.Coord][]cell.Coord, len(coords))
	lastRanges := make(map[cell.Coord][]formula.RangeRect, len(coords))
	for iter := 0; iter < maxIter; iter++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		convergedThis := true
		for _, c := range coords {
			old := wb.cellLocked(c)
			vm.ResetLocalStrings()
			vm.SetCurrentCell(c)
			vm.SetLegacyOps(wb.legacyOpsFor(c))
			prog := wb.programs[progKey{id: wb.formulas[c], sheet: c.Sheet()}]
			raw, err := vm.RunRaw(prog)
			if err != nil {
				return err
			}
			wb.setCalcRenderHintsLocked(c, vm.TakeRenderHints())
			if acct != nil {
				acct.noteEval(c, vm.LookupCacheHits())
			}
			vm.ResetLookupCacheHits()
			val := formula.CanonicalizeString(vm.Resolve(raw), vm.LocalStrings(), wb.in.TryIntern)
			vm.ResetLocalStrings()
			deps := vm.DynamicDeps()
			if nextRanges != nil && (len(deps) > 0 || prog.Dynamic || wb.hasDynamicDepsLocked(c)) {
				if len(deps) > 0 {
					lastRanges[c] = normalizeRangeRects(deps)
				} else {
					lastRanges[c] = nil
				}
			}
			if len(deps) > 0 {
				if prec := wb.rangesToPrecedents(deps); len(prec) > 0 {
					lastDeps[c] = prec
				}
			}
			wb.commitScalarLocked(c, val)
			cur := wb.cellLocked(c)
			if cur == old {
				continue
			}
			if cur.Type == cell.TypeNumber && (old.Type == cell.TypeNumber || old.Type == cell.TypeEmpty) {
				oldNum := 0.0
				if old.Type == cell.TypeNumber {
					oldNum = old.Num
				}
				if math.Abs(cur.Num-oldNum) > tol {
					convergedThis = false
				}
				continue
			}
			convergedThis = false
		}
		if convergedThis {
			converged = true
			break
		}
	}
	if !converged {
		for _, c := range coords {
			wb.commitScalarLocked(c, cell.NewError(cell.ErrNum))
		}
	}
	for _, c := range coords {
		for _, d := range lastDeps[c] {
			addDynamicDep(nextDynamic, c, d)
		}
		if nextRanges != nil {
			if rs, ok := lastRanges[c]; ok {
				nextRanges[c] = rs
			}
		}
	}
	return nil
}
