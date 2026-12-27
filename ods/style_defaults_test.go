package ods

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func unzipEntry(t *testing.T, data []byte, name string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		out, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	t.Fatalf("zip entry %q not found", name)
	return nil
}

func TestODSColumnRowDefaultStylesRoundTrip(t *testing.T) {
	wb := engine.New()
	for r := uint32(0); r < 10; r++ {
		if err := wb.SetValue(cell.MakeCoord(0, r, 0), cell.NewNumber(float64(r))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := wb.SetColumnStyle(0, 1, 1, engine.CellStyleSpec{Bold: true, FillColor: "#FFEE00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetRowStyle(0, 2, 2, engine.CellStyleSpec{Italic: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 2, 1), engine.CellStyleSpec{Underline: true}); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	content := string(unzipEntry(t, data, "content.xml"))
	if !strings.Contains(content, `table:default-cell-style-name="`) {
		t.Fatalf("content.xml missing default-cell-style-name:\n%s", content)
	}
	back, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	colIdx, colSpec, ok := back.ColumnStyle(0, 1)
	if !ok || colIdx == 0 || !colSpec.Bold || colSpec.FillColor != "#FFEE00" {
		t.Fatalf("reloaded ColumnStyle = %d %+v ok=%v", colIdx, colSpec, ok)
	}
	rowIdx, rowSpec, ok := back.RowStyle(0, 2)
	if !ok || rowIdx == 0 || !rowSpec.Italic {
		t.Fatalf("reloaded RowStyle = %d %+v ok=%v", rowIdx, rowSpec, ok)
	}
	if got, ok := back.StyleSpecAt(cell.MakeCoord(0, 5, 1)); !ok || !got.Bold || got.Italic {
		t.Fatalf("B6 resolved style = %+v ok=%v, want column bold", got, ok)
	}
	if got, ok := back.StyleSpecAt(cell.MakeCoord(0, 2, 1)); !ok || got.Bold || got.Italic || !got.Underline {
		t.Fatalf("B3 override style = %+v ok=%v, want underline only", got, ok)
	}
	if got, ok := back.StyleSpecAt(cell.MakeCoord(0, 2, 2)); !ok || !got.Italic {
		t.Fatalf("C3 resolved style = %+v ok=%v, want row italic", got, ok)
	}

	// Save/open again keeps the defaults.
	data2, err := Marshal(back)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	if _, spec, ok := again.ColumnStyle(0, 1); !ok || !spec.Bold {
		t.Fatalf("second round-trip column style = %+v ok=%v", spec, ok)
	}
	if _, spec, ok := again.RowStyle(0, 2); !ok || !spec.Italic {
		t.Fatalf("second round-trip row style = %+v ok=%v", spec, ok)
	}
}
