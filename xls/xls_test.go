package xls

import (
	"bytes"
	"encoding/binary"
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

func wantString(t *testing.T, wb *engine.Workbook, c cell.Coord, want string) {
	t.Helper()
	v := wb.Get(c)
	if v.Type != cell.TypeString {
		t.Fatalf("cell %+v type = %v, want string %q", c, v.Type, want)
	}
	if got := wb.String(v.Handle); got != want {
		t.Fatalf("cell %+v = %q, want %q", c, got, want)
	}
}

func wantNumber(t *testing.T, wb *engine.Workbook, c cell.Coord, want float64) {
	t.Helper()
	v := wb.Get(c)
	if v.Type != cell.TypeNumber || v.Num != want {
		t.Fatalf("cell %+v = %+v, want number %v", c, v, want)
	}
}

func mainXLSFixture() xlSpec {
	sharedTokens := cat(
		ptgRefN(0, 0x3FFE, true, true), // two columns left (A)
		ptgRefN(0, 0x3FFF, true, true), // one column left (B)
		[]byte{0x03},                   // add
	)
	sheet1 := xlSheetSpec{
		name: "Sheet1",
		records: [][]byte{
			// Row 0
			numberRec(0, 0, 1, 1),
			rkRec(0, 1, 1, encodeRKInt(2)),
			formulaRec(0, 2, 1, formulaNumVal(3), 0, cat(
				ptgRef(0, 0, true, true), ptgRef(0, 1, true, true), []byte{0x03},
			)),
			labelSSTRec(0, 3, 1, 0), // Alpha
			labelSSTRec(0, 4, 1, 1), // café
			labelSSTRec(0, 5, 1, 2), // 日本語
			labelRec(recLabel, 0, 6, 1, "Inline"),
			labelRec(recRString, 0, 7, 1, "Rich"),
			boolErrRec(0, 8, 1, 1, false),
			boolErrRec(0, 9, 1, 0x07, true),
			numberRec(0, 10, 2, 1234.5), // K1 styled
			numberRec(0, 11, 3, 45292),  // L1 date style
			numberRec(0, 12, 4, 0.25),   // M1 percent style
			rkRec(0, 13, 1, encodeRKInt(1250)|0x01),
			blankRec(0, 14, 2),
			// Row 1
			numberRec(1, 0, 1, 10),
			numberRec(1, 1, 1, 20),
			formulaRec(1, 2, 1, formulaNumVal(30), 0x0008, []byte{0x01, 1, 0, 2, 0}),
			shrFmlaRec(1, 3, 2, 2, 3, sharedTokens),
			formulaRec(1, 3, 1, formulaStringVal(), 0, cat(ptgInt(1), ptgFuncVar(0x0099, 1))),
			stringRec("fallback text"),
			formulaRec(1, 4, 1, formulaNumVal(123), 0, cat(ptgInt(7), ptgFuncVar(0x0098, 1))),
			formulaRec(1, 5, 1, formulaNumVal(6), 0, cat(
				ptgRef3d(1, 0, 0, true, true), ptgInt(1), []byte{0x03},
			)),
			formulaRec(1, 6, 1, formulaNumVal(3), 0, cat(
				ptgArea(0, 0, 0, 1, true, true, true, true), []byte{0x19, 0x10, 0x00, 0x00},
			)),
			formulaRec(1, 7, 1, formulaNumVal(10), 0, cat(
				ptgRef(0, 0, true, true), ptgInt(0), []byte{0x0D}, ptgInt(10), ptgInt(20), ptgFuncVar(1, 3),
			)),
			formulaRec(1, 8, 1, formulaStringVal(), 0, ptgStr("hi")),
			stringRec("hi"),
			// Row 2 (shared member)
			numberRec(2, 0, 1, 100),
			numberRec(2, 1, 1, 200),
			formulaRec(2, 2, 1, formulaNumVal(300), 0x0008, []byte{0x01, 1, 0, 2, 0}),
			// Row 3 (shared member)
			numberRec(3, 0, 1, 1000),
			numberRec(3, 1, 1, 2000),
			formulaRec(3, 2, 1, formulaNumVal(3000), 0x0008, []byte{0x01, 1, 0, 2, 0}),
			// Row 6 (MULRK + bool false)
			mulRKRec(6, 0, []uint16{1, 1, 1}, []uint32{encodeRKInt(3), encodeRKInt(4), encodeRKInt(5)}),
			boolErrRec(6, 3, 1, 0, false),
			// Layout metadata
			rowRec(4, 600, false, true),
			rowRec(5, 300, true, false),
			colInfoRec(1, 1, 5120, false, true),
			colInfoRec(2, 2, 0, true, false),
			mergedCellsRec([][4]uint16{{4, 5, 0, 1}}),
		},
	}
	other := xlSheetSpec{
		name:  "Other Sheet",
		state: 1,
		records: [][]byte{
			numberRec(0, 0, 1, 5),
			labelRec(recLabel, 0, 1, 1, "Other"),
		},
	}
	return xlSpec{
		sst:     []string{"Alpha", "café", "日本語"},
		formats: map[uint16]string{164: "yyyy-mm-dd"},
		sheets:  []xlSheetSpec{sheet1, other},
	}
}

func readXLS(t *testing.T, data []byte) *engine.Workbook {
	t.Helper()
	wb, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return wb
}

func verifyMainImport(t *testing.T, wb *engine.Workbook) {
	t.Helper()
	sheets := wb.Sheets()
	if len(sheets) != 2 || sheets[0].Name != "Sheet1" || sheets[1].Name != "Other Sheet" {
		t.Fatalf("sheets = %+v", sheets)
	}
	if sheets[0].Visibility != engine.SheetVisible || sheets[1].Visibility != engine.SheetHidden {
		t.Fatalf("sheet visibility = %+v", sheets)
	}

	wantNumber(t, wb, coord(0, 0, 0), 1)
	wantNumber(t, wb, coord(0, 0, 1), 2)
	wantString(t, wb, coord(0, 0, 3), "Alpha")
	wantString(t, wb, coord(0, 0, 4), "café")
	wantString(t, wb, coord(0, 0, 5), "日本語")
	wantString(t, wb, coord(0, 0, 6), "Inline")
	wantString(t, wb, coord(0, 0, 7), "Rich")
	if v := wb.Get(coord(0, 0, 8)); v.Type != cell.TypeBool || !v.Bool {
		t.Fatalf("I1 = %+v, want TRUE", v)
	}
	if v := wb.Get(coord(0, 0, 9)); v.Type != cell.TypeError || v.Err != cell.ErrDiv0 {
		t.Fatalf("J1 = %+v, want #DIV/0!", v)
	}
	wantNumber(t, wb, coord(0, 0, 10), 1234.5)
	wantNumber(t, wb, coord(0, 0, 11), 45292)
	wantNumber(t, wb, coord(0, 0, 12), 0.25)
	wantNumber(t, wb, coord(0, 0, 13), 12.5)
	if v := wb.Get(coord(0, 0, 14)); v.Type != cell.TypeEmpty {
		t.Fatalf("O1 = %+v, want empty styled cell", v)
	}

	wantNumber(t, wb, coord(0, 1, 0), 10)
	wantNumber(t, wb, coord(0, 1, 1), 20)
	// Cached-string formula fallback and cached-number formula fallback apply
	// immediately without calculation.
	wantString(t, wb, coord(0, 1, 3), "fallback text")
	wantNumber(t, wb, coord(0, 1, 4), 123)
	if ft, ok := wb.FormulaText(coord(0, 1, 3)); ok {
		t.Fatalf("fallback formula should not retain formula text, got %q", ft)
	}

	wantNumber(t, wb, coord(0, 2, 0), 100)
	wantNumber(t, wb, coord(0, 2, 1), 200)
	wantNumber(t, wb, coord(0, 3, 0), 1000)
	wantNumber(t, wb, coord(0, 3, 1), 2000)
	wantNumber(t, wb, coord(0, 6, 0), 3)
	wantNumber(t, wb, coord(0, 6, 1), 4)
	wantNumber(t, wb, coord(0, 6, 2), 5)
	if v := wb.Get(coord(0, 6, 3)); v.Type != cell.TypeBool || v.Bool {
		t.Fatalf("D7 = %+v, want FALSE", v)
	}
	wantNumber(t, wb, coord(1, 0, 0), 5)
	wantString(t, wb, coord(1, 0, 1), "Other")

	// Styles
	styled, ok := wb.StyleSpecAt(coord(0, 0, 10))
	if !ok {
		t.Fatal("K1 has no style")
	}
	if !styled.Bold || !styled.Italic || !styled.Underline || !styled.Strike ||
		styled.FontName != "Tahoma" || styled.FontSize != 14 || styled.FontColor != "#FF0000" ||
		styled.FillPattern != "solid" || styled.FillColor != "#FFFF00" ||
		styled.HAlign != "center" || styled.VAlign != "center" || !styled.WrapText ||
		styled.Borders.Bottom.Style != "thin" || styled.Borders.Bottom.Color != "#000000" ||
		styled.NumberFormat != "#,##0.00" {
		t.Fatalf("K1 style = %+v", styled)
	}
	if blankStyle, ok := wb.StyleSpecAt(coord(0, 0, 14)); !ok || blankStyle.FontName != "Tahoma" {
		t.Fatalf("O1 style = %+v, ok=%v", blankStyle, ok)
	}
	if dateStyle, ok := wb.StyleSpecAt(coord(0, 0, 11)); !ok || dateStyle.NumberFormat != "yyyy-mm-dd" {
		t.Fatalf("L1 style = %+v, ok=%v", dateStyle, ok)
	}
	if pctStyle, ok := wb.StyleSpecAt(coord(0, 0, 12)); !ok || pctStyle.NumberFormat != "0%" || pctStyle.HAlign != "right" {
		t.Fatalf("M1 style = %+v, ok=%v", pctStyle, ok)
	}
	if _, ok := wb.StyleSpecAt(coord(0, 0, 0)); ok {
		t.Fatal("A1 should not carry a default style")
	}

	// Layout metadata
	meta := wb.SheetMeta(0)
	if len(meta.Merges) != 1 || meta.Merges[0] != (engine.MergeRange{R1: 4, C1: 0, R2: 5, C2: 1}) {
		t.Fatalf("merges = %+v", meta.Merges)
	}
	if meta.RowHeights[4] != 30 {
		t.Fatalf("RowHeights[4] = %v, want 30", meta.RowHeights[4])
	}
	if _, ok := meta.RowHeights[5]; ok {
		t.Fatalf("RowHeights[5] should not be set for unsynced=false row")
	}
	if !meta.HiddenRows[5] {
		t.Fatalf("HiddenRows = %+v, want row 5 hidden", meta.HiddenRows)
	}
	if meta.ColWidths[1] != 20 {
		t.Fatalf("ColWidths[1] = %v, want 20", meta.ColWidths[1])
	}
	if !meta.HiddenCols[2] {
		t.Fatalf("HiddenCols = %+v, want col 2 hidden", meta.HiddenCols)
	}

	// Formula results
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, coord(0, 0, 2), 3)
	wantNumber(t, wb, coord(0, 1, 2), 30)
	wantNumber(t, wb, coord(0, 2, 2), 300)
	wantNumber(t, wb, coord(0, 3, 2), 3000)
	wantNumber(t, wb, coord(0, 1, 5), 6)
	wantNumber(t, wb, coord(0, 1, 6), 3)
	wantNumber(t, wb, coord(0, 1, 7), 10)
	wantString(t, wb, coord(0, 1, 8), "hi")
	if ft, ok := wb.FormulaText(coord(0, 1, 8)); ok {
		t.Fatalf("constant string formula record should import as a value, got formula %q", ft)
	}

	for c, want := range map[cell.Coord]string{
		coord(0, 0, 2): "A1+B1",
		coord(0, 2, 2): "A3+B3",
		coord(0, 1, 5): "'Other Sheet'!A1+1",
		coord(0, 1, 6): "SUM(A1:B1)",
		coord(0, 1, 7): "IF(",
	} {
		ft, ok := wb.FormulaText(c)
		if !ok || !strings.Contains(ft, want) {
			t.Fatalf("FormulaText(%+v) = %q, ok=%v; want contains %q", c, ft, ok, want)
		}
	}
}

func TestReadMainWorkbookMiniStream(t *testing.T) {
	spec := mainXLSFixture()
	data := buildXLSBytes(t, spec)
	wb := readXLS(t, data)
	verifyMainImport(t, wb)
}

func TestReadMainWorkbookRegularStream(t *testing.T) {
	spec := mainXLSFixture()
	stream := buildWorkbookStream(t, spec)
	// Pad the Workbook stream to the mini-stream cutoff so the CFB writer
	// stores it in regular FAT sectors instead of the mini stream.
	padded := append(append([]byte{}, stream...), make([]byte, 4096)...)
	data := writeCFB(t, "Workbook", padded)
	wb := readXLS(t, data)
	verifyMainImport(t, wb)
}

func TestDate1904(t *testing.T) {
	spec := xlSpec{
		date1904: true,
		sheets: []xlSheetSpec{{
			name:    "Sheet1",
			records: [][]byte{numberRec(0, 0, 1, 1)},
		}},
	}
	wb := readXLS(t, buildXLSBytes(t, spec))
	if !wb.Date1904() {
		t.Fatal("Date1904 flag not set")
	}
	wantNumber(t, wb, coord(0, 0, 0), 1)
}

func TestSSTContinuationAndRichStrings(t *testing.T) {
	// SST with a compressed string split across SST + CONTINUE, followed by a
	// UTF-16 string in the CONTINUE record.
	hdr := make([]byte, 8)
	put32(hdr, 0, 2)
	put32(hdr, 4, 2)
	seg0 := append([]byte{}, hdr...)
	seg0 = append(seg0, 10, 0, 0) // cch=10, flags=0 (compressed)
	seg0 = append(seg0, []byte("Hello")...)
	seg1 := []byte{0x00} // continuation grbit: compressed
	seg1 = append(seg1, []byte("World")...)
	seg1 = append(seg1, unicodeBytes("日本語")...)

	spec := xlSpec{
		sstSegments: [][]byte{seg0, seg1},
		sheets: []xlSheetSpec{{
			name: "Sheet1",
			records: [][]byte{
				labelSSTRec(0, 0, 1, 0),
				labelSSTRec(0, 1, 1, 1),
			},
		}},
	}
	wb := readXLS(t, buildXLSBytes(t, spec))
	wantString(t, wb, coord(0, 0, 0), "HelloWorld")
	wantString(t, wb, coord(0, 0, 1), "日本語")

	// Rich-text SST string: header has cRun and trailing run data to skip.
	payload := make([]byte, 8)
	put32(payload, 0, 1)
	put32(payload, 4, 1)
	payload = append(payload, 4, 0, 0x08, 1, 0, 'B', 'o', 'l', 'd', 0, 0, 0, 0)
	richSpec := xlSpec{
		sstSegments: [][]byte{payload},
		sheets: []xlSheetSpec{{
			name:    "Sheet1",
			records: [][]byte{labelSSTRec(0, 0, 1, 0)},
		}},
	}
	wb2 := readXLS(t, buildXLSBytes(t, richSpec))
	wantString(t, wb2, coord(0, 0, 0), "Bold")
}

func TestOpenFileAndErrors(t *testing.T) {
	spec := mainXLSFixture()
	data := buildXLSBytes(t, spec)

	path := filepath.Join(t.TempDir(), "book.xls")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	wb, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	wantNumber(t, wb, coord(0, 0, 0), 1)

	if _, err := Read(bytes.NewReader([]byte("not an ole2 file")), 16); err == nil {
		t.Fatal("expected non-CFB error")
	}
	noWB := writeCFB(t, "Other", []byte("payload"))
	if _, err := Read(bytes.NewReader(noWB), int64(len(noWB))); err == nil {
		t.Fatal("expected missing Workbook stream error")
	}
	truncated := data[:len(data)-100]
	if _, err := Read(bytes.NewReader(truncated), int64(len(truncated))); err == nil {
		t.Fatal("expected truncated compound-file error")
	}

	// BIFF5/BIFF7 stream version is rejected.
	stream := buildWorkbookStream(t, xlSpec{
		sheets: []xlSheetSpec{{name: "Sheet1", records: [][]byte{numberRec(0, 0, 1, 1)}}},
	})
	put16(stream, 4, 0x0500)
	biff5 := writeCFB(t, "Workbook", stream)
	if _, err := Read(bytes.NewReader(biff5), int64(len(biff5))); err == nil || !strings.Contains(err.Error(), "BIFF") {
		t.Fatalf("BIFF5 error = %v", err)
	}

	// Workbook with no BOUNDSHEET entries is rejected.
	noSheets := buildWorkbookStream(t, xlSpec{})
	empty := writeCFB(t, "Workbook", noSheets)
	if _, err := Read(bytes.NewReader(empty), int64(len(empty))); err == nil {
		t.Fatal("expected no-sheets error")
	}
}

func TestDecodeFormulaAttrTokens(t *testing.T) {
	g := &globals{sheets: []boundSheet{{name: "Sheet1"}}}
	area := ptgArea(0, 0, 0, 1, true, true, true, true)

	// PtgAttrSum carries a 2-byte data field after grbit.
	got, err := decodeFormula(g, cat(area, []byte{0x19, 0x10, 0x12, 0x34}), 0, 0)
	if err != nil || got != "SUM(A1:B1)" {
		t.Fatalf("attrSum decode = %q, %v; want SUM(A1:B1)", got, err)
	}

	// AttrSemi, attrSpace and attrChoose must consume their payloads so the
	// trailing operands still decode.
	tokens := cat(
		ptgInt(1),
		[]byte{0x19, 0x01, 0x00, 0x00},                   // attrSemi
		[]byte{0x19, 0x40, 0x01, 0x00},                   // attrSpace
		[]byte{0x19, 0x04, 0x02, 0x00, 0, 0, 0, 0, 0, 0}, // attrChoose, 2 choices
		ptgInt(2),
		[]byte{0x03}, // add
	)
	got, err = decodeFormula(g, tokens, 0, 0)
	if err != nil || got != "1+2" {
		t.Fatalf("attr token decode = %q, %v; want 1+2", got, err)
	}
}

func TestConstantFormulaRecordsImportAsValues(t *testing.T) {
	numToken := make([]byte, 9)
	numToken[0] = 0x1F // ptgNum
	binary.LittleEndian.PutUint64(numToken[1:], math.Float64bits(2.5))
	boolVal := [8]byte{0, 0, 1, 0, 0, 0, 0xFF, 0xFF}
	errVal := [8]byte{0, 0, 0x2A, 0, 0, 0, 0xFF, 0xFF}

	spec := xlSpec{sheets: []xlSheetSpec{{
		name: "Sheet1",
		records: [][]byte{
			formulaRec(0, 0, 1, boolVal, 0, []byte{0x1D, 0x01}),  // ptgBool TRUE
			formulaRec(0, 1, 1, errVal, 0, []byte{0x1C, 0x2A}),   // ptgErr #N/A
			formulaRec(0, 2, 1, formulaNumVal(2.5), 0, numToken), // ptgNum
		},
	}}}
	wb := readXLS(t, buildXLSBytes(t, spec))

	if v := wb.Get(coord(0, 0, 0)); v.Type != cell.TypeBool || !v.Bool {
		t.Fatalf("A1 = %+v, want bool true", v)
	}
	if v := wb.Get(coord(0, 0, 1)); v.Type != cell.TypeError || v.Err != cell.ErrNA {
		t.Fatalf("B1 = %+v, want #N/A", v)
	}
	wantNumber(t, wb, coord(0, 0, 2), 2.5)
	for c := uint32(0); c < 3; c++ {
		if ft, ok := wb.FormulaText(coord(0, 0, c)); ok {
			t.Fatalf("cell col %d should be a value, got formula %q", c, ft)
		}
	}
}
