package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

const (
	nsThreadedComments = "http://schemas.microsoft.com/office/spreadsheetml/2018/threadedcomments"
	nsPersonRel        = "http://schemas.microsoft.com/office/2017/10/relationships/person"
	nsThreadedRel      = "http://schemas.microsoft.com/office/2017/10/relationships/threadedComment"
	ctThreadedComments = "application/vnd.ms-excel.threadedcomments+xml"
	ctPerson           = "application/vnd.ms-excel.person+xml"
)

type xmlThreadedComments struct {
	Comments []xmlThreadedComment `xml:"threadedComment"`
}

type xmlThreadedComment struct {
	Ref      string `xml:"ref,attr"`
	DT       string `xml:"dT,attr"`
	PersonID string `xml:"personId,attr"`
	ID       string `xml:"id,attr"`
	ParentID string `xml:"parentId,attr"`
	Done     string `xml:"done,attr"`
	Text     string `xml:"text"`
}

type xmlPersonList struct {
	Persons []xmlPerson `xml:"person"`
}

type xmlPerson struct {
	DisplayName string `xml:"displayName,attr"`
	ID          string `xml:"id,attr"`
	UserID      string `xml:"userId,attr"`
	ProviderID  string `xml:"providerId,attr"`
}

type threadedCommentPlan struct {
	sheet    uint16
	part     string
	relID    string
	comments []engine.ThreadedComment
}

type threadedPersonEntry struct {
	ID          string
	DisplayName string
}

type threadedPersonPlan struct {
	Part    string
	Content string
	RelID   string
	NeedRel bool
}

func loadThreadedPersons(files map[string]*zip.File, rels xmlRelationships) map[string]string {
	out := make(map[string]string)
	part := ""
	for _, r := range rels.Relationships {
		if strings.HasSuffix(r.Type, "/person") {
			part = resolveRelTarget("xl", r.Target)
			break
		}
	}
	if part == "" && findPart(files, "xl/persons/person.xml") != nil {
		part = "xl/persons/person.xml"
	}
	if part == "" {
		return out
	}
	data, err := readPart(files, part)
	if err != nil {
		return out
	}
	var doc xmlPersonList
	if xml.Unmarshal(data, &doc) != nil {
		return out
	}
	for _, p := range doc.Persons {
		if strings.TrimSpace(p.ID) != "" {
			out[p.ID] = decodeOOXMLText(p.DisplayName)
		}
	}
	return out
}

type sheetCellKey struct {
	sheet    uint16
	row, col uint32
}

// threadedRootNotes projects each cell's threaded comment thread into one
// legacy note for comments/VML fallback generation. The root entry is
// preferred; if a cell only has replies, the earliest entry is projected.
// Replies remain threaded-only.
func threadedRootNotes(comments []engine.ThreadedComment) []engine.Comment {
	selected := make(map[sheetCellKey]engine.ThreadedComment)
	for _, tc := range comments {
		key := sheetCellKey{sheet: tc.Sheet, row: tc.Row, col: tc.Col}
		if cur, ok := selected[key]; !ok || preferredThreadedRoot(tc, cur) {
			selected[key] = tc
		}
	}
	notes := make([]engine.Comment, 0, len(selected))
	for key, tc := range selected {
		author := strings.TrimSpace(tc.Author)
		if author == "" {
			author = "Unknown"
		}
		notes = append(notes, engine.Comment{
			Sheet: key.sheet, Row: key.row, Col: key.col,
			Author: author, Text: tc.Text,
		})
	}
	sort.Slice(notes, func(i, j int) bool {
		if notes[i].Sheet != notes[j].Sheet {
			return notes[i].Sheet < notes[j].Sheet
		}
		if notes[i].Row != notes[j].Row {
			return notes[i].Row < notes[j].Row
		}
		return notes[i].Col < notes[j].Col
	})
	return notes
}

func preferredThreadedRoot(a, b engine.ThreadedComment) bool {
	ar, br := a.ParentID == "", b.ParentID == ""
	if ar != br {
		return ar
	}
	if a.Created != b.Created {
		return a.Created < b.Created
	}
	return a.ID < b.ID
}

// isThreadedFallbackComment reports whether a legacy comment body is the
// fallback projection of a threaded comment (either our root-text fallback or
// Excel's "[Threaded comment]" compatibility disclaimer).
func isThreadedFallbackComment(text, rootText string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false
	}
	if trimmed == strings.TrimSpace(rootText) {
		return true
	}
	return strings.HasPrefix(trimmed, "[Threaded comment]")
}

// consumeSheetThreadedComments parses modern threaded comment parts referenced
// by worksheet relationships and removes the modeled parts/relationships from
// PackageExtras so the writer regenerates them. The shared persons part stays
// preserved and is merged on write.
func consumeSheetThreadedComments(wb *engine.Workbook, extras *engine.PackageExtras, files map[string]*zip.File, wbRels xmlRelationships) (map[uint16]bool, error) {
	if extras == nil || len(extras.SheetRels) == 0 {
		return nil, nil
	}
	persons := loadThreadedPersons(files, wbRels)
	loaded := make(map[uint16]bool)
	sheets := make([]int, 0, len(extras.SheetRels))
	for s := range extras.SheetRels {
		sheets = append(sheets, int(s))
	}
	sort.Ints(sheets)
	for _, s := range sheets {
		sheet := uint16(s)
		rels := extras.SheetRels[sheet]
		var threadedRel *engine.PackageRel
		for i := range rels {
			if strings.HasSuffix(rels[i].Type, "/threadedComment") {
				rel := rels[i]
				threadedRel = &rel
				break
			}
		}
		if threadedRel == nil {
			continue
		}
		part := resolveRelTarget("xl/worksheets", threadedRel.Target)
		data, err := readPart(files, part)
		if err != nil {
			continue
		}
		var doc xmlThreadedComments
		if err := xml.Unmarshal(data, &doc); err != nil || len(doc.Comments) == 0 {
			continue
		}
		parsed := make([]engine.ThreadedComment, 0, len(doc.Comments))
		ok := true
		for _, ce := range doc.Comments {
			rect, okRef := parseMergeRef(sheet, ce.Ref)
			if !okRef {
				ok = false
				break
			}
			text := decodeOOXMLText(ce.Text)
			if strings.TrimSpace(text) == "" {
				continue
			}
			author := persons[ce.PersonID]
			if author == "" {
				author = ce.PersonID
			}
			parsed = append(parsed, engine.ThreadedComment{
				Sheet:    sheet,
				Row:      rect.R1,
				Col:      rect.C1,
				ID:       ce.ID,
				ParentID: ce.ParentID,
				Author:   author,
				PersonID: ce.PersonID,
				Text:     text,
				Created:  ce.DT,
				Resolved: parseXMLBool(ce.Done),
			})
		}
		if !ok || len(parsed) == 0 {
			continue
		}
		for _, tc := range parsed {
			if err := wb.SetThreadedComment(tc); err != nil {
				return nil, fmt.Errorf("threaded comment %s: %w", cellRefOf(tc.Row, tc.Col), err)
			}
		}
		loaded[sheet] = true
		var kept []engine.PackageRel
		for _, rel := range rels {
			if strings.HasSuffix(rel.Type, "/threadedComment") {
				target := resolveRelTarget("xl/worksheets", rel.Target)
				delete(extras.Parts, target)
				continue
			}
			kept = append(kept, rel)
		}
		if len(kept) == 0 {
			delete(extras.SheetRels, sheet)
		} else {
			extras.SheetRels[sheet] = kept
		}
		keptOverrides := extras.ContentTypeOverrides[:0]
		for _, o := range extras.ContentTypeOverrides {
			p := strings.TrimPrefix(o.PartName, "/")
			if p == part {
				continue
			}
			keptOverrides = append(keptOverrides, o)
		}
		extras.ContentTypeOverrides = keptOverrides
	}
	return loaded, nil
}

func planThreadedComments(snap *engine.Snapshot, extras engine.PackageExtras) ([]threadedCommentPlan, map[uint16]*threadedCommentPlan) {
	bySheet := make(map[uint16][]engine.ThreadedComment)
	for _, tc := range snap.ThreadedComments {
		if int(tc.Sheet) < len(snap.Sheets) {
			bySheet[tc.Sheet] = append(bySheet[tc.Sheet], tc)
		}
	}
	if len(bySheet) == 0 {
		return nil, nil
	}
	usedParts := make(map[string]bool, len(extras.Parts))
	for name := range extras.Parts {
		usedParts[name] = true
	}
	var plans []threadedCommentPlan
	next := 1
	for s := 0; s < len(snap.Sheets); s++ {
		sheet := uint16(s)
		comments := bySheet[sheet]
		if len(comments) == 0 {
			continue
		}
		sort.SliceStable(comments, func(i, j int) bool {
			// Keep roots before replies at the same cell.
			ri := comments[i].ParentID == ""
			rj := comments[j].ParentID == ""
			if ri != rj {
				return ri
			}
			if comments[i].Created != comments[j].Created {
				return comments[i].Created < comments[j].Created
			}
			return comments[i].ID < comments[j].ID
		})
		part := ""
		for {
			cand := fmt.Sprintf("xl/threadedComments/threadedComment%d.xml", next)
			next++
			if !usedParts[cand] {
				part = cand
				usedParts[cand] = true
				break
			}
		}
		plans = append(plans, threadedCommentPlan{sheet: sheet, part: part, comments: comments})
	}
	bySheetPlan := make(map[uint16]*threadedCommentPlan, len(plans))
	for i := range plans {
		cp := plans[i]
		bySheetPlan[cp.sheet] = &cp
	}
	return plans, bySheetPlan
}

func threadedCommentsFileXML(comments []engine.ThreadedComment) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<ThreadedComments xmlns="` + nsThreadedComments + `">`)
	for _, tc := range comments {
		fmt.Fprintf(&b, `<threadedComment ref="%s"`, cellRefOf(tc.Row, tc.Col))
		if tc.Created != "" {
			fmt.Fprintf(&b, ` dT="%s"`, esc(encodeOOXMLText(tc.Created)))
		}
		if tc.PersonID != "" {
			fmt.Fprintf(&b, ` personId="%s"`, esc(tc.PersonID))
		}
		fmt.Fprintf(&b, ` id="%s"`, esc(tc.ID))
		if tc.ParentID != "" {
			fmt.Fprintf(&b, ` parentId="%s"`, esc(tc.ParentID))
		}
		if tc.Resolved {
			b.WriteString(` done="1"`)
		}
		fmt.Fprintf(&b, `><text>%s</text></threadedComment>`, esc(encodeOOXMLText(tc.Text)))
	}
	b.WriteString(`</ThreadedComments>`)
	return b.String()
}

func collectThreadedPersons(snap *engine.Snapshot) []threadedPersonEntry {
	byID := make(map[string]string)
	for _, tc := range snap.ThreadedComments {
		id := strings.TrimSpace(tc.PersonID)
		if id == "" {
			continue
		}
		name := strings.TrimSpace(tc.Author)
		if name == "" {
			name = "Unknown"
		}
		if _, ok := byID[id]; !ok {
			byID[id] = name
		}
	}
	out := make([]threadedPersonEntry, 0, len(byID))
	for id, name := range byID {
		out = append(out, threadedPersonEntry{ID: id, DisplayName: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func personXML(p threadedPersonEntry) string {
	return fmt.Sprintf(`<person displayName="%s" id="%s" userId="%s" providerId="None"/>`,
		esc(encodeOOXMLText(p.DisplayName)), esc(p.ID), esc(encodeOOXMLText(p.DisplayName)))
}

func personListXML(entries []threadedPersonEntry) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<personList xmlns="` + nsThreadedComments + `">`)
	for _, p := range entries {
		b.WriteString(personXML(p))
	}
	b.WriteString(`</personList>`)
	return b.String()
}

// planThreadedPersons computes the persons part content, merging newly modeled
// authors into a preserved person.xml when one exists.
func planThreadedPersons(snap *engine.Snapshot, extras engine.PackageExtras) threadedPersonPlan {
	entries := collectThreadedPersons(snap)
	if len(entries) == 0 {
		return threadedPersonPlan{}
	}
	part := ""
	needRel := true
	for _, rel := range extras.WorkbookRels {
		if strings.HasSuffix(rel.Type, "/person") {
			part = resolveRelTarget("xl", rel.Target)
			needRel = false
			break
		}
	}
	var existingRaw []byte
	if part != "" {
		existingRaw = extras.Parts[part]
	} else if raw, ok := extras.Parts["xl/persons/person.xml"]; ok {
		part = "xl/persons/person.xml"
		existingRaw = raw
	} else {
		used := make(map[string]bool, len(extras.Parts))
		for name := range extras.Parts {
			used[name] = true
		}
		for n := 1; ; n++ {
			cand := "xl/persons/person.xml"
			if n > 1 {
				cand = fmt.Sprintf("xl/persons/person%d.xml", n)
			}
			if !used[cand] {
				part = cand
				break
			}
		}
	}
	if len(existingRaw) == 0 {
		return threadedPersonPlan{Part: part, Content: personListXML(entries), NeedRel: needRel}
	}
	var doc xmlPersonList
	if xml.Unmarshal(existingRaw, &doc) == nil {
		have := make(map[string]bool, len(doc.Persons))
		for _, p := range doc.Persons {
			have[p.ID] = true
		}
		var add strings.Builder
		for _, p := range entries {
			if !have[p.ID] {
				add.WriteString(personXML(p))
			}
		}
		if add.Len() == 0 {
			return threadedPersonPlan{Part: part, Content: string(existingRaw), NeedRel: needRel}
		}
		raw := string(existingRaw)
		if i := strings.Index(raw, "</personList>"); i >= 0 {
			return threadedPersonPlan{Part: part, Content: raw[:i] + add.String() + raw[i:], NeedRel: needRel}
		}
	}
	return threadedPersonPlan{Part: part, Content: personListXML(entries), NeedRel: needRel}
}
