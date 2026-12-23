package engine

import (
	"fmt"
	"sort"
	"strings"
)

// SortCondition is one OOXML sortCondition key inside a SortState.
type SortCondition struct {
	R1, C1, R2, C2 uint32
	Descending     bool
}

// SortState mirrors a worksheet or table OOXML sortState element. Table is
// empty for worksheet-level sort states; otherwise it names the owning table.
type SortState struct {
	Sheet          uint16
	Table          string
	R1, C1, R2, C2 uint32
	CaseSensitive  bool
	Conditions     []SortCondition
}

func (ss SortState) clone() SortState {
	out := ss
	out.Conditions = append([]SortCondition(nil), ss.Conditions...)
	return out
}

type sortStateKey struct {
	sheet uint16
	table string
}

func sortStateKeyFor(sheet uint16, table string) sortStateKey {
	return sortStateKey{sheet: sheet, table: strings.ToLower(strings.TrimSpace(table))}
}

func cloneSortStates(in map[sortStateKey]SortState) map[sortStateKey]SortState {
	if len(in) == 0 {
		return nil
	}
	out := make(map[sortStateKey]SortState, len(in))
	for k, v := range in {
		out[k] = v.clone()
	}
	return out
}

func (wb *Workbook) normalizeSortStateLocked(ss SortState) (SortState, error) {
	if int(ss.Sheet) >= len(wb.sheets) {
		return SortState{}, fmt.Errorf("engine: sheet %d does not exist", ss.Sheet)
	}
	out := ss.clone()
	out.Table = strings.TrimSpace(out.Table)
	if out.Table != "" {
		_, key, err := normalizeTableName(out.Table)
		if err != nil {
			return SortState{}, err
		}
		t, ok := wb.tables[key]
		if !ok {
			return SortState{}, fmt.Errorf("engine: table %q does not exist", out.Table)
		}
		if t.Sheet != out.Sheet {
			return SortState{}, fmt.Errorf("engine: table %q is not on sheet %d", out.Table, out.Sheet)
		}
		out.Table = t.Name
		if out.R1 == 0 && out.C1 == 0 && out.R2 == 0 && out.C2 == 0 {
			out.R1, out.C1, out.R2, out.C2 = t.R1, t.C1, t.R2, t.C2
		}
	}
	r1, c1, r2, c2, err := normalizeRect(out.R1, out.C1, out.R2, out.C2)
	if err != nil {
		return SortState{}, fmt.Errorf("engine: sort state: %w", err)
	}
	out.R1, out.C1, out.R2, out.C2 = r1, c1, r2, c2
	for i := range out.Conditions {
		cond := &out.Conditions[i]
		cr1, cc1, cr2, cc2, err := normalizeRect(cond.R1, cond.C1, cond.R2, cond.C2)
		if err != nil {
			return SortState{}, fmt.Errorf("engine: sort condition %d: %w", i+1, err)
		}
		if cr1 < out.R1 || cr2 > out.R2 || cc1 < out.C1 || cc2 > out.C2 {
			return SortState{}, fmt.Errorf("engine: sort condition %d is outside the sort range", i+1)
		}
		cond.R1, cond.C1, cond.R2, cond.C2 = cr1, cc1, cr2, cc2
	}
	return out, nil
}

// SetSortState stores or replaces a worksheet/table sort state.
func (wb *Workbook) SetSortState(ss SortState) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	norm, err := wb.normalizeSortStateLocked(ss)
	if err != nil {
		return err
	}
	key := sortStateKeyFor(norm.Sheet, norm.Table)
	pre := wb.beginFullEditLocked()
	if wb.sortStates == nil {
		wb.sortStates = make(map[sortStateKey]SortState)
	}
	wb.sortStates[key] = norm
	wb.publishLocked()
	wb.commitFullEditLocked("SetSortState", pre)
	return nil
}

// DeleteSortState removes the worksheet (table "") or named table sort state.
func (wb *Workbook) DeleteSortState(sheet uint16, table string) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	key := sortStateKeyFor(sheet, table)
	if _, ok := wb.sortStates[key]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.sortStates, key)
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteSortState", pre)
	return true
}

// ApplySortState materializes a stored worksheet ("") or table sort state by
// sorting its range through SortRange. Loading and setting sort states
// preserve stored cell order (matching Excel); this explicit operation applies
// the stored conditions instead. A header row is inferred when every condition
// starts below the sort range's first row.
func (wb *Workbook) ApplySortState(sheet uint16, table string) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	ss, ok := wb.sortStates[sortStateKeyFor(sheet, table)]
	if !ok {
		return fmt.Errorf("engine: sort state for sheet %d table %q does not exist", sheet, strings.TrimSpace(table))
	}
	if len(ss.Conditions) == 0 {
		return fmt.Errorf("engine: sort state has no conditions")
	}
	opts := SortOptions{MatchCase: ss.CaseSensitive, HasHeader: true}
	for i, cond := range ss.Conditions {
		if cond.C1 != cond.C2 {
			return fmt.Errorf("engine: sort condition %d must reference a single column", i+1)
		}
		if cond.C1 < ss.C1 || cond.C1 > ss.C2 {
			return fmt.Errorf("engine: sort condition %d is outside the sort range", i+1)
		}
		opts.Keys = append(opts.Keys, SortKey{Col: cond.C1 - ss.C1, Descending: cond.Descending})
		if cond.R1 <= ss.R1 {
			opts.HasHeader = false
		}
	}
	return wb.sortRangeLocked(ss.Sheet, ss.R1, ss.C1, ss.R2, ss.C2, opts)
}

// SortState returns a copy of a worksheet or table sort state.
func (wb *Workbook) SortState(sheet uint16, table string) (SortState, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	ss, ok := wb.sortStates[sortStateKeyFor(sheet, table)]
	if !ok {
		return SortState{}, false
	}
	return ss.clone(), true
}

// SortStates returns all sort states sorted by sheet and table name.
func (wb *Workbook) SortStates() []SortState {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.sortStatesListLocked()
}

func (wb *Workbook) sortStatesListLocked() []SortState {
	out := make([]SortState, 0, len(wb.sortStates))
	for _, ss := range wb.sortStates {
		out = append(out, ss.clone())
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sheet != out[j].Sheet {
			return out[i].Sheet < out[j].Sheet
		}
		li, lj := strings.ToLower(out[i].Table), strings.ToLower(out[j].Table)
		if li != lj {
			return li < lj
		}
		return out[i].Table < out[j].Table
	})
	return out
}

// SortState returns a copy of a worksheet or table sort state from the
// snapshot.
func (s *Snapshot) SortState(sheet uint16, table string) (SortState, bool) {
	key := sortStateKeyFor(sheet, table)
	for _, ss := range s.SortStates {
		if sortStateKeyFor(ss.Sheet, ss.Table) == key {
			return ss.clone(), true
		}
	}
	return SortState{}, false
}
