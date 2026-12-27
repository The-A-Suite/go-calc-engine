package engine

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// FindOptions controls FindAll and FindReplace matching.
type FindOptions struct {
	MatchCase       bool
	WholeCell       bool
	IncludeFormulas bool // search formula text instead of computed values for formula cells
	// SkipHiddenSheets excludes cells on hidden and very-hidden sheets.
	SkipHiddenSheets bool
}

// FindMatch describes one FindAll hit.
type FindMatch struct {
	Coord     cell.Coord
	Text      string
	IsFormula bool
}

func (wb *Workbook) allContentCoordsLocked() []cell.Coord {
	set := make(map[cell.Coord]struct{})
	for key, tile := range wb.tiles {
		baseRow := key.TileRow() * storage.TileSize
		baseCol := key.TileCol() * storage.TileSize
		for idx := 0; idx < storage.CellsPerTile; idx++ {
			if tile.PopulatedMask[idx>>6]&(uint64(1)<<(uint(idx)&63)) == 0 {
				continue
			}
			row := baseRow + uint32(idx/storage.TileSize)
			col := baseCol + uint32(idx%storage.TileSize)
			set[cell.MakeCoord(key.Sheet(), row, col)] = struct{}{}
		}
	}
	for c := range wb.formulas {
		set[c] = struct{}{}
	}
	for c := range wb.opaqueFormulas {
		set[c] = struct{}{}
	}
	out := make([]cell.Coord, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (wb *Workbook) valueSearchTextLocked(c cell.Coord) (string, bool) {
	v := wb.cellLocked(c)
	switch v.Type {
	case cell.TypeString:
		return wb.in.Get(v.Handle), true
	case cell.TypeNumber:
		return cell.FormatGeneral(v.Num), true
	case cell.TypeBool:
		if v.Bool {
			return "TRUE", true
		}
		return "FALSE", true
	default:
		return "", false
	}
}

func (wb *Workbook) cellSearchTextLocked(c cell.Coord, includeFormulas bool) (text string, isFormula bool, ok bool) {
	if includeFormulas {
		if id, has := wb.formulas[c]; has {
			return wb.in.Get(id), true, true
		}
		if id, has := wb.opaqueFormulas[c]; has {
			return wb.in.Get(id), true, true
		}
	}
	text, ok = wb.valueSearchTextLocked(c)
	return text, false, ok
}

func textMatches(text, needle string, opts FindOptions) bool {
	if opts.WholeCell {
		if opts.MatchCase {
			return text == needle
		}
		return strings.EqualFold(text, needle)
	}
	if opts.MatchCase {
		return strings.Contains(text, needle)
	}
	return strings.Contains(strings.ToLower(text), strings.ToLower(needle))
}

func replaceTextAll(text, needle, replacement string, opts FindOptions) (string, int) {
	if needle == "" {
		return text, 0
	}
	if opts.WholeCell {
		if !textMatches(text, needle, opts) {
			return text, 0
		}
		return replacement, 1
	}
	if opts.MatchCase {
		n := strings.Count(text, needle)
		if n == 0 {
			return text, 0
		}
		return strings.ReplaceAll(text, needle, replacement), n
	}
	lowerText := strings.ToLower(text)
	lowerNeedle := strings.ToLower(needle)
	var b strings.Builder
	count := 0
	pos := 0
	for {
		idx := strings.Index(lowerText[pos:], lowerNeedle)
		if idx < 0 {
			b.WriteString(text[pos:])
			break
		}
		idx += pos
		b.WriteString(text[pos:idx])
		b.WriteString(replacement)
		count++
		pos = idx + len(needle)
	}
	if count == 0 {
		return text, 0
	}
	return b.String(), count
}

// skipHiddenSheetLocked reports whether c lies on a hidden sheet and the
// caller asked FindAll/FindReplace to skip hidden sheets.
func (wb *Workbook) skipHiddenSheetLocked(c cell.Coord, opts FindOptions) bool {
	if !opts.SkipHiddenSheets {
		return false
	}
	sheet := int(c.Sheet())
	return sheet < len(wb.sheets) && wb.sheets[sheet].Visibility != SheetVisible
}

// FindAll returns all cells matching needle in deterministic coordinate order.
func (wb *Workbook) FindAll(needle string, opts FindOptions) []FindMatch {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if needle == "" {
		return nil
	}
	coords := wb.allContentCoordsLocked()
	var out []FindMatch
	for _, c := range coords {
		if wb.skipHiddenSheetLocked(c, opts) {
			continue
		}
		text, isFormula, ok := wb.cellSearchTextLocked(c, opts.IncludeFormulas)
		if !ok || !textMatches(text, needle, opts) {
			continue
		}
		out = append(out, FindMatch{Coord: c, Text: text, IsFormula: isFormula})
	}
	return out
}

// FindReplace replaces occurrences of needle with replacement. With
// IncludeFormulas set, formula cells are matched/replaced in their formula text
// (recompiled and validated; failure rolls the workbook back) and non-formula
// string cells are also replaced. Without it, only literal string cells are
// modified (formula cells are treated as read-only). The operation records a
// single "Replace" undo command and returns the number of occurrences
// replaced.
func (wb *Workbook) FindReplace(needle, replacement string, opts FindOptions) (int, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if needle == "" {
		return 0, nil
	}
	coords := wb.allContentCoordsLocked()
	var targets []cell.Coord
	for _, c := range coords {
		if wb.skipHiddenSheetLocked(c, opts) || wb.isGhostLocked(c) {
			continue
		}
		text, _, ok := wb.cellSearchTextLocked(c, opts.IncludeFormulas)
		if ok && textMatches(text, needle, opts) {
			targets = append(targets, c)
		}
	}
	if len(targets) == 0 {
		return 0, nil
	}
	for _, c := range targets {
		if err := wb.checkCellEditableLocked(c); err != nil {
			return 0, err
		}
	}
	pre := wb.captureStateLocked()
	rollback := func(err error) error {
		wb.restoreStateLocked(pre)
		return err
	}
	count := 0
	formulaChanged := false
	for _, c := range targets {
		if id, has := wb.formulas[c]; has && opts.IncludeFormulas {
			text := wb.in.Get(id)
			updated, n := replaceTextAll(text, needle, replacement, opts)
			if n == 0 {
				continue
			}
			if err := wb.setFormulaLocked(c, updated); err != nil {
				return 0, rollback(err)
			}
			count += n
			formulaChanged = true
			continue
		}
		if id, has := wb.opaqueFormulas[c]; has && opts.IncludeFormulas {
			text := wb.in.Get(id)
			updated, n := replaceTextAll(text, needle, replacement, opts)
			if n == 0 {
				continue
			}
			if err := wb.setOpaqueFormulaLocked(c, updated, wb.cellLocked(c)); err != nil {
				return 0, rollback(err)
			}
			count += n
			formulaChanged = true
			continue
		}
		v := wb.cellLocked(c)
		if v.Type != cell.TypeString {
			continue
		}
		text := wb.in.Get(v.Handle)
		updated, n := replaceTextAll(text, needle, replacement, opts)
		if n == 0 {
			continue
		}
		if updated == "" {
			wb.setValueLocked(c, cell.NewEmpty())
		} else {
			id, ok := wb.in.TryIntern(updated)
			if !ok {
				return 0, rollback(fmt.Errorf("engine: string interner ceiling exceeded"))
			}
			wb.setValueLocked(c, cell.NewString(id))
		}
		count += n
	}
	if count == 0 {
		return 0, nil
	}
	if formulaChanged {
		if err := wb.recompileProgramsLocked(); err != nil {
			return 0, rollback(err)
		}
		wb.markAllDirtyLocked()
	}
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		return 0, rollback(err)
	}
	if wb.undoEnabled {
		wb.commitFullEditLocked("Replace", pre)
	}
	return count, nil
}
