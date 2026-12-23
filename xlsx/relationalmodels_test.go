package xlsx

import (
	"bytes"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func setupXLSXRelationalWorkbook(t *testing.T) *engine.Workbook {
	t.Helper()
	wb := engine.New()
	ordersSheet, err := wb.AddSheet("OrdersSheet")
	if err != nil {
		t.Fatal(err)
	}
	customersSheet, err := wb.AddSheet("CustomersSheet")
	if err != nil {
		t.Fatal(err)
	}
	regionsSheet, err := wb.AddSheet("RegionsSheet")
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
	orderHeaders := []string{"OrderID", "CustomerID", "Total"}
	for i, h := range orderHeaders {
		setText(ordersSheet, 0, uint32(i), h)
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
		setText(ordersSheet, r, 0, row.id)
		setText(ordersSheet, r, 1, row.customer)
		setNumber(ordersSheet, r, 2, row.total)
	}
	if err := wb.SetTable(engine.Table{
		Name: "Orders", Sheet: ordersSheet, R1: 0, C1: 0, R2: 4, C2: 2, HeaderRows: 1,
		Columns: orderHeaders,
	}); err != nil {
		t.Fatal(err)
	}

	customerHeaders := []string{"ID", "Name", "Region"}
	for i, h := range customerHeaders {
		setText(customersSheet, 0, uint32(i), h)
	}
	customers := []struct{ id, name, region string }{
		{"C1", "Alice", "East"},
		{"C2", "Bob", "West"},
		{"C4", "Carol", "East"},
	}
	for i, row := range customers {
		r := uint32(i + 1)
		setText(customersSheet, r, 0, row.id)
		setText(customersSheet, r, 1, row.name)
		setText(customersSheet, r, 2, row.region)
	}
	if err := wb.SetTable(engine.Table{
		Name: "Customers", Sheet: customersSheet, R1: 0, C1: 0, R2: 3, C2: 2, HeaderRows: 1,
		Columns: customerHeaders,
	}); err != nil {
		t.Fatal(err)
	}

	regionHeaders := []string{"Region", "Manager"}
	for i, h := range regionHeaders {
		setText(regionsSheet, 0, uint32(i), h)
	}
	setText(regionsSheet, 1, 0, "East")
	setText(regionsSheet, 1, 1, "Mia")
	setText(regionsSheet, 2, 0, "West")
	setText(regionsSheet, 2, 1, "Noah")
	if err := wb.SetTable(engine.Table{
		Name: "Regions", Sheet: regionsSheet, R1: 0, C1: 0, R2: 2, C2: 1, HeaderRows: 1,
		Columns: regionHeaders,
	}); err != nil {
		t.Fatal(err)
	}
	return wb
}

func recordText(t *testing.T, wb *engine.Workbook, rec engine.PivotRecord, field string) string {
	t.Helper()
	v, ok := rec[field]
	if !ok || v.Type != cell.TypeString {
		t.Fatalf("record field %q = %+v", field, rec[field])
	}
	return wb.String(v.Handle)
}

func TestRelationshipsJoinsReportsXLSXRoundTrip(t *testing.T) {
	wb := setupXLSXRelationalWorkbook(t)
	if err := wb.SetRelationship(engine.Relationship{
		FromTable: "Orders", FromColumn: "CustomerID",
		ToTable: "Customers", ToColumn: "ID",
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetRelationship(engine.Relationship{
		Name:      "Customers_Regions",
		FromTable: "Customers", FromColumn: "Region",
		ToTable: "Regions", ToColumn: "Region",
		Cardinality: engine.RelationshipManyToOne,
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetJoin(engine.JoinSpec{
		Name:      "OrderCustomers",
		Left:      "Orders",
		Right:     "Customers",
		LeftAlias: "o", RightAlias: "c",
		LeftKey:  []string{"CustomerID"},
		RightKey: []string{"ID"},
		Type:     engine.JoinInner,
		Columns: []engine.JoinColumn{
			{Column: "o.OrderID", As: "OrderID"},
			{Column: "c.Name", As: "Customer"},
			{Column: "c.Region", As: "Region"},
			{Column: "o.Total", As: "Total"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	// This dependent join sorts before OrderCustomers, exercising dependency
	// ordering on read.
	if err := wb.SetJoin(engine.JoinSpec{
		Name:     "AOrderDetails",
		Left:     "OrderCustomers",
		Right:    "Regions",
		LeftKey:  []string{"Region"},
		RightKey: []string{"Region"},
		Type:     engine.JoinLeft,
		Columns: []engine.JoinColumn{
			{Column: "OrderID"},
			{Column: "Customer"},
			{Column: "Region"},
			{Column: "Regions.Manager", As: "Manager"},
			{Column: "Total"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetReport(engine.ReportSpec{
		Name:    "RegionSales",
		Source:  "AOrderDetails",
		GroupBy: []string{"Region"},
		Measures: []engine.ReportMeasure{
			{Name: "Revenue", Field: "Total", Aggregation: "sum", ShowAs: engine.ReportValuePercentOfTotal},
			{Name: "OrderCount", Field: "OrderID", Aggregation: "count"},
		},
		Filters: []engine.ReportFilter{
			{Field: "Total", Operator: engine.FilterBetween, Value: "0", Value2: "1000"},
			{Field: "Total", Operator: engine.FilterGreaterThan, Value: "50", CaseSensitive: true},
		},
		Sort:       []engine.ReportSort{{Field: "Revenue", Descending: true, CaseSensitive: true}},
		Limit:      2,
		TotalRow:   true,
		TotalLabel: "Grand Total",
	}); err != nil {
		t.Fatal(err)
	}
	beforeReport, err := wb.EvaluateReport("RegionSales")
	if err != nil {
		t.Fatal(err)
	}
	if len(beforeReport.Fields) != 3 || len(beforeReport.Records) != 3 {
		t.Fatalf("baseline report = %+v", beforeReport)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	relXML := string(parts[relationalModelsPart])
	for _, want := range []string{
		`<relationalModels xmlns="` + relationalModelsNS + `">`,
		`<relationship name="Customers_Regions" fromTable="Customers" fromColumn="Region" toTable="Regions" toColumn="Region" cardinality="manyToOne"/>`,
		`<join name="AOrderDetails" left="OrderCustomers" right="Regions" leftAlias="" rightAlias="" type="left">`,
		`<leftKey>Region</leftKey>`,
		`<join name="OrderCustomers" left="Orders" right="Customers" leftAlias="o" rightAlias="c" type="inner">`,
		`<column column="o.OrderID" as="OrderID"/>`,
		`<report name="RegionSales" source="AOrderDetails" limit="2" totalRow="1" totalLabel="Grand Total">`,
		`<groupBy>Region</groupBy>`,
		`<measure name="Revenue" field="Total" aggregation="sum" showAs="percentOfTotal"/>`,
		`<filter field="Total" operator="between" caseSensitive="0"><value>0</value><value2>1000</value2></filter>`,
		`<sort field="Revenue" descending="1" caseSensitive="1"/>`,
	} {
		if !strings.Contains(relXML, want) {
			t.Errorf("relationalModels.xml missing %q:\n%s", want, relXML)
		}
	}
	ct := string(parts["[Content_Types].xml"])
	if !strings.Contains(ct, `PartName="/xl/relationalModels.xml"`) || !strings.Contains(ct, relationalModelsContentType) {
		t.Fatalf("content types missing relationalModels override:\n%s", ct)
	}
	rels := string(parts["xl/_rels/workbook.xml.rels"])
	if !strings.Contains(rels, `/relationalModels" Target="relationalModels.xml"`) {
		t.Fatalf("workbook rels missing relationalModels relationship:\n%s", rels)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	relationships := reloaded.Relationships()
	if len(relationships) != 2 {
		t.Fatalf("reloaded relationships = %+v", relationships)
	}
	relByName := make(map[string]engine.Relationship, len(relationships))
	for _, rel := range relationships {
		relByName[rel.Name] = rel
	}
	if rel := relByName["Orders_Customers"]; rel.FromTable != "Orders" || rel.FromColumn != "CustomerID" ||
		rel.ToTable != "Customers" || rel.ToColumn != "ID" || rel.Cardinality != engine.RelationshipManyToOne {
		t.Fatalf("reloaded Orders_Customers = %+v", rel)
	}
	if rel := relByName["Customers_Regions"]; rel.FromTable != "Customers" || rel.FromColumn != "Region" ||
		rel.ToTable != "Regions" || rel.ToColumn != "Region" || rel.Cardinality != engine.RelationshipManyToOne {
		t.Fatalf("reloaded Customers_Regions = %+v", rel)
	}

	joins := reloaded.Joins()
	if len(joins) != 2 {
		t.Fatalf("reloaded joins = %+v", joins)
	}
	joinByName := make(map[string]engine.JoinSpec, len(joins))
	for _, js := range joins {
		joinByName[js.Name] = js
	}
	if js := joinByName["OrderCustomers"]; js.Left != "Orders" || js.Right != "Customers" ||
		js.LeftAlias != "o" || js.RightAlias != "c" || js.Type != engine.JoinInner ||
		!reflect.DeepEqual(js.LeftKey, []string{"CustomerID"}) ||
		!reflect.DeepEqual(js.RightKey, []string{"ID"}) || len(js.Columns) != 4 ||
		js.Columns[0] != (engine.JoinColumn{Column: "o.OrderID", As: "OrderID"}) {
		t.Fatalf("reloaded OrderCustomers = %+v", js)
	}
	if js := joinByName["AOrderDetails"]; js.Left != "OrderCustomers" || js.Right != "Regions" ||
		js.Type != engine.JoinLeft || !reflect.DeepEqual(js.LeftKey, []string{"Region"}) ||
		len(js.Columns) != 5 || js.Columns[3] != (engine.JoinColumn{Column: "Regions.Manager", As: "Manager"}) {
		t.Fatalf("reloaded AOrderDetails = %+v", js)
	}
	joined, err := reloaded.EvaluateJoin("AOrderDetails")
	if err != nil {
		t.Fatal(err)
	}
	if len(joined.Records) != 3 || recordText(t, reloaded, joined.Records[0], "Customer") != "Alice" ||
		recordText(t, reloaded, joined.Records[0], "Manager") != "Mia" ||
		recordText(t, reloaded, joined.Records[2], "Manager") != "Noah" {
		t.Fatalf("reloaded joined rows = %+v", joined.Records)
	}

	reports := reloaded.Reports()
	if len(reports) != 1 {
		t.Fatalf("reloaded reports = %+v", reports)
	}
	rp := reports[0]
	if rp.Name != "RegionSales" || rp.Source != "AOrderDetails" ||
		!reflect.DeepEqual(rp.GroupBy, []string{"Region"}) || len(rp.Measures) != 2 ||
		rp.Measures[0].ShowAs != engine.ReportValuePercentOfTotal ||
		len(rp.Filters) != 2 || rp.Filters[0].Operator != engine.FilterBetween ||
		rp.Filters[0].Value != "0" || rp.Filters[0].Value2 != "1000" ||
		!rp.Filters[1].CaseSensitive || len(rp.Sort) != 1 || !rp.Sort[0].Descending ||
		!rp.Sort[0].CaseSensitive || rp.Limit != 2 || !rp.TotalRow || rp.TotalLabel != "Grand Total" {
		t.Fatalf("reloaded report spec = %+v", rp)
	}
	report, err := reloaded.EvaluateReport("RegionSales")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(report.Fields, beforeReport.Fields) || len(report.Records) != 3 {
		t.Fatalf("reloaded report = %+v", report)
	}
	if recordText(t, reloaded, report.Records[0], "Region") != "West" ||
		math.Abs(report.Records[0]["Revenue"].Num-2.0/3.0) > 1e-9 ||
		recordText(t, reloaded, report.Records[2], "Region") != "Grand Total" ||
		report.Records[2]["OrderCount"].Num != 2 {
		t.Fatalf("reloaded report rows = %+v", report.Records)
	}
	snapshotReport, err := reloaded.PublishSnapshot().EvaluateReport("RegionSales")
	if err != nil || len(snapshotReport.Records) != 3 {
		t.Fatalf("reloaded snapshot report = %+v err=%v", snapshotReport, err)
	}

	extras := reloaded.PackageExtras()
	if _, ok := extras.Parts[relationalModelsPart]; ok {
		t.Fatalf("relationalModels part remained in extras: %+v", extras.Parts[relationalModelsPart])
	}
	for _, r := range extras.WorkbookRels {
		if strings.HasSuffix(r.Type, "/relationalModels") {
			t.Fatalf("relationalModels relationship remained in extras: %+v", r)
		}
	}
	for _, o := range extras.ContentTypeOverrides {
		if strings.EqualFold(strings.TrimSpace(o.PartName), "/xl/relationalModels.xml") {
			t.Fatalf("relationalModels content type remained in extras: %+v", o)
		}
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	if got := string(parts2[relationalModelsPart]); got != relXML {
		t.Fatalf("relationalModels.xml not idempotent:\nfirst=%s\nsecond=%s", relXML, got)
	}
	if got := strings.Count(string(parts2["xl/_rels/workbook.xml.rels"]), "/relationalModels"); got != 1 {
		t.Fatalf("relationalModels relationship count = %d:\n%s", got, parts2["xl/_rels/workbook.xml.rels"])
	}

	plain := engine.New()
	if err := plain.SetValue(coord(0, 0, 0), cell.NewNumber(1)); err != nil {
		t.Fatal(err)
	}
	plainData, err := Marshal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := unzipAll(t, plainData)[relationalModelsPart]; ok {
		t.Fatal("unexpected relationalModels part for workbook without relational models")
	}
}
