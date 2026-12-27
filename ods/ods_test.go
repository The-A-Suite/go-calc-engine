package ods

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func coord(sheet uint16, row, col uint32) cell.Coord {
	return cell.MakeCoord(sheet, row, col)
}

func setString(t *testing.T, wb *engine.Workbook, c cell.Coord, s string) {
	t.Helper()
	if err := wb.SetValue(c, cell.NewString(wb.Intern(s))); err != nil {
		t.Fatalf("SetValue(%v, %q): %v", c, s, err)
	}
}

func setNumber(t *testing.T, wb *engine.Workbook, c cell.Coord, n float64) {
	t.Helper()
	if err := wb.SetValue(c, cell.NewNumber(n)); err != nil {
		t.Fatalf("SetValue(%v, %v): %v", c, n, err)
	}
}

func wantString(t *testing.T, wb *engine.Workbook, c cell.Coord, want string) {
	t.Helper()
	v := wb.Get(c)
	if v.Type != cell.TypeString {
		t.Fatalf("cell %+v type = %v (%+v), want string %q", c, v.Type, v, want)
	}
	if got := wb.String(v.Handle); got != want {
		t.Fatalf("cell %+v = %q, want %q", c, got, want)
	}
}

func wantNumber(t *testing.T, wb *engine.Workbook, c cell.Coord, want float64) {
	t.Helper()
	v := wb.Get(c)
	if v.Type != cell.TypeNumber || math.Abs(v.Num-want) > 1e-9 {
		t.Fatalf("cell %+v = %+v, want number %v", c, v, want)
	}
}

func wantNumberApprox(t *testing.T, wb *engine.Workbook, c cell.Coord, want, tol float64) {
	t.Helper()
	v := wb.Get(c)
	if v.Type != cell.TypeNumber || math.Abs(v.Num-want) > tol {
		t.Fatalf("cell %+v = %+v, want number %v (±%v)", c, v, want, tol)
	}
}

func TestFormulaTranslation(t *testing.T) {
	toExcel := []struct {
		ods, excel string
	}{
		{"of:=SUM([.A1:.A3])", "SUM(A1:A3)"},
		{"of:=[.A1]+[.B1]", "A1+B1"},
		{`of:=IF([.A1]>0;[.B1];"a;b")`, `IF(A1>0,B1,"a;b")`},
		{"of:=SUM([$Sheet2.A1:.B2])", "SUM(Sheet2!A1:B2)"},
		{"of:=SUM([$Sheet2.A1:$Sheet2.B2])", "SUM(Sheet2!A1:B2)"},
		{"of:=SUM([$'My Sheet'.$A$1:$'My Sheet'.B2])", "SUM('My Sheet'!$A$1:B2)"},
		{"of:=COM.MICROSOFT.IFERROR([.A1];0)", "IFERROR(A1,0)"},
		{"of:={1;2|3;4}", "{1,2;3,4}"},
		{"oooc:=AVERAGE([.A1:.A2])", "AVERAGE(A1:A2)"},
		{"of:=[.A:.B]", "A:B"},
		{"of:=[.1:.3]", "1:3"},
	}
	for _, tc := range toExcel {
		got, err := openFormulaToExcel(tc.ods)
		if err != nil {
			t.Errorf("openFormulaToExcel(%q): %v", tc.ods, err)
			continue
		}
		if got != tc.excel {
			t.Errorf("openFormulaToExcel(%q) = %q, want %q", tc.ods, got, tc.excel)
		}
	}

	toODS := []struct {
		excel, ods string
	}{
		{"SUM(A1:A3)", "of:=SUM([.A1:.A3])"},
		{`IF(A1>0,B1,"a;b")`, `of:=IF([.A1]>0;[.B1];"a;b")`},
		{"SUM(Sheet2!A1:B2)", "of:=SUM([$Sheet2.A1:$Sheet2.B2])"},
		{"SUM('My Sheet'!$A$1:B2)", "of:=SUM([$'My Sheet'.$A$1:$'My Sheet'.B2])"},
		{"IFERROR(A1,0)", "of:=IFERROR([.A1];0)"},
		{"{1,2;3,4}", "of:={1;2|3;4}"},
		{"SUM(A:B)", "of:=SUM([.A:.B])"},
		{"SUM($A:$B)", "of:=SUM([.$A:.$B])"},
		{"SUM(1:3)", "of:=SUM([.1:.3])"},
		{"LOG10(A1)", "of:=LOG10([.A1])"},
	}
	for _, tc := range toODS {
		got, err := excelFormulaToOpenFormula(tc.excel)
		if err != nil {
			t.Errorf("excelFormulaToOpenFormula(%q): %v", tc.excel, err)
			continue
		}
		if got != tc.ods {
			t.Errorf("excelFormulaToOpenFormula(%q) = %q, want %q", tc.excel, got, tc.ods)
		}
	}

	if _, err := openFormulaToExcel("of:=[bogus]"); err == nil {
		t.Fatal("expected invalid ODS reference error")
	}
}

func TestNumberFormatMapping(t *testing.T) {
	formats := []string{
		"0", "0.00", "#,##0", "#,##0.00", "0%", "0.00%", "$#,##0.00",
		"yyyy-mm-dd", "yyyy-mm-dd hh:mm:ss", "hh:mm", "dd/mm/yyyy", "m/d/yyyy",
	}
	for _, f := range formats {
		dataXML, ok := excelFormatToODSDataStyle(f, "N1")
		if !ok {
			t.Errorf("excelFormatToODSDataStyle(%q) not representable", f)
			continue
		}
		var node xmlNode
		if err := xml.Unmarshal([]byte(dataXML), &node); err != nil {
			t.Errorf("unmarshal data style for %q: %v (%s)", f, err, dataXML)
			continue
		}
		if got := dataStyleNodeToExcel(&node); got != f {
			t.Errorf("round-trip format %q -> %q -> %q", f, dataXML, got)
		}
	}

	// A percentage style without explicit % text still reads as a percent format.
	var node xmlNode
	if err := xml.Unmarshal([]byte(`<number:percentage-style style:name="P1"><number:number number:decimal-places="0" number:min-integer-digits="1"/></number:percentage-style>`), &node); err != nil {
		t.Fatal(err)
	}
	if got := dataStyleNodeToExcel(&node); got != "0%" {
		t.Fatalf("percentage style = %q, want 0%%", got)
	}
}

func TestODSRoundTrip(t *testing.T) {
	wb := engine.New()
	// Sheet1
	setString(t, wb, coord(0, 0, 0), "hello")
	setNumber(t, wb, coord(0, 0, 1), 1.5)
	if err := wb.SetValue(coord(0, 0, 2), cell.NewBool(true)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(0, 0, 3), cell.NewBool(false)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(0, 0, 4), cell.NewError(cell.ErrDiv0)); err != nil {
		t.Fatal(err)
	}
	setString(t, wb, coord(0, 0, 5), "")
	setString(t, wb, coord(0, 1, 0), "a,b \"q\"\n line2")
	setNumber(t, wb, coord(0, 1, 1), -42.25)
	setString(t, wb, coord(0, 1, 2), "  padded  ")
	if err := wb.SetFormula(coord(0, 2, 0), "=SUM(B1:B2)"); err != nil {
		t.Fatal(err)
	}

	// Data sheet with merge, layout metadata, and styles.
	sheet2, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatal(err)
	}
	setString(t, wb, coord(sheet2, 0, 0), "other")
	setNumber(t, wb, coord(sheet2, 0, 1), 10)
	setString(t, wb, coord(sheet2, 0, 2), "merged")
	setNumber(t, wb, coord(sheet2, 1, 0), 1234.5)
	setNumber(t, wb, coord(sheet2, 1, 1), 45292) // 2024-01-01
	if err := wb.SetFormula(coord(0, 3, 0), "=Data!B1+1"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(coord(sheet2, 1, 0), engine.CellStyleSpec{
		NumberFormat: "#,##0.00",
		FontName:     "Liberation Sans",
		FontSize:     12,
		Bold:         true,
		Italic:       true,
		Underline:    true,
		FontColor:    "#FF0000",
		FillColor:    "#FFFF00",
		HAlign:       "center",
		VAlign:       "center",
		WrapText:     true,
		Borders: engine.CellBorders{
			Top: engine.BorderLine{Style: "thin", Color: "#000000"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(coord(sheet2, 1, 1), engine.CellStyleSpec{NumberFormat: "yyyy-mm-dd"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetMeta(sheet2, engine.SheetMeta{
		Merges:        []engine.MergeRange{{R1: 0, C1: 2, R2: 1, C2: 3}},
		ColWidths:     map[uint32]float64{1: 20},
		RowHeights:    map[uint32]float64{2: 30},
		HiddenRows:    map[uint32]bool{3: true},
		HiddenCols:    map[uint32]bool{4: true},
		FreezeRows:    1,
		FreezeCols:    1,
		HideGridLines: false,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, coord(0, 2, 0), -40.75)
	wantNumber(t, wb, coord(0, 3, 0), 11)

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	checkPackage(t, data)

	back, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	sheets := back.Sheets()
	if len(sheets) != 2 || sheets[0].Name != "Sheet1" || sheets[1].Name != "Data" {
		t.Fatalf("sheets = %+v", sheets)
	}
	wantString(t, back, coord(0, 0, 0), "hello")
	wantNumber(t, back, coord(0, 0, 1), 1.5)
	if v := back.Get(coord(0, 0, 2)); v.Type != cell.TypeBool || !v.Bool {
		t.Fatalf("C1 = %+v, want TRUE", v)
	}
	if v := back.Get(coord(0, 0, 3)); v.Type != cell.TypeBool || v.Bool {
		t.Fatalf("D1 = %+v, want FALSE", v)
	}
	if v := back.Get(coord(0, 0, 4)); v.Type != cell.TypeError || v.Err != cell.ErrDiv0 {
		t.Fatalf("E1 = %+v, want #DIV/0!", v)
	}
	wantString(t, back, coord(0, 0, 5), "")
	wantString(t, back, coord(0, 1, 0), "a,b \"q\"\n line2")
	wantNumber(t, back, coord(0, 1, 1), -42.25)
	wantString(t, back, coord(0, 1, 2), "  padded  ")

	wantString(t, back, coord(sheet2, 0, 0), "other")
	wantNumber(t, back, coord(sheet2, 0, 1), 10)
	wantString(t, back, coord(sheet2, 0, 2), "merged")
	wantNumber(t, back, coord(sheet2, 1, 0), 1234.5)
	wantNumber(t, back, coord(sheet2, 1, 1), 45292)

	if _, err := back.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, back, coord(0, 2, 0), -40.75)
	wantNumber(t, back, coord(0, 3, 0), 11)

	meta := back.SheetMeta(sheet2)
	if len(meta.Merges) != 1 || meta.Merges[0] != (engine.MergeRange{R1: 0, C1: 2, R2: 1, C2: 3}) {
		t.Fatalf("merges = %+v", meta.Merges)
	}
	if meta.FreezeRows != 1 || meta.FreezeCols != 1 {
		t.Fatalf("freeze = %d,%d, want 1,1", meta.FreezeRows, meta.FreezeCols)
	}
	if got := meta.ColWidths[1]; math.Abs(got-20) > 0.05 {
		t.Fatalf("ColWidths[1] = %v, want ~20", got)
	}
	if got := meta.RowHeights[2]; math.Abs(got-30) > 0.05 {
		t.Fatalf("RowHeights[2] = %v, want ~30", got)
	}
	if !meta.HiddenRows[3] || !meta.HiddenCols[4] {
		t.Fatalf("hidden rows/cols = %+v / %+v", meta.HiddenRows, meta.HiddenCols)
	}

	style, ok := back.StyleSpecAt(coord(sheet2, 1, 0))
	if !ok {
		t.Fatal("missing style at Data!A2")
	}
	if !style.Bold || !style.Italic || !style.Underline || style.FontName != "Liberation Sans" ||
		style.FontSize != 12 || style.FontColor != "#FF0000" || style.FillColor != "#FFFF00" ||
		style.HAlign != "center" || style.VAlign != "center" || !style.WrapText ||
		style.Borders.Top.Style != "thin" || style.NumberFormat != "#,##0.00" {
		t.Fatalf("reloaded style = %+v", style)
	}
	dateStyle, ok := back.StyleSpecAt(coord(sheet2, 1, 1))
	if !ok || dateStyle.NumberFormat != "yyyy-mm-dd" {
		t.Fatalf("date style = %+v, ok=%v", dateStyle, ok)
	}

	// Second round trip must stay stable.
	data2, err := Marshal(back)
	if err != nil {
		t.Fatalf("second Marshal: %v", err)
	}
	back2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatalf("second Read: %v", err)
	}
	wantString(t, back2, coord(0, 1, 0), "a,b \"q\"\n line2")
	if _, err := back2.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, back2, coord(0, 3, 0), 11)
}

func checkPackage(t *testing.T, data []byte) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	if len(zr.File) < 4 {
		t.Fatalf("package has %d entries, want at least 4", len(zr.File))
	}
	if zr.File[0].Name != "mimetype" || zr.File[0].Method != zip.Store {
		t.Fatalf("first entry = %+v, want stored mimetype", zr.File[0])
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	mime, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(mime) != odsMimeType {
		t.Fatalf("mimetype = %q, want %q", mime, odsMimeType)
	}
	names := make(map[string]bool)
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, want := range []string{"mimetype", "META-INF/manifest.xml", "content.xml", "styles.xml", "meta.xml"} {
		if !names[want] {
			t.Errorf("package missing %q", want)
		}
	}
}

func makeODSArchive(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const handcraftedContent = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content
 xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
 xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
 xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
 xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
 xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
 xmlns:number="urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0"
 xmlns:calcext="urn:org:documentfoundation:names:experimental:calc:xmlns:calcext:1.0"
 office:version="1.3">
<office:automatic-styles>
 <number:number-style style:name="N1"><number:number number:decimal-places="2" number:min-integer-digits="1" number:grouping="true"/></number:number-style>
 <style:style style:name="co1" style:family="table-column"><style:table-column-properties style:column-width="4.234cm"/></style:style>
 <style:style style:name="Base" style:family="table-cell"><style:text-properties fo:font-weight="bold" fo:color="#00ff00"/></style:style>
 <style:style style:name="Child" style:family="table-cell" style:parent-style-name="Base"><style:text-properties fo:font-style="italic"/></style:style>
 <style:style style:name="Num" style:family="table-cell" style:data-style-name="N1"/>
</office:automatic-styles>
<office:body><office:spreadsheet>
<table:table table:name="Main">
 <table:table-header-columns><table:table-column/></table:table-header-columns>
 <table:table-column table:style-name="co1"/>
 <table:table-header-rows>
  <table:table-row>
   <table:table-cell table:style-name="Child" office:value-type="string"><text:p>H</text:p></table:table-cell>
   <table:table-cell office:value-type="date" office:date-value="2024-01-01"/>
   <table:table-cell office:value-type="time" office:time-value="PT12H30M00S"/>
   <table:table-cell office:value-type="string" calcext:value-type="error"><text:p>#DIV/0!</text:p></table:table-cell>
   <table:table-cell office:value-type="string"><text:p>a<text:s text:c="2"/>b<text:tab/>c</text:p><text:p>second</text:p></table:table-cell>
   <table:table-cell table:style-name="Num" office:value-type="float" office:value="1234.5"><text:p>1,234.50</text:p></table:table-cell>
  </table:table-row>
 </table:table-header-rows>
 <table:table-row>
  <table:table-cell office:value-type="float" office:value="1"/>
  <table:table-cell office:value-type="float" office:value="2"/>
  <table:table-cell table:number-columns-spanned="2" table:number-rows-spanned="2" office:value-type="string"><text:p>merged</text:p></table:table-cell>
  <table:covered-table-cell/>
  <table:table-cell table:formula="of:=IF([$'Other Data'.A1]&gt;5;SUM([.A2:.B2]);0)" office:value-type="float" office:value="3"/>
 </table:table-row>
 <table:table-row>
  <table:table-cell table:number-columns-repeated="2"/>
  <table:covered-table-cell/>
  <table:covered-table-cell/>
 </table:table-row>
 <table:table-row>
  <table:table-cell table:number-columns-repeated="2"/>
  <table:table-cell office:value-type="float" office:value="7"/>
 </table:table-row>
 <table:table-row table:number-rows-repeated="3"><table:table-cell table:number-columns-repeated="3"/></table:table-row>
 <table:table-row>
  <table:table-cell table:number-columns-repeated="2"/>
  <table:table-cell office:value-type="float" office:value="9"/>
 </table:table-row>
</table:table>
<table:table table:name="Other Data">
 <table:table-column/>
 <table:table-row>
  <table:table-cell office:value-type="float" office:value="10"/>
  <table:table-cell office:value-type="date" office:date-value="2024-01-01T12:30:00"/>
  <table:table-cell office:value-type="percentage" office:value="0.25"/>
  <table:table-cell office:value-type="currency" office:currency="USD" office:value="12.5"/>
  <table:table-cell office:value-type="string" office:string-value="attr"><text:p>ignored</text:p></table:table-cell>
 </table:table-row>
</table:table>
</office:spreadsheet></office:body></office:document-content>`

const handcraftedStyles = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles
 xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
 xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
 xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
 xmlns:number="urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0"
 office:version="1.3"><office:styles/><office:automatic-styles/></office:document-styles>`

func TestReadHandcraftedODS(t *testing.T) {
	data := makeODSArchive(t, map[string]string{
		"mimetype":    odsMimeType,
		"content.xml": handcraftedContent,
		"styles.xml":  handcraftedStyles,
	})
	wb, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	sheets := wb.Sheets()
	if len(sheets) != 2 || sheets[0].Name != "Main" || sheets[1].Name != "Other Data" {
		t.Fatalf("sheets = %+v", sheets)
	}

	meta := wb.SheetMeta(0)
	if meta.FreezeRows != 1 || meta.FreezeCols != 1 {
		t.Fatalf("freeze = %d,%d, want 1,1", meta.FreezeRows, meta.FreezeCols)
	}
	if got := meta.ColWidths[1]; math.Abs(got-20) > 0.05 {
		t.Fatalf("ColWidths[1] = %v, want ~20", got)
	}
	if len(meta.Merges) != 1 || meta.Merges[0] != (engine.MergeRange{R1: 1, C1: 2, R2: 2, C2: 3}) {
		t.Fatalf("merges = %+v", meta.Merges)
	}

	wantString(t, wb, coord(0, 0, 0), "H")
	style, ok := wb.StyleSpecAt(coord(0, 0, 0))
	if !ok || !style.Bold || !style.Italic || style.FontColor != "#00FF00" {
		t.Fatalf("inherited style = %+v, ok=%v", style, ok)
	}
	wantNumber(t, wb, coord(0, 0, 1), 45292)
	wantNumberApprox(t, wb, coord(0, 0, 2), 12.5/24, 1e-9)
	if v := wb.Get(coord(0, 0, 3)); v.Type != cell.TypeError || v.Err != cell.ErrDiv0 {
		t.Fatalf("D1 = %+v, want #DIV/0!", v)
	}
	wantString(t, wb, coord(0, 0, 4), "a  b\tc\nsecond")
	wantNumber(t, wb, coord(0, 0, 5), 1234.5)
	numStyle, ok := wb.StyleSpecAt(coord(0, 0, 5))
	if !ok || numStyle.NumberFormat != "#,##0.00" {
		t.Fatalf("number style = %+v, ok=%v", numStyle, ok)
	}

	wantNumber(t, wb, coord(0, 1, 0), 1)
	wantNumber(t, wb, coord(0, 1, 1), 2)
	wantString(t, wb, coord(0, 1, 2), "merged")
	wantNumber(t, wb, coord(0, 3, 2), 7)
	wantNumber(t, wb, coord(0, 7, 2), 9)
	wantNumber(t, wb, coord(1, 0, 0), 10)
	wantNumberApprox(t, wb, coord(1, 0, 1), 45292+12.5/24, 1e-9)
	wantNumber(t, wb, coord(1, 0, 2), 0.25)
	wantNumber(t, wb, coord(1, 0, 3), 12.5)
	wantString(t, wb, coord(1, 0, 4), "attr")

	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, coord(0, 1, 4), 3)
}

func TestODSEdgeCases(t *testing.T) {
	if _, err := Marshal(nil); err == nil {
		t.Fatal("expected nil workbook error")
	}
	if _, err := Marshal(engine.NewBlank()); err == nil {
		t.Fatal("expected no-sheets error")
	}

	// Empty workbook with one empty sheet round-trips.
	wb := engine.New()
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	checkPackage(t, data)
	back, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if got := back.Sheets(); len(got) != 1 || got[0].Name != "Sheet1" {
		t.Fatalf("empty sheet round-trip = %+v", got)
	}

	// Hidden sheet visibility round-trips.
	wb2 := engine.New()
	if _, err := wb2.AddSheet("Hidden"); err != nil {
		t.Fatal(err)
	}
	setString(t, wb2, coord(1, 0, 0), "secret")
	if err := wb2.SetSheetVisibility(1, engine.SheetHidden); err != nil {
		t.Fatal(err)
	}
	data2, err := Marshal(wb2)
	if err != nil {
		t.Fatal(err)
	}
	back2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	sheets := back2.Sheets()
	if len(sheets) != 2 || sheets[1].Visibility != engine.SheetHidden {
		t.Fatalf("visibility round-trip = %+v", sheets)
	}
	wantString(t, back2, coord(1, 0, 0), "secret")

	// Save/Open through the filesystem.
	path := filepath.Join(t.TempDir(), "book.ods")
	if err := Save(wb2, path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		t.Fatalf("saved file stat = %v, %v", info, err)
	}
	opened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	wantString(t, opened, coord(1, 0, 0), "secret")

	// Invalid archive / missing content.xml.
	if _, err := Read(bytes.NewReader([]byte("not a zip")), 9); err == nil {
		t.Fatal("expected invalid archive error")
	}
	missing := makeODSArchive(t, map[string]string{"styles.xml": handcraftedStyles})
	if _, err := Read(bytes.NewReader(missing), int64(len(missing))); err == nil || !strings.Contains(err.Error(), "content.xml") {
		t.Fatalf("missing content.xml error = %v", err)
	}
}

// --- multi-format, features, and preservation tests ---

func roundTripNumberFormat(t *testing.T, format string) (string, string) {
	t.Helper()
	xmlOut, ok := excelFormatToODSStyles(format, "N1")
	if !ok {
		t.Fatalf("excelFormatToODSStyles(%q) not representable", format)
	}
	root := `<root xmlns:number="` + nsNumber + `" xmlns:style="` + nsStyle + `">` + xmlOut + `</root>`
	dec := xml.NewDecoder(strings.NewReader(root))
	reg := newStyleRegistry()
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("tokenize data styles: %v", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local == "root" {
			continue
		}
		var node xmlNode
		if err := dec.DecodeElement(&node, &start); err != nil {
			t.Fatalf("decode data style: %v", err)
		}
		if name := attrMap(node.Attrs)["name"]; name != "" {
			reg.addDataStyle(name, &node)
		}
	}
	return reg.resolveDataStyleFormat("N1"), xmlOut
}

func TestExtendedNumberFormats(t *testing.T) {
	formats := []string{
		`#,##0.00;-#,##0.00;"zero"`,
		`#,##0.00;-#,##0.00;"zero";"txt "@`,
		"# ?/?",
		"# ??/??",
		"# ?/8",
		"0.00E+00",
		"0.0E+0",
		"[h]:mm:ss",
		"[mm]:ss",
		"0.00##",
		"#,##0;(#,##0)",
		"$#,##0.00;($#,##0.00)",
	}
	for _, f := range formats {
		got, xmlOut := roundTripNumberFormat(t, f)
		if got != f {
			t.Errorf("multi-section round-trip %q -> %s -> %q", f, xmlOut, got)
		}
	}

	// Empty zero/hidden sections survive a three-section format.
	got, _ := roundTripNumberFormat(t, "0;-0;")
	if got != "0;-0;" {
		t.Errorf("empty zero section = %q", got)
	}

	// ODS scientific/fraction elements read without a write round-trip.
	sci := &xmlNode{Name: xml.Name{Local: "number-style"}, Children: []*xmlNode{
		{Name: xml.Name{Local: "scientific-number"}, Attrs: []xml.Attr{
			{Name: xml.Name{Local: "decimal-places"}, Value: "2"},
			{Name: xml.Name{Local: "min-decimal-places"}, Value: "2"},
			{Name: xml.Name{Local: "min-integer-digits"}, Value: "1"},
			{Name: xml.Name{Local: "min-exponent-digits"}, Value: "2"},
			{Name: xml.Name{Local: "forced-exponent-sign"}, Value: "true"},
		}},
	}}
	if got := dataStyleNodeToExcel(sci); got != "0.00E+00" {
		t.Errorf("scientific read = %q", got)
	}
	frac := &xmlNode{Name: xml.Name{Local: "number-style"}, Children: []*xmlNode{
		{Name: xml.Name{Local: "fraction"}, Attrs: []xml.Attr{
			{Name: xml.Name{Local: "min-integer-digits"}, Value: "0"},
			{Name: xml.Name{Local: "min-numerator-digits"}, Value: "1"},
			{Name: xml.Name{Local: "min-denominator-digits"}, Value: "2"},
		}},
	}}
	if got := dataStyleNodeToExcel(frac); got != "# ?/??" {
		t.Errorf("fraction read = %q", got)
	}
}

func TestFormulaTranslationExtended(t *testing.T) {
	toExcel := []struct{ ods, excel string }{
		{"of:=SUM([$Sheet2.A1:$Sheet3.A1])", "SUM(Sheet2:Sheet3!A1)"},
		{"of:=SUM([$Sheet2.A1:$Sheet3.B1])", "SUM(Sheet2:Sheet3!A1:B1)"},
		{"of:=SUM([$'Data Sheet'.A1:$'Sheet 3'.B2])", "SUM('Data Sheet:Sheet 3'!A1:B2)"},
		{"of:=['file:///tmp/Book2.xlsx'#$Data.A1]", "[Book2.xlsx]Data!A1"},
		{"of:=SUM(['file:///tmp/Book2.xlsx'#$Data.A1:.B2])", "SUM([Book2.xlsx]Data!A1:B2)"},
		{"of:=['file:///C:/dir/My%20Book.xlsx'#$'Data Sheet'.$A$1]", "'[My Book.xlsx]Data Sheet'!$A$1"},
	}
	for _, tc := range toExcel {
		got, err := openFormulaToExcel(tc.ods)
		if err != nil {
			t.Errorf("openFormulaToExcel(%q): %v", tc.ods, err)
			continue
		}
		if got != tc.excel {
			t.Errorf("openFormulaToExcel(%q) = %q, want %q", tc.ods, got, tc.excel)
		}
	}
	toODS := []struct{ excel, ods string }{
		{"SUM(Sheet2:Sheet3!A1)", "of:=SUM([$Sheet2.A1:$Sheet3.A1])"},
		{"SUM(Sheet2:Sheet3!A1:B1)", "of:=SUM([$Sheet2.A1:$Sheet3.B1])"},
		{"SUM('Data Sheet:Sheet 3'!A1:B2)", "of:=SUM([$'Data Sheet'.A1:$'Sheet 3'.B2])"},
		{"[Book2.xlsx]Data!A1", "of:=['file:///Book2.xlsx'#$Data.A1]"},
		{"SUM([Book2.xlsx]Data!A1:B2)", "of:=SUM(['file:///Book2.xlsx'#$Data.A1:.B2])"},
		{"'[Book2.xlsx]Data Sheet'!A1", "of:=['file:///Book2.xlsx'#$'Data Sheet'.A1]"},
	}
	for _, tc := range toODS {
		got, err := excelFormulaToOpenFormula(tc.excel)
		if err != nil {
			t.Errorf("excelFormulaToOpenFormula(%q): %v", tc.excel, err)
			continue
		}
		if got != tc.ods {
			t.Errorf("excelFormulaToOpenFormula(%q) = %q, want %q", tc.excel, got, tc.ods)
		}
	}
}

func TestODSValidationConditions(t *testing.T) {
	cases := []engine.DataValidation{
		{Type: engine.DataValidationList, Formula1: `"Red,Green,Blue"`},
		{Type: engine.DataValidationList, Formula1: "$A$2:$A$4"},
		{Type: engine.DataValidationWhole, Operator: engine.DataValidationBetween, Formula1: "1", Formula2: "10"},
		{Type: engine.DataValidationDecimal, Operator: engine.DataValidationGreaterThan, Formula1: "1.5"},
		{Type: engine.DataValidationDate, Operator: engine.DataValidationBetween, Formula1: "45292", Formula2: "45300"},
		{Type: engine.DataValidationTime, Operator: engine.DataValidationLessThan, Formula1: "0.5"},
		{Type: engine.DataValidationTextLength, Operator: engine.DataValidationLessThanOrEqual, Formula1: "5"},
		{Type: engine.DataValidationCustom, Formula1: "=F11>0"},
	}
	for _, dv := range cases {
		cond, err := odsValidationConditionString(dv)
		if err != nil {
			t.Errorf("odsValidationConditionString(%+v): %v", dv, err)
			continue
		}
		got, err := parseODSValidationCondition(cond)
		if err != nil {
			t.Errorf("parseODSValidationCondition(%q): %v", cond, err)
			continue
		}
		if got.Type != dv.Type || got.Operator != dv.Operator || got.Formula1 != dv.Formula1 || got.Formula2 != dv.Formula2 {
			t.Errorf("condition round-trip %+v -> %q -> %+v", dv, cond, got)
		}
	}
}

func TestODSRoundTripFeatures(t *testing.T) {
	wb := engine.New()
	setString(t, wb, coord(0, 0, 0), "Item")
	setString(t, wb, coord(0, 0, 1), "Qty")
	setString(t, wb, coord(0, 1, 0), "Pen")
	setNumber(t, wb, coord(0, 1, 1), 2)
	setString(t, wb, coord(0, 2, 0), "Book")
	setNumber(t, wb, coord(0, 2, 1), 5)
	if err := wb.SetTable(engine.Table{
		Name: "Sales", Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 1, HeaderRows: 1,
		Columns: []string{"Item", "Qty"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetComment(engine.Comment{Sheet: 0, Row: 0, Col: 0, Author: "Alice", Text: "Note line1\nline2"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetCellRichRuns(coord(0, 4, 2), []engine.RichTextRun{
		{Text: "Bold", Bold: true, Color: "#FF0000"},
		{Text: " plain"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(engine.DefinedName{Name: "MyRange", Sheet: -1, Formula: "Sheet1!$A$1:$B$3"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(engine.DefinedName{Name: "Rate", Sheet: -1, Formula: "Sheet1!$A$1*2"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(engine.DefinedName{Name: "LocalName", Sheet: 0, Formula: "Sheet1!$B$2"}); err != nil {
		t.Fatal(err)
	}
	listID, err := wb.SetDataValidation(engine.DataValidation{
		Sheet: 0, R1: 0, C1: 1, R2: 2, C2: 1,
		Type: engine.DataValidationList, Formula1: `"Red,Green,Blue"`,
		AllowBlank: true, ShowErrorMessage: true, ErrorTitle: "Color",
		ErrorMessage: "Pick a color", PromptTitle: "Choose", PromptMessage: "Red/Green/Blue",
		ShowInputMessage: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = listID
	if _, err := wb.SetDataValidation(engine.DataValidation{
		Sheet: 0, R1: 0, C1: 2, R2: 2, C2: 2,
		Type: engine.DataValidationWhole, Operator: engine.DataValidationBetween,
		Formula1: "1", Formula2: "10", ErrorStyle: engine.ValidationErrorWarning,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 1, R2: 2, C2: 1,
		Type: engine.ConditionalCellValue, Operator: engine.ConditionalGreaterThan,
		Formula1: "3", Style: engine.ConditionalFormatStyle{FillColor: "#FFFF00", Bold: true},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 2, R2: 2, C2: 2,
		Type: engine.ConditionalExpression, Formula1: "=C1>0",
		Style: engine.ConditionalFormatStyle{FontColor: "#112233", Italic: true},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 3, C2: 0,
		Type: engine.ConditionalColorScale, ColorScale: &engine.ColorScaleRule{
			MinType: "min", MinColor: "#FF0000",
			MidType: "percentile", MidValue: "50", MidColor: "#FFFF00",
			MaxType: "max", MaxColor: "#00FF00",
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 3, R2: 2, C2: 3,
		Type: engine.ConditionalFormatDataBar, DataBar: &engine.DataBarRule{
			MinType: "min", MaxType: "max", Color: "#0000FF", ShowValue: false,
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 4, R2: 2, C2: 4,
		Type: engine.ConditionalTop10, Rank: 3, Bottom: true,
		Style: engine.ConditionalFormatStyle{FillColor: "#FFCC00"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 1, C1: 1, R2: 2, C2: 2,
		Type: engine.ConditionalTextContains, Text: "East",
		Style: engine.ConditionalFormatStyle{Bold: true},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 5, R2: 2, C2: 5,
		Type: engine.ConditionalAboveAverage, BelowAverage: true,
		Style: engine.ConditionalFormatStyle{Italic: true},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 6, R2: 2, C2: 6,
		Type: engine.ConditionalIconSet,
		IconSet: &engine.IconSetRule{
			IconSet: "3TrafficLights1", ShowValue: false, Reverse: true, Percent: true,
			Thresholds: []engine.IconThreshold{
				{Type: "percent", Value: "0"},
				{Type: "percent", Value: "33"},
				{Type: "percent", Value: "67"},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 7, R2: 2, C2: 7,
		Type: engine.ConditionalTimePeriod, TimePeriod: "lastMonth",
		Style: engine.ConditionalFormatStyle{FillColor: "#FFCCCC", Bold: true},
	}); err != nil {
		t.Fatal(err)
	}
	opts := engine.DefaultSheetProtectionOptions()
	opts.FormatCells = false
	opts.SelectLockedCells = true
	if err := wb.SetSheetProtectionOptions(0, &opts); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetProtectionPassword(0, "secret"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetProtected(0, true); err != nil {
		t.Fatal(err)
	}
	formats := []string{"#,##0.00", `#,##0.00;-#,##0.00;"zero"`, "# ?/?", "0.00E+00", "[h]:mm:ss", "0.00##"}
	for i, f := range formats {
		c := coord(0, uint32(6+i), 0)
		if _, err := wb.SetCellStyleSpec(c, engine.CellStyleSpec{NumberFormat: f}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := wb.SetCellStyleSpec(coord(0, 13, 0), engine.CellStyleSpec{Unlocked: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(coord(0, 13, 1), engine.CellStyleSpec{Hidden: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(coord(0, 13, 2), engine.CellStyleSpec{Unlocked: true, Hidden: true}); err != nil {
		t.Fatal(err)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	back, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	comments := back.Comments()
	if len(comments) != 1 || comments[0].Author != "Alice" || comments[0].Text != "Note line1\nline2" {
		t.Fatalf("comments = %+v", comments)
	}
	runs := back.CellRichRuns(coord(0, 4, 2))
	if len(runs) != 2 || runs[0].Text != "Bold" || !runs[0].Bold || runs[0].Color != "#FF0000" || runs[1].Text != " plain" {
		t.Fatalf("rich runs = %+v", runs)
	}
	names := back.Names()
	if len(names) != 3 {
		t.Fatalf("names = %+v", names)
	}
	byName := map[string]engine.DefinedName{}
	for _, n := range names {
		byName[n.Name] = n
	}
	if n := byName["MYRANGE"]; n.Sheet != -1 || n.Formula != "Sheet1!$A$1:$B$3" {
		t.Fatalf("MyRange = %+v (all=%+v)", n, names)
	}
	if n := byName["RATE"]; n.Sheet != -1 || n.Formula != "Sheet1!$A$1*2" {
		t.Fatalf("Rate = %+v", n)
	}
	if n := byName["LOCALNAME"]; n.Sheet != 0 || n.Formula != "Sheet1!$B$2" {
		t.Fatalf("LocalName = %+v", n)
	}
	tables := back.Tables()
	if len(tables) != 1 || tables[0].Name != "Sales" || tables[0].Sheet != 0 ||
		tables[0].R1 != 0 || tables[0].C1 != 0 || tables[0].R2 != 2 || tables[0].C2 != 1 ||
		tables[0].HeaderRows != 1 || len(tables[0].Columns) != 2 ||
		tables[0].Columns[0] != "Item" || tables[0].Columns[1] != "Qty" {
		t.Fatalf("tables = %+v", tables)
	}
	dvs := back.DataValidations()
	if len(dvs) != 2 {
		t.Fatalf("validations = %+v", dvs)
	}
	byDVType := map[engine.DataValidationType]engine.DataValidation{}
	for _, dv := range dvs {
		byDVType[dv.Type] = dv
	}
	list := byDVType[engine.DataValidationList]
	if list.Formula1 != `"Red,Green,Blue"` || !list.AllowBlank || !list.ShowInputMessage ||
		!list.ShowErrorMessage || list.PromptTitle != "Choose" || list.PromptMessage != "Red/Green/Blue" ||
		list.ErrorTitle != "Color" || list.ErrorMessage != "Pick a color" ||
		list.R1 != 0 || list.C1 != 1 || list.R2 != 2 || list.C2 != 1 {
		t.Fatalf("list validation = %+v", list)
	}
	whole := byDVType[engine.DataValidationWhole]
	if whole.Operator != engine.DataValidationBetween || whole.Formula1 != "1" || whole.Formula2 != "10" ||
		whole.ErrorStyle != engine.ValidationErrorWarning || whole.R1 != 0 || whole.C1 != 2 || whole.R2 != 2 || whole.C2 != 2 {
		t.Fatalf("whole validation = %+v", whole)
	}
	cfs := back.ConditionalFormats()
	if len(cfs) != 9 {
		t.Fatalf("conditional formats (%d) = %+v", len(cfs), cfs)
	}
	byCFType := map[engine.ConditionalFormatType]engine.ConditionalFormat{}
	for _, cf := range cfs {
		byCFType[cf.Type] = cf
	}
	if cf := byCFType[engine.ConditionalCellValue]; cf.Operator != engine.ConditionalGreaterThan ||
		cf.Formula1 != "3" || cf.Style.FillColor != "#FFFF00" || !cf.Style.Bold ||
		cf.R1 != 0 || cf.C1 != 1 || cf.R2 != 2 || cf.C2 != 1 {
		t.Fatalf("cellValue cf = %+v", cf)
	}
	if cf := byCFType[engine.ConditionalExpression]; cf.Formula1 != "=C1>0" ||
		cf.Style.FontColor != "#112233" || !cf.Style.Italic {
		t.Fatalf("expression cf = %+v", cf)
	}
	if cf := byCFType[engine.ConditionalColorScale]; cf.ColorScale == nil ||
		cf.ColorScale.MinColor != "#FF0000" || cf.ColorScale.MidColor != "#FFFF00" ||
		cf.ColorScale.MidType != "percentile" || cf.ColorScale.MidValue != "50" ||
		cf.ColorScale.MaxColor != "#00FF00" {
		t.Fatalf("colorScale cf = %+v", cf)
	}
	if cf := byCFType[engine.ConditionalFormatDataBar]; cf.DataBar == nil ||
		cf.DataBar.Color != "#0000FF" || cf.DataBar.ShowValue || cf.DataBar.MinType != "min" || cf.DataBar.MaxType != "max" {
		t.Fatalf("dataBar cf = %+v", cf)
	}
	if cf := byCFType[engine.ConditionalTop10]; cf.Rank != 3 || !cf.Bottom || cf.Style.FillColor != "#FFCC00" {
		t.Fatalf("top10 cf = %+v", cf)
	}
	if cf := byCFType[engine.ConditionalTextContains]; cf.Text != "East" || !cf.Style.Bold ||
		cf.R1 != 1 || cf.C1 != 1 || cf.R2 != 2 || cf.C2 != 2 {
		t.Fatalf("containsText cf = %+v", cf)
	}
	if cf := byCFType[engine.ConditionalAboveAverage]; !cf.BelowAverage || !cf.Style.Italic {
		t.Fatalf("aboveAverage cf = %+v", cf)
	}
	if cf := byCFType[engine.ConditionalIconSet]; cf.IconSet == nil ||
		cf.IconSet.IconSet != "3TrafficLights1" || cf.IconSet.ShowValue || !cf.IconSet.Reverse ||
		!cf.IconSet.Percent || len(cf.IconSet.Thresholds) != 3 ||
		cf.IconSet.Thresholds[1].Type != "percent" || cf.IconSet.Thresholds[1].Value != "33" ||
		cf.R1 != 0 || cf.C1 != 6 || cf.R2 != 2 || cf.C2 != 6 {
		t.Fatalf("iconSet cf = %+v / %+v", cf, cf.IconSet)
	}
	if cf := byCFType[engine.ConditionalTimePeriod]; cf.TimePeriod != "lastMonth" ||
		cf.Style.FillColor != "#FFCCCC" || !cf.Style.Bold ||
		cf.R1 != 0 || cf.C1 != 7 || cf.R2 != 2 || cf.C2 != 7 {
		t.Fatalf("timePeriod cf = %+v", cf)
	}
	if !back.SheetProtected(0) {
		t.Fatal("sheet protection not preserved")
	}
	gotOpts := back.SheetProtectionOptions(0)
	if gotOpts == nil || gotOpts.FormatCells != opts.FormatCells || gotOpts.SelectLockedCells != opts.SelectLockedCells ||
		gotOpts.InsertRows != opts.InsertRows || gotOpts.Sort != opts.Sort {
		t.Fatalf("protection options = %+v, want %+v", gotOpts, opts)
	}
	if rawKey := back.PackageExtras().ODS.ProtectionKeys[0]; rawKey.Key == "" || !strings.Contains(rawKey.Digest, "legacy-hash-excel") {
		t.Fatalf("protection key not preserved: %+v", rawKey)
	}
	for i, f := range formats {
		spec, ok := back.StyleSpecAt(coord(0, uint32(6+i), 0))
		if !ok || spec.NumberFormat != f {
			t.Errorf("format %q round-trip = %+v (ok=%v)", f, spec, ok)
		}
	}
	if spec, ok := back.StyleSpecAt(coord(0, 13, 0)); !ok || !spec.Unlocked || spec.Hidden {
		t.Errorf("unlocked cell style = %+v (ok=%v)", spec, ok)
	}
	if spec, ok := back.StyleSpecAt(coord(0, 13, 1)); !ok || spec.Unlocked || !spec.Hidden {
		t.Errorf("hidden-formula cell style = %+v (ok=%v)", spec, ok)
	}
	if spec, ok := back.StyleSpecAt(coord(0, 13, 2)); !ok || !spec.Unlocked || !spec.Hidden {
		t.Errorf("unlocked hidden cell style = %+v (ok=%v)", spec, ok)
	}
	if _, err := back.Calculate(); err != nil {
		t.Fatal(err)
	}
	// Second round-trip stays stable.
	data2, err := Marshal(back)
	if err != nil {
		t.Fatalf("second Marshal: %v", err)
	}
	back2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatalf("second Read: %v", err)
	}
	if len(back2.Comments()) != 1 || len(back2.Names()) != 3 || len(back2.Tables()) != 1 ||
		len(back2.DataValidations()) != 2 || len(back2.ConditionalFormats()) != 9 || !back2.SheetProtected(0) {
		t.Fatalf("second round-trip lost features: comments=%d names=%d tables=%d dv=%d cf=%d protected=%v",
			len(back2.Comments()), len(back2.Names()), len(back2.Tables()),
			len(back2.DataValidations()), len(back2.ConditionalFormats()), back2.SheetProtected(0))
	}
}

func TestODSWorkbookProtectionRoundTrip(t *testing.T) {
	wb := engine.New()
	setString(t, wb, coord(0, 0, 0), "Locked")
	wb.SetWorkbookProtectionOptions(true, true, false)
	wb.SetWorkbookStructurePassword("secret")

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	var content []byte
	for _, f := range zr.File {
		if f.Name != "content.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open content.xml: %v", err)
		}
		content, err = io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read content.xml: %v", err)
		}
	}
	if !bytes.Contains(content, []byte(`xmlns:gce="`+nsGce+`"`)) {
		t.Fatalf("content.xml missing gce namespace declaration:\n%s", content)
	}
	if n := bytes.Count(content, []byte("<gce:workbook-protection")); n != 1 {
		t.Fatalf("content.xml has %d gce:workbook-protection elements, want 1", n)
	}

	back, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	structure, windows, revision := back.WorkbookProtectionOptions()
	if !structure || !windows || revision {
		t.Fatalf("protection options = (%v, %v, %v), want (true, true, false)", structure, windows, revision)
	}
	gotHash := back.WorkbookStructureHash()
	if gotHash.Password == "" || gotHash != wb.WorkbookStructureHash() {
		t.Fatalf("structure hash = %+v, want %+v", gotHash, wb.WorkbookStructureHash())
	}
	if !back.VerifyWorkbookStructurePassword("secret") || back.VerifyWorkbookStructurePassword("wrong") {
		t.Fatal("workbook structure password verification failed after round-trip")
	}

	// Modern hash fields round-trip as well.
	wb2 := engine.New()
	wb2.SetWorkbookProtectionOptions(false, false, true)
	modern := engine.PasswordHash{
		AlgorithmName: "SHA-512",
		HashValue:     "aGFzaA==",
		SaltValue:     "c2FsdA==",
		SpinCount:     100000,
	}
	wb2.SetWorkbookStructureHash(modern)
	data2, err := Marshal(wb2)
	if err != nil {
		t.Fatalf("Marshal modern: %v", err)
	}
	back2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatalf("Read modern: %v", err)
	}
	if structure, windows, revision := back2.WorkbookProtectionOptions(); structure || windows || !revision {
		t.Fatalf("modern protection options = (%v, %v, %v), want (false, false, true)", structure, windows, revision)
	}
	if got := back2.WorkbookStructureHash(); got != modern {
		t.Fatalf("modern structure hash = %+v, want %+v", got, modern)
	}

	// Second round-trip stays stable.
	data3, err := Marshal(back2)
	if err != nil {
		t.Fatalf("second Marshal: %v", err)
	}
	back3, err := Read(bytes.NewReader(data3), int64(len(data3)))
	if err != nil {
		t.Fatalf("second Read: %v", err)
	}
	if got := back3.WorkbookStructureHash(); got != modern {
		t.Fatalf("second round-trip structure hash = %+v, want %+v", got, modern)
	}
}

func TestODSStructuredReferences(t *testing.T) {
	wb := engine.New()
	setString(t, wb, coord(0, 0, 0), "Item")
	setString(t, wb, coord(0, 0, 1), "Qty")
	setString(t, wb, coord(0, 1, 0), "Pen")
	setNumber(t, wb, coord(0, 1, 1), 2)
	setString(t, wb, coord(0, 2, 0), "Book")
	setNumber(t, wb, coord(0, 2, 1), 5)
	if err := wb.SetTable(engine.Table{
		Name: "Sales", Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 1, HeaderRows: 1,
		Columns: []string{"Item", "Qty"},
	}); err != nil {
		t.Fatal(err)
	}
	coordD1 := coord(0, 0, 3)
	snap := wb.PublishSnapshot()
	cases := []struct {
		src  string
		at   cell.Coord
		want string
	}{
		{"SUM(Sales[Qty])", coordD1, "SUM($B$2:$B$3)"},
		{"Sales[[#Headers],[Qty]]", coordD1, "$B$1"},
		{"Sales[[#All],[Item]:[Qty]]", coordD1, "$A$1:$B$3"},
		{"Sales[@Qty]", coord(0, 1, 3), "$B$2"},
		{"[@Qty]", coord(0, 2, 0), "$B$3"},
	}
	for _, tc := range cases {
		got, err := resolveStructuredReferences(tc.src, snap, 0, tc.at)
		if err != nil {
			t.Errorf("resolveStructuredReferences(%q): %v", tc.src, err)
			continue
		}
		if got != tc.want {
			t.Errorf("resolveStructuredReferences(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}
	if _, err := resolveStructuredReferences("SUM(Sales[Nope])", snap, 0, coordD1); err == nil {
		t.Error("expected unknown column error")
	}

	if err := wb.SetFormula(coordD1, "=SUM(Sales[Qty])"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	f, ok := back.FormulaText(coordD1)
	if !ok || f != "SUM($B$2:$B$3)" {
		t.Fatalf("round-trip structured formula = %q (ok=%v)", f, ok)
	}
	if _, err := back.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, back, coordD1, 7)
	if tbls := back.Tables(); len(tbls) != 1 || tbls[0].Name != "Sales" {
		t.Fatalf("table after round-trip = %+v", tbls)
	}
}

func TestODSRawPreservation(t *testing.T) {
	content := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content
 xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
 xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
 xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
 xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
 xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
 xmlns:xlink="http://www.w3.org/1999/xlink"
 xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
 xmlns:form="urn:oasis:names:tc:opendocument:xmlns:form:1.0"
 xmlns:loext="urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0"
 office:version="1.3">
<office:automatic-styles>
 <style:style style:name="gr1" style:family="graphic">
  <style:graphic-properties draw:fill="solid" draw:fill-color="#ffff00"/>
 </style:style>
</office:automatic-styles>
<office:body><office:spreadsheet>
 <table:table table:name="Sheet1">
  <office:forms form:automatic-focus="false" form:apply-design-mode="false"/>
  <table:table-column/>
  <table:table-row>
   <table:table-cell office:value-type="string"><text:p>Hi</text:p>
    <draw:frame draw:style-name="gr1" svg:width="5in" svg:height="2in"><draw:object xlink:href="./Object 1"/></draw:frame>
   </table:table-cell>
  </table:table-row>
 </table:table>
 <table:data-pilot-tables>
  <table:data-pilot-table table:name="P1" table:target-range-address="Sheet1.A4:Sheet1.B6"/>
 </table:data-pilot-tables>
</office:spreadsheet></office:body></office:document-content>`
	styles := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
 xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
 xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
 office:version="1.3"><office:styles>
 <style:style style:name="Note" style:family="graphic"><style:graphic-properties draw:fill="solid"/></style:style>
</office:styles></office:document-styles>`
	manifest := `<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.3">
 <manifest:file-entry manifest:full-path="/" manifest:version="1.3" manifest:media-type="application/vnd.oasis.opendocument.spreadsheet"/>
 <manifest:file-entry manifest:full-path="Object 1/" manifest:media-type="application/vnd.oasis.opendocument.chart"/>
 <manifest:file-entry manifest:full-path="Object 1/content.xml" manifest:media-type="text/xml"/>
</manifest:manifest>`
	part := []byte(`<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"><chart/></office:document-content>`)
	data := makeODSArchive(t, map[string]string{
		"mimetype":              odsMimeType,
		"META-INF/manifest.xml": manifest,
		"content.xml":           content,
		"styles.xml":            styles,
		"Object 1/content.xml":  string(part),
	})
	wb, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	raw := wb.PackageExtras().ODS
	if string(raw.Parts["Object 1/content.xml"]) != string(part) {
		t.Fatalf("preserved parts = %v", raw.Parts)
	}
	if len(raw.Styles) == 0 || len(raw.SheetElements[0]) == 0 || len(raw.CellElements) == 0 || len(raw.SpreadsheetElements) == 0 {
		t.Fatalf("raw extras missing: styles=%d sheet=%d cell=%d spreadsheet=%d",
			len(raw.Styles), len(raw.SheetElements[0]), len(raw.CellElements), len(raw.SpreadsheetElements))
	}
	wantString(t, wb, coord(0, 0, 0), "Hi")

	out, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		entries[f.Name] = string(b)
	}
	if entries["Object 1/content.xml"] != string(part) {
		t.Fatalf("output missing preserved part; entries=%v", entries)
	}
	if !strings.Contains(entries["META-INF/manifest.xml"], `manifest:full-path="Object 1/"`) ||
		!strings.Contains(entries["META-INF/manifest.xml"], `application/vnd.oasis.opendocument.chart`) {
		t.Fatalf("output manifest missing preserved entries:\n%s", entries["META-INF/manifest.xml"])
	}
	if !strings.Contains(entries["styles.xml"], `style:name="Note"`) ||
		!strings.Contains(entries["styles.xml"], `style:name="gr1"`) {
		t.Fatalf("output styles missing preserved styles:\n%s", entries["styles.xml"])
	}
	if !strings.Contains(entries["content.xml"], `draw:frame`) ||
		!strings.Contains(entries["content.xml"], `table:data-pilot-tables`) ||
		!strings.Contains(entries["content.xml"], `office:forms`) {
		t.Fatalf("output content missing raw elements:\n%s", entries["content.xml"])
	}

	back, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatalf("re-read: %v", err)
	}
	raw2 := back.PackageExtras().ODS
	if len(raw2.Parts) == 0 || len(raw2.CellElements) == 0 || len(raw2.SpreadsheetElements) == 0 ||
		len(raw2.SheetElements[0]) == 0 {
		t.Fatalf("re-read raw extras missing: %+v", raw2)
	}
}
