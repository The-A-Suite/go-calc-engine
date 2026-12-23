package engine

import (
	"context"
	"fmt"
	"sort"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

type rangeCellContent struct {
	coord       cell.Coord
	val         cell.CellValue
	hasFormula  bool
	opaque      bool
	formulaText string
	rich        []byte
	hasStyle    bool
	style       uint32
	ghost       bool
	ghostOwned  bool // spill ghost whose anchor is inside the collected rectangle
}

func normalizeRect(r1, c1, r2, c2 uint32) (uint32, uint32, uint32, uint32, error) {
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
		return 0, 0, 0, 0, fmt.Errorf("engine: range out of bounds")
	}
	return r1, c1, r2, c2, nil
}

func inRect(sheet uint16, r1, c1, r2, c2 uint32, c cell.Coord) bool {
	return c.Sheet() == sheet && c.Row() >= r1 && c.Row() <= r2 && c.Col() >= c1 && c.Col() <= c2
}

func (wb *Workbook) collectRangeLocked(sheet uint16, r1, c1, r2, c2 uint32, includeGhosts bool) []rangeCellContent {
	coordSet := make(map[cell.Coord]struct{})
	for key, tile := range wb.tiles {
		if key.Sheet() != sheet {
			continue
		}
		tr1, tr2 := key.TileRow()*storage.TileSize, key.TileRow()*storage.TileSize+storage.TileSize-1
		tc1, tc2 := key.TileCol()*storage.TileSize, key.TileCol()*storage.TileSize+storage.TileSize-1
		if tr2 < r1 || tr1 > r2 || tc2 < c1 || tc1 > c2 {
			continue
		}
		baseRow := key.TileRow() * storage.TileSize
		baseCol := key.TileCol() * storage.TileSize
		for idx := 0; idx < storage.CellsPerTile; idx++ {
			if tile.PopulatedMask[idx>>6]&(uint64(1)<<(uint(idx)&63)) == 0 {
				continue
			}
			row := baseRow + uint32(idx/storage.TileSize)
			col := baseCol + uint32(idx%storage.TileSize)
			if row < r1 || row > r2 || col < c1 || col > c2 {
				continue
			}
			coordSet[cell.MakeCoord(sheet, row, col)] = struct{}{}
		}
	}
	for c := range wb.formulas {
		if inRect(sheet, r1, c1, r2, c2, c) {
			coordSet[c] = struct{}{}
		}
	}
	for c := range wb.opaqueFormulas {
		if inRect(sheet, r1, c1, r2, c2, c) {
			coordSet[c] = struct{}{}
		}
	}
	for c := range wb.cellStyles {
		if inRect(sheet, r1, c1, r2, c2, c) {
			coordSet[c] = struct{}{}
		}
	}
	coords := make([]cell.Coord, 0, len(coordSet))
	for c := range coordSet {
		coords = append(coords, c)
	}
	sort.Slice(coords, func(i, j int) bool { return coords[i] < coords[j] })
	out := make([]rangeCellContent, 0, len(coords))
	for _, c := range coords {
		ghost := wb.isGhostLocked(c)
		if ghost && !includeGhosts {
			continue
		}
		item := rangeCellContent{coord: c, val: wb.cellLocked(c), ghost: ghost}
		if ghost {
			if owner, ok := wb.spillOwnerLocked(c); ok && owner != c && inRect(sheet, r1, c1, r2, c2, owner) {
				item.ghostOwned = true
			}
		}
		if id, ok := wb.formulas[c]; ok {
			item.hasFormula = true
			item.formulaText = wb.in.Get(id)
		} else if id, ok := wb.opaqueFormulas[c]; ok {
			item.hasFormula = true
			item.opaque = true
			item.formulaText = wb.in.Get(id)
		}
		if raw, ok := wb.richText[c]; ok {
			item.rich = append([]byte(nil), raw...)
		}
		if style, ok := wb.cellStyles[c]; ok && style != 0 {
			item.hasStyle = true
			item.style = style
		}
		if item.val.Type == cell.TypeEmpty && !item.hasFormula && !item.hasStyle {
			continue
		}
		out = append(out, item)
	}
	return out
}

func (wb *Workbook) checkDestinationGhosts(sheet uint16, r1, c1, rows, cols uint32) error {
	r2 := int64(r1) + int64(rows) - 1
	c2 := int64(c1) + int64(cols) - 1
	if r2 >= int64(cell.MaxRows) || c2 >= int64(cell.MaxCols) {
		return fmt.Errorf("engine: paste destination out of bounds")
	}
	for r := r1; r <= uint32(r2); r++ {
		for c := c1; c <= uint32(c2); c++ {
			if wb.isGhostLocked(cell.MakeCoord(sheet, r, c)) {
				return ErrSpillProtected
			}
		}
	}
	return nil
}

// checkMoveDestinationGhostsLocked rejects writes into active spill ghosts,
// except ghosts owned by anchors inside the source rectangle being moved:
// those anchors and their ghosts are relocated by the move and re-spilled at
// the destination.
func (wb *Workbook) checkMoveDestinationGhostsLocked(sheet uint16, r1, c1, rows, cols uint32, srcSheet uint16, sr1, sc1, sr2, sc2 uint32) error {
	r2 := int64(r1) + int64(rows) - 1
	c2 := int64(c1) + int64(cols) - 1
	if r2 >= int64(cell.MaxRows) || c2 >= int64(cell.MaxCols) {
		return fmt.Errorf("engine: paste destination out of bounds")
	}
	for r := r1; r <= uint32(r2); r++ {
		for c := c1; c <= uint32(c2); c++ {
			coord := cell.MakeCoord(sheet, r, c)
			if !wb.isGhostLocked(coord) {
				continue
			}
			if owner, ok := wb.spillOwnerLocked(coord); ok && inRect(srcSheet, sr1, sc1, sr2, sc2, owner) {
				continue
			}
			return ErrSpillProtected
		}
	}
	return nil
}

// CopyRange copies the rectangle (r1,c1)-(r2,c2) on sheet to dst as the new
// top-left corner. Formulas are translated for relative/absolute references
// and the workbook is recalculated; the copy is one undo command.
func (wb *Workbook) CopyRange(sheet uint16, r1, c1, r2, c2 uint32, dst cell.Coord) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	if int(dst.Sheet()) >= len(wb.sheets) {
		return fmt.Errorf("engine: destination sheet %d does not exist", dst.Sheet())
	}
	r1, c1, r2, c2, err := normalizeRect(r1, c1, r2, c2)
	if err != nil {
		return err
	}
	rows, cols := r2-r1+1, c2-c1+1
	if err := wb.checkDestinationGhosts(dst.Sheet(), dst.Row(), dst.Col(), rows, cols); err != nil {
		return err
	}
	if err := wb.checkRangeEditableLocked(dst.Sheet(), dst.Row(), dst.Col(), dst.Row()+rows-1, dst.Col()+cols-1); err != nil {
		return err
	}
	pre := wb.captureStateLocked()
	rollback := func(err error) error {
		wb.restoreStateLocked(pre)
		return err
	}
	content := wb.collectRangeLocked(sheet, r1, c1, r2, c2, true)
	resolver := wb.sheetResolverLocked()
	validate := wb.validationMode != DataValidationModeOff
	var destCandidates map[cell.Coord]cell.CellValue
	if validate {
		destCandidates = make(map[cell.Coord]cell.CellValue, len(content))
	}
	// Clear the destination rectangle first.
	for r := uint32(0); r < rows; r++ {
		for c := uint32(0); c < cols; c++ {
			dc := cell.MakeCoord(dst.Sheet(), dst.Row()+r, dst.Col()+c)
			wb.setValueLocked(dc, cell.NewEmpty())
			delete(wb.cellStyles, dc)
		}
	}
	dRow := int(dst.Row()) - int(r1)
	dCol := int(dst.Col()) - int(c1)
	for _, item := range content {
		dc := cell.MakeCoord(dst.Sheet(), dst.Row()+(item.coord.Row()-r1), dst.Col()+(item.coord.Col()-c1))
		if item.ghost && item.ghostOwned {
			// The copied anchor formula recreates this ghost cell when the
			// destination recalculates; writing its cached value here would
			// block the destination spill.
			if item.hasStyle {
				wb.cellStyles[dc] = item.style
			}
			continue
		}
		if item.hasFormula {
			text, err := formula.ShiftFormula(item.formulaText, item.coord.Sheet(), resolver, dRow, dCol)
			if item.opaque {
				if err != nil {
					text = item.formulaText
				}
				if err := wb.setOpaqueFormulaLocked(dc, text, item.val); err != nil {
					return rollback(err)
				}
				if validate {
					destCandidates[dc] = item.val
				}
			} else {
				if err != nil {
					return rollback(err)
				}
				if err := wb.setFormulaLocked(dc, text); err != nil {
					return rollback(err)
				}
				if validate {
					if preview, ok := wb.validationFormulaCandidateLocked(text, dc.Sheet(), dc); ok {
						destCandidates[dc] = preview
					}
				}
			}
		} else if item.val.Type != cell.TypeEmpty {
			wb.setValueLocked(dc, item.val)
			if validate {
				destCandidates[dc] = item.val
			}
		}
		if item.hasStyle {
			wb.cellStyles[dc] = item.style
		}
		if len(item.rich) > 0 && !item.hasFormula {
			wb.richText[dc] = append([]byte(nil), item.rich...)
		}
	}
	if validate {
		for r := uint32(0); r < rows; r++ {
			for c := uint32(0); c < cols; c++ {
				dc := cell.MakeCoord(dst.Sheet(), dst.Row()+r, dst.Col()+c)
				candidate, ok := destCandidates[dc]
				if !ok {
					candidate = cell.NewEmpty()
				}
				if err := wb.checkValidationAfterWriteLocked(dc, candidate); err != nil {
					return rollback(err)
				}
			}
		}
	}
	if err := wb.recompileProgramsLocked(); err != nil {
		return rollback(err)
	}
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		return rollback(err)
	}
	if wb.undoEnabled {
		wb.commitFullEditLocked("CopyRange", pre)
	}
	return nil
}

// MoveRange cuts the rectangle (r1,c1)-(r2,c2) on sheet and pastes it at dst
// (same sheet or another sheet). Formulas anywhere in the workbook that
// referenced moved cells are rewritten to the destination; formulas moved to a
// different sheet keep external references pointing at the source sheet.
func (wb *Workbook) MoveRange(sheet uint16, r1, c1, r2, c2 uint32, dst cell.Coord) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	if int(dst.Sheet()) >= len(wb.sheets) {
		return fmt.Errorf("engine: destination sheet %d does not exist", dst.Sheet())
	}
	r1, c1, r2, c2, err := normalizeRect(r1, c1, r2, c2)
	if err != nil {
		return err
	}
	if dst.Sheet() == sheet && dst.Row() == r1 && dst.Col() == c1 {
		return nil
	}
	rows, cols := r2-r1+1, c2-c1+1
	if err := wb.checkRangeEditableLocked(sheet, r1, c1, r2, c2); err != nil {
		return err
	}
	if err := wb.checkMoveSourceGhostsLocked(sheet, r1, c1, r2, c2); err != nil {
		return err
	}
	if err := wb.checkMoveDestinationGhostsLocked(dst.Sheet(), dst.Row(), dst.Col(), rows, cols, sheet, r1, c1, r2, c2); err != nil {
		return err
	}
	if err := wb.checkRangeEditableLocked(dst.Sheet(), dst.Row(), dst.Col(), dst.Row()+rows-1, dst.Col()+cols-1); err != nil {
		return err
	}
	pre := wb.captureStateLocked()
	rollback := func(err error) error {
		wb.restoreStateLocked(pre)
		return err
	}
	resolver := wb.sheetResolverLocked()
	validate := wb.validationMode != DataValidationModeOff
	// Capture source content before global reference rewriting so moved formula
	// text is available for context-aware cross-sheet translation.
	content := wb.collectRangeLocked(sheet, r1, c1, r2, c2, true)
	var destCandidates map[cell.Coord]cell.CellValue
	if validate {
		destCandidates = make(map[cell.Coord]cell.CellValue, len(content))
	}
	crossSheet := dst.Sheet() != sheet
	if !crossSheet {
		dr, dc := int(dst.Row())-int(r1), int(dst.Col())-int(c1)
		rewrite := func(text string, ctxSheet uint16, _ cell.Coord, _ bool, opaque bool) (string, error) {
			opts := []formula.RewriteOption{}
			if opaque {
				opts = append(opts, formula.WithTolerant())
			}
			return formula.RewriteMove(text, ctxSheet, sheet, resolver, r1, c1, r2, c2, dr, dc, opts...)
		}
		if err := wb.rewriteAllTextsLocked(rewrite); err != nil {
			return rollback(err)
		}
		// Same-sheet move uses the rewritten formula texts for moved cells.
		for i := range content {
			if !content[i].hasFormula {
				continue
			}
			if id, ok := wb.formulas[content[i].coord]; ok {
				content[i].formulaText = wb.in.Get(id)
			} else if id, ok := wb.opaqueFormulas[content[i].coord]; ok {
				content[i].formulaText = wb.in.Get(id)
			}
		}
	} else {
		dstName := wb.sheets[dst.Sheet()].Name
		rewrite := func(text string, ctxSheet uint16, _ cell.Coord, _ bool, opaque bool) (string, error) {
			opts := []formula.RewriteOption{}
			if opaque {
				opts = append(opts, formula.WithTolerant())
			}
			return formula.RewriteMoveTo(text, ctxSheet, sheet, dst.Sheet(), dstName, resolver, r1, c1, r2, c2, dst.Row(), dst.Col(), opts...)
		}
		if err := wb.rewriteAllTextsLocked(rewrite); err != nil {
			return rollback(err)
		}
	}
	// Clear destination rectangle and source rectangle before writing.
	clearCoord := func(c cell.Coord) {
		wb.setValueLocked(c, cell.NewEmpty())
		delete(wb.cellStyles, c)
	}
	for r := uint32(0); r < rows; r++ {
		for c := uint32(0); c < cols; c++ {
			clearCoord(cell.MakeCoord(dst.Sheet(), dst.Row()+r, dst.Col()+c))
		}
	}
	for r := r1; r <= r2; r++ {
		for c := c1; c <= c2; c++ {
			clearCoord(cell.MakeCoord(sheet, r, c))
		}
	}
	for _, item := range content {
		dest := cell.MakeCoord(dst.Sheet(), dst.Row()+(item.coord.Row()-r1), dst.Col()+(item.coord.Col()-c1))
		if item.ghost && item.ghostOwned {
			// The moved anchor formula recreates this ghost cell when the
			// destination recalculates.
			if item.hasStyle {
				wb.cellStyles[dest] = item.style
			}
			continue
		}
		if item.hasFormula {
			text := item.formulaText
			if crossSheet {
				moveCtx := formula.RewriteContext{
					LocalNames:      wb.sheetLocalNamesLocked(sheet),
					SourceSheetName: wb.sheets[sheet].Name,
				}
				if t, ok := wb.tableAtLocked(sheet, item.coord.Row(), item.coord.Col()); ok {
					moveCtx.QualifyTable = t.Name
				}
				opts := []formula.RewriteOption{formula.WithStructContext(moveCtx)}
				if item.opaque {
					opts = append(opts, formula.WithTolerant())
				}
				out, err := formula.RewriteMovedFormula(text, sheet, dst.Sheet(), wb.sheets[sheet].Name, wb.sheets[dst.Sheet()].Name, resolver, r1, c1, r2, c2, dst.Row(), dst.Col(), opts...)
				if err != nil {
					if !item.opaque {
						return rollback(err)
					}
				} else {
					text = out
				}
			}
			if item.opaque {
				if err := wb.setOpaqueFormulaLocked(dest, text, item.val); err != nil {
					return rollback(err)
				}
				if validate {
					destCandidates[dest] = item.val
				}
			} else {
				if err := wb.setFormulaLocked(dest, text); err != nil {
					return rollback(err)
				}
				if validate {
					if preview, ok := wb.validationFormulaCandidateLocked(text, dest.Sheet(), dest); ok {
						destCandidates[dest] = preview
					}
				}
			}
		} else if item.val.Type != cell.TypeEmpty {
			wb.setValueLocked(dest, item.val)
			if validate {
				destCandidates[dest] = item.val
			}
		}
		if item.hasStyle {
			wb.cellStyles[dest] = item.style
		}
		if len(item.rich) > 0 && !item.hasFormula {
			wb.richText[dest] = append([]byte(nil), item.rich...)
		}
	}
	if validate {
		for r := uint32(0); r < rows; r++ {
			for c := uint32(0); c < cols; c++ {
				dc := cell.MakeCoord(dst.Sheet(), dst.Row()+r, dst.Col()+c)
				candidate, ok := destCandidates[dc]
				if !ok {
					candidate = cell.NewEmpty()
				}
				if err := wb.checkValidationAfterWriteLocked(dc, candidate); err != nil {
					return rollback(err)
				}
			}
		}
	}
	if err := wb.recompileProgramsLocked(); err != nil {
		return rollback(err)
	}
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		return rollback(err)
	}
	if wb.undoEnabled {
		wb.commitFullEditLocked("MoveRange", pre)
	}
	return nil
}
