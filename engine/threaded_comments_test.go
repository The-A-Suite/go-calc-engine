package engine

import (
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestThreadedCommentsModelLifecycle(t *testing.T) {
	wb := New()
	root := ThreadedComment{
		Sheet: 0, Row: 0, Col: 0,
		ID:       "{11111111-1111-4111-8111-111111111111}",
		Author:   "Alice",
		Text:     "  Root text  ",
		Created:  "2026-12-20T10:00:00.000",
		Resolved: false,
	}
	if err := wb.SetThreadedComment(root); err != nil {
		t.Fatalf("SetThreadedComment root: %v", err)
	}
	got, ok := wb.ThreadedComment(root.ID)
	if !ok || got.Author != "Alice" || got.Text != "  Root text  " || got.PersonID == "" {
		t.Fatalf("root = %+v ok=%v", got, ok)
	}
	if got.PersonID != personIDForAuthor("Alice") {
		t.Fatalf("root person ID = %q", got.PersonID)
	}
	reply := ThreadedComment{
		Sheet: 0, Row: 0, Col: 0,
		ID:       "{22222222-2222-4222-8222-222222222222}",
		ParentID: root.ID,
		Author:   "Bob",
		Text:     "Reply",
		Created:  "2026-12-20T11:00:00.000",
		Resolved: true,
	}
	if err := wb.SetThreadedComment(reply); err != nil {
		t.Fatalf("SetThreadedComment reply: %v", err)
	}
	// Generated IDs and deterministic person IDs.
	auto := ThreadedComment{Sheet: 0, Row: 1, Col: 0, Author: "Alice", Text: "auto"}
	if err := wb.SetThreadedComment(auto); err != nil {
		t.Fatalf("SetThreadedComment auto: %v", err)
	}
	all := wb.ThreadedComments()
	if len(all) != 3 {
		t.Fatalf("ThreadedComments = %+v", all)
	}
	if all[0].ID != root.ID || all[1].ID != reply.ID {
		t.Fatalf("order = %+v", all)
	}
	if all[2].ID == "" || !strings.HasPrefix(all[2].ID, "{") || !strings.HasSuffix(all[2].ID, "}") {
		t.Fatalf("generated ID = %q", all[2].ID)
	}
	if all[2].PersonID != got.PersonID {
		t.Fatalf("auto person ID = %q, want %q", all[2].PersonID, got.PersonID)
	}
	if snap := wb.PublishSnapshot(); len(snap.ThreadedComments) != 3 {
		t.Fatalf("snapshot threaded = %+v", snap.ThreadedComments)
	} else if st, ok := snap.ThreadedComment(reply.ID); !ok || !st.Resolved || st.ParentID != root.ID {
		t.Fatalf("snapshot reply = %+v ok=%v", st, ok)
	}

	// Invalid inputs.
	for _, bad := range []ThreadedComment{
		{Sheet: 0, Row: 0, Col: 0, Author: "X", Text: "   "},
		{Sheet: 0, Row: cell.MaxRows, Col: 0, Author: "X", Text: "x"},
		{Sheet: 9, Row: 0, Col: 0, Author: "X", Text: "x"},
		{Sheet: 0, Row: 0, Col: 0, ID: "{same}", ParentID: "{same}", Author: "X", Text: "x"},
	} {
		if err := wb.SetThreadedComment(bad); err == nil {
			t.Fatalf("invalid threaded comment accepted: %+v", bad)
		}
	}

	if !wb.DeleteThreadedComment(root.ID) {
		t.Fatal("DeleteThreadedComment root failed")
	}
	if len(wb.ThreadedComments()) != 1 {
		t.Fatalf("after delete = %+v", wb.ThreadedComments())
	}
	if !wb.Undo() {
		t.Fatal("undo delete failed")
	}
	if len(wb.ThreadedComments()) != 3 {
		t.Fatalf("after undo = %+v", wb.ThreadedComments())
	}

	// Calcbin round-trip.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.ThreadedComments(); len(got) != 3 || got[1].ParentID != root.ID || got[1].Author != "Bob" {
		t.Fatalf("reloaded threaded comments = %+v", got)
	}
}

func TestThreadedCommentsStructuralEdits(t *testing.T) {
	wb := New()
	if _, err := wb.AddSheet("Data"); err != nil {
		t.Fatal(err)
	}
	root := ThreadedComment{
		Sheet: 0, Row: 1, Col: 0,
		ID: "{11111111-1111-4111-8111-111111111111}", Author: "Alice", Text: "root",
	}
	reply := ThreadedComment{
		Sheet: 0, Row: 1, Col: 0,
		ID: "{22222222-2222-4222-8222-222222222222}", ParentID: root.ID, Author: "Bob", Text: "reply",
	}
	other := ThreadedComment{
		Sheet: 1, Row: 0, Col: 0,
		ID: "{33333333-3333-4333-8333-333333333333}", Author: "Cara", Text: "other",
	}
	for _, tc := range []ThreadedComment{root, reply, other} {
		if err := wb.SetThreadedComment(tc); err != nil {
			t.Fatal(err)
		}
	}
	if err := wb.InsertRows(0, 1, 2); err != nil {
		t.Fatal(err)
	}
	gotRoot, _ := wb.ThreadedComment(root.ID)
	gotReply, _ := wb.ThreadedComment(reply.ID)
	if gotRoot.Row != 3 || gotReply.Row != 3 {
		t.Fatalf("threaded after insert root=%+v reply=%+v", gotRoot, gotReply)
	}
	if err := wb.DeleteRows(0, 3, 1); err != nil {
		t.Fatal(err)
	}
	if _, ok := wb.ThreadedComment(root.ID); ok {
		t.Fatal("root survived delete row")
	}
	if _, ok := wb.ThreadedComment(reply.ID); ok {
		t.Fatal("reply survived deleted parent thread")
	}
	if err := wb.DeleteSheet(0); err != nil {
		t.Fatal(err)
	}
	gotOther, ok := wb.ThreadedComment(other.ID)
	if !ok || gotOther.Sheet != 0 {
		t.Fatalf("other after delete sheet = %+v ok=%v", gotOther, ok)
	}
}
