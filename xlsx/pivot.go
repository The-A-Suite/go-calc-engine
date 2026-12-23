package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	pathpkg "path"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

type xmlPivotTableDefinition struct {
	Name       string `xml:"name,attr"`
	CacheID    string `xml:"cacheId,attr"`
	DataOnRows string `xml:"dataOnRows,attr"`
	Location   struct {
		Ref string `xml:"ref,attr"`
	} `xml:"location"`
	RowFields struct {
		Fields []struct {
			X string `xml:"x,attr"`
		} `xml:"field"`
	} `xml:"rowFields"`
	ColFields struct {
		Fields []struct {
			X string `xml:"x,attr"`
		} `xml:"field"`
	} `xml:"colFields"`
	DataFields struct {
		Fields []xmlPivotDataField `xml:"dataField"`
	} `xml:"dataFields"`
}

type xmlPivotDataField struct {
	Name     string `xml:"name,attr"`
	Fld      string `xml:"fld,attr"`
	Subtotal string `xml:"subtotal,attr"`
}

type xmlPivotCacheDefinition struct {
	CacheSource struct {
		WorksheetSource struct {
			Ref   string `xml:"ref,attr"`
			Sheet string `xml:"sheet,attr"`
			Name  string `xml:"name,attr"`
		} `xml:"worksheetSource"`
	} `xml:"cacheSource"`
	CacheFields struct {
		Fields []xmlPivotCacheField `xml:"cacheField"`
	} `xml:"cacheFields"`
}

type xmlPivotCacheField struct {
	Name        string           `xml:"name,attr"`
	SharedItems pivotSharedItems `xml:"sharedItems"`
}

type pivotSharedItem struct {
	Kind string
	Text string
}

type pivotSharedItems struct {
	Items []pivotSharedItem
}

func (s *pivotSharedItems) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			v := ""
			for _, a := range t.Attr {
				if a.Name.Local == "v" {
					v = a.Value
					break
				}
			}
			s.Items = append(s.Items, pivotSharedItem{Kind: t.Name.Local, Text: v})
			if err := d.Skip(); err != nil {
				return err
			}
		case xml.EndElement:
			if t.Name.Local == start.Name.Local {
				return nil
			}
		}
	}
}

type xmlPivotCacheRecords struct {
	Records []xmlPivotCacheRecord `xml:"r"`
}

type xmlPivotCacheRecord struct {
	Fields []pivotSharedItem
}

func (r *xmlPivotCacheRecord) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			v := ""
			for _, a := range t.Attr {
				if a.Name.Local == "v" {
					v = a.Value
					break
				}
			}
			r.Fields = append(r.Fields, pivotSharedItem{Kind: t.Name.Local, Text: v})
			if err := d.Skip(); err != nil {
				return err
			}
		case xml.EndElement:
			if t.Name.Local == start.Name.Local {
				return nil
			}
		}
	}
}

type pivotCacheData struct {
	fieldNames  []string
	records     []engine.PivotRecord
	source      *engine.PivotSource
	recordsPath string
}

func uniquePivotName(wb *engine.Workbook, name, sheetName string) string {
	if _, exists := wb.PivotTable(name); !exists {
		return name
	}
	base := name
	suffix := strings.TrimSpace(sheetName)
	for i := 1; ; i++ {
		candidate := base
		if suffix != "" {
			if i == 1 {
				candidate = fmt.Sprintf("%s (%s)", base, suffix)
			} else {
				candidate = fmt.Sprintf("%s (%s %d)", base, suffix, i)
			}
		} else {
			candidate = fmt.Sprintf("%s %d", base, i)
		}
		if _, exists := wb.PivotTable(candidate); !exists {
			return candidate
		}
	}
}

// loadWorkbookPivots parses pivot cache definitions/records and pivot table
// definitions referenced by worksheets into engine.PivotTable models. When
// every imported pivot and cache parses, the source parts are consumed from
// extras so the writer regenerates them from the models; unknown or malformed
// parts are otherwise skipped and remain preserved verbatim.
func loadWorkbookPivots(wb *engine.Workbook, files map[string]*zip.File, wbDoc xmlWorkbook, relTarget map[string]string, sheetPaths []string, chartSheetRelIDs map[uint16]string, extras *engine.PackageExtras) {
	if len(wbDoc.PivotCaches.PivotCache) == 0 {
		return
	}
	sheetByName := make(map[string]uint16, len(wbDoc.Sheets.Sheet))
	for i, s := range wbDoc.Sheets.Sheet {
		sheetByName[strings.ToLower(strings.TrimSpace(s.Name))] = uint16(i)
	}
	caches := make(map[string]*pivotCacheData)
	cachePaths := make(map[string]string)
	cachesOK := true
	for _, pc := range wbDoc.PivotCaches.PivotCache {
		cacheID := strings.TrimSpace(pc.CacheID)
		target, ok := relTarget[strings.TrimSpace(pc.RID)]
		if !ok || cacheID == "" {
			cachesOK = false
			continue
		}
		if data, ok := loadPivotCache(wb, files, target, sheetByName); ok {
			caches[cacheID] = data
			cachePaths[cacheID] = target
		} else {
			cachesOK = false
		}
	}
	if len(caches) == 0 {
		return
	}
	type importedPivot struct {
		pt        engine.PivotTable
		sheet     uint16
		tablePart string
	}
	var imported []importedPivot
	usedCaches := make(map[string]bool)
	allPivots := true
	for i, sheetPath := range sheetPaths {
		if _, isChart := chartSheetRelIDs[uint16(i)]; isChart {
			continue
		}
		relsPath := pathpkg.Join(pathpkg.Dir(sheetPath), "_rels", pathpkg.Base(sheetPath)+".rels")
		relsData, err := readPart(files, relsPath)
		if err != nil {
			continue
		}
		var rels xmlRelationships
		if err := xml.Unmarshal(relsData, &rels); err != nil {
			continue
		}
		for _, rel := range rels.Relationships {
			if !strings.HasSuffix(rel.Type, "/pivotTable") {
				continue
			}
			part := resolveRelTarget(pathpkg.Dir(sheetPath), rel.Target)
			raw, err := readPart(files, part)
			if err != nil {
				allPivots = false
				continue
			}
			var def xmlPivotTableDefinition
			if err := xml.Unmarshal(raw, &def); err != nil {
				allPivots = false
				continue
			}
			cacheID := strings.TrimSpace(def.CacheID)
			cache := caches[cacheID]
			if cache == nil || strings.TrimSpace(def.Location.Ref) == "" {
				allPivots = false
				continue
			}
			rect, ok := parseMergeRef(uint16(i), def.Location.Ref)
			if !ok {
				allPivots = false
				continue
			}
			pt := engine.PivotTable{
				Name:  strings.TrimSpace(def.Name),
				Sheet: uint16(i),
				R1:    rect.R1, C1: rect.C1,
				R2: rect.R2, C2: rect.C2,
				Fields:     append([]string(nil), cache.fieldNames...),
				Records:    cache.records,
				DataOnRows: strings.TrimSpace(def.DataOnRows) == "1" || strings.EqualFold(strings.TrimSpace(def.DataOnRows), "true"),
			}
			if cache.source != nil {
				src := *cache.source
				pt.Source = &src
			}
			if pt.Name == "" {
				pt.Name = "PivotTable"
			}
			fieldName := func(idx string) string {
				n, err := strconv.Atoi(strings.TrimSpace(idx))
				if err != nil || n < 0 || n >= len(cache.fieldNames) {
					return ""
				}
				return cache.fieldNames[n]
			}
			for _, f := range def.RowFields.Fields {
				if name := fieldName(f.X); name != "" {
					pt.RowFields = append(pt.RowFields, name)
				}
			}
			for _, f := range def.ColFields.Fields {
				if name := fieldName(f.X); name != "" {
					pt.ColFields = append(pt.ColFields, name)
				}
			}
			for _, df := range def.DataFields.Fields {
				src := fieldName(df.Fld)
				if src == "" {
					continue
				}
				name := strings.TrimSpace(df.Name)
				if name == "" {
					name = src
				}
				agg := strings.TrimSpace(df.Subtotal)
				if agg == "" {
					agg = "sum"
				}
				pt.DataFields = append(pt.DataFields, engine.PivotDataField{
					Name: name, Field: src, Aggregation: agg,
				})
			}
			if len(pt.DataFields) == 0 {
				allPivots = false
				continue
			}
			imported = append(imported, importedPivot{
				pt: pt, sheet: uint16(i), tablePart: part,
			})
			usedCaches[cacheID] = true
		}
	}
	if len(imported) == 0 {
		return
	}
	for i := range imported {
		name := imported[i].pt.Name
		if _, exists := wb.PivotTable(name); exists {
			name = uniquePivotName(wb, name, wb.SheetName(imported[i].sheet))
		}
		imported[i].pt.Name = name
		_ = wb.SetPivotTable(imported[i].pt)
	}
	if !allPivots || !cachesOK || extras == nil || len(usedCaches) != len(wbDoc.PivotCaches.PivotCache) {
		return
	}
	consumed := make(map[string]bool)
	for _, ip := range imported {
		consumed[ip.tablePart] = true
		consumed[partRelsPath(ip.tablePart)] = true
	}
	for i, sheetPath := range sheetPaths {
		if _, isChart := chartSheetRelIDs[uint16(i)]; isChart {
			continue
		}
		rels := extras.SheetRels[uint16(i)]
		if len(rels) == 0 {
			continue
		}
		kept := make([]engine.PackageRel, 0, len(rels))
		changed := false
		for _, rel := range rels {
			if strings.HasSuffix(rel.Type, "/pivotTable") {
				part := resolveRelTarget(pathpkg.Dir(sheetPath), rel.Target)
				if consumed[part] {
					changed = true
					continue
				}
			}
			kept = append(kept, rel)
		}
		if !changed {
			continue
		}
		if len(kept) == 0 {
			delete(extras.SheetRels, uint16(i))
		} else {
			extras.SheetRels[uint16(i)] = kept
		}
	}
	for cacheID := range usedCaches {
		cachePath := cachePaths[cacheID]
		if cachePath == "" {
			continue
		}
		consumed[cachePath] = true
		consumed[partRelsPath(cachePath)] = true
		if rec := caches[cacheID].recordsPath; rec != "" {
			consumed[rec] = true
		}
		keptWB := extras.WorkbookRels[:0]
		for _, rel := range extras.WorkbookRels {
			if resolveRelTarget("xl", rel.Target) == cachePath {
				continue
			}
			keptWB = append(keptWB, rel)
		}
		extras.WorkbookRels = keptWB
	}
	keptElements := extras.WorkbookElements[:0]
	for _, raw := range extras.WorkbookElements {
		if elementLocalName(raw) == "pivotCaches" {
			continue
		}
		keptElements = append(keptElements, raw)
	}
	extras.WorkbookElements = keptElements
	dropExtraParts(extras, consumed)
}

func loadPivotCache(wb *engine.Workbook, files map[string]*zip.File, cachePath string, sheetByName map[string]uint16) (*pivotCacheData, bool) {
	raw, err := readPart(files, cachePath)
	if err != nil {
		return nil, false
	}
	var def xmlPivotCacheDefinition
	if err := xml.Unmarshal(raw, &def); err != nil {
		return nil, false
	}
	data := &pivotCacheData{}
	for _, f := range def.CacheFields.Fields {
		data.fieldNames = append(data.fieldNames, f.Name)
	}
	ws := def.CacheSource.WorksheetSource
	if strings.TrimSpace(ws.Name) != "" {
		data.source = &engine.PivotSource{Name: strings.TrimSpace(ws.Name)}
	} else if strings.TrimSpace(ws.Sheet) != "" && strings.TrimSpace(ws.Ref) != "" {
		if sheetIdx, ok := sheetByName[strings.ToLower(strings.TrimSpace(ws.Sheet))]; ok {
			if rect, ok := parseMergeRef(sheetIdx, ws.Ref); ok {
				data.source = &engine.PivotSource{
					Sheet: sheetIdx, R1: rect.R1, C1: rect.C1, R2: rect.R2, C2: rect.C2,
					HasHeader: true,
				}
			}
		}
	}
	// Locate the records part through the cache definition's relationships.
	relsPath := partRelsPath(cachePath)
	recordsPath := ""
	if relsData, err := readPart(files, relsPath); err == nil {
		var rels xmlRelationships
		if xml.Unmarshal(relsData, &rels) == nil {
			for _, rel := range rels.Relationships {
				if strings.HasSuffix(rel.Type, "/pivotCacheRecords") {
					recordsPath = resolveRelTarget(pathpkg.Dir(cachePath), rel.Target)
					break
				}
			}
		}
	}
	if recordsPath == "" {
		return nil, false
	}
	data.recordsPath = recordsPath
	recRaw, err := readPart(files, recordsPath)
	if err != nil {
		return nil, false
	}
	var recDoc xmlPivotCacheRecords
	if err := xml.Unmarshal(recRaw, &recDoc); err != nil {
		return nil, false
	}
	sharedValues := make([][]cell.CellValue, len(def.CacheFields.Fields))
	for i, f := range def.CacheFields.Fields {
		if len(f.SharedItems.Items) == 0 {
			continue
		}
		vals := make([]cell.CellValue, len(f.SharedItems.Items))
		for j, item := range f.SharedItems.Items {
			vals[j] = pivotSharedItemValue(wb, item)
		}
		sharedValues[i] = vals
	}
	for _, rec := range recDoc.Records {
		out := make(engine.PivotRecord, len(data.fieldNames))
		for i, name := range data.fieldNames {
			var val cell.CellValue
			if i < len(rec.Fields) {
				item := rec.Fields[i]
				switch item.Kind {
				case "x":
					idx, err := strconv.Atoi(strings.TrimSpace(item.Text))
					if err == nil && idx >= 0 && idx < len(sharedValues[i]) {
						val = sharedValues[i][idx]
					} else {
						val = cell.NewEmpty()
					}
				default:
					val = pivotSharedItemValue(wb, item)
				}
			} else {
				val = cell.NewEmpty()
			}
			out[name] = val
		}
		data.records = append(data.records, out)
	}
	return data, true
}

func pivotSharedItemValue(wb *engine.Workbook, item pivotSharedItem) cell.CellValue {
	text := item.Text
	switch item.Kind {
	case "n":
		f, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil {
			return cell.NewEmpty()
		}
		return cell.NewNumber(f)
	case "b":
		v := strings.TrimSpace(text)
		return cell.NewBool(v == "1" || strings.EqualFold(v, "true"))
	case "e":
		if ec, ok := cell.ErrFromLiteral(strings.TrimSpace(text)); ok {
			return cell.NewError(ec)
		}
		return cell.NewError(cell.ErrValue)
	case "m":
		return cell.NewEmpty()
	case "s", "d":
		if text == "" {
			return cell.NewEmpty()
		}
		return cell.NewString(wb.Intern(text))
	default:
		if text == "" {
			return cell.NewEmpty()
		}
		return cell.NewString(wb.Intern(text))
	}
}
