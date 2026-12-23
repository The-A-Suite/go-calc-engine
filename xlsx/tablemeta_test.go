package xlsx

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func tablePartByName(t *testing.T, parts map[string][]byte, name string) (string, string) {
	t.Helper()
	for part, raw := range parts {
		if !strings.HasPrefix(part, "xl/tables/") || !strings.HasSuffix(part, ".xml") {
			continue
		}
		xml := string(raw)
		if strings.Contains(xml, `name="`+name+`"`) || strings.Contains(xml, `displayName="`+name+`"`) {
			return part, xml
		}
	}
	t.Fatalf("table part for %q not found", name)
	return "", ""
}

func setupXLSXTableSchemaWorkbook(t *testing.T) *engine.Workbook {
	t.Helper()
	wb := engine.New()
	catsSheet, err := wb.AddSheet("CategoriesSheet")
	if err != nil {
		t.Fatal(err)
	}
	setText := func(sheet uint16, row, col uint32, s string) {
		t.Helper()
		if err := wb.SetValue(coord(sheet, row, col), cell.NewString(wb.Intern(s))); err != nil {
			t.Fatal(err)
		}
	}
	setNumber := func(sheet uint16, row, col uint32, n float64) {
		t.Helper()
		if err := wb.SetValue(coord(sheet, row, col), cell.NewNumber(n)); err != nil {
			t.Fatal(err)
		}
	}
	setBool := func(sheet uint16, row, col uint32, b bool) {
		t.Helper()
		if err := wb.SetValue(coord(sheet, row, col), cell.NewBool(b)); err != nil {
			t.Fatal(err)
		}
	}

	headers := []string{"ID", "Name", "Qty", "Active", "OnDate", "Category"}
	for i, h := range headers {
		setText(0, 0, uint32(i), h)
	}
	setText(0, 1, 0, "I1")
	setText(0, 1, 1, "Widget")
	setNumber(0, 1, 2, 2)
	setBool(0, 1, 3, true)
	setNumber(0, 1, 4, 45000)
	setText(0, 1, 5, "C1")
	setText(0, 2, 0, "I2")
	setText(0, 2, 1, "Gadget")
	setNumber(0, 2, 2, 5)
	setBool(0, 2, 3, false)
	setNumber(0, 2, 4, 45001)
	setText(0, 2, 5, "C2")
	// Invalid row: duplicate primary key, wrong Qty type, missing reference.
	setText(0, 3, 0, "I1")
	setText(0, 3, 1, "Bad")
	setText(0, 3, 2, "oops")
	setBool(0, 3, 3, true)
	setNumber(0, 3, 4, 45002)
	setText(0, 3, 5, "C9")
	if err := wb.SetTable(engine.Table{
		Name: "Items", Sheet: 0, R1: 0, C1: 0, R2: 3, C2: 5, HeaderRows: 1,
		Columns:         headers,
		PrimaryKey:      "ID",
		RequiredColumns: []string{"Name"},
		ColumnTypes: map[string]engine.TableColumnType{
			"ID":     engine.TableColumnText,
			"Qty":    engine.TableColumnNumber,
			"Active": engine.TableColumnBool,
			"OnDate": engine.TableColumnDate,
		},
	}); err != nil {
		t.Fatal(err)
	}

	setText(catsSheet, 0, 0, "ID")
	setText(catsSheet, 0, 1, "Label")
	setText(catsSheet, 1, 0, "C1")
	setText(catsSheet, 1, 1, "Hardware")
	setText(catsSheet, 2, 0, "C2")
	setText(catsSheet, 2, 1, "Toys")
	if err := wb.SetTable(engine.Table{
		Name: "Categories", Sheet: catsSheet, R1: 0, C1: 0, R2: 2, C2: 1, HeaderRows: 1,
		Columns:    []string{"ID", "Label"},
		PrimaryKey: "ID",
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetRelationship(engine.Relationship{
		Name:       "Items_Categories",
		FromTable:  "Items",
		FromColumn: "Category",
		ToTable:    "Categories",
		ToColumn:   "ID",
	}); err != nil {
		t.Fatal(err)
	}
	return wb
}

func TestTableSchemaConstraintsAndRelationshipsXLSXRoundTrip(t *testing.T) {
	wb := setupXLSXTableSchemaWorkbook(t)
	before, err := wb.ValidateTable("Items")
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != 2 {
		t.Fatalf("baseline ValidateTable issues = %+v", before)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	_, itemsXML := tablePartByName(t, parts, "Items")
	for _, want := range []string{
		`<extLst><ext uri="` + tableMetadataExtURI + `"><tableMetadata xmlns="` + tableMetadataNS + `" primaryKey="ID">`,
		`<requiredColumn>Name</requiredColumn>`,
		`<columnType name="Active" type="bool"/>`,
		`<columnType name="ID" type="text"/>`,
		`<columnType name="OnDate" type="date"/>`,
		`<columnType name="Qty" type="number"/>`,
		`<relationship name="Items_Categories" fromColumn="Category" toTable="Categories" toColumn="ID" cardinality="manyToOne"/>`,
	} {
		if !strings.Contains(itemsXML, want) {
			t.Errorf("Items table XML missing %q:\n%s", want, itemsXML)
		}
	}
	_, catsXML := tablePartByName(t, parts, "Categories")
	if !strings.Contains(catsXML, `<tableMetadata xmlns="`+tableMetadataNS+`" primaryKey="ID">`) {
		t.Fatalf("Categories table XML missing schema metadata:\n%s", catsXML)
	}
	if strings.Contains(catsXML, "Items_Categories") {
		t.Fatalf("Categories table XML should only embed outgoing relationships:\n%s", catsXML)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	items, ok := reloaded.Table("Items")
	if !ok {
		t.Fatal("reloaded Items table missing")
	}
	if items.PrimaryKey != "ID" ||
		!reflect.DeepEqual(items.RequiredColumns, []string{"Name"}) ||
		!reflect.DeepEqual(items.ColumnTypes, map[string]engine.TableColumnType{
			"ID":     engine.TableColumnText,
			"Qty":    engine.TableColumnNumber,
			"Active": engine.TableColumnBool,
			"OnDate": engine.TableColumnDate,
		}) {
		t.Fatalf("reloaded Items constraints = %+v", items)
	}
	cats, ok := reloaded.Table("Categories")
	if !ok || cats.PrimaryKey != "ID" || len(cats.RequiredColumns) != 0 || len(cats.ColumnTypes) != 0 {
		t.Fatalf("reloaded Categories = %+v ok=%v", cats, ok)
	}
	rels := reloaded.Relationships()
	if len(rels) != 1 || rels[0].Name != "Items_Categories" ||
		rels[0].FromTable != "Items" || rels[0].FromColumn != "Category" ||
		rels[0].ToTable != "Categories" || rels[0].ToColumn != "ID" ||
		rels[0].Cardinality != engine.RelationshipManyToOne {
		t.Fatalf("reloaded relationships = %+v", rels)
	}
	issues, err := reloaded.ValidateTable("Items")
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != len(before) {
		t.Fatalf("reloaded ValidateTable issues = %+v, want %d", issues, len(before))
	}
	if relIssues, err := reloaded.ValidateTableRelationships("Items"); err != nil || len(relIssues) != 1 {
		t.Fatalf("reloaded relationship issues = %+v err=%v", relIssues, err)
	}
	if err := reloaded.UpdateTableRow("Items", 3, engine.TableRow{"ID": cell.NewString(reloaded.Intern("I1"))}); err == nil {
		t.Fatal("duplicate primary key update accepted after reload")
	}
	if err := reloaded.UpdateTableRow("Items", 3, engine.TableRow{
		"ID":       cell.NewString(reloaded.Intern("I3")),
		"Name":     cell.NewString(reloaded.Intern("Doohickey")),
		"Qty":      cell.NewNumber(7),
		"OnDate":   cell.NewNumber(45002),
		"Category": cell.NewString(reloaded.Intern("C1")),
	}); err != nil {
		t.Fatalf("valid update after reload: %v", err)
	}
	if issues, err := reloaded.ValidateTable("Items"); err != nil || len(issues) != 0 {
		t.Fatalf("ValidateTable after update = %+v err=%v", issues, err)
	}
	if relIssues, err := reloaded.ValidateTableRelationships("Items"); err != nil || len(relIssues) != 0 {
		t.Fatalf("ValidateTableRelationships after update = %+v err=%v", relIssues, err)
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	_, itemsXML2 := tablePartByName(t, parts2, "Items")
	normalizeTableXML := func(s string) string {
		return strings.ReplaceAll(s, ` headerRowCount="1"`, "")
	}
	if normalizeTableXML(itemsXML2) != normalizeTableXML(itemsXML) {
		t.Fatalf("Items table XML not idempotent:\nfirst=%s\nsecond=%s", itemsXML, itemsXML2)
	}

	// Changing engine metadata must regenerate the table part rather than
	// preserving stale embedded schema or relationships.
	items.RequiredColumns = []string{"Name", "Category"}
	items.ColumnTypes = map[string]engine.TableColumnType{"Qty": engine.TableColumnNumber}
	if err := reloaded.SetTable(items); err != nil {
		t.Fatal(err)
	}
	if !reloaded.DeleteRelationship("Items_Categories") {
		t.Fatal("DeleteRelationship failed")
	}
	data3, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	_, itemsXML3 := tablePartByName(t, unzipAll(t, data3), "Items")
	for _, want := range []string{
		`primaryKey="ID"`,
		`<requiredColumn>Name</requiredColumn>`,
		`<requiredColumn>Category</requiredColumn>`,
		`<columnType name="Qty" type="number"/>`,
	} {
		if !strings.Contains(itemsXML3, want) {
			t.Errorf("regenerated Items table XML missing %q:\n%s", want, itemsXML3)
		}
	}
	for _, stale := range []string{`<columnType name="ID"`, `Items_Categories`} {
		if strings.Contains(itemsXML3, stale) {
			t.Errorf("regenerated Items table XML still contains %q:\n%s", stale, itemsXML3)
		}
	}

	// Removing all schema constraints and relationships omits extLst.
	items.PrimaryKey = ""
	items.RequiredColumns = nil
	items.ColumnTypes = nil
	if err := reloaded.SetTable(items); err != nil {
		t.Fatal(err)
	}
	data4, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	_, itemsXML4 := tablePartByName(t, unzipAll(t, data4), "Items")
	if strings.Contains(itemsXML4, "<extLst>") {
		t.Fatalf("Items table XML has extLst without schema metadata:\n%s", itemsXML4)
	}

	plain := engine.New()
	for i, h := range []string{"A", "B"} {
		if err := plain.SetValue(coord(0, 0, uint32(i)), cell.NewString(plain.Intern(h))); err != nil {
			t.Fatal(err)
		}
	}
	if err := plain.SetTable(engine.Table{
		Name: "Plain", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 1, HeaderRows: 1,
		Columns: []string{"A", "B"},
	}); err != nil {
		t.Fatal(err)
	}
	plainData, err := Marshal(plain)
	if err != nil {
		t.Fatal(err)
	}
	_, plainXML := tablePartByName(t, unzipAll(t, plainData), "Plain")
	if strings.Contains(plainXML, "<extLst>") {
		t.Fatalf("plain table unexpectedly has extLst:\n%s", plainXML)
	}
}

func TestTableMetadataMalformedFallback(t *testing.T) {
	wb := setupXLSXTableSchemaWorkbook(t)
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	partName, itemsXML := tablePartByName(t, parts, "Items")
	patched := strings.Replace(itemsXML, `primaryKey="ID"`, `primaryKey="Ghost"`, 1)
	if patched == itemsXML {
		t.Fatalf("failed to patch table metadata:\n%s", itemsXML)
	}
	parts[partName] = []byte(patched)
	raw := buildZip(t, parts)

	reloaded, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	items, ok := reloaded.Table("Items")
	if !ok {
		t.Fatal("malformed schema metadata dropped the table")
	}
	if items.PrimaryKey != "" || len(items.RequiredColumns) != 0 || len(items.ColumnTypes) != 0 {
		t.Fatalf("malformed schema metadata was not discarded: %+v", items)
	}
	if len(items.Columns) != 6 || items.Columns[0] != "ID" {
		t.Fatalf("table columns lost after fallback: %+v", items)
	}
	if rels := reloaded.Relationships(); len(rels) != 1 || rels[0].Name != "Items_Categories" {
		t.Fatalf("relationship lost after table fallback: %+v", rels)
	}
}
