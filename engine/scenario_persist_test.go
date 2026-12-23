package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestScenariosCalcBinRoundTrip(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(10))
	if err := wb.SetScenario(Scenario{
		Name:    "Base",
		Comment: "base case",
		User:    "analyst",
		Locked:  true,
		Inputs: []ScenarioInput{
			{Coord: at(0, 0), Value: cell.NewNumber(0.085)},
			{Coord: at(1, 0), Value: cell.NewString(wb.Intern("Base"))},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetScenario(Scenario{
		Name:   "Bull",
		Hidden: true,
		Inputs: []ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(0.15)}},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.Scenarios()
	if len(got) != 2 || got[0].Name != "Base" || got[1].Name != "Bull" {
		t.Fatalf("reloaded scenarios = %+v", got)
	}
	base := got[0]
	if base.Comment != "base case" || base.User != "analyst" || !base.Locked || base.Hidden {
		t.Fatalf("Base metadata = %+v", base)
	}
	if len(base.Inputs) != 2 {
		t.Fatalf("Base inputs = %+v", base.Inputs)
	}
	if base.Inputs[0].Value.Type != cell.TypeNumber || base.Inputs[0].Value.Num != 0.085 {
		t.Fatalf("Base input 0 = %+v", base.Inputs[0])
	}
	if base.Inputs[1].Value.Type != cell.TypeString || reloaded.String(base.Inputs[1].Value.Handle) != "Base" {
		t.Fatalf("Base input 1 = %+v", base.Inputs[1])
	}
	bull := got[1]
	if !bull.Hidden || bull.Locked || len(bull.Inputs) != 1 || bull.Inputs[0].Value.Num != 0.15 {
		t.Fatalf("Bull scenario = %+v", bull)
	}
}
