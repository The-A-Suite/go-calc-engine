package engine

import (
	"errors"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestPerCellProtectionStylesAndPermissions(t *testing.T) {
	// Imported styles.xml protection flags are parsed into StyleSpec.
	imported := New()
	imported.SetStyles([]byte(`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`+
		`<cellXfs count="2"><xf numFmtId="0"/><xf numFmtId="0"><protection locked="0" hidden="1"/></xf></cellXfs>`+
		`</styleSheet>`), []string{"General", "General"})
	if err := imported.SetCellStyle(at(0, 0), 1); err != nil {
		t.Fatal(err)
	}
	if imported.CellLocked(at(0, 0)) {
		t.Fatal("imported locked=0 style reported locked")
	}
	if !imported.FormulaHidden(at(0, 0)) {
		t.Fatal("imported hidden=1 style did not hide formula")
	}
	spec, ok := imported.StyleSpecAt(at(0, 0))
	if !ok || !spec.Unlocked || !spec.Hidden {
		t.Fatalf("imported StyleSpecAt = %+v, %v", spec, ok)
	}
	if !imported.PublishSnapshot().CellLocked(at(0, 1)) {
		t.Fatal("default style should be locked on snapshot")
	}

	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1)) // A1 locked
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(2)) // B1 unlocked
	mustSetValue(t, wb, at(1, 1), cell.NewNumber(3)) // B2 unlocked
	mustSetValue(t, wb, at(0, 2), cell.NewNumber(5)) // C1 source
	if _, err := wb.SetCellStyleSpec(at(0, 1), CellStyleSpec{Unlocked: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(at(1, 1), CellStyleSpec{Unlocked: true}); err != nil {
		t.Fatal(err)
	}
	if wb.CellLocked(at(0, 1)) || !wb.CellLocked(at(0, 0)) {
		t.Fatal("authored unlocked/locked cell state mismatch")
	}

	opts := DefaultSheetProtectionOptions()
	opts.Objects = true
	if err := wb.SetSheetProtectionOptions(0, &opts); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetProtected(0, true); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(at(0, 0), cell.NewNumber(9)); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("locked cell edit err = %v, want ErrSheetProtected", err)
	}
	if err := wb.SetValue(at(0, 1), cell.NewNumber(20)); err != nil {
		t.Fatalf("unlocked cell edit: %v", err)
	}
	if err := wb.SetFormula(at(0, 1), "=A1+1"); err != nil {
		t.Fatalf("unlocked cell formula edit: %v", err)
	}
	if err := wb.SetCellStyle(at(0, 1), 0); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("SetCellStyle with prohibited FormatCells = %v", err)
	}
	if err := wb.SetRowHidden(0, 2, true); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("SetRowHidden with prohibited FormatRows = %v", err)
	}
	if err := wb.SetColHidden(0, 2, true); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("SetColHidden with prohibited FormatColumns = %v", err)
	}
	if err := wb.InsertRows(0, 3, 1); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("InsertRows with prohibited InsertRows = %v", err)
	}
	if err := wb.SetHyperlink(Hyperlink{Sheet: 0, Row: 0, Col: 1, Target: "https://example.com"}); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("SetHyperlink with prohibited InsertHyperlinks = %v", err)
	}
	if _, err := wb.SetAutoFilter(AutoFilter{
		Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 1, HasHeader: true,
		Columns: []AutoFilterColumn{{Column: 0, Values: []string{"1"}}},
	}); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("SetAutoFilter with prohibited AutoFilter = %v", err)
	}
	if err := wb.SetComment(Comment{Sheet: 0, Row: 0, Col: 1, Text: "note"}); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("SetComment with prohibited Objects = %v", err)
	}
	if err := wb.SetValue(at(0, 0), cell.NewNumber(9)); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("locked cell edit after permission roundtrip = %v", err)
	}

	// Allow the permission flags and confirm unlocked operations proceed.
	opts.FormatCells = false
	opts.FormatRows = false
	opts.FormatColumns = false
	opts.InsertRows = false
	opts.InsertHyperlinks = false
	opts.AutoFilter = false
	opts.Objects = false
	opts.Sort = false
	if err := wb.SetSheetProtectionOptions(0, &opts); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(at(0, 0), cell.NewNumber(9)); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("locked cell still editable after allowing other permissions: %v", err)
	}
	if err := wb.SetRowHidden(0, 2, true); err != nil {
		t.Fatalf("SetRowHidden with allowed FormatRows: %v", err)
	}
	if err := wb.SetColHidden(0, 2, true); err != nil {
		t.Fatalf("SetColHidden with allowed FormatColumns: %v", err)
	}
	if err := wb.SetHyperlink(Hyperlink{Sheet: 0, Row: 0, Col: 1, Target: "https://example.com"}); err != nil {
		t.Fatalf("SetHyperlink with allowed InsertHyperlinks: %v", err)
	}
	if err := wb.SetComment(Comment{Sheet: 0, Row: 0, Col: 1, Text: "note"}); err != nil {
		t.Fatalf("SetComment with allowed Objects: %v", err)
	}
	if _, err := wb.SetAutoFilter(AutoFilter{
		Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 1, HasHeader: true,
		Columns: []AutoFilterColumn{{Column: 0, Values: []string{"1"}}},
	}); err != nil {
		t.Fatalf("SetAutoFilter with allowed AutoFilter: %v", err)
	}
	if err := wb.SortRange(0, 0, 1, 1, 1, SortOptions{Keys: []SortKey{{Col: 0}}}); err != nil {
		t.Fatalf("SortRange on unlocked cells with allowed Sort: %v", err)
	}
	if err := wb.SetCellStyle(at(0, 0), 0); err != nil {
		t.Fatalf("SetCellStyle with allowed FormatCells: %v", err)
	}

	// Range content edits require every destination cell to be unlocked.
	if err := wb.PasteSpecial(0, 0, 2, 0, 2, at(0, 1), PasteValues); err != nil {
		t.Fatalf("PasteValues into unlocked cell: %v", err)
	}
	if err := wb.PasteSpecial(0, 0, 2, 0, 2, at(0, 0), PasteValues); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("PasteValues into locked cell = %v", err)
	}
	if err := wb.ClearContents(0, 0, 1, 0, 1); err != nil {
		t.Fatalf("ClearContents on unlocked cell: %v", err)
	}
	if err := wb.ClearContents(0, 0, 0, 0, 0); !errors.Is(err, ErrSheetProtected) {
		t.Fatalf("ClearContents on locked cell = %v", err)
	}
	if err := wb.InsertRows(0, 4, 1); err != nil {
		t.Fatalf("InsertRows with allowed InsertRows: %v", err)
	}
}

func TestApplySortStateSortsRangeAndUndo(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewString(wb.Intern("Item")))
	mustSetValue(t, wb, at(0, 1), cell.NewString(wb.Intern("Amount")))
	mustSetValue(t, wb, at(1, 0), cell.NewString(wb.Intern("b")))
	mustSetValue(t, wb, at(1, 1), cell.NewNumber(1))
	mustSetValue(t, wb, at(2, 0), cell.NewString(wb.Intern("a")))
	mustSetValue(t, wb, at(2, 1), cell.NewNumber(2))
	if err := wb.SetTable(Table{
		Name: "Sales", Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 1,
		HeaderRows: 1, Columns: []string{"Item", "Amount"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSortState(SortState{
		Sheet: 0, Table: "Sales",
		Conditions: []SortCondition{{R1: 1, C1: 1, R2: 2, C2: 1, Descending: true}},
	}); err != nil {
		t.Fatal(err)
	}
	if got := cellText(t, wb, at(1, 0)); got != "b" {
		t.Fatalf("stored order before apply A2 = %q, want b", got)
	}
	if err := wb.ApplySortState(0, "Sales"); err != nil {
		t.Fatal(err)
	}
	if got := cellText(t, wb, at(0, 0)); got != "Item" {
		t.Fatalf("header after apply A1 = %q, want Item", got)
	}
	if got := cellText(t, wb, at(1, 0)); got != "a" {
		t.Fatalf("sorted A2 = %q, want a", got)
	}
	if got := cellText(t, wb, at(2, 0)); got != "b" {
		t.Fatalf("sorted A3 = %q, want b", got)
	}
	wantNumber(t, wb, at(1, 1), 2)
	wantNumber(t, wb, at(2, 1), 1)
	if wb.LastCommand() != "Sort" {
		t.Fatalf("last command = %q, want Sort", wb.LastCommand())
	}
	if ss, ok := wb.SortState(0, "Sales"); !ok || len(ss.Conditions) != 1 {
		t.Fatalf("SortState after apply = %+v, %v", ss, ok)
	}
	if !wb.Undo() {
		t.Fatal("Undo failed")
	}
	if got := cellText(t, wb, at(1, 0)); got != "b" {
		t.Fatalf("A2 after undo = %q, want b", got)
	}
	wantNumber(t, wb, at(1, 1), 1)

	// Headerless state (condition starts on the first row) sorts every row.
	nh := New()
	mustSetValue(t, nh, at(0, 2), cell.NewNumber(3))
	mustSetValue(t, nh, at(1, 2), cell.NewNumber(1))
	mustSetValue(t, nh, at(2, 2), cell.NewNumber(2))
	if err := nh.SetSortState(SortState{
		Sheet: 0, R1: 0, C1: 2, R2: 2, C2: 2,
		Conditions: []SortCondition{{R1: 0, C1: 2, R2: 2, C2: 2}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := nh.ApplySortState(0, ""); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, nh, at(0, 2), 1)
	wantNumber(t, nh, at(1, 2), 2)
	wantNumber(t, nh, at(2, 2), 3)

	if err := nh.ApplySortState(0, "Missing"); err == nil {
		t.Fatal("missing sort state accepted")
	}
	if err := nh.SetSortState(SortState{Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 1}); err != nil {
		t.Fatal(err)
	}
	if err := nh.ApplySortState(0, ""); err == nil {
		t.Fatal("sort state without conditions accepted")
	}
	if err := nh.SetSortState(SortState{
		Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 1,
		Conditions: []SortCondition{{R1: 0, C1: 0, R2: 2, C2: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := nh.ApplySortState(0, ""); err == nil {
		t.Fatal("multi-column sort condition accepted")
	}
}

func TestSortStatePersistenceShiftsAndUndo(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewString(wb.Intern("Item")))
	mustSetValue(t, wb, at(0, 1), cell.NewString(wb.Intern("Amount")))
	mustSetValue(t, wb, at(1, 0), cell.NewString(wb.Intern("a")))
	mustSetValue(t, wb, at(1, 1), cell.NewNumber(2))
	mustSetValue(t, wb, at(2, 0), cell.NewString(wb.Intern("b")))
	mustSetValue(t, wb, at(2, 1), cell.NewNumber(1))
	if err := wb.SetTable(Table{
		Name: "Sales", Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 1,
		HeaderRows: 1, Columns: []string{"Item", "Amount"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSortState(SortState{
		Sheet: 0, Table: "Sales",
		Conditions: []SortCondition{{R1: 1, C1: 1, R2: 2, C2: 1, Descending: true}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSortState(SortState{
		Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 1, CaseSensitive: true,
		Conditions: []SortCondition{{R1: 1, C1: 0, R2: 2, C2: 0}},
	}); err != nil {
		t.Fatal(err)
	}
	tableSS, ok := wb.SortState(0, "Sales")
	if !ok || tableSS.R1 != 0 || tableSS.R2 != 2 || tableSS.C1 != 0 || tableSS.C2 != 1 || len(tableSS.Conditions) != 1 {
		t.Fatalf("table SortState = %+v, %v", tableSS, ok)
	}
	sheetSS, ok := wb.PublishSnapshot().SortState(0, "")
	if !ok || !sheetSS.CaseSensitive || len(sheetSS.Conditions) != 1 {
		t.Fatalf("snapshot sheet SortState = %+v, %v", sheetSS, ok)
	}

	if err := wb.SetSortState(SortState{
		Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 1,
		Conditions: []SortCondition{{R1: 0, C1: 2, R2: 2, C2: 2}},
	}); err == nil {
		t.Fatal("sort condition outside sort range accepted")
	}
	if err := wb.SetSortState(SortState{Sheet: 0, Table: "Missing", Conditions: []SortCondition{{R1: 0, C1: 0, R2: 0, C2: 0}}}); err == nil {
		t.Fatal("sort state for missing table accepted")
	}

	if err := wb.InsertRows(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	tableSS, ok = wb.SortState(0, "Sales")
	if !ok || tableSS.R1 != 1 || tableSS.R2 != 3 || tableSS.C1 != 0 || tableSS.C2 != 1 {
		t.Fatalf("table SortState after insert = %+v, %v", tableSS, ok)
	}
	if len(tableSS.Conditions) != 1 || tableSS.Conditions[0].R1 != 2 || tableSS.Conditions[0].R2 != 3 {
		t.Fatalf("table SortCondition after insert = %+v", tableSS.Conditions)
	}
	sheetSS, _ = wb.SortState(0, "")
	if sheetSS.R1 != 1 || sheetSS.R2 != 3 || sheetSS.Conditions[0].R1 != 2 || sheetSS.Conditions[0].R2 != 3 {
		t.Fatalf("sheet SortState after insert = %+v", sheetSS)
	}

	if !wb.Undo() {
		t.Fatal("undo insert failed")
	}
	tableSS, _ = wb.SortState(0, "Sales")
	if tableSS.R1 != 0 || tableSS.R2 != 2 || tableSS.Conditions[0].R1 != 1 || tableSS.Conditions[0].R2 != 2 {
		t.Fatalf("SortState after undo = %+v", tableSS)
	}

	raw, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reloaded.SortState(0, "Sales")
	if !ok || got.R2 != 2 || len(got.Conditions) != 1 || !got.Conditions[0].Descending {
		t.Fatalf("calcbin table SortState = %+v, %v", got, ok)
	}
	gotSheet, ok := reloaded.SortState(0, "")
	if !ok || !gotSheet.CaseSensitive || len(gotSheet.Conditions) != 1 {
		t.Fatalf("calcbin sheet SortState = %+v, %v", gotSheet, ok)
	}

	if !wb.DeleteSortState(0, "Sales") || wb.DeleteSortState(0, "Sales") {
		t.Fatal("DeleteSortState existence mismatch")
	}
	if _, ok := wb.SortState(0, "Sales"); ok {
		t.Fatal("table SortState still present after delete")
	}
	if !wb.Undo() {
		t.Fatal("undo delete sort state failed")
	}
	if _, ok := wb.SortState(0, "Sales"); !ok {
		t.Fatal("table SortState missing after undo")
	}
}
