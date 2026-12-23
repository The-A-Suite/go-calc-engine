package engine

import (
	"errors"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func setRelText(t *testing.T, wb *Workbook, sheet uint16, r, c uint32, s string) {
	t.Helper()
	if err := wb.SetValue(cell.MakeCoord(sheet, r, c), cell.NewString(wb.Intern(s))); err != nil {
		t.Fatalf("SetValue text (%d,%d,%d): %v", sheet, r, c, err)
	}
}

func setRelNumber(t *testing.T, wb *Workbook, sheet uint16, r, c uint32, n float64) {
	t.Helper()
	if err := wb.SetValue(cell.MakeCoord(sheet, r, c), cell.NewNumber(n)); err != nil {
		t.Fatalf("SetValue number (%d,%d,%d): %v", sheet, r, c, err)
	}
}

func setupRelationalWorkbook(t *testing.T) (wb *Workbook, ordersSheet, customersSheet, regionsSheet uint16) {
	t.Helper()
	wb = New()
	var err error
	if ordersSheet, err = wb.AddSheet("OrdersSheet"); err != nil {
		t.Fatal(err)
	}
	if customersSheet, err = wb.AddSheet("CustomersSheet"); err != nil {
		t.Fatal(err)
	}
	if regionsSheet, err = wb.AddSheet("RegionsSheet"); err != nil {
		t.Fatal(err)
	}
	// Orders!A1:C5
	orderHeaders := []string{"OrderID", "CustomerID", "Total"}
	for i, h := range orderHeaders {
		setRelText(t, wb, ordersSheet, 0, uint32(i), h)
	}
	orders := []struct {
		id, customer string
		total        float64
	}{
		{"O1", "C1", 100},
		{"O2", "C1", 50},
		{"O3", "C2", 200},
		{"O4", "C9", 40},
	}
	for i, row := range orders {
		r := uint32(i + 1)
		setRelText(t, wb, ordersSheet, r, 0, row.id)
		setRelText(t, wb, ordersSheet, r, 1, row.customer)
		setRelNumber(t, wb, ordersSheet, r, 2, row.total)
	}
	if err := wb.SetTable(Table{
		Name: "Orders", Sheet: ordersSheet,
		R1: 0, C1: 0, R2: 4, C2: 2, HeaderRows: 1,
		Columns: []string{"OrderID", "CustomerID", "Total"},
	}); err != nil {
		t.Fatal(err)
	}

	// Customers!A1:C4
	customerHeaders := []string{"ID", "Name", "Region"}
	for i, h := range customerHeaders {
		setRelText(t, wb, customersSheet, 0, uint32(i), h)
	}
	customers := []struct{ id, name, region string }{
		{"C1", "Alice", "East"},
		{"C2", "Bob", "West"},
		{"C4", "Carol", "East"},
	}
	for i, row := range customers {
		r := uint32(i + 1)
		setRelText(t, wb, customersSheet, r, 0, row.id)
		setRelText(t, wb, customersSheet, r, 1, row.name)
		setRelText(t, wb, customersSheet, r, 2, row.region)
	}
	if err := wb.SetTable(Table{
		Name: "Customers", Sheet: customersSheet,
		R1: 0, C1: 0, R2: 3, C2: 2, HeaderRows: 1,
		Columns: []string{"ID", "Name", "Region"},
	}); err != nil {
		t.Fatal(err)
	}

	// Regions!A1:B3
	setRelText(t, wb, regionsSheet, 0, 0, "Region")
	setRelText(t, wb, regionsSheet, 0, 1, "Manager")
	setRelText(t, wb, regionsSheet, 1, 0, "East")
	setRelText(t, wb, regionsSheet, 1, 1, "Mia")
	setRelText(t, wb, regionsSheet, 2, 0, "West")
	setRelText(t, wb, regionsSheet, 2, 1, "Noah")
	if err := wb.SetTable(Table{
		Name: "Regions", Sheet: regionsSheet,
		R1: 0, C1: 0, R2: 2, C2: 1, HeaderRows: 1,
		Columns: []string{"Region", "Manager"},
	}); err != nil {
		t.Fatal(err)
	}
	return wb, ordersSheet, customersSheet, regionsSheet
}

func relString(t *testing.T, wb *Workbook, v cell.CellValue) string {
	t.Helper()
	if v.Type == cell.TypeEmpty {
		return ""
	}
	if v.Type != cell.TypeString {
		t.Fatalf("expected string, got %+v", v)
	}
	return wb.String(v.Handle)
}

func relRecordString(t *testing.T, wb *Workbook, rec PivotRecord, field string) string {
	t.Helper()
	v, ok := rec[field]
	if !ok {
		t.Fatalf("record missing field %q: %+v", field, rec)
	}
	return relString(t, wb, v)
}

func relRecordNumber(t *testing.T, rec PivotRecord, field string) float64 {
	t.Helper()
	v, ok := rec[field]
	if !ok || v.Type != cell.TypeNumber {
		t.Fatalf("record field %q = %+v, want number", field, v)
	}
	return v.Num
}

func TestRelationshipsAndRelated(t *testing.T) {
	wb, ordersSheet, customersSheet, _ := setupRelationalWorkbook(t)

	if err := wb.SetRelationship(Relationship{
		FromTable: "Orders", FromColumn: "CustomerID",
		ToTable: "Customers", ToColumn: "ID",
	}); err != nil {
		t.Fatalf("SetRelationship: %v", err)
	}
	if err := wb.SetRelationship(Relationship{
		Name:      "Customers_Regions",
		FromTable: "Customers", FromColumn: "Region",
		ToTable: "Regions", ToColumn: "Region",
		Cardinality: RelationshipManyToOne,
	}); err != nil {
		t.Fatalf("SetRelationship customers/regions: %v", err)
	}
	if got, ok := wb.Relationship("orders_customers"); !ok || got.Name != "Orders_Customers" ||
		got.FromTable != "Orders" || got.FromColumn != "CustomerID" ||
		got.ToTable != "Customers" || got.ToColumn != "ID" ||
		got.Cardinality != RelationshipManyToOne {
		t.Fatalf("Relationship = %+v ok=%v", got, ok)
	}
	if all := wb.Relationships(); len(all) != 2 || all[0].Name != "Customers_Regions" {
		t.Fatalf("Relationships = %+v", all)
	}
	if err := wb.SetRelationship(Relationship{Name: "Bad", FromTable: "Nope", FromColumn: "A", ToTable: "Orders", ToColumn: "OrderID"}); err == nil {
		t.Fatal("relationship with missing table accepted")
	}
	if err := wb.SetRelationship(Relationship{Name: "Bad", FromTable: "Orders", FromColumn: "Nope", ToTable: "Customers", ToColumn: "ID"}); err == nil {
		t.Fatal("relationship with missing column accepted")
	}
	if err := wb.SetRelationship(Relationship{Name: "Bad", FromTable: "Orders", FromColumn: "CustomerID", ToTable: "Customers", ToColumn: "ID", Cardinality: "weird"}); err == nil {
		t.Fatal("relationship with invalid cardinality accepted")
	}

	// Direct API lookup.
	if v, err := wb.Related("Orders_Customers", cell.NewString(wb.Intern("C1")), "Name"); err != nil || relString(t, wb, v) != "Alice" {
		t.Fatalf("Related C1 = %+v err=%v", v, err)
	}
	if v, err := wb.Related("Orders_Customers", cell.NewString(wb.Intern("C9")), "Name"); err != nil || v.Type != cell.TypeError || v.Err != cell.ErrNA {
		t.Fatalf("Related C9 = %+v err=%v", v, err)
	}
	if _, err := wb.Related("Orders_Customers", cell.NewString(wb.Intern("C1")), "Missing"); err == nil {
		t.Fatal("Related with unknown column accepted")
	}
	if _, err := wb.Related("Missing", cell.NewString(wb.Intern("C1")), "Name"); err == nil {
		t.Fatal("Related with unknown relationship accepted")
	}

	// Formula integration.
	_ = wb.SetFormula(cell.MakeCoord(0, 0, 0), `=RELATED("Orders_Customers","C1","Name")`)
	_ = wb.SetFormula(cell.MakeCoord(0, 0, 1), `=RELATED("Orders_Customers","C9","Name")`)
	_ = wb.SetFormula(cell.MakeCoord(0, 0, 2), `=RELATED("Missing","C1","Name")`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := relString(t, wb, wb.Get(cell.MakeCoord(0, 0, 0))); got != "Alice" {
		t.Fatalf("RELATED formula = %q", got)
	}
	if v := wb.Get(cell.MakeCoord(0, 0, 1)); v.Type != cell.TypeError || v.Err != cell.ErrNA {
		t.Fatalf("RELATED missing = %+v", v)
	}
	if v := wb.Get(cell.MakeCoord(0, 0, 2)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("RELATED unknown = %+v", v)
	}

	// Editing the target table refreshes the volatile RELATED formula.
	setRelText(t, wb, customersSheet, 1, 1, "Alicia")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := relString(t, wb, wb.Get(cell.MakeCoord(0, 0, 0))); got != "Alicia" {
		t.Fatalf("RELATED after edit = %q", got)
	}

	// Referential integrity.
	issues, err := wb.ValidateRelationship("Orders_Customers")
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 || issues[0].Sheet != ordersSheet || issues[0].Row != 4 ||
		!strings.Contains(issues[0].Message, "missing reference") {
		t.Fatalf("relationship issues = %+v", issues)
	}
	issues, err = wb.ValidateRelationship("Customers_Regions")
	if err != nil || len(issues) != 0 {
		t.Fatalf("customers/regions issues = %+v err=%v", issues, err)
	}

	// Snapshot parity.
	snap := wb.PublishSnapshot()
	if len(snap.Relationships) != 2 {
		t.Fatalf("snapshot Relationships = %+v", snap.Relationships)
	}
	if v, err := snap.Related("Orders_Customers", cell.NewString(snap.In.Intern("C2")), "Name"); err != nil || relString(t, wb, v) != "Bob" {
		t.Fatalf("snapshot Related = %+v err=%v", v, err)
	}
	if sissues, err := snap.ValidateRelationship("Orders_Customers"); err != nil || len(sissues) != 1 {
		t.Fatalf("snapshot issues = %+v err=%v", sissues, err)
	}

	// calcbin round-trip.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Relationships()) != 2 {
		t.Fatalf("reloaded relationships = %+v", reloaded.Relationships())
	}
	if v, err := reloaded.Related("Orders_Customers", cell.NewString(reloaded.Intern("C1")), "Name"); err != nil || relString(t, reloaded, v) != "Alicia" {
		t.Fatalf("reloaded Related = %+v err=%v", v, err)
	}

	// Undo delete.
	if !wb.DeleteRelationship("Orders_Customers") || wb.DeleteRelationship("Orders_Customers") {
		t.Fatal("DeleteRelationship existence mismatch")
	}
	if _, ok := wb.Relationship("Orders_Customers"); ok {
		t.Fatal("relationship still present after delete")
	}
	if !wb.Undo() {
		t.Fatal("undo DeleteRelationship failed")
	}
	if _, ok := wb.Relationship("Orders_Customers"); !ok {
		t.Fatal("relationship missing after undo")
	}
}

func TestJoinsAndTableJoinFormula(t *testing.T) {
	wb, _, customersSheet, _ := setupRelationalWorkbook(t)

	spec := JoinSpec{
		Name:     "OrderCustomers",
		Left:     "Orders",
		Right:    "Customers",
		LeftKey:  []string{"CustomerID"},
		RightKey: []string{"ID"},
		Type:     JoinInner,
		Columns: []JoinColumn{
			{Column: "Orders.OrderID", As: "OrderID"},
			{Column: "Customers.Name", As: "Customer"},
			{Column: "Customers.Region", As: "Region"},
			{Column: "Orders.Total", As: "Total"},
		},
	}
	if err := wb.SetJoin(spec); err != nil {
		t.Fatalf("SetJoin: %v", err)
	}
	got, ok := wb.Join("ordercustomers")
	if !ok || got.Name != "OrderCustomers" || got.Type != JoinInner || len(got.Columns) != 4 {
		t.Fatalf("Join = %+v ok=%v", got, ok)
	}
	res, err := wb.EvaluateJoin("OrderCustomers")
	if err != nil {
		t.Fatalf("EvaluateJoin: %v", err)
	}
	if len(res.Records) != 3 || len(res.Fields) != 4 || res.Fields[0] != "OrderID" {
		t.Fatalf("inner join result = %+v", res)
	}
	if relRecordString(t, wb, res.Records[0], "OrderID") != "O1" ||
		relRecordString(t, wb, res.Records[0], "Customer") != "Alice" ||
		relRecordString(t, wb, res.Records[0], "Region") != "East" ||
		relRecordNumber(t, res.Records[0], "Total") != 100 {
		t.Fatalf("first joined row = %+v", res.Records[0])
	}

	// All join types via ad-hoc evaluation.
	leftSpec := spec
	leftSpec.Name = "LeftJoin"
	leftSpec.Type = JoinLeft
	leftRes, err := wb.EvaluateJoinSpec(leftSpec)
	if err != nil || len(leftRes.Records) != 4 {
		t.Fatalf("left join = %d records err=%v", len(leftRes.Records), err)
	}
	if relRecordString(t, wb, leftRes.Records[3], "OrderID") != "O4" ||
		relRecordString(t, wb, leftRes.Records[3], "Customer") != "" {
		t.Fatalf("left join unmatched row = %+v", leftRes.Records[3])
	}
	rightSpec := spec
	rightSpec.Name = "RightJoin"
	rightSpec.Type = JoinRight
	rightRes, err := wb.EvaluateJoinSpec(rightSpec)
	if err != nil || len(rightRes.Records) != 4 {
		t.Fatalf("right join = %d records err=%v", len(rightRes.Records), err)
	}
	// C4 has no orders and appears as an unmatched right row.
	if relRecordString(t, wb, rightRes.Records[3], "OrderID") != "" ||
		relRecordString(t, wb, rightRes.Records[3], "Customer") != "Carol" {
		t.Fatalf("right join unmatched row = %+v", rightRes.Records[3])
	}
	fullSpec := spec
	fullSpec.Name = "FullJoin"
	fullSpec.Type = JoinFull
	fullRes, err := wb.EvaluateJoinSpec(fullSpec)
	if err != nil || len(fullRes.Records) != 5 {
		t.Fatalf("full join = %d records err=%v", len(fullRes.Records), err)
	}

	// Chained join over a saved join.
	if err := wb.SetJoin(JoinSpec{
		Name:     "OrderDetails",
		Left:     "OrderCustomers",
		Right:    "Regions",
		LeftKey:  []string{"Region"},
		RightKey: []string{"Region"},
		Type:     JoinLeft,
		Columns: []JoinColumn{
			{Column: "OrderID"},
			{Column: "Customer"},
			{Column: "Region"},
			{Column: "Regions.Manager", As: "Manager"},
		},
	}); err != nil {
		t.Fatalf("SetJoin chain: %v", err)
	}
	details, err := wb.EvaluateJoin("OrderDetails")
	if err != nil {
		t.Fatalf("EvaluateJoin chain: %v", err)
	}
	if len(details.Records) != 3 || len(details.Fields) != 4 {
		t.Fatalf("chained join = %+v", details)
	}
	if relRecordString(t, wb, details.Records[0], "Manager") != "Mia" ||
		relRecordString(t, wb, details.Records[2], "Manager") != "Noah" {
		t.Fatalf("chained managers = %+v %+v",
			details.Records[0], details.Records[2])
	}

	// Invalid definitions.
	if err := wb.SetJoin(JoinSpec{Name: "Bad", Left: "Orders", Right: "Nope", LeftKey: []string{"CustomerID"}, RightKey: []string{"ID"}}); err == nil {
		t.Fatal("join with missing source accepted")
	}
	if err := wb.SetJoin(JoinSpec{Name: "OrderCustomers", Left: "OrderCustomers", Right: "Orders", LeftKey: []string{"Region"}, RightKey: []string{"OrderID"}}); err == nil {
		t.Fatal("self-referential join replacement accepted")
	}
	if err := wb.SetJoin(JoinSpec{
		Name: "BadCol", Left: "Orders", Right: "Customers",
		LeftKey: []string{"CustomerID"}, RightKey: []string{"ID"},
		Columns: []JoinColumn{{Column: "Nope"}},
	}); err == nil {
		t.Fatal("join with unknown column accepted")
	}

	// Formula integration.
	base := cell.MakeCoord(0, 10, 0)
	_ = wb.SetFormula(base, `=TABLEJOIN("OrderDetails",TRUE,"OrderID","Customer","Manager")`)
	_ = wb.SetFormula(cell.MakeCoord(0, 20, 0), `=TABLEJOIN("OrderDetails",FALSE,"OrderID")`)
	_ = wb.SetFormula(cell.MakeCoord(0, 30, 0), `=TABLEJOIN("Nope")`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := relString(t, wb, wb.Get(base)); got != "OrderID" {
		t.Fatalf("TABLEJOIN header = %q", got)
	}
	if got := relString(t, wb, wb.Get(cell.MakeCoord(0, 11, 1))); got != "Alice" {
		t.Fatalf("TABLEJOIN first customer = %q", got)
	}
	if got := relString(t, wb, wb.Get(cell.MakeCoord(0, 13, 2))); got != "Noah" {
		t.Fatalf("TABLEJOIN manager = %q", got)
	}
	if v := wb.Get(cell.MakeCoord(0, 30, 0)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("TABLEJOIN unknown join = %+v", v)
	}
	if got := relString(t, wb, wb.Get(cell.MakeCoord(0, 20, 0))); got != "O1" {
		t.Fatalf("TABLEJOIN no-header first row = %q", got)
	}

	// Editing source tables refreshes TABLEJOIN (volatile).
	setRelText(t, wb, customersSheet, 1, 1, "Alicia")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := relString(t, wb, wb.Get(cell.MakeCoord(0, 11, 1))); got != "Alicia" {
		t.Fatalf("TABLEJOIN after edit = %q", got)
	}

	// Snapshot evaluation.
	snap := wb.PublishSnapshot()
	if len(snap.Joins) != 2 {
		t.Fatalf("snapshot Joins = %+v", snap.Joins)
	}
	sres, err := snap.EvaluateJoin("OrderDetails")
	if err != nil || len(sres.Records) != 3 {
		t.Fatalf("snapshot EvaluateJoin = %+v err=%v", sres, err)
	}

	// calcbin round-trip.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Joins()) != 2 {
		t.Fatalf("reloaded joins = %+v", reloaded.Joins())
	}
	if rres, err := reloaded.EvaluateJoin("OrderDetails"); err != nil || len(rres.Records) != 3 ||
		relRecordString(t, reloaded, rres.Records[0], "Customer") != "Alicia" {
		t.Fatalf("reloaded EvaluateJoin = %+v err=%v", rres, err)
	}

	// Undo delete.
	if !wb.DeleteJoin("OrderDetails") || wb.DeleteJoin("OrderDetails") {
		t.Fatal("DeleteJoin existence mismatch")
	}
	if !wb.Undo() {
		t.Fatal("undo DeleteJoin failed")
	}
	if _, ok := wb.Join("OrderDetails"); !ok {
		t.Fatal("join missing after undo")
	}
}

func TestRelationshipsValidationNonBlockingAndRelatedFirstMatch(t *testing.T) {
	wb := New()
	targetsSheet := uint16(0)
	sourcesSheet, err := wb.AddSheet("SourcesSheet")
	if err != nil {
		t.Fatal(err)
	}
	setRelText(t, wb, targetsSheet, 0, 0, "ID")
	setRelText(t, wb, targetsSheet, 0, 1, "Label")
	for i, row := range []struct{ id, label string }{
		{"A", "First"}, {"A", "Second"}, {"B", "Third"},
	} {
		r := uint32(i + 1)
		setRelText(t, wb, targetsSheet, r, 0, row.id)
		setRelText(t, wb, targetsSheet, r, 1, row.label)
	}
	if err := wb.SetTable(Table{
		Name: "Targets", Sheet: targetsSheet,
		R1: 0, C1: 0, R2: 3, C2: 1, HeaderRows: 1,
		Columns: []string{"ID", "Label"},
	}); err != nil {
		t.Fatal(err)
	}
	setRelText(t, wb, sourcesSheet, 0, 0, "Ref")
	setRelText(t, wb, sourcesSheet, 0, 1, "Note")
	for i, row := range []struct{ ref, note string }{
		{"A", "x"}, {"Z", "missing"}, {"A", "y"},
	} {
		r := uint32(i + 1)
		setRelText(t, wb, sourcesSheet, r, 0, row.ref)
		setRelText(t, wb, sourcesSheet, r, 1, row.note)
	}
	if err := wb.SetTable(Table{
		Name: "Sources", Sheet: sourcesSheet,
		R1: 0, C1: 0, R2: 3, C2: 1, HeaderRows: 1,
		Columns: []string{"Ref", "Note"},
	}); err != nil {
		t.Fatal(err)
	}

	// Defining a relationship does not block on existing dirty data; issues are
	// reported by ValidateRelationship.
	if err := wb.SetRelationship(Relationship{
		FromTable: "Sources", FromColumn: "Ref",
		ToTable: "Targets", ToColumn: "ID",
	}); err != nil {
		t.Fatalf("SetRelationship over dirty data: %v", err)
	}
	issues, err := wb.ValidateRelationship("Sources_Targets")
	if err != nil {
		t.Fatalf("ValidateRelationship: %v", err)
	}
	if len(issues) != 2 {
		t.Fatalf("issues = %+v, want 2", issues)
	}
	if issues[0].Sheet != targetsSheet || issues[0].Row != 2 || !strings.Contains(issues[0].Message, "duplicate target key") {
		t.Fatalf("issue 0 = %+v", issues[0])
	}
	if issues[1].Sheet != sourcesSheet || issues[1].Row != 2 || !strings.Contains(issues[1].Message, "missing reference") {
		t.Fatalf("issue 1 = %+v", issues[1])
	}

	// Related returns the first matching target row (table row order).
	first, err := wb.Related("Sources_Targets", cell.NewString(wb.Intern("A")), "Label")
	if err != nil || relString(t, wb, first) != "First" {
		t.Fatalf("Related first match = %+v err=%v", first, err)
	}
	snap := wb.PublishSnapshot()
	sfirst, err := snap.Related("Sources_Targets", cell.NewString(snap.In.Intern("A")), "Label")
	if err != nil || relString(t, wb, sfirst) != "First" {
		t.Fatalf("snapshot Related first match = %+v err=%v", sfirst, err)
	}

	// Strict cardinality also reports duplicate source keys, still without
	// blocking the definition.
	if err := wb.SetRelationship(Relationship{
		Name:      "Strict",
		FromTable: "Sources", FromColumn: "Ref",
		ToTable: "Targets", ToColumn: "ID",
		Cardinality: RelationshipOneToOne,
	}); err != nil {
		t.Fatalf("strict SetRelationship: %v", err)
	}
	strictIssues, err := wb.ValidateRelationship("Strict")
	if err != nil {
		t.Fatalf("strict ValidateRelationship: %v", err)
	}
	if len(strictIssues) != 3 {
		t.Fatalf("strict issues = %+v, want 3", strictIssues)
	}
	foundSourceDup, foundTargetDup, foundMissing := false, false, false
	for _, issue := range strictIssues {
		switch {
		case strings.Contains(issue.Message, "duplicate source key"):
			foundSourceDup = true
		case strings.Contains(issue.Message, "duplicate target key"):
			foundTargetDup = true
		case strings.Contains(issue.Message, "missing reference"):
			foundMissing = true
		}
	}
	if !foundSourceDup || !foundTargetDup || !foundMissing {
		t.Fatalf("strict issues missing categories: %+v", strictIssues)
	}
}

func TestJoinRowLimitConfiguredErrorAndPersistence(t *testing.T) {
	wb, _, _, _ := setupRelationalWorkbook(t)
	spec := JoinSpec{
		Name:     "OrderCustomers",
		Left:     "Orders",
		Right:    "Customers",
		LeftKey:  []string{"CustomerID"},
		RightKey: []string{"ID"},
		Type:     JoinInner,
		Columns: []JoinColumn{
			{Column: "Orders.OrderID", As: "OrderID"},
			{Column: "Customers.Name", As: "Customer"},
		},
	}
	if err := wb.SetJoin(spec); err != nil {
		t.Fatalf("SetJoin: %v", err)
	}
	if wb.MaxJoinRows() != DefaultMaxJoinRows {
		t.Fatalf("default MaxJoinRows = %d, want %d", wb.MaxJoinRows(), DefaultMaxJoinRows)
	}
	if wb.PublishSnapshot().MaxJoinRows != DefaultMaxJoinRows {
		t.Fatalf("snapshot default MaxJoinRows = %d", wb.PublishSnapshot().MaxJoinRows)
	}
	// The cap allows exactly that many output rows.
	wb.SetMaxJoinRows(3)
	if wb.MaxJoinRows() != 3 {
		t.Fatalf("MaxJoinRows = %d, want 3", wb.MaxJoinRows())
	}
	res, err := wb.EvaluateJoin("OrderCustomers")
	if err != nil || len(res.Records) != 3 {
		t.Fatalf("join at limit = %d records err=%v", len(res.Records), err)
	}
	snap := wb.PublishSnapshot()
	if snap.MaxJoinRows != 3 {
		t.Fatalf("snapshot MaxJoinRows = %d, want 3", snap.MaxJoinRows)
	}
	if sres, err := snap.EvaluateJoin("OrderCustomers"); err != nil || len(sres.Records) != 3 {
		t.Fatalf("snapshot join at limit = %d records err=%v", len(sres.Records), err)
	}
	// Exceeding the cap fails with ErrJoinRowLimit for saved and ad-hoc joins.
	wb.SetMaxJoinRows(2)
	if _, err := wb.EvaluateJoin("OrderCustomers"); !errors.Is(err, ErrJoinRowLimit) {
		t.Fatalf("EvaluateJoin over limit err = %v, want ErrJoinRowLimit", err)
	}
	if _, err := wb.EvaluateJoinSpec(spec); !errors.Is(err, ErrJoinRowLimit) {
		t.Fatalf("EvaluateJoinSpec over limit err = %v, want ErrJoinRowLimit", err)
	}
	if _, err := wb.PublishSnapshot().EvaluateJoin("OrderCustomers"); !errors.Is(err, ErrJoinRowLimit) {
		t.Fatalf("snapshot EvaluateJoin over limit err = %v, want ErrJoinRowLimit", err)
	}

	// The cap is undoable and persisted in .calcbin.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.MaxJoinRows() != 2 {
		t.Fatalf("reloaded MaxJoinRows = %d, want 2", reloaded.MaxJoinRows())
	}
	if _, err := reloaded.EvaluateJoin("OrderCustomers"); !errors.Is(err, ErrJoinRowLimit) {
		t.Fatalf("reloaded EvaluateJoin over limit err = %v, want ErrJoinRowLimit", err)
	}
	if !wb.Undo() || wb.MaxJoinRows() != 3 {
		t.Fatalf("undo MaxJoinRows = %d, want 3", wb.MaxJoinRows())
	}
	if !wb.Redo() || wb.MaxJoinRows() != 2 {
		t.Fatalf("redo MaxJoinRows = %d, want 2", wb.MaxJoinRows())
	}
	wb.SetMaxJoinRows(0)
	if wb.MaxJoinRows() != DefaultMaxJoinRows {
		t.Fatalf("zero MaxJoinRows = %d, want default", wb.MaxJoinRows())
	}
	wb.SetMaxJoinRows(-5)
	if wb.MaxJoinRows() != DefaultMaxJoinRows {
		t.Fatalf("negative MaxJoinRows = %d, want default", wb.MaxJoinRows())
	}
}

func TestMultiTablePivotAndReports(t *testing.T) {
	wb, ordersSheet, _, _ := setupRelationalWorkbook(t)
	if err := wb.SetJoin(JoinSpec{
		Name:     "OrderCustomers",
		Left:     "Orders",
		Right:    "Customers",
		LeftKey:  []string{"CustomerID"},
		RightKey: []string{"ID"},
		Type:     JoinInner,
		Columns: []JoinColumn{
			{Column: "Orders.OrderID", As: "OrderID"},
			{Column: "Customers.Name", As: "Customer"},
			{Column: "Customers.Region", As: "Region"},
			{Column: "Orders.Total", As: "Total"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	if err := wb.SetPivotTable(PivotTable{
		Name:  "SalesByRegion",
		Sheet: 0,
		R1:    2, C1: 0, R2: 8, C2: 3,
		RowFields: []string{"Region"},
		DataFields: []PivotDataField{
			{Name: "Revenue", Field: "Total", Aggregation: "sum"},
			{Name: "Orders", Field: "OrderID", Aggregation: "count"},
		},
		Source: &PivotSource{Join: "OrderCustomers"},
	}); err != nil {
		t.Fatalf("SetPivotTable: %v", err)
	}
	refreshed, err := wb.RefreshPivot("SalesByRegion")
	if err != nil {
		t.Fatalf("RefreshPivot: %v", err)
	}
	if len(refreshed.Records) != 3 || len(refreshed.Fields) != 4 {
		t.Fatalf("refreshed pivot = %+v", refreshed)
	}
	grid, err := wb.PivotGrid("SalesByRegion")
	if err != nil {
		t.Fatal(err)
	}
	if len(grid.RowKeys) != 2 || grid.RowKeys[0][0] != "East" || grid.RowKeys[1][0] != "West" {
		t.Fatalf("row keys = %+v", grid.RowKeys)
	}
	// Values[0][row][col]: Revenue East=150, West=200; Orders East=2, West=1.
	if grid.Values[0][0][0].Num != 150 || grid.Values[0][1][0].Num != 200 ||
		grid.Values[1][0][0].Num != 2 || grid.Values[1][1][0].Num != 1 {
		t.Fatalf("grid values = %+v", grid.Values)
	}
	snap := wb.PublishSnapshot()
	sgrid, err := snap.PivotGrid("SalesByRegion")
	if err != nil || sgrid.Values[0][0][0].Num != 150 {
		t.Fatalf("snapshot grid = %+v err=%v", sgrid, err)
	}

	_ = wb.SetFormula(cell.MakeCoord(0, 0, 5), `=GETPIVOTDATA("Revenue","SalesByRegion","Region","East")`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := wb.Get(cell.MakeCoord(0, 0, 5)).Num; got != 150 {
		t.Fatalf("GETPIVOTDATA revenue = %v", got)
	}

	// Editing source data and refreshing updates pivot and GETPIVOTDATA.
	setRelNumber(t, wb, ordersSheet, 1, 2, 120)
	if _, err := wb.RefreshPivot("SalesByRegion"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	grid, _ = wb.PivotGrid("SalesByRegion")
	if grid.Values[0][0][0].Num != 170 {
		t.Fatalf("refreshed revenue = %v", grid.Values[0][0][0].Num)
	}
	if got := wb.Get(cell.MakeCoord(0, 0, 5)).Num; got != 170 {
		t.Fatalf("GETPIVOTDATA after refresh = %v", got)
	}

	// calcbin round-trip preserves the join source and refreshed records.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	rp, ok := reloaded.PivotTable("SalesByRegion")
	if !ok || rp.Source == nil || rp.Source.Join != "OrderCustomers" || len(rp.Records) != 3 {
		t.Fatalf("reloaded pivot = %+v ok=%v", rp, ok)
	}
	if _, err := reloaded.RefreshPivot("SalesByRegion"); err != nil {
		t.Fatalf("reloaded RefreshPivot: %v", err)
	}

	// Report evaluation.
	if err := wb.SetReport(ReportSpec{
		Name:    "RegionSales",
		Source:  "OrderCustomers",
		GroupBy: []string{"Region"},
		Measures: []ReportMeasure{
			{Name: "Revenue", Field: "Total", Aggregation: "sum"},
			{Name: "OrderCount", Field: "OrderID", Aggregation: "count"},
		},
		Filters: []ReportFilter{{Field: "Total", Operator: FilterGreaterThan, Value: "50"}},
		Sort:    []ReportSort{{Field: "Revenue", Descending: true}},
		Limit:   2,
	}); err != nil {
		t.Fatalf("SetReport: %v", err)
	}
	report, err := wb.EvaluateReport("RegionSales")
	if err != nil {
		t.Fatalf("EvaluateReport: %v", err)
	}
	if len(report.Fields) != 3 || report.Fields[0] != "Region" || report.Fields[1] != "Revenue" || report.Fields[2] != "OrderCount" {
		t.Fatalf("report fields = %+v", report.Fields)
	}
	if len(report.Records) != 2 {
		t.Fatalf("report records = %+v", report.Records)
	}
	// After O1 total was changed to 120: East rows O1(120), O2(50); filter > 50 keeps O1 only.
	if relRecordString(t, wb, report.Records[0], "Region") != "West" ||
		relRecordNumber(t, report.Records[0], "Revenue") != 200 {
		t.Fatalf("report row 0 = %+v", report.Records[0])
	}
	if relRecordString(t, wb, report.Records[1], "Region") != "East" ||
		relRecordNumber(t, report.Records[1], "Revenue") != 120 ||
		relRecordNumber(t, report.Records[1], "OrderCount") != 1 {
		t.Fatalf("report row 1 = %+v", report.Records[1])
	}
	if _, ok := wb.Report("regionsales"); !ok {
		t.Fatal("Report lookup failed")
	}
	if len(wb.Reports()) != 1 {
		t.Fatalf("Reports = %+v", wb.Reports())
	}
	sreport, err := wb.PublishSnapshot().EvaluateReport("RegionSales")
	if err != nil {
		t.Fatalf("snapshot EvaluateReport: %v", err)
	}
	if len(sreport.Records) != 2 || relRecordNumber(t, sreport.Records[0], "Revenue") != 200 {
		t.Fatalf("snapshot report = %+v", sreport)
	}

	// Ad-hoc global aggregate.
	agg, err := wb.EvaluateReportSpec(ReportSpec{
		Name:     "All",
		Source:   "OrderCustomers",
		Measures: []ReportMeasure{{Name: "Revenue", Field: "Total", Aggregation: "sum"}},
	})
	if err != nil || len(agg.Records) != 1 || agg.Records[0]["Revenue"].Num != 370 {
		t.Fatalf("global report = %+v err=%v", agg, err)
	}

	// Validation errors.
	if err := wb.SetReport(ReportSpec{Name: "BadSource", Source: "Nope", Measures: []ReportMeasure{{Field: "X"}}}); err == nil {
		t.Fatal("report with missing source accepted")
	}
	if err := wb.SetReport(ReportSpec{Name: "BadField", Source: "OrderCustomers", Measures: []ReportMeasure{{Field: "Nope"}}}); err == nil {
		t.Fatal("report with missing field accepted")
	}
	if err := wb.SetReport(ReportSpec{Name: "BadAgg", Source: "OrderCustomers", Measures: []ReportMeasure{{Field: "Total", Aggregation: "median"}}}); err == nil {
		t.Fatal("report with invalid aggregation accepted")
	}
	if err := wb.SetReport(ReportSpec{Name: "BadFilter", Source: "OrderCustomers", Measures: []ReportMeasure{{Field: "Total"}}, Filters: []ReportFilter{{Field: "Total", Operator: FilterCustom}}}); err == nil {
		t.Fatal("report with custom filter accepted")
	}

	// calcbin round-trip for reports.
	data, err = MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err = UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Reports()) != 1 {
		t.Fatalf("reloaded reports = %+v", reloaded.Reports())
	}
	if rr, err := reloaded.EvaluateReport("RegionSales"); err != nil || len(rr.Records) != 2 ||
		relRecordNumber(t, rr.Records[0], "Revenue") != 200 {
		t.Fatalf("reloaded report = %+v err=%v", rr, err)
	}
	if !wb.DeleteReport("RegionSales") || wb.DeleteReport("RegionSales") {
		t.Fatal("DeleteReport existence mismatch")
	}
	if !wb.Undo() {
		t.Fatal("undo DeleteReport failed")
	}
	if _, ok := wb.Report("RegionSales"); !ok {
		t.Fatal("report missing after undo")
	}
}
