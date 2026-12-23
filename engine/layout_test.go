package engine

import (
	"testing"
)

func TestSheetLayoutOutlinesAndPageSetupLifecycle(t *testing.T) {
	wb := New()
	if err := wb.SetSheetMeta(0, SheetMeta{
		HideGridLines:    true,
		ZoomScale:        125,
		RowOutlineLevels: map[uint32]uint8{0: 1, 1: 2},
		ColOutlineLevels: map[uint32]uint8{0: 3},
		CollapsedRows:    map[uint32]bool{2: true},
		CollapsedCols:    map[uint32]bool{1: true},
	}); err != nil {
		t.Fatal(err)
	}
	meta := wb.SheetMeta(0)
	if !meta.HideGridLines || meta.ZoomScale != 125 || meta.RowOutlineLevels[1] != 2 ||
		meta.ColOutlineLevels[0] != 3 || !meta.CollapsedRows[2] || !meta.CollapsedCols[1] {
		t.Fatalf("sheet meta = %+v", meta)
	}
	if err := wb.SetSheetMeta(0, SheetMeta{ZoomScale: 5}); err == nil {
		t.Fatal("out-of-range zoom accepted")
	}
	if err := wb.SetSheetMeta(0, SheetMeta{RowOutlineLevels: map[uint32]uint8{0: 8}}); err == nil {
		t.Fatal("out-of-range outline level accepted")
	}

	page := &PageSetup{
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
		PrintTitlesCols:    "a:b",
		Margins:            &PageMargins{Left: 0.7, Right: 0.7, Top: 0.75, Bottom: 0.75, Header: 0.3, Footer: 0.3},
	}
	if err := wb.SetPageSetup(0, page); err != nil {
		t.Fatal(err)
	}
	got := wb.PageSetup(0)
	if got == nil || got.Orientation != "landscape" || got.PaperSize != 9 || got.Scale != 80 ||
		!got.FitToPage || got.PrintTitlesCols != "A:B" || got.PrintArea != "A1:C10" || got.Margins == nil ||
		got.Margins.Top != 0.75 {
		t.Fatalf("page setup = %+v", got)
	}
	if err := wb.SetPageSetup(0, &PageSetup{Orientation: "diagonal"}); err == nil {
		t.Fatal("invalid orientation accepted")
	}
	if err := wb.SetPageSetup(0, &PageSetup{Scale: 5}); err == nil {
		t.Fatal("invalid scale accepted")
	}
	if err := wb.SetPageSetup(0, &PageSetup{PrintTitlesRows: "A:B"}); err == nil {
		t.Fatal("invalid row titles accepted")
	}

	// Structural edits shift outline/collapsed indices and keep page setup.
	if err := wb.InsertRows(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	meta = wb.SheetMeta(0)
	if meta.RowOutlineLevels[1] != 1 || meta.RowOutlineLevels[2] != 2 || !meta.CollapsedRows[3] {
		t.Fatalf("shifted row metadata = %+v", meta)
	}
	if err := wb.InsertCols(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	meta = wb.SheetMeta(0)
	if meta.ColOutlineLevels[1] != 3 || !meta.CollapsedCols[2] {
		t.Fatalf("shifted col metadata = %+v", meta)
	}
	if meta.Page == nil || meta.Page.PrintArea != "A1:C10" {
		t.Fatalf("page setup lost after structural edit: %+v", meta.Page)
	}

	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	rm := reloaded.SheetMeta(0)
	if !rm.HideGridLines || rm.ZoomScale != 125 || rm.RowOutlineLevels[1] != 1 ||
		rm.ColOutlineLevels[1] != 3 || !rm.CollapsedRows[3] || !rm.CollapsedCols[2] ||
		rm.Page == nil || rm.Page.Orientation != "landscape" || rm.Page.Margins == nil {
		t.Fatalf("reloaded layout = %+v", rm)
	}
}
