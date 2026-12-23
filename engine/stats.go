package engine

import (
	"runtime"
	"sort"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

const statsSchemaVersion = 1

// SheetCalcStats summarizes one sheet's contribution to a calculation wave.
type SheetCalcStats struct {
	SheetID        uint16
	DirtyCells     int
	CellsEvaluated int
	SpillAnchors   int
	EvalDurationNs int64
}

// EngineStats reports telemetry for the most recent calculation wave.
type EngineStats struct {
	SchemaVersion       uint16
	Epoch               uint64
	DirtyNodesMarked    int
	CellsEvaluated      int
	PendingDirtyCount   int
	LookupCacheHits     uint64
	WorkerSteals        uint64
	AllocBytesPerRecalc uint64
	MaxSCCSize          int
	PerSheetStats       []SheetCalcStats
	DurationNs          int64
	Passes              int
	Workers             int
	Canceled            bool
}

type calcAccounting struct {
	cellsEvaluated int
	lookupHits     uint64
	workerSteals   uint64
	allocStart     uint64
	maxSCCSize     int
	perSheet       map[uint16]*SheetCalcStats
	lastSheet      uint16
	lastStats      *SheetCalcStats
	hasLast        bool
}

func newCalcAccounting() *calcAccounting {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return &calcAccounting{perSheet: make(map[uint16]*SheetCalcStats), allocStart: ms.TotalAlloc}
}

func (a *calcAccounting) noteEval(c cell.Coord, hits uint64) {
	a.cellsEvaluated++
	a.lookupHits += hits
	sh := c.Sheet()
	var ss *SheetCalcStats
	if a.hasLast && a.lastSheet == sh {
		ss = a.lastStats
	} else {
		ss = a.perSheet[sh]
		if ss == nil {
			ss = &SheetCalcStats{SheetID: sh}
			a.perSheet[sh] = ss
		}
		a.lastSheet = sh
		a.lastStats = ss
		a.hasLast = true
	}
	ss.CellsEvaluated++
}

func (a *calcAccounting) noteSCC(size int) {
	if size > a.maxSCCSize {
		a.maxSCCSize = size
	}
}

// Stats returns telemetry for the most recent calculation wave.
func (wb *Workbook) Stats() EngineStats {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	out := wb.stats
	out.PerSheetStats = append([]SheetCalcStats(nil), wb.stats.PerSheetStats...)
	out.PendingDirtyCount = wb.pendingDirtyCountLocked()
	return out
}

func (wb *Workbook) finishCalcStatsLocked(acct *calcAccounting, nodes []cell.Coord, passes int, dur time.Duration, canceled bool) {
	dirtyPerSheet := make(map[uint16]int)
	if len(nodes) > 0 {
		// Nodes are coordinate-sorted, so equal sheets form contiguous runs.
		cur := nodes[0].Sheet()
		n := 1
		for _, c := range nodes[1:] {
			sh := c.Sheet()
			if sh == cur {
				n++
				continue
			}
			dirtyPerSheet[cur] += n
			cur, n = sh, 1
		}
		dirtyPerSheet[cur] += n
	}
	spillPerSheet := make(map[uint16]int)
	for anchor := range wb.spills {
		spillPerSheet[anchor.Sheet()]++
	}
	sheetIDs := make(map[uint16]bool)
	for id := range dirtyPerSheet {
		sheetIDs[id] = true
	}
	for id := range acct.perSheet {
		sheetIDs[id] = true
	}
	for id := range spillPerSheet {
		sheetIDs[id] = true
	}
	ids := make([]uint16, 0, len(sheetIDs))
	for id := range sheetIDs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	perSheet := make([]SheetCalcStats, 0, len(ids))
	for _, id := range ids {
		ss := SheetCalcStats{
			SheetID:        id,
			DirtyCells:     dirtyPerSheet[id],
			SpillAnchors:   spillPerSheet[id],
			EvalDurationNs: dur.Nanoseconds(),
		}
		if a := acct.perSheet[id]; a != nil {
			ss.CellsEvaluated = a.CellsEvaluated
		}
		perSheet = append(perSheet, ss)
	}
	maxSCC := acct.maxSCCSize
	if maxSCC == 0 && len(nodes) > 0 {
		maxSCC = 1
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	var allocBytes uint64
	if ms.TotalAlloc >= acct.allocStart {
		allocBytes = ms.TotalAlloc - acct.allocStart
	}
	wb.stats = EngineStats{
		SchemaVersion:       statsSchemaVersion,
		Epoch:               wb.epoch,
		DirtyNodesMarked:    len(nodes),
		CellsEvaluated:      acct.cellsEvaluated,
		PendingDirtyCount:   wb.pendingDirtyCountLocked(),
		LookupCacheHits:     acct.lookupHits,
		WorkerSteals:        acct.workerSteals,
		AllocBytesPerRecalc: allocBytes,
		MaxSCCSize:          maxSCC,
		PerSheetStats:       perSheet,
		DurationNs:          dur.Nanoseconds(),
		Passes:              passes,
		Workers:             wb.workers,
		Canceled:            canceled,
	}
}
