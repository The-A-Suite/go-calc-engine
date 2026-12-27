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
