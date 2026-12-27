package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestNamedCellStylesAndInheritanceXLSXRoundTrip(t *testing.T) {
	const importedStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<numFmts count="1"><numFmt numFmtId="164" formatCode="0.000"/></numFmts>` +
		`<fonts count="3"><font><sz val="11"/><name val="Calibri"/></font>` +
		`<font><b/><sz val="14"/><color rgb="FFFF0000"/><name val="Calibri"/></font>` +
		`<font><i/><sz val="11"/><color rgb="FF0000FF"/><name val="Calibri"/></font></fonts>` +
		`<fills count="3"><fill><patternFill patternType="none"/></fill>` +
		`<fill><patternFill patternType="gray125"/></fill>` +
		`<fill><patternFill patternType="solid"><fgColor rgb="FF00FF00"/><bgColor indexed="64"/></patternFill></fill></fills>` +
		`<borders count="2"><border><left/><right/><top/><bottom/><diagonal/></border>` +
		`<border><left style="thin"><color rgb="FF000000"/></left><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellStyleXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>` +
		`<xf numFmtId="164" fontId="1" fillId="2" borderId="1" applyNumberFormat="1" applyFont="1" applyFill="1" applyBorder="1">` +
		`<alignment horizontal="center" wrapText="1"/><protection locked="0"/></xf></cellStyleXfs>` +
		`<cellXfs count="3"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
		`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="1" applyNumberFormat="0" applyFont="0" applyFill="0" applyBorder="0" applyAlignment="0" applyProtection="0"/>` +
		`<xf numFmtId="0" fontId="2" fillId="0" borderId="0" xfId="1" applyNumberFormat="0" applyFont="1" applyFill="0" applyBorder="0" applyAlignment="0" applyProtection="0"/></cellXfs>` +
		`<cellStyles count="2"><cellStyle name="Normal" xfId="0" builtinId="0"/>` +
		`<cellStyle name="Heading 1" xfId="1" builtinId="16" customBuiltin="1"/></cellStyles>` +
		`</styleSheet>`

	wb := engine.New()
	wb.SetStyles([]byte(importedStyles), []string{"General", "General", "General"})
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(1.5)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(coord(0, 0, 0), 1); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(coord(0, 0, 1), 2); err != nil {
		t.Fatal(err)
	}
	base, ok := wb.BaseStyleSpec(1)
	if !ok {
		t.Fatal("missing base style 1")
	}
	base.FillColor = "#112233"
	base.NumberFormat = "0.0"
	if err := wb.SetBaseStyleSpec(1, base); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetNamedCellStyle(engine.NamedCellStyle{
		Name: "Title", XfID: 1, BuiltinID: 15, HasBuiltinID: true,
	}); err != nil {
		t.Fatal(err)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	styles := string(unzipAll(t, data)["xl/styles.xml"])
	for _, want := range []string{
		`<cellStyleXfs count="2">`, `formatCode="0.0"`, `FF112233`,
		`<cellStyles count="3">`, `<cellStyle name="Title" xfId="1" builtinId="15"/>`,
		`xfId="1" applyNumberFormat="0" applyFont="0"`,
	} {
		if !strings.Contains(styles, want) {
			t.Errorf("styles.xml missing %q:\n%s", want, styles)
		}
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := reloaded.BaseStyleSpec(1); !ok || got.FillColor != "#112233" ||
		got.NumberFormat != "0.0" || !got.Bold || !got.Unlocked || got.HAlign != "center" {
		t.Fatalf("reloaded base style = %+v ok=%v", got, ok)
	}
	if got, ok := reloaded.NamedCellStyle("Title"); !ok || got.XfID != 1 || got.BuiltinID != 15 {
		t.Fatalf("reloaded named style = %+v ok=%v", got, ok)
	}
	if len(reloaded.NamedCellStyles()) != 3 {
		t.Fatalf("reloaded named styles = %+v", reloaded.NamedCellStyles())
	}
	if reloaded.NumberFormat(1) != "0.0" || reloaded.NumberFormat(2) != "0.0" {
		t.Fatalf("reloaded inherited formats = %q / %q", reloaded.NumberFormat(1), reloaded.NumberFormat(2))
	}
	if spec, ok := reloaded.StyleSpecAt(coord(0, 0, 0)); !ok || spec.FillColor != "#112233" ||
		spec.NumberFormat != "0.0" || !spec.Bold || !spec.Unlocked {
		t.Fatalf("reloaded inherited style = %+v ok=%v", spec, ok)
	}
	if spec, ok := reloaded.StyleSpecAt(coord(0, 0, 1)); !ok || spec.FillColor != "#112233" ||
		spec.FontColor != "#0000FF" || !spec.Italic {
		t.Fatalf("reloaded overridden style = %+v ok=%v", spec, ok)
	}
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	if styles2 := string(unzipAll(t, data2)["xl/styles.xml"]); styles2 != styles {
		t.Fatalf("styles.xml not idempotent:\nfirst=%s\nsecond=%s", styles, styles2)
	}
}

func TestAddedNamedCellStyleXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	xfid, err := wb.AddBaseStyleSpec(engine.CellStyleSpec{
		Bold: true, FontSize: 14, FontColor: "#1B4332", FillColor: "#D8F3DC",
		HAlign: "center",
	})
	if err != nil {
		t.Fatalf("AddBaseStyleSpec: %v", err)
	}
	if err := wb.SetNamedCellStyle(engine.NamedCellStyle{Name: "Accent", XfID: xfid}); err != nil {
		t.Fatalf("SetNamedCellStyle: %v", err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	styles := string(unzipAll(t, data)["xl/styles.xml"])
	for _, want := range []string{
		`<cellStyleXfs count="2">`, `<cellStyles count="2">`,
		`<cellStyle name="Accent" xfId="1"/>`,
	} {
		if !strings.Contains(styles, want) {
			t.Errorf("styles.xml missing %q:\n%s", want, styles)
		}
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := reloaded.NamedCellStyle("Accent"); !ok || got.XfID != xfid {
		t.Fatalf("reloaded named style = %+v ok=%v", got, ok)
	}
	base, ok := reloaded.BaseStyleSpec(xfid)
	if !ok || !base.Bold || base.FontSize != 14 || base.FontColor != "#1B4332" ||
		base.FillColor != "#D8F3DC" || base.HAlign != "center" {
		t.Fatalf("reloaded base style = %+v ok=%v", base, ok)
	}
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	if styles2 := string(unzipAll(t, data2)["xl/styles.xml"]); styles2 != styles {
		t.Fatalf("styles.xml not idempotent:\nfirst=%s\nsecond=%s", styles, styles2)
	}
}

func TestProtectedRangeSecurityDescriptorXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	sec := "O:abc+def/123="
	id, err := wb.SetProtectedRange(engine.ProtectedRange{
		Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 1,
		Name:               "Inputs",
		PasswordHash:       engine.LegacyPasswordHash("secret"),
		SecurityDescriptor: sec,
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	sheet := zipPart(t, data, "xl/worksheets/sheet1.xml")
	for _, want := range []string{
		`<protectedRanges count="1">`,
		`name="Inputs"`,
		`securityDescriptor="` + sec + `"`,
		`sqref="A1:B2"`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet XML missing %q:\n%s", want, sheet)
		}
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	prs := reloaded.ProtectedRanges()
	if len(prs) != 1 || prs[0].ID != id || prs[0].Name != "Inputs" ||
		prs[0].SecurityDescriptor != sec || !prs[0].PasswordHash.Verify("secret") {
		t.Fatalf("reloaded protected ranges = %+v", prs)
	}
	for _, raw := range reloaded.PackageExtras().SheetElements[0] {
		if elementLocalName(raw) == "protectedRanges" {
			t.Fatalf("modeled protectedRanges remained in extras: %s", raw)
		}
	}
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	sheet2 := zipPart(t, data2, "xl/worksheets/sheet1.xml")
	if strings.Count(sheet2, "<protectedRanges") != 1 || !strings.Contains(sheet2, `securityDescriptor="`+sec+`"`) {
		t.Fatalf("second save protectedRanges XML:\n%s", sheet2)
	}
	reloaded2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	if prs := reloaded2.ProtectedRanges(); len(prs) != 1 || prs[0].SecurityDescriptor != sec {
		t.Fatalf("second reload protected ranges = %+v", prs)
	}
}

func TestUnsupportedConditionalAndProtectedRangeShapesPreservedVerbatim(t *testing.T) {
	sheet := xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
		`<row r="1"><c r="A1"><v>1</v></c></row></sheetData>` +
		`<conditionalFormatting sqref="A1"><cfRule type="futureRule" priority="1"/></conditionalFormatting>` +
		`<protectedRanges count="1"><protectedRange sqref="A1" name="Keep">` +
		`<extLst><x:ext xmlns:x="urn:test"/></extLst></protectedRange></protectedRanges></worksheet>`
	raw := buildZip(t, minimalWorkbookParts(sheet, nil))
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.ConditionalFormats()) != 0 {
		t.Fatalf("unsupported conditional formatting modeled: %+v", wb.ConditionalFormats())
	}
	if len(wb.ProtectedRanges()) != 0 {
		t.Fatalf("unsupported protected range modeled: %+v", wb.ProtectedRanges())
	}
	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outSheet := zipPart(t, out, "xl/worksheets/sheet1.xml")
	for _, want := range []string{
		`<cfRule type="futureRule" priority="1"/>`,
		`<protectedRange sqref="A1" name="Keep"><extLst><x:ext xmlns:x="urn:test"/></extLst></protectedRange>`,
	} {
		if !strings.Contains(outSheet, want) {
			t.Fatalf("unsupported shape not preserved %q:\n%s", want, outSheet)
		}
	}
}

func TestStylesConditionalFormattingAndProtectedRangesXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(12.5)); err != nil {
		t.Fatal(err)
	}
	styleIdx, err := wb.SetCellStyleSpec(coord(0, 0, 0), engine.CellStyleSpec{
		NumberFormat: "0.00",
		Bold:         true,
		FontSize:     13,
		FontColor:    "#FF0000",
		FillColor:    "#00FF00",
		HAlign:       "center",
		WrapText:     true,
		Borders:      engine.CellBorders{Bottom: engine.BorderLine{Style: "thin", Color: "#0000FF"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if styleIdx != 1 {
		t.Fatalf("style index = %d", styleIdx)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 0,
		Type: engine.ConditionalCellValue, Operator: engine.ConditionalGreaterThan,
		Formula1: "10",
		Style:    engine.ConditionalFormatStyle{FillColor: "#FFFF00", Bold: true},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 1, R2: 1, C2: 1,
		Type: engine.ConditionalExpression, Formula1: "=B1>0",
		Style: engine.ConditionalFormatStyle{FontColor: "#112233", Italic: true},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 2, R2: 2, C2: 2,
		Type: engine.ConditionalColorScale,
		ColorScale: &engine.ColorScaleRule{
			MinType: "min", MinColor: "#FF0000",
			MaxType: "max", MaxColor: "#00FF00",
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 3, R2: 2, C2: 3,
		Type: engine.ConditionalFormatDataBar,
		DataBar: &engine.DataBarRule{
			MinType: "min", MaxType: "max", Color: "#0000FF", ShowValue: false,
		},
	}); err != nil {
		t.Fatal(err)
	}
	hash := engine.LegacyPasswordHash("secret")
	if _, err := wb.SetProtectedRange(engine.ProtectedRange{
		Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 2,
		Name: "Inputs", PasswordHash: hash,
	}); err != nil {
		t.Fatal(err)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	styles := string(parts["xl/styles.xml"])
	for _, want := range []string{
		`<numFmts`, `formatCode="0.00"`, `<fonts`, `<fills`, `<borders`,
		`<cellXfs`, `applyNumberFormat="1"`, `<dxfs`, `<dxf>`,
		`<alignment horizontal="center" wrapText="1"/>`,
	} {
		if !strings.Contains(styles, want) {
			t.Errorf("styles.xml missing %q:\n%s", want, styles)
		}
	}
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	for _, want := range []string{
		`<conditionalFormatting sqref="A1:A2">`, `type="cellIs"`, `dxfId="0"`,
		`<conditionalFormatting sqref="B1:B2">`, `type="expression"`,
		`type="colorScale"`, `type="dataBar"`, `showValue="0"`,
		`<protectedRanges count="1">`, `name="Inputs"`, `sqref="A1:C3"`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet XML missing %q:\n%s", want, sheet)
		}
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.CellStyle(coord(0, 0, 0)) != 1 || reloaded.NumberFormat(1) != "0.00" {
		t.Fatalf("reloaded style = %d format %q", reloaded.CellStyle(coord(0, 0, 0)), reloaded.NumberFormat(1))
	}
	if res, err := reloaded.Display(coord(0, 0, 0)); err != nil || res.Text != "12.50" {
		t.Fatalf("reloaded Display = %+v err=%v", res, err)
	}
	cfs := reloaded.ConditionalFormats()
	if len(cfs) != 4 {
		t.Fatalf("reloaded conditional formats = %+v", cfs)
	}
	byType := make(map[engine.ConditionalFormatType]engine.ConditionalFormat)
	for _, cf := range cfs {
		byType[cf.Type] = cf
	}
	cellVal := byType[engine.ConditionalCellValue]
	if cellVal.Operator != engine.ConditionalGreaterThan || cellVal.Formula1 != "=10" && cellVal.Formula1 != "10" ||
		cellVal.Style.FillColor != "#FFFF00" || !cellVal.Style.Bold {
		t.Fatalf("cellValue rule = %+v", cellVal)
	}
	expr := byType[engine.ConditionalExpression]
	if expr.Formula1 != "=B1>0" || expr.Style.FontColor != "#112233" || !expr.Style.Italic {
		t.Fatalf("expression rule = %+v", expr)
	}
	scale := byType[engine.ConditionalColorScale]
	if scale.ColorScale == nil || scale.ColorScale.MinColor != "#FF0000" || scale.ColorScale.MaxColor != "#00FF00" {
		t.Fatalf("color scale rule = %+v", scale)
	}
	bar := byType[engine.ConditionalFormatDataBar]
	if bar.DataBar == nil || bar.DataBar.Color != "#0000FF" || bar.DataBar.ShowValue {
		t.Fatalf("data bar rule = %+v", bar)
	}
	if st := reloaded.ConditionalStyleAt(coord(0, 0, 0)); st.FillColor != "#FFFF00" || !st.Bold {
		t.Fatalf("reloaded ConditionalStyleAt = %+v", st)
	}
	prs := reloaded.ProtectedRanges()
	if len(prs) != 1 || prs[0].Name != "Inputs" || prs[0].R1 != 0 || prs[0].C2 != 2 || !prs[0].PasswordHash.Verify("secret") {
		t.Fatalf("reloaded protected ranges = %+v", prs)
	}
	for _, raw := range reloaded.PackageExtras().SheetElements[0] {
		name := elementLocalName(raw)
		if name == "conditionalFormatting" || name == "protectedRanges" {
			t.Fatalf("modeled element remained in extras: %s", raw)
		}
	}

	// Second round-trip keeps modeled rules without duplicating dxfs.
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	styles2 := string(unzipAll(t, data2)["xl/styles.xml"])
	if strings.Count(styles2, "<dxf>") != strings.Count(styles, "<dxf>") {
		t.Fatalf("dxfs duplicated on second save:\nfirst=%s\nsecond=%s", styles, styles2)
	}
	reloaded2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded2.ConditionalFormats()) != 4 || len(reloaded2.ProtectedRanges()) != 1 {
		t.Fatalf("second reload CF=%d PR=%d", len(reloaded2.ConditionalFormats()), len(reloaded2.ProtectedRanges()))
	}
}
