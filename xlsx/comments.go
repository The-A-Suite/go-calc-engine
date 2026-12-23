package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

type xmlCommentsFile struct {
	Authors struct {
		Author []string `xml:"author"`
	} `xml:"authors"`
	CommentList struct {
		Comment []xmlCommentEntry `xml:"comment"`
	} `xml:"commentList"`
}

type xmlCommentEntry struct {
	Ref      string `xml:"ref,attr"`
	AuthorID string `xml:"authorId,attr"`
	Text     struct {
		T string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	} `xml:"text"`
}

func (e xmlCommentEntry) plainText() string {
	var b strings.Builder
	b.WriteString(e.Text.T)
	for _, r := range e.Text.R {
		b.WriteString(r.T)
	}
	return b.String()
}

// consumeSheetComments parses legacy comment parts referenced by worksheet
// relationships. Modeled comments are removed from PackageExtras so the writer
// regenerates comments/VML parts; empty or unparseable comments stay verbatim.
func consumeSheetComments(wb *engine.Workbook, extras *engine.PackageExtras, files map[string]*zip.File) (map[uint16]bool, error) {
	if extras == nil || len(extras.SheetRels) == 0 {
		return nil, nil
	}
	fallbackRoots := make(map[sheetCellKey]string)
	for _, note := range threadedRootNotes(wb.ThreadedComments()) {
		fallbackRoots[sheetCellKey{sheet: note.Sheet, row: note.Row, col: note.Col}] = note.Text
	}
	commented := make(map[uint16]bool)
	sheets := make([]int, 0, len(extras.SheetRels))
	for s := range extras.SheetRels {
		sheets = append(sheets, int(s))
	}
	sort.Ints(sheets)
	for _, s := range sheets {
		sheet := uint16(s)
		rels := extras.SheetRels[sheet]
		var commentsRel *engine.PackageRel
		for i := range rels {
			if strings.HasSuffix(rels[i].Type, "/comments") {
				rel := rels[i]
				commentsRel = &rel
				break
			}
		}
		if commentsRel == nil {
			continue
		}
		part := resolveRelTarget("xl/worksheets", commentsRel.Target)
		data, err := readPart(files, part)
		if err != nil {
			continue
		}
		var doc xmlCommentsFile
		if err := xml.Unmarshal(data, &doc); err != nil || len(doc.CommentList.Comment) == 0 {
			continue
		}
		parsed := make([]engine.Comment, 0, len(doc.CommentList.Comment))
		ok := true
		hadThreadedFallback := false
		for _, ce := range doc.CommentList.Comment {
			rect, okRef := parseMergeRef(sheet, ce.Ref)
			if !okRef {
				ok = false
				break
			}
			author := ""
			if idx, err := strconv.Atoi(strings.TrimSpace(ce.AuthorID)); err == nil && idx >= 0 && idx < len(doc.Authors.Author) {
				author = decodeOOXMLText(doc.Authors.Author[idx])
			}
			text := decodeOOXMLText(ce.plainText())
			if strings.TrimSpace(text) == "" {
				continue
			}
			if rootText, hasThread := fallbackRoots[sheetCellKey{sheet: sheet, row: rect.R1, col: rect.C1}]; hasThread &&
				isThreadedFallbackComment(text, rootText) {
				hadThreadedFallback = true
				continue
			}
			parsed = append(parsed, engine.Comment{
				Sheet: sheet, Row: rect.R1, Col: rect.C1,
				Author: author, Text: text,
			})
		}
		if !ok || (len(parsed) == 0 && !hadThreadedFallback) {
			continue
		}
		for _, c := range parsed {
			if err := wb.SetComment(c); err != nil {
				return nil, fmt.Errorf("comment %s: %w", cellRefOf(c.Row, c.Col), err)
			}
		}
		commented[sheet] = true
		// Consume the comments and VML parts/relationships so they are
		// regenerated from modeled comments with freshly allocated names.
		var kept []engine.PackageRel
		for _, rel := range rels {
			if strings.HasSuffix(rel.Type, "/comments") || strings.HasSuffix(rel.Type, "/vmlDrawing") {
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
			if strings.HasSuffix(o.ContentType, ".comments+xml") || strings.HasSuffix(o.ContentType, ".vmlDrawing") || p == part {
				continue
			}
			keptOverrides = append(keptOverrides, o)
		}
		extras.ContentTypeOverrides = keptOverrides
	}
	return commented, nil
}

func cellRefOf(row, col uint32) string {
	return cellColumnName(col) + strconv.FormatUint(uint64(row)+1, 10)
}

func cellColumnName(col uint32) string {
	const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	n := col + 1
	var buf []byte
	for n > 0 {
		n--
		buf = append([]byte{letters[n%26]}, buf...)
		n /= 26
	}
	return string(buf)
}

type commentPlan struct {
	sheet         uint16
	commentsPart  string
	vmlPart       string
	commentsRelID string
	vmlRelID      string
	comments      []engine.Comment
}

func planComments(snap *engine.Snapshot, extras engine.PackageExtras, sheetPlans [][]tablePlan) ([]commentPlan, map[uint16]*commentPlan) {
	bySheet := make(map[uint16][]engine.Comment)
	seen := make(map[sheetCellKey]bool)
	for _, c := range snap.Comments {
		if int(c.Sheet) < len(snap.Sheets) {
			bySheet[c.Sheet] = append(bySheet[c.Sheet], c)
			seen[sheetCellKey{sheet: c.Sheet, row: c.Row, col: c.Col}] = true
		}
	}
	for _, note := range threadedRootNotes(snap.ThreadedComments) {
		key := sheetCellKey{sheet: note.Sheet, row: note.Row, col: note.Col}
		if seen[key] || int(note.Sheet) >= len(snap.Sheets) {
			continue
		}
		bySheet[note.Sheet] = append(bySheet[note.Sheet], note)
		seen[key] = true
	}
	if len(bySheet) == 0 {
		return nil, nil
	}
	usedParts := make(map[string]bool, len(extras.Parts))
	for name := range extras.Parts {
		usedParts[name] = true
	}
	var plans []commentPlan
	bySheetPlan := make(map[uint16]*commentPlan)
	nextComments := 1
	nextVML := 1
	for s := 0; s < len(snap.Sheets); s++ {
		sheet := uint16(s)
		cs := bySheet[sheet]
		if len(cs) == 0 {
			continue
		}
		sort.Slice(cs, func(i, j int) bool {
			if cs[i].Row != cs[j].Row {
				return cs[i].Row < cs[j].Row
			}
			return cs[i].Col < cs[j].Col
		})
		commentsPart := ""
		for {
			cand := fmt.Sprintf("xl/comments%d.xml", nextComments)
			nextComments++
			if !usedParts[cand] {
				commentsPart = cand
				usedParts[cand] = true
				break
			}
		}
		vmlPart := ""
		for {
			cand := fmt.Sprintf("xl/drawings/vmlDrawing%d.vml", nextVML)
			nextVML++
			if !usedParts[cand] {
				vmlPart = cand
				usedParts[cand] = true
				break
			}
		}
		usedRel := make(map[string]bool)
		for _, r := range extras.SheetRels[sheet] {
			usedRel[r.ID] = true
		}
		for _, tp := range sheetPlans[s] {
			usedRel[tp.relID] = true
		}
		plan := commentPlan{
			sheet:         sheet,
			commentsPart:  commentsPart,
			vmlPart:       vmlPart,
			commentsRelID: allocRelID(usedRel),
			vmlRelID:      allocRelID(usedRel),
			comments:      cs,
		}
		plans = append(plans, plan)
	}
	for i := range plans {
		cp := plans[i]
		bySheetPlan[cp.sheet] = &cp
	}
	return plans, bySheetPlan
}

func commentsFileXML(comments []engine.Comment) string {
	authorIDs := make(map[string]int)
	var authors []string
	for _, c := range comments {
		author := strings.TrimSpace(c.Author)
		if _, ok := authorIDs[author]; !ok {
			authorIDs[author] = len(authors)
			authors = append(authors, author)
		}
	}
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<comments xmlns="` + nsSpreadsheetML + `"><authors>`)
	for _, a := range authors {
		b.WriteString(`<author>`)
		b.WriteString(esc(encodeOOXMLText(a)))
		b.WriteString(`</author>`)
	}
	b.WriteString(`</authors><commentList>`)
	for _, c := range comments {
		fmt.Fprintf(&b, `<comment ref="%s" authorId="%d"><text><t xml:space="preserve">%s</t></text></comment>`,
			cellRefOf(c.Row, c.Col), authorIDs[strings.TrimSpace(c.Author)], esc(encodeOOXMLText(c.Text)))
	}
	b.WriteString(`</commentList></comments>`)
	return b.String()
}

func vmlDrawingXML(comments []engine.Comment) string {
	var b strings.Builder
	b.WriteString(`<xml xmlns:v="urn:schemas-microsoft-com:vml" xmlns:o="urn:schemas-microsoft-com:office:office" xmlns:x="urn:schemas-microsoft-com:office:excel">`)
	b.WriteString(`<o:shapelayout v:ext="edit"><o:idmap v:ext="edit" data="1"/></o:shapelayout>`)
	b.WriteString(`<v:shapetype id="_x0000_t202" coordsize="21600,21600" o:spt="202" path="m,l,21600r21600,l21600,xe">`)
	b.WriteString(`<v:stroke joinstyle="miter"/><v:path gradientshapeok="t" o:connecttype="rect"/></v:shapetype>`)
	for i, c := range comments {
		visibility := "hidden"
		if c.Visible {
			visibility = "visible"
		}
		row := int(c.Row)
		col := int(c.Col)
		anchorRow2 := row + 3
		anchorCol1 := col + 1
		anchorCol2 := col + 3
		fmt.Fprintf(&b, `<v:shape id="_x0000_s%d" type="#_x0000_t202" style="position:absolute;margin-left:59.25pt;margin-top:1.5pt;width:108pt;height:54pt;z-index:%d;visibility:%s" fillcolor="#ffffe1" o:insetmode="auto">`,
			1025+i, i+1, visibility)
		b.WriteString(`<v:fill color2="#ffffe1"/><v:shadow on="t" color="black" obscured="t"/><v:path o:connecttype="none"/>`)
		b.WriteString(`<v:textbox style="mso-direction-alt:auto"><div style="text-align:left"></div></v:textbox>`)
		b.WriteString(`<x:ClientData ObjectType="Note"><x:MoveWithCells/><x:SizeWithCells/>`)
		fmt.Fprintf(&b, `<x:Anchor>%d, 15, %d, 2, %d, 15, %d, 4</x:Anchor>`, anchorCol1, row, anchorCol2, anchorRow2)
		b.WriteString(`<x:AutoFill>False</x:AutoFill>`)
		fmt.Fprintf(&b, `<x:Row>%d</x:Row><x:Column>%d</x:Column></x:ClientData></v:shape>`, row, col)
	}
	b.WriteString(`</xml>`)
	return b.String()
}
