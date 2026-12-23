package xlsx

import (
	"encoding/xml"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

const (
	sheetsModelsPart        = "xl/sheetsModels.xml"
	sheetsModelsNS          = "urn:calc-go-engine:sheets-models:1"
	sheetsModelsRelType     = "http://calc-go-engine.dev/relationships/sheetsModels"
	sheetsModelsContentType = "application/vnd.calc-go-engine.sheets-models+xml"
)

type sheetsModelsWritePlan struct {
	Part            string
	Content         string
	Write           bool
	GenRel          *engine.PackageRel
	ContentTypePart string
}

type xmlSheetsModels struct {
	FilterViews     *xmlFilterViews         `xml:"filterViews"`
	RenderHints     *xmlRenderHints         `xml:"renderHints"`
	ProtectedRanges *xmlProtectedRangesMeta `xml:"protectedRanges"`
}

type xmlFilterViews struct {
	Views []xmlFilterView `xml:"filterView"`
}

type xmlFilterView struct {
	Sheet      string               `xml:"sheet,attr"`
	Name       string               `xml:"name,attr"`
	R1         string               `xml:"r1,attr"`
	C1         string               `xml:"c1,attr"`
	R2         string               `xml:"r2,attr"`
	C2         string               `xml:"c2,attr"`
	Table      string               `xml:"table,attr"`
	HasHeader  string               `xml:"hasHeader,attr"`
	MatchCase  string               `xml:"matchCase,attr"`
	Conditions []xmlFilterCondition `xml:"condition"`
	SortKeys   []xmlFilterSortKey   `xml:"sortKey"`
}

type xmlFilterCondition struct {
	Column        string `xml:"column,attr"`
	Operator      string `xml:"operator,attr"`
	CaseSensitive string `xml:"caseSensitive,attr"`
	Value         string `xml:"value"`
	Value2        string `xml:"value2"`
	Formula       string `xml:"formula"`
}

type xmlFilterSortKey struct {
	Col        string `xml:"col,attr"`
	Descending string `xml:"descending,attr"`
}

type xmlRenderHints struct {
	Hints []xmlRenderHint `xml:"renderHint"`
}

type xmlRenderHint struct {
	Sheet string              `xml:"sheet,attr"`
	Row   string              `xml:"row,attr"`
	Col   string              `xml:"col,attr"`
	Kind  string              `xml:"kind,attr"`
	Args  []string            `xml:"arg"`
	Range *xmlRenderHintRange `xml:"range"`
}

type xmlRenderHintRange struct {
	Sheet string `xml:"sheet,attr"`
	R1    string `xml:"r1,attr"`
	C1    string `xml:"c1,attr"`
	R2    string `xml:"r2,attr"`
	C2    string `xml:"c2,attr"`
}

type xmlProtectedRangesMeta struct {
	Ranges []xmlProtectedRangeMeta `xml:"protectedRange"`
}

type xmlProtectedRangeMeta struct {
	Sheet             string                `xml:"sheet,attr"`
	R1                string                `xml:"r1,attr"`
	C1                string                `xml:"c1,attr"`
	R2                string                `xml:"r2,attr"`
	C2                string                `xml:"c2,attr"`
	Name              string                `xml:"name,attr"`
	WarningOnly       string                `xml:"warningOnly,attr"`
	Description       string                `xml:"description"`
	Owner             string                `xml:"owner"`
	Editors           []string              `xml:"editor"`
	Unprotected       []xmlCellRangeMeta    `xml:"unprotected"`
	PermissionOptions *xmlProtectionOptions `xml:"permissionOptions"`
}

type xmlCellRangeMeta struct {
	R1 string `xml:"r1,attr"`
	C1 string `xml:"c1,attr"`
	R2 string `xml:"r2,attr"`
	C2 string `xml:"c2,attr"`
}

type xmlProtectionOptions struct {
	Objects             string `xml:"objects,attr"`
	Scenarios           string `xml:"scenarios,attr"`
	FormatCells         string `xml:"formatCells,attr"`
	FormatColumns       string `xml:"formatColumns,attr"`
	FormatRows          string `xml:"formatRows,attr"`
	InsertColumns       string `xml:"insertColumns,attr"`
	InsertRows          string `xml:"insertRows,attr"`
	InsertHyperlinks    string `xml:"insertHyperlinks,attr"`
	DeleteColumns       string `xml:"deleteColumns,attr"`
	DeleteRows          string `xml:"deleteRows,attr"`
	SelectLockedCells   string `xml:"selectLockedCells,attr"`
	SelectUnlockedCells string `xml:"selectUnlockedCells,attr"`
	Sort                string `xml:"sort,attr"`
	AutoFilter          string `xml:"autoFilter,attr"`
	PivotTables         string `xml:"pivotTables,attr"`
}

func protectedRangeHasActorMetadata(pr engine.ProtectedRange) bool {
	return pr.Description != "" || pr.Owner != "" || len(pr.Editors) > 0 ||
		pr.WarningOnly || len(pr.Unprotected) > 0 || pr.PermissionOptions != nil
}

func planSheetsModels(snap *engine.Snapshot, extras engine.PackageExtras, usedWB map[string]bool) sheetsModelsWritePlan {
	hasProtectedMeta := false
	for _, pr := range snap.ProtectedRanges {
		if protectedRangeHasActorMetadata(pr) {
			hasProtectedMeta = true
			break
		}
	}
	if len(snap.FilterViews) == 0 && len(snap.RenderHints) == 0 && !hasProtectedMeta {
		return sheetsModelsWritePlan{}
	}
	plan := sheetsModelsWritePlan{
		Part:    sheetsModelsPart,
		Content: sheetsModelsXML(snap),
		Write:   true,
	}
	hasRel := false
	for _, r := range extras.WorkbookRels {
		if strings.HasSuffix(r.Type, "/sheetsModels") {
			hasRel = true
			break
		}
	}
	if !hasRel {
		plan.GenRel = &engine.PackageRel{
			ID:     allocRelID(usedWB),
			Type:   sheetsModelsRelType,
			Target: strings.TrimPrefix(sheetsModelsPart, "xl/"),
		}
	}
	target := "/" + sheetsModelsPart
	hasContentType := false
	for _, o := range extras.ContentTypeOverrides {
		if strings.EqualFold(strings.TrimSpace(o.PartName), target) &&
			strings.EqualFold(strings.TrimSpace(o.ContentType), sheetsModelsContentType) {
			hasContentType = true
			break
		}
	}
	if !hasContentType {
		plan.ContentTypePart = sheetsModelsPart
	}
	return plan
}

func sheetsModelsXML(snap *engine.Snapshot) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<sheetsModels xmlns="` + sheetsModelsNS + `">`)
	if len(snap.FilterViews) > 0 {
		b.WriteString(`<filterViews>`)
		for _, fv := range snap.FilterViews {
			b.WriteString(filterViewXML(fv))
		}
		b.WriteString(`</filterViews>`)
	}
	if len(snap.RenderHints) > 0 {
		b.WriteString(`<renderHints>`)
		coords := make([]cell.Coord, 0, len(snap.RenderHints))
		for coord := range snap.RenderHints {
			coords = append(coords, coord)
		}
		sort.Slice(coords, func(i, j int) bool {
			if coords[i].Sheet() != coords[j].Sheet() {
				return coords[i].Sheet() < coords[j].Sheet()
			}
			if coords[i].Row() != coords[j].Row() {
				return coords[i].Row() < coords[j].Row()
			}
			return coords[i].Col() < coords[j].Col()
		})
		for _, coord := range coords {
			b.WriteString(renderHintXML(coord, snap.RenderHints[coord]))
		}
		b.WriteString(`</renderHints>`)
	}
	var metas []engine.ProtectedRange
	for _, pr := range snap.ProtectedRanges {
		if protectedRangeHasActorMetadata(pr) {
			metas = append(metas, pr)
		}
	}
	if len(metas) > 0 {
		b.WriteString(`<protectedRanges>`)
		for _, pr := range metas {
			b.WriteString(protectedRangeMetaXML(pr))
		}
		b.WriteString(`</protectedRanges>`)
	}
	b.WriteString(`</sheetsModels>`)
	return b.String()
}

func filterViewXML(fv engine.FilterView) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<filterView sheet="%d" name="%s" r1="%d" c1="%d" r2="%d" c2="%d" table="%s" hasHeader="%s" matchCase="%s">`,
		fv.Sheet, esc(encodeOOXMLText(fv.Name)), fv.R1, fv.C1, fv.R2, fv.C2,
		esc(encodeOOXMLText(fv.Table)), boolNumber(fv.HasHeader), boolNumber(fv.MatchCase))
	for _, cond := range fv.Conditions {
		fmt.Fprintf(&b, `<condition column="%d" operator="%s" caseSensitive="%s">`,
			cond.Column, esc(string(cond.Operator)), boolNumber(cond.CaseSensitive))
		if cond.Value != "" {
			fmt.Fprintf(&b, `<value>%s</value>`, esc(encodeOOXMLText(cond.Value)))
		}
		if cond.Value2 != "" {
			fmt.Fprintf(&b, `<value2>%s</value2>`, esc(encodeOOXMLText(cond.Value2)))
		}
		if cond.Formula != "" {
			fmt.Fprintf(&b, `<formula>%s</formula>`, esc(encodeOOXMLText(cond.Formula)))
		}
		b.WriteString(`</condition>`)
	}
	for _, key := range fv.SortKeys {
		fmt.Fprintf(&b, `<sortKey col="%d" descending="%s"/>`, key.Col, boolNumber(key.Descending))
	}
	b.WriteString(`</filterView>`)
	return b.String()
}

func renderHintXML(coord cell.Coord, hint engine.RenderHint) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<renderHint sheet="%d" row="%d" col="%d" kind="%s">`,
		coord.Sheet(), coord.Row(), coord.Col(), esc(encodeOOXMLText(hint.Kind)))
	for _, arg := range hint.Args {
		fmt.Fprintf(&b, `<arg>%s</arg>`, esc(encodeOOXMLText(arg)))
	}
	if hint.Range != nil {
		fmt.Fprintf(&b, `<range sheet="%d" r1="%d" c1="%d" r2="%d" c2="%d"/>`,
			hint.Range.Sheet, hint.Range.R1, hint.Range.C1, hint.Range.R2, hint.Range.C2)
	}
	b.WriteString(`</renderHint>`)
	return b.String()
}

func protectedRangeMetaXML(pr engine.ProtectedRange) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<protectedRange sheet="%d" r1="%d" c1="%d" r2="%d" c2="%d" name="%s" warningOnly="%s">`,
		pr.Sheet, pr.R1, pr.C1, pr.R2, pr.C2, esc(encodeOOXMLText(pr.Name)), boolNumber(pr.WarningOnly))
	if pr.Description != "" {
		fmt.Fprintf(&b, `<description>%s</description>`, esc(encodeOOXMLText(pr.Description)))
	}
	if pr.Owner != "" {
		fmt.Fprintf(&b, `<owner>%s</owner>`, esc(encodeOOXMLText(pr.Owner)))
	}
	for _, editor := range pr.Editors {
		fmt.Fprintf(&b, `<editor>%s</editor>`, esc(encodeOOXMLText(editor)))
	}
	for _, ur := range pr.Unprotected {
		fmt.Fprintf(&b, `<unprotected r1="%d" c1="%d" r2="%d" c2="%d"/>`, ur.R1, ur.C1, ur.R2, ur.C2)
	}
	if pr.PermissionOptions != nil {
		b.WriteString(protectionOptionsXML(pr.PermissionOptions))
	}
	b.WriteString(`</protectedRange>`)
	return b.String()
}

func protectionOptionsXML(opts *engine.SheetProtectionOptions) string {
	if opts == nil {
		return ""
	}
	return fmt.Sprintf(`<permissionOptions objects="%s" scenarios="%s" formatCells="%s" formatColumns="%s" formatRows="%s" insertColumns="%s" insertRows="%s" insertHyperlinks="%s" deleteColumns="%s" deleteRows="%s" selectLockedCells="%s" selectUnlockedCells="%s" sort="%s" autoFilter="%s" pivotTables="%s"/>`,
		boolNumber(opts.Objects), boolNumber(opts.Scenarios), boolNumber(opts.FormatCells),
		boolNumber(opts.FormatColumns), boolNumber(opts.FormatRows), boolNumber(opts.InsertColumns),
		boolNumber(opts.InsertRows), boolNumber(opts.InsertHyperlinks), boolNumber(opts.DeleteColumns),
		boolNumber(opts.DeleteRows), boolNumber(opts.SelectLockedCells), boolNumber(opts.SelectUnlockedCells),
		boolNumber(opts.Sort), boolNumber(opts.AutoFilter), boolNumber(opts.PivotTables))
}

func parseSheetsModelsXML(data []byte) (xmlSheetsModels, error) {
	var doc xmlSheetsModels
	if err := xml.Unmarshal(data, &doc); err != nil {
		return xmlSheetsModels{}, fmt.Errorf("xlsx: parse sheets models: %w", err)
	}
	return doc, nil
}

func parseSheetModelUint(field, raw string) (uint32, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("xlsx: sheets models %s %q: %w", field, raw, err)
	}
	return uint32(n), nil
}

func parseSheetModelSheet(raw string) (uint16, error) {
	n, err := parseSheetModelUint("sheet", raw)
	if err != nil {
		return 0, err
	}
	if n > 0xFFFF {
		return 0, fmt.Errorf("xlsx: sheets models sheet %d out of range", n)
	}
	return uint16(n), nil
}

func parseXMLFilterView(xv xmlFilterView) (engine.FilterView, error) {
	sheet, err := parseSheetModelSheet(xv.Sheet)
	if err != nil {
		return engine.FilterView{}, err
	}
	r1, err := parseSheetModelUint("r1", xv.R1)
	if err != nil {
		return engine.FilterView{}, err
	}
	c1, err := parseSheetModelUint("c1", xv.C1)
	if err != nil {
		return engine.FilterView{}, err
	}
	r2, err := parseSheetModelUint("r2", xv.R2)
	if err != nil {
		return engine.FilterView{}, err
	}
	c2, err := parseSheetModelUint("c2", xv.C2)
	if err != nil {
		return engine.FilterView{}, err
	}
	fv := engine.FilterView{
		Name:      decodeOOXMLText(xv.Name),
		Sheet:     sheet,
		R1:        r1,
		C1:        c1,
		R2:        r2,
		C2:        c2,
		Table:     decodeOOXMLText(xv.Table),
		HasHeader: parseXMLBool(xv.HasHeader),
		MatchCase: parseXMLBool(xv.MatchCase),
	}
	for _, xc := range xv.Conditions {
		col, err := parseSheetModelUint("condition column", xc.Column)
		if err != nil {
			return engine.FilterView{}, err
		}
		fv.Conditions = append(fv.Conditions, engine.FilterCondition{
			Column:        col,
			Operator:      engine.FilterOperator(strings.TrimSpace(xc.Operator)),
			Value:         decodeOOXMLText(xc.Value),
			Value2:        decodeOOXMLText(xc.Value2),
			Formula:       decodeOOXMLText(xc.Formula),
			CaseSensitive: parseXMLBool(xc.CaseSensitive),
		})
	}
	for _, xk := range xv.SortKeys {
		col, err := parseSheetModelUint("sort key column", xk.Col)
		if err != nil {
			return engine.FilterView{}, err
		}
		fv.SortKeys = append(fv.SortKeys, engine.SortKey{
			Col:        col,
			Descending: parseXMLBool(xk.Descending),
		})
	}
	return fv, nil
}

func parseXMLRenderHint(xh xmlRenderHint) (cell.Coord, engine.RenderHint, error) {
	sheet, err := parseSheetModelSheet(xh.Sheet)
	if err != nil {
		return 0, engine.RenderHint{}, err
	}
	row, err := parseSheetModelUint("render hint row", xh.Row)
	if err != nil {
		return 0, engine.RenderHint{}, err
	}
	col, err := parseSheetModelUint("render hint col", xh.Col)
	if err != nil {
		return 0, engine.RenderHint{}, err
	}
	hint := engine.RenderHint{Kind: decodeOOXMLText(xh.Kind)}
	for _, arg := range xh.Args {
		hint.Args = append(hint.Args, decodeOOXMLText(arg))
	}
	if xh.Range != nil {
		rs, err := parseSheetModelSheet(xh.Range.Sheet)
		if err != nil {
			return 0, engine.RenderHint{}, err
		}
		r1, err := parseSheetModelUint("render hint range r1", xh.Range.R1)
		if err != nil {
			return 0, engine.RenderHint{}, err
		}
		c1, err := parseSheetModelUint("render hint range c1", xh.Range.C1)
		if err != nil {
			return 0, engine.RenderHint{}, err
		}
		r2, err := parseSheetModelUint("render hint range r2", xh.Range.R2)
		if err != nil {
			return 0, engine.RenderHint{}, err
		}
		c2, err := parseSheetModelUint("render hint range c2", xh.Range.C2)
		if err != nil {
			return 0, engine.RenderHint{}, err
		}
		hint.Range = &formula.RangeRect{Sheet: rs, R1: r1, C1: c1, R2: r2, C2: c2}
	}
	return cell.MakeCoord(sheet, row, col), hint, nil
}

func parseXMLProtectionOptions(x *xmlProtectionOptions) *engine.SheetProtectionOptions {
	if x == nil {
		return nil
	}
	return &engine.SheetProtectionOptions{
		Objects:             parseXMLBool(x.Objects),
		Scenarios:           parseXMLBool(x.Scenarios),
		FormatCells:         parseXMLBool(x.FormatCells),
		FormatColumns:       parseXMLBool(x.FormatColumns),
		FormatRows:          parseXMLBool(x.FormatRows),
		InsertColumns:       parseXMLBool(x.InsertColumns),
		InsertRows:          parseXMLBool(x.InsertRows),
		InsertHyperlinks:    parseXMLBool(x.InsertHyperlinks),
		DeleteColumns:       parseXMLBool(x.DeleteColumns),
		DeleteRows:          parseXMLBool(x.DeleteRows),
		SelectLockedCells:   parseXMLBool(x.SelectLockedCells),
		SelectUnlockedCells: parseXMLBool(x.SelectUnlockedCells),
		Sort:                parseXMLBool(x.Sort),
		AutoFilter:          parseXMLBool(x.AutoFilter),
		PivotTables:         parseXMLBool(x.PivotTables),
	}
}

func parseXMLProtectedRangeMeta(xm xmlProtectedRangeMeta) (engine.ProtectedRange, error) {
	sheet, err := parseSheetModelSheet(xm.Sheet)
	if err != nil {
		return engine.ProtectedRange{}, err
	}
	r1, err := parseSheetModelUint("protected range r1", xm.R1)
	if err != nil {
		return engine.ProtectedRange{}, err
	}
	c1, err := parseSheetModelUint("protected range c1", xm.C1)
	if err != nil {
		return engine.ProtectedRange{}, err
	}
	r2, err := parseSheetModelUint("protected range r2", xm.R2)
	if err != nil {
		return engine.ProtectedRange{}, err
	}
	c2, err := parseSheetModelUint("protected range c2", xm.C2)
	if err != nil {
		return engine.ProtectedRange{}, err
	}
	pr := engine.ProtectedRange{
		Sheet:             sheet,
		R1:                r1,
		C1:                c1,
		R2:                r2,
		C2:                c2,
		Name:              decodeOOXMLText(xm.Name),
		Description:       decodeOOXMLText(xm.Description),
		Owner:             decodeOOXMLText(xm.Owner),
		WarningOnly:       parseXMLBool(xm.WarningOnly),
		PermissionOptions: parseXMLProtectionOptions(xm.PermissionOptions),
	}
	for _, editor := range xm.Editors {
		pr.Editors = append(pr.Editors, decodeOOXMLText(editor))
	}
	for _, ur := range xm.Unprotected {
		ur1, err := parseSheetModelUint("unprotected r1", ur.R1)
		if err != nil {
			return engine.ProtectedRange{}, err
		}
		uc1, err := parseSheetModelUint("unprotected c1", ur.C1)
		if err != nil {
			return engine.ProtectedRange{}, err
		}
		ur2, err := parseSheetModelUint("unprotected r2", ur.R2)
		if err != nil {
			return engine.ProtectedRange{}, err
		}
		uc2, err := parseSheetModelUint("unprotected c2", ur.C2)
		if err != nil {
			return engine.ProtectedRange{}, err
		}
		pr.Unprotected = append(pr.Unprotected, engine.CellRange{R1: ur1, C1: uc1, R2: ur2, C2: uc2})
	}
	return pr, nil
}

func applyXMLProtectedRangeMetadata(wb *engine.Workbook, metas []xmlProtectedRangeMeta) error {
	if len(metas) == 0 {
		return nil
	}
	used := make(map[uint32]bool)
	for _, xm := range metas {
		pr, err := parseXMLProtectedRangeMeta(xm)
		if err != nil {
			return err
		}
		for _, existing := range wb.ProtectedRanges() {
			if used[existing.ID] {
				continue
			}
			if existing.Sheet == pr.Sheet && existing.R1 == pr.R1 && existing.C1 == pr.C1 &&
				existing.R2 == pr.R2 && existing.C2 == pr.C2 && existing.Name == pr.Name {
				pr.ID = existing.ID
				pr.PasswordHash = existing.PasswordHash
				pr.SecurityDescriptor = existing.SecurityDescriptor
				break
			}
		}
		id, err := wb.SetProtectedRange(pr)
		if err != nil {
			return fmt.Errorf("xlsx: protected range metadata %q: %w", pr.Name, err)
		}
		used[id] = true
	}
	return nil
}

func applySheetsModels(wb *engine.Workbook, doc xmlSheetsModels) error {
	if doc.FilterViews != nil {
		for _, xv := range doc.FilterViews.Views {
			fv, err := parseXMLFilterView(xv)
			if err != nil {
				return err
			}
			if _, err := wb.SetFilterView(fv); err != nil {
				return fmt.Errorf("xlsx: filter view %q: %w", fv.Name, err)
			}
		}
	}
	if doc.RenderHints != nil {
		for _, xh := range doc.RenderHints.Hints {
			coord, hint, err := parseXMLRenderHint(xh)
			if err != nil {
				return err
			}
			if err := wb.SetRenderHint(coord, hint); err != nil {
				return fmt.Errorf("xlsx: render hint: %w", err)
			}
		}
	}
	if doc.ProtectedRanges != nil {
		if err := applyXMLProtectedRangeMetadata(wb, doc.ProtectedRanges.Ranges); err != nil {
			return err
		}
	}
	return nil
}

// consumeSheetsModels loads the modeled xl/sheetsModels.xml part into wb and
// removes the part, relationship, and content-type override from extras so the
// writer regenerates them from the workbook model.
func consumeSheetsModels(wb *engine.Workbook, extras *engine.PackageExtras) error {
	path := ""
	relIdx := -1
	for i, r := range extras.WorkbookRels {
		if strings.HasSuffix(r.Type, "/sheetsModels") {
			path = partPath(r.Target)
			relIdx = i
			break
		}
	}
	if path == "" {
		for name := range extras.Parts {
			if strings.EqualFold(name, sheetsModelsPart) {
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
	doc, err := parseSheetsModelsXML(data)
	if err != nil {
		return err
	}
	if err := applySheetsModels(wb, doc); err != nil {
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
