package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestScenarioXMLRoundTrip(t *testing.T) {
	wb := engine.New()
	at := func(row, col uint32) cell.Coord { return cell.MakeCoord(0, row, col) }
	if err := wb.SetValue(at(0, 0), cell.NewNumber(10)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetScenario(engine.Scenario{
		Name:    "Base",
		Comment: "Base case & <default>",
		User:    "Analyst",
		Locked:  true,
		Inputs: []engine.ScenarioInput{
			{Coord: at(0, 0), Value: cell.NewNumber(0.085)},
			{Coord: at(1, 0), Value: cell.NewString(wb.Intern("Base"))},
			{Coord: at(2, 0), Value: cell.NewBool(true)},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetScenario(engine.Scenario{
		Name:   "Bull",
		Hidden: true,
		Inputs: []engine.ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(0.15)}},
	}); err != nil {
		t.Fatal(err)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, out)
	if _, ok := parts[scenarioModelsPart]; ok {
		t.Fatalf("unexpected scenarioModels part for single-sheet scenarios: %s", parts[scenarioModelsPart])
	}
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	for _, want := range []string{
		`<scenarios>`,
		`<scenario name="Base" locked="1" count="3" user="Analyst" comment="Base case &amp; &lt;default&gt;">`,
		`<inputCells r="A1" val="0.085"/>`,
		`<inputCells r="A2" val="Base"/>`,
		`<inputCells r="A3" val="TRUE"/>`,
		`<scenario name="Bull" hidden="1" count="1">`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet1.xml missing %q:\n%s", want, sheet)
		}
	}
	if strings.Index(sheet, "<sheetData>") > strings.Index(sheet, "<scenarios>") {
		t.Errorf("scenarios out of schema order:\n%s", sheet)
	}

	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.Scenarios()
	if len(got) != 2 || got[0].Name != "Base" || got[1].Name != "Bull" {
		t.Fatalf("reloaded scenarios = %+v", got)
	}
	base := got[0]
	if base.Comment != "Base case & <default>" || base.User != "Analyst" || !base.Locked || base.Hidden {
		t.Fatalf("Base metadata = %+v", base)
	}
	if len(base.Inputs) != 3 {
		t.Fatalf("Base inputs = %+v", base.Inputs)
	}
	if base.Inputs[0].Coord != at(0, 0) || base.Inputs[0].Value.Type != cell.TypeNumber || base.Inputs[0].Value.Num != 0.085 {
		t.Fatalf("Base input 0 = %+v", base.Inputs[0])
	}
	if base.Inputs[1].Coord != at(1, 0) || base.Inputs[1].Value.Type != cell.TypeString ||
		reloaded.String(base.Inputs[1].Value.Handle) != "Base" {
		t.Fatalf("Base input 1 = %+v", base.Inputs[1])
	}
	if base.Inputs[2].Coord != at(2, 0) || base.Inputs[2].Value.Type != cell.TypeBool || !base.Inputs[2].Value.Bool {
		t.Fatalf("Base input 2 = %+v", base.Inputs[2])
	}
	bull := got[1]
	if !bull.Hidden || bull.Locked || len(bull.Inputs) != 1 || bull.Inputs[0].Value.Num != 0.15 {
		t.Fatalf("Bull scenario = %+v", bull)
	}
}
