package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestPrecisionAsDisplayedCalcPrRoundTrip(t *testing.T) {
	sheet := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
		`<row r="1"><c r="A1"><v>1.236</v></c><c r="B1"><f>A1*2</f><v>2.472</v></c></row>` +
		`</sheetData></worksheet>`
	parts := minimalWorkbookParts(sheet, nil)
	parts["xl/workbook.xml"] = []byte(xmlHeader + `<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
		`<sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets>` +
		`<calcPr calcId="191029" precisionAsDisplayed="1"/>` +
		`</workbook>`)
	raw := buildZip(t, parts)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if !wb.PrecisionAsDisplayed() || !wb.PublishSnapshot().PrecisionAsDisplayed {
		t.Fatal("precisionAsDisplayed not loaded from calcPr")
	}
	if v := wb.Get(cell.MakeCoord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 1.236 {
		t.Fatalf("A1 imported value = %+v, want stored 1.236", v)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outWbXML := string(unzipAll(t, out)["xl/workbook.xml"])
	if !strings.Contains(outWbXML, `precisionAsDisplayed="1"`) {
		t.Fatalf("workbook.xml missing precisionAsDisplayed: %s", outWbXML)
	}
	wb2, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	if !wb2.PrecisionAsDisplayed() {
		t.Fatal("precisionAsDisplayed lost after round-trip")
	}
}
