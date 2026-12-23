package xlsx

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/columnar"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

const (
	columnarTablesPart        = "xl/columnarTables.xml"
	columnarTablesNS          = "urn:calc-go-engine:columnar:1"
	columnarTablesRelType     = "http://calc-go-engine.dev/relationships/columnarTables"
	columnarTablesContentType = "application/vnd.calc-go-engine.columnar+xml"
)

type columnarWritePlan struct {
	Part            string
	Content         string
	Write           bool
	GenRel          *engine.PackageRel
	ContentTypePart string
}

type xmlColumnarTables struct {
	Tables []xmlColumnarTable `xml:"table"`
}

type xmlColumnarTable struct {
	Name    string              `xml:"name,attr"`
	Columns []xmlColumnarColumn `xml:"column"`
}

type xmlColumnarColumn struct {
	Name   string             `xml:"name,attr"`
	Kind   string             `xml:"kind,attr"`
	Values []xmlColumnarValue `xml:"v"`
}

type xmlColumnarValue struct {
	Null string `xml:"null,attr"`
	Text string `xml:",chardata"`
}

func planColumnarTables(snap *engine.Snapshot, extras engine.PackageExtras, usedWB map[string]bool) columnarWritePlan {
	if len(snap.ColumnarTables) == 0 {
		return columnarWritePlan{}
	}
	plan := columnarWritePlan{
		Part:    columnarTablesPart,
		Content: columnarTablesXML(snap.ColumnarTables),
		Write:   true,
	}
	hasRel := false
	for _, r := range extras.WorkbookRels {
		if strings.HasSuffix(r.Type, "/columnarTables") {
			hasRel = true
			break
		}
	}
	if !hasRel {
		plan.GenRel = &engine.PackageRel{
			ID:     allocRelID(usedWB),
			Type:   columnarTablesRelType,
			Target: strings.TrimPrefix(columnarTablesPart, "xl/"),
		}
	}
	target := "/" + columnarTablesPart
	hasContentType := false
	for _, o := range extras.ContentTypeOverrides {
		if strings.EqualFold(strings.TrimSpace(o.PartName), target) &&
			strings.EqualFold(strings.TrimSpace(o.ContentType), columnarTablesContentType) {
			hasContentType = true
			break
		}
	}
	if !hasContentType {
		plan.ContentTypePart = columnarTablesPart
	}
	return plan
}

func columnarTablesXML(tables []*columnar.Table) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<columnarTables xmlns="` + columnarTablesNS + `">`)
	for _, t := range tables {
		fmt.Fprintf(&b, `<table name="%s">`, esc(t.Name()))
		for _, c := range t.Columns() {
			fmt.Fprintf(&b, `<column name="%s" kind="%s">`, esc(c.Name()), esc(c.Kind().String()))
			for r := 0; r < c.Len(); r++ {
				if c.IsNull(r) {
					b.WriteString(`<v null="1"/>`)
					continue
				}
				switch c.Kind() {
				case columnar.KindNumber:
					v, _ := c.Number(r)
					fmt.Fprintf(&b, `<v>%s</v>`, strconv.FormatFloat(v, 'g', -1, 64))
				case columnar.KindBool:
					v, _ := c.Bool(r)
					if v {
						b.WriteString(`<v>1</v>`)
					} else {
						b.WriteString(`<v>0</v>`)
					}
				default:
					s, _ := c.String(r)
					fmt.Fprintf(&b, `<v>%s</v>`, esc(encodeOOXMLText(s)))
				}
			}
			b.WriteString(`</column>`)
		}
		b.WriteString(`</table>`)
	}
	b.WriteString(`</columnarTables>`)
	return b.String()
}

func parseColumnarTablesXML(data []byte) ([]*columnar.Table, error) {
	var doc xmlColumnarTables
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("xlsx: parse columnar tables: %w", err)
	}
	out := make([]*columnar.Table, 0, len(doc.Tables))
	for _, xt := range doc.Tables {
		cols := make([]*columnar.Column, 0, len(xt.Columns))
		for _, xc := range xt.Columns {
			var b *columnar.Builder
			switch strings.ToLower(strings.TrimSpace(xc.Kind)) {
			case "number":
				b = columnar.NewNumberBuilder(xc.Name)
			case "bool":
				b = columnar.NewBoolBuilder(xc.Name)
			case "string":
				b = columnar.NewStringBuilder(xc.Name)
			default:
				return nil, fmt.Errorf("xlsx: columnar table %q column %q has unknown kind %q", xt.Name, xc.Name, xc.Kind)
			}
			for _, xv := range xc.Values {
				if parseXMLBool(xv.Null) {
					b.AppendNull()
					continue
				}
				switch strings.ToLower(strings.TrimSpace(xc.Kind)) {
				case "number":
					f, err := strconv.ParseFloat(strings.TrimSpace(xv.Text), 64)
					if err != nil {
						return nil, fmt.Errorf("xlsx: columnar table %q column %q: %w", xt.Name, xc.Name, err)
					}
					b.AppendNumber(f)
				case "bool":
					switch strings.ToLower(strings.TrimSpace(xv.Text)) {
					case "1", "true":
						b.AppendBool(true)
					case "0", "false":
						b.AppendBool(false)
					default:
						return nil, fmt.Errorf("xlsx: columnar table %q column %q has invalid bool %q", xt.Name, xc.Name, xv.Text)
					}
				default:
					b.AppendString(decodeOOXMLText(xv.Text))
				}
			}
			cols = append(cols, b.Build())
		}
		t, err := columnar.NewTable(xt.Name, cols...)
		if err != nil {
			return nil, fmt.Errorf("xlsx: %w", err)
		}
		out = append(out, t)
	}
	return out, nil
}

// consumeColumnarTables loads modeled xl/columnarTables.xml parts into wb and
// removes the part, relationship, and content-type override from extras so the
// writer regenerates them from the workbook model.
func consumeColumnarTables(wb *engine.Workbook, extras *engine.PackageExtras) error {
	path := ""
	relIdx := -1
	for i, r := range extras.WorkbookRels {
		if strings.HasSuffix(r.Type, "/columnarTables") {
			path = partPath(r.Target)
			relIdx = i
			break
		}
	}
	if path == "" {
		for name := range extras.Parts {
			if strings.EqualFold(name, columnarTablesPart) {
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
	tables, err := parseColumnarTablesXML(data)
	if err != nil {
		return err
	}
	for _, t := range tables {
		if err := wb.SetColumnarTable(t); err != nil {
			return fmt.Errorf("xlsx: columnar table %q: %w", t.Name(), err)
		}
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
