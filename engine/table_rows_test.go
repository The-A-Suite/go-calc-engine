package engine

import (
	"errors"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestTableRowsConstraintsAndUndo(t *testing.T) {
	wb := New()
	setText := func(r, c uint32, s string) {
		t.Helper()
		if err := wb.SetValue(cell.MakeCoord(0, r, c), cell.NewString(wb.Intern(s))); err != nil {
			t.Fatal(err)
		}
	}
	setNum := func(r, c uint32, n float64) {
		t.Helper()
		if err := wb.SetValue(cell.MakeCoord(0, r, c), cell.NewNumber(n)); err != nil {
			t.Fatal(err)
		}
	}
	setBool := func(r, c uint32, b bool) {
		t.Helper()
		if err := wb.SetValue(cell.MakeCoord(0, r, c), cell.NewBool(b)); err != nil {
			t.Fatal(err)
		}
	}
	// Items!A1:E4: ID, Name, Qty, Active, Category
	headers := []string{"ID", "Name", "Qty", "Active", "Category"}
	for i, h := range headers {
		setText(0, uint32(i), h)
	}
	setText(1, 0, "I1")
	setText(1, 1, "Widget")
	setNum(1, 2, 2)
	setBool(1, 3, true)
	setText(1, 4, "C1")
	setText(2, 0, "I2")
	setText(2, 1, "Gadget")
	setNum(2, 2, 5)
	setBool(2, 3, false)
	setText(2, 4, "C2")
	// Row 3 has duplicate primary key, wrong Qty type, and invalid relationship key.
	setText(3, 0, "I1")
	setText(3, 1, "Bad")
	setText(3, 2, "oops")
	setBool(3, 3, true)
	setText(3, 4, "C9")

	// Categories!G1:H3
	setText(0, 6, "ID")
	setText(0, 7, "Label")
	setText(1, 6, "C1")
	setText(1, 7, "Hardware")
	setText(2, 6, "C2")
	setText(2, 7, "Toys")

	if err := wb.SetTable(Table{
		Name: "Categories", Sheet: 0,
		R1: 0, C1: 6, R2: 2, C2: 7, HeaderRows: 1,
		Columns:    []string{"ID", "Label"},
		PrimaryKey: "ID",
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetTable(Table{
		Name: "Items", Sheet: 0,
		R1: 0, C1: 0, R2: 3, C2: 4, HeaderRows: 1,
		Columns:         []string{"ID", "Name", "Qty", "Active", "Category"},
		PrimaryKey:      "ID",
		RequiredColumns: []string{"Name"},
		ColumnTypes: map[string]TableColumnType{
			"ID": TableColumnText, "Qty": TableColumnNumber, "Active": TableColumnBool,
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetRelationship(Relationship{
		Name:      "Items_Categories",
		FromTable: "Items", FromColumn: "Category",
		ToTable: "Categories", ToColumn: "ID",
	}); err != nil {
		t.Fatal(err)
	}

	// Table schema validation.
	issues, err := wb.ValidateTable("items")
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 2 {
		t.Fatalf("ValidateTable issues = %+v", issues)
	}
	joined := issues[0].Message + "|" + issues[1].Message
	if !strings.Contains(joined, "duplicate primary key") || !strings.Contains(joined, "expected number") {
		t.Fatalf("ValidateTable messages = %q", joined)
	}
	snapIssues, err := wb.PublishSnapshot().ValidateTable("Items")
	if err != nil || len(snapIssues) != 2 {
		t.Fatalf("snapshot ValidateTable = %+v err=%v", snapIssues, err)
	}

	relIssues, err := wb.ValidateTableRelationships("Items")
	if err != nil {
		t.Fatal(err)
	}
	if len(relIssues) != 1 || relIssues[0].Row != 3 || !strings.Contains(relIssues[0].Message, "missing reference") {
		t.Fatalf("ValidateTableRelationships = %+v", relIssues)
	}
	srelIssues, err := wb.PublishSnapshot().ValidateTableRelationships("Items")
	if err != nil || len(srelIssues) != 1 {
		t.Fatalf("snapshot ValidateTableRelationships = %+v err=%v", srelIssues, err)
	}

	// Updating the invalid row to valid values succeeds.
	if err := wb.UpdateTableRow("Items", 3, TableRow{
		"ID":       cell.NewString(wb.Intern("I3")),
		"Name":     cell.NewString(wb.Intern("Doohickey")),
		"Qty":      cell.NewNumber(7),
		"Category": cell.NewString(wb.Intern("C1")),
	}); err != nil {
		t.Fatalf("UpdateTableRow valid: %v", err)
	}
	if issues, err := wb.ValidateTable("Items"); err != nil || len(issues) != 0 {
		t.Fatalf("ValidateTable after update = %+v err=%v", issues, err)
	}
	if relIssues, err := wb.ValidateTableRelationships("Items"); err != nil || len(relIssues) != 0 {
		t.Fatalf("relationships after update = %+v err=%v", relIssues, err)
	}
	rowVals, err := wb.TableRowValues("Items", 3)
	if err != nil || relString(t, wb, rowVals["Name"]) != "Doohickey" || rowVals["Qty"].Num != 7 {
		t.Fatalf("TableRowValues = %+v err=%v", rowVals, err)
	}

	// Constraint failures.
	if err := wb.UpdateTableRow("Items", 3, TableRow{"ID": cell.NewString(wb.Intern("I1"))}); err == nil {
		t.Fatal("duplicate primary key update accepted")
	}
	if err := wb.UpdateTableRow("Items", 3, TableRow{"Name": cell.NewEmpty()}); err == nil {
		t.Fatal("blank required update accepted")
	}
	if err := wb.UpdateTableRow("Items", 3, TableRow{"Qty": cell.NewString(wb.Intern("x"))}); err == nil {
		t.Fatal("wrong type update accepted")
	}
	if err := wb.UpdateTableRow("Items", 3, TableRow{"Active": cell.NewString(wb.Intern("yes"))}); err == nil {
		t.Fatal("wrong bool update accepted")
	}
	if err := wb.UpdateTableRow("Items", 3, TableRow{"Category": cell.NewString(wb.Intern("C9"))}); err == nil {
		t.Fatal("missing relationship key update accepted")
	}
	if err := wb.UpdateTableRow("Items", 5, TableRow{"Name": cell.NewString(wb.Intern("Nope"))}); err == nil {
		t.Fatal("non-data row update accepted")
	}

	// Append expands the table and enforces constraints/relationships.
	row, err := wb.AppendTableRow("Items", TableRow{
		"ID":       cell.NewString(wb.Intern("I4")),
		"Name":     cell.NewString(wb.Intern("Sprocket")),
		"Qty":      cell.NewNumber(3),
		"Active":   cell.NewBool(true),
		"Category": cell.NewString(wb.Intern("C2")),
	})
	if err != nil {
		t.Fatalf("AppendTableRow: %v", err)
	}
	if row != 4 {
		t.Fatalf("AppendTableRow row = %d, want 4", row)
	}
	tbl, _ := wb.Table("Items")
	if tbl.R2 != 4 || tbl.R1 != 0 {
		t.Fatalf("table after append = %+v", tbl)
	}
	if relString(t, wb, wb.Get(cell.MakeCoord(0, 4, 1))) != "Sprocket" {
		t.Fatalf("appended Name = %q", relString(t, wb, wb.Get(cell.MakeCoord(0, 4, 1))))
	}
	if _, err := wb.AppendTableRow("Items", TableRow{"Name": cell.NewString(wb.Intern("NoID"))}); err == nil {
		t.Fatal("append without primary key accepted")
	}
	if _, err := wb.AppendTableRow("Items", TableRow{
		"ID": cell.NewString(wb.Intern("I1")), "Name": cell.NewString(wb.Intern("Dup")),
	}); err == nil {
		t.Fatal("append duplicate primary key accepted")
	}
	if _, err := wb.AppendTableRow("Items", TableRow{
		"ID": cell.NewString(wb.Intern("I5")), "Name": cell.NewString(wb.Intern("BadQty")),
		"Qty": cell.NewString(wb.Intern("x")),
	}); err == nil {
		t.Fatal("append wrong type accepted")
	}
	if _, err := wb.AppendTableRow("Items", TableRow{
		"ID": cell.NewString(wb.Intern("I5")), "Name": cell.NewString(wb.Intern("BadFK")),
		"Category": cell.NewString(wb.Intern("C9")),
	}); err == nil {
		t.Fatal("append missing relationship key accepted")
	}
	if err := wb.SetValue(cell.MakeCoord(0, 5, 0), cell.NewNumber(99)); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.AppendTableRow("Items", TableRow{
		"ID": cell.NewString(wb.Intern("I5")), "Name": cell.NewString(wb.Intern("Blocked")),
	}); err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Fatalf("append into occupied row err = %v", err)
	}
	if err := wb.ClearContents(0, 5, 0, 5, 0); err != nil {
		t.Fatal(err)
	}

	// Undo append.
	if row, err = wb.AppendTableRow("Items", TableRow{
		"ID": cell.NewString(wb.Intern("I5")), "Name": cell.NewString(wb.Intern("Fifth")),
		"Qty": cell.NewNumber(1), "Active": cell.NewBool(false),
		"Category": cell.NewString(wb.Intern("C1")),
	}); err != nil || row != 5 {
		t.Fatalf("AppendTableRow fifth = %d, %v", row, err)
	}
	if !wb.Undo() {
		t.Fatal("undo AppendTableRow failed")
	}
	tbl, _ = wb.Table("Items")
	if tbl.R2 != 4 {
		t.Fatalf("table R2 after undo append = %d", tbl.R2)
	}

	// DeleteTableRow shifts rows up, shrinks the table, and is undoable.
	if err := wb.DeleteTableRow("Items", 2); err != nil {
		t.Fatalf("DeleteTableRow: %v", err)
	}
	tbl, _ = wb.Table("Items")
	if tbl.R2 != 3 {
		t.Fatalf("table R2 after delete = %d", tbl.R2)
	}
	if relString(t, wb, wb.Get(cell.MakeCoord(0, 2, 0))) != "I3" {
		t.Fatalf("row 2 after delete = %q", relString(t, wb, wb.Get(cell.MakeCoord(0, 2, 0))))
	}
	if err := wb.DeleteTableRow("Items", 0); err == nil {
		t.Fatal("deleting header row accepted")
	}
	if !wb.Undo() {
		t.Fatal("undo DeleteTableRow failed")
	}
	if relString(t, wb, wb.Get(cell.MakeCoord(0, 2, 0))) != "I2" {
		t.Fatalf("row 2 after undo delete = %q", relString(t, wb, wb.Get(cell.MakeCoord(0, 2, 0))))
	}
}

func TestAppendTableRowWithTotalsAndProtection(t *testing.T) {
	wb := New()
	for i, h := range []string{"ID", "Amount"} {
		if err := wb.SetValue(cell.MakeCoord(0, 0, uint32(i)), cell.NewString(wb.Intern(h))); err != nil {
			t.Fatal(err)
		}
	}
	_ = wb.SetValue(cell.MakeCoord(0, 1, 0), cell.NewString(wb.Intern("R1")))
	_ = wb.SetValue(cell.MakeCoord(0, 1, 1), cell.NewNumber(10))
	_ = wb.SetValue(cell.MakeCoord(0, 2, 0), cell.NewString(wb.Intern("Total")))
	_ = wb.SetFormula(cell.MakeCoord(0, 2, 1), "=SUM(B2:B2)")
	if err := wb.SetTable(Table{
		Name: "Sales", Sheet: 0,
		R1: 0, C1: 0, R2: 2, C2: 1, HeaderRows: 1, TotalsRows: 1,
		Columns:     []string{"ID", "Amount"},
		PrimaryKey:  "ID",
		ColumnTypes: map[string]TableColumnType{"Amount": TableColumnNumber},
	}); err != nil {
		t.Fatal(err)
	}
	row, err := wb.AppendTableRow("Sales", TableRow{
		"ID": cell.NewString(wb.Intern("R2")), "Amount": cell.NewNumber(20),
	})
	if err != nil {
		t.Fatalf("AppendTableRow with totals: %v", err)
	}
	if row != 2 {
		t.Fatalf("append row = %d, want 2", row)
	}
	tbl, _ := wb.Table("Sales")
	if tbl.R1 != 0 || tbl.R2 != 3 || tbl.TotalsRows != 1 {
		t.Fatalf("table after append with totals = %+v", tbl)
	}
	if relString(t, wb, wb.Get(cell.MakeCoord(0, 2, 0))) != "R2" ||
		relString(t, wb, wb.Get(cell.MakeCoord(0, 3, 0))) != "Total" {
		t.Fatalf("rows after append = %q / %q",
			relString(t, wb, wb.Get(cell.MakeCoord(0, 2, 0))),
			relString(t, wb, wb.Get(cell.MakeCoord(0, 3, 0))))
	}

	// Protected range blocks append/update/delete unless actor is allowed.
	_, err = wb.SetProtectedRange(ProtectedRange{
		Sheet: 0, R1: 0, C1: 0, R2: 10, C2: 1, Owner: "owner",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wb.AppendTableRow("Sales", TableRow{
		"ID": cell.NewString(wb.Intern("R3")), "Amount": cell.NewNumber(5),
	}); !errors.Is(err, ErrRangeProtected) {
		t.Fatalf("protected append err = %v", err)
	}
	wb.SetActor("owner")
	if _, err := wb.AppendTableRow("Sales", TableRow{
		"ID": cell.NewString(wb.Intern("R3")), "Amount": cell.NewNumber(5),
	}); err != nil {
		t.Fatalf("owner append: %v", err)
	}
}
