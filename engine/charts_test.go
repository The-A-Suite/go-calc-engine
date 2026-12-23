package engine

import (
	"testing"
)

func TestChartAuthoringOptions(t *testing.T) {
	wb := New()
	if err := wb.SetChart(Chart{
		Name: "Trend", Sheet: 0, R1: 1, C1: 3, R2: 12, C2: 10,
		Type: "area", Title: "Trend", Categories: "A2:A4",
		Series:            []ChartSeries{{Name: "B1", Values: "B2:B4"}},
		Grouping:          "stacked",
		Legend:            "bottom",
		DataLabels:        true,
		CategoryAxisTitle: "Quarter",
		ValueAxisTitle:    "Units",
	}); err != nil {
		t.Fatal(err)
	}
	c, ok := wb.Chart("Trend")
	if !ok || c.Type != "area" || c.Grouping != "stacked" || c.Legend != "bottom" ||
		!c.DataLabels || c.CategoryAxisTitle != "Quarter" || c.ValueAxisTitle != "Units" {
		t.Fatalf("area chart = %+v ok=%v", c, ok)
	}
	if err := wb.SetChart(Chart{
		Name: "Share", Sheet: 0, R1: 14, C1: 3, R2: 24, C2: 10,
		Type: "doughnut", Series: []ChartSeries{{Values: "B2:B4"}}, HoleSize: 60, Legend: "none",
	}); err != nil {
		t.Fatal(err)
	}
	d, ok := wb.Chart("Share")
	if !ok || d.Type != "doughnut" || d.HoleSize != 60 || d.Legend != "none" {
		t.Fatalf("doughnut chart = %+v ok=%v", d, ok)
	}
	if err := wb.SetChart(Chart{
		Name: "DfltDoughnut", Sheet: 0, Type: "doughnut", Series: []ChartSeries{{Values: "B2:B4"}},
	}); err != nil {
		t.Fatal(err)
	}
	if d, _ := wb.Chart("DfltDoughnut"); d.HoleSize != 50 || d.Legend != "right" {
		t.Fatalf("default doughnut = %+v", d)
	}
	if c, _ := wb.Chart("Share"); c.CategoryAxisTitle != "" {
		t.Fatalf("unexpected axis title %q", c.CategoryAxisTitle)
	}

	for _, bad := range []Chart{
		{Name: "BadGroup", Sheet: 0, Type: "column", Grouping: "standard", Series: []ChartSeries{{Values: "B2:B4"}}},
		{Name: "BadLineGroup", Sheet: 0, Type: "line", Grouping: "clustered", Series: []ChartSeries{{Values: "B2:B4"}}},
		{Name: "PieGroup", Sheet: 0, Type: "pie", Grouping: "stacked", Series: []ChartSeries{{Values: "B2:B4"}}},
		{Name: "BadLegend", Sheet: 0, Type: "column", Legend: "middle", Series: []ChartSeries{{Values: "B2:B4"}}},
		{Name: "PieAxis", Sheet: 0, Type: "pie", CategoryAxisTitle: "X", Series: []ChartSeries{{Values: "B2:B4"}}},
		{Name: "BadHole", Sheet: 0, Type: "doughnut", HoleSize: 95, Series: []ChartSeries{{Values: "B2:B4"}}},
		{Name: "ColHole", Sheet: 0, Type: "column", HoleSize: 10, Series: []ChartSeries{{Values: "B2:B4"}}},
	} {
		if err := wb.SetChart(bad); err == nil {
			t.Errorf("invalid chart %q accepted", bad.Name)
		}
	}

	if err := wb.SetChart(Chart{
		Name: "ColumnPct", Sheet: 0, Type: "column", Grouping: "percentstacked",
		Series: []ChartSeries{{Values: "B2:B4"}},
	}); err != nil {
		t.Fatal(err)
	}
	if c, _ := wb.Chart("ColumnPct"); c.Grouping != "percentStacked" {
		t.Fatalf("percentStacked canonicalization = %q", c.Grouping)
	}

	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	gc, ok := got.Chart("Trend")
	if !ok || gc.Grouping != "stacked" || gc.Legend != "bottom" || !gc.DataLabels ||
		gc.CategoryAxisTitle != "Quarter" || gc.ValueAxisTitle != "Units" {
		t.Fatalf("reloaded area chart = %+v ok=%v", gc, ok)
	}
	if gd, ok := got.Chart("Share"); !ok || gd.HoleSize != 60 || gd.Legend != "none" {
		t.Fatalf("reloaded doughnut chart = %+v ok=%v", gd, ok)
	}
}

func TestChartLifecycleAndCalcBin(t *testing.T) {
	wb := New()
	if err := wb.SetChart(Chart{
		Name: "Sales", Sheet: 0, R1: 1, C1: 3, R2: 15, C2: 10,
		Type: "line", Title: "Monthly Sales", Categories: "A2:A4",
		Series: []ChartSeries{{Name: "B1", Values: "B2:B4"}},
	}); err != nil {
		t.Fatal(err)
	}
	c, ok := wb.Chart("sales")
	if !ok || c.Type != "line" || c.Title != "Monthly Sales" || len(c.Series) != 1 || c.Series[0].Values != "B2:B4" {
		t.Fatalf("chart = %+v ok=%v", c, ok)
	}
	if s, ok := wb.PublishSnapshot().Chart("Sales"); !ok || s.Type != "line" {
		t.Fatalf("snapshot chart = %+v ok=%v", s, ok)
	}
	if err := wb.SetChart(Chart{Name: "Bad", Sheet: 0, Type: "surface", Series: []ChartSeries{{Values: "B2:B4"}}}); err == nil {
		t.Fatal("invalid chart type accepted")
	}
	if err := wb.SetChart(Chart{Name: "Empty", Sheet: 0}); err == nil {
		t.Fatal("chart without series accepted")
	}
	if err := wb.InsertRows(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	c, _ = wb.Chart("Sales")
	if c.R1 != 2 || c.R2 != 16 {
		t.Fatalf("shifted chart rect = %+v", c)
	}
	if !wb.Undo() {
		t.Fatal("undo insert failed")
	}
	if !wb.DeleteChart("sales") {
		t.Fatal("DeleteChart failed")
	}
	if _, ok := wb.Chart("Sales"); ok {
		t.Fatal("chart still present after delete")
	}
	if !wb.Undo() {
		t.Fatal("undo delete chart failed")
	}
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	gc, ok := got.Chart("Sales")
	if !ok || gc.Title != "Monthly Sales" || gc.R1 != 1 || gc.R2 != 15 {
		t.Fatalf("reloaded chart = %+v ok=%v", gc, ok)
	}
}
