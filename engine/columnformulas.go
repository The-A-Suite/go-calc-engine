package engine

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

const (
	columnFormulasPart        = "xl/asheet-column-formulas.json"
	columnFormulasContentType = "application/vnd.calc-go-engine.column-formulas+json"
	columnFormulasRelType     = "http://calc-go-engine.dev/relationships/columnFormulas"
	columnFormulasRelID       = "rIdColumnFormulas"
	columnFormulaHeaderRow    = 0
	columnFormulaVersion      = 1
)

// ColumnFormula is a workbook-level column formula rule. Blank data cells in
// the applied rows receive the formula; existing values or differing formulas
// are treated as Excel-style overrides. AutoExtend materializes rows that have
// data in a column without a column formula; otherwise StartRow..EndRow is used.
type ColumnFormula struct {
	Sheet      uint16 `json:"sheet"`
	Col        uint32 `json:"col"`
	Formula    string `json:"formula"` // canonical A1 without leading '='
	AnchorRow  uint32 `json:"anchorRow"`
	StartRow   uint32 `json:"startRow"`
	EndRow     uint32 `json:"endRow,omitempty"`
	AutoExtend bool   `json:"autoExtend,omitempty"`
}

// ColumnFormulaOverride describes a cell that does not match the column
// formula (an Excel-style exception).
type ColumnFormulaOverride struct {
	Sheet       uint16 `json:"sheet"`
	Col         uint32 `json:"col"`
	Row         uint32 `json:"row"`
	Expected    string `json:"expected"`
	FormulaText string `json:"formulaText,omitempty"`
	HasFormula  bool   `json:"hasFormula,omitempty"`
}

type columnFormulaStored struct {
	Formula    string `json:"formula"`
	AnchorRow  uint32 `json:"anchorRow"`
	StartRow   uint32 `json:"startRow"`
	EndRow     uint32 `json:"endRow,omitempty"`
	AutoExtend bool   `json:"autoExtend,omitempty"`
}

type columnFormulaDocument struct {
	Version int                                       `json:"version"`
	Sheets  map[string]map[string]columnFormulaStored `json:"sheets,omitempty"`
}

func (wb *Workbook) columnFormulaLocked(sheet uint16, col uint32) (ColumnFormula, bool) {
	if wb.columnFormulas == nil {
		return ColumnFormula{}, false
	}
	cols := wb.columnFormulas[sheet]
	if cols == nil {
		return ColumnFormula{}, false
	}
	cf, ok := cols[col]
	return cf, ok
}

func (wb *Workbook) sheetHasColumnFormulasLocked(sheet uint16) bool {
	if wb.columnFormulas == nil {
		return false
	}
	return len(wb.columnFormulas[sheet]) > 0
}

func (wb *Workbook) columnFormulaColsLocked(sheet uint16) map[uint32]bool {
	cols := wb.columnFormulas[sheet]
	if len(cols) == 0 {
		return nil
	}
	out := make(map[uint32]bool, len(cols))
	for col := range cols {
		out[col] = true
	}
	return out
}

func cloneColumnFormulas(src map[uint16]map[uint32]ColumnFormula) map[uint16]map[uint32]ColumnFormula {
	if len(src) == 0 {
		return nil
	}
	out := make(map[uint16]map[uint32]ColumnFormula, len(src))
	for sheet, cols := range src {
		if len(cols) == 0 {
			continue
		}
		cp := make(map[uint32]ColumnFormula, len(cols))
		for col, cf := range cols {
			cp[col] = cf
		}
		out[sheet] = cp
	}
	return out
}

func (wb *Workbook) columnFormulasListLocked() []ColumnFormula {
	if len(wb.columnFormulas) == 0 {
		return nil
	}
	out := make([]ColumnFormula, 0)
	for _, cols := range wb.columnFormulas {
		for _, cf := range cols {
			out = append(out, cf)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sheet != out[j].Sheet {
			return out[i].Sheet < out[j].Sheet
		}
		return out[i].Col < out[j].Col
	})
	return out
}

// ColumnFormulas returns a copy of all column formula rules.
func (wb *Workbook) ColumnFormulas() []ColumnFormula {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.columnFormulasListLocked()
}

// ColumnFormulaAt returns the rule for one column.
func (wb *Workbook) ColumnFormulaAt(sheet uint16, col uint32) (ColumnFormula, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.columnFormulaLocked(sheet, col)
}

// SetColumnFormula defines or replaces the column formula for one column. Blank
// data cells are filled immediately; existing values and differing formulas are
// preserved as overrides. The whole operation is one undoable command.
func (wb *Workbook) SetColumnFormula(cf ColumnFormula) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(cf.Sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", cf.Sheet)
	}
	norm, err := wb.normalizeColumnFormulaLocked(cf)
	if err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	old, hadOld := wb.columnFormulaLocked(norm.Sheet, norm.Col)
	if wb.columnFormulas == nil {
		wb.columnFormulas = make(map[uint16]map[uint32]ColumnFormula)
	}
	if wb.columnFormulas[norm.Sheet] == nil {
		wb.columnFormulas[norm.Sheet] = make(map[uint32]ColumnFormula)
	}
	wb.columnFormulas[norm.Sheet][norm.Col] = norm
	rollback := func(err error) error {
		if pre != nil {
			wb.restoreStateLocked(pre)
		} else {
			if hadOld {
				wb.columnFormulas[norm.Sheet][norm.Col] = old
			} else {
				delete(wb.columnFormulas[norm.Sheet], norm.Col)
				if len(wb.columnFormulas[norm.Sheet]) == 0 {
					delete(wb.columnFormulas, norm.Sheet)
				}
			}
		}
		return err
	}
	if err := wb.applyColumnFormulaRuleLocked(norm, old, hadOld); err != nil {
		return rollback(err)
	}
	if err := wb.writeColumnFormulasExtrasLocked(); err != nil {
		return rollback(err)
	}
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetColumnFormula", pre)
	return nil
}

// DeleteColumnFormula removes the rule for a column. Existing cell formulas are
// left in place as ordinary formulas.
func (wb *Workbook) DeleteColumnFormula(sheet uint16, col uint32) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	cols := wb.columnFormulas[sheet]
	if cols == nil {
		return false
	}
	if _, ok := cols[col]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(cols, col)
	if len(cols) == 0 {
		delete(wb.columnFormulas, sheet)
	}
	_ = wb.writeColumnFormulasExtrasLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteColumnFormula", pre)
	return true
}

func (wb *Workbook) normalizeColumnFormulaLocked(cf ColumnFormula) (ColumnFormula, error) {
	if cf.Col >= cell.MaxCols {
		return ColumnFormula{}, fmt.Errorf("engine: column %d out of bounds", cf.Col)
	}
	text := strings.TrimSpace(cf.Formula)
	text = strings.TrimSpace(strings.TrimPrefix(text, "="))
	if text == "" {
		return ColumnFormula{}, fmt.Errorf("engine: column formula must not be empty")
	}
	if cf.StartRow == 0 {
		// Row 0 is the header row and is never filled.
		cf.StartRow = 1
	}
	if cf.StartRow >= cell.MaxRows {
		return ColumnFormula{}, fmt.Errorf("engine: column formula start row out of bounds")
	}
	if cf.AnchorRow == 0 {
		cf.AnchorRow = cf.StartRow
	}
	if cf.AnchorRow >= cell.MaxRows {
		return ColumnFormula{}, fmt.Errorf("engine: column formula anchor row out of bounds")
	}
	if cf.AutoExtend {
		cf.EndRow = 0
	} else {
		if cf.EndRow >= cell.MaxRows {
			return ColumnFormula{}, fmt.Errorf("engine: column formula end row out of bounds")
		}
		if cf.EndRow < cf.StartRow {
			return ColumnFormula{}, fmt.Errorf("engine: column formula end row %d is before start row %d", cf.EndRow, cf.StartRow)
		}
	}
	expanded, err := formula.ExpandColumnRefs(text, cf.Sheet, cf.AnchorRow, cf.Col, wb.sheetResolverLocked())
	if err != nil {
		return ColumnFormula{}, err
	}
	expanded = strings.TrimSpace(strings.TrimPrefix(expanded, "="))
	if _, err := formula.ParseWithSheets(expanded, cf.Sheet, wb.sheetResolverLocked()); err != nil {
		return ColumnFormula{}, err
	}
	cf.Formula = expanded
	return cf, nil
}

func (wb *Workbook) expectedColumnFormulaTextLocked(cf ColumnFormula, row uint32) (string, bool) {
	shifted, err := formula.ShiftFormula("="+cf.Formula, cf.Sheet, wb.sheetResolverLocked(), int(row)-int(cf.AnchorRow), 0)
	if err != nil {
		return "", false
	}
	return strings.TrimPrefix(shifted, "="), true
}

func formulaTextSame(a, b string) bool {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(a), "=")) ==
		strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(b), "="))
}

func (wb *Workbook) columnFormulaActiveRowsLocked(sheet uint16) map[uint32]bool {
	formulaCols := wb.columnFormulaColsLocked(sheet)
	active := make(map[uint32]bool)
	for k, tile := range wb.tiles {
		if k.Sheet() != sheet || tile == nil {
			continue
		}
		baseR := k.TileRow() * storage.TileSize
		baseC := k.TileCol() * storage.TileSize
		for lr := 0; lr < storage.TileSize; lr++ {
			mask := tile.PopulatedMask[lr]
			if mask == 0 {
				continue
			}
			for lc := 0; lc < storage.TileSize; lc++ {
				if mask&(uint64(1)<<uint(lc)) == 0 {
					continue
				}
				row := baseR + uint32(lr)
				col := baseC + uint32(lc)
				if row == columnFormulaHeaderRow || formulaCols[col] {
					continue
				}
				if tile.IsGhost(row, col) {
					continue
				}
				v := tile.Get(row, col)
				if v.Type == cell.TypeEmpty {
					continue
				}
				if v.Type == cell.TypeString && wb.in.Get(v.Handle) == "" {
					continue
				}
				active[row] = true
			}
		}
	}
	return active
}

func (wb *Workbook) applyColumnFormulaRuleLocked(cf ColumnFormula, old ColumnFormula, hadOld bool) error {
	var targets map[uint32]bool
	if cf.AutoExtend {
		active := wb.columnFormulaActiveRowsLocked(cf.Sheet)
		targets = make(map[uint32]bool)
		for row := range active {
			if row >= cf.StartRow {
				targets[row] = true
			}
		}
	} else {
		targets = make(map[uint32]bool, cf.EndRow-cf.StartRow+1)
		for row := cf.StartRow; row <= cf.EndRow; row++ {
			targets[row] = true
		}
	}
	rows := make([]uint32, 0, len(targets))
	for row := range targets {
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i] < rows[j] })
	for _, row := range rows {
		if err := wb.ensureColumnFormulaCellLocked(cf, old, hadOld, row); err != nil {
			return err
		}
	}
	if len(wb.formulas) == 0 {
		return nil
	}
	toClear := make([]cell.Coord, 0)
	for coord, id := range wb.formulas {
		if coord.Sheet() != cf.Sheet || coord.Col() != cf.Col || coord.Row() < cf.StartRow {
			continue
		}
		if targets[coord.Row()] {
			continue
		}
		cur := wb.in.Get(id)
		expected, ok := wb.expectedColumnFormulaTextLocked(cf, coord.Row())
		match := ok && formulaTextSame(cur, expected)
		if !match && hadOld {
			if oldExpected, ok := wb.expectedColumnFormulaTextLocked(old, coord.Row()); ok && formulaTextSame(cur, oldExpected) {
				match = true
			}
		}
		if match {
			toClear = append(toClear, coord)
		}
	}
	for _, coord := range toClear {
		wb.setValueLocked(coord, cell.NewEmpty())
	}
	return nil
}

func (wb *Workbook) ensureColumnFormulaCellLocked(cf ColumnFormula, old ColumnFormula, hadOld bool, row uint32) error {
	coord := cell.MakeCoord(cf.Sheet, row, cf.Col)
	expected, ok := wb.expectedColumnFormulaTextLocked(cf, row)
	if !ok {
		return nil
	}
	if id, has := wb.formulas[coord]; has {
		cur := wb.in.Get(id)
		if formulaTextSame(cur, expected) {
			return nil
		}
		if hadOld {
			if oldExpected, ok := wb.expectedColumnFormulaTextLocked(old, row); ok && formulaTextSame(cur, oldExpected) {
				return wb.setFormulaLocked(coord, expected)
			}
		}
		return nil // Excel-style override
	}
	if _, hasOpaque := wb.opaqueFormulas[coord]; hasOpaque {
		return nil
	}
	if wb.cellLocked(coord).Type != cell.TypeEmpty {
		return nil // existing value override
	}
	return wb.setFormulaLocked(coord, expected)
}

func (wb *Workbook) beginFormulaAwareEditLocked(sheet uint16, anchors ...cell.Coord) (bool, *wbState, *cellDelta) {
	if wb.sheetHasColumnFormulasLocked(sheet) {
		return true, wb.beginFullEditLocked(), nil
	}
	return false, nil, wb.beginCellEditLocked(anchors...)
}

func (wb *Workbook) commitFormulaAwareEditLocked(name string, full bool, preFull *wbState, anchors []cell.Coord, pre *cellDelta) {
	if full {
		wb.syncColumnFormulasLocked()
		wb.commitFullEditLocked(name, preFull)
		return
	}
	wb.commitCellEditLocked(name, anchors, pre)
}

// syncColumnFormulasLocked materializes blank cells for all rules after edits.
// Callers must hold wb.mu.
func (wb *Workbook) syncColumnFormulasLocked() {
	if len(wb.columnFormulas) == 0 || wb.syncingColumnFormulas {
		return
	}
	wb.syncingColumnFormulas = true
	defer func() { wb.syncingColumnFormulas = false }()
	for sheet, cols := range wb.columnFormulas {
		for col, cf := range cols {
			if int(sheet) >= len(wb.sheets) {
				continue
			}
			if cf.Col != col {
				cf.Col = col
			}
			_ = wb.applyColumnFormulaRuleLocked(cf, ColumnFormula{}, false)
		}
	}
}

// ColumnFormulaOverrideAt reports whether one cell diverges from its column
// formula and returns the expected canonical formula text (without '=').
func (wb *Workbook) ColumnFormulaOverrideAt(sheet uint16, col, row uint32) (string, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	cf, ok := wb.columnFormulaLocked(sheet, col)
	if !ok || row == columnFormulaHeaderRow || row < cf.StartRow {
		return "", false
	}
	if cf.AutoExtend {
		if !wb.columnFormulaRowActiveLocked(sheet, row) {
			return "", false
		}
	} else if row > cf.EndRow {
		return "", false
	}
	expected, ok := wb.expectedColumnFormulaTextLocked(cf, row)
	if !ok {
		return "", false
	}
	coord := cell.MakeCoord(sheet, row, col)
	if id, has := wb.formulas[coord]; has {
		if !formulaTextSame(wb.in.Get(id), expected) {
			return expected, true
		}
		return expected, false
	}
	if _, hasOpaque := wb.opaqueFormulas[coord]; hasOpaque {
		return expected, true
	}
	if wb.cellLocked(coord).Type != cell.TypeEmpty {
		return expected, true
	}
	return expected, false
}

func (wb *Workbook) columnFormulaRowActiveLocked(sheet uint16, row uint32) bool {
	formulaCols := wb.columnFormulaColsLocked(sheet)
	tileRow := row >> storage.TileBits
	for k, tile := range wb.tiles {
		if k.Sheet() != sheet || k.TileRow() != tileRow || tile == nil {
			continue
		}
		lr := int(row & (storage.TileSize - 1))
		mask := tile.PopulatedMask[lr]
		if mask == 0 {
			continue
		}
		baseC := k.TileCol() * storage.TileSize
		for lc := 0; lc < storage.TileSize; lc++ {
			if mask&(uint64(1)<<uint(lc)) == 0 {
				continue
			}
			col := baseC + uint32(lc)
			if formulaCols[col] {
				continue
			}
			if tile.IsGhost(row, col) {
				continue
			}
			v := tile.Get(row, col)
			if v.Type == cell.TypeEmpty {
				continue
			}
			if v.Type == cell.TypeString && wb.in.Get(v.Handle) == "" {
				continue
			}
			return true
		}
	}
	return false
}

// ColumnFormulaOverrides lists active cells in the sheet that differ from the
// configured column formulas.
func (wb *Workbook) ColumnFormulaOverrides(sheet uint16) []ColumnFormulaOverride {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	cols := wb.columnFormulas[sheet]
	if len(cols) == 0 {
		return nil
	}
	var out []ColumnFormulaOverride
	var active map[uint32]bool
	if wb.sheetHasColumnFormulasLocked(sheet) {
		// Only computed when at least one auto-extend rule exists.
		for _, cf := range cols {
			if cf.AutoExtend {
				active = wb.columnFormulaActiveRowsLocked(sheet)
				break
			}
		}
	}
	for _, cf := range cols {
		var rows []uint32
		if cf.AutoExtend {
			for row := range active {
				if row >= cf.StartRow {
					rows = append(rows, row)
				}
			}
		} else {
			rows = make([]uint32, 0, cf.EndRow-cf.StartRow+1)
			for row := cf.StartRow; row <= cf.EndRow; row++ {
				rows = append(rows, row)
			}
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i] < rows[j] })
		for _, row := range rows {
			coord := cell.MakeCoord(sheet, row, cf.Col)
			expected, ok := wb.expectedColumnFormulaTextLocked(cf, row)
			if !ok {
				continue
			}
			if id, has := wb.formulas[coord]; has {
				cur := wb.in.Get(id)
				if !formulaTextSame(cur, expected) {
					out = append(out, ColumnFormulaOverride{Sheet: sheet, Col: cf.Col, Row: row, Expected: expected, FormulaText: cur, HasFormula: true})
				}
				continue
			}
			if _, hasOpaque := wb.opaqueFormulas[coord]; hasOpaque {
				out = append(out, ColumnFormulaOverride{Sheet: sheet, Col: cf.Col, Row: row, Expected: expected, HasFormula: true})
				continue
			}
			if wb.cellLocked(coord).Type != cell.TypeEmpty {
				out = append(out, ColumnFormulaOverride{Sheet: sheet, Col: cf.Col, Row: row, Expected: expected})
			}
		}
	}
	return out
}

// rewriteColumnFormulasLocked updates rule coordinates and formulas for a
// structural row/column insert or delete.
func (wb *Workbook) rewriteColumnFormulasLocked(sheet uint16, axis formula.Axis, at, count uint32, insert bool, resolver formula.SheetResolver) error {
	if len(wb.columnFormulas) == 0 {
		return nil
	}
	next := make(map[uint16]map[uint32]ColumnFormula, len(wb.columnFormulas))
	for s, cols := range wb.columnFormulas {
		for col, cf := range cols {
			if s == sheet {
				var err error
				if insert {
					cf.Formula, err = formula.RewriteInsert(cf.Formula, s, sheet, resolver, axis, at, count)
				} else {
					cf.Formula, err = formula.RewriteDelete(cf.Formula, s, sheet, resolver, axis, at, count)
				}
				if err != nil {
					return err
				}
				cf.Formula = strings.TrimPrefix(cf.Formula, "=")
				if axis == formula.AxisCol {
					if insert {
						if cf.Col >= at {
							if cf.Col+count >= cell.MaxCols {
								continue
							}
							cf.Col += count
						}
					} else {
						if cf.Col >= at && cf.Col < at+count {
							continue
						}
						if cf.Col >= at+count {
							cf.Col -= count
						}
					}
					col = cf.Col
				} else {
					shiftPoint := func(v uint32) (uint32, bool) {
						if insert {
							if v >= at {
								if v+count >= cell.MaxRows {
									return 0, false
								}
								return v + count, true
							}
							return v, true
						}
						if v >= at+count {
							return v - count, true
						}
						if v >= at {
							return at, true
						}
						return v, true
					}
					start, okS := shiftPoint(cf.StartRow)
					if !okS {
						continue
					}
					cf.StartRow = start
					if cf.StartRow < 1 {
						cf.StartRow = 1
					}
					anchor, okA := shiftPoint(cf.AnchorRow)
					if !okA {
						anchor = cf.StartRow
					}
					if anchor < 1 {
						anchor = cf.StartRow
					}
					cf.AnchorRow = anchor
					if !cf.AutoExtend {
						end, okE := shiftPoint(cf.EndRow)
						if !okE || end < cf.StartRow {
							continue
						}
						cf.EndRow = end
					}
				}
			}
			if next[s] == nil {
				next[s] = make(map[uint32]ColumnFormula)
			}
			next[s][col] = cf
		}
	}
	wb.columnFormulas = next
	return wb.writeColumnFormulasExtrasLocked()
}

func (wb *Workbook) rewriteColumnFormulasDeleteSheetLocked(deleted uint16, resolver formula.SheetResolver) error {
	if len(wb.columnFormulas) == 0 {
		return nil
	}
	next := make(map[uint16]map[uint32]ColumnFormula)
	for s, cols := range wb.columnFormulas {
		if s == deleted {
			continue
		}
		ns := s
		if s > deleted {
			ns = s - 1
		}
		for col, cf := range cols {
			text, err := formula.RewriteDeleteSheet(cf.Formula, ns, deleted, resolver)
			if err != nil {
				return err
			}
			cf.Formula = strings.TrimPrefix(text, "=")
			cf.Sheet = ns
			if next[ns] == nil {
				next[ns] = make(map[uint32]ColumnFormula)
			}
			next[ns][col] = cf
		}
	}
	wb.columnFormulas = next
	return wb.writeColumnFormulasExtrasLocked()
}

func (wb *Workbook) rewriteColumnFormulasRenameSheetLocked(sheet uint16, newName string, resolver formula.SheetResolver) error {
	if len(wb.columnFormulas) == 0 {
		return nil
	}
	for s, cols := range wb.columnFormulas {
		for col, cf := range cols {
			text, err := formula.RewriteRenameSheet(cf.Formula, s, sheet, newName, resolver)
			if err != nil {
				return err
			}
			cf.Formula = strings.TrimPrefix(text, "=")
			cols[col] = cf
		}
	}
	return wb.writeColumnFormulasExtrasLocked()
}

func (wb *Workbook) writeColumnFormulasExtrasLocked() error {
	extras := &wb.extras
	hadPart := false
	if extras.Parts != nil {
		_, hadPart = extras.Parts[columnFormulasPart]
	}
	if len(wb.columnFormulas) == 0 {
		if !hadPart {
			return nil
		}
		delete(extras.Parts, columnFormulasPart)
		if len(extras.ContentTypeOverrides) > 0 {
			kept := extras.ContentTypeOverrides[:0]
			for _, o := range extras.ContentTypeOverrides {
				if !strings.EqualFold(strings.TrimSpace(o.PartName), "/"+columnFormulasPart) {
					kept = append(kept, o)
				}
			}
			extras.ContentTypeOverrides = kept
		}
		if len(extras.WorkbookRels) > 0 {
			kept := extras.WorkbookRels[:0]
			for _, r := range extras.WorkbookRels {
				if r.Type != columnFormulasRelType {
					kept = append(kept, r)
				}
			}
			extras.WorkbookRels = kept
		}
		return nil
	}
	doc := columnFormulaDocument{
		Version: columnFormulaVersion,
		Sheets:  make(map[string]map[string]columnFormulaStored, len(wb.columnFormulas)),
	}
	for sheet, cols := range wb.columnFormulas {
		if len(cols) == 0 {
			continue
		}
		outCols := make(map[string]columnFormulaStored, len(cols))
		for col, cf := range cols {
			outCols[strconv.FormatUint(uint64(col), 10)] = columnFormulaStored{
				Formula:    cf.Formula,
				AnchorRow:  cf.AnchorRow,
				StartRow:   cf.StartRow,
				EndRow:     cf.EndRow,
				AutoExtend: cf.AutoExtend,
			}
		}
		doc.Sheets[strconv.FormatUint(uint64(sheet), 10)] = outCols
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("engine: encode column formulas: %w", err)
	}
	if extras.Parts == nil {
		extras.Parts = make(map[string][]byte)
	}
	extras.Parts[columnFormulasPart] = data
	hasOverride := false
	for _, o := range extras.ContentTypeOverrides {
		if strings.EqualFold(strings.TrimSpace(o.PartName), "/"+columnFormulasPart) {
			hasOverride = true
			break
		}
	}
	if !hasOverride {
		extras.ContentTypeOverrides = append(extras.ContentTypeOverrides, ContentTypeEntry{
			PartName:    "/" + columnFormulasPart,
			ContentType: columnFormulasContentType,
		})
	}
	hasRel := false
	for _, r := range extras.WorkbookRels {
		if r.Type == columnFormulasRelType {
			hasRel = true
			break
		}
	}
	if !hasRel {
		used := make(map[string]bool, len(extras.WorkbookRels))
		for _, r := range extras.WorkbookRels {
			used[r.ID] = true
		}
		id := columnFormulasRelID
		for n := 1; used[id]; n++ {
			id = fmt.Sprintf("%s%d", columnFormulasRelID, n)
		}
		extras.WorkbookRels = append(extras.WorkbookRels, PackageRel{
			ID:     id,
			Type:   columnFormulasRelType,
			Target: strings.TrimPrefix(columnFormulasPart, "xl/"),
		})
	}
	return nil
}

// LoadColumnFormulasFromExtras loads the engine-owned column formula model from
// the preserved xlsx package extras. Importers call it after installing extras.
func (wb *Workbook) LoadColumnFormulasFromExtras() {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.loadColumnFormulasFromExtrasLocked()
	wb.publishLocked()
}

func (wb *Workbook) loadColumnFormulasFromExtrasLocked() {
	out := make(map[uint16]map[uint32]ColumnFormula)
	data := wb.extras.Parts[columnFormulasPart]
	if len(data) > 0 {
		var doc columnFormulaDocument
		if err := json.Unmarshal(data, &doc); err == nil {
			for sheetKey, cols := range doc.Sheets {
				sheet64, err := strconv.ParseUint(sheetKey, 10, 16)
				if err != nil || int(sheet64) >= len(wb.sheets) {
					continue
				}
				sheet := uint16(sheet64)
				for colKey, stored := range cols {
					col64, err := strconv.ParseUint(colKey, 10, 32)
					if err != nil || col64 >= cell.MaxCols {
						continue
					}
					cf := ColumnFormula{
						Sheet:      sheet,
						Col:        uint32(col64),
						Formula:    stored.Formula,
						AnchorRow:  stored.AnchorRow,
						StartRow:   stored.StartRow,
						EndRow:     stored.EndRow,
						AutoExtend: stored.AutoExtend,
					}
					norm, err := wb.normalizeColumnFormulaLocked(cf)
					if err != nil {
						continue
					}
					if out[sheet] == nil {
						out[sheet] = make(map[uint32]ColumnFormula)
					}
					out[sheet][norm.Col] = norm
				}
			}
		}
	}
	wb.columnFormulas = out
}
