package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestSheetLayoutOutlinesPageSetupXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	wb.SetValue(coord(0, 0, 0), cell.NewString(wb.Intern("Header")))
	if err := wb.SetSheetMeta(0, engine.SheetMeta{
		HideGridLines:    true,
		ZoomScale:        125,
		RowOutlineLevels: map[uint32]uint8{0: 1, 1: 2},
		ColOutlineLevels: map[uint32]uint8{0: 1, 1: 2},
		CollapsedRows:    map[uint32]bool{2: true},
		CollapsedCols:    map[uint32]bool{2: true},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetPageSetup(0, &engine.PageSetup{
		Orientation:        "landscape",
		PaperSize:          9,
		Scale:              80,
		FitToPage:          true,
		FitToWidth:         1,
		FitToHeight:        1,
		CenterHorizontally: true,
		CenterVertically:   true,
		PrintGridLines:     true,
		PrintHeadings:      true,
		Header:             "&APage &P",
		Footer:             "&CFooter",
		PrintArea:          "A1:C10",
		PrintTitlesRows:    "1:2",
		PrintTitlesCols:    "A:B",
		Margins:            &engine.PageMargins{Left: 0.7, Right: 0.7, Top: 0.75, Bottom: 0.75, Header: 0.3, Footer: 0.3},
	}); err != nil {
		t.Fatal(err)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	for _, want := range []string{
		`<sheetPr><pageSetUpPr fitToPage="1"/></sheetPr>`,
		`<sheetViews><sheetView workbookViewId="0" showGridLines="0" zoomScale="125"/></sheetViews>`,
		`<col min="1" max="1" outlineLevel="1"/>`,
		`<col min="2" max="2" outlineLevel="2"/>`,
		`<col min="3" max="3" collapsed="1"/>`,
		`<row r="1" outlineLevel="1">`,
		`<row r="2" outlineLevel="2">`,
		`<row r="3" collapsed="1">`,
		`<printOptions horizontalCentered="1" verticalCentered="1" headings="1" gridLines="1"/>`,
		`<pageMargins left="0.7" right="0.7" top="0.75" bottom="0.75" header="0.3" footer="0.3"/>`,
		`<pageSetup orientation="landscape" paperSize="9" scale="80" fitToWidth="1" fitToHeight="1"/>`,
		`<headerFooter><oddHeader>&amp;APage &amp;P</oddHeader><oddFooter>&amp;CFooter</oddFooter></headerFooter>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet XML missing %q:\n%s", want, sheet)
		}
	}
	workbook := string(parts["xl/workbook.xml"])
	for _, want := range []string{
		`<definedName name="_xlnm.Print_Area" localSheetId="0">Sheet1!$A$1:$C$10</definedName>`,
		`<definedName name="_xlnm.Print_Titles" localSheetId="0">Sheet1!$1:$2,Sheet1!$A:$B</definedName>`,
	} {
		if !strings.Contains(workbook, want) {
			t.Errorf("workbook.xml missing %q:\n%s", want, workbook)
		}
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	meta := reloaded.SheetMeta(0)
	if !meta.HideGridLines || meta.ZoomScale != 125 ||
		meta.RowOutlineLevels[0] != 1 || meta.RowOutlineLevels[1] != 2 ||
		meta.ColOutlineLevels[0] != 1 || meta.ColOutlineLevels[1] != 2 ||
		!meta.CollapsedRows[2] || !meta.CollapsedCols[2] {
		t.Fatalf("reloaded sheet meta = %+v", meta)
	}
	page := meta.Page
	if page == nil || page.Orientation != "landscape" || page.PaperSize != 9 || page.Scale != 80 ||
		!page.FitToPage || !page.CenterHorizontally || !page.CenterVertically ||
		!page.PrintGridLines || !page.PrintHeadings || page.Header != "&APage &P" ||
		page.Footer != "&CFooter" || page.PrintArea != "A1:C10" ||
		page.PrintTitlesRows != "1:2" || page.PrintTitlesCols != "A:B" ||
		page.Margins == nil || page.Margins.Left != 0.7 || page.Margins.Footer != 0.3 {
		t.Fatalf("reloaded page setup = %+v", page)
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	sheet2 := string(parts2["xl/worksheets/sheet1.xml"])
	for _, tag := range []string{"<printOptions", "<pageMargins", "<pageSetup", "<headerFooter>"} {
		if strings.Count(sheet2, tag) != 1 {
			t.Fatalf("%s duplicated on second write:\n%s", tag, sheet2)
		}
	}
	workbook2 := string(parts2["xl/workbook.xml"])
	if strings.Count(workbook2, "_xlnm.Print_Area") != 1 || strings.Count(workbook2, "_xlnm.Print_Titles") != 1 {
		t.Fatalf("print defined names duplicated:\n%s", workbook2)
	}
}

func TestSheetTabColorXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	wb.SetValue(coord(0, 0, 0), cell.NewString(wb.Intern("Header")))
	if err := wb.SetSheetMeta(0, engine.SheetMeta{TabColor: "#1b4d3e", HideGridLines: true}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetPageSetup(0, &engine.PageSetup{FitToPage: true}); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	want := `<sheetPr><tabColor rgb="FF1B4D3E"/><pageSetUpPr fitToPage="1"/></sheetPr>`
	if !strings.Contains(sheet, want) {
		t.Fatalf("sheet XML missing %q:\n%s", want, sheet)
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	meta := reloaded.SheetMeta(0)
	if meta.TabColor != "#1B4D3E" || meta.Page == nil || !meta.Page.FitToPage || !meta.HideGridLines {
		t.Fatalf("reloaded meta = %+v page=%+v", meta, meta.Page)
	}
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	sheet2 := string(parts2["xl/worksheets/sheet1.xml"])
	if strings.Count(sheet2, "<sheetPr>") != 1 || strings.Count(sheet2, "tabColor") != 1 {
		t.Fatalf("sheetPr duplicated after second write:\n%s", sheet2)
	}
	if err := reloaded.SetSheetMeta(0, engine.SheetMeta{}); err != nil {
		t.Fatal(err)
	}
	data3, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(unzipAll(t, data3)["xl/worksheets/sheet1.xml"]), "tabColor") {
		t.Fatal("cleared tab color still written")
	}
}
