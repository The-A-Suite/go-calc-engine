package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// ExternalCell is one cached cell value in an external workbook sheet.
type ExternalCell struct {
	Row   uint32
	Col   uint32
	Value formula.ValueSpec
}

// ExternalSheetCache is the cached cell data for one sheet of an external
// workbook, as stored in an xl/externalLinks sheetDataSet part.
type ExternalSheetCache struct {
	Name  string
	Cells []ExternalCell
}

// ExternalBookCache is cached sheet data for one external workbook. Cached
// values are written into generated xl/externalLinks parts and used as a
// fallback when no ExternalRefResolver is installed.
type ExternalBookCache struct {
	Book   string
	Sheets []ExternalSheetCache
}

func cloneExternalBookCache(c ExternalBookCache) ExternalBookCache {
	out := ExternalBookCache{Book: c.Book}
	out.Sheets = make([]ExternalSheetCache, len(c.Sheets))
	for i, sheet := range c.Sheets {
		out.Sheets[i] = ExternalSheetCache{
			Name:  sheet.Name,
			Cells: append([]ExternalCell(nil), sheet.Cells...),
		}
	}
	return out
}

func normalizeExternalBookCache(c ExternalBookCache) (ExternalBookCache, error) {
	book := strings.TrimSpace(c.Book)
	if book == "" {
		return ExternalBookCache{}, fmt.Errorf("engine: external book cache requires a book name")
	}
	out := ExternalBookCache{Book: book}
	seenSheets := make(map[string]bool, len(c.Sheets))
	for _, sheet := range c.Sheets {
		name := strings.TrimSpace(sheet.Name)
		if name == "" {
			return ExternalBookCache{}, fmt.Errorf("engine: external book cache %q requires sheet names", book)
		}
		key := strings.ToLower(name)
		if seenSheets[key] {
			return ExternalBookCache{}, fmt.Errorf("engine: external book cache %q has duplicate sheet %q", book, name)
		}
		seenSheets[key] = true
		byCoord := make(map[cell.Coord]formula.ValueSpec, len(sheet.Cells))
		for _, c := range sheet.Cells {
			if c.Row >= cell.MaxRows || c.Col >= cell.MaxCols {
				return ExternalBookCache{}, fmt.Errorf("engine: external book cache %q sheet %q cell (%d,%d) is out of bounds", book, name, c.Row, c.Col)
			}
			v := c.Value
			switch v.Type {
			case cell.TypeEmpty:
				continue
			case cell.TypeNumber, cell.TypeBool, cell.TypeString, cell.TypeError:
			default:
				return ExternalBookCache{}, fmt.Errorf("engine: external book cache %q sheet %q has unsupported value type %s", book, name, v.Type)
			}
			byCoord[cell.MakeCoord(0, c.Row, c.Col)] = v
		}
		coords := make([]cell.Coord, 0, len(byCoord))
		for coord := range byCoord {
			coords = append(coords, coord)
		}
		sort.Slice(coords, func(i, j int) bool { return coords[i] < coords[j] })
		cells := make([]ExternalCell, 0, len(coords))
		for _, coord := range coords {
			cells = append(cells, ExternalCell{Row: coord.Row(), Col: coord.Col(), Value: byCoord[coord]})
		}
		out.Sheets = append(out.Sheets, ExternalSheetCache{Name: name, Cells: cells})
	}
	return out, nil
}

// externalBookKey normalizes an external workbook name for cache lookup. Path
// components and surrounding brackets are discarded to match formula tokens.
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

// SetExternalBookCache stores or replaces cached sheet data for an external
// workbook. It marks formulas dirty so external references refresh on the next
// calculation, is undoable, and persists through snapshots and .calcbin.
func (wb *Workbook) SetExternalBookCache(cache ExternalBookCache) error {
	norm, err := normalizeExternalBookCache(cache)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	pre := wb.beginFullEditLocked()
	if wb.externalBookCaches == nil {
		wb.externalBookCaches = make(map[string]*ExternalBookCache)
	}
	stored := cloneExternalBookCache(norm)
	wb.externalBookCaches[externalBookKey(norm.Book)] = &stored
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetExternalBookCache", pre)
	return nil
}

// DeleteExternalBookCache removes cached sheet data for an external workbook
// and reports whether any cache existed.
func (wb *Workbook) DeleteExternalBookCache(book string) bool {
	key := externalBookKey(book)
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.externalBookCaches[key]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.externalBookCaches, key)
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteExternalBookCache", pre)
	return true
}

// ExternalBookCache returns a copy of cached sheet data for an external
// workbook.
func (wb *Workbook) ExternalBookCache(book string) (ExternalBookCache, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	c, ok := wb.externalBookCaches[externalBookKey(book)]
	if !ok {
		return ExternalBookCache{}, false
	}
	return cloneExternalBookCache(*c), true
}

// ExternalBookCaches returns all cached external workbooks ordered by name.
func (wb *Workbook) ExternalBookCaches() []ExternalBookCache {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.externalBookCachesListLocked()
}

func (wb *Workbook) externalBookCachesListLocked() []ExternalBookCache {
	if len(wb.externalBookCaches) == 0 {
		return nil
	}
	keys := make([]string, 0, len(wb.externalBookCaches))
	for k := range wb.externalBookCaches {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]ExternalBookCache, 0, len(keys))
	for _, k := range keys {
		out = append(out, cloneExternalBookCache(*wb.externalBookCaches[k]))
	}
	return out
}

// selectExternalRefResolver chooses the external-reference resolver for a VM:
// an explicit ExternalRefResolver wins, then an ExternalResolver that also
// implements ExternalRefResolver, then cached external sheet data.
func selectExternalRefResolver(host formula.ExternalRefResolver, ext formula.ExternalResolver, caches []ExternalBookCache) formula.ExternalRefResolver {
	if host != nil {
		return host
	}
	if r, ok := ext.(formula.ExternalRefResolver); ok {
		return r
	}
	if len(caches) > 0 {
		return newExternalCacheResolver(caches)
	}
	return nil
}

// externalCacheResolver resolves external references from cached sheet data.
type externalCacheResolver struct {
	books map[string]map[string]map[cell.Coord]formula.ValueSpec
}

func newExternalCacheResolver(caches []ExternalBookCache) *externalCacheResolver {
	r := &externalCacheResolver{books: make(map[string]map[string]map[cell.Coord]formula.ValueSpec, len(caches))}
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
	sheets, ok := r.books[externalBookKey(book)]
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
