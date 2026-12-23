package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

func TestLocalizedFormulaInput(t *testing.T) {
	wb := New()
	wb.SetInputLocale(format.InputDE)
	if err := wb.SetLocalizedFormula(at(0, 0), "=SUMME(1,5;2)"); err != nil {
		t.Fatalf("SetLocalizedFormula: %v", err)
	}
	if err := wb.SetLocalizedFormula(at(1, 0), `=SUMME({1\2;3\4})`); err != nil {
		t.Fatalf("SetLocalizedFormula array: %v", err)
	}
	if err := wb.SetLocalizedFormula(at(2, 0), "=WENN(WAHR;1,5;0)"); err != nil {
		t.Fatalf("SetLocalizedFormula IF: %v", err)
	}
	if err := wb.SetLocalizedFormula(at(3, 0), `=ZAHLENWERT("1.234,5")`); err != nil {
		t.Fatalf("SetLocalizedFormula NUMBERVALUE: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 3.5)
	wantNumber(t, wb, at(1, 0), 10)
	wantNumber(t, wb, at(2, 0), 1.5)
	wantNumber(t, wb, at(3, 0), 1234.5)

	if text, ok := wb.FormulaText(at(0, 0)); !ok || text != "=SUM(1.5,2)" {
		t.Errorf("canonical formula text = %q, %v; want =SUM(1.5,2)", text, ok)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeNumber || v.Num != 3.5 {
		t.Errorf("A1 = %+v", v)
	}
}

func TestLocalizedFormulaAndDateTimeLocales(t *testing.T) {
	wb := New()
	wb.SetInputLocale(format.InputES)
	if err := wb.SetLocalizedFormula(at(0, 0), "=SUMA(1,5;2)"); err != nil {
		t.Fatalf("SetLocalizedFormula sum: %v", err)
	}
	if err := wb.SetLocalizedFormula(at(1, 0), `=FECHANUMERO("1 de enero de 2024")`); err != nil {
		t.Fatalf("SetLocalizedFormula date: %v", err)
	}
	if err := wb.SetLocalizedFormula(at(2, 0), `=HORANUMERO("6:00 p. m.")`); err != nil {
		t.Fatalf("SetLocalizedFormula time: %v", err)
	}
	if err := wb.SetLocalizedFormula(at(3, 0), `=MAYUSC("straße")`); err != nil {
		t.Fatalf("SetLocalizedFormula upper: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 3.5)
	wantNumber(t, wb, at(1, 0), 45292)
	wantNumber(t, wb, at(2, 0), 0.75)
	v := wb.Get(at(3, 0))
	if v.Type != cell.TypeString || wb.String(v.Handle) != "STRASSE" {
		t.Fatalf("upper result = %+v", v)
	}
	if text, ok := wb.FormulaText(at(1, 0)); !ok || text != `=DATEVALUE("1 de enero de 2024")` {
		t.Errorf("date formula text = %q, %v", text, ok)
	}

	raw, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatalf("MarshalCalcBin: %v", err)
	}
	reloaded, err := UnmarshalCalcBin(raw)
	if err != nil {
		t.Fatalf("UnmarshalCalcBin: %v", err)
	}
	if err := reloaded.SetLocalizedFormula(at(4, 0), "=SUMA(1,5;2)"); err != nil {
		t.Fatalf("reloaded SetLocalizedFormula: %v", err)
	}
	if err := reloaded.SetFormula(at(5, 0), `=DATEVALUE("1 de enero de 2024")`); err != nil {
		t.Fatalf("reloaded SetFormula: %v", err)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatalf("reloaded Calculate: %v", err)
	}
	wantNumber(t, reloaded, at(4, 0), 3.5)
	wantNumber(t, reloaded, at(5, 0), 45292)
}
