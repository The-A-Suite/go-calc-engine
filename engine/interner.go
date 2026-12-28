package engine

import (
	"math/bits"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// SetMaxInternedBytes configures the string interner byte ceiling.
func (wb *Workbook) SetMaxInternedBytes(limit int64) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.in.SetMaxBytes(limit)
}

// InternedBytes reports the total byte length of live interned strings.
func (wb *Workbook) InternedBytes() int64 {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.in.Bytes()
}

// InternedMemoryBytes reports payload bytes plus an estimate of the interner's
// structural overhead (slot arrays, ID map entries, and free list).
func (wb *Workbook) InternedMemoryBytes() int64 {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.in.MemoryBytes()
}

// SweepInterner reclaims interned strings not referenced by live workbook
// state or any snapshot still held by a reader. It returns the number of
// strings freed.
func (wb *Workbook) SweepInterner() int {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.sweepInternerLocked(wb.epoch)
}

// sweepInternerLocked marks strings reachable from current cells, formulas,
// opaque formulas, every still-live published snapshot, and undo/redo history,
// then sweeps the rest.
func (wb *Workbook) sweepInternerLocked(epoch uint64) int {
	live := make(map[uint32]bool, len(wb.formulas))
	markTiles := func(tiles map[storage.TileKey]*storage.Tile) {
		for _, t := range tiles {
			for w := range t.PopulatedMask {
				mask := t.PopulatedMask[w]
				for mask != 0 {
					b := bits.TrailingZeros64(mask)
					mask &^= 1 << uint(b)
					cv := t.Cells[w*storage.TileSize+b]
					if cv.Type == cell.TypeString {
						live[cv.Handle] = true
					}
				}
			}
		}
	}
	markState := func(st *wbState) {
		if st == nil {
			return
		}
		markTiles(st.tiles)
		for _, id := range st.formulas {
			live[id] = true
		}
		for _, id := range st.opaqueFormulas {
			live[id] = true
		}
	}
	markCellDelta := func(d *cellDelta) {
		if d == nil {
			return
		}
		markCell := func(cc cellDeltaCell) {
			if cc.val.Type == cell.TypeString {
				live[cc.val.Handle] = true
			}
			if cc.hasFormula {
				live[cc.formulaID] = true
			}
			if cc.hasOpaque {
				live[cc.opaqueID] = true
			}
		}
		if d.single {
			markCell(d.singleCell)
		}
		for _, cc := range d.cells {
			markCell(cc)
		}
	}
	markTiles(wb.tiles)
	for _, id := range wb.formulas {
		live[id] = true
	}
	for _, id := range wb.opaqueFormulas {
		live[id] = true
	}

	// Pin strings reachable from snapshots that are still referenced.
	wb.compactSnapsLocked()
	for _, wp := range wb.snaps {
		s := wp.Value()
		if s == nil {
			continue
		}
		markTiles(s.Tiles)
		for _, id := range s.Formulas {
			live[id] = true
		}
		for _, id := range s.OpaqueFormulas {
			live[id] = true
		}
	}

	// Pin strings needed to undo/redo edits and to finish open undo groups.
	for _, g := range wb.undoGroups {
		markState(g.pre)
	}
	for _, stack := range [][]EditCommand{wb.undoStack, wb.redoStack} {
		for i := range stack {
			markState(stack[i].preState)
			markState(stack[i].postState)
			markCellDelta(stack[i].preDelta)
			markCellDelta(stack[i].postDelta)
		}
	}

	freed := wb.in.SweepEpoch(epoch, func(id uint32) bool { return live[id] })

	// Drop compiled programs for formula texts that are no longer attached to
	// any cell.
	active := make(map[progKey]bool, len(wb.formulas))
	for c, id := range wb.formulas {
		active[progKey{id: id, sheet: c.Sheet()}] = true
	}
	for k := range wb.programs {
		if !active[k] {
			delete(wb.programs, k)
		}
	}
	return freed
}
