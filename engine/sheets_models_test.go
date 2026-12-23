package engine

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestDataValidationRules(t *testing.T) {
	wb := New()
	setText := func(c cell.Coord, s string) {
		t.Helper()
		if err := wb.SetValue(c, cell.NewString(wb.Intern(s))); err != nil {
			t.Fatal(err)
		}
	}
	// List literal.
	listID, err := wb.SetDataValidation(DataValidation{
		Sheet: 0,
		R1:    0, C1: 0, R2: 2, C2: 0,
		Type:         DataValidationList,
		Formula1:     `"Red,Green,Blue"`,
		AllowBlank:   true,
		ErrorMessage: "Pick a color",
	})
	if err != nil {
		t.Fatalf("SetDataValidation(list): %v", err)
	}
	if listID == 0 {
		t.Fatal("list validation id = 0")
	}
	if issues := wb.ValidateValue(at(1, 0), cell.NewString(wb.Intern("Green"))); len(issues) != 0 {
		t.Fatalf("Green issues = %+v", issues)
	}
	issues := wb.ValidateValue(at(1, 0), cell.NewString(wb.Intern("Purple")))
	if len(issues) != 1 || issues[0].Message != "Pick a color" || issues[0].ErrorStyle != ValidationErrorStop {
		t.Fatalf("Purple issues = %+v", issues)
	}
	if issues := wb.ValidateValue(at(1, 0), cell.NewEmpty()); len(issues) != 0 {
		t.Fatalf("blank allowed issues = %+v", issues)
	}

	// Range-backed list.
	setText(at(0, 3), "East")
	setText(at(1, 3), "West")
	if _, err := wb.SetDataValidation(DataValidation{
		Sheet: 0, R1: 0, C1: 1, R2: 1, C2: 1,
		Type: DataValidationList, Formula1: "D1:D2",
	}); err != nil {
		t.Fatalf("SetDataValidation(range list): %v", err)
	}
	if issues := wb.ValidateValue(at(0, 1), cell.NewString(wb.Intern("East"))); len(issues) != 0 {
		t.Fatalf("range list valid issues = %+v", issues)
	}
	if issues := wb.ValidateValue(at(0, 1), cell.NewString(wb.Intern("North"))); len(issues) != 1 {
		t.Fatalf("range list invalid issues = %+v", issues)
	}

	// Whole number between 1 and 10.
	if _, err := wb.SetDataValidation(DataValidation{
		Sheet: 0, R1: 0, C1: 4, R2: 2, C2: 4,
		Type: DataValidationWhole, Operator: DataValidationBetween,
		Formula1: "1", Formula2: "10",
	}); err != nil {
		t.Fatalf("SetDataValidation(whole): %v", err)
	}
	if issues := wb.ValidateValue(at(0, 4), cell.NewNumber(5)); len(issues) != 0 {
		t.Fatalf("whole 5 issues = %+v", issues)
	}
	if issues := wb.ValidateValue(at(0, 4), cell.NewNumber(11)); len(issues) != 1 {
		t.Fatalf("whole 11 issues = %+v", issues)
	}
	if issues := wb.ValidateValue(at(0, 4), cell.NewNumber(3.5)); len(issues) != 1 {
		t.Fatalf("whole 3.5 issues = %+v", issues)
	}

	// Custom relative formula: each cell in C1:C3 must be > 0.
	_ = wb.SetValue(at(0, 2), cell.NewNumber(5))
	_ = wb.SetValue(at(1, 2), cell.NewNumber(-1))
	_ = wb.SetValue(at(2, 2), cell.NewNumber(0))
	if _, err := wb.SetDataValidation(DataValidation{
		Sheet: 0, R1: 0, C1: 2, R2: 2, C2: 2,
		Type: DataValidationCustom, Formula1: "=C1>0",
	}); err != nil {
		t.Fatalf("SetDataValidation(custom): %v", err)
	}
	if issues := wb.ValidateCell(at(0, 2)); len(issues) != 0 {
		t.Fatalf("custom C1 issues = %+v", issues)
	}
	if issues := wb.ValidateCell(at(1, 2)); len(issues) != 1 {
		t.Fatalf("custom C2 issues = %+v", issues)
	}
	if issues := wb.ValidateCell(at(2, 2)); len(issues) != 1 {
		t.Fatalf("custom C3 issues = %+v", issues)
	}

	if got := wb.DataValidations(); len(got) != 4 {
		t.Fatalf("DataValidations len = %d", len(got))
	}
	if got := wb.DataValidationsAt(at(0, 0)); len(got) != 1 || got[0].ID != listID {
		t.Fatalf("DataValidationsAt = %+v", got)
	}
	snap := wb.PublishSnapshot()
	if len(snap.DataValidations) != 4 {
		t.Fatalf("snapshot DataValidations = %+v", snap.DataValidations)
	}

	// calcbin round-trip.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.DataValidations()) != 4 {
		t.Fatalf("reloaded validations = %+v", reloaded.DataValidations())
	}
	if issues := reloaded.ValidateValue(at(1, 0), cell.NewString(reloaded.Intern("Purple"))); len(issues) != 1 {
		t.Fatalf("reloaded validation issues = %+v", issues)
	}

	if !wb.DeleteDataValidation(listID) || wb.DeleteDataValidation(listID) {
		t.Fatal("DeleteDataValidation existence mismatch")
	}
	if !wb.Undo() {
		t.Fatal("undo DeleteDataValidation failed")
	}
	if _, ok := wb.DataValidation(listID); !ok {
		t.Fatal("validation missing after undo")
	}
}

func TestDataValidationOperatorsAndTypes(t *testing.T) {
	c := at(0, 0)
	operatorCases := []struct {
		name    string
		op      DataValidationOperator
		f1, f2  string
		valid   float64
		invalid float64
	}{
		{"between", DataValidationBetween, "1", "10", 5, 11},
		{"notBetween", DataValidationNotBetween, "1", "10", 11, 5},
		{"equal", DataValidationEqual, "5", "", 5, 4},
		{"notEqual", DataValidationNotEqual, "5", "", 4, 5},
		{"greaterThan", DataValidationGreaterThan, "5", "", 6, 5},
		{"greaterThanOrEqual", DataValidationGreaterThanOrEqual, "5", "", 5, 4},
		{"lessThan", DataValidationLessThan, "5", "", 4, 5},
		{"lessThanOrEqual", DataValidationLessThanOrEqual, "5", "", 5, 6},
	}
	for _, tc := range operatorCases {
		wb := New()
		if _, err := wb.SetDataValidation(DataValidation{
			Sheet: 0, R1: 0, C1: 0, R2: 0, C2: 0,
			Type: DataValidationWhole, Operator: tc.op,
			Formula1: tc.f1, Formula2: tc.f2,
		}); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if issues := wb.ValidateValue(c, cell.NewNumber(tc.valid)); len(issues) != 0 {
			t.Errorf("%s: valid %v issues = %+v", tc.name, tc.valid, issues)
		}
		if issues := wb.ValidateValue(c, cell.NewNumber(tc.invalid)); len(issues) != 1 {
			t.Errorf("%s: invalid %v issues = %+v", tc.name, tc.invalid, issues)
		}
	}

	num := func(v float64) func(*Workbook) cell.CellValue {
		return func(*Workbook) cell.CellValue { return cell.NewNumber(v) }
	}
	str := func(s string) func(wb *Workbook) cell.CellValue {
		return func(wb *Workbook) cell.CellValue { return cell.NewString(wb.Intern(s)) }
	}
	typeCases := []struct {
		name    string
		dv      DataValidation
		valid   func(wb *Workbook) cell.CellValue
		invalid func(wb *Workbook) cell.CellValue
	}{
		{"list", DataValidation{Type: DataValidationList, Formula1: `"Red,Green"`}, str("Green"), str("Blue")},
		{"whole", DataValidation{Type: DataValidationWhole, Operator: DataValidationBetween, Formula1: "1", Formula2: "10"}, num(5), num(3.5)},
		{"decimal", DataValidation{Type: DataValidationDecimal, Operator: DataValidationBetween, Formula1: "1.5", Formula2: "2.5"}, num(2), num(3)},
		{"date", DataValidation{Type: DataValidationDate, Operator: DataValidationBetween, Formula1: "45000", Formula2: "46000"}, num(45500), num(50000)},
		{"time", DataValidation{Type: DataValidationTime, Operator: DataValidationBetween, Formula1: "0.25", Formula2: "0.75"}, num(0.5), num(0.1)},
		{"textLength", DataValidation{Type: DataValidationTextLength, Operator: DataValidationBetween, Formula1: "1", Formula2: "3"}, str("ab"), str("abcd")},
		{"custom", DataValidation{Type: DataValidationCustom, Formula1: "=A1>0"}, num(5), num(-1)},
		{"any", DataValidation{Type: DataValidationAny}, str("anything"), nil},
	}
	for _, tc := range typeCases {
		wb := New()
		dv := tc.dv
		dv.Sheet = 0
		dv.R2, dv.C2 = 0, 0
		if _, err := wb.SetDataValidation(dv); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if issues := wb.ValidateValue(c, tc.valid(wb)); len(issues) != 0 {
			t.Errorf("%s: valid issues = %+v", tc.name, issues)
		}
		if tc.invalid != nil {
			if issues := wb.ValidateValue(c, tc.invalid(wb)); len(issues) != 1 {
				t.Errorf("%s: invalid issues = %+v", tc.name, issues)
			}
		}
	}
}

func TestDataValidationMetadataPersistence(t *testing.T) {
	wb := New()
	id, err := wb.SetDataValidation(DataValidation{
		Sheet: 0, R1: 0, C1: 0, R2: 0, C2: 0,
		Type: DataValidationList, Formula1: `"Red,Green"`,
		AllowBlank: true, HideDropDown: true,
		ShowInputMessage: true, PromptTitle: "Choose a color", PromptMessage: "Pick Red or Green",
		ShowErrorMessage: true, ErrorTitle: "Invalid color", ErrorMessage: "Choose Red or Green",
		ErrorStyle: ValidationErrorInfo, IMEMode: DataValidationIMEHiragana,
	})
	if err != nil {
		t.Fatal(err)
	}
	check := func(label string, got DataValidation) {
		t.Helper()
		if got.Type != DataValidationList || got.Formula1 != `"Red,Green"` || !got.AllowBlank ||
			!got.HideDropDown || got.IMEMode != DataValidationIMEHiragana ||
			!got.ShowInputMessage || got.PromptTitle != "Choose a color" ||
			got.PromptMessage != "Pick Red or Green" || !got.ShowErrorMessage ||
			got.ErrorTitle != "Invalid color" || got.ErrorMessage != "Choose Red or Green" ||
			got.ErrorStyle != ValidationErrorInfo {
			t.Fatalf("%s: %+v", label, got)
		}
	}
	dv, ok := wb.DataValidation(id)
	if !ok {
		t.Fatal("validation rule missing")
	}
	check("lookup", dv)
	all := wb.DataValidations()
	if len(all) != 1 {
		t.Fatalf("DataValidations = %+v", all)
	}
	check("list", all[0])
	snap := wb.PublishSnapshot()
	if len(snap.DataValidations) != 1 {
		t.Fatalf("snapshot validations = %+v", snap.DataValidations)
	}
	check("snapshot", snap.DataValidations[0])

	issues := wb.ValidateValue(at(0, 0), cell.NewString(wb.Intern("Blue")))
	if len(issues) != 1 || issues[0].RuleID != id || issues[0].Title != "Invalid color" ||
		issues[0].Message != "Choose Red or Green" || issues[0].ErrorStyle != ValidationErrorInfo {
		t.Fatalf("issues = %+v", issues)
	}

	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.DataValidations()
	if len(got) != 1 {
		t.Fatalf("reloaded validations = %+v", got)
	}
	check("calcbin", got[0])
}

func TestDataValidationEnforcement(t *testing.T) {
	wb := New()
	ruleID, err := wb.SetDataValidation(DataValidation{
		Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 0,
		Type: DataValidationWhole, Operator: DataValidationBetween,
		Formula1: "1", Formula2: "10",
		ErrorStyle: ValidationErrorStop, ErrorTitle: "Bad number", ErrorMessage: "Enter 1-10",
	})
	if err != nil {
		t.Fatalf("SetDataValidation: %v", err)
	}

	// Default mode stays explicit-API only.
	if wb.DataValidationMode() != DataValidationModeOff {
		t.Fatalf("default mode = %v", wb.DataValidationMode())
	}
	if err := wb.SetValue(at(0, 0), cell.NewNumber(99)); err != nil {
		t.Fatalf("off-mode invalid write: %v", err)
	}
	if len(wb.ValidationAnnotations()) != 0 {
		t.Fatalf("off-mode annotations = %+v", wb.ValidationAnnotations())
	}

	wb.SetDataValidationMode(DataValidationModeBlock)
	if wb.DataValidationMode() != DataValidationModeBlock || wb.PublishSnapshot().DataValidationMode != DataValidationModeBlock {
		t.Fatalf("block mode not published")
	}
	err = wb.SetValue(at(0, 0), cell.NewNumber(11))
	if !errors.Is(err, ErrDataValidation) {
		t.Fatalf("blocked SetValue err = %v, want ErrDataValidation", err)
	}
	var dvErr *DataValidationError
	if !errors.As(err, &dvErr) {
		t.Fatalf("blocked error type = %T", err)
	}
	if dvErr.Coord != at(0, 0) || len(dvErr.Issues) != 1 || dvErr.Issues[0].RuleID != ruleID ||
		dvErr.Issues[0].Title != "Bad number" || dvErr.Issues[0].Message != "Enter 1-10" ||
		dvErr.Issues[0].ErrorStyle != ValidationErrorStop {
		t.Fatalf("blocked error metadata = %+v", dvErr)
	}
	if !strings.Contains(err.Error(), "Enter 1-10") {
		t.Fatalf("blocked error text = %q", err.Error())
	}
	if got := wb.Get(at(0, 0)); got.Type != cell.TypeNumber || got.Num != 99 {
		t.Fatalf("blocked value changed: %+v", got)
	}
	if err := wb.SetValue(at(0, 0), cell.NewNumber(5)); err != nil {
		t.Fatalf("block-mode valid write: %v", err)
	}

	// Formula writes preview their resulting value (A2 is covered by the rule).
	if err := wb.SetFormula(at(1, 0), "=20"); !errors.Is(err, ErrDataValidation) {
		t.Fatalf("blocked SetFormula err = %v", err)
	}
	if _, ok := wb.FormulaText(at(1, 0)); ok {
		t.Fatal("blocked formula was stored")
	}
	if err := wb.SetFormula(at(1, 0), "=3+4"); err != nil {
		t.Fatalf("valid SetFormula: %v", err)
	}
	_ = wb.SetValue(at(0, 5), cell.NewNumber(20))
	if err := wb.SetFormula(at(1, 0), "=F1"); !errors.Is(err, ErrDataValidation) {
		t.Fatalf("blocked dependent SetFormula err = %v", err)
	}
	if text, ok := wb.FormulaText(at(1, 0)); !ok || text != "=3+4" {
		t.Fatalf("blocked formula overwrite changed cell: %q ok=%v", text, ok)
	}
	if err := wb.SetFormula(at(1, 0), "=F1/2"); err != nil {
		t.Fatalf("valid dependent SetFormula: %v", err)
	}
	if err := wb.SetFormula(at(1, 0), "=1+"); err == nil || errors.Is(err, ErrDataValidation) {
		t.Fatalf("syntax error masked by validation: %v", err)
	}
	if text, ok := wb.FormulaText(at(1, 0)); !ok || text != "=F1/2" {
		t.Fatalf("failed SetFormula changed cell: %q ok=%v", text, ok)
	}

	// Annotate mode accepts writes and records host-visible issues.
	wb.SetDataValidationMode(DataValidationModeAnnotate)
	if err := wb.SetValue(at(0, 0), cell.NewNumber(42)); err != nil {
		t.Fatalf("annotate invalid write: %v", err)
	}
	ann := wb.ValidationAnnotation(at(0, 0))
	if len(ann) != 1 || ann[0].Message != "Enter 1-10" || ann[0].RuleID != ruleID {
		t.Fatalf("annotation = %+v", ann)
	}
	all := wb.ValidationAnnotations()
	if len(all) != 1 || len(all[at(0, 0)]) != 1 {
		t.Fatalf("annotations = %+v", all)
	}
	all[at(0, 0)][0].Message = "mutated"
	if wb.ValidationAnnotation(at(0, 0))[0].Message != "Enter 1-10" {
		t.Fatal("ValidationAnnotations did not copy issues")
	}
	snap := wb.PublishSnapshot()
	if len(snap.ValidationAnnotations[at(0, 0)]) != 1 {
		t.Fatalf("snapshot annotations = %+v", snap.ValidationAnnotations)
	}
	if err := wb.SetValue(at(0, 0), cell.NewNumber(7)); err != nil {
		t.Fatalf("annotate valid write: %v", err)
	}
	if len(wb.ValidationAnnotation(at(0, 0))) != 0 {
		t.Fatal("valid write did not clear annotation")
	}
	if err := wb.SetFormula(at(1, 0), "=20"); err != nil {
		t.Fatalf("annotate invalid formula: %v", err)
	}
	if len(wb.ValidationAnnotation(at(1, 0))) != 1 {
		t.Fatalf("annotate formula issues = %+v", wb.ValidationAnnotation(at(1, 0)))
	}
	if err := wb.SetFormula(at(1, 0), "=5"); err != nil {
		t.Fatalf("annotate valid formula: %v", err)
	}
	if len(wb.ValidationAnnotation(at(1, 0))) != 0 {
		t.Fatal("valid formula write did not clear annotation")
	}

	// Single-cell undo/redo restores annotations.
	if err := wb.SetValue(at(0, 0), cell.NewNumber(50)); err != nil {
		t.Fatal(err)
	}
	if len(wb.ValidationAnnotation(at(0, 0))) != 1 {
		t.Fatal("invalid annotate write missing annotation")
	}
	if !wb.Undo() || wb.Get(at(0, 0)).Num != 7 || len(wb.ValidationAnnotation(at(0, 0))) != 0 {
		t.Fatalf("undo annotate write: val=%+v ann=%+v", wb.Get(at(0, 0)), wb.ValidationAnnotation(at(0, 0)))
	}
	if !wb.Redo() || wb.Get(at(0, 0)).Num != 50 || len(wb.ValidationAnnotation(at(0, 0))) != 1 {
		t.Fatalf("redo annotate write: val=%+v ann=%+v", wb.Get(at(0, 0)), wb.ValidationAnnotation(at(0, 0)))
	}

	// Mode changes are undoable and clear annotations.
	wb.SetDataValidationMode(DataValidationModeBlock)
	if wb.LastCommand() != "SetDataValidationMode" || len(wb.ValidationAnnotations()) != 0 {
		t.Fatalf("mode switch cmd=%q ann=%+v", wb.LastCommand(), wb.ValidationAnnotations())
	}
	if !wb.Undo() || wb.DataValidationMode() != DataValidationModeAnnotate {
		t.Fatalf("undo mode switch = %v", wb.DataValidationMode())
	}
	if len(wb.ValidationAnnotation(at(0, 0))) != 1 {
		t.Fatal("undo mode switch did not restore annotations")
	}
	if !wb.Redo() || wb.DataValidationMode() != DataValidationModeBlock {
		t.Fatalf("redo mode switch = %v", wb.DataValidationMode())
	}

	// .calcbin persists the mode.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.DataValidationMode() != DataValidationModeBlock || reloaded.PublishSnapshot().DataValidationMode != DataValidationModeBlock {
		t.Fatalf("reloaded mode = %v", reloaded.DataValidationMode())
	}
}

func TestDataValidationEnforcementRanges(t *testing.T) {
	wb := New()
	// Rule covers A1:B1 (row 0, columns 0-1).
	if _, err := wb.SetDataValidation(DataValidation{
		Sheet: 0, R1: 0, C1: 0, R2: 0, C2: 1,
		Type: DataValidationWhole, Operator: DataValidationBetween,
		Formula1: "1", Formula2: "10", AllowBlank: true,
		ErrorMessage: "Enter 1-10",
	}); err != nil {
		t.Fatal(err)
	}
	_ = wb.SetValue(at(0, 2), cell.NewNumber(5))  // C1
	_ = wb.SetValue(at(0, 3), cell.NewNumber(50)) // D1
	wb.SetDataValidationMode(DataValidationModeBlock)

	// Paste with one invalid cell rolls back the whole paste.
	err := wb.PasteSpecial(0, 0, 2, 0, 3, at(0, 0), PasteValues)
	if !errors.Is(err, ErrDataValidation) {
		t.Fatalf("blocked paste err = %v", err)
	}
	if wb.Get(at(0, 0)).Type != cell.TypeEmpty || wb.Get(at(0, 1)).Type != cell.TypeEmpty {
		t.Fatalf("blocked paste left values: %+v %+v", wb.Get(at(0, 0)), wb.Get(at(0, 1)))
	}
	if err := wb.PasteSpecial(0, 0, 2, 0, 2, at(0, 0), PasteValues); err != nil {
		t.Fatalf("valid paste: %v", err)
	}
	if got := wb.Get(at(0, 0)); got.Type != cell.TypeNumber || got.Num != 5 {
		t.Fatalf("pasted A1 = %+v", got)
	}

	// CopyRange validates destination cells (B1 = 50 from D1 is invalid).
	if err := wb.CopyRange(0, 0, 3, 0, 3, at(0, 1)); !errors.Is(err, ErrDataValidation) {
		t.Fatalf("blocked CopyRange err = %v", err)
	}
	if wb.Get(at(0, 1)).Type != cell.TypeEmpty {
		t.Fatalf("blocked CopyRange left B1 = %+v", wb.Get(at(0, 1)))
	}

	// MoveRange validates destination cells.
	if err := wb.MoveRange(0, 0, 3, 0, 3, at(0, 1)); !errors.Is(err, ErrDataValidation) {
		t.Fatalf("blocked MoveRange err = %v", err)
	}
	if got := wb.Get(at(0, 3)); got.Type != cell.TypeNumber || got.Num != 50 {
		t.Fatalf("blocked MoveRange changed D1 = %+v", got)
	}

	// FillSeries blocks generated values and rolls back all generated cells.
	wb2 := New()
	if _, err := wb2.SetDataValidation(DataValidation{
		Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 0,
		Type: DataValidationWhole, Operator: DataValidationBetween,
		Formula1: "1", Formula2: "10", ErrorMessage: "Enter 1-10",
	}); err != nil {
		t.Fatal(err)
	}
	_ = wb2.SetValue(at(0, 0), cell.NewNumber(2))
	wb2.SetDataValidationMode(DataValidationModeBlock)
	if err := wb2.FillSeries(0, 0, 0, 0, 0, at(2, 0), FillOptions{Type: FillLinear, Step: 5}); !errors.Is(err, ErrDataValidation) {
		t.Fatalf("blocked fill err = %v", err)
	}
	if wb2.Get(at(1, 0)).Type != cell.TypeEmpty || wb2.Get(at(2, 0)).Type != cell.TypeEmpty {
		t.Fatalf("blocked fill left cells: %+v %+v", wb2.Get(at(1, 0)), wb2.Get(at(2, 0)))
	}
	if err := wb2.FillSeries(0, 0, 0, 0, 0, at(2, 0), FillOptions{Type: FillLinear, Step: 4}); err != nil {
		t.Fatalf("valid fill: %v", err)
	}
	if got := wb2.Get(at(2, 0)); got.Type != cell.TypeNumber || got.Num != 10 {
		t.Fatalf("filled A3 = %+v", got)
	}

	// Annotate mode records fill annotations and undo restores them.
	wb2.SetDataValidationMode(DataValidationModeAnnotate)
	if err := wb2.FillSeries(0, 0, 0, 0, 0, at(2, 0), FillOptions{Type: FillLinear, Step: 5}); err != nil {
		t.Fatalf("annotate fill: %v", err)
	}
	if len(wb2.ValidationAnnotation(at(1, 0))) != 0 || len(wb2.ValidationAnnotation(at(2, 0))) != 1 {
		t.Fatalf("fill annotations A2=%+v A3=%+v", wb2.ValidationAnnotation(at(1, 0)), wb2.ValidationAnnotation(at(2, 0)))
	}
	if !wb2.Undo() || len(wb2.ValidationAnnotations()) != 0 {
		t.Fatalf("undo annotate fill annotations = %+v", wb2.ValidationAnnotations())
	}
}

func TestDataValidationEnforcementTableRows(t *testing.T) {
	wb := New()
	_ = wb.SetValue(at(0, 0), cell.NewString(wb.Intern("ID")))
	_ = wb.SetValue(at(0, 1), cell.NewString(wb.Intern("Qty")))
	_ = wb.SetValue(at(1, 0), cell.NewString(wb.Intern("I1")))
	_ = wb.SetValue(at(1, 1), cell.NewNumber(5))
	if err := wb.SetTable(Table{
		Name: "Items", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 1,
		HeaderRows: 1, Columns: []string{"ID", "Qty"},
		RequiredColumns: []string{"ID"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetDataValidation(DataValidation{
		Sheet: 0, R1: 1, C1: 1, R2: 9, C2: 1,
		Type: DataValidationWhole, Operator: DataValidationBetween,
		Formula1: "1", Formula2: "10", ErrorMessage: "Enter 1-10",
	}); err != nil {
		t.Fatal(err)
	}
	wb.SetDataValidationMode(DataValidationModeBlock)

	if err := wb.UpdateTableRow("Items", 1, TableRow{"Qty": cell.NewNumber(50)}); !errors.Is(err, ErrDataValidation) {
		t.Fatalf("blocked UpdateTableRow err = %v", err)
	}
	if got := wb.Get(at(1, 1)); got.Type != cell.TypeNumber || got.Num != 5 {
		t.Fatalf("blocked update changed B2 = %+v", got)
	}
	if err := wb.UpdateTableRow("Items", 1, TableRow{"Qty": cell.NewNumber(7)}); err != nil {
		t.Fatalf("valid UpdateTableRow: %v", err)
	}
	if _, err := wb.AppendTableRow("Items", TableRow{
		"ID": cell.NewString(wb.Intern("I2")), "Qty": cell.NewNumber(20),
	}); !errors.Is(err, ErrDataValidation) {
		t.Fatalf("blocked AppendTableRow err = %v", err)
	}
	if tbl, _ := wb.Table("Items"); tbl.R2 != 1 || wb.Get(at(2, 1)).Type != cell.TypeEmpty {
		t.Fatalf("blocked append changed table: %+v B3=%+v", tbl, wb.Get(at(2, 1)))
	}
	if _, err := wb.AppendTableRow("Items", TableRow{
		"ID": cell.NewString(wb.Intern("I2")), "Qty": cell.NewNumber(8),
	}); err != nil {
		t.Fatalf("valid AppendTableRow: %v", err)
	}

	wb.SetDataValidationMode(DataValidationModeAnnotate)
	if err := wb.UpdateTableRow("Items", 1, TableRow{"Qty": cell.NewNumber(99)}); err != nil {
		t.Fatalf("annotate UpdateTableRow: %v", err)
	}
	if len(wb.ValidationAnnotation(at(1, 1))) != 1 {
		t.Fatalf("update annotation = %+v", wb.ValidationAnnotation(at(1, 1)))
	}
	if _, err := wb.AppendTableRow("Items", TableRow{
		"ID": cell.NewString(wb.Intern("I3")), "Qty": cell.NewNumber(100),
	}); err != nil {
		t.Fatalf("annotate AppendTableRow: %v", err)
	}
	if len(wb.ValidationAnnotation(at(3, 1))) != 1 {
		t.Fatalf("append annotation = %+v", wb.ValidationAnnotation(at(3, 1)))
	}
}

func TestConditionalFormattingEvaluation(t *testing.T) {
	wb := New()
	_ = wb.SetValue(at(0, 0), cell.NewNumber(10))
	_ = wb.SetValue(at(1, 0), cell.NewNumber(20))
	_ = wb.SetValue(at(2, 0), cell.NewNumber(30))

	valueID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 0,
		Type: ConditionalCellValue, Operator: ConditionalGreaterThan,
		Formula1: "15",
		Style:    ConditionalFormatStyle{FillColor: "#FF0000", FontColor: "#FFFFFF", Bold: true},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(cellValue): %v", err)
	}
	if st := wb.ConditionalStyleAt(at(0, 0)); len(st.MatchedRuleIDs) != 0 {
		t.Fatalf("A1 style = %+v", st)
	}
	st := wb.ConditionalStyleAt(at(1, 0))
	if len(st.MatchedRuleIDs) != 1 || st.MatchedRuleIDs[0] != valueID ||
		st.FillColor != "#FF0000" || st.FontColor != "#FFFFFF" || !st.Bold {
		t.Fatalf("A2 style = %+v", st)
	}

	// Text contains (case-insensitive).
	_ = wb.SetValue(at(0, 1), cell.NewString(wb.Intern("foobar")))
	_ = wb.SetValue(at(1, 1), cell.NewString(wb.Intern("baz")))
	if _, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 1, R2: 1, C2: 1,
		Type: ConditionalTextContains, Text: "FOO",
		Style: ConditionalFormatStyle{FillColor: "#00FF00"},
	}); err != nil {
		t.Fatalf("SetConditionalFormat(text): %v", err)
	}
	if st := wb.ConditionalStyleAt(at(0, 1)); st.FillColor != "#00FF00" {
		t.Fatalf("B1 style = %+v", st)
	}
	if st := wb.ConditionalStyleAt(at(1, 1)); len(st.MatchedRuleIDs) != 0 {
		t.Fatalf("B2 style = %+v", st)
	}

	// Relative expression over a column.
	_ = wb.SetValue(at(0, 2), cell.NewNumber(5))
	_ = wb.SetValue(at(1, 2), cell.NewNumber(15))
	_ = wb.SetValue(at(2, 2), cell.NewNumber(20))
	if _, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 2, R2: 2, C2: 2,
		Type: ConditionalExpression, Formula1: "=C1>10",
		Style: ConditionalFormatStyle{Italic: true},
	}); err != nil {
		t.Fatalf("SetConditionalFormat(expression): %v", err)
	}
	if st := wb.ConditionalStyleAt(at(0, 2)); len(st.MatchedRuleIDs) != 0 || st.Italic {
		t.Fatalf("C1 style = %+v", st)
	}
	if st := wb.ConditionalStyleAt(at(1, 2)); len(st.MatchedRuleIDs) != 1 || !st.Italic {
		t.Fatalf("C2 style = %+v", st)
	}

	// Color scale.
	_ = wb.SetValue(at(0, 3), cell.NewNumber(0))
	_ = wb.SetValue(at(1, 3), cell.NewNumber(50))
	_ = wb.SetValue(at(2, 3), cell.NewNumber(100))
	if _, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 3, R2: 2, C2: 3,
		Type: ConditionalColorScale,
		ColorScale: &ColorScaleRule{
			MinType: "num", MinValue: "0", MinColor: "#FF0000",
			MaxType: "num", MaxValue: "100", MaxColor: "#00FF00",
		},
	}); err != nil {
		t.Fatalf("SetConditionalFormat(colorScale): %v", err)
	}
	if st := wb.ConditionalStyleAt(at(0, 3)); st.FillColor != "#FF0000" {
		t.Fatalf("D1 color scale = %+v", st)
	}
	if st := wb.ConditionalStyleAt(at(1, 3)); st.FillColor != "#808000" {
		t.Fatalf("D2 color scale = %+v", st)
	}
	if st := wb.ConditionalStyleAt(at(2, 3)); st.FillColor != "#00FF00" {
		t.Fatalf("D3 color scale = %+v", st)
	}

	// Data bar.
	_ = wb.SetValue(at(0, 4), cell.NewNumber(10))
	_ = wb.SetValue(at(1, 4), cell.NewNumber(20))
	_ = wb.SetValue(at(2, 4), cell.NewNumber(30))
	if _, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 4, R2: 2, C2: 4,
		Type:    ConditionalFormatDataBar,
		DataBar: &DataBarRule{Color: "#0000FF"},
	}); err != nil {
		t.Fatalf("SetConditionalFormat(dataBar): %v", err)
	}
	if st := wb.ConditionalStyleAt(at(1, 4)); st.DataBar == nil || math.Abs(st.DataBar.Fraction-0.5) > 1e-9 || st.DataBar.Color != "#0000FF" {
		t.Fatalf("E2 data bar = %+v", st)
	}

	// Priority and stop-if-true.
	wb2 := New()
	_ = wb2.SetValue(at(0, 0), cell.NewNumber(10))
	r1, _ := wb2.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 0, C2: 0, Priority: 1, StopIfTrue: true,
		Type: ConditionalCellValue, Operator: ConditionalEqual, Formula1: "10",
		Style: ConditionalFormatStyle{Bold: true},
	})
	_, _ = wb2.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 0, C2: 0, Priority: 2,
		Type: ConditionalCellValue, Operator: ConditionalEqual, Formula1: "10",
		Style: ConditionalFormatStyle{FillColor: "#FF0000"},
	})
	if st := wb2.ConditionalStyleAt(at(0, 0)); len(st.MatchedRuleIDs) != 1 || st.MatchedRuleIDs[0] != r1 || !st.Bold || st.FillColor != "" {
		t.Fatalf("stop-if-true style = %+v", st)
	}

	// Snapshot parity and range evaluation.
	snap := wb.PublishSnapshot()
	if st := snap.ConditionalStyleAt(at(1, 0)); st.FillColor != "#FF0000" || !st.Bold {
		t.Fatalf("snapshot A2 style = %+v", st)
	}
	styles, err := snap.ConditionalStyles(0, 0, 0, 2, 0)
	if err != nil || len(styles) != 2 {
		t.Fatalf("snapshot ConditionalStyles = %+v err=%v", styles, err)
	}

	// calcbin round-trip.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if st := reloaded.ConditionalStyleAt(at(2, 0)); st.FillColor != "#FF0000" || !st.Bold {
		t.Fatalf("reloaded A3 style = %+v", st)
	}
	if len(reloaded.ConditionalFormats()) != 5 {
		t.Fatalf("reloaded formats = %d", len(reloaded.ConditionalFormats()))
	}
	if !wb.DeleteConditionalFormat(valueID) {
		t.Fatal("DeleteConditionalFormat failed")
	}
}

func TestProtectedRangesEnforcement(t *testing.T) {
	wb := New()
	_ = wb.SetValue(at(0, 0), cell.NewNumber(1))
	_ = wb.SetValue(at(1, 1), cell.NewNumber(2))

	id, err := wb.SetProtectedRange(ProtectedRange{
		Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 1,
		Name: "Inputs", Owner: "owner", Editors: []string{"editor"},
		Unprotected: []CellRange{{R1: 1, C1: 1, R2: 1, C2: 1}},
	})
	if err != nil {
		t.Fatalf("SetProtectedRange: %v", err)
	}
	if id == 0 {
		t.Fatal("protected range id = 0")
	}
	// Anonymous actor is blocked on A1.
	if err := wb.SetValue(at(0, 0), cell.NewNumber(5)); !errors.Is(err, ErrRangeProtected) {
		t.Fatalf("anonymous edit err = %v, want ErrRangeProtected", err)
	}
	// Unprotected B2 is editable even anonymously.
	if err := wb.SetValue(at(1, 1), cell.NewNumber(7)); err != nil {
		t.Fatalf("unprotected B2 edit: %v", err)
	}
	wb.SetActor("editor")
	if err := wb.SetValue(at(0, 0), cell.NewNumber(5)); err != nil {
		t.Fatalf("editor edit: %v", err)
	}
	wb.SetActor("other")
	if err := wb.SetValue(at(0, 0), cell.NewNumber(6)); !errors.Is(err, ErrRangeProtected) {
		t.Fatalf("other edit err = %v", err)
	}
	if !wb.PublishSnapshot().CanEditRange(at(0, 0), "owner") || wb.PublishSnapshot().CanEditRange(at(0, 0), "other") {
		t.Fatal("snapshot CanEditRange mismatch")
	}
	if wb.PublishSnapshot().CanEditRange(at(1, 1), "other") != true {
		t.Fatal("snapshot unprotected range should be editable")
	}

	// Warning-only range permits edits.
	if _, err := wb.SetProtectedRange(ProtectedRange{
		Sheet: 0, R1: 0, C1: 2, R2: 0, C2: 2, WarningOnly: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(at(0, 2), cell.NewNumber(9)); err != nil {
		t.Fatalf("warning-only edit: %v", err)
	}

	// Copy/paste destination into protected A1 is blocked for other actors.
	if err := wb.CopyRange(0, 0, 2, 0, 2, at(0, 0)); !errors.Is(err, ErrRangeProtected) {
		t.Fatalf("copy into protected range err = %v", err)
	}

	if got := wb.ProtectedRanges(); len(got) != 2 {
		t.Fatalf("ProtectedRanges = %+v", got)
	}
	if pr, ok := wb.PublishSnapshot().ProtectedRange(id); !ok || pr.Owner != "owner" || len(pr.Editors) != 1 {
		t.Fatalf("snapshot protected range = %+v, %v", pr, ok)
	}

	// calcbin round-trip.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.ProtectedRanges()) != 2 {
		t.Fatalf("reloaded protected ranges = %+v", reloaded.ProtectedRanges())
	}
	if err := reloaded.SetValue(at(0, 0), cell.NewNumber(1)); !errors.Is(err, ErrRangeProtected) {
		t.Fatalf("reloaded anonymous edit err = %v", err)
	}

	if !wb.DeleteProtectedRange(id) || wb.DeleteProtectedRange(id) {
		t.Fatal("DeleteProtectedRange existence mismatch")
	}
	if !wb.Undo() {
		t.Fatal("undo DeleteProtectedRange failed")
	}
	if _, ok := wb.ProtectedRange(id); !ok {
		t.Fatal("protected range missing after undo")
	}
}

func TestSheetsModelValidationErrors(t *testing.T) {
	wb := New()
	if _, err := wb.SetDataValidation(DataValidation{Sheet: 0, R1: 0, C1: 0, R2: 0, C2: 0, Type: DataValidationList}); err == nil {
		t.Fatal("list validation without Formula1 accepted")
	}
	if _, err := wb.SetConditionalFormat(ConditionalFormat{Sheet: 0, R1: 0, C1: 0, R2: 0, C2: 0, Type: ConditionalExpression}); err == nil {
		t.Fatal("expression conditional without Formula1 accepted")
	}
	if _, err := wb.SetProtectedRange(ProtectedRange{Sheet: 9, R1: 0, C1: 0, R2: 0, C2: 0}); err == nil {
		t.Fatal("protected range on missing sheet accepted")
	}
	if err := wb.SetValue(at(0, 0), cell.NewNumber(1)); err != nil {
		t.Fatal(err)
	}
	if issues := wb.ValidateCell(at(0, 0)); issues != nil {
		t.Fatalf("unexpected issues: %+v", issues)
	}
	// String handles in messages resolve cleanly.
	if strings.Contains(wb.Actor(), " ") {
		t.Fatal("actor unexpectedly contains whitespace")
	}
	wb.SetActor("  owner  ")
	if wb.Actor() != "owner" {
		t.Fatalf("Actor = %q", wb.Actor())
	}
}
