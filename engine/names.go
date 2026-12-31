package engine

import (
	"fmt"
	"maps"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// DefinedName is a workbook- or sheet-scoped name. Sheet is -1 for workbook
// scope, otherwise the 0-based sheet index. Formula is the name body exactly
// as supplied (a leading '=' is allowed) and is stored in canonical en-US
// syntax. Opaque marks a body the engine cannot parse or evaluate; opaque
// bodies are preserved verbatim for round-tripping and references to them
// evaluate to #NAME?.
type DefinedName struct {
	Name    string
	Sheet   int
	Formula string
	Opaque  bool
}

// NameVariant is a per-sheet body override for a workbook-scoped name whose
// unqualified references were shifted by a structural edit on that sheet.
type NameVariant struct {
	Name    string
	Sheet   uint16
	Formula string
}

type nameEntry struct {
	def          DefinedName
	key          string
	contextSheet uint16
	prog         *formula.Program
	opaque       bool
	// variants holds per-sheet formula overrides for workbook-scoped names
	// with unqualified references. It is immutable once attached to an entry.
	variants map[uint16]string
}

type nameProgKey struct {
	key   string
	sheet uint16
}

// formulaFor returns the name body effective for callers on sheet.
func (e *nameEntry) formulaFor(sheet uint16) string {
	if e.def.Sheet < 0 && len(e.variants) > 0 {
		if text, ok := e.variants[sheet]; ok {
			return text
		}
	}
	return e.def.Formula
}

func cloneVariantMap(in map[uint16]string) map[uint16]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[uint16]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// rewriteWorkbookNameEntry rewrites a workbook-scoped name body for every
// calling sheet, preserving per-sheet relative reference semantics.
func (wb *Workbook) rewriteWorkbookNameEntry(e *nameEntry, rewrite textRewriteFunc) (*nameEntry, error) {
	if len(wb.sheets) == 0 {
		out, err := rewrite(e.def.Formula, 0, cell.Coord(0), false, e.opaque)
		if err != nil {
			if !e.opaque {
				return nil, err
			}
			out = e.def.Formula
		}
		if out == e.def.Formula {
			return e, nil
		}
		cp := *e
		cp.def.Formula = out
		cp.variants = nil
		return &cp, nil
	}
	effective := make([]string, len(wb.sheets))
	for i := range effective {
		text := e.formulaFor(uint16(i))
		out, err := rewrite(text, uint16(i), cell.Coord(0), false, e.opaque)
		if err != nil {
			if !e.opaque {
				return nil, err
			}
			out = text
		}
		effective[i] = out
	}
	base := effective[0]
	var variants map[uint16]string
	for i := 1; i < len(effective); i++ {
		if effective[i] == base {
			continue
		}
		if variants == nil {
			variants = make(map[uint16]string)
		}
		variants[uint16(i)] = effective[i]
	}
	if base == e.def.Formula && maps.Equal(variants, e.variants) {
		return e, nil
	}
	cp := *e
	cp.def.Formula = base
	cp.variants = variants
	return &cp, nil
}

// nameContextFor selects the sheet context used to interpret unqualified
// references in a name body: sheet-local names use their defining sheet;
// workbook-scoped names use the sheet where the name is evaluated.
func (wb *Workbook) nameContextFor(entry *nameEntry, callerSheet uint16) uint16 {
	if entry.def.Sheet >= 0 {
		return uint16(entry.def.Sheet)
	}
	if int(callerSheet) < len(wb.sheets) {
		return callerSheet
	}
	return 0
}

// nameProgFor returns the compiled body for a name in the calling sheet's
// context, compiling and caching per-sheet workbook-name programs on demand.
func (wb *Workbook) nameProgFor(entry *nameEntry, callerSheet uint16) *formula.Program {
	if entry.opaque {
		return nil
	}
	ctx := wb.nameContextFor(entry, callerSheet)
	if entry.def.Sheet >= 0 {
		return entry.prog
	}
	text := entry.formulaFor(ctx)
	if ctx == entry.contextSheet && text == entry.def.Formula {
		return entry.prog
	}
	if entry.prog == nil {
		return nil
	}
	key := nameProgKey{key: entry.key, sheet: ctx}
	if cached, ok := wb.nameProgs.Load(key); ok {
		return cached.(*formula.Program)
	}
	node, err := formula.ParseWithSheets(text, ctx, wb.sheetResolverLocked())
	if err != nil {
		return entry.prog
	}
	prog, err := compileDeferredFormula(node)
	if err != nil {
		return entry.prog
	}
	actual, _ := wb.nameProgs.LoadOrStore(key, prog)
	return actual.(*formula.Program)
}

// sheetMap resolves case-insensitive sheet names without taking the workbook
// lock (callers already hold it) and maps ids back to names for rewrite.
type sheetMap struct {
	ids   map[string]uint16
	names []string
}

func (m sheetMap) SheetID(name string) (uint16, bool) {
	lower := strings.ToLower(name)
	if id, ok := m.ids[lower]; ok {
		return id, true
	}
	id, ok := m.ids[strings.ToLower(strings.TrimSpace(name))]
	return id, ok
}

func (m sheetMap) SheetName(id uint16) string {
	if int(id) < len(m.names) {
		return m.names[id]
	}
	return ""
}

// SetName defines or replaces a name. The body is parsed and compiled eagerly;
// references and calls to unknown names inside it are allowed and resolve at
// calculation time. A name that shadows a cell reference or uses invalid
// characters is rejected.
func (wb *Workbook) SetName(dn DefinedName) error {
	name, err := normalizeName(dn.Name)
	if err != nil {
		return err
	}
	if dn.Sheet < -1 {
		return fmt.Errorf("engine: invalid name sheet %d", dn.Sheet)
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if dn.Sheet >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", dn.Sheet)
	}
	context := uint16(0)
	if dn.Sheet >= 0 {
		context = uint16(dn.Sheet)
	}
	text := strings.TrimSpace(dn.Formula)
	node, err := formula.ParseWithSheets(text, context, wb.sheetResolverLocked())
	if err != nil {
		return err
	}
	prog, err := compileDeferredFormula(node)
	if err != nil {
		return err
	}
	key := name
	if dn.Sheet >= 0 {
		key = fmt.Sprintf("%d!%s", dn.Sheet, name)
	}
	pre := wb.beginFullEditLocked()
	wb.names[key] = &nameEntry{
		def:          DefinedName{Name: name, Sheet: dn.Sheet, Formula: text},
		key:          key,
		contextSheet: context,
		prog:         prog,
	}
	delete(wb.namedFuncs, name)
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetName", pre)
	return nil
}

// SetOpaqueName defines or replaces a name whose body the engine cannot parse
// or evaluate (for example, syntax from a future Excel version). The body is
// preserved verbatim for `.xlsx`/`.calcbin` round-tripping and structural
// rewrites use tolerant tokenization; references to the name evaluate to
// `#NAME?`. Name and sheet validation matches SetName.
func (wb *Workbook) SetOpaqueName(dn DefinedName) error {
	name, err := normalizeName(dn.Name)
	if err != nil {
		return err
	}
	if dn.Sheet < -1 {
		return fmt.Errorf("engine: invalid name sheet %d", dn.Sheet)
	}
	text := strings.TrimSpace(dn.Formula)
	if text == "" {
		return fmt.Errorf("engine: opaque name %q requires a formula", name)
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if dn.Sheet >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", dn.Sheet)
	}
	context := uint16(0)
	if dn.Sheet >= 0 {
		context = uint16(dn.Sheet)
	}
	key := name
	if dn.Sheet >= 0 {
		key = fmt.Sprintf("%d!%s", dn.Sheet, name)
	}
	pre := wb.beginFullEditLocked()
	wb.names[key] = &nameEntry{
		def:          DefinedName{Name: name, Sheet: dn.Sheet, Formula: text, Opaque: true},
		key:          key,
		contextSheet: context,
		opaque:       true,
	}
	delete(wb.namedFuncs, name)
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetOpaqueName", pre)
	return nil
}

// DeleteName removes a name from the given scope and reports whether it
// existed.
func (wb *Workbook) DeleteName(name string, sheet int) bool {
	normalized, err := normalizeName(name)
	if err != nil {
		return false
	}
	key := normalized
	if sheet >= 0 {
		key = fmt.Sprintf("%d!%s", sheet, normalized)
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.names[key]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.names, key)
	if sheet < 0 {
		delete(wb.namedFuncs, normalized)
	}
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteName", pre)
	return true
}

// Names returns a sorted copy of the workbook's defined names.
func (wb *Workbook) Names() []DefinedName {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.namesListLocked()
}

func (wb *Workbook) namesListLocked() []DefinedName {
	out := make([]DefinedName, 0, len(wb.names))
	for _, e := range wb.names {
		out = append(out, e.def)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sheet != out[j].Sheet {
			return out[i].Sheet < out[j].Sheet
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// nameVariantsListLocked returns a deterministic list of per-sheet overrides
// for workbook-scoped names.
func (wb *Workbook) nameVariantsListLocked() []NameVariant {
	var out []NameVariant
	for _, e := range wb.names {
		if e.def.Sheet >= 0 || len(e.variants) == 0 {
			continue
		}
		sheets := make([]int, 0, len(e.variants))
		for sheet := range e.variants {
			sheets = append(sheets, int(sheet))
		}
		sort.Ints(sheets)
		for _, sheet := range sheets {
			out = append(out, NameVariant{
				Name:    e.def.Name,
				Sheet:   uint16(sheet),
				Formula: e.variants[uint16(sheet)],
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Sheet < out[j].Sheet
	})
	return out
}

// resolveNameLocked applies sheet-local-before-workbook precedence.
func (wb *Workbook) resolveNameLocked(sheet uint16, name string) (formula.NameBinding, *nameEntry, bool) {
	upper := strings.ToUpper(strings.TrimSpace(name))
	if e, ok := wb.names[fmt.Sprintf("%d!%s", sheet, upper)]; ok {
		return formula.NameBinding{Key: e.key, Prog: nameProgForEntryLocked(wb, e, sheet)}, e, true
	}
	if e, ok := wb.names[upper]; ok {
		return formula.NameBinding{Key: e.key, Prog: nameProgForEntryLocked(wb, e, sheet)}, e, true
	}
	return formula.NameBinding{}, nil, false
}

func nameProgForEntryLocked(wb *Workbook, e *nameEntry, sheet uint16) *formula.Program {
	if e.def.Sheet >= 0 {
		return e.prog
	}
	return wb.nameProgFor(e, sheet)
}

// nameSource adapts the workbook to formula.NameResolver. It assumes the
// caller already holds wb.mu (true during Calculate).
type nameSource struct{ wb *Workbook }

func (s nameSource) ResolveName(sheet uint16, name string) (formula.NameBinding, bool) {
	b, _, ok := s.wb.resolveNameLocked(sheet, name)
	return b, ok
}

// sheetResolverLocked builds a case-insensitive sheet-name table.
func (wb *Workbook) sheetResolverLocked() formula.SheetResolver {
	m := sheetMap{
		ids:   make(map[string]uint16, len(wb.sheets)),
		names: make([]string, len(wb.sheets)),
	}
	for _, s := range wb.sheets {
		m.ids[strings.ToLower(s.Name)] = s.ID
		if int(s.ID) < len(m.names) {
			m.names[s.ID] = s.Name
		}
	}
	return m
}

// normalizeName validates an Excel-style name and returns its canonical
// uppercase form.
func normalizeName(s string) (string, error) {
	n := strings.TrimSpace(s)
	if n == "" {
		return "", fmt.Errorf("engine: name must not be empty")
	}
	for i := 0; i < len(n); i++ {
		c := n[i]
		first := c == '_' ||
			(c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		rest := i > 0 && (c == '.' || (c >= '0' && c <= '9'))
		if !first && !rest {
			return "", fmt.Errorf("engine: invalid name %q", s)
		}
	}
	if _, isRef := cell.ParseA1(n, 0); isRef {
		return "", fmt.Errorf("engine: name %q looks like a cell reference", s)
	}
	upper := strings.ToUpper(n)
	switch upper {
	case "R", "C", "TRUE", "FALSE":
		return "", fmt.Errorf("engine: name %q is reserved", s)
	}
	return upper, nil
}
