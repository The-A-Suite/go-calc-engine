package xlsx

import (
	"encoding/xml"
	"fmt"
	"math"
	pathpkg "path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

var pivotCacheIDRe = regexp.MustCompile(`<pivotCache[^>]*\bcacheId="(\d+)"`)

type pivotLayoutPlan struct {
	pivot            engine.PivotTable
	cacheID          int
	tablePart        string
	cacheDefPart     string
	cacheRecordsPart string
	cacheRelsPart    string
	tableRelID       string
	cacheWBRelID     string
	fieldNames       []string
}

func pivotFieldNames(p engine.PivotTable) []string {
	var out []string
	seen := make(map[string]bool)
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		key := strings.ToLower(name)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, name)
	}
	for _, f := range p.Fields {
		add(f)
	}
	for _, f := range p.RowFields {
		add(f)
	}
	for _, f := range p.ColFields {
		add(f)
	}
	for _, f := range p.DataFields {
		add(f.Field)
	}
	var recKeys []string
	keySeen := make(map[string]bool)
	for _, rec := range p.Records {
		for k := range rec {
			lower := strings.ToLower(k)
			if !keySeen[lower] {
				keySeen[lower] = true
				recKeys = append(recKeys, k)
			}
		}
	}
	sort.Strings(recKeys)
	for _, k := range recKeys {
		add(k)
	}
	return out
}

func preservedPivotNames(extras engine.PackageExtras) map[string]bool {
	names := make(map[string]bool)
	type tableName struct {
		Name string `xml:"name,attr"`
	}
	for name, data := range extras.Parts {
		if !strings.HasPrefix(name, "xl/pivotTables/") || !strings.HasSuffix(name, ".xml") {
			continue
		}
		var doc tableName
		if xml.Unmarshal(data, &doc) == nil {
			if n := strings.ToLower(strings.TrimSpace(doc.Name)); n != "" {
				names[n] = true
			}
		}
	}
	return names
}

func planPivotLayouts(snap *engine.Snapshot, extras engine.PackageExtras) []pivotLayoutPlan {
	preserved := preservedPivotNames(extras)
	var pivots []engine.PivotTable
	for _, p := range snap.Pivots {
		if len(p.DataFields) == 0 || int(p.Sheet) >= len(snap.Sheets) {
			continue
		}
		// Imported/preserved pivot parts keep their original XML verbatim; only
		// pivots without preserved parts are generated.
		if preserved[strings.ToLower(strings.TrimSpace(p.Name))] {
			continue
		}
		worksheetSource := p.Source != nil && strings.TrimSpace(p.Source.Join) == ""
		// Pivots backed only by cached records (or a join source) export a
		// self-contained cache with no worksheetSource rather than being skipped.
		if !worksheetSource && len(p.Records) == 0 {
			continue
		}
		pivots = append(pivots, p)
	}
	if len(pivots) == 0 {
		return nil
	}
	sort.Slice(pivots, func(i, j int) bool {
		if pivots[i].Sheet != pivots[j].Sheet {
			return pivots[i].Sheet < pivots[j].Sheet
		}
		return strings.ToLower(pivots[i].Name) < strings.ToLower(pivots[j].Name)
	})
	usedParts := make(map[string]bool, len(extras.Parts))
	for name := range extras.Parts {
		usedParts[name] = true
	}
	var plans []pivotLayoutPlan
	nextTable, nextCache := 1, 1
	nextCacheID := 1
	for _, raw := range extras.WorkbookElements {
		if elementLocalName(raw) != "pivotCaches" {
			continue
		}
		for _, m := range pivotCacheIDRe.FindAllStringSubmatch(raw, -1) {
			if n, err := strconv.Atoi(m[1]); err == nil && n >= nextCacheID {
				nextCacheID = n + 1
			}
		}
	}
	for _, p := range pivots {
		tablePart := ""
		for {
			cand := fmt.Sprintf("xl/pivotTables/pivotTable%d.xml", nextTable)
			nextTable++
			rels := partRelsPath(cand)
			if !usedParts[cand] && !usedParts[rels] {
				tablePart = cand
				usedParts[cand] = true
				usedParts[rels] = true
				break
			}
		}
		cacheDef := ""
		recordsPart := ""
		for {
			n := nextCache
			nextCache++
			def := fmt.Sprintf("xl/pivotCache/pivotCacheDefinition%d.xml", n)
			rec := fmt.Sprintf("xl/pivotCache/pivotCacheRecords%d.xml", n)
			rels := "xl/pivotCache/_rels/" + pathpkg.Base(def) + ".rels"
			if usedParts[def] || usedParts[rec] || usedParts[rels] {
				continue
			}
			cacheDef = def
			recordsPart = rec
			usedParts[def] = true
			usedParts[rec] = true
			usedParts[rels] = true
			break
		}
		relsPart := "xl/pivotCache/_rels/" + pathpkg.Base(cacheDef) + ".rels"
		plans = append(plans, pivotLayoutPlan{
			pivot:            p,
			cacheID:          nextCacheID,
			tablePart:        tablePart,
			cacheDefPart:     cacheDef,
			cacheRecordsPart: recordsPart,
			cacheRelsPart:    relsPart,
			fieldNames:       pivotFieldNames(p),
		})
		nextCacheID++
	}
	return plans
}

func pivotFieldIndex(fields []string, name string) int {
	for i, f := range fields {
		if strings.EqualFold(f, strings.TrimSpace(name)) {
			return i
		}
	}
	return -1
}

func pivotTableDefinitionXML(p engine.PivotTable, cacheID int, fields []string) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	dataOnRows := "0"
	if p.DataOnRows {
		dataOnRows = "1"
	}
	fmt.Fprintf(&b, `<pivotTableDefinition xmlns="%s" name="%s" cacheId="%d" dataCaption="Values" dataOnRows="%s" applyNumberFormats="0" applyBorderFormats="0" applyFontFormats="0" applyPatternFormats="0" applyAlignmentFormats="0" applyWidthHeightFormats="1">`,
		nsSpreadsheetML, esc(encodeOOXMLText(p.Name)), cacheID, dataOnRows)
	fmt.Fprintf(&b, `<location ref="%s" firstHeaderRow="1" firstDataRow="1" firstDataCol="1"/>`, rangeRef(p.R1, p.C1, p.R2, p.C2))
	rowIdx := make(map[int]bool)
	for _, f := range p.RowFields {
		if idx := pivotFieldIndex(fields, f); idx >= 0 {
			rowIdx[idx] = true
		}
	}
	colIdx := make(map[int]bool)
	for _, f := range p.ColFields {
		if idx := pivotFieldIndex(fields, f); idx >= 0 {
			colIdx[idx] = true
		}
	}
	dataIdx := make(map[int]bool)
	for _, df := range p.DataFields {
		if idx := pivotFieldIndex(fields, df.Field); idx >= 0 {
			dataIdx[idx] = true
		}
	}
	fmt.Fprintf(&b, `<pivotFields count="%d">`, len(fields))
	for i := range fields {
		b.WriteString(`<pivotField`)
		switch {
		case rowIdx[i]:
			b.WriteString(` axis="axisRow"`)
		case colIdx[i]:
			b.WriteString(` axis="axisCol"`)
		default:
			b.WriteString(` showAll="0"`)
		}
		if dataIdx[i] {
			b.WriteString(` dataField="1"`)
		}
		b.WriteString(`><items count="1"><item t="default"/></items></pivotField>`)
	}
	b.WriteString(`</pivotFields>`)
	var rows []int
	for _, f := range p.RowFields {
		if idx := pivotFieldIndex(fields, f); idx >= 0 {
			rows = append(rows, idx)
		}
	}
	var cols []int
	for _, f := range p.ColFields {
		if idx := pivotFieldIndex(fields, f); idx >= 0 {
			cols = append(cols, idx)
		}
	}
	// Multiple value fields need the special values axis field (x="-2");
	// Excel rejects pivot tables that omit it.
	if len(p.DataFields) > 1 {
		if p.DataOnRows {
			rows = append(rows, -2)
		} else {
			cols = append(cols, -2)
		}
	}
	if len(rows) > 0 {
		fmt.Fprintf(&b, `<rowFields count="%d">`, len(rows))
		for _, idx := range rows {
			fmt.Fprintf(&b, `<field x="%d"/>`, idx)
		}
		b.WriteString(`</rowFields>`)
	}
	if len(cols) > 0 {
		fmt.Fprintf(&b, `<colFields count="%d">`, len(cols))
		for _, idx := range cols {
			fmt.Fprintf(&b, `<field x="%d"/>`, idx)
		}
		b.WriteString(`</colFields>`)
	}
	fmt.Fprintf(&b, `<dataFields count="%d">`, len(p.DataFields))
	for _, df := range p.DataFields {
		fld := pivotFieldIndex(fields, df.Field)
		if fld < 0 {
			continue
		}
		name := strings.TrimSpace(df.Name)
		if name == "" {
			name = df.Field
		}
		subtotal := strings.TrimSpace(df.Aggregation)
		if subtotal == "" {
			subtotal = "sum"
		}
		fmt.Fprintf(&b, `<dataField name="%s" fld="%d" subtotal="%s"/>`,
			esc(encodeOOXMLText(name)), fld, esc(subtotal))
	}
	b.WriteString(`</dataFields>`)
	b.WriteString(`<pivotTableStyleInfo name="PivotStyleLight16" showRowHeaders="1" showColHeaders="1" showRowStripes="0" showColStripes="0" showLastColumn="1"/>`)
	b.WriteString(`</pivotTableDefinition>`)
	return b.String()
}

func pivotCacheFieldsXML(p engine.PivotTable, fields []string, resolve cell.StringResolver) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<cacheFields count="%d">`, len(fields))
	for _, field := range fields {
		fmt.Fprintf(&b, `<cacheField name="%s" numFmtId="0">`, esc(encodeOOXMLText(field)))
		type sharedValue struct {
			kind string
			text string
		}
		seen := make(map[string]bool)
		var values []sharedValue
		for _, rec := range p.Records {
			v := pivotLookupValue(rec, field)
			var kind, text string
			switch v.Type {
			case cell.TypeNumber:
				kind, text = "n", decimalNumber(v.Num)
			case cell.TypeString:
				kind, text = "s", resolve(v.Handle)
			case cell.TypeBool:
				kind, text = "b", boolNumber(v.Bool)
			case cell.TypeError:
				kind, text = "e", v.Err.Literal()
			default:
				continue
			}
			key := kind + ":" + text
			if seen[key] {
				continue
			}
			seen[key] = true
			values = append(values, sharedValue{kind: kind, text: text})
		}
		allNum := len(values) > 0
		for _, v := range values {
			if v.kind != "n" {
				allNum = false
				break
			}
		}
		if len(values) == 0 {
			b.WriteString(`<sharedItems containsSemiMixedTypes="0" containsString="0" containsNumber="1" containsInteger="1"/>`)
		} else if allNum {
			allInt := true
			minV, maxV := 0.0, 0.0
			for i, v := range values {
				n, err := strconv.ParseFloat(v.text, 64)
				if err != nil {
					continue
				}
				if i == 0 {
					minV, maxV = n, n
				} else {
					if n < minV {
						minV = n
					}
					if n > maxV {
						maxV = n
					}
				}
				if math.Trunc(n) != n {
					allInt = false
				}
			}
			b.WriteString(`<sharedItems containsSemiMixedTypes="0" containsString="0" containsNumber="1"`)
			if allInt {
				b.WriteString(` containsInteger="1"`)
			}
			fmt.Fprintf(&b, ` minValue="%s" maxValue="%s" count="%d">`, decimalNumber(minV), decimalNumber(maxV), len(values))
			for _, v := range values {
				fmt.Fprintf(&b, `<n v="%s"/>`, esc(encodeOOXMLText(v.text)))
			}
			b.WriteString(`</sharedItems>`)
		} else {
			fmt.Fprintf(&b, `<sharedItems count="%d">`, len(values))
			for _, v := range values {
				fmt.Fprintf(&b, `<%s v="%s"/>`, v.kind, esc(encodeOOXMLText(v.text)))
			}
			b.WriteString(`</sharedItems>`)
		}
		b.WriteString(`</cacheField>`)
	}
	b.WriteString(`</cacheFields>`)
	return b.String()
}

func pivotCacheDefinitionXML(p engine.PivotTable, fields []string, sheetName string, recordCount int, resolve cell.StringResolver) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	refreshOnLoad := "0"
	sourceXML := ""
	if p.Source != nil {
		switch {
		case strings.TrimSpace(p.Source.Name) != "":
			sourceXML = fmt.Sprintf(`<cacheSource type="worksheet"><worksheetSource name="%s"/></cacheSource>`,
				esc(encodeOOXMLText(p.Source.Name)))
		case strings.TrimSpace(p.Source.Join) == "":
			refreshOnLoad = "1"
			sourceXML = fmt.Sprintf(`<cacheSource type="worksheet"><worksheetSource ref="%s" sheet="%s"/></cacheSource>`,
				rangeRef(p.Source.R1, p.Source.C1, p.Source.R2, p.Source.C2), esc(encodeOOXMLText(sheetName)))
		}
	}
	if sourceXML == "" {
		sourceXML = fmt.Sprintf(`<cacheSource type="worksheet"><worksheetSource ref="A1" sheet="%s"/></cacheSource>`,
			esc(encodeOOXMLText(sheetName)))
	}
	fmt.Fprintf(&b, `<pivotCacheDefinition xmlns="%s" xmlns:r="%s" r:id="rId1" recordCount="%d" refreshOnLoad="%s">`,
		nsSpreadsheetML, nsRelationships, recordCount, refreshOnLoad)
	b.WriteString(sourceXML)
	b.WriteString(pivotCacheFieldsXML(p, fields, resolve))
	b.WriteString(`</pivotCacheDefinition>`)
	return b.String()
}

func pivotTableRelsXML(plan pivotLayoutPlan) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkgRels + `">`)
	fmt.Fprintf(&b, `<Relationship Id="rId1" Type="%s/pivotCacheDefinition" Target="../pivotCache/%s"/>`,
		nsRelationships, esc(pathpkg.Base(plan.cacheDefPart)))
	b.WriteString(`</Relationships>`)
	return b.String()
}

func decimalNumber(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func pivotLookupValue(rec engine.PivotRecord, field string) cell.CellValue {
	if v, ok := rec[field]; ok {
		return v
	}
	for k, v := range rec {
		if strings.EqualFold(k, field) {
			return v
		}
	}
	return cell.NewEmpty()
}

func pivotCacheRecordsXML(p engine.PivotTable, fields []string, resolve cell.StringResolver) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	fmt.Fprintf(&b, `<pivotCacheRecords xmlns="%s" xmlns:r="%s" count="%d">`, nsSpreadsheetML, nsRelationships, len(p.Records))
	for _, rec := range p.Records {
		b.WriteString(`<r>`)
		for _, field := range fields {
			v := pivotLookupValue(rec, field)
			switch v.Type {
			case cell.TypeNumber:
				fmt.Fprintf(&b, `<n v="%s"/>`, decimalNumber(v.Num))
			case cell.TypeBool:
				fmt.Fprintf(&b, `<b v="%s"/>`, boolNumber(v.Bool))
			case cell.TypeString:
				fmt.Fprintf(&b, `<s v="%s"/>`, esc(encodeOOXMLText(resolve(v.Handle))))
			case cell.TypeError:
				fmt.Fprintf(&b, `<e v="%s"/>`, esc(v.Err.Literal()))
			default:
				b.WriteString(`<m/>`)
			}
		}
		b.WriteString(`</r>`)
	}
	b.WriteString(`</pivotCacheRecords>`)
	return b.String()
}

func pivotCacheRelsXML(plan pivotLayoutPlan) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkgRels + `">`)
	fmt.Fprintf(&b, `<Relationship Id="rId1" Type="%s/pivotCacheRecords" Target="%s"/>`,
		nsRelationships, esc(pathpkg.Base(plan.cacheRecordsPart)))
	b.WriteString(`</Relationships>`)
	return b.String()
}
