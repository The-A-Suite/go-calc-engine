package xlsx

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// externalLinkPlan is one authored xl/externalLinks part for an external
// workbook referenced by formula text.
type externalLinkPlan struct {
	Book      string
	Sheets    []string
	Cache     *engine.ExternalBookCache
	Part      string
	RelID     string // workbook.xml.rels relationship id
	PathRelID string // externalLink part rels id for the externalLinkPath
}

type externalBookCollector struct {
	books map[string]*externalLinkPlan
	order []string
}

func (c *externalBookCollector) add(book, sheet string) {
	book = strings.TrimSpace(book)
	if book == "" {
		return
	}
	key := strings.ToLower(book)
	p, ok := c.books[key]
	if !ok {
		p = &externalLinkPlan{Book: book}
		c.books[key] = p
		c.order = append(c.order, key)
	}
	sheet = strings.TrimSpace(sheet)
	if sheet == "" {
		return
	}
	for _, existing := range p.Sheets {
		if existing == sheet {
			return
		}
	}
	p.Sheets = append(p.Sheets, sheet)
}

func (c *externalBookCollector) scan(text string, sheets formula.SheetResolver) {
	text = strings.TrimSpace(text)
	if text == "" || !strings.Contains(text, "[") {
		return
	}
	lex, err := formula.NewLexerWithSheets(text, 0, sheets)
	if err != nil {
		return
	}
	for {
		tok, err := lex.Next()
		if err != nil {
			return
		}
		if tok.Kind == formula.TokEOF {
			return
		}
		if tok.HasExt {
			c.add(tok.ExtBook, tok.ExtSheet)
		}
	}
}

func sortedCoords(m map[cell.Coord]uint32) []cell.Coord {
	out := make([]cell.Coord, 0, len(m))
	for c := range m {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// collectSnapshotExternalBooks scans modeled formula-bearing text for external
// workbook references and returns deterministic link plans for books not
// already represented in preserved external-link parts.
func collectSnapshotExternalBooks(snap *engine.Snapshot, extras engine.PackageExtras) []externalLinkPlan {
	sheets := make(sheetLookup, len(snap.Sheets))
	for _, s := range snap.Sheets {
		sheets[strings.ToLower(s.Name)] = s.ID
	}
	collector := &externalBookCollector{books: make(map[string]*externalLinkPlan)}
	scan := func(text string) { collector.scan(text, sheets) }

	if snap.In != nil {
		for _, c := range sortedCoords(snap.Formulas) {
			scan(snap.In.Get(snap.Formulas[c]))
		}
		for _, c := range sortedCoords(snap.OpaqueFormulas) {
			scan(snap.In.Get(snap.OpaqueFormulas[c]))
		}
	}
	for _, n := range snap.Names {
		scan(n.Formula)
	}
	for _, fn := range snap.NamedFunctions {
		scan(fn.Formula)
	}
	for _, c := range snap.Charts {
		scan(c.Categories)
		for _, s := range c.Series {
			if !s.NameLiteral {
				scan(s.Name)
			}
			scan(s.Values)
		}
	}
	for _, dv := range snap.DataValidations {
		scan(dv.Formula1)
		scan(dv.Formula2)
	}
	for _, cf := range snap.ConditionalFormats {
		scan(cf.Formula1)
		scan(cf.Formula2)
	}
	for _, t := range snap.Tables {
		cols := make([]string, 0, len(t.CalculatedColumns))
		for col := range t.CalculatedColumns {
			cols = append(cols, col)
		}
		sort.Strings(cols)
		for _, col := range cols {
			scan(t.CalculatedColumns[col])
		}
	}

	existing := existingExternalBooks(extras)
	cacheByKey := make(map[string]*engine.ExternalBookCache, len(snap.ExternalBookCaches))
	for i := range snap.ExternalBookCaches {
		cacheByKey[externalBookKey(snap.ExternalBookCaches[i].Book)] = &snap.ExternalBookCaches[i]
	}
	out := make([]externalLinkPlan, 0, len(collector.books))
	for _, key := range collector.order {
		p := collector.books[key]
		if p == nil || existing[strings.ToLower(p.Book)] {
			continue
		}
		sort.Strings(p.Sheets)
		if cache, ok := cacheByKey[externalBookKey(p.Book)]; ok {
			p.Cache = cache
			for _, sheet := range cache.Sheets {
				found := false
				for _, name := range p.Sheets {
					if strings.EqualFold(name, sheet.Name) {
						found = true
						break
					}
				}
				if !found {
					p.Sheets = append(p.Sheets, sheet.Name)
				}
			}
		}
		out = append(out, *p)
	}
	return out
}

func existingExternalBooks(extras engine.PackageExtras) map[string]bool {
	out := make(map[string]bool)
	for _, rel := range extras.WorkbookRels {
		if !strings.HasSuffix(rel.Type, "/externalLink") {
			continue
		}
		part := resolveRelTarget("xl", rel.Target)
		relsPart := path.Join(path.Dir(part), "_rels", path.Base(part)+".rels")
		data, ok := extras.Parts[relsPart]
		if !ok {
			continue
		}
		var rels xmlRelationships
		if xml.Unmarshal(data, &rels) != nil {
			continue
		}
		for _, r := range rels.Relationships {
			if !strings.HasSuffix(r.Type, "/externalLinkPath") {
				continue
			}
			target := strings.TrimSpace(r.Target)
			if i := strings.LastIndexAny(target, `/\`); i >= 0 {
				target = target[i+1:]
			}
			if target != "" {
				out[strings.ToLower(target)] = true
			}
		}
	}
	return out
}

// planExternalLinks assigns relationship IDs and part names for newly authored
// external-link parts. Existing preserved externalBooks are left untouched.
func planExternalLinks(snap *engine.Snapshot, extras engine.PackageExtras, usedWB map[string]bool) []externalLinkPlan {
	plans := collectSnapshotExternalBooks(snap, extras)
	if len(plans) == 0 {
		return nil
	}
	usedParts := make(map[string]bool, len(extras.Parts))
	for name := range extras.Parts {
		usedParts[name] = true
	}
	next := 1
	for i := range plans {
		plans[i].RelID = allocRelID(usedWB)
		for {
			cand := "xl/externalLinks/externalLink" + strconv.Itoa(next) + ".xml"
			next++
			if !usedParts[cand] {
				plans[i].Part = cand
				usedParts[cand] = true
				break
			}
		}
		plans[i].PathRelID = "rId1"
	}
	return plans
}

func externalLinkPartXML(p externalLinkPlan) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<externalLink xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">`)
	fmt.Fprintf(&b, `<externalBook r:id="%s">`, esc(p.PathRelID))
	if len(p.Sheets) > 0 {
		b.WriteString(`<sheetNames>`)
		for _, sheet := range p.Sheets {
			fmt.Fprintf(&b, `<sheetName val="%s"/>`, esc(encodeOOXMLText(sheet)))
		}
		b.WriteString(`</sheetNames>`)
	}
	if p.Cache != nil && len(p.Cache.Sheets) > 0 {
		b.WriteString(`<sheetDataSet>`)
		for _, sheet := range p.Cache.Sheets {
			sheetID := -1
			for i, name := range p.Sheets {
				if strings.EqualFold(name, sheet.Name) {
					sheetID = i
					break
				}
			}
			if sheetID < 0 {
				continue
			}
			fmt.Fprintf(&b, `<sheetData sheetId="%d">`, sheetID)
			writeExternalSheetRows(&b, sheet.Cells)
			b.WriteString(`</sheetData>`)
		}
		b.WriteString(`</sheetDataSet>`)
	}
	b.WriteString(`</externalBook></externalLink>`)
	return b.String()
}

func writeExternalSheetRows(b *strings.Builder, cells []engine.ExternalCell) {
	if len(cells) == 0 {
		return
	}
	sorted := append([]engine.ExternalCell(nil), cells...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Row != sorted[j].Row {
			return sorted[i].Row < sorted[j].Row
		}
		return sorted[i].Col < sorted[j].Col
	})
	for i := 0; i < len(sorted); {
		row := sorted[i].Row
		fmt.Fprintf(b, `<row r="%d">`, row+1)
		for i < len(sorted) && sorted[i].Row == row {
			writeExternalCellXML(b, sorted[i])
			i++
		}
		b.WriteString(`</row>`)
	}
}

func writeExternalCellXML(b *strings.Builder, c engine.ExternalCell) {
	ref := cell.ColumnName(c.Col) + strconv.FormatUint(uint64(c.Row)+1, 10)
	switch c.Value.Type {
	case cell.TypeNumber:
		fmt.Fprintf(b, `<cell r="%s" t="n"><v>%s</v></cell>`, ref, strconv.FormatFloat(c.Value.Num, 'g', -1, 64))
	case cell.TypeBool:
		v := "0"
		if c.Value.Bool {
			v = "1"
		}
		fmt.Fprintf(b, `<cell r="%s" t="b"><v>%s</v></cell>`, ref, v)
	case cell.TypeString:
		fmt.Fprintf(b, `<cell r="%s" t="str"><v>%s</v></cell>`, ref, esc(encodeOOXMLText(c.Value.Text)))
	case cell.TypeError:
		code := c.Value.Err
		if code == cell.ErrNone {
			code = cell.ErrValue
		}
		fmt.Fprintf(b, `<cell r="%s" t="e"><v>%s</v></cell>`, ref, esc(code.Literal()))
	}
}

func externalLinkRelsXML(p externalLinkPlan) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkgRels + `">`)
	fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s/externalLinkPath" Target="%s" TargetMode="External"/>`,
		esc(p.PathRelID), nsRelationships, esc(encodeOOXMLText(p.Book)))
	b.WriteString(`</Relationships>`)
	return b.String()
}

func externalLinkRelsPath(part string) string {
	return path.Join(path.Dir(part), "_rels", path.Base(part)+".rels")
}

func externalReferencesXML(plans []externalLinkPlan) string {
	var b strings.Builder
	b.WriteString(`<externalReferences>`)
	for _, p := range plans {
		fmt.Fprintf(&b, `<externalReference r:id="%s"/>`, esc(p.RelID))
	}
	b.WriteString(`</externalReferences>`)
	return b.String()
}

func appendExternalReferences(raw string, plans []externalLinkPlan) string {
	if len(plans) == 0 {
		return raw
	}
	var entries strings.Builder
	for _, p := range plans {
		fmt.Fprintf(&entries, `<externalReference r:id="%s"/>`, esc(p.RelID))
	}
	if i := strings.Index(raw, "</externalReferences>"); i >= 0 {
		return raw[:i] + entries.String() + raw[i:]
	}
	if j := strings.LastIndex(raw, "/>"); j >= 0 {
		head := strings.TrimRight(raw[:j], " \t\r\n")
		return head + ">" + entries.String() + "</externalReferences>"
	}
	return raw
}

func externalBookKey(book string) string {
	b := strings.TrimSpace(book)
	if strings.HasPrefix(b, "[") && strings.HasSuffix(b, "]") {
		b = b[1 : len(b)-1]
	}
	if i := strings.LastIndexAny(b, `/\`); i >= 0 {
		b = b[i+1:]
	}
	return strings.ToLower(strings.TrimSpace(b))
}

type xmlExternalLink struct {
	ExternalBook *struct {
		RID        string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		SheetNames struct {
			SheetName []struct {
				Val string `xml:"val,attr"`
			} `xml:"sheetName"`
		} `xml:"sheetNames"`
		SheetDataSet *struct {
			SheetData []struct {
				SheetID string `xml:"sheetId,attr"`
				Rows    []struct {
					R     string `xml:"r,attr"`
					Cells []struct {
						R  string `xml:"r,attr"`
						T  string `xml:"t,attr"`
						V  string `xml:"v"`
						IS struct {
							T string `xml:"t"`
						} `xml:"is"`
					} `xml:"cell"`
				} `xml:"row"`
			} `xml:"sheetData"`
		} `xml:"sheetDataSet"`
	} `xml:"externalBook"`
}

func externalLinkPartBytes(parts map[string][]byte, name string) ([]byte, bool) {
	if data, ok := parts[name]; ok {
		return data, true
	}
	for part, data := range parts {
		if strings.EqualFold(part, name) {
			return data, true
		}
	}
	return nil, false
}

func externalBookBaseName(target string) string {
	t := strings.TrimSpace(decodeOOXMLText(target))
	t = strings.TrimPrefix(t, "file:///")
	if decoded, err := url.PathUnescape(t); err == nil {
		t = decoded
	}
	if i := strings.LastIndexAny(t, `/\`); i >= 0 {
		t = t[i+1:]
	}
	return strings.TrimSpace(t)
}

// externalReferenceRIDs returns the relationship ids of <externalReference>
// children in document order; the 1-based index is the [n] workbook prefix.
func externalReferenceRIDs(raw string) []string {
	const marker = `r:id="`
	var ids []string
	for {
		i := strings.Index(raw, marker)
		if i < 0 {
			return ids
		}
		raw = raw[i+len(marker):]
		j := strings.IndexByte(raw, '"')
		if j < 0 {
			return ids
		}
		ids = append(ids, raw[:j])
		raw = raw[j+1:]
	}
}

// loadExternalLinkCaches imports cached sheetDataSet values from preserved
// xl/externalLinks parts so external references can resolve from cached data
// when no host ExternalRefResolver is installed.
func loadExternalLinkCaches(wb *engine.Workbook, extras engine.PackageExtras) {
	var loaded []engine.ExternalBookCache
	relBooks := make(map[string]string)
	for _, rel := range extras.WorkbookRels {
		if !strings.HasSuffix(rel.Type, "/externalLink") {
			continue
		}
		part := resolveRelTarget("xl", rel.Target)
		data, ok := externalLinkPartBytes(extras.Parts, part)
		if !ok {
			continue
		}
		var link xmlExternalLink
		if xml.Unmarshal(data, &link) != nil || link.ExternalBook == nil || link.ExternalBook.SheetDataSet == nil {
			continue
		}
		relsData, ok := externalLinkPartBytes(extras.Parts, externalLinkRelsPath(part))
		if !ok {
			continue
		}
		var rels xmlRelationships
		if xml.Unmarshal(relsData, &rels) != nil {
			continue
		}
		book := ""
		for _, r := range rels.Relationships {
			if strings.HasSuffix(r.Type, "/externalLinkPath") {
				book = externalBookBaseName(r.Target)
				if book != "" {
					break
				}
			}
		}
		if book == "" {
			continue
		}
		relBooks[rel.ID] = book
		names := make([]string, 0, len(link.ExternalBook.SheetNames.SheetName))
		for _, sn := range link.ExternalBook.SheetNames.SheetName {
			name := strings.TrimSpace(decodeOOXMLText(sn.Val))
			if name != "" {
				names = append(names, name)
			}
		}
		sheets := make([]engine.ExternalSheetCache, len(names))
		cellMaps := make([]map[cell.Coord]engine.ExternalCell, len(names))
		for i, name := range names {
			sheets[i].Name = name
			cellMaps[i] = make(map[cell.Coord]engine.ExternalCell)
		}
		for _, sd := range link.ExternalBook.SheetDataSet.SheetData {
			idx, err := strconv.Atoi(strings.TrimSpace(sd.SheetID))
			if err != nil || idx < 0 || idx >= len(sheets) {
				continue
			}
			nextRow := uint32(0)
			for _, xr := range sd.Rows {
				row := nextRow
				if s := strings.TrimSpace(xr.R); s != "" {
					if n, err := strconv.ParseUint(s, 10, 32); err == nil && n > 0 && n <= cell.MaxRows {
						row = uint32(n - 1)
					}
				}
				nextRow = row + 1
				nextCol := uint32(0)
				for _, xc := range xr.Cells {
					rowIdx, colIdx := row, nextCol
					if s := strings.TrimSpace(xc.R); s != "" {
						if coord, ok := cell.ParseA1(s, 0); ok {
							rowIdx, colIdx = coord.Row(), coord.Col()
						}
					}
					nextCol = colIdx + 1
					spec, ok := parseExternalCellSpec(xc.T, xc.V, xc.IS.T)
					if !ok {
						continue
					}
					coord := cell.MakeCoord(0, rowIdx, colIdx)
					cellMaps[idx][coord] = engine.ExternalCell{Row: rowIdx, Col: colIdx, Value: spec}
				}
			}
		}
		for i := range sheets {
			coords := make([]cell.Coord, 0, len(cellMaps[i]))
			for coord := range cellMaps[i] {
				coords = append(coords, coord)
			}
			sort.Slice(coords, func(a, b int) bool { return coords[a] < coords[b] })
			for _, coord := range coords {
				sheets[i].Cells = append(sheets[i].Cells, cellMaps[i][coord])
			}
		}
		cache := engine.ExternalBookCache{Book: book, Sheets: sheets}
		if wb.SetExternalBookCache(cache) == nil {
			loaded = append(loaded, cache)
		}
	}
	// Formulas store external workbook references by their 1-based index in
	// workbook.xml <externalReferences>; map those indices to the cached book
	// names so [1]Sheet1!A1 resolves from the externalLink cache.
	aliases := make(map[string]string)
	var externalMarkers []string
	for _, el := range extras.WorkbookElements {
		if !strings.Contains(el, "<externalReferences") {
			continue
		}
		for i, rid := range externalReferenceRIDs(el) {
			book := relBooks[rid]
			if book == "" {
				continue
			}
			aliases[strconv.Itoa(i+1)] = book
			externalMarkers = append(externalMarkers, "["+strconv.Itoa(i+1)+"]", "["+strings.ToLower(book)+"]")
		}
		if len(aliases) > 0 || len(externalMarkers) > 0 {
			break
		}
	}
	if len(externalMarkers) > 0 {
		markOpaqueExternalTableRefs(wb, externalMarkers)
	}
	if len(loaded) == 0 {
		return
	}
	wb.SetExternalRefResolver(newExternalCacheResolver(loaded, aliases))
}

// markOpaqueExternalTableRefs gives opaque formulas that use an external
// structured (table) reference a cached #REF! value. The external-link cache
// stores cells, not table definitions, so Excel cannot resolve
// [1]!Table1[...] against a closed workbook and evaluates it to #REF!; the
// engine leaves such formulas opaque because it cannot parse them, and would
// otherwise keep whatever cached value the file happened to carry.
func markOpaqueExternalTableRefs(wb *engine.Workbook, markers []string) {
	snap := wb.PublishSnapshot()
	for coord, id := range snap.OpaqueFormulas {
		text := snap.In.Get(id)
		if !strings.Contains(text, "]!") {
			continue
		}
		lower := strings.ToLower(text)
		for _, marker := range markers {
			if strings.Contains(lower, marker) {
				_ = wb.SetOpaqueFormula(coord, text, cell.NewError(cell.ErrRef))
				break
			}
		}
	}
}

// externalCacheResolver resolves external references from cached sheet data,
// including numeric [1] book references mapped to cached workbook names.
type externalCacheResolver struct {
	books   map[string]map[string]map[cell.Coord]formula.ValueSpec
	aliases map[string]string
}

func newExternalCacheResolver(caches []engine.ExternalBookCache, aliases map[string]string) *externalCacheResolver {
	r := &externalCacheResolver{
		books:   make(map[string]map[string]map[cell.Coord]formula.ValueSpec, len(caches)),
		aliases: aliases,
	}
	for _, book := range caches {
		bookKey := externalBookKey(book.Book)
		sheets := make(map[string]map[cell.Coord]formula.ValueSpec, len(book.Sheets))
		for _, sheet := range book.Sheets {
			cells := make(map[cell.Coord]formula.ValueSpec, len(sheet.Cells))
			for _, c := range sheet.Cells {
				cells[cell.MakeCoord(0, c.Row, c.Col)] = c.Value
			}
			sheets[strings.ToLower(strings.TrimSpace(sheet.Name))] = cells
		}
		r.books[bookKey] = sheets
	}
	return r
}

func (r *externalCacheResolver) ResolveExternalRef(book, sheet string, r1, c1, r2, c2 uint32) (formula.ExternalResult, error) {
	key := externalBookKey(book)
	if alias, ok := r.aliases[key]; ok {
		key = externalBookKey(alias)
	}
	sheets, ok := r.books[key]
	if !ok {
		return formula.ExternalResult{}, fmt.Errorf("engine: no cached external workbook %q", book)
	}
	cells, ok := sheets[strings.ToLower(strings.TrimSpace(sheet))]
	if !ok {
		return formula.ExternalResult{}, fmt.Errorf("engine: no cached external sheet %q in %q", sheet, book)
	}
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if r1 == r2 && c1 == c2 {
		if spec, ok := cells[cell.MakeCoord(0, r1, c1)]; ok {
			return formula.ExternalResult{Value: spec, FromCache: true}, nil
		}
		return formula.ExternalResult{Value: formula.SpecEmpty(), FromCache: true}, nil
	}
	rows := uint64(r2-r1) + 1
	cols := uint64(c2-c1) + 1
	if rows > uint64(formula.MaxArrayCells)/cols {
		return formula.ExternalResult{}, fmt.Errorf("engine: cached external range exceeds array limits")
	}
	flat := make([]formula.ValueSpec, int(rows*cols))
	out := make([][]formula.ValueSpec, rows)
	for i := range out {
		out[i] = flat[i*int(cols) : (i+1)*int(cols)]
		for j := range out[i] {
			if spec, ok := cells[cell.MakeCoord(0, r1+uint32(i), c1+uint32(j))]; ok {
				out[i][j] = spec
			} else {
				out[i][j] = formula.SpecEmpty()
			}
		}
	}
	return formula.ExternalResult{Rows: out, FromCache: true}, nil
}

func parseExternalCellSpec(t, raw, inline string) (formula.ValueSpec, bool) {
	typ := strings.ToLower(strings.TrimSpace(t))
	text := decodeOOXMLText(raw)
	switch typ {
	case "", "n":
		s := strings.TrimSpace(text)
		if s == "" {
			return formula.SpecEmpty(), false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return formula.SpecEmpty(), false
		}
		return formula.SpecNumber(f), true
	case "b":
		s := strings.ToLower(strings.TrimSpace(text))
		return formula.SpecBool(s == "1" || s == "true"), true
	case "e":
		code, ok := cell.ErrFromLiteral(strings.TrimSpace(text))
		if !ok {
			code = cell.ErrValue
		}
		return formula.SpecError(code), true
	case "str", "inlinestr", "s", "d":
		if raw == "" && inline != "" {
			text = decodeOOXMLText(inline)
		}
		return formula.SpecString(text), true
	default:
		return formula.SpecString(text), true
	}
}
