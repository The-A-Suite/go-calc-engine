package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func minimalWorkbookParts(sheetXML string, extra map[string][]byte) map[string][]byte {
	parts := map[string][]byte{
		"[Content_Types].xml": []byte(xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`</Types>`),
		"_rels/.rels": []byte(xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
			`</Relationships>`),
		"xl/workbook.xml": []byte(xmlHeader + `<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>`),
		"xl/_rels/workbook.xml.rels": []byte(xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
			`</Relationships>`),
		"xl/styles.xml":            []byte(stylesXML),
		"xl/worksheets/sheet1.xml": []byte(sheetXML),
	}
	for k, v := range extra {
		parts[k] = v
	}
	return parts
}

func TestUnsupportedFormulaPreservedRoundTrip(t *testing.T) {
	sheet := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
		`<row r="1"><c r="A1"><f>UNKNOWNFUNC("http://example.com")</f><v>42</v></c></row>` +
		`</sheetData></worksheet>`
	raw := buildZip(t, minimalWorkbookParts(sheet, nil))
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(cell.MakeCoord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 42 {
		t.Fatalf("A1 cached value = %+v, want 42", v)
	}
	if txt, ok := wb.FormulaText(cell.MakeCoord(0, 0, 0)); !ok || txt != `UNKNOWNFUNC("http://example.com")` {
		t.Fatalf("A1 formula = %q, %v", txt, ok)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(cell.MakeCoord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 42 {
		t.Fatalf("A1 after calc = %+v, want cached 42", v)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, out)
	outSheet := string(parts["xl/worksheets/sheet1.xml"])
	if !strings.Contains(outSheet, `<f>UNKNOWNFUNC(&#34;http://example.com&#34;)</f>`) {
		t.Fatalf("opaque formula not written: %s", outSheet)
	}
	if !strings.Contains(outSheet, `<v>42</v>`) {
		t.Fatalf("cached value not written: %s", outSheet)
	}
	wb2, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	if txt, ok := wb2.FormulaText(cell.MakeCoord(0, 0, 0)); !ok || txt != `UNKNOWNFUNC("http://example.com")` {
		t.Fatalf("reloaded formula = %q, %v", txt, ok)
	}
	if v := wb2.Get(cell.MakeCoord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 42 {
		t.Fatalf("reloaded cached value = %+v", v)
	}

	// Editing the cell clears the preserved formula.
	if err := wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(99)); err != nil {
		t.Fatal(err)
	}
	out, err = Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outSheet = string(unzipAll(t, out)["xl/worksheets/sheet1.xml"])
	if strings.Contains(outSheet, "<f>") {
		t.Fatalf("formula remained after SetValue: %s", outSheet)
	}

	// Unsupported array formulas stay opaque: cached values survive recalculation
	// and save as plain formulas without a t="array" footprint.
	arraySheet := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
		`<row r="1"><c r="A1"><f t="array" ref="A1:B2">UNKNOWNFUNC(1)</f><v>42</v></c></row>` +
		`</sheetData></worksheet>`
	arrayRaw := buildZip(t, minimalWorkbookParts(arraySheet, nil))
	arrayWB, err := Read(bytes.NewReader(arrayRaw), int64(len(arrayRaw)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := arrayWB.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := arrayWB.Get(cell.MakeCoord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 42 {
		t.Fatalf("unsupported array cached value = %+v, want 42", v)
	}
	arrayOut, err := Marshal(arrayWB)
	if err != nil {
		t.Fatal(err)
	}
	arraySheetOut := string(unzipAll(t, arrayOut)["xl/worksheets/sheet1.xml"])
	if strings.Contains(arraySheetOut, `t="array"`) {
		t.Fatalf("unsupported array kept t=\"array\" footprint: %s", arraySheetOut)
	}
	if !strings.Contains(arraySheetOut, `<f>UNKNOWNFUNC(1)</f>`) || !strings.Contains(arraySheetOut, `<v>42</v>`) {
		t.Fatalf("unsupported array round-trip unexpected: %s", arraySheetOut)
	}
}

func TestRichTextStringsRoundTrip(t *testing.T) {
	sst := xmlHeader + `<sst xmlns="` + nsSpreadsheetML + `" count="2" uniqueCount="2">` +
		`<si><t>plain shared</t></si>` +
		`<si><r><rPr><b/></rPr><t>Bold</t></r><r><t xml:space="preserve"> tail</t></r></si>` +
		`</sst>`
	sheet := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
		`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c>` +
		`<c r="C1" t="inlineStr"><is><r><rPr><i/></rPr><t>Italic</t></r></is></c></row>` +
		`</sheetData></worksheet>`
	raw := buildZip(t, minimalWorkbookParts(sheet, map[string][]byte{
		"xl/sharedStrings.xml": []byte(sst),
	}))
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	getStr := func(c cell.Coord) string {
		v := wb.Get(c)
		if v.Type != cell.TypeString {
			t.Fatalf("cell %v = %+v, want string", c, v)
		}
		return wb.String(v.Handle)
	}
	if got := getStr(cell.MakeCoord(0, 0, 0)); got != "plain shared" {
		t.Fatalf("A1 = %q", got)
	}
	if got := getStr(cell.MakeCoord(0, 0, 1)); got != "Bold tail" {
		t.Fatalf("B1 = %q", got)
	}
	if got := getStr(cell.MakeCoord(0, 0, 2)); got != "Italic" {
		t.Fatalf("C1 = %q", got)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outSheet := string(unzipAll(t, out)["xl/worksheets/sheet1.xml"])
	for _, want := range []string{
		`<is><r><rPr><b/></rPr><t>Bold</t></r><r><t xml:space="preserve"> tail</t></r></is>`,
		`<is><r><rPr><i/></rPr><t>Italic</t></r></is>`,
	} {
		if !strings.Contains(outSheet, want) {
			t.Fatalf("rich text not preserved (%s): %s", want, outSheet)
		}
	}
	wb2, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	if v := wb2.Get(cell.MakeCoord(0, 0, 1)); v.Type != cell.TypeString || wb2.String(v.Handle) != "Bold tail" {
		t.Fatalf("reloaded rich text = %+v %q", v, wb2.String(v.Handle))
	}

	// Overwriting a rich cell clears the run formatting on save.
	if err := wb.SetValue(cell.MakeCoord(0, 0, 1), cell.NewString(wb.Intern("changed"))); err != nil {
		t.Fatal(err)
	}
	out, err = Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outSheet = string(unzipAll(t, out)["xl/worksheets/sheet1.xml"])
	if strings.Contains(outSheet, "<rPr><b/>") {
		t.Fatalf("cleared rich formatting still present: %s", outSheet)
	}
	if !strings.Contains(outSheet, "changed") {
		t.Fatalf("changed text missing: %s", outSheet)
	}
}

func TestTableXMLPreservedAndPatched(t *testing.T) {
	table := xmlHeader + `<table xmlns="` + nsSpreadsheetML + `" id="1" name="Orders" displayName="Orders" ` +
		`ref="A1:B4" headerRowCount="1" totalsRowCount="1">` +
		`<autoFilter ref="A1:B3"/>` +
		`<tableColumns count="2">` +
		`<tableColumn id="1" name="Qty"><calculatedColumnFormula>Orders[@Qty]*2</calculatedColumnFormula></tableColumn>` +
		`<tableColumn id="2" name="Price"/>` +
		`</tableColumns>` +
		`<tableStyleInfo name="TableStyleMedium2" showRowStripes="1"/>` +
		`</table>`
	sheet := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `"><sheetData>` +
		`<row r="1"><c r="A1" t="str"><v>Qty</v></c><c r="B1" t="str"><v>Price</v></c></row>` +
		`<row r="2"><c r="A2"><v>1</v></c><c r="B2"><v>10</v></c></row>` +
		`<row r="3"><c r="A3"><v>2</v></c><c r="B3"><v>20</v></c></row>` +
		`<row r="4"><c r="A4"><v>100</v></c><c r="B4"><v>200</v></c></row>` +
		`</sheetData><tableParts count="1"><tablePart r:id="rId1"/></tableParts></worksheet>`
	sheetRels := xmlHeader + `<Relationships xmlns="` + nsPkgRels + `">` +
		`<Relationship Id="rId1" Type="` + nsRelationships + `/table" Target="../tables/table1.xml"/>` +
		`</Relationships>`
	ct := xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
		`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
		`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
		`<Override PartName="/xl/tables/table1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.table+xml"/>` +
		`</Types>`
	parts := minimalWorkbookParts(sheet, map[string][]byte{
		"xl/worksheets/_rels/sheet1.xml.rels": []byte(sheetRels),
		"xl/tables/table1.xml":                []byte(table),
		"[Content_Types].xml":                 []byte(ct),
	})
	raw := buildZip(t, parts)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outTable := string(unzipAll(t, out)["xl/tables/table1.xml"])
	for _, want := range []string{
		`name="Orders"`, `displayName="Orders"`, `ref="A1:B4"`,
		`<calculatedColumnFormula>Orders[@Qty]*2</calculatedColumnFormula>`,
		`<tableStyleInfo name="TableStyleMedium2" showRowStripes="1"/>`,
	} {
		if !strings.Contains(outTable, want) {
			t.Fatalf("table XML missing %q: %s", want, outTable)
		}
	}

	// Structural edits patch the table range while preserving the rest.
	if err := wb.InsertRows(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	out, err = Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outTable = string(unzipAll(t, out)["xl/tables/table1.xml"])
	if !strings.Contains(outTable, `ref="A2:B5"`) {
		t.Fatalf("patched table ref missing: %s", outTable)
	}
	if !strings.Contains(outTable, `<tableStyleInfo name="TableStyleMedium2" showRowStripes="1"/>`) {
		t.Fatalf("table style lost after structural edit: %s", outTable)
	}

	// Changing the column model falls back to generated table XML.
	tbl, _ := wb.Table("Orders")
	tbl.Columns = []string{"Qty", "Cost"}
	tbl.CalculatedColumns = nil
	if err := wb.SetTable(tbl); err != nil {
		t.Fatal(err)
	}
	out, err = Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outTable = string(unzipAll(t, out)["xl/tables/table1.xml"])
	if !strings.Contains(outTable, `name="Cost"`) || strings.Contains(outTable, "calculatedColumnFormula") {
		t.Fatalf("generated table XML = %s", outTable)
	}
	wb2, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := wb2.Table("Orders")
	if !ok || len(got.Columns) != 2 || got.Columns[1] != "Cost" {
		t.Fatalf("reloaded table = %+v, %v", got, ok)
	}
}
