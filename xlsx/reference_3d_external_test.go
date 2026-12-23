package xlsx

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestThreeDAndExternalReferenceRoundTrip(t *testing.T) {
	wb := engine.New()
	jan, err := wb.AddSheet("Jan")
	if err != nil {
		t.Fatal(err)
	}
	feb, err := wb.AddSheet("Feb")
	if err != nil {
		t.Fatal(err)
	}
	mar, err := wb.AddSheet("Mar")
	if err != nil {
		t.Fatal(err)
	}
	for i, sheet := range []uint16{jan, feb, mar} {
		if err := wb.SetValue(coord(sheet, 0, 0), cell.NewNumber(float64(i+1))); err != nil {
			t.Fatal(err)
		}
	}
	if err := wb.SetFormula(coord(0, 0, 0), "=SUM(Jan:Mar!A1)"); err != nil {
		t.Fatalf("SetFormula 3D: %v", err)
	}
	if err := wb.SetFormula(coord(0, 0, 1), "=[Book1.xlsx]Sheet1!A1+1"); err != nil {
		t.Fatalf("SetFormula external: %v", err)
	}
	mustCalc(t, wb)
	if v := wb.Get(coord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 6 {
		t.Fatalf("3D A1 = %+v, want 6", v)
	}
	if v := wb.Get(coord(0, 0, 1)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("external B1 = %+v, want #REF!", v)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	var sheetXML string
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			raw, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			sheetXML = string(raw)
		}
	}
	if !bytes.Contains([]byte(sheetXML), []byte("SUM(Jan:Mar!A1)")) {
		t.Fatalf("sheet XML missing 3D formula: %s", sheetXML)
	}
	if !bytes.Contains([]byte(sheetXML), []byte("[Book1.xlsx]Sheet1!A1+1")) {
		t.Fatalf("sheet XML missing external formula: %s", sheetXML)
	}

	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if txt, ok := wb2.FormulaText(coord(0, 0, 0)); !ok || txt != "SUM(Jan:Mar!A1)" {
		t.Fatalf("reloaded 3D formula = %q (%v)", txt, ok)
	}
	if txt, ok := wb2.FormulaText(coord(0, 0, 1)); !ok || txt != "[Book1.xlsx]Sheet1!A1+1" {
		t.Fatalf("reloaded external formula = %q (%v)", txt, ok)
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 6 {
		t.Fatalf("reloaded 3D A1 = %+v, want 6", v)
	}
	// Editing a sheet inside the span updates the recalculated formula.
	if err := wb2.SetValue(coord(feb, 0, 0), cell.NewNumber(20)); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 24 {
		t.Fatalf("updated 3D A1 = %+v, want 24", v)
	}
}
