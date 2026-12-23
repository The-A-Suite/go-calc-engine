package engine

import (
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

func TestWorkbookNameStructuralPerCallingSheet(t *testing.T) {
	wb := New()
	data, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, cell.MakeCoord(0, 0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, cell.MakeCoord(0, 1, 0), cell.NewNumber(2))
	mustSetValue(t, wb, cell.MakeCoord(data, 0, 0), cell.NewNumber(10))
	mustSetValue(t, wb, cell.MakeCoord(data, 1, 0), cell.NewNumber(20))
	if err := wb.SetName(DefinedName{Name: "Rate", Sheet: -1, Formula: "A1*2"}); err != nil {
		t.Fatal(err)
	}
	mainFormula := cell.MakeCoord(0, 0, 3)
	dataFormula := cell.MakeCoord(data, 0, 3)
	mustSetFormula(t, wb, mainFormula, "=Rate")
	mustSetFormula(t, wb, dataFormula, "=Rate")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, mainFormula, 2)
	wantNumber(t, wb, dataFormula, 20)

	// Inserting a row on Data shifts only Data callers' unqualified reference.
	if err := wb.InsertRows(data, 0, 1); err != nil {
		t.Fatal(err)
	}
	dataFormula = cell.MakeCoord(data, 1, 3)
	wantNumber(t, wb, mainFormula, 2)
	wantNumber(t, wb, dataFormula, 20)
	snap := wb.PublishSnapshot()
	if len(snap.NameVariants) != 1 || snap.NameVariants[0].Name != "RATE" || snap.NameVariants[0].Sheet != data || snap.NameVariants[0].Formula != "A2*2" {
		t.Fatalf("NameVariants after Data insert = %+v", snap.NameVariants)
	}

	// Inserting a row on Sheet1 shifts only Sheet1 callers.
	if err := wb.InsertRows(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	mainFormula = cell.MakeCoord(0, 1, 3)
	wantNumber(t, wb, mainFormula, 2)
	wantNumber(t, wb, dataFormula, 20)
	names := wb.Names()
	if len(names) != 1 || names[0].Formula != "A2*2" {
		t.Fatalf("Names after Sheet1 insert = %+v", names)
	}

	// A second Data insertion leaves the Sheet1 base at A2 while Data moves to A3.
	if err := wb.InsertRows(data, 0, 1); err != nil {
		t.Fatal(err)
	}
	dataFormula = cell.MakeCoord(data, 2, 3)
	wantNumber(t, wb, mainFormula, 2)
	wantNumber(t, wb, dataFormula, 20)
	snap = wb.PublishSnapshot()
	if len(snap.NameVariants) != 1 || snap.NameVariants[0].Formula != "A3*2" {
		t.Fatalf("NameVariants after second Data insert = %+v", snap.NameVariants)
	}

	// Undo restores the prior base body and values (the shared A2*2 body
	// resolves against each calling sheet, so no variant is needed).
	if !wb.Undo() {
		t.Fatal("Undo failed")
	}
	dataFormula = cell.MakeCoord(data, 1, 3)
	wantNumber(t, wb, mainFormula, 2)
	wantNumber(t, wb, dataFormula, 20)
	if got := wb.PublishSnapshot().NameVariants; len(got) != 0 {
		t.Fatalf("NameVariants after undo = %+v", got)
	}
	if !wb.Redo() {
		t.Fatal("Redo failed")
	}
	dataFormula = cell.MakeCoord(data, 2, 3)
	wantNumber(t, wb, dataFormula, 20)
	if got := wb.PublishSnapshot().NameVariants; len(got) != 1 || got[0].Formula != "A3*2" {
		t.Fatalf("NameVariants after redo = %+v", got)
	}

	// .calcbin preserves the per-sheet variant.
	raw, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, reloaded, mainFormula, 2)
	wantNumber(t, reloaded, dataFormula, 20)
	if got := reloaded.PublishSnapshot().NameVariants; len(got) != 1 || got[0].Formula != "A3*2" {
		t.Fatalf("reloaded NameVariants = %+v", got)
	}

	// Deleting Sheet1 promotes Data's variant to the workbook-name base.
	if err := reloaded.DeleteSheet(0); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, reloaded, cell.MakeCoord(0, 2, 3), 20)
	names = reloaded.Names()
	if len(names) != 1 || names[0].Formula != "A3*2" {
		t.Fatalf("Names after deleting Sheet1 = %+v", names)
	}
	if got := reloaded.PublishSnapshot().NameVariants; len(got) != 0 {
		t.Fatalf("NameVariants after deleting Sheet1 = %+v", got)
	}
}

func TestHiddenColumnsAffectSubtotalAggregate(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, cell.MakeCoord(0, 0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, cell.MakeCoord(0, 0, 1), cell.NewNumber(2))
	mustSetValue(t, wb, cell.MakeCoord(0, 0, 2), cell.NewNumber(3))
	subtotalHidden := cell.MakeCoord(0, 1, 0)
	subtotalAll := cell.MakeCoord(0, 2, 0)
	aggHidden := cell.MakeCoord(0, 3, 0)
	aggAll := cell.MakeCoord(0, 4, 0)
	mustSetFormula(t, wb, subtotalHidden, "=SUBTOTAL(109,A1:C1)")
	mustSetFormula(t, wb, subtotalAll, "=SUBTOTAL(9,A1:C1)")
	mustSetFormula(t, wb, aggHidden, "=AGGREGATE(9,1,A1:C1)")
	mustSetFormula(t, wb, aggAll, "=AGGREGATE(9,0,A1:C1)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []cell.Coord{subtotalHidden, subtotalAll, aggHidden, aggAll} {
		wantNumber(t, wb, c, 6)
	}

	if err := wb.SetColHidden(0, 1, true); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, subtotalHidden, 4)
	wantNumber(t, wb, subtotalAll, 6)
	wantNumber(t, wb, aggHidden, 4)
	wantNumber(t, wb, aggAll, 6)

	if err := wb.SetColHidden(0, 1, false); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, subtotalHidden, 6)
	wantNumber(t, wb, aggHidden, 6)
}

func TestAggregateNestedProgramFlagsAndVisibilityOverlays(t *testing.T) {
	wb := New()
	// Nested aggregate cells whose SUBTOTAL/AGGREGATE calls do not lead the
	// formula, exercising compiled-program flags rather than formula-head text.
	mustSetValue(t, wb, cell.MakeCoord(0, 0, 1), cell.NewNumber(1)) // B1
	mustSetValue(t, wb, cell.MakeCoord(0, 1, 1), cell.NewNumber(2)) // B2
	b3 := cell.MakeCoord(0, 2, 1)
	b4 := cell.MakeCoord(0, 3, 1)
	mustSetFormula(t, wb, b3, "=1+SUBTOTAL(9,B1:B2)")
	mustSetFormula(t, wb, b4, "=IF(TRUE,_xlfn.AGGREGATE(9,4,B1:B2),0)")
	c1 := cell.MakeCoord(0, 0, 2)
	c2 := cell.MakeCoord(0, 1, 2)
	c3 := cell.MakeCoord(0, 2, 2)
	mustSetFormula(t, wb, c1, "=AGGREGATE(9,0,B1:B4)")
	mustSetFormula(t, wb, c2, "=AGGREGATE(9,4,B1:B4)")
	mustSetFormula(t, wb, c3, "=SUBTOTAL(9,B1:B4)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, b3, 4)
	wantNumber(t, wb, b4, 3)
	wantNumber(t, wb, c1, 3)
	wantNumber(t, wb, c2, 10)
	wantNumber(t, wb, c3, 6)

	snap := wb.PublishSnapshot()
	if got := snap.AggregateFormula(b3); got != formula.AggregateSubtotal {
		t.Fatalf("B3 aggregate flags = %v, want subtotal", got)
	}
	if got := snap.AggregateFormula(b4); got != formula.AggregateAggregate {
		t.Fatalf("B4 aggregate flags = %v, want aggregate", got)
	}
	if got := snap.AggregateFormula(c1); got != formula.AggregateAggregate {
		t.Fatalf("C1 aggregate flags = %v, want aggregate", got)
	}
	if got := snap.AggregateFormula(cell.MakeCoord(0, 0, 0)); got != formula.AggregateNone {
		t.Fatalf("A1 aggregate flags = %v, want none", got)
	}

	// Snapshot evaluation resolves nested aggregate cells without a
	// MetaResolver installed.
	node, err := formula.Parse("=AGGREGATE(9,0,B1:B4)", 0)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	prog, err := formula.Compile(node)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	vm := formula.NewVM(snap.In, snap)
	got, err := vm.Run(prog)
	if err != nil || got.Type != cell.TypeNumber || got.Num != 3 {
		t.Fatalf("snapshot AGGREGATE = %+v, %v; want 3", got, err)
	}

	// Hidden row/column filtering survives overlay-based snapshot and live
	// formula evaluation (conditional value previews).
	mustSetValue(t, wb, cell.MakeCoord(0, 0, 0), cell.NewNumber(1)) // A1
	mustSetValue(t, wb, cell.MakeCoord(0, 1, 0), cell.NewNumber(2)) // A2
	mustSetValue(t, wb, cell.MakeCoord(0, 2, 0), cell.NewNumber(3)) // A3
	mustSetValue(t, wb, cell.MakeCoord(0, 4, 0), cell.NewNumber(1)) // A5
	mustSetValue(t, wb, cell.MakeCoord(0, 4, 1), cell.NewNumber(2)) // B5
	mustSetValue(t, wb, cell.MakeCoord(0, 4, 2), cell.NewNumber(3)) // C5
	if err := wb.SetRowHidden(0, 1, true); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetColHidden(0, 1, true); err != nil {
		t.Fatal(err)
	}
	rowTarget := cell.MakeCoord(0, 0, 4) // E1
	colTarget := cell.MakeCoord(0, 1, 4) // E2
	mustSetValue(t, wb, rowTarget, cell.NewNumber(4))
	mustSetValue(t, wb, colTarget, cell.NewNumber(4))
	rowCF, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 4, R2: 0, C2: 4,
		Type: ConditionalCellValue, Operator: ConditionalEqual,
		Formula1: "=AGGREGATE(9,1,A1:A3)",
		Style:    ConditionalFormatStyle{FillColor: "#FF0000"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(row): %v", err)
	}
	colCF, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 1, C1: 4, R2: 1, C2: 4,
		Type: ConditionalCellValue, Operator: ConditionalEqual,
		Formula1: "=SUBTOTAL(109,A5:C5)",
		Style:    ConditionalFormatStyle{FillColor: "#00FF00"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(col): %v", err)
	}
	snap = wb.PublishSnapshot()
	if st := wb.ConditionalStyleAt(rowTarget); !conditionalStyleMatchesID(st, rowCF) {
		t.Fatalf("live hidden-row AGGREGATE conditional did not match: %+v", st)
	}
	if st := snap.ConditionalStyleAt(rowTarget); !conditionalStyleMatchesID(st, rowCF) {
		t.Fatalf("snapshot hidden-row AGGREGATE conditional did not match: %+v", st)
	}
	if st := wb.ConditionalStyleAt(colTarget); !conditionalStyleMatchesID(st, colCF) {
		t.Fatalf("live hidden-column SUBTOTAL conditional did not match: %+v", st)
	}
	if st := snap.ConditionalStyleAt(colTarget); !conditionalStyleMatchesID(st, colCF) {
		t.Fatalf("snapshot hidden-column SUBTOTAL conditional did not match: %+v", st)
	}
}

func TestUnionDefinedNamesCrossSheetAndPersistence(t *testing.T) {
	wb := New()
	data, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, cell.MakeCoord(0, 0, 0), cell.NewNumber(1))      // Sheet1!A1
	mustSetValue(t, wb, cell.MakeCoord(0, 1, 0), cell.NewNumber(2))      // Sheet1!A2
	mustSetValue(t, wb, cell.MakeCoord(0, 0, 1), cell.NewNumber(10))     // Sheet1!B1
	mustSetValue(t, wb, cell.MakeCoord(0, 1, 1), cell.NewNumber(20))     // Sheet1!B2
	mustSetValue(t, wb, cell.MakeCoord(data, 0, 0), cell.NewNumber(100)) // Data!A1
	mustSetValue(t, wb, cell.MakeCoord(data, 1, 0), cell.NewNumber(200)) // Data!A2
	mustSetValue(t, wb, cell.MakeCoord(data, 0, 1), cell.NewNumber(30))  // Data!B1
	mustSetValue(t, wb, cell.MakeCoord(data, 1, 1), cell.NewNumber(40))  // Data!B2

	if err := wb.SetName(DefinedName{Name: "Multi", Sheet: -1, Formula: "A1:A2,B1:B2"}); err != nil {
		t.Fatalf("SetName Multi: %v", err)
	}
	if err := wb.SetName(DefinedName{Name: "Cross", Sheet: -1, Formula: "Sheet1!A1:A2,Data!A1:A2"}); err != nil {
		t.Fatalf("SetName Cross: %v", err)
	}
	areas := cell.MakeCoord(0, 0, 3)
	multiSum := cell.MakeCoord(0, 1, 3)
	crossSum := cell.MakeCoord(0, 2, 3)
	crossPick := cell.MakeCoord(0, 3, 3)
	inline := cell.MakeCoord(0, 4, 3)
	spanSum := cell.MakeCoord(0, 5, 3)
	mustSetFormula(t, wb, areas, "=AREAS(Multi)")
	mustSetFormula(t, wb, multiSum, "=SUM(Multi)")
	mustSetFormula(t, wb, crossSum, "=SUM(Cross)")
	mustSetFormula(t, wb, crossPick, "=INDEX(Cross,1,1,2)")
	mustSetFormula(t, wb, inline, "=SUM((Sheet1!A1,Data!A1))")
	mustSetFormula(t, wb, spanSum, "=SUM((Sheet1:Data!A1,Sheet1!B1))")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, areas, 2)
	wantNumber(t, wb, multiSum, 33)
	wantNumber(t, wb, crossSum, 303)
	wantNumber(t, wb, crossPick, 100)
	wantNumber(t, wb, inline, 101)
	wantNumber(t, wb, spanSum, 111)
	seen := map[string]bool{}
	for _, n := range wb.Names() {
		upper := strings.ToUpper(n.Name)
		if upper != "MULTI" && upper != "CROSS" {
			continue
		}
		if n.Opaque {
			t.Fatalf("union defined name %q stored opaque", n.Name)
		}
		seen[upper] = true
	}
	if !seen["MULTI"] || !seen["CROSS"] {
		t.Fatalf("union defined names missing from %+v", wb.Names())
	}

	// Inserting a row on Data rewrites the Data area of Cross and creates a
	// Data-caller variant for the unqualified Multi union body.
	if err := wb.InsertRows(data, 0, 1); err != nil {
		t.Fatal(err)
	}
	dataSum := cell.MakeCoord(data, 5, 3)
	mustSetFormula(t, wb, dataSum, "=SUM(Multi)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after insert: %v", err)
	}
	wantNumber(t, wb, multiSum, 33)
	wantNumber(t, wb, crossSum, 303)
	wantNumber(t, wb, crossPick, 100)
	wantNumber(t, wb, dataSum, 370)
	snap := wb.PublishSnapshot()
	foundVariant := false
	for _, v := range snap.NameVariants {
		if strings.EqualFold(v.Name, "MULTI") && v.Sheet == data && v.Formula == "A2:A3,B2:B3" {
			foundVariant = true
		}
	}
	if !foundVariant {
		t.Fatalf("Multi name variants = %+v, want Data variant A2:A3,B2:B3", snap.NameVariants)
	}

	// .calcbin persistence keeps the union names, variants, and values.
	raw, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatalf("reloaded Calculate: %v", err)
	}
	wantNumber(t, reloaded, multiSum, 33)
	wantNumber(t, reloaded, crossSum, 303)
	wantNumber(t, reloaded, crossPick, 100)
	wantNumber(t, reloaded, dataSum, 370)
}
