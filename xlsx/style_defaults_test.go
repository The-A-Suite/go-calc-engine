package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestColumnRowDefaultStylesXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	for r := uint32(0); r < 200; r++ {
		if err := wb.SetValue(coord(0, r, 0), cell.NewNumber(float64(r))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := wb.SetColumnStyle(0, 0, 0, engine.CellStyleSpec{Bold: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetRowStyle(0, 2, 2, engine.CellStyleSpec{Italic: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(coord(0, 2, 0), engine.CellStyleSpec{Underline: true}); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	sheetXML := string(unzipAll(t, data)["xl/worksheets/sheet1.xml"])
	if !strings.Contains(sheetXML, `<col min="1" max="1"`) || !strings.Contains(sheetXML, `style="`) {
		t.Fatalf("worksheet.xml missing column style:\n%s", sheetXML)
	}
	if !strings.Contains(sheetXML, `s="`) || !strings.Contains(sheetXML, `customFormat="1"`) {
		t.Fatalf("worksheet.xml missing row style:\n%s", sheetXML)
	}
	// Only the explicit override cell carries a per-cell style; the column
	// default must not be materialised onto the 200 value cells.
	if strings.Contains(sheetXML, `<c r="A1" s=`) {
		t.Fatalf("column default materialised onto A1:\n%s", sheetXML)
	}
	if !strings.Contains(sheetXML, `<c r="A3" s=`) {
		t.Fatalf("explicit cell override missing on A3:\n%s", sheetXML)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	colIdx, colSpec, ok := reloaded.ColumnStyle(0, 0)
	if !ok || colIdx == 0 || !colSpec.Bold {
		t.Fatalf("reloaded ColumnStyle = %d %+v ok=%v", colIdx, colSpec, ok)
	}
	rowIdx, rowSpec, ok := reloaded.RowStyle(0, 2)
	if !ok || rowIdx == 0 || !rowSpec.Italic {
		t.Fatalf("reloaded RowStyle = %d %+v ok=%v", rowIdx, rowSpec, ok)
	}
	if got, ok := reloaded.StyleSpecAt(coord(0, 4, 0)); !ok || !got.Bold || got.Italic {
		t.Fatalf("A5 resolved style = %+v ok=%v, want column bold", got, ok)
	}
	if got, ok := reloaded.StyleSpecAt(coord(0, 2, 0)); !ok || got.Bold || got.Italic || !got.Underline {
		t.Fatalf("A3 override style = %+v ok=%v, want underline only", got, ok)
	}
	if got, ok := reloaded.StyleSpecAt(coord(0, 2, 1)); !ok || got.Bold || !got.Italic {
		t.Fatalf("B3 resolved style = %+v ok=%v, want row italic", got, ok)
	}
	snap := reloaded.PublishSnapshot()
	if len(snap.CellStyles) != 1 {
		t.Fatalf("reloaded CellStyles = %d entries, want only the explicit override", len(snap.CellStyles))
	}
	if len(snap.ColStyles[0]) != 1 || len(snap.RowStyles[0]) != 1 {
		t.Fatalf("reloaded defaults cols=%+v rows=%+v", snap.ColStyles[0], snap.RowStyles[0])
	}

	// Second round-trip is stable.
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	if idx, spec, ok := again.ColumnStyle(0, 0); !ok || idx != colIdx || spec.Bold != true {
		t.Fatalf("second round-trip ColumnStyle = %d %+v ok=%v", idx, spec, ok)
	}
	if idx, spec, ok := again.RowStyle(0, 2); !ok || idx != rowIdx || spec.Italic != true {
		t.Fatalf("second round-trip RowStyle = %d %+v ok=%v", idx, spec, ok)
	}
}

func TestColumnDefaultStylesKeepFileSmall(t *testing.T) {
	wb := engine.New()
	// A whole-column style on a sheet with 50K populated rows should save a
	// small worksheet: the default lives in <cols>, not in 50K cell entries.
	for r := uint32(0); r < 50_000; r++ {
		if err := wb.SetValue(coord(0, r, 0), cell.NewNumber(float64(r))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := wb.SetColumnStyle(0, 0, 0, engine.CellStyleSpec{Bold: true}); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	sheetXML := string(unzipAll(t, data)["xl/worksheets/sheet1.xml"])
	if strings.Contains(sheetXML, `<c r="A2" s=`) {
		t.Fatal("column default was materialised into cell entries")
	}
	if strings.Count(sheetXML, ` s="`) != 0 {
		t.Fatalf("worksheet has per-cell style attributes:\n%s", sheetXML[:min(len(sheetXML), 400)])
	}
	if len(data) > 512<<10 {
		t.Fatalf("xlsx unexpectedly large with column default: %d bytes", len(data))
	}
}
