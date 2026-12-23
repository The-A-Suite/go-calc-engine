package xlsx

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

const (
	relationalModelsPart        = "xl/relationalModels.xml"
	relationalModelsNS          = "urn:calc-go-engine:relational:1"
	relationalModelsRelType     = "http://calc-go-engine.dev/relationships/relationalModels"
	relationalModelsContentType = "application/vnd.calc-go-engine.relational-models+xml"
)

type relationalModelsWritePlan struct {
	Part            string
	Content         string
	Write           bool
	GenRel          *engine.PackageRel
	ContentTypePart string
}

type xmlRelationalModels struct {
	Relationships *xmlRelModelRelationships `xml:"relationships"`
	Joins         *xmlJoins                 `xml:"joins"`
	Reports       *xmlReports               `xml:"reports"`
}

type xmlRelModelRelationships struct {
	Items []xmlRelationship `xml:"relationship"`
}

type xmlRelationship struct {
	Name        string `xml:"name,attr"`
	FromTable   string `xml:"fromTable,attr"`
	FromColumn  string `xml:"fromColumn,attr"`
	ToTable     string `xml:"toTable,attr"`
	ToColumn    string `xml:"toColumn,attr"`
	Cardinality string `xml:"cardinality,attr"`
}

type xmlJoins struct {
	Items []xmlJoin `xml:"join"`
}

type xmlJoin struct {
	Name       string          `xml:"name,attr"`
	Left       string          `xml:"left,attr"`
	Right      string          `xml:"right,attr"`
	LeftAlias  string          `xml:"leftAlias,attr"`
	RightAlias string          `xml:"rightAlias,attr"`
	Type       string          `xml:"type,attr"`
	LeftKeys   []string        `xml:"leftKey"`
	RightKeys  []string        `xml:"rightKey"`
	Columns    []xmlJoinColumn `xml:"column"`
}

type xmlJoinColumn struct {
	Column string `xml:"column,attr"`
	As     string `xml:"as,attr"`
}

type xmlReports struct {
	Items []xmlReport `xml:"report"`
}

type xmlReport struct {
	Name       string             `xml:"name,attr"`
	Source     string             `xml:"source,attr"`
	Limit      string             `xml:"limit,attr"`
	TotalRow   string             `xml:"totalRow,attr"`
	TotalLabel string             `xml:"totalLabel,attr"`
	GroupBy    []string           `xml:"groupBy"`
	Measures   []xmlReportMeasure `xml:"measure"`
	Filters    []xmlReportFilter  `xml:"filter"`
	Sort       []xmlReportSort    `xml:"sort"`
}

type xmlReportMeasure struct {
	Name        string `xml:"name,attr"`
	Field       string `xml:"field,attr"`
	Aggregation string `xml:"aggregation,attr"`
	ShowAs      string `xml:"showAs,attr"`
}

type xmlReportFilter struct {
	Field         string `xml:"field,attr"`
	Operator      string `xml:"operator,attr"`
	CaseSensitive string `xml:"caseSensitive,attr"`
	Value         string `xml:"value"`
	Value2        string `xml:"value2"`
}

type xmlReportSort struct {
	Field         string `xml:"field,attr"`
	Descending    string `xml:"descending,attr"`
	CaseSensitive string `xml:"caseSensitive,attr"`
}

func planRelationalModels(snap *engine.Snapshot, extras engine.PackageExtras, usedWB map[string]bool) relationalModelsWritePlan {
	if len(snap.Relationships) == 0 && len(snap.Joins) == 0 && len(snap.Reports) == 0 {
		return relationalModelsWritePlan{}
	}
	plan := relationalModelsWritePlan{
		Part:    relationalModelsPart,
		Content: relationalModelsXML(snap),
		Write:   true,
	}
	hasRel := false
	for _, r := range extras.WorkbookRels {
		if strings.HasSuffix(r.Type, "/relationalModels") {
			hasRel = true
			break
		}
	}
	if !hasRel {
		plan.GenRel = &engine.PackageRel{
			ID:     allocRelID(usedWB),
			Type:   relationalModelsRelType,
			Target: strings.TrimPrefix(relationalModelsPart, "xl/"),
		}
	}
	target := "/" + relationalModelsPart
	hasContentType := false
	for _, o := range extras.ContentTypeOverrides {
		if strings.EqualFold(strings.TrimSpace(o.PartName), target) &&
			strings.EqualFold(strings.TrimSpace(o.ContentType), relationalModelsContentType) {
			hasContentType = true
			break
		}
	}
	if !hasContentType {
		plan.ContentTypePart = relationalModelsPart
	}
	return plan
}

func relationalModelsXML(snap *engine.Snapshot) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<relationalModels xmlns="` + relationalModelsNS + `">`)
	if len(snap.Relationships) > 0 {
		b.WriteString(`<relationships>`)
		for _, rel := range snap.Relationships {
			b.WriteString(relationshipXML(rel))
		}
		b.WriteString(`</relationships>`)
	}
	if len(snap.Joins) > 0 {
		b.WriteString(`<joins>`)
		for _, js := range snap.Joins {
			b.WriteString(joinXML(js))
		}
		b.WriteString(`</joins>`)
	}
	if len(snap.Reports) > 0 {
		b.WriteString(`<reports>`)
		for _, rp := range snap.Reports {
			b.WriteString(reportXML(rp))
		}
		b.WriteString(`</reports>`)
	}
	b.WriteString(`</relationalModels>`)
	return b.String()
}

func relationshipXML(rel engine.Relationship) string {
	return fmt.Sprintf(`<relationship name="%s" fromTable="%s" fromColumn="%s" toTable="%s" toColumn="%s" cardinality="%s"/>`,
		esc(encodeOOXMLText(rel.Name)), esc(encodeOOXMLText(rel.FromTable)),
		esc(encodeOOXMLText(rel.FromColumn)), esc(encodeOOXMLText(rel.ToTable)),
		esc(encodeOOXMLText(rel.ToColumn)), esc(string(rel.Cardinality)))
}

func joinXML(js engine.JoinSpec) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<join name="%s" left="%s" right="%s" leftAlias="%s" rightAlias="%s" type="%s">`,
		esc(encodeOOXMLText(js.Name)), esc(encodeOOXMLText(js.Left)), esc(encodeOOXMLText(js.Right)),
		esc(encodeOOXMLText(js.LeftAlias)), esc(encodeOOXMLText(js.RightAlias)), esc(string(js.Type)))
	for _, key := range js.LeftKey {
		fmt.Fprintf(&b, `<leftKey>%s</leftKey>`, esc(encodeOOXMLText(key)))
	}
	for _, key := range js.RightKey {
		fmt.Fprintf(&b, `<rightKey>%s</rightKey>`, esc(encodeOOXMLText(key)))
	}
	for _, col := range js.Columns {
		fmt.Fprintf(&b, `<column column="%s" as="%s"/>`,
			esc(encodeOOXMLText(col.Column)), esc(encodeOOXMLText(col.As)))
	}
	b.WriteString(`</join>`)
	return b.String()
}

func reportXML(rp engine.ReportSpec) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<report name="%s" source="%s" limit="%d" totalRow="%s" totalLabel="%s">`,
		esc(encodeOOXMLText(rp.Name)), esc(encodeOOXMLText(rp.Source)),
		rp.Limit, boolNumber(rp.TotalRow), esc(encodeOOXMLText(rp.TotalLabel)))
	for _, g := range rp.GroupBy {
		fmt.Fprintf(&b, `<groupBy>%s</groupBy>`, esc(encodeOOXMLText(g)))
	}
	for _, m := range rp.Measures {
		fmt.Fprintf(&b, `<measure name="%s" field="%s" aggregation="%s" showAs="%s"/>`,
			esc(encodeOOXMLText(m.Name)), esc(encodeOOXMLText(m.Field)),
			esc(encodeOOXMLText(m.Aggregation)), esc(string(m.ShowAs)))
	}
	for _, f := range rp.Filters {
		fmt.Fprintf(&b, `<filter field="%s" operator="%s" caseSensitive="%s">`,
			esc(encodeOOXMLText(f.Field)), esc(string(f.Operator)), boolNumber(f.CaseSensitive))
		if f.Value != "" {
			fmt.Fprintf(&b, `<value>%s</value>`, esc(encodeOOXMLText(f.Value)))
		}
		if f.Value2 != "" {
			fmt.Fprintf(&b, `<value2>%s</value2>`, esc(encodeOOXMLText(f.Value2)))
		}
		b.WriteString(`</filter>`)
	}
	for _, s := range rp.Sort {
		fmt.Fprintf(&b, `<sort field="%s" descending="%s" caseSensitive="%s"/>`,
			esc(encodeOOXMLText(s.Field)), boolNumber(s.Descending), boolNumber(s.CaseSensitive))
	}
	b.WriteString(`</report>`)
	return b.String()
}

func parseRelationalModelsXML(data []byte) (xmlRelationalModels, error) {
	var doc xmlRelationalModels
	if err := xml.Unmarshal(data, &doc); err != nil {
		return xmlRelationalModels{}, fmt.Errorf("xlsx: parse relational models: %w", err)
	}
	return doc, nil
}

func parseXMLRelationship(xr xmlRelationship) engine.Relationship {
	return engine.Relationship{
		Name:        decodeOOXMLText(xr.Name),
		FromTable:   decodeOOXMLText(xr.FromTable),
		FromColumn:  decodeOOXMLText(xr.FromColumn),
		ToTable:     decodeOOXMLText(xr.ToTable),
		ToColumn:    decodeOOXMLText(xr.ToColumn),
		Cardinality: engine.RelationshipCardinality(strings.TrimSpace(xr.Cardinality)),
	}
}

func parseXMLJoin(xj xmlJoin) engine.JoinSpec {
	spec := engine.JoinSpec{
		Name:       decodeOOXMLText(xj.Name),
		Left:       decodeOOXMLText(xj.Left),
		Right:      decodeOOXMLText(xj.Right),
		LeftAlias:  decodeOOXMLText(xj.LeftAlias),
		RightAlias: decodeOOXMLText(xj.RightAlias),
		Type:       engine.JoinType(strings.TrimSpace(xj.Type)),
	}
	for _, key := range xj.LeftKeys {
		spec.LeftKey = append(spec.LeftKey, decodeOOXMLText(key))
	}
	for _, key := range xj.RightKeys {
		spec.RightKey = append(spec.RightKey, decodeOOXMLText(key))
	}
	for _, col := range xj.Columns {
		spec.Columns = append(spec.Columns, engine.JoinColumn{
			Column: decodeOOXMLText(col.Column),
			As:     decodeOOXMLText(col.As),
		})
	}
	return spec
}

func parseXMLReport(xr xmlReport) (engine.ReportSpec, error) {
	limit := 0
	if s := strings.TrimSpace(xr.Limit); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			return engine.ReportSpec{}, fmt.Errorf("xlsx: report %q limit %q: %w", xr.Name, xr.Limit, err)
		}
		limit = n
	}
	spec := engine.ReportSpec{
		Name:       decodeOOXMLText(xr.Name),
		Source:     decodeOOXMLText(xr.Source),
		Limit:      limit,
		TotalRow:   parseXMLBool(xr.TotalRow),
		TotalLabel: decodeOOXMLText(xr.TotalLabel),
	}
	for _, g := range xr.GroupBy {
		spec.GroupBy = append(spec.GroupBy, decodeOOXMLText(g))
	}
	for _, m := range xr.Measures {
		spec.Measures = append(spec.Measures, engine.ReportMeasure{
			Name:        decodeOOXMLText(m.Name),
			Field:       decodeOOXMLText(m.Field),
			Aggregation: decodeOOXMLText(m.Aggregation),
			ShowAs:      engine.ReportValueMode(strings.TrimSpace(m.ShowAs)),
		})
	}
	for _, f := range xr.Filters {
		spec.Filters = append(spec.Filters, engine.ReportFilter{
			Field:         decodeOOXMLText(f.Field),
			Operator:      engine.FilterOperator(strings.TrimSpace(f.Operator)),
			Value:         decodeOOXMLText(f.Value),
			Value2:        decodeOOXMLText(f.Value2),
			CaseSensitive: parseXMLBool(f.CaseSensitive),
		})
	}
	for _, s := range xr.Sort {
		spec.Sort = append(spec.Sort, engine.ReportSort{
			Field:         decodeOOXMLText(s.Field),
			Descending:    parseXMLBool(s.Descending),
			CaseSensitive: parseXMLBool(s.CaseSensitive),
		})
	}
	return spec, nil
}

func workbookHasJoinSource(wb *engine.Workbook, name string) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}
	if _, ok := wb.Table(name); ok {
		return true
	}
	if _, ok := wb.Join(name); ok {
		return true
	}
	return false
}

func applyRelationalModels(wb *engine.Workbook, doc xmlRelationalModels) error {
	if doc.Relationships != nil {
		for _, xr := range doc.Relationships.Items {
			rel := parseXMLRelationship(xr)
			if err := wb.SetRelationship(rel); err != nil {
				return fmt.Errorf("xlsx: relationship %q: %w", rel.Name, err)
			}
		}
	}
	if doc.Joins != nil {
		pending := make([]engine.JoinSpec, 0, len(doc.Joins.Items))
		for _, xj := range doc.Joins.Items {
			pending = append(pending, parseXMLJoin(xj))
		}
		for len(pending) > 0 {
			next := make([]engine.JoinSpec, 0, len(pending))
			progress := false
			for _, js := range pending {
				if !workbookHasJoinSource(wb, js.Left) || !workbookHasJoinSource(wb, js.Right) {
					next = append(next, js)
					continue
				}
				if err := wb.SetJoin(js); err != nil {
					return fmt.Errorf("xlsx: join %q: %w", js.Name, err)
				}
				progress = true
			}
			if !progress {
				names := make([]string, len(next))
				for i, js := range next {
					names[i] = js.Name
				}
				return fmt.Errorf("xlsx: unresolved join dependencies: %s", strings.Join(names, ", "))
			}
			pending = next
		}
	}
	if doc.Reports != nil {
		for _, xr := range doc.Reports.Items {
			spec, err := parseXMLReport(xr)
			if err != nil {
				return err
			}
			if err := wb.SetReport(spec); err != nil {
				return fmt.Errorf("xlsx: report %q: %w", spec.Name, err)
			}
		}
	}
	return nil
}

// consumeRelationalModels loads the modeled xl/relationalModels.xml part into
// wb and removes the part, relationship, and content-type override from extras
// so the writer regenerates them from the workbook model.
func consumeRelationalModels(wb *engine.Workbook, extras *engine.PackageExtras) error {
	path := ""
	relIdx := -1
	for i, r := range extras.WorkbookRels {
		if strings.HasSuffix(r.Type, "/relationalModels") {
			path = partPath(r.Target)
			relIdx = i
			break
		}
	}
	if path == "" {
		for name := range extras.Parts {
			if strings.EqualFold(name, relationalModelsPart) {
				path = name
				break
			}
		}
	}
	if path == "" {
		return nil
	}
	partName := ""
	var data []byte
	for name, raw := range extras.Parts {
		if strings.EqualFold(name, path) {
			partName = name
			data = raw
			break
		}
	}
	if partName == "" {
		return nil
	}
	doc, err := parseRelationalModelsXML(data)
	if err != nil {
		return err
	}
	if err := applyRelationalModels(wb, doc); err != nil {
		return err
	}
	delete(extras.Parts, partName)
	if relIdx >= 0 {
		extras.WorkbookRels = append(extras.WorkbookRels[:relIdx], extras.WorkbookRels[relIdx+1:]...)
	}
	if len(extras.ContentTypeOverrides) > 0 {
		target := "/" + strings.TrimPrefix(partName, "/")
		kept := extras.ContentTypeOverrides[:0]
		for _, o := range extras.ContentTypeOverrides {
			if strings.EqualFold(strings.TrimSpace(o.PartName), target) {
				continue
			}
			kept = append(kept, o)
		}
		extras.ContentTypeOverrides = kept
	}
	return nil
}
