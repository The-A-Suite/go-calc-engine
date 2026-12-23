package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

const v19ThemeXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Test Theme">` +
	`<a:themeElements><a:clrScheme name="Custom">` +
	`<a:dk1><a:sysClr val="windowText" lastClr="111111"/></a:dk1>` +
	`<a:lt1><a:sysClr val="window" lastClr="FFFFFF"/></a:lt1>` +
	`<a:dk2><a:srgbClr val="223344"/></a:dk2>` +
	`<a:lt2><a:srgbClr val="DDEEFF"/></a:lt2>` +
	`<a:accent1><a:srgbClr val="FF0000"/></a:accent1>` +
	`<a:accent2><a:srgbClr val="00FF00"/></a:accent2>` +
	`<a:accent3><a:srgbClr val="0000FF"/></a:accent3>` +
	`<a:accent4><a:srgbClr val="FFFF00"/></a:accent4>` +
	`<a:accent5><a:srgbClr val="00FFFF"/></a:accent5>` +
	`<a:accent6><a:srgbClr val="FF00FF"/></a:accent6>` +
	`<a:hlink><a:srgbClr val="0563C1"/></a:hlink>` +
	`<a:folHlink><a:srgbClr val="954F72"/></a:folHlink>` +
	`</a:clrScheme></a:themeElements></a:theme>`

const v19ThemeStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
	`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font>` +
	`<font><b/><color theme="4"/><name val="Calibri"/></font></fonts>` +
	`<fills count="2"><fill><patternFill patternType="none"/></fill>` +
	`<fill><patternFill patternType="solid"><fgColor theme="4" tint="0.5"/><bgColor indexed="64"/></patternFill></fill></fills>` +
	`<borders count="2"><border><left/><right/><top/><bottom/><diagonal/></border>` +
	`<border><left style="thin"><color indexed="2"/></left><right/><top/><bottom/><diagonal/></border></borders>` +
	`<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>` +
	`<xf numFmtId="0" fontId="1" fillId="1" borderId="1" applyFont="1" applyFill="1" applyBorder="1"/></cellXfs>` +
	`<dxfs count="1"><dxf><font><color theme="4"/></font>` +
	`<fill><patternFill patternType="solid"><bgColor indexed="2"/></patternFill></fill></dxf></dxfs>` +
	`<colors><indexedColors><rgbColor rgb="FF000000"/><rgbColor rgb="FFFFFFFF"/><rgbColor rgb="FF112233"/></indexedColors></colors>` +
	`</styleSheet>`

func v19ThemeWorkbook(t *testing.T) []byte {
	t.Helper()
	parts := map[string][]byte{
		"[Content_Types].xml": []byte(xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
			`<Override PartName="/xl/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>` +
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
			`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>` +
			`</Relationships>`),
		"xl/theme/theme1.xml": []byte(v19ThemeXML),
		"xl/styles.xml":       []byte(v19ThemeStyles),
		"xl/worksheets/sheet1.xml": []byte(xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `">` +
			`<sheetData><row r="1"><c r="A1" s="1"><v>5</v></c></row></sheetData>` +
			`<conditionalFormatting sqref="A1"><cfRule type="cellIs" operator="greaterThan" dxfId="0" priority="1"><formula>0</formula></cfRule></conditionalFormatting>` +
			`<conditionalFormatting sqref="A1"><cfRule type="colorScale" priority="2"><colorScale><cfvo type="min"/><cfvo type="max"/>` +
			`<color theme="4"/><color indexed="2"/></colorScale></cfRule></conditionalFormatting>` +
			`</worksheet>`),
	}
	return buildZip(t, parts)
}

func TestThemeAndIndexedColorsXLSXRoundTrip(t *testing.T) {
	raw := v19ThemeWorkbook(t)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	theme := wb.Theme()
	if theme.Name != "Test Theme" || theme.Colors[0] != "#FFFFFF" || theme.Colors[1] != "#111111" ||
		theme.Colors[2] != "#DDEEFF" || theme.Colors[3] != "#223344" || theme.Colors[4] != "#FF0000" ||
		theme.Colors[10] != "#0563C1" || theme.Colors[11] != "#954F72" {
		t.Fatalf("parsed theme = %+v", theme)
	}
	spec, ok := wb.StyleSpecAt(coord(0, 0, 0))
	if !ok || !spec.Bold || spec.FontColor != "#FF0000" || spec.FillColor != "#FF8080" ||
		spec.Borders.Left.Color != "#112233" {
		t.Fatalf("resolved theme style = %+v, %v", spec, ok)
	}
	snap := wb.PublishSnapshot()
	if snap.Theme != theme {
		t.Fatalf("snapshot theme = %+v", snap.Theme)
	}
	if spec, ok := snap.StyleSpecAt(coord(0, 0, 0)); !ok || spec.FontColor != "#FF0000" ||
		spec.FillColor != "#FF8080" || spec.Borders.Left.Color != "#112233" {
		t.Fatalf("snapshot resolved style = %+v, %v", spec, ok)
	}
	var dxf engine.ConditionalFormatStyle
	var scale *engine.ColorScaleRule
	for _, cf := range wb.ConditionalFormats() {
		switch cf.Type {
		case engine.ConditionalCellValue:
			dxf = cf.Style
		case engine.ConditionalColorScale:
			scale = cf.ColorScale
		}
	}
	if dxf.FontColor != "#FF0000" || dxf.FillColor != "#112233" {
		t.Fatalf("resolved dxf style = %+v", dxf)
	}
	if scale == nil || scale.MinColor != "#FF0000" || scale.MaxColor != "#112233" {
		t.Fatalf("resolved color scale = %+v", scale)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	if got := zipPart(t, out, "xl/theme/theme1.xml"); got != v19ThemeXML {
		t.Fatalf("theme part changed on write:\n%s", got)
	}
	if got := zipPart(t, out, "xl/styles.xml"); got != v19ThemeStyles {
		t.Fatalf("untouched styles.xml changed on write:\n%s", got)
	}
	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Theme() != theme {
		t.Fatalf("reloaded theme = %+v", reloaded.Theme())
	}
	if spec, _ := reloaded.StyleSpecAt(coord(0, 0, 0)); spec.FontColor != "#FF0000" ||
		spec.FillColor != "#FF8080" || spec.Borders.Left.Color != "#112233" {
		t.Fatalf("reloaded resolved style = %+v", spec)
	}

	out2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	if got := zipPart(t, out2, "xl/styles.xml"); got != v19ThemeStyles {
		t.Fatalf("styles.xml not idempotent:\n%s", got)
	}
	if got := zipPart(t, out2, "xl/theme/theme1.xml"); got != v19ThemeXML {
		t.Fatalf("theme part not idempotent:\n%s", got)
	}
}

func TestThemeStyleEditPreservesReferencesXLSX(t *testing.T) {
	raw := v19ThemeWorkbook(t)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	spec, ok := wb.StyleSpecAt(coord(0, 0, 0))
	if !ok {
		t.Fatal("missing imported style")
	}
	if spec.FontColorRef != (engine.ColorRef{Kind: engine.ColorRefTheme, Index: 4}) ||
		spec.FillColorRef != (engine.ColorRef{Kind: engine.ColorRefTheme, Index: 4, Tint: 0.5}) ||
		spec.Borders.Left.ColorRef != (engine.ColorRef{Kind: engine.ColorRefIndexed, Index: 2}) {
		t.Fatalf("imported refs = %+v", spec)
	}
	spec.NumberFormat = "0.00"
	spec.Italic = true
	if err := wb.SetStyleSpec(1, spec); err != nil {
		t.Fatal(err)
	}
	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	styles := zipPart(t, out, "xl/styles.xml")
	if !strings.Contains(styles, `<color theme="4"/>`) ||
		!strings.Contains(styles, `<fgColor theme="4" tint="0.5"/>`) ||
		!strings.Contains(styles, `<color indexed="2"/>`) {
		t.Fatalf("theme/indexed refs were not preserved:\n%s", styles)
	}
	if strings.Contains(styles, `<color rgb=`) || strings.Contains(styles, `<fgColor rgb=`) {
		t.Fatalf("theme/indexed refs converted to RGB:\n%s", styles)
	}
	if !strings.Contains(styles, `<i/>`) || !strings.Contains(styles, `formatCode="0.00"`) {
		t.Fatalf("style edit missing:\n%s", styles)
	}
	if got := zipPart(t, out, "xl/theme/theme1.xml"); got != v19ThemeXML {
		t.Fatalf("theme part changed after style edit:\n%s", got)
	}
	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	reread, ok := reloaded.StyleSpecAt(coord(0, 0, 0))
	if !ok || reread.NumberFormat != "0.00" || !reread.Italic ||
		reread.FontColor != "#FF0000" || reread.FillColor != "#FF8080" ||
		reread.Borders.Left.Color != "#112233" {
		t.Fatalf("reloaded style = %+v, %v", reread, ok)
	}
	if reread.FontColorRef != spec.FontColorRef || reread.FillColorRef != spec.FillColorRef ||
		reread.Borders.Left.ColorRef != spec.Borders.Left.ColorRef {
		t.Fatalf("reloaded refs = %+v", reread)
	}
	out2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	if got := zipPart(t, out2, "xl/styles.xml"); got != styles {
		t.Fatalf("edited styles.xml not idempotent:\nfirst=%s\nsecond=%s", styles, got)
	}
}

func TestThemeAuthoringXLSX(t *testing.T) {
	// Existing theme part is updated in place when the palette changes.
	raw := v19ThemeWorkbook(t)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	theme := engine.DefaultTheme()
	theme.Name = "Authored"
	theme.Colors[4] = "#123456"
	if err := wb.SetTheme(theme); err != nil {
		t.Fatal(err)
	}
	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	themePart := zipPart(t, out, "xl/theme/theme1.xml")
	if !strings.Contains(themePart, `name="Authored"`) ||
		!strings.Contains(themePart, `<a:accent1><a:srgbClr val="123456"/></a:accent1>`) ||
		strings.Contains(themePart, `<a:accent1><a:srgbClr val="FF0000"/></a:accent1>`) {
		t.Fatalf("updated theme part = %s", themePart)
	}
	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Theme() != theme {
		t.Fatalf("reloaded theme = %+v, want %+v", reloaded.Theme(), theme)
	}
	if spec, _ := reloaded.StyleSpecAt(coord(0, 0, 0)); spec.FontColor != "#123456" {
		t.Fatalf("theme style not re-resolved: %+v", spec)
	}
	out2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	if got := zipPart(t, out2, "xl/theme/theme1.xml"); got != themePart {
		t.Fatalf("theme part not idempotent:\nfirst=%s\nsecond=%s", themePart, got)
	}

	// A new workbook gets a generated theme part, relationship, and content type.
	fresh := engine.New()
	freshTheme := engine.DefaultTheme()
	freshTheme.Name = "Fresh"
	freshTheme.Colors[5] = "#ABCDEF"
	if err := fresh.SetTheme(freshTheme); err != nil {
		t.Fatal(err)
	}
	freshOut, err := Marshal(fresh)
	if err != nil {
		t.Fatal(err)
	}
	freshPart := zipPart(t, freshOut, "xl/theme/theme1.xml")
	if !strings.Contains(freshPart, `name="Fresh"`) ||
		!strings.Contains(freshPart, `<a:accent2><a:srgbClr val="ABCDEF"/></a:accent2>`) ||
		!strings.Contains(freshPart, `<a:fontScheme`) || !strings.Contains(freshPart, `<a:fmtScheme`) {
		t.Fatalf("generated theme part = %s", freshPart)
	}
	if rels := zipPart(t, freshOut, "xl/_rels/workbook.xml.rels"); !strings.Contains(rels, `relationships/theme" Target="theme/theme1.xml"`) {
		t.Fatalf("missing theme relationship: %s", rels)
	}
	if types := zipPart(t, freshOut, "[Content_Types].xml"); !strings.Contains(types,
		`<Override PartName="/xl/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>`) {
		t.Fatalf("missing theme content type: %s", types)
	}
	freshReloaded, err := Read(bytes.NewReader(freshOut), int64(len(freshOut)))
	if err != nil {
		t.Fatal(err)
	}
	if freshReloaded.Theme() != freshTheme {
		t.Fatalf("reloaded fresh theme = %+v", freshReloaded.Theme())
	}
}

func TestUpdateThemeXMLPreservesOtherSchemes(t *testing.T) {
	original := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Old">` +
		`<a:themeElements><a:clrScheme name="Old">` +
		`<a:dk1><a:srgbClr val="000000"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>` +
		`<a:dk2><a:srgbClr val="111111"/></a:dk2><a:lt2><a:srgbClr val="EEEEEE"/></a:lt2>` +
		`<a:accent1><a:srgbClr val="111111"/></a:accent1><a:accent2><a:srgbClr val="222222"/></a:accent2>` +
		`<a:accent3><a:srgbClr val="333333"/></a:accent3><a:accent4><a:srgbClr val="444444"/></a:accent4>` +
		`<a:accent5><a:srgbClr val="555555"/></a:accent5><a:accent6><a:srgbClr val="666666"/></a:accent6>` +
		`<a:hlink><a:srgbClr val="777777"/></a:hlink><a:folHlink><a:srgbClr val="888888"/></a:folHlink>` +
		`</a:clrScheme><a:fontScheme name="KeepMe"><a:majorFont><a:latin typeface="Custom"/></a:majorFont></a:fontScheme>` +
		`<a:fmtScheme name="KeepFormat"/></a:themeElements></a:theme>`
	theme := engine.DefaultTheme()
	theme.Name = "New"
	theme.Colors[4] = "#FF00FF"
	updated := updateThemeXML([]byte(original), theme)
	if !strings.Contains(updated, `name="New"`) ||
		!strings.Contains(updated, `<a:accent1><a:srgbClr val="FF00FF"/></a:accent1>`) ||
		!strings.Contains(updated, `<a:fontScheme name="KeepMe"><a:majorFont><a:latin typeface="Custom"/></a:majorFont></a:fontScheme>`) ||
		!strings.Contains(updated, `<a:fmtScheme name="KeepFormat"/>`) {
		t.Fatalf("updated theme = %s", updated)
	}
}

func TestThemeStyleEditXLSXRoundTrip(t *testing.T) {
	raw := v19ThemeWorkbook(t)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if err := wb.SetStyleSpec(1, engine.CellStyleSpec{
		NumberFormat: "0.00",
		Bold:         true,
		Italic:       true,
		FontColor:    "#0000FF",
		FillColor:    "#00FF00",
	}); err != nil {
		t.Fatal(err)
	}
	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	styles := zipPart(t, out, "xl/styles.xml")
	if !strings.Contains(styles, `rgb="FF0000FF"`) || !strings.Contains(styles, `rgb="FF00FF00"`) ||
		!strings.Contains(styles, `formatCode="0.00"`) || !strings.Contains(styles, `<i/>`) {
		t.Fatalf("edited theme style missing resolved RGB records:\n%s", styles)
	}
	if got := zipPart(t, out, "xl/theme/theme1.xml"); got != v19ThemeXML {
		t.Fatalf("theme part changed after style edit:\n%s", got)
	}
	if sheet := zipPart(t, out, "xl/worksheets/sheet1.xml"); !strings.Contains(sheet, `<conditionalFormatting sqref="A1:A1">`) ||
		!strings.Contains(sheet, `rgb="FFFF0000"`) {
		t.Fatalf("conditional formatting lost after style edit:\n%s", sheet)
	}

	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	spec, ok := reloaded.StyleSpecAt(coord(0, 0, 0))
	if !ok || spec.NumberFormat != "0.00" || !spec.Bold || !spec.Italic ||
		spec.FontColor != "#0000FF" || spec.FillColor != "#00FF00" {
		t.Fatalf("reloaded edited style = %+v, %v", spec, ok)
	}
	if reloaded.Theme().Name != "Test Theme" {
		t.Fatalf("reloaded theme name = %q", reloaded.Theme().Name)
	}
	if err := reloaded.SetValue(coord(0, 0, 0), cell.NewNumber(7)); err != nil {
		t.Fatalf("reloaded workbook edit: %v", err)
	}
	out2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	if got := zipPart(t, out2, "xl/styles.xml"); got != styles {
		t.Fatalf("edited styles.xml not idempotent:\nfirst=%s\nsecond=%s", styles, got)
	}
}
