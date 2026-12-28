package engine

import (
	"fmt"
	"sort"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// Column and row default styles follow Excel's formatting precedence: a cell's
// explicit style override wins, then a row default, then a column default.
// Defaults are stored per sheet as style indices into the same style table as
// cell overrides (wb.styleSpecs / imported styles), so identical specs dedupe
// and whole-column/whole-row formatting stays O(columns/rows) instead of
// materialising per-cell entries.

func cloneSheetStyleMap(in map[uint16]map[uint32]uint32) map[uint16]map[uint32]uint32 {
	if len(in) == 0 {
		return nil
	}
	out := make(map[uint16]map[uint32]uint32, len(in))
	for sheet, m := range in {
		copied := make(map[uint32]uint32, len(m))
		for k, v := range m {
			if v != 0 {
				copied[k] = v
			}
		}
		if len(copied) > 0 {
			out[sheet] = copied
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func cloneSheetStyleEntry(in map[uint32]uint32) map[uint32]uint32 {
	if len(in) == 0 {
		return nil
	}
	out := make(map[uint32]uint32, len(in))
	for k, v := range in {
		if v != 0 {
			out[k] = v
		}
	}
	return out
}

func (wb *Workbook) defaultStyleLocked(sheet uint16, row, col uint32) uint32 {
	if style := wb.rowStyles[sheet][row]; style != 0 {
		return style
	}
	if style := wb.colStyles[sheet][col]; style != 0 {
		return style
	}
	return 0
}

// effectiveStyleLocked resolves cell override -> row default -> column default.
func (wb *Workbook) effectiveStyleLocked(c cell.Coord) uint32 {
	if style := wb.cellStyles[c]; style != 0 {
		return style
	}
	return wb.defaultStyleLocked(c.Sheet(), c.Row(), c.Col())
}

// effectiveStyle resolves cell override -> row default -> column default.
func (s *Snapshot) effectiveStyle(c cell.Coord) uint32 {
	if style := s.CellStyles[c]; style != 0 {
		return style
	}
	if style := s.RowStyles[c.Sheet()][c.Row()]; style != 0 {
		return style
	}
	if style := s.ColStyles[c.Sheet()][c.Col()]; style != 0 {
		return style
	}
	return 0
}

// EffectiveStyle returns the style index that applies to coord after resolving
// cell override, row default, and column default (0 when none).
func (wb *Workbook) EffectiveStyle(c cell.Coord) uint32 {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.effectiveStyleLocked(c)
}

// EffectiveStyle returns the resolved style index for coord on a snapshot.
func (s *Snapshot) EffectiveStyle(c cell.Coord) uint32 {
	return s.effectiveStyle(c)
}

// styleIndexForSpecLocked returns the shared style index for a normalized spec,
// allocating a new styleSpecs entry when no equal spec exists. created reports
// whether a new styleSpecs entry was allocated.
func (wb *Workbook) styleIndexForSpecLocked(norm CellStyleSpec) (uint32, bool) {
	for idx, existing := range wb.styleSpecs {
		if existing == norm {
			return idx, false
		}
	}
	style := wb.nextStyleSpecIndexLocked()
	if wb.styleSpecs == nil {
		wb.styleSpecs = make(map[uint32]CellStyleSpec)
	}
	wb.styleSpecs[style] = norm
	return style, true
}

func (wb *Workbook) checkDefaultStylePermissionsLocked(sheet uint16, cols, rows []uint32) error {
	if err := wb.checkSheetPermissionLocked(sheet, permFormatCells); err != nil {
		return err
	}
	for _, c := range cols {
		if err := wb.checkProtectedRangesRangeLocked(sheet, 0, c, cell.MaxRows-1, c); err != nil {
			return err
		}
	}
	for _, r := range rows {
		if err := wb.checkProtectedRangesRangeLocked(sheet, r, 0, r, cell.MaxCols-1); err != nil {
			return err
		}
	}
	return nil
}

// SetColumnStyle sets spec as the default style for columns c1..c2 (inclusive,
// zero-based). A zero spec clears the defaults for those columns. Per-cell
// style overrides win over the column default. The edit is one publish and one
// undo record; it returns the number of columns assigned.
func (wb *Workbook) SetColumnStyle(sheet uint16, c1, c2 uint32, spec CellStyleSpec) (int, error) {
	norm, err := normalizeCellStyleSpec(spec)
	if err != nil {
		return 0, err
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if c2 >= cell.MaxCols {
		return 0, fmt.Errorf("engine: column style range out of bounds")
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkRangeFormatEditableLocked(sheet, 0, c1, cell.MaxRows-1, c2); err != nil {
		return 0, err
	}
	var delta *styleDelta
	if wb.undoEnabled {
		delta = &styleDelta{}
	}
	var style uint32
	if !norm.isZero() {
		var created bool
		style, created = wb.styleIndexForSpecLocked(norm)
		if created && delta != nil {
			delta.specs = append(delta.specs, styleSpecChange{style: style, hasPost: true, post: norm})
		}
	}
	if delta != nil {
		for idx := c1; idx <= c2; idx++ {
			if pre := wb.colStyles[sheet][idx]; pre != style {
				delta.cols = append(delta.cols, sheetStyleChange{sheet: sheet, index: idx, pre: pre, post: style})
			}
		}
	}
	applyStyleRange(wb.colStyles, sheet, c1, c2, style)
	wb.markStyleDirtyLocked()
	wb.publishLocked()
	wb.commitStyleDeltaLocked("SetColumnStyle", delta)
	return int(uint64(c2) - uint64(c1) + 1), nil
}

// SetRowStyle sets spec as the default style for rows r1..r2 (inclusive,
// zero-based). A zero spec clears the defaults for those rows. Per-cell style
// overrides win over the row default. The edit is one publish and one undo
// record; it returns the number of rows assigned.
func (wb *Workbook) SetRowStyle(sheet uint16, r1, r2 uint32, spec CellStyleSpec) (int, error) {
	norm, err := normalizeCellStyleSpec(spec)
	if err != nil {
		return 0, err
	}
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if r2 >= cell.MaxRows {
		return 0, fmt.Errorf("engine: row style range out of bounds")
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkRangeFormatEditableLocked(sheet, r1, 0, r2, cell.MaxCols-1); err != nil {
		return 0, err
	}
	var delta *styleDelta
	if wb.undoEnabled {
		delta = &styleDelta{}
	}
	var style uint32
	if !norm.isZero() {
		var created bool
		style, created = wb.styleIndexForSpecLocked(norm)
		if created && delta != nil {
			delta.specs = append(delta.specs, styleSpecChange{style: style, hasPost: true, post: norm})
		}
	}
	if delta != nil {
		for idx := r1; idx <= r2; idx++ {
			if pre := wb.rowStyles[sheet][idx]; pre != style {
				delta.rows = append(delta.rows, sheetStyleChange{sheet: sheet, index: idx, pre: pre, post: style})
			}
		}
	}
	applyStyleRange(wb.rowStyles, sheet, r1, r2, style)
	wb.markStyleDirtyLocked()
	wb.publishLocked()
	wb.commitStyleDeltaLocked("SetRowStyle", delta)
	return int(uint64(r2) - uint64(r1) + 1), nil
}

func applyStyleRange(store map[uint16]map[uint32]uint32, sheet uint16, from, to, style uint32) {
	if style == 0 {
		m := store[sheet]
		if len(m) == 0 {
			return
		}
		for idx := from; idx <= to; idx++ {
			delete(m, idx)
		}
		if len(m) == 0 {
			delete(store, sheet)
		}
		return
	}
	m := store[sheet]
	if m == nil {
		m = make(map[uint32]uint32)
		store[sheet] = m
	}
	for idx := from; idx <= to; idx++ {
		m[idx] = style
	}
}

// SetColumnStyleSpecs sets column default styles from a column -> spec map in
// one publish and one undo record. Zero specs clear defaults; columns not in
// the map are unchanged.
func (wb *Workbook) SetColumnStyleSpecs(sheet uint16, styles map[uint32]CellStyleSpec) error {
	normalized := make(map[uint32]CellStyleSpec, len(styles))
	keys := make([]uint32, 0, len(styles))
	for col, spec := range styles {
		if col >= cell.MaxCols {
			return fmt.Errorf("engine: column style out of bounds")
		}
		norm, err := normalizeCellStyleSpec(spec)
		if err != nil {
			return err
		}
		normalized[col] = norm
		keys = append(keys, col)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if len(keys) == 0 {
		if int(sheet) >= len(wb.sheets) {
			return fmt.Errorf("engine: sheet %d does not exist", sheet)
		}
		return nil
	}
	if err := wb.checkDefaultStylePermissionsLocked(sheet, keys, nil); err != nil {
		return err
	}
	var delta *styleDelta
	if wb.undoEnabled {
		delta = &styleDelta{}
	}
	for _, col := range keys {
		norm := normalized[col]
		var style uint32
		if !norm.isZero() {
			var created bool
			style, created = wb.styleIndexForSpecLocked(norm)
			if created && delta != nil {
				delta.specs = append(delta.specs, styleSpecChange{style: style, hasPost: true, post: norm})
			}
		}
		if delta != nil {
			if pre := wb.colStyles[sheet][col]; pre != style {
				delta.cols = append(delta.cols, sheetStyleChange{sheet: sheet, index: col, pre: pre, post: style})
			}
		}
		applyStyleRange(wb.colStyles, sheet, col, col, style)
	}
	wb.markStyleDirtyLocked()
	wb.publishLocked()
	wb.commitStyleDeltaLocked("SetColumnStyle", delta)
	return nil
}

// SetRowStyleSpecs sets row default styles from a row -> spec map in one
// publish and one undo record. Zero specs clear defaults; rows not in the map
// are unchanged.
func (wb *Workbook) SetRowStyleSpecs(sheet uint16, styles map[uint32]CellStyleSpec) error {
	normalized := make(map[uint32]CellStyleSpec, len(styles))
	keys := make([]uint32, 0, len(styles))
	for row, spec := range styles {
		if row >= cell.MaxRows {
			return fmt.Errorf("engine: row style out of bounds")
		}
		norm, err := normalizeCellStyleSpec(spec)
		if err != nil {
			return err
		}
		normalized[row] = norm
		keys = append(keys, row)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if len(keys) == 0 {
		if int(sheet) >= len(wb.sheets) {
			return fmt.Errorf("engine: sheet %d does not exist", sheet)
		}
		return nil
	}
	if err := wb.checkDefaultStylePermissionsLocked(sheet, nil, keys); err != nil {
		return err
	}
	var delta *styleDelta
	if wb.undoEnabled {
		delta = &styleDelta{}
	}
	for _, row := range keys {
		norm := normalized[row]
		var style uint32
		if !norm.isZero() {
			var created bool
			style, created = wb.styleIndexForSpecLocked(norm)
			if created && delta != nil {
				delta.specs = append(delta.specs, styleSpecChange{style: style, hasPost: true, post: norm})
			}
		}
		if delta != nil {
			if pre := wb.rowStyles[sheet][row]; pre != style {
				delta.rows = append(delta.rows, sheetStyleChange{sheet: sheet, index: row, pre: pre, post: style})
			}
		}
		applyStyleRange(wb.rowStyles, sheet, row, row, style)
	}
	wb.markStyleDirtyLocked()
	wb.publishLocked()
	wb.commitStyleDeltaLocked("SetRowStyle", delta)
	return nil
}

// SetColumnStyleIndices assigns existing style indices as column defaults from
// a column -> style-index map in one publish and one undo record. A zero style
// clears the default; columns not in the map are unchanged. Importers use this
// to preserve imported style indices without allocating new style specs.
func (wb *Workbook) SetColumnStyleIndices(sheet uint16, styles map[uint32]uint32) error {
	keys := make([]uint32, 0, len(styles))
	for col := range styles {
		if col >= cell.MaxCols {
			return fmt.Errorf("engine: column style out of bounds")
		}
		keys = append(keys, col)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if len(keys) == 0 {
		if int(sheet) >= len(wb.sheets) {
			return fmt.Errorf("engine: sheet %d does not exist", sheet)
		}
		return nil
	}
	for _, col := range keys {
		style := styles[col]
		if style != 0 && int(style) >= len(wb.styleFormats) {
			if _, ok := wb.styleSpecs[style]; !ok {
				return fmt.Errorf("engine: style %d does not exist", style)
			}
		}
	}
	if err := wb.checkDefaultStylePermissionsLocked(sheet, keys, nil); err != nil {
		return err
	}
	var delta *styleDelta
	if wb.undoEnabled {
		delta = &styleDelta{}
	}
	for _, col := range keys {
		style := styles[col]
		if delta != nil {
			if pre := wb.colStyles[sheet][col]; pre != style {
				delta.cols = append(delta.cols, sheetStyleChange{sheet: sheet, index: col, pre: pre, post: style})
			}
		}
		applyStyleRange(wb.colStyles, sheet, col, col, style)
	}
	wb.markStyleDirtyLocked()
	wb.publishLocked()
	wb.commitStyleDeltaLocked("SetColumnStyle", delta)
	return nil
}

// SetRowStyleIndices assigns existing style indices as row defaults from a
// row -> style-index map in one publish and one undo record. A zero style
// clears the default; rows not in the map are unchanged.
func (wb *Workbook) SetRowStyleIndices(sheet uint16, styles map[uint32]uint32) error {
	keys := make([]uint32, 0, len(styles))
	for row := range styles {
		if row >= cell.MaxRows {
			return fmt.Errorf("engine: row style out of bounds")
		}
		keys = append(keys, row)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if len(keys) == 0 {
		if int(sheet) >= len(wb.sheets) {
			return fmt.Errorf("engine: sheet %d does not exist", sheet)
		}
		return nil
	}
	for _, row := range keys {
		style := styles[row]
		if style != 0 && int(style) >= len(wb.styleFormats) {
			if _, ok := wb.styleSpecs[style]; !ok {
				return fmt.Errorf("engine: style %d does not exist", style)
			}
		}
	}
	if err := wb.checkDefaultStylePermissionsLocked(sheet, nil, keys); err != nil {
		return err
	}
	var delta *styleDelta
	if wb.undoEnabled {
		delta = &styleDelta{}
	}
	for _, row := range keys {
		style := styles[row]
		if delta != nil {
			if pre := wb.rowStyles[sheet][row]; pre != style {
				delta.rows = append(delta.rows, sheetStyleChange{sheet: sheet, index: row, pre: pre, post: style})
			}
		}
		applyStyleRange(wb.rowStyles, sheet, row, row, style)
	}
	wb.markStyleDirtyLocked()
	wb.publishLocked()
	wb.commitStyleDeltaLocked("SetRowStyle", delta)
	return nil
}

// ColumnStyle returns the column default style index, resolved modeled spec,
// and whether a default is set.
func (wb *Workbook) ColumnStyle(sheet uint16, col uint32) (uint32, CellStyleSpec, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) || col >= cell.MaxCols {
		return 0, CellStyleSpec{}, false
	}
	style := wb.colStyles[sheet][col]
	if style == 0 {
		return 0, CellStyleSpec{}, false
	}
	spec, _ := wb.styleSpecLocked(style)
	return style, spec, true
}

// RowStyle returns the row default style index, resolved modeled spec, and
// whether a default is set.
func (wb *Workbook) RowStyle(sheet uint16, row uint32) (uint32, CellStyleSpec, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) || row >= cell.MaxRows {
		return 0, CellStyleSpec{}, false
	}
	style := wb.rowStyles[sheet][row]
	if style == 0 {
		return 0, CellStyleSpec{}, false
	}
	spec, _ := wb.styleSpecLocked(style)
	return style, spec, true
}

// ColumnStyles returns a copy of a sheet's column default style map.
func (wb *Workbook) ColumnStyles(sheet uint16) map[uint32]uint32 {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return cloneSheetStyleEntry(wb.colStyles[sheet])
}

// RowStyles returns a copy of a sheet's row default style map.
func (wb *Workbook) RowStyles(sheet uint16) map[uint32]uint32 {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return cloneSheetStyleEntry(wb.rowStyles[sheet])
}

// ColumnStyle returns the column default style index, resolved modeled spec,
// and whether a default is set on a snapshot.
func (s *Snapshot) ColumnStyle(sheet uint16, col uint32) (uint32, CellStyleSpec, bool) {
	if int(sheet) >= len(s.Sheets) || col >= cell.MaxCols {
		return 0, CellStyleSpec{}, false
	}
	style := s.ColStyles[sheet][col]
	if style == 0 {
		return 0, CellStyleSpec{}, false
	}
	spec, _ := s.styleSpec(style)
	return style, spec, true
}

// RowStyle returns the row default style index, resolved modeled spec, and
// whether a default is set on a snapshot.
func (s *Snapshot) RowStyle(sheet uint16, row uint32) (uint32, CellStyleSpec, bool) {
	if int(sheet) >= len(s.Sheets) || row >= cell.MaxRows {
		return 0, CellStyleSpec{}, false
	}
	style := s.RowStyles[sheet][row]
	if style == 0 {
		return 0, CellStyleSpec{}, false
	}
	spec, _ := s.styleSpec(style)
	return style, spec, true
}

// transformStyleIndexMap shifts row/column indices for a structural edit.
func transformStyleIndexMap(in map[uint32]uint32, at, count uint32, insert bool, max uint32) (map[uint32]uint32, bool) {
	if len(in) == 0 {
		return in, false
	}
	out := make(map[uint32]uint32, len(in))
	overflow := false
	delHi := at + count - 1
	for idx, style := range in {
		next := idx
		if insert {
			if idx >= at {
				if uint64(idx)+uint64(count) >= uint64(max) {
					overflow = true
					continue
				}
				next = idx + count
			}
		} else {
			if idx >= at && idx <= delHi {
				continue
			}
			if idx > delHi {
				next = idx - count
			}
		}
		out[next] = style
	}
	if len(out) == 0 {
		return nil, overflow
	}
	return out, overflow
}
