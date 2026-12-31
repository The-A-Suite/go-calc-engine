package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// TableRow maps column names to cell values for table row APIs. Column names
// are matched case-insensitively.
type TableRow map[string]cell.CellValue

// TableIssue reports one table constraint violation found by ValidateTable.
type TableIssue struct {
	Sheet   uint16
	Row     uint32
	Column  string
	Message string
}

func tableDataBounds(t Table) (start, end uint32, ok bool) {
	start = t.R1 + t.HeaderRows
	if t.TotalsRows > t.R2 {
		return 0, 0, false
	}
	end = t.R2 - t.TotalsRows
	if start > end {
		return 0, 0, false
	}
	return start, end, true
}

func tableColumnType(t Table, column string) TableColumnType {
	for name, ct := range t.ColumnTypes {
		if strings.EqualFold(name, column) {
			return ct
		}
	}
	return TableColumnAny
}

func tableColumnRequired(t Table, column string) bool {
	for _, name := range t.RequiredColumns {
		if strings.EqualFold(name, column) {
			return true
		}
	}
	return false
}

func tableCellBlank(v cell.CellValue, resolve cell.StringResolver) bool {
	if v.Type == cell.TypeEmpty {
		return true
	}
	return v.Type == cell.TypeString && resolve(v.Handle) == ""
}

func tableCellMatchesType(v cell.CellValue, ct TableColumnType) bool {
	switch ct {
	case TableColumnAny:
		return true
	case TableColumnText:
		return v.Type == cell.TypeString
	case TableColumnNumber, TableColumnDate:
		return v.Type == cell.TypeNumber
	case TableColumnBool:
		return v.Type == cell.TypeBool
	default:
		return true
	}
}

func tableColumnTypeLabel(ct TableColumnType) string {
	switch ct {
	case TableColumnText:
		return "text"
	case TableColumnNumber:
		return "number"
	case TableColumnDate:
		return "date"
	case TableColumnBool:
		return "bool"
	default:
		return "any"
	}
}

func canonicalizeTableRow(t Table, row TableRow) (map[string]cell.CellValue, map[string]bool, error) {
	byLower := make(map[string]string, len(t.Columns))
	for _, col := range t.Columns {
		byLower[strings.ToLower(col)] = col
	}
	values := make(map[string]cell.CellValue, len(t.Columns))
	provided := make(map[string]bool, len(row))
	for _, col := range t.Columns {
		values[col] = cell.NewEmpty()
	}
	for name, v := range row {
		col, ok := byLower[strings.ToLower(strings.TrimSpace(name))]
		if !ok {
			return nil, nil, fmt.Errorf("engine: table %q has no column %q", t.Name, name)
		}
		cell.AssertStoredValid(v)
		values[col] = v
		provided[strings.ToLower(col)] = true
	}
	return values, provided, nil
}

func tableRowValuesLocked(t Table, row uint32, cellAt func(cell.Coord) cell.CellValue) map[string]cell.CellValue {
	values := make(map[string]cell.CellValue, len(t.Columns))
	for i, col := range t.Columns {
		values[col] = cellAt(cell.MakeCoord(t.Sheet, row, t.C1+uint32(i)))
	}
	return values
}

func checkCalculatedColumnValues(t Table, provided map[string]bool) error {
	for _, col := range t.Columns {
		if _, _, isCalc := tableCalculatedFormula(t, col); isCalc && provided[strings.ToLower(col)] {
			return fmt.Errorf("engine: table %q column %q is a calculated column", t.Name, col)
		}
	}
	return nil
}

func sortedRelationshipsForTable(rels map[string]Relationship, tableName string) []Relationship {
	var out []Relationship
	for _, rel := range rels {
		if strings.EqualFold(rel.FromTable, tableName) {
			out = append(out, rel.clone())
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func validateTableRowConstraints(t Table, row uint32, exists bool, values map[string]cell.CellValue, provided map[string]bool, cat *relationalCatalog) error {
	resolve := cat.resolve
	for _, col := range t.Columns {
		v := values[col]
		if tableColumnRequired(t, col) && tableCellBlank(v, resolve) {
			return fmt.Errorf("engine: table %q column %q is required", t.Name, col)
		}
		ct := tableColumnType(t, col)
		if ct != TableColumnAny && !tableCellBlank(v, resolve) && !tableCellMatchesType(v, ct) {
			return fmt.Errorf("engine: table %q column %q expects %s value", t.Name, col, tableColumnTypeLabel(ct))
		}
	}
	if t.PrimaryKey != "" {
		pkVal := values[t.PrimaryKey]
		if tableCellBlank(pkVal, resolve) {
			return fmt.Errorf("engine: table %q primary key %q must not be blank", t.Name, t.PrimaryKey)
		}
		pkKey, ok := relationalKeyOf(pkVal, resolve)
		if !ok {
			return fmt.Errorf("engine: table %q primary key %q has an unsupported value", t.Name, t.PrimaryKey)
		}
		if start, end, hasData := tableDataBounds(t); hasData {
			for r := start; r <= end; r++ {
				if exists && r == row {
					continue
				}
				other := tableRowValuesLocked(t, r, cat.cellAt)
				nextKey, ok := relationalKeyOf(other[t.PrimaryKey], resolve)
				if ok && nextKey == pkKey {
					return fmt.Errorf("engine: table %q primary key %q duplicate value at row %d", t.Name, t.PrimaryKey, r)
				}
			}
		}
	}
	for _, rel := range sortedRelationshipsForTable(relColsOfCatalog(cat), t.Name) {
		if provided != nil && !provided[strings.ToLower(rel.FromColumn)] {
			continue
		}
		v := values[rel.FromColumn]
		if tableCellBlank(v, resolve) {
			continue
		}
		if _, ok := relationalKeyOf(v, resolve); !ok {
			return fmt.Errorf("engine: relationship %q source key in %s.%s is invalid", rel.Name, rel.FromTable, rel.FromColumn)
		}
		got, err := relatedValueCatalog(cat, rel, v, rel.ToColumn)
		if err != nil {
			return err
		}
		if got.Type == cell.TypeError && got.Err == cell.ErrNA {
			return fmt.Errorf("engine: relationship %q: value in %s.%s was not found in %s.%s",
				rel.Name, rel.FromTable, rel.FromColumn, rel.ToTable, rel.ToColumn)
		}
	}
	return nil
}

// relColsOfCatalog returns the relationships visible to a relational catalog.
// The catalog stores only lookup callbacks, so the live/snapshot wrappers are
// resolved through the package-level relation lookup used by the helper.
func relColsOfCatalog(cat *relationalCatalog) map[string]Relationship {
	if cat == nil {
		return nil
	}
	return cat.relationships
}

func validateTableIssues(t Table, cellAt func(cell.Coord) cell.CellValue, resolve cell.StringResolver) []TableIssue {
	issues := make([]TableIssue, 0)
	start, end, hasData := tableDataBounds(t)
	if !hasData {
		return issues
	}
	pkSeen := make(map[string]uint32)
	for r := start; r <= end; r++ {
		values := tableRowValuesLocked(t, r, cellAt)
		for _, col := range t.Columns {
			v := values[col]
			if tableColumnRequired(t, col) && tableCellBlank(v, resolve) {
				issues = append(issues, TableIssue{Sheet: t.Sheet, Row: r, Column: col, Message: "required value is blank"})
			}
			ct := tableColumnType(t, col)
			if ct != TableColumnAny && !tableCellBlank(v, resolve) && !tableCellMatchesType(v, ct) {
				issues = append(issues, TableIssue{
					Sheet: t.Sheet, Row: r, Column: col,
					Message: fmt.Sprintf("expected %s value", tableColumnTypeLabel(ct)),
				})
			}
		}
		if t.PrimaryKey != "" {
			pkVal := values[t.PrimaryKey]
			if tableCellBlank(pkVal, resolve) {
				issues = append(issues, TableIssue{Sheet: t.Sheet, Row: r, Column: t.PrimaryKey, Message: "primary key is blank"})
				continue
			}
			key, ok := relationalKeyOf(pkVal, resolve)
			if !ok {
				issues = append(issues, TableIssue{Sheet: t.Sheet, Row: r, Column: t.PrimaryKey, Message: "primary key has an unsupported value"})
				continue
			}
			if first, dup := pkSeen[key]; dup {
				issues = append(issues, TableIssue{
					Sheet: t.Sheet, Row: r, Column: t.PrimaryKey,
					Message: fmt.Sprintf("duplicate primary key (first seen at row %d)", first),
				})
			} else {
				pkSeen[key] = r
			}
		}
	}
	return issues
}

// ValidateTable checks a defined table's primary key, required columns, and
// column-type constraints and returns issues in row-major order.
func (wb *Workbook) ValidateTable(name string) ([]TableIssue, error) {
	_, key, err := normalizeTableName(name)
	if err != nil {
		return nil, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	t, ok := wb.tables[key]
	if !ok {
		return nil, fmt.Errorf("engine: table %q does not exist", name)
	}
	return validateTableIssues(t, func(c cell.Coord) cell.CellValue { return wb.cellLocked(c) }, wb.in.Get), nil
}

// ValidateTable checks a table's constraints against a snapshot.
func (s *Snapshot) ValidateTable(name string) ([]TableIssue, error) {
	t, ok := s.Table(name)
	if !ok {
		return nil, fmt.Errorf("engine: table %q does not exist", name)
	}
	return validateTableIssues(t, s.CellAt, s.In.Get), nil
}

// ValidateTableRelationships validates every relationship whose FromTable is
// name and combines their issues in deterministic order.
func (wb *Workbook) ValidateTableRelationships(name string) ([]RelationshipIssue, error) {
	_, key, err := normalizeTableName(name)
	if err != nil {
		return nil, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	t, ok := wb.tables[key]
	if !ok {
		return nil, fmt.Errorf("engine: table %q does not exist", name)
	}
	cat := wb.relationalCatalogLocked()
	rels := sortedRelationshipsForTable(wb.relationships, t.Name)
	issues := make([]RelationshipIssue, 0)
	for _, rel := range rels {
		relIssues, err := validateRelationshipCatalog(cat, rel)
		if err != nil {
			return nil, err
		}
		issues = append(issues, relIssues...)
	}
	sortRelationIssues(issues)
	return issues, nil
}

// ValidateTableRelationships validates relationships for a table on a snapshot.
func (s *Snapshot) ValidateTableRelationships(name string) ([]RelationshipIssue, error) {
	t, ok := s.Table(name)
	if !ok {
		return nil, fmt.Errorf("engine: table %q does not exist", name)
	}
	rels := make(map[string]Relationship, len(s.Relationships))
	for _, rel := range s.Relationships {
		rels[strings.ToLower(rel.Name)] = rel.clone()
	}
	cat := s.relationalCatalog()
	issues := make([]RelationshipIssue, 0)
	for _, rel := range sortedRelationshipsForTable(rels, t.Name) {
		relIssues, err := validateRelationshipCatalog(cat, rel)
		if err != nil {
			return nil, err
		}
		issues = append(issues, relIssues...)
	}
	sortRelationIssues(issues)
	return issues, nil
}

// AppendTableRow appends a row to a defined table and returns its absolute
// sheet row. Tables without totals rows expand by one row (the row below the
// table must be empty within the table columns); tables with a totals row
// insert the new row before the totals row. Schema constraints and
// relationship foreign keys are enforced.
func (wb *Workbook) AppendTableRow(tableName string, row TableRow) (uint32, error) {
	_, key, err := normalizeTableName(tableName)
	if err != nil {
		return 0, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	t, ok := wb.tables[key]
	if !ok {
		return 0, fmt.Errorf("engine: table %q does not exist", tableName)
	}
	values, provided, err := canonicalizeTableRow(t, row)
	if err != nil {
		return 0, err
	}
	if err := checkCalculatedColumnValues(t, provided); err != nil {
		return 0, err
	}
	var targetRow uint32
	insertRow := false
	if t.TotalsRows > 0 {
		dataStart, dataEnd, hasData := tableDataBounds(t)
		if !hasData {
			targetRow = dataStart
		} else {
			targetRow = dataEnd + 1
		}
		insertRow = true
	} else {
		if t.R2+1 >= cell.MaxRows {
			return 0, fmt.Errorf("engine: table %q cannot grow beyond sheet bounds", t.Name)
		}
		targetRow = t.R2 + 1
		for c := t.C1; c <= t.C2; c++ {
			coord := cell.MakeCoord(t.Sheet, targetRow, c)
			v := wb.cellLocked(coord)
			_, hasF := wb.formulas[coord]
			_, hasO := wb.opaqueFormulas[coord]
			_, hasS := wb.cellStyles[coord]
			_, hasR := wb.richText[coord]
			if v.Type != cell.TypeEmpty || hasF || hasO || hasS || hasR {
				return 0, fmt.Errorf("engine: row %d below table %q is not empty", targetRow, t.Name)
			}
		}
	}
	if targetRow >= cell.MaxRows {
		return 0, fmt.Errorf("engine: table %q row out of bounds", t.Name)
	}
	if err := wb.checkRangeEditableLocked(t.Sheet, targetRow, t.C1, targetRow, t.C2); err != nil {
		return 0, err
	}
	if err := wb.checkDestinationGhosts(t.Sheet, targetRow, t.C1, 1, t.C2-t.C1+1); err != nil {
		return 0, err
	}
	cat := wb.relationalCatalogLocked()
	if err := validateTableRowConstraints(t, targetRow, false, values, nil, cat); err != nil {
		return 0, err
	}
	type pendingValidation struct {
		coord  cell.Coord
		issues []DataValidationIssue
	}
	var pending []pendingValidation
	if wb.validationMode != DataValidationModeOff {
		for i, col := range t.Columns {
			if !provided[strings.ToLower(col)] {
				continue
			}
			coord := cell.MakeCoord(t.Sheet, targetRow, t.C1+uint32(i))
			issues, verr := wb.validationIssuesForWriteLocked(coord, values[col])
			if verr != nil {
				return 0, verr
			}
			if wb.validationMode == DataValidationModeAnnotate {
				pending = append(pending, pendingValidation{coord: coord, issues: issues})
			}
		}
	}
	pre := wb.beginFullEditLocked()
	if insertRow {
		wasUndo := wb.undoEnabled
		wb.undoEnabled = false
		err := wb.reshapeLocked("InsertRows", t.Sheet, formula.AxisRow, targetRow, 1, true)
		wb.undoEnabled = wasUndo
		if err != nil {
			if pre != nil {
				wb.restoreStateLocked(pre)
			}
			return 0, err
		}
		t = wb.tables[key]
	} else {
		t.R2 = targetRow
		wb.tables[key] = t
		wb.invalidateGraphLocked()
		wb.markAllDirtyLocked()
	}
	dataStart := t.R1 + t.HeaderRows
	resolver := wb.sheetResolverLocked()
	for i, col := range t.Columns {
		coord := cell.MakeCoord(t.Sheet, targetRow, t.C1+uint32(i))
		if formulaText, _, ok := tableCalculatedFormula(t, col); ok {
			rowFormula := formulaText
			if targetRow >= dataStart {
				if shifted, serr := formula.ShiftFormula(formulaText, t.Sheet, resolver, int(targetRow)-int(dataStart), 0); serr == nil {
					rowFormula = shifted
				}
			}
			if err := wb.setFormulaLocked(coord, rowFormula); err != nil {
				if pre != nil {
					wb.restoreStateLocked(pre)
				}
				return 0, fmt.Errorf("engine: table %q calculated column %q: %w", t.Name, col, err)
			}
			continue
		}
		v := values[col]
		if v.Type == cell.TypeEmpty {
			continue
		}
		wb.setValueLocked(coord, v)
	}
	for _, p := range pending {
		wb.applyValidationIssuesLocked(p.coord, p.issues)
	}
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("AppendTableRow", pre)
	return targetRow, nil
}

// UpdateTableRow updates cells of one existing table data row. Unspecified
// columns keep their current values; the resulting row must satisfy table
// constraints and relationship references for updated columns.
func (wb *Workbook) UpdateTableRow(tableName string, sheetRow uint32, row TableRow) error {
	_, key, err := normalizeTableName(tableName)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	t, ok := wb.tables[key]
	if !ok {
		return fmt.Errorf("engine: table %q does not exist", tableName)
	}
	start, end, hasData := tableDataBounds(t)
	if !hasData || sheetRow < start || sheetRow > end {
		return fmt.Errorf("engine: row %d is not a data row of table %q", sheetRow, t.Name)
	}
	providedValues, provided, err := canonicalizeTableRow(t, row)
	if err != nil {
		return err
	}
	if err := checkCalculatedColumnValues(t, provided); err != nil {
		return err
	}
	cat := wb.relationalCatalogLocked()
	values := tableRowValuesLocked(t, sheetRow, cat.cellAt)
	for col, v := range providedValues {
		if provided[strings.ToLower(col)] {
			values[col] = v
		}
	}
	if err := wb.checkRangeEditableLocked(t.Sheet, sheetRow, t.C1, sheetRow, t.C2); err != nil {
		return err
	}
	if err := validateTableRowConstraints(t, sheetRow, true, values, provided, cat); err != nil {
		return err
	}
	type pendingValidation struct {
		coord  cell.Coord
		issues []DataValidationIssue
	}
	var pending []pendingValidation
	if wb.validationMode != DataValidationModeOff {
		for i, col := range t.Columns {
			if !provided[strings.ToLower(col)] {
				continue
			}
			coord := cell.MakeCoord(t.Sheet, sheetRow, t.C1+uint32(i))
			issues, verr := wb.validationIssuesForWriteLocked(coord, values[col])
			if verr != nil {
				return verr
			}
			if wb.validationMode == DataValidationModeAnnotate {
				pending = append(pending, pendingValidation{coord: coord, issues: issues})
			}
		}
	}
	pre := wb.beginFullEditLocked()
	for i, col := range t.Columns {
		if !provided[strings.ToLower(col)] {
			continue
		}
		wb.setValueLocked(cell.MakeCoord(t.Sheet, sheetRow, t.C1+uint32(i)), values[col])
	}
	for _, p := range pending {
		wb.applyValidationIssuesLocked(p.coord, p.issues)
	}
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("UpdateTableRow", pre)
	return nil
}

// DeleteTableRow deletes a data row from a defined table and shifts following
// rows up, shrinking the table range and rewriting formula references.
func (wb *Workbook) DeleteTableRow(tableName string, sheetRow uint32) error {
	_, key, err := normalizeTableName(tableName)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	t, ok := wb.tables[key]
	if !ok {
		return fmt.Errorf("engine: table %q does not exist", tableName)
	}
	start, end, hasData := tableDataBounds(t)
	if !hasData || sheetRow < start || sheetRow > end {
		return fmt.Errorf("engine: row %d is not a data row of table %q", sheetRow, t.Name)
	}
	if err := wb.checkRangeEditableLocked(t.Sheet, sheetRow, t.C1, sheetRow, t.C2); err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	wasUndo := wb.undoEnabled
	wb.undoEnabled = false
	err = wb.reshapeLocked("DeleteRows", t.Sheet, formula.AxisRow, sheetRow, 1, false)
	wb.undoEnabled = wasUndo
	if err != nil {
		if pre != nil {
			wb.restoreStateLocked(pre)
		}
		return err
	}
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteTableRow", pre)
	return nil
}

// TableRowValues returns the current cell values of a table data row keyed by
// canonical column name.
func (wb *Workbook) TableRowValues(tableName string, sheetRow uint32) (TableRow, error) {
	_, key, err := normalizeTableName(tableName)
	if err != nil {
		return nil, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	t, ok := wb.tables[key]
	if !ok {
		return nil, fmt.Errorf("engine: table %q does not exist", tableName)
	}
	start, end, hasData := tableDataBounds(t)
	if !hasData || sheetRow < start || sheetRow > end {
		return nil, fmt.Errorf("engine: row %d is not a data row of table %q", sheetRow, t.Name)
	}
	values := tableRowValuesLocked(t, sheetRow, func(c cell.Coord) cell.CellValue { return wb.cellLocked(c) })
	out := make(TableRow, len(values))
	for col, v := range values {
		out[col] = v
	}
	return out, nil
}
