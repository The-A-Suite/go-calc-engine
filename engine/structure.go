package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// InsertRows inserts count blank rows at zero-based row at on sheet. Cell
// values, formulas, styles, layout metadata, tables, and references in every
// formula and defined name are shifted or expanded; spill footprints are
// recalculated.
func (wb *Workbook) InsertRows(sheet uint16, at, count uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.reshapeLocked("InsertRows", sheet, formula.AxisRow, at, count, true)
}

// DeleteRows deletes count rows starting at zero-based row at on sheet.
// References into deleted cells become #REF!; ranges shrink around them.
func (wb *Workbook) DeleteRows(sheet uint16, at, count uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.reshapeLocked("DeleteRows", sheet, formula.AxisRow, at, count, false)
}

// InsertCols inserts count blank columns at zero-based column at on sheet.
func (wb *Workbook) InsertCols(sheet uint16, at, count uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.reshapeLocked("InsertCols", sheet, formula.AxisCol, at, count, true)
}

// DeleteCols deletes count columns starting at zero-based column at on sheet.
func (wb *Workbook) DeleteCols(sheet uint16, at, count uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.reshapeLocked("DeleteCols", sheet, formula.AxisCol, at, count, false)
}

func axisLimit(axis formula.Axis) uint32 {
	if axis == formula.AxisRow {
		return cell.MaxRows
	}
	return cell.MaxCols
}

func (wb *Workbook) reshapeLocked(name string, sheet uint16, axis formula.Axis, at, count uint32, insert bool) error {
	perm := permDeleteRows
	switch {
	case axis == formula.AxisRow && insert:
		perm = permInsertRows
	case axis == formula.AxisRow:
		perm = permDeleteRows
	case insert:
		perm = permInsertColumns
	default:
		perm = permDeleteColumns
	}
	if err := wb.checkSheetPermissionLocked(sheet, perm); err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("engine: %s count must be positive", name)
	}
	limit := axisLimit(axis)
	if at >= limit || count > limit-at {
		return fmt.Errorf("engine: %s range out of bounds", name)
	}
	pre := wb.captureStateLocked()
	rollback := func(err error) error {
		wb.restoreStateLocked(pre)
		return err
	}
	oldResolver := wb.sheetResolverLocked()
	removedTables := make(map[string]bool)
	removedColumns := make(map[string]map[string]bool)
	for _, t := range wb.tables {
		if t.Sheet != sheet {
			continue
		}
		effects := tableEditForStructural(t, axis, at, count, insert)
		if effects.removed {
			removedTables[strings.ToLower(t.Name)] = true
			continue
		}
		for _, idx := range effects.removedCols {
			if idx < 0 || idx >= len(t.Columns) {
				continue
			}
			key := strings.ToLower(t.Name)
			if removedColumns[key] == nil {
				removedColumns[key] = make(map[string]bool)
			}
			removedColumns[key][strings.ToLower(t.Columns[idx])] = true
		}
	}
	knownNames := wb.knownNameSetLocked()
	rewrite := func(text string, ctxSheet uint16, atCoord cell.Coord, hasAt bool, opaque bool) (string, error) {
		ctx := formula.RewriteContext{
			RemovedTables:  removedTables,
			RemovedColumns: removedColumns,
			KnownNames:     knownNames,
		}
		if hasAt {
			if t, ok := wb.tableAtLocked(atCoord.Sheet(), atCoord.Row(), atCoord.Col()); ok {
				ctx.ActiveTable = t.Name
			}
		}
		opts := []formula.RewriteOption{formula.WithStructContext(ctx)}
		if opaque {
			opts = append(opts, formula.WithTolerant())
		}
		if insert {
			return formula.RewriteInsert(text, ctxSheet, sheet, oldResolver, axis, at, count, opts...)
		}
		return formula.RewriteDelete(text, ctxSheet, sheet, oldResolver, axis, at, count, opts...)
	}
	if err := wb.rewriteAllTextsLocked(rewrite); err != nil {
		return rollback(err)
	}
	if err := wb.rewriteTableCalculatedColumnsLocked(sheet, axis, at, count, insert, oldResolver, removedTables, removedColumns); err != nil {
		return rollback(err)
	}
	if err := wb.rewriteColumnFormulasLocked(sheet, axis, at, count, insert, oldResolver); err != nil {
		return rollback(err)
	}
	if err := wb.transformSheetDataLocked(sheet, axis, at, count, insert); err != nil {
		return rollback(err)
	}
	if err := wb.recompileProgramsLocked(); err != nil {
		return rollback(err)
	}
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		return rollback(err)
	}
	if wb.undoEnabled {
		wb.commitFullEditLocked(name, pre)
	}
	return nil
}

// textRewriteFunc rewrites stored formula or name text. at is the formula
// cell for cell formulas (hasAt true); opaque reports opaque formulas that may
// contain unsupported syntax.
type textRewriteFunc func(text string, ctxSheet uint16, at cell.Coord, hasAt bool, opaque bool) (string, error)

// rewriteAllTextsLocked rewrites every stored formula and defined-name body.
// Formula text IDs are re-interned when the text changes; defined names are
// replaced with fresh entries so prior undo snapshots keep their old bodies.
func (wb *Workbook) rewriteAllTextsLocked(rewrite textRewriteFunc) error {
	newFormulas := make(map[cell.Coord]uint32, len(wb.formulas))
	for c, id := range wb.formulas {
		text := wb.in.Get(id)
		out, err := rewrite(text, c.Sheet(), c, true, false)
		if err != nil {
			return err
		}
		if out != text {
			id2, ok := wb.in.TryIntern(out)
			if !ok {
				return fmt.Errorf("engine: string interner ceiling exceeded")
			}
			id = id2
		}
		newFormulas[c] = id
	}
	wb.formulas = newFormulas
	wb.invalidatePublishedFormulasLocked()
	newOpaque := make(map[cell.Coord]uint32, len(wb.opaqueFormulas))
	for c, id := range wb.opaqueFormulas {
		text := wb.in.Get(id)
		out, err := rewrite(text, c.Sheet(), c, true, true)
		if err == nil && out != text {
			if id2, ok := wb.in.TryIntern(out); ok {
				id = id2
			}
		}
		newOpaque[c] = id
	}
	wb.opaqueFormulas = newOpaque
	newNames := make(map[string]*nameEntry, len(wb.names))
	for key, e := range wb.names {
		if e.def.Sheet < 0 {
			cp, err := wb.rewriteWorkbookNameEntry(e, rewrite)
			if err != nil {
				return err
			}
			newNames[key] = cp
			continue
		}
		out, err := rewrite(e.def.Formula, e.contextSheet, cell.Coord(0), false, e.opaque)
		if err != nil {
			if !e.opaque {
				return err
			}
			newNames[key] = e
			continue
		}
		if out == e.def.Formula {
			newNames[key] = e
			continue
		}
		cp := *e
		cp.def.Formula = out
		cp.variants = nil
		newNames[key] = &cp
	}
	wb.names = newNames
	return nil
}

// recompileProgramsLocked rebuilds every compiled formula/name program after
// formula text, coordinates, or sheet indices change.
func (wb *Workbook) recompileProgramsLocked() error {
	resolver := wb.sheetResolverLocked()
	newPrograms := make(map[progKey]*formula.Program, len(wb.formulas))
	for c, id := range wb.formulas {
		text := wb.in.Get(id)
		node, err := formula.ParseWithSheets(text, c.Sheet(), resolver)
		if err != nil {
			return fmt.Errorf("engine: recompile formula at %v: %w", c, err)
		}
		prog, err := compileDeferredFormula(node)
		if err != nil {
			return fmt.Errorf("engine: recompile formula at %v: %w", c, err)
		}
		newPrograms[progKey{id: id, sheet: c.Sheet()}] = prog
	}
	wb.programs = newPrograms
	newNames := make(map[string]*nameEntry, len(wb.names))
	for key, e := range wb.names {
		cp := *e
		cp.variants = cloneVariantMap(e.variants)
		if cp.opaque {
			cp.prog = nil
			newNames[key] = &cp
			continue
		}
		node, err := formula.ParseWithSheets(cp.def.Formula, cp.contextSheet, resolver)
		if err != nil {
			return fmt.Errorf("engine: recompile name %q: %w", cp.def.Name, err)
		}
		prog, err := compileDeferredFormula(node)
		if err != nil {
			return fmt.Errorf("engine: recompile name %q: %w", cp.def.Name, err)
		}
		cp.prog = prog
		newNames[key] = &cp
	}
	wb.names = newNames
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	return nil
}

func transformCoordInsert(row, col uint32, axis formula.Axis, at, count uint32) (uint32, uint32) {
	if axis == formula.AxisRow {
		if row >= at {
			row += count
		}
	} else if col >= at {
		col += count
	}
	return row, col
}

func transformCoordDelete(row, col uint32, axis formula.Axis, at, count uint32) (uint32, uint32, bool) {
	delHi := at + count - 1
	v := row
	if axis == formula.AxisCol {
		v = col
	}
	if v >= at && v <= delHi {
		return 0, 0, false
	}
	if v > delHi {
		if axis == formula.AxisRow {
			row -= count
		} else {
			col -= count
		}
	}
	return row, col, true
}

func insertSpan64(lo, hi, at, count int64) (int64, int64) {
	if lo >= at {
		return lo + count, hi + count
	}
	if hi >= at {
		return lo, hi + count
	}
	return lo, hi
}

func deleteSpan64(lo, hi, delLo, delHi, count int64) (int64, int64, bool) {
	if hi < delLo {
		return lo, hi, true
	}
	if lo > delHi {
		return lo - count, hi - count, true
	}
	if lo >= delLo && hi <= delHi {
		return 0, 0, false
	}
	if lo < delLo && hi > delHi {
		return lo, hi - count, true
	}
	if lo < delLo {
		return lo, delLo - 1, true
	}
	return delLo, hi - count, true
}

func transformRectInsert(r1, c1, r2, c2 uint32, axis formula.Axis, at, count uint32) (uint32, uint32, uint32, uint32) {
	if axis == formula.AxisRow {
		nr1, nr2 := insertSpan64(int64(r1), int64(r2), int64(at), int64(count))
		return uint32(nr1), c1, uint32(nr2), c2
	}
	nc1, nc2 := insertSpan64(int64(c1), int64(c2), int64(at), int64(count))
	return r1, uint32(nc1), r2, uint32(nc2)
}

func transformRectDelete(r1, c1, r2, c2 uint32, axis formula.Axis, at, count uint32) (uint32, uint32, uint32, uint32, bool) {
	delLo, delHi := int64(at), int64(at)+int64(count)-1
	if axis == formula.AxisRow {
		nr1, nr2, ok := deleteSpan64(int64(r1), int64(r2), delLo, delHi, int64(count))
		if !ok {
			return 0, 0, 0, 0, false
		}
		return uint32(nr1), c1, uint32(nr2), c2, true
	}
	nc1, nc2, ok := deleteSpan64(int64(c1), int64(c2), delLo, delHi, int64(count))
	if !ok {
		return 0, 0, 0, 0, false
	}
	return r1, uint32(nc1), r2, uint32(nc2), true
}

type tableStructuralEffect struct {
	removed     bool
	removedCols []int
	insertCol   int
	insertCount int
}

func tableEditForStructural(t Table, axis formula.Axis, at, count uint32, insert bool) tableStructuralEffect {
	var eff tableStructuralEffect
	if insert {
		if axis == formula.AxisCol && at > t.C1 && at <= t.C2 {
			eff.insertCol = int(at - t.C1)
			eff.insertCount = int(count)
		}
		return eff
	}
	nr1, _, nr2, nc2, ok := transformRectDelete(t.R1, t.C1, t.R2, t.C2, axis, at, count)
	if !ok || nr2 >= cell.MaxRows || nc2 >= cell.MaxCols || nr2-nr1+1 < t.HeaderRows+t.TotalsRows {
		eff.removed = true
		return eff
	}
	if axis == formula.AxisCol {
		delLo, delHi := at, at+count-1
		for i := range t.Columns {
			oldCol := t.C1 + uint32(i)
			if oldCol >= delLo && oldCol <= delHi {
				eff.removedCols = append(eff.removedCols, i)
			}
		}
	}
	return eff
}

func nextTableColumnName(columns []string) string {
	seen := make(map[string]bool, len(columns))
	for _, col := range columns {
		seen[strings.ToLower(col)] = true
	}
	for i := 1; ; i++ {
		name := fmt.Sprintf("Column%d", i)
		if !seen[strings.ToLower(name)] {
			return name
		}
	}
}

func (wb *Workbook) sheetLocalNamesLocked(sheet uint16) map[string]bool {
	var out map[string]bool
	for _, e := range wb.names {
		if e.def.Sheet != int(sheet) {
			continue
		}
		if out == nil {
			out = make(map[string]bool)
		}
		out[strings.ToLower(e.def.Name)] = true
	}
	return out
}

func (wb *Workbook) knownNameSetLocked() map[string]bool {
	if len(wb.names) == 0 {
		return nil
	}
	out := make(map[string]bool, len(wb.names))
	for _, e := range wb.names {
		out[strings.ToLower(e.def.Name)] = true
	}
	return out
}

func (wb *Workbook) rewriteTableCalculatedColumnsLocked(sheet uint16, axis formula.Axis, at, count uint32, insert bool, resolver formula.SheetResolver, removedTables map[string]bool, removedColumns map[string]map[string]bool) error {
	for key, t := range wb.tables {
		if t.Sheet != sheet || len(t.CalculatedColumns) == 0 {
			continue
		}
		if tableEditForStructural(t, axis, at, count, insert).removed {
			continue
		}
		ctx := formula.RewriteContext{
			RemovedTables:  removedTables,
			RemovedColumns: removedColumns,
			ActiveTable:    t.Name,
		}
		rewritten := make(map[string]string, len(t.CalculatedColumns))
		changed := false
		for col, text := range t.CalculatedColumns {
			var out string
			var err error
			opts := []formula.RewriteOption{formula.WithStructContext(ctx)}
			if insert {
				out, err = formula.RewriteInsert(text, sheet, sheet, resolver, axis, at, count, opts...)
			} else {
				out, err = formula.RewriteDelete(text, sheet, sheet, resolver, axis, at, count, opts...)
			}
			if err != nil {
				return fmt.Errorf("engine: rewrite table %q calculated column %q: %w", t.Name, col, err)
			}
			rewritten[col] = out
			if out != text {
				changed = true
			}
		}
		if changed {
			t.CalculatedColumns = rewritten
			wb.tables[key] = t
		}
	}
	return nil
}

func (wb *Workbook) transformSheetDataLocked(sheet uint16, axis formula.Axis, at, count uint32, insert bool) error {
	transformCoord := func(row, col uint32) (uint32, uint32, bool) {
		if insert {
			nr, nc := transformCoordInsert(row, col, axis, at, count)
			return nr, nc, true
		}
		return transformCoordDelete(row, col, axis, at, count)
	}

	// Rebuild the target sheet's tiles, moving non-ghost cells and dropping
	// spill ghosts (which are recreated by recalculation).
	newTiles := make(map[storage.TileKey]*storage.Tile, len(wb.tiles))
	for k, t := range wb.tiles {
		if k.Sheet() != sheet {
			newTiles[k] = t
			continue
		}
		baseRow := k.TileRow() * storage.TileSize
		baseCol := k.TileCol() * storage.TileSize
		for idx := 0; idx < storage.CellsPerTile; idx++ {
			if !t.IsPopulatedLocal(idx) {
				continue
			}
			row := baseRow + uint32(idx/storage.TileSize)
			col := baseCol + uint32(idx%storage.TileSize)
			if t.IsGhost(row, col) {
				continue
			}
			val := t.Cells[idx]
			if val.Type == cell.TypeEmpty {
				continue
			}
			nr, nc, keep := transformCoord(row, col)
			if !keep {
				continue
			}
			if insert && (nr >= cell.MaxRows || nc >= cell.MaxCols) {
				return fmt.Errorf("engine: structural edit pushes cells outside sheet bounds")
			}
			nk := storage.MakeTileKey(sheet, nr, nc)
			nt := newTiles[nk]
			if nt == nil {
				nt = &storage.Tile{}
				newTiles[nk] = nt
			}
			nt.Set(nr, nc, val)
		}
	}
	for k := range wb.shared {
		if k.Sheet() == sheet {
			delete(wb.shared, k)
		}
	}
	wb.replaceTilesLocked(newTiles)

	// Formulas and styles.
	newFormulas := make(map[cell.Coord]uint32, len(wb.formulas))
	for c, id := range wb.formulas {
		if c.Sheet() != sheet {
			newFormulas[c] = id
			continue
		}
		nr, nc, keep := transformCoord(c.Row(), c.Col())
		if !keep {
			continue
		}
		if insert && (nr >= cell.MaxRows || nc >= cell.MaxCols) {
			return fmt.Errorf("engine: structural edit pushes formula outside sheet bounds")
		}
		newFormulas[cell.MakeCoord(sheet, nr, nc)] = id
	}
	wb.formulas = newFormulas

	newOpaque := make(map[cell.Coord]uint32, len(wb.opaqueFormulas))
	for c, id := range wb.opaqueFormulas {
		if c.Sheet() != sheet {
			newOpaque[c] = id
			continue
		}
		nr, nc, keep := transformCoord(c.Row(), c.Col())
		if !keep {
			continue
		}
		if insert && (nr >= cell.MaxRows || nc >= cell.MaxCols) {
			return fmt.Errorf("engine: structural edit pushes formula outside sheet bounds")
		}
		newOpaque[cell.MakeCoord(sheet, nr, nc)] = id
	}
	wb.opaqueFormulas = newOpaque

	newRich := make(map[cell.Coord][]byte, len(wb.richText))
	for c, raw := range wb.richText {
		if c.Sheet() != sheet {
			newRich[c] = raw
			continue
		}
		nr, nc, keep := transformCoord(c.Row(), c.Col())
		if !keep {
			continue
		}
		if insert && (nr >= cell.MaxRows || nc >= cell.MaxCols) {
			return fmt.Errorf("engine: structural edit pushes rich text outside sheet bounds")
		}
		newRich[cell.MakeCoord(sheet, nr, nc)] = raw
	}
	wb.richText = newRich

	newComments := make(map[cell.Coord]Comment, len(wb.comments))
	for c, cm := range wb.comments {
		if c.Sheet() != sheet {
			newComments[c] = cm
			continue
		}
		nr, nc, keep := transformCoord(c.Row(), c.Col())
		if !keep {
			continue
		}
		if insert && (nr >= cell.MaxRows || nc >= cell.MaxCols) {
			return fmt.Errorf("engine: structural edit pushes comment outside sheet bounds")
		}
		cm.Row, cm.Col = nr, nc
		newComments[cell.MakeCoord(sheet, nr, nc)] = cm
	}
	wb.comments = newComments

	newThreaded := make(map[string]ThreadedComment, len(wb.threadedComments))
	removedThreaded := make(map[string]bool)
	for id, tc := range wb.threadedComments {
		if tc.Sheet != sheet {
			newThreaded[id] = tc
			continue
		}
		nr, nc, keep := transformCoord(tc.Row, tc.Col)
		if !keep {
			removedThreaded[id] = true
			continue
		}
		if insert && (nr >= cell.MaxRows || nc >= cell.MaxCols) {
			return fmt.Errorf("engine: structural edit pushes threaded comment outside sheet bounds")
		}
		tc.Row, tc.Col = nr, nc
		newThreaded[id] = tc
	}
	for changed := true; changed && len(removedThreaded) > 0; {
		changed = false
		for id, tc := range newThreaded {
			if tc.ParentID != "" && removedThreaded[tc.ParentID] {
				delete(newThreaded, id)
				removedThreaded[id] = true
				changed = true
			}
		}
	}
	wb.threadedComments = newThreaded

	newHyperlinks := make(map[cell.Coord]Hyperlink, len(wb.hyperlinks))
	for c, h := range wb.hyperlinks {
		if c.Sheet() != sheet {
			newHyperlinks[c] = h
			continue
		}
		nr, nc, keep := transformCoord(c.Row(), c.Col())
		if !keep {
			continue
		}
		if insert && (nr >= cell.MaxRows || nc >= cell.MaxCols) {
			return fmt.Errorf("engine: structural edit pushes hyperlink outside sheet bounds")
		}
		h.Row, h.Col = nr, nc
		newHyperlinks[cell.MakeCoord(sheet, nr, nc)] = h
	}
	wb.hyperlinks = newHyperlinks

	newStyles := make(map[cell.Coord]uint32, len(wb.cellStyles))
	for c, s := range wb.cellStyles {
		if c.Sheet() != sheet {
			newStyles[c] = s
			continue
		}
		nr, nc, keep := transformCoord(c.Row(), c.Col())
		if !keep {
			continue
		}
		if insert && (nr >= cell.MaxRows || nc >= cell.MaxCols) {
			return fmt.Errorf("engine: structural edit pushes style outside sheet bounds")
		}
		newStyles[cell.MakeCoord(sheet, nr, nc)] = s
	}
	wb.cellStyles = newStyles

	// Spill anchors on the edited sheet drop their footprints; recalculation
	// re-spills into the shifted coordinates.
	for anchor := range wb.spills {
		if anchor.Sheet() == sheet {
			delete(wb.spills, anchor)
		}
	}

	// CSE array footprints transform with their anchors.
	newArrays := make(map[cell.Coord]formula.RangeRect, len(wb.arrayRects))
	for anchor, rect := range wb.arrayRects {
		if anchor.Sheet() != sheet {
			newArrays[anchor] = rect
			continue
		}
		nr, nc, keepAnchor := transformCoord(anchor.Row(), anchor.Col())
		if !keepAnchor {
			continue
		}
		var r1, c1, r2, c2 uint32
		var ok bool
		if insert {
			r1, c1, r2, c2 = transformRectInsert(rect.R1, rect.C1, rect.R2, rect.C2, axis, at, count)
			ok = true
		} else {
			r1, c1, r2, c2, ok = transformRectDelete(rect.R1, rect.C1, rect.R2, rect.C2, axis, at, count)
		}
		if !ok || r2 >= cell.MaxRows || c2 >= cell.MaxCols {
			if insert {
				return fmt.Errorf("engine: structural edit pushes array footprint outside sheet bounds")
			}
			continue
		}
		newAnchor := cell.MakeCoord(sheet, nr, nc)
		newArrays[newAnchor] = formula.RangeRect{Sheet: sheet, R1: r1, C1: c1, R2: r2, C2: c2}
	}
	wb.arrayRects = newArrays

	// Data tables shift with their formula/body/input cells; tables whose
	// geometry becomes invalid are dropped.
	newDataTables := make(map[cell.Coord]DataTable, len(wb.dataTables))
	for _, dt := range wb.dataTables {
		if dt.Formula.Sheet() == sheet {
			nr, nc, keep := transformCoord(dt.Formula.Row(), dt.Formula.Col())
			if !keep {
				continue
			}
			var r1, c1, r2, c2 uint32
			var ok bool
			if insert {
				r1, c1, r2, c2 = transformRectInsert(dt.R1, dt.C1, dt.R2, dt.C2, axis, at, count)
				ok = true
			} else {
				r1, c1, r2, c2, ok = transformRectDelete(dt.R1, dt.C1, dt.R2, dt.C2, axis, at, count)
			}
			if !ok || r2 >= cell.MaxRows || c2 >= cell.MaxCols {
				continue
			}
			dt.Formula = cell.MakeCoord(sheet, nr, nc)
			dt.R1, dt.C1, dt.R2, dt.C2 = r1, c1, r2, c2
		}
		if dt.HasRowInput && dt.RowInput.Sheet() == sheet {
			nr, nc, keep := transformCoord(dt.RowInput.Row(), dt.RowInput.Col())
			if !keep {
				continue
			}
			dt.RowInput = cell.MakeCoord(sheet, nr, nc)
		}
		if dt.HasColInput && dt.ColInput.Sheet() == sheet {
			nr, nc, keep := transformCoord(dt.ColInput.Row(), dt.ColInput.Col())
			if !keep {
				continue
			}
			dt.ColInput = cell.MakeCoord(sheet, nr, nc)
		}
		if err := wb.validateDataTableGeometryLocked(dt); err != nil {
			continue
		}
		newDataTables[dt.Formula] = dt
	}
	wb.dataTables = newDataTables

	// Sheet layout metadata.
	if meta, ok := wb.sheetMeta[sheet]; ok {
		transformed, err := transformSheetMeta(meta, axis, at, count, insert)
		if err != nil {
			return err
		}
		wb.sheetMeta[sheet] = transformed
	}

	// Column/row default styles shift with the inserted/deleted indices.
	if axis == formula.AxisCol {
		transformed, overflow := transformStyleIndexMap(wb.colStyles[sheet], at, count, insert, cell.MaxCols)
		if overflow && insert {
			return fmt.Errorf("engine: structural edit pushes column style outside bounds")
		}
		if len(transformed) == 0 {
			delete(wb.colStyles, sheet)
		} else {
			wb.colStyles[sheet] = transformed
		}
	} else {
		transformed, overflow := transformStyleIndexMap(wb.rowStyles[sheet], at, count, insert, cell.MaxRows)
		if overflow && insert {
			return fmt.Errorf("engine: structural edit pushes row style outside bounds")
		}
		if len(transformed) == 0 {
			delete(wb.rowStyles, sheet)
		} else {
			wb.rowStyles[sheet] = transformed
		}
	}

	// Tables on the edited sheet move/shrink; fully deleted tables are removed.
	// Column insertions add generated column names and column deletions drop
	// column metadata/calculated columns so structured references stay valid.
	for key, t := range wb.tables {
		if t.Sheet != sheet {
			continue
		}
		effects := tableEditForStructural(t, axis, at, count, insert)
		var r1, c1, r2, c2 uint32
		var ok bool
		if insert {
			r1, c1, r2, c2 = transformRectInsert(t.R1, t.C1, t.R2, t.C2, axis, at, count)
			ok = true
		} else {
			r1, c1, r2, c2, ok = transformRectDelete(t.R1, t.C1, t.R2, t.C2, axis, at, count)
		}
		if !ok {
			delete(wb.tables, key)
			continue
		}
		if r2 >= cell.MaxRows || c2 >= cell.MaxCols || r2-r1+1 < t.HeaderRows+t.TotalsRows {
			if insert {
				return fmt.Errorf("engine: structural edit pushes table outside sheet bounds")
			}
			delete(wb.tables, key)
			continue
		}
		if insert && axis == formula.AxisCol && effects.insertCount > 0 {
			cols := append([]string(nil), t.Columns...)
			for c := 0; c < effects.insertCount; c++ {
				name := nextTableColumnName(cols)
				pos := effects.insertCol + c
				if pos < 0 {
					pos = 0
				}
				if pos > len(cols) {
					pos = len(cols)
				}
				cols = append(cols, "")
				copy(cols[pos+1:], cols[pos:])
				cols[pos] = name
			}
			t.Columns = cols
		}
		if !insert && axis == formula.AxisCol && len(effects.removedCols) > 0 {
			drop := make(map[int]bool, len(effects.removedCols))
			removedNames := make(map[string]bool, len(effects.removedCols))
			for _, idx := range effects.removedCols {
				if idx < 0 || idx >= len(t.Columns) {
					continue
				}
				drop[idx] = true
				removedNames[strings.ToLower(t.Columns[idx])] = true
			}
			cols := make([]string, 0, len(t.Columns)-len(drop))
			for i, col := range t.Columns {
				if drop[i] {
					continue
				}
				cols = append(cols, col)
			}
			t.Columns = cols
			if t.PrimaryKey != "" && removedNames[strings.ToLower(t.PrimaryKey)] {
				t.PrimaryKey = ""
			}
			if len(t.RequiredColumns) > 0 {
				required := make([]string, 0, len(t.RequiredColumns))
				for _, col := range t.RequiredColumns {
					if removedNames[strings.ToLower(col)] {
						continue
					}
					required = append(required, col)
				}
				t.RequiredColumns = required
			}
			for col := range t.ColumnTypes {
				if removedNames[strings.ToLower(col)] {
					delete(t.ColumnTypes, col)
				}
			}
			for col := range t.CalculatedColumns {
				if removedNames[strings.ToLower(col)] {
					delete(t.CalculatedColumns, col)
				}
			}
		}
		t.R1, t.C1, t.R2, t.C2 = r1, c1, r2, c2
		wb.tables[key] = t
	}
	if len(wb.sortStates) > 0 {
		newSortStates := make(map[sortStateKey]SortState, len(wb.sortStates))
		for key, ss := range wb.sortStates {
			if ss.Sheet != sheet {
				newSortStates[key] = ss
				continue
			}
			var r1, c1, r2, c2 uint32
			var ok bool
			if insert {
				r1, c1, r2, c2 = transformRectInsert(ss.R1, ss.C1, ss.R2, ss.C2, axis, at, count)
				ok = true
			} else {
				r1, c1, r2, c2, ok = transformRectDelete(ss.R1, ss.C1, ss.R2, ss.C2, axis, at, count)
			}
			if !ok {
				continue
			}
			ss.R1, ss.C1, ss.R2, ss.C2 = r1, c1, r2, c2
			conds := make([]SortCondition, 0, len(ss.Conditions))
			for _, cond := range ss.Conditions {
				var cr1, cc1, cr2, cc2 uint32
				var cok bool
				if insert {
					cr1, cc1, cr2, cc2 = transformRectInsert(cond.R1, cond.C1, cond.R2, cond.C2, axis, at, count)
					cok = true
				} else {
					cr1, cc1, cr2, cc2, cok = transformRectDelete(cond.R1, cond.C1, cond.R2, cond.C2, axis, at, count)
				}
				if !cok {
					continue
				}
				cond.R1, cond.C1, cond.R2, cond.C2 = cr1, cc1, cr2, cc2
				conds = append(conds, cond)
			}
			ss.Conditions = conds
			newSortStates[key] = ss
		}
		wb.sortStates = newSortStates
	}
	for key, c := range wb.charts {
		if c.Sheet != sheet {
			continue
		}
		var r1, c1, r2, c2 uint32
		var ok bool
		if insert {
			r1, c1, r2, c2 = transformRectInsert(c.R1, c.C1, c.R2, c.C2, axis, at, count)
			ok = true
		} else {
			r1, c1, r2, c2, ok = transformRectDelete(c.R1, c.C1, c.R2, c.C2, axis, at, count)
		}
		if !ok || r2 >= cell.MaxRows || c2 >= cell.MaxCols {
			delete(wb.charts, key)
			continue
		}
		c.R1, c.C1, c.R2, c.C2 = r1, c1, r2, c2
		wb.charts[key] = c
	}
	wb.reindexSegmentsForEditLocked(sheet, axis, at, count, insert)
	return nil
}

func adjustFreeze(freeze, at, count uint32, insert bool) uint32 {
	if insert {
		if at < freeze {
			return freeze + count
		}
		return freeze
	}
	delHi := at + count - 1
	if at >= freeze {
		return freeze
	}
	if delHi < freeze {
		return freeze - count
	}
	return at
}

func transformSheetMeta(meta SheetMeta, axis formula.Axis, at, count uint32, insert bool) (SheetMeta, error) {
	out := SheetMeta{
		FreezeRows:    meta.FreezeRows,
		FreezeCols:    meta.FreezeCols,
		HideGridLines: meta.HideGridLines,
		ZoomScale:     meta.ZoomScale,
		Page:          meta.Page.clone(),
		Protected:     meta.Protected,
	}
	for _, m := range meta.Merges {
		var r1, c1, r2, c2 uint32
		var ok bool
		if insert {
			r1, c1, r2, c2 = transformRectInsert(m.R1, m.C1, m.R2, m.C2, axis, at, count)
			ok = true
		} else {
			r1, c1, r2, c2, ok = transformRectDelete(m.R1, m.C1, m.R2, m.C2, axis, at, count)
		}
		if !ok {
			continue
		}
		if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
			if insert {
				return SheetMeta{}, fmt.Errorf("engine: structural edit pushes merge outside sheet bounds")
			}
			continue
		}
		out.Merges = append(out.Merges, MergeRange{R1: r1, C1: c1, R2: r2, C2: c2})
	}
	if len(meta.ColWidths) > 0 {
		out.ColWidths = make(map[uint32]float64, len(meta.ColWidths))
		for col, w := range meta.ColWidths {
			nc := col
			if axis == formula.AxisCol {
				if insert {
					if col >= at {
						nc = col + count
					}
				} else {
					delHi := at + count - 1
					if col >= at && col <= delHi {
						continue
					}
					if col > delHi {
						nc = col - count
					}
				}
			}
			if nc >= cell.MaxCols {
				if insert {
					return SheetMeta{}, fmt.Errorf("engine: structural edit pushes column width outside bounds")
				}
				continue
			}
			out.ColWidths[nc] = w
		}
	}
	if len(meta.RowHeights) > 0 {
		out.RowHeights = make(map[uint32]float64, len(meta.RowHeights))
		for row, h := range meta.RowHeights {
			nr := row
			if axis == formula.AxisRow {
				if insert {
					if row >= at {
						nr = row + count
					}
				} else {
					delHi := at + count - 1
					if row >= at && row <= delHi {
						continue
					}
					if row > delHi {
						nr = row - count
					}
				}
			}
			if nr >= cell.MaxRows {
				if insert {
					return SheetMeta{}, fmt.Errorf("engine: structural edit pushes row height outside bounds")
				}
				continue
			}
			out.RowHeights[nr] = h
		}
	}
	if len(meta.HiddenRows) > 0 {
		out.HiddenRows = make(map[uint32]bool, len(meta.HiddenRows))
		for row := range meta.HiddenRows {
			nr := row
			if axis == formula.AxisRow {
				if insert {
					if row >= at {
						nr = row + count
					}
				} else {
					delHi := at + count - 1
					if row >= at && row <= delHi {
						continue
					}
					if row > delHi {
						nr = row - count
					}
				}
			}
			if nr >= cell.MaxRows {
				if insert {
					return SheetMeta{}, fmt.Errorf("engine: structural edit pushes hidden row outside bounds")
				}
				continue
			}
			out.HiddenRows[nr] = true
		}
	}
	if len(meta.HiddenCols) > 0 {
		out.HiddenCols = make(map[uint32]bool, len(meta.HiddenCols))
		for col := range meta.HiddenCols {
			nc := col
			if axis == formula.AxisCol {
				if insert {
					if col >= at {
						nc = col + count
					}
				} else {
					delHi := at + count - 1
					if col >= at && col <= delHi {
						continue
					}
					if col > delHi {
						nc = col - count
					}
				}
			}
			if nc >= cell.MaxCols {
				if insert {
					return SheetMeta{}, fmt.Errorf("engine: structural edit pushes hidden column outside bounds")
				}
				continue
			}
			out.HiddenCols[nc] = true
		}
	}
	if len(meta.RowOutlineLevels) > 0 || len(meta.CollapsedRows) > 0 {
		if len(meta.RowOutlineLevels) > 0 {
			out.RowOutlineLevels = make(map[uint32]uint8, len(meta.RowOutlineLevels))
			for row, lvl := range meta.RowOutlineLevels {
				nr, keep := shiftIndex(row, axis, formula.AxisRow, at, count, insert)
				if !keep {
					continue
				}
				if nr >= cell.MaxRows {
					if insert {
						return SheetMeta{}, fmt.Errorf("engine: structural edit pushes row outline outside bounds")
					}
					continue
				}
				out.RowOutlineLevels[nr] = lvl
			}
		}
		if len(meta.CollapsedRows) > 0 {
			out.CollapsedRows = make(map[uint32]bool, len(meta.CollapsedRows))
			for row := range meta.CollapsedRows {
				nr, keep := shiftIndex(row, axis, formula.AxisRow, at, count, insert)
				if !keep {
					continue
				}
				if nr >= cell.MaxRows {
					if insert {
						return SheetMeta{}, fmt.Errorf("engine: structural edit pushes collapsed row outside bounds")
					}
					continue
				}
				out.CollapsedRows[nr] = true
			}
		}
	}
	if len(meta.ColOutlineLevels) > 0 || len(meta.CollapsedCols) > 0 {
		if len(meta.ColOutlineLevels) > 0 {
			out.ColOutlineLevels = make(map[uint32]uint8, len(meta.ColOutlineLevels))
			for col, lvl := range meta.ColOutlineLevels {
				nc, keep := shiftIndex(col, axis, formula.AxisCol, at, count, insert)
				if !keep {
					continue
				}
				if nc >= cell.MaxCols {
					if insert {
						return SheetMeta{}, fmt.Errorf("engine: structural edit pushes column outline outside bounds")
					}
					continue
				}
				out.ColOutlineLevels[nc] = lvl
			}
		}
		if len(meta.CollapsedCols) > 0 {
			out.CollapsedCols = make(map[uint32]bool, len(meta.CollapsedCols))
			for col := range meta.CollapsedCols {
				nc, keep := shiftIndex(col, axis, formula.AxisCol, at, count, insert)
				if !keep {
					continue
				}
				if nc >= cell.MaxCols {
					if insert {
						return SheetMeta{}, fmt.Errorf("engine: structural edit pushes collapsed column outside bounds")
					}
					continue
				}
				out.CollapsedCols[nc] = true
			}
		}
	}
	if axis == formula.AxisRow {
		out.FreezeRows = adjustFreeze(meta.FreezeRows, at, count, insert)
	} else {
		out.FreezeCols = adjustFreeze(meta.FreezeCols, at, count, insert)
	}
	return out, nil
}

func shiftIndex(index uint32, axis, target formula.Axis, at, count uint32, insert bool) (uint32, bool) {
	if axis != target {
		return index, true
	}
	if insert {
		if index >= at {
			return index + count, true
		}
		return index, true
	}
	delHi := at + count - 1
	if index >= at && index <= delHi {
		return 0, false
	}
	if index > delHi {
		return index - count, true
	}
	return index, true
}

// DeleteSheet removes a sheet, re-indexes later sheets, rewrites references to
// the deleted sheet to #REF!, and recalculates the remaining workbook.
func (wb *Workbook) DeleteSheet(sheet uint16) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheetEditableLocked(sheet); err != nil {
		return err
	}
	if wb.structureProtected {
		return ErrWorkbookProtected
	}
	if len(wb.sheets) <= 1 {
		return fmt.Errorf("engine: cannot delete the only sheet")
	}
	pre := wb.captureStateLocked()
	rollback := func(err error) error {
		wb.restoreStateLocked(pre)
		return err
	}
	oldResolver := wb.sheetResolverLocked()
	removedTables := make(map[string]bool)
	for _, t := range wb.tables {
		if t.Sheet == sheet {
			removedTables[strings.ToLower(t.Name)] = true
		}
	}
	delCtx := formula.RewriteContext{
		RemovedTables: removedTables,
		KnownNames:    wb.knownNameSetLocked(),
	}
	delOpts := []formula.RewriteOption{formula.WithStructContext(delCtx)}
	delOpaqueOpts := append(append([]formula.RewriteOption(nil), delOpts...), formula.WithTolerant())

	// Formulas on remaining sheets: rewrite references to the deleted sheet
	// and shift sheet IDs above it.
	newFormulas := make(map[cell.Coord]uint32, len(wb.formulas))
	for c, id := range wb.formulas {
		if c.Sheet() == sheet {
			continue
		}
		text := wb.in.Get(id)
		out, err := formula.RewriteDeleteSheet(text, c.Sheet(), sheet, oldResolver, delOpts...)
		if err != nil {
			return rollback(err)
		}
		if out != text {
			id2, ok := wb.in.TryIntern(out)
			if !ok {
				return rollback(fmt.Errorf("engine: string interner ceiling exceeded"))
			}
			id = id2
		}
		ns := c.Sheet()
		if ns > sheet {
			ns--
		}
		newFormulas[cell.MakeCoord(ns, c.Row(), c.Col())] = id
	}
	wb.formulas = newFormulas

	newOpaque := make(map[cell.Coord]uint32, len(wb.opaqueFormulas))
	for c, id := range wb.opaqueFormulas {
		if c.Sheet() == sheet {
			continue
		}
		text := wb.in.Get(id)
		if out, err := formula.RewriteDeleteSheet(text, c.Sheet(), sheet, oldResolver, delOpaqueOpts...); err == nil && out != text {
			if id2, ok := wb.in.TryIntern(out); ok {
				id = id2
			}
		}
		ns := c.Sheet()
		if ns > sheet {
			ns--
		}
		newOpaque[cell.MakeCoord(ns, c.Row(), c.Col())] = id
	}
	wb.opaqueFormulas = newOpaque

	newRich := make(map[cell.Coord][]byte, len(wb.richText))
	for c, raw := range wb.richText {
		if c.Sheet() == sheet {
			continue
		}
		ns := c.Sheet()
		if ns > sheet {
			ns--
		}
		newRich[cell.MakeCoord(ns, c.Row(), c.Col())] = raw
	}
	wb.richText = newRich

	newComments := make(map[cell.Coord]Comment, len(wb.comments))
	for c, cm := range wb.comments {
		if c.Sheet() == sheet {
			continue
		}
		ns := c.Sheet()
		if ns > sheet {
			ns--
		}
		cm.Sheet = ns
		newComments[cell.MakeCoord(ns, c.Row(), c.Col())] = cm
	}
	wb.comments = newComments

	newThreaded := make(map[string]ThreadedComment, len(wb.threadedComments))
	for id, tc := range wb.threadedComments {
		if tc.Sheet == sheet {
			continue
		}
		if tc.Sheet > sheet {
			tc.Sheet--
		}
		newThreaded[id] = tc
	}
	wb.threadedComments = newThreaded

	newHyperlinks := make(map[cell.Coord]Hyperlink, len(wb.hyperlinks))
	for c, h := range wb.hyperlinks {
		if c.Sheet() == sheet {
			continue
		}
		ns := c.Sheet()
		if ns > sheet {
			ns--
		}
		h.Sheet = ns
		newHyperlinks[cell.MakeCoord(ns, c.Row(), c.Col())] = h
	}
	wb.hyperlinks = newHyperlinks

	// Defined names: drop sheet-local names of the deleted sheet, remap local
	// sheet indices above it, and rewrite bodies. Workbook-scoped names rewrite
	// each calling sheet's effective body and remap per-sheet variants.
	newNames := make(map[string]*nameEntry, len(wb.names))
	oldSheetCount := len(wb.sheets)
	for _, e := range wb.names {
		if e.def.Sheet == int(sheet) {
			continue
		}
		nameOpts := delOpts
		if e.opaque {
			nameOpts = delOpaqueOpts
		}
		if e.def.Sheet < 0 {
			effective := make([]string, oldSheetCount-1)
			for oldIdx := 0; oldIdx < oldSheetCount; oldIdx++ {
				if oldIdx == int(sheet) {
					continue
				}
				newIdx := oldIdx
				if oldIdx > int(sheet) {
					newIdx--
				}
				text := e.formulaFor(uint16(oldIdx))
				out, err := formula.RewriteDeleteSheetKeepRelative(text, sheet, oldResolver, nameOpts...)
				if err != nil {
					if !e.opaque {
						return rollback(err)
					}
					out = text
				}
				effective[newIdx] = out
			}
			base := effective[0]
			var variants map[uint16]string
			for newIdx := 1; newIdx < len(effective); newIdx++ {
				if effective[newIdx] == base {
					continue
				}
				if variants == nil {
					variants = make(map[uint16]string)
				}
				variants[uint16(newIdx)] = effective[newIdx]
			}
			def := DefinedName{Name: e.def.Name, Sheet: -1, Formula: base, Opaque: e.opaque}
			key := def.Name
			newNames[key] = &nameEntry{def: def, key: key, contextSheet: 0, opaque: e.opaque, variants: variants}
			continue
		}
		def := e.def
		out, err := formula.RewriteDeleteSheet(def.Formula, e.contextSheet, sheet, oldResolver, nameOpts...)
		if err != nil {
			if !e.opaque {
				return rollback(err)
			}
			out = def.Formula
		}
		def.Formula = out
		nsheet := def.Sheet
		if nsheet > int(sheet) {
			nsheet--
		}
		def.Sheet = nsheet
		ctx := e.contextSheet
		if ctx > sheet {
			ctx--
		}
		key := fmt.Sprintf("%d!%s", nsheet, def.Name)
		newNames[key] = &nameEntry{def: def, key: key, contextSheet: ctx, opaque: e.opaque}
	}
	wb.names = newNames
	if err := wb.rewriteColumnFormulasDeleteSheetLocked(sheet, oldResolver); err != nil {
		return rollback(err)
	}

	// Cell styles.
	newStyles := make(map[cell.Coord]uint32, len(wb.cellStyles))
	for c, s := range wb.cellStyles {
		if c.Sheet() == sheet {
			continue
		}
		ns := c.Sheet()
		if ns > sheet {
			ns--
		}
		newStyles[cell.MakeCoord(ns, c.Row(), c.Col())] = s
	}
	wb.cellStyles = newStyles

	// Column/row default styles drop the deleted sheet and shift higher indices.
	if len(wb.colStyles) > 0 {
		newColStyles := make(map[uint16]map[uint32]uint32, len(wb.colStyles))
		for sh, m := range wb.colStyles {
			if sh == sheet {
				continue
			}
			ns := sh
			if ns > sheet {
				ns--
			}
			newColStyles[ns] = m
		}
		wb.colStyles = newColStyles
	}
	if len(wb.rowStyles) > 0 {
		newRowStyles := make(map[uint16]map[uint32]uint32, len(wb.rowStyles))
		for sh, m := range wb.rowStyles {
			if sh == sheet {
				continue
			}
			ns := sh
			if ns > sheet {
				ns--
			}
			newRowStyles[ns] = m
		}
		wb.rowStyles = newRowStyles
	}

	// Tiles.
	newTiles := make(map[storage.TileKey]*storage.Tile, len(wb.tiles))
	newShared := make(map[storage.TileKey]bool, len(wb.tiles))
	for k, t := range wb.tiles {
		if k.Sheet() == sheet {
			continue
		}
		ns := k.Sheet()
		if ns > sheet {
			ns--
		}
		nk := storage.MakeTileKey(ns, k.TileRow()*storage.TileSize, k.TileCol()*storage.TileSize)
		newTiles[nk] = t
		// Keep every surviving tile copy-on-write safe for undo snapshots.
		newShared[nk] = true
	}
	wb.replaceTilesLocked(newTiles)
	wb.shared = newShared

	// Column segments on the deleted sheet are dropped; higher sheet ids shift.
	if len(wb.segments) > 0 {
		newSegs := make(map[storage.ColumnKey][]*storage.ColumnSegment, len(wb.segments))
		for k, list := range wb.segments {
			if k.Sheet == sheet {
				continue
			}
			ns := k.Sheet
			if ns > sheet {
				ns--
			}
			newSegs[storage.ColumnKey{Sheet: ns, Col: k.Col}] = list
		}
		wb.segments = newSegs
		wb.segDirtyCols = nil
		wb.segGen++
	}

	// Spills.
	newSpills := make(map[cell.Coord]*spillRecord, len(wb.spills))
	for anchor, rec := range wb.spills {
		if anchor.Sheet() == sheet {
			continue
		}
		ns := anchor.Sheet()
		if ns > sheet {
			ns--
		}
		cp := *rec
		cp.rect.Sheet = ns
		newSpills[cell.MakeCoord(ns, anchor.Row(), anchor.Col())] = &cp
	}
	wb.spills = newSpills

	// CSE footprints.
	newArrays := make(map[cell.Coord]formula.RangeRect, len(wb.arrayRects))
	for anchor, rect := range wb.arrayRects {
		if anchor.Sheet() == sheet {
			continue
		}
		ns := anchor.Sheet()
		if ns > sheet {
			ns--
		}
		rect.Sheet = ns
		newArrays[cell.MakeCoord(ns, anchor.Row(), anchor.Col())] = rect
	}
	wb.arrayRects = newArrays

	// Data tables: drop tables on the deleted sheet or referencing deleted
	// input sheets; remap sheet IDs on remaining tables.
	newDataTables := make(map[cell.Coord]DataTable, len(wb.dataTables))
	for _, dt := range wb.dataTables {
		if dt.Formula.Sheet() == sheet {
			continue
		}
		if dt.HasRowInput && dt.RowInput.Sheet() == sheet {
			continue
		}
		if dt.HasColInput && dt.ColInput.Sheet() == sheet {
			continue
		}
		remap := func(c cell.Coord) cell.Coord {
			ns := c.Sheet()
			if ns > sheet {
				ns--
			}
			return cell.MakeCoord(ns, c.Row(), c.Col())
		}
		dt.Formula = remap(dt.Formula)
		if dt.HasRowInput {
			dt.RowInput = remap(dt.RowInput)
		}
		if dt.HasColInput {
			dt.ColInput = remap(dt.ColInput)
		}
		newDataTables[dt.Formula] = dt
	}
	wb.dataTables = newDataTables

	// Tables.
	for key, t := range wb.tables {
		if t.Sheet == sheet {
			delete(wb.tables, key)
			continue
		}
		if t.Sheet > sheet {
			t.Sheet--
			wb.tables[key] = t
		}
	}

	// Charts.
	for key, c := range wb.charts {
		if c.Sheet == sheet {
			delete(wb.charts, key)
			continue
		}
		if c.Sheet > sheet {
			c.Sheet--
			wb.charts[key] = c
		}
	}

	// Sort states.
	if len(wb.sortStates) > 0 {
		newSortStates := make(map[sortStateKey]SortState, len(wb.sortStates))
		for _, ss := range wb.sortStates {
			if ss.Sheet == sheet {
				continue
			}
			if ss.Sheet > sheet {
				ss.Sheet--
			}
			newSortStates[sortStateKeyFor(ss.Sheet, ss.Table)] = ss
		}
		wb.sortStates = newSortStates
	}

	// Sheet metadata.
	newMeta := make(map[uint16]SheetMeta, len(wb.sheetMeta))
	for s, meta := range wb.sheetMeta {
		if s == sheet {
			continue
		}
		ns := s
		if ns > sheet {
			ns--
		}
		newMeta[ns] = meta
	}
	wb.sheetMeta = newMeta

	// Extras keyed by sheet index.
	if len(wb.extras.SheetRels) > 0 || len(wb.extras.SheetElements) > 0 {
		rerels := make(map[uint16][]PackageRel, len(wb.extras.SheetRels))
		for s, rels := range wb.extras.SheetRels {
			if s == sheet {
				continue
			}
			ns := s
			if ns > sheet {
				ns--
			}
			rerels[ns] = rels
		}
		wb.extras.SheetRels = rerels
		reels := make(map[uint16][]string, len(wb.extras.SheetElements))
		for s, els := range wb.extras.SheetElements {
			if s == sheet {
				continue
			}
			ns := s
			if ns > sheet {
				ns--
			}
			reels[ns] = els
		}
		wb.extras.SheetElements = reels
	}

	// Sheet list and IDs.
	wb.sheets = append(wb.sheets[:sheet], wb.sheets[sheet+1:]...)
	for i := range wb.sheets {
		wb.sheets[i].ID = uint16(i)
	}

	if err := wb.recompileProgramsLocked(); err != nil {
		return rollback(err)
	}
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		return rollback(err)
	}
	if wb.undoEnabled {
		wb.commitFullEditLocked("DeleteSheet", pre)
	}
	return nil
}
