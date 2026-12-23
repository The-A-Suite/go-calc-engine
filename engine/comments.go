package engine

import (
	"crypto/rand"
	"crypto/sha1"
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// Comment is a cell note attached to one cell.
type Comment struct {
	Sheet   uint16
	Row     uint32
	Col     uint32
	Author  string
	Text    string
	Visible bool
}

func (c Comment) coord() cell.Coord {
	return cell.MakeCoord(c.Sheet, c.Row, c.Col)
}

func normalizeComment(c Comment) (Comment, error) {
	c.Author = strings.TrimSpace(c.Author)
	if strings.TrimSpace(c.Text) == "" {
		return Comment{}, fmt.Errorf("engine: comment text must not be empty")
	}
	if c.Row >= cell.MaxRows || c.Col >= cell.MaxCols {
		return Comment{}, fmt.Errorf("engine: comment cell out of bounds")
	}
	return c, nil
}

// SetComment adds or replaces a cell note.
func (wb *Workbook) SetComment(c Comment) error {
	normalized, err := normalizeComment(c)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(normalized.Sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", normalized.Sheet)
	}
	if err := wb.checkSheetPermissionLocked(normalized.Sheet, permObjects); err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	wb.comments[normalized.coord()] = normalized
	wb.publishLocked()
	wb.commitFullEditLocked("SetComment", pre)
	return nil
}

// DeleteComment removes a cell note and reports whether it existed.
func (wb *Workbook) DeleteComment(sheet uint16, row, col uint32) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return false
	}
	coord := cell.MakeCoord(sheet, row, col)
	if _, ok := wb.comments[coord]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.comments, coord)
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteComment", pre)
	return true
}

// Comment returns the cell note at the coordinate.
func (wb *Workbook) Comment(sheet uint16, row, col uint32) (Comment, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	c, ok := wb.comments[cell.MakeCoord(sheet, row, col)]
	return c, ok
}

// Comments returns all cell notes sorted by sheet, row, and column.
func (wb *Workbook) Comments() []Comment {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.commentsListLocked()
}

func (wb *Workbook) commentsListLocked() []Comment {
	out := make([]Comment, 0, len(wb.comments))
	for _, c := range wb.comments {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sheet != out[j].Sheet {
			return out[i].Sheet < out[j].Sheet
		}
		if out[i].Row != out[j].Row {
			return out[i].Row < out[j].Row
		}
		return out[i].Col < out[j].Col
	})
	return out
}

// Comment returns a snapshot cell note.
func (s *Snapshot) Comment(sheet uint16, row, col uint32) (Comment, bool) {
	for _, c := range s.Comments {
		if c.Sheet == sheet && c.Row == row && c.Col == col {
			return c, true
		}
	}
	return Comment{}, false
}

// ThreadedComment is a modern Excel comment thread entry (root or reply)
// attached to one cell. ID and PersonID are GUID strings; replies carry the
// root/parent ID in ParentID.
type ThreadedComment struct {
	Sheet    uint16
	Row      uint32
	Col      uint32
	ID       string
	ParentID string
	Author   string
	PersonID string
	Text     string
	Created  string
	Resolved bool
}

func formatGUID(b [16]byte) string {
	return fmt.Sprintf("{%X-%X-%X-%X-%X}", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func newGUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		sum := sha1.Sum([]byte(fmt.Sprintf("fallback-guid-%p-%d", &b, len(b))))
		copy(b[:], sum[:16])
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return formatGUID(b)
}

func personIDForAuthor(author string) string {
	sum := sha1.Sum([]byte("calc-go-engine-person:" + strings.ToLower(strings.TrimSpace(author))))
	var b [16]byte
	copy(b[:], sum[:16])
	b[6] = (b[6] & 0x0f) | 0x50
	b[8] = (b[8] & 0x3f) | 0x80
	return formatGUID(b)
}

func normalizeThreadedComment(tc ThreadedComment) (ThreadedComment, error) {
	tc.ID = strings.TrimSpace(tc.ID)
	tc.ParentID = strings.TrimSpace(tc.ParentID)
	tc.Author = strings.TrimSpace(tc.Author)
	if tc.Author == "" {
		tc.Author = "Unknown"
	}
	tc.PersonID = strings.TrimSpace(tc.PersonID)
	if tc.PersonID == "" {
		tc.PersonID = personIDForAuthor(tc.Author)
	}
	tc.Created = strings.TrimSpace(tc.Created)
	if strings.TrimSpace(tc.Text) == "" {
		return ThreadedComment{}, fmt.Errorf("engine: threaded comment text must not be empty")
	}
	if tc.Row >= cell.MaxRows || tc.Col >= cell.MaxCols {
		return ThreadedComment{}, fmt.Errorf("engine: threaded comment cell out of bounds")
	}
	if tc.ID == "" {
		tc.ID = newGUID()
	}
	if tc.ParentID == tc.ID {
		return ThreadedComment{}, fmt.Errorf("engine: threaded comment cannot be its own parent")
	}
	return tc, nil
}

// SetThreadedComment adds or replaces a modern threaded comment entry.
func (wb *Workbook) SetThreadedComment(tc ThreadedComment) error {
	normalized, err := normalizeThreadedComment(tc)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(normalized.Sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", normalized.Sheet)
	}
	if err := wb.checkSheetPermissionLocked(normalized.Sheet, permObjects); err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	if wb.threadedComments == nil {
		wb.threadedComments = make(map[string]ThreadedComment)
	}
	wb.threadedComments[normalized.ID] = normalized
	wb.publishLocked()
	wb.commitFullEditLocked("SetThreadedComment", pre)
	return nil
}

// DeleteThreadedComment removes a threaded comment and all of its replies,
// reporting whether any entry existed.
func (wb *Workbook) DeleteThreadedComment(id string) bool {
	id = strings.TrimSpace(id)
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.threadedComments[id]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	drop := map[string]bool{id: true}
	for changed := true; changed; {
		changed = false
		for cid, tc := range wb.threadedComments {
			if drop[cid] || !drop[tc.ParentID] {
				continue
			}
			drop[cid] = true
			changed = true
		}
	}
	for cid := range drop {
		delete(wb.threadedComments, cid)
	}
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteThreadedComment", pre)
	return true
}

// ThreadedComment returns a threaded comment by ID.
func (wb *Workbook) ThreadedComment(id string) (ThreadedComment, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	tc, ok := wb.threadedComments[strings.TrimSpace(id)]
	return tc, ok
}

// ThreadedComments returns all threaded comments sorted by sheet, row, column,
// creation time, and ID.
func (wb *Workbook) ThreadedComments() []ThreadedComment {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.threadedCommentsListLocked()
}

func (wb *Workbook) threadedCommentsListLocked() []ThreadedComment {
	out := make([]ThreadedComment, 0, len(wb.threadedComments))
	for _, tc := range wb.threadedComments {
		out = append(out, tc)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Sheet != b.Sheet {
			return a.Sheet < b.Sheet
		}
		if a.Row != b.Row {
			return a.Row < b.Row
		}
		if a.Col != b.Col {
			return a.Col < b.Col
		}
		if a.Created != b.Created {
			return a.Created < b.Created
		}
		return a.ID < b.ID
	})
	return out
}

// ThreadedComment returns a snapshot threaded comment by ID.
func (s *Snapshot) ThreadedComment(id string) (ThreadedComment, bool) {
	id = strings.TrimSpace(id)
	for _, tc := range s.ThreadedComments {
		if tc.ID == id {
			return tc, true
		}
	}
	return ThreadedComment{}, false
}
