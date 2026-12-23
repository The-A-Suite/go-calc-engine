package xlsx

import (
	"bytes"
	"strings"
	"testing"
)

func TestPivotTableSampleLoadsModels(t *testing.T) {
	wb, err := Open("testdata/corpus_real/ExcelPivotTableSample.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	pivots := wb.PivotTables()
	if len(pivots) < 1 {
		t.Fatalf("expected pivot table models, got %+v", pivots)
	}
	var found bool
	for _, p := range pivots {
		if len(p.DataFields) == 0 || len(p.Fields) == 0 || len(p.Records) == 0 {
			continue
		}
		if p.R2 < p.R1 || p.C2 < p.C1 {
			t.Fatalf("invalid pivot range: %+v", p)
		}
		found = true
	}
	if !found {
		t.Fatalf("no populated pivot table model found: %+v", pivots)
	}
}

func TestImportedPivotRegeneratesFromModel(t *testing.T) {
	wb, err := Open("testdata/corpus_real/ExcelPivotTableSample.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	pivots := wb.PivotTables()
	if len(pivots) < 2 {
		t.Fatalf("imported pivots = %+v", pivots)
	}
	var sourced bool
	for _, p := range pivots {
		if p.Source != nil && p.Source.Sheet == 0 && p.Source.R1 == 0 && p.Source.C1 == 0 &&
			p.Source.R2 == 3 && p.Source.C2 == 2 && p.Source.HasHeader {
			sourced = true
		}
	}
	if !sourced {
		t.Fatalf("imported pivot source not parsed: %+v", pivots)
	}
	for _, name := range wb.PackageExtras().SortedPartNames() {
		if strings.HasPrefix(name, "xl/pivotTables/") || strings.HasPrefix(name, "xl/pivotCache/") {
			t.Fatalf("consumed pivot part remained in extras: %s", name)
		}
	}
	edit := pivots[0]
	edit.DataFields[0].Name = "Edited Measure"
	if err := wb.SetPivotTable(edit); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	wbXML := string(parts["xl/workbook.xml"])
	if strings.Count(wbXML, "<pivotCaches>") != 1 {
		t.Fatalf("pivotCaches duplicated:\n%s", wbXML)
	}
	var sawSource, sawTableSource, sawEdit bool
	for name, raw := range parts {
		if strings.HasPrefix(name, "xl/pivotCache/pivotCacheDefinition") {
			if strings.Contains(string(raw), `<worksheetSource ref="A1:C4" sheet="Tabelle1"/>`) {
				sawSource = true
			}
			if strings.Contains(string(raw), `<worksheetSource name="Tabelle1"/>`) {
				sawTableSource = true
			}
		}
		if strings.HasPrefix(name, "xl/pivotTables/pivotTable") && strings.Contains(string(raw), `name="Edited Measure"`) {
			sawEdit = true
		}
		if strings.HasPrefix(name, "xl/pivotTables/_rels/pivotTable") &&
			!strings.Contains(string(raw), `/pivotCacheDefinition"`) {
			t.Fatalf("regenerated pivot table rels missing cache definition target:\n%s", raw)
		}
	}
	if !sawSource || !sawTableSource || !sawEdit {
		t.Fatalf("regenerated pivots missing source=%v tableSource=%v edit=%v", sawSource, sawTableSource, sawEdit)
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	again := reloaded.PivotTables()
	if len(again) != len(pivots) {
		t.Fatalf("reloaded pivots = %+v", again)
	}
	var reloadedSource bool
	for _, p := range again {
		if p.Source != nil && p.Source.Sheet == 0 && p.Source.R2 == 3 && p.Source.C2 == 2 {
			reloadedSource = true
		}
	}
	if !reloadedSource {
		t.Fatalf("reloaded pivot source missing: %+v", again)
	}
}
