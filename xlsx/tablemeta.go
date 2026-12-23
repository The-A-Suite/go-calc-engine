package xlsx

import (
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

const (
	tableMetadataExtURI = "{B3C2F5E8-6D4A-4E7B-9C1D-2A8F5B7E9C31}"
	tableMetadataNS     = "urn:calc-go-engine:table:1"
)

type xmlTableExtLst struct {
	Ext []xmlTableExt `xml:"ext"`
}

type xmlTableExt struct {
	URI      string            `xml:"uri,attr"`
	Metadata *xmlTableMetadata `xml:"tableMetadata"`
}

type xmlTableMetadata struct {
	PrimaryKey      string                 `xml:"primaryKey,attr"`
	RequiredColumns []string               `xml:"requiredColumn"`
	ColumnTypes     []xmlTableColumnType   `xml:"columnType"`
	Relationships   []xmlTableRelationship `xml:"relationship"`
}

type xmlTableColumnType struct {
	Name string `xml:"name,attr"`
	Type string `xml:"type,attr"`
}

type xmlTableRelationship struct {
	Name        string `xml:"name,attr"`
	FromColumn  string `xml:"fromColumn,attr"`
	ToTable     string `xml:"toTable,attr"`
	ToColumn    string `xml:"toColumn,attr"`
	Cardinality string `xml:"cardinality,attr"`
}

func tableRelationshipsFor(all []engine.Relationship, table string) []engine.Relationship {
	if len(all) == 0 {
		return nil
	}
	var out []engine.Relationship
	for _, rel := range all {
		if strings.EqualFold(strings.TrimSpace(rel.FromTable), strings.TrimSpace(table)) {
			out = append(out, rel)
		}
	}
	return out
}

func tableMetadataXML(t engine.Table, allRels []engine.Relationship) string {
	outgoing := tableRelationshipsFor(allRels, t.Name)
	if strings.TrimSpace(t.PrimaryKey) == "" && len(t.RequiredColumns) == 0 &&
		len(t.ColumnTypes) == 0 && len(outgoing) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<extLst><ext uri="` + tableMetadataExtURI + `"><tableMetadata xmlns="` + tableMetadataNS + `"`)
	if pk := strings.TrimSpace(t.PrimaryKey); pk != "" {
		fmt.Fprintf(&b, ` primaryKey="%s"`, esc(encodeOOXMLText(pk)))
	}
	b.WriteString(`>`)
	for _, col := range t.RequiredColumns {
		fmt.Fprintf(&b, `<requiredColumn>%s</requiredColumn>`, esc(encodeOOXMLText(col)))
	}
	colNames := make([]string, 0, len(t.ColumnTypes))
	for col := range t.ColumnTypes {
		colNames = append(colNames, col)
	}
	sort.Slice(colNames, func(i, j int) bool {
		li, lj := strings.ToLower(colNames[i]), strings.ToLower(colNames[j])
		if li != lj {
			return li < lj
		}
		return colNames[i] < colNames[j]
	})
	for _, col := range colNames {
		fmt.Fprintf(&b, `<columnType name="%s" type="%s"/>`,
			esc(encodeOOXMLText(col)), esc(string(t.ColumnTypes[col])))
	}
	for _, rel := range outgoing {
		fmt.Fprintf(&b, `<relationship name="%s" fromColumn="%s" toTable="%s" toColumn="%s" cardinality="%s"/>`,
			esc(encodeOOXMLText(rel.Name)), esc(encodeOOXMLText(rel.FromColumn)),
			esc(encodeOOXMLText(rel.ToTable)), esc(encodeOOXMLText(rel.ToColumn)),
			esc(string(rel.Cardinality)))
	}
	b.WriteString(`</tableMetadata></ext></extLst>`)
	return b.String()
}

func tableMetadataFromXML(xt xmlTable, tableName string) (primaryKey string, required []string, colTypes map[string]engine.TableColumnType, rels []engine.Relationship) {
	if xt.ExtLst == nil {
		return "", nil, nil, nil
	}
	for _, ext := range xt.ExtLst.Ext {
		md := ext.Metadata
		if md == nil {
			continue
		}
		primaryKey = decodeOOXMLText(md.PrimaryKey)
		for _, req := range md.RequiredColumns {
			required = append(required, decodeOOXMLText(req))
		}
		for _, ct := range md.ColumnTypes {
			name := decodeOOXMLText(ct.Name)
			typ := strings.TrimSpace(decodeOOXMLText(ct.Type))
			if strings.EqualFold(typ, "any") || typ == "" {
				continue
			}
			if colTypes == nil {
				colTypes = make(map[string]engine.TableColumnType)
			}
			colTypes[name] = engine.TableColumnType(typ)
		}
		for _, xr := range md.Relationships {
			rels = append(rels, engine.Relationship{
				Name:        decodeOOXMLText(xr.Name),
				FromTable:   tableName,
				FromColumn:  decodeOOXMLText(xr.FromColumn),
				ToTable:     decodeOOXMLText(xr.ToTable),
				ToColumn:    decodeOOXMLText(xr.ToColumn),
				Cardinality: engine.RelationshipCardinality(strings.TrimSpace(decodeOOXMLText(xr.Cardinality))),
			})
		}
		break
	}
	return primaryKey, required, colTypes, rels
}

func tableMetadataMatches(t engine.Table, xt xmlTable, allRels []engine.Relationship) bool {
	pk, required, colTypes, rels := tableMetadataFromXML(xt, t.Name)
	if !strings.EqualFold(strings.TrimSpace(pk), strings.TrimSpace(t.PrimaryKey)) {
		return false
	}
	if !tableStringMultisetEqual(required, t.RequiredColumns) {
		return false
	}
	if !tableColumnTypesEqual(colTypes, t.ColumnTypes) {
		return false
	}
	return tableRelationshipsEqual(rels, tableRelationshipsFor(allRels, t.Name))
}

func tableStringMultisetEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[string]int, len(a))
	for _, s := range a {
		counts[strings.ToLower(strings.TrimSpace(s))]++
	}
	for _, s := range b {
		key := strings.ToLower(strings.TrimSpace(s))
		if counts[key] == 0 {
			return false
		}
		counts[key]--
	}
	for _, n := range counts {
		if n != 0 {
			return false
		}
	}
	return true
}

func tableColumnTypesEqual(a, b map[string]engine.TableColumnType) bool {
	if len(a) != len(b) {
		return false
	}
	norm := func(m map[string]engine.TableColumnType) map[string]string {
		out := make(map[string]string, len(m))
		for k, v := range m {
			out[strings.ToLower(strings.TrimSpace(k))] = strings.ToLower(strings.TrimSpace(string(v)))
		}
		return out
	}
	na, nb := norm(a), norm(b)
	for k, v := range na {
		if nb[k] != v {
			return false
		}
	}
	return true
}

func tableRelationshipKey(r engine.Relationship) string {
	return strings.Join([]string{
		strings.ToLower(strings.TrimSpace(r.Name)),
		strings.ToLower(strings.TrimSpace(r.FromTable)),
		strings.ToLower(strings.TrimSpace(r.FromColumn)),
		strings.ToLower(strings.TrimSpace(r.ToTable)),
		strings.ToLower(strings.TrimSpace(r.ToColumn)),
		strings.ToLower(strings.TrimSpace(string(r.Cardinality))),
	}, "\x1f")
}

func tableRelationshipsEqual(a, b []engine.Relationship) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[string]int, len(a))
	for _, rel := range a {
		counts[tableRelationshipKey(rel)]++
	}
	for _, rel := range b {
		key := tableRelationshipKey(rel)
		if counts[key] == 0 {
			return false
		}
		counts[key]--
	}
	for _, n := range counts {
		if n != 0 {
			return false
		}
	}
	return true
}
