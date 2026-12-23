package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestDataTableXMLRoundTrip(t *testing.T) {
	wb := engine.New()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	at := func(row, col uint32) cell.Coord { return cell.MakeCoord(0, row, col) }
	must(wb.SetValue(at(0, 0), cell.NewNumber(2)))  // A1 row input
	must(wb.SetValue(at(0, 1), cell.NewNumber(3)))  // B1 col input
	must(wb.SetFormula(at(2, 2), "=A1*10+B1"))      // C3 corner
	must(wb.SetValue(at(2, 3), cell.NewNumber(10))) // D3 row margin
	must(wb.SetValue(at(2, 4), cell.NewNumber(20))) // E3 row margin
	must(wb.SetValue(at(3, 2), cell.NewNumber(1)))  // C4 col margin
	must(wb.SetValue(at(4, 2), cell.NewNumber(2)))  // C5 col margin
	must(wb.SetArrayFormula(at(3, 3), "=TABLE(A1,B1)", 2, 2))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, out)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	if !strings.Contains(sheet, `<f t="dataTable" ref="D4:E5" dt2D="1" dtr="1" r1="A1" r2="B1"/>`) {
		t.Fatalf("sheet1.xml missing dataTable formula:\n%s", sheet)
	}
	if !strings.Contains(sheet, `<c r="C3"><f>A1*10+B1</f><v>23</v></c>`) {
		t.Fatalf("sheet1.xml missing corner formula:\n%s", sheet)
	}

	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	tables := reloaded.DataTables()
	if len(tables) != 1 {
		t.Fatalf("reloaded DataTables = %+v", tables)
	}
	dt := tables[0]
	if dt.Formula != at(2, 2) || dt.R1 != 3 || dt.C1 != 3 || dt.R2 != 4 || dt.C2 != 4 ||
		!dt.HasRowInput || dt.RowInput != at(0, 0) || !dt.HasColInput || dt.ColInput != at(0, 1) {
		t.Fatalf("reloaded data table = %+v", dt)
	}
	// Cached body values survive even before recalculation.
	if v := reloaded.Get(at(3, 3)); v.Type != cell.TypeNumber || v.Num != 101 {
		t.Fatalf("cached D4 = %+v, want 101", v)
	}
	must(wb.SetValue(at(2, 3), cell.NewNumber(30))) // D3 row margin
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	out2, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	final, err := Read(bytes.NewReader(out2), int64(len(out2)))
	if err != nil {
		t.Fatal(err)
	}
	if v := final.Get(at(3, 3)); v.Type != cell.TypeNumber || v.Num != 301 {
		t.Fatalf("recalculated D4 after round-trip = %+v, want 301", v)
	}
}

func TestDataTableCachedBodyRefreshLoadAndFormulaText(t *testing.T) {
	wb := engine.New()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	at := func(row, col uint32) cell.Coord { return cell.MakeCoord(0, row, col) }
	must(wb.SetValue(at(0, 0), cell.NewNumber(2)))  // A1 row input
	must(wb.SetValue(at(0, 1), cell.NewNumber(3)))  // B1 col input
	must(wb.SetFormula(at(2, 2), "=A1*10+B1"))      // C3 corner
	must(wb.SetValue(at(2, 3), cell.NewNumber(10))) // D3 row margin
	must(wb.SetValue(at(2, 4), cell.NewNumber(20))) // E3 row margin
	must(wb.SetValue(at(3, 2), cell.NewNumber(1)))  // C4 col margin
	must(wb.SetValue(at(4, 2), cell.NewNumber(2)))  // C5 col margin
	must(wb.SetArrayFormula(at(3, 3), "=TABLE(A1,B1)", 2, 2))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if txt, ok := wb.FormulaText(at(2, 2)); !ok || txt != "=A1*10+B1" {
		t.Fatalf("corner FormulaText = %q ok=%v, want =A1*10+B1", txt, ok)
	}
	body := []cell.Coord{at(3, 3), at(3, 4), at(4, 3), at(4, 4)}
	for _, c := range body {
		if txt, ok := wb.FormulaText(c); ok || txt != "" {
			t.Fatalf("table body FormulaText(%v) = %q ok=%v, want not exposed", c, txt, ok)
		}
	}
	snap := wb.PublishSnapshot()
	if _, ok := snap.FormulaText(at(3, 3)); ok {
		t.Fatal("snapshot exposed data-table formula text")
	}
	if _, ok := snap.R1C1FormulaText(at(3, 3)); ok {
		t.Fatal("snapshot R1C1 exposed data-table formula text")
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, out)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	staleSheet := strings.Replace(sheet, `<c r="D3"><v>10</v></c>`, `<c r="D3"><v>30</v></c>`, 1)
	if staleSheet == sheet {
		t.Fatalf("sheet1.xml missing D3 cached margin:\n%s", sheet)
	}
	parts["xl/worksheets/sheet1.xml"] = []byte(staleSheet)

	// Manual load keeps every cached body value until an explicit refresh.
	manualRaw := buildZip(t, parts)
	manual, err := Read(bytes.NewReader(manualRaw), int64(len(manualRaw)))
	if err != nil {
		t.Fatal(err)
	}
	wantBody := func(tag string, wb *engine.Workbook, vals [4]float64) {
		t.Helper()
		for i, c := range body {
			if v := wb.Get(c); v.Type != cell.TypeNumber || v.Num != vals[i] {
				t.Fatalf("%s body[%d] = %+v, want %v", tag, i, v, vals[i])
			}
			if txt, ok := wb.FormulaText(c); ok || txt != "" {
				t.Fatalf("%s body FormulaText(%v) = %q ok=%v, want not exposed", tag, c, txt, ok)
			}
		}
	}
	wantBody("manual cached", manual, [4]float64{101, 201, 102, 202})
	if _, err := manual.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantBody("manual refresh", manual, [4]float64{301, 201, 302, 202})

	// CalcAuto recalculates the loaded table body from the margin values on load.
	autoParts := make(map[string][]byte, len(parts))
	for k, v := range parts {
		autoParts[k] = v
	}
	wbXML := string(autoParts["xl/workbook.xml"])
	autoXML := strings.Replace(wbXML, `calcMode="manual"`, `calcMode="auto"`, 1)
	if autoXML == wbXML {
		t.Fatalf("workbook.xml missing manual calcMode:\n%s", wbXML)
	}
	autoParts["xl/workbook.xml"] = []byte(autoXML)
	autoRaw := buildZip(t, autoParts)
	auto, err := Read(bytes.NewReader(autoRaw), int64(len(autoRaw)))
	if err != nil {
		t.Fatal(err)
	}
	if auto.CalcMode() != engine.CalcAuto {
		t.Fatalf("auto load CalcMode = %v, want CalcAuto", auto.CalcMode())
	}
	wantBody("auto load", auto, [4]float64{301, 201, 302, 202})
}

func TestDataTableXMLOneDimensionalRoundTrip(t *testing.T) {
	wb := engine.New()
	at := func(row, col uint32) cell.Coord { return cell.MakeCoord(0, row, col) }
	if err := wb.SetValue(at(0, 0), cell.NewNumber(2)); err != nil { // A1
		t.Fatal(err)
	}
	if err := wb.SetFormula(at(0, 3), "=A1*2"); err != nil { // D1 corner
		t.Fatal(err)
	}
	for i, v := range []float64{1, 2} {
		if err := wb.SetValue(at(1+uint32(i), 2), cell.NewNumber(v)); err != nil { // C2:C3
			t.Fatal(err)
		}
	}
	if err := wb.SetArrayFormula(at(1, 3), "=TABLE(,A1)", 2, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, out)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	if !strings.Contains(sheet, `<f t="dataTable" ref="D2:D3" r1="A1"/>`) {
		t.Fatalf("sheet1.xml missing 1D dataTable formula:\n%s", sheet)
	}
	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	tables := reloaded.DataTables()
	if len(tables) != 1 {
		t.Fatalf("reloaded DataTables = %+v", tables)
	}
	dt := tables[0]
	if dt.Formula != at(0, 3) || dt.HasRowInput || !dt.HasColInput || dt.ColInput != at(0, 0) {
		t.Fatalf("reloaded 1D data table = %+v", dt)
	}
	if v := reloaded.Get(at(1, 3)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Fatalf("cached D2 = %+v, want 2", v)
	}
}
