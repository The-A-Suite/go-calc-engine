package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// RelationshipCardinality describes the key multiplicity from FromTable to
// ToTable.
type RelationshipCardinality string

const (
	RelationshipManyToOne  RelationshipCardinality = "manyToOne"
	RelationshipOneToOne   RelationshipCardinality = "oneToOne"
	RelationshipOneToMany  RelationshipCardinality = "oneToMany"
	RelationshipManyToMany RelationshipCardinality = "manyToMany"
)

// Relationship links a column in one defined table to a column in another.
// FromTable is the referencing (child) table; ToTable is the referenced table.
type Relationship struct {
	Name        string
	FromTable   string
	FromColumn  string
	ToTable     string
	ToColumn    string
	Cardinality RelationshipCardinality
}

func (r Relationship) clone() Relationship { return r }

// RelationshipIssue reports one referential-integrity problem found by
// ValidateRelationship.
type RelationshipIssue struct {
	Sheet   uint16
	Row     uint32
	Key     cell.CellValue
	Message string
}

func normalizeRelationshipCardinality(c RelationshipCardinality) (RelationshipCardinality, error) {
	s := strings.ToLower(strings.TrimSpace(string(c)))
	s = strings.NewReplacer("_", "", "-", "", " ", "").Replace(s)
	switch s {
	case "", "manytoone":
		return RelationshipManyToOne, nil
	case "onetoone":
		return RelationshipOneToOne, nil
	case "onetomany":
		return RelationshipOneToMany, nil
	case "manytomany":
		return RelationshipManyToMany, nil
	default:
		return "", fmt.Errorf("engine: invalid relationship cardinality %q", c)
	}
}

func tableColumnDisplay(t Table, column string) (string, bool) {
	want := strings.ToLower(strings.TrimSpace(column))
	if want == "" {
		return "", false
	}
	for _, col := range t.Columns {
		if strings.ToLower(col) == want {
			return col, true
		}
	}
	return "", false
}

// SetRelationship defines or replaces a relationship between two defined
// tables. Both tables and columns must exist.
func (wb *Workbook) SetRelationship(rel Relationship) error {
	card, err := normalizeRelationshipCardinality(rel.Cardinality)
	if err != nil {
		return err
	}
	rel.Cardinality = card
	fromDisplay, _, err := normalizeTableName(rel.FromTable)
	if err != nil {
		return fmt.Errorf("engine: relationship FromTable: %w", err)
	}
	toDisplay, _, err := normalizeTableName(rel.ToTable)
	if err != nil {
		return fmt.Errorf("engine: relationship ToTable: %w", err)
	}
	rel.FromTable = fromDisplay
	rel.ToTable = toDisplay
	wb.mu.Lock()
	defer wb.mu.Unlock()
	fromTable, ok := wb.tableLocked(rel.FromTable)
	if !ok {
		return fmt.Errorf("engine: relationship FromTable %q does not exist", rel.FromTable)
	}
	toTable, ok := wb.tableLocked(rel.ToTable)
	if !ok {
		return fmt.Errorf("engine: relationship ToTable %q does not exist", rel.ToTable)
	}
	fromCol, ok := tableColumnDisplay(fromTable, rel.FromColumn)
	if !ok {
		return fmt.Errorf("engine: relationship FromColumn %q not found in table %q", rel.FromColumn, fromTable.Name)
	}
	toCol, ok := tableColumnDisplay(toTable, rel.ToColumn)
	if !ok {
		return fmt.Errorf("engine: relationship ToColumn %q not found in table %q", rel.ToColumn, toTable.Name)
	}
	rel.FromTable = fromTable.Name
	rel.FromColumn = fromCol
	rel.ToTable = toTable.Name
	rel.ToColumn = toCol
	name := strings.TrimSpace(rel.Name)
	if name == "" {
		name = fromTable.Name + "_" + toTable.Name
	}
	display, key, err := normalizeRelationalName("relationship", name)
	if err != nil {
		return err
	}
	rel.Name = display
	pre := wb.beginFullEditLocked()
	if wb.relationships == nil {
		wb.relationships = make(map[string]Relationship)
	}
	wb.relationships[key] = rel.clone()
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetRelationship", pre)
	return nil
}

// DeleteRelationship removes a relationship by case-insensitive name.
func (wb *Workbook) DeleteRelationship(name string) bool {
	_, key, err := normalizeRelationalName("relationship", name)
	if err != nil {
		return false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.relationships[key]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.relationships, key)
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteRelationship", pre)
	return true
}

// Relationship returns a relationship by case-insensitive name.
func (wb *Workbook) Relationship(name string) (Relationship, bool) {
	_, key, err := normalizeRelationalName("relationship", name)
	if err != nil {
		return Relationship{}, false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	rel, ok := wb.relationships[key]
	return rel.clone(), ok
}

// Relationships returns all relationships sorted by case-insensitive name.
func (wb *Workbook) Relationships() []Relationship {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.relationshipsListLocked()
}

func (wb *Workbook) relationshipsListLocked() []Relationship {
	if len(wb.relationships) == 0 {
		return nil
	}
	out := make([]Relationship, 0, len(wb.relationships))
	for _, r := range wb.relationships {
		out = append(out, r.clone())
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

// Relationship looks up a relationship on a snapshot.
func (s *Snapshot) Relationship(name string) (Relationship, bool) {
	_, key, err := normalizeRelationalName("relationship", name)
	if err != nil {
		return Relationship{}, false
	}
	for _, r := range s.Relationships {
		if strings.ToLower(r.Name) == key {
			return r.clone(), true
		}
	}
	return Relationship{}, false
}

func relatedValueCatalog(cat *relationalCatalog, rel Relationship, key cell.CellValue, column string) (cell.CellValue, error) {
	toTable, ok := cat.tableByName(rel.ToTable)
	if !ok {
		return cell.CellValue{}, fmt.Errorf("engine: relationship %q target table %q does not exist", rel.Name, rel.ToTable)
	}
	fields, rows := cat.readBaseTableRows(toTable, "")
	toIdx, toFound := -1, false
	retIdx, retFound := -1, false
	for i, f := range fields {
		if strings.EqualFold(f, rel.ToColumn) {
			toIdx, toFound = i, true
		}
		if strings.EqualFold(f, column) {
			retIdx, retFound = i, true
		}
	}
	if !toFound {
		return cell.CellValue{}, fmt.Errorf("engine: relationship %q target column %q does not exist", rel.Name, rel.ToColumn)
	}
	if !retFound {
		return cell.CellValue{}, fmt.Errorf("engine: relationship %q column %q does not exist", rel.Name, column)
	}
	if key.Type == cell.TypeError {
		return key, nil
	}
	if key.Type == cell.TypeEmpty || (key.Type == cell.TypeString && cat.resolve(key.Handle) == "") {
		return cell.NewError(cell.ErrNA), nil
	}
	keyStr, ok := relationalKeyOf(key, cat.resolve)
	if !ok {
		return cell.NewError(cell.ErrNA), nil
	}
	for _, row := range rows {
		v := row.Rec[fields[toIdx]]
		got, ok := relationalKeyOf(v, cat.resolve)
		if ok && got == keyStr {
			return row.Rec[fields[retIdx]], nil
		}
	}
	return cell.NewError(cell.ErrNA), nil
}

// Related performs a relationship lookup: it finds the first matching target
// row (in table row order) whose ToColumn matches key and returns its column.
// A missing or blank key yields #N/A; unknown relationships or columns return a
// Go error. Duplicate target keys are reported by ValidateRelationship rather
// than prevented on edit.
func (wb *Workbook) Related(relationshipName string, key cell.CellValue, column string) (cell.CellValue, error) {
	if key.Type == cell.TypeError {
		return key, nil
	}
	_, relKey, err := normalizeRelationalName("relationship", relationshipName)
	if err != nil {
		return cell.CellValue{}, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	rel, ok := wb.relationships[relKey]
	if !ok {
		return cell.CellValue{}, fmt.Errorf("engine: relationship %q does not exist", relationshipName)
	}
	return relatedValueCatalog(wb.relationalCatalogLocked(), rel, key, column)
}

// Related performs a relationship lookup against a snapshot.
func (s *Snapshot) Related(relationshipName string, key cell.CellValue, column string) (cell.CellValue, error) {
	if key.Type == cell.TypeError {
		return key, nil
	}
	rel, ok := s.Relationship(relationshipName)
	if !ok {
		return cell.CellValue{}, fmt.Errorf("engine: relationship %q does not exist", relationshipName)
	}
	return relatedValueCatalog(s.relationalCatalog(), rel, key, column)
}

func valueSpecToCell(s formula.ValueSpec, in func(string) (uint32, bool)) (cell.CellValue, bool) {
	switch s.Type {
	case cell.TypeNumber:
		return cell.NewNumber(s.Num), true
	case cell.TypeBool:
		return cell.NewBool(s.Bool), true
	case cell.TypeString:
		if s.Text == "" {
			return cell.NewString(0), true
		}
		id, ok := in(s.Text)
		if !ok {
			return cell.NewError(cell.ErrNum), false
		}
		return cell.NewString(id), true
	case cell.TypeError:
		return cell.NewError(s.Err), true
	case cell.TypeEmpty:
		return cell.NewEmpty(), true
	default:
		return cell.NewEmpty(), true
	}
}

// relationshipSource adapts the workbook to formula.RelationshipResolver.
type relationshipSource struct{ wb *Workbook }

func (s relationshipSource) ResolveRelationship(q formula.RelationshipQuery) cell.CellValue {
	_, key, err := normalizeRelationalName("relationship", q.Relationship)
	if err != nil {
		return cell.NewError(cell.ErrRef)
	}
	rel, ok := s.wb.relationships[key]
	if !ok {
		return cell.NewError(cell.ErrRef)
	}
	keyVal, _ := valueSpecToCell(q.Key, s.wb.in.TryIntern)
	if keyVal.Type == cell.TypeError {
		return keyVal
	}
	v, err := relatedValueCatalog(s.wb.relationalCatalogLocked(), rel, keyVal, q.Column)
	if err != nil {
		return cell.NewError(cell.ErrRef)
	}
	return v
}

// snapshotRelationshipResolver adapts a snapshot to formula.RelationshipResolver.
type snapshotRelationshipResolver struct{ s *Snapshot }

func (r snapshotRelationshipResolver) ResolveRelationship(q formula.RelationshipQuery) cell.CellValue {
	rel, ok := r.s.Relationship(q.Relationship)
	if !ok {
		return cell.NewError(cell.ErrRef)
	}
	intern := func(ts string) (uint32, bool) {
		if ts == "" {
			return 0, true
		}
		return r.s.In.TryIntern(ts)
	}
	keyVal, _ := valueSpecToCell(q.Key, intern)
	if keyVal.Type == cell.TypeError {
		return keyVal
	}
	v, err := relatedValueCatalog(r.s.relationalCatalog(), rel, keyVal, q.Column)
	if err != nil {
		return cell.NewError(cell.ErrRef)
	}
	return v
}

// ValidateRelationship checks referential integrity and key uniqueness implied
// by the relationship's cardinality. It reports issues without blocking
// relationship or table edits; duplicate target keys are flagged for
// many-to-one and one-to-one relationships, and duplicate source keys for
// one-to-one and one-to-many relationships.
func (wb *Workbook) ValidateRelationship(name string) ([]RelationshipIssue, error) {
	_, key, err := normalizeRelationalName("relationship", name)
	if err != nil {
		return nil, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	rel, ok := wb.relationships[key]
	if !ok {
		return nil, fmt.Errorf("engine: relationship %q does not exist", name)
	}
	return validateRelationshipCatalog(wb.relationalCatalogLocked(), rel)
}

// ValidateRelationship validates a relationship against a snapshot.
func (s *Snapshot) ValidateRelationship(name string) ([]RelationshipIssue, error) {
	rel, ok := s.Relationship(name)
	if !ok {
		return nil, fmt.Errorf("engine: relationship %q does not exist", name)
	}
	return validateRelationshipCatalog(s.relationalCatalog(), rel)
}

func validateRelationshipCatalog(cat *relationalCatalog, rel Relationship) ([]RelationshipIssue, error) {
	fromTable, ok := cat.tableByName(rel.FromTable)
	if !ok {
		return nil, fmt.Errorf("engine: relationship %q FromTable %q does not exist", rel.Name, rel.FromTable)
	}
	toTable, ok := cat.tableByName(rel.ToTable)
	if !ok {
		return nil, fmt.Errorf("engine: relationship %q ToTable %q does not exist", rel.Name, rel.ToTable)
	}
	fromFields, fromRows := cat.readBaseTableRows(fromTable, "")
	toFields, toRows := cat.readBaseTableRows(toTable, "")
	findCol := func(fields []string, col string) (string, bool) {
		for _, f := range fields {
			if strings.EqualFold(f, col) {
				return f, true
			}
		}
		return "", false
	}
	fromCol, ok := findCol(fromFields, rel.FromColumn)
	if !ok {
		return nil, fmt.Errorf("engine: relationship %q FromColumn %q does not exist", rel.Name, rel.FromColumn)
	}
	toCol, ok := findCol(toFields, rel.ToColumn)
	if !ok {
		return nil, fmt.Errorf("engine: relationship %q ToColumn %q does not exist", rel.Name, rel.ToColumn)
	}
	issues := make([]RelationshipIssue, 0)
	targetKeys := make(map[string][]baseTableRow)
	for _, row := range toRows {
		k, ok := relationalKeyOf(row.Rec[toCol], cat.resolve)
		if ok {
			targetKeys[k] = append(targetKeys[k], row)
		}
	}
	if rel.Cardinality == RelationshipManyToOne || rel.Cardinality == RelationshipOneToOne {
		keys := make([]string, 0, len(targetKeys))
		for k := range targetKeys {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			group := targetKeys[k]
			if len(group) < 2 {
				continue
			}
			for _, row := range group[1:] {
				issues = append(issues, RelationshipIssue{
					Sheet:   toTable.Sheet,
					Row:     row.Row,
					Key:     row.Rec[toCol],
					Message: fmt.Sprintf("duplicate target key in %s.%s", toTable.Name, toCol),
				})
			}
		}
	}
	sourceSeen := make(map[string]uint32)
	requireSourceUnique := rel.Cardinality == RelationshipOneToOne || rel.Cardinality == RelationshipOneToMany
	for _, row := range fromRows {
		v := row.Rec[fromCol]
		if v.Type == cell.TypeEmpty || (v.Type == cell.TypeString && cat.resolve(v.Handle) == "") {
			continue
		}
		k, ok := relationalKeyOf(v, cat.resolve)
		if !ok {
			continue
		}
		if _, exists := targetKeys[k]; !exists {
			issues = append(issues, RelationshipIssue{
				Sheet:   fromTable.Sheet,
				Row:     row.Row,
				Key:     v,
				Message: fmt.Sprintf("missing reference in %s.%s", toTable.Name, toCol),
			})
		}
		if requireSourceUnique {
			if first, dup := sourceSeen[k]; dup {
				issues = append(issues, RelationshipIssue{
					Sheet:   fromTable.Sheet,
					Row:     row.Row,
					Key:     v,
					Message: fmt.Sprintf("duplicate source key (first seen at row %d)", first),
				})
			} else {
				sourceSeen[k] = row.Row
			}
		}
	}
	sortRelationIssues(issues)
	return issues, nil
}
