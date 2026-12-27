package engine

import (
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestRenameSheetRewritesFormulasAndUndo(t *testing.T) {
	wb := New()
	dataID, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, cell.MakeCoord(dataID, 0, 0), cell.NewNumber(5))
	mustSetFormula(t, wb, at(0, 0), "=Data!A1*2")
	mustSetFormula(t, wb, cell.MakeCoord(dataID, 0, 1), "=SUM(Sheet1!A1:A1)+Data!A1")
	if err := wb.SetName(DefinedName{Name: "Total", Sheet: -1, Formula: "=Data!$A$1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 10)

	if err := wb.RenameSheet(dataID, "My Data"); err != nil {
		t.Fatal(err)
	}
	if got := wb.Sheets()[1].Name; got != "My Data" {
		t.Fatalf("renamed sheet = %q", got)
	}
	if txt, _ := wb.FormulaText(at(0, 0)); txt != "='My Data'!A1*2" {
		t.Fatalf("formula after rename = %q", txt)
	}
	if txt, _ := wb.FormulaText(cell.MakeCoord(dataID, 0, 1)); txt != "=SUM(Sheet1!A1:A1)+'My Data'!A1" {
		t.Fatalf("self-qualified formula after rename = %q", txt)
	}
	wantNumber(t, wb, at(0, 0), 10)
	wantNumber(t, wb, cell.MakeCoord(dataID, 0, 1), 15)
	for _, dn := range wb.Names() {
		if dn.Name == "TOTAL" && !strings.Contains(dn.Formula, "'My Data'!") {
			t.Fatalf("defined name formula after rename = %q", dn.Formula)
		}
	}

	if err := wb.RenameSheet(dataID, "Sheet1"); err == nil {
		t.Fatal("expected duplicate sheet name error")
	}
	if err := wb.RenameSheet(dataID, " "); err == nil {
		t.Fatal("expected empty sheet name error")
	}
	if err := wb.RenameSheet(9, "Nope"); err == nil {
		t.Fatal("expected unknown sheet error")
	}

	if !wb.Undo() {
		t.Fatal("Undo returned false")
	}
	if got := wb.Sheets()[1].Name; got != "Data" {
		t.Fatalf("sheet name after undo = %q", got)
	}
	if txt, _ := wb.FormulaText(at(0, 0)); txt != "=Data!A1*2" {
		t.Fatalf("formula after undo = %q", txt)
	}
	wantNumber(t, wb, at(0, 0), 10)

	if !wb.Redo() {
		t.Fatal("Redo returned false")
	}
	if got := wb.Sheets()[1].Name; got != "My Data" {
		t.Fatalf("sheet name after redo = %q", got)
	}
}

func TestDuplicateSheetCopiesContentAndUndo(t *testing.T) {
	wb := New()
	dataID, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, cell.MakeCoord(dataID, 0, 0), cell.NewNumber(5))
	mustSetFormula(t, wb, cell.MakeCoord(dataID, 0, 1), "=A1*2")
	mustSetFormula(t, wb, at(0, 0), "=Data!A1+1")
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(dataID, 0, 0), CellStyleSpec{Bold: true}); err != nil {
		t.Fatal(err)
	}
	if err := wb.MergeCells(dataID, 2, 0, 2, 2); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetComment(Comment{Sheet: dataID, Row: 0, Col: 0, Author: "me", Text: "note"}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetDataValidation(DataValidation{
		Sheet: dataID, R1: 0, C1: 0, R2: 0, C2: 0,
		Type: DataValidationWhole, Operator: DataValidationGreaterThan, Formula1: "0",
	}); err != nil {
		t.Fatal(err)
	}
	meta := wb.SheetMeta(dataID)
	meta.FreezeRows = 1
	if err := wb.SetSheetMeta(dataID, meta); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 6)
	wantNumber(t, wb, cell.MakeCoord(dataID, 0, 1), 10)

	dupID, err := wb.DuplicateSheet(dataID, "Data Copy")
	if err != nil {
		t.Fatal(err)
	}
	if dupID != 2 {
		t.Fatalf("duplicate sheet id = %d, want 2", dupID)
	}
	sheets := wb.Sheets()
	if len(sheets) != 3 || sheets[2].Name != "Data Copy" {
		t.Fatalf("sheets after duplicate = %+v", sheets)
	}
	wantNumber(t, wb, cell.MakeCoord(dupID, 0, 0), 5)
	wantNumber(t, wb, cell.MakeCoord(dupID, 0, 1), 10)
	if txt, _ := wb.FormulaText(cell.MakeCoord(dupID, 0, 1)); txt != "=A1*2" {
		t.Fatalf("copied formula = %q", txt)
	}
	if txt, _ := wb.FormulaText(at(0, 0)); txt != "=Data!A1+1" {
		t.Fatalf("original formula changed = %q", txt)
	}
	if spec, ok := wb.StyleSpecAt(cell.MakeCoord(dupID, 0, 0)); !ok || !spec.Bold {
		t.Fatalf("copied style = %+v (ok=%v)", spec, ok)
	}
	if merges := wb.Merges(dupID); len(merges) != 1 || merges[0] != (MergeRange{R1: 2, C1: 0, R2: 2, C2: 2}) {
		t.Fatalf("copied merges = %+v", merges)
	}
	if got := wb.SheetMeta(dupID); got.FreezeRows != 1 {
		t.Fatalf("copied freeze rows = %d", got.FreezeRows)
	}
	if comments := wb.Comments(); len(comments) != 2 {
		t.Fatalf("comments after duplicate = %+v", comments)
	}
	if rules := wb.DataValidations(); len(rules) != 2 || rules[0].ID == rules[1].ID {
		t.Fatalf("validations after duplicate = %+v", rules)
	}

	if _, err := wb.DuplicateSheet(dataID, "Data Copy"); err == nil {
		t.Fatal("expected duplicate sheet name error")
	}
	if _, err := wb.DuplicateSheet(dataID, ""); err == nil {
		t.Fatal("expected empty sheet name error")
	}

	if !wb.Undo() {
		t.Fatal("Undo returned false")
	}
	if len(wb.Sheets()) != 2 {
		t.Fatalf("sheets after undo = %+v", wb.Sheets())
	}
	if v := wb.Get(cell.MakeCoord(dupID, 0, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("duplicate cell after undo = %+v", v)
	}
	if !wb.Redo() {
		t.Fatal("Redo returned false")
	}
	if len(wb.Sheets()) != 3 {
		t.Fatalf("sheets after redo = %+v", wb.Sheets())
	}
	wantNumber(t, wb, cell.MakeCoord(dupID, 0, 1), 10)
}
