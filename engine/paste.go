package engine

import (
	"context"
	"fmt"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// PasteOptions selects what PasteSpecial copies from the source rectangle.
type PasteOptions struct {
	Values       bool // copy computed values (including formula results) as constants
	Formulas     bool // copy formulas (translated for relative/absolute refs)
	Formats      bool // copy cell styles (and clear destination styles for unstyled cells)
	ColumnWidths bool // copy source column widths to destination columns
	Transpose    bool // transpose rows/columns
	SkipBlanks   bool // leave destination cells untouched where source cells are blank
}

// Convenience paste option presets.
var (
	PasteAll      = PasteOptions{Values: true, Formulas: true, Formats: true}
	PasteValues   = PasteOptions{Values: true}
	PasteFormats  = PasteOptions{Formats: true}
	PasteFormulas = PasteOptions{Formulas: true}
)

// PasteSpecial copies the rectangle (r1,c1)-(r2,c2) on sheet into the
// destination rectangle starting at dst according to opts. The operation is
// transactional and records a single "Paste" undo command.
func (wb *Workbook) PasteSpecial(sheet uint16, r1, c1, r2, c2 uint32, dst cell.Coord, opts PasteOptions) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.pasteSpecialLocked(sheet, r1, c1, r2, c2, dst, opts, true)
}

// pasteSpecialLocked implements PasteSpecial with the workbook lock held.
// record=false is used by the paste undo command's redo closure to re-apply
// the paste from the (restored) source range without recording another command.
func (wb *Workbook) pasteSpecialLocked(sheet uint16, r1, c1, r2, c2 uint32, dst cell.Coord, opts PasteOptions, record bool) error {
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	if !opts.Values && !opts.Formulas && !opts.Formats && !opts.ColumnWidths {
		return fmt.Errorf("engine: paste options must select values, formulas, formats, or column widths")
	}
	r1, c1, r2, c2, err := normalizeRect(r1, c1, r2, c2)
	if err != nil {
		return err
	}
	rows, cols := r2-r1+1, c2-c1+1
	destRows, destCols := rows, cols
	if opts.Transpose {
		destRows, destCols = cols, rows
	}
	if err := wb.checkDestinationGhosts(dst.Sheet(), dst.Row(), dst.Col(), destRows, destCols); err != nil {
		return err
	}
	if opts.Values || opts.Formulas {
		if err := wb.checkRangeEditableLocked(dst.Sheet(), dst.Row(), dst.Col(), dst.Row()+destRows-1, dst.Col()+destCols-1); err != nil {
			return err
		}
	}
	if opts.Formats {
		if err := wb.checkRangeFormatEditableLocked(dst.Sheet(), dst.Row(), dst.Col(), dst.Row()+destRows-1, dst.Col()+destCols-1); err != nil {
			return err
		}
	}
	if opts.ColumnWidths {
		if err := wb.checkSheetPermissionLocked(dst.Sheet(), permFormatColumns); err != nil {
			return err
		}
	}
	content := wb.collectRangeLocked(sheet, r1, c1, r2, c2, true)
	byCoord := make(map[cell.Coord]rangeCellContent, len(content))
	for _, item := range content {
		byCoord[item.coord] = item
	}
	// Column-width copies still fall back to a full-state undo snapshot;
	// value/formula/format pastes use a sparse destination delta so redo can
	// re-run the paste without retaining millions of cell snapshots.
	fullState := opts.ColumnWidths
	var preState *wbState
	var delta *pasteDelta
	if fullState {
		if record {
			preState = wb.captureStateLocked()
		}
	} else {
		delta = wb.capturePasteDeltaLocked(dst.Sheet(), dst.Row(), dst.Col(),
			dst.Row()+destRows-1, dst.Col()+destCols-1, opts.Formats)
	}
	rollback := func(err error) error {
		if fullState {
			if preState != nil {
				wb.restoreStateLocked(preState)
			}
			return err
		}
		wb.undoPasteDeltaLocked(delta)
		return err
	}
	resolver := wb.sheetResolverLocked()

	sourceAt := func(dr, dc uint32) cell.Coord {
		if opts.Transpose {
			return cell.MakeCoord(sheet, r1+dc, c1+dr)
		}
		return cell.MakeCoord(sheet, r1+dr, c1+dc)
	}
	destAt := func(dr, dc uint32) cell.Coord {
		return cell.MakeCoord(dst.Sheet(), dst.Row()+dr, dst.Col()+dc)
	}
	blankItem := func(item rangeCellContent, ok bool) bool {
		return !ok || (item.val.Type == cell.TypeEmpty && !item.hasFormula && len(item.rich) == 0)
	}

	contentPaste := opts.Values || opts.Formulas
	for dr := uint32(0); dr < destRows; dr++ {
		for dc := uint32(0); dc < destCols; dc++ {
			item, ok := byCoord[sourceAt(dr, dc)]
			if opts.SkipBlanks && blankItem(item, ok) {
				continue
			}
			skipSpillGhost := ok && item.ghost && item.ghostOwned && opts.Formulas
			destination := destAt(dr, dc)
			writeCoord := wb.mergeAnchorLocked(destination)
			if contentPaste {
				candidate := cell.NewEmpty()
				wb.setValueLocked(writeCoord, cell.NewEmpty())
				if ok && !skipSpillGhost {
					if item.hasFormula {
						switch {
						case opts.Formulas:
							var text string
							var err error
							if opts.Transpose {
								text, err = formula.TransposeFormula(
									item.formulaText, item.coord.Sheet(), resolver,
									int(item.coord.Row()), int(item.coord.Col()),
									int(writeCoord.Row()), int(writeCoord.Col()),
								)
							} else {
								text, err = formula.ShiftFormula(
									item.formulaText, item.coord.Sheet(), resolver,
									int(writeCoord.Row())-int(item.coord.Row()),
									int(writeCoord.Col())-int(item.coord.Col()),
								)
							}
							if item.opaque {
								if err != nil {
									text = item.formulaText
								}
								if err := wb.setOpaqueFormulaLocked(writeCoord, text, item.val); err != nil {
									return rollback(err)
								}
								candidate = item.val
							} else {
								if err != nil {
									return rollback(err)
								}
								if err := wb.setFormulaLocked(writeCoord, text); err != nil {
									return rollback(err)
								}
								if preview, ok := wb.validationFormulaCandidateLocked(text, writeCoord.Sheet(), writeCoord); ok {
									candidate = preview
								}
							}
						case opts.Values:
							wb.setValueLocked(writeCoord, item.val)
							candidate = item.val
						}
					} else if opts.Values && (item.val.Type != cell.TypeEmpty || len(item.rich) > 0) {
						wb.setValueLocked(writeCoord, item.val)
						candidate = item.val
						if len(item.rich) > 0 {
							wb.richText[writeCoord] = append([]byte(nil), item.rich...)
						}
					}
				}
				if err := wb.checkValidationAfterWriteLocked(writeCoord, candidate); err != nil {
					return rollback(err)
				}
			}
			if opts.Formats {
				if ok && item.hasStyle {
					wb.cellStyles[destination] = item.style
				} else {
					delete(wb.cellStyles, destination)
				}
			}
		}
	}

	if opts.ColumnWidths {
		meta := wb.sheetMeta[dst.Sheet()].clone()
		for i := uint32(0); i < cols; i++ {
			dstCol := dst.Col() + i
			if dstCol >= cell.MaxCols {
				return rollback(fmt.Errorf("engine: pasted column widths out of bounds"))
			}
			if w, ok := wb.sheetMeta[sheet].ColWidths[c1+i]; ok {
				if meta.ColWidths == nil {
					meta.ColWidths = make(map[uint32]float64)
				}
				meta.ColWidths[dstCol] = w
			}
		}
		wb.sheetMeta[dst.Sheet()] = meta
	}

	if contentPaste || opts.Formats {
		if err := wb.recompileProgramsLocked(); err != nil {
			return rollback(err)
		}
		wb.markAllDirtyLocked()
		// Redo re-runs the paste without recording; the undo/redo driver
		// recalculates immediately after applyPost, so skip the extra pass.
		if record {
			if _, err := wb.calculateLocked(context.Background()); err != nil {
				return rollback(err)
			}
		}
	} else {
		wb.publishLocked()
	}
	if fullState {
		if record && wb.undoEnabled {
			wb.commitFullEditLocked("Paste", preState)
		} else {
			wb.maybeAutoCalcLocked()
		}
		return nil
	}
	if record && wb.undoEnabled {
		pre := delta.pre
		srcSheet, sr1, sc1, sr2, sc2 := sheet, r1, c1, r2, c2
		dstCoord, postOpts := dst, opts
		cmd := EditCommand{
			Name:        "Paste",
			PrePins:     deltaPins(pre),
			PreSlabPins: deltaSlabPins(pre),
			preDelta:    pre,
		}
		cmd.applyPre = func() { wb.undoPasteDeltaLocked(delta) }
		cmd.applyPost = func() {
			_ = wb.pasteSpecialLocked(srcSheet, sr1, sc1, sr2, sc2, dstCoord, postOpts, false)
		}
		wb.pushUndoLocked(cmd)
	}
	wb.maybeAutoCalcLocked()
	return nil
}

// ClearContents removes values, formulas, rich text, and spill/CSE footprints
// from the rectangle while preserving cell styles.
func (wb *Workbook) ClearContents(sheet uint16, r1, c1, r2, c2 uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	r1, c1, r2, c2, err := normalizeRect(r1, c1, r2, c2)
	if err != nil {
		return err
	}
	if err := wb.checkRangeEditableLocked(sheet, r1, c1, r2, c2); err != nil {
		return err
	}
	if err := wb.checkDestinationGhosts(sheet, r1, c1, r2-r1+1, c2-c1+1); err != nil {
		return err
	}
	content := wb.collectRangeLocked(sheet, r1, c1, r2, c2, false)
	anchors := make([]cell.Coord, 0, len(content))
	for _, item := range content {
		if item.val.Type == cell.TypeEmpty && !item.hasFormula && len(item.rich) == 0 {
			continue
		}
		anchors = append(anchors, item.coord)
	}
	if len(anchors) == 0 {
		return nil
	}
	if wb.sheetHasColumnFormulasLocked(sheet) {
		preFull := wb.beginFullEditLocked()
		wb.clearCellsLocked(anchors)
		wb.syncColumnFormulasLocked()
		if _, err := wb.calculateLocked(context.Background()); err != nil {
			if preFull != nil {
				wb.restoreStateLocked(preFull)
			}
			wb.invalidateGraphLocked()
			return err
		}
		wb.commitFullEditLocked("Clear", preFull)
		return nil
	}
	pre := wb.captureCellDeltaLocked(anchors...)
	wb.clearCellsLocked(anchors)
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		wb.applyCellDeltaLocked(pre)
		wb.invalidateGraphLocked()
		return err
	}
	wb.commitClearDeltaLocked("Clear", anchors, pre)
	return nil
}

// ClearFormats removes cell styles from the rectangle while preserving cell
// contents and layout metadata. Column defaults for columns intersecting the
// rectangle and row defaults for rows intersecting it are cleared as well, so
// cells in the rectangle render unformatted after the clear.
func (wb *Workbook) ClearFormats(sheet uint16, r1, c1, r2, c2 uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	r1, c1, r2, c2, err := normalizeRect(r1, c1, r2, c2)
	if err != nil {
		return err
	}
	if err := wb.checkRangeFormatEditableLocked(sheet, r1, c1, r2, c2); err != nil {
		return err
	}
	delta := &styleDelta{}
	changed := false
	for c, style := range wb.cellStyles {
		if inRect(sheet, r1, c1, r2, c2, c) {
			delta.cells = append(delta.cells, cellStyleChange{coord: c, pre: style, post: 0})
			delete(wb.cellStyles, c)
			changed = true
		}
	}
	if cols := wb.colStyles[sheet]; len(cols) > 0 {
		for col, style := range cols {
			if col >= c1 && col <= c2 {
				delta.cols = append(delta.cols, sheetStyleChange{sheet: sheet, index: col, pre: style, post: 0})
				delete(cols, col)
				changed = true
			}
		}
		if len(cols) == 0 {
			delete(wb.colStyles, sheet)
		}
	}
	if rows := wb.rowStyles[sheet]; len(rows) > 0 {
		for row, style := range rows {
			if row >= r1 && row <= r2 {
				delta.rows = append(delta.rows, sheetStyleChange{sheet: sheet, index: row, pre: style, post: 0})
				delete(rows, row)
				changed = true
			}
		}
		if len(rows) == 0 {
			delete(wb.rowStyles, sheet)
		}
	}
	if !changed {
		return nil
	}
	rollback := func(err error) error {
		wb.applyStyleDeltaLocked(delta, false)
		wb.invalidateGraphLocked()
		wb.markAllDirtyLocked()
		_, _ = wb.calculateLocked(context.Background())
		return err
	}
	wb.markAllDirtyLocked()
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		return rollback(err)
	}
	wb.commitStyleDeltaLocked("Clear", delta)
	return nil
}
