package xlsx

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestDataValidationXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	listID, err := wb.SetDataValidation(engine.DataValidation{
		Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 0,
		Type: engine.DataValidationList, Formula1: `"Red,Green,Blue"`,
		AllowBlank: true, ShowErrorMessage: true, ErrorTitle: "Color",
		ErrorMessage: "Pick a color", PromptTitle: "Choose", PromptMessage: "Red/Green/Blue",
		ShowInputMessage: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	wholeID, err := wb.SetDataValidation(engine.DataValidation{
		Sheet: 0, R1: 0, C1: 1, R2: 2, C2: 1,
		Type: engine.DataValidationWhole, Operator: engine.DataValidationBetween,
		Formula1: "1", Formula2: "10", ErrorStyle: engine.ValidationErrorWarning,
	})
	if err != nil {
		t.Fatal(err)
	}
	customID, err := wb.SetDataValidation(engine.DataValidation{
		Sheet: 0, R1: 0, C1: 2, R2: 2, C2: 2,
		Type: engine.DataValidationCustom, Formula1: "=C1>0",
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = listID
	_ = wholeID
	_ = customID

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	sheet := string(unzipAll(t, data)["xl/worksheets/sheet1.xml"])
	for _, want := range []string{
		`<dataValidations count="3">`,
		`type="list"`, `sqref="A1:A3"`, `formula1>`,
		`type="whole"`, `operator="between"`, `sqref="B1:B3"`,
		`errorStyle="warning"`,
		`type="custom"`, `sqref="C1:C3"`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet XML missing %q:\n%s", want, sheet)
		}
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.DataValidations()
	if len(got) != 3 {
		t.Fatalf("reloaded validations = %+v", got)
	}
	byType := make(map[engine.DataValidationType]engine.DataValidation)
	for _, dv := range got {
		byType[dv.Type] = dv
	}
	list := byType[engine.DataValidationList]
	if list.Formula1 != `"Red,Green,Blue"` || !list.AllowBlank || !list.ShowErrorMessage ||
		!list.ShowInputMessage || list.ErrorTitle != "Color" || list.ErrorMessage != "Pick a color" ||
		list.PromptTitle != "Choose" || list.PromptMessage != "Red/Green/Blue" {
		t.Fatalf("list validation = %+v", list)
	}
	whole := byType[engine.DataValidationWhole]
	if whole.Operator != engine.DataValidationBetween || whole.Formula1 != "1" || whole.Formula2 != "10" ||
		whole.ErrorStyle != engine.ValidationErrorWarning {
		t.Fatalf("whole validation = %+v", whole)
	}
	if issues := reloaded.ValidateValue(coord(0, 1, 0), cell.NewString(reloaded.Intern("Purple"))); len(issues) != 1 || issues[0].Message != "Pick a color" {
		t.Fatalf("reloaded validation issues = %+v", issues)
	}
	if issues := reloaded.ValidateValue(coord(0, 0, 1), cell.NewNumber(5)); len(issues) != 0 {
		t.Fatalf("reloaded whole valid issues = %+v", issues)
	}
}

func TestDataValidationXLSXOperatorsAndMetadata(t *testing.T) {
	wb := engine.New()
	want := make(map[cell.Coord]engine.DataValidation)
	add := func(dv engine.DataValidation) {
		id, err := wb.SetDataValidation(dv)
		if err != nil {
			t.Fatalf("SetDataValidation(%+v): %v", dv, err)
		}
		stored, ok := wb.DataValidation(id)
		if !ok {
			t.Fatalf("stored validation %d missing", id)
		}
		want[coord(dv.Sheet, dv.R1, dv.C1)] = stored
	}
	ops := []engine.DataValidationOperator{
		engine.DataValidationBetween,
		engine.DataValidationNotBetween,
		engine.DataValidationEqual,
		engine.DataValidationNotEqual,
		engine.DataValidationGreaterThan,
		engine.DataValidationGreaterThanOrEqual,
		engine.DataValidationLessThan,
		engine.DataValidationLessThanOrEqual,
	}
	for i, op := range ops {
		f2 := ""
		if op == engine.DataValidationBetween || op == engine.DataValidationNotBetween {
			f2 = "10"
		}
		add(engine.DataValidation{
			Sheet: 0, R1: 0, C1: uint32(i), R2: 0, C2: uint32(i),
			Type: engine.DataValidationWhole, Operator: op,
			Formula1: "1", Formula2: f2,
		})
	}
	typeRule := func(col uint32, dv engine.DataValidation) engine.DataValidation {
		dv.Sheet = 0
		dv.R1, dv.C1, dv.R2, dv.C2 = 1, col, 1, col
		return dv
	}
	types := []engine.DataValidation{
		typeRule(0, engine.DataValidation{
			Type: engine.DataValidationList, Operator: engine.DataValidationBetween,
			Formula1: `"One,Two"`,
		}),
		typeRule(1, engine.DataValidation{
			Type: engine.DataValidationWhole, Operator: engine.DataValidationBetween,
			Formula1: "1", Formula2: "9",
		}),
		typeRule(2, engine.DataValidation{
			Type: engine.DataValidationDecimal, Operator: engine.DataValidationBetween,
			Formula1: "1.5", Formula2: "2.5",
		}),
		typeRule(3, engine.DataValidation{
			Type: engine.DataValidationDate, Operator: engine.DataValidationBetween,
			Formula1: "45000", Formula2: "46000",
		}),
		typeRule(4, engine.DataValidation{
			Type: engine.DataValidationTime, Operator: engine.DataValidationBetween,
			Formula1: "0.1", Formula2: "0.9",
		}),
		typeRule(5, engine.DataValidation{
			Type: engine.DataValidationTextLength, Operator: engine.DataValidationBetween,
			Formula1: "1", Formula2: "5",
		}),
		typeRule(6, engine.DataValidation{
			Type: engine.DataValidationCustom, Operator: engine.DataValidationBetween,
			Formula1: "=G2>0",
		}),
		typeRule(7, engine.DataValidation{
			Type: engine.DataValidationAny, Operator: engine.DataValidationBetween,
		}),
	}
	for _, dv := range types {
		add(dv)
	}
	add(engine.DataValidation{
		Sheet: 0, R1: 2, C1: 0, R2: 2, C2: 0,
		Type: engine.DataValidationList, Operator: engine.DataValidationBetween,
		Formula1: `"Yes,No"`, AllowBlank: true, HideDropDown: true,
		ShowInputMessage: true, PromptTitle: "Choose <one> & more",
		PromptMessage:    `Pick "Yes" or "No" _x0041_`,
		ShowErrorMessage: true, ErrorTitle: "Bad & invalid",
		ErrorMessage: "Choose <Yes> or No", ErrorStyle: engine.ValidationErrorInfo,
		IMEMode: engine.DataValidationIMEFullHiragana,
	})

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	sheet := string(unzipAll(t, data)["xl/worksheets/sheet1.xml"])
	for _, op := range ops {
		if !strings.Contains(sheet, `operator="`+string(op)+`"`) {
			t.Errorf("sheet XML missing operator %q:\n%s", op, sheet)
		}
	}
	for _, wantXML := range []string{
		`<dataValidations count="17">`,
		`type="none"`,
		`type="list"`, `type="whole"`, `type="decimal"`, `type="date"`,
		`type="time"`, `type="textLength"`, `type="custom"`,
		`showDropDown="1"`, `imeMode="fullHiragana"`, `errorStyle="information"`,
		`allowBlank="1"`, `showInputMessage="1"`, `showErrorMessage="1"`,
		`promptTitle="Choose &lt;one&gt; &amp; more"`,
		`prompt="Pick &#34;Yes&#34; or &#34;No&#34; _x005F_x0041_"`,
		`errorTitle="Bad &amp; invalid"`,
		`error="Choose &lt;Yes&gt; or No"`,
		`sqref="A3:A3"`,
		`<formula1>G2&gt;0</formula1>`,
	} {
		if !strings.Contains(sheet, wantXML) {
			t.Errorf("sheet XML missing %q:\n%s", wantXML, sheet)
		}
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.DataValidations()
	if len(got) != len(want) {
		t.Fatalf("reloaded validations = %d, want %d: %+v", len(got), len(want), got)
	}
	for _, dv := range got {
		key := coord(dv.Sheet, dv.R1, dv.C1)
		exp, ok := want[key]
		if !ok {
			t.Errorf("unexpected validation at %v: %+v", key, dv)
			continue
		}
		dv.ID = exp.ID
		if dv != exp {
			t.Errorf("reloaded validation at %v = %+v, want %+v", key, dv, exp)
		}
	}
	if issues := reloaded.ValidateValue(coord(0, 1, 6), cell.NewNumber(5)); len(issues) != 0 {
		t.Fatalf("custom valid issues = %+v", issues)
	}
	if issues := reloaded.ValidateValue(coord(0, 1, 6), cell.NewNumber(-1)); len(issues) != 1 {
		t.Fatalf("custom invalid issues = %+v", issues)
	}
	if issues := reloaded.ValidateValue(coord(0, 2, 0), cell.NewString(reloaded.Intern("No"))); len(issues) != 0 {
		t.Fatalf("metadata list valid issues = %+v", issues)
	}
	if issues := reloaded.ValidateValue(coord(0, 2, 0), cell.NewString(reloaded.Intern("Maybe"))); len(issues) != 1 ||
		issues[0].Title != "Bad & invalid" || issues[0].Message != "Choose <Yes> or No" ||
		issues[0].ErrorStyle != engine.ValidationErrorInfo {
		t.Fatalf("metadata list invalid issues = %+v", issues)
	}
}

func TestDataValidationXLSXImportedAttributesAndSqrefs(t *testing.T) {
	sheetXML := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `">` +
		`<sheetData></sheetData>` +
		`<dataValidations count="3">` +
		`<dataValidation type="none" allowBlank="1" showInputMessage="1" showErrorMessage="1" ` +
		`errorStyle="information" promptTitle="Heads up" ` +
		`prompt="Use &lt;input&gt; &amp; _x005F_x0041_ 数据" errorTitle="Oops" ` +
		`error="Bad value" sqref="A:A 1:1 C2:D3"/>` +
		`<dataValidation type="custom" showDropDown="1" imeMode="fullHiragana" sqref="F:F">` +
		`<formula1>F1&gt;0</formula1></dataValidation>` +
		`<dataValidation type="list" operator="equal" sqref="G1">` +
		`<formula1>"One,Two"</formula1></dataValidation>` +
		`</dataValidations></worksheet>`
	parts := map[string]string{
		"xl/workbook.xml": xmlHeader +
			`<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": xmlHeader +
			`<Relationships xmlns="` + nsPkgRels + `">` +
			`<Relationship Id="rId1" Type="` + nsRelationships + `/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`,
		"xl/worksheets/sheet1.xml": sheetXML,
	}
	data := zipBytes(t, parts)
	wb, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	rules := wb.DataValidations()
	if len(rules) != 5 {
		t.Fatalf("imported validations = %d, want 5: %+v", len(rules), rules)
	}
	byRange := make(map[[4]uint32]engine.DataValidation)
	for _, dv := range rules {
		byRange[[4]uint32{dv.R1, dv.C1, dv.R2, dv.C2}] = dv
	}
	wantPrompt := "Use <input> & _x0041_ 数据"
	metaKey := [4]uint32{0, 0, cell.MaxRows - 1, 0}
	for _, key := range [][4]uint32{metaKey, {0, 0, 0, cell.MaxCols - 1}, {1, 2, 2, 3}} {
		dv, ok := byRange[key]
		if !ok {
			t.Fatalf("missing validation for range %v: %+v", key, rules)
		}
		if dv.Type != engine.DataValidationAny || !dv.AllowBlank || !dv.ShowInputMessage ||
			!dv.ShowErrorMessage || dv.HideDropDown || dv.IMEMode != "" ||
			dv.ErrorStyle != engine.ValidationErrorInfo ||
			dv.PromptTitle != "Heads up" || dv.PromptMessage != wantPrompt ||
			dv.ErrorTitle != "Oops" || dv.ErrorMessage != "Bad value" {
			t.Fatalf("range %v validation = %+v", key, dv)
		}
	}
	custom := byRange[[4]uint32{0, 5, cell.MaxRows - 1, 5}]
	if custom.Type != engine.DataValidationCustom || custom.Formula1 != "=F1>0" ||
		!custom.HideDropDown || custom.IMEMode != engine.DataValidationIMEFullHiragana {
		t.Fatalf("custom validation = %+v", custom)
	}
	list := byRange[[4]uint32{0, 6, 0, 6}]
	if list.Type != engine.DataValidationList || list.Operator != engine.DataValidationEqual ||
		list.Formula1 != `"One,Two"` {
		t.Fatalf("list validation = %+v", list)
	}
	if issues := wb.ValidateValue(coord(0, 99, 5), cell.NewNumber(-1)); len(issues) != 1 {
		t.Fatalf("whole-column custom invalid issues = %+v", issues)
	}
	if issues := wb.ValidateValue(coord(0, 99, 5), cell.NewNumber(2)); len(issues) != 0 {
		t.Fatalf("whole-column custom valid issues = %+v", issues)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outSheet := string(unzipAll(t, out)["xl/worksheets/sheet1.xml"])
	for _, wantXML := range []string{
		`<dataValidations count="5">`,
		`type="none"`,
		`showDropDown="1"`,
		`imeMode="fullHiragana"`,
		`errorStyle="information"`,
		`allowBlank="1"`, `showInputMessage="1"`, `showErrorMessage="1"`,
		`promptTitle="Heads up"`,
		`prompt="Use &lt;input&gt; &amp; _x005F_x0041_ 数据"`,
		`errorTitle="Oops"`, `error="Bad value"`,
		`sqref="A1:A1048576"`, `sqref="A1:XFD1"`, `sqref="C2:D3"`, `sqref="F1:F1048576"`,
		`operator="equal"`, `type="list"`,
		`<formula1>F1&gt;0</formula1>`,
	} {
		if !strings.Contains(outSheet, wantXML) {
			t.Errorf("output sheet XML missing %q:\n%s", wantXML, outSheet)
		}
	}
	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	reloadedRules := reloaded.DataValidations()
	if len(reloadedRules) != 5 {
		t.Fatalf("reloaded validations = %d: %+v", len(reloadedRules), reloadedRules)
	}
	reloadedByRange := make(map[[4]uint32]engine.DataValidation)
	for _, dv := range reloadedRules {
		reloadedByRange[[4]uint32{dv.R1, dv.C1, dv.R2, dv.C2}] = dv
	}
	meta := reloadedByRange[metaKey]
	if meta.Type != engine.DataValidationAny || meta.PromptMessage != wantPrompt ||
		meta.ErrorStyle != engine.ValidationErrorInfo || meta.ErrorTitle != "Oops" ||
		meta.ErrorMessage != "Bad value" {
		t.Fatalf("reloaded metadata = %+v", meta)
	}
	reloadedCustom := reloadedByRange[[4]uint32{0, 5, cell.MaxRows - 1, 5}]
	if reloadedCustom.Formula1 != "=F1>0" || !reloadedCustom.HideDropDown ||
		reloadedCustom.IMEMode != engine.DataValidationIMEFullHiragana {
		t.Fatalf("reloaded custom = %+v", reloadedCustom)
	}
	if reloadedByRange[[4]uint32{0, 6, 0, 6}].Operator != engine.DataValidationEqual {
		t.Fatalf("reloaded list operator = %+v", reloadedByRange[[4]uint32{0, 6, 0, 6}])
	}
}

func TestOpaqueDefinedNameXLSXRoundTrip(t *testing.T) {
	parts := map[string]string{
		"xl/workbook.xml": xmlHeader +
			`<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets>` +
			`<definedNames>` +
			`<definedName name="FutureFunc">FOO(~)+A1</definedName>` +
			`<definedName name="LocalFuture" localSheetId="0">BAR(~)</definedName>` +
			`<definedName name="GoodName">A1*2</definedName>` +
			`</definedNames></workbook>`,
		"xl/_rels/workbook.xml.rels": xmlHeader +
			`<Relationships xmlns="` + nsPkgRels + `">` +
			`<Relationship Id="rId1" Type="` + nsRelationships + `/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`,
		"xl/worksheets/sheet1.xml": xmlHeader +
			`<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData><row r="1">` +
			`<c r="A1"><v>2</v></c>` +
			`<c r="B1"><f>GoodName</f><v>2</v></c>` +
			`<c r="C1"><f>FutureFunc</f><v>0</v></c>` +
			`</row></sheetData></worksheet>`,
	}
	data := zipBytes(t, parts)
	wb, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	names := wb.Names()
	if len(names) != 3 {
		t.Fatalf("imported names = %+v", names)
	}
	byName := make(map[string]engine.DefinedName)
	for _, n := range names {
		byName[n.Name] = n
	}
	if n := byName["FUTUREFUNC"]; !n.Opaque || n.Sheet != -1 || n.Formula != "FOO(~)+A1" {
		t.Fatalf("FUTUREFUNC = %+v", n)
	}
	if n := byName["LOCALFUTURE"]; !n.Opaque || n.Sheet != 0 || n.Formula != "BAR(~)" {
		t.Fatalf("LOCALFUTURE = %+v", n)
	}
	if n := byName["GOODNAME"]; n.Opaque || n.Sheet != -1 || n.Formula != "A1*2" {
		t.Fatalf("GOODNAME = %+v", n)
	}
	mustCalc(t, wb)
	if v := wb.Get(coord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 4 {
		t.Fatalf("B1 = %+v, want 4", v)
	}
	if v := wb.Get(coord(0, 0, 2)); v.Type != cell.TypeError || v.Err != cell.ErrName {
		t.Fatalf("C1 = %+v, want #NAME?", v)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	wbXML := string(unzipAll(t, out)["xl/workbook.xml"])
	for _, want := range []string{
		`<definedName name="FUTUREFUNC">FOO(~)+A1</definedName>`,
		`<definedName name="LOCALFUTURE" localSheetId="0">BAR(~)</definedName>`,
		`<definedName name="GOODNAME">A1*2</definedName>`,
	} {
		if !strings.Contains(wbXML, want) {
			t.Errorf("workbook XML missing %q:\n%s", want, wbXML)
		}
	}
	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	if a, b := wb.PublishSnapshot().Names, reloaded.PublishSnapshot().Names; !reflect.DeepEqual(a, b) {
		t.Fatalf("round-trip names = %+v, want %+v", b, a)
	}

	authored := engine.New()
	if err := authored.SetOpaqueName(engine.DefinedName{Name: "AuthoredFuture", Sheet: -1, Formula: "FOO(~)+A1"}); err != nil {
		t.Fatal(err)
	}
	authoredData, err := Marshal(authored)
	if err != nil {
		t.Fatal(err)
	}
	authoredXML := string(unzipAll(t, authoredData)["xl/workbook.xml"])
	if !strings.Contains(authoredXML, `<definedName name="AUTHOREDFUTURE">FOO(~)+A1</definedName>`) {
		t.Fatalf("authored workbook XML missing opaque name:\n%s", authoredXML)
	}
	authoredReloaded, err := Read(bytes.NewReader(authoredData), int64(len(authoredData)))
	if err != nil {
		t.Fatal(err)
	}
	authoredNames := authoredReloaded.Names()
	if len(authoredNames) != 1 || !authoredNames[0].Opaque || authoredNames[0].Formula != "FOO(~)+A1" {
		t.Fatalf("authored reloaded names = %+v", authoredNames)
	}
}

func TestNamedFunctionXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	if err := wb.SetNamedFunction(engine.NamedFunction{
		Name:        "Double",
		Formula:     "=LAMBDA(x, x*2)",
		Description: "Doubles a value",
		Parameters:  []engine.NamedFunctionParameter{{Name: "x", Description: "value"}},
	}); err != nil {
		t.Fatal(err)
	}
	_ = wb.SetValue(coord(0, 0, 0), cell.NewNumber(21))
	_ = wb.SetFormula(coord(0, 0, 1), "=Double(A1)")
	mustCalc(t, wb)

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	workbookXML := string(unzipAll(t, data)["xl/workbook.xml"])
	if !strings.Contains(workbookXML, `comment="Doubles a value"`) {
		t.Fatalf("workbook.xml missing named function description:\n%s", workbookXML)
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	fn, ok := reloaded.NamedFunction("double")
	if !ok || fn.Description != "Doubles a value" || len(fn.Parameters) != 1 {
		t.Fatalf("reloaded named function = %+v ok=%v", fn, ok)
	}
	mustCalc(t, reloaded)
	if v := reloaded.Get(coord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 42 {
		t.Fatalf("reloaded Double(A1) = %+v", v)
	}
	if err := reloaded.SetValue(coord(0, 0, 0), cell.NewNumber(10)); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, reloaded)
	if v := reloaded.Get(coord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 20 {
		t.Fatalf("reloaded Double(A1) after edit = %+v", v)
	}
}
