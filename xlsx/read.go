package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	pathpkg "path"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

type xmlWorkbook struct {
	WorkbookPr struct {
		Date1904 string `xml:"date1904,attr"`
	} `xml:"workbookPr"`
	WorkbookProtection struct {
		LockStructure string `xml:"lockStructure,attr"`
		LockWindows   string `xml:"lockWindows,attr"`
		LockRevision  string `xml:"lockRevision,attr"`
		Password      string `xml:"workbookPassword,attr"`
		AlgorithmName string `xml:"workbookAlgorithmName,attr"`
		HashValue     string `xml:"workbookHashValue,attr"`
		SaltValue     string `xml:"workbookSaltValue,attr"`
		SpinCount     string `xml:"workbookSpinCount,attr"`
	} `xml:"workbookProtection"`
	Sheets struct {
		Sheet []xmlSheetRef `xml:"sheet"`
	} `xml:"sheets"`
	DefinedNames struct {
		Name []xmlDefinedName `xml:"definedName"`
	} `xml:"definedNames"`
	CalcPr struct {
		CalcMode             string `xml:"calcMode,attr"`
		RefMode              string `xml:"refMode,attr"`
		Iterate              string `xml:"iterate,attr"`
		IterateCount         string `xml:"iterateCount,attr"`
		IterateDelta         string `xml:"iterateDelta,attr"`
		PrecisionAsDisplayed string `xml:"precisionAsDisplayed,attr"`
	} `xml:"calcPr"`
	PivotCaches struct {
		PivotCache []struct {
			CacheID string `xml:"cacheId,attr"`
			RID     string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"pivotCache"`
	} `xml:"pivotCaches"`
}

type xmlDefinedName struct {
	Name         string `xml:"name,attr"`
	LocalSheetID string `xml:"localSheetId,attr"`
	Comment      string `xml:"comment,attr"`
	Text         string `xml:",chardata"`
}

type xmlSheetRef struct {
	Name    string `xml:"name,attr"`
	SheetID string `xml:"sheetId,attr"`
	State   string `xml:"state,attr"`
	RID     string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
}

type xmlRelationships struct {
	Relationships []struct {
		ID         string `xml:"Id,attr"`
		Type       string `xml:"Type,attr"`
		Target     string `xml:"Target,attr"`
		TargetMode string `xml:"TargetMode,attr"`
	} `xml:"Relationship"`
}

type xmlSST struct {
	SI []xmlRichText `xml:"si"`
}

type xmlRichText struct {
	T []string `xml:"t"`
	R []struct {
		T []string `xml:"t"`
	} `xml:"r"`
	InnerXML string `xml:",innerxml"`
}

func (rt xmlRichText) text() string {
	var b strings.Builder
	for _, t := range rt.T {
		b.WriteString(t)
	}
	for _, r := range rt.R {
		for _, t := range r.T {
			b.WriteString(t)
		}
	}
	return b.String()
}

// richInner returns the raw rich-text content model (runs, run properties,
// phonetic runs) when the string carries formatting, or nil for plain text.
func (rt xmlRichText) richInner() []byte {
	if len(rt.R) == 0 && !strings.Contains(rt.InnerXML, "<rPh") {
		return nil
	}
	if rt.InnerXML == "" {
		return nil
	}
	return []byte(rt.InnerXML)
}

type xmlSheetProtection struct {
	Sheet               string `xml:"sheet,attr"`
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
	Password            string `xml:"password,attr"`
	AlgorithmName       string `xml:"algorithmName,attr"`
	HashValue           string `xml:"hashValue,attr"`
	SaltValue           string `xml:"saltValue,attr"`
	SpinCount           string `xml:"spinCount,attr"`
}

type xmlScenarios struct {
	Scenarios []xmlScenario `xml:"scenario"`
}

type xmlScenario struct {
	Name       string          `xml:"name,attr"`
	Comment    string          `xml:"comment,attr"`
	User       string          `xml:"user,attr"`
	Locked     string          `xml:"locked,attr"`
	Hidden     string          `xml:"hidden,attr"`
	InputCells []xmlInputCells `xml:"inputCells"`
}

type xmlInputCells struct {
	R   string `xml:"r,attr"`
	Val string `xml:"val,attr"`
}

type xmlTablePart struct {
	RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
}

type xmlTable struct {
	ID             string         `xml:"id,attr"`
	Name           string         `xml:"name,attr"`
	DisplayName    string         `xml:"displayName,attr"`
	Ref            string         `xml:"ref,attr"`
	HeaderRowCount string         `xml:"headerRowCount,attr"`
	TotalsRowCount string         `xml:"totalsRowCount,attr"`
	TotalsRowShown string         `xml:"totalsRowShown,attr"`
	AutoFilter     *xmlAutoFilter `xml:"autoFilter"`
	SortState      *xmlSortState  `xml:"sortState"`
	TableColumns   struct {
		Column []xmlTableColumn `xml:"tableColumn"`
	} `xml:"tableColumns"`
	TableStyleInfo *xmlTableStyleInfo `xml:"tableStyleInfo"`
	ExtLst         *xmlTableExtLst    `xml:"extLst"`
}

type xmlTableColumn struct {
	Name                    string `xml:"name,attr"`
	CalculatedColumnFormula string `xml:"calculatedColumnFormula"`
}

type xmlPane struct {
	XSplit uint32 `xml:"xSplit,attr"`
	YSplit uint32 `xml:"ySplit,attr"`
	State  string `xml:"state,attr"`
}

type xmlCol struct {
	Min          uint32  `xml:"min,attr"`
	Max          uint32  `xml:"max,attr"`
	Width        float64 `xml:"width,attr"`
	Style        uint32  `xml:"style,attr"`
	Hidden       bool    `xml:"hidden,attr"`
	OutlineLevel string  `xml:"outlineLevel,attr"`
	Collapsed    bool    `xml:"collapsed,attr"`
}

type xmlMergeCell struct {
	Ref string `xml:"ref,attr"`
}

type xmlRow struct {
	R            uint32  `xml:"r,attr"`
	HT           float64 `xml:"ht,attr"`
	CustomHeight bool    `xml:"customHeight,attr"`
	S            uint32  `xml:"s,attr"`
	CustomFormat bool    `xml:"customFormat,attr"`
	Hidden       bool    `xml:"hidden,attr"`
	OutlineLevel string  `xml:"outlineLevel,attr"`
	Collapsed    bool    `xml:"collapsed,attr"`
}

type xmlCell struct {
	R  string       `xml:"r,attr"`
	T  string       `xml:"t,attr"`
	S  uint32       `xml:"s,attr"`
	Cm string       `xml:"cm,attr"`
	V  string       `xml:"v"`
	F  *xmlFormula  `xml:"f"`
	IS *xmlRichText `xml:"is"`
}

type xmlMetadata struct {
	MetadataTypes struct {
		Types []xmlMetadataType `xml:"metadataType"`
	} `xml:"metadataTypes"`
	FutureMetadata []xmlFutureMetadata `xml:"futureMetadata"`
	CellMetadata   struct {
		Bks []xmlMetadataBk `xml:"bk"`
	} `xml:"cellMetadata"`
}

type xmlMetadataType struct {
	Name string `xml:"name,attr"`
}

type xmlFutureMetadata struct {
	Name string        `xml:"name,attr"`
	Bks  []xmlFutureBk `xml:"bk"`
}

type xmlFutureBk struct {
	ExtLst struct {
		Ext []struct {
			Props xmlDynamicArrayProps `xml:"dynamicArrayProperties"`
		} `xml:"ext"`
	} `xml:"extLst"`
}

type xmlDynamicArrayProps struct {
	FDynamic string `xml:"fDynamic,attr"`
}

type xmlMetadataBk struct {
	Rcs []xmlMetadataRC `xml:"rc"`
}

type xmlMetadataRC struct {
	T string `xml:"t,attr"`
	V string `xml:"v,attr"`
}

// parseDynamicArrayMetadata maps 1-based cellMetadata record indices to whether
// they carry an XLDAPR futureMetadata record with fDynamic="1". The workbook
// reader uses it to restore dynamic spill semantics for formula cells carrying
// a cm attribute.
func parseDynamicArrayMetadata(data []byte) map[int]bool {
	var doc xmlMetadata
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil
	}
	typeIdx := 0
	for i, mt := range doc.MetadataTypes.Types {
		if strings.EqualFold(mt.Name, "XLDAPR") {
			typeIdx = i + 1
			break
		}
	}
	if typeIdx == 0 {
		return nil
	}
	var future []bool
	for _, fm := range doc.FutureMetadata {
		if !strings.EqualFold(fm.Name, "XLDAPR") {
			continue
		}
		future = make([]bool, len(fm.Bks))
		for i, bk := range fm.Bks {
			for _, ext := range bk.ExtLst.Ext {
				v := strings.TrimSpace(ext.Props.FDynamic)
				if v == "" || v == "1" || strings.EqualFold(v, "true") {
					future[i] = true
				}
			}
		}
		break
	}
	if future == nil {
		return nil
	}
	out := make(map[int]bool, len(doc.CellMetadata.Bks))
	for i, bk := range doc.CellMetadata.Bks {
		for _, rc := range bk.Rcs {
			t, err1 := strconv.Atoi(strings.TrimSpace(rc.T))
			v, err2 := strconv.Atoi(strings.TrimSpace(rc.V))
			if err1 != nil || err2 != nil || t != typeIdx {
				continue
			}
			if v >= 0 && v < len(future) && future[v] {
				out[i+1] = true
			}
		}
	}
	return out
}

type xmlStyleSheet struct {
	NumFmts struct {
		NumFmt []xmlNumFmt `xml:"numFmt"`
	} `xml:"numFmts"`
	CellStyleXfs struct {
		Xf []xmlXf `xml:"xf"`
	} `xml:"cellStyleXfs"`
	CellXfs struct {
		Xf []xmlXf `xml:"xf"`
	} `xml:"cellXfs"`
}

type xmlNumFmt struct {
	ID   int    `xml:"numFmtId,attr"`
	Code string `xml:"formatCode,attr"`
}

type xmlXf struct {
	NumFmtID          int    `xml:"numFmtId,attr"`
	XfID              *int   `xml:"xfId,attr"`
	ApplyNumberFormat string `xml:"applyNumberFormat,attr"`
}

// builtinNumFmt maps Excel's built-in number-format ids to format codes.
var builtinNumFmt = map[int]string{
	0:  "General",
	1:  "0",
	2:  "0.00",
	3:  "#,##0",
	4:  "#,##0.00",
	9:  "0%",
	10: "0.00%",
	11: "0.00E+00",
	12: "# ?/?",
	13: "# ??/??",
	14: "mm-dd-yy",
	15: "d-mmm-yy",
	16: "d-mmm",
	17: "mmm-yy",
	18: "h:mm AM/PM",
	19: "h:mm:ss AM/PM",
	20: "h:mm",
	21: "h:mm:ss",
	22: "m/d/yy h:mm",
	37: "#,##0 ;(#,##0)",
	38: "#,##0 ;[Red](#,##0)",
	39: "#,##0.00;(#,##0.00)",
	40: "#,##0.00;[Red](#,##0.00)",
	45: "mm:ss",
	46: "[h]:mm:ss",
	47: "mmss.0",
	48: "##0.0E+0",
	49: "@",
}

type xmlFormula struct {
	Text string `xml:",chardata"`
	T    string `xml:"t,attr"`
	Ref  string `xml:"ref,attr"`
	SI   string `xml:"si,attr"`
	Dt2D string `xml:"dt2D,attr"`
	Dtr  string `xml:"dtr,attr"`
	R1   string `xml:"r1,attr"`
	R2   string `xml:"r2,attr"`
}

// Open reads an .xlsx file from disk.
func Open(path string) (*engine.Workbook, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	wb, err := Read(f, info.Size())
	if err != nil {
		return nil, err
	}
	wb.SetFileName(path)
	return wb, nil
}

// Read parses an .xlsx archive into a new workbook.
func Read(r io.ReaderAt, size int64) (*engine.Workbook, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("xlsx: open archive: %w", err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}

	wbData, err := readPart(files, "xl/workbook.xml")
	if err != nil {
		return nil, err
	}
	var wbDoc xmlWorkbook
	if err := xml.Unmarshal(wbData, &wbDoc); err != nil {
		return nil, fmt.Errorf("xlsx: parse workbook.xml: %w", err)
	}
	if len(wbDoc.Sheets.Sheet) == 0 {
		return nil, fmt.Errorf("xlsx: workbook has no sheets")
	}

	relsData, err := readPart(files, "xl/_rels/workbook.xml.rels")
	if err != nil {
		return nil, err
	}
	var rels xmlRelationships
	if err := xml.Unmarshal(relsData, &rels); err != nil {
		return nil, fmt.Errorf("xlsx: parse workbook rels: %w", err)
	}
	relTarget := make(map[string]string, len(rels.Relationships))
	for _, rel := range rels.Relationships {
		relTarget[rel.ID] = partPath(rel.Target)
	}

	var shared []string
	var sharedRich []string
	if findPart(files, "xl/sharedStrings.xml") != nil {
		sstData, err := readPart(files, "xl/sharedStrings.xml")
		if err != nil {
			return nil, err
		}
		var sst xmlSST
		if err := xml.Unmarshal(sstData, &sst); err != nil {
			return nil, fmt.Errorf("xlsx: parse sharedStrings.xml: %w", err)
		}
		shared = make([]string, len(sst.SI))
		sharedRich = make([]string, len(sst.SI))
		for i, si := range sst.SI {
			shared[i] = decodeOOXMLText(si.text())
			if inner := si.richInner(); len(inner) > 0 {
				sharedRich[i] = string(inner)
			}
		}
	}
	var dynamicMeta map[int]bool
	if findPart(files, "xl/metadata.xml") != nil {
		if data, err := readPart(files, "xl/metadata.xml"); err == nil {
			dynamicMeta = parseDynamicArrayMetadata(data)
		}
	}

	wb := engine.NewBlank()
	wb.SetLegacyFormulaOps(true)
	wb.SetUndoEnabled(false)
	calcMode := engine.CalcManual
	switch strings.ToLower(strings.TrimSpace(wbDoc.CalcPr.CalcMode)) {
	case "auto":
		calcMode = engine.CalcAuto
	case "autonotable":
		calcMode = engine.CalcAutoExceptTables
	}
	if v := strings.TrimSpace(wbDoc.WorkbookPr.Date1904); v == "1" || strings.EqualFold(v, "true") {
		wb.SetDate1904(true)
	}
	if v := strings.TrimSpace(wbDoc.CalcPr.Iterate); v == "1" || strings.EqualFold(v, "true") {
		count := 0
		if s := strings.TrimSpace(wbDoc.CalcPr.IterateCount); s != "" {
			if n, err := strconv.Atoi(s); err == nil {
				count = n
			}
		}
		delta := 0.0
		if s := strings.TrimSpace(wbDoc.CalcPr.IterateDelta); s != "" {
			if f, err := strconv.ParseFloat(s, 64); err == nil {
				delta = f
			}
		}
		wb.SetIterative(true, count, delta)
	}
	if v := strings.TrimSpace(wbDoc.CalcPr.PrecisionAsDisplayed); v == "1" || strings.EqualFold(v, "true") {
		wb.SetPrecisionAsDisplayed(true)
	}
	var theme engine.Theme
	if t, ok := loadWorkbookTheme(files, rels); ok {
		theme = t
		_ = wb.SetTheme(theme)
	}
	var dxfStyles []engine.ConditionalFormatStyle
	var colorResolver styleColorResolver
	styleCount := 0
	if findPart(files, "xl/styles.xml") != nil {
		xmlStyles, err := readPart(files, "xl/styles.xml")
		if err != nil {
			return nil, err
		}
		formats := styleFormats(xmlStyles)
		styleCount = len(formats)
		wb.SetStyles(xmlStyles, formats)
		colorResolver = newStyleColorResolver(theme, xmlStyles)
		dxfStyles = styleDxfs(xmlStyles, colorResolver)
	} else {
		colorResolver = newStyleColorResolver(theme, nil)
	}
	relType := make(map[string]string, len(rels.Relationships))
	for _, rel := range rels.Relationships {
		relType[rel.ID] = rel.Type
	}
	sheetPaths := make([]string, 0, len(wbDoc.Sheets.Sheet))
	visibilities := make([]engine.SheetVisibility, 0, len(wbDoc.Sheets.Sheet))
	var chartSheetRelIDs map[uint16]string
	for i, s := range wbDoc.Sheets.Sheet {
		if _, err := wb.AddSheet(s.Name); err != nil {
			return nil, err
		}
		target, ok := relTarget[s.RID]
		if !ok {
			return nil, fmt.Errorf("xlsx: sheet %q has no relationship", s.Name)
		}
		if strings.HasSuffix(relType[s.RID], "/chartsheet") {
			if chartSheetRelIDs == nil {
				chartSheetRelIDs = make(map[uint16]string)
			}
			chartSheetRelIDs[uint16(i)] = s.RID
		}
		sheetPaths = append(sheetPaths, target)
		switch strings.ToLower(strings.TrimSpace(s.State)) {
		case "hidden":
			visibilities = append(visibilities, engine.SheetHidden)
		case "veryhidden":
			visibilities = append(visibilities, engine.SheetVeryHidden)
		default:
			visibilities = append(visibilities, engine.SheetVisible)
		}
	}
	for i, vis := range visibilities {
		if vis == engine.SheetVisible {
			continue
		}
		if err := wb.SetSheetVisibility(uint16(i), vis); err != nil {
			return nil, fmt.Errorf("xlsx: sheet %q visibility: %w", wbDoc.Sheets.Sheet[i].Name, err)
		}
	}

	// Defined names are loaded after the sheet list exists but before cell
	// formulas are decoded, so formulas calling lambda-valued defined names
	// compile as live formulas instead of opaque fallbacks. Unsupported bodies
	// still fall back to opaque names so they round-trip.
	type pendingPrintName struct {
		sheet int
		name  string
		text  string
	}
	var printNames []pendingPrintName
	for _, n := range wbDoc.DefinedNames.Name {
		sheet := -1
		if v := strings.TrimSpace(n.LocalSheetID); v != "" {
			id, err := strconv.Atoi(v)
			if err != nil || id < 0 {
				continue
			}
			sheet = id
		}
		text := strings.TrimSpace(decodeOOXMLText(n.Text))
		if sheet >= 0 {
			switch strings.ToLower(strings.TrimSpace(n.Name)) {
			case "_xlnm.print_area", "_xlnm.print_titles":
				printNames = append(printNames, pendingPrintName{sheet: sheet, name: n.Name, text: text})
				continue
			}
		}
		if sheet < 0 && isLambdaFormulaText(text) {
			if err := wb.SetNamedFunction(engine.NamedFunction{
				Name:        n.Name,
				Formula:     text,
				Description: decodeOOXMLText(n.Comment),
			}); err == nil {
				continue
			}
		}
		dn := engine.DefinedName{
			Name:    n.Name,
			Sheet:   sheet,
			Formula: text,
		}
		if err := wb.SetName(dn); err != nil {
			_ = wb.SetOpaqueName(dn)
		}
	}

	var sheetElements map[uint16][]string
	var sheetRootAttrs map[uint16][]string
	var pendingTableRelationships []engine.Relationship
	deferredProtection := make(map[uint16]engine.SheetMeta)
	for i, sheetPath := range sheetPaths {
		if _, isChart := chartSheetRelIDs[uint16(i)]; isChart {
			// Chart sheets are preserved verbatim as auxiliary parts.
			continue
		}
		openSheet := func() (io.ReadCloser, error) { return openPart(files, sheetPath) }
		tableParts, rootAttrs, children, err := loadSheet(wb, uint16(i), openSheet, shared, sharedRich, dynamicMeta, styleCount)
		if err != nil {
			return nil, fmt.Errorf("xlsx: sheet %q: %w", wbDoc.Sheets.Sheet[i].Name, err)
		}
		// Sheet protection is re-applied after the remaining sheet parts
		// (hyperlinks, conditional formats, protected ranges, ...) are loaded:
		// Excel lets a file's own protected sheet carry those parts, but the
		// engine rejects editing them once the sheet is protected.
		if m := wb.SheetMeta(uint16(i)); m.Protected {
			deferredProtection[uint16(i)] = m
			if err := wb.SetSheetProtected(uint16(i), false); err != nil {
				return nil, fmt.Errorf("xlsx: sheet %q: %w", wbDoc.Sheets.Sheet[i].Name, err)
			}
		}
		if len(rootAttrs) > 0 {
			if sheetRootAttrs == nil {
				sheetRootAttrs = make(map[uint16][]string)
			}
			sheetRootAttrs[uint16(i)] = rootAttrs
		}
		if len(tableParts) > 0 {
			tableRels, err := loadSheetTables(wb, uint16(i), sheetPath, tableParts, files, dxfStyles)
			if err != nil {
				return nil, fmt.Errorf("xlsx: sheet %q: %w", wbDoc.Sheets.Sheet[i].Name, err)
			}
			pendingTableRelationships = append(pendingTableRelationships, tableRels...)
		}
		if len(children) > 0 {
			if sheetElements == nil {
				sheetElements = make(map[uint16][]string)
			}
			list := make([]string, 0, len(children))
			for _, ch := range children {
				list = append(list, ch.Raw)
			}
			sheetElements[uint16(i)] = list
		}
	}
	// Table-embedded relationships are applied after every sheet's tables are
	// registered so cross-sheet targets exist.
	for _, rel := range pendingTableRelationships {
		_ = wb.SetRelationship(rel)
	}

	extras := collectPackageExtras(zr, files, wbData, sheetPaths, sheetElements)
	extras.SheetRootAttrs = sheetRootAttrs
	extras.ChartSheetRelIDs = chartSheetRelIDs
	extras.WorkbookRootAttrs = extractRootAttrs(wbData)
	loadWorkbookPivots(wb, files, wbDoc, relTarget, sheetPaths, chartSheetRelIDs, &extras)
	if _, err := consumeSheetThreadedComments(wb, &extras, files, rels); err != nil {
		return nil, fmt.Errorf("xlsx: threaded comments: %w", err)
	}
	commentSheets, err := consumeSheetComments(wb, &extras, files)
	if err != nil {
		return nil, fmt.Errorf("xlsx: comments: %w", err)
	}
	chartSheets, err := consumeSheetCharts(wb, &extras, files, sheetPaths)
	if err != nil {
		return nil, fmt.Errorf("xlsx: charts: %w", err)
	}
	if err := consumeColumnarTables(wb, &extras); err != nil {
		return nil, fmt.Errorf("xlsx: columnar tables: %w", err)
	}
	if len(extras.SheetElements) > 0 {
		for sheet, els := range extras.SheetElements {
			kept := make([]string, 0, len(els))
			for _, raw := range els {
				switch elementLocalName(raw) {
				case "conditionalFormatting":
					consumed, err := applySheetConditionalFormats(wb, sheet, raw, dxfStyles, colorResolver)
					if err != nil {
						return nil, fmt.Errorf("xlsx: sheet %d conditional formatting: %w", sheet, err)
					}
					if consumed {
						continue
					}
				case "protectedRanges":
					consumed, err := applySheetProtectedRanges(wb, sheet, raw)
					if err != nil {
						return nil, fmt.Errorf("xlsx: sheet %d protected ranges: %w", sheet, err)
					}
					if consumed {
						continue
					}
				case "autoFilter":
					consumed, err := applySheetAutoFilter(wb, sheet, raw, dxfStyles)
					if err != nil {
						return nil, fmt.Errorf("xlsx: sheet %d auto filter: %w", sheet, err)
					}
					if consumed {
						continue
					}
				case "sortState":
					consumed, err := applySheetSortState(wb, sheet, raw)
					if err != nil {
						return nil, fmt.Errorf("xlsx: sheet %d sort state: %w", sheet, err)
					}
					if consumed {
						continue
					}
				case "hyperlinks":
					consumed, err := applySheetHyperlinks(wb, sheet, raw, extras.SheetRels[sheet])
					if err != nil {
						return nil, fmt.Errorf("xlsx: sheet %d hyperlinks: %w", sheet, err)
					}
					if consumed {
						continue
					}
				case "legacyDrawing":
					if commentSheets[sheet] {
						continue
					}
				case "drawing":
					if chartSheets[sheet] {
						continue
					}
				case "sheetPr", "printOptions", "pageMargins", "pageSetup", "headerFooter":
					consumed, err := applySheetPageElement(wb, sheet, raw)
					if err != nil {
						return nil, fmt.Errorf("xlsx: sheet %d page setup: %w", sheet, err)
					}
					if consumed {
						continue
					}
				}
				kept = append(kept, raw)
			}
			extras.SheetElements[sheet] = kept
		}
	}
	for _, pn := range printNames {
		applyPrintDefinedName(wb, pn.sheet, pn.name, pn.text)
	}
	if err := consumeSheetsModels(wb, &extras); err != nil {
		return nil, fmt.Errorf("xlsx: sheets models: %w", err)
	}
	if err := consumeRelationalModels(wb, &extras); err != nil {
		return nil, fmt.Errorf("xlsx: relational models: %w", err)
	}
	if err := consumeScenarioModels(wb, &extras); err != nil {
		return nil, fmt.Errorf("xlsx: scenario models: %w", err)
	}
	wb.SetPackageExtras(extras)
	wb.LoadColumnFormulasFromExtras()
	loadExternalLinkCaches(wb, extras)
	for sheet, m := range deferredProtection {
		if err := wb.SetSheetMeta(sheet, m); err != nil {
			return nil, fmt.Errorf("xlsx: sheet protection: %w", err)
		}
	}

	if hash := passwordHashFromXML(
		wbDoc.WorkbookProtection.Password,
		wbDoc.WorkbookProtection.AlgorithmName,
		wbDoc.WorkbookProtection.HashValue,
		wbDoc.WorkbookProtection.SaltValue,
		wbDoc.WorkbookProtection.SpinCount,
	); !hash.IsZero() {
		wb.SetWorkbookStructureHash(hash)
	}
	lockStructure := parseXMLBool(wbDoc.WorkbookProtection.LockStructure)
	lockWindows := parseXMLBool(wbDoc.WorkbookProtection.LockWindows)
	lockRevision := parseXMLBool(wbDoc.WorkbookProtection.LockRevision)
	if lockStructure || lockWindows || lockRevision {
		wb.SetWorkbookProtectionOptions(lockStructure, lockWindows, lockRevision)
	}
	if calcMode != engine.CalcManual {
		wb.SetCalcMode(calcMode)
	}
	if strings.EqualFold(strings.TrimSpace(wbDoc.CalcPr.RefMode), "R1C1") {
		wb.SetReferenceStyle(engine.ReferenceStyleR1C1)
	}
	wb.SetUndoEnabled(true)
	return wb, nil
}

type xmlContentTypes struct {
	Defaults []struct {
		Extension   string `xml:"Extension,attr"`
		ContentType string `xml:"ContentType,attr"`
	} `xml:"Default"`
	Overrides []struct {
		PartName    string `xml:"PartName,attr"`
		ContentType string `xml:"ContentType,attr"`
	} `xml:"Override"`
}

var handledSheetChildNames = map[string]bool{
	"sheetViews": true, "cols": true, "sheetData": true, "mergeCells": true,
	"tableParts": true, "dimension": true, "sheetProtection": true,
	"scenarios": true, "dataValidations": true,
}

var handledWorkbookChildNames = map[string]bool{
	"sheets": true, "definedNames": true, "calcPr": true,
	"workbookProtection": true,
}

// collectPackageExtras gathers unrecognized ZIP parts, content types,
// relationships, and raw XML child elements for verbatim round-tripping.
func collectPackageExtras(zr *zip.Reader, files map[string]*zip.File, wbData []byte, sheetPaths []string, sheetElements map[uint16][]string) engine.PackageExtras {
	var extras engine.PackageExtras
	if raw := findPart(files, "[Content_Types].xml"); raw != nil {
		if data, err := readPart(files, raw.Name); err == nil {
			var ct xmlContentTypes
			if xml.Unmarshal(data, &ct) == nil {
				for _, d := range ct.Defaults {
					ext := strings.TrimSpace(d.Extension)
					le := strings.ToLower(ext)
					if le == "" || le == "rels" || le == "xml" {
						continue
					}
					extras.ContentTypeDefaults = append(extras.ContentTypeDefaults, engine.ContentTypeEntry{
						Extension: ext, ContentType: d.ContentType,
					})
				}
				for _, o := range ct.Overrides {
					part := strings.TrimSpace(o.PartName)
					if strings.EqualFold(part, "/xl/workbook.xml") {
						if c := strings.TrimSpace(o.ContentType); c != "" && c != defaultWorkbookContentType {
							extras.WorkbookContentType = c
						}
						continue
					}
					if isGeneratedPart(part) {
						continue
					}
					extras.ContentTypeOverrides = append(extras.ContentTypeOverrides, engine.ContentTypeEntry{
						PartName: part, ContentType: o.ContentType,
					})
				}
			}
		}
	}
	readRels := func(name string) ([]xmlRelEntry, bool) {
		f := findPart(files, name)
		if f == nil {
			return nil, false
		}
		data, err := readPart(files, f.Name)
		if err != nil {
			return nil, false
		}
		var rels xmlRelationships
		if err := xml.Unmarshal(data, &rels); err != nil {
			return nil, false
		}
		out := make([]xmlRelEntry, 0, len(rels.Relationships))
		for _, r := range rels.Relationships {
			out = append(out, xmlRelEntry{ID: r.ID, Type: r.Type, Target: r.Target, TargetMode: r.TargetMode})
		}
		return out, true
	}
	if rels, ok := readRels("_rels/.rels"); ok {
		for _, r := range rels {
			if strings.HasSuffix(r.Type, "/officeDocument") {
				continue
			}
			extras.RootRels = append(extras.RootRels, engine.PackageRel{ID: r.ID, Type: r.Type, Target: r.Target, TargetMode: r.TargetMode})
		}
	}
	if rels, ok := readRels("xl/_rels/workbook.xml.rels"); ok {
		for _, r := range rels {
			if strings.HasSuffix(r.Type, "/worksheet") || strings.HasSuffix(r.Type, "/styles") ||
				strings.HasSuffix(r.Type, "/sharedStrings") || strings.HasSuffix(r.Type, "/metadata") ||
				strings.HasSuffix(r.Type, "/sheetMetadata") || strings.HasSuffix(r.Type, "/calcChain") {
				continue
			}
			extras.WorkbookRels = append(extras.WorkbookRels, engine.PackageRel{ID: r.ID, Type: r.Type, Target: r.Target, TargetMode: r.TargetMode})
		}
	}
	for i, sheetPath := range sheetPaths {
		relsPath := pathpkg.Join(pathpkg.Dir(sheetPath), "_rels", pathpkg.Base(sheetPath)+".rels")
		if rels, ok := readRels(relsPath); ok {
			var keep []engine.PackageRel
			for _, r := range rels {
				if strings.HasSuffix(r.Type, "/table") {
					continue
				}
				keep = append(keep, engine.PackageRel{ID: r.ID, Type: r.Type, Target: r.Target, TargetMode: r.TargetMode})
			}
			if len(keep) > 0 {
				if extras.SheetRels == nil {
					extras.SheetRels = make(map[uint16][]engine.PackageRel)
				}
				extras.SheetRels[uint16(i)] = keep
			}
		}
		if els := sheetElements[uint16(i)]; len(els) > 0 {
			if extras.SheetElements == nil {
				extras.SheetElements = make(map[uint16][]string)
			}
			extras.SheetElements[uint16(i)] = els
		}
	}
	if children := extractUnknownChildren(wbData, handledWorkbookChildNames); len(children) > 0 {
		for _, ch := range children {
			extras.WorkbookElements = append(extras.WorkbookElements, ch.Raw)
		}
	}
	skipPrefixes := []string{"xl/worksheets/_rels/", "xl/tables/", "xl/calcChain"}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := f.Name
		if isCorePart(name, sheetPaths) && !strings.HasPrefix(name, "xl/chartsheets/") {
			continue
		}
		if strings.HasPrefix(name, "xl/tables/") && strings.HasSuffix(name, ".xml") {
			data, err := readPart(files, name)
			if err == nil {
				var xt xmlTable
				if xml.Unmarshal(data, &xt) == nil {
					tname := strings.TrimSpace(xt.DisplayName)
					if tname == "" {
						tname = strings.TrimSpace(xt.Name)
					}
					if tname != "" {
						if extras.TableXML == nil {
							extras.TableXML = make(map[string][]byte)
						}
						extras.TableXML[strings.ToLower(tname)] = append([]byte(nil), data...)
					}
				}
			}
			continue
		}
		skip := false
		for _, p := range skipPrefixes {
			if strings.HasPrefix(name, p) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		data, err := readPart(files, name)
		if err != nil {
			continue
		}
		if extras.Parts == nil {
			extras.Parts = make(map[string][]byte)
		}
		extras.Parts[name] = append([]byte(nil), data...)
	}
	return extras
}

type xmlRelEntry struct {
	ID         string
	Type       string
	Target     string
	TargetMode string
}

func isGeneratedPart(part string) bool {
	switch part {
	case "/xl/workbook.xml", "/xl/styles.xml", "/xl/metadata.xml", "/xl/sharedStrings.xml", "/xl/calcChain.xml":
		return true
	}
	if strings.HasPrefix(part, "/xl/worksheets/") && strings.HasSuffix(part, ".xml") {
		return true
	}
	if strings.HasPrefix(part, "/xl/tables/") && strings.HasSuffix(part, ".xml") {
		return true
	}
	return false
}

func isCorePart(name string, sheetPaths []string) bool {
	switch name {
	case "[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels",
		"xl/styles.xml", "xl/sharedStrings.xml", "xl/metadata.xml", "xl/calcChain.xml":
		return true
	}
	for _, p := range sheetPaths {
		if name == p {
			return true
		}
	}
	return false
}

// sharedFormulaMaster is the anchor of a shared-formula group recovered on read.
type sharedFormulaMaster struct {
	text     string
	row, col uint32
}

func loadSheet(wb *engine.Workbook, sheet uint16, openSheet func() (io.ReadCloser, error), shared, sharedRich []string, dynamicMeta map[int]bool, styleCount int) ([]xmlTablePart, []string, []rawXMLChild, error) {
	meta := engine.SheetMeta{}
	colStyles := make(map[uint32]uint32)
	rowStyles := make(map[uint32]uint32)
	dynamicAnchors := make(map[cell.Coord]bool)
	dynamicGhosts := make(map[cell.Coord]bool)
	masters := make(map[string]sharedFormulaMaster)
	var tableParts []xmlTablePart
	var sheetScenarios xmlScenarios
	var sheetValidations xmlDataValidations
	freezeSet := false

	// First streaming pass: collect sheet metadata, shared-formula masters,
	// dynamic-array anchors, and table part references. Cell values are skipped
	// to keep this pass cheap while still resolving slaves that precede masters.
	scan := sheetEvents{
		col: func(col xmlCol) {
			if col.Min == 0 {
				col.Min = 1
			}
			if col.Max < col.Min {
				col.Max = col.Min
			}
			if col.Width > 0 {
				for c := col.Min; c <= col.Max && c <= cell.MaxCols; c++ {
					if meta.ColWidths == nil {
						meta.ColWidths = make(map[uint32]float64)
					}
					meta.ColWidths[c-1] = col.Width
				}
			}
			if col.Hidden {
				for c := col.Min; c <= col.Max && c <= cell.MaxCols; c++ {
					if meta.HiddenCols == nil {
						meta.HiddenCols = make(map[uint32]bool)
					}
					meta.HiddenCols[c-1] = true
				}
			}
			if lvl, err := strconv.Atoi(strings.TrimSpace(col.OutlineLevel)); err == nil && lvl > 0 && lvl <= 7 {
				for c := col.Min; c <= col.Max && c <= cell.MaxCols; c++ {
					if meta.ColOutlineLevels == nil {
						meta.ColOutlineLevels = make(map[uint32]uint8)
					}
					meta.ColOutlineLevels[c-1] = uint8(lvl)
				}
			}
			if col.Collapsed {
				for c := col.Min; c <= col.Max && c <= cell.MaxCols; c++ {
					if meta.CollapsedCols == nil {
						meta.CollapsedCols = make(map[uint32]bool)
					}
					meta.CollapsedCols[c-1] = true
				}
			}
			if col.Style != 0 && int(col.Style) < styleCount {
				for c := col.Min; c <= col.Max && c <= cell.MaxCols; c++ {
					colStyles[c-1] = col.Style
				}
			}
		},
		sheetView: func(v xmlSheetView) {
			if strings.TrimSpace(v.ShowGridLines) != "" && !parseXMLBool(v.ShowGridLines) {
				meta.HideGridLines = true
			}
			if n, err := strconv.ParseUint(strings.TrimSpace(v.ZoomScale), 10, 16); err == nil && n >= 10 && n <= 400 {
				meta.ZoomScale = uint16(n)
			}
		},
		pane: func(p xmlPane) {
			if freezeSet || (p.State != "frozen" && p.State != "frozenSplit") {
				return
			}
			meta.FreezeRows = p.YSplit
			meta.FreezeCols = p.XSplit
			freezeSet = true
		},
		protection: func(sp xmlSheetProtection) {
			v := strings.TrimSpace(sp.Sheet)
			if v == "" || v == "1" || strings.EqualFold(v, "true") {
				meta.Protected = true
			}
			meta.ProtectionHash = passwordHashFromXML(sp.Password, sp.AlgorithmName, sp.HashValue, sp.SaltValue, sp.SpinCount)
			meta.ProtectionOptions = sheetProtectionOptionsFromXML(sp)
		},
		merge: func(mc xmlMergeCell) {
			if m, ok := parseMergeRef(sheet, mc.Ref); ok {
				meta.Merges = append(meta.Merges, m)
			}
		},
		tablePart: func(tp xmlTablePart) {
			tableParts = append(tableParts, tp)
		},
		scenarios: func(sc xmlScenarios) {
			sheetScenarios = sc
		},
		dataValidations: func(dvs xmlDataValidations) {
			sheetValidations = dvs
		},
		cell: func(c xmlCell) {
			if c.F == nil {
				return
			}
			if isSharedFormula(c.F) && strings.TrimSpace(c.F.Text) != "" {
				if coord, ok := cell.ParseA1(c.R, sheet); ok {
					masters[c.F.SI] = sharedFormulaMaster{
						text: decodeOOXMLText(c.F.Text),
						row:  coord.Row(),
						col:  coord.Col(),
					}
				}
			}
			if len(dynamicMeta) == 0 || !isArrayFormula(c.F) || strings.TrimSpace(c.Cm) == "" {
				return
			}
			// Dynamic-array formula anchors are identified by their cell metadata
			// (cm -> XLDAPR fDynamic). Their cached ghost values are skipped so the
			// formula can re-spill dynamically after recalculation; legacy CSE array
			// formulas keep their fixed footprint via SetArrayFormula.
			rec, err := strconv.Atoi(strings.TrimSpace(c.Cm))
			if err != nil || !dynamicMeta[rec] {
				return
			}
			coord, ok := cell.ParseA1(c.R, sheet)
			if !ok {
				return
			}
			rows, cols, ok := arrayRefDims(c.F.Ref, coord, sheet)
			if !ok {
				return
			}
			dynamicAnchors[coord] = true
			for r := 0; r < rows; r++ {
				for cc := 0; cc < cols; cc++ {
					gc := cell.MakeCoord(sheet, coord.Row()+uint32(r), coord.Col()+uint32(cc))
					if gc != coord {
						dynamicGhosts[gc] = true
					}
				}
			}
		},
	}
	rc, err := openSheet()
	if err != nil {
		return nil, nil, nil, err
	}
	preserve := &sheetPreserve{handled: handledSheetChildNames}
	streamErr := streamSheetReader(rc, true, scan, preserve)
	_ = rc.Close()
	if streamErr != nil {
		return nil, nil, nil, fmt.Errorf("parse worksheet: %w", streamErr)
	}

	lookup := make(sheetLookup)
	for _, sh := range wb.Sheets() {
		lookup[strings.ToLower(sh.Name)] = sh.ID
	}

	// Second streaming pass: apply row attributes and cell contents.
	var applyErr error
	apply := sheetEvents{
		rowStart: func(rowNum uint32, row xmlRow) {
			if row.CustomHeight && row.HT > 0 {
				if meta.RowHeights == nil {
					meta.RowHeights = make(map[uint32]float64)
				}
				meta.RowHeights[rowNum-1] = row.HT
			}
			if row.S != 0 && int(row.S) < styleCount && rowNum > 0 && rowNum <= cell.MaxRows {
				rowStyles[rowNum-1] = row.S
			}
			if row.Hidden {
				if meta.HiddenRows == nil {
					meta.HiddenRows = make(map[uint32]bool)
				}
				meta.HiddenRows[rowNum-1] = true
			}
			if lvl, err := strconv.Atoi(strings.TrimSpace(row.OutlineLevel)); err == nil && lvl > 0 && lvl <= 7 {
				if meta.RowOutlineLevels == nil {
					meta.RowOutlineLevels = make(map[uint32]uint8)
				}
				meta.RowOutlineLevels[rowNum-1] = uint8(lvl)
			}
			if row.Collapsed {
				if meta.CollapsedRows == nil {
					meta.CollapsedRows = make(map[uint32]bool)
				}
				meta.CollapsedRows[rowNum-1] = true
			}
		},
		cell: func(c xmlCell) {
			if applyErr != nil {
				return
			}
			if err := applySheetCell(wb, sheet, c, shared, sharedRich, lookup, masters, dynamicAnchors, dynamicGhosts); err != nil {
				applyErr = err
			}
		},
	}
	rc, err = openSheet()
	if err != nil {
		return nil, nil, nil, err
	}
	streamErr = streamSheetReader(rc, false, apply, nil)
	_ = rc.Close()
	if streamErr != nil {
		return nil, nil, nil, fmt.Errorf("parse worksheet: %w", streamErr)
	}
	if applyErr != nil {
		return nil, nil, nil, applyErr
	}
	if len(colStyles) > 0 {
		if err := wb.SetColumnStyleIndices(sheet, colStyles); err != nil {
			return nil, nil, nil, err
		}
	}
	if len(rowStyles) > 0 {
		if err := wb.SetRowStyleIndices(sheet, rowStyles); err != nil {
			return nil, nil, nil, err
		}
	}
	for _, sc := range sheetScenarios.Scenarios {
		name := strings.TrimSpace(sc.Name)
		if name == "" {
			continue
		}
		var inputs []engine.ScenarioInput
		for _, ic := range sc.InputCells {
			coord, ok := cell.ParseA1(strings.TrimSpace(ic.R), sheet)
			if !ok {
				continue
			}
			inputs = append(inputs, engine.ScenarioInput{
				Coord: coord,
				Value: parseScenarioXMLValue(wb, ic.Val),
			})
		}
		_ = wb.SetScenario(engine.Scenario{
			Name:    name,
			Inputs:  inputs,
			Comment: sc.Comment,
			User:    sc.User,
			Locked:  parseXMLBool(sc.Locked),
			Hidden:  parseXMLBool(sc.Hidden),
		})
	}
	if err := applySheetDataValidations(wb, sheet, sheetValidations); err != nil {
		return nil, nil, nil, err
	}
	if err := wb.SetSheetMeta(sheet, meta); err != nil {
		return nil, nil, nil, err
	}
	return tableParts, preserve.rootAttrs, preserve.unknown, nil
}

// sheetProtectionOptionsFromXML returns nil when no permission attributes are
// present; otherwise it fills omitted attributes with Excel's OOXML defaults.
func sheetProtectionOptionsFromXML(sp xmlSheetProtection) *engine.SheetProtectionOptions {
	raw := []string{
		sp.Objects, sp.Scenarios, sp.FormatCells, sp.FormatColumns, sp.FormatRows,
		sp.InsertColumns, sp.InsertRows, sp.InsertHyperlinks, sp.DeleteColumns,
		sp.DeleteRows, sp.SelectLockedCells, sp.SelectUnlockedCells, sp.Sort,
		sp.AutoFilter, sp.PivotTables,
	}
	present := false
	for _, v := range raw {
		if strings.TrimSpace(v) != "" {
			present = true
			break
		}
	}
	if !present {
		return nil
	}
	opts := engine.DefaultSheetProtectionOptions()
	pick := func(raw string, def bool) bool {
		v := strings.TrimSpace(raw)
		if v == "" {
			return def
		}
		return v == "1" || strings.EqualFold(v, "true")
	}
	opts.Objects = pick(sp.Objects, opts.Objects)
	opts.Scenarios = pick(sp.Scenarios, opts.Scenarios)
	opts.FormatCells = pick(sp.FormatCells, opts.FormatCells)
	opts.FormatColumns = pick(sp.FormatColumns, opts.FormatColumns)
	opts.FormatRows = pick(sp.FormatRows, opts.FormatRows)
	opts.InsertColumns = pick(sp.InsertColumns, opts.InsertColumns)
	opts.InsertRows = pick(sp.InsertRows, opts.InsertRows)
	opts.InsertHyperlinks = pick(sp.InsertHyperlinks, opts.InsertHyperlinks)
	opts.DeleteColumns = pick(sp.DeleteColumns, opts.DeleteColumns)
	opts.DeleteRows = pick(sp.DeleteRows, opts.DeleteRows)
	opts.SelectLockedCells = pick(sp.SelectLockedCells, opts.SelectLockedCells)
	opts.SelectUnlockedCells = pick(sp.SelectUnlockedCells, opts.SelectUnlockedCells)
	opts.Sort = pick(sp.Sort, opts.Sort)
	opts.AutoFilter = pick(sp.AutoFilter, opts.AutoFilter)
	opts.PivotTables = pick(sp.PivotTables, opts.PivotTables)
	return &opts
}

// passwordHashFromXML builds a protection password hash from OOXML protection
// attributes.
func passwordHashFromXML(legacy, algorithm, hashValue, saltValue, spin string) engine.PasswordHash {
	if strings.TrimSpace(legacy) == "" && strings.TrimSpace(hashValue) == "" {
		return engine.PasswordHash{}
	}
	out := engine.PasswordHash{
		Password:      strings.TrimSpace(legacy),
		AlgorithmName: strings.TrimSpace(algorithm),
		HashValue:     strings.TrimSpace(hashValue),
		SaltValue:     strings.TrimSpace(saltValue),
	}
	if n, err := strconv.ParseUint(strings.TrimSpace(spin), 10, 32); err == nil {
		out.SpinCount = uint32(n)
	}
	return out
}

// parseScenarioXMLValue converts the text stored in an OOXML scenario
// inputCells val attribute back into a typed cell value.
func parseScenarioXMLValue(wb *engine.Workbook, raw string) cell.CellValue {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return cell.NewEmpty()
	}
	if strings.EqualFold(trimmed, "TRUE") {
		return cell.NewBool(true)
	}
	if strings.EqualFold(trimmed, "FALSE") {
		return cell.NewBool(false)
	}
	if ec, ok := cell.ErrFromLiteral(trimmed); ok {
		return cell.NewError(ec)
	}
	if f, err := strconv.ParseFloat(trimmed, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return cell.NewNumber(f)
	}
	return cell.NewString(wb.Intern(raw))
}

// workbookSheetResolver adapts the workbook's sheet list to formula.SheetResolver.
type workbookSheetResolver struct{ sheets []engine.Sheet }

func (r workbookSheetResolver) SheetID(name string) (uint16, bool) {
	want := strings.ToLower(name)
	for _, s := range r.sheets {
		if strings.ToLower(s.Name) == want {
			return s.ID, true
		}
	}
	trimmed := strings.ToLower(strings.TrimSpace(name))
	if trimmed == want {
		return 0, false
	}
	for _, s := range r.sheets {
		if strings.ToLower(s.Name) == trimmed {
			return s.ID, true
		}
	}
	return 0, false
}

// xlsxFormulaSupported reports whether a formula compiles against the
// workbook's current built-ins and defined names. Calls to unknown functions
// are rejected here instead of being deferred so unsupported workbook formulas
// keep their cached values as opaque formulas; unknownFunc reports that the
// failure was an unknown function name, which Excel evaluates to #NAME?.
func xlsxFormulaSupported(wb *engine.Workbook, sheet uint16, text string) (supported, unknownFunc bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return false, false
	}
	if !strings.HasPrefix(text, "=") {
		text = "=" + text
	}
	node, err := formula.ParseWithSheets(text, sheet, workbookSheetResolver{sheets: wb.Sheets()})
	if err != nil {
		return false, false
	}
	names := make(map[string]bool)
	for _, n := range wb.Names() {
		names[strings.ToUpper(strings.TrimSpace(n.Name))] = true
	}
	_, err = formula.CompileWithNames(node, func(n string) bool {
		return names[strings.ToUpper(strings.TrimSpace(n))]
	})
	if err != nil {
		return false, strings.Contains(err.Error(), "unknown function")
	}
	return true, false
}

// applySheetCell applies one streamed cell to the workbook.
func applySheetCell(wb *engine.Workbook, sheet uint16, c xmlCell, shared, sharedRich []string, lookup sheetLookup, masters map[string]sharedFormulaMaster, dynamicAnchors, dynamicGhosts map[cell.Coord]bool) error {
	if c.R == "" {
		return nil
	}
	coord, ok := cell.ParseA1(c.R, sheet)
	if !ok {
		return nil
	}
	if dynamicGhosts[coord] {
		return nil
	}
	if c.S != 0 {
		// Ignore unknown style indices rather than rejecting the file.
		_ = wb.SetCellStyle(coord, c.S)
	}
	if c.F != nil {
		if strings.EqualFold(c.F.T, "dataTable") {
			_ = applyDataTableCell(wb, sheet, coord, c.F)
		}
		text := ""
		if strings.TrimSpace(c.F.Text) != "" {
			text = decodeOOXMLText(c.F.Text)
		} else if isSharedFormula(c.F) {
			if m, ok := masters[c.F.SI]; ok {
				shifted, err := formula.ShiftFormula(
					m.text, sheet, lookup,
					int(coord.Row())-int(m.row),
					int(coord.Col())-int(m.col),
				)
				if err == nil {
					text = shifted
				}
			}
		}
		if text != "" {
			supported, unknownFunc := xlsxFormulaSupported(wb, sheet, text)
			if supported {
				if isArrayFormula(c.F) {
					if dynamicAnchors[coord] {
						if err := wb.SetFormula(coord, text); err == nil {
							wb.MarkDynamicArrayAnchor(coord)
							return nil
						}
					} else if rows, cols, ok := arrayRefDims(c.F.Ref, coord, sheet); ok {
						if err := wb.SetArrayFormula(coord, text, rows, cols); err == nil {
							return nil
						}
					}
				}
				if err := wb.SetFormula(coord, text); err == nil {
					return nil
				}
			}
			// Unsupported formula: preserve raw formula text plus cached value
			// as an opaque formula so saving does not lose it.
			cached := cell.NewEmpty()
			if v, ok := cellValueOf(wb, c, shared); ok {
				cached = v
			} else if unknownFunc {
				// Excel evaluates a call to an unknown function to #NAME?, so
				// a cell without a cached value reads as that error.
				cached = cell.NewError(cell.ErrName)
			}
			if err := wb.SetOpaqueFormula(coord, text, cached); err == nil {
				return nil
			}
		}
	}
	if v, ok := cellValueOf(wb, c, shared); ok {
		if err := wb.SetValue(coord, v); err != nil {
			return err
		}
		if raw := richTextForCell(c, sharedRich); len(raw) > 0 {
			if err := wb.SetCellRichText(coord, raw); err != nil {
				return err
			}
		}
	}
	return nil
}

// applyDataTableCell maps an OOXML <f t="dataTable"> cell onto an engine
// what-if data table. The formula element lives on the body's top-left cell;
// ref gives the body rectangle and r1/r2 identify the input cells.
func applyDataTableCell(wb *engine.Workbook, sheet uint16, coord cell.Coord, f *xmlFormula) error {
	if f == nil || strings.TrimSpace(f.Ref) == "" || strings.TrimSpace(f.R1) == "" {
		return fmt.Errorf("xlsx: data table formula is missing ref or input cell")
	}
	body, ok := parseMergeRef(sheet, f.Ref)
	if !ok || body.R1 != coord.Row() || body.C1 != coord.Col() {
		return fmt.Errorf("xlsx: data table ref does not start at its formula cell")
	}
	in1, ok := cell.ParseA1(strings.TrimSpace(f.R1), sheet)
	if !ok {
		return fmt.Errorf("xlsx: invalid data table input cell %q", f.R1)
	}
	dt2D := parseXMLBool(f.Dt2D)
	dtr := parseXMLBool(f.Dtr)
	dt := engine.DataTable{
		R1: body.R1, C1: body.C1,
		R2: body.R2, C2: body.C2,
	}
	switch {
	case dt2D:
		if strings.TrimSpace(f.R2) == "" || body.R1 == 0 || body.C1 == 0 {
			return fmt.Errorf("xlsx: 2D data table is missing geometry or second input cell")
		}
		in2, ok := cell.ParseA1(strings.TrimSpace(f.R2), sheet)
		if !ok {
			return fmt.Errorf("xlsx: invalid data table input cell %q", f.R2)
		}
		dt.Formula = cell.MakeCoord(sheet, body.R1-1, body.C1-1)
		dt.RowInput, dt.HasRowInput = in1, true
		dt.ColInput, dt.HasColInput = in2, true
	case dtr:
		if body.C1 == 0 {
			return fmt.Errorf("xlsx: row-oriented data table has no corner formula cell")
		}
		dt.Formula = cell.MakeCoord(sheet, body.R1, body.C1-1)
		dt.RowInput, dt.HasRowInput = in1, true
	default:
		if body.R1 == 0 {
			return fmt.Errorf("xlsx: column-oriented data table has no corner formula cell")
		}
		dt.Formula = cell.MakeCoord(sheet, body.R1-1, body.C1)
		dt.ColInput, dt.HasColInput = in1, true
	}
	return wb.SetDataTable(dt)
}

// richTextForCell returns the preserved rich-text run XML for a shared-string
// or inline-string cell.
func richTextForCell(c xmlCell, sharedRich []string) []byte {
	switch c.T {
	case "s":
		idx, err := strconv.Atoi(strings.TrimSpace(c.V))
		if err != nil || idx < 0 || idx >= len(sharedRich) || sharedRich[idx] == "" {
			return nil
		}
		return []byte(sharedRich[idx])
	case "inlineStr":
		if c.IS == nil {
			return nil
		}
		return c.IS.richInner()
	}
	return nil
}

// loadSheetTables reads <tableParts> from a worksheet, follows its
// relationship parts, and registers each table definition with the workbook.
func loadSheetTables(wb *engine.Workbook, sheet uint16, sheetPath string, tableParts []xmlTablePart, files map[string]*zip.File, dxfs []engine.ConditionalFormatStyle) ([]engine.Relationship, error) {
	if len(tableParts) == 0 {
		return nil, nil
	}
	relsPath := pathpkg.Join(pathpkg.Dir(sheetPath), "_rels", pathpkg.Base(sheetPath)+".rels")
	relsData, err := readPart(files, relsPath)
	if err != nil {
		return nil, err
	}
	var rels xmlRelationships
	if err := xml.Unmarshal(relsData, &rels); err != nil {
		return nil, fmt.Errorf("parse worksheet rels: %w", err)
	}
	targets := make(map[string]string, len(rels.Relationships))
	for _, rel := range rels.Relationships {
		targets[rel.ID] = rel.Target
	}
	var outRels []engine.Relationship
	for _, tp := range tableParts {
		target, ok := targets[tp.RID]
		if !ok {
			continue
		}
		part := resolveRelTarget(pathpkg.Dir(sheetPath), target)
		raw, err := readPart(files, part)
		if err != nil {
			continue
		}
		var xt xmlTable
		if err := xml.Unmarshal(raw, &xt); err != nil {
			continue
		}
		name := strings.TrimSpace(xt.DisplayName)
		if name == "" {
			name = strings.TrimSpace(xt.Name)
		}
		if name == "" {
			continue
		}
		rect, ok := parseMergeRef(sheet, xt.Ref)
		if !ok {
			continue
		}
		headerRows := uint32(1)
		if v := strings.TrimSpace(xt.HeaderRowCount); v != "" {
			if n, err := strconv.ParseUint(v, 10, 32); err == nil {
				headerRows = uint32(n)
			}
		}
		var totalsRows uint32
		if v := strings.TrimSpace(xt.TotalsRowCount); v != "" {
			if n, err := strconv.ParseUint(v, 10, 32); err == nil && n > 0 {
				totalsRows = 1
			}
		} else if v := strings.TrimSpace(xt.TotalsRowShown); v != "" {
			if v == "1" || strings.EqualFold(v, "true") {
				totalsRows = 1
			}
		}
		cols := make([]string, 0, len(xt.TableColumns.Column))
		calcCols := make(map[string]string)
		for _, c := range xt.TableColumns.Column {
			cols = append(cols, c.Name)
			if formulaText := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.CalculatedColumnFormula), "=")); formulaText != "" {
				calcCols[c.Name] = formulaText
			}
		}
		primaryKey, requiredCols, columnTypes, tableRels := tableMetadataFromXML(xt, name)
		table := engine.Table{
			Name:              name,
			Sheet:             sheet,
			R1:                rect.R1,
			C1:                rect.C1,
			R2:                rect.R2,
			C2:                rect.C2,
			HeaderRows:        headerRows,
			TotalsRows:        totalsRows,
			Columns:           cols,
			PrimaryKey:        primaryKey,
			RequiredColumns:   requiredCols,
			ColumnTypes:       columnTypes,
			CalculatedColumns: calcCols,
			Style:             parseTableStyleInfo(xt.TableStyleInfo),
		}
		if err := wb.SetTableImported(table); err != nil {
			// Malformed embedded metadata (schema constraints, or style flags
			// without a style name) must not drop the table itself; retry
			// without constraints and then without style flags.
			table.PrimaryKey = ""
			table.RequiredColumns = nil
			table.ColumnTypes = nil
			if err := wb.SetTableImported(table); err != nil {
				table.Style = engine.TableStyle{}
				if wb.SetTableImported(table) != nil {
					continue
				}
			}
		}
		outRels = append(outRels, tableRels...)
		_ = applyTableAutoFilter(wb, sheet, name, xt.AutoFilter, dxfs)
		_ = applyTableSortState(wb, sheet, name, xt.SortState)
	}
	return outRels, nil
}

func resolveRelTarget(baseDir, target string) string {
	t := strings.TrimSpace(target)
	if strings.HasPrefix(t, "/") {
		return strings.TrimPrefix(pathpkg.Clean(t), "/")
	}
	if strings.HasPrefix(t, "xl/") {
		return pathpkg.Clean(t)
	}
	return pathpkg.Clean(pathpkg.Join(baseDir, t))
}

// isArrayFormula reports whether f carries an array-formula ref attribute.
func isArrayFormula(f *xmlFormula) bool {
	return f != nil && strings.EqualFold(f.T, "array") && strings.TrimSpace(f.Ref) != ""
}

// arrayRefDims parses an array formula's ref="A1:C3" footprint into rows/cols
// anchored at coord. It accepts both full and single-cell references.
func arrayRefDims(ref string, coord cell.Coord, sheet uint16) (rows, cols int, ok bool) {
	parts := strings.SplitN(strings.TrimSpace(ref), ":", 2)
	start, ok := cell.ParseA1(parts[0], sheet)
	if !ok {
		return 0, 0, false
	}
	end := start
	if len(parts) == 2 {
		end, ok = cell.ParseA1(parts[1], sheet)
		if !ok {
			return 0, 0, false
		}
	}
	r1, r2 := start.Row(), end.Row()
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	c1, c2 := start.Col(), end.Col()
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if r1 != coord.Row() || c1 != coord.Col() {
		return 0, 0, false
	}
	return int(r2-r1) + 1, int(c2-c1) + 1, true
}

// isSharedFormula reports whether f is part of a shared-formula group. Excel
// writes t="shared" and si="N"; an omitted type with an si is tolerated.
func isSharedFormula(f *xmlFormula) bool {
	t := strings.TrimSpace(f.T)
	return f.SI != "" && (t == "" || strings.EqualFold(t, "shared"))
}

// sheetLookup resolves sheet names to ids for formula translation.
type sheetLookup map[string]uint16

func (s sheetLookup) SheetID(name string) (uint16, bool) {
	id, ok := s[strings.ToLower(name)]
	return id, ok
}

// parseMergeRef parses a merge rectangle such as "A1:C3" (or a single "A1").
func parseMergeRef(sheet uint16, ref string) (engine.MergeRange, bool) {
	parts := strings.Split(strings.TrimSpace(ref), ":")
	if len(parts) == 0 || len(parts) > 2 {
		return engine.MergeRange{}, false
	}
	a, ok := cell.ParseA1(parts[0], sheet)
	if !ok {
		return engine.MergeRange{}, false
	}
	b := a
	if len(parts) == 2 {
		if b, ok = cell.ParseA1(parts[1], sheet); !ok {
			return engine.MergeRange{}, false
		}
	}
	r1, r2 := a.Row(), b.Row()
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	c1, c2 := a.Col(), b.Col()
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	return engine.MergeRange{R1: r1, C1: c1, R2: r2, C2: c2}, true
}

// styleFormats maps each cellXfs index to its number-format code. Unknown
// built-in ids yield an empty code.
func styleFormats(data []byte) []string {
	var ss xmlStyleSheet
	if err := xml.Unmarshal(data, &ss); err != nil {
		return nil
	}
	custom := make(map[int]string, len(ss.NumFmts.NumFmt))
	for _, f := range ss.NumFmts.NumFmt {
		custom[f.ID] = f.Code
	}
	out := make([]string, len(ss.CellXfs.Xf))
	for i, xf := range ss.CellXfs.Xf {
		numFmtID := xf.NumFmtID
		if xf.XfID != nil && *xf.XfID >= 0 && *xf.XfID < len(ss.CellStyleXfs.Xf) &&
			!xlsxApplyFlag(xf.ApplyNumberFormat) {
			numFmtID = ss.CellStyleXfs.Xf[*xf.XfID].NumFmtID
		}
		if code, ok := custom[numFmtID]; ok {
			out[i] = code
			continue
		}
		out[i] = builtinNumFmt[numFmtID]
	}
	return out
}

func xlsxApplyFlag(v string) bool {
	s := strings.TrimSpace(v)
	if s == "" {
		return true
	}
	return s == "1" || strings.EqualFold(s, "true")
}

func cellValueOf(wb *engine.Workbook, c xmlCell, shared []string) (cell.CellValue, bool) {
	v := strings.TrimSpace(c.V)
	switch c.T {
	case "s":
		idx, err := strconv.Atoi(v)
		if err != nil || idx < 0 || idx >= len(shared) {
			return cell.CellValue{}, false
		}
		return cell.NewString(wb.Intern(shared[idx])), true
	case "inlineStr":
		if c.IS == nil {
			return cell.CellValue{}, false
		}
		return cell.NewString(wb.Intern(decodeOOXMLText(c.IS.text()))), true
	case "str":
		return cell.NewString(wb.Intern(decodeOOXMLText(c.V))), true
	case "b":
		return cell.NewBool(v == "1" || strings.EqualFold(v, "true")), true
	case "e":
		code, ok := cell.ErrFromLiteral(v)
		if !ok {
			return cell.CellValue{}, false
		}
		return cell.NewError(code), true
	default: // number
		if v == "" {
			return cell.CellValue{}, false
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return cell.CellValue{}, false
		}
		return cell.NewNumber(f), true
	}
}
