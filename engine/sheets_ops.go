package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// RenameSheet renames a sheet and rewrites sheet-qualified references in every
// formula and defined name to the new name. Unqualified references follow the
// sheet automatically and are left untouched.
func (wb *Workbook) RenameSheet(sheet uint16, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return fmt.Errorf("engine: sheet name must not be empty")
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheetEditableLocked(sheet); err != nil {
		return err
	}
	if wb.structureProtected {
		return ErrWorkbookProtected
	}
	if wb.sheets[sheet].Name == newName {
		return nil
	}
	for _, s := range wb.sheets {
		if s.ID != sheet && strings.EqualFold(s.Name, newName) {
			return fmt.Errorf("engine: sheet %q already exists", newName)
		}
	}
	pre := wb.captureStateLocked()
	rollback := func(err error) error {
		wb.restoreStateLocked(pre)
		return err
	}
	oldResolver := wb.sheetResolverLocked()
	rewrite := func(text string, ctxSheet uint16, _ cell.Coord, _ bool, opaque bool) (string, error) {
		var opts []formula.RewriteOption
		if opaque {
			opts = append(opts, formula.WithTolerant())
		}
		return formula.RewriteRenameSheet(text, ctxSheet, sheet, newName, oldResolver, opts...)
	}
	if err := wb.rewriteAllTextsLocked(rewrite); err != nil {
		return rollback(err)
	}
	if err := wb.rewriteColumnFormulasRenameSheetLocked(sheet, newName, oldResolver); err != nil {
		return rollback(err)
	}
	wb.sheets[sheet].Name = newName
	if err := wb.recompileProgramsLocked(); err != nil {
		return rollback(err)
	}
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		return rollback(err)
	}
	if wb.undoEnabled {
		wb.commitFullEditLocked("RenameSheet", pre)
	}
	return nil
}

// DuplicateSheet copies a sheet's cells, formulas, styles, layout metadata,
// comments, hyperlinks, data validations, and conditional formats into a new
// sheet with the given name, returning the new sheet id. Formulas are copied
// verbatim, so unqualified references point at the copy while qualified
// references keep pointing at their original sheets.
func (wb *Workbook) DuplicateSheet(sheet uint16, newName string) (uint16, error) {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return 0, fmt.Errorf("engine: sheet name must not be empty")
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheetEditableLocked(sheet); err != nil {
		return 0, err
	}
	if wb.structureProtected {
		return 0, ErrWorkbookProtected
	}
	for _, s := range wb.sheets {
		if strings.EqualFold(s.Name, newName) {
			return 0, fmt.Errorf("engine: sheet %q already exists", newName)
		}
	}
	if len(wb.sheets) >= cell.MaxSheets {
		return 0, fmt.Errorf("engine: too many sheets")
	}
	pre := wb.captureStateLocked()
	rollback := func(err error) (uint16, error) {
		wb.restoreStateLocked(pre)
		return 0, err
	}
	newID := uint16(len(wb.sheets))
	wb.sheets = append(wb.sheets, Sheet{ID: newID, Name: newName, Visibility: SheetVisible})

	// Cells: deep-copy tiles, dropping spill ghosts (recalculated on the copy).
	for k, tile := range wb.tiles {
		if k.Sheet() != sheet {
			continue
		}
		cp := *tile
		tr, tc := k.TileRow()*storage.TileSize, k.TileCol()*storage.TileSize
		for r := 0; r < storage.TileSize; r++ {
			mask := cp.SpillGhostMask[r]
			if mask == 0 {
				continue
			}
			for c := 0; c < storage.TileSize; c++ {
				if mask&(uint64(1)<<uint(c)) != 0 {
					cp.Set(tr+uint32(r), tc+uint32(c), cell.NewEmpty())
				}
			}
			cp.SpillGhostMask[r] = 0
		}
		nk := storage.MakeTileKey(newID, tr, tc)
		wb.tiles[nk] = &cp
	}
	wb.tileGen++
	wb.writeTile = nil

	for c, id := range wb.formulas {
		if c.Sheet() == sheet {
			wb.formulas[cell.MakeCoord(newID, c.Row(), c.Col())] = id
			wb.invalidatePublishedFormulasLocked()
		}
	}
	for c, id := range wb.opaqueFormulas {
		if c.Sheet() == sheet {
			wb.opaqueFormulas[cell.MakeCoord(newID, c.Row(), c.Col())] = id
		}
	}
	for c, raw := range wb.richText {
		if c.Sheet() == sheet {
			wb.richText[cell.MakeCoord(newID, c.Row(), c.Col())] = append([]byte(nil), raw...)
		}
	}
	for c, style := range wb.cellStyles {
		if c.Sheet() == sheet {
			wb.cellStyles[cell.MakeCoord(newID, c.Row(), c.Col())] = style
		}
	}
	if cols := wb.columnFormulas[sheet]; len(cols) > 0 {
		if wb.columnFormulas == nil {
			wb.columnFormulas = make(map[uint16]map[uint32]ColumnFormula)
		}
		cp := make(map[uint32]ColumnFormula, len(cols))
		for col, cf := range cols {
			cf.Sheet = newID
			cp[col] = cf
		}
		wb.columnFormulas[newID] = cp
		_ = wb.writeColumnFormulasExtrasLocked()
	}
	if cols := wb.colStyles[sheet]; len(cols) > 0 {
		wb.colStyles[newID] = cloneSheetStyleEntry(cols)
	}
	if rows := wb.rowStyles[sheet]; len(rows) > 0 {
		wb.rowStyles[newID] = cloneSheetStyleEntry(rows)
	}
	for anchor, rect := range wb.arrayRects {
		if anchor.Sheet() == sheet {
			rect.Sheet = newID
			wb.arrayRects[cell.MakeCoord(newID, anchor.Row(), anchor.Col())] = rect
		}
	}
	if meta, ok := wb.sheetMeta[sheet]; ok {
		wb.sheetMeta[newID] = meta.clone()
	}
	for c, cm := range wb.comments {
		if c.Sheet() == sheet {
			cp := cm
			cp.Sheet = newID
			wb.comments[cell.MakeCoord(newID, cm.Row, cm.Col)] = cp
		}
	}
	threadIDs := make(map[string]string)
	for _, tc := range wb.threadedComments {
		if tc.Sheet == sheet {
			threadIDs[tc.ID] = newGUID()
		}
	}
	for _, tc := range wb.threadedComments {
		if tc.Sheet != sheet {
			continue
		}
		cp := tc
		cp.ID = threadIDs[tc.ID]
		if pid, ok := threadIDs[tc.ParentID]; ok {
			cp.ParentID = pid
		}
		cp.Sheet = newID
		wb.threadedComments[cp.ID] = cp
	}
	for c, h := range wb.hyperlinks {
		if c.Sheet() == sheet {
			cp := h
			cp.Sheet = newID
			wb.hyperlinks[cell.MakeCoord(newID, h.Row, h.Col)] = cp
		}
	}
	for _, dv := range wb.validations {
		if dv.Sheet != sheet {
			continue
		}
		cp := dv.clone()
		cp.ID = wb.nextValidationIDLocked()
		cp.Sheet = newID
		wb.validations[cp.ID] = cp
	}
	for _, cf := range wb.conditionalFormats {
		if cf.Sheet != sheet {
			continue
		}
		cp := cf.clone()
		cp.ID = wb.nextConditionalIDLocked()
		cp.Sheet = newID
		wb.conditionalFormats[cp.ID] = cp
	}

	if err := wb.recompileProgramsLocked(); err != nil {
		return rollback(err)
	}
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		return rollback(err)
	}
	if wb.undoEnabled {
		wb.commitFullEditLocked("DuplicateSheet", pre)
	}
	return newID, nil
}
