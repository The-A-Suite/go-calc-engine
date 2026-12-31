package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestImportedExternalLinkNumericIndexResolves(t *testing.T) {
	existingPart := []byte(xmlHeader + `<externalLink xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
		`<externalBook r:id="rId1"><sheetNames><sheetName val="Sheet1"/></sheetNames>` +
		`<sheetDataSet><sheetData sheetId="0" refreshError="1"><row r="1">` +
		`<cell r="A1"><v>12</v></cell></row></sheetData></sheetDataSet></externalBook></externalLink>`)
	existingRels := []byte(xmlHeader + `<Relationships xmlns="` + nsPkgRels + `">` +
		`<Relationship Id="rId1" Type="` + nsRelationships + `/externalLinkPath" Target="file:///C:/dir/My%20Book.xlsx" TargetMode="External"/>` +
		`</Relationships>`)
	parts := map[string][]byte{
		"[Content_Types].xml": []byte(xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`<Override PartName="/xl/externalLinks/externalLink1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.externalLink+xml"/>` +
			`</Types>`),
		"_rels/.rels": []byte(xmlHeader + `<Relationships xmlns="` + nsPkgRels + `">` +
			`<Relationship Id="rId1" Type="` + nsRelationships + `/officeDocument" Target="xl/workbook.xml"/>` +
			`</Relationships>`),
		"xl/workbook.xml": []byte(xmlHeader + `<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets>` +
			`<externalReferences><externalReference r:id="rId5"/></externalReferences>` +
			`<calcPr calcId="191029"/></workbook>`),
		"xl/_rels/workbook.xml.rels": []byte(xmlHeader + `<Relationships xmlns="` + nsPkgRels + `">` +
			`<Relationship Id="rId1" Type="` + nsRelationships + `/worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId5" Type="` + nsRelationships + `/externalLink" Target="externalLinks/externalLink1.xml"/>` +
			`</Relationships>`),
		"xl/worksheets/sheet1.xml": []byte(xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `">` +
			`<sheetData><row r="1"><c r="A1"><f>[1]Sheet1!A1*3</f><v>0</v></c></row></sheetData></worksheet>`),
		"xl/externalLinks/externalLink1.xml":            existingPart,
		"xl/externalLinks/_rels/externalLink1.xml.rels": existingRels,
	}
	raw := buildZip(t, parts)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if v := wb.ExternalBookCaches(); len(v) != 1 || !strings.EqualFold(v[0].Book, "My Book.xlsx") {
		t.Fatalf("external caches = %+v", v)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(cell.MakeCoord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 36 {
		t.Fatalf("numeric external ref = %+v, want 36", v)
	}
}
