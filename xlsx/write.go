package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

type outCell struct {
	coord     cell.Coord
	val       cell.CellValue
	formula   string
	dataTable *engine.DataTable
}

type tablePlan struct {
	table engine.Table
	id    int
	part  string
	relID string
	sheet uint16
}

// Save writes wb to path as .xlsx.
func Save(wb *engine.Workbook, path string) error {
	data, err := Marshal(wb)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Write writes wb as .xlsx to w.
func Write(wb *engine.Workbook, w io.Writer) error {
	data, err := Marshal(wb)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// Marshal serializes wb to .xlsx bytes.
func Marshal(wb *engine.Workbook) ([]byte, error) {
	snap := wb.PublishSnapshot()
	if len(snap.Sheets) == 0 {
		return nil, fmt.Errorf("xlsx: cannot write a workbook with no sheets")
	}

	perSheet := make([]map[cell.Coord]outCell, len(snap.Sheets))
	for i := range perSheet {
		perSheet[i] = make(map[cell.Coord]outCell)
	}

	for key, tile := range snap.Tiles {
		sh := key.Sheet()
		if int(sh) >= len(perSheet) {
			continue
		}
		baseRow := key.TileRow() * storage.TileSize
		baseCol := key.TileCol() * storage.TileSize
		for idx := 0; idx < storage.CellsPerTile; idx++ {
			if !tile.IsPopulatedLocal(idx) {
				continue
			}
			c := cell.MakeCoord(sh, baseRow+uint32(idx/storage.TileSize), baseCol+uint32(idx%storage.TileSize))
			perSheet[sh][c] = outCell{coord: c, val: tile.Cells[idx]}
		}
	}
	sheetLookup := make(sheetLookup, len(snap.Sheets))
	for _, s := range snap.Sheets {
		sheetLookup[strings.ToLower(s.Name)] = s.ID
	}
	for c, id := range snap.Formulas {
		sh := c.Sheet()
		if int(sh) >= len(perSheet) {
			continue
		}
		oc := perSheet[sh][c]
		oc.coord = c
		raw := snap.In.Get(id)
		if restored, err := formula.RestoreFuturePrefixes(raw, c.Sheet(), sheetLookup); err == nil {
			raw = restored
		}
		oc.formula = strings.TrimPrefix(raw, "=")
		perSheet[sh][c] = oc
	}
	for c, id := range snap.OpaqueFormulas {
		sh := c.Sheet()
		if int(sh) >= len(perSheet) {
			continue
		}
		oc := perSheet[sh][c]
		oc.coord = c
		oc.formula = strings.TrimPrefix(snap.In.Get(id), "=")
		perSheet[sh][c] = oc
	}
	// Styled empty cells have no tile value or formula but still need a <c>
	// element so their style index survives the round-trip.
	for c, style := range snap.CellStyles {
		if style == 0 {
			continue
		}
		sh := c.Sheet()
		if int(sh) >= len(perSheet) {
			continue
		}
		if _, ok := perSheet[sh][c]; !ok {
			perSheet[sh][c] = outCell{coord: c, val: cell.NewEmpty()}
		}
	}

	// What-if data tables serialize as <f t="dataTable"> on the body's top-left
	// cell, with the corner output formula kept as an ordinary formula.
	for _, dt := range snap.DataTables {
		sh := dt.Formula.Sheet()
		if int(sh) >= len(perSheet) {
			continue
		}
		coord := cell.MakeCoord(sh, dt.R1, dt.C1)
		oc, ok := perSheet[sh][coord]
		if !ok {
			oc = outCell{coord: coord, val: snap.CellAt(coord)}
		}
		cp := dt
		oc.dataTable = &cp
		perSheet[sh][coord] = oc
	}

	// Dynamic-array spill anchors get XLDAPR metadata records and a cm index so
	// a reload can restore dynamic spill semantics instead of a fixed CSE range.
	// Blocked spills and dynamic-array #CALC! results are also dynamic array
	// formulas in Excel's file format, even though they produce no spill record.
	dynAnchors := make([]cell.Coord, 0, len(snap.Spills))
	dynSeen := make(map[cell.Coord]bool, len(snap.Spills))
	for c := range snap.Spills {
		if _, ok := snap.Formulas[c]; ok {
			dynAnchors = append(dynAnchors, c)
			dynSeen[c] = true
		}
	}
	dynErrAnchors := make(map[cell.Coord]bool)
	for c := range snap.Formulas {
		v := snap.CellAt(c)
		if v.Type != cell.TypeError || (v.Err != cell.ErrSpill && v.Err != cell.ErrCalc) {
			continue
		}
		dynErrAnchors[c] = true
		if !dynSeen[c] {
			// Legacy CSE array footprints already get t="array" and their ref.
			if _, isCSE := snap.ArrayRefs[c]; !isCSE {
				dynAnchors = append(dynAnchors, c)
				dynSeen[c] = true
			}
		}
	}
	sort.Slice(dynAnchors, func(i, j int) bool { return dynAnchors[i] < dynAnchors[j] })
	cmIndex := make(map[cell.Coord]int, len(dynAnchors))
	for i, c := range dynAnchors {
		cmIndex[c] = i + 1
	}
	hasMeta := len(dynAnchors) > 0

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, content string) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(w, content)
		return err
	}

	tables := append([]engine.Table(nil), snap.Tables...)
	sort.Slice(tables, func(i, j int) bool {
		if tables[i].Sheet != tables[j].Sheet {
			return tables[i].Sheet < tables[j].Sheet
		}
		li, lj := strings.ToLower(tables[i].Name), strings.ToLower(tables[j].Name)
		if li != lj {
			return li < lj
		}
		return tables[i].Name < tables[j].Name
	})
	var plans []tablePlan
	for _, t := range tables {
		if int(t.Sheet) < len(snap.Sheets) {
			plans = append(plans, tablePlan{table: t, sheet: t.Sheet})
		}
	}
	extras := snap.Extras
	sheetPlans := make([][]tablePlan, len(snap.Sheets))
	for i := range plans {
		plans[i].id = i + 1
		plans[i].part = fmt.Sprintf("xl/tables/table%d.xml", i+1)
		sheetPlans[plans[i].sheet] = append(sheetPlans[plans[i].sheet], plans[i])
	}
	for s := range sheetPlans {
		used := make(map[string]bool)
		for _, r := range extras.SheetRels[uint16(s)] {
			used[r.ID] = true
		}
		for j := range sheetPlans[s] {
			sheetPlans[s][j].relID = allocRelID(used)
		}
	}
	commentPlans, commentPlanBySheet := planComments(snap, extras, sheetPlans)
	threadedPlans, threadedPlanBySheet := planThreadedComments(snap, extras)
	personPlan := planThreadedPersons(snap, extras)
	chartPlans, chartPlanBySheet := planCharts(snap, extras)
	chartSheetSheets := make(map[uint16]bool)
	for sheet := range extras.ChartSheetRelIDs {
		chartSheetSheets[sheet] = true
	}
	for i := range chartPlans {
		if chartPlans[i].chartSheet {
			chartSheetSheets[chartPlans[i].sheet] = true
		}
	}
	pivotPlans := planPivotLayouts(snap, extras)
	pivotBySheet := make(map[uint16][]int)
	for i := range pivotPlans {
		pivotBySheet[pivotPlans[i].pivot.Sheet] = append(pivotBySheet[pivotPlans[i].pivot.Sheet], i)
	}
	usedRoot := make(map[string]bool)
	for _, r := range extras.RootRels {
		usedRoot[r.ID] = true
	}
	officeRelID := allocRelID(usedRoot)

	usedWB := make(map[string]bool)
	for _, r := range extras.WorkbookRels {
		usedWB[r.ID] = true
	}
	themePlan := planThemeWrite(snap, extras, usedWB)
	columnarPlan := planColumnarTables(snap, extras, usedWB)
	sheetsModelsPlan := planSheetsModels(snap, extras, usedWB)
	relationalPlan := planRelationalModels(snap, extras, usedWB)
	scenarioPlan := planScenarioModels(snap, extras, usedWB)
	externalPlans := planExternalLinks(snap, extras, usedWB)
	if personPlan.NeedRel {
		personPlan.RelID = allocRelID(usedWB)
	}
	sheetRelIDs := make([]string, len(snap.Sheets))
	for i := range snap.Sheets {
		if rid, ok := extras.ChartSheetRelIDs[uint16(i)]; ok {
			sheetRelIDs[i] = rid
			continue
		}
		sheetRelIDs[i] = allocRelID(usedWB)
	}
	stylesRelID := allocRelID(usedWB)
	metaRelID := ""
	if hasMeta {
		metaRelID = allocRelID(usedWB)
	}
	genWB := make([]engine.PackageRel, 0, len(pivotPlans)+len(externalPlans)+2)
	if themePlan.GenRel != nil {
		genWB = append(genWB, *themePlan.GenRel)
	}
	if columnarPlan.GenRel != nil {
		genWB = append(genWB, *columnarPlan.GenRel)
	}
	if sheetsModelsPlan.GenRel != nil {
		genWB = append(genWB, *sheetsModelsPlan.GenRel)
	}
	if relationalPlan.GenRel != nil {
		genWB = append(genWB, *relationalPlan.GenRel)
	}
	if scenarioPlan.GenRel != nil {
		genWB = append(genWB, *scenarioPlan.GenRel)
	}
	for _, ep := range externalPlans {
		genWB = append(genWB, engine.PackageRel{
			ID:     ep.RelID,
			Type:   nsRelationships + "/externalLink",
			Target: strings.TrimPrefix(ep.Part, "xl/"),
		})
	}
	if personPlan.NeedRel && personPlan.Part != "" {
		genWB = append(genWB, engine.PackageRel{
			ID:     personPlan.RelID,
			Type:   nsPersonRel,
			Target: strings.TrimPrefix(personPlan.Part, "xl/"),
		})
	}
	for i := range pivotPlans {
		pivotPlans[i].cacheWBRelID = allocRelID(usedWB)
		genWB = append(genWB, engine.PackageRel{
			ID:     pivotPlans[i].cacheWBRelID,
			Type:   nsRelationships + "/pivotCacheDefinition",
			Target: strings.TrimPrefix(pivotPlans[i].cacheDefPart, "xl/"),
		})
	}
	for i := range chartPlans {
		if !chartPlans[i].chartSheet {
			continue
		}
		sheet := chartPlans[i].sheet
		if int(sheet) >= len(sheetRelIDs) {
			continue
		}
		genWB = append(genWB, engine.PackageRel{
			ID:     sheetRelIDs[sheet],
			Type:   nsRelationships + "/chartsheet",
			Target: strings.TrimPrefix(chartPlans[i].sheetPart, "xl/"),
		})
	}

	cfRules := sortedConditionalFormats(snap)
	stylesDoc, dxfIDs, colorDxfIDs, err := augmentStylesDoc(string(snap.StylesXML), snap.StyleSpecs, snap.BaseStyleSpecs, snap.NamedStyles, snap.NamedStylesModeled, cfRules, snap.AutoFilters, snap.Theme)
	if err != nil {
		return nil, err
	}
	writeColorResolver := newStyleColorResolver(snap.Theme, snap.StylesXML)
	writeDxfs := styleDxfs(snap.StylesXML, writeColorResolver)
	parts := []struct{ name, content string }{
		{"[Content_Types].xml", contentTypesXML(len(snap.Sheets), len(plans), hasMeta, extras, chartSheetSheets, commentPlans, chartPlans, pivotPlans, externalPlans, threadedPlans, personPlan, themePlan.ContentTypePart, columnarPlan.ContentTypePart, sheetsModelsPlan.ContentTypePart, relationalPlan.ContentTypePart, scenarioPlan.ContentTypePart)},
		{"_rels/.rels", rootRelsXML(officeRelID, extras.RootRels)},
		{"xl/workbook.xml", workbookXML(snap, sheetRelIDs, extras.WorkbookElements, extras.WorkbookRootAttrs, pivotPlans, externalPlans)},
		{"xl/_rels/workbook.xml.rels", workbookRelsXML(sheetRelIDs, stylesRelID, metaRelID, extras.WorkbookRels, genWB, chartSheetSheets)},
		{"xl/styles.xml", stylesDoc},
	}
	if hasMeta {
		parts = append(parts, struct{ name, content string }{
			"xl/metadata.xml", dynamicMetadataXML(len(dynAnchors)),
		})
	}
	generated := make(map[string]bool, len(parts)+4*len(snap.Sheets))
	for _, p := range parts {
		generated[p.name] = true
		if err := add(p.name, p.content); err != nil {
			return nil, err
		}
	}
	if themePlan.Write {
		if err := add(themePlan.Part, themePlan.Content); err != nil {
			return nil, err
		}
		generated[themePlan.Part] = true
	}
	if columnarPlan.Write {
		if err := add(columnarPlan.Part, columnarPlan.Content); err != nil {
			return nil, err
		}
		generated[columnarPlan.Part] = true
	}
	if sheetsModelsPlan.Write {
		if err := add(sheetsModelsPlan.Part, sheetsModelsPlan.Content); err != nil {
			return nil, err
		}
		generated[sheetsModelsPlan.Part] = true
	}
	if relationalPlan.Write {
		if err := add(relationalPlan.Part, relationalPlan.Content); err != nil {
			return nil, err
		}
		generated[relationalPlan.Part] = true
	}
	if scenarioPlan.Write {
		if err := add(scenarioPlan.Part, scenarioPlan.Content); err != nil {
			return nil, err
		}
		generated[scenarioPlan.Part] = true
	}
	for _, ep := range externalPlans {
		if err := add(ep.Part, externalLinkPartXML(ep)); err != nil {
			return nil, err
		}
		generated[ep.Part] = true
		relsPart := externalLinkRelsPath(ep.Part)
		if err := add(relsPart, externalLinkRelsXML(ep)); err != nil {
			return nil, err
		}
		generated[relsPart] = true
	}
	if personPlan.Part != "" {
		if err := add(personPlan.Part, personPlan.Content); err != nil {
			return nil, err
		}
		generated[personPlan.Part] = true
	}

	for i := range snap.Sheets {
		if chartSheetSheets[uint16(i)] {
			// Chartsheets are emitted from chart plans or preserved verbatim.
			continue
		}
		coords := make([]cell.Coord, 0, len(perSheet[i]))
		for c := range perSheet[i] {
			coords = append(coords, c)
		}
		sort.Slice(coords, func(a, b int) bool { return coords[a] < coords[b] })
		cells := make([]outCell, 0, len(coords))
		for _, c := range coords {
			cells = append(cells, perSheet[i][c])
		}
		name := fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		extraRels := extras.SheetRels[uint16(i)]
		cplan := commentPlanBySheet[uint16(i)]
		tplan := threadedPlanBySheet[uint16(i)]
		hlPlans, hlRels := planSheetHyperlinks(snap, uint16(i), extras, sheetPlans[i], cplan)
		chplan := chartPlanBySheet[uint16(i)]
		usedSheetRels := make(map[string]bool)
		for _, r := range extraRels {
			usedSheetRels[r.ID] = true
		}
		for _, tp := range sheetPlans[i] {
			usedSheetRels[tp.relID] = true
		}
		if cplan != nil {
			usedSheetRels[cplan.commentsRelID] = true
			usedSheetRels[cplan.vmlRelID] = true
		}
		for _, r := range hlRels {
			usedSheetRels[r.ID] = true
		}
		if chplan != nil {
			chplan.drawingRelID = allocRelID(usedSheetRels)
		}
		if tplan != nil {
			tplan.relID = allocRelID(usedSheetRels)
		}
		pivotRel := make([]engine.PackageRel, 0, len(pivotBySheet[uint16(i)]))
		for _, idx := range pivotBySheet[uint16(i)] {
			relID := allocRelID(usedSheetRels)
			pivotPlans[idx].tableRelID = relID
			pivotRel = append(pivotRel, engine.PackageRel{
				ID:     relID,
				Type:   nsRelationships + "/pivotTable",
				Target: "../pivotTables/" + baseName(pivotPlans[idx].tablePart),
			})
		}
		allRels := make([]engine.PackageRel, 0, len(extraRels)+len(hlRels)+len(pivotRel)+4)
		allRels = append(allRels, extraRels...)
		if cplan != nil {
			allRels = append(allRels,
				engine.PackageRel{ID: cplan.commentsRelID, Type: nsRelationships + "/comments", Target: "../" + strings.TrimPrefix(cplan.commentsPart, "xl/")},
				engine.PackageRel{ID: cplan.vmlRelID, Type: nsRelationships + "/vmlDrawing", Target: "../" + strings.TrimPrefix(cplan.vmlPart, "xl/")},
			)
		}
		allRels = append(allRels, hlRels...)
		if chplan != nil {
			allRels = append(allRels, engine.PackageRel{
				ID:     chplan.drawingRelID,
				Type:   nsRelationships + "/drawing",
				Target: "../" + strings.TrimPrefix(chplan.drawingPart, "xl/"),
			})
		}
		if tplan != nil {
			allRels = append(allRels, engine.PackageRel{
				ID:     tplan.relID,
				Type:   nsThreadedRel,
				Target: "../" + strings.TrimPrefix(tplan.part, "xl/"),
			})
		}
		allRels = append(allRels, pivotRel...)
		shared := planSharedFormulas(snap, uint16(i), cells, sheetLookup)
		if err := add(name, worksheetXML(snap, uint16(i), cells, shared, sheetPlans[i], cmIndex, dynErrAnchors, dxfIDs, colorDxfIDs, extras.SheetElements[uint16(i)], extras.SheetRootAttrs[uint16(i)], allRels, cplan, hlPlans, chplan)); err != nil {
			return nil, err
		}
		generated[name] = true
		if len(sheetPlans[i]) > 0 || len(allRels) > 0 {
			relsName := fmt.Sprintf("xl/worksheets/_rels/sheet%d.xml.rels", i+1)
			if err := add(relsName, worksheetRelsXML(allRels, sheetPlans[i])); err != nil {
				return nil, err
			}
			generated[relsName] = true
			for _, p := range sheetPlans[i] {
				rawTable := extras.TableXML[strings.ToLower(p.table.Name)]
				if err := add(p.part, tableXML(p.table, p.id, rawTable, tableAutoFilter(snap, p.table), tableSortState(snap, p.table), colorDxfIDs, writeDxfs, snap.Relationships)); err != nil {
					return nil, err
				}
				generated[p.part] = true
			}
		}
		if cplan != nil {
			if err := add(cplan.commentsPart, commentsFileXML(cplan.comments)); err != nil {
				return nil, err
			}
			generated[cplan.commentsPart] = true
			if err := add(cplan.vmlPart, vmlDrawingXML(cplan.comments)); err != nil {
				return nil, err
			}
			generated[cplan.vmlPart] = true
		}
		if chplan != nil {
			if err := add(chplan.drawingPart, drawingXML(chplan)); err != nil {
				return nil, err
			}
			generated[chplan.drawingPart] = true
			drawingRelsName := "xl/drawings/_rels/" + baseName(chplan.drawingPart) + ".rels"
			if err := add(drawingRelsName, drawingRelsXML(chplan)); err != nil {
				return nil, err
			}
			generated[drawingRelsName] = true
			for _, item := range chplan.items {
				if err := add(item.part, chartXML(item.chart, snap.Sheets[i].Name)); err != nil {
					return nil, err
				}
				generated[item.part] = true
			}
		}
		if tplan != nil {
			if err := add(tplan.part, threadedCommentsFileXML(tplan.comments)); err != nil {
				return nil, err
			}
			generated[tplan.part] = true
		}
	}
	for _, plan := range chartPlans {
		if !plan.chartSheet {
			continue
		}
		if err := add(plan.sheetPart, chartsheetXML(&plan)); err != nil {
			return nil, err
		}
		generated[plan.sheetPart] = true
		sheetRelsPart := partRelsPath(plan.sheetPart)
		if err := add(sheetRelsPart, chartSheetRelsXML(&plan)); err != nil {
			return nil, err
		}
		generated[sheetRelsPart] = true
		if err := add(plan.drawingPart, drawingXML(&plan)); err != nil {
			return nil, err
		}
		generated[plan.drawingPart] = true
		drawingRelsName := partRelsPath(plan.drawingPart)
		if err := add(drawingRelsName, drawingRelsXML(&plan)); err != nil {
			return nil, err
		}
		generated[drawingRelsName] = true
		for _, item := range plan.items {
			if err := add(item.part, chartXML(item.chart, snap.Sheets[plan.sheet].Name)); err != nil {
				return nil, err
			}
			generated[item.part] = true
		}
	}
	for _, plan := range pivotPlans {
		sheetName := ""
		if int(plan.pivot.Sheet) < len(snap.Sheets) {
			sheetName = snap.Sheets[plan.pivot.Sheet].Name
		}
		sourceSheetName := sheetName
		if plan.pivot.Source != nil && int(plan.pivot.Source.Sheet) < len(snap.Sheets) {
			sourceSheetName = snap.Sheets[plan.pivot.Source.Sheet].Name
		}
		if err := add(plan.tablePart, pivotTableDefinitionXML(plan.pivot, plan.cacheID, plan.fieldNames)); err != nil {
			return nil, err
		}
		generated[plan.tablePart] = true
		tableRelsPart := partRelsPath(plan.tablePart)
		if err := add(tableRelsPart, pivotTableRelsXML(plan)); err != nil {
			return nil, err
		}
		generated[tableRelsPart] = true
		if err := add(plan.cacheDefPart, pivotCacheDefinitionXML(plan.pivot, plan.fieldNames, sourceSheetName, len(plan.pivot.Records), snap.In.Get)); err != nil {
			return nil, err
		}
		generated[plan.cacheDefPart] = true
		if err := add(plan.cacheRecordsPart, pivotCacheRecordsXML(plan.pivot, plan.fieldNames, snap.In.Get)); err != nil {
			return nil, err
		}
		generated[plan.cacheRecordsPart] = true
		if err := add(plan.cacheRelsPart, pivotCacheRelsXML(plan)); err != nil {
			return nil, err
		}
		generated[plan.cacheRelsPart] = true
	}

	// Preserve unknown/auxiliary parts verbatim.
	for _, name := range extras.SortedPartNames() {
		if generated[name] {
			continue
		}
		if err := add(name, string(extras.Parts[name])); err != nil {
			return nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// writeRel emits one preserved relationship, including TargetMode.
func writeRel(b *strings.Builder, r engine.PackageRel) {
	mode := ""
	if r.TargetMode != "" {
		mode = fmt.Sprintf(` TargetMode="%s"`, esc(r.TargetMode))
	}
	fmt.Fprintf(b, `<Relationship Id="%s" Type="%s" Target="%s"%s/>`, esc(r.ID), esc(r.Type), esc(r.Target), mode)
}

// allocRelID returns the next unused rIdN identifier.
func baseName(part string) string {
	if i := strings.LastIndex(part, "/"); i >= 0 {
		return part[i+1:]
	}
	return part
}

func allocRelID(used map[string]bool) string {
	for i := 1; ; i++ {
		id := fmt.Sprintf("rId%d", i)
		if !used[id] {
			used[id] = true
			return id
		}
	}
}

// worksheetChildOrder follows the OOXML CT_Worksheet child sequence. Excel
// rejects worksheets whose children are out of schema order, so preserved raw
// elements and generated elements are merged by this rank.
var worksheetChildOrder = map[string]int{
	"sheetPr": 0, "dimension": 1, "sheetViews": 2, "sheetFormatPr": 3,
	"cols": 4, "sheetData": 5, "sheetCalcPr": 6, "sheetProtection": 7,
	"protectedRanges": 8, "scenarios": 9, "autoFilter": 10, "sortState": 11,
	"dataConsolidate": 12, "customSheetViews": 13, "mergeCells": 14,
	"phoneticPr": 15, "conditionalFormatting": 16, "dataValidations": 17,
	"hyperlinks": 18, "printOptions": 19, "pageMargins": 20,
	"pageSetup": 21, "headerFooter": 22, "rowBreaks": 23, "colBreaks": 24,
	"customProperties": 25, "cellWatches": 26, "ignoredErrors": 27,
	"smartTags": 28, "drawing": 29, "legacyDrawing": 30,
	"legacyDrawingHF": 31, "picture": 32, "oleObjects": 33, "controls": 34,
	"webPublishItems": 35, "tableParts": 36,
	// Unknown sheet children stay before the trailing extLst.
	"extLst": 99,
}

const worksheetUnknownOrder = 90

func worksheetXML(snap *engine.Snapshot, sheetID uint16, cells []outCell, shared map[cell.Coord]sharedFormulaCell, tables []tablePlan, cmIndex map[cell.Coord]int, dynErrAnchors map[cell.Coord]bool, dxfIDs map[uint32]int, colorDxfIDs map[string]int, extraElements []string, rootAttrs []string, extraRels []engine.PackageRel, cplan *commentPlan, hyperlinks []hyperlinkPlan, chplan *chartPlan) string {
	meta := snap.SheetMeta[sheetID]
	type segment struct {
		order int
		seq   int
		xml   string
	}
	var segs []segment
	addSeg := func(order int, xml string) {
		if xml == "" {
			return
		}
		segs = append(segs, segment{order: order, seq: len(segs), xml: xml})
	}

	needR := len(tables) > 0 || len(extraRels) > 0
	hasSheetDV := false
	for _, dv := range snap.DataValidations {
		if dv.Sheet == sheetID {
			hasSheetDV = true
			break
		}
	}
	hasSheetCF := false
	for _, cf := range snap.ConditionalFormats {
		if cf.Sheet == sheetID {
			hasSheetCF = true
			break
		}
	}
	hasSheetPR := false
	for _, pr := range snap.ProtectedRanges {
		if pr.Sheet == sheetID {
			hasSheetPR = true
			break
		}
	}
	hasSheetAF := sheetAutoFilter(snap, sheetID) != nil
	_, hasSheetSS := snap.SortState(sheetID, "")
	hasSheetHL := len(hyperlinks) > 0
	page := meta.Page
	sheetPrX := sheetPrXML(meta)
	poX := printOptionsXML(page)
	pmX := pageMarginsXML(page)
	psX := pageSetupXML(page)
	hfX := headerFooterXML(page)
	hasRawSheetPr := false
	for _, raw := range extraElements {
		if elementLocalName(raw) == "sheetPr" {
			hasRawSheetPr = true
			break
		}
	}
	for _, raw := range extraElements {
		if !needR && (strings.Contains(raw, "r:id=") || strings.Contains(raw, "r:embed=")) {
			needR = true
		}
		name := elementLocalName(raw)
		if name == "sheetProtection" || name == "scenarios" ||
			(name == "dataValidations" && hasSheetDV) ||
			(name == "conditionalFormatting" && hasSheetCF) ||
			(name == "protectedRanges" && hasSheetPR) ||
			(name == "autoFilter" && hasSheetAF) ||
			(name == "sortState" && hasSheetSS) ||
			(name == "hyperlinks" && hasSheetHL) ||
			(name == "legacyDrawing" && cplan != nil) ||
			(name == "drawing" && chplan != nil) ||
			(name == "printOptions" && poX != "") ||
			(name == "pageMargins" && pmX != "") ||
			(name == "pageSetup" && psX != "") ||
			(name == "headerFooter" && hfX != "") {
			// Emitted from modeled snapshot state.
			continue
		}
		order, ok := worksheetChildOrder[name]
		if !ok {
			order = worksheetUnknownOrder
		}
		addSeg(order, raw)
	}

	if !hasRawSheetPr && sheetPrX != "" {
		addSeg(worksheetChildOrder["sheetPr"], sheetPrX)
	}
	if meta.FreezeRows > 0 || meta.FreezeCols > 0 || meta.HideGridLines || meta.ZoomScale != 0 {
		var v strings.Builder
		v.WriteString(`<sheetViews><sheetView workbookViewId="0"`)
		if meta.HideGridLines {
			v.WriteString(` showGridLines="0"`)
		}
		if meta.ZoomScale != 0 {
			fmt.Fprintf(&v, ` zoomScale="%d"`, meta.ZoomScale)
		}
		if meta.FreezeRows > 0 || meta.FreezeCols > 0 {
			topLeft := cell.ColumnName(meta.FreezeCols) + strconv.FormatUint(uint64(meta.FreezeRows)+1, 10)
			active := "bottomRight"
			switch {
			case meta.FreezeRows == 0:
				active = "topRight"
			case meta.FreezeCols == 0:
				active = "bottomLeft"
			}
			v.WriteString(`>`)
			fmt.Fprintf(&v, `<pane xSplit="%d" ySplit="%d" topLeftCell="%s" activePane="%s" state="frozen"/>`,
				meta.FreezeCols, meta.FreezeRows, topLeft, active)
			v.WriteString(`</sheetView></sheetViews>`)
		} else {
			v.WriteString(`/></sheetViews>`)
		}
		addSeg(worksheetChildOrder["sheetViews"], v.String())
	}

	colStyles := snap.ColStyles[sheetID]
	if len(meta.ColWidths) > 0 || len(meta.HiddenCols) > 0 || len(meta.ColOutlineLevels) > 0 || len(meta.CollapsedCols) > 0 || len(colStyles) > 0 {
		colSet := make(map[uint32]bool, len(meta.ColWidths)+len(meta.HiddenCols)+len(meta.ColOutlineLevels)+len(meta.CollapsedCols)+len(colStyles))
		for c := range meta.ColWidths {
			colSet[c] = true
		}
		for c := range meta.HiddenCols {
			colSet[c] = true
		}
		for c := range meta.ColOutlineLevels {
			colSet[c] = true
		}
		for c := range meta.CollapsedCols {
			colSet[c] = true
		}
		for c := range colStyles {
			colSet[c] = true
		}
		cols := make([]uint32, 0, len(colSet))
		for c := range colSet {
			cols = append(cols, c)
		}
		sort.Slice(cols, func(i, j int) bool { return cols[i] < cols[j] })
		var cb strings.Builder
		cb.WriteString(`<cols>`)
		for _, c := range cols {
			w, hasW := meta.ColWidths[c]
			fmt.Fprintf(&cb, `<col min="%d" max="%d"`, c+1, c+1)
			if hasW {
				fmt.Fprintf(&cb, ` width="%s" customWidth="1"`, formatNumber(w))
			}
			if style := colStyles[c]; style != 0 {
				fmt.Fprintf(&cb, ` style="%d"`, style)
			}
			if meta.HiddenCols[c] {
				cb.WriteString(` hidden="1"`)
			}
			if lvl := meta.ColOutlineLevels[c]; lvl > 0 {
				fmt.Fprintf(&cb, ` outlineLevel="%d"`, lvl)
			}
			if meta.CollapsedCols[c] {
				cb.WriteString(` collapsed="1"`)
			}
			cb.WriteString(`/>`)
		}
		cb.WriteString(`</cols>`)
		addSeg(worksheetChildOrder["cols"], cb.String())
	}

	// Cells covered by a legacy CSE array formula footprint (other than the
	// anchor) are written by Excel as array members carrying an empty
	// `<f ca="1"/>` marker; emitting the marker keeps the members recognised
	// as formula cells on round-trip.
	arrayMembers := make(map[cell.Coord]bool)
	for anchor, rect := range snap.ArrayRefs {
		if rect.Sheet != sheetID {
			continue
		}
		for r := rect.R1; r <= rect.R2; r++ {
			for c := rect.C1; c <= rect.C2; c++ {
				coord := cell.MakeCoord(rect.Sheet, r, c)
				if coord != anchor {
					arrayMembers[coord] = true
				}
			}
		}
	}

	rowStyles := snap.RowStyles[sheetID]
	var sd strings.Builder
	sd.WriteString(`<sheetData>`)
	rowSet := make(map[uint32]bool, len(meta.HiddenRows)+len(meta.RowHeights)+len(meta.RowOutlineLevels)+len(meta.CollapsedRows)+len(rowStyles))
	for r := range meta.HiddenRows {
		rowSet[r] = true
	}
	for r := range meta.RowHeights {
		rowSet[r] = true
	}
	for r := range meta.RowOutlineLevels {
		rowSet[r] = true
	}
	for r := range meta.CollapsedRows {
		rowSet[r] = true
	}
	for r := range rowStyles {
		rowSet[r] = true
	}
	for _, oc := range cells {
		rowSet[oc.coord.Row()] = true
	}
	rows := make([]uint32, 0, len(rowSet))
	for r := range rowSet {
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i] < rows[j] })
	cellIdx := 0
	for _, r := range rows {
		sd.WriteString(`<row r="`)
		sd.WriteString(strconv.FormatUint(uint64(r)+1, 10))
		sd.WriteString(`"`)
		if h, ok := meta.RowHeights[r]; ok {
			fmt.Fprintf(&sd, ` ht="%s" customHeight="1"`, formatNumber(h))
		}
		if meta.HiddenRows[r] {
			sd.WriteString(` hidden="1"`)
		}
		if lvl := meta.RowOutlineLevels[r]; lvl > 0 {
			fmt.Fprintf(&sd, ` outlineLevel="%d"`, lvl)
		}
		if meta.CollapsedRows[r] {
			sd.WriteString(` collapsed="1"`)
		}
		if style := rowStyles[r]; style != 0 {
			fmt.Fprintf(&sd, ` s="%d" customFormat="1"`, style)
		}
		sd.WriteString(`>`)
		for cellIdx < len(cells) && cells[cellIdx].coord.Row() == r {
			sc, hasShared := shared[cells[cellIdx].coord]
			sd.WriteString(cellXML(snap, cells[cellIdx], cmIndex[cells[cellIdx].coord], dynErrAnchors[cells[cellIdx].coord], sc, hasShared, arrayMembers[cells[cellIdx].coord]))
			cellIdx++
		}
		sd.WriteString(`</row>`)
	}
	sd.WriteString(`</sheetData>`)
	addSeg(worksheetChildOrder["sheetData"], sd.String())

	if meta.Protected || !meta.ProtectionHash.IsZero() || meta.ProtectionOptions != nil {
		var sp strings.Builder
		sp.WriteString(`<sheetProtection`)
		if meta.Protected {
			sp.WriteString(` sheet="1"`)
		}
		if opts := meta.ProtectionOptions; opts != nil {
			b1 := func(v bool) string {
				if v {
					return "1"
				}
				return "0"
			}
			fmt.Fprintf(&sp, ` objects="%s" scenarios="%s" formatCells="%s" formatColumns="%s" formatRows="%s" insertColumns="%s" insertRows="%s" insertHyperlinks="%s" deleteColumns="%s" deleteRows="%s" selectLockedCells="%s" selectUnlockedCells="%s" sort="%s" autoFilter="%s" pivotTables="%s"`,
				b1(opts.Objects), b1(opts.Scenarios), b1(opts.FormatCells), b1(opts.FormatColumns),
				b1(opts.FormatRows), b1(opts.InsertColumns), b1(opts.InsertRows), b1(opts.InsertHyperlinks),
				b1(opts.DeleteColumns), b1(opts.DeleteRows), b1(opts.SelectLockedCells),
				b1(opts.SelectUnlockedCells), b1(opts.Sort), b1(opts.AutoFilter), b1(opts.PivotTables))
		}
		appendPasswordHashAttrs(&sp, meta.ProtectionHash,
			"password", "algorithmName", "hashValue", "saltValue", "spinCount")
		sp.WriteString(`/>`)
		addSeg(worksheetChildOrder["sheetProtection"], sp.String())
	}
	if sx := scenariosXML(snap, sheetID); sx != "" {
		addSeg(worksheetChildOrder["scenarios"], sx)
	}
	if afx := autoFilterXML(snap, sheetID, colorDxfIDs); afx != "" {
		addSeg(worksheetChildOrder["autoFilter"], afx)
	}
	if ssx := sheetSortStateElement(snap, sheetID); ssx != "" {
		addSeg(worksheetChildOrder["sortState"], ssx)
	}
	if poX != "" {
		addSeg(worksheetChildOrder["printOptions"], poX)
	}
	if pmX != "" {
		addSeg(worksheetChildOrder["pageMargins"], pmX)
	}
	if psX != "" {
		addSeg(worksheetChildOrder["pageSetup"], psX)
	}
	if hfX != "" {
		addSeg(worksheetChildOrder["headerFooter"], hfX)
	}
	if dx := dataValidationsXML(snap, sheetID); dx != "" {
		addSeg(worksheetChildOrder["dataValidations"], dx)
	}
	if prx := protectedRangesXML(snap, sheetID); prx != "" {
		addSeg(worksheetChildOrder["protectedRanges"], prx)
	}
	if cfx := conditionalFormattingXML(snap, sheetID, dxfIDs); cfx != "" {
		addSeg(worksheetChildOrder["conditionalFormatting"], cfx)
	}
	if hlx := hyperlinksXML(hyperlinks); hlx != "" {
		addSeg(worksheetChildOrder["hyperlinks"], hlx)
	}
	if cplan != nil {
		addSeg(worksheetChildOrder["legacyDrawing"], `<legacyDrawing r:id="`+esc(cplan.vmlRelID)+`"/>`)
	}
	if chplan != nil {
		addSeg(worksheetChildOrder["drawing"], `<drawing r:id="`+esc(chplan.drawingRelID)+`"/>`)
	}
	if len(meta.Merges) > 0 {
		var mb strings.Builder
		fmt.Fprintf(&mb, `<mergeCells count="%d">`, len(meta.Merges))
		for _, m := range meta.Merges {
			fmt.Fprintf(&mb, `<mergeCell ref="%s"/>`, mergeRef(m))
		}
		mb.WriteString(`</mergeCells>`)
		addSeg(worksheetChildOrder["mergeCells"], mb.String())
	}
	if len(tables) > 0 {
		var tb strings.Builder
		fmt.Fprintf(&tb, `<tableParts count="%d">`, len(tables))
		for _, t := range tables {
			fmt.Fprintf(&tb, `<tablePart r:id="%s"/>`, esc(t.relID))
		}
		tb.WriteString(`</tableParts>`)
		addSeg(worksheetChildOrder["tableParts"], tb.String())
	}

	sort.SliceStable(segs, func(i, j int) bool {
		if segs[i].order != segs[j].order {
			return segs[i].order < segs[j].order
		}
		return segs[i].seq < segs[j].seq
	})

	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<worksheet xmlns="` + nsSpreadsheetML + `"`)
	if needR || hasRootAttr(rootAttrs, "xmlns:r") {
		b.WriteString(` xmlns:r="` + nsRelationships + `"`)
	}
	writeExtraRootAttrs(&b, rootAttrs)
	b.WriteString(`>`)
	for _, s := range segs {
		b.WriteString(s.xml)
	}
	b.WriteString(`</worksheet>`)
	return b.String()
}

func rootAttrName(raw string) string {
	if i := strings.IndexByte(raw, '='); i >= 0 {
		return strings.TrimSpace(raw[:i])
	}
	return strings.TrimSpace(raw)
}

func hasRootAttr(attrs []string, name string) bool {
	for _, a := range attrs {
		if rootAttrName(a) == name {
			return true
		}
	}
	return false
}

// writeExtraRootAttrs emits preserved namespace/compatibility root attributes,
// skipping the default xmlns and xmlns:r that the writer controls itself.
func writeExtraRootAttrs(b *strings.Builder, attrs []string) {
	for _, a := range attrs {
		name := rootAttrName(a)
		if name == "xmlns" || name == "xmlns:r" {
			continue
		}
		b.WriteString(" ")
		b.WriteString(a)
	}
}

func worksheetRelsXML(extraRels []engine.PackageRel, tables []tablePlan) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkgRels + `">`)
	for _, r := range extraRels {
		writeRel(&b, r)
	}
	for _, t := range tables {
		fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s/table" Target="../tables/table%d.xml"/>`,
			esc(t.relID), nsRelationships, t.id)
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

func tableXML(t engine.Table, id int, raw []byte, af *engine.AutoFilter, ss *engine.SortState, colorDxfIDs map[string]int, dxfs []engine.ConditionalFormatStyle, allRels []engine.Relationship) string {
	if preserved, ok := preserveTableXML(t, id, raw, af, ss, dxfs, allRels); ok {
		return preserved
	}
	var b strings.Builder
	b.WriteString(xmlHeader)
	fmt.Fprintf(&b, `<table xmlns="%s" id="%d" name="%s" displayName="%s" ref="%s"`,
		nsSpreadsheetML, id, esc(encodeOOXMLText(t.Name)), esc(encodeOOXMLText(t.Name)), rangeRef(t.R1, t.C1, t.R2, t.C2))
	if t.HeaderRows == 0 {
		b.WriteString(` headerRowCount="0"`)
	}
	if t.TotalsRows == 0 {
		b.WriteString(` totalsRowShown="0"`)
	} else {
		fmt.Fprintf(&b, ` totalsRowCount="%d"`, t.TotalsRows)
	}
	b.WriteString(`>`)
	filterEnd := t.R2 - t.TotalsRows
	if t.HeaderRows > 0 && filterEnd >= t.R1 {
		b.WriteString(autoFilterElement(af, rangeRef(t.R1, t.C1, filterEnd, t.C2), colorDxfIDs))
	}
	if ss != nil {
		b.WriteString(sortStateElement(*ss))
	}
	fmt.Fprintf(&b, `<tableColumns count="%d">`, len(t.Columns))
	for i, col := range t.Columns {
		if formulaText, ok := tableCalculatedColumnFormula(t, col); ok {
			fmt.Fprintf(&b, `<tableColumn id="%d" name="%s"><calculatedColumnFormula>%s</calculatedColumnFormula></tableColumn>`,
				i+1, esc(encodeOOXMLText(col)), esc(encodeOOXMLText(formulaText)))
			continue
		}
		fmt.Fprintf(&b, `<tableColumn id="%d" name="%s"/>`, i+1, esc(encodeOOXMLText(col)))
	}
	b.WriteString(`</tableColumns>`)
	if !t.Style.IsZero() {
		fmt.Fprintf(&b, `<tableStyleInfo name="%s"`, esc(encodeOOXMLText(t.Style.Name)))
		if t.Style.ShowFirstColumn {
			b.WriteString(` showFirstColumn="1"`)
		}
		if t.Style.ShowLastColumn {
			b.WriteString(` showLastColumn="1"`)
		}
		if t.Style.ShowRowStripes {
			b.WriteString(` showRowStripes="1"`)
		}
		if t.Style.ShowColumnStripes {
			b.WriteString(` showColumnStripes="1"`)
		}
		b.WriteString(`/>`)
	}
	if meta := tableMetadataXML(t, allRels); meta != "" {
		b.WriteString(meta)
	}
	b.WriteString(`</table>`)
	return b.String()
}

// preserveTableXML patches the original table part in place (id, range, name,
// header/totals attributes) so table styles, filters, calculated columns, and
// other metadata survive round-trips. ok is false when the raw XML is missing,
// its column model no longer matches the live table, or modeled table metadata
// (style, calculated columns, filter criteria, schema constraints,
// relationships) changed.
func preserveTableXML(t engine.Table, id int, raw []byte, af *engine.AutoFilter, ss *engine.SortState, dxfs []engine.ConditionalFormatStyle, allRels []engine.Relationship) (string, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return "", false
	}
	var xt xmlTable
	if err := xml.Unmarshal(raw, &xt); err != nil {
		return "", false
	}
	if len(xt.TableColumns.Column) != len(t.Columns) {
		return "", false
	}
	rawCalc := make(map[string]string)
	for i := range t.Columns {
		if strings.TrimSpace(xt.TableColumns.Column[i].Name) != strings.TrimSpace(t.Columns[i]) {
			return "", false
		}
		if formulaText := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(xt.TableColumns.Column[i].CalculatedColumnFormula), "=")); formulaText != "" {
			rawCalc[strings.TrimSpace(xt.TableColumns.Column[i].Name)] = formulaText
		}
	}
	if !tableStringMapsEqual(rawCalc, t.CalculatedColumns) {
		return "", false
	}
	if parseTableStyleInfo(xt.TableStyleInfo) != t.Style {
		return "", false
	}
	if !tableMetadataMatches(t, xt, allRels) {
		return "", false
	}
	rawCols, rawAFOK := rawAutoFilterColumns(xt.AutoFilter, dxfs)
	if af != nil {
		if !rawAFOK || !autoFilterColumnsEqual(rawCols, af.Columns) {
			return "", false
		}
	} else if rawAFOK && len(rawCols) > 0 {
		return "", false
	}
	if xt.SortState != nil {
		if parsed, ok := parseSortState(t.Sheet, t.Name, xt.SortState); ok {
			if ss == nil || !sortStatesEqual(parsed, *ss) {
				return "", false
			}
		} else if ss != nil {
			return "", false
		}
	} else if ss != nil {
		return "", false
	}
	s := string(raw)
	idx := strings.Index(s, "<table")
	if idx < 0 {
		return "", false
	}
	_, end := scanTagEnd([]byte(s), idx)
	if end < 0 {
		return "", false
	}
	tag := s[idx:end]
	tag = patchXMLAttr(tag, "id", strconv.Itoa(id))
	tag = patchXMLAttr(tag, "ref", rangeRef(t.R1, t.C1, t.R2, t.C2))
	encName := esc(encodeOOXMLText(t.Name))
	tag = patchXMLAttr(tag, "name", encName)
	tag = patchXMLAttr(tag, "displayName", encName)
	tag = patchXMLAttr(tag, "headerRowCount", strconv.FormatUint(uint64(t.HeaderRows), 10))
	if t.TotalsRows == 0 {
		tag = removeXMLAttr(tag, "totalsRowCount")
		tag = patchXMLAttr(tag, "totalsRowShown", "0")
	} else {
		tag = patchXMLAttr(tag, "totalsRowCount", strconv.FormatUint(uint64(t.TotalsRows), 10))
		tag = removeXMLAttr(tag, "totalsRowShown")
	}
	return s[:idx] + tag + s[end:], true
}

func tableCalculatedColumnFormula(t engine.Table, column string) (string, bool) {
	for name, formulaText := range t.CalculatedColumns {
		if strings.EqualFold(name, column) {
			return formulaText, true
		}
	}
	return "", false
}

func tableStringMapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		other, ok := b[k]
		if !ok || other != v {
			return false
		}
	}
	return true
}

// appendPasswordHashAttrs emits a protection password hash's OOXML attributes
// using the element-specific attribute names.
func appendPasswordHashAttrs(b *strings.Builder, h engine.PasswordHash, legacyAttr, algAttr, hashAttr, saltAttr, spinAttr string) {
	if h.Password != "" {
		fmt.Fprintf(b, ` %s="%s"`, legacyAttr, esc(h.Password))
	}
	if h.AlgorithmName != "" {
		fmt.Fprintf(b, ` %s="%s"`, algAttr, esc(h.AlgorithmName))
	}
	if h.HashValue != "" {
		fmt.Fprintf(b, ` %s="%s"`, hashAttr, esc(h.HashValue))
	}
	if h.SaltValue != "" {
		fmt.Fprintf(b, ` %s="%s"`, saltAttr, esc(h.SaltValue))
	}
	if h.SpinCount > 0 {
		fmt.Fprintf(b, ` %s="%d"`, spinAttr, h.SpinCount)
	}
}

// scenariosXML emits the worksheet's OOXML <scenarios> block from the engine's
// named scenarios. Scenarios whose input cells are all on sheetID (or that
// have no inputs and belong to the first sheet) are written here.
func scenariosXML(snap *engine.Snapshot, sheetID uint16) string {
	var b strings.Builder
	for _, sc := range snap.Scenarios {
		owner := uint16(0)
		if len(sc.Inputs) > 0 {
			owner = sc.Inputs[0].Coord.Sheet()
			same := true
			for _, in := range sc.Inputs[1:] {
				if in.Coord.Sheet() != owner {
					same = false
					break
				}
			}
			if !same {
				continue
			}
		}
		if owner != sheetID {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("<scenarios>")
		}
		fmt.Fprintf(&b, `<scenario name="%s"`, esc(encodeOOXMLText(sc.Name)))
		if sc.Locked {
			b.WriteString(` locked="1"`)
		}
		if sc.Hidden {
			b.WriteString(` hidden="1"`)
		}
		fmt.Fprintf(&b, ` count="%d"`, len(sc.Inputs))
		if sc.User != "" {
			fmt.Fprintf(&b, ` user="%s"`, esc(encodeOOXMLText(sc.User)))
		}
		if sc.Comment != "" {
			fmt.Fprintf(&b, ` comment="%s"`, esc(encodeOOXMLText(sc.Comment)))
		}
		b.WriteByte('>')
		for _, in := range sc.Inputs {
			fmt.Fprintf(&b, `<inputCells r="%s" val="%s"/>`,
				cellRef(in.Coord), esc(encodeOOXMLText(scenarioValueText(snap, in.Value))))
		}
		b.WriteString(`</scenario>`)
	}
	if b.Len() == 0 {
		return ""
	}
	b.WriteString(`</scenarios>`)
	return b.String()
}

func scenarioValueText(snap *engine.Snapshot, v cell.CellValue) string {
	switch v.Type {
	case cell.TypeNumber:
		return formatNumber(v.Num)
	case cell.TypeBool:
		if v.Bool {
			return "TRUE"
		}
		return "FALSE"
	case cell.TypeString:
		return snap.In.Get(v.Handle)
	case cell.TypeError:
		return v.Err.Literal()
	default:
		return ""
	}
}

func cellRef(coord cell.Coord) string {
	return cell.ColumnName(coord.Col()) + strconv.FormatUint(uint64(coord.Row())+1, 10)
}

func dataTableFormulaXML(dt engine.DataTable) string {
	var b strings.Builder
	b.WriteString(`<f t="dataTable" ref="`)
	b.WriteString(rangeRef(dt.R1, dt.C1, dt.R2, dt.C2))
	b.WriteByte('"')
	switch {
	case dt.HasRowInput && dt.HasColInput:
		fmt.Fprintf(&b, ` dt2D="1" dtr="1" r1="%s" r2="%s"`, cellRef(dt.RowInput), cellRef(dt.ColInput))
	case dt.HasRowInput:
		fmt.Fprintf(&b, ` dtr="1" r1="%s"`, cellRef(dt.RowInput))
	case dt.HasColInput:
		fmt.Fprintf(&b, ` r1="%s"`, cellRef(dt.ColInput))
	}
	b.WriteString(`/>`)
	return b.String()
}

func rangeRef(r1, c1, r2, c2 uint32) string {
	first := cell.ColumnName(c1) + strconv.FormatUint(uint64(r1)+1, 10)
	last := cell.ColumnName(c2) + strconv.FormatUint(uint64(r2)+1, 10)
	return first + ":" + last
}

func mergeRef(m engine.MergeRange) string {
	first := cell.ColumnName(m.C1) + strconv.FormatUint(uint64(m.R1)+1, 10)
	last := cell.ColumnName(m.C2) + strconv.FormatUint(uint64(m.R2)+1, 10)
	return first + ":" + last
}

func cellXML(snap *engine.Snapshot, oc outCell, cm int, dynErr bool, shared sharedFormulaCell, hasShared, arrayMember bool) string {
	ref := cell.ColumnName(oc.coord.Col()) + strconv.FormatUint(uint64(oc.coord.Row())+1, 10)
	val := oc.val
	var attr, inner string

	if oc.formula == "" && oc.dataTable == nil && val.Type == cell.TypeEmpty {
		if arrayMember {
			s := snap.CellStyles[oc.coord]
			styleAttr := ""
			if s != 0 {
				styleAttr = ` s="` + strconv.FormatUint(uint64(s), 10) + `"`
			}
			return `<c r="` + ref + `"` + styleAttr + `><f ca="1"/></c>`
		}
		if s := snap.CellStyles[oc.coord]; s != 0 {
			return `<c r="` + ref + `" s="` + strconv.FormatUint(uint64(s), 10) + `"/>`
		}
		return ""
	}

	if oc.formula == "" && oc.dataTable != nil {
		inner = dataTableFormulaXML(*oc.dataTable)
		switch val.Type {
		case cell.TypeNumber:
			inner += "<v>" + formatNumber(val.Num) + "</v>"
		case cell.TypeBool:
			attr = ` t="b"`
			inner += "<v>" + boolNumber(val.Bool) + "</v>"
		case cell.TypeString:
			attr = ` t="str"`
			inner += "<v>" + esc(encodeOOXMLText(snap.In.Get(val.Handle))) + "</v>"
		case cell.TypeError:
			attr = ` t="e"`
			inner += "<v>" + esc(val.Err.Literal()) + "</v>"
		}
	} else if oc.formula != "" {
		encoded := encodeOOXMLText(oc.formula)
		if rect, ok := snap.ArrayRefs[oc.coord]; ok {
			inner = `<f t="array" ref="` + rangeRef(rect.R1, rect.C1, rect.R2, rect.C2) + `">` + esc(encoded) + "</f>"
		} else if dynErr {
			// A blocked spill (or dynamic-array #CALC!) is still a dynamic array
			// formula. Excel writes it with a single-cell array ref plus cm
			// metadata, and flags blocked spills to always calculate.
			calc := ""
			if val.Type == cell.TypeError && val.Err == cell.ErrSpill {
				calc = ` aca="1" ca="1"`
			}
			inner = `<f t="array"` + calc + ` ref="` + ref + `">` + esc(encoded) + "</f>"
		} else if hasShared {
			if shared.master {
				inner = `<f t="shared" ref="` + shared.ref + `" si="` + strconv.Itoa(shared.si) + `">` + esc(encoded) + "</f>"
			} else {
				inner = `<f t="shared" si="` + strconv.Itoa(shared.si) + `"/>`
			}
		} else {
			inner = "<f>" + esc(encoded) + "</f>"
		}
		switch val.Type {
		case cell.TypeNumber:
			inner += "<v>" + formatNumber(val.Num) + "</v>"
		case cell.TypeBool:
			attr = ` t="b"`
			inner += "<v>" + boolNumber(val.Bool) + "</v>"
		case cell.TypeString:
			attr = ` t="str"`
			inner += "<v>" + esc(encodeOOXMLText(snap.In.Get(val.Handle))) + "</v>"
		case cell.TypeError:
			attr = ` t="e"`
			// Excel's file format has no cached-value encoding for the newer
			// #SPILL! and #CALC! errors; Excel itself stores #VALUE! and
			// recalculates the formula on load.
			lit := val.Err.Literal()
			if val.Err == cell.ErrSpill || val.Err == cell.ErrCalc {
				lit = "#VALUE!"
			}
			inner += "<v>" + esc(lit) + "</v>"
		}
	} else {
		if arrayMember {
			inner = `<f ca="1"/>`
		}
		switch val.Type {
		case cell.TypeNumber:
			inner += "<v>" + formatNumber(val.Num) + "</v>"
		case cell.TypeBool:
			attr = ` t="b"`
			inner += "<v>" + boolNumber(val.Bool) + "</v>"
		case cell.TypeString:
			attr = ` t="inlineStr"`
			if raw := snap.RichText[oc.coord]; len(raw) > 0 {
				inner += `<is>` + string(raw) + `</is>`
			} else {
				inner += `<is><t xml:space="preserve">` + esc(encodeOOXMLText(snap.In.Get(val.Handle))) + `</t></is>`
			}
		case cell.TypeError:
			attr = ` t="e"`
			inner += "<v>" + esc(val.Err.Literal()) + "</v>"
		default:
			return ""
		}
	}
	styleAttr := ""
	if s := snap.CellStyles[oc.coord]; s != 0 {
		styleAttr = fmt.Sprintf(` s="%d"`, s)
	}
	cmAttr := ""
	if cm > 0 {
		cmAttr = fmt.Sprintf(` cm="%d"`, cm)
	}
	return `<c r="` + ref + `"` + styleAttr + cmAttr + attr + `>` + inner + `</c>`
}

func formatNumber(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }

func boolNumber(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

const defaultWorkbookContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"

func contentTypesXML(sheetCount, tableCount int, hasMetadata bool, extras engine.PackageExtras, chartSheetSheets map[uint16]bool, commentPlans []commentPlan, chartPlans []chartPlan, pivotPlans []pivotLayoutPlan, externalPlans []externalLinkPlan, threadedPlans []threadedCommentPlan, personPlan threadedPersonPlan, themePart, columnarPart, sheetsModelsPart, relationalModelsPart, scenarioModelsPart string) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	b.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	b.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	hasVMLDefault := false
	for _, d := range extras.ContentTypeDefaults {
		le := strings.ToLower(strings.TrimSpace(d.Extension))
		if le == "" || le == "rels" || le == "xml" {
			continue
		}
		if le == "vml" {
			hasVMLDefault = true
		}
		fmt.Fprintf(&b, `<Default Extension="%s" ContentType="%s"/>`, esc(d.Extension), esc(d.ContentType))
	}
	if len(commentPlans) > 0 && !hasVMLDefault {
		b.WriteString(`<Default Extension="vml" ContentType="application/vnd.openxmlformats-officedocument.vmlDrawing"/>`)
	}
	workbookContentType := defaultWorkbookContentType
	if extras.WorkbookContentType != "" {
		workbookContentType = extras.WorkbookContentType
	}
	fmt.Fprintf(&b, `<Override PartName="/xl/workbook.xml" ContentType="%s"/>`, esc(workbookContentType))
	b.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	if hasMetadata {
		b.WriteString(`<Override PartName="/xl/metadata.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheetMetadata+xml"/>`)
	}
	generated := map[string]bool{
		"/xl/workbook.xml": true, "/xl/styles.xml": true, "/xl/metadata.xml": true,
	}
	if themePart != "" {
		part := "/" + strings.TrimPrefix(themePart, "/")
		generated[part] = true
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="%s"/>`, esc(part), themeContentType)
	}
	for i := 0; i < sheetCount; i++ {
		if chartSheetSheets[uint16(i)] {
			continue
		}
		part := fmt.Sprintf("/xl/worksheets/sheet%d.xml", i+1)
		generated[part] = true
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, part)
	}
	for i := 1; i <= tableCount; i++ {
		part := fmt.Sprintf("/xl/tables/table%d.xml", i)
		generated[part] = true
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.table+xml"/>`, part)
	}
	for _, cp := range commentPlans {
		generated["/"+cp.commentsPart] = true
		generated["/"+cp.vmlPart] = true
		fmt.Fprintf(&b, `<Override PartName="/%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.comments+xml"/>`, esc(cp.commentsPart))
	}
	for _, cp := range chartPlans {
		if cp.chartSheet && cp.sheetPart != "" {
			generated["/"+cp.sheetPart] = true
			fmt.Fprintf(&b, `<Override PartName="/%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.chartsheet+xml"/>`, esc(cp.sheetPart))
		}
		generated["/"+cp.drawingPart] = true
		fmt.Fprintf(&b, `<Override PartName="/%s" ContentType="application/vnd.openxmlformats-officedocument.drawing+xml"/>`, esc(cp.drawingPart))
		for _, item := range cp.items {
			generated["/"+item.part] = true
			fmt.Fprintf(&b, `<Override PartName="/%s" ContentType="application/vnd.openxmlformats-officedocument.drawingml.chart+xml"/>`, esc(item.part))
		}
	}
	for _, pp := range pivotPlans {
		generated["/"+pp.tablePart] = true
		fmt.Fprintf(&b, `<Override PartName="/%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.pivotTable+xml"/>`, esc(pp.tablePart))
		generated["/"+pp.cacheDefPart] = true
		fmt.Fprintf(&b, `<Override PartName="/%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheDefinition+xml"/>`, esc(pp.cacheDefPart))
		generated["/"+pp.cacheRecordsPart] = true
		fmt.Fprintf(&b, `<Override PartName="/%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheRecords+xml"/>`, esc(pp.cacheRecordsPart))
	}
	for _, ep := range externalPlans {
		part := "/" + ep.Part
		generated[part] = true
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.externalLink+xml"/>`, esc(part))
	}
	for _, tp := range threadedPlans {
		part := "/" + tp.part
		generated[part] = true
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="%s"/>`, esc(part), ctThreadedComments)
	}
	if personPlan.Part != "" {
		part := "/" + personPlan.Part
		generated[part] = true
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="%s"/>`, esc(part), ctPerson)
	}
	if columnarPart != "" {
		part := "/" + strings.TrimPrefix(columnarPart, "/")
		generated[part] = true
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="%s"/>`, esc(part), columnarTablesContentType)
	}
	if sheetsModelsPart != "" {
		part := "/" + strings.TrimPrefix(sheetsModelsPart, "/")
		generated[part] = true
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="%s"/>`, esc(part), sheetsModelsContentType)
	}
	if relationalModelsPart != "" {
		part := "/" + strings.TrimPrefix(relationalModelsPart, "/")
		generated[part] = true
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="%s"/>`, esc(part), relationalModelsContentType)
	}
	if scenarioModelsPart != "" {
		part := "/" + strings.TrimPrefix(scenarioModelsPart, "/")
		generated[part] = true
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="%s"/>`, esc(part), scenarioModelsContentType)
	}
	for _, o := range extras.ContentTypeOverrides {
		if generated[o.PartName] || isGeneratedPart(o.PartName) {
			continue
		}
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="%s"/>`, esc(o.PartName), esc(o.ContentType))
	}
	b.WriteString(`</Types>`)
	return b.String()
}

func rootRelsXML(officeID string, extras []engine.PackageRel) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkgRels + `">`)
	for _, r := range extras {
		writeRel(&b, r)
	}
	fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s/officeDocument" Target="xl/workbook.xml"/>`, esc(officeID), nsRelationships)
	b.WriteString(`</Relationships>`)
	return b.String()
}

// workbookChildOrder follows the OOXML CT_Workbook child sequence; Excel
// rejects workbooks whose top-level children are out of schema order. Unknown
// extension elements inherit the rank of the preceding known element so their
// original placement (for example xr:revisionPtr before bookViews) is kept.
var workbookChildOrder = map[string]int{
	"fileVersion": 0, "fileSharing": 1, "workbookPr": 2,
	"workbookProtection": 3, "bookViews": 4, "sheets": 5, "functionGroups": 6,
	"externalReferences": 7, "definedNames": 8, "calcPr": 9, "oleSize": 10,
	"customWorkbookViews": 11, "pivotCaches": 12, "smartTagPr": 13,
	"smartTagTypes": 14, "webPublishing": 15, "fileRecoveryPr": 16,
	"webPublishObjects": 17,
	"extLst":            99,
}

var date1904AttrRe = regexp.MustCompile(`\s+date1904="([^"]*)"`)

func normalizeWorkbookPr(raw string, date1904 bool) string {
	if m := date1904AttrRe.FindStringSubmatch(raw); m != nil {
		has := m[1] == "1" || strings.EqualFold(m[1], "true")
		if has == date1904 {
			return raw
		}
	} else if !date1904 {
		return raw
	}
	cleaned := date1904AttrRe.ReplaceAllString(raw, "")
	if !date1904 {
		return cleaned
	}
	if i := strings.LastIndex(cleaned, "/>"); i >= 0 {
		return cleaned[:i] + ` date1904="1"` + cleaned[i:]
	}
	if i := strings.LastIndex(cleaned, ">"); i >= 0 {
		return cleaned[:i] + ` date1904="1"` + cleaned[i:]
	}
	return cleaned
}

func workbookXML(snap *engine.Snapshot, sheetRelIDs []string, extraElements []string, rootAttrs []string, pivotPlans []pivotLayoutPlan, externalPlans []externalLinkPlan) string {
	type segment struct {
		order int
		seq   int
		xml   string
	}
	var segs []segment
	addSeg := func(order int, xml string) {
		if xml == "" {
			return
		}
		segs = append(segs, segment{order: order, seq: len(segs), xml: xml})
	}
	hasWorkbookPr := false
	hasExternalRefs := false
	lastRank := -1
	for _, raw := range extraElements {
		name := elementLocalName(raw)
		if name == "workbookProtection" {
			// Emitted from Snapshot.StructureProtected.
			continue
		}
		if name == "externalReferences" {
			hasExternalRefs = true
			if len(externalPlans) > 0 {
				raw = appendExternalReferences(raw, externalPlans)
			}
		}
		order, ok := workbookChildOrder[name]
		if !ok {
			order = lastRank
		} else {
			lastRank = order
		}
		if name == "workbookPr" {
			hasWorkbookPr = true
			raw = normalizeWorkbookPr(raw, snap.Date1904)
		}
		addSeg(order, raw)
	}
	if snap.Date1904 && !hasWorkbookPr {
		addSeg(workbookChildOrder["workbookPr"], `<workbookPr date1904="1"/>`)
	}
	if len(externalPlans) > 0 && !hasExternalRefs {
		addSeg(workbookChildOrder["externalReferences"], externalReferencesXML(externalPlans))
	}
	if snap.StructureProtected || !snap.StructureHash.IsZero() || snap.LockWindows || snap.LockRevision {
		var wp strings.Builder
		wp.WriteString(`<workbookProtection`)
		if snap.StructureProtected {
			wp.WriteString(` lockStructure="1"`)
		}
		if snap.LockWindows {
			wp.WriteString(` lockWindows="1"`)
		}
		if snap.LockRevision {
			wp.WriteString(` lockRevision="1"`)
		}
		appendPasswordHashAttrs(&wp, snap.StructureHash,
			"workbookPassword", "workbookAlgorithmName", "workbookHashValue",
			"workbookSaltValue", "workbookSpinCount")
		wp.WriteString(`/>`)
		addSeg(workbookChildOrder["workbookProtection"], wp.String())
	}
	var sheets strings.Builder
	sheets.WriteString(`<sheets>`)
	for i, s := range snap.Sheets {
		rid := ""
		if i < len(sheetRelIDs) {
			rid = sheetRelIDs[i]
		}
		state := ""
		switch s.Visibility {
		case engine.SheetHidden:
			state = ` state="hidden"`
		case engine.SheetVeryHidden:
			state = ` state="veryHidden"`
		}
		fmt.Fprintf(&sheets, `<sheet name="%s" sheetId="%d" r:id="%s"%s/>`, esc(s.Name), i+1, esc(rid), state)
	}
	sheets.WriteString(`</sheets>`)
	addSeg(workbookChildOrder["sheets"], sheets.String())
	var namesBody strings.Builder
	namedFuncDescriptions := make(map[string]string, len(snap.NamedFunctions))
	for _, fn := range snap.NamedFunctions {
		if fn.Description != "" {
			namedFuncDescriptions[strings.ToUpper(fn.Name)] = fn.Description
		}
	}
	localNames := make(map[string]bool)
	for _, n := range snap.Names {
		if n.Sheet >= 0 {
			localNames[fmt.Sprintf("%d!%s", n.Sheet, strings.ToUpper(n.Name))] = true
		}
	}
	for _, n := range snap.Names {
		attr := ""
		if n.Sheet >= 0 {
			attr = fmt.Sprintf(` localSheetId="%d"`, n.Sheet)
		}
		if n.Sheet < 0 {
			if desc := namedFuncDescriptions[strings.ToUpper(n.Name)]; desc != "" {
				attr += fmt.Sprintf(` comment="%s"`, esc(encodeOOXMLText(desc)))
			}
		}
		body := strings.TrimPrefix(strings.TrimSpace(n.Formula), "=")
		fmt.Fprintf(&namesBody, `<definedName name="%s"%s>%s</definedName>`, esc(n.Name), attr, esc(encodeOOXMLText(body)))
	}
	for _, v := range snap.NameVariants {
		sheet := int(v.Sheet)
		if sheet <= 0 || sheet >= len(snap.Sheets) {
			continue
		}
		if localNames[fmt.Sprintf("%d!%s", sheet, strings.ToUpper(v.Name))] {
			continue
		}
		body := strings.TrimPrefix(strings.TrimSpace(v.Formula), "=")
		fmt.Fprintf(&namesBody, `<definedName name="%s" localSheetId="%d">%s</definedName>`, esc(v.Name), sheet, esc(encodeOOXMLText(body)))
	}
	printNames := appendPrintDefinedNames(&namesBody, snap)
	if len(snap.Names) > 0 || printNames > 0 {
		var names strings.Builder
		names.WriteString(`<definedNames>`)
		names.WriteString(namesBody.String())
		names.WriteString(`</definedNames>`)
		addSeg(workbookChildOrder["definedNames"], names.String())
	}
	if len(pivotPlans) > 0 {
		var pcs strings.Builder
		pcs.WriteString(`<pivotCaches>`)
		for _, pp := range pivotPlans {
			fmt.Fprintf(&pcs, `<pivotCache cacheId="%d" r:id="%s"/>`, pp.cacheID, esc(pp.cacheWBRelID))
		}
		pcs.WriteString(`</pivotCaches>`)
		addSeg(workbookChildOrder["pivotCaches"], pcs.String())
	}
	var calcAttrs strings.Builder
	calcMode := "manual"
	switch snap.CalcMode {
	case engine.CalcAuto:
		calcMode = "auto"
	case engine.CalcAutoExceptTables:
		calcMode = "autoNoTable"
	}
	calcAttrs.WriteString(`calcId="191029" fullCalcOnLoad="1"`)
	fmt.Fprintf(&calcAttrs, ` calcMode="%s"`, calcMode)
	if snap.ReferenceStyle == engine.ReferenceStyleR1C1 {
		calcAttrs.WriteString(` refMode="R1C1"`)
	}
	if snap.Iterative {
		fmt.Fprintf(&calcAttrs, ` iterate="1" iterateCount="%d" iterateDelta="%s"`,
			snap.IterateCount, formatNumber(snap.IterateDelta))
	}
	if snap.PrecisionAsDisplayed {
		calcAttrs.WriteString(` precisionAsDisplayed="1"`)
	}
	addSeg(workbookChildOrder["calcPr"], fmt.Sprintf(`<calcPr %s/>`, calcAttrs.String()))

	sort.SliceStable(segs, func(i, j int) bool {
		if segs[i].order != segs[j].order {
			return segs[i].order < segs[j].order
		}
		return segs[i].seq < segs[j].seq
	})
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `"`)
	writeExtraRootAttrs(&b, rootAttrs)
	b.WriteString(`>`)
	for _, s := range segs {
		b.WriteString(s.xml)
	}
	b.WriteString(`</workbook>`)
	return b.String()
}

func workbookRelsXML(sheetRelIDs []string, stylesRelID, metaRelID string, extras []engine.PackageRel, generated []engine.PackageRel, chartSheetSheets map[uint16]bool) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkgRels + `">`)
	for _, r := range extras {
		writeRel(&b, r)
	}
	for _, r := range generated {
		writeRel(&b, r)
	}
	for i, rid := range sheetRelIDs {
		if chartSheetSheets[uint16(i)] {
			continue
		}
		fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s/worksheet" Target="worksheets/sheet%d.xml"/>`, esc(rid), nsRelationships, i+1)
	}
	fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s/styles" Target="styles.xml"/>`, esc(stylesRelID), nsRelationships)
	if metaRelID != "" {
		fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s/sheetMetadata" Target="metadata.xml"/>`, esc(metaRelID), nsRelationships)
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

// dynamicMetadataXML emits the XLDAPR cell metadata records referenced by
// dynamic-array anchor cm indices. Every record points at the single dynamic
// array property entry with fDynamic="1".
func dynamicMetadataXML(count int) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<metadata xmlns="` + nsSpreadsheetML + `" xmlns:xda="http://schemas.microsoft.com/office/spreadsheetml/2017/dynamicarray">`)
	b.WriteString(`<metadataTypes count="1"><metadataType name="XLDAPR" minSupportedVersion="120000" copy="1" pasteAll="1" pasteValues="1" merge="1" splitFirst="1" rowColShift="1" clearFormats="1" clearComments="1" assign="1" coerce="1" cellMeta="1"/></metadataTypes>`)
	b.WriteString(`<futureMetadata name="XLDAPR" count="1"><bk><extLst><ext uri="{bdbb8cdc-fa1e-496e-a857-3c3f30c029c3}"><xda:dynamicArrayProperties fDynamic="1" fCollapsed="0"/></ext></extLst></bk></futureMetadata>`)
	fmt.Fprintf(&b, `<cellMetadata count="%d">`, count)
	for i := 0; i < count; i++ {
		b.WriteString(`<bk><rc t="1" v="0"/></bk>`)
	}
	b.WriteString(`</cellMetadata></metadata>`)
	return b.String()
}

const stylesXML = xmlHeader +
	`<styleSheet xmlns="` + nsSpreadsheetML + `">` +
	`<fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts>` +
	`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
	`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/></cellXfs>` +
	`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
	`</styleSheet>`
