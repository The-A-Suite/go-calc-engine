package xls

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func rowRecXF(row, heightTwips, xf uint16, hidden, unsynced bool) []byte {
	d := make([]byte, 16)
	put16(d, 0, row)
	put16(d, 6, heightTwips)
	var flags byte
	if hidden {
		flags |= 0x20
	}
	if unsynced {
		flags |= 0x40
	}
	d[12] = flags
	d[13] = 1 // reserved3 MUST be 1
	put16(d, 14, xf)
	return recBytes(recRow, d)
}

func colInfoRecXF(first, last, width256, xf uint16) []byte {
	d := make([]byte, 12)
	put16(d, 0, first)
	put16(d, 2, last)
	put16(d, 4, width256)
	put16(d, 6, xf)
	d[8] = 0x02 // fUserSet
	return recBytes(recColInfo, d)
}

func TestColumnRowDefaultStylesImport(t *testing.T) {
	spec := xlSpec{
		formats: map[uint16]string{164: "yyyy-mm-dd"},
		sheets: []xlSheetSpec{{
			name: "Sheet1",
			records: [][]byte{
				colInfoRecXF(0, 0, 5120, 2),
				rowRecXF(1, 0, 4, false, false),
				numberRec(0, 0, 1, 10),    // A1: column default XF 2 (bold/fill)
				numberRec(1, 0, 3, 45292), // A2: explicit XF 3 date overrides row/column
				numberRec(1, 1, 1, 0.5),   // B2: row default XF 4 (percent)
			},
		}},
	}
	wb := readXLS(t, buildXLSBytes(t, spec))
	colIdx, colSpec, ok := wb.ColumnStyle(0, 0)
	if !ok || colIdx == 0 || !colSpec.Bold || colSpec.FillColor != "#FFFF00" {
		t.Fatalf("ColumnStyle = %d %+v ok=%v", colIdx, colSpec, ok)
	}
	rowIdx, rowSpec, ok := wb.RowStyle(0, 1)
	if !ok || rowIdx == 0 || rowSpec.NumberFormat != "0%" || rowSpec.HAlign != "right" {
		t.Fatalf("RowStyle = %d %+v ok=%v", rowIdx, rowSpec, ok)
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 5, 0)); !ok || !got.Bold {
		t.Fatalf("A6 resolved style = %+v ok=%v, want column default", got, ok)
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 1, 0)); !ok || got.NumberFormat != "yyyy-mm-dd" || got.Bold {
		t.Fatalf("A2 resolved style = %+v ok=%v, want explicit date style", got, ok)
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 1, 1)); !ok || got.NumberFormat != "0%" {
		t.Fatalf("B2 resolved style = %+v ok=%v, want row percent style", got, ok)
	}
	if got, ok := wb.PublishSnapshot().StyleSpecAt(cell.MakeCoord(0, 5, 0)); !ok || !got.Bold {
		t.Fatalf("snapshot A6 resolved style = %+v ok=%v", got, ok)
	}
}
