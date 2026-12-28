package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestMetaFunctionsInWorkbook(t *testing.T) {
	wb := New()
	if _, err := wb.AddSheet("Data"); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, at(0, 0), "=1+2")
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(7))
	mustSetFormula(t, wb, at(0, 1), "=FORMULATEXT(A1)")
	mustSetFormula(t, wb, at(1, 1), "=ISFORMULA(A1)")
	mustSetFormula(t, wb, at(2, 1), "=SHEET()")
	mustSetFormula(t, wb, at(3, 1), "=SHEETS()")
	mustSetFormula(t, wb, at(4, 1), `=CELL("address",A1)`)
	mustSetFormula(t, wb, at(5, 1), `=CELL("width",A1)`)
	if err := wb.SetSheetMeta(0, SheetMeta{ColWidths: map[uint32]float64{0: 20}}); err != nil {
		t.Fatal(err)
	}

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 3)
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeString || wb.String(v.Handle) != "=1+2" {
		t.Errorf("FORMULATEXT(A1) = %+v", v)
	}
	if v := wb.Get(at(1, 1)); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("ISFORMULA(A1) = %+v, want TRUE", v)
	}
	wantNumber(t, wb, at(2, 1), 1)
	wantNumber(t, wb, at(3, 1), 2)
	if v := wb.Get(at(4, 1)); v.Type != cell.TypeString || wb.String(v.Handle) != "$A$1" {
		t.Errorf(`CELL("address",A1) = %+v`, v)
	}
	wantNumber(t, wb, at(5, 1), 20)
}

func TestCellStyleMetadataFunctions(t *testing.T) {
	wb := New()
	setText := func(c cell.Coord, s string) {
		t.Helper()
		if err := wb.SetValue(c, cell.NewString(wb.Intern(s))); err != nil {
			t.Fatal(err)
		}
	}
	style := func(c cell.Coord, spec CellStyleSpec) {
		t.Helper()
		if _, err := wb.SetCellStyleSpec(c, spec); err != nil {
			t.Fatal(err)
		}
	}
	style(at(0, 0), CellStyleSpec{HAlign: "left", Unlocked: true})
	setText(at(0, 0), "Left")
	style(at(1, 0), CellStyleSpec{HAlign: "right"})
	setText(at(1, 0), "Right")
	style(at(2, 0), CellStyleSpec{HAlign: "center"})
	setText(at(2, 0), "Center")
	setText(at(3, 0), "General")
	mustSetValue(t, wb, at(4, 0), cell.NewNumber(42))
	style(at(5, 0), CellStyleSpec{NumberFormat: "#,##0.00;[Red](#,##0.00)"})
	mustSetValue(t, wb, at(5, 0), cell.NewNumber(-1234.5))
	style(at(6, 0), CellStyleSpec{NumberFormat: "#,##0;(#,##0)"})
	mustSetValue(t, wb, at(6, 0), cell.NewNumber(1234.5))
	style(at(7, 0), CellStyleSpec{NumberFormat: "(#,##0);(#,##0)"})
	mustSetValue(t, wb, at(7, 0), cell.NewNumber(1234.5))
	style(at(8, 0), CellStyleSpec{NumberFormat: "$#,##0_);[Red]($#,##0)"})
	mustSetValue(t, wb, at(8, 0), cell.NewNumber(-1234))
	style(at(9, 0), CellStyleSpec{NumberFormat: "(0.00)"})
	mustSetValue(t, wb, at(9, 0), cell.NewNumber(12.3))

	formulas := []string{
		`=CELL("prefix",A1)`,
		`=CELL("prefix",A2)`,
		`=CELL("prefix",A3)`,
		`=CELL("prefix",A4)`,
		`=CELL("prefix",A5)`,
		`=CELL("protect",A1)`,
		`=CELL("protect",A5)`,
		`=CELL("color",A6)`,
		`=CELL("color",A7)`,
		`=CELL("parentheses",A8)`,
		`=CELL("parentheses",A7)`,
		`=CELL("format",A6)`,
		`=CELL("format",A7)`,
		`=CELL("format",A8)`,
		`=CELL("format",A9)`,
		`=CELL("format",A10)`,
	}
	for i, f := range formulas {
		mustSetFormula(t, wb, at(uint32(i), 1), f)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"'", `"`, "^", "'", ""} {
		v := wb.Get(at(uint32(i), 1))
		if v.Type != cell.TypeString || wb.String(v.Handle) != want {
			t.Errorf("CELL(prefix) row %d = %+v, want %q", i+1, v, want)
		}
	}
	for row, want := range map[uint32]float64{
		5:  0, // A1 unlocked
		6:  1, // A5 default locked
		7:  1, // A6 negative color
		8:  0, // A7 no negative color
		9:  1, // A8 positive parentheses
		10: 0, // A7 negative-only parentheses
	} {
		wantNumber(t, wb, at(row, 1), want)
	}
	for row, want := range map[uint32]string{
		11: ",2-",
		12: ",0",
		13: ",0()",
		14: "C0-",
		15: "F2()",
	} {
		v := wb.Get(at(row, 1))
		if v.Type != cell.TypeString || wb.String(v.Handle) != want {
			t.Errorf("CELL(format) row %d = %+v, want %q", row+1, v, want)
		}
	}
	snap := wb.PublishSnapshot()
	if info := snap.CellInfo(at(0, 0)); info.HAlign != "left" || info.Locked {
		t.Fatalf("snapshot A1 info = %+v", info)
	}
	if info := snap.CellInfo(at(5, 0)); !info.NegativeColor || info.Parentheses || !info.Locked {
		t.Fatalf("snapshot A6 info = %+v", info)
	}
	if info := snap.CellInfo(at(7, 0)); !info.Parentheses || info.NegativeColor {
		t.Fatalf("snapshot A8 info = %+v", info)
	}
}

func TestStyleEditUpdatesCellMetaAndSkipsUnaffectedFormulas(t *testing.T) {
	wb := New()
	setText := func(c cell.Coord, s string) {
		t.Helper()
		if err := wb.SetValue(c, cell.NewString(wb.Intern(s))); err != nil {
			t.Fatal(err)
		}
	}
	setText(at(0, 0), "Left")
	mustSetFormula(t, wb, at(0, 1), `=CELL("prefix",A1)`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeString || wb.String(v.Handle) != "'" {
		t.Fatalf(`CELL("prefix",A1) initial = %+v`, v)
	}
	if !wb.hasStyleMetaFormulaLocked() {
		t.Fatal("CELL formula should mark the workbook as style-metadata sensitive")
	}
	wb.SetCalcMode(CalcAuto)
	if _, err := wb.SetCellStyleSpec(at(0, 0), CellStyleSpec{HAlign: "right"}); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeString || wb.String(v.Handle) != `"` {
		t.Fatalf(`CELL("prefix",A1) after right-align = %+v`, v)
	}

	// A workbook whose formulas never call CELL does not dirty formulas when
	// only formatting changes (cached results stay valid).
	plain := New()
	mustSetValue(t, plain, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, plain, at(0, 1), "=A1+1")
	if _, err := plain.Calculate(); err != nil {
		t.Fatal(err)
	}
	if plain.hasStyleMetaFormulaLocked() {
		t.Fatal("plain SUM formula reported as style-metadata sensitive")
	}
	if _, err := plain.SetColumnStyle(0, 0, 0, CellStyleSpec{Bold: true}); err != nil {
		t.Fatal(err)
	}
	if plain.dirtyAll {
		t.Fatal("style-only edit marked the whole workbook dirty without CELL formulas")
	}
	wantNumber(t, plain, at(0, 1), 2)
}
