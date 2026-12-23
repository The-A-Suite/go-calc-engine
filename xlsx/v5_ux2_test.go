package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestVisibilityHiddenRowsColsProtectionRoundTrip(t *testing.T) {
	wb := engine.New()
	if _, err := wb.AddSheet("Hidden"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.AddSheet("VeryHidden"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetVisibility(1, engine.SheetHidden); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetVisibility(2, engine.SheetVeryHidden); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetMeta(0, engine.SheetMeta{ColWidths: map[uint32]float64{2: 16}}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetColHidden(0, 2, true); err != nil { // hidden + width
		t.Fatal(err)
	}
	if err := wb.SetColHidden(0, 5, true); err != nil { // hidden only
		t.Fatal(err)
	}
	if err := wb.SetRowHidden(0, 1, true); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetRowHidden(0, 4, true); err != nil { // no cells in row
		t.Fatal(err)
	}
	if err := wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(42)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetProtected(0, true); err != nil {
		t.Fatal(err)
	}
	wb.SetWorkbookStructureProtected(true)

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, out)
	wbXML := string(parts["xl/workbook.xml"])
	for _, want := range []string{
		`state="hidden"`,
		`state="veryHidden"`,
		`<workbookProtection lockStructure="1"/>`,
	} {
		if !strings.Contains(wbXML, want) {
			t.Errorf("workbook.xml missing %q:\n%s", want, wbXML)
		}
	}
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	for _, want := range []string{
		`<row r="2" hidden="1">`,
		`<row r="5" hidden="1">`,
		`<col min="3" max="3" width="16" customWidth="1" hidden="1"/>`,
		`<col min="6" max="6" hidden="1"/>`,
		`<sheetProtection sheet="1"/>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet1.xml missing %q:\n%s", want, sheet)
		}
	}

	wb2, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	if vis, _ := wb2.SheetVisibility(1); vis != engine.SheetHidden {
		t.Fatalf("reloaded Hidden visibility = %v", vis)
	}
	if vis, _ := wb2.SheetVisibility(2); vis != engine.SheetVeryHidden {
		t.Fatalf("reloaded VeryHidden visibility = %v", vis)
	}
	if !wb2.RowHidden(0, 1) || !wb2.RowHidden(0, 4) {
		t.Fatal("reloaded hidden rows missing")
	}
	if !wb2.ColHidden(0, 2) || !wb2.ColHidden(0, 5) {
		t.Fatal("reloaded hidden columns missing")
	}
	if w, ok := wb2.ColumnWidth(0, 2); !ok || w != 16 {
		t.Fatalf("reloaded hidden column width = %v, %v", w, ok)
	}
	if !wb2.SheetProtected(0) || !wb2.WorkbookStructureProtected() {
		t.Fatal("reloaded protection flags missing")
	}
	snap := wb2.PublishSnapshot()
	if !snap.SheetProtected(0) || !snap.RowHidden(0, 1) || !snap.ColHidden(0, 2) || !snap.StructureProtected {
		t.Fatal("snapshot metadata missing after reload")
	}
}
