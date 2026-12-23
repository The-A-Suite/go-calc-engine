package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestScenarioCrossSheetInputsXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	sheet2, err := wb.AddSheet("Sheet2")
	if err != nil {
		t.Fatal(err)
	}
	setValue := func(sheet uint16, row, col uint32, v cell.CellValue) {
		t.Helper()
		if err := wb.SetValue(coord(sheet, row, col), v); err != nil {
			t.Fatal(err)
		}
	}
	setValue(0, 0, 0, cell.NewNumber(1))
	setValue(0, 1, 0, cell.NewString(wb.Intern("base")))
	setValue(0, 2, 0, cell.NewBool(false))
	setValue(sheet2, 0, 0, cell.NewNumber(5))
	setValue(sheet2, 1, 0, cell.NewBool(false))
	setValue(sheet2, 2, 0, cell.NewNumber(99))
	if err := wb.SetFormula(coord(0, 0, 1), "=A1+Sheet2!A1"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(sheet2, 0, 1), "=IF(Sheet1!A3,10,20)"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetScenario(engine.Scenario{
		Name:    "Cross",
		Comment: "Cross-sheet & <case>",
		User:    "Analyst",
		Locked:  true,
		Hidden:  true,
		Inputs: []engine.ScenarioInput{
			{Coord: coord(sheet2, 2, 0), Value: cell.NewEmpty()},
			{Coord: coord(0, 1, 0), Value: cell.NewString(wb.Intern("Cross & <text>"))},
			{Coord: coord(sheet2, 0, 0), Value: cell.NewNumber(5)},
			{Coord: coord(0, 0, 0), Value: cell.NewNumber(7)},
			{Coord: coord(0, 3, 0), Value: cell.NewError(cell.ErrDiv0)},
			{Coord: coord(sheet2, 1, 0), Value: cell.NewBool(false)},
			{Coord: coord(0, 2, 0), Value: cell.NewBool(true)},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetScenario(engine.Scenario{
		Name:    "Local",
		Comment: "Local case",
		Inputs:  []engine.ScenarioInput{{Coord: coord(sheet2, 3, 0), Value: cell.NewNumber(42)}},
	}); err != nil {
		t.Fatal(err)
	}
	outputs := []cell.Coord{coord(0, 0, 1), coord(sheet2, 0, 1)}
	before, err := wb.ApplyScenario("Cross", outputs)
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != 2 || before[0].Num != 12 || before[1].Num != 10 {
		t.Fatalf("baseline Cross outputs = %+v", before)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	modelXML := string(parts[scenarioModelsPart])
	for _, want := range []string{
		`<scenarioModels xmlns="` + scenarioModelsNS + `">`,
		`<scenario name="Cross" locked="1" hidden="1" user="Analyst" comment="Cross-sheet &amp; &lt;case&gt;">`,
		`<input sheet="0" r="A1" type="number" value="7"/>`,
		`<input sheet="0" r="A2" type="string" value="Cross &amp; &lt;text&gt;"/>`,
		`<input sheet="0" r="A3" type="bool" value="1"/>`,
		`<input sheet="0" r="A4" type="error" value="#DIV/0!"/>`,
		`<input sheet="1" r="A1" type="number" value="5"/>`,
		`<input sheet="1" r="A2" type="bool" value="0"/>`,
		`<input sheet="1" r="A3" type="empty" value=""/>`,
	} {
		if !strings.Contains(modelXML, want) {
			t.Errorf("scenarioModels.xml missing %q:\n%s", want, modelXML)
		}
	}
	if strings.Contains(modelXML, `name="Local"`) || strings.Count(modelXML, "<scenario ") != 1 {
		t.Fatalf("cross-sheet part should carry only cross-sheet scenarios:\n%s", modelXML)
	}
	sheet1XML := string(parts["xl/worksheets/sheet1.xml"])
	if strings.Contains(sheet1XML, "<scenarios>") {
		t.Fatalf("sheet1.xml unexpectedly carries cross-sheet scenario group:\n%s", sheet1XML)
	}
	sheet2XML := string(parts["xl/worksheets/sheet2.xml"])
	for _, want := range []string{
		`<scenarios>`,
		`<scenario name="Local" count="1" comment="Local case">`,
		`<inputCells r="A4" val="42"/>`,
	} {
		if !strings.Contains(sheet2XML, want) {
			t.Errorf("sheet2.xml missing %q:\n%s", want, sheet2XML)
		}
	}
	if strings.Contains(sheet2XML, "Cross") {
		t.Fatalf("sheet2.xml unexpectedly carries cross-sheet scenario:\n%s", sheet2XML)
	}
	ct := string(parts["[Content_Types].xml"])
	if !strings.Contains(ct, `/xl/scenarioModels.xml`) || !strings.Contains(ct, scenarioModelsContentType) {
		t.Fatalf("content types missing scenarioModels override:\n%s", ct)
	}
	rels := string(parts["xl/_rels/workbook.xml.rels"])
	if !strings.Contains(rels, scenarioModelsRelType) || !strings.Contains(rels, `Target="scenarioModels.xml"`) {
		t.Fatalf("workbook rels missing scenarioModels relationship:\n%s", rels)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	scenarios := reloaded.Scenarios()
	if len(scenarios) != 2 || scenarios[0].Name != "Cross" || scenarios[1].Name != "Local" {
		t.Fatalf("reloaded scenarios = %+v", scenarios)
	}
	cross := scenarios[0]
	if cross.Comment != "Cross-sheet & <case>" || cross.User != "Analyst" || !cross.Locked || !cross.Hidden {
		t.Fatalf("Cross metadata = %+v", cross)
	}
	if len(cross.Inputs) != 7 {
		t.Fatalf("Cross inputs = %+v", cross.Inputs)
	}
	checkInput := func(i int, sheet uint16, row, col uint32) engine.ScenarioInput {
		t.Helper()
		in := cross.Inputs[i]
		if in.Coord != coord(sheet, row, col) {
			t.Fatalf("Cross input %d coord = %v, want sheet %d %d,%d", i, in.Coord, sheet, row, col)
		}
		return in
	}
	if in := checkInput(0, 0, 0, 0); in.Value.Type != cell.TypeNumber || in.Value.Num != 7 {
		t.Fatalf("Cross input 0 = %+v", in)
	}
	if in := checkInput(1, 0, 1, 0); in.Value.Type != cell.TypeString || reloaded.String(in.Value.Handle) != "Cross & <text>" {
		t.Fatalf("Cross input 1 = %+v", in)
	}
	if in := checkInput(2, 0, 2, 0); in.Value.Type != cell.TypeBool || !in.Value.Bool {
		t.Fatalf("Cross input 2 = %+v", in)
	}
	if in := checkInput(3, 0, 3, 0); in.Value.Type != cell.TypeError || in.Value.Err != cell.ErrDiv0 {
		t.Fatalf("Cross input 3 = %+v", in)
	}
	if in := checkInput(4, sheet2, 0, 0); in.Value.Type != cell.TypeNumber || in.Value.Num != 5 {
		t.Fatalf("Cross input 4 = %+v", in)
	}
	if in := checkInput(5, sheet2, 1, 0); in.Value.Type != cell.TypeBool || in.Value.Bool {
		t.Fatalf("Cross input 5 = %+v", in)
	}
	if in := checkInput(6, sheet2, 2, 0); in.Value.Type != cell.TypeEmpty {
		t.Fatalf("Cross input 6 = %+v", in)
	}
	if got := reloaded.PublishSnapshot().Scenarios; len(got) != 2 {
		t.Fatalf("snapshot scenarios = %+v", got)
	}
	after, err := reloaded.ApplyScenario("Cross", outputs)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 2 || after[0].Num != 12 || after[1].Num != 10 {
		t.Fatalf("reloaded Cross outputs = %+v", after)
	}
	localVals, err := reloaded.ApplyScenario("Local", outputs)
	if err != nil {
		t.Fatal(err)
	}
	if len(localVals) != 2 || localVals[0].Num != 6 || localVals[1].Num != 20 {
		t.Fatalf("reloaded Local outputs = %+v", localVals)
	}

	extras := reloaded.PackageExtras()
	if _, ok := extras.Parts[scenarioModelsPart]; ok {
		t.Fatalf("scenarioModels part remained in extras: %+v", extras.Parts[scenarioModelsPart])
	}
	for _, r := range extras.WorkbookRels {
		if strings.HasSuffix(r.Type, "/scenarioModels") {
			t.Fatalf("scenarioModels relationship remained in extras: %+v", r)
		}
	}
	for _, o := range extras.ContentTypeOverrides {
		if strings.EqualFold(strings.TrimSpace(o.PartName), "/xl/scenarioModels.xml") {
			t.Fatalf("scenarioModels content type remained in extras: %+v", o)
		}
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	if got := string(parts2[scenarioModelsPart]); got != modelXML {
		t.Fatalf("scenarioModels.xml not idempotent:\nfirst=%s\nsecond=%s", modelXML, got)
	}
	if got := strings.Count(string(parts2["xl/_rels/workbook.xml.rels"]), "/scenarioModels"); got != 1 {
		t.Fatalf("scenarioModels relationship count = %d:\n%s", got, parts2["xl/_rels/workbook.xml.rels"])
	}
	if got := strings.Count(string(parts2["[Content_Types].xml"]), scenarioModelsContentType); got != 1 {
		t.Fatalf("scenarioModels content type count = %d:\n%s", got, parts2["[Content_Types].xml"])
	}
	if got := strings.Count(string(parts2["xl/worksheets/sheet2.xml"]), `<scenario name="Local"`); got != 1 {
		t.Fatalf("second write Local scenario count = %d:\n%s", got, parts2["xl/worksheets/sheet2.xml"])
	}
}
