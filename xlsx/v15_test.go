package xlsx

import (
	"bytes"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

func TestImportedStyleEditingXLSXRoundTrip(t *testing.T) {
	const importedStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<numFmts count="1"><numFmt numFmtId="164" formatCode="0.00"/></numFmts>` +
		`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font>` +
		`<font><b/><sz val="14"/><color rgb="FFFF0000"/><name val="Calibri"/></font></fonts>` +
		`<fills count="2"><fill><patternFill patternType="none"/></fill>` +
		`<fill><patternFill patternType="solid"><fgColor rgb="FF00FF00"/><bgColor indexed="64"/></patternFill></fill></fills>` +
		`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
		`<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
		`<xf numFmtId="164" fontId="1" fillId="1" borderId="0" xfId="0" applyNumberFormat="1" applyFont="1" applyFill="1"/></cellXfs>` +
		`</styleSheet>`
	wb := engine.New()
	wb.SetStyles([]byte(importedStyles), []string{"General", "0.00"})
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(12.5)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(coord(0, 0, 0), 1); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetStyleSpec(1, engine.CellStyleSpec{
		NumberFormat: "0.0",
		Bold:         true,
		Italic:       true,
		FillColor:    "#0000FF",
		HAlign:       "right",
		WrapText:     true,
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
		`<cellXfs count="2">`,
		`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>`,
		`formatCode="0.0"`, `<i/>`, `FF0000FF`,
		`<alignment horizontal="right" wrapText="1"/>`,
	} {
		if !strings.Contains(styles, want) {
			t.Errorf("edited styles.xml missing %q:\n%s", want, styles)
		}
	}
	if strings.Count(styles, "<xf ") != 3 {
		t.Fatalf("expected 1 cellStyleXfs + 2 cellXfs entries, got:\n%s", styles)
	}
	if !strings.Contains(string(parts["xl/worksheets/sheet1.xml"]), `<c r="A1" s="1">`) {
		t.Fatalf("cell style index lost:\n%s", parts["xl/worksheets/sheet1.xml"])
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	spec, ok := reloaded.StyleSpecAt(coord(0, 0, 0))
	if !ok || spec.NumberFormat != "0.0" || !spec.Bold || !spec.Italic ||
		spec.FillColor != "#0000FF" || spec.HAlign != "right" || !spec.WrapText {
		t.Fatalf("reloaded edited style = %+v ok=%v", spec, ok)
	}
	if reloaded.NumberFormat(1) != "0.0" {
		t.Fatalf("reloaded NumberFormat(1) = %q", reloaded.NumberFormat(1))
	}
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	styles2 := string(unzipAll(t, data2)["xl/styles.xml"])
	if styles2 != styles {
		t.Fatalf("styles.xml not idempotent:\nfirst=%s\nsecond=%s", styles, styles2)
	}
}

func TestExtendedImportedStyleEditingXLSXRoundTrip(t *testing.T) {
	const importedStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<numFmts count="1"><numFmt numFmtId="164" formatCode="0.000"/></numFmts>` +
		`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font>` +
		`<font><b/><i/><strike/><u/><vertAlign val="superscript"/><sz val="12"/><color rgb="FF112233"/><name val="Aptos"/></font></fonts>` +
		`<fills count="2"><fill><patternFill patternType="none"/></fill>` +
		`<fill><patternFill patternType="darkGrid"><fgColor theme="4" tint="0.25"/><bgColor theme="5" tint="0.5"/></patternFill></fill></fills>` +
		`<borders count="2"><border><left/><right/><top/><bottom/><diagonal/></border>` +
		`<border diagonalUp="1" diagonalDown="1"><left/><right/><top/><bottom/>` +
		`<diagonal style="dashed"><color rgb="FF0000FF"/></diagonal></border></borders>` +
		`<cellStyleXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>` +
		`<xf numFmtId="164" fontId="1" fillId="1" borderId="1" applyNumberFormat="1" applyFont="1" applyFill="1" applyBorder="1">` +
		`<alignment horizontal="center" vertical="bottom" wrapText="1" textRotation="45" indent="2" shrinkToFit="1"/>` +
		`<protection locked="0" hidden="1"/></xf></cellStyleXfs>` +
		`<cellXfs count="3"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
		`<xf numFmtId="164" fontId="1" fillId="1" borderId="1" xfId="0" applyNumberFormat="1" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1" applyProtection="1">` +
		`<alignment horizontal="center" vertical="bottom" wrapText="1" textRotation="45" indent="2" shrinkToFit="1"/>` +
		`<protection locked="0" hidden="1"/></xf>` +
		`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="1" applyNumberFormat="0" applyFont="0" applyFill="0" applyBorder="0" applyAlignment="0" applyProtection="0"/></cellXfs>` +
		`</styleSheet>`

	wb := engine.New()
	wb.SetStyles([]byte(importedStyles), []string{"General", "0.000", "General"})
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(12.5)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(coord(0, 0, 0), 1); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(coord(0, 1, 0), 2); err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, spec engine.CellStyleSpec) {
		t.Helper()
		if spec.FontName != "Aptos" || !spec.Bold || !spec.Italic || !spec.Strike ||
			!spec.Underline || spec.VertAlign != "superscript" || spec.FontSize != 12 ||
			spec.FontColor != "#112233" {
			t.Fatalf("font fields = %+v", spec)
		}
		if spec.FillPattern != "darkGrid" ||
			spec.FillColorRef != (engine.ColorRef{Kind: engine.ColorRefTheme, Index: 4, Tint: 0.25}) ||
			spec.FillBgColorRef != (engine.ColorRef{Kind: engine.ColorRefTheme, Index: 5, Tint: 0.5}) {
			t.Fatalf("fill fields = %+v", spec)
		}
		if spec.Borders.Diagonal.Style != "dashed" || spec.Borders.Diagonal.Color != "#0000FF" ||
			!spec.Borders.DiagonalUp || !spec.Borders.DiagonalDown {
			t.Fatalf("diagonal border = %+v", spec.Borders)
		}
		if spec.HAlign != "center" || spec.VAlign != "bottom" || !spec.WrapText ||
			spec.TextRotation != 45 || spec.Indent != 2 || !spec.ShrinkToFit ||
			!spec.Unlocked || !spec.Hidden {
			t.Fatalf("alignment/protection fields = %+v", spec)
		}
	}
	spec, ok := wb.StyleSpecAt(coord(0, 0, 0))
	if !ok {
		t.Fatal("missing imported extended style")
	}
	check(t, spec)
	inherited, ok := wb.StyleSpecAt(coord(0, 1, 0))
	if !ok || inherited.NumberFormat != "0.000" {
		t.Fatalf("inherited extended style = %+v ok=%v", inherited, ok)
	}
	check(t, inherited)

	spec.NumberFormat = "0.0000"
	if err := wb.SetStyleSpec(1, spec); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	styles := string(unzipAll(t, data)["xl/styles.xml"])
	for _, want := range []string{
		`<strike/>`, `<vertAlign val="superscript"/>`, `<name val="Aptos"/>`,
		`formatCode="0.0000"`, `patternType="darkGrid"`,
		`<fgColor theme="4" tint="0.25"/>`, `<bgColor theme="5" tint="0.5"/>`,
		`diagonalUp="1" diagonalDown="1"`,
		`<diagonal style="dashed"><color rgb="FF0000FF"/></diagonal>`,
		`textRotation="45"`, `indent="2"`, `shrinkToFit="1"`,
		`<protection locked="0" hidden="1"/>`,
	} {
		if !strings.Contains(styles, want) {
			t.Errorf("styles.xml missing %q:\n%s", want, styles)
		}
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	reread, ok := reloaded.StyleSpecAt(coord(0, 0, 0))
	if !ok || reread.NumberFormat != "0.0000" {
		t.Fatalf("reloaded extended style = %+v ok=%v", reread, ok)
	}
	check(t, reread)
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(unzipAll(t, data2)["xl/styles.xml"]); got != styles {
		t.Fatalf("styles.xml not idempotent:\nfirst=%s\nsecond=%s", styles, got)
	}
}

func TestThreadedCommentsXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	if err := wb.SetValue(coord(0, 0, 0), cell.NewString(wb.Intern("Anchor"))); err != nil {
		t.Fatal(err)
	}
	rootID := "{11111111-1111-4111-8111-111111111111}"
	replyID := "{22222222-2222-4222-8222-222222222222}"
	for _, tc := range []engine.ThreadedComment{
		{
			Sheet: 0, Row: 0, Col: 0,
			ID: rootID, Author: "Alice", Text: "Root note",
			Created: "2026-12-20T10:00:00.000",
		},
		{
			Sheet: 0, Row: 0, Col: 0,
			ID: replyID, ParentID: rootID, Author: "Bob", Text: "Reply note",
			Created: "2026-12-20T11:00:00.000", Resolved: true,
		},
	} {
		if err := wb.SetThreadedComment(tc); err != nil {
			t.Fatal(err)
		}
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	sheetRels := string(parts["xl/worksheets/_rels/sheet1.xml.rels"])
	for _, want := range []string{
		nsThreadedRel, `Target="../threadedComments/threadedComment1.xml"`,
	} {
		if !strings.Contains(sheetRels, want) {
			t.Errorf("sheet rels missing %q:\n%s", want, sheetRels)
		}
	}
	wbRels := string(parts["xl/_rels/workbook.xml.rels"])
	for _, want := range []string{nsPersonRel, `Target="persons/person.xml"`} {
		if !strings.Contains(wbRels, want) {
			t.Errorf("workbook rels missing %q:\n%s", want, wbRels)
		}
	}
	threaded := string(parts["xl/threadedComments/threadedComment1.xml"])
	for _, want := range []string{
		`<ThreadedComments xmlns="` + nsThreadedComments + `">`,
		`<threadedComment ref="A1" dT="2026-12-20T10:00:00.000"`,
		`id="` + rootID + `"`,
		`parentId="` + rootID + `"`,
		`id="` + replyID + `"`,
		`done="1"`,
		`<text>Root note</text>`,
		`<text>Reply note</text>`,
	} {
		if !strings.Contains(threaded, want) {
			t.Errorf("threaded comments XML missing %q:\n%s", want, threaded)
		}
	}
	persons := string(parts["xl/persons/person.xml"])
	for _, want := range []string{
		`<personList xmlns="` + nsThreadedComments + `">`,
		`displayName="Alice"`,
		`displayName="Bob"`,
	} {
		if !strings.Contains(persons, want) {
			t.Errorf("person.xml missing %q:\n%s", want, persons)
		}
	}
	ct := string(parts["[Content_Types].xml"])
	for _, want := range []string{
		`/xl/threadedComments/threadedComment1.xml`, ctThreadedComments,
		`/xl/persons/person.xml`, ctPerson,
	} {
		if !strings.Contains(ct, want) {
			t.Errorf("content types missing %q:\n%s", want, ct)
		}
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.ThreadedComments()
	if len(got) != 2 {
		t.Fatalf("reloaded threaded comments = %+v", got)
	}
	if got[0].ID != rootID || got[0].Author != "Alice" || got[0].Text != "Root note" ||
		got[0].Created != "2026-12-20T10:00:00.000" || got[0].PersonID == "" {
		t.Fatalf("reloaded root = %+v", got[0])
	}
	if got[1].ID != replyID || got[1].ParentID != rootID || got[1].Author != "Bob" ||
		got[1].Text != "Reply note" || !got[1].Resolved {
		t.Fatalf("reloaded reply = %+v", got[1])
	}
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	if strings.Count(string(parts2["xl/persons/person.xml"]), "<person ") != 2 {
		t.Fatalf("persons duplicated on save:\n%s", parts2["xl/persons/person.xml"])
	}
	threaded2 := string(parts2["xl/threadedComments/threadedComment1.xml"])
	if strings.Count(threaded2, "<threadedComment ") != 2 {
		t.Fatalf("threaded comments duplicated:\n%s", threaded2)
	}
}

func TestThreadedCommentsLegacyVMLFallbackXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	if err := wb.SetValue(coord(0, 0, 0), cell.NewString(wb.Intern("Anchor"))); err != nil {
		t.Fatal(err)
	}
	rootID := "{11111111-1111-4111-8111-111111111111}"
	replyID := "{22222222-2222-4222-8222-222222222222}"
	secondID := "{33333333-3333-4333-8333-333333333333}"
	for _, tc := range []engine.ThreadedComment{
		{
			Sheet: 0, Row: 0, Col: 0,
			ID: rootID, Author: "Alice", Text: "Root note",
			Created: "2026-12-20T10:00:00.000",
		},
		{
			Sheet: 0, Row: 0, Col: 0,
			ID: replyID, ParentID: rootID, Author: "Bob", Text: "Reply note",
			Created: "2026-12-20T11:00:00.000", Resolved: true,
		},
		{
			Sheet: 0, Row: 2, Col: 2,
			ID: secondID, Author: "Carol", Text: "Second root",
			Created: "2026-12-20T12:00:00.000",
		},
	} {
		if err := wb.SetThreadedComment(tc); err != nil {
			t.Fatal(err)
		}
	}
	if err := wb.SetComment(engine.Comment{
		Sheet: 0, Row: 1, Col: 1, Author: "Dana", Text: "Legacy note", Visible: true,
	}); err != nil {
		t.Fatal(err)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	comments := string(parts["xl/comments1.xml"])
	for _, want := range []string{
		`<author>Alice</author><author>Dana</author><author>Carol</author>`,
		`<comment ref="A1" authorId="0"><text><t xml:space="preserve">Root note</t></text></comment>`,
		`<comment ref="B2" authorId="1"><text><t xml:space="preserve">Legacy note</t></text></comment>`,
		`<comment ref="C3" authorId="2"><text><t xml:space="preserve">Second root</t></text></comment>`,
	} {
		if !strings.Contains(comments, want) {
			t.Errorf("fallback comments XML missing %q:\n%s", want, comments)
		}
	}
	if strings.Contains(comments, "Reply note") || strings.Count(comments, "<comment ") != 3 {
		t.Fatalf("fallback comments should carry one note per threaded cell:\n%s", comments)
	}
	vml := string(parts["xl/drawings/vmlDrawing1.vml"])
	for _, want := range []string{
		`visibility:visible`,
		`<x:Row>0</x:Row><x:Column>0</x:Column>`,
		`<x:Row>1</x:Row><x:Column>1</x:Column>`,
		`<x:Row>2</x:Row><x:Column>2</x:Column>`,
	} {
		if !strings.Contains(vml, want) {
			t.Errorf("fallback VML missing %q:\n%s", want, vml)
		}
	}
	if strings.Count(vml, "<v:shape ") != 3 {
		t.Fatalf("fallback VML shape count = %d:\n%s", strings.Count(vml, "<v:shape "), vml)
	}
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	if strings.Count(sheet, "<legacyDrawing ") != 1 ||
		!strings.Contains(sheet, `<legacyDrawing r:id="rId2"/>`) {
		t.Fatalf("worksheet missing single legacyDrawing fallback:\n%s", sheet)
	}
	rels := string(parts["xl/worksheets/_rels/sheet1.xml.rels"])
	for _, want := range []string{
		`Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments" Target="../comments1.xml"`,
		`Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/vmlDrawing" Target="../drawings/vmlDrawing1.vml"`,
		nsThreadedRel + `" Target="../threadedComments/threadedComment1.xml"`,
	} {
		if !strings.Contains(rels, want) {
			t.Errorf("sheet rels missing %q:\n%s", want, rels)
		}
	}
	ct := string(parts["[Content_Types].xml"])
	for _, want := range []string{
		`Extension="vml"`, `/xl/comments1.xml`,
		`/xl/threadedComments/threadedComment1.xml`, ctThreadedComments,
		`/xl/persons/person.xml`, ctPerson,
	} {
		if !strings.Contains(ct, want) {
			t.Errorf("content types missing %q:\n%s", want, ct)
		}
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	notes := reloaded.Comments()
	if len(notes) != 1 || notes[0].Sheet != 0 || notes[0].Row != 1 || notes[0].Col != 1 ||
		notes[0].Author != "Dana" || notes[0].Text != "Legacy note" {
		t.Fatalf("reloaded legacy comments = %+v", notes)
	}
	if threaded := reloaded.ThreadedComments(); len(threaded) != 3 {
		t.Fatalf("reloaded threaded comments = %+v", threaded)
	}
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	if got := string(parts2["xl/comments1.xml"]); got != comments {
		t.Fatalf("fallback comments not idempotent:\nfirst=%s\nsecond=%s", comments, got)
	}
	vml2 := string(parts2["xl/drawings/vmlDrawing1.vml"])
	if strings.Count(vml2, "<v:shape ") != 3 ||
		strings.Count(vml2, `<x:Row>0</x:Row><x:Column>0</x:Column>`) != 1 ||
		strings.Count(vml2, `<x:Row>2</x:Row><x:Column>2</x:Column>`) != 1 {
		t.Fatalf("second write fallback VML unexpected:\n%s", vml2)
	}
	if got := strings.Count(string(parts2["xl/worksheets/sheet1.xml"]), "<legacyDrawing "); got != 1 {
		t.Fatalf("second write legacyDrawing count = %d", got)
	}

	// Excel's compatibility disclaimer in an imported legacy fallback is not
	// imported as a duplicate legacy note, and re-saving restores root text.
	boilerplate := "[Threaded comment]&#xA;&#xA;Your version of Excel allows you to read this threaded comment; however, any edits to it will get removed if the file is opened in a newer version of Excel. Learn more: https://go.microsoft.com/fwlink/?linkid=870924&#xA;&#xA;Comment:&#xA; Root note"
	patched := strings.Replace(comments, ">Root note<", ">"+boilerplate+"<", 1)
	if patched == comments {
		t.Fatalf("failed to patch fallback comment:\n%s", comments)
	}
	parts["xl/comments1.xml"] = []byte(patched)
	raw := buildZip(t, parts)
	imported, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if got := imported.Comments(); len(got) != 1 || got[0].Text != "Legacy note" {
		t.Fatalf("imported fallback surfaced as legacy comment: %+v", got)
	}
	if got := imported.ThreadedComments(); len(got) != 3 {
		t.Fatalf("imported threaded comments = %+v", got)
	}
	importedData, err := Marshal(imported)
	if err != nil {
		t.Fatal(err)
	}
	importedComments := string(unzipAll(t, importedData)["xl/comments1.xml"])
	if !strings.Contains(importedComments, `>Root note<`) || strings.Contains(importedComments, "[Threaded comment]") {
		t.Fatalf("re-saved fallback comments unexpected:\n%s", importedComments)
	}
}

func TestExternalLinksAuthoringXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(5)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 0, 1), `=[Book1.xlsx]Sheet1!A1*2`); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 1, 1), `=SUM('C:\dir\[Book 2.xlsx]Data'!A1:B2)`); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(engine.DefinedName{Name: "ExtName", Sheet: -1, Formula: "[Book1.xlsx]Sheet1!B2"}); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	wbXML := string(parts["xl/workbook.xml"])
	if strings.Count(wbXML, "<externalReferences>") != 1 ||
		strings.Count(wbXML, "<externalReference ") != 2 {
		t.Fatalf("workbook externalReferences unexpected:\n%s", wbXML)
	}
	extIdx := strings.Index(wbXML, "<externalReferences>")
	defIdx := strings.Index(wbXML, "<definedNames>")
	if extIdx < 0 || defIdx < 0 || extIdx > defIdx {
		t.Fatalf("externalReferences must precede definedNames:\n%s", wbXML)
	}
	wbRels := string(parts["xl/_rels/workbook.xml.rels"])
	if strings.Count(wbRels, nsRelationships+"/externalLink") != 2 {
		t.Fatalf("workbook rels externalLink count wrong:\n%s", wbRels)
	}
	link1 := string(parts["xl/externalLinks/externalLink1.xml"])
	link2 := string(parts["xl/externalLinks/externalLink2.xml"])
	if !strings.Contains(link1, `<externalBook r:id="rId1">`) ||
		!strings.Contains(link1, `<sheetName val="Sheet1"/>`) {
		t.Fatalf("externalLink1 unexpected:\n%s", link1)
	}
	if !strings.Contains(link2, `<sheetName val="Data"/>`) {
		t.Fatalf("externalLink2 unexpected:\n%s", link2)
	}
	rels1 := string(parts["xl/externalLinks/_rels/externalLink1.xml.rels"])
	rels2 := string(parts["xl/externalLinks/_rels/externalLink2.xml.rels"])
	if !strings.Contains(rels1, `Target="Book1.xlsx" TargetMode="External"`) ||
		!strings.Contains(rels2, `Target="Book 2.xlsx" TargetMode="External"`) {
		t.Fatalf("external link rels unexpected:\n%s\n%s", rels1, rels2)
	}
	ct := string(parts["[Content_Types].xml"])
	if strings.Count(ct, "application/vnd.openxmlformats-officedocument.spreadsheetml.externalLink+xml") != 2 {
		t.Fatalf("content types externalLink overrides wrong:\n%s", ct)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if txt, ok := reloaded.FormulaText(coord(0, 0, 1)); !ok || txt != `[Book1.xlsx]Sheet1!A1*2` {
		t.Fatalf("reloaded formula = %q ok=%v", txt, ok)
	}
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	if strings.Count(string(parts2["xl/workbook.xml"]), "<externalReferences>") != 1 ||
		strings.Count(string(parts2["xl/workbook.xml"]), "<externalReference ") != 2 {
		t.Fatalf("second write duplicated externalReferences:\n%s", parts2["xl/workbook.xml"])
	}
	if strings.Count(string(parts2["xl/_rels/workbook.xml.rels"]), nsRelationships+"/externalLink") != 2 {
		t.Fatalf("second write duplicated externalLink rels:\n%s", parts2["xl/_rels/workbook.xml.rels"])
	}
}

func TestExistingExternalLinksPreservedAndMerged(t *testing.T) {
	existingPart := []byte(xmlHeader + `<externalLink xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
		`<externalBook r:id="rId1"><sheetNames><sheetName val="Sheet1"/></sheetNames></externalBook></externalLink>`)
	existingRels := []byte(xmlHeader + `<Relationships xmlns="` + nsPkgRels + `">` +
		`<Relationship Id="rId1" Type="` + nsRelationships + `/externalLinkPath" Target="Book1.xlsx" TargetMode="External"/>` +
		`</Relationships>`)
	parts := map[string][]byte{
		"[Content_Types].xml": []byte(xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`<Override PartName="/xl/externalLinks/externalLink5.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.externalLink+xml"/>` +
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
			`<Relationship Id="rId2" Type="` + nsRelationships + `/styles" Target="styles.xml"/>` +
			`<Relationship Id="rId5" Type="` + nsRelationships + `/externalLink" Target="externalLinks/externalLink5.xml"/>` +
			`</Relationships>`),
		"xl/styles.xml": []byte(stylesXML),
		"xl/worksheets/sheet1.xml": []byte(xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `">` +
			`<sheetData><row r="1"><c r="A1"><f>[Book1.xlsx]Sheet1!A1+[Book2.xlsx]Sheet2!B2</f><v>0</v></c></row></sheetData></worksheet>`),
		"xl/externalLinks/externalLink5.xml":            existingPart,
		"xl/externalLinks/_rels/externalLink5.xml.rels": existingRels,
	}
	raw := buildZip(t, parts)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(wb.PackageExtras().Parts["xl/externalLinks/externalLink5.xml"]); got != string(existingPart) {
		t.Fatalf("existing external link part changed:\n%s", got)
	}
	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outParts := unzipAll(t, out)
	if string(outParts["xl/externalLinks/externalLink5.xml"]) != string(existingPart) ||
		string(outParts["xl/externalLinks/_rels/externalLink5.xml.rels"]) != string(existingRels) {
		t.Fatalf("existing external link parts not preserved verbatim")
	}
	wbXML := string(outParts["xl/workbook.xml"])
	if strings.Count(wbXML, "<externalReferences>") != 1 ||
		strings.Count(wbXML, "<externalReference ") != 2 ||
		!strings.Contains(wbXML, `r:id="rId5"`) {
		t.Fatalf("merged externalReferences unexpected:\n%s", wbXML)
	}
	wbRels := string(outParts["xl/_rels/workbook.xml.rels"])
	if strings.Count(wbRels, nsRelationships+"/externalLink") != 2 ||
		!strings.Contains(wbRels, `Target="externalLinks/externalLink5.xml"`) ||
		!strings.Contains(wbRels, `Target="externalLinks/externalLink1.xml"`) {
		t.Fatalf("merged workbook rels unexpected:\n%s", wbRels)
	}
	link2 := string(outParts["xl/externalLinks/externalLink1.xml"])
	if !strings.Contains(link2, `<sheetName val="Sheet2"/>`) {
		t.Fatalf("new externalLink part unexpected:\n%s", link2)
	}
	rels2 := string(outParts["xl/externalLinks/_rels/externalLink1.xml.rels"])
	if !strings.Contains(rels2, `Target="Book2.xlsx" TargetMode="External"`) {
		t.Fatalf("new externalLink rels unexpected:\n%s", rels2)
	}
	ct := string(outParts["[Content_Types].xml"])
	if !strings.Contains(ct, `/xl/externalLinks/externalLink5.xml`) ||
		!strings.Contains(ct, `/xl/externalLinks/externalLink1.xml`) {
		t.Fatalf("content types missing external link overrides:\n%s", ct)
	}
}

func TestExternalLinkCacheSheetDataXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	for col, f := range []string{
		`=[Book1.xlsx]Sheet1!A1*2`,
		`=[Book1.xlsx]Sheet1!B1&"!"`,
		`=IF([Book1.xlsx]Sheet1!C1,1,0)`,
		`=IFERROR([Book1.xlsx]Sheet1!D1,-1)`,
		`=SUM([Book1.xlsx]Sheet1!A2:B2)`,
		`=[Book2.xlsx]Sheet2!A1`,
	} {
		if err := wb.SetFormula(coord(0, 0, uint32(col)), f); err != nil {
			t.Fatal(err)
		}
	}
	cache := engine.ExternalBookCache{
		Book: "Book1.xlsx",
		Sheets: []engine.ExternalSheetCache{
			{
				Name: "Sheet1",
				Cells: []engine.ExternalCell{
					{Row: 0, Col: 0, Value: formula.SpecNumber(21)},
					{Row: 0, Col: 1, Value: formula.SpecString("hi")},
					{Row: 0, Col: 2, Value: formula.SpecBool(true)},
					{Row: 0, Col: 3, Value: formula.SpecError(cell.ErrDiv0)},
					{Row: 1, Col: 0, Value: formula.SpecNumber(2)},
					{Row: 1, Col: 1, Value: formula.SpecNumber(3)},
				},
			},
			{Name: "Other"},
		},
	}
	if err := wb.SetExternalBookCache(cache); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(coord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 42 {
		t.Fatalf("formula A1 = %+v, want 42", v)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	link1 := string(parts["xl/externalLinks/externalLink1.xml"])
	for _, want := range []string{
		`<sheetName val="Sheet1"/>`,
		`<sheetName val="Other"/>`,
		`<sheetDataSet>`,
		`<sheetData sheetId="0">`,
		`<sheetData sheetId="1"></sheetData>`,
		`<row r="1">`,
		`<cell r="A1" t="n"><v>21</v></cell>`,
		`<cell r="B1" t="str"><v>hi</v></cell>`,
		`<cell r="C1" t="b"><v>1</v></cell>`,
		`<cell r="D1" t="e"><v>#DIV/0!</v></cell>`,
		`<row r="2">`,
		`<cell r="A2" t="n"><v>2</v></cell>`,
		`<cell r="B2" t="n"><v>3</v></cell>`,
	} {
		if !strings.Contains(link1, want) {
			t.Errorf("externalLink1 missing %q:\n%s", want, link1)
		}
	}
	link2 := string(parts["xl/externalLinks/externalLink2.xml"])
	if strings.Contains(link2, "<sheetDataSet>") {
		t.Fatalf("uncached external link should not carry sheetDataSet:\n%s", link2)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reloaded.ExternalBookCache("Book1.xlsx")
	if !ok || len(got.Sheets) != 2 || got.Sheets[0].Name != "Sheet1" || got.Sheets[1].Name != "Other" {
		t.Fatalf("reloaded cache = %+v ok=%v", got, ok)
	}
	values := make(map[string]formula.ValueSpec)
	for _, c := range got.Sheets[0].Cells {
		values[cell.ColumnName(c.Col)+strconv.FormatUint(uint64(c.Row)+1, 10)] = c.Value
	}
	if values["A1"].Type != cell.TypeNumber || values["A1"].Num != 21 ||
		values["B1"].Type != cell.TypeString || values["B1"].Text != "hi" ||
		values["C1"].Type != cell.TypeBool || !values["C1"].Bool ||
		values["D1"].Type != cell.TypeError || values["D1"].Err != cell.ErrDiv0 {
		t.Fatalf("reloaded cached cells = %+v", values)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := reloaded.Get(coord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 42 {
		t.Fatalf("reloaded external formula = %+v, want 42", v)
	}
	if v := reloaded.Get(coord(0, 0, 1)); v.Type != cell.TypeString || reloaded.String(v.Handle) != "hi!" {
		t.Fatalf("reloaded string external formula = %+v", v)
	}
	if v := reloaded.Get(coord(0, 0, 2)); v.Type != cell.TypeNumber || v.Num != 1 {
		t.Fatalf("reloaded bool external formula = %+v, want 1", v)
	}
	if v := reloaded.Get(coord(0, 0, 3)); v.Type != cell.TypeNumber || v.Num != -1 {
		t.Fatalf("reloaded error external formula = %+v, want -1", v)
	}
	if v := reloaded.Get(coord(0, 0, 4)); v.Type != cell.TypeNumber || v.Num != 5 {
		t.Fatalf("reloaded range external formula = %+v, want 5", v)
	}
	if v := reloaded.Get(coord(0, 0, 5)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("reloaded uncached external formula = %+v, want #REF!", v)
	}

	out, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	outParts := unzipAll(t, out)
	if string(outParts["xl/externalLinks/externalLink1.xml"]) != link1 {
		t.Fatalf("preserved external link part changed:\n%s", outParts["xl/externalLinks/externalLink1.xml"])
	}
}

func TestImportedExternalLinkCacheResolvesWithoutResolver(t *testing.T) {
	existingPart := []byte(xmlHeader + `<externalLink xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
		`<externalBook r:id="rId1"><sheetNames><sheetName val="Sheet1"/></sheetNames>` +
		`<sheetDataSet><sheetData sheetId="0" refreshError="0"><row r="1">` +
		`<cell r="A1"><v>12</v></cell><cell r="B1" t="str"><v>x</v></cell>` +
		`</row></sheetData></sheetDataSet></externalBook></externalLink>`)
	existingRels := []byte(xmlHeader + `<Relationships xmlns="` + nsPkgRels + `">` +
		`<Relationship Id="rId1" Type="` + nsRelationships + `/externalLinkPath" Target="C:\dir\Book1.xlsx" TargetMode="External"/>` +
		`</Relationships>`)
	parts := map[string][]byte{
		"[Content_Types].xml": []byte(xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`<Override PartName="/xl/externalLinks/externalLink5.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.externalLink+xml"/>` +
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
			`<Relationship Id="rId5" Type="` + nsRelationships + `/externalLink" Target="externalLinks/externalLink5.xml"/>` +
			`</Relationships>`),
		"xl/worksheets/sheet1.xml": []byte(xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `">` +
			`<sheetData><row r="1"><c r="A1"><f>[Book1.xlsx]Sheet1!A1*3</f><v>0</v></c>` +
			`<c r="B1"><f>[Book1.xlsx]Sheet1!B1&amp;"!"</f><v></v></c></row></sheetData></worksheet>`),
		"xl/externalLinks/externalLink5.xml":            existingPart,
		"xl/externalLinks/_rels/externalLink5.xml.rels": existingRels,
	}
	raw := buildZip(t, parts)
	wb, err := Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := wb.ExternalBookCache("Book1.xlsx")
	if !ok || len(got.Sheets) != 1 || len(got.Sheets[0].Cells) != 2 {
		t.Fatalf("imported cache = %+v ok=%v", got, ok)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(coord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 36 {
		t.Fatalf("imported cached external formula = %+v, want 36", v)
	}
	if v := wb.Get(coord(0, 0, 1)); v.Type != cell.TypeString || wb.String(v.Handle) != "x!" {
		t.Fatalf("imported cached external string = %+v", v)
	}
	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	outParts := unzipAll(t, out)
	if string(outParts["xl/externalLinks/externalLink5.xml"]) != string(existingPart) {
		t.Fatalf("imported external link part changed:\n%s", outParts["xl/externalLinks/externalLink5.xml"])
	}
}

func TestImportedChartsParseIntoModels(t *testing.T) {
	path := filepath.Join("testdata", "corpus_real", "WithTwoCharts.xlsx")
	wb, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	charts := wb.Charts()
	if len(charts) != 2 {
		t.Fatalf("imported charts = %+v", charts)
	}
	byType := make(map[string]engine.Chart)
	for _, c := range charts {
		byType[c.Type] = c
	}
	line, ok := byType["line"]
	if !ok || line.Title != "" || line.Legend != "right" || len(line.Series) != 2 ||
		line.Series[0].Name != "1st Column" || !line.Series[0].NameLiteral ||
		line.Series[0].Values != "Sheet1!$A$1:$A$6" ||
		line.Series[1].Name != "2nd Column" || line.Series[1].Values != "Sheet1!$B$1:$B$6" {
		t.Fatalf("imported line chart = %+v", line)
	}
	area, ok := byType["area"]
	if !ok || len(area.Series) != 2 || area.Series[0].Name != "Squares" ||
		area.Series[0].Values != "Sheet1!$E$1:$E$6" {
		t.Fatalf("imported area chart = %+v", area)
	}
	extras := wb.PackageExtras()
	for _, name := range extras.SortedPartNames() {
		if strings.HasPrefix(name, "xl/charts/chart") || strings.HasPrefix(name, "xl/drawings/drawing") {
			t.Fatalf("consumed chart part remained in extras: %s", name)
		}
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	chart1 := string(parts["xl/charts/chart1.xml"])
	if !strings.Contains(chart1, `<c:lineChart>`) || !strings.Contains(chart1, `<c:tx><c:v>1st Column</c:v></c:tx>`) {
		t.Fatalf("regenerated line chart unexpected:\n%s", chart1)
	}
	chart2 := string(parts["xl/charts/chart2.xml"])
	if !strings.Contains(chart2, `<c:areaChart>`) || !strings.Contains(chart2, `<c:tx><c:v>Squares</c:v></c:tx>`) {
		t.Fatalf("regenerated area chart unexpected:\n%s", chart2)
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	again := reloaded.Charts()
	if len(again) != len(charts) {
		t.Fatalf("reloaded charts = %+v", again)
	}
	for i := range charts {
		a, b := charts[i], again[i]
		if a.Name != b.Name || a.Sheet != b.Sheet || a.Type != b.Type || len(a.Series) != len(b.Series) {
			t.Fatalf("chart %d changed: %+v vs %+v", i, a, b)
		}
		for j := range a.Series {
			if a.Series[j] != b.Series[j] {
				t.Fatalf("chart %d series %d changed: %+v vs %+v", i, j, a.Series[j], b.Series[j])
			}
		}
	}
}
