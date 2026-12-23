package xlsx

import (
	"archive/zip"
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

func coord(sheet uint16, row, col uint32) cell.Coord { return cell.MakeCoord(sheet, row, col) }

func mustCalc(t *testing.T, wb *engine.Workbook) {
	t.Helper()
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
}

func TestIterativeSettingsRoundTrip(t *testing.T) {
	wb := engine.New()
	wb.SetIterative(true, 50, 0.01)
	if err := wb.SetFormula(coord(0, 0, 0), "=A1/2+1"); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, wb)
	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	on, count, delta := wb2.Iterative()
	if !on || count != 50 || delta != 0.01 {
		t.Fatalf("reloaded Iterative() = %v, %d, %v; want true, 50, 0.01", on, count, delta)
	}
	mustCalc(t, wb2)
	v := wb2.Get(coord(0, 0, 0))
	if v.Type != cell.TypeNumber || v.Num < 1.99 || v.Num > 2.01 {
		t.Errorf("reloaded iterative A1 = %+v, want ~2", v)
	}
}

func TestRoundTripDynamicArraySpill(t *testing.T) {
	wb := engine.New()
	if err := wb.SetFormula(coord(0, 0, 0), "=SEQUENCE(3,2)"); err != nil {
		t.Fatalf("SetFormula: %v", err)
	}
	if err := wb.SetFormula(coord(0, 0, 3), "=SUM(A1#)"); err != nil {
		t.Fatalf("SetFormula: %v", err)
	}
	if err := wb.SetArrayFormula(coord(0, 0, 5), "=SEQUENCE(2,2)", 2, 2); err != nil {
		t.Fatalf("SetArrayFormula: %v", err)
	}
	mustCalc(t, wb)

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	// Dynamic-array anchors carry XLDAPR metadata and a cm index.
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	parts := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		parts[f.Name] = string(b)
	}
	if !strings.Contains(parts["xl/metadata.xml"], "dynamicArrayProperties") ||
		!strings.Contains(parts["xl/metadata.xml"], `fDynamic="1"`) {
		t.Errorf("metadata.xml missing dynamic array properties:\n%s", parts["xl/metadata.xml"])
	}
	if !strings.Contains(parts["xl/worksheets/sheet1.xml"], `cm="1"`) {
		t.Errorf("sheet1 missing cm metadata index:\n%s", parts["xl/worksheets/sheet1.xml"])
	}
	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 2, 1)); v.Type != cell.TypeNumber || v.Num != 6 {
		t.Errorf("reloaded spill ghost B3 = %+v, want 6", v)
	}
	if v := wb2.Get(coord(0, 0, 3)); v.Type != cell.TypeNumber || v.Num != 21 {
		t.Errorf("reloaded SUM(A1#) = %+v, want 21", v)
	}
	if v := wb2.Get(coord(0, 1, 6)); v.Type != cell.TypeNumber || v.Num != 4 {
		t.Errorf("reloaded CSE F2 = %+v, want 4", v)
	}
	if _, ok := wb2.PublishSnapshot().Spills[coord(0, 0, 0)]; !ok {
		t.Errorf("reloaded formula A1 is not tracked as a dynamic spill")
	}
	// Dynamic metadata restores spill semantics: the imported anchor can shrink.
	if err := wb2.SetFormula(coord(0, 0, 0), "=SEQUENCE(2,1)"); err != nil {
		t.Fatalf("SetFormula reloaded: %v", err)
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 1, 0)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Errorf("resized spill A2 = %+v, want 2", v)
	}
	if v := wb2.Get(coord(0, 2, 0)); v.Type != cell.TypeEmpty {
		t.Errorf("resized spill A3 = %+v, want empty", v)
	}
	if v := wb2.Get(coord(0, 0, 1)); v.Type != cell.TypeEmpty {
		t.Errorf("resized spill B1 = %+v, want empty", v)
	}
}

func TestLegacyCSEArrayImportFixedFootprintAndPromotion(t *testing.T) {
	sheet := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
		`<row r="1"><c r="A1"><f t="array" ref="A1:B2">SEQUENCE($D$1,2)</f><v>1</v></c>` +
		`<c r="B1"><v>2</v></c><c r="D1"><v>3</v></c></row>` +
		`<row r="2"><c r="A2"><v>3</v></c><c r="B2"><v>4</v></c></row>` +
		`</sheetData></worksheet>`
	raw := buildZip(t, minimalWorkbookParts(sheet, nil))
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	anchor := coord(0, 0, 0)
	wantRect := formula.RangeRect{Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 1}
	snap := wb.PublishSnapshot()
	rect, ok := snap.ArrayRefs[anchor]
	if !ok || rect != wantRect {
		t.Fatalf("imported legacy CSE footprint = %+v ok=%v, want %+v", rect, ok, wantRect)
	}
	if _, ok := snap.Spills[anchor]; ok {
		t.Fatal("legacy CSE array imported as dynamic spill")
	}
	mustCalc(t, wb)
	if v := wb.Get(coord(0, 1, 1)); v.Type != cell.TypeNumber || v.Num != 4 {
		t.Fatalf("CSE truncated B2 = %+v, want 4", v)
	}

	// Shrinking the result keeps the fixed footprint and fills unused cells #N/A.
	if err := wb.SetValue(coord(0, 0, 3), cell.NewNumber(1)); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, wb)
	if v := wb.Get(coord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Fatalf("shrunk CSE B1 = %+v, want 2", v)
	}
	for _, c := range []cell.Coord{coord(0, 1, 0), coord(0, 1, 1)} {
		if v := wb.Get(c); v.Type != cell.TypeError || v.Err != cell.ErrNA {
			t.Fatalf("shrunk CSE unused cell %v = %+v, want #N/A", c, v)
		}
	}
	snap = wb.PublishSnapshot()
	if rect, ok := snap.ArrayRefs[anchor]; !ok || rect != wantRect {
		t.Fatalf("shrunk CSE footprint = %+v ok=%v", rect, ok)
	}
	if _, ok := snap.Spills[anchor]; ok {
		t.Fatal("shrunk legacy CSE array became a dynamic spill")
	}

	// The fixed footprint round-trips without dynamic-array metadata.
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outParts := unzipAll(t, data)
	if _, ok := outParts["xl/metadata.xml"]; ok {
		t.Fatalf("legacy CSE workbook unexpectedly wrote metadata.xml:\n%s", outParts["xl/metadata.xml"])
	}
	outSheet := string(outParts["xl/worksheets/sheet1.xml"])
	if !strings.Contains(outSheet, `t="array" ref="A1:B2"`) || strings.Contains(outSheet, `cm="`) {
		t.Fatalf("legacy CSE sheet XML unexpected:\n%s", outSheet)
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	reloadedSnap := reloaded.PublishSnapshot()
	if rect, ok := reloadedSnap.ArrayRefs[anchor]; !ok || rect != wantRect {
		t.Fatalf("reloaded legacy CSE footprint = %+v ok=%v", rect, ok)
	}
	if _, ok := reloadedSnap.Spills[anchor]; ok {
		t.Fatal("reloaded legacy CSE array became a dynamic spill")
	}
	if err := reloaded.SetValue(coord(0, 0, 3), cell.NewNumber(3)); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, reloaded)
	if v := reloaded.Get(coord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Fatalf("reloaded grown CSE B1 = %+v, want 2", v)
	}
	reloadedSnap = reloaded.PublishSnapshot()
	if rect, ok := reloadedSnap.ArrayRefs[anchor]; !ok || rect != wantRect {
		t.Fatalf("reloaded grown CSE footprint = %+v ok=%v", rect, ok)
	}
	if _, ok := reloadedSnap.Spills[anchor]; ok {
		t.Fatal("reloaded legacy CSE array became a dynamic spill")
	}

	// Re-setting the anchor through SetFormula opts into dynamic-array semantics.
	text, ok := reloaded.FormulaText(anchor)
	if !ok || !strings.Contains(text, "SEQUENCE") {
		t.Fatalf("legacy CSE formula text = %q ok=%v", text, ok)
	}
	if err := reloaded.SetFormula(anchor, text); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, reloaded)
	snapDyn := reloaded.PublishSnapshot()
	spill, ok := snapDyn.Spills[anchor]
	if !ok || spill.R1 != 0 || spill.C1 != 0 || spill.R2 != 2 || spill.C2 != 1 {
		t.Fatalf("promoted dynamic spill = %+v ok=%v, want 3x2", spill, ok)
	}
	if rect, ok := snapDyn.ArrayRefs[anchor]; !ok || rect != spill {
		t.Fatalf("promoted ArrayRefs = %+v ok=%v, want spill rect %+v", rect, ok, spill)
	}
	if v := reloaded.Get(coord(0, 2, 1)); v.Type != cell.TypeNumber || v.Num != 6 {
		t.Fatalf("promoted dynamic B3 = %+v, want 6", v)
	}
	if err := reloaded.SetValue(coord(0, 0, 3), cell.NewNumber(1)); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, reloaded)
	if v := reloaded.Get(coord(0, 1, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("promoted dynamic shrink A2 = %+v, want empty", v)
	}
	if v := reloaded.Get(coord(0, 1, 1)); v.Type != cell.TypeEmpty {
		t.Fatalf("promoted dynamic shrink B2 = %+v, want empty", v)
	}
	promotedData, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	promotedParts := unzipAll(t, promotedData)
	if _, ok := promotedParts["xl/metadata.xml"]; !ok {
		t.Fatal("promoted dynamic array did not write metadata.xml")
	}
	if !strings.Contains(string(promotedParts["xl/worksheets/sheet1.xml"]), `cm="1"`) {
		t.Fatalf("promoted dynamic array missing cm metadata:\n%s", promotedParts["xl/worksheets/sheet1.xml"])
	}
}

func TestRoundTripBlockedSpillAndCalcError(t *testing.T) {
	wb := engine.New()
	// A blocked dynamic-array spill and a dynamic-array #CALC! both need
	// single-cell array refs, cm metadata, and a #VALUE! cached value.
	if err := wb.SetValue(coord(0, 1, 3), cell.NewNumber(99)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(1)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(0, 1, 0), cell.NewNumber(2)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 0, 3), "=SEQUENCE(3)"); err != nil {
		t.Fatalf("SetFormula blocked: %v", err)
	}
	if err := wb.SetFormula(coord(0, 0, 6), "=FILTER(A1:A2,A1:A2>100)"); err != nil {
		t.Fatalf("SetFormula calc: %v", err)
	}
	mustCalc(t, wb)
	if v := wb.Get(coord(0, 0, 3)); v.Type != cell.TypeError || v.Err != cell.ErrSpill {
		t.Fatalf("D1 = %+v, want #SPILL!", v)
	}
	if v := wb.Get(coord(0, 0, 6)); v.Type != cell.TypeError || v.Err != cell.ErrCalc {
		t.Fatalf("G1 = %+v, want #CALC!", v)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	parts := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		parts[f.Name] = string(b)
	}
	sheet := parts["xl/worksheets/sheet1.xml"]
	for _, want := range []string{`r="D1"`, `cm="1"`, `t="array"`, `ref="D1"`, `r="G1"`, `cm="2"`, `ref="G1"`, `<v>#VALUE!</v>`} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet1 missing %q:\n%s", want, sheet)
		}
	}
	for _, bad := range []string{"#SPILL!", "#CALC!"} {
		if strings.Contains(sheet, bad) {
			t.Errorf("sheet1 should not cache %s:\n%s", bad, sheet)
		}
	}
	if !strings.Contains(parts["xl/metadata.xml"], `<cellMetadata count="2">`) {
		t.Errorf("metadata.xml missing two cell metadata records:\n%s", parts["xl/metadata.xml"])
	}
	if !strings.Contains(parts["xl/_rels/workbook.xml.rels"], "/sheetMetadata") {
		t.Errorf("workbook rels missing sheetMetadata relationship:\n%s", parts["xl/_rels/workbook.xml.rels"])
	}

	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 0, 3)); v.Type != cell.TypeError || v.Err != cell.ErrSpill {
		t.Errorf("reloaded D1 = %+v, want #SPILL!", v)
	}
	if v := wb2.Get(coord(0, 0, 6)); v.Type != cell.TypeError || v.Err != cell.ErrCalc {
		t.Errorf("reloaded G1 = %+v, want #CALC!", v)
	}
	if _, ok := wb2.PublishSnapshot().SpillBlockers[coord(0, 0, 3)]; !ok {
		t.Errorf("reloaded D1 is not tracked as a blocked spill")
	}
}

func TestRoundTrip(t *testing.T) {
	wb := engine.New()
	setVal := func(c cell.Coord, v cell.CellValue) {
		if err := wb.SetValue(c, v); err != nil {
			t.Fatalf("SetValue: %v", err)
		}
	}
	setF := func(c cell.Coord, f string) {
		if err := wb.SetFormula(c, f); err != nil {
			t.Fatalf("SetFormula(%q): %v", f, err)
		}
	}

	setVal(coord(0, 0, 0), cell.NewNumber(1))
	setVal(coord(0, 1, 0), cell.NewNumber(2))
	setVal(coord(0, 2, 0), cell.NewNumber(3))
	setVal(coord(0, 0, 1), cell.NewString(wb.Intern("hello")))
	setVal(coord(0, 0, 2), cell.NewBool(true))
	setF(coord(0, 0, 3), "=SUM(A1:A3)")
	setF(coord(0, 1, 3), `="a"&"b"`)
	setF(coord(0, 2, 3), "=1/0")
	setF(coord(0, 0, 4), `=IF(D1>5,"big","small")`)
	setF(coord(0, 1, 4), "=IFERROR(1/0,0)")

	if _, err := wb.AddSheet("Data"); err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	setVal(coord(1, 0, 0), cell.NewNumber(9))

	mustCalc(t, wb)

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	mustCalc(t, wb2)

	sheets := wb2.Sheets()
	if len(sheets) != 2 || sheets[0].Name != "Sheet1" || sheets[1].Name != "Data" {
		t.Fatalf("sheets = %+v", sheets)
	}

	if v := wb2.Get(coord(0, 0, 3)); v.Type != cell.TypeNumber || v.Num != 6 {
		t.Errorf("D1 = %+v, want 6", v)
	}
	v := wb2.Get(coord(0, 1, 3))
	if v.Type != cell.TypeString || wb2.String(v.Handle) != "ab" {
		t.Errorf("D2 = %+v, want \"ab\"", v)
	}
	if v := wb2.Get(coord(0, 2, 3)); v.Type != cell.TypeError || v.Err != cell.ErrDiv0 {
		t.Errorf("D3 = %+v, want #DIV/0!", v)
	}
	v = wb2.Get(coord(0, 0, 1))
	if v.Type != cell.TypeString || wb2.String(v.Handle) != "hello" {
		t.Errorf("B1 = %+v, want \"hello\"", v)
	}
	if v := wb2.Get(coord(0, 0, 2)); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("C1 = %+v, want TRUE", v)
	}
	if v := wb2.Get(coord(1, 0, 0)); v.Num != 9 {
		t.Errorf("Data!A1 = %+v, want 9", v)
	}
	v = wb2.Get(coord(0, 0, 4))
	if v.Type != cell.TypeString || wb2.String(v.Handle) != "big" {
		t.Errorf("E1 = %+v, want \"big\"", v)
	}
	if v := wb2.Get(coord(0, 1, 4)); v.Type != cell.TypeNumber || v.Num != 0 {
		t.Errorf("E2 = %+v, want 0", v)
	}
	if txt, ok := wb2.FormulaText(coord(0, 0, 3)); !ok || txt != "SUM(A1:A3)" {
		t.Errorf("D1 formula = (%q,%v)", txt, ok)
	}
}

func TestMarshalContainsRequiredParts(t *testing.T) {
	wb := engine.New()
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(1)); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	have := map[string]bool{}
	for _, f := range zr.File {
		have[f.Name] = true
	}
	for _, want := range []string{
		"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml",
		"xl/_rels/workbook.xml.rels", "xl/styles.xml", "xl/worksheets/sheet1.xml",
	} {
		if !have[want] {
			t.Errorf("missing part %q", want)
		}
	}
}

func TestDefinedNamesRoundTrip(t *testing.T) {
	wb := engine.New()
	if _, err := wb.AddSheet("Data"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(1, 0, 0), cell.NewNumber(5)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(engine.DefinedName{Name: "Rate", Sheet: -1, Formula: "Data!A1"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(engine.DefinedName{Name: "Local", Sheet: 0, Formula: "1+1"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 0, 0), "=Rate*2"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 0, 1), "=Local"); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, wb)
	if v := wb.Get(coord(0, 0, 0)); v.Num != 10 {
		t.Fatalf("A1 = %+v, want 10", v)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	names := wb2.Names()
	if len(names) != 2 {
		t.Fatalf("Names() = %+v", names)
	}
	if names[0].Name != "RATE" || names[0].Sheet != -1 || names[1].Name != "LOCAL" || names[1].Sheet != 0 {
		t.Errorf("Names() = %+v", names)
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 10 {
		t.Errorf("A1 = %+v, want 10", v)
	}
	if v := wb2.Get(coord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Errorf("B1 = %+v, want 2", v)
	}
}

func TestStylesAndNumberFormatsRoundTrip(t *testing.T) {
	styles := xmlHeader + `<styleSheet xmlns="` + nsSpreadsheetML + `">` +
		`<numFmts count="1"><numFmt numFmtId="164" formatCode="0.00%"/></numFmts>` +
		`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/></font></fonts>` +
		`<fills count="1"><fill><patternFill patternType="none"/></fill></fills>` +
		`<borders count="1"><border/></borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0"/></cellStyleXfs>` +
		`<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>` +
		`<xf numFmtId="164" fontId="1" fillId="0" borderId="0" applyNumberFormat="1"/></cellXfs>` +
		`</styleSheet>`

	parts := map[string]string{
		"xl/workbook.xml": xmlHeader +
			`<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": xmlHeader +
			`<Relationships xmlns="` + nsPkgRels + `">` +
			`<Relationship Id="rId1" Type="` + nsRelationships + `/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`,
		"xl/styles.xml": styles,
		"xl/worksheets/sheet1.xml": xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
			`<row r="1"><c r="A1" s="1"><v>0.25</v></c></row>` +
			`<row r="2"><c r="A2" s="1"><f>1+2</f><v>3</v></c></row>` +
			`<row r="3"><c r="A3"><v>7</v></c></row>` +
			`</sheetData></worksheet>`,
	}
	data := zipBytes(t, parts)

	wb, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got := wb.CellStyle(coord(0, 0, 0)); got != 1 {
		t.Errorf("A1 style = %d, want 1", got)
	}
	if got := wb.CellStyle(coord(0, 2, 0)); got != 0 {
		t.Errorf("A3 style = %d, want 0", got)
	}
	if got := wb.NumberFormat(1); got != "0.00%" {
		t.Errorf("NumberFormat(1) = %q, want 0.00%%", got)
	}
	if got := wb.NumberFormat(0); got != "General" {
		t.Errorf("NumberFormat(0) = %q, want General", got)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got := zipPart(t, out, "xl/styles.xml"); got != styles {
		t.Errorf("styles.xml was not preserved verbatim:\n%s", got)
	}
	sheet := zipPart(t, out, "xl/worksheets/sheet1.xml")
	if !strings.Contains(sheet, `<c r="A1" s="1">`) || !strings.Contains(sheet, `<c r="A2" s="1">`) {
		t.Errorf("style attributes missing from output sheet: %s", sheet)
	}

	wb2, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatalf("re-Read: %v", err)
	}
	if got := wb2.CellStyle(coord(0, 0, 0)); got != 1 {
		t.Errorf("round-trip A1 style = %d, want 1", got)
	}
	if got := wb2.NumberFormat(1); got != "0.00%" {
		t.Errorf("round-trip NumberFormat(1) = %q", got)
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 1, 0)); v.Type != cell.TypeNumber || v.Num != 3 {
		t.Errorf("A2 = %+v, want 3", v)
	}
}

func zipPart(t *testing.T, data []byte, name string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %q: %v", name, err)
		}
		defer rc.Close()
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("read %q: %v", name, err)
		}
		return string(b)
	}
	t.Fatalf("missing part %q", name)
	return ""
}

func TestSheetLayoutRoundTrip(t *testing.T) {
	parts := map[string]string{
		"xl/workbook.xml": xmlHeader +
			`<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": xmlHeader +
			`<Relationships xmlns="` + nsPkgRels + `">` +
			`<Relationship Id="rId1" Type="` + nsRelationships + `/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`,
		"xl/worksheets/sheet1.xml": xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `">` +
			`<sheetViews><sheetView workbookViewId="0">` +
			`<pane xSplit="2" ySplit="1" topLeftCell="C2" activePane="bottomRight" state="frozen"/>` +
			`</sheetView></sheetViews>` +
			`<cols><col min="3" max="3" width="20" customWidth="1"/></cols>` +
			`<sheetData>` +
			`<row r="1"><c r="A1"><v>1</v></c></row>` +
			`<row r="2" ht="30" customHeight="1"><c r="B2"><v>2</v></c></row>` +
			`</sheetData>` +
			`<mergeCells count="1"><mergeCell ref="A1:B2"/></mergeCells>` +
			`</worksheet>`,
	}
	data := zipBytes(t, parts)
	wb, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if rows, cols := wb.Freeze(0); rows != 1 || cols != 2 {
		t.Errorf("Freeze = (%d,%d), want (1,2)", rows, cols)
	}
	if w, ok := wb.ColumnWidth(0, 2); !ok || w != 20 {
		t.Errorf("ColumnWidth = (%v,%v), want (20,true)", w, ok)
	}
	if h, ok := wb.RowHeight(0, 1); !ok || h != 30 {
		t.Errorf("RowHeight = (%v,%v), want (30,true)", h, ok)
	}
	merges := wb.Merges(0)
	if len(merges) != 1 || merges[0] != (engine.MergeRange{R1: 0, C1: 0, R2: 1, C2: 1}) {
		t.Errorf("Merges() = %+v", merges)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	sheet := zipPart(t, out, "xl/worksheets/sheet1.xml")
	for _, want := range []string{
		`state="frozen"`,
		`xSplit="2"`,
		`ySplit="1"`,
		`<col min="3" max="3" width="20" customWidth="1"/>`,
		`ht="30" customHeight="1"`,
		`<mergeCell ref="A1:B2"/>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("output sheet missing %q:\n%s", want, sheet)
		}
	}

	wb2, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatalf("re-Read: %v", err)
	}
	if rows, cols := wb2.Freeze(0); rows != 1 || cols != 2 {
		t.Errorf("round-trip Freeze = (%d,%d)", rows, cols)
	}
	if w, ok := wb2.ColumnWidth(0, 2); !ok || w != 20 {
		t.Errorf("round-trip ColumnWidth = (%v,%v)", w, ok)
	}
	if h, ok := wb2.RowHeight(0, 1); !ok || h != 30 {
		t.Errorf("round-trip RowHeight = (%v,%v)", h, ok)
	}
}

func TestSharedFormulas(t *testing.T) {
	parts := map[string]string{
		"xl/workbook.xml": xmlHeader +
			`<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": xmlHeader +
			`<Relationships xmlns="` + nsPkgRels + `">` +
			`<Relationship Id="rId1" Type="` + nsRelationships + `/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`,
		"xl/worksheets/sheet1.xml": xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
			`<row r="1">` +
			`<c r="A1"><v>2</v></c>` +
			`<c r="B1"><v>10</v></c>` +
			`<c r="C1"><f t="shared" ref="C1:C3" si="0">A1*$B$1</f></c>` +
			`<c r="D1"><f t="shared" ref="D1:D2" si="1">SUM(A1:A2)</f></c>` +
			`<c r="H1"><f t="shared" si="99"/><v>77</v></c>` +
			`<c r="I1"><f t="shared" si="2"/><v>0</v></c>` +
			`<c r="J1"><f t="shared" ref="I1:J1" si="2">A1</f></c>` +
			`</row>` +
			`<row r="2">` +
			`<c r="A2"><v>3</v></c>` +
			`<c r="C2"><f t="shared" si="0"/><v>999</v></c>` +
			`<c r="D2"><f t="shared" si="1"/></c>` +
			`</row>` +
			`<row r="3">` +
			`<c r="A3"><v>4</v></c>` +
			`<c r="C3"><f t="shared" si="0"/></c>` +
			`</row>` +
			`</sheetData></worksheet>`,
	}
	data := zipBytes(t, parts)
	wb, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	formulas := []struct {
		row, col uint32
		want     string
	}{
		{0, 2, "A1*$B$1"},
		{1, 2, "A2*$B$1"},
		{2, 2, "A3*$B$1"},
		{0, 3, "SUM(A1:A2)"},
		{1, 3, "SUM(A2:A3)"},
		{0, 8, "#REF!"}, // slave precedes its master and shifts off-sheet
		{0, 9, "A1"},
	}
	for _, tc := range formulas {
		got, ok := wb.FormulaText(coord(0, tc.row, tc.col))
		if !ok {
			t.Errorf("cell (%d,%d) has no formula, want %q", tc.row, tc.col, tc.want)
			continue
		}
		if got != tc.want {
			t.Errorf("cell (%d,%d) formula = %q, want %q", tc.row, tc.col, got, tc.want)
		}
	}
	if _, ok := wb.FormulaText(coord(0, 0, 7)); ok {
		t.Error("H1 with unknown shared group should fall back to a cached value")
	}

	mustCalc(t, wb)
	wantNums := []struct {
		row, col uint32
		want     float64
	}{
		{0, 2, 20},
		{1, 2, 30},
		{2, 2, 40},
		{0, 3, 5},
		{1, 3, 7},
		{0, 7, 77},
		{0, 9, 2},
	}
	for _, tc := range wantNums {
		v := wb.Get(coord(0, tc.row, tc.col))
		if v.Type != cell.TypeNumber || v.Num != tc.want {
			t.Errorf("cell (%d,%d) = %+v, want %v", tc.row, tc.col, v, tc.want)
		}
	}
	if v := wb.Get(coord(0, 0, 8)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Errorf("I1 = %+v, want #REF!", v)
	}
}

func TestTablesRoundTrip(t *testing.T) {
	wb := engine.New()
	mustSetVal := func(row, col uint32, v cell.CellValue) {
		t.Helper()
		if err := wb.SetValue(coord(0, row, col), v); err != nil {
			t.Fatalf("SetValue: %v", err)
		}
	}
	mustSetVal(0, 0, cell.NewString(wb.Intern("Item")))
	mustSetVal(0, 1, cell.NewString(wb.Intern("Qty")))
	mustSetVal(0, 2, cell.NewString(wb.Intern("Price")))
	mustSetVal(0, 3, cell.NewString(wb.Intern("Total")))
	rows := [][3]float64{{2, 3}, {4, 5}, {6, 7}}
	for i, r := range rows {
		row := uint32(i + 1)
		mustSetVal(row, 0, cell.NewString(wb.Intern("item")))
		mustSetVal(row, 1, cell.NewNumber(r[0]))
		mustSetVal(row, 2, cell.NewNumber(r[1]))
	}
	if err := wb.SetTable(engine.Table{
		Name:       "Sales",
		Sheet:      0,
		R1:         0,
		C1:         0,
		R2:         3,
		C2:         3,
		HeaderRows: 1,
		Columns:    []string{"Item", "Qty", "Price", "Total"},
	}); err != nil {
		t.Fatalf("SetTable: %v", err)
	}
	for row := uint32(1); row <= 3; row++ {
		if err := wb.SetFormula(coord(0, row, 3), "=[@Qty]*[@Price]"); err != nil {
			t.Fatalf("SetFormula: %v", err)
		}
	}
	if err := wb.SetFormula(coord(0, 0, 5), "=SUM(Sales[Total])"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 1, 5), "=Sales[[#Headers],[Price]]"); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, wb)
	if v := wb.Get(coord(0, 0, 5)); v.Type != cell.TypeNumber || v.Num != 68 {
		t.Fatalf("F1 = %+v, want 68", v)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	sheet := zipPart(t, data, "xl/worksheets/sheet1.xml")
	for _, want := range []string{
		`xmlns:r="` + nsRelationships + `"`,
		`<tableParts count="1"><tablePart r:id="rId1"/></tableParts>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet missing %q:\n%s", want, sheet)
		}
	}
	rels := zipPart(t, data, "xl/worksheets/_rels/sheet1.xml.rels")
	if !strings.Contains(rels, `Type="`+nsRelationships+`/table" Target="../tables/table1.xml"`) {
		t.Errorf("worksheet rels = %s", rels)
	}
	tbl := zipPart(t, data, "xl/tables/table1.xml")
	for _, want := range []string{
		`name="Sales"`,
		`displayName="Sales"`,
		`ref="A1:D4"`,
		`totalsRowShown="0"`,
		`<autoFilter ref="A1:D4"/>`,
		`<tableColumns count="4">`,
		`<tableColumn id="1" name="Item"/>`,
		`<tableColumn id="4" name="Total"/>`,
	} {
		if !strings.Contains(tbl, want) {
			t.Errorf("table part missing %q:\n%s", want, tbl)
		}
	}
	if ct := zipPart(t, data, "[Content_Types].xml"); !strings.Contains(ct, `/xl/tables/table1.xml`) {
		t.Errorf("content types missing table override:\n%s", ct)
	}

	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	tables := wb2.Tables()
	if len(tables) != 1 {
		t.Fatalf("Tables() = %+v", tables)
	}
	got := tables[0]
	if got.Name != "Sales" || got.Sheet != 0 || got.R1 != 0 || got.C1 != 0 ||
		got.R2 != 3 || got.C2 != 3 || got.HeaderRows != 1 || got.TotalsRows != 0 ||
		len(got.Columns) != 4 || got.Columns[0] != "Item" || got.Columns[3] != "Total" {
		t.Errorf("table = %+v", got)
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 0, 5)); v.Type != cell.TypeNumber || v.Num != 68 {
		t.Errorf("round-trip F1 = %+v, want 68", v)
	}
	if v := wb2.Get(coord(0, 1, 5)); v.Type != cell.TypeString || wb2.String(v.Handle) != "Price" {
		t.Errorf("round-trip F2 = %+v, want \"Price\"", v)
	}
	if v := wb2.Get(coord(0, 2, 3)); v.Type != cell.TypeNumber || v.Num != 20 {
		t.Errorf("round-trip D3 = %+v, want 20", v)
	}
	if f, ok := wb2.FormulaText(coord(0, 1, 3)); !ok || f != "[@Qty]*[@Price]" {
		t.Errorf("round-trip D2 formula = %q, %v", f, ok)
	}
}

func TestReadTableParts(t *testing.T) {
	parts := map[string]string{
		"xl/workbook.xml": xmlHeader +
			`<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": xmlHeader +
			`<Relationships xmlns="` + nsPkgRels + `">` +
			`<Relationship Id="rId1" Type="` + nsRelationships + `/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`,
		"xl/worksheets/sheet1.xml": xmlHeader +
			`<worksheet xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `"><sheetData>` +
			`<row r="1"><c r="A1" t="str"><v>Qty</v></c><c r="B1" t="str"><v>Price</v></c>` +
			`<c r="D1"><f>SUM(Orders[[#Data],[Qty]])</f><v>0</v></c>` +
			`<c r="D2"><f>Orders[[#Totals],[Price]]</f><v>0</v></c>` +
			`<c r="D3"><f>SUM(Orders)</f><v>0</v></c></row>` +
			`<row r="2"><c r="A2"><v>1</v></c><c r="B2"><v>10</v></c></row>` +
			`<row r="3"><c r="A3"><v>2</v></c><c r="B3"><v>20</v></c></row>` +
			`<row r="4"><c r="A4"><v>100</v></c><c r="B4"><v>200</v></c></row>` +
			`</sheetData><tableParts count="1"><tablePart r:id="rId1"/></tableParts></worksheet>`,
		"xl/worksheets/_rels/sheet1.xml.rels": xmlHeader +
			`<Relationships xmlns="` + nsPkgRels + `">` +
			`<Relationship Id="rId1" Type="` + nsRelationships + `/table" Target="../tables/table1.xml"/>` +
			`</Relationships>`,
		"xl/tables/table1.xml": xmlHeader +
			`<table xmlns="` + nsSpreadsheetML + `" id="1" name="Orders" displayName="Orders" ` +
			`ref="A1:B4" totalsRowCount="1"><autoFilter ref="A1:B3"/>` +
			`<tableColumns count="2"><tableColumn id="1" name="Qty"/><tableColumn id="2" name="Price"/>` +
			`</tableColumns></table>`,
	}
	data := zipBytes(t, parts)
	wb, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	tbl, ok := wb.Table("orders")
	if !ok || tbl.R1 != 0 || tbl.R2 != 3 || tbl.C1 != 0 || tbl.C2 != 1 ||
		tbl.HeaderRows != 1 || tbl.TotalsRows != 1 || len(tbl.Columns) != 2 {
		t.Fatalf("Table(orders) = %+v, %v", tbl, ok)
	}
	mustCalc(t, wb)
	if v := wb.Get(coord(0, 0, 3)); v.Type != cell.TypeNumber || v.Num != 3 {
		t.Errorf("D1 = %+v, want 3", v)
	}
	if v := wb.Get(coord(0, 1, 3)); v.Type != cell.TypeNumber || v.Num != 200 {
		t.Errorf("D2 = %+v, want 200", v)
	}
	if v := wb.Get(coord(0, 2, 3)); v.Type != cell.TypeNumber || v.Num != 33 {
		t.Errorf("D3 = %+v, want 33", v)
	}
}

func TestSaveOpen(t *testing.T) {
	wb := engine.New()
	if err := wb.SetFormula(coord(0, 0, 0), "=2+3"); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, wb)

	path := filepath.Join(t.TempDir(), "book.xlsx")
	if err := Save(wb, path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	wb2, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 0, 0)); v.Num != 5 {
		t.Errorf("A1 = %+v, want 5", v)
	}
}

func TestDate1904RoundTrip(t *testing.T) {
	wb := engine.New()
	wb.SetDate1904(true)
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(43830)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 0, 1), "=DATE(2024,1,1)"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 0, 2), `=TEXT(A1,"yyyy-mm-dd")`); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, wb)
	if v := wb.Get(coord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 43830 {
		t.Fatalf("B1 = %+v, want 43830", v)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !wb2.Date1904() {
		t.Fatal("date1904 flag did not survive the round trip")
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 43830 {
		t.Errorf("B1 = %+v, want 43830", v)
	}
	v := wb2.Get(coord(0, 0, 2))
	if v.Type != cell.TypeString || wb2.String(v.Handle) != "2024-01-01" {
		t.Errorf("C1 = %+v, want \"2024-01-01\"", v)
	}
}

func zipBytes(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %q: %v", name, err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatalf("zip write %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestReadSharedStringsAndFallback(t *testing.T) {
	parts := map[string]string{
		"xl/workbook.xml": xmlHeader +
			`<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": xmlHeader +
			`<Relationships xmlns="` + nsPkgRels + `">` +
			`<Relationship Id="rId1" Type="` + nsRelationships + `/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`,
		"xl/sharedStrings.xml": xmlHeader + `<sst xmlns="` + nsSpreadsheetML + `">` +
			`<si><t>hello</t></si>` +
			`<si><r><t>ric</t></r><r><t>h</t></r></si>` +
			`</sst>`,
		"xl/worksheets/sheet1.xml": xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
			`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row>` +
			`<row r="2">` +
			`<c r="A2"><f>1+2</f><v>3</v></c>` +
			`<c r="B2" t="b"><v>1</v></c>` +
			`<c r="C2" t="e"><v>#DIV/0!</v></c>` +
			`<c r="D2"><v>4.5</v></c>` +
			`<c r="E2"><f>UNSUPPORTEDFN(1)</f><v>42</v></c>` +
			`</row></sheetData></worksheet>`,
	}
	data := zipBytes(t, parts)

	wb, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if sheets := wb.Sheets(); len(sheets) != 1 || sheets[0].Name != "S1" {
		t.Fatalf("sheets = %+v", sheets)
	}

	v := wb.Get(coord(0, 0, 0))
	if v.Type != cell.TypeString || wb.String(v.Handle) != "hello" {
		t.Errorf("A1 = %+v", v)
	}
	v = wb.Get(coord(0, 0, 1))
	if v.Type != cell.TypeString || wb.String(v.Handle) != "rich" {
		t.Errorf("B1 (rich text) = %+v", v)
	}
	if v := wb.Get(coord(0, 1, 1)); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("B2 = %+v", v)
	}
	if v := wb.Get(coord(0, 1, 2)); v.Type != cell.TypeError || v.Err != cell.ErrDiv0 {
		t.Errorf("C2 = %+v", v)
	}
	if v := wb.Get(coord(0, 1, 3)); v.Type != cell.TypeNumber || v.Num != 4.5 {
		t.Errorf("D2 = %+v", v)
	}
	// Unsupported formula falls back to the cached value.
	if v := wb.Get(coord(0, 1, 4)); v.Type != cell.TypeNumber || v.Num != 42 {
		t.Errorf("E2 fallback = %+v, want 42", v)
	}

	mustCalc(t, wb)
	if v := wb.Get(coord(0, 1, 0)); v.Num != 3 {
		t.Errorf("A2 = %+v, want 3", v)
	}
	if txt, ok := wb.FormulaText(coord(0, 1, 0)); !ok || txt != "1+2" {
		t.Errorf("A2 formula = (%q,%v)", txt, ok)
	}
}
