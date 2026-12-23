package engine

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func setupReportingWorkbook(t *testing.T) *Workbook {
	t.Helper()
	wb, _, _, _ := setupRelationalWorkbook(t)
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
	return wb
}

func TestReportShowAsTotalDrilldownAndMaterialize(t *testing.T) {
	wb := setupReportingWorkbook(t)
	if err := wb.SetReport(ReportSpec{
		Name:    "RegionSales",
		Source:  "OrderCustomers",
		GroupBy: []string{"Region"},
		Measures: []ReportMeasure{
			{Name: "Revenue", Field: "Total", Aggregation: "sum"},
			{Name: "OrderCount", Field: "OrderID", Aggregation: "count"},
			{Name: "Share", Field: "Total", Aggregation: "sum", ShowAs: ReportValuePercentOfTotal},
			{Name: "Running", Field: "Total", Aggregation: "sum", ShowAs: ReportValueRunningTotal},
		},
		Sort:       []ReportSort{{Field: "Revenue", Descending: true}},
		TotalRow:   true,
		TotalLabel: "AllRegions",
	}); err != nil {
		t.Fatalf("SetReport: %v", err)
	}
	rep, err := wb.EvaluateReport("RegionSales")
	if err != nil {
		t.Fatalf("EvaluateReport: %v", err)
	}
	if len(rep.Fields) != 5 || len(rep.Records) != 3 {
		t.Fatalf("report = fields %+v records %d", rep.Fields, len(rep.Records))
	}
	// West first (200), then East (150), then total row.
	if relRecordString(t, wb, rep.Records[0], "Region") != "West" ||
		relRecordNumber(t, rep.Records[0], "Revenue") != 200 ||
		relRecordNumber(t, rep.Records[0], "OrderCount") != 1 ||
		relRecordNumber(t, rep.Records[0], "Running") != 200 {
		t.Fatalf("row 0 = %+v", rep.Records[0])
	}
	share0 := rep.Records[0]["Share"].Num
	if share0 < 0.571 || share0 > 0.572 {
		t.Fatalf("west share = %v", share0)
	}
	if relRecordString(t, wb, rep.Records[1], "Region") != "East" ||
		relRecordNumber(t, rep.Records[1], "Revenue") != 150 ||
		relRecordNumber(t, rep.Records[1], "OrderCount") != 2 ||
		relRecordNumber(t, rep.Records[1], "Running") != 350 {
		t.Fatalf("row 1 = %+v", rep.Records[1])
	}
	share1 := rep.Records[1]["Share"].Num
	if share1 < 0.428 || share1 > 0.429 {
		t.Fatalf("east share = %v", share1)
	}
	if relRecordString(t, wb, rep.Records[2], "Region") != "AllRegions" ||
		relRecordNumber(t, rep.Records[2], "Revenue") != 350 ||
		relRecordNumber(t, rep.Records[2], "OrderCount") != 3 ||
		relRecordNumber(t, rep.Records[2], "Running") != 350 ||
		rep.Records[2]["Share"].Num != 1 {
		t.Fatalf("total row = %+v", rep.Records[2])
	}
	if err := wb.SetReport(ReportSpec{
		Name: "BadMode", Source: "OrderCustomers",
		Measures: []ReportMeasure{{Field: "Total", ShowAs: "weird"}},
	}); err == nil {
		t.Fatal("invalid ShowAs accepted")
	}

	// Drill-down from the West group returns the underlying joined row.
	drill, err := wb.DrillReport("RegionSales", rep.Records[0])
	if err != nil {
		t.Fatalf("DrillReport: %v", err)
	}
	if len(drill.Records) != 1 || relRecordString(t, wb, drill.Records[0], "OrderID") != "O3" ||
		relRecordString(t, wb, drill.Records[0], "Customer") != "Bob" {
		t.Fatalf("drill records = %+v", drill.Records)
	}
	sdrill, err := wb.PublishSnapshot().DrillReport("RegionSales", rep.Records[1])
	if err != nil || len(sdrill.Records) != 2 {
		t.Fatalf("snapshot drill = %+v err=%v", sdrill, err)
	}
	if _, err := wb.DrillReport("RegionSales", PivotRecord{}); err == nil {
		t.Fatal("drill with missing group field accepted")
	}

	// Write report to sheet.
	rng, err := wb.WriteReportToSheet("RegionSales", cell.MakeCoord(0, 20, 0), MaterializeOptions{})
	if err != nil {
		t.Fatalf("WriteReportToSheet: %v", err)
	}
	if rng.R1 != 20 || rng.C1 != 0 || rng.R2 != 23 || rng.C2 != 4 {
		t.Fatalf("report materialized range = %+v", rng)
	}
	if relString(t, wb, wb.Get(cell.MakeCoord(0, 20, 0))) != "Region" ||
		relString(t, wb, wb.Get(cell.MakeCoord(0, 21, 0))) != "West" ||
		wb.Get(cell.MakeCoord(0, 21, 1)).Num != 200 ||
		relString(t, wb, wb.Get(cell.MakeCoord(0, 23, 0))) != "AllRegions" {
		t.Fatalf("materialized report cells = %v / %v / %v / %v",
			wb.Get(cell.MakeCoord(0, 20, 0)), wb.Get(cell.MakeCoord(0, 21, 0)),
			wb.Get(cell.MakeCoord(0, 21, 1)), wb.Get(cell.MakeCoord(0, 23, 0)))
	}
	rngNoHeader, err := wb.WriteJoinToSheet("OrderCustomers", cell.MakeCoord(0, 30, 0), MaterializeOptions{NoHeader: true})
	if err != nil {
		t.Fatalf("WriteJoinToSheet: %v", err)
	}
	if rngNoHeader.R1 != 30 || rngNoHeader.R2 != 32 || rngNoHeader.C2 != 3 {
		t.Fatalf("join materialized range = %+v", rngNoHeader)
	}
	if relString(t, wb, wb.Get(cell.MakeCoord(0, 30, 0))) != "O1" ||
		wb.Get(cell.MakeCoord(0, 30, 3)).Num != 100 {
		t.Fatalf("join materialized first row = %+v %+v",
			wb.Get(cell.MakeCoord(0, 30, 0)), wb.Get(cell.MakeCoord(0, 30, 3)))
	}

	// Multi-table pivot materialization and drill-down.
	if err := wb.SetPivotTable(PivotTable{
		Name:  "SalesByRegion",
		Sheet: 0,
		R1:    1, C1: 7, R2: 5, C2: 9,
		RowFields: []string{"Region"},
		DataFields: []PivotDataField{
			{Name: "Revenue", Field: "Total", Aggregation: "sum"},
		},
		Source: &PivotSource{Join: "OrderCustomers"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.RefreshPivot("SalesByRegion"); err != nil {
		t.Fatal(err)
	}
	prng, err := wb.MaterializePivot("SalesByRegion", cell.MakeCoord(0, 40, 0), MaterializeOptions{NoHeader: true})
	if err != nil {
		t.Fatalf("MaterializePivot: %v", err)
	}
	if prng.R1 != 40 || prng.R2 != 41 || prng.C2 != 1 {
		t.Fatalf("pivot materialized range = %+v", prng)
	}
	if relString(t, wb, wb.Get(cell.MakeCoord(0, 40, 0))) != "East" ||
		wb.Get(cell.MakeCoord(0, 40, 1)).Num != 150 ||
		relString(t, wb, wb.Get(cell.MakeCoord(0, 41, 0))) != "West" ||
		wb.Get(cell.MakeCoord(0, 41, 1)).Num != 200 {
		t.Fatalf("pivot materialized cells = %v %v %v %v",
			wb.Get(cell.MakeCoord(0, 40, 0)), wb.Get(cell.MakeCoord(0, 40, 1)),
			wb.Get(cell.MakeCoord(0, 41, 0)), wb.Get(cell.MakeCoord(0, 41, 1)))
	}
	pdrill, err := wb.DrillPivot("SalesByRegion", []string{"East"}, nil)
	if err != nil || len(pdrill.Records) != 2 {
		t.Fatalf("DrillPivot = %+v err=%v", pdrill, err)
	}
	spdrill, err := wb.PublishSnapshot().DrillPivot("SalesByRegion", []string{"West"}, nil)
	if err != nil || len(spdrill.Records) != 1 ||
		relRecordString(t, wb, spdrill.Records[0], "OrderID") != "O3" {
		t.Fatalf("snapshot DrillPivot = %+v err=%v", spdrill, err)
	}
}

func TestReportShowAsFractionAndZeroTotal(t *testing.T) {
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
			{Column: "Customers.Region", As: "Region"},
			{Column: "Orders.Total", As: "Total"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	spec := ReportSpec{
		Name:    "ShareReport",
		Source:  "OrderCustomers",
		GroupBy: []string{"Region"},
		Measures: []ReportMeasure{
			{Name: "Revenue", Field: "Total", Aggregation: "sum"},
			{Name: "Share", Field: "Total", Aggregation: "sum", ShowAs: ReportValuePercentOfTotal},
		},
		Sort:       []ReportSort{{Field: "Revenue", Descending: true}},
		TotalRow:   true,
		TotalLabel: "All",
	}
	if err := wb.SetReport(spec); err != nil {
		t.Fatal(err)
	}
	rep, err := wb.EvaluateReport("ShareReport")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Records) != 3 {
		t.Fatalf("report records = %+v", rep.Records)
	}
	// Show-as values are fractions, and the grand-total share is 1.0.
	if share := rep.Records[0]["Share"].Num; share < 0.571 || share > 0.572 {
		t.Fatalf("west share = %v, want 200/350", share)
	}
	if share := rep.Records[1]["Share"].Num; share < 0.428 || share > 0.429 {
		t.Fatalf("east share = %v, want 150/350", share)
	}
	if rep.Records[2]["Share"].Num != 1 {
		t.Fatalf("total-row share = %+v, want 1.0", rep.Records[2]["Share"])
	}

	// When the grand total is zero, every percentOfTotal value and the total row
	// become #DIV/0! while raw measures remain their numeric totals.
	setRelNumber(t, wb, ordersSheet, 1, 2, -250) // O1 East: -250; O2 East: 50 => East -200
	zeroRep, err := wb.EvaluateReport("ShareReport")
	if err != nil {
		t.Fatal(err)
	}
	if relRecordNumber(t, zeroRep.Records[0], "Revenue") != 200 ||
		relRecordNumber(t, zeroRep.Records[1], "Revenue") != -200 ||
		relRecordNumber(t, zeroRep.Records[2], "Revenue") != 0 {
		t.Fatalf("zero-total revenues = %+v", zeroRep.Records)
	}
	for i, rec := range zeroRep.Records {
		v := rec["Share"]
		if v.Type != cell.TypeError || v.Err != cell.ErrDiv0 {
			t.Fatalf("zero-total share row %d = %+v, want #DIV/0!", i, v)
		}
	}
}

func TestPivotOutputAndChartFromModel(t *testing.T) {
	wb := New()
	str := func(s string) cell.CellValue { return cell.NewString(wb.Intern(s)) }
	records := []PivotRecord{
		{"Region": str("East"), "Product": str("Widget"), "Sales": cell.NewNumber(100)},
		{"Region": str("East"), "Product": str("Gadget"), "Sales": cell.NewNumber(50)},
		{"Region": str("West"), "Product": str("Widget"), "Sales": cell.NewNumber(200)},
	}
	if err := wb.SetPivotTable(PivotTable{
		Name: "Pivot1", Sheet: 0, R1: 5, C1: 0, R2: 10, C2: 4,
		Fields:     []string{"Region", "Product", "Sales"},
		RowFields:  []string{"Region"},
		ColFields:  []string{"Product"},
		DataFields: []PivotDataField{{Name: "Sales", Field: "Sales", Aggregation: "sum"}},
		Records:    records,
	}); err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(10, 4), str("stale"))

	rng, err := wb.RenderPivot("Pivot1", MaterializeOptions{})
	if err != nil {
		t.Fatalf("RenderPivot: %v", err)
	}
	if rng.R1 != 5 || rng.C1 != 0 || rng.R2 != 7 || rng.C2 != 2 {
		t.Fatalf("rendered pivot range = %+v", rng)
	}
	if v := wb.Get(at(5, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("corner header cell = %+v, want empty", v)
	}
	if relString(t, wb, wb.Get(at(5, 1))) != "Gadget" || relString(t, wb, wb.Get(at(5, 2))) != "Widget" {
		t.Fatalf("header labels = %q %q", relString(t, wb, wb.Get(at(5, 1))), relString(t, wb, wb.Get(at(5, 2))))
	}
	if relString(t, wb, wb.Get(at(6, 0))) != "East" || wb.Get(at(6, 1)).Num != 50 || wb.Get(at(6, 2)).Num != 100 {
		t.Fatalf("East row = %v / %v / %v", wb.Get(at(6, 0)), wb.Get(at(6, 1)), wb.Get(at(6, 2)))
	}
	if relString(t, wb, wb.Get(at(7, 0))) != "West" || wb.Get(at(7, 1)).Type != cell.TypeEmpty || wb.Get(at(7, 2)).Num != 200 {
		t.Fatalf("West row = %v / %v / %v", wb.Get(at(7, 0)), wb.Get(at(7, 1)), wb.Get(at(7, 2)))
	}
	if v := wb.Get(at(10, 4)); v.Type != cell.TypeEmpty {
		t.Fatalf("stale cell in old pivot rectangle = %+v, want cleared", v)
	}
	p, ok := wb.PivotTable("Pivot1")
	if !ok || p.R2 != 7 || p.C2 != 2 || p.R1 != 5 || p.C1 != 0 {
		t.Fatalf("pivot rect after RenderPivot = %+v ok=%v", p, ok)
	}
	if sp, ok := wb.PublishSnapshot().PivotTable("Pivot1"); !ok || sp.R2 != 7 || sp.C2 != 2 {
		t.Fatalf("snapshot pivot rect after RenderPivot = %+v ok=%v", sp, ok)
	}

	if !wb.Undo() {
		t.Fatal("Undo RenderPivot failed")
	}
	if p, _ := wb.PivotTable("Pivot1"); p.R2 != 10 || p.C2 != 4 {
		t.Fatalf("pivot rect after undo = %+v", p)
	}
	if relString(t, wb, wb.Get(at(10, 4))) != "stale" {
		t.Fatalf("stale cell not restored by undo: %q", relString(t, wb, wb.Get(at(10, 4))))
	}
	if !wb.Redo() {
		t.Fatal("Redo RenderPivot failed")
	}
	if p, _ := wb.PivotTable("Pivot1"); p.R2 != 7 || p.C2 != 2 {
		t.Fatalf("pivot rect after redo = %+v", p)
	}

	chart, err := wb.CreatePivotChart("Pivot1", Chart{
		Name: "SalesChart", Sheet: 0, R1: 15, C1: 0, R2: 28, C2: 8,
		Type: "column", Title: "Sales by Product",
	})
	if err != nil {
		t.Fatalf("CreatePivotChart: %v", err)
	}
	if chart.Name != "SalesChart" || chart.Type != "column" || chart.Title != "Sales by Product" ||
		chart.Categories != "Sheet1!A7:A8" || len(chart.Series) != 2 {
		t.Fatalf("created pivot chart = %+v", chart)
	}
	if chart.Series[0].Name != "Sales - Gadget" || !chart.Series[0].NameLiteral || chart.Series[0].Values != "Sheet1!B7:B8" ||
		chart.Series[1].Name != "Sales - Widget" || chart.Series[1].Values != "Sheet1!C7:C8" {
		t.Fatalf("pivot chart series = %+v", chart.Series)
	}
	if got, ok := wb.Chart("saleschart"); !ok || got.Categories != chart.Categories || len(got.Series) != 2 {
		t.Fatalf("registered pivot chart = %+v ok=%v", got, ok)
	}
	if sg, ok := wb.PublishSnapshot().Chart("SalesChart"); !ok || len(sg.Series) != 2 {
		t.Fatalf("snapshot pivot chart = %+v ok=%v", sg, ok)
	}

	defaultChart, err := wb.CreatePivotChart("Pivot1", Chart{Sheet: 0, Type: "bar"})
	if err != nil {
		t.Fatalf("CreatePivotChart defaults: %v", err)
	}
	if defaultChart.Name != "Pivot1 Chart" || defaultChart.Type != "bar" ||
		defaultChart.R1 != 9 || defaultChart.C1 != 0 || defaultChart.R2 != 23 || defaultChart.C2 != 7 {
		t.Fatalf("default pivot chart = %+v", defaultChart)
	}
	if _, err := wb.CreatePivotChart("Missing", Chart{}); err == nil {
		t.Fatal("CreatePivotChart on missing pivot succeeded")
	}
	if _, err := wb.CreatePivotChart("Pivot1", Chart{Name: "Bad", Sheet: 9}); err == nil {
		t.Fatal("CreatePivotChart with invalid sheet succeeded")
	}
}

func TestDatasetExportsCSVAndJSON(t *testing.T) {
	wb := setupReportingWorkbook(t)
	if err := wb.SetReport(ReportSpec{
		Name:    "RegionSales",
		Source:  "OrderCustomers",
		GroupBy: []string{"Region"},
		Measures: []ReportMeasure{
			{Name: "Revenue", Field: "Total", Aggregation: "sum"},
		},
		Sort:     []ReportSort{{Field: "Revenue", Descending: true}},
		TotalRow: true,
	}); err != nil {
		t.Fatal(err)
	}

	var joinCSV bytes.Buffer
	if err := wb.WriteJoinCSV("OrderCustomers", &joinCSV, MaterializeOptions{}); err != nil {
		t.Fatalf("WriteJoinCSV: %v", err)
	}
	wantJoinCSV := "OrderID,Customer,Region,Total\nO1,Alice,East,100\nO2,Alice,East,50\nO3,Bob,West,200\n"
	if joinCSV.String() != wantJoinCSV {
		t.Fatalf("join CSV = %q", joinCSV.String())
	}
	var joinNoHeader bytes.Buffer
	if err := wb.WriteJoinCSV("OrderCustomers", &joinNoHeader, MaterializeOptions{NoHeader: true}); err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(joinNoHeader.String(), "OrderID") || !strings.HasPrefix(joinNoHeader.String(), "O1,Alice") {
		t.Fatalf("join CSV no header = %q", joinNoHeader.String())
	}

	var repCSV bytes.Buffer
	if err := wb.WriteReportCSV("RegionSales", &repCSV, MaterializeOptions{}); err != nil {
		t.Fatalf("WriteReportCSV: %v", err)
	}
	wantRepCSV := "Region,Revenue\nWest,200\nEast,150\nTotal,350\n"
	if repCSV.String() != wantRepCSV {
		t.Fatalf("report CSV = %q", repCSV.String())
	}

	var joinJSON bytes.Buffer
	if err := wb.WriteJoinJSON("OrderCustomers", &joinJSON); err != nil {
		t.Fatalf("WriteJoinJSON: %v", err)
	}
	var payload struct {
		Fields []string         `json:"fields"`
		Rows   []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(joinJSON.Bytes(), &payload); err != nil {
		t.Fatalf("join JSON decode: %v (%s)", err, joinJSON.String())
	}
	if len(payload.Fields) != 4 || len(payload.Rows) != 3 ||
		payload.Fields[0] != "OrderID" || payload.Rows[0]["Customer"] != "Alice" ||
		payload.Rows[0]["Total"].(float64) != 100 {
		t.Fatalf("join JSON = %+v", payload)
	}
	var repJSON bytes.Buffer
	if err := wb.WriteReportJSON("RegionSales", &repJSON); err != nil {
		t.Fatalf("WriteReportJSON: %v", err)
	}
	if !strings.Contains(repJSON.String(), `"Region":"West"`) || !strings.Contains(repJSON.String(), `"Revenue":350`) {
		t.Fatalf("report JSON = %s", repJSON.String())
	}

	// Table and range CSV/JSON.
	wb2, _, _, _ := setupRelationalWorkbook(t)
	var tableCSV bytes.Buffer
	if err := wb2.WriteTableCSV("Orders", &tableCSV, MaterializeOptions{}); err != nil {
		t.Fatalf("WriteTableCSV: %v", err)
	}
	if !strings.HasPrefix(tableCSV.String(), "OrderID,CustomerID,Total\nO1,C1,100\n") {
		t.Fatalf("table CSV = %q", tableCSV.String())
	}
	var tableJSON bytes.Buffer
	if err := wb2.WriteTableJSON("Orders", &tableJSON); err != nil {
		t.Fatalf("WriteTableJSON: %v", err)
	}
	if !strings.Contains(tableJSON.String(), `"OrderID":"O1"`) {
		t.Fatalf("table JSON = %s", tableJSON.String())
	}
	var rangeCSV bytes.Buffer
	if err := wb2.WriteRangeCSV(0, 0, 0, 0, 1, &rangeCSV); err != nil {
		t.Fatalf("WriteRangeCSV: %v", err)
	}
	if rangeCSV.String() != ",\n" {
		t.Fatalf("range CSV = %q", rangeCSV.String())
	}
}
