package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestDefinedNameConstantAndRange(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(100))
	if err := wb.SetName(DefinedName{Name: "tax", Sheet: -1, Formula: "0.2"}); err != nil {
		t.Fatalf("SetName(tax): %v", err)
	}
	mustSetFormula(t, wb, at(0, 1), "=A1*TAX")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 20)

	mustSetValue(t, wb, at(1, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(2))
	mustSetValue(t, wb, at(3, 0), cell.NewNumber(3))
	if err := wb.SetName(DefinedName{Name: "Rates", Sheet: -1, Formula: "A1:A4"}); err != nil {
		t.Fatalf("SetName(Rates): %v", err)
	}
	mustSetFormula(t, wb, at(0, 2), "=SUM(Rates)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 2), 106) // 100 + 1 + 2 + 3
}

func TestDefinedNameComposition(t *testing.T) {
	wb := New()
	if err := wb.SetName(DefinedName{Name: "Base", Sheet: -1, Formula: "10"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(DefinedName{Name: "TwiceBase", Sheet: -1, Formula: "Base*2"}); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, at(0, 0), "=TwiceBase")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 20)
}

func TestDefinedNameScopes(t *testing.T) {
	wb := New()
	if _, err := wb.AddSheet("Sheet2"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(DefinedName{Name: "N", Sheet: -1, Formula: "2"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(DefinedName{Name: "N", Sheet: 0, Formula: "1"}); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, at(0, 0), "=N")                // Sheet1: local wins
	mustSetFormula(t, wb, cell.MakeCoord(1, 0, 0), "=N") // Sheet2: global fallback
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 1)
	wantNumber(t, wb, cell.MakeCoord(1, 0, 0), 2)
}

func TestDefinedNameCycleAndMissing(t *testing.T) {
	wb := New()
	if err := wb.SetName(DefinedName{Name: "A", Sheet: -1, Formula: "B"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(DefinedName{Name: "B", Sheet: -1, Formula: "A"}); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, at(0, 0), "=A")
	mustSetFormula(t, wb, at(1, 0), "=DoesNotExist")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeError || v.Err != cell.ErrName {
		t.Errorf("cycle result = %+v, want #NAME?", v)
	}
	if v := wb.Get(at(1, 0)); v.Type != cell.TypeError || v.Err != cell.ErrName {
		t.Errorf("missing name result = %+v, want #NAME?", v)
	}
}

func TestDefinedNameDependencyOrder(t *testing.T) {
	wb := New()
	// B1 depends on a name that resolves to A1 (a formula cell), so A1 must be
	// calculated first.
	mustSetFormula(t, wb, at(0, 1), "=N*2")
	if err := wb.SetName(DefinedName{Name: "N", Sheet: -1, Formula: "A1"}); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, at(0, 0), "=2+3")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 10)
}

func TestCrossSheetReferences(t *testing.T) {
	wb := New()
	if _, err := wb.AddSheet("Sheet2"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.AddSheet("My Data"); err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, cell.MakeCoord(1, 0, 0), cell.NewNumber(7))
	mustSetValue(t, wb, cell.MakeCoord(2, 0, 0), cell.NewNumber(4))
	mustSetFormula(t, wb, at(0, 0), "=Sheet2!A1+1")
	mustSetFormula(t, wb, at(1, 0), "='My Data'!A1*2")
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(3, 0), cell.NewNumber(2))
	mustSetValue(t, wb, at(4, 0), cell.NewNumber(3))
	mustSetFormula(t, wb, cell.MakeCoord(1, 1, 0), "=SUM(Sheet1!A3:A5)")
	// A cross-sheet formula must be ordered after its precedent formula.
	mustSetFormula(t, wb, cell.MakeCoord(1, 0, 1), "=2+3")
	mustSetFormula(t, wb, at(0, 3), "=Sheet2!B1*2")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 8)
	wantNumber(t, wb, at(1, 0), 8)
	wantNumber(t, wb, cell.MakeCoord(1, 1, 0), 6)
	wantNumber(t, wb, at(0, 3), 10)
}

func TestDefinedNameWithSheetReference(t *testing.T) {
	wb := New()
	if _, err := wb.AddSheet("Sheet2"); err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(5))
	if err := wb.SetName(DefinedName{Name: "Rate", Sheet: -1, Formula: "Sheet1!A1"}); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, cell.MakeCoord(1, 0, 0), "=Rate*2")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, cell.MakeCoord(1, 0, 0), 10)
}

func TestSameFormulaTextOnDifferentSheets(t *testing.T) {
	wb := New()
	if _, err := wb.AddSheet("Sheet2"); err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb, at(0, 1), "=A1")
	mustSetValue(t, wb, cell.MakeCoord(1, 0, 0), cell.NewNumber(10))
	mustSetFormula(t, wb, cell.MakeCoord(1, 0, 1), "=A1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 1)
	wantNumber(t, wb, cell.MakeCoord(1, 0, 1), 10)
}

func TestWorkbookNameUsesCallingSheet(t *testing.T) {
	wb := New()
	second, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, cell.MakeCoord(0, 0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, cell.MakeCoord(second, 0, 0), cell.NewNumber(10))
	if err := wb.SetName(DefinedName{Name: "Rate", Sheet: -1, Formula: "A1*2"}); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, cell.MakeCoord(0, 0, 1), "=Rate")
	mustSetFormula(t, wb, cell.MakeCoord(second, 0, 1), "=Rate")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, cell.MakeCoord(0, 0, 1), 2)
	wantNumber(t, wb, cell.MakeCoord(second, 0, 1), 20)

	precedents := wb.Precedents(cell.MakeCoord(second, 0, 1))
	found := false
	for _, c := range precedents {
		if c == cell.MakeCoord(second, 0, 0) {
			found = true
		}
	}
	if !found {
		t.Fatalf("second-sheet precedents = %v, missing Data!A1", precedents)
	}

	// Incremental recalculation on one calling sheet must only dirty that
	// sheet's dependent while preserving the other sheet's value.
	mustSetValue(t, wb, cell.MakeCoord(second, 0, 0), cell.NewNumber(20))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, cell.MakeCoord(0, 0, 1), 2)
	wantNumber(t, wb, cell.MakeCoord(second, 0, 1), 40)

	// Explicitly qualified workbook names stay anchored to their sheet.
	if err := wb.SetName(DefinedName{Name: "Fixed", Sheet: -1, Formula: "Sheet1!A1"}); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, cell.MakeCoord(second, 0, 2), "=Fixed")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, cell.MakeCoord(second, 0, 2), 1)

	// Deleting sheet 0 must preserve unqualified workbook-name refs (they now
	// resolve against the remaining sheet) while qualified refs become #REF!.
	if err := wb.DeleteSheet(0); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, cell.MakeCoord(0, 0, 1), 40)
	if v := wb.Get(cell.MakeCoord(0, 0, 2)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("qualified workbook name after deleting Sheet1 = %+v, want #REF!", v)
	}
}

func TestOpaqueDefinedNamePersistenceAndStructuralRewrite(t *testing.T) {
	wb := New()
	if err := wb.SetOpaqueName(DefinedName{Name: "FutureName", Sheet: -1, Formula: "FOO(~)+A1"}); err != nil {
		t.Fatal(err)
	}
	names := wb.Names()
	if len(names) != 1 || names[0].Name != "FUTURENAME" || !names[0].Opaque || names[0].Formula != "FOO(~)+A1" {
		t.Fatalf("Names = %+v", names)
	}
	if err := wb.SetFormula(at(0, 1), "=FutureName"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeError || v.Err != cell.ErrName {
		t.Fatalf("=FutureName = %+v, want #NAME?", v)
	}
	snap := wb.PublishSnapshot()
	if len(snap.Names) != 1 || !snap.Names[0].Opaque || snap.Names[0].Formula != "FOO(~)+A1" {
		t.Fatalf("snapshot names = %+v", snap.Names)
	}

	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.Names()
	if len(got) != 1 || !got[0].Opaque || got[0].Formula != "FOO(~)+A1" {
		t.Fatalf("reloaded names = %+v", got)
	}
	reloaded.SetUndoEnabled(true)
	if err := reloaded.InsertRows(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	got = reloaded.Names()
	if len(got) != 1 || !got[0].Opaque || got[0].Formula != "FOO(~)+A2" {
		t.Fatalf("rewritten names = %+v", got)
	}
	if !reloaded.Undo() {
		t.Fatal("Undo failed")
	}
	got = reloaded.Names()
	if len(got) != 1 || !got[0].Opaque || got[0].Formula != "FOO(~)+A1" {
		t.Fatalf("names after undo = %+v", got)
	}
	if err := reloaded.SetName(DefinedName{Name: "FutureName", Sheet: -1, Formula: "=1+1"}); err != nil {
		t.Fatal(err)
	}
	got = reloaded.Names()
	if len(got) != 1 || got[0].Opaque || got[0].Formula != "=1+1" {
		t.Fatalf("replaced name = %+v", got)
	}
}

func TestNameAPI(t *testing.T) {
	wb := New()
	if err := wb.SetName(DefinedName{Name: "b_name", Sheet: -1, Formula: "2"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(DefinedName{Name: "A_NAME", Sheet: 0, Formula: "1"}); err != nil {
		t.Fatal(err)
	}
	names := wb.Names()
	if len(names) != 2 || names[0].Name != "B_NAME" || names[0].Sheet != -1 || names[1].Name != "A_NAME" {
		t.Errorf("Names() = %+v", names)
	}
	if err := wb.SetName(DefinedName{Name: "A1", Formula: "1"}); err == nil {
		t.Error("SetName(A1) should fail")
	}
	if err := wb.SetName(DefinedName{Name: "X", Sheet: 9, Formula: "1"}); err == nil {
		t.Error("SetName on missing sheet should fail")
	}
	if !wb.DeleteName("B_NAME", -1) || wb.DeleteName("B_NAME", -1) {
		t.Error("DeleteName should report existence")
	}
}
