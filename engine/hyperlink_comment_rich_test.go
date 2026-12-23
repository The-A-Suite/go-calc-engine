package engine

import (
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestCommentsHyperlinksAndRichRunsLifecycle(t *testing.T) {
	wb := New()
	if err := wb.SetComment(Comment{Sheet: 0, Row: 0, Col: 0, Author: "Alice", Text: "Note one", Visible: true}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetComment(Comment{Sheet: 0, Row: 1, Col: 1, Author: "Bob", Text: "Note two"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetComment(Comment{Sheet: 0, Row: 2, Col: 2, Text: "   "}); err == nil {
		t.Fatal("empty comment accepted")
	}
	if got := wb.Comments(); len(got) != 2 || got[0].Author != "Alice" || got[1].Text != "Note two" {
		t.Fatalf("comments = %+v", got)
	}
	if c, ok := wb.PublishSnapshot().Comment(0, 0, 0); !ok || !c.Visible || c.Author != "Alice" {
		t.Fatalf("snapshot comment = %+v ok=%v", c, ok)
	}

	if err := wb.SetHyperlink(Hyperlink{Sheet: 0, Row: 0, Col: 0, Target: "https://example.com", Tooltip: "tip", Display: "Example"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetHyperlink(Hyperlink{Sheet: 0, Row: 1, Col: 1, Location: "Sheet1!C3", Display: "Jump"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetHyperlink(Hyperlink{Sheet: 0, Row: 3, Col: 3}); err == nil {
		t.Fatal("hyperlink without Target/Location accepted")
	}
	if got := wb.Hyperlinks(); len(got) != 2 || got[0].Target != "https://example.com" || got[1].Location != "Sheet1!C3" {
		t.Fatalf("hyperlinks = %+v", got)
	}
	if h, ok := wb.PublishSnapshot().Hyperlink(0, 1, 1); !ok || h.Display != "Jump" {
		t.Fatalf("snapshot hyperlink = %+v ok=%v", h, ok)
	}

	runs := []RichTextRun{
		{Text: "Bold", Bold: true, Italic: true, Underline: true, Strike: true, FontName: "Arial", FontSize: 12, Color: "#FF0000"},
		{Text: " plain"},
	}
	if err := wb.SetCellRichRuns(cell.MakeCoord(0, 2, 2), runs); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(cell.MakeCoord(0, 2, 2)); v.Type != cell.TypeString || wb.String(v.Handle) != "Bold plain" {
		t.Fatalf("rich cell value = %+v", v)
	}
	gotRuns := wb.CellRichRuns(cell.MakeCoord(0, 2, 2))
	if len(gotRuns) != 2 || gotRuns[0].Text != "Bold" || !gotRuns[0].Bold || !gotRuns[0].Italic ||
		!gotRuns[0].Underline || !gotRuns[0].Strike || gotRuns[0].FontName != "Arial" ||
		gotRuns[0].FontSize != 12 || gotRuns[0].Color != "#FF0000" || gotRuns[1].Text != " plain" {
		t.Fatalf("rich runs = %+v", gotRuns)
	}
	raw := string(wb.CellRichText(cell.MakeCoord(0, 2, 2)))
	for _, want := range []string{"<b/>", "<i/>", "<u/>", "<strike/>", `<rFont val="Arial"/>`, `<sz val="12"/>`, `<color rgb="FFFF0000"/>`, `xml:space="preserve"`} {
		if !strings.Contains(raw, want) {
			t.Errorf("rich XML missing %q: %s", want, raw)
		}
	}
	if sr := wb.PublishSnapshot().CellRichRuns(cell.MakeCoord(0, 2, 2)); len(sr) != 2 || !sr[0].Bold {
		t.Fatalf("snapshot rich runs = %+v", sr)
	}

	// Structural edits remap comments, hyperlinks, and rich runs together.
	if err := wb.InsertRows(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	if _, ok := wb.Comment(0, 0, 0); ok {
		t.Fatal("comment did not move")
	}
	if c, ok := wb.Comment(0, 1, 0); !ok || c.Author != "Alice" {
		t.Fatalf("shifted comment = %+v ok=%v", c, ok)
	}
	if _, ok := wb.Hyperlink(0, 1, 0); !ok {
		t.Fatal("external hyperlink did not move")
	}
	if sr := wb.CellRichRuns(cell.MakeCoord(0, 3, 2)); len(sr) != 2 || !sr[0].Bold {
		t.Fatalf("shifted rich runs = %+v", sr)
	}

	if !wb.DeleteComment(0, 1, 0) {
		t.Fatal("DeleteComment failed")
	}
	if !wb.Undo() {
		t.Fatal("undo delete comment failed")
	}
	if _, ok := wb.Comment(0, 1, 0); !ok {
		t.Fatal("undo did not restore comment")
	}
	if !wb.DeleteHyperlink(0, 2, 1) {
		t.Fatal("DeleteHyperlink failed")
	}

	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Comments(); len(got) != 2 || got[0].Author != "Alice" || !got[0].Visible {
		t.Fatalf("reloaded comments = %+v", got)
	}
	if got := reloaded.Hyperlinks(); len(got) != 1 || got[0].Target != "https://example.com" {
		t.Fatalf("reloaded hyperlinks = %+v", got)
	}
	if rr := reloaded.CellRichRuns(cell.MakeCoord(0, 3, 2)); len(rr) != 2 || !rr[0].Bold || rr[0].Color != "#FF0000" {
		t.Fatalf("reloaded rich runs = %+v", rr)
	}
}
