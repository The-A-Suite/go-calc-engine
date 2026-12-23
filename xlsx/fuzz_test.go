package xlsx

import (
	"bytes"
	"testing"
	"unicode/utf8"
)

func FuzzStreamWorksheet(f *testing.F) {
	f.Add([]byte(xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData><row r="1"><c r="A1"><v>1</v></c></row></sheetData></worksheet>`))
	f.Add([]byte(`<worksheet><sheetViews><sheetView><pane xSplit="1" ySplit="1" state="frozen"/></sheetView></sheetViews><cols><col min="1" max="2" width="9" hidden="1"/></cols><mergeCells><mergeCell ref="A1:B2"/></mergeCells><sheetProtection sheet="1"/></worksheet>`))
	f.Add([]byte(`<worksheet><sheetData><row><c r="A1" t="inlineStr"><is><t>hello</t><r><t> world</t></r></is></c><c r="B1" t="s"><v>0</v></c></row></sheetData></worksheet>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<16 {
			return
		}
		_ = streamSheet(data, false, sheetEvents{
			rowStart:   func(uint32, xmlRow) {},
			cell:       func(xmlCell) {},
			col:        func(xmlCol) {},
			pane:       func(xmlPane) {},
			protection: func(xmlSheetProtection) {},
			merge:      func(xmlMergeCell) {},
			tablePart:  func(xmlTablePart) {},
		})
		_ = streamSheet(data, true, sheetEvents{})
		_ = extractUnknownChildren(data, handledSheetChildNames)
	})
}

func FuzzOOXMLTextRoundTrip(f *testing.F) {
	f.Add("plain")
	f.Add("_x0041_")
	f.Add("a\tb\x01control\x1f")
	f.Add("___X0000\x130")
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 4096 || !utf8.ValidString(s) {
			return
		}
		if got := decodeOOXMLText(encodeOOXMLText(s)); got != s {
			t.Fatalf("round trip %q: got %q", s, got)
		}
	})
}

func FuzzReadArchive(f *testing.F) {
	f.Add([]byte("not a zip"))
	f.Add([]byte{0x50, 0x4b, 0x03, 0x04})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			return
		}
		wb, err := Read(bytes.NewReader(data), int64(len(data)))
		if err == nil && wb == nil {
			t.Fatal("Read returned nil workbook and nil error")
		}
	})
}
