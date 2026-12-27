package xlsx

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func buildZip(t *testing.T, parts map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func unzipAll(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = b
	}
	return out
}

func TestPackagePassthroughAndOOXMLText(t *testing.T) {
	vbaBytes := []byte{0xd0, 0xcf, 0x11, 0xe0, 0x00, 0x01}
	parts := map[string][]byte{
		"[Content_Types].xml": []byte(xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Default Extension="bin" ContentType="application/vnd.ms-office.vbaProject"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`<Override PartName="/xl/comments1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.comments+xml"/>` +
			`<Override PartName="/xl/drawings/drawing1.xml" ContentType="application/vnd.openxmlformats-officedocument.drawing+xml"/>` +
			`<Override PartName="/xl/charts/chart1.xml" ContentType="application/vnd.openxmlformats-officedocument.drawingml.chart+xml"/>` +
			`<Override PartName="/xl/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>` +
			`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
			`<Override PartName="/xl/calcChain.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.calcChain+xml"/>` +
			`</Types>`),
		"_rels/.rels": []byte(xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
			`</Relationships>`),
		"docProps/core.xml": []byte(`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties"><cp:title>Keep Me</cp:title></cp:coreProperties>`),
		"xl/workbook.xml": []byte(xmlHeader + `<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets>` +
			`<calcPr calcId="191029"/>` +
			`<extLst><ext uri="{11111111-1111-1111-1111-111111111111}"><customKeep/></ext></extLst>` +
			`</workbook>`),
		"xl/_rels/workbook.xml.rels": []byte(xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
			`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>` +
			`<Relationship Id="rId4" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/calcChain" Target="calcChain.xml"/>` +
			`</Relationships>`),
		"xl/styles.xml":       []byte(stylesXML),
		"xl/theme/theme1.xml": []byte(`<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Theme1"/>`),
		"xl/calcChain.xml":    []byte(xmlHeader + `<calcChain/>`),
		"xl/worksheets/sheet1.xml": []byte(xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheetData>` +
			`<row r="1">` +
			`<c r="A1" t="inlineStr"><is><t xml:space="preserve">  sp  </t></is></c>` +
			`<c r="B1"><f>1+1</f><v>2</v></c>` +
			`</row>` +
			`<row r="2">` +
			`<c r="A2" t="inlineStr"><is><t>line_x000D_break _x005F_x0041_</t></is></c>` +
			`<c r="B2" t="str"><f>A1</f><v>  sp  </v></c>` +
			`</row>` +
			`</sheetData>` +
			`<conditionalFormatting sqref="A1:A2"><cfRule type="cellIs" dxfId="0" priority="1" operator="greaterThan"><formula>0</formula></cfRule></conditionalFormatting>` +
			`<hyperlinks><hyperlink ref="A1" r:id="rId1"/></hyperlinks>` +
			`<drawing r:id="rId2"/>` +
			`<extLst><ext uri="{22222222-2222-2222-2222-222222222222}"><sheetKeep/></ext></extLst>` +
			`</worksheet>`),
		"xl/worksheets/_rels/sheet1.xml.rels": []byte(xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com" TargetMode="External"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/>` +
			`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments" Target="../comments1.xml"/>` +
			`</Relationships>`),
		"xl/drawings/drawing1.xml": []byte(`<xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing"/>`),
		"xl/comments1.xml":         []byte(`<comments xmlns="` + nsSpreadsheetML + `"/>`),
		"xl/charts/chart1.xml":     []byte(`<chartSpace xmlns="http://schemas.openxmlformats.org/drawingml/2006/chart"/>`),
		"xl/vbaProject.bin":        vbaBytes,
	}
	raw := buildZip(t, parts)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	checkString := func(c cell.Coord, want string) {
		t.Helper()
		v := wb.Get(c)
		if v.Type != cell.TypeString || wb.String(v.Handle) != want {
			t.Fatalf("cell %v = %+v %q, want %q", c, v, wb.String(v.Handle), want)
		}
	}
	checkString(cell.MakeCoord(0, 0, 0), "  sp  ")
	checkString(cell.MakeCoord(0, 1, 0), "line\rbreak _x0041_")
	if v := wb.Get(cell.MakeCoord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Fatalf("B1 = %+v", v)
	}
	checkString(cell.MakeCoord(0, 1, 1), "  sp  ")
	extras := wb.PackageExtras()
	if string(extras.Parts["xl/vbaProject.bin"]) != string(vbaBytes) {
		t.Fatalf("vba part not preserved verbatim")
	}
	if _, ok := extras.Parts["xl/calcChain.xml"]; ok {
		t.Fatal("calcChain should be omitted")
	}
	if _, ok := extras.Parts["xl/charts/chart1.xml"]; !ok {
		t.Fatalf("missing chart part, have %v", extras.SortedPartNames())
	}
	if len(extras.SheetElements[0]) != 3 {
		t.Fatalf("sheet extras = %v", extras.SheetElements[0])
	}
	if len(extras.SheetRels[0]) != 3 {
		t.Fatalf("sheet rels = %+v", extras.SheetRels[0])
	}
	if len(extras.WorkbookElements) != 1 {
		t.Fatalf("workbook extras = %v", extras.WorkbookElements)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outParts := unzipAll(t, out)
	if string(outParts["xl/vbaProject.bin"]) != string(vbaBytes) {
		t.Fatal("vba part not written verbatim")
	}
	for _, name := range []string{"docProps/core.xml", "xl/theme/theme1.xml", "xl/charts/chart1.xml", "xl/drawings/drawing1.xml", "xl/comments1.xml"} {
		if string(outParts[name]) != string(parts[name]) {
			t.Fatalf("part %s changed: %q", name, outParts[name])
		}
	}
	if _, ok := outParts["xl/calcChain.xml"]; ok {
		t.Fatal("calcChain should not be written")
	}
	ct := string(outParts["[Content_Types].xml"])
	for _, want := range []string{`Extension="bin"`, `/xl/comments1.xml`, `/xl/charts/chart1.xml`, `/docProps/core.xml`} {
		if !strings.Contains(ct, want) {
			t.Fatalf("content types missing %q: %s", want, ct)
		}
	}
	if strings.Contains(ct, "calcChain") {
		t.Fatal("calcChain content type should be dropped")
	}
	if !strings.Contains(string(outParts["_rels/.rels"]), "docProps/core.xml") {
		t.Fatal("root rels missing docProps relationship")
	}
	if !strings.Contains(string(outParts["xl/_rels/workbook.xml.rels"]), "theme/theme1.xml") {
		t.Fatal("workbook rels missing theme relationship")
	}
	sheetRels := string(outParts["xl/worksheets/_rels/sheet1.xml.rels"])
	if !strings.Contains(sheetRels, `TargetMode="External"`) || !strings.Contains(sheetRels, `Id="rId1"`) {
		t.Fatalf("sheet rels lost hyperlink: %s", sheetRels)
	}
	sheetXML := string(outParts["xl/worksheets/sheet1.xml"])
	for _, want := range []string{"conditionalFormatting", `r:id="rId1"`, `r:id="rId2"`, "sheetKeep", "xmlns:r="} {
		if !strings.Contains(sheetXML, want) {
			t.Fatalf("sheet XML missing %q: %s", want, sheetXML)
		}
	}
	extIdx := strings.Index(sheetXML, "<extLst>")
	drawIdx := strings.Index(sheetXML, "<drawing")
	if extIdx < 0 || drawIdx < 0 || extIdx < drawIdx {
		t.Fatalf("sheet element order unexpected: %s", sheetXML)
	}
	if !strings.Contains(string(outParts["xl/workbook.xml"]), "customKeep") {
		t.Fatal("workbook extLst lost")
	}

	// Reload the saved package and verify content still round-trips.
	wb2, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if _, err := wb2.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb2.Get(cell.MakeCoord(0, 1, 0)); v.Type != cell.TypeString || wb2.String(v.Handle) != "line\rbreak _x0041_" {
		t.Fatalf("reloaded A2 = %+v %q", v, wb2.String(v.Handle))
	}
	if _, ok := wb2.PackageExtras().Parts["xl/vbaProject.bin"]; !ok {
		t.Fatal("vba part lost after reload")
	}
}

func TestPreservedSheetRelationshipIDsAndTableAllocation(t *testing.T) {
	thing := []byte(`<thingKeep>one</thingKeep>`)
	other := []byte(`<otherKeep>two</otherKeep>`)
	sheet := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `"><sheetData>` +
		`<row r="1"><c r="A1" t="inlineStr"><is><t>Name</t></is></c><c r="B1" t="inlineStr"><is><t>Qty</t></is></c></row>` +
		`<row r="2"><c r="A2" t="inlineStr"><is><t>Widget</t></is></c><c r="B2"><v>3</v></c></row>` +
		`</sheetData>` +
		`<customKeep r:id="rId1"/><customOther r:id="rId2"/>` +
		`</worksheet>`
	sheetRels := xmlHeader + `<Relationships xmlns="` + nsPkgRels + `">` +
		`<Relationship Id="rId1" Type="http://example.com/relationships/customKeep" Target="../custom/thing.xml"/>` +
		`<Relationship Id="rId2" Type="http://example.com/relationships/customOther" Target="../custom/other.xml"/>` +
		`</Relationships>`
	parts := minimalWorkbookParts(sheet, map[string][]byte{
		"xl/worksheets/_rels/sheet1.xml.rels": []byte(sheetRels),
		"xl/custom/thing.xml":                 thing,
		"xl/custom/other.xml":                 other,
	})
	raw := buildZip(t, parts)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	extras := wb.PackageExtras()
	if len(extras.SheetRels[0]) != 2 || len(extras.SheetElements[0]) != 2 {
		t.Fatalf("baseline extras sheet rels=%+v elements=%+v", extras.SheetRels[0], extras.SheetElements[0])
	}
	if err := wb.SetTable(engine.Table{
		Name: "Items", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 1, HeaderRows: 1,
		Columns: []string{"Name", "Qty"},
	}); err != nil {
		t.Fatal(err)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outParts := unzipAll(t, out)
	outSheet := string(outParts["xl/worksheets/sheet1.xml"])
	for _, want := range []string{
		`<customKeep r:id="rId1"/>`,
		`<customOther r:id="rId2"/>`,
		`<tableParts count="1"><tablePart r:id="rId3"/></tableParts>`,
	} {
		if !strings.Contains(outSheet, want) {
			t.Errorf("saved sheet XML missing %q:\n%s", want, outSheet)
		}
	}
	outRels := string(outParts["xl/worksheets/_rels/sheet1.xml.rels"])
	for _, want := range []string{
		`Id="rId1" Type="http://example.com/relationships/customKeep" Target="../custom/thing.xml"`,
		`Id="rId2" Type="http://example.com/relationships/customOther" Target="../custom/other.xml"`,
		`Id="rId3" Type="` + nsRelationships + `/table" Target="../tables/table1.xml"`,
	} {
		if !strings.Contains(outRels, want) {
			t.Errorf("saved sheet rels missing %q:\n%s", want, outRels)
		}
	}
	if got := strings.Count(outRels, `Id="rId3"`); got != 1 {
		t.Fatalf("generated table relationship ID count = %d:\n%s", got, outRels)
	}
	if string(outParts["xl/custom/thing.xml"]) != string(thing) || string(outParts["xl/custom/other.xml"]) != string(other) {
		t.Fatalf("preserved custom parts changed: thing=%q other=%q", outParts["xl/custom/thing.xml"], outParts["xl/custom/other.xml"])
	}

	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	if tbl, ok := reloaded.Table("Items"); !ok || tbl.Name != "Items" || len(tbl.Columns) != 2 {
		t.Fatalf("reloaded table = %+v ok=%v", tbl, ok)
	}
	reloadedExtras := reloaded.PackageExtras()
	if string(reloadedExtras.Parts["xl/custom/thing.xml"]) != string(thing) ||
		string(reloadedExtras.Parts["xl/custom/other.xml"]) != string(other) {
		t.Fatalf("reloaded custom parts lost: %q %q",
			reloadedExtras.Parts["xl/custom/thing.xml"], reloadedExtras.Parts["xl/custom/other.xml"])
	}
	var keptIDs []string
	for _, r := range reloadedExtras.SheetRels[0] {
		keptIDs = append(keptIDs, r.ID)
	}
	if strings.Join(keptIDs, ",") != "rId1,rId2" {
		t.Fatalf("reloaded preserved sheet rel IDs = %v", keptIDs)
	}
	if len(reloadedExtras.SheetElements[0]) != 2 {
		t.Fatalf("reloaded preserved sheet elements = %v", reloadedExtras.SheetElements[0])
	}
}

func TestFuturePrefixRestoreAndControlChars(t *testing.T) {
	wb := engine.New()
	c := func(r, col uint32) cell.Coord { return cell.MakeCoord(0, r, col) }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(wb.SetValue(c(0, 0), cell.NewNumber(1)))
	must(wb.SetValue(c(1, 0), cell.NewNumber(2)))
	must(wb.SetValue(c(0, 1), cell.NewNumber(10)))
	must(wb.SetValue(c(1, 1), cell.NewNumber(20)))
	must(wb.SetFormula(c(0, 2), "=XLOOKUP(2,A1:A2,B1:B2)"))
	must(wb.SetValue(c(3, 0), cell.NewString(wb.Intern("a\x01b\r_x0041_  "))))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	if !strings.Contains(sheet, "_xlfn.XLOOKUP(") {
		t.Fatalf("future prefix not restored: %s", sheet)
	}
	if !strings.Contains(sheet, "a_x0001_b_x000D__x005F_x0041_  ") {
		t.Fatalf("control chars not escaped: %s", sheet)
	}
	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wb2.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb2.Get(c(0, 2)); v.Type != cell.TypeNumber || v.Num != 20 {
		t.Fatalf("reloaded XLOOKUP = %+v, want 20", v)
	}
	if v := wb2.Get(c(3, 0)); v.Type != cell.TypeString || wb2.String(v.Handle) != "a\x01b\r_x0041_  " {
		t.Fatalf("reloaded escaped string = %+v %q", v, wb2.String(v.Handle))
	}
	if txt, _ := wb2.FormulaText(c(0, 2)); strings.Contains(txt, "_xlfn._xlfn.") {
		t.Fatalf("double prefix in formula text: %q", txt)
	}
}

func TestSharedFormulaSurvivesStructuralEdit(t *testing.T) {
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
		"xl/styles.xml": []byte(stylesXML),
		"xl/worksheets/sheet1.xml": []byte(xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
			`<row r="1"><c r="A1"><v>1</v></c><c r="C1"><f t="shared" ref="C1:C3" si="0">A1+1</f><v>2</v></c></row>` +
			`<row r="2"><c r="A2"><v>2</v></c><c r="C2"><f t="shared" si="0"/><v>3</v></c></row>` +
			`<row r="3"><c r="A3"><v>3</v></c><c r="C3"><f t="shared" si="0"/><v>4</v></c></row>` +
			`</sheetData></worksheet>`),
	}
	raw := buildZip(t, parts)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	for r := uint32(0); r < 3; r++ {
		if v := wb.Get(cell.MakeCoord(0, r, 2)); v.Type != cell.TypeNumber || v.Num != float64(r+2) {
			t.Fatalf("shared formula row %d = %+v", r, v)
		}
	}
	if err := wb.InsertRows(0, 0, 1); err != nil {
		t.Fatalf("InsertRows: %v", err)
	}
	// Formulas shift down one row and their relative A references shift too.
	for r := uint32(1); r <= 3; r++ {
		if v := wb.Get(cell.MakeCoord(0, r, 2)); v.Type != cell.TypeNumber || v.Num != float64(r+1) {
			t.Fatalf("formula after insert row %d = %+v", r, v)
		}
	}
	if txt, _ := wb.FormulaText(cell.MakeCoord(0, 1, 2)); strings.TrimPrefix(txt, "=") != "A2+1" {
		t.Fatalf("rewritten shared formula = %q", txt)
	}
	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Read(bytes.NewReader(out), int64(len(out))); err != nil {
		t.Fatalf("reload after structural edit: %v", err)
	}
}

func TestXLSMMacroPreservationRoundTrip(t *testing.T) {
	const macroContentType = "application/vnd.ms-excel.sheet.macroEnabled.main+xml"
	vbaBytes := []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1, 0x00, 0x01, 0x02, 0x03}
	sheet := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
		`<row r="1"><c r="A1"><v>7</v></c></row>` +
		`</sheetData></worksheet>`
	parts := minimalWorkbookParts(sheet, map[string][]byte{
		"[Content_Types].xml": []byte(xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Default Extension="bin" ContentType="application/vnd.ms-office.vbaProject"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="` + macroContentType + `"/>` +
			`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`</Types>`),
		"xl/workbook.xml": []byte(xmlHeader + `<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<workbookPr codeName="ThisWorkbook"/>` +
			`<sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>`),
		"xl/_rels/workbook.xml.rels": []byte(xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
			`<Relationship Id="rId3" Type="http://schemas.microsoft.com/office/2006/relationships/vbaProject" Target="vbaProject.bin"/>` +
			`</Relationships>`),
		"xl/vbaProject.bin": vbaBytes,
	})
	raw := buildZip(t, parts)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if !wb.HasVBAProject() {
		t.Fatal("HasVBAProject() = false, want true for .xlsm package")
	}
	if got := wb.PackageExtras().WorkbookContentType; got != macroContentType {
		t.Fatalf("WorkbookContentType = %q, want %q", got, macroContentType)
	}
	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outParts := unzipAll(t, out)
	if string(outParts["xl/vbaProject.bin"]) != string(vbaBytes) {
		t.Fatal("vbaProject.bin not written verbatim")
	}
	ct := string(outParts["[Content_Types].xml"])
	if strings.Count(ct, "/xl/workbook.xml") != 1 {
		t.Fatalf("workbook content type duplicated or missing: %s", ct)
	}
	if !strings.Contains(ct, `PartName="/xl/workbook.xml" ContentType="`+macroContentType+`"`) {
		t.Fatalf("macro-enabled workbook content type lost: %s", ct)
	}
	if !strings.Contains(ct, `Extension="bin" ContentType="application/vnd.ms-office.vbaProject"`) {
		t.Fatalf("vbaProject content type default lost: %s", ct)
	}
	rels := string(outParts["xl/_rels/workbook.xml.rels"])
	if !strings.Contains(rels, "relationships/vbaProject") || !strings.Contains(rels, "vbaProject.bin") {
		t.Fatalf("vbaProject relationship lost: %s", rels)
	}
	if !strings.Contains(string(outParts["xl/workbook.xml"]), `codeName="ThisWorkbook"`) {
		t.Fatal("workbook codeName lost")
	}

	// Reload the saved package and save again: macro metadata stays stable.
	wb2, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	if !wb2.HasVBAProject() {
		t.Fatal("HasVBAProject() = false after reload")
	}
	out2, err := Marshal(wb2)
	if err != nil {
		t.Fatal(err)
	}
	ct2 := string(unzipAll(t, out2)["[Content_Types].xml"])
	if strings.Count(ct2, "/xl/workbook.xml") != 1 || !strings.Contains(ct2, macroContentType) {
		t.Fatalf("macro-enabled content type lost on second save: %s", ct2)
	}

	plain, err := Marshal(engine.New())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unzipAll(t, plain)["[Content_Types].xml"]), "spreadsheetml.sheet.main+xml") {
		t.Fatal("plain workbook should keep the standard content type")
	}
	if engine.New().HasVBAProject() {
		t.Fatal("plain workbook reports a VBA project")
	}
}
