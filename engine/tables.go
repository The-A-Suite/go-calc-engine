package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// TableColumnType is an optional schema constraint for a table column.
type TableColumnType string

const (
	TableColumnAny    TableColumnType = ""
	TableColumnText   TableColumnType = "text"
	TableColumnNumber TableColumnType = "number"
	TableColumnBool   TableColumnType = "bool"
	TableColumnDate   TableColumnType = "date"
)

// TableStyle describes the built-in table style metadata stored in .xlsx
// table parts (tableStyleInfo).
type TableStyle struct {
	Name              string
	ShowFirstColumn   bool
	ShowLastColumn    bool
	ShowRowStripes    bool
	ShowColumnStripes bool
}

// IsZero reports whether the style carries no metadata.
func (ts TableStyle) IsZero() bool {
	return strings.TrimSpace(ts.Name) == "" && !ts.ShowFirstColumn && !ts.ShowLastColumn &&
		!ts.ShowRowStripes && !ts.ShowColumnStripes
}

func normalizeTableStyle(ts TableStyle) (TableStyle, error) {
	ts.Name = strings.TrimSpace(ts.Name)
	if ts.Name == "" && (ts.ShowFirstColumn || ts.ShowLastColumn || ts.ShowRowStripes || ts.ShowColumnStripes) {
		return TableStyle{}, fmt.Errorf("engine: table style flags require a style name")
	}
	return ts, nil
}

// Table describes an Excel table (ListObject): a named rectangle with header
// and optional totals rows. R1..R2 and C1..C2 are zero-based inclusive.
// PrimaryKey, RequiredColumns, and ColumnTypes are optional schema constraints
// enforced by the table row APIs and reported by ValidateTable.
// CalculatedColumns maps a column name to its canonical calculated-column
// formula text (without a leading '='). Style stores tableStyleInfo metadata.
type Table struct {
	Name              string
	Sheet             uint16
	R1, C1            uint32
	R2, C2            uint32
	HeaderRows        uint32
	TotalsRows        uint32
	Columns           []string
	PrimaryKey        string
	RequiredColumns   []string
	ColumnTypes       map[string]TableColumnType
	CalculatedColumns map[string]string
	Style             TableStyle
}

func (t Table) clone() Table {
	out := t
	out.Columns = append([]string(nil), t.Columns...)
	out.RequiredColumns = append([]string(nil), t.RequiredColumns...)
	if len(t.ColumnTypes) > 0 {
		out.ColumnTypes = make(map[string]TableColumnType, len(t.ColumnTypes))
		for k, v := range t.ColumnTypes {
			out.ColumnTypes[k] = v
		}
	}
	if len(t.CalculatedColumns) > 0 {
		out.CalculatedColumns = make(map[string]string, len(t.CalculatedColumns))
		for k, v := range t.CalculatedColumns {
			out.CalculatedColumns[k] = v
		}
	}
	return out
}

// tableCalculatedFormula returns a column's calculated-column formula text and
// the canonical column name when present.
func tableCalculatedFormula(t Table, column string) (string, string, bool) {
	for name, formula := range t.CalculatedColumns {
		if strings.EqualFold(name, column) {
			return formula, name, true
		}
	}
	return "", "", false
}

func normalizeTableColumnType(ct TableColumnType) (TableColumnType, error) {
	switch strings.ToLower(strings.TrimSpace(string(ct))) {
	case "", "any":
		return TableColumnAny, nil
	case "text", "string":
		return TableColumnText, nil
	case "number", "num", "numeric":
		return TableColumnNumber, nil
	case "bool", "boolean":
		return TableColumnBool, nil
	case "date", "datetime":
		return TableColumnDate, nil
	default:
		return "", fmt.Errorf("engine: invalid table column type %q", ct)
	}
}

// SetTable defines or replaces a table. The table range includes header and
// totals rows, and Columns must match the range width in left-to-right order.
func (wb *Workbook) SetTable(t Table) error {
	return wb.setTable(t, true)
}

// SetTableImported defines or replaces a table loaded from a file without
// materializing calculated-column formulas into blank data cells: Excel keeps
// such cells blank when a workbook is opened.
func (wb *Workbook) SetTableImported(t Table) error {
	return wb.setTable(t, false)
}

func (wb *Workbook) setTable(t Table, fillCalculated bool) error {
	name, key, err := normalizeTableName(t.Name)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, exists := wb.columnarTables[key]; exists {
		return fmt.Errorf("engine: table %q conflicts with columnar table %q", name, name)
	}
	if int(t.Sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: table %q sheet %d does not exist", name, t.Sheet)
	}
	r1, r2 := t.R1, t.R2
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	c1, c2 := t.C1, t.C2
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
		return fmt.Errorf("engine: table %q range out of bounds", name)
	}
	if t.HeaderRows > 1 || t.TotalsRows > 1 {
		return fmt.Errorf("engine: table %q supports at most one header and one totals row", name)
	}
	height := r2 - r1 + 1
	if t.HeaderRows+t.TotalsRows > height {
		return fmt.Errorf("engine: table %q header/totals rows exceed its height", name)
	}
	width := int(c2-c1) + 1
	if len(t.Columns) != width {
		return fmt.Errorf("engine: table %q has %d columns, range has %d", name, len(t.Columns), width)
	}
	cols := make([]string, width)
	seen := make(map[string]bool, width)
	for i, col := range t.Columns {
		if strings.TrimSpace(col) == "" {
			return fmt.Errorf("engine: table %q column %d has an empty name", name, i+1)
		}
		k := strings.ToLower(col)
		if seen[k] {
			return fmt.Errorf("engine: table %q has duplicate column %q", name, col)
		}
		seen[k] = true
		cols[i] = col
	}
	canonicalColumn := func(want string) (string, bool) {
		for _, col := range cols {
			if strings.EqualFold(col, strings.TrimSpace(want)) {
				return col, true
			}
		}
		return "", false
	}
	primaryKey := strings.TrimSpace(t.PrimaryKey)
	if primaryKey != "" {
		col, ok := canonicalColumn(primaryKey)
		if !ok {
			return fmt.Errorf("engine: table %q primary key %q is not a column", name, t.PrimaryKey)
		}
		primaryKey = col
	}
	required := make([]string, 0, len(t.RequiredColumns))
	reqSeen := make(map[string]bool)
	for _, want := range t.RequiredColumns {
		col, ok := canonicalColumn(want)
		if !ok {
			return fmt.Errorf("engine: table %q required column %q is not a column", name, want)
		}
		lower := strings.ToLower(col)
		if reqSeen[lower] {
			continue
		}
		reqSeen[lower] = true
		required = append(required, col)
	}
	colTypes := make(map[string]TableColumnType)
	typeSeen := make(map[string]bool)
	for want, ct := range t.ColumnTypes {
		col, ok := canonicalColumn(want)
		if !ok {
			return fmt.Errorf("engine: table %q column type %q is not a column", name, want)
		}
		norm, err := normalizeTableColumnType(ct)
		if err != nil {
			return fmt.Errorf("engine: table %q column %q: %w", name, col, err)
		}
		if norm == TableColumnAny {
			continue
		}
		lower := strings.ToLower(col)
		if typeSeen[lower] {
			return fmt.Errorf("engine: table %q has duplicate column type for %q", name, col)
		}
		typeSeen[lower] = true
		colTypes[col] = norm
	}
	style, err := normalizeTableStyle(t.Style)
	if err != nil {
		return fmt.Errorf("engine: table %q: %w", name, err)
	}
	calcColumns := make(map[string]string)
	calcSeen := make(map[string]bool)
	calcNames := make([]string, 0, len(t.CalculatedColumns))
	for want := range t.CalculatedColumns {
		calcNames = append(calcNames, want)
	}
	sort.Strings(calcNames)
	for _, want := range calcNames {
		col, ok := canonicalColumn(want)
		if !ok {
			return fmt.Errorf("engine: table %q calculated column %q is not a column", name, want)
		}
		lower := strings.ToLower(col)
		if calcSeen[lower] {
			return fmt.Errorf("engine: table %q has duplicate calculated column %q", name, col)
		}
		calcSeen[lower] = true
		formulaText := strings.TrimSpace(t.CalculatedColumns[want])
		formulaText = strings.TrimSpace(strings.TrimPrefix(formulaText, "="))
		if formulaText == "" {
			return fmt.Errorf("engine: table %q calculated column %q has an empty formula", name, col)
		}
		calcColumns[col] = formulaText
	}
	stored := Table{
		Name:              name,
		Sheet:             t.Sheet,
		R1:                r1,
		C1:                c1,
		R2:                r2,
		C2:                c2,
		HeaderRows:        t.HeaderRows,
		TotalsRows:        t.TotalsRows,
		Columns:           cols,
		PrimaryKey:        primaryKey,
		RequiredColumns:   required,
		ColumnTypes:       colTypes,
		CalculatedColumns: calcColumns,
		Style:             style,
	}
	pre := wb.beginFullEditLocked()
	wb.tables[key] = stored
	// Populate calculated-column formulas into blank data cells. Existing
	// values or formulas (for example imported formulas) are left untouched.
	// The stored formula is the first data row's template, so relative A1
	// references are shifted for each subsequent row.
	if fillCalculated {
		resolver := wb.sheetResolverLocked()
		if start, end, ok := tableDataBounds(stored); ok {
			for i, col := range stored.Columns {
				formulaText, _, hasCalc := tableCalculatedFormula(stored, col)
				if !hasCalc {
					continue
				}
				for r := start; r <= end; r++ {
					coord := cell.MakeCoord(stored.Sheet, r, stored.C1+uint32(i))
					if !tableCellBlank(wb.cellLocked(coord), wb.in.Get) {
						continue
					}
					if _, hasF := wb.formulas[coord]; hasF {
						continue
					}
					if _, hasO := wb.opaqueFormulas[coord]; hasO {
						continue
					}
					rowFormula := formulaText
					if shifted, serr := formula.ShiftFormula(formulaText, stored.Sheet, resolver, int(r)-int(start), 0); serr == nil {
						rowFormula = shifted
					}
					if err := wb.setFormulaLocked(coord, rowFormula); err != nil {
						if pre != nil {
							wb.restoreStateLocked(pre)
						}
						return fmt.Errorf("engine: table %q calculated column %q: %w", name, col, err)
					}
				}
			}
		}
	}
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetTable", pre)
	return nil
}

// DeleteTable removes a table by case-insensitive name and reports whether it
// existed.
func (wb *Workbook) DeleteTable(name string) bool {
	_, key, err := normalizeTableName(name)
	if err != nil {
		return false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.tables[key]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.tables, key)
	for sk, ss := range wb.sortStates {
		if strings.TrimSpace(ss.Table) != "" && strings.EqualFold(strings.TrimSpace(ss.Table), key) {
			delete(wb.sortStates, sk)
		}
	}
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteTable", pre)
	return true
}

// Table returns a copy of a table by case-insensitive name.
func (wb *Workbook) Table(name string) (Table, bool) {
	_, key, err := normalizeTableName(name)
	if err != nil {
		return Table{}, false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	t, ok := wb.tables[key]
	if !ok {
		return Table{}, false
	}
	return t.clone(), true
}

// Tables returns a copy of all tables sorted by name.
func (wb *Workbook) Tables() []Table {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.tablesListLocked()
}

func (wb *Workbook) tablesListLocked() []Table {
	out := make([]Table, 0, len(wb.tables))
	for _, t := range wb.tables {
		out = append(out, t.clone())
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li != lj {
			return li < lj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (wb *Workbook) tableLocked(name string) (Table, bool) {
	t, ok := wb.tables[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return Table{}, false
	}
	return t.clone(), true
}

func (wb *Workbook) tableAtLocked(sheet uint16, row, col uint32) (Table, bool) {
	var best Table
	found := false
	for _, t := range wb.tables {
		if t.Sheet != sheet || row < t.R1 || row > t.R2 || col < t.C1 || col > t.C2 {
			continue
		}
		if !found || strings.ToLower(t.Name) < strings.ToLower(best.Name) {
			best = t
			found = true
		}
	}
	if !found {
		return Table{}, false
	}
	return best.clone(), true
}

func tableBinding(t Table) formula.TableBinding {
	return formula.TableBinding{
		Key:        strings.ToLower(t.Name),
		Sheet:      t.Sheet,
		R1:         t.R1,
		C1:         t.C1,
		R2:         t.R2,
		C2:         t.C2,
		HeaderRows: t.HeaderRows,
		TotalsRows: t.TotalsRows,
		Columns:    append([]string(nil), t.Columns...),
	}
}

// tableSource adapts the workbook to formula.TableResolver. Callers already
// hold wb.mu (true during Calculate).
type tableSource struct{ wb *Workbook }

func (s tableSource) ResolveTable(name string) (formula.TableBinding, bool) {
	t, ok := s.wb.tableLocked(name)
	if !ok {
		return formula.TableBinding{}, false
	}
	return tableBinding(t), true
}

func (s tableSource) TableAt(sheet uint16, row, col uint32) (formula.TableBinding, bool) {
	t, ok := s.wb.tableAtLocked(sheet, row, col)
	if !ok {
		return formula.TableBinding{}, false
	}
	return tableBinding(t), true
}

// normalizeTableName validates an Excel table name and returns its trimmed
// display form plus a lowercase lookup key.
func normalizeTableName(s string) (string, string, error) {
	n := strings.TrimSpace(s)
	if n == "" {
		return "", "", fmt.Errorf("engine: table name must not be empty")
	}
	for i := 0; i < len(n); i++ {
		c := n[i]
		ok := c == '_' || c == '\\' ||
			(c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		if i > 0 {
			ok = ok || c == '.' || (c >= '0' && c <= '9')
		}
		if !ok {
			return "", "", fmt.Errorf("engine: invalid table name %q", s)
		}
	}
	if _, isRef := cell.ParseA1(n, 0); isRef {
		return "", "", fmt.Errorf("engine: table name %q looks like a cell reference", s)
	}
	return n, strings.ToLower(n), nil
}

// Table returns a copy of a snapshot table by case-insensitive name.
func (s *Snapshot) Table(name string) (Table, bool) {
	_, key, err := normalizeTableName(name)
	if err != nil {
		return Table{}, false
	}
	for _, t := range s.Tables {
		if strings.ToLower(t.Name) == key {
			return t.clone(), true
		}
	}
	return Table{}, false
}
