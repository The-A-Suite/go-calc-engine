package xlsx

import (
	"encoding/xml"
	"fmt"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

type xmlSheetHyperlinks struct {
	Hyperlinks []xmlSheetHyperlink `xml:"hyperlink"`
}

type xmlSheetHyperlink struct {
	Ref      string `xml:"ref,attr"`
	RID      string `xml:"id,attr"`
	Location string `xml:"location,attr"`
	Tooltip  string `xml:"tooltip,attr"`
	Display  string `xml:"display,attr"`
}

func applySheetHyperlinks(wb *engine.Workbook, sheet uint16, raw string, rels []engine.PackageRel) (bool, error) {
	var doc xmlSheetHyperlinks
	if err := xml.Unmarshal([]byte(raw), &doc); err != nil || len(doc.Hyperlinks) == 0 {
		return false, nil
	}
	byID := make(map[string]engine.PackageRel, len(rels))
	for _, r := range rels {
		byID[r.ID] = r
	}
	links := make([]engine.Hyperlink, 0, len(doc.Hyperlinks))
	for _, xh := range doc.Hyperlinks {
		rect, ok := parseMergeRef(sheet, xh.Ref)
		if !ok {
			return false, nil
		}
		hl := engine.Hyperlink{
			Sheet:    sheet,
			Row:      rect.R1,
			Col:      rect.C1,
			Location: decodeOOXMLText(xh.Location),
			Tooltip:  decodeOOXMLText(xh.Tooltip),
			Display:  decodeOOXMLText(xh.Display),
		}
		if strings.TrimSpace(xh.RID) != "" {
			rel, ok := byID[xh.RID]
			if !ok {
				return false, nil
			}
			hl.Target = rel.Target
			hl.RelID = rel.ID
		}
		if strings.TrimSpace(hl.Target) == "" && strings.TrimSpace(hl.Location) == "" {
			return false, nil
		}
		links = append(links, hl)
	}
	for _, hl := range links {
		if err := wb.SetHyperlink(hl); err != nil {
			return false, fmt.Errorf("hyperlink %s: %w", cellRefOf(hl.Row, hl.Col), err)
		}
	}
	return true, nil
}

type hyperlinkPlan struct {
	ref      string
	relID    string
	location string
	tooltip  string
	display  string
}

func planSheetHyperlinks(snap *engine.Snapshot, sheet uint16, extras engine.PackageExtras, sheetPlans []tablePlan, cplan *commentPlan) ([]hyperlinkPlan, []engine.PackageRel) {
	var plans []hyperlinkPlan
	var generated []engine.PackageRel
	used := make(map[string]bool)
	byID := make(map[string]engine.PackageRel)
	for _, r := range extras.SheetRels[sheet] {
		used[r.ID] = true
		byID[r.ID] = r
	}
	for _, tp := range sheetPlans {
		used[tp.relID] = true
	}
	if cplan != nil {
		used[cplan.commentsRelID] = true
		used[cplan.vmlRelID] = true
	}
	for _, hl := range snap.Hyperlinks {
		if hl.Sheet != sheet {
			continue
		}
		plan := hyperlinkPlan{
			ref:      cellRefOf(hl.Row, hl.Col),
			location: hl.Location,
			tooltip:  hl.Tooltip,
			display:  hl.Display,
		}
		if strings.TrimSpace(hl.Target) != "" {
			reused := false
			if hl.RelID != "" {
				if rel, ok := byID[hl.RelID]; ok && rel.Target == hl.Target && strings.HasSuffix(rel.Type, "/hyperlink") {
					plan.relID = hl.RelID
					reused = true
				}
			}
			if !reused {
				plan.relID = allocRelID(used)
				generated = append(generated, engine.PackageRel{
					ID:         plan.relID,
					Type:       nsRelationships + "/hyperlink",
					Target:     hl.Target,
					TargetMode: "External",
				})
			}
		}
		plans = append(plans, plan)
	}
	return plans, generated
}

func hyperlinksXML(plans []hyperlinkPlan) string {
	if len(plans) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<hyperlinks>`)
	for _, p := range plans {
		fmt.Fprintf(&b, `<hyperlink ref="%s"`, esc(p.ref))
		if p.relID != "" {
			fmt.Fprintf(&b, ` r:id="%s"`, esc(p.relID))
		}
		if p.location != "" {
			fmt.Fprintf(&b, ` location="%s"`, esc(encodeOOXMLText(p.location)))
		}
		if p.tooltip != "" {
			fmt.Fprintf(&b, ` tooltip="%s"`, esc(encodeOOXMLText(p.tooltip)))
		}
		if p.display != "" {
			fmt.Fprintf(&b, ` display="%s"`, esc(encodeOOXMLText(p.display)))
		}
		b.WriteString(`/>`)
	}
	b.WriteString(`</hyperlinks>`)
	return b.String()
}
