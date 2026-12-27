package engine

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// DataValidationType identifies the kind of input constraint a data-validation
// rule applies.
type DataValidationType string

const (
	DataValidationAny        DataValidationType = "any"
	DataValidationList       DataValidationType = "list"
	DataValidationWhole      DataValidationType = "whole"
	DataValidationDecimal    DataValidationType = "decimal"
	DataValidationDate       DataValidationType = "date"
	DataValidationTime       DataValidationType = "time"
	DataValidationTextLength DataValidationType = "textLength"
	DataValidationCustom     DataValidationType = "custom"
)

// DataValidationOperator is the comparison operator for whole/decimal/date/
// time/text-length validation rules.
type DataValidationOperator string

const (
	DataValidationBetween            DataValidationOperator = "between"
	DataValidationNotBetween         DataValidationOperator = "notBetween"
	DataValidationEqual              DataValidationOperator = "equal"
	DataValidationNotEqual           DataValidationOperator = "notEqual"
	DataValidationGreaterThan        DataValidationOperator = "greaterThan"
	DataValidationGreaterThanOrEqual DataValidationOperator = "greaterThanOrEqual"
	DataValidationLessThan           DataValidationOperator = "lessThan"
	DataValidationLessThanOrEqual    DataValidationOperator = "lessThanOrEqual"
)

// ValidationErrorStyle controls how a failed validation should be presented.
type ValidationErrorStyle string

const (
	ValidationErrorStop    ValidationErrorStyle = "stop"
	ValidationErrorWarning ValidationErrorStyle = "warning"
	ValidationErrorInfo    ValidationErrorStyle = "info"
)

// DataValidationIMEMode is the input-method editor mode hint for a validation
// rule (OOXML imeMode). Values mirror the OOXML ST_DataValidationImeMode
// enumeration; unknown imported values are preserved verbatim.
type DataValidationIMEMode string

const (
	DataValidationIMENoControl    DataValidationIMEMode = "noControl"
	DataValidationIMEOff          DataValidationIMEMode = "off"
	DataValidationIMEOn           DataValidationIMEMode = "on"
	DataValidationIMEDisabled     DataValidationIMEMode = "disabled"
	DataValidationIMEHiragana     DataValidationIMEMode = "hiragana"
	DataValidationIMEKatakana     DataValidationIMEMode = "katakana"
	DataValidationIMEHalfKatakana DataValidationIMEMode = "halfKatakana"
	DataValidationIMEFullKatakana DataValidationIMEMode = "fullKatakana"
	DataValidationIMEHalfHiragana DataValidationIMEMode = "halfHiragana"
	DataValidationIMEFullHiragana DataValidationIMEMode = "fullHiragana"
)

// DataValidation is one input-validation rule attached to a sheet rectangle.
// Formula1/Formula2 hold list sources, numeric/date bounds, or custom formulas
// using the engine's canonical formula syntax. HideDropDown suppresses the
// in-cell dropdown for list rules and maps to the OOXML showDropDown attribute
// (whose value Excel inverts); the zero value keeps the dropdown visible.
type DataValidation struct {
	ID               uint32
	Sheet            uint16
	R1, C1, R2, C2   uint32
	Type             DataValidationType
	Operator         DataValidationOperator
	Formula1         string
	Formula2         string
	AllowBlank       bool
	HideDropDown     bool
	ShowInputMessage bool
	PromptTitle      string
	PromptMessage    string
	ShowErrorMessage bool
	ErrorTitle       string
	ErrorMessage     string
	ErrorStyle       ValidationErrorStyle
	IMEMode          DataValidationIMEMode
}

// DataValidationIssue describes one validation failure for a candidate value.
type DataValidationIssue struct {
	RuleID     uint32
	ErrorStyle ValidationErrorStyle
	Title      string
	Message    string
}

// DataValidationMode controls whether data-validation rules are enforced on
// writes. The zero value leaves validation to explicit ValidateCell and
// ValidateValue calls.
type DataValidationMode uint8

const (
	// DataValidationModeOff disables write-time validation (the default).
	DataValidationModeOff DataValidationMode = iota
	// DataValidationModeAnnotate accepts invalid writes and records the
	// resulting issues as per-cell annotations for host prompts.
	DataValidationModeAnnotate
	// DataValidationModeBlock rejects invalid writes with a
	// *DataValidationError carrying every matching issue.
	DataValidationModeBlock
)

// ErrDataValidation is wrapped by DataValidationError when a write is rejected
// by data-validation enforcement.
var ErrDataValidation = errors.New("engine: data validation failed")

// DataValidationError reports a blocked write together with the rule issues
// that caused it, including any host prompt/error title, message, and style.
type DataValidationError struct {
	Coord  cell.Coord
	Issues []DataValidationIssue
}

func (e *DataValidationError) Error() string {
	if e == nil {
		return ErrDataValidation.Error()
	}
	msg := "engine: data validation failed"
	for _, issue := range e.Issues {
		if issue.Message != "" {
			return fmt.Sprintf("%s at sheet %d row %d col %d: %s",
				msg, e.Coord.Sheet(), e.Coord.Row(), e.Coord.Col(), issue.Message)
		}
	}
	return fmt.Sprintf("%s at sheet %d row %d col %d",
		msg, e.Coord.Sheet(), e.Coord.Row(), e.Coord.Col())
}

// Unwrap reports ErrDataValidation so callers can match with errors.Is.
func (e *DataValidationError) Unwrap() error { return ErrDataValidation }

func cloneValidationIssues(in []DataValidationIssue) []DataValidationIssue {
	if len(in) == 0 {
		return nil
	}
	return append([]DataValidationIssue(nil), in...)
}

func (v DataValidation) clone() DataValidation { return v }

// SetDataValidationMode changes how writes interact with data-validation
// rules. Switching modes clears pending annotations. The change participates in
// undo/redo and is persisted in snapshots and .calcbin.
func (wb *Workbook) SetDataValidationMode(mode DataValidationMode) {
	if mode > DataValidationModeBlock {
		mode = DataValidationModeOff
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if wb.validationMode == mode {
		return
	}
	pre := wb.beginFullEditLocked()
	wb.validationMode = mode
	if len(wb.validationIssues) > 0 {
		wb.validationIssues = make(map[cell.Coord][]DataValidationIssue)
	}
	wb.publishLocked()
	wb.commitFullEditLocked("SetDataValidationMode", pre)
}

// DataValidationMode reports the active write-time validation mode.
func (wb *Workbook) DataValidationMode() DataValidationMode {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.validationMode
}

// ValidationAnnotation returns the issues recorded for coord by annotate-mode
// writes. The result is a copy.
func (wb *Workbook) ValidationAnnotation(coord cell.Coord) []DataValidationIssue {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return cloneValidationIssues(wb.validationIssues[coord])
}

// ValidationAnnotations returns every recorded annotation keyed by cell. The
// map and slices are copies.
func (wb *Workbook) ValidationAnnotations() map[cell.Coord][]DataValidationIssue {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.validationAnnotationsCopyLocked()
}

func (wb *Workbook) validationAnnotationsCopyLocked() map[cell.Coord][]DataValidationIssue {
	if len(wb.validationIssues) == 0 {
		return nil
	}
	out := make(map[cell.Coord][]DataValidationIssue, len(wb.validationIssues))
	for coord, issues := range wb.validationIssues {
		out[coord] = cloneValidationIssues(issues)
	}
	return out
}

func validDataValidationType(t DataValidationType) bool {
	switch t {
	case DataValidationAny, DataValidationList, DataValidationWhole, DataValidationDecimal,
		DataValidationDate, DataValidationTime, DataValidationTextLength, DataValidationCustom:
		return true
	}
	return false
}

func validDataValidationOperator(op DataValidationOperator) bool {
	switch op {
	case DataValidationBetween, DataValidationNotBetween, DataValidationEqual,
		DataValidationNotEqual, DataValidationGreaterThan, DataValidationGreaterThanOrEqual,
		DataValidationLessThan, DataValidationLessThanOrEqual:
		return true
	}
	return false
}

func (wb *Workbook) nextValidationIDLocked() uint32 {
	var max uint32
	for id := range wb.validations {
		if id > max {
			max = id
		}
	}
	return max + 1
}

// SetDataValidation adds or replaces a data-validation rule. A zero ID adds a
// new rule and returns its assigned id; a non-zero ID updates an existing rule.
func (wb *Workbook) SetDataValidation(dv DataValidation) (uint32, error) {
	if dv.Type == "" {
		dv.Type = DataValidationAny
	}
	if !validDataValidationType(dv.Type) {
		return 0, fmt.Errorf("engine: invalid data validation type %q", dv.Type)
	}
	if dv.Operator == "" {
		dv.Operator = DataValidationBetween
	}
	if !validDataValidationOperator(dv.Operator) {
		return 0, fmt.Errorf("engine: invalid data validation operator %q", dv.Operator)
	}
	if dv.ErrorStyle == "" {
		dv.ErrorStyle = ValidationErrorStop
	}
	switch dv.ErrorStyle {
	case ValidationErrorStop, ValidationErrorWarning, ValidationErrorInfo:
	default:
		return 0, fmt.Errorf("engine: invalid validation error style %q", dv.ErrorStyle)
	}
	r1, r2 := dv.R1, dv.R2
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	c1, c2 := dv.C1, dv.C2
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
		return 0, fmt.Errorf("engine: data validation range out of bounds")
	}
	dv.R1, dv.C1, dv.R2, dv.C2 = r1, c1, r2, c2
	if dv.Type != DataValidationAny {
		if strings.TrimSpace(dv.Formula1) == "" {
			return 0, fmt.Errorf("engine: data validation rule requires Formula1")
		}
	}
	if (dv.Operator == DataValidationBetween || dv.Operator == DataValidationNotBetween) &&
		dv.Type != DataValidationList && dv.Type != DataValidationCustom && dv.Type != DataValidationAny {
		if strings.TrimSpace(dv.Formula2) == "" {
			return 0, fmt.Errorf("engine: between validation rule requires Formula2")
		}
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(dv.Sheet) >= len(wb.sheets) {
		return 0, fmt.Errorf("engine: sheet %d does not exist", dv.Sheet)
	}
	if dv.ID == 0 {
		dv.ID = wb.nextValidationIDLocked()
	} else if _, ok := wb.validations[dv.ID]; !ok {
		return 0, fmt.Errorf("engine: data validation %d does not exist", dv.ID)
	}
	pre := wb.beginFullEditLocked()
	wb.validations[dv.ID] = dv.clone()
	if len(wb.validationIssues) > 0 {
		wb.validationIssues = make(map[cell.Coord][]DataValidationIssue)
	}
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetDataValidation", pre)
	return dv.ID, nil
}

// DeleteDataValidation removes a data-validation rule by id.
func (wb *Workbook) DeleteDataValidation(id uint32) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.validations[id]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.validations, id)
	if len(wb.validationIssues) > 0 {
		wb.validationIssues = make(map[cell.Coord][]DataValidationIssue)
	}
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteDataValidation", pre)
	return true
}

// DataValidation looks up one data-validation rule by id.
func (wb *Workbook) DataValidation(id uint32) (DataValidation, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	dv, ok := wb.validations[id]
	return dv.clone(), ok
}

// DataValidations returns all rules sorted by sheet, range, and id.
func (wb *Workbook) DataValidations() []DataValidation {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.dataValidationsListLocked()
}

func (wb *Workbook) dataValidationsListLocked() []DataValidation {
	out := make([]DataValidation, 0, len(wb.validations))
	for _, dv := range wb.validations {
		out = append(out, dv.clone())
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

// DataValidationsAt returns the rules covering a coordinate.
func (wb *Workbook) DataValidationsAt(coord cell.Coord) []DataValidation {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	var out []DataValidation
	for _, dv := range wb.validations {
		if dv.Sheet == coord.Sheet() && coordInRect(coord, formula.RangeRect{Sheet: dv.Sheet, R1: dv.R1, C1: dv.C1, R2: dv.R2, C2: dv.C2}) {
			out = append(out, dv.clone())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ValidationListValues resolves the allowed item labels for a list
// data-validation rule, including range-backed and formula-backed sources.
func (wb *Workbook) ValidationListValues(dv DataValidation) ([]string, error) {
	if dv.Type != DataValidationList {
		return nil, fmt.Errorf("engine: data validation rule %d is not a list", dv.ID)
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(dv.Sheet) >= len(wb.sheets) {
		return nil, fmt.Errorf("engine: sheet %d does not exist", dv.Sheet)
	}
	return wb.validationListLocked(dv)
}

// ValidateCell validates the current value stored at coord against all rules
// covering it.
func (wb *Workbook) ValidateCell(coord cell.Coord) []DataValidationIssue {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	v := liveSource{wb: wb}.CellAt(coord)
	return wb.validateValueLocked(coord, v)
}

// ValidateValue validates a candidate value for coord without mutating the
// workbook.
func (wb *Workbook) ValidateValue(coord cell.Coord, value cell.CellValue) []DataValidationIssue {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.validateValueLocked(coord, value)
}

func (wb *Workbook) validateValueLocked(coord cell.Coord, value cell.CellValue) []DataValidationIssue {
	var issues []DataValidationIssue
	for _, dv := range wb.validations {
		if dv.Sheet != coord.Sheet() {
			continue
		}
		rect := formula.RangeRect{Sheet: dv.Sheet, R1: dv.R1, C1: dv.C1, R2: dv.R2, C2: dv.C2}
		if !coordInRect(coord, rect) {
			continue
		}
		if msg, ok := wb.checkValidationRuleLocked(dv, coord, value); !ok {
			if msg == "" {
				msg = "Value does not satisfy the validation rule"
			}
			issue := DataValidationIssue{
				RuleID:     dv.ID,
				ErrorStyle: dv.ErrorStyle,
				Title:      dv.ErrorTitle,
				Message:    msg,
			}
			if dv.ErrorMessage != "" {
				issue.Message = dv.ErrorMessage
			}
			if issue.ErrorStyle == "" {
				issue.ErrorStyle = ValidationErrorStop
			}
			issues = append(issues, issue)
		}
	}
	return issues
}

// validationRuleCoversLocked reports whether any validation rule covers coord.
func (wb *Workbook) validationRuleCoversLocked(coord cell.Coord) bool {
	for _, dv := range wb.validations {
		if dv.Sheet != coord.Sheet() {
			continue
		}
		if coordInRect(coord, formula.RangeRect{Sheet: dv.Sheet, R1: dv.R1, C1: dv.C1, R2: dv.R2, C2: dv.C2}) {
			return true
		}
	}
	return false
}

// validationFormulaCandidateLocked preview-evaluates a formula that is about
// to be written so callers can validate its resulting value before commit. It
// reports false when enforcement is off, no rule covers coord, or the formula
// cannot be compiled (leaving the real parse error to the write itself).
func (wb *Workbook) validationFormulaCandidateLocked(text string, sheet uint16, coord cell.Coord) (cell.CellValue, bool) {
	if wb.validationMode == DataValidationModeOff || len(wb.validations) == 0 || !wb.validationRuleCoversLocked(coord) {
		return cell.CellValue{}, false
	}
	if _, err := wb.compileAuxFormulaLocked(text, sheet); err != nil {
		return cell.CellValue{}, false
	}
	v, err := wb.evalAuxScalarLocked(text, sheet, coord, nil)
	if err != nil {
		return cell.NewError(cell.ErrValue), true
	}
	return v, true
}

// validationIssuesForWriteLocked checks a write candidate against the active
// enforcement mode. Block mode returns a *DataValidationError; annotate mode
// returns the issues to record after a successful write.
func (wb *Workbook) validationIssuesForWriteLocked(coord cell.Coord, candidate cell.CellValue) ([]DataValidationIssue, error) {
	if wb.validationMode == DataValidationModeOff || len(wb.validations) == 0 {
		return nil, nil
	}
	issues := wb.validateValueLocked(coord, candidate)
	if len(issues) > 0 && wb.validationMode == DataValidationModeBlock {
		return nil, &DataValidationError{Coord: coord, Issues: issues}
	}
	return issues, nil
}

// applyValidationIssuesLocked stores or clears the annotation for coord in
// annotate mode. Block and off modes leave annotations untouched.
func (wb *Workbook) applyValidationIssuesLocked(coord cell.Coord, issues []DataValidationIssue) {
	if wb.validationMode != DataValidationModeAnnotate {
		return
	}
	if len(issues) == 0 {
		delete(wb.validationIssues, coord)
		return
	}
	if wb.validationIssues == nil {
		wb.validationIssues = make(map[cell.Coord][]DataValidationIssue)
	}
	wb.validationIssues[coord] = cloneValidationIssues(issues)
}

// checkValidationAfterWriteLocked validates a candidate after its value has
// been written, returning a blocking error or recording an annotation.
func (wb *Workbook) checkValidationAfterWriteLocked(coord cell.Coord, candidate cell.CellValue) error {
	if wb.validationMode == DataValidationModeOff {
		return nil
	}
	issues, err := wb.validationIssuesForWriteLocked(coord, candidate)
	if err != nil {
		return err
	}
	wb.applyValidationIssuesLocked(coord, issues)
	return nil
}

func (wb *Workbook) checkValidationRuleLocked(dv DataValidation, coord cell.Coord, value cell.CellValue) (string, bool) {
	blank := value.Type == cell.TypeEmpty || (value.Type == cell.TypeString && wb.in.Get(value.Handle) == "")
	if blank {
		if dv.AllowBlank || dv.Type == DataValidationAny {
			return "", true
		}
		return "Value is required", false
	}
	if value.Type == cell.TypeError || dv.Type == DataValidationAny {
		return "", dv.Type == DataValidationAny || value.Type != cell.TypeError
	}
	switch dv.Type {
	case DataValidationList:
		items, err := wb.validationListLocked(dv)
		if err != nil || len(items) == 0 {
			return "Value is not in the allowed list", false
		}
		cand, ec := cell.ToString(value, wb.in.Get)
		if ec != cell.ErrNone {
			return "Value is not in the allowed list", false
		}
		for _, item := range items {
			if strings.EqualFold(cand, item) {
				return "", true
			}
		}
		return "Value is not in the allowed list", false
	case DataValidationWhole, DataValidationDecimal:
		f, ec := cell.ToNumber(value, wb.in.Get)
		if ec != cell.ErrNone {
			return "Value must be a number", false
		}
		if dv.Type == DataValidationWhole && f != float64(int64(f)) {
			return "Value must be a whole number", false
		}
		return wb.checkValidationBoundsLocked(dv, coord, f)
	case DataValidationDate, DataValidationTime:
		f, ec := cell.ToNumber(value, wb.in.Get)
		if ec != cell.ErrNone {
			return "Value must be a date/time serial number", false
		}
		return wb.checkValidationBoundsLocked(dv, coord, f)
	case DataValidationTextLength:
		s, ec := cell.ToString(value, wb.in.Get)
		if ec != cell.ErrNone {
			return "Value must be text", false
		}
		n := float64(len(utf16.Encode([]rune(s))))
		return wb.checkValidationBoundsLocked(dv, coord, n)
	case DataValidationCustom:
		text, err := wb.shiftAuxFormulaLocked(dv.Formula1, dv.Sheet, coord, dv.R1, dv.C1)
		if err != nil {
			return "Validation formula is invalid", false
		}
		overlay := &auxOverride{coord: coord, value: value}
		res, err := wb.evalAuxScalarLocked(text, dv.Sheet, coord, overlay)
		if err != nil || res.Type == cell.TypeError {
			return "Validation formula failed", false
		}
		b, ec := cell.ToBool(res, wb.in.Get)
		if ec != cell.ErrNone || !b {
			return "Value does not satisfy the custom validation formula", false
		}
		return "", true
	}
	return "", true
}

func (wb *Workbook) checkValidationBoundsLocked(dv DataValidation, coord cell.Coord, value float64) (string, bool) {
	lo, err := wb.evalAuxNumberLocked(dv.Formula1, dv.Sheet, coord)
	if err != nil {
		return "Validation bound is invalid", false
	}
	var hi float64
	if dv.Operator == DataValidationBetween || dv.Operator == DataValidationNotBetween {
		hi, err = wb.evalAuxNumberLocked(dv.Formula2, dv.Sheet, coord)
		if err != nil {
			return "Validation bound is invalid", false
		}
		if lo > hi {
			lo, hi = hi, lo
		}
	}
	ok := false
	switch dv.Operator {
	case DataValidationBetween:
		ok = value >= lo && value <= hi
	case DataValidationNotBetween:
		ok = value < lo || value > hi
	case DataValidationEqual:
		ok = value == lo
	case DataValidationNotEqual:
		ok = value != lo
	case DataValidationGreaterThan:
		ok = value > lo
	case DataValidationGreaterThanOrEqual:
		ok = value >= lo
	case DataValidationLessThan:
		ok = value < lo
	case DataValidationLessThanOrEqual:
		ok = value <= lo
	}
	if !ok {
		return "Value is outside the allowed range", false
	}
	return "", true
}

func (wb *Workbook) validationListLocked(dv DataValidation) ([]string, error) {
	f := strings.TrimSpace(dv.Formula1)
	if f == "" {
		return nil, fmt.Errorf("empty list")
	}
	if strings.HasPrefix(f, `"`) && strings.HasSuffix(f, `"`) && len(f) >= 2 {
		inner := strings.ReplaceAll(f[1:len(f)-1], `""`, `"`)
		return splitListLiteral(inner), nil
	}
	// Raw comma-separated API lists (for example "A,B,C") are accepted when
	// they do not look like a formula/range reference.
	if strings.Contains(f, ",") && !strings.ContainsAny(f, ":=!$()") {
		return splitListLiteral(f), nil
	}
	values, err := wb.evalAuxValuesLocked(f, dv.Sheet, cell.MakeCoord(dv.Sheet, dv.R1, dv.C1), nil)
	if err != nil {
		return nil, err
	}
	items := make([]string, 0, len(values))
	for _, v := range values {
		if v.Type == cell.TypeError {
			continue
		}
		s, ec := cell.ToString(v, wb.in.Get)
		if ec == cell.ErrNone && s != "" {
			items = append(items, s)
		}
	}
	return items, nil
}

func splitListLiteral(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.TrimSpace(p))
	}
	return out
}

// auxOverride substitutes one candidate cell during validation/conditional
// formula evaluation.
type auxOverride struct {
	coord cell.Coord
	value cell.CellValue
}

type auxOverrideSource struct {
	base formula.CellSource
	ov   *auxOverride
}

func (s auxOverrideSource) CellAt(c cell.Coord) cell.CellValue {
	if s.ov != nil && c == s.ov.coord {
		return s.ov.value
	}
	return s.base.CellAt(c)
}

func (wb *Workbook) shiftAuxFormulaLocked(text string, sheet uint16, coord cell.Coord, anchorRow, anchorCol uint32) (string, error) {
	dRow := int(coord.Row()) - int(anchorRow)
	dCol := int(coord.Col()) - int(anchorCol)
	if dRow == 0 && dCol == 0 {
		return text, nil
	}
	return formula.ShiftFormula(text, sheet, wb.sheetResolverLocked(), dRow, dCol)
}

func (wb *Workbook) compileAuxFormulaLocked(text string, sheet uint16) (*formula.Program, error) {
	if !strings.HasPrefix(strings.TrimSpace(text), "=") {
		text = "=" + text
	}
	node, err := formula.ParseWithSheets(text, sheet, wb.sheetResolverLocked())
	if err != nil {
		return nil, err
	}
	return compileDeferredFormula(node)
}

func (wb *Workbook) evalAuxValuesLocked(text string, sheet uint16, current cell.Coord, overlay *auxOverride) ([]cell.CellValue, error) {
	prog, err := wb.compileAuxFormulaLocked(text, sheet)
	if err != nil {
		return nil, err
	}
	base := liveSource{wb: wb}
	var src formula.CellSource = base
	if overlay != nil {
		src = auxOverrideSource{base: base, ov: overlay}
	}
	vm := wb.newCalcVMWithSource(context.Background(), time.Time{}, src)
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

func (wb *Workbook) evalAuxScalarLocked(text string, sheet uint16, current cell.Coord, overlay *auxOverride) (cell.CellValue, error) {
	values, err := wb.evalAuxValuesLocked(text, sheet, current, overlay)
	if err != nil {
		return cell.CellValue{}, err
	}
	if len(values) == 0 {
		return cell.NewEmpty(), nil
	}
	return values[0], nil
}

func (wb *Workbook) evalAuxNumberLocked(text string, sheet uint16, current cell.Coord) (float64, error) {
	v, err := wb.evalAuxScalarLocked(text, sheet, current, nil)
	if err != nil {
		return 0, err
	}
	if v.Type == cell.TypeError {
		return 0, fmt.Errorf("formula error %s", v.Err.Literal())
	}
	if v.Type == cell.TypeNumber {
		return v.Num, nil
	}
	if v.Type == cell.TypeString {
		if f, err := strconv.ParseFloat(strings.TrimSpace(wb.in.Get(v.Handle)), 64); err == nil {
			return f, nil
		}
	}
	f, ec := cell.ToNumber(v, wb.in.Get)
	if ec != cell.ErrNone {
		return 0, fmt.Errorf("not numeric")
	}
	return f, nil
}
