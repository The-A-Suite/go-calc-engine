package engine

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// ErrRangeProtected is returned when an edit intersects a protected range and
// the current actor is not allowed to edit it.
var ErrRangeProtected = errors.New("engine: range is protected")

// CellRange is an inclusive zero-based rectangular cell range.
type CellRange struct {
	R1, C1, R2, C2 uint32
}

func normalizeCellRange(r CellRange) CellRange {
	if r.R1 > r.R2 {
		r.R1, r.R2 = r.R2, r.R1
	}
	if r.C1 > r.C2 {
		r.C1, r.C2 = r.C2, r.C1
	}
	return r
}

func (r CellRange) contains(coord cell.Coord) bool {
	return coord.Row() >= r.R1 && coord.Row() <= r.R2 && coord.Col() >= r.C1 && coord.Col() <= r.C2
}

// ProtectedRange is a Google Sheets-style protected rectangle. Unprotected
// subranges carve holes out of the protected area. WarningOnly permits edits;
// otherwise Owner and Editors identify actors allowed to edit. An editor equal
// to "*" allows everyone.
type ProtectedRange struct {
	ID                 uint32
	Sheet              uint16
	R1, C1, R2, C2     uint32
	Name               string
	Description        string
	Owner              string
	Editors            []string
	WarningOnly        bool
	Unprotected        []CellRange
	PermissionOptions  *SheetProtectionOptions
	PasswordHash       PasswordHash
	SecurityDescriptor string
}

func (pr ProtectedRange) clone() ProtectedRange {
	out := pr
	out.Editors = append([]string(nil), pr.Editors...)
	out.Unprotected = append([]CellRange(nil), pr.Unprotected...)
	out.PermissionOptions = cloneSheetProtectionOptions(pr.PermissionOptions)
	return out
}

func (wb *Workbook) nextProtectedRangeIDLocked() uint32 {
	var max uint32
	for id := range wb.protectedRanges {
		if id > max {
			max = id
		}
	}
	return max + 1
}

// SetProtectedRange adds or replaces a protected-range rule. A zero ID adds a
// new rule; a non-zero ID updates an existing rule.
func (wb *Workbook) SetProtectedRange(pr ProtectedRange) (uint32, error) {
	if pr.R1 > pr.R2 {
		pr.R1, pr.R2 = pr.R2, pr.R1
	}
	if pr.C1 > pr.C2 {
		pr.C1, pr.C2 = pr.C2, pr.C1
	}
	if pr.R2 >= cell.MaxRows || pr.C2 >= cell.MaxCols {
		return 0, fmt.Errorf("engine: protected range out of bounds")
	}
	for i := range pr.Unprotected {
		r := normalizeCellRange(pr.Unprotected[i])
		if r.R2 >= cell.MaxRows || r.C2 >= cell.MaxCols {
			return 0, fmt.Errorf("engine: unprotected range out of bounds")
		}
		pr.Unprotected[i] = r
	}
	pr.Editors = append([]string(nil), pr.Editors...)
	pr.PermissionOptions = cloneSheetProtectionOptions(pr.PermissionOptions)
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(pr.Sheet) >= len(wb.sheets) {
		return 0, fmt.Errorf("engine: sheet %d does not exist", pr.Sheet)
	}
	if pr.ID == 0 {
		pr.ID = wb.nextProtectedRangeIDLocked()
	} else if _, ok := wb.protectedRanges[pr.ID]; !ok {
		return 0, fmt.Errorf("engine: protected range %d does not exist", pr.ID)
	}
	pre := wb.beginFullEditLocked()
	wb.protectedRanges[pr.ID] = pr.clone()
	wb.publishLocked()
	wb.commitFullEditLocked("SetProtectedRange", pre)
	return pr.ID, nil
}

// DeleteProtectedRange removes a protected-range rule by id.
func (wb *Workbook) DeleteProtectedRange(id uint32) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.protectedRanges[id]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.protectedRanges, id)
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteProtectedRange", pre)
	return true
}

// ProtectedRange looks up one protected-range rule by id.
func (wb *Workbook) ProtectedRange(id uint32) (ProtectedRange, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	pr, ok := wb.protectedRanges[id]
	return pr.clone(), ok
}

// ProtectedRanges returns all protected ranges sorted by sheet, position, and
// id.
func (wb *Workbook) ProtectedRanges() []ProtectedRange {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.protectedRangesListLocked()
}

func (wb *Workbook) protectedRangesListLocked() []ProtectedRange {
	out := make([]ProtectedRange, 0, len(wb.protectedRanges))
	for _, pr := range wb.protectedRanges {
		out = append(out, pr.clone())
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sheet != out[j].Sheet {
			return out[i].Sheet < out[j].Sheet
		}
		if out[i].R1 != out[j].R1 {
			return out[i].R1 < out[j].R1
		}
		if out[i].C1 != out[j].C1 {
			return out[i].C1 < out[j].C1
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// SetActor sets the current user identifier used by protected-range checks.
// The empty actor is anonymous and is rejected by protected ranges unless an
// editor is "*" or WarningOnly is set.
func (wb *Workbook) SetActor(actor string) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.actor = strings.TrimSpace(actor)
}

// Actor returns the current protected-range actor.
func (wb *Workbook) Actor() string {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.actor
}

// CanEdit reports whether the current actor may edit coord given sheet and
// range protection.
func (wb *Workbook) CanEdit(coord cell.Coord) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(coord.Sheet()) >= len(wb.sheets) {
		return false
	}
	if wb.sheetMeta[coord.Sheet()].Protected {
		return false
	}
	return !wb.rangeProtectedLocked(coord)
}

func (wb *Workbook) protectedRangeAllowsActorLocked(pr ProtectedRange) bool {
	if pr.WarningOnly {
		return true
	}
	if wb.actor == "*" {
		return true
	}
	if pr.Owner != "" && strings.EqualFold(wb.actor, pr.Owner) {
		return true
	}
	for _, e := range pr.Editors {
		e = strings.TrimSpace(e)
		if e == "*" || (wb.actor != "" && strings.EqualFold(wb.actor, e)) {
			return true
		}
	}
	return false
}

func (wb *Workbook) protectedRangeCoversCellLocked(pr ProtectedRange, coord cell.Coord) bool {
	if pr.Sheet != coord.Sheet() {
		return false
	}
	if coord.Row() < pr.R1 || coord.Row() > pr.R2 || coord.Col() < pr.C1 || coord.Col() > pr.C2 {
		return false
	}
	for _, ur := range pr.Unprotected {
		if ur.contains(coord) {
			return false
		}
	}
	return true
}

func (wb *Workbook) rangeProtectedLocked(coord cell.Coord) bool {
	for _, pr := range wb.protectedRanges {
		if !wb.protectedRangeCoversCellLocked(pr, coord) {
			continue
		}
		if wb.protectedRangeAllowsActorLocked(pr) {
			continue
		}
		return true
	}
	return false
}

// checkCellEditableLocked validates the sheet, per-cell locked state, and
// protected ranges for a content edit. Unlocked cells remain editable when a
// protected sheet carries modeled permission options.
func (wb *Workbook) checkCellEditableLocked(coord cell.Coord) error {
	if int(coord.Sheet()) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", coord.Sheet())
	}
	if meta := wb.sheetMeta[coord.Sheet()]; meta.Protected {
		if meta.ProtectionOptions == nil || !wb.cellUnlockedLocked(coord) {
			return ErrSheetProtected
		}
	}
	if wb.rangeProtectedLocked(coord) {
		return ErrRangeProtected
	}
	return nil
}

// checkCellFormatEditableLocked validates a formatting edit for a cell.
func (wb *Workbook) checkCellFormatEditableLocked(coord cell.Coord) error {
	if err := wb.checkSheetPermissionLocked(coord.Sheet(), permFormatCells); err != nil {
		return err
	}
	if wb.rangeProtectedLocked(coord) {
		return ErrRangeProtected
	}
	return nil
}

// checkRangeEditableLocked validates a content edit covering a rectangle:
// every cell must be unlocked when the sheet is protected with modeled options.
func (wb *Workbook) checkRangeEditableLocked(sheet uint16, r1, c1, r2, c2 uint32) error {
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if meta := wb.sheetMeta[sheet]; meta.Protected {
		if meta.ProtectionOptions == nil || !wb.rangeFullyUnlockedLocked(sheet, r1, c1, r2, c2) {
			return ErrSheetProtected
		}
	}
	return wb.checkProtectedRangesRangeLocked(sheet, r1, c1, r2, c2)
}

// rangeFullyUnlockedLocked reports whether every cell in a rectangle has an
// unlocked style, resolving explicit overrides, row defaults, and column
// defaults. Unstyled cells default to locked.
func (wb *Workbook) rangeFullyUnlockedLocked(sheet uint16, r1, c1, r2, c2 uint32) bool {
	height := uint64(r2-r1) + 1
	width := uint64(c2-c1) + 1
	area := height * width
	imported := wb.importedUnlockedStylesLocked()
	unlockedStyle := func(style uint32) bool {
		if style == 0 {
			return false
		}
		if spec, ok := wb.styleSpecs[style]; ok {
			return spec.Unlocked
		}
		return imported[style]
	}
	colUnlocked := make(map[uint32]bool)
	if cols := wb.colStyles[sheet]; len(cols) > 0 {
		for col, style := range cols {
			if col < c1 || col > c2 {
				continue
			}
			if unlockedStyle(style) {
				colUnlocked[col] = true
			}
		}
	}
	rowDefaults := make(map[uint32]bool)
	if rows := wb.rowStyles[sheet]; len(rows) > 0 {
		for row, style := range rows {
			if row < r1 || row > r2 {
				continue
			}
			rowDefaults[row] = unlockedStyle(style)
		}
	}
	var unlocked uint64
	for _, rowUnlocked := range rowDefaults {
		if rowUnlocked {
			unlocked += width
		}
	}
	unlocked += (height - uint64(len(rowDefaults))) * uint64(len(colUnlocked))
	for c, style := range wb.cellStyles {
		if style == 0 || c.Sheet() != sheet || c.Row() < r1 || c.Row() > r2 || c.Col() < c1 || c.Col() > c2 {
			continue
		}
		base, hasRow := rowDefaults[c.Row()]
		if !hasRow {
			base = colUnlocked[c.Col()]
		}
		cur := unlockedStyle(style)
		switch {
		case cur && !base:
			unlocked++
		case !cur && base && unlocked > 0:
			unlocked--
		}
	}
	return unlocked == area
}

// checkRangeFormatEditableLocked validates a formatting edit covering a
// rectangle against the FormatCells permission and protected ranges.
func (wb *Workbook) checkRangeFormatEditableLocked(sheet uint16, r1, c1, r2, c2 uint32) error {
	if err := wb.checkSheetPermissionLocked(sheet, permFormatCells); err != nil {
		return err
	}
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	return wb.checkProtectedRangesRangeLocked(sheet, r1, c1, r2, c2)
}

// checkProtectedRangesRangeLocked validates a rectangle against unprotected
// subranges of protected ranges.
func (wb *Workbook) checkProtectedRangesRangeLocked(sheet uint16, r1, c1, r2, c2 uint32) error {
	for _, pr := range wb.protectedRanges {
		if pr.Sheet != sheet || wb.protectedRangeAllowsActorLocked(pr) {
			continue
		}
		ir1 := maxU32(r1, pr.R1)
		ir2 := minU32(r2, pr.R2)
		ic1 := maxU32(c1, pr.C1)
		ic2 := minU32(c2, pr.C2)
		if ir1 > ir2 || ic1 > ic2 {
			continue
		}
		// If an unprotected subrange fully covers the intersection, this rule
		// does not block the edit.
		covered := false
		for _, ur := range pr.Unprotected {
			if ur.R1 <= ir1 && ur.R2 >= ir2 && ur.C1 <= ic1 && ur.C2 >= ic2 {
				covered = true
				break
			}
		}
		if !covered {
			return ErrRangeProtected
		}
	}
	return nil
}

func maxU32(a, b uint32) uint32 {
	if a > b {
		return a
	}
	return b
}

func minU32(a, b uint32) uint32 {
	if a < b {
		return a
	}
	return b
}

// ProtectedRange looks up a protected-range rule on a snapshot by id.
func (s *Snapshot) ProtectedRange(id uint32) (ProtectedRange, bool) {
	for _, pr := range s.ProtectedRanges {
		if pr.ID == id {
			return pr.clone(), true
		}
	}
	return ProtectedRange{}, false
}

// CanEditRange reports whether actor may edit coord on a snapshot.
func (s *Snapshot) CanEditRange(coord cell.Coord, actor string) bool {
	if int(coord.Sheet()) >= len(s.Sheets) {
		return false
	}
	if s.SheetProtected(coord.Sheet()) {
		return false
	}
	for _, pr := range s.ProtectedRanges {
		if pr.Sheet != coord.Sheet() {
			continue
		}
		if coord.Row() < pr.R1 || coord.Row() > pr.R2 || coord.Col() < pr.C1 || coord.Col() > pr.C2 {
			continue
		}
		unprotected := false
		for _, ur := range pr.Unprotected {
			if ur.contains(coord) {
				unprotected = true
				break
			}
		}
		if unprotected || pr.WarningOnly || actor == "*" {
			continue
		}
		allowed := pr.Owner != "" && strings.EqualFold(actor, pr.Owner)
		for _, e := range pr.Editors {
			e = strings.TrimSpace(e)
			if e == "*" || (actor != "" && strings.EqualFold(actor, e)) {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}
	return true
}
