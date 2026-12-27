package engine

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// MergeRange is an inclusive merged-cell rectangle in zero-based coordinates.
type MergeRange struct {
	R1, C1 uint32
	R2, C2 uint32
}

// PageMargins stores page-margin distances in inches.
type PageMargins struct {
	Left   float64
	Right  float64
	Top    float64
	Bottom float64
	Header float64
	Footer float64
}

// PageSetup stores print/page layout metadata for a sheet: page orientation,
// scale/fit, centering, print gridlines/headings, header/footer text, and
// print area/titles (serialized through workbook defined names).
type PageSetup struct {
	Orientation        string // "", "portrait", or "landscape"
	PaperSize          uint16
	Scale              uint16
	FitToWidth         uint16
	FitToHeight        uint16
	FitToPage          bool
	CenterHorizontally bool
	CenterVertically   bool
	PrintGridLines     bool
	PrintHeadings      bool
	Header             string
	Footer             string
	PrintArea          string // e.g. "A1:C10" (without $ or sheet prefix)
	PrintTitlesRows    string // e.g. "1:2"
	PrintTitlesCols    string // e.g. "A:B"
	Margins            *PageMargins
}

func (p *PageSetup) clone() *PageSetup {
	if p == nil {
		return nil
	}
	out := *p
	if p.Margins != nil {
		m := *p.Margins
		out.Margins = &m
	}
	return &out
}

func normalizePageSetup(p *PageSetup) (*PageSetup, error) {
	if p == nil {
		return nil, nil
	}
	out := p.clone()
	out.Orientation = strings.ToLower(strings.TrimSpace(out.Orientation))
	switch out.Orientation {
	case "", "portrait", "landscape":
	default:
		return nil, fmt.Errorf("engine: invalid page orientation %q", p.Orientation)
	}
	if out.Scale != 0 && (out.Scale < 10 || out.Scale > 400) {
		return nil, fmt.Errorf("engine: page scale %d out of range", out.Scale)
	}
	out.Header = strings.TrimSpace(out.Header)
	out.Footer = strings.TrimSpace(out.Footer)
	out.PrintArea = strings.TrimSpace(out.PrintArea)
	out.PrintTitlesRows = normalizePrintTitles(strings.TrimSpace(out.PrintTitlesRows))
	out.PrintTitlesCols = normalizePrintTitles(strings.TrimSpace(out.PrintTitlesCols))
	if out.PrintTitlesRows != "" && !validPrintRowTitles(out.PrintTitlesRows) {
		return nil, fmt.Errorf("engine: invalid print title rows %q", p.PrintTitlesRows)
	}
	if out.PrintTitlesCols != "" && !validPrintColTitles(out.PrintTitlesCols) {
		return nil, fmt.Errorf("engine: invalid print title columns %q", p.PrintTitlesCols)
	}
	if out.Margins != nil {
		m := *out.Margins
		for _, v := range []float64{m.Left, m.Right, m.Top, m.Bottom, m.Header, m.Footer} {
			if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("engine: invalid page margin")
			}
		}
		out.Margins = &m
	}
	return out, nil
}

func normalizePrintTitles(s string) string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		p := strings.TrimSpace(part)
		if p != "" {
			out = append(out, strings.ToUpper(p))
		}
	}
	return strings.Join(out, ",")
}

func validPrintRowTitles(s string) bool {
	if !strings.Contains(s, ":") {
		return false
	}
	for _, part := range strings.Split(s, ",") {
		bounds := strings.SplitN(strings.TrimSpace(part), ":", 2)
		if len(bounds) != 2 {
			return false
		}
		for _, b := range bounds {
			if b == "" {
				return false
			}
			for i := 0; i < len(b); i++ {
				if b[i] < '0' || b[i] > '9' {
					return false
				}
			}
		}
	}
	return true
}

func validPrintColTitles(s string) bool {
	if !strings.Contains(s, ":") {
		return false
	}
	for _, part := range strings.Split(s, ",") {
		bounds := strings.SplitN(strings.TrimSpace(part), ":", 2)
		if len(bounds) != 2 {
			return false
		}
		for _, b := range bounds {
			if b == "" {
				return false
			}
			for i := 0; i < len(b); i++ {
				c := b[i]
				if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
					return false
				}
			}
		}
	}
	return true
}

// SheetMeta holds per-sheet layout metadata.
type SheetMeta struct {
	Merges            []MergeRange
	ColWidths         map[uint32]float64 // zero-based column -> width in characters
	RowHeights        map[uint32]float64 // zero-based row -> height in points
	HiddenRows        map[uint32]bool    // zero-based row -> hidden
	HiddenCols        map[uint32]bool    // zero-based column -> hidden
	RowOutlineLevels  map[uint32]uint8   // zero-based row -> outline level (1..7)
	ColOutlineLevels  map[uint32]uint8   // zero-based column -> outline level (1..7)
	CollapsedRows     map[uint32]bool    // zero-based row -> collapsed summary
	CollapsedCols     map[uint32]bool    // zero-based column -> collapsed summary
	HideGridLines     bool
	ZoomScale         uint16 // 0 = unspecified/default (100)
	TabColor          string // optional #RRGGBB/#AARRGGBB sheet tab color
	Page              *PageSetup
	FreezeRows        uint32                  // rows frozen above the view
	FreezeCols        uint32                  // columns frozen left of the view
	Protected         bool                    // sheet protection flag
	ProtectionHash    PasswordHash            // optional sheet protection password hash
	ProtectionOptions *SheetProtectionOptions // optional per-permission OOXML flags
}

func cloneOutlineLevels(in map[uint32]uint8) map[uint32]uint8 {
	if len(in) == 0 {
		return nil
	}
	out := make(map[uint32]uint8, len(in))
	for k, v := range in {
		if v != 0 {
			out[k] = v
		}
	}
	return out
}

func cloneUint32Bool(in map[uint32]bool) map[uint32]bool {
	if len(in) == 0 {
		return nil
	}
	out := make(map[uint32]bool, len(in))
	for k, v := range in {
		if v {
			out[k] = true
		}
	}
	return out
}

func (m SheetMeta) clone() SheetMeta {
	out := SheetMeta{
		Merges:            append([]MergeRange(nil), m.Merges...),
		FreezeRows:        m.FreezeRows,
		FreezeCols:        m.FreezeCols,
		HideGridLines:     m.HideGridLines,
		ZoomScale:         m.ZoomScale,
		TabColor:          m.TabColor,
		Page:              m.Page.clone(),
		Protected:         m.Protected,
		ProtectionHash:    m.ProtectionHash,
		ProtectionOptions: cloneSheetProtectionOptions(m.ProtectionOptions),
	}
	out.RowOutlineLevels = cloneOutlineLevels(m.RowOutlineLevels)
	out.ColOutlineLevels = cloneOutlineLevels(m.ColOutlineLevels)
	out.CollapsedRows = cloneUint32Bool(m.CollapsedRows)
	out.CollapsedCols = cloneUint32Bool(m.CollapsedCols)
	if len(m.ColWidths) > 0 {
		out.ColWidths = make(map[uint32]float64, len(m.ColWidths))
		for k, v := range m.ColWidths {
			out.ColWidths[k] = v
		}
	}
	if len(m.RowHeights) > 0 {
		out.RowHeights = make(map[uint32]float64, len(m.RowHeights))
		for k, v := range m.RowHeights {
			out.RowHeights[k] = v
		}
	}
	if len(m.HiddenRows) > 0 {
		out.HiddenRows = make(map[uint32]bool, len(m.HiddenRows))
		for k, v := range m.HiddenRows {
			if v {
				out.HiddenRows[k] = true
			}
		}
	}
	if len(m.HiddenCols) > 0 {
		out.HiddenCols = make(map[uint32]bool, len(m.HiddenCols))
		for k, v := range m.HiddenCols {
			if v {
				out.HiddenCols[k] = true
			}
		}
	}
	return out
}

// checkSheetEditableLocked validates the sheet index and rejects edits to a
// protected sheet.
func (wb *Workbook) checkSheetEditableLocked(sheet uint16) error {
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	if wb.sheetMeta[sheet].Protected {
		return ErrSheetProtected
	}
	return nil
}

// mergeAnchorLocked returns the top-left anchor of the merged range containing
// c, or c itself when it is not merged.
func (wb *Workbook) mergeAnchorLocked(c cell.Coord) cell.Coord {
	for _, m := range wb.sheetMeta[c.Sheet()].Merges {
		if inRect(c.Sheet(), m.R1, m.C1, m.R2, m.C2, c) {
			return cell.MakeCoord(c.Sheet(), m.R1, m.C1)
		}
	}
	return c
}

// SetSheetMeta replaces a sheet's layout metadata, validating coordinates.
func (wb *Workbook) SetSheetMeta(sheet uint16, meta SheetMeta) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheetPermissionLocked(sheet, permFormatCells); err != nil {
		return err
	}
	page, err := normalizePageSetup(meta.Page)
	if err != nil {
		return err
	}
	tabColor, err := normalizeStyleColor(meta.TabColor)
	if err != nil {
		return err
	}
	clean := SheetMeta{
		FreezeRows:        meta.FreezeRows,
		FreezeCols:        meta.FreezeCols,
		HideGridLines:     meta.HideGridLines,
		ZoomScale:         meta.ZoomScale,
		TabColor:          tabColor,
		Page:              page,
		Protected:         meta.Protected,
		ProtectionHash:    meta.ProtectionHash,
		ProtectionOptions: cloneSheetProtectionOptions(meta.ProtectionOptions),
	}
	if clean.FreezeRows > cell.MaxRows || clean.FreezeCols > cell.MaxCols {
		return fmt.Errorf("engine: freeze pane out of range")
	}
	if clean.ZoomScale != 0 && (clean.ZoomScale < 10 || clean.ZoomScale > 400) {
		return fmt.Errorf("engine: zoom scale %d out of range", clean.ZoomScale)
	}
	for row, lvl := range meta.RowOutlineLevels {
		if row >= cell.MaxRows {
			return fmt.Errorf("engine: outline row %d out of range", row)
		}
		if lvl > 7 {
			return fmt.Errorf("engine: outline level %d out of range", lvl)
		}
		if lvl > 0 {
			if clean.RowOutlineLevels == nil {
				clean.RowOutlineLevels = make(map[uint32]uint8)
			}
			clean.RowOutlineLevels[row] = lvl
		}
	}
	for col, lvl := range meta.ColOutlineLevels {
		if col >= cell.MaxCols {
			return fmt.Errorf("engine: outline column %d out of range", col)
		}
		if lvl > 7 {
			return fmt.Errorf("engine: outline level %d out of range", lvl)
		}
		if lvl > 0 {
			if clean.ColOutlineLevels == nil {
				clean.ColOutlineLevels = make(map[uint32]uint8)
			}
			clean.ColOutlineLevels[col] = lvl
		}
	}
	for row, collapsed := range meta.CollapsedRows {
		if row >= cell.MaxRows {
			return fmt.Errorf("engine: collapsed row %d out of range", row)
		}
		if collapsed {
			if clean.CollapsedRows == nil {
				clean.CollapsedRows = make(map[uint32]bool)
			}
			clean.CollapsedRows[row] = true
		}
	}
	for col, collapsed := range meta.CollapsedCols {
		if col >= cell.MaxCols {
			return fmt.Errorf("engine: collapsed column %d out of range", col)
		}
		if collapsed {
			if clean.CollapsedCols == nil {
				clean.CollapsedCols = make(map[uint32]bool)
			}
			clean.CollapsedCols[col] = true
		}
	}
	for _, m := range meta.Merges {
		r1, r2 := m.R1, m.R2
		if r1 > r2 {
			r1, r2 = r2, r1
		}
		c1, c2 := m.C1, m.C2
		if c1 > c2 {
			c1, c2 = c2, c1
		}
		if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
			return fmt.Errorf("engine: merge %v out of range", m)
		}
		clean.Merges = append(clean.Merges, MergeRange{R1: r1, C1: c1, R2: r2, C2: c2})
	}
	for col, w := range meta.ColWidths {
		if col >= cell.MaxCols || w <= 0 || math.IsNaN(w) || math.IsInf(w, 0) {
			return fmt.Errorf("engine: invalid column width for column %d", col)
		}
		if clean.ColWidths == nil {
			clean.ColWidths = make(map[uint32]float64, len(meta.ColWidths))
		}
		clean.ColWidths[col] = w
	}
	for row, h := range meta.RowHeights {
		if row >= cell.MaxRows || h <= 0 || math.IsNaN(h) || math.IsInf(h, 0) {
			return fmt.Errorf("engine: invalid row height for row %d", row)
		}
		if clean.RowHeights == nil {
			clean.RowHeights = make(map[uint32]float64, len(meta.RowHeights))
		}
		clean.RowHeights[row] = h
	}
	for row, hidden := range meta.HiddenRows {
		if row >= cell.MaxRows {
			return fmt.Errorf("engine: hidden row %d out of range", row)
		}
		if hidden {
			if clean.HiddenRows == nil {
				clean.HiddenRows = make(map[uint32]bool, len(meta.HiddenRows))
			}
			clean.HiddenRows[row] = true
		}
	}
	for col, hidden := range meta.HiddenCols {
		if col >= cell.MaxCols {
			return fmt.Errorf("engine: hidden column %d out of range", col)
		}
		if hidden {
			if clean.HiddenCols == nil {
				clean.HiddenCols = make(map[uint32]bool, len(meta.HiddenCols))
			}
			clean.HiddenCols[col] = true
		}
	}
	pre := wb.beginFullEditLocked()
	wb.sheetMeta[sheet] = clean
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetSheetMeta", pre)
	return nil
}

// SheetMeta returns a sheet's layout metadata.
func (wb *Workbook) SheetMeta(sheet uint16) SheetMeta {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.sheetMeta[sheet].clone()
}

// SetPageSetup sets or clears a sheet's print/page setup metadata.
func (wb *Workbook) SetPageSetup(sheet uint16, page *PageSetup) error {
	normalized, err := normalizePageSetup(page)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheetPermissionLocked(sheet, permFormatCells); err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	meta := wb.sheetMeta[sheet].clone()
	meta.Page = normalized
	wb.sheetMeta[sheet] = meta
	wb.publishLocked()
	wb.commitFullEditLocked("SetPageSetup", pre)
	return nil
}

// PageSetup returns a copy of a sheet's print/page setup, if set.
func (wb *Workbook) PageSetup(sheet uint16) *PageSetup {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.sheetMeta[sheet].Page.clone()
}

// Merges returns a sheet's merged ranges.
func (wb *Workbook) Merges(sheet uint16) []MergeRange {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return append([]MergeRange(nil), wb.sheetMeta[sheet].Merges...)
}

// MergeCells merges (r1,c1)-(r2,c2) into a single cell anchored at its
// top-left corner. Existing merges may not overlap; non-anchor cell contents
// and styles in the rectangle are cleared and the workbook recalculates.
func (wb *Workbook) MergeCells(sheet uint16, r1, c1, r2, c2 uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	r1, c1, r2, c2, err := normalizeRect(r1, c1, r2, c2)
	if err != nil {
		return err
	}
	if err := wb.checkRangeFormatEditableLocked(sheet, r1, c1, r2, c2); err != nil {
		return err
	}
	target := MergeRange{R1: r1, C1: c1, R2: r2, C2: c2}
	meta := wb.sheetMeta[sheet]
	for _, m := range meta.Merges {
		rr1, cc1, rr2, cc2 := m.R1, m.C1, m.R2, m.C2
		if r1 <= rr2 && rr1 <= r2 && c1 <= cc2 && cc1 <= c2 {
			return fmt.Errorf("engine: merge range overlaps an existing merge")
		}
	}
	rows, cols := r2-r1+1, c2-c1+1
	if err := wb.checkDestinationGhosts(sheet, r1, c1, rows, cols); err != nil {
		return err
	}
	pre := wb.captureStateLocked()
	meta = meta.clone()
	meta.Merges = append(meta.Merges, target)
	wb.sheetMeta[sheet] = meta
	anchor := cell.MakeCoord(sheet, r1, c1)
	for r := r1; r <= r2; r++ {
		for c := c1; c <= c2; c++ {
			coord := cell.MakeCoord(sheet, r, c)
			if coord == anchor {
				continue
			}
			v := wb.cellLocked(coord)
			_, hasF := wb.formulas[coord]
			_, hasO := wb.opaqueFormulas[coord]
			_, hasR := wb.richText[coord]
			if v.Type != cell.TypeEmpty || hasF || hasO || hasR {
				wb.setValueLocked(coord, cell.NewEmpty())
			}
			delete(wb.cellStyles, coord)
			delete(wb.richText, coord)
		}
	}
	wb.markAllDirtyLocked()
	wb.invalidateGraphLocked()
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		wb.restoreStateLocked(pre)
		return err
	}
	if wb.undoEnabled {
		wb.commitFullEditLocked("Merge", pre)
	}
	return nil
}

// UnmergeCells removes a merged range matching the normalized rectangle.
func (wb *Workbook) UnmergeCells(sheet uint16, r1, c1, r2, c2 uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	r1, c1, r2, c2, err := normalizeRect(r1, c1, r2, c2)
	if err != nil {
		return err
	}
	if err := wb.checkRangeFormatEditableLocked(sheet, r1, c1, r2, c2); err != nil {
		return err
	}
	meta := wb.sheetMeta[sheet]
	found := false
	kept := make([]MergeRange, 0, len(meta.Merges))
	for _, m := range meta.Merges {
		if m.R1 == r1 && m.C1 == c1 && m.R2 == r2 && m.C2 == c2 {
			found = true
			continue
		}
		kept = append(kept, m)
	}
	if !found {
		return fmt.Errorf("engine: no merged range at (%d,%d)-(%d,%d)", r1, c1, r2, c2)
	}
	pre := wb.beginFullEditLocked()
	meta = meta.clone()
	meta.Merges = kept
	wb.sheetMeta[sheet] = meta
	wb.publishLocked()
	wb.commitFullEditLocked("Unmerge", pre)
	return nil
}

// SetRowHidden hides or unhides a row and marks formulas dirty so SUBTOTAL and
// AGGREGATE hidden-row options recalculate.
func (wb *Workbook) SetRowHidden(sheet uint16, row uint32, hidden bool) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheetPermissionLocked(sheet, permFormatRows); err != nil {
		return err
	}
	if row >= cell.MaxRows {
		return fmt.Errorf("engine: row %d out of range", row)
	}
	pre := wb.beginFullEditLocked()
	meta := wb.sheetMeta[sheet].clone()
	if hidden {
		if meta.HiddenRows == nil {
			meta.HiddenRows = make(map[uint32]bool)
		}
		meta.HiddenRows[row] = true
	} else {
		delete(meta.HiddenRows, row)
	}
	wb.sheetMeta[sheet] = meta
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetRowHidden", pre)
	return nil
}

// RowHidden reports whether a row is hidden.
func (wb *Workbook) RowHidden(sheet uint16, row uint32) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.sheetMeta[sheet].HiddenRows[row]
}

// SetColHidden hides or unhides a column and marks formulas dirty so SUBTOTAL
// and AGGREGATE hidden-row options recalculate.
func (wb *Workbook) SetColHidden(sheet uint16, col uint32, hidden bool) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheetPermissionLocked(sheet, permFormatColumns); err != nil {
		return err
	}
	if col >= cell.MaxCols {
		return fmt.Errorf("engine: column %d out of range", col)
	}
	pre := wb.beginFullEditLocked()
	meta := wb.sheetMeta[sheet].clone()
	if hidden {
		if meta.HiddenCols == nil {
			meta.HiddenCols = make(map[uint32]bool)
		}
		meta.HiddenCols[col] = true
	} else {
		delete(meta.HiddenCols, col)
	}
	wb.sheetMeta[sheet] = meta
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetColHidden", pre)
	return nil
}

// ColHidden reports whether a column is hidden.
func (wb *Workbook) ColHidden(sheet uint16, col uint32) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.sheetMeta[sheet].HiddenCols[col]
}

// SetSheetProtected enables or disables sheet protection enforcement for edits
// on the sheet.
func (wb *Workbook) SetSheetProtected(sheet uint16, on bool) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	pre := wb.beginFullEditLocked()
	meta := wb.sheetMeta[sheet].clone()
	meta.Protected = on
	wb.sheetMeta[sheet] = meta
	wb.publishLocked()
	wb.commitFullEditLocked("SetSheetProtected", pre)
	return nil
}

// SheetProtected reports whether a sheet is protected.
func (wb *Workbook) SheetProtected(sheet uint16) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.sheetMeta[sheet].Protected
}

// SetSheetVisibility changes a sheet's visibility. At least one sheet must
// remain visible.
func (wb *Workbook) SetSheetVisibility(sheet uint16, vis SheetVisibility) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	if vis > SheetVeryHidden {
		return fmt.Errorf("engine: invalid sheet visibility %d", vis)
	}
	if vis != SheetVisible {
		otherVisible := false
		for i, s := range wb.sheets {
			if i != int(sheet) && s.Visibility == SheetVisible {
				otherVisible = true
				break
			}
		}
		if !otherVisible {
			return fmt.Errorf("engine: at least one sheet must remain visible")
		}
	}
	pre := wb.beginFullEditLocked()
	wb.sheets[sheet].Visibility = vis
	wb.publishLocked()
	wb.commitFullEditLocked("SetSheetVisibility", pre)
	return nil
}

// SheetVisibility reports a sheet's visibility.
func (wb *Workbook) SheetVisibility(sheet uint16) (SheetVisibility, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return SheetVisible, false
	}
	return wb.sheets[sheet].Visibility, true
}

// SetWorkbookStructureProtected enables or disables workbook structure
// protection (blocks adding or deleting sheets).
func (wb *Workbook) SetWorkbookStructureProtected(on bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	pre := wb.beginFullEditLocked()
	wb.structureProtected = on
	wb.publishLocked()
	wb.commitFullEditLocked("SetWorkbookStructureProtected", pre)
}

// WorkbookStructureProtected reports whether workbook structure protection is
// enabled.
func (wb *Workbook) WorkbookStructureProtected() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.structureProtected
}

// ColumnWidth returns a custom column width, if one is set.
func (wb *Workbook) ColumnWidth(sheet uint16, col uint32) (float64, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	w, ok := wb.sheetMeta[sheet].ColWidths[col]
	return w, ok
}

// RowHeight returns a custom row height, if one is set.
func (wb *Workbook) RowHeight(sheet uint16, row uint32) (float64, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	h, ok := wb.sheetMeta[sheet].RowHeights[row]
	return h, ok
}

// Freeze returns the frozen row/column counts for a sheet.
func (wb *Workbook) Freeze(sheet uint16) (rows, cols uint32) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	m := wb.sheetMeta[sheet]
	return m.FreezeRows, m.FreezeCols
}

// Merges returns a sheet's merged ranges from the snapshot.
func (s *Snapshot) Merges(sheet uint16) []MergeRange {
	return append([]MergeRange(nil), s.SheetMeta[sheet].Merges...)
}

// ColumnWidth returns a custom column width from the snapshot.
func (s *Snapshot) ColumnWidth(sheet uint16, col uint32) (float64, bool) {
	w, ok := s.SheetMeta[sheet].ColWidths[col]
	return w, ok
}

// RowHeight returns a custom row height from the snapshot.
func (s *Snapshot) RowHeight(sheet uint16, row uint32) (float64, bool) {
	h, ok := s.SheetMeta[sheet].RowHeights[row]
	return h, ok
}

// RowHidden reports whether a row is hidden from the snapshot.
func (s *Snapshot) RowHidden(sheet uint16, row uint32) bool {
	return s.SheetMeta[sheet].HiddenRows[row]
}

// ColHidden reports whether a column is hidden from the snapshot.
func (s *Snapshot) ColHidden(sheet uint16, col uint32) bool {
	return s.SheetMeta[sheet].HiddenCols[col]
}

// SheetProtected reports whether a sheet is protected from the snapshot.
func (s *Snapshot) SheetProtected(sheet uint16) bool {
	return s.SheetMeta[sheet].Protected
}

// Freeze returns the frozen row/column counts from the snapshot.
func (s *Snapshot) Freeze(sheet uint16) (rows, cols uint32) {
	m := s.SheetMeta[sheet]
	return m.FreezeRows, m.FreezeCols
}
