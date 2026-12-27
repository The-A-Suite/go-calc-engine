package xlsx

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestChartAuthoringXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	wb.SetValue(coord(0, 1, 0), cell.NewString(wb.Intern("Jan")))
	wb.SetValue(coord(0, 2, 0), cell.NewString(wb.Intern("Feb")))
	wb.SetValue(coord(0, 3, 0), cell.NewString(wb.Intern("Mar")))
	wb.SetValue(coord(0, 0, 1), cell.NewString(wb.Intern("Sales")))
	wb.SetValue(coord(0, 1, 1), cell.NewNumber(10))
	wb.SetValue(coord(0, 2, 1), cell.NewNumber(20))
	wb.SetValue(coord(0, 3, 1), cell.NewNumber(30))
	if err := wb.SetChart(engine.Chart{
		Name: "SalesChart", Sheet: 0, R1: 6, C1: 3, R2: 20, C2: 10,
		Type: "column", Title: "Sales by Month", Categories: "A2:A4",
		Series: []engine.ChartSeries{{Name: "B1", Values: "B2:B4"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetChart(engine.Chart{
		Name: "ShareChart", Sheet: 0, R1: 22, C1: 3, R2: 34, C2: 10,
		Type: "pie", Title: "Share", Categories: "A2:A4",
		Series: []engine.ChartSeries{{Values: "B2:B4"}},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	if !strings.Contains(sheet, `<drawing r:id="rId1"/>`) {
		t.Fatalf("sheet XML missing drawing:\n%s", sheet)
	}
	drawing := string(parts["xl/drawings/drawing1.xml"])
	for _, want := range []string{
		`<xdr:twoCellAnchor editAs="oneCell">`,
		`<xdr:col>3</xdr:col>`, `<xdr:row>6</xdr:row>`, `<xdr:col>10</xdr:col>`, `<xdr:row>20</xdr:row>`,
		`name="SalesChart"`, `name="ShareChart"`, `r:id="rId1"`, `r:id="rId2"`,
	} {
		if !strings.Contains(drawing, want) {
			t.Errorf("drawing XML missing %q:\n%s", want, drawing)
		}
	}
	drels := string(parts["xl/drawings/_rels/drawing1.xml.rels"])
	for _, want := range []string{
		`Id="rId1"`, `Target="../charts/chart1.xml"`,
		`Id="rId2"`, `Target="../charts/chart2.xml"`,
		`Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart"`,
	} {
		if !strings.Contains(drels, want) {
			t.Errorf("drawing rels missing %q:\n%s", want, drels)
		}
	}
	chart1 := string(parts["xl/charts/chart1.xml"])
	for _, want := range []string{
		`<c:barChart>`, `<c:barDir val="col"/>`,
		`<c:tx><c:strRef><c:f>Sheet1!B1</c:f></c:strRef></c:tx>`,
		`<c:cat><c:strRef><c:f>Sheet1!A2:A4</c:f></c:strRef></c:cat>`,
		`<c:val><c:numRef><c:f>Sheet1!B2:B4</c:f></c:numRef></c:val>`,
		`<a:t>Sales by Month</a:t>`,
		chartAuthoredMarker,
	} {
		if !strings.Contains(chart1, want) {
			t.Errorf("chart1 XML missing %q:\n%s", want, chart1)
		}
	}
	chart2 := string(parts["xl/charts/chart2.xml"])
	if !strings.Contains(chart2, `<c:pieChart>`) || !strings.Contains(chart2, `<a:t>Share</a:t>`) {
		t.Errorf("chart2 XML unexpected:\n%s", chart2)
	}
	ct := string(parts["[Content_Types].xml"])
	for _, want := range []string{
		`/xl/drawings/drawing1.xml`, `application/vnd.openxmlformats-officedocument.drawing+xml`,
		`/xl/charts/chart1.xml`, `application/vnd.openxmlformats-officedocument.drawingml.chart+xml`,
	} {
		if !strings.Contains(ct, want) {
			t.Errorf("content types missing %q:\n%s", want, ct)
		}
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	charts := reloaded.Charts()
	if len(charts) != 2 {
		t.Fatalf("reloaded charts = %+v", charts)
	}
	var sales engine.Chart
	for _, c := range charts {
		if c.Name == "SalesChart" {
			sales = c
		}
	}
	if sales.Type != "column" || sales.Title != "Sales by Month" || sales.Categories != "Sheet1!A2:A4" ||
		sales.R1 != 6 || sales.C1 != 3 || sales.R2 != 20 || sales.C2 != 10 ||
		len(sales.Series) != 1 || sales.Series[0].Values != "Sheet1!B2:B4" {
		t.Fatalf("reloaded sales chart = %+v", sales)
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	if _, ok := parts2["xl/charts/chart1.xml"]; !ok {
		t.Fatalf("missing chart part after second write: %v", sortedPartNames(parts2))
	}
	if strings.Count(string(parts2["xl/worksheets/sheet1.xml"]), "<drawing") != 1 {
		t.Fatalf("duplicate drawing elements:\n%s", parts2["xl/worksheets/sheet1.xml"])
	}
}

func TestChartAuthoringOptionsXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	wb.SetValue(coord(0, 1, 0), cell.NewString(wb.Intern("Jan")))
	wb.SetValue(coord(0, 2, 0), cell.NewString(wb.Intern("Feb")))
	wb.SetValue(coord(0, 3, 0), cell.NewString(wb.Intern("Mar")))
	wb.SetValue(coord(0, 0, 1), cell.NewString(wb.Intern("Sales")))
	wb.SetValue(coord(0, 1, 1), cell.NewNumber(10))
	wb.SetValue(coord(0, 2, 1), cell.NewNumber(20))
	wb.SetValue(coord(0, 3, 1), cell.NewNumber(30))
	if err := wb.SetChart(engine.Chart{
		Name: "AreaTrend", Sheet: 0, R1: 6, C1: 3, R2: 18, C2: 10,
		Type: "area", Title: "Trend", Categories: "A2:A4",
		Series:            []engine.ChartSeries{{Name: "B1", Values: "B2:B4"}},
		Grouping:          "stacked",
		Legend:            "bottom",
		DataLabels:        true,
		CategoryAxisTitle: "Quarter",
		ValueAxisTitle:    "Units",
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetChart(engine.Chart{
		Name: "ShareChart", Sheet: 0, R1: 20, C1: 3, R2: 32, C2: 10,
		Type: "doughnut", Title: "Share", Categories: "A2:A4",
		Series:     []engine.ChartSeries{{Values: "B2:B4"}},
		HoleSize:   60,
		Legend:     "none",
		DataLabels: true,
	}); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	areaXML := string(parts["xl/charts/chart1.xml"])
	for _, want := range []string{
		`<c:areaChart>`, `<c:grouping val="stacked"/>`, `<c:dLbls>`,
		`<a:t>Quarter</a:t>`, `<a:t>Units</a:t>`, `<c:legendPos val="b"/>`,
		`<a:t>Trend</a:t>`,
	} {
		if !strings.Contains(areaXML, want) {
			t.Errorf("area chart XML missing %q:\n%s", want, areaXML)
		}
	}
	doughnutXML := string(parts["xl/charts/chart2.xml"])
	for _, want := range []string{
		`<c:doughnutChart>`, `<c:holeSize val="60"/>`, `<c:dLbls>`, `<a:t>Share</a:t>`,
	} {
		if !strings.Contains(doughnutXML, want) {
			t.Errorf("doughnut chart XML missing %q:\n%s", want, doughnutXML)
		}
	}
	if strings.Contains(doughnutXML, `<c:legend>`) {
		t.Errorf("doughnut chart with legend=none should omit legend:\n%s", doughnutXML)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	area, ok := reloaded.Chart("AreaTrend")
	if !ok || area.Type != "area" || area.Grouping != "stacked" || area.Legend != "bottom" ||
		!area.DataLabels || area.CategoryAxisTitle != "Quarter" || area.ValueAxisTitle != "Units" {
		t.Fatalf("reloaded area chart = %+v ok=%v", area, ok)
	}
	doughnut, ok := reloaded.Chart("ShareChart")
	if !ok || doughnut.Type != "doughnut" || doughnut.HoleSize != 60 || doughnut.Legend != "none" || !doughnut.DataLabels {
		t.Fatalf("reloaded doughnut chart = %+v ok=%v", doughnut, ok)
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	reloaded2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := reloaded2.Chart("AreaTrend"); !ok || c.Grouping != "stacked" || c.ValueAxisTitle != "Units" {
		t.Fatalf("second round-trip area chart = %+v ok=%v", c, ok)
	}
	if c, ok := reloaded2.Chart("ShareChart"); !ok || c.HoleSize != 60 || c.Legend != "none" {
		t.Fatalf("second round-trip doughnut chart = %+v ok=%v", c, ok)
	}
}

func TestRadarHeatmapAndChartExtrasXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	wb.SetValue(coord(0, 1, 0), cell.NewString(wb.Intern("Jan")))
	wb.SetValue(coord(0, 2, 0), cell.NewString(wb.Intern("Feb")))
	wb.SetValue(coord(0, 3, 0), cell.NewString(wb.Intern("Mar")))
	wb.SetValue(coord(0, 0, 1), cell.NewString(wb.Intern("Sales")))
	wb.SetValue(coord(0, 1, 1), cell.NewNumber(10))
	wb.SetValue(coord(0, 2, 1), cell.NewNumber(20))
	wb.SetValue(coord(0, 3, 1), cell.NewNumber(30))
	wb.SetValue(coord(0, 0, 2), cell.NewString(wb.Intern("Costs")))
	wb.SetValue(coord(0, 1, 2), cell.NewNumber(4))
	wb.SetValue(coord(0, 2, 2), cell.NewNumber(8))
	wb.SetValue(coord(0, 3, 2), cell.NewNumber(12))
	vmin, vmax := 0.0, 100.0
	cmin, cmax := 0.0, 4.0
	if err := wb.SetChart(engine.Chart{
		Name: "Radar", Sheet: 0, R1: 6, C1: 3, R2: 18, C2: 10,
		Type: "radar", Title: "Scorecard", Categories: "A2:A4",
		Series: []engine.ChartSeries{
			{Name: "B1", Values: "B2:B4", Color: "#1B4D3E"},
			{Name: "C1", Values: "C2:C4", Color: "#E0A100"},
		},
		DataLabels:   true,
		ValueAxisMin: &vmin, ValueAxisMax: &vmax,
		Legend: "bottom",
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetChart(engine.Chart{
		Name: "Grid", Sheet: 0, R1: 20, C1: 3, R2: 32, C2: 10,
		Type: "heatmap", Categories: "A2:A4",
		Series: []engine.ChartSeries{
			{Name: "B1", Values: "B2:B4"},
			{Name: "C1", Values: "C2:C4"},
		},
		DataLabels: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetChart(engine.Chart{
		Name: "Bounded", Sheet: 0, R1: 34, C1: 3, R2: 46, C2: 10,
		Type: "column", Categories: "A2:A4",
		Series:          []engine.ChartSeries{{Name: "B1", Values: "B2:B4"}},
		CategoryAxisMin: &cmin, CategoryAxisMax: &cmax, ValueAxisMin: &vmin, ValueAxisMax: &vmax,
	}); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	// Chart parts are assigned in case-insensitive name order:
	// chart1 = Bounded, chart2 = Grid, chart3 = Radar.
	boundedXML := string(parts["xl/charts/chart1.xml"])
	for _, want := range []string{
		`<c:barChart>`,
		`<c:catAx><c:axId val="1"/><c:scaling><c:orientation val="minMax"/><c:max val="4"/><c:min val="0"/></c:scaling>`,
		`<c:valAx><c:axId val="2"/><c:scaling><c:orientation val="minMax"/><c:max val="100"/><c:min val="0"/></c:scaling>`,
	} {
		if !strings.Contains(boundedXML, want) {
			t.Errorf("bounded chart XML missing %q:\n%s", want, boundedXML)
		}
	}
	heatXML := string(parts["xl/charts/chart2.xml"])
	for _, want := range []string{
		`<c:barChart>`, `<c:dLbls>`, chartAuthoredMarker, chartHeatmapMarker,
	} {
		if !strings.Contains(heatXML, want) {
			t.Errorf("heatmap carrier XML missing %q:\n%s", want, heatXML)
		}
	}
	radarXML := string(parts["xl/charts/chart3.xml"])
	for _, want := range []string{
		`<c:radarChart>`, `<c:radarStyle val="marker"/>`,
		`<c:spPr><a:solidFill><a:srgbClr val="1B4D3E"/></a:solidFill></c:spPr>`,
		`<c:spPr><a:solidFill><a:srgbClr val="E0A100"/></a:solidFill></c:spPr>`,
		`<c:valAx><c:axId val="2"/><c:scaling><c:orientation val="minMax"/><c:max val="100"/><c:min val="0"/></c:scaling>`,
		`<c:dLbls>`, chartAuthoredMarker,
	} {
		if !strings.Contains(radarXML, want) {
			t.Errorf("radar chart XML missing %q:\n%s", want, radarXML)
		}
	}
	if strings.Contains(radarXML, chartHeatmapMarker) {
		t.Errorf("radar chart unexpectedly carries heatmap marker:\n%s", radarXML)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	radar, ok := reloaded.Chart("Radar")
	if !ok || radar.Type != "radar" || len(radar.Series) != 2 ||
		radar.Series[0].Color != "#1B4D3E" || radar.Series[1].Color != "#E0A100" ||
		radar.ValueAxisMin == nil || *radar.ValueAxisMin != 0 ||
		radar.ValueAxisMax == nil || *radar.ValueAxisMax != 100 ||
		radar.CategoryAxisMin != nil || radar.CategoryAxisMax != nil ||
		!radar.DataLabels || radar.Legend != "bottom" {
		t.Fatalf("reloaded radar = %+v ok=%v", radar, ok)
	}
	heat, ok := reloaded.Chart("Grid")
	if !ok || heat.Type != "heatmap" || heat.Grouping != "" || len(heat.Series) != 2 || !heat.DataLabels {
		t.Fatalf("reloaded heatmap = %+v ok=%v", heat, ok)
	}
	bounded, ok := reloaded.Chart("Bounded")
	if !ok || bounded.Type != "column" ||
		bounded.CategoryAxisMin == nil || *bounded.CategoryAxisMin != 0 ||
		bounded.CategoryAxisMax == nil || *bounded.CategoryAxisMax != 4 ||
		bounded.ValueAxisMin == nil || *bounded.ValueAxisMin != 0 ||
		bounded.ValueAxisMax == nil || *bounded.ValueAxisMax != 100 {
		t.Fatalf("reloaded bounded = %+v ok=%v", bounded, ok)
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	if !strings.Contains(string(parts2["xl/charts/chart2.xml"]), chartHeatmapMarker) {
		t.Error("heatmap marker lost on second write")
	}
	reloaded2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := reloaded2.Chart("Grid"); !ok || c.Type != "heatmap" {
		t.Fatalf("second round-trip heatmap = %+v ok=%v", c, ok)
	}
	if c, ok := reloaded2.Chart("Radar"); !ok || c.Type != "radar" || c.Series[0].Color != "#1B4D3E" ||
		c.ValueAxisMax == nil || *c.ValueAxisMax != 100 {
		t.Fatalf("second round-trip radar = %+v ok=%v", c, ok)
	}
}

func TestPivotLayoutRecordsOnlyXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	records := []engine.PivotRecord{
		{"Region": cell.NewString(wb.Intern("East")), "Product": cell.NewString(wb.Intern("Widget")), "Amount": cell.NewNumber(10)},
		{"Region": cell.NewString(wb.Intern("West")), "Product": cell.NewString(wb.Intern("Gadget")), "Amount": cell.NewNumber(20)},
		{"Region": cell.NewString(wb.Intern("East")), "Product": cell.NewString(wb.Intern("Gadget")), "Amount": cell.NewNumber(5)},
	}
	if err := wb.SetPivotTable(engine.PivotTable{
		Name: "RecordsPivot", Sheet: 0, R1: 2, C1: 0, R2: 8, C2: 3,
		Fields: []string{"Region", "Product", "Amount"}, RowFields: []string{"Region"},
		ColFields:  []string{"Product"},
		DataFields: []engine.PivotDataField{{Name: "Total", Field: "Amount", Aggregation: "sum"}},
		Records:    records,
	}); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	if _, ok := parts["xl/pivotTables/pivotTable1.xml"]; !ok {
		t.Fatalf("records-only pivot table part missing: %v", sortedPartNames(parts))
	}
	cache := string(parts["xl/pivotCache/pivotCacheDefinition1.xml"])
	for _, want := range []string{
		`refreshOnLoad="0"`, `recordCount="3"`,
		`<cacheSource type="worksheet"><worksheetSource ref="A1" sheet="Sheet1"/></cacheSource>`,
		`<cacheField name="Region" numFmtId="0"><sharedItems count="2"><s v="East"/><s v="West"/></sharedItems></cacheField>`,
		`<cacheField name="Amount" numFmtId="0"><sharedItems containsSemiMixedTypes="0" containsString="0" containsNumber="1" containsInteger="1" minValue="5" maxValue="20" count="3"><n v="10"/><n v="20"/><n v="5"/></sharedItems></cacheField>`,
	} {
		if !strings.Contains(cache, want) {
			t.Errorf("records-only pivot cache definition missing %q:\n%s", want, cache)
		}
	}
	recs := string(parts["xl/pivotCache/pivotCacheRecords1.xml"])
	if !strings.Contains(recs, `<s v="East"/><s v="Widget"/><n v="10"/>`) {
		t.Errorf("records-only pivot cache records unexpected:\n%s", recs)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	pivots := reloaded.PivotTables()
	if len(pivots) != 1 {
		t.Fatalf("reloaded records-only pivots = %+v", pivots)
	}
	p := pivots[0]
	if p.Name != "RecordsPivot" || len(p.Records) != 3 ||
		p.Source == nil || p.Source.Sheet != 0 || p.Source.R1 != 0 || p.Source.C1 != 0 ||
		p.Source.R2 != 0 || p.Source.C2 != 0 ||
		len(p.DataFields) != 1 || p.DataFields[0].Field != "Amount" ||
		len(p.RowFields) != 1 || p.RowFields[0] != "Region" {
		t.Fatalf("reloaded records-only pivot = %+v", p)
	}
	if _, err := reloaded.SetPivotLayout("RecordsPivot", engine.PivotLayout{
		RowFields: []string{"region", "product"},
		DataFields: []engine.PivotDataField{
			{Name: "Total", Field: "amount", Aggregation: "sum"},
			{Name: "Average", Field: "Amount", Aggregation: "average"},
		},
	}); err != nil {
		t.Fatalf("SetPivotLayout: %v", err)
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	if strings.Count(string(parts2["xl/workbook.xml"]), "<pivotCaches>") != 1 {
		t.Fatalf("pivotCaches duplicated:\n%s", parts2["xl/workbook.xml"])
	}
	if _, ok := parts2["xl/pivotCache/pivotCacheRecords1.xml"]; !ok {
		t.Fatalf("records-only pivot cache records missing after second write: %v", sortedPartNames(parts2))
	}
	reloaded2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	pivots2 := reloaded2.PivotTables()
	if len(pivots2) != 1 {
		t.Fatalf("reloaded2 pivots = %+v", pivots2)
	}
	p2 := pivots2[0]
	if len(p2.RowFields) != 2 || p2.RowFields[0] != "Region" || p2.RowFields[1] != "Product" ||
		len(p2.ColFields) != 0 ||
		len(p2.DataFields) != 2 ||
		p2.DataFields[0].Name != "Total" || p2.DataFields[0].Field != "Amount" || p2.DataFields[0].Aggregation != "sum" ||
		p2.DataFields[1].Name != "Average" || p2.DataFields[1].Field != "Amount" || p2.DataFields[1].Aggregation != "average" {
		t.Fatalf("reloaded2 pivot layout = %+v", p2)
	}
}

func TestChartSheetAndSidecarRegenerationXLSX(t *testing.T) {
	wb, err := Open("testdata/corpus_real/SimpleScatterChart.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	charts := wb.Charts()
	if len(charts) != 2 {
		t.Fatalf("imported charts = %+v", charts)
	}
	var sheetChart, pageChart *engine.Chart
	for i := range charts {
		c := charts[i]
		if c.Type != "scatter" || len(c.Series) != 1 || strings.TrimSpace(c.Series[0].Values) == "" || strings.TrimSpace(c.Categories) == "" {
			t.Fatalf("imported scatter chart = %+v", c)
		}
		if c.ChartSheet {
			cc := c
			sheetChart = &cc
		} else {
			cc := c
			pageChart = &cc
		}
	}
	if sheetChart == nil || pageChart == nil || sheetChart.Sheet != 1 {
		t.Fatalf("chart sheet/page chart models = %+v / %+v", sheetChart, pageChart)
	}
	edited := *sheetChart
	edited.Title = "Edited Sheet Scatter"
	if err := wb.SetChart(edited); err != nil {
		t.Fatal(err)
	}
	for _, name := range wb.PackageExtras().SortedPartNames() {
		if strings.HasPrefix(name, "xl/charts/") || strings.HasPrefix(name, "xl/chartsheets/") || strings.HasPrefix(name, "xl/drawings/") {
			t.Fatalf("consumed chart part remained in extras: %s", name)
		}
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	for name := range parts {
		if strings.Contains(name, "xl/charts/style") || strings.Contains(name, "xl/charts/colors") || strings.HasPrefix(name, "xl/charts/_rels/") {
			t.Fatalf("sidecar chart part remained: %s", name)
		}
	}
	csXML := string(parts["xl/chartsheets/sheet1.xml"])
	if !strings.Contains(csXML, `<drawing r:id="rId1"/>`) {
		t.Fatalf("regenerated chartsheet XML unexpected:\n%s", csXML)
	}
	wbrels := string(parts["xl/_rels/workbook.xml.rels"])
	if !strings.Contains(wbrels, `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chartsheet" Target="chartsheets/sheet1.xml"`) {
		t.Fatalf("workbook rels missing chartsheet relationship:\n%s", wbrels)
	}
	ct := string(parts["[Content_Types].xml"])
	if strings.Contains(ct, "chartstyle") || strings.Contains(ct, "chartcolorstyle") {
		t.Fatalf("content types still reference chart sidecars:\n%s", ct)
	}
	if !strings.Contains(ct, `/xl/chartsheets/sheet1.xml`) {
		t.Fatalf("content types missing chartsheet override:\n%s", ct)
	}
	scatterParts, sawTitle, absoluteAnchors, cellAnchors := 0, 0, 0, 0
	for name, raw := range parts {
		text := string(raw)
		if strings.HasPrefix(name, "xl/charts/chart") && strings.HasSuffix(name, ".xml") {
			if strings.Contains(text, `<c:scatterChart>`) && strings.Contains(text, `<c:xVal><c:numRef><c:f>`) && strings.Contains(text, `<c:yVal><c:numRef><c:f>`) {
				scatterParts++
			}
			if strings.Contains(text, `<a:t>Edited Sheet Scatter</a:t>`) {
				sawTitle++
			}
		}
		if strings.HasPrefix(name, "xl/drawings/drawing") && strings.HasSuffix(name, ".xml") {
			if strings.Contains(text, `<xdr:absoluteAnchor>`) {
				absoluteAnchors++
			}
			if strings.Contains(text, `<xdr:twoCellAnchor`) {
				cellAnchors++
			}
		}
	}
	if scatterParts != 2 || sawTitle != 1 || absoluteAnchors != 1 || cellAnchors != 1 {
		t.Fatalf("regenerated charts scatter=%d title=%d abs=%d cell=%d", scatterParts, sawTitle, absoluteAnchors, cellAnchors)
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	again := reloaded.Charts()
	if len(again) != 2 {
		t.Fatalf("reloaded charts = %+v", again)
	}
	foundEdited, sheetCount := false, 0
	for _, c := range again {
		if c.ChartSheet {
			sheetCount++
		}
		if c.Title == "Edited Sheet Scatter" {
			foundEdited = true
		}
	}
	if sheetCount != 1 || !foundEdited {
		t.Fatalf("reloaded charts sheets=%d edited=%v: %+v", sheetCount, foundEdited, again)
	}
}

func TestChartSheetAndPivotsRegenerateXLSX(t *testing.T) {
	wb, err := Open("testdata/corpus_real/WithChartSheet.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	charts := wb.Charts()
	if len(charts) != 1 || !charts[0].ChartSheet || charts[0].Type != "column" || charts[0].Grouping != "stacked" || charts[0].Categories == "" {
		t.Fatalf("imported chart sheet chart = %+v", charts)
	}
	pivots := wb.PivotTables()
	if len(pivots) != 5 {
		t.Fatalf("imported pivots = %d %+v", len(pivots), pivots)
	}
	for _, p := range pivots {
		if p.Source == nil || p.Source.Sheet != 0 || p.Source.R1 != 0 || p.Source.C1 != 0 || p.Source.R2 != 12 || p.Source.C2 != 3 {
			t.Fatalf("imported pivot source = %+v (%+v)", p.Source, p)
		}
	}
	for _, name := range wb.PackageExtras().SortedPartNames() {
		if strings.HasPrefix(name, "xl/charts/") || strings.HasPrefix(name, "xl/chartsheets/") ||
			strings.HasPrefix(name, "xl/drawings/") || strings.HasPrefix(name, "xl/pivotTables/") ||
			strings.HasPrefix(name, "xl/pivotCache/") {
			t.Fatalf("consumed chart/pivot part remained in extras: %s", name)
		}
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	wbXML := string(parts["xl/workbook.xml"])
	if strings.Count(wbXML, "<pivotCaches>") != 1 || strings.Count(wbXML, "<pivotCache ") != 5 {
		t.Fatalf("workbook pivotCaches unexpected:\n%s", wbXML)
	}
	if _, ok := parts["xl/chartsheets/sheet1.xml"]; !ok {
		t.Fatalf("missing regenerated chartsheet part: %v", sortedPartNames(parts))
	}
	for i := 1; i <= 5; i++ {
		for _, part := range []string{
			fmt.Sprintf("xl/pivotTables/pivotTable%d.xml", i),
			fmt.Sprintf("xl/pivotTables/_rels/pivotTable%d.xml.rels", i),
			fmt.Sprintf("xl/pivotCache/pivotCacheDefinition%d.xml", i),
			fmt.Sprintf("xl/pivotCache/pivotCacheRecords%d.xml", i),
		} {
			if _, ok := parts[part]; !ok {
				t.Fatalf("missing regenerated pivot part %s", part)
			}
		}
		ptXML := string(parts[fmt.Sprintf("xl/pivotTables/pivotTable%d.xml", i)])
		if !strings.Contains(ptXML, `dataCaption="Values"`) || !strings.Contains(ptXML, `<field x="-2"/>`) {
			t.Errorf("pivotTable%d XML missing values axis/dataCaption:\n%s", i, ptXML)
		}
		cacheXML := string(parts[fmt.Sprintf("xl/pivotCache/pivotCacheDefinition%d.xml", i)])
		for _, want := range []string{
			`<sharedItems containsSemiMixedTypes="0" containsString="0" containsNumber="1" containsInteger="1" minValue="2005" maxValue="2007" count="3"><n v="2005"/><n v="2006"/><n v="2007"/></sharedItems>`,
			`<sharedItems count="4"><s v="Books"/><s v="Electronics"/><s v="mMovies"/><s v="MMusic"/></sharedItems>`,
		} {
			if !strings.Contains(cacheXML, want) {
				t.Errorf("pivotCacheDefinition%d XML missing %q:\n%s", i, want, cacheXML)
			}
		}
	}
	dataOnRowsCount := 0
	for _, p := range pivots {
		if p.DataOnRows {
			dataOnRowsCount++
		}
	}
	if dataOnRowsCount != 2 {
		t.Fatalf("imported dataOnRows pivots = %d, want 2", dataOnRowsCount)
	}
	pivotSheetRels := 0
	for name, raw := range parts {
		if strings.HasPrefix(name, "xl/worksheets/_rels/sheet") && strings.Contains(string(raw), "/pivotTable") {
			pivotSheetRels++
		}
	}
	if pivotSheetRels != 5 {
		t.Fatalf("pivot sheet relationship count = %d", pivotSheetRels)
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	reloadedOnRows := 0
	for _, p := range reloaded.PivotTables() {
		if p.DataOnRows {
			reloadedOnRows++
		}
	}
	if reloadedOnRows != 2 {
		t.Fatalf("reloaded dataOnRows pivots = %d, want 2", reloadedOnRows)
	}
	againCharts := reloaded.Charts()
	if len(againCharts) != 1 || !againCharts[0].ChartSheet || againCharts[0].Grouping != "stacked" {
		t.Fatalf("reloaded chart sheet chart = %+v", againCharts)
	}
	if againPivots := reloaded.PivotTables(); len(againPivots) != 5 {
		t.Fatalf("reloaded pivots = %d %+v", len(againPivots), againPivots)
	}
}

func TestScatterChartAuthoringXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	wb.SetValue(coord(0, 1, 0), cell.NewString(wb.Intern("1")))
	wb.SetValue(coord(0, 2, 0), cell.NewString(wb.Intern("2")))
	wb.SetValue(coord(0, 3, 0), cell.NewString(wb.Intern("3")))
	wb.SetValue(coord(0, 0, 1), cell.NewString(wb.Intern("Y")))
	wb.SetValue(coord(0, 1, 1), cell.NewNumber(0.5))
	wb.SetValue(coord(0, 2, 1), cell.NewNumber(1.5))
	wb.SetValue(coord(0, 3, 1), cell.NewNumber(2.5))
	if err := wb.SetChart(engine.Chart{
		Name: "XY", Sheet: 0, R1: 6, C1: 3, R2: 20, C2: 10,
		Type: "scatter", Title: "XY Plot", Categories: "A2:A4",
		Series:            []engine.ChartSeries{{Name: "B1", Values: "B2:B4"}},
		ScatterStyle:      "smooth",
		CategoryAxisTitle: "X Axis",
		ValueAxisTitle:    "Y Axis",
	}); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	ch := string(unzipAll(t, data)["xl/charts/chart1.xml"])
	for _, want := range []string{
		`<c:scatterChart>`, `<c:scatterStyle val="smooth"/>`,
		`<c:xVal><c:numRef><c:f>Sheet1!A2:A4</c:f></c:numRef></c:xVal>`,
		`<c:yVal><c:numRef><c:f>Sheet1!B2:B4</c:f></c:numRef></c:yVal>`,
		`<a:t>XY Plot</a:t>`, `<a:t>X Axis</a:t>`, `<a:t>Y Axis</a:t>`,
	} {
		if !strings.Contains(ch, want) {
			t.Errorf("scatter chart XML missing %q:\n%s", want, ch)
		}
	}
	if strings.Count(ch, "<c:valAx>") != 2 {
		t.Errorf("scatter chart should emit two value axes:\n%s", ch)
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	c, ok := reloaded.Chart("XY")
	if !ok || c.Type != "scatter" || c.ScatterStyle != "smooth" || c.Categories != "Sheet1!A2:A4" ||
		c.CategoryAxisTitle != "X Axis" || c.ValueAxisTitle != "Y Axis" {
		t.Fatalf("reloaded scatter chart = %+v ok=%v", c, ok)
	}
}

func sortedPartNames(parts map[string][]byte) []string {
	out := make([]string, 0, len(parts))
	for k := range parts {
		out = append(out, k)
	}
	return out
}

func TestPivotLayoutAuthoringXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	wb.SetValue(coord(0, 0, 0), cell.NewString(wb.Intern("Region")))
	wb.SetValue(coord(0, 0, 1), cell.NewString(wb.Intern("Product")))
	wb.SetValue(coord(0, 0, 2), cell.NewString(wb.Intern("Amount")))
	wb.SetValue(coord(0, 1, 0), cell.NewString(wb.Intern("East")))
	wb.SetValue(coord(0, 1, 1), cell.NewString(wb.Intern("Widget")))
	wb.SetValue(coord(0, 1, 2), cell.NewNumber(10))
	wb.SetValue(coord(0, 2, 0), cell.NewString(wb.Intern("West")))
	wb.SetValue(coord(0, 2, 1), cell.NewString(wb.Intern("Gadget")))
	wb.SetValue(coord(0, 2, 2), cell.NewNumber(20))
	wb.SetValue(coord(0, 3, 0), cell.NewString(wb.Intern("East")))
	wb.SetValue(coord(0, 3, 1), cell.NewString(wb.Intern("Gadget")))
	wb.SetValue(coord(0, 3, 2), cell.NewNumber(5))
	records := []engine.PivotRecord{
		{"Region": cell.NewString(wb.Intern("East")), "Product": cell.NewString(wb.Intern("Widget")), "Amount": cell.NewNumber(10)},
		{"Region": cell.NewString(wb.Intern("West")), "Product": cell.NewString(wb.Intern("Gadget")), "Amount": cell.NewNumber(20)},
		{"Region": cell.NewString(wb.Intern("East")), "Product": cell.NewString(wb.Intern("Gadget")), "Amount": cell.NewNumber(5)},
	}
	if err := wb.SetPivotTable(engine.PivotTable{
		Name: "SalesPivot", Sheet: 0, R1: 6, C1: 0, R2: 12, C2: 3,
		Fields: []string{"Region", "Product", "Amount"}, RowFields: []string{"Region"},
		ColFields:  []string{"Product"},
		DataFields: []engine.PivotDataField{{Name: "Total", Field: "Amount", Aggregation: "sum"}},
		Records:    records,
		Source:     &engine.PivotSource{Sheet: 0, R1: 0, C1: 0, R2: 3, C2: 2, HasHeader: true},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	if strings.Contains(sheet, "<pivot") {
		t.Fatalf("pivot table should be linked via sheet rels, not embedded:\n%s", sheet)
	}
	srels := string(parts["xl/worksheets/_rels/sheet1.xml.rels"])
	for _, want := range []string{
		`Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotTable"`,
		`Target="../pivotTables/pivotTable1.xml"`,
	} {
		if !strings.Contains(srels, want) {
			t.Errorf("sheet rels missing %q:\n%s", want, srels)
		}
	}
	pt := string(parts["xl/pivotTables/pivotTable1.xml"])
	for _, want := range []string{
		`name="SalesPivot"`, `cacheId="1"`, `dataCaption="Values"`,
		`<location ref="A7:D13" firstHeaderRow="1" firstDataRow="1" firstDataCol="1"/>`,
		`axis="axisRow"`, `axis="axisCol"`, `<dataField name="Total" fld="2" subtotal="sum"/>`,
	} {
		if !strings.Contains(pt, want) {
			t.Errorf("pivot table XML missing %q:\n%s", want, pt)
		}
	}
	ptRels := string(parts["xl/pivotTables/_rels/pivotTable1.xml.rels"])
	if !strings.Contains(ptRels, `Target="../pivotCache/pivotCacheDefinition1.xml"`) {
		t.Errorf("pivot table rels unexpected:\n%s", ptRels)
	}
	cache := string(parts["xl/pivotCache/pivotCacheDefinition1.xml"])
	for _, want := range []string{
		`<cacheSource type="worksheet"><worksheetSource ref="A1:C4" sheet="Sheet1"/></cacheSource>`,
		`<cacheField name="Region" numFmtId="0"><sharedItems count="2"><s v="East"/><s v="West"/></sharedItems></cacheField>`,
		`<cacheField name="Amount" numFmtId="0"><sharedItems containsSemiMixedTypes="0" containsString="0" containsNumber="1" containsInteger="1" minValue="5" maxValue="20" count="3"><n v="10"/><n v="20"/><n v="5"/></sharedItems></cacheField>`,
		`recordCount="3"`,
	} {
		if !strings.Contains(cache, want) {
			t.Errorf("pivot cache definition missing %q:\n%s", want, cache)
		}
	}
	recs := string(parts["xl/pivotCache/pivotCacheRecords1.xml"])
	if !strings.Contains(recs, `<pivotCacheRecords`) || !strings.Contains(recs, `<s v="East"/><s v="Widget"/><n v="10"/>`) {
		t.Errorf("pivot cache records unexpected:\n%s", recs)
	}
	crels := string(parts["xl/pivotCache/_rels/pivotCacheDefinition1.xml.rels"])
	if !strings.Contains(crels, `Target="pivotCacheRecords1.xml"`) {
		t.Errorf("pivot cache rels unexpected:\n%s", crels)
	}
	wbXML := string(parts["xl/workbook.xml"])
	if !strings.Contains(wbXML, `<pivotCaches><pivotCache cacheId="1" r:id="`) {
		t.Errorf("workbook XML missing pivotCaches:\n%s", wbXML)
	}
	wbrels := string(parts["xl/_rels/workbook.xml.rels"])
	if !strings.Contains(wbrels, `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotCacheDefinition" Target="pivotCache/pivotCacheDefinition1.xml"`) {
		t.Errorf("workbook rels missing pivot cache definition:\n%s", wbrels)
	}
	ct := string(parts["[Content_Types].xml"])
	for _, want := range []string{
		`/xl/pivotTables/pivotTable1.xml`, `application/vnd.openxmlformats-officedocument.spreadsheetml.pivotTable+xml`,
		`/xl/pivotCache/pivotCacheDefinition1.xml`, `application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheDefinition+xml`,
		`/xl/pivotCache/pivotCacheRecords1.xml`, `application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheRecords+xml`,
	} {
		if !strings.Contains(ct, want) {
			t.Errorf("content types missing %q:\n%s", want, ct)
		}
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	pivots := reloaded.PivotTables()
	if len(pivots) != 1 {
		t.Fatalf("reloaded pivots = %+v", pivots)
	}
	p := pivots[0]
	if p.Name != "SalesPivot" || len(p.Records) != 3 || len(p.DataFields) != 1 ||
		p.DataFields[0].Name != "Total" || p.DataFields[0].Field != "Amount" ||
		len(p.RowFields) != 1 || p.RowFields[0] != "Region" ||
		len(p.ColFields) != 1 || p.ColFields[0] != "Product" {
		t.Fatalf("reloaded pivot = %+v", p)
	}
	rng, err := reloaded.RenderPivot("SalesPivot", engine.MaterializeOptions{})
	if err != nil {
		t.Fatalf("RenderPivot: %v", err)
	}
	if rng.R1 != 6 || rng.C1 != 0 || rng.R2 != 8 || rng.C2 != 2 {
		t.Fatalf("rendered pivot range = %+v", rng)
	}
	if reloaded.Get(coord(0, 7, 1)).Num != 5 || reloaded.Get(coord(0, 8, 1)).Num != 20 ||
		reloaded.Get(coord(0, 8, 2)).Type != cell.TypeEmpty {
		t.Fatalf("rendered pivot cells = %v / %v / %v",
			reloaded.Get(coord(0, 7, 1)), reloaded.Get(coord(0, 8, 1)), reloaded.Get(coord(0, 8, 2)))
	}
	chart, err := reloaded.CreatePivotChart("SalesPivot", engine.Chart{
		Name: "SalesPivotChart", Sheet: 0, R1: 15, C1: 0, R2: 29, C2: 8,
		Type: "column", Title: "Sales by Region",
	})
	if err != nil {
		t.Fatalf("CreatePivotChart: %v", err)
	}
	if chart.Categories != "Sheet1!A8:A9" || len(chart.Series) != 2 ||
		chart.Series[0].Values != "Sheet1!B8:B9" || chart.Series[1].Values != "Sheet1!C8:C9" {
		t.Fatalf("pivot chart model = %+v", chart)
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	if strings.Count(string(parts2["xl/workbook.xml"]), "<pivotCaches>") != 1 {
		t.Fatalf("pivotCaches duplicated:\n%s", parts2["xl/workbook.xml"])
	}
	chartXML := string(parts2["xl/charts/chart1.xml"])
	for _, want := range []string{"Sales by Region", "Sheet1!A8:A9", "Sheet1!B8:B9", "Sheet1!C8:C9"} {
		if !strings.Contains(chartXML, want) {
			t.Errorf("pivot chart XML missing %q:\n%s", want, chartXML)
		}
	}
	if drawing := string(parts2["xl/drawings/drawing1.xml"]); !strings.Contains(drawing, `name="SalesPivotChart"`) {
		t.Errorf("pivot chart drawing missing name:\n%s", drawing)
	}
	if pt := string(parts2["xl/pivotTables/pivotTable1.xml"]); !strings.Contains(pt, `<location ref="A7:C9"`) {
		t.Errorf("pivot table location not updated to rendered range:\n%s", pt)
	}
	reloaded2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := reloaded2.Chart("SalesPivotChart"); !ok || c.Categories != "Sheet1!A8:A9" || len(c.Series) != 2 {
		t.Fatalf("reloaded pivot chart = %+v ok=%v", c, ok)
	}
	if p2 := reloaded2.PivotTables(); len(p2) != 1 || p2[0].R2 != 8 || p2[0].C2 != 2 {
		t.Fatalf("reloaded rendered pivot = %+v", p2)
	}
	if reloaded2.Get(coord(0, 8, 1)).Num != 20 {
		t.Fatalf("reloaded rendered pivot cell B9 = %+v", reloaded2.Get(coord(0, 8, 1)))
	}
}
