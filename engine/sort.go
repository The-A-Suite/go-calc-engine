package engine

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// SortKey selects a column within a sorted range. Col is a zero-based offset
// from the range's left edge.
type SortKey struct {
	Col        uint32
	Descending bool
}

// SortOptions configures SortRange.
type SortOptions struct {
	Keys      []SortKey
	HasHeader bool // leave the first row in place (header row)
	MatchCase bool // case-sensitive text comparison
}

func sortTypeRank(v cell.CellValue) int {
	switch v.Type {
	case cell.TypeNumber:
		return 0
	case cell.TypeString:
		return 1
	case cell.TypeBool:
		return 2
	case cell.TypeError:
		return 3
	default:
		return 4
	}
}

func compareSortValues(a, b cell.CellValue, desc, matchCase bool, res cell.StringResolver) int {
	aBlank := a.Type == cell.TypeEmpty
	bBlank := b.Type == cell.TypeEmpty
	if aBlank || bBlank {
		if aBlank && bBlank {
			return 0
		}
		if aBlank {
			return 1
		}
		return -1
	}
	ra, rb := sortTypeRank(a), sortTypeRank(b)
	cmp := 0
	if ra != rb {
		cmp = ra - rb
	} else {
		switch a.Type {
		case cell.TypeNumber:
			switch {
			case a.Num < b.Num:
				cmp = -1
			case a.Num > b.Num:
				cmp = 1
			}
		case cell.TypeString:
			as, bs := res(a.Handle), res(b.Handle)
			if matchCase {
				cmp = strings.Compare(as, bs)
			} else {
				cmp = strings.Compare(strings.ToLower(as), strings.ToLower(bs))
				if cmp == 0 {
					cmp = strings.Compare(as, bs)
				}
			}
		case cell.TypeBool:
			if a.Bool != b.Bool {
				if !a.Bool {
					cmp = -1
				} else {
					cmp = 1
				}
			}
		case cell.TypeError:
			cmp = int(a.Err) - int(b.Err)
		}
	}
	if desc {
		cmp = -cmp
	}
	return cmp
}

// SortRange stably sorts the rows of (r1,c1)-(r2,c2) by the configured keys.
// Formulas move with their rows and relative references are translated by the
// row delta. Merged ranges, spill footprints, and spill ghosts intersecting the
// range are rejected. The operation records a single "Sort" undo command.
func (wb *Workbook) SortRange(sheet uint16, r1, c1, r2, c2 uint32, opts SortOptions) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.sortRangeLocked(sheet, r1, c1, r2, c2, opts)
}

func (wb *Workbook) sortRangeLocked(sheet uint16, r1, c1, r2, c2 uint32, opts SortOptions) error {
	if err := wb.checkSheetPermissionLocked(sheet, permSort); err != nil {
		return err
	}
	r1, c1, r2, c2, err := normalizeRect(r1, c1, r2, c2)
	if err != nil {
		return err
	}
	if err := wb.checkRangeEditableLocked(sheet, r1, c1, r2, c2); err != nil {
		return err
	}
	width := c2 - c1 + 1
	if len(opts.Keys) == 0 {
		return fmt.Errorf("engine: sort requires at least one key")
	}
	for _, k := range opts.Keys {
		if k.Col >= width {
			return fmt.Errorf("engine: sort key column %d outside range", k.Col)
		}
	}
	rowStart := r1
	if opts.HasHeader {
		rowStart++
	}
	if rowStart > r2 {
		return nil
	}
	if err := wb.checkDestinationGhosts(sheet, r1, c1, r2-r1+1, width); err != nil {
		return err
	}
	targetRect := formula.RangeRect{Sheet: sheet, R1: r1, C1: c1, R2: r2, C2: c2}
	for _, rec := range wb.spills {
		if rectsIntersect(targetRect, rec.rect) {
			return fmt.Errorf("engine: sort range intersects a spilled array")
		}
	}
	for _, rect := range wb.arrayRects {
		if rectsIntersect(targetRect, rect) {
			return fmt.Errorf("engine: sort range intersects an array formula")
		}
	}
	for _, m := range wb.sheetMeta[sheet].Merges {
		if r1 <= m.R2 && m.R1 <= r2 && c1 <= m.C2 && m.C1 <= c2 {
			return fmt.Errorf("engine: sort range intersects a merged range")
		}
	}

	content := wb.collectRangeLocked(sheet, r1, c1, r2, c2, false)
	byRow := make(map[uint32]map[uint32]rangeCellContent)
	valueAt := func(row, colOffset uint32) cell.CellValue {
		if cols, ok := byRow[row]; ok {
			if item, ok := cols[colOffset]; ok {
				return item.val
			}
		}
		return cell.NewEmpty()
	}
	for _, item := range content {
		r := item.coord.Row()
		if byRow[r] == nil {
			byRow[r] = make(map[uint32]rangeCellContent)
		}
		byRow[r][item.coord.Col()-c1] = item
	}
	order := make([]uint32, 0, r2-rowStart+1)
	for r := rowStart; r <= r2; r++ {
		order = append(order, r)
	}
	resolve := wb.in.Get
	sort.SliceStable(order, func(i, j int) bool {
		ri, rj := order[i], order[j]
		for _, k := range opts.Keys {
			vi := valueAt(ri, k.Col)
			vj := valueAt(rj, k.Col)
			if cmp := compareSortValues(vi, vj, k.Descending, opts.MatchCase, resolve); cmp != 0 {
				return cmp < 0
			}
		}
		return false
	})

	pre := wb.captureStateLocked()
	rollback := func(err error) error {
		wb.restoreStateLocked(pre)
		return err
	}
	// Clear all data-row cells in the rectangle before rewriting sorted rows.
	for _, item := range content {
		if item.coord.Row() < rowStart {
			continue
		}
		wb.setValueLocked(item.coord, cell.NewEmpty())
		delete(wb.cellStyles, item.coord)
		delete(wb.richText, item.coord)
	}
	resolver := wb.sheetResolverLocked()
	for idx, origRow := range order {
		destRow := rowStart + uint32(idx)
		dRow := int(destRow) - int(origRow)
		cols := byRow[origRow]
		if len(cols) == 0 {
			continue
		}
		relCols := make([]uint32, 0, len(cols))
		for rel := range cols {
			relCols = append(relCols, rel)
		}
		sort.Slice(relCols, func(i, j int) bool { return relCols[i] < relCols[j] })
		for _, rel := range relCols {
			item := cols[rel]
			dest := cell.MakeCoord(sheet, destRow, c1+rel)
			if item.hasFormula {
				text, err := formula.ShiftFormula(item.formulaText, sheet, resolver, dRow, 0)
				if item.opaque {
					if err != nil {
						text = item.formulaText
					}
					if err := wb.setOpaqueFormulaLocked(dest, text, item.val); err != nil {
						return rollback(err)
					}
				} else {
					if err != nil {
						return rollback(err)
					}
					if err := wb.setFormulaLocked(dest, text); err != nil {
						return rollback(err)
					}
				}
			} else if item.val.Type != cell.TypeEmpty || len(item.rich) > 0 {
				wb.setValueLocked(dest, item.val)
				if len(item.rich) > 0 {
					wb.richText[dest] = append([]byte(nil), item.rich...)
				}
			}
			if item.hasStyle {
				wb.cellStyles[dest] = item.style
			}
		}
	}
	if err := wb.recompileProgramsLocked(); err != nil {
		return rollback(err)
	}
	wb.markAllDirtyLocked()
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		return rollback(err)
	}
	if wb.undoEnabled {
		wb.commitFullEditLocked("Sort", pre)
	}
	return nil
}
