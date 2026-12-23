package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestCommentsHyperlinksRichRunsXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	if err := wb.SetValue(coord(0, 0, 0), cell.NewString(wb.Intern("Anchor"))); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetComment(engine.Comment{Sheet: 0, Row: 0, Col: 0, Author: "Alice", Text: "Hello note", Visible: true}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetComment(engine.Comment{Sheet: 0, Row: 1, Col: 1, Author: "Bob", Text: "Second\nnote"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetHyperlink(engine.Hyperlink{
		Sheet: 0, Row: 0, Col: 0, Target: "https://example.com", Tooltip: "Open site", Display: "Example",
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetHyperlink(engine.Hyperlink{
		Sheet: 0, Row: 1, Col: 1, Location: "Sheet1!C3", Display: "Jump",
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetCellRichRuns(coord(0, 0, 2), []engine.RichTextRun{
		{Text: "Bold", Bold: true, Color: "#FF0000"},
		{Text: " plain"},
	}); err != nil {
		t.Fatal(err)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	for _, want := range []string{
		`<hyperlinks>`,
		`<hyperlink ref="A1" r:id="rId3" tooltip="Open site" display="Example"/>`,
		`<hyperlink ref="B2" location="Sheet1!C3" display="Jump"/>`,
		`<legacyDrawing r:id="rId2"/>`,
		`<is><r><rPr><b/><color rgb="FFFF0000"/></rPr><t xml:space="preserve">Bold</t></r><r><t xml:space="preserve"> plain</t></r></is>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet XML missing %q:\n%s", want, sheet)
		}
	}
	rels := string(parts["xl/worksheets/_rels/sheet1.xml.rels"])
	for _, want := range []string{
		`Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com" TargetMode="External"`,
		`Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments" Target="../comments1.xml"`,
		`Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/vmlDrawing" Target="../drawings/vmlDrawing1.vml"`,
	} {
		if !strings.Contains(rels, want) {
			t.Errorf("sheet rels missing %q:\n%s", want, rels)
		}
	}
	comments := string(parts["xl/comments1.xml"])
	for _, want := range []string{
		`<author>Alice</author><author>Bob</author>`,
		`<comment ref="A1" authorId="0"><text><t xml:space="preserve">Hello note</t></text></comment>`,
		`<comment ref="B2" authorId="1"><text><t xml:space="preserve">Second&#xA;note</t></text></comment>`,
	} {
		if !strings.Contains(comments, want) {
			t.Errorf("comments XML missing %q:\n%s", want, comments)
		}
	}
	if vml := string(parts["xl/drawings/vmlDrawing1.vml"]); !strings.Contains(vml, `<x:Row>0</x:Row><x:Column>0</x:Column>`) ||
		!strings.Contains(vml, `visibility:visible`) || !strings.Contains(vml, `<x:Row>1</x:Row><x:Column>1</x:Column>`) {
		t.Errorf("VML missing comment shapes:\n%s", vml)
	}
	ct := string(parts["[Content_Types].xml"])
	for _, want := range []string{`Extension="vml"`, `/xl/comments1.xml`} {
		if !strings.Contains(ct, want) {
			t.Errorf("content types missing %q:\n%s", want, ct)
		}
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	cs := reloaded.Comments()
	if len(cs) != 2 || cs[0].Author != "Alice" || cs[0].Text != "Hello note" ||
		cs[1].Author != "Bob" || cs[1].Text != "Second\nnote" {
		t.Fatalf("reloaded comments = %+v", cs)
	}
	hl1, ok := reloaded.Hyperlink(0, 0, 0)
	if !ok || hl1.Target != "https://example.com" || hl1.Tooltip != "Open site" || hl1.Display != "Example" {
		t.Fatalf("reloaded external hyperlink = %+v ok=%v", hl1, ok)
	}
	hl2, ok := reloaded.Hyperlink(0, 1, 1)
	if !ok || hl2.Location != "Sheet1!C3" || hl2.Display != "Jump" {
		t.Fatalf("reloaded internal hyperlink = %+v ok=%v", hl2, ok)
	}
	if runs := reloaded.CellRichRuns(coord(0, 0, 2)); len(runs) != 2 || !runs[0].Bold || runs[0].Color != "#FF0000" || runs[1].Text != " plain" {
		t.Fatalf("reloaded rich runs = %+v", runs)
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	sheet2 := string(unzipAll(t, data2)["xl/worksheets/sheet1.xml"])
	if strings.Count(sheet2, "<legacyDrawing") != 1 || strings.Count(sheet2, "<hyperlinks>") != 1 {
		t.Fatalf("duplicate modeled elements on second write:\n%s", sheet2)
	}
}
