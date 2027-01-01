package engine

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// AutoFilterTop10 describes a top/bottom-N AutoFilter column. Rank is the
// number of values (or percentage when Percent is set); Bottom selects bottom
// values instead of top.
type AutoFilterTop10 struct {
	Rank      int
	Percent   bool
	Bottom    bool
	FilterVal string
}

// AutoFilterDynamicFilter describes an above/below-average, blank, or
// date-period AutoFilter column.
type AutoFilterDynamicFilter struct {
	Type     string
	Value    string
	MaxValue string
}

// AutoFilterColorFilter filters by a cell's fill color (FontColor false) or
// font color (FontColor true).
type AutoFilterColorFilter struct {
	Color     string
	FontColor bool
}

// AutoFilterIconFilter filters by an evaluated conditional icon-set result.
type AutoFilterIconFilter struct {
	IconSet string
	IconID  int
}

// AutoFilterColumn constrains one column of an AutoFilter. A column uses one
// filter shape: a value list (Values/IncludeBlank), one or two custom
// conditions (Conditions, combined with And), Top10, DynamicFilter, ColorFilter,
// or IconFilter.
type AutoFilterColumn struct {
	Column        uint32
	Values        []string
	IncludeBlank  bool
	Conditions    []FilterCondition
	And           bool
	Top10         *AutoFilterTop10
	DynamicFilter *AutoFilterDynamicFilter
	ColorFilter   *AutoFilterColorFilter
	IconFilter    *AutoFilterIconFilter
	HiddenButton  bool
	HideButton    bool
}

func (ac AutoFilterColumn) clone() AutoFilterColumn {
	out := ac
	out.Values = append([]string(nil), ac.Values...)
	out.Conditions = append([]FilterCondition(nil), ac.Conditions...)
	if ac.Top10 != nil {
		cp := *ac.Top10
		out.Top10 = &cp
	}
	if ac.DynamicFilter != nil {
		cp := *ac.DynamicFilter
		out.DynamicFilter = &cp
	}
	if ac.ColorFilter != nil {
		cp := *ac.ColorFilter
		out.ColorFilter = &cp
	}
	if ac.IconFilter != nil {
		cp := *ac.IconFilter
		out.IconFilter = &cp
	}
	return out
}

var autoFilterDynamicTypes = map[string]bool{
	"null": true, "notNull": true,
	"aboveAverage": true, "belowAverage": true,
	"tomorrow": true, "today": true, "yesterday": true,
	"nextWeek": true, "thisWeek": true, "lastWeek": true,
	"nextMonth": true, "thisMonth": true, "lastMonth": true,
	"nextQuarter": true, "thisQuarter": true, "lastQuarter": true,
	"nextYear": true, "thisYear": true, "lastYear": true,
	"yearToDate": true,
	"Q1":         true, "Q2": true, "Q3": true, "Q4": true,
	"M1": true, "M2": true, "M3": true, "M4": true, "M5": true, "M6": true,
	"M7": true, "M8": true, "M9": true, "M10": true, "M11": true, "M12": true,
}

// AutoFilter is a saved AutoFilter configuration for a worksheet range or a
// defined table. Table links it to a table (filter criteria live in the .xlsx
// table part); otherwise R1..C2 identifies the worksheet range directly.
type AutoFilter struct {
	ID        uint32
	Sheet     uint16
	R1, C1    uint32
	R2, C2    uint32
	Table     string
	HasHeader bool
	Columns   []AutoFilterColumn
}

func (af AutoFilter) clone() AutoFilter {
	out := af
	out.Columns = make([]AutoFilterColumn, len(af.Columns))
	for i, col := range af.Columns {
		out.Columns[i] = col.clone()
	}
	return out
}

func normalizeAutoFilterColumn(ac AutoFilterColumn, index int) (AutoFilterColumn, error) {
	out := ac.clone()
	kinds := 0
	if len(out.Values) > 0 || out.IncludeBlank {
		kinds++
	}
	if len(out.Conditions) > 0 {
		kinds++
	}
	if out.Top10 != nil {
		kinds++
	}
	if out.DynamicFilter != nil {
		kinds++
	}
	if out.ColorFilter != nil {
		kinds++
	}
	if out.IconFilter != nil {
		kinds++
	}
	if kinds == 0 {
		return AutoFilterColumn{}, fmt.Errorf("engine: auto filter column %d needs filter values, conditions, or a filter shape", index+1)
	}
	if kinds > 1 {
		return AutoFilterColumn{}, fmt.Errorf("engine: auto filter column %d cannot mix filter shapes", index+1)
	}
	if len(out.Conditions) > 2 {
		return AutoFilterColumn{}, fmt.Errorf("engine: auto filter column %d supports at most two custom conditions", index+1)
	}
	for i := range out.Conditions {
		cond := &out.Conditions[i]
		cond.Column = ac.Column
		if cond.Operator == "" {
			cond.Operator = FilterEqual
		}
		switch cond.Operator {
		case FilterEqual, FilterNotEqual, FilterGreaterThan, FilterGreaterThanOrEqual,
			FilterLessThan, FilterLessThanOrEqual:
		default:
			return AutoFilterColumn{}, fmt.Errorf("engine: invalid auto filter operator %q", cond.Operator)
		}
	}
	if out.Top10 != nil {
		if out.Top10.Rank == 0 {
			out.Top10.Rank = 10
		}
		if out.Top10.Rank < 1 || out.Top10.Rank > 1000 {
			return AutoFilterColumn{}, fmt.Errorf("engine: auto filter top10 rank %d out of range", out.Top10.Rank)
		}
	}
	if out.DynamicFilter != nil {
		out.DynamicFilter.Type = strings.TrimSpace(out.DynamicFilter.Type)
		if !autoFilterDynamicTypes[out.DynamicFilter.Type] {
			return AutoFilterColumn{}, fmt.Errorf("engine: invalid auto filter dynamic filter type %q", out.DynamicFilter.Type)
		}
	}
	if out.ColorFilter != nil {
		out.ColorFilter.Color = strings.TrimSpace(out.ColorFilter.Color)
		if out.ColorFilter.Color == "" {
			return AutoFilterColumn{}, fmt.Errorf("engine: auto filter color filter requires Color")
		}
	}
	if out.IconFilter != nil {
		out.IconFilter.IconSet = strings.TrimSpace(out.IconFilter.IconSet)
		count, ok := iconSetIconCount(out.IconFilter.IconSet)
		if !ok {
			return AutoFilterColumn{}, fmt.Errorf("engine: invalid auto filter icon set %q", out.IconFilter.IconSet)
		}
		if out.IconFilter.IconID < 0 || out.IconFilter.IconID >= count {
			return AutoFilterColumn{}, fmt.Errorf("engine: auto filter icon id %d out of range", out.IconFilter.IconID)
		}
	}
	return out, nil
}

func normalizeAutoFilter(af AutoFilter) (AutoFilter, error) {
	out := af.clone()
	out.Table = strings.TrimSpace(out.Table)
	for i := range out.Columns {
		col, err := normalizeAutoFilterColumn(out.Columns[i], i)
		if err != nil {
			return AutoFilter{}, err
		}
		out.Columns[i] = col
	}
	return out, nil
}

func (wb *Workbook) nextAutoFilterIDLocked() uint32 {
	var max uint32
	for id := range wb.autoFilters {
		if id > max {
			max = id
		}
	}
	return max + 1
}

// SetAutoFilter adds or replaces an AutoFilter configuration.
func (wb *Workbook) SetAutoFilter(af AutoFilter) (uint32, error) {
	normalized, err := normalizeAutoFilter(af)
	if err != nil {
		return 0, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(normalized.Sheet) >= len(wb.sheets) {
		return 0, fmt.Errorf("engine: sheet %d does not exist", normalized.Sheet)
	}
	if err := wb.checkSheetPermissionLocked(normalized.Sheet, permAutoFilter); err != nil {
		return 0, err
	}
	ctx := wb.filterEvalContextLocked()
	if _, _, _, _, _, _, err := resolveAutoFilterRange(ctx, normalized); err != nil {
		return 0, err
	}
	if normalized.ID == 0 {
		normalized.ID = wb.nextAutoFilterIDLocked()
	} else if _, ok := wb.autoFilters[normalized.ID]; !ok {
		return 0, fmt.Errorf("engine: auto filter %d does not exist", normalized.ID)
	}
	pre := wb.beginFullEditLocked()
	wb.autoFilters[normalized.ID] = normalized.clone()
	wb.publishLocked()
	wb.commitFullEditLocked("SetAutoFilter", pre)
	return normalized.ID, nil
}

// DeleteAutoFilter removes an AutoFilter by id.
func (wb *Workbook) DeleteAutoFilter(id uint32) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.autoFilters[id]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.autoFilters, id)
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteAutoFilter", pre)
	return true
}

// AutoFilter looks up an AutoFilter by id.
func (wb *Workbook) AutoFilter(id uint32) (AutoFilter, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	af, ok := wb.autoFilters[id]
	return af.clone(), ok
}

// AutoFilters returns all saved auto filters sorted by sheet and id.
func (wb *Workbook) AutoFilters() []AutoFilter {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.autoFiltersListLocked()
}

func (wb *Workbook) autoFiltersListLocked() []AutoFilter {
	out := make([]AutoFilter, 0, len(wb.autoFilters))
	for _, af := range wb.autoFilters {
		out = append(out, af.clone())
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sheet != out[j].Sheet {
			return out[i].Sheet < out[j].Sheet
		}
		if out[i].Table != out[j].Table {
			return strings.ToLower(out[i].Table) < strings.ToLower(out[j].Table)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// AutoFilter looks up a snapshot AutoFilter by id.
func (s *Snapshot) AutoFilter(id uint32) (AutoFilter, bool) {
	for _, af := range s.AutoFilters {
		if af.ID == id {
			return af.clone(), true
		}
	}
	return AutoFilter{}, false
}

// EvaluateAutoFilter evaluates a saved AutoFilter.
func (wb *Workbook) EvaluateAutoFilter(id uint32) (FilterResult, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	af, ok := wb.autoFilters[id]
	if !ok {
		return FilterResult{}, fmt.Errorf("engine: auto filter %d does not exist", id)
	}
	return evaluateAutoFilterContext(wb.filterEvalContextLocked(), af)
}

// EvaluateAutoFilterSpec evaluates an ad-hoc AutoFilter without saving it.
func (wb *Workbook) EvaluateAutoFilterSpec(af AutoFilter) (FilterResult, error) {
	normalized, err := normalizeAutoFilter(af)
	if err != nil {
		return FilterResult{}, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(normalized.Sheet) >= len(wb.sheets) {
		return FilterResult{}, fmt.Errorf("engine: sheet %d does not exist", normalized.Sheet)
	}
	return evaluateAutoFilterContext(wb.filterEvalContextLocked(), normalized)
}

// EvaluateAutoFilter evaluates a saved AutoFilter on a snapshot.
func (s *Snapshot) EvaluateAutoFilter(id uint32) (FilterResult, error) {
	for _, af := range s.AutoFilters {
		if af.ID == id {
			return evaluateAutoFilterContext(s.filterEvalContext(), af)
		}
	}
	return FilterResult{}, fmt.Errorf("engine: auto filter %d does not exist", id)
}

// EvaluateAutoFilterSpec evaluates an ad-hoc AutoFilter on a snapshot.
func (s *Snapshot) EvaluateAutoFilterSpec(af AutoFilter) (FilterResult, error) {
	normalized, err := normalizeAutoFilter(af)
	if err != nil {
		return FilterResult{}, err
	}
	if int(normalized.Sheet) >= len(s.Sheets) {
		return FilterResult{}, fmt.Errorf("engine: sheet %d does not exist", normalized.Sheet)
	}
	return evaluateAutoFilterContext(s.filterEvalContext(), normalized)
}

func resolveAutoFilterRange(ctx filterEvalContext, af AutoFilter) (r1, c1, r2, c2, rowStart uint32, hasHeader bool, err error) {
	if af.Table != "" {
		t, ok := ctx.tableByName(af.Table)
		if !ok {
			return 0, 0, 0, 0, 0, false, fmt.Errorf("engine: table %q does not exist", af.Table)
		}
		if t.Sheet != af.Sheet {
			return 0, 0, 0, 0, 0, false, fmt.Errorf("engine: table %q is on sheet %d, not %d", af.Table, t.Sheet, af.Sheet)
		}
		r1, c1, r2, c2 = t.R1, t.C1, t.R2, t.C2
		hasHeader = t.HeaderRows > 0
		rowStart = r1 + t.HeaderRows
		if t.TotalsRows > 0 && t.TotalsRows <= r2+1-rowStart {
			r2 -= t.TotalsRows
		}
	} else {
		r1, c1, r2, c2 = af.R1, af.C1, af.R2, af.C2
		if r1 > r2 {
			r1, r2 = r2, r1
		}
		if c1 > c2 {
			c1, c2 = c2, c1
		}
		if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
			return 0, 0, 0, 0, 0, false, fmt.Errorf("engine: auto filter range out of bounds")
		}
		hasHeader = af.HasHeader
		rowStart = r1
		if hasHeader {
			rowStart++
		}
	}
	width := c2 - c1 + 1
	for i, col := range af.Columns {
		if col.Column >= width {
			return 0, 0, 0, 0, 0, false, fmt.Errorf("engine: auto filter column %d offset %d outside range", i+1, col.Column)
		}
	}
	return r1, c1, r2, c2, rowStart, hasHeader, nil
}

func evaluateAutoFilterContext(ctx filterEvalContext, af AutoFilter) (FilterResult, error) {
	r1, c1, r2, _, rowStart, hasHeader, err := resolveAutoFilterRange(ctx, af)
	if err != nil {
		return FilterResult{}, err
	}
	res := FilterResult{Sheet: af.Sheet, HasHeader: hasHeader}
	if hasHeader {
		res.HeaderRow = r1
	}
	if rowStart > r2 {
		return res, nil
	}
	fv := FilterView{Sheet: af.Sheet}
	top10Rows := make([]map[uint32]bool, len(af.Columns))
	averages := make([]float64, len(af.Columns))
	hasAvg := make([]bool, len(af.Columns))
	for i, col := range af.Columns {
		colCoord := c1 + col.Column
		if col.Top10 != nil {
			top10Rows[i] = autoFilterTop10Rows(ctx, af.Sheet, colCoord, rowStart, r2, col.Top10)
		}
		if col.DynamicFilter != nil && (col.DynamicFilter.Type == "aboveAverage" || col.DynamicFilter.Type == "belowAverage") {
			averages[i], hasAvg[i] = autoFilterColumnAverage(ctx, af.Sheet, colCoord, rowStart, r2)
		}
	}
	visible := make([]uint32, 0, r2-rowStart+1)
	hidden := make([]uint32, 0)
	for row := rowStart; row <= r2; row++ {
		keep := true
		for i, col := range af.Columns {
			colCoord := c1 + col.Column
			coord := cell.MakeCoord(af.Sheet, row, colCoord)
			v := ctx.cellAt(coord)
			var matched bool
			switch {
			case len(col.Conditions) > 0:
				if col.And {
					matched = true
					for _, cond := range col.Conditions {
						ok, err := filterConditionMatches(ctx, fv, cond, row, rowStart, c1)
						if err != nil {
							return FilterResult{}, err
						}
						if !ok {
							matched = false
							break
						}
					}
				} else {
					for _, cond := range col.Conditions {
						ok, err := filterConditionMatches(ctx, fv, cond, row, rowStart, c1)
						if err != nil {
							return FilterResult{}, err
						}
						if ok {
							matched = true
							break
						}
					}
				}
			case col.Top10 != nil:
				matched = top10Rows[i][row]
			case col.DynamicFilter != nil:
				matched = autoFilterDynamicMatches(ctx, v, col.DynamicFilter, averages[i], hasAvg[i])
			case col.ColorFilter != nil:
				matched = autoFilterColorMatches(ctx, coord, col.ColorFilter)
			case col.IconFilter != nil:
				matched = autoFilterIconMatches(ctx, coord, col.IconFilter)
			default:
				matched = autoFilterListMatch(ctx, v, col)
			}
			if !matched {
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
	res.Rows = visible
	res.HiddenRows = hidden
	return res, nil
}

func autoFilterTop10Rows(ctx filterEvalContext, sheet uint16, col, rowStart, rowEnd uint32, rule *AutoFilterTop10) map[uint32]bool {
	out := make(map[uint32]bool)
	if rule == nil {
		return out
	}
	vals := make([]float64, 0, rowEnd-rowStart+1)
	for row := rowStart; row <= rowEnd; row++ {
		v := ctx.cellAt(cell.MakeCoord(sheet, row, col))
		if n, ok := conditionalNumericValue(v); ok {
			vals = append(vals, n)
		}
	}
	if len(vals) == 0 {
		return out
	}
	sort.Float64s(vals)
	count := rule.Rank
	if count <= 0 {
		count = 10
	}
	if rule.Percent {
		count = int(math.Ceil(float64(len(vals)) * float64(count) / 100.0))
		if count < 1 {
			count = 1
		}
	}
	if count > len(vals) {
		count = len(vals)
	}
	var threshold float64
	if rule.Bottom {
		threshold = vals[count-1]
	} else {
		threshold = vals[len(vals)-count]
	}
	for row := rowStart; row <= rowEnd; row++ {
		v := ctx.cellAt(cell.MakeCoord(sheet, row, col))
		n, ok := conditionalNumericValue(v)
		if !ok {
			continue
		}
		if rule.Bottom {
			if n <= threshold {
				out[row] = true
			}
		} else if n >= threshold {
			out[row] = true
		}
	}
	return out
}

func autoFilterColumnAverage(ctx filterEvalContext, sheet uint16, col, rowStart, rowEnd uint32) (float64, bool) {
	var sum float64
	var count int
	for row := rowStart; row <= rowEnd; row++ {
		v := ctx.cellAt(cell.MakeCoord(sheet, row, col))
		if n, ok := conditionalNumericValue(v); ok {
			sum += n
			count++
		}
	}
	if count == 0 {
		return 0, false
	}
	return sum / float64(count), true
}

func autoFilterDynamicMatches(ctx filterEvalContext, value cell.CellValue, rule *AutoFilterDynamicFilter, avg float64, hasAvg bool) bool {
	if rule == nil {
		return false
	}
	switch rule.Type {
	case "null":
		return isFilterEmpty(value, ctx.resolve)
	case "notNull":
		return !isFilterEmpty(value, ctx.resolve)
	case "aboveAverage":
		v, ok := conditionalNumericValue(value)
		return ok && hasAvg && v > avg
	case "belowAverage":
		v, ok := conditionalNumericValue(value)
		return ok && hasAvg && v < avg
	}
	v, ok := conditionalNumericValue(value)
	if !ok {
		return false
	}
	now := ctx.now
	if now == nil {
		now = time.Now
	}
	return matchesDatePeriod(rule.Type, math.Floor(v), now(), ctx.dateSystem)
}

func autoFilterColorMatches(ctx filterEvalContext, coord cell.Coord, rule *AutoFilterColorFilter) bool {
	if rule == nil || ctx.styleColorAt == nil {
		return false
	}
	want := strings.ToUpper(strings.TrimSpace(rule.Color))
	got := strings.ToUpper(strings.TrimSpace(ctx.styleColorAt(coord, rule.FontColor)))
	return got != "" && got == want
}

func autoFilterIconMatches(ctx filterEvalContext, coord cell.Coord, rule *AutoFilterIconFilter) bool {
	if rule == nil || ctx.iconAt == nil {
		return false
	}
	icon := ctx.iconAt(coord)
	if icon == nil {
		return false
	}
	return icon.IconSet == rule.IconSet && icon.Index == rule.IconID
}

func autoFilterListMatch(ctx filterEvalContext, v cell.CellValue, col AutoFilterColumn) bool {
	if isFilterEmpty(v, ctx.resolve) {
		if col.IncludeBlank {
			return true
		}
		for _, want := range col.Values {
			if strings.TrimSpace(want) == "" {
				return true
			}
		}
		return false
	}
	for _, want := range col.Values {
		if cmp, ok := filterCompare(ctx, v, want, false); ok && cmp == 0 {
			return true
		}
		if v.Type == cell.TypeNumber {
			if f, err := strconv.ParseFloat(strings.TrimSpace(want), 64); err == nil && v.Num == f {
				return true
			}
		}
	}
	return false
}

// rebuildFilterHiddenLocked recomputes the set of rows hidden specifically by
// an active AutoFilter (rows that both fail the filter and carry hidden-row
// metadata). Manually hidden rows inside a filter range that still match the
// filter stay out of the set, matching Excel's SUBTOTAL 1-11 semantics.
func (wb *Workbook) rebuildFilterHiddenLocked() {
	wb.filterHidden = nil
	if len(wb.autoFilters) == 0 {
		return
	}
	var ctx filterEvalContext
	haveCtx := false
	for _, af := range wb.autoFilters {
		if len(af.Columns) == 0 {
			continue
		}
		hidden := wb.sheetMeta[af.Sheet].HiddenRows
		if len(hidden) == 0 {
			continue
		}
		if !haveCtx {
			ctx = wb.filterEvalContextLocked()
			haveCtx = true
		}
		res, err := evaluateAutoFilterContext(ctx, af)
		if err != nil {
			continue
		}
		for _, row := range res.HiddenRows {
			if !hidden[row] {
				continue
			}
			if wb.filterHidden == nil {
				wb.filterHidden = make(map[uint16]map[uint32]bool)
			}
			m := wb.filterHidden[af.Sheet]
			if m == nil {
				m = make(map[uint32]bool)
				wb.filterHidden[af.Sheet] = m
			}
			m[row] = true
		}
	}
}

// ApplyAutoFilter materializes an AutoFilter's visibility by updating the
// sheet's hidden-row metadata for the filtered data range.
func (wb *Workbook) ApplyAutoFilter(id uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	af, ok := wb.autoFilters[id]
	if !ok {
		return fmt.Errorf("engine: auto filter %d does not exist", id)
	}
	if err := wb.checkSheetPermissionLocked(af.Sheet, permAutoFilter); err != nil {
		return err
	}
	ctx := wb.filterEvalContextLocked()
	_, _, r2, _, rowStart, _, err := resolveAutoFilterRange(ctx, af)
	if err != nil {
		return err
	}
	res, err := evaluateAutoFilterContext(ctx, af)
	if err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	meta := wb.sheetMeta[af.Sheet].clone()
	if meta.HiddenRows == nil {
		meta.HiddenRows = make(map[uint32]bool)
	}
	for row := rowStart; row <= r2; row++ {
		delete(meta.HiddenRows, row)
	}
	for _, row := range res.HiddenRows {
		meta.HiddenRows[row] = true
	}
	wb.sheetMeta[af.Sheet] = meta
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("ApplyAutoFilter", pre)
	return nil
}

// ClearAutoFilter clears hidden-row state for an AutoFilter's data range.
func (wb *Workbook) ClearAutoFilter(id uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	af, ok := wb.autoFilters[id]
	if !ok {
		return fmt.Errorf("engine: auto filter %d does not exist", id)
	}
	if err := wb.checkSheetPermissionLocked(af.Sheet, permAutoFilter); err != nil {
		return err
	}
	_, _, r2, _, rowStart, _, err := resolveAutoFilterRange(wb.filterEvalContextLocked(), af)
	if err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	meta := wb.sheetMeta[af.Sheet].clone()
	for row := rowStart; row <= r2; row++ {
		delete(meta.HiddenRows, row)
	}
	if len(meta.HiddenRows) == 0 {
		meta.HiddenRows = nil
	}
	wb.sheetMeta[af.Sheet] = meta
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("ClearAutoFilter", pre)
	return nil
}
