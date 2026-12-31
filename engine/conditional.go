package engine

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// ConditionalFormatType identifies how a conditional-formatting rule matches
// cells.
type ConditionalFormatType string

const (
	ConditionalCellValue         ConditionalFormatType = "cellValue"
	ConditionalExpression        ConditionalFormatType = "expression"
	ConditionalTextContains      ConditionalFormatType = "containsText"
	ConditionalTextNotContains   ConditionalFormatType = "notContainsText"
	ConditionalBeginsWith        ConditionalFormatType = "beginsWith"
	ConditionalEndsWith          ConditionalFormatType = "endsWith"
	ConditionalColorScale        ConditionalFormatType = "colorScale"
	ConditionalFormatDataBar     ConditionalFormatType = "dataBar"
	ConditionalTop10             ConditionalFormatType = "top10"
	ConditionalAboveAverage      ConditionalFormatType = "aboveAverage"
	ConditionalDuplicateValues   ConditionalFormatType = "duplicateValues"
	ConditionalUniqueValues      ConditionalFormatType = "uniqueValues"
	ConditionalContainsBlanks    ConditionalFormatType = "containsBlanks"
	ConditionalNotContainsBlanks ConditionalFormatType = "notContainsBlanks"
	ConditionalContainsErrors    ConditionalFormatType = "containsErrors"
	ConditionalNotContainsErrors ConditionalFormatType = "notContainsErrors"
	ConditionalIconSet           ConditionalFormatType = "iconSet"
	ConditionalTimePeriod        ConditionalFormatType = "timePeriod"
)

// ConditionalOperator is the comparison operator used by cellValue rules.
type ConditionalOperator string

const (
	ConditionalBetween            ConditionalOperator = "between"
	ConditionalNotBetween         ConditionalOperator = "notBetween"
	ConditionalEqual              ConditionalOperator = "equal"
	ConditionalNotEqual           ConditionalOperator = "notEqual"
	ConditionalGreaterThan        ConditionalOperator = "greaterThan"
	ConditionalGreaterThanOrEqual ConditionalOperator = "greaterThanOrEqual"
	ConditionalLessThan           ConditionalOperator = "lessThan"
	ConditionalLessThanOrEqual    ConditionalOperator = "lessThanOrEqual"
)

// ConditionalFormatStyle is the presentation patch applied when a rule
// matches. Empty color strings leave the existing color unchanged; true flags
// turn the corresponding attribute on.
type ConditionalFormatStyle struct {
	FontColor string
	FillColor string
	Bold      bool
	Italic    bool
	Underline bool
}

// ColorScaleRule describes a two- or three-color scale. Type strings are
// "min", "max", "num", "percent", "percentile", or "formula".
type ColorScaleRule struct {
	MinType, MidType, MaxType    string
	MinValue, MidValue, MaxValue string
	MinColor, MidColor, MaxColor string
}

// DataBarRule describes a data bar over a rule rectangle.
type DataBarRule struct {
	MinType, MaxType   string
	MinValue, MaxValue string
	Color              string
	ShowValue          bool
}

// IconThreshold is one threshold entry in an iconSet rule. Type strings are
// "min", "max", "num", "percent", "percentile", or "formula".
type IconThreshold struct {
	Type  string
	Value string
}

// IconSetRule describes an icon-set rule. IconSet is an OOXML icon-set name
// (for example "3TrafficLights1" or "5Arrows"); Thresholds contains one
// threshold per icon.
type IconSetRule struct {
	IconSet    string
	ShowValue  bool
	Reverse    bool
	Percent    bool
	Thresholds []IconThreshold
}

// ConditionalFormat is one conditional-formatting rule attached to a sheet
// rectangle. Lower Priority values are evaluated first.
type ConditionalFormat struct {
	ID             uint32
	Sheet          uint16
	R1, C1, R2, C2 uint32
	Type           ConditionalFormatType
	Operator       ConditionalOperator
	Text           string
	Formula1       string
	Formula2       string
	Priority       int
	StopIfTrue     bool
	Style          ConditionalFormatStyle
	ColorScale     *ColorScaleRule
	DataBar        *DataBarRule
	IconSet        *IconSetRule
	TimePeriod     string // timePeriod: today, yesterday, thisWeek, thisMonth, ...
	Rank           int    // top10: number of top/bottom values (default 10)
	Percent        bool   // top10: rank is a percentage
	Bottom         bool   // top10: select bottom values instead of top
	BelowAverage   bool   // aboveAverage: select below-average values
	EqualAverage   bool   // aboveAverage: include values equal to the threshold
	StdDev         int    // aboveAverage: standard-deviation offset (-3..3)
}

func (cf ConditionalFormat) clone() ConditionalFormat {
	out := cf
	if cf.ColorScale != nil {
		cp := *cf.ColorScale
		out.ColorScale = &cp
	}
	if cf.DataBar != nil {
		cp := *cf.DataBar
		out.DataBar = &cp
	}
	if cf.IconSet != nil {
		cp := *cf.IconSet
		cp.Thresholds = append([]IconThreshold(nil), cf.IconSet.Thresholds...)
		out.IconSet = &cp
	}
	return out
}

// ConditionalDataBar describes the evaluated bar for one cell.
type ConditionalDataBar struct {
	Fraction float64
	Color    string
}

// ConditionalIcon describes the evaluated icon for one cell.
type ConditionalIcon struct {
	IconSet string
	Index   int
	Count   int
}

// ConditionalStyle is the combined conditional-formatting overlay for a cell.
type ConditionalStyle struct {
	FontColor      string
	FillColor      string
	Bold           bool
	Italic         bool
	Underline      bool
	MatchedRuleIDs []uint32
	DataBar        *ConditionalDataBar
	Icon           *ConditionalIcon
}

var iconSetIconCounts = map[string]int{
	"3Arrows": 3, "3ArrowsGray": 3, "3Flags": 3,
	"3TrafficLights1": 3, "3TrafficLights2": 3,
	"3Signs": 3, "3Symbols": 3, "3Symbols2": 3,
	"3Stars": 3, "3Triangles": 3,
	"4Arrows": 4, "4ArrowsGray": 4, "4RedToBlack": 4,
	"4Rating": 4, "4TrafficLights": 4,
	"5Arrows": 5, "5ArrowsGray": 5, "5Rating": 5,
	"5Quarters": 5, "5Boxes": 5,
}

func iconSetIconCount(name string) (int, bool) {
	n, ok := iconSetIconCounts[strings.TrimSpace(name)]
	return n, ok
}

func validConditionalBoundType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "min", "max", "num", "percent", "percentile", "formula":
		return true
	}
	return false
}

var conditionalTimePeriods = map[string]bool{
	"today": true, "yesterday": true, "tomorrow": true,
	"last7Days": true, "thisWeek": true, "lastWeek": true, "nextWeek": true,
	"thisMonth": true, "lastMonth": true, "nextMonth": true,
	"thisYear": true, "lastYear": true,
}

func validConditionalTimePeriod(s string) bool {
	return conditionalTimePeriods[strings.TrimSpace(s)]
}

func validConditionalType(t ConditionalFormatType) bool {
	switch t {
	case ConditionalCellValue, ConditionalExpression, ConditionalTextContains,
		ConditionalTextNotContains, ConditionalBeginsWith, ConditionalEndsWith,
		ConditionalColorScale, ConditionalFormatDataBar, ConditionalTop10,
		ConditionalAboveAverage, ConditionalDuplicateValues, ConditionalUniqueValues,
		ConditionalContainsBlanks, ConditionalNotContainsBlanks,
		ConditionalContainsErrors, ConditionalNotContainsErrors,
		ConditionalIconSet, ConditionalTimePeriod:
		return true
	}
	return false
}

func validConditionalOperator(op ConditionalOperator) bool {
	switch op {
	case ConditionalBetween, ConditionalNotBetween, ConditionalEqual, ConditionalNotEqual,
		ConditionalGreaterThan, ConditionalGreaterThanOrEqual, ConditionalLessThan,
		ConditionalLessThanOrEqual:
		return true
	}
	return false
}

func (wb *Workbook) nextConditionalIDLocked() uint32 {
	var max uint32
	for id := range wb.conditionalFormats {
		if id > max {
			max = id
		}
	}
	return max + 1
}

func (wb *Workbook) nextConditionalPriorityLocked() int {
	maxPriority := 0
	for _, cf := range wb.conditionalFormats {
		if cf.Priority > maxPriority {
			maxPriority = cf.Priority
		}
	}
	return maxPriority + 1
}

// SetConditionalFormat adds or replaces a conditional-formatting rule. A zero
// ID adds a new rule; Priority <= 0 is assigned after existing rules (or keeps
// the existing rule's priority when updating).
func (wb *Workbook) SetConditionalFormat(cf ConditionalFormat) (uint32, error) {
	cf = cf.clone()
	if cf.Type == "" {
		cf.Type = ConditionalCellValue
	}
	if !validConditionalType(cf.Type) {
		return 0, fmt.Errorf("engine: invalid conditional format type %q", cf.Type)
	}
	if cf.Type == ConditionalCellValue {
		if cf.Operator == "" {
			cf.Operator = ConditionalEqual
		}
		if !validConditionalOperator(cf.Operator) {
			return 0, fmt.Errorf("engine: invalid conditional operator %q", cf.Operator)
		}
		if strings.TrimSpace(cf.Formula1) == "" {
			return 0, fmt.Errorf("engine: conditional cellValue rule requires Formula1")
		}
		if (cf.Operator == ConditionalBetween || cf.Operator == ConditionalNotBetween) &&
			strings.TrimSpace(cf.Formula2) == "" {
			return 0, fmt.Errorf("engine: conditional between rule requires Formula2")
		}
	}
	if cf.Type == ConditionalExpression && strings.TrimSpace(cf.Formula1) == "" {
		return 0, fmt.Errorf("engine: conditional expression rule requires Formula1")
	}
	if (cf.Type == ConditionalTextContains || cf.Type == ConditionalTextNotContains ||
		cf.Type == ConditionalBeginsWith || cf.Type == ConditionalEndsWith) && cf.Text == "" {
		return 0, fmt.Errorf("engine: conditional text rule requires Text")
	}
	if cf.Type == ConditionalColorScale && cf.ColorScale == nil {
		return 0, fmt.Errorf("engine: conditional colorScale rule requires ColorScale")
	}
	if cf.Type == ConditionalFormatDataBar && cf.DataBar == nil {
		return 0, fmt.Errorf("engine: conditional dataBar rule requires DataBar")
	}
	if cf.Type == ConditionalIconSet {
		if cf.IconSet == nil {
			return 0, fmt.Errorf("engine: conditional iconSet rule requires IconSet")
		}
		if strings.TrimSpace(cf.IconSet.IconSet) == "" {
			cf.IconSet.IconSet = "3TrafficLights1"
		}
		count, ok := iconSetIconCount(cf.IconSet.IconSet)
		if !ok {
			return 0, fmt.Errorf("engine: invalid conditional icon set %q", cf.IconSet.IconSet)
		}
		if len(cf.IconSet.Thresholds) != count {
			return 0, fmt.Errorf("engine: conditional icon set %q requires %d thresholds", cf.IconSet.IconSet, count)
		}
		for _, th := range cf.IconSet.Thresholds {
			if !validConditionalBoundType(th.Type) {
				return 0, fmt.Errorf("engine: invalid conditional icon threshold type %q", th.Type)
			}
		}
	}
	if cf.Type == ConditionalTimePeriod {
		cf.TimePeriod = strings.TrimSpace(cf.TimePeriod)
		if !validConditionalTimePeriod(cf.TimePeriod) {
			return 0, fmt.Errorf("engine: invalid conditional time period %q", cf.TimePeriod)
		}
	}
	if cf.Type == ConditionalTop10 {
		if cf.Rank == 0 {
			cf.Rank = 10
		}
		if cf.Rank < 1 || cf.Rank > 1000 {
			return 0, fmt.Errorf("engine: conditional top10 rank %d out of range", cf.Rank)
		}
	}
	if cf.Type == ConditionalAboveAverage && (cf.StdDev < -3 || cf.StdDev > 3) {
		return 0, fmt.Errorf("engine: conditional aboveAverage stdDev %d out of range", cf.StdDev)
	}
	r1, r2 := cf.R1, cf.R2
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	c1, c2 := cf.C1, cf.C2
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
		return 0, fmt.Errorf("engine: conditional format range out of bounds")
	}
	cf.R1, cf.C1, cf.R2, cf.C2 = r1, c1, r2, c2
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(cf.Sheet) >= len(wb.sheets) {
		return 0, fmt.Errorf("engine: sheet %d does not exist", cf.Sheet)
	}
	if cf.ID == 0 {
		cf.ID = wb.nextConditionalIDLocked()
	} else if _, ok := wb.conditionalFormats[cf.ID]; !ok {
		return 0, fmt.Errorf("engine: conditional format %d does not exist", cf.ID)
	}
	if cf.Priority <= 0 {
		if old, ok := wb.conditionalFormats[cf.ID]; ok && old.Priority > 0 {
			cf.Priority = old.Priority
		} else {
			cf.Priority = wb.nextConditionalPriorityLocked()
		}
	}
	pre := wb.beginFullEditLocked()
	wb.conditionalFormats[cf.ID] = cf.clone()
	wb.publishLocked()
	wb.commitFullEditLocked("SetConditionalFormat", pre)
	return cf.ID, nil
}

// DeleteConditionalFormat removes a conditional-formatting rule by id.
func (wb *Workbook) DeleteConditionalFormat(id uint32) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.conditionalFormats[id]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.conditionalFormats, id)
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteConditionalFormat", pre)
	return true
}

// ConditionalFormat looks up one conditional-formatting rule by id.
func (wb *Workbook) ConditionalFormat(id uint32) (ConditionalFormat, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	cf, ok := wb.conditionalFormats[id]
	return cf.clone(), ok
}

// ConditionalFormats returns all rules sorted by sheet, priority, and id.
func (wb *Workbook) ConditionalFormats() []ConditionalFormat {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.conditionalFormatsListLocked()
}

func (wb *Workbook) conditionalFormatsListLocked() []ConditionalFormat {
	out := make([]ConditionalFormat, 0, len(wb.conditionalFormats))
	for _, cf := range wb.conditionalFormats {
		out = append(out, cf.clone())
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sheet != out[j].Sheet {
			return out[i].Sheet < out[j].Sheet
		}
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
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

// ConditionalFormatsAt returns the rules covering a coordinate in evaluation
// order.
func (wb *Workbook) ConditionalFormatsAt(coord cell.Coord) []ConditionalFormat {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.conditionalFormatsAtLocked(coord)
}

func (wb *Workbook) conditionalFormatsAtLocked(coord cell.Coord) []ConditionalFormat {
	var out []ConditionalFormat
	for _, cf := range wb.conditionalFormats {
		if cf.Sheet == coord.Sheet() && coordInRect(coord, formula.RangeRect{Sheet: cf.Sheet, R1: cf.R1, C1: cf.C1, R2: cf.R2, C2: cf.C2}) {
			out = append(out, cf.clone())
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// ConditionalStyleAt evaluates all conditional-formatting rules covering coord
// and returns their combined style overlay.
func (wb *Workbook) ConditionalStyleAt(coord cell.Coord) ConditionalStyle {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.conditionalStyleAtLocked(coord, nil)
}

// ConditionalStyles evaluates conditional formatting over a rectangle. Only
// cells with at least one matching rule are included in the result.
func (wb *Workbook) ConditionalStyles(sheet uint16, r1, c1, r2, c2 uint32) (map[cell.Coord]ConditionalStyle, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return nil, fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
		return nil, fmt.Errorf("engine: conditional style range out of bounds")
	}
	cache := make(map[uint32]condNumericStats)
	out := make(map[cell.Coord]ConditionalStyle)
	for r := r1; r <= r2; r++ {
		for c := c1; c <= c2; c++ {
			coord := cell.MakeCoord(sheet, r, c)
			st := wb.conditionalStyleAtLocked(coord, cache)
			if len(st.MatchedRuleIDs) > 0 {
				out[coord] = st
			}
		}
	}
	return out, nil
}

// ConditionalStyleAt evaluates conditional formatting on a snapshot.
func (s *Snapshot) ConditionalStyleAt(coord cell.Coord) ConditionalStyle {
	return s.conditionalStyleAtSnapshot(coord, nil)
}

// ConditionalStyles evaluates conditional formatting over a snapshot rectangle.
func (s *Snapshot) ConditionalStyles(sheet uint16, r1, c1, r2, c2 uint32) (map[cell.Coord]ConditionalStyle, error) {
	if int(sheet) >= len(s.Sheets) {
		return nil, fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
		return nil, fmt.Errorf("engine: conditional style range out of bounds")
	}
	cache := make(map[uint32]condNumericStats)
	out := make(map[cell.Coord]ConditionalStyle)
	for r := r1; r <= r2; r++ {
		for c := c1; c <= c2; c++ {
			coord := cell.MakeCoord(sheet, r, c)
			st := s.conditionalStyleAtSnapshot(coord, cache)
			if len(st.MatchedRuleIDs) > 0 {
				out[coord] = st
			}
		}
	}
	return out, nil
}

// ConditionalFormatsAt returns rules covering coord on a snapshot.
func (s *Snapshot) ConditionalFormatsAt(coord cell.Coord) []ConditionalFormat {
	var out []ConditionalFormat
	for _, cf := range s.ConditionalFormats {
		if cf.Sheet == coord.Sheet() && coordInRect(coord, formula.RangeRect{Sheet: cf.Sheet, R1: cf.R1, C1: cf.C1, R2: cf.R2, C2: cf.C2}) {
			out = append(out, cf.clone())
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out
}

type condNumericStats struct {
	min, max float64
	avg      float64
	stdDev   float64
	sorted   []float64
	counts   map[string]int
	ok       bool
}

type condEvalContext struct {
	cellAt        func(cell.Coord) cell.CellValue
	resolveString func(uint32) string
	shiftFormula  func(text string, sheet uint16, coord cell.Coord, anchorRow, anchorCol uint32) (string, error)
	evalScalar    func(text string, sheet uint16, coord cell.Coord, overlay *auxOverride) (cell.CellValue, error)
	evalNumber    func(text string, sheet uint16, coord cell.Coord) (float64, error)
	now           func() time.Time
	dateSystem    cell.DateSystem
}

func (wb *Workbook) condEvalContextLocked() condEvalContext {
	now := wb.clock
	if now == nil {
		now = time.Now
	}
	return condEvalContext{
		cellAt:        func(c cell.Coord) cell.CellValue { return liveSource{wb: wb}.CellAt(c) },
		resolveString: wb.in.Get,
		shiftFormula: func(text string, sheet uint16, coord cell.Coord, ar, ac uint32) (string, error) {
			return wb.shiftAuxFormulaLocked(text, sheet, coord, ar, ac)
		},
		evalScalar: func(text string, sheet uint16, coord cell.Coord, ov *auxOverride) (cell.CellValue, error) {
			return wb.evalAuxScalarLocked(text, sheet, coord, ov)
		},
		evalNumber: func(text string, sheet uint16, coord cell.Coord) (float64, error) {
			return wb.evalAuxNumberLocked(text, sheet, coord)
		},
		now:        now,
		dateSystem: wb.dateSystemLocked(),
	}
}

func (s *Snapshot) condEvalContext() condEvalContext {
	now := s.Clock
	if now == nil {
		now = time.Now
	}
	return condEvalContext{
		cellAt:        s.CellAt,
		resolveString: s.In.Get,
		shiftFormula: func(text string, sheet uint16, coord cell.Coord, ar, ac uint32) (string, error) {
			dr := int(coord.Row()) - int(ar)
			dc := int(coord.Col()) - int(ac)
			if dr == 0 && dc == 0 {
				return text, nil
			}
			return formula.ShiftFormula(text, sheet, snapshotSheetResolver{s}, dr, dc)
		},
		evalScalar: func(text string, sheet uint16, coord cell.Coord, ov *auxOverride) (cell.CellValue, error) {
			vals, err := snapshotAuxValues(s, text, sheet, coord, ov)
			if err != nil {
				return cell.CellValue{}, err
			}
			if len(vals) == 0 {
				return cell.NewEmpty(), nil
			}
			return vals[0], nil
		},
		evalNumber: func(text string, sheet uint16, coord cell.Coord) (float64, error) {
			v, err := snapshotAuxScalar(s, text, sheet, coord, nil)
			if err != nil {
				return 0, err
			}
			if v.Type == cell.TypeError {
				return 0, fmt.Errorf("formula error %s", v.Err.Literal())
			}
			f, ec := cell.ToNumber(v, s.In.Get)
			if ec != cell.ErrNone {
				return 0, fmt.Errorf("not numeric")
			}
			return f, nil
		},
		now:        now,
		dateSystem: snapshotDateSystem(s),
	}
}

func snapshotDateSystem(s *Snapshot) cell.DateSystem {
	if s.Date1904 {
		return cell.Date1904
	}
	return cell.Date1900
}

func (wb *Workbook) conditionalStyleAtLocked(coord cell.Coord, cache map[uint32]condNumericStats) ConditionalStyle {
	ctx := wb.condEvalContextLocked()
	value := ctx.cellAt(coord)
	var out ConditionalStyle
	for _, cf := range wb.conditionalFormatsAtLocked(coord) {
		matched, applied := conditionalRuleMatch(ctx, cf, coord, value, cache)
		if !matched {
			continue
		}
		applyConditionalStyle(&out, cf, applied)
		out.MatchedRuleIDs = append(out.MatchedRuleIDs, cf.ID)
		if cf.StopIfTrue {
			break
		}
	}
	return out
}

func (s *Snapshot) conditionalStyleAtSnapshot(coord cell.Coord, cache map[uint32]condNumericStats) ConditionalStyle {
	ctx := s.condEvalContext()
	value := s.CellAt(coord)
	var out ConditionalStyle
	for _, cf := range s.ConditionalFormatsAt(coord) {
		matched, applied := conditionalRuleMatch(ctx, cf, coord, value, cache)
		if !matched {
			continue
		}
		applyConditionalStyle(&out, cf, applied)
		out.MatchedRuleIDs = append(out.MatchedRuleIDs, cf.ID)
		if cf.StopIfTrue {
			break
		}
	}
	return out
}

type conditionalApplied struct {
	fillColor string
	dataBar   *ConditionalDataBar
	icon      *ConditionalIcon
}

func applyConditionalStyle(out *ConditionalStyle, cf ConditionalFormat, applied conditionalApplied) {
	if cf.Style.FontColor != "" {
		out.FontColor = cf.Style.FontColor
	}
	if cf.Style.FillColor != "" {
		out.FillColor = cf.Style.FillColor
	}
	if cf.Style.Bold {
		out.Bold = true
	}
	if cf.Style.Italic {
		out.Italic = true
	}
	if cf.Style.Underline {
		out.Underline = true
	}
	if applied.fillColor != "" {
		out.FillColor = applied.fillColor
	}
	if applied.dataBar != nil {
		out.DataBar = applied.dataBar
	}
	if applied.icon != nil {
		out.Icon = applied.icon
	}
}

func conditionalRuleMatch(ctx condEvalContext, cf ConditionalFormat, coord cell.Coord, value cell.CellValue, cache map[uint32]condNumericStats) (bool, conditionalApplied) {
	switch cf.Type {
	case ConditionalColorScale:
		stats, ok := conditionalStats(ctx.cellAt, ctx.resolveString, cf, cache)
		if !ok {
			return false, conditionalApplied{}
		}
		v, ok := conditionalNumericValue(value)
		if !ok {
			return false, conditionalApplied{}
		}
		color, err := conditionalColorScaleColor(ctx, cf, cf.ColorScale, stats, coord, v)
		if err != nil {
			return false, conditionalApplied{}
		}
		return true, conditionalApplied{fillColor: color}
	case ConditionalFormatDataBar:
		stats, ok := conditionalStats(ctx.cellAt, ctx.resolveString, cf, cache)
		if !ok {
			return false, conditionalApplied{}
		}
		v, ok := conditionalNumericValue(value)
		if !ok {
			return false, conditionalApplied{}
		}
		rule := cf.DataBar
		minV, err := conditionalBoundValue(ctx, cf, rule.MinType, rule.MinValue, stats, coord, "min")
		if err != nil {
			return false, conditionalApplied{}
		}
		maxV, err := conditionalBoundValue(ctx, cf, rule.MaxType, rule.MaxValue, stats, coord, "max")
		if err != nil {
			return false, conditionalApplied{}
		}
		if minV > maxV {
			minV, maxV = maxV, minV
		}
		frac := 0.0
		if maxV > minV {
			frac = (v - minV) / (maxV - minV)
		} else if v >= maxV {
			frac = 1
		}
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		color := rule.Color
		if color == "" {
			color = "#4E79A7"
		}
		return true, conditionalApplied{dataBar: &ConditionalDataBar{Fraction: frac, Color: color}}
	case ConditionalCellValue:
		return conditionalCellValueMatches(ctx, cf, coord, value), conditionalApplied{}
	case ConditionalExpression:
		return conditionalExpressionMatches(ctx, cf, coord), conditionalApplied{}
	case ConditionalTextContains, ConditionalTextNotContains, ConditionalBeginsWith, ConditionalEndsWith:
		return conditionalTextMatches(ctx, cf, value), conditionalApplied{}
	case ConditionalTop10:
		return conditionalTop10Matches(ctx, cf, value, cache), conditionalApplied{}
	case ConditionalAboveAverage:
		return conditionalAboveAverageMatches(ctx, cf, value, cache), conditionalApplied{}
	case ConditionalDuplicateValues, ConditionalUniqueValues:
		return conditionalDuplicateMatches(ctx, cf, value, cache), conditionalApplied{}
	case ConditionalContainsBlanks, ConditionalNotContainsBlanks:
		blank := conditionalIsBlank(ctx, value)
		if cf.Type == ConditionalContainsBlanks {
			return blank, conditionalApplied{}
		}
		return !blank, conditionalApplied{}
	case ConditionalContainsErrors, ConditionalNotContainsErrors:
		isErr := value.Type == cell.TypeError
		if cf.Type == ConditionalContainsErrors {
			return isErr, conditionalApplied{}
		}
		return !isErr, conditionalApplied{}
	case ConditionalIconSet:
		icon, ok := conditionalIconMatch(ctx, cf, coord, value, cache)
		if !ok {
			return false, conditionalApplied{}
		}
		return true, conditionalApplied{icon: icon}
	case ConditionalTimePeriod:
		return conditionalTimePeriodMatches(ctx, cf, value), conditionalApplied{}
	}
	return false, conditionalApplied{}
}

func conditionalIconMatch(ctx condEvalContext, cf ConditionalFormat, coord cell.Coord, value cell.CellValue, cache map[uint32]condNumericStats) (*ConditionalIcon, bool) {
	rule := cf.IconSet
	if rule == nil {
		return nil, false
	}
	v, ok := conditionalNumericValue(value)
	if !ok {
		return nil, false
	}
	stats, ok := conditionalStats(ctx.cellAt, ctx.resolveString, cf, cache)
	if !ok {
		return nil, false
	}
	count, ok := iconSetIconCount(rule.IconSet)
	if !ok || len(rule.Thresholds) != count {
		return nil, false
	}
	bounds := make([]float64, count)
	for i, th := range rule.Thresholds {
		bound, err := conditionalBoundValue(ctx, cf, th.Type, th.Value, stats, coord, "min")
		if err != nil {
			return nil, false
		}
		bounds[i] = bound
	}
	idx := 0
	for i := count - 1; i >= 1; i-- {
		if v >= bounds[i] {
			idx = i
			break
		}
	}
	if rule.Reverse {
		idx = count - 1 - idx
	}
	return &ConditionalIcon{IconSet: rule.IconSet, Index: idx, Count: count}, true
}

func conditionalTimePeriodMatches(ctx condEvalContext, cf ConditionalFormat, value cell.CellValue) bool {
	v, ok := conditionalNumericValue(value)
	if !ok {
		return false
	}
	now := ctx.now()
	if now.IsZero() {
		now = time.Now()
	}
	return matchesDatePeriod(cf.TimePeriod, math.Floor(v), now, ctx.dateSystem)
}

// matchesDatePeriod evaluates OOXML timePeriod and dynamicFilter date
// memberships against a numeric serial value.
func matchesDatePeriod(period string, v float64, now time.Time, sys cell.DateSystem) bool {
	y, m, d := now.Date()
	todayTime := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	toSerial := func(t time.Time) (float64, bool) {
		s, ec := cell.DateToSerialSys(sys, t.Year(), int(t.Month()), t.Day())
		if ec != cell.ErrNone {
			return 0, false
		}
		return float64(s), true
	}
	today, ok := toSerial(todayTime)
	if !ok {
		return false
	}
	switch period {
	case "today":
		return v == today
	case "yesterday":
		return v == today-1
	case "tomorrow":
		return v == today+1
	case "last7Days":
		return v >= today-6 && v <= today
	case "thisWeek", "lastWeek", "nextWeek":
		start := today - float64(int(todayTime.Weekday()))
		switch period {
		case "lastWeek":
			start -= 7
		case "nextWeek":
			start += 7
		}
		return v >= start && v < start+7
	case "thisMonth", "lastMonth", "nextMonth":
		start := time.Date(y, m, 1, 0, 0, 0, 0, now.Location())
		switch period {
		case "lastMonth":
			start = time.Date(y, m-1, 1, 0, 0, 0, 0, now.Location())
		case "nextMonth":
			start = time.Date(y, m+1, 1, 0, 0, 0, 0, now.Location())
		}
		end := time.Date(start.Year(), start.Month()+1, 1, 0, 0, 0, 0, now.Location())
		s1, ok1 := toSerial(start)
		s2, ok2 := toSerial(end)
		return ok1 && ok2 && v >= s1 && v < s2
	case "thisQuarter", "lastQuarter", "nextQuarter":
		qIndex := y*4 + (int(m)-1)/3
		switch period {
		case "lastQuarter":
			qIndex--
		case "nextQuarter":
			qIndex++
		}
		qy := qIndex / 4
		qMonth := time.Month((qIndex%4)*3 + 1)
		start := time.Date(qy, qMonth, 1, 0, 0, 0, 0, now.Location())
		end := time.Date(qy, qMonth+3, 1, 0, 0, 0, 0, now.Location())
		s1, ok1 := toSerial(start)
		s2, ok2 := toSerial(end)
		return ok1 && ok2 && v >= s1 && v < s2
	case "thisYear", "lastYear", "nextYear":
		startYear := y
		switch period {
		case "lastYear":
			startYear--
		case "nextYear":
			startYear++
		}
		s1, ok1 := toSerial(time.Date(startYear, 1, 1, 0, 0, 0, 0, now.Location()))
		s2, ok2 := toSerial(time.Date(startYear+1, 1, 1, 0, 0, 0, 0, now.Location()))
		return ok1 && ok2 && v >= s1 && v < s2
	case "yearToDate":
		s1, ok1 := toSerial(time.Date(y, 1, 1, 0, 0, 0, 0, now.Location()))
		return ok1 && v >= s1 && v <= today
	}
	if strings.HasPrefix(period, "Q") && len(period) == 2 {
		if n, err := strconv.Atoi(period[1:]); err == nil && n >= 1 && n <= 4 {
			cy, cm, _, ec := cell.SerialToDateSys(sys, v)
			return ec == cell.ErrNone && cy != 0 && (cm-1)/3+1 == n
		}
	}
	if strings.HasPrefix(period, "M") {
		if n, err := strconv.Atoi(period[1:]); err == nil && n >= 1 && n <= 12 {
			_, cm, _, ec := cell.SerialToDateSys(sys, v)
			return ec == cell.ErrNone && cm == n
		}
	}
	return false
}

func conditionalTop10Matches(ctx condEvalContext, cf ConditionalFormat, value cell.CellValue, cache map[uint32]condNumericStats) bool {
	stats, ok := conditionalStats(ctx.cellAt, ctx.resolveString, cf, cache)
	if !ok {
		return false
	}
	v, ok := conditionalNumericValue(value)
	if !ok {
		return false
	}
	n := len(stats.sorted)
	count := cf.Rank
	if count <= 0 {
		count = 10
	}
	if cf.Percent {
		count = int(math.Ceil(float64(n) * float64(count) / 100.0))
		if count < 1 {
			count = 1
		}
	}
	if count > n {
		count = n
	}
	if cf.Bottom {
		return v <= stats.sorted[count-1]
	}
	return v >= stats.sorted[n-count]
}

func conditionalAboveAverageMatches(ctx condEvalContext, cf ConditionalFormat, value cell.CellValue, cache map[uint32]condNumericStats) bool {
	stats, ok := conditionalStats(ctx.cellAt, ctx.resolveString, cf, cache)
	if !ok {
		return false
	}
	v, ok := conditionalNumericValue(value)
	if !ok {
		return false
	}
	offset := float64(cf.StdDev) * stats.stdDev
	threshold := stats.avg + offset
	if cf.BelowAverage {
		threshold = stats.avg - offset
	}
	if cf.EqualAverage {
		if cf.BelowAverage {
			return v <= threshold
		}
		return v >= threshold
	}
	if cf.BelowAverage {
		return v < threshold
	}
	return v > threshold
}

func conditionalDuplicateMatches(ctx condEvalContext, cf ConditionalFormat, value cell.CellValue, cache map[uint32]condNumericStats) bool {
	stats, _ := conditionalStats(ctx.cellAt, ctx.resolveString, cf, cache)
	key, ok := conditionalValueKey(value, ctx.resolveString)
	if !ok {
		return false
	}
	count := stats.counts[key]
	if cf.Type == ConditionalDuplicateValues {
		return count > 1
	}
	return count == 1
}

func conditionalIsBlank(ctx condEvalContext, value cell.CellValue) bool {
	if value.Type == cell.TypeEmpty {
		return true
	}
	if value.Type == cell.TypeString {
		return ctx.resolveString(value.Handle) == ""
	}
	return false
}

func conditionalValueKey(v cell.CellValue, resolveString func(uint32) string) (string, bool) {
	switch v.Type {
	case cell.TypeEmpty:
		return "", false
	case cell.TypeNumber:
		if math.IsNaN(v.Num) || math.IsInf(v.Num, 0) {
			return "", false
		}
		return "n:" + strconv.FormatFloat(v.Num, 'g', -1, 64), true
	case cell.TypeBool:
		return fmt.Sprintf("b:%t", v.Bool), true
	case cell.TypeString:
		s := resolveString(v.Handle)
		if s == "" {
			return "", false
		}
		return "s:" + strings.ToLower(s), true
	case cell.TypeError:
		return "e:" + strconv.Itoa(int(v.Err)), true
	default:
		return "", false
	}
}

func conditionalStats(cellAt func(cell.Coord) cell.CellValue, resolveString func(uint32) string, cf ConditionalFormat, cache map[uint32]condNumericStats) (condNumericStats, bool) {
	if cache != nil {
		if st, ok := cache[cf.ID]; ok {
			return st, st.ok
		}
	}
	var vals []float64
	counts := make(map[string]int)
	for r := cf.R1; r <= cf.R2; r++ {
		for c := cf.C1; c <= cf.C2; c++ {
			v := cellAt(cell.MakeCoord(cf.Sheet, r, c))
			if key, ok := conditionalValueKey(v, resolveString); ok {
				counts[key]++
			}
			if v.Type == cell.TypeNumber && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0) {
				vals = append(vals, v.Num)
			}
		}
	}
	st := condNumericStats{ok: len(vals) > 0, counts: counts}
	if st.ok {
		sort.Float64s(vals)
		st.sorted = vals
		st.min, st.max = vals[0], vals[len(vals)-1]
		sum := 0.0
		for _, v := range vals {
			sum += v
		}
		st.avg = sum / float64(len(vals))
		var sq float64
		for _, v := range vals {
			d := v - st.avg
			sq += d * d
		}
		st.stdDev = math.Sqrt(sq / float64(len(vals)))
	}
	if cache != nil {
		cache[cf.ID] = st
	}
	return st, st.ok
}

func conditionalNumericValue(v cell.CellValue) (float64, bool) {
	if v.Type == cell.TypeNumber && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0) {
		return v.Num, true
	}
	return 0, false
}

func conditionalBoundValue(ctx condEvalContext, cf ConditionalFormat, kind, expr string, stats condNumericStats, coord cell.Coord, defaultKind string) (float64, error) {
	if strings.TrimSpace(kind) == "" {
		kind = defaultKind
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "min":
		return stats.min, nil
	case "max":
		return stats.max, nil
	case "num":
		return strconv.ParseFloat(strings.TrimSpace(expr), 64)
	case "percent":
		p, err := strconv.ParseFloat(strings.TrimSpace(expr), 64)
		if err != nil {
			return 0, err
		}
		return stats.min + (p/100.0)*(stats.max-stats.min), nil
	case "percentile":
		p, err := strconv.ParseFloat(strings.TrimSpace(expr), 64)
		if err != nil {
			return 0, err
		}
		if len(stats.sorted) == 0 {
			return stats.min, nil
		}
		pos := (p / 100.0) * float64(len(stats.sorted)-1)
		if pos <= 0 {
			return stats.sorted[0], nil
		}
		if pos >= float64(len(stats.sorted)-1) {
			return stats.sorted[len(stats.sorted)-1], nil
		}
		lo := int(math.Floor(pos))
		frac := pos - float64(lo)
		return stats.sorted[lo]*(1-frac) + stats.sorted[lo+1]*frac, nil
	case "formula":
		return ctx.evalNumber(expr, cf.Sheet, coord)
	}
	return 0, fmt.Errorf("unsupported conditional bound type %q", kind)
}

func conditionalColorScaleColor(ctx condEvalContext, cf ConditionalFormat, rule *ColorScaleRule, stats condNumericStats, coord cell.Coord, v float64) (string, error) {
	minV, err := conditionalBoundValue(ctx, cf, rule.MinType, rule.MinValue, stats, coord, "min")
	if err != nil {
		return "", err
	}
	maxV, err := conditionalBoundValue(ctx, cf, rule.MaxType, rule.MaxValue, stats, coord, "max")
	if err != nil {
		return "", err
	}
	if minV > maxV {
		minV, maxV = maxV, minV
	}
	minColor := rule.MinColor
	if minColor == "" {
		minColor = "#F8696B"
	}
	maxColor := rule.MaxColor
	if maxColor == "" {
		maxColor = "#63BE7B"
	}
	if maxV <= minV {
		return minColor, nil
	}
	if rule.MidColor == "" {
		t := (v - minV) / (maxV - minV)
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		return interpolateHexColor(minColor, maxColor, t), nil
	}
	midV, err := conditionalBoundValue(ctx, cf, rule.MidType, rule.MidValue, stats, coord, "percentile")
	if err != nil {
		return "", err
	}
	if midV <= minV || midV >= maxV {
		midV = (minV + maxV) / 2
	}
	if v <= midV {
		t := (v - minV) / (midV - minV)
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		return interpolateHexColor(minColor, rule.MidColor, t), nil
	}
	t := (v - midV) / (maxV - midV)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return interpolateHexColor(rule.MidColor, maxColor, t), nil
}

func parseHexRGB(s string) (int, int, int, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 8 {
		s = s[2:]
	}
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return 0, 0, 0, false
	}
	r, err1 := strconv.ParseInt(s[0:2], 16, 32)
	g, err2 := strconv.ParseInt(s[2:4], 16, 32)
	b, err3 := strconv.ParseInt(s[4:6], 16, 32)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return int(r), int(g), int(b), true
}

func interpolateHexColor(a, b string, t float64) string {
	ar, ag, ab, aok := parseHexRGB(a)
	br, bg, bb, bok := parseHexRGB(b)
	if !aok {
		ar, ag, ab = 0, 0, 0
	}
	if !bok {
		br, bg, bb = 255, 255, 255
	}
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	mix := func(x, y int) int { return int(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return fmt.Sprintf("#%02X%02X%02X", mix(ar, br), mix(ag, bg), mix(ab, bb))
}

func conditionalCellValueMatches(ctx condEvalContext, cf ConditionalFormat, coord cell.Coord, value cell.CellValue) bool {
	text1, err := ctx.shiftFormula(cf.Formula1, cf.Sheet, coord, cf.R1, cf.C1)
	if err != nil {
		return false
	}
	v1, err := ctx.evalScalar(text1, cf.Sheet, coord, &auxOverride{coord: coord, value: value})
	if err != nil || v1.Type == cell.TypeError {
		return false
	}
	cmp1, ok := compareConditionalValues(ctx, value, v1)
	if !ok {
		return false
	}
	if cf.Operator == ConditionalBetween || cf.Operator == ConditionalNotBetween {
		text2, err := ctx.shiftFormula(cf.Formula2, cf.Sheet, coord, cf.R1, cf.C1)
		if err != nil {
			return false
		}
		v2, err := ctx.evalScalar(text2, cf.Sheet, coord, &auxOverride{coord: coord, value: value})
		if err != nil || v2.Type == cell.TypeError {
			return false
		}
		cmp2, ok := compareConditionalValues(ctx, value, v2)
		if !ok {
			return false
		}
		orderCmp, orderOK := compareConditionalValues(ctx, v1, v2)
		if !orderOK {
			return false
		}
		var in bool
		if orderCmp <= 0 {
			in = cmp1 >= 0 && cmp2 <= 0
		} else {
			in = cmp2 >= 0 && cmp1 <= 0
		}
		if cf.Operator == ConditionalBetween {
			return in
		}
		return !in
	}
	switch cf.Operator {
	case ConditionalEqual:
		return cmp1 == 0
	case ConditionalNotEqual:
		return cmp1 != 0
	case ConditionalGreaterThan:
		return cmp1 > 0
	case ConditionalGreaterThanOrEqual:
		return cmp1 >= 0
	case ConditionalLessThan:
		return cmp1 < 0
	case ConditionalLessThanOrEqual:
		return cmp1 <= 0
	}
	return false
}

func compareConditionalValues(ctx condEvalContext, a, b cell.CellValue) (int, bool) {
	if a.Type == cell.TypeNumber && b.Type == cell.TypeNumber {
		switch {
		case a.Num < b.Num:
			return -1, true
		case a.Num > b.Num:
			return 1, true
		default:
			return 0, true
		}
	}
	if a.Type == cell.TypeBool && b.Type == cell.TypeBool {
		ba, bb := 0, 0
		if a.Bool {
			ba = 1
		}
		if b.Bool {
			bb = 1
		}
		return ba - bb, true
	}
	as, aec := cell.ToString(a, ctx.resolveString)
	bs, bec := cell.ToString(b, ctx.resolveString)
	if aec != cell.ErrNone || bec != cell.ErrNone {
		return 0, false
	}
	return strings.Compare(strings.ToLower(as), strings.ToLower(bs)), true
}

func conditionalExpressionMatches(ctx condEvalContext, cf ConditionalFormat, coord cell.Coord) bool {
	text, err := ctx.shiftFormula(cf.Formula1, cf.Sheet, coord, cf.R1, cf.C1)
	if err != nil {
		return false
	}
	res, err := ctx.evalScalar(text, cf.Sheet, coord, nil)
	if err != nil || res.Type == cell.TypeError {
		return false
	}
	b, ec := cell.ToBool(res, ctx.resolveString)
	return ec == cell.ErrNone && b
}

func conditionalTextMatches(ctx condEvalContext, cf ConditionalFormat, value cell.CellValue) bool {
	s, ec := cell.ToString(value, ctx.resolveString)
	if ec != cell.ErrNone {
		return false
	}
	hay := strings.ToLower(s)
	needle := strings.ToLower(cf.Text)
	switch cf.Type {
	case ConditionalTextContains:
		return strings.Contains(hay, needle)
	case ConditionalTextNotContains:
		return !strings.Contains(hay, needle)
	case ConditionalBeginsWith:
		return strings.HasPrefix(hay, needle)
	case ConditionalEndsWith:
		return strings.HasSuffix(hay, needle)
	}
	return false
}

// snapshot formula evaluation helpers (used by snapshot conditional styling).

type snapshotSheetResolver struct{ s *Snapshot }

func (r snapshotSheetResolver) SheetID(name string) (uint16, bool) {
	want := strings.ToLower(name)
	for _, sh := range r.s.Sheets {
		if strings.ToLower(sh.Name) == want {
			return sh.ID, true
		}
	}
	trimmed := strings.ToLower(strings.TrimSpace(name))
	if trimmed == want {
		return 0, false
	}
	for _, sh := range r.s.Sheets {
		if strings.ToLower(sh.Name) == trimmed {
			return sh.ID, true
		}
	}
	return 0, false
}

func (r snapshotSheetResolver) SheetName(id uint16) string {
	for _, sh := range r.s.Sheets {
		if sh.ID == id {
			return sh.Name
		}
	}
	return ""
}

type snapshotNameResolver struct {
	s     *Snapshot
	cache map[string]formula.NameBinding
}

func (r *snapshotNameResolver) ResolveName(sheet uint16, name string) (formula.NameBinding, bool) {
	want := strings.ToUpper(strings.TrimSpace(name))
	// Sheet-local first, then workbook-global.
	var found *DefinedName
	for i := range r.s.Names {
		n := &r.s.Names[i]
		if strings.EqualFold(n.Name, want) && n.Sheet == int(sheet) {
			found = n
			break
		}
	}
	if found == nil {
		for i := range r.s.Names {
			n := &r.s.Names[i]
			if strings.EqualFold(n.Name, want) && n.Sheet < 0 {
				found = n
				break
			}
		}
	}
	if found == nil || found.Opaque {
		return formula.NameBinding{}, false
	}
	key := want
	ctxSheet := uint16(0)
	if found.Sheet >= 0 {
		key = fmt.Sprintf("%d!%s", found.Sheet, want)
		ctxSheet = uint16(found.Sheet)
	}
	if b, ok := r.cache[key]; ok {
		return b, true
	}
	text := found.Formula
	if !strings.HasPrefix(strings.TrimSpace(text), "=") {
		text = "=" + text
	}
	node, err := formula.ParseWithSheets(text, ctxSheet, snapshotSheetResolver{r.s})
	if err != nil {
		return formula.NameBinding{}, false
	}
	prog, err := compileDeferredFormula(node)
	if err != nil {
		return formula.NameBinding{}, false
	}
	b := formula.NameBinding{Key: key, Prog: prog}
	r.cache[key] = b
	return b, true
}

type snapshotTableResolver struct{ s *Snapshot }

func (r snapshotTableResolver) ResolveTable(name string) (formula.TableBinding, bool) {
	t, ok := r.s.Table(name)
	if !ok {
		return formula.TableBinding{}, false
	}
	return tableBinding(t), true
}

func (r snapshotTableResolver) TableAt(sheet uint16, row, col uint32) (formula.TableBinding, bool) {
	var best Table
	found := false
	for _, t := range r.s.Tables {
		if t.Sheet != sheet || row < t.R1 || row > t.R2 || col < t.C1 || col > t.C2 {
			continue
		}
		if !found || strings.ToLower(t.Name) < strings.ToLower(best.Name) {
			best = t
			found = true
		}
	}
	if !found {
		return formula.TableBinding{}, false
	}
	return tableBinding(best), true
}

func snapshotAuxValues(s *Snapshot, text string, sheet uint16, current cell.Coord, ov *auxOverride) ([]cell.CellValue, error) {
	if !strings.HasPrefix(strings.TrimSpace(text), "=") {
		text = "=" + text
	}
	node, err := formula.ParseWithSheets(text, sheet, snapshotSheetResolver{s})
	if err != nil {
		return nil, err
	}
	prog, err := compileDeferredFormula(node)
	if err != nil {
		return nil, err
	}
	base := formula.CellSource(s)
	var src formula.CellSource = base
	if ov != nil {
		src = auxOverrideSource{base: base, ov: ov}
	}
	vm := formula.NewVM(s.In, src)
	if s.Date1904 {
		vm.SetDateSystem(cell.Date1904)
	}
	vm.SetNames(&snapshotNameResolver{s: s, cache: map[string]formula.NameBinding{}})
	vm.SetTables(snapshotTableResolver{s})
	vm.SetColumnarTables(snapshotTableResolver{s})
	vm.SetRelationships(snapshotRelationshipResolver{s: s})
	vm.SetJoins(snapshotJoinResolver{s: s})
	vm.SetExternalResolver(s.ExternalResolver)
	vm.SetExternalRefResolver(selectExternalRefResolver(s.ExternalRefResolver, s.ExternalResolver, s.ExternalBookCaches))
	vm.SetPhoneticResolver(s.PhoneticResolver)
	vm.SetMeta(s)
	vm.SetRowVisibility(s)
	vm.SetColumnVisibility(s)
	vm.SetCurrentCell(current)
	raw, err := vm.RunRaw(prog)
	if err != nil {
		return nil, err
	}
	if raw.Ref != nil {
		var rects []formula.RangeRect
		if len(raw.Areas) > 0 {
			rects = raw.Areas
		} else {
			rects = []formula.RangeRect{*raw.Ref}
		}
		var out []cell.CellValue
		for _, r := range rects {
			for row := r.R1; row <= r.R2; row++ {
				for col := r.C1; col <= r.C2; col++ {
					out = append(out, src.CellAt(cell.MakeCoord(r.Sheet, row, col)))
				}
			}
		}
		return out, nil
	}
	if raw.Val.Type == cell.TypeArray {
		arr := vm.ArrayMatrixOf(raw.Val)
		if arr == nil {
			return []cell.CellValue{cell.NewError(cell.ErrValue)}, nil
		}
		return append([]cell.CellValue(nil), arr.Data...), nil
	}
	return []cell.CellValue{vm.Resolve(raw)}, nil
}

func snapshotAuxScalar(s *Snapshot, text string, sheet uint16, current cell.Coord, ov *auxOverride) (cell.CellValue, error) {
	vals, err := snapshotAuxValues(s, text, sheet, current, ov)
	if err != nil {
		return cell.CellValue{}, err
	}
	if len(vals) == 0 {
		return cell.NewEmpty(), nil
	}
	return vals[0], nil
}
