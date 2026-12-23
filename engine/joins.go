package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// JoinType selects how unmatched rows are handled in a table join.
type JoinType string

const (
	JoinInner JoinType = "inner"
	JoinLeft  JoinType = "left"
	JoinRight JoinType = "right"
	JoinFull  JoinType = "full"
)

// JoinColumn selects one output column from a join input.
type JoinColumn struct {
	Column string // qualified or unambiguous field name
	As     string // optional output name
}

// JoinSpec defines a two-input join. Left and Right name either a defined table
// or a previously saved join, so joins can be chained into multi-table joins.
type JoinSpec struct {
	Name       string
	Left       string
	Right      string
	LeftAlias  string
	RightAlias string
	LeftKey    []string
	RightKey   []string
	Type       JoinType
	Columns    []JoinColumn
}

func (j JoinSpec) clone() JoinSpec {
	out := j
	out.LeftKey = cloneStringSlice(j.LeftKey)
	out.RightKey = cloneStringSlice(j.RightKey)
	if j.Columns != nil {
		out.Columns = append([]JoinColumn(nil), j.Columns...)
	}
	return out
}

// JoinResult is an evaluated join or table dataset.
type JoinResult struct {
	Name    string
	Fields  []string
	Records []PivotRecord
}

func normalizeJoinSpecLocked(spec JoinSpec) (JoinSpec, string, string, error) {
	display, key, err := normalizeRelationalName("join", spec.Name)
	if err != nil {
		return JoinSpec{}, "", "", err
	}
	spec.Name = display
	joinType, err := normalizeJoinType(spec.Type)
	if err != nil {
		return JoinSpec{}, "", "", err
	}
	spec.Type = joinType
	spec.Left = strings.TrimSpace(spec.Left)
	spec.Right = strings.TrimSpace(spec.Right)
	spec.LeftAlias = strings.TrimSpace(spec.LeftAlias)
	spec.RightAlias = strings.TrimSpace(spec.RightAlias)
	if spec.Left == "" || spec.Right == "" {
		return JoinSpec{}, "", "", fmt.Errorf("engine: join %q requires Left and Right sources", display)
	}
	if len(spec.LeftKey) == 0 || len(spec.RightKey) == 0 {
		return JoinSpec{}, "", "", fmt.Errorf("engine: join %q requires LeftKey and RightKey", display)
	}
	if len(spec.LeftKey) != len(spec.RightKey) {
		return JoinSpec{}, "", "", fmt.Errorf("engine: join %q LeftKey and RightKey have different lengths", display)
	}
	for i := range spec.LeftKey {
		spec.LeftKey[i] = strings.TrimSpace(spec.LeftKey[i])
		spec.RightKey[i] = strings.TrimSpace(spec.RightKey[i])
		if spec.LeftKey[i] == "" || spec.RightKey[i] == "" {
			return JoinSpec{}, "", "", fmt.Errorf("engine: join %q has an empty key column", display)
		}
	}
	for i := range spec.Columns {
		spec.Columns[i].Column = strings.TrimSpace(spec.Columns[i].Column)
		spec.Columns[i].As = strings.TrimSpace(spec.Columns[i].As)
		if spec.Columns[i].Column == "" {
			return JoinSpec{}, "", "", fmt.Errorf("engine: join %q column %d requires Column", display, i+1)
		}
	}
	return spec, display, key, nil
}

// SetJoin defines or replaces a named join. Inputs may be tables or other
// saved joins; cycles are rejected.
func (wb *Workbook) SetJoin(spec JoinSpec) error {
	spec, _, key, err := normalizeJoinSpecLocked(spec)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, exists := wb.tables[key]; exists {
		return fmt.Errorf("engine: join name %q conflicts with an existing table", spec.Name)
	}
	cat := wb.relationalCatalogLocked()
	if _, err := cat.resolveJoin(spec, map[string]bool{key: true}); err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	if wb.joins == nil {
		wb.joins = make(map[string]JoinSpec)
	}
	wb.joins[key] = spec.clone()
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetJoin", pre)
	return nil
}

// DeleteJoin removes a saved join by case-insensitive name.
func (wb *Workbook) DeleteJoin(name string) bool {
	_, key, err := normalizeRelationalName("join", name)
	if err != nil {
		return false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.joins[key]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.joins, key)
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteJoin", pre)
	return true
}

// Join returns a saved join by case-insensitive name.
func (wb *Workbook) Join(name string) (JoinSpec, bool) {
	_, key, err := normalizeRelationalName("join", name)
	if err != nil {
		return JoinSpec{}, false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	js, ok := wb.joins[key]
	if !ok {
		return JoinSpec{}, false
	}
	return js.clone(), true
}

// Joins returns all saved joins sorted by case-insensitive name.
func (wb *Workbook) Joins() []JoinSpec {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.joinsListLocked()
}

// SetMaxJoinRows sets the maximum number of output rows a single join
// evaluation may produce. Non-positive values restore DefaultMaxJoinRows
// (1,048,576). Evaluations that would exceed the cap fail with an error
// wrapping ErrJoinRowLimit. The setting is undoable and persists in .calcbin.
func (wb *Workbook) SetMaxJoinRows(limit int) {
	if limit <= 0 {
		limit = 0
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if wb.maxJoinRows == limit {
		return
	}
	pre := wb.beginFullEditLocked()
	wb.maxJoinRows = limit
	wb.publishLocked()
	wb.commitFullEditLocked("SetMaxJoinRows", pre)
}

// MaxJoinRows returns the effective maximum output rows per join evaluation
// (DefaultMaxJoinRows when no custom limit is configured).
func (wb *Workbook) MaxJoinRows() int {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.joinRowLimitLocked()
}

func (wb *Workbook) joinsListLocked() []JoinSpec {
	if len(wb.joins) == 0 {
		return nil
	}
	out := make([]JoinSpec, 0, len(wb.joins))
	for _, js := range wb.joins {
		out = append(out, js.clone())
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

// Join looks up a saved join on a snapshot.
func (s *Snapshot) Join(name string) (JoinSpec, bool) {
	_, key, err := normalizeRelationalName("join", name)
	if err != nil {
		return JoinSpec{}, false
	}
	for _, js := range s.Joins {
		if strings.ToLower(js.Name) == key {
			return js.clone(), true
		}
	}
	return JoinSpec{}, false
}

// EvaluateJoin evaluates a saved join and returns its fields and rows.
func (wb *Workbook) EvaluateJoin(name string) (JoinResult, error) {
	_, key, err := normalizeRelationalName("join", name)
	if err != nil {
		return JoinResult{}, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.joins[key]; !ok {
		return JoinResult{}, fmt.Errorf("engine: join %q does not exist", name)
	}
	cat := wb.relationalCatalogLocked()
	res, err := cat.evaluateJoinByName(name, map[string]bool{})
	if err != nil {
		return JoinResult{}, err
	}
	res.Name = wb.joins[key].Name
	return res, nil
}

// EvaluateJoinSpec evaluates an ad-hoc join without saving it.
func (wb *Workbook) EvaluateJoinSpec(spec JoinSpec) (JoinResult, error) {
	spec, display, _, err := normalizeJoinSpecLocked(spec)
	if err != nil {
		return JoinResult{}, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	cat := wb.relationalCatalogLocked()
	res, err := cat.evaluateJoinSpec(spec, map[string]bool{})
	if err != nil {
		return JoinResult{}, err
	}
	res.Name = display
	return res, nil
}

// EvaluateJoin evaluates a saved join against a snapshot.
func (s *Snapshot) EvaluateJoin(name string) (JoinResult, error) {
	js, ok := s.Join(name)
	if !ok {
		return JoinResult{}, fmt.Errorf("engine: join %q does not exist", name)
	}
	cat := s.relationalCatalog()
	res, err := cat.evaluateJoinSpec(js, map[string]bool{})
	if err != nil {
		return JoinResult{}, err
	}
	res.Name = js.Name
	return res, nil
}

// EvaluateJoinSpec evaluates an ad-hoc join against a snapshot.
func (s *Snapshot) EvaluateJoinSpec(spec JoinSpec) (JoinResult, error) {
	spec, display, _, err := normalizeJoinSpecLocked(spec)
	if err != nil {
		return JoinResult{}, err
	}
	cat := s.relationalCatalog()
	res, err := cat.evaluateJoinSpec(spec, map[string]bool{})
	if err != nil {
		return JoinResult{}, err
	}
	res.Name = display
	return res, nil
}

// EvaluateJoinSource evaluates a saved join or defined table as a dataset. Base
// tables expose table-qualified fields.
func (wb *Workbook) EvaluateJoinSource(name string) (JoinResult, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.relationalCatalogLocked().evaluateSource(name, map[string]bool{})
}

// EvaluateJoinSource evaluates a saved join or defined table on a snapshot.
func (s *Snapshot) EvaluateJoinSource(name string) (JoinResult, error) {
	return s.relationalCatalog().evaluateSource(name, map[string]bool{})
}

var _ = cell.NewEmpty
