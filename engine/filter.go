package engine

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// FilterOperator identifies one filter condition's comparison.
type FilterOperator string

const (
	FilterEqual              FilterOperator = "equal"
	FilterNotEqual           FilterOperator = "notEqual"
	FilterContains           FilterOperator = "contains"
	FilterNotContains        FilterOperator = "notContains"
	FilterBeginsWith         FilterOperator = "beginsWith"
	FilterEndsWith           FilterOperator = "endsWith"
	FilterGreaterThan        FilterOperator = "greaterThan"
	FilterGreaterThanOrEqual FilterOperator = "greaterThanOrEqual"
	FilterLessThan           FilterOperator = "lessThan"
	FilterLessThanOrEqual    FilterOperator = "lessThanOrEqual"
	FilterBetween            FilterOperator = "between"
	FilterEmpty              FilterOperator = "isEmpty"
	FilterNotEmpty           FilterOperator = "isNotEmpty"
	FilterCustom             FilterOperator = "custom"
)

// FilterCondition constrains one column of a filtered range.
type FilterCondition struct {
	Column        uint32 // zero-based offset from the range's left edge
	Operator      FilterOperator
	Value         string
	Value2        string
	Formula       string // custom formula, relative to the first data row
	CaseSensitive bool
}

// FilterView is a named saved filter/sort configuration. Table links the view
// to a defined table; otherwise R1..C2 identifies the range directly.
type FilterView struct {
	ID         uint32
	Name       string
	Sheet      uint16
	R1, C1     uint32
	R2, C2     uint32
	Table      string
	HasHeader  bool
	Conditions []FilterCondition
	SortKeys   []SortKey
	MatchCase  bool
}

func (fv FilterView) clone() FilterView {
	out := fv
	out.Conditions = append([]FilterCondition(nil), fv.Conditions...)
	out.SortKeys = append([]SortKey(nil), fv.SortKeys...)
	return out
}

// FilterResult is the evaluated row view for a filter.
type FilterResult struct {
	Sheet      uint16
	HeaderRow  uint32
	HasHeader  bool
	Rows       []uint32 // visible data rows in display order
	HiddenRows []uint32 // hidden data rows in original order
}

func validFilterOperator(op FilterOperator) bool {
	switch op {
	case FilterEqual, FilterNotEqual, FilterContains, FilterNotContains,
		FilterBeginsWith, FilterEndsWith, FilterGreaterThan, FilterGreaterThanOrEqual,
		FilterLessThan, FilterLessThanOrEqual, FilterBetween, FilterEmpty,
		FilterNotEmpty, FilterCustom:
		return true
	}
	return false
}

func (wb *Workbook) nextFilterViewIDLocked() uint32 {
	var max uint32
	for id := range wb.filterViews {
		if id > max {
			max = id
		}
	}
	return max + 1
}

// SetFilterView adds or replaces a filter/filter-view configuration.
func (wb *Workbook) SetFilterView(fv FilterView) (uint32, error) {
	fv.Conditions = append([]FilterCondition(nil), fv.Conditions...)
	fv.SortKeys = append([]SortKey(nil), fv.SortKeys...)
	for i := range fv.Conditions {
		if fv.Conditions[i].Operator == "" {
			fv.Conditions[i].Operator = FilterEqual
		}
		if !validFilterOperator(fv.Conditions[i].Operator) {
			return 0, fmt.Errorf("engine: invalid filter operator %q", fv.Conditions[i].Operator)
		}
		if fv.Conditions[i].Operator == FilterCustom && strings.TrimSpace(fv.Conditions[i].Formula) == "" {
			return 0, fmt.Errorf("engine: custom filter requires Formula")
		}
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(fv.Sheet) >= len(wb.sheets) {
		return 0, fmt.Errorf("engine: sheet %d does not exist", fv.Sheet)
	}
	ctx := wb.filterEvalContextLocked()
	if _, _, _, _, _, _, err := resolveFilterRange(ctx, fv); err != nil {
		return 0, err
	}
	if fv.ID == 0 {
		fv.ID = wb.nextFilterViewIDLocked()
	} else if _, ok := wb.filterViews[fv.ID]; !ok {
		return 0, fmt.Errorf("engine: filter view %d does not exist", fv.ID)
	}
	pre := wb.beginFullEditLocked()
	wb.filterViews[fv.ID] = fv.clone()
	wb.publishLocked()
	wb.commitFullEditLocked("SetFilterView", pre)
	return fv.ID, nil
}

// DeleteFilterView removes a filter view by id.
func (wb *Workbook) DeleteFilterView(id uint32) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.filterViews[id]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.filterViews, id)
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteFilterView", pre)
	return true
}

// FilterView looks up a filter view by id.
func (wb *Workbook) FilterView(id uint32) (FilterView, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	fv, ok := wb.filterViews[id]
	return fv.clone(), ok
}

// FilterViews returns all saved filter views sorted by sheet, name, and id.
func (wb *Workbook) FilterViews() []FilterView {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.filterViewsListLocked()
}

func (wb *Workbook) filterViewsListLocked() []FilterView {
	out := make([]FilterView, 0, len(wb.filterViews))
	for _, fv := range wb.filterViews {
		out = append(out, fv.clone())
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sheet != out[j].Sheet {
			return out[i].Sheet < out[j].Sheet
		}
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li != lj {
			return li < lj
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// EvaluateFilterView evaluates a saved filter view.
func (wb *Workbook) EvaluateFilterView(id uint32) (FilterResult, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	fv, ok := wb.filterViews[id]
	if !ok {
		return FilterResult{}, fmt.Errorf("engine: filter view %d does not exist", id)
	}
	return evaluateFilterContext(wb.filterEvalContextLocked(), fv)
}

// EvaluateFilter evaluates an ad-hoc filter view without saving it.
func (wb *Workbook) EvaluateFilter(fv FilterView) (FilterResult, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(fv.Sheet) >= len(wb.sheets) {
		return FilterResult{}, fmt.Errorf("engine: sheet %d does not exist", fv.Sheet)
	}
	return evaluateFilterContext(wb.filterEvalContextLocked(), fv)
}

// EvaluateFilterView evaluates a saved filter view on a snapshot.
func (s *Snapshot) EvaluateFilterView(id uint32) (FilterResult, error) {
	for _, fv := range s.FilterViews {
		if fv.ID == id {
			return evaluateFilterContext(s.filterEvalContext(), fv)
		}
	}
	return FilterResult{}, fmt.Errorf("engine: filter view %d does not exist", id)
}

// EvaluateFilter evaluates an ad-hoc filter view on a snapshot.
func (s *Snapshot) EvaluateFilter(fv FilterView) (FilterResult, error) {
	if int(fv.Sheet) >= len(s.Sheets) {
		return FilterResult{}, fmt.Errorf("engine: sheet %d does not exist", fv.Sheet)
	}
	return evaluateFilterContext(s.filterEvalContext(), fv)
}

type filterEvalContext struct {
	cellAt       func(cell.Coord) cell.CellValue
	resolve      func(uint32) string
	tableByName  func(string) (Table, bool)
	shiftFormula func(text string, sheet uint16, coord cell.Coord, anchorRow, anchorCol uint32) (string, error)
	evalScalar   func(text string, sheet uint16, coord cell.Coord) (cell.CellValue, error)
	now          func() time.Time
	dateSystem   cell.DateSystem
	styleColorAt func(cell.Coord, bool) string
	iconAt       func(cell.Coord) *ConditionalIcon
}

func (wb *Workbook) filterEvalContextLocked() filterEvalContext {
	now := wb.clock
	if now == nil {
		now = time.Now
	}
	return filterEvalContext{
		cellAt:      func(c cell.Coord) cell.CellValue { return liveSource{wb: wb}.CellAt(c) },
		resolve:     wb.in.Get,
		tableByName: func(name string) (Table, bool) { return wb.tableLocked(name) },
		shiftFormula: func(text string, sheet uint16, coord cell.Coord, ar, ac uint32) (string, error) {
			return wb.shiftAuxFormulaLocked(text, sheet, coord, ar, ac)
		},
		evalScalar: func(text string, sheet uint16, coord cell.Coord) (cell.CellValue, error) {
			return wb.evalAuxScalarLocked(text, sheet, coord, nil)
		},
		now:        now,
		dateSystem: wb.dateSystemLocked(),
		styleColorAt: func(c cell.Coord, font bool) string {
			var color string
			if spec, ok := wb.styleSpecLocked(wb.effectiveStyleLocked(c)); ok {
				if font {
					color = spec.FontColor
				} else {
					color = spec.FillColor
				}
			}
			cs := wb.conditionalStyleAtLocked(c, nil)
			if font {
				if cs.FontColor != "" {
					color = cs.FontColor
				}
			} else if cs.FillColor != "" {
				color = cs.FillColor
			}
			return color
		},
		iconAt: func(c cell.Coord) *ConditionalIcon {
			return wb.conditionalStyleAtLocked(c, nil).Icon
		},
	}
}

func (s *Snapshot) filterEvalContext() filterEvalContext {
	now := s.Clock
	if now == nil {
		now = time.Now
	}
	return filterEvalContext{
		cellAt:      s.CellAt,
		resolve:     s.In.Get,
		tableByName: s.Table,
		shiftFormula: func(text string, sheet uint16, coord cell.Coord, ar, ac uint32) (string, error) {
			dr := int(coord.Row()) - int(ar)
			dc := int(coord.Col()) - int(ac)
			if dr == 0 && dc == 0 {
				return text, nil
			}
			return formula.ShiftFormula(text, sheet, snapshotSheetResolver{s}, dr, dc)
		},
		evalScalar: func(text string, sheet uint16, coord cell.Coord) (cell.CellValue, error) {
			return snapshotAuxScalar(s, text, sheet, coord, nil)
		},
		now:        now,
		dateSystem: snapshotDateSystem(s),
		styleColorAt: func(c cell.Coord, font bool) string {
			var color string
			if spec, ok := s.StyleSpecAt(c); ok {
				if font {
					color = spec.FontColor
				} else {
					color = spec.FillColor
				}
			}
			cs := s.conditionalStyleAtSnapshot(c, nil)
			if font {
				if cs.FontColor != "" {
					color = cs.FontColor
				}
			} else if cs.FillColor != "" {
				color = cs.FillColor
			}
			return color
		},
		iconAt: func(c cell.Coord) *ConditionalIcon {
			return s.conditionalStyleAtSnapshot(c, nil).Icon
		},
	}
}

func resolveFilterRange(ctx filterEvalContext, fv FilterView) (r1, c1, r2, c2, rowStart uint32, hasHeader bool, err error) {
	hasHeader = fv.HasHeader
	if strings.TrimSpace(fv.Table) != "" {
		t, ok := ctx.tableByName(fv.Table)
		if !ok {
			return 0, 0, 0, 0, 0, false, fmt.Errorf("engine: table %q does not exist", fv.Table)
		}
		r1, c1, r2, c2 = t.R1, t.C1, t.R2, t.C2
		if t.HeaderRows > 0 {
			hasHeader = true
		}
		rowStart = r1
		if hasHeader {
			rowStart += t.HeaderRows
		}
		if t.TotalsRows > 0 && t.TotalsRows <= r2+1-rowStart {
			r2 -= t.TotalsRows
		}
	} else {
		r1, c1, r2, c2 = fv.R1, fv.C1, fv.R2, fv.C2
		if r1 > r2 {
			r1, r2 = r2, r1
		}
		if c1 > c2 {
			c1, c2 = c2, c1
		}
		if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
			return 0, 0, 0, 0, 0, false, fmt.Errorf("engine: filter range out of bounds")
		}
		rowStart = r1
		if hasHeader {
			rowStart++
		}
	}
	width := c2 - c1 + 1
	for i, cond := range fv.Conditions {
		if cond.Column >= width {
			return 0, 0, 0, 0, 0, false, fmt.Errorf("engine: filter condition %d column %d outside range", i+1, cond.Column)
		}
		if !validFilterOperator(cond.Operator) {
			return 0, 0, 0, 0, 0, false, fmt.Errorf("engine: filter condition %d has invalid operator %q", i+1, cond.Operator)
		}
	}
	for i, k := range fv.SortKeys {
		if k.Col >= width {
			return 0, 0, 0, 0, 0, false, fmt.Errorf("engine: filter sort key %d column %d outside range", i+1, k.Col)
		}
	}
	return r1, c1, r2, c2, rowStart, hasHeader, nil
}

func evaluateFilterContext(ctx filterEvalContext, fv FilterView) (FilterResult, error) {
	r1, c1, r2, _, rowStart, hasHeader, err := resolveFilterRange(ctx, fv)
	if err != nil {
		return FilterResult{}, err
	}
	res := FilterResult{Sheet: fv.Sheet, HasHeader: hasHeader}
	if hasHeader && r1 <= r2 {
		res.HeaderRow = r1
	}
	if rowStart > r2 {
		return res, nil
	}
	visible := make([]uint32, 0, r2-rowStart+1)
	hidden := make([]uint32, 0)
	for row := rowStart; row <= r2; row++ {
		keep := true
		for _, cond := range fv.Conditions {
			ok, err := filterConditionMatches(ctx, fv, cond, row, rowStart, c1)
			if err != nil {
				return FilterResult{}, err
			}
			if !ok {
				keep = false
				break
			}
		}
		if keep {
			visible = append(visible, row)
		} else {
			hidden = append(hidden, row)
		}
	}
	if len(fv.SortKeys) > 0 {
		sort.SliceStable(visible, func(i, j int) bool {
			ri, rj := visible[i], visible[j]
			for _, k := range fv.SortKeys {
				vi := ctx.cellAt(cell.MakeCoord(fv.Sheet, ri, c1+k.Col))
				vj := ctx.cellAt(cell.MakeCoord(fv.Sheet, rj, c1+k.Col))
				if cmp := compareSortValues(vi, vj, k.Descending, fv.MatchCase, ctx.resolve); cmp != 0 {
					return cmp < 0
				}
			}
			return false
		})
	}
	res.Rows = visible
	res.HiddenRows = hidden
	return res, nil
}

func filterConditionMatches(ctx filterEvalContext, fv FilterView, cond FilterCondition, row, rowStart, c1 uint32) (bool, error) {
	if cond.Operator == FilterCustom {
		coord := cell.MakeCoord(fv.Sheet, row, c1)
		text, err := ctx.shiftFormula(cond.Formula, fv.Sheet, coord, rowStart, c1)
		if err != nil {
			return false, nil
		}
		res, err := ctx.evalScalar(text, fv.Sheet, coord)
		if err != nil || res.Type == cell.TypeError {
			return false, nil
		}
		b, ec := cell.ToBool(res, ctx.resolve)
		if ec != cell.ErrNone {
			return false, nil
		}
		return b, nil
	}
	v := ctx.cellAt(cell.MakeCoord(fv.Sheet, row, c1+cond.Column))
	switch cond.Operator {
	case FilterEmpty:
		return isFilterEmpty(v, ctx.resolve), nil
	case FilterNotEmpty:
		return !isFilterEmpty(v, ctx.resolve), nil
	}
	if v.Type == cell.TypeError {
		return false, nil
	}
	switch cond.Operator {
	case FilterEqual:
		cmp, ok := filterCompare(ctx, v, cond.Value, cond.CaseSensitive)
		return ok && cmp == 0, nil
	case FilterNotEqual:
		cmp, ok := filterCompare(ctx, v, cond.Value, cond.CaseSensitive)
		return ok && cmp != 0, nil
	case FilterGreaterThan:
		cmp, ok := filterCompare(ctx, v, cond.Value, cond.CaseSensitive)
		return ok && cmp > 0, nil
	case FilterGreaterThanOrEqual:
		cmp, ok := filterCompare(ctx, v, cond.Value, cond.CaseSensitive)
		return ok && cmp >= 0, nil
	case FilterLessThan:
		cmp, ok := filterCompare(ctx, v, cond.Value, cond.CaseSensitive)
		return ok && cmp < 0, nil
	case FilterLessThanOrEqual:
		cmp, ok := filterCompare(ctx, v, cond.Value, cond.CaseSensitive)
		return ok && cmp <= 0, nil
	case FilterBetween:
		cmp1, ok1 := filterCompare(ctx, v, cond.Value, cond.CaseSensitive)
		cmp2, ok2 := filterCompare(ctx, v, cond.Value2, cond.CaseSensitive)
		if !ok1 || !ok2 {
			return false, nil
		}
		order, ok := filterCompareStrings(cond.Value, cond.Value2, cond.CaseSensitive)
		if !ok {
			order = strings.Compare(strings.ToLower(cond.Value), strings.ToLower(cond.Value2))
		}
		if order <= 0 {
			return cmp1 >= 0 && cmp2 <= 0, nil
		}
		return cmp2 >= 0 && cmp1 <= 0, nil
	case FilterContains, FilterNotContains, FilterBeginsWith, FilterEndsWith:
		vs, ec := cell.ToString(v, ctx.resolve)
		if ec != cell.ErrNone {
			return false, nil
		}
		needle := cond.Value
		if !cond.CaseSensitive {
			vs = strings.ToLower(vs)
			needle = strings.ToLower(needle)
		}
		switch cond.Operator {
		case FilterContains:
			return strings.Contains(vs, needle), nil
		case FilterNotContains:
			return !strings.Contains(vs, needle), nil
		case FilterBeginsWith:
			return strings.HasPrefix(vs, needle), nil
		case FilterEndsWith:
			return strings.HasSuffix(vs, needle), nil
		}
	}
	return false, fmt.Errorf("engine: unsupported filter operator %q", cond.Operator)
}

func isFilterEmpty(v cell.CellValue, resolve cell.StringResolver) bool {
	if v.Type == cell.TypeEmpty {
		return true
	}
	return v.Type == cell.TypeString && resolve(v.Handle) == ""
}

func filterCompare(ctx filterEvalContext, v cell.CellValue, raw string, caseSensitive bool) (int, bool) {
	if v.Type == cell.TypeNumber {
		if f, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil {
			switch {
			case v.Num < f:
				return -1, true
			case v.Num > f:
				return 1, true
			default:
				return 0, true
			}
		}
	}
	vs, ec := cell.ToString(v, ctx.resolve)
	if ec != cell.ErrNone {
		return 0, false
	}
	ns := raw
	if !caseSensitive {
		vs = strings.ToLower(vs)
		ns = strings.ToLower(ns)
	}
	return strings.Compare(vs, ns), true
}

func filterCompareStrings(a, b string, caseSensitive bool) (int, bool) {
	if !caseSensitive {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b)), true
	}
	return strings.Compare(a, b), true
}

// ApplyFilterView materializes a saved filter view's visibility by updating the
// sheet's hidden-row metadata for the filtered range. Rows outside the range
// are unchanged.
func (wb *Workbook) ApplyFilterView(id uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	fv, ok := wb.filterViews[id]
	if !ok {
		return fmt.Errorf("engine: filter view %d does not exist", id)
	}
	if err := wb.checkSheetPermissionLocked(fv.Sheet, permAutoFilter); err != nil {
		return err
	}
	ctx := wb.filterEvalContextLocked()
	r1, c1, r2, _, rowStart, _, err := resolveFilterRange(ctx, fv)
	if err != nil {
		return err
	}
	_ = r1
	_ = c1
	res, err := evaluateFilterContext(ctx, fv)
	if err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	meta := wb.sheetMeta[fv.Sheet].clone()
	if meta.HiddenRows == nil {
		meta.HiddenRows = make(map[uint32]bool)
	}
	for row := rowStart; row <= r2; row++ {
		delete(meta.HiddenRows, row)
	}
	for _, row := range res.HiddenRows {
		meta.HiddenRows[row] = true
	}
	wb.sheetMeta[fv.Sheet] = meta
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("ApplyFilterView", pre)
	return nil
}

// ClearFilterView clears hidden-row state for a filter view's data range.
func (wb *Workbook) ClearFilterView(id uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	fv, ok := wb.filterViews[id]
	if !ok {
		return fmt.Errorf("engine: filter view %d does not exist", id)
	}
	if err := wb.checkSheetPermissionLocked(fv.Sheet, permAutoFilter); err != nil {
		return err
	}
	_, _, r2, _, rowStart, _, err := resolveFilterRange(wb.filterEvalContextLocked(), fv)
	if err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	meta := wb.sheetMeta[fv.Sheet].clone()
	for row := rowStart; row <= r2; row++ {
		delete(meta.HiddenRows, row)
	}
	if len(meta.HiddenRows) == 0 {
		meta.HiddenRows = nil
	}
	wb.sheetMeta[fv.Sheet] = meta
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("ClearFilterView", pre)
	return nil
}
