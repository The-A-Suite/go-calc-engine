package xlsx

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestUX5StreamingLargeWorksheet(t *testing.T) {
	const rows = 3000
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>`)
	for r := 1; r <= rows; r++ {
		if r%2 == 0 {
			// Rows without r attributes exercise implicit row numbering.
			fmt.Fprintf(&b, `<row><c r="A%d"><v>%d</v></c><c r="B%d" t="inlineStr"><is><t>r%d</t></is></c></row>`, r, r, r, r)
		} else {
			fmt.Fprintf(&b, `<row r="%d" ht="18" customHeight="1"><c r="A%d"><v>%d</v></c></row>`, r, r, r)
		}
	}
	b.WriteString(`</sheetData></worksheet>`)

	raw := buildZip(t, minimalWorkbookParts(b.String(), nil))
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	for _, r := range []uint32{1, 2, 1500, rows} {
		if v := wb.Get(coord(0, r-1, 0)); v.Type != cell.TypeNumber || v.Num != float64(r) {
			t.Fatalf("A%d = %+v, want %d", r, v, r)
		}
	}
	if v := wb.Get(coord(0, rows-3, 1)); v.Type != cell.TypeString || wb.String(v.Handle) != fmt.Sprintf("r%d", rows-2) {
		t.Fatalf("B%d = %+v, want inline string", rows-2, v)
	}
	if h, ok := wb.RowHeight(0, 0); !ok || h != 18 {
		t.Fatalf("row 1 height = (%v,%v), want (18,true)", h, ok)
	}
}

func TestStreamSheetReaderPreservesRootAttrsAndUnknownChildren(t *testing.T) {
	data := []byte(`<?xml version="1.0" encoding="UTF-8"?><!-- leading --><worksheet xmlns="` + nsSpreadsheetML + `" xmlns:x14ac="http://schemas.microsoft.com/office/spreadsheetml/2009/9/ac" mc:Ignorable="x14ac"><sheetFormatPr defaultRowHeight="15" x14ac:dyDescent="0.25"/><extLst><ext uri="{1}"><nested a="1"/></ext></extLst><sheetData><row r="1"><c r="A1"><v>7</v></c></row></sheetData><ignored/></worksheet>`)
	preserve := &sheetPreserve{handled: handledSheetChildNames}
	var cells []xmlCell
	err := streamSheetReader(bytes.NewReader(data), false, sheetEvents{
		cell: func(c xmlCell) { cells = append(cells, c) },
	}, preserve)
	if err != nil {
		t.Fatalf("streamSheetReader: %v", err)
	}
	if got, want := preserve.rootAttrs, extractRootAttrs(data); !reflect.DeepEqual(got, want) {
		t.Fatalf("root attrs = %#v, want %#v", got, want)
	}
	gotChildren := make([]rawXMLChild, len(preserve.unknown))
	copy(gotChildren, preserve.unknown)
	wantChildren := extractUnknownChildren(data, handledSheetChildNames)
	if !reflect.DeepEqual(gotChildren, wantChildren) {
		t.Fatalf("unknown children = %#v, want %#v", gotChildren, wantChildren)
	}
	if len(cells) != 1 || cells[0].R != "A1" || cells[0].V != "7" {
		t.Fatalf("streamed cells = %+v", cells)
	}
}

func TestUX5SharedFormulaWriteCompression(t *testing.T) {
	wb := engine.New()
	const n = 25
	for i := 0; i < n; i++ {
		if err := wb.SetValue(coord(0, uint32(i), 0), cell.NewNumber(float64(i+1))); err != nil {
			t.Fatalf("SetValue A%d: %v", i+1, err)
		}
	}
	for i := 0; i < 14; i++ {
		if err := wb.SetValue(coord(0, 4, uint32(i)), cell.NewNumber(float64(i+1))); err != nil {
			t.Fatalf("SetValue row 5 col %d: %v", i, err)
		}
	}
	// Vertical block in column C.
	for i := 0; i < n; i++ {
		row := i + 1
		f := fmt.Sprintf("=SUM($A$1:A%d)+SUM($A$1:A%d)*0.5+A%d", row, row, row)
		if err := wb.SetFormula(coord(0, uint32(i), 2), f); err != nil {
			t.Fatalf("vertical SetFormula %d: %v", i, err)
		}
	}
	// Horizontal block in row 31 across columns A..K.
	for c := 0; c < 11; c++ {
		col := cell.ColumnName(uint32(c))
		f := fmt.Sprintf("=SUM(%s$5:%s$5)+%s$5*2+SUM(%s$5:%s$5)*3", col, col, col, col, col)
		if err := wb.SetFormula(coord(0, 30, uint32(c)), f); err != nil {
			t.Fatalf("horizontal SetFormula %d: %v", c, err)
		}
	}
	mustCalc(t, wb)

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	sheet := string(unzipAll(t, data)["xl/worksheets/sheet1.xml"])
	if got := strings.Count(sheet, `<f t="shared"`); got != 36 {
		t.Fatalf("shared formula tags = %d, want 36\n%s", got, sheet)
	}
	if !strings.Contains(sheet, `ref="C1:C25"`) {
		t.Fatalf("missing vertical shared ref: %s", sheet)
	}
	if !strings.Contains(sheet, `ref="A31:K31"`) {
		t.Fatalf("missing horizontal shared ref: %s", sheet)
	}
	if !strings.Contains(sheet, "SUM($A$1:A1)") {
		t.Fatalf("vertical master text missing: %s", sheet)
	}
	if strings.Contains(sheet, "SUM($A$1:A2)") {
		t.Fatalf("slave formula text was not compressed: %s", sheet)
	}

	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	wantC3 := "SUM($A$1:A3)+SUM($A$1:A3)*0.5+A3"
	if got, ok := wb2.FormulaText(coord(0, 2, 2)); !ok || got != wantC3 {
		t.Fatalf("C3 formula = (%q,%v), want %q", got, ok, wantC3)
	}
	wantE31 := "SUM(E$5:E$5)+E$5*2+SUM(E$5:E$5)*3"
	if got, ok := wb2.FormulaText(coord(0, 30, 4)); !ok || got != wantE31 {
		t.Fatalf("E31 formula = (%q,%v), want %q", got, ok, wantE31)
	}
	mustCalc(t, wb2)
	for _, c := range []cell.Coord{
		coord(0, 0, 2), coord(0, 11, 2), coord(0, 24, 2),
		coord(0, 30, 0), coord(0, 30, 10),
	} {
		v1, v2 := wb.Get(c), wb2.Get(c)
		if v1.Type != cell.TypeNumber || v2.Type != cell.TypeNumber || math.Abs(v1.Num-v2.Num) > 1e-9 {
			t.Fatalf("coord %v values %+v vs %+v", c, v1, v2)
		}
	}
}

func TestUX5SharedFormula2DBlockCompression(t *testing.T) {
	wb := engine.New()
	for r := 0; r < 8; r++ {
		if err := wb.SetValue(coord(0, uint32(r), 0), cell.NewNumber(float64(r+1))); err != nil {
			t.Fatal(err)
		}
	}
	for c := uint32(3); c <= 7; c++ {
		if err := wb.SetValue(coord(0, 0, c), cell.NewNumber(float64(c))); err != nil {
			t.Fatal(err)
		}
	}
	for r := uint32(1); r <= 6; r++ {
		for c := uint32(3); c <= 7; c++ {
			col := cell.ColumnName(c)
			f := fmt.Sprintf("=SUM($A%d:$A%d)+%s$1*2+$A%d*3", r+1, r+1, col, r+1)
			if err := wb.SetFormula(coord(0, r, c), f); err != nil {
				t.Fatalf("SetFormula %s%d = %q: %v", col, r+1, f, err)
			}
		}
	}
	mustCalc(t, wb)

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	sheet := string(unzipAll(t, data)["xl/worksheets/sheet1.xml"])
	if got := strings.Count(sheet, `<f t="shared"`); got != 30 {
		t.Fatalf("shared formula tags = %d, want 30\n%s", got, sheet)
	}
	if !strings.Contains(sheet, `ref="D2:H7"`) {
		t.Fatalf("missing 2-D shared ref: %s", sheet)
	}
	if !strings.Contains(sheet, "SUM($A2:$A2)+D$1*2+$A2*3") {
		t.Fatalf("missing 2-D master formula text: %s", sheet)
	}
	if strings.Contains(sheet, "SUM($A5:$A5)+G$1*2+$A5*3") {
		t.Fatalf("2-D slave formula text was not compressed: %s", sheet)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	for _, c := range []cell.Coord{
		coord(0, 1, 3), coord(0, 1, 7),
		coord(0, 4, 5), coord(0, 6, 3), coord(0, 6, 7),
	} {
		txt, ok := reloaded.FormulaText(c)
		if !ok {
			t.Fatalf("missing reloaded formula at %v", c)
		}
		want := fmt.Sprintf("SUM($A%d:$A%d)+%s$1*2+$A%d*3", c.Row()+1, c.Row()+1, cell.ColumnName(c.Col()), c.Row()+1)
		if txt != want {
			t.Fatalf("reloaded %v formula = %q, want %q", c, txt, want)
		}
	}
	mustCalc(t, reloaded)
	for _, c := range []cell.Coord{
		coord(0, 1, 3), coord(0, 1, 7),
		coord(0, 4, 5), coord(0, 6, 3), coord(0, 6, 7),
	} {
		v1, v2 := wb.Get(c), reloaded.Get(c)
		if v1.Type != cell.TypeNumber || v2.Type != cell.TypeNumber || math.Abs(v1.Num-v2.Num) > 1e-9 {
			t.Fatalf("coord %v values %+v vs %+v", c, v1, v2)
		}
	}
}

func TestUX5ShortFormulasNotShared(t *testing.T) {
	wb := engine.New()
	for i := 0; i < 3; i++ {
		if err := wb.SetValue(coord(0, uint32(i), 0), cell.NewNumber(float64(i+1))); err != nil {
			t.Fatal(err)
		}
		if err := wb.SetFormula(coord(0, uint32(i), 1), fmt.Sprintf("=A%d+1", i+1)); err != nil {
			t.Fatal(err)
		}
	}
	mustCalc(t, wb)
	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	sheet := string(unzipAll(t, data)["xl/worksheets/sheet1.xml"])
	if strings.Contains(sheet, `t="shared"`) {
		t.Fatalf("short formulas should not be compressed: %s", sheet)
	}
}

func TestUX5OOXMLTextRoundTripEdge(t *testing.T) {
	cases := []string{
		"plain",
		"_x0041_",
		"_X0041",
		"___X0000\x130",
		"a\tb\x01\x1f",
		"\x00\x01_x005F_x0041_",
	}
	for _, in := range cases {
		if got := decodeOOXMLText(encodeOOXMLText(in)); got != in {
			t.Errorf("round trip %q: got %q", in, got)
		}
	}
}

func TestUX5StreamingMalformedXML(t *testing.T) {
	sheet := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
		`<row r="1"><c r="A1"><v>1</v></row></sheetData></worksheet>`
	raw := buildZip(t, minimalWorkbookParts(sheet, nil))
	if _, err := Read(bytes.NewReader(raw), int64(len(raw))); err == nil {
		t.Fatal("expected error for malformed worksheet XML")
	}
}
