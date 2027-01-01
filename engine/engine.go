// Package engine wires the cell/storage model to the formula VM and exposes a
// workbook API: set values/formulas, calculate dependency-ordered waves (with
// optional multi-threaded evaluation), mutate structure, and read consistent
// copy-on-write snapshots.
package engine

import (
	cryptorand "crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/columnar"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/intern"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// ErrSpillProtected is returned when a write targets a cell occupied by an
// active dynamic-array spill ghost.
var ErrSpillProtected = errors.New("engine: cell is part of an active spill range")

// ErrSheetProtected is returned when an edit targets a protected sheet.
var ErrSheetProtected = errors.New("engine: sheet is protected")

// ErrWorkbookProtected is returned when a structural workbook edit is attempted
// while workbook structure protection is enabled.
var ErrWorkbookProtected = errors.New("engine: workbook structure is protected")

const (
	defaultIterateCount = 100
	defaultIterateDelta = 0.001
)

// defaultWorkers returns the default MTC worker count.
func defaultWorkers() int {
	if n := runtime.GOMAXPROCS(0); n > 1 {
		return n
	}
	return 1
}

// SheetVisibility is a sheet's workbook visibility state.
type SheetVisibility uint8

const (
	// SheetVisible is a normal visible sheet.
	SheetVisible SheetVisibility = iota
	// SheetHidden is a hidden sheet (unhide via the UI).
	SheetHidden
	// SheetVeryHidden is a very-hidden sheet (only visible through VBA/API).
	SheetVeryHidden
)

// Sheet is sheet-level identity.
type Sheet struct {
	ID         uint16
	Name       string
	Visibility SheetVisibility
}

// Snapshot is an immutable, copy-on-write view of the workbook. Readers may use
// it without locking while writes proceed against the live workbook.
type Snapshot struct {
	Tiles                 map[storage.TileKey]*storage.Tile
	Formulas              map[cell.Coord]uint32
	OpaqueFormulas        map[cell.Coord]uint32
	AggregateFormulas     map[cell.Coord]formula.AggregateSet
	RichText              map[cell.Coord][]byte
	CellStyles            map[cell.Coord]uint32
	ColStyles             map[uint16]map[uint32]uint32 // sheet -> column -> default style index
	RowStyles             map[uint16]map[uint32]uint32 // sheet -> row -> default style index
	SheetMeta             map[uint16]SheetMeta
	Sheets                []Sheet
	Names                 []DefinedName
	NameVariants          []NameVariant
	NamedFunctions        []NamedFunction
	DataValidations       []DataValidation
	DataValidationMode    DataValidationMode
	ValidationAnnotations map[cell.Coord][]DataValidationIssue
	ConditionalFormats    []ConditionalFormat
	ProtectedRanges       []ProtectedRange
	FilterViews           []FilterView
	AutoFilters           []AutoFilter
	SortStates            []SortState
	Comments              []Comment
	ThreadedComments      []ThreadedComment
	Hyperlinks            []Hyperlink
	Charts                []Chart
	RenderHints           map[cell.Coord]RenderHint
	ExternalResolver      formula.ExternalResolver
	ExternalRefResolver   formula.ExternalRefResolver
	ExternalBookCaches    []ExternalBookCache
	PhoneticResolver      formula.PhoneticResolver
	Clock                 func() time.Time
	Relationships         []Relationship
	Joins                 []JoinSpec
	Reports               []ReportSpec
	MaxJoinRows           int
	Tables                []Table
	ColumnFormulas        []ColumnFormula
	ColumnarTables        []*columnar.Table
	Pivots                []PivotTable
	Date1904              bool
	StylesXML             []byte
	StyleFormats          []string
	StyleSpecs            map[uint32]CellStyleSpec
	BaseStyleSpecs        map[uint32]CellStyleSpec
	importedStyles        *importedStyleCache
	NamedStyles           []NamedCellStyle
	NamedStylesModeled    bool
	Theme                 Theme
	Spills                map[cell.Coord]formula.RangeRect
	SpillBlockers         map[cell.Coord]cell.Coord
	ArrayRefs             map[cell.Coord]formula.RangeRect
	ColumnSegments        map[storage.ColumnKey][]*storage.ColumnSegment
	DataTables            map[cell.Coord]DataTable
	Scenarios             []Scenario
	CalcMode              CalcMode
	ReferenceStyle        ReferenceStyle
	Iterative             bool
	IterateCount          int
	IterateDelta          float64
	PrecisionAsDisplayed  bool
	StructureProtected    bool
	StructureHash         PasswordHash
	LockWindows           bool
	LockRevision          bool
	FilePath              string
	Extras                PackageExtras
	In                    *intern.Interner
}

// CellAt implements formula.CellSource.
func (s *Snapshot) CellAt(c cell.Coord) cell.CellValue {
	t := s.Tiles[storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())]
	if t == nil {
		return cell.NewEmpty()
	}
	return t.Get(c.Row(), c.Col())
}

// AggregateFormula implements formula.AggregateFormulaResolver.
func (s *Snapshot) AggregateFormula(c cell.Coord) formula.AggregateSet {
	return s.AggregateFormulas[c]
}

// FormulaText returns the source formula text for a cell, if it has one.
func (s *Snapshot) FormulaText(c cell.Coord) (string, bool) {
	if id, ok := s.Formulas[c]; ok {
		return s.In.Get(id), true
	}
	if id, ok := s.OpaqueFormulas[c]; ok {
		return s.In.Get(id), true
	}
	return "", false
}

// SheetCount implements formula.MetaResolver.
func (s *Snapshot) SheetCount() int { return len(s.Sheets) }

// FileName implements formula.WorkbookInfoResolver for CELL("filename").
func (s *Snapshot) FileName() string { return s.FilePath }

// SheetName implements formula.WorkbookInfoResolver. It returns the display
// name of the sheet, or "" when the index is out of range.
func (s *Snapshot) SheetName(sheet uint16) string {
	if int(sheet) < len(s.Sheets) {
		return s.Sheets[sheet].Name
	}
	return ""
}

// CellFormat implements formula.MetaResolver.
func (s *Snapshot) CellFormat(c cell.Coord) string {
	style := s.effectiveStyle(c)
	return s.formatForStyle(style)
}

// CellInfo implements formula.CellInfoResolver for snapshot evaluation.
func (s *Snapshot) CellInfo(c cell.Coord) formula.CellInfo {
	style := s.effectiveStyle(c)
	spec, _ := s.styleSpec(style)
	pattern := s.formatForStyle(style)
	return formula.CellInfo{
		HAlign:        spec.HAlign,
		Locked:        !spec.Unlocked,
		NegativeColor: format.UsesNegativeColor(pattern),
		Parentheses:   format.UsesParentheses(pattern),
	}
}

// cellInfoLocked implements formula.CellInfoResolver for live evaluation
// while the workbook lock is already held.
func (wb *Workbook) cellInfoLocked(c cell.Coord) formula.CellInfo {
	style := wb.effectiveStyleLocked(c)
	spec, _ := wb.styleSpecLocked(style)
	pattern := wb.formatForStyleLocked(style)
	return formula.CellInfo{
		HAlign:        spec.HAlign,
		Locked:        !spec.Unlocked,
		NegativeColor: format.UsesNegativeColor(pattern),
		Parentheses:   format.UsesParentheses(pattern),
	}
}

// SpillRange implements formula.SpillResolver for the `#` operator.
func (s *Snapshot) SpillRange(c cell.Coord) (formula.RangeRect, bool) {
	if r, ok := s.Spills[c]; ok {
		return r, true
	}
	if r, ok := s.ArrayRefs[c]; ok {
		return r, true
	}
	return formula.RangeRect{}, false
}

// Workbook is a mutable workbook state that publishes immutable snapshots.
type Workbook struct {
	mu                    sync.Mutex
	tiles                 map[storage.TileKey]*storage.Tile
	shared                map[storage.TileKey]bool // tiles referenced by the published snapshot
	tileGen               uint64                   // bumped when a tile map entry is replaced or the map is swapped
	writeTileKey          storage.TileKey          // last writable tile cache (guarded by writeTileGen)
	writeTile             *storage.Tile
	writeTileGen          uint64
	formulas              map[cell.Coord]uint32        // cell -> interned formula text
	opaqueFormulas        map[cell.Coord]uint32        // unsupported formulas preserved verbatim
	richText              map[cell.Coord][]byte        // cell -> raw rich-text run XML
	cellStyles            map[cell.Coord]uint32        // cell -> style index (0 = default)
	colStyles             map[uint16]map[uint32]uint32 // sheet -> column -> default style index
	rowStyles             map[uint16]map[uint32]uint32 // sheet -> row -> default style index
	sheetMeta             map[uint16]SheetMeta         // per-sheet layout metadata
	names                 map[string]*nameEntry        // defined names, keyed by scope+name
	nameProgs             sync.Map                     // nameProgKey -> per-sheet compiled workbook-name programs
	namedFuncs            map[string]NamedFunction     // named-function metadata keyed by uppercase name
	validations           map[uint32]DataValidation
	validationMode        DataValidationMode
	validationIssues      map[cell.Coord][]DataValidationIssue
	conditionalFormats    map[uint32]ConditionalFormat
	protectedRanges       map[uint32]ProtectedRange
	filterViews           map[uint32]FilterView
	autoFilters           map[uint32]AutoFilter
	sortStates            map[sortStateKey]SortState
	comments              map[cell.Coord]Comment
	threadedComments      map[string]ThreadedComment
	hyperlinks            map[cell.Coord]Hyperlink
	charts                map[string]Chart
	renderHints           map[cell.Coord]RenderHint
	externalResolver      formula.ExternalResolver
	externalRefResolver   formula.ExternalRefResolver
	externalBookCaches    map[string]*ExternalBookCache
	phoneticResolver      formula.PhoneticResolver
	actor                 string
	relationships         map[string]Relationship
	joins                 map[string]JoinSpec
	reports               map[string]ReportSpec
	tables                map[string]Table                    // tables, keyed by lowercase name
	columnFormulas        map[uint16]map[uint32]ColumnFormula // worksheet column formula rules
	syncingColumnFormulas bool
	columnarTables        map[string]*columnar.Table // named columnar analytics tables, keyed by lowercase name
	pivots                map[string]PivotTable      // pivot table models, keyed by lowercase name
	stylesXML             []byte                     // imported xl/styles.xml, preserved verbatim
	styleFormats          []string                   // style index -> number-format code
	styleSpecs            map[uint32]CellStyleSpec
	baseStyleSpecs        map[uint32]CellStyleSpec
	importedStyles        *importedStyleCache // parsed imported styles; nil when invalidated
	namedStyles           []NamedCellStyle
	namedStylesModeled    bool
	theme                 Theme // imported workbook theme color scheme
	sheets                []Sheet
	in                    *intern.Interner
	programs              map[progKey]*formula.Program // (formula text, sheet) -> compiled program
	pubFormulas           map[cell.Coord]uint32        // shared snapshot formula map (rebuilt when formulas change)
	pubAggregates         map[cell.Coord]formula.AggregateSet
	pubFormulasValid      bool
	styleMetaKnown        bool
	styleMetaAny          bool
	inputLocale           format.InputLocale
	date1904              bool
	clock                 func() time.Time
	randomSeed            uint64
	randomEntropy         bool
	rngSalt               uint64
	epoch                 uint64
	spills                map[cell.Coord]*spillRecord
	spillBlockers         map[cell.Coord]cell.Coord
	arrayRects            map[cell.Coord]formula.RangeRect // CSE array-formula footprints
	dynArrayAnchors       map[cell.Coord]bool              // dynamic-array anchors (xlsx cm/XLDAPR metadata)
	legacyFormulaOps      bool                             // legacy implicit intersection for plain xlsx formulas
	filterHidden          map[uint16]map[uint32]bool       // rows hidden by an active AutoFilter (current calc wave)
	segments              map[storage.ColumnKey][]*storage.ColumnSegment
	segShared             map[*storage.ColumnSegment]bool
	segDirtyCols          map[storage.ColumnKey]struct{}
	segGen                uint64
	segCacheKey           storage.ColumnKey
	segCacheList          []*storage.ColumnSegment
	segCacheGen           uint64
	segCacheOK            bool
	segWriteKey           storage.ColumnKey
	segWriteSeg           *storage.ColumnSegment
	segWriteGen           uint64
	segWriteOK            bool
	initialValsBuf        []cell.CellValue
	durable               *storage.DurableSlab
	spillSlabHandles      map[storage.Handle]struct{}
	dataTables            map[cell.Coord]DataTable // what-if data tables keyed by corner formula
	scenarios             map[string]Scenario      // named what-if scenario inputs
	iterate               bool
	iterateCount          int
	iterateDelta          float64
	maxCalcPasses         int
	maxJoinRows           int
	workers               int
	dynamicDeps           map[cell.Coord][]formula.RangeRect // cached per-formula dynamic reference targets
	graphDirty            bool
	volatileKnown         bool
	volatileFlag          bool
	staticAdjCache        map[cell.Coord][]cell.Coord
	nodesCache            []cell.Coord
	formulaCols           []colCount
	formulaRangeIdx       *formulaRangeIndex
	staticSchedule        []passTask
	staticMaxSCC          int
	stats                 EngineStats
	dirtyCells            map[cell.Coord]struct{}
	dirtyFormulas         map[cell.Coord]struct{}
	dirtyAll              bool
	depIndex              *depIndex
	closureQueueBuf       []uint32
	calcMode              CalcMode
	calcWatch             map[cell.Coord]struct{} // cells watched during lazy-cycle probing
	calcWatchHits         map[cell.Coord]struct{} // watched cells actually read
	referenceStyle        ReferenceStyle
	batchDepth            int
	precisionAsDisplayed  bool
	structureProtected    bool
	structureHash         PasswordHash
	lockWindows           bool
	lockRevision          bool
	fileName              string
	tablesDirty           bool
	undoLimit             int
	undoGroups            []undoGroup
	snap                  atomic.Pointer[Snapshot]
	snaps                 []weak.Pointer[Snapshot]
	undoEnabled           bool
	undoStack             []EditCommand
	redoStack             []EditCommand
	extras                PackageExtras
}

// spillRecord tracks the rectangle claimed by a dynamic-array formula anchor
// and its promoted durable-slab array handle.
type spillRecord struct {
	rect        formula.RangeRect
	arrayHandle storage.Handle
}

// progKey scopes a compiled formula to the sheet whose context it was parsed
// in, so relative references stay correct when the same text appears on
// multiple sheets.
type progKey struct {
	id    uint32
	sheet uint16
}

// New returns a workbook with a single "Sheet1".
func New() *Workbook {
	wb := NewBlank()
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.sheets = append(wb.sheets, Sheet{ID: 0, Name: "Sheet1"})
	wb.publishLocked()
	return wb
}

// NewBlank returns a workbook with no sheets. Importers use it and then add
// sheets from the file contents.
func NewBlank() *Workbook {
	wb := &Workbook{
		tiles:              make(map[storage.TileKey]*storage.Tile),
		shared:             make(map[storage.TileKey]bool),
		formulas:           make(map[cell.Coord]uint32),
		opaqueFormulas:     make(map[cell.Coord]uint32),
		richText:           make(map[cell.Coord][]byte),
		cellStyles:         make(map[cell.Coord]uint32),
		colStyles:          make(map[uint16]map[uint32]uint32),
		rowStyles:          make(map[uint16]map[uint32]uint32),
		sheetMeta:          make(map[uint16]SheetMeta),
		names:              make(map[string]*nameEntry),
		namedFuncs:         make(map[string]NamedFunction),
		validations:        make(map[uint32]DataValidation),
		validationIssues:   make(map[cell.Coord][]DataValidationIssue),
		conditionalFormats: make(map[uint32]ConditionalFormat),
		protectedRanges:    make(map[uint32]ProtectedRange),
		filterViews:        make(map[uint32]FilterView),
		autoFilters:        make(map[uint32]AutoFilter),
		sortStates:         make(map[sortStateKey]SortState),
		comments:           make(map[cell.Coord]Comment),
		threadedComments:   make(map[string]ThreadedComment),
		hyperlinks:         make(map[cell.Coord]Hyperlink),
		charts:             make(map[string]Chart),
		renderHints:        make(map[cell.Coord]RenderHint),
		externalBookCaches: make(map[string]*ExternalBookCache),
		styleSpecs:         make(map[uint32]CellStyleSpec),
		baseStyleSpecs:     make(map[uint32]CellStyleSpec),
		relationships:      make(map[string]Relationship),
		joins:              make(map[string]JoinSpec),
		reports:            make(map[string]ReportSpec),
		tables:             make(map[string]Table),
		columnFormulas:     make(map[uint16]map[uint32]ColumnFormula),
		columnarTables:     make(map[string]*columnar.Table),
		pivots:             make(map[string]PivotTable),
		spills:             make(map[cell.Coord]*spillRecord),
		spillBlockers:      make(map[cell.Coord]cell.Coord),
		arrayRects:         make(map[cell.Coord]formula.RangeRect),
		dynArrayAnchors:    make(map[cell.Coord]bool),
		segments:           make(map[storage.ColumnKey][]*storage.ColumnSegment),
		segShared:          make(map[*storage.ColumnSegment]bool),
		dataTables:         make(map[cell.Coord]DataTable),
		scenarios:          make(map[string]Scenario),
		iterateCount:       defaultIterateCount,
		iterateDelta:       defaultIterateDelta,
		workers:            defaultWorkers(),
		graphDirty:         true,
		undoEnabled:        true,
		dirtyAll:           true,
		dirtyCells:         make(map[cell.Coord]struct{}),
		dirtyFormulas:      make(map[cell.Coord]struct{}),
		dynamicDeps:        make(map[cell.Coord][]formula.RangeRect),
		in:                 intern.New(),
		durable:            storage.NewDurableSlab(),
		programs:           make(map[progKey]*formula.Program),
		inputLocale:        format.InputEN,
		clock:              time.Now,
	}
	wb.publishLocked()
	return wb
}

// SetFileName sets the workbook file path reported by CELL("filename"). Editing
// the name marks formulas dirty so the next calculation refreshes CELL results.
func (wb *Workbook) SetFileName(path string) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if wb.fileName == path {
		return
	}
	wb.fileName = path
	wb.markAllDirtyLocked()
	wb.publishLocked()
}

// FileName returns the workbook file path reported by CELL("filename").
func (wb *Workbook) FileName() string {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.fileName
}

// SheetName returns the display name of the sheet, or "" when the index is out
// of range.
func (wb *Workbook) SheetName(sheet uint16) string {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) < len(wb.sheets) {
		return wb.sheets[sheet].Name
	}
	return ""
}

// SetInputLocale configures the localized number parsing (VALUE, NUMBERVALUE),
// locale-aware case conversion (UPPER/LOWER), and SetLocalizedFormula
// translation for subsequent operations.
func (wb *Workbook) SetInputLocale(loc format.InputLocale) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	pre := wb.beginFullEditLocked()
	wb.inputLocale = loc
	wb.markAllDirtyLocked()
	wb.commitFullEditLocked("SetInputLocale", pre)
}

// SetMaxCalcPasses sets the per-wave dynamic convergence pass budget. Zero
// restores the automatic budget max(8, 2*len(formulaCells)+4).
func (wb *Workbook) SetMaxCalcPasses(limit int) {
	if limit < 0 {
		limit = 0
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if wb.maxCalcPasses == limit {
		return
	}
	pre := wb.beginFullEditLocked()
	wb.maxCalcPasses = limit
	wb.publishLocked()
	wb.commitFullEditLocked("SetMaxCalcPasses", pre)
}

// MaxCalcPasses returns the configured dynamic convergence pass budget, or 0
// when the automatic budget is active.
func (wb *Workbook) MaxCalcPasses() int {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.maxCalcPasses
}

// SetIterative enables or disables iterative circular-reference calculation.
// maxIterations defaults to 100 and maxChange (the convergence delta) defaults
// to 0.001 when non-positive.
func (wb *Workbook) SetIterative(enabled bool, maxIterations int, maxChange float64) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	pre := wb.beginFullEditLocked()
	wb.iterate = enabled
	if maxIterations > 0 {
		wb.iterateCount = maxIterations
	} else {
		wb.iterateCount = defaultIterateCount
	}
	if maxChange > 0 {
		wb.iterateDelta = maxChange
	} else {
		wb.iterateDelta = defaultIterateDelta
	}
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetIterative", pre)
}

// Iterative reports the active iterative-calculation settings.
func (wb *Workbook) Iterative() (enabled bool, maxIterations int, maxChange float64) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.iterate, wb.iterateCount, wb.iterateDelta
}

// SetWorkers configures the maximum worker goroutines used by multi-threaded
// layer evaluation. Non-positive values restore GOMAXPROCS(0).
func (wb *Workbook) SetWorkers(n int) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if n <= 0 {
		wb.workers = defaultWorkers()
		return
	}
	wb.workers = n
}

// Workers reports the configured MTC worker count.
func (wb *Workbook) Workers() int {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.workers
}

// SetClock injects a deterministic clock for TODAY and NOW.
func (wb *Workbook) SetClock(clock func() time.Time) {
	if clock == nil {
		return
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.clock = clock
	wb.markAllDirtyLocked()
}

// SetSeed configures the deterministic PRNG seed used by RAND/RANDBETWEEN.
// Each Calculate increments the wave epoch, giving reproducible refresh per
// wave for a fixed seed and anchor coordinate.
func (wb *Workbook) SetSeed(seed uint64) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.randomSeed = seed
	wb.markAllDirtyLocked()
}

// Epoch reports the current recalculation wave number.
func (wb *Workbook) Epoch() uint64 {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.epoch
}

// SetRandomEntropy enables or disables mixing OS entropy into each
// recalculation wave for RAND, RANDBETWEEN, and RANDARRAY. Disabled (the
// default) keeps deterministic streams seeded only from (seed, epoch, anchor);
// enabled makes each wave's volatile random values unpredictable while
// preserving per-anchor variance and within-wave stability.
func (wb *Workbook) SetRandomEntropy(enabled bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.randomEntropy = enabled
	if !enabled {
		wb.rngSalt = 0
	}
	wb.markAllDirtyLocked()
}

// RandomEntropy reports whether OS entropy is mixed into random waves.
func (wb *Workbook) RandomEntropy() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.randomEntropy
}

func randomEntropyUint64() uint64 {
	var b [8]byte
	if _, err := cryptorand.Read(b[:]); err == nil {
		return binary.LittleEndian.Uint64(b[:])
	}
	return uint64(time.Now().UnixNano())
}

// SetDate1904 selects the legacy 1904 date system for date functions and
// formatting. Cell values are stored in the workbook's own serial epoch.
func (wb *Workbook) SetDate1904(on bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	pre := wb.beginFullEditLocked()
	wb.date1904 = on
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetDate1904", pre)
}

// Date1904 reports whether the workbook uses the 1904 date system.
func (wb *Workbook) Date1904() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.date1904
}

// dateSystemLocked returns the workbook's date epoch.
func (wb *Workbook) dateSystemLocked() cell.DateSystem {
	if wb.date1904 {
		return cell.Date1904
	}
	return cell.Date1900
}

// Intern returns the stable string ID for s, or 0 if the interner ceiling is
// exceeded when allocating a new string.
func (wb *Workbook) Intern(s string) uint32 {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	id, _ := wb.in.TryIntern(s)
	return id
}

// String resolves an interned string ID.
func (wb *Workbook) String(id uint32) string {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.in.Get(id)
}

// AddSheet appends a sheet with a case-insensitively unique name. The name is
// stored verbatim: Excel preserves leading and trailing spaces in sheet names
// loaded from files (for example "HR ").
func (wb *Workbook) AddSheet(name string) (uint16, error) {
	if strings.TrimSpace(name) == "" {
		return 0, fmt.Errorf("engine: sheet name must not be empty")
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if wb.structureProtected {
		return 0, ErrWorkbookProtected
	}
	for _, s := range wb.sheets {
		if strings.EqualFold(s.Name, name) {
			return 0, fmt.Errorf("engine: sheet %q already exists", name)
		}
	}
	if len(wb.sheets) >= cell.MaxSheets {
		return 0, fmt.Errorf("engine: too many sheets")
	}
	pre := wb.beginFullEditLocked()
	id := uint16(len(wb.sheets))
	wb.sheets = append(wb.sheets, Sheet{ID: id, Name: name})
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("AddSheet", pre)
	return id, nil
}

// Sheets returns a copy of the sheet list.
func (wb *Workbook) Sheets() []Sheet {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return append([]Sheet(nil), wb.sheets...)
}

// SetValue stores a value in a cell, clearing any formula there. Writing to an
// active spill ghost cell is rejected with ErrSpillProtected; writing to a
// spill anchor clears the previous spill footprint.
func (wb *Workbook) SetValue(c cell.Coord, v cell.CellValue) error {
	cell.AssertStoredValid(v)
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkCellEditableLocked(c); err != nil {
		return err
	}
	c = wb.mergeAnchorLocked(c)
	if wb.isGhostLocked(c) {
		return ErrSpillProtected
	}
	issues, verr := wb.validationIssuesForWriteLocked(c, v)
	if verr != nil {
		return verr
	}
	full, preFull, pre := wb.beginFormulaAwareEditLocked(c.Sheet(), c)
	wb.setValueLocked(c, v)
	wb.applyValidationIssuesLocked(c, issues)
	wb.commitFormulaAwareEditLocked("SetValue", full, preFull, []cell.Coord{c}, pre)
	return nil
}

// setValueLocked stores v at c, clearing formulas and spill/CSE footprints.
func (wb *Workbook) setValueLocked(c cell.Coord, v cell.CellValue) {
	cell.AssertStoredValid(v)
	v = wb.applyPrecisionLocked(c, v)
	_, hadFormula := wb.formulas[c]
	_, hadOpaque := wb.opaqueFormulas[c]
	_, hadSpill := wb.spills[c]
	_, hadArray := wb.arrayRects[c]
	// Rewriting an identical constant value does not change any precedent, so
	// readers stay clean; formula/footprint removal still dirties dependents.
	if hadFormula || hadOpaque || hadSpill || hadArray || wb.cellLocked(c) != v {
		wb.markCellDirtyLocked(c)
	}
	if hadSpill {
		wb.markAllDirtyLocked()
		wb.clearSpillLocked(c)
	}
	if hadArray {
		wb.markAllDirtyLocked()
		wb.clearArrayRectsLocked(c)
	}
	if hadFormula {
		delete(wb.formulas, c)
		wb.invalidatePublishedFormulasLocked()
		delete(wb.dynamicDeps, c)
		wb.invalidateGraphLocked()
	}
	delete(wb.opaqueFormulas, c)
	delete(wb.richText, c)
	wb.tileForWrite(c).Set(c.Row(), c.Col(), v)
	wb.syncSegmentCellLocked(c, v)
}

// invalidateGraphLocked marks cached formula precedents stale.
func (wb *Workbook) invalidateGraphLocked() {
	wb.graphDirty = true
	wb.volatileKnown = false
	wb.staticAdjCache = nil
	wb.nodesCache = nil
	wb.formulaCols = nil
	wb.formulaRangeIdx = nil
	wb.staticSchedule = nil
	wb.staticMaxSCC = 0
	wb.depIndex = nil
	wb.nameProgs.Clear()
	wb.invalidatePublishedFormulasLocked()
	wb.styleMetaKnown = false
}

// invalidatePublishedFormulasLocked drops the shared published formula map so
// the next publish rebuilds it from wb.formulas.
func (wb *Workbook) invalidatePublishedFormulasLocked() {
	wb.pubFormulasValid = false
	wb.pubFormulas = nil
	wb.pubAggregates = nil
}

// markStyleDirtyLocked marks formula cells dirty after a formatting change.
// Only CELL() reads style metadata, so workbooks without CELL programs keep
// their cached results instead of recalculating on every style edit.
func (wb *Workbook) markStyleDirtyLocked() {
	if wb.hasStyleMetaFormulaLocked() {
		wb.markAllDirtyLocked()
	}
}

// hasStyleMetaFormulaLocked reports whether any compiled cell formula or
// defined name calls CELL (including inside LAMBDA bodies). The result is
// cached until the formula graph changes.
func (wb *Workbook) hasStyleMetaFormulaLocked() bool {
	if !wb.styleMetaKnown {
		found := false
		for _, p := range wb.programs {
			if p != nil && p.StyleMeta {
				found = true
				break
			}
		}
		wb.styleMetaKnown = true
		wb.styleMetaAny = found
	}
	if wb.styleMetaAny {
		return true
	}
	// Name programs are few and may compile lazily, so check them each time.
	for _, e := range wb.names {
		if e != nil && e.prog != nil && e.prog.StyleMeta {
			return true
		}
	}
	found := false
	wb.nameProgs.Range(func(_, v interface{}) bool {
		if p, ok := v.(*formula.Program); ok && p != nil && p.StyleMeta {
			found = true
			return false
		}
		return true
	})
	return found
}

// SetFormula stores a canonical en-US formula in a cell. It is parsed and
// compiled eagerly so syntax and built-in arity errors surface at edit time;
// calls to names not defined yet are deferred to calculation time (#NAME? until
// a matching defined name or named function exists). The value is cleared until
// the next Calculate. Re-setting the anchor of a legacy CSE array formula via
// SetFormula removes its fixed footprint and opts into dynamic-array semantics.
func (wb *Workbook) SetFormula(c cell.Coord, text string) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkCellEditableLocked(c); err != nil {
		return err
	}
	c = wb.mergeAnchorLocked(c)
	if wb.isGhostLocked(c) {
		return ErrSpillProtected
	}
	var issues []DataValidationIssue
	if candidate, ok := wb.validationFormulaCandidateLocked(text, c.Sheet(), c); ok {
		var verr error
		issues, verr = wb.validationIssuesForWriteLocked(c, candidate)
		if verr != nil {
			return verr
		}
	}
	full, preFull, pre := wb.beginFormulaAwareEditLocked(c.Sheet(), c)
	if err := wb.setFormulaLocked(c, text); err != nil {
		if full && preFull != nil {
			wb.restoreStateLocked(preFull)
		}
		return err
	}
	wb.applyValidationIssuesLocked(c, issues)
	wb.commitFormulaAwareEditLocked("SetFormula", full, preFull, []cell.Coord{c}, pre)
	return nil
}

// SetLocalizedFormula translates text from the workbook's current input locale
// into canonical en-US and stores the resulting formula in a cell.
func (wb *Workbook) SetLocalizedFormula(c cell.Coord, text string) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkCellEditableLocked(c); err != nil {
		return err
	}
	c = wb.mergeAnchorLocked(c)
	if wb.isGhostLocked(c) {
		return ErrSpillProtected
	}
	canonical, err := formula.TranslateLocalized(text, wb.inputLocale)
	if err != nil {
		return err
	}
	var issues []DataValidationIssue
	if candidate, ok := wb.validationFormulaCandidateLocked(canonical, c.Sheet(), c); ok {
		var verr error
		issues, verr = wb.validationIssuesForWriteLocked(c, candidate)
		if verr != nil {
			return verr
		}
	}
	full, preFull, pre := wb.beginFormulaAwareEditLocked(c.Sheet(), c)
	if err := wb.setFormulaLocked(c, canonical); err != nil {
		if full && preFull != nil {
			wb.restoreStateLocked(preFull)
		}
		return err
	}
	wb.applyValidationIssuesLocked(c, issues)
	wb.commitFormulaAwareEditLocked("SetLocalizedFormula", full, preFull, []cell.Coord{c}, pre)
	return nil
}

// aggregateFormulaLocked reports which SUBTOTAL/AGGREGATE calls appear in a
// formula cell's compiled program, for nested-aggregate cell filtering. It is
// a pure map read so parallel evaluation workers can call it safely.
func (wb *Workbook) aggregateFormulaLocked(c cell.Coord) formula.AggregateSet {
	id, ok := wb.formulas[c]
	if !ok {
		return formula.AggregateNone
	}
	if p := wb.programs[progKey{id: id, sheet: c.Sheet()}]; p != nil {
		return p.Aggregates
	}
	return formula.AggregateNone
}

// ensureProgramLocked compiles and caches a formula program when a restored
// formula ID has no cached program (for example after an older full-state undo
// replaced the program cache and a redo restored the formula cell).
func (wb *Workbook) ensureProgramLocked(c cell.Coord, id uint32) {
	key := progKey{id: id, sheet: c.Sheet()}
	if wb.programs[key] != nil {
		return
	}
	text := wb.in.Get(id)
	if text == "" {
		return
	}
	node, err := formula.ParseWithSheets(text, c.Sheet(), wb.sheetResolverLocked())
	if err != nil {
		return
	}
	prog, err := compileDeferredFormula(node)
	if err != nil {
		return
	}
	wb.programs[key] = prog
}

func (wb *Workbook) setFormulaLocked(c cell.Coord, text string) error {
	expanded, err := formula.ExpandColumnRefs(text, c.Sheet(), c.Row(), c.Col(), wb.sheetResolverLocked())
	if err != nil {
		return err
	}
	text = expanded
	node, err := formula.ParseWithSheets(text, c.Sheet(), wb.sheetResolverLocked())
	if err != nil {
		return err
	}
	prog, err := compileDeferredFormula(node)
	if err != nil {
		return err
	}
	id, ok := wb.in.TryIntern(text)
	if !ok {
		return fmt.Errorf("engine: string interner ceiling exceeded")
	}
	if _, ok := wb.spills[c]; ok {
		wb.markAllDirtyLocked()
		wb.clearSpillLocked(c)
	}
	if _, ok := wb.arrayRects[c]; ok {
		wb.markAllDirtyLocked()
		wb.clearArrayRectsLocked(c)
	}
	wb.programs[progKey{id: id, sheet: c.Sheet()}] = prog
	wb.formulas[c] = id
	wb.invalidatePublishedFormulasLocked()
	delete(wb.dynamicDeps, c)
	delete(wb.opaqueFormulas, c)
	delete(wb.richText, c)
	wb.markFormulaDirtyLocked(c)
	wb.invalidateGraphLocked()
	wb.tileForWrite(c).Set(c.Row(), c.Col(), cell.NewEmpty())
	wb.syncSegmentCellLocked(c, cell.NewEmpty())
	return nil
}

// SetOpaqueFormula stores a formula the engine cannot compile along with its
// cached value. Opaque formulas are not recalculated; they are reported by
// FormulaText/FORMULATEXT/ISFORMULA and round-trip through .xlsx and .calcbin.
func (wb *Workbook) SetOpaqueFormula(c cell.Coord, text string, cached cell.CellValue) error {
	cell.AssertStoredValid(cached)
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkCellEditableLocked(c); err != nil {
		return err
	}
	c = wb.mergeAnchorLocked(c)
	if wb.isGhostLocked(c) {
		return ErrSpillProtected
	}
	issues, verr := wb.validationIssuesForWriteLocked(c, cached)
	if verr != nil {
		return verr
	}
	full, preFull, pre := wb.beginFormulaAwareEditLocked(c.Sheet(), c)
	if err := wb.setOpaqueFormulaLocked(c, text, cached); err != nil {
		if full && preFull != nil {
			wb.restoreStateLocked(preFull)
		}
		return err
	}
	wb.applyValidationIssuesLocked(c, issues)
	wb.commitFormulaAwareEditLocked("SetOpaqueFormula", full, preFull, []cell.Coord{c}, pre)
	return nil
}

func (wb *Workbook) setOpaqueFormulaLocked(c cell.Coord, text string, cached cell.CellValue) error {
	if _, ok := wb.spills[c]; ok {
		wb.markAllDirtyLocked()
		wb.clearSpillLocked(c)
	}
	if _, ok := wb.arrayRects[c]; ok {
		wb.markAllDirtyLocked()
		wb.clearArrayRectsLocked(c)
	}
	id, ok := wb.in.TryIntern(text)
	if !ok {
		return fmt.Errorf("engine: string interner ceiling exceeded")
	}
	if _, had := wb.formulas[c]; had {
		delete(wb.formulas, c)
		wb.invalidatePublishedFormulasLocked()
		delete(wb.dynamicDeps, c)
		wb.invalidateGraphLocked()
	}
	delete(wb.richText, c)
	wb.opaqueFormulas[c] = id
	wb.markCellDirtyLocked(c)
	cached = wb.applyPrecisionLocked(c, normalizeStored(cached))
	wb.tileForWrite(c).Set(c.Row(), c.Col(), cached)
	wb.syncSegmentCellLocked(c, cached)
	return nil
}

// SetCellRichText stores the raw rich-text run XML (the inner content of an
// OOXML <si> or <is> element) for a string cell. Overwriting the cell clears
// it. An empty raw value removes the metadata.
func (wb *Workbook) SetCellRichText(c cell.Coord, raw []byte) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkCellEditableLocked(c); err != nil {
		return err
	}
	c = wb.mergeAnchorLocked(c)
	pre := wb.beginCellEditLocked(c)
	if len(raw) == 0 {
		delete(wb.richText, c)
	} else {
		wb.richText[c] = append([]byte(nil), raw...)
	}
	wb.commitCellEditLocked("SetCellRichText", []cell.Coord{c}, pre)
	return nil
}

// CellRichText returns the preserved rich-text run XML for a cell, if any.
func (wb *Workbook) CellRichText(c cell.Coord) []byte {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	raw := wb.richText[c]
	if len(raw) == 0 {
		return nil
	}
	return append([]byte(nil), raw...)
}

// compileDeferredFormula compiles an engine formula while allowing calls to
// names that are not defined yet. Such calls lower to OpLoadName followed by
// OpCallClosure and resolve at calculation time, producing #NAME? if the name
// is still undefined; defining a lambda-valued name later therefore does not
// require re-setting existing formulas.
func compileDeferredFormula(node formula.Node) (*formula.Program, error) {
	return formula.CompileWithNames(node, func(string) bool { return true })
}

// SetLegacyFormulaOps enables legacy Excel implicit intersection for range
// operands in plain formulas. xlsx import enables it for workbooks authored for
// pre-dynamic-array Excel; CSE and dynamic-array formulas are exempt.
func (wb *Workbook) SetLegacyFormulaOps(enabled bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.legacyFormulaOps = enabled
}

// MarkDynamicArrayAnchor records that the formula at c is a dynamic-array
// formula (xlsx cell metadata cm -> XLDAPR fDynamic). Dynamic-array formulas
// evaluate in array mode and never implicit-intersect, like CSE array formulas.
func (wb *Workbook) MarkDynamicArrayAnchor(c cell.Coord) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.dynArrayAnchors[c] = true
}

// legacyOpsFor reports whether the formula anchored at c evaluates with legacy
// implicit intersection (plain formulas in legacy-mode workbooks). CSE array
// formulas and dynamic-array formulas are exempt.
func (wb *Workbook) legacyOpsFor(c cell.Coord) bool {
	if !wb.legacyFormulaOps {
		return false
	}
	if wb.dynArrayAnchors[c] {
		return false
	}
	_, cse := wb.arrayRects[c]
	return !cse
}

// SetArrayFormula stores a legacy CSE array formula anchored at c whose fixed
// footprint is rows x cols (including the anchor). CSE formulas never spill:
// their array result distributes into the footprint, with unfilled cells set
// to #N/A. Calling SetFormula on the anchor later promotes it to a dynamic
// array formula. A =TABLE(...) text instead installs data-table metadata over
// the footprint; the marker text is not stored as a cell formula, and body
// cells are cached values recomputed on calculation with no FormulaText entry.
func (wb *Workbook) SetArrayFormula(c cell.Coord, text string, rows, cols int) error {
	if rows < 1 || cols < 1 {
		return fmt.Errorf("engine: array formula dimensions must be positive")
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkCellEditableLocked(c); err != nil {
		return err
	}
	c = wb.mergeAnchorLocked(c)
	if wb.isGhostLocked(c) {
		return ErrSpillProtected
	}
	r2 := int64(c.Row()) + int64(rows) - 1
	c2 := int64(c.Col()) + int64(cols) - 1
	if r2 >= int64(cell.MaxRows) || c2 >= int64(cell.MaxCols) {
		return fmt.Errorf("engine: array formula footprint out of bounds")
	}
	rowInput, colInput, isTable, err := parseTableFormula(text, c.Sheet(), wb.sheetResolverLocked())
	if err != nil {
		return err
	}
	if isTable {
		if c.Row() < 1 || c.Col() < 1 {
			return fmt.Errorf("engine: data table needs space for its formula and margins")
		}
		formulaCoord := c
		switch {
		case rowInput != nil && colInput != nil:
			formulaCoord = cell.MakeCoord(c.Sheet(), c.Row()-1, c.Col()-1)
		case rowInput != nil:
			formulaCoord = cell.MakeCoord(c.Sheet(), c.Row(), c.Col()-1)
		default:
			formulaCoord = cell.MakeCoord(c.Sheet(), c.Row()-1, c.Col())
		}
		dt := DataTable{
			Formula: formulaCoord,
			R1:      c.Row(), C1: c.Col(),
			R2: uint32(r2), C2: uint32(c2),
		}
		if rowInput != nil {
			dt.HasRowInput, dt.RowInput = true, *rowInput
		}
		if colInput != nil {
			dt.HasColInput, dt.ColInput = true, *colInput
		}
		if err := wb.validateDataTableLocked(dt); err != nil {
			return err
		}
		pre := wb.beginFullEditLocked()
		if err := wb.setDataTableLocked(dt); err != nil {
			if pre != nil {
				wb.restoreStateLocked(pre)
			}
			return err
		}
		wb.commitFullEditLocked("SetArrayFormula", pre)
		return nil
	}
	full, preFull, pre := wb.beginFormulaAwareEditLocked(c.Sheet(), c)
	if err := wb.setFormulaLocked(c, text); err != nil {
		if full && preFull != nil {
			wb.restoreStateLocked(preFull)
		}
		return err
	}
	wb.arrayRects[c] = formula.RangeRect{
		Sheet: c.Sheet(),
		R1:    c.Row(), C1: c.Col(),
		R2: uint32(r2), C2: uint32(c2),
	}
	wb.markAllDirtyLocked()
	wb.commitFormulaAwareEditLocked("SetArrayFormula", full, preFull, []cell.Coord{c}, pre)
	return nil
}

// Clear removes any value and formula from a cell.
func (wb *Workbook) Clear(c cell.Coord) error {
	return wb.SetValue(c, cell.NewEmpty())
}

// Get returns the live value of a cell. In automatic calculation modes, a
// pending dirty recalculation runs first.
func (wb *Workbook) Get(c cell.Coord) cell.CellValue {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.maybeAutoCalcLocked()
	return wb.cellLocked(c)
}

// FormulaText returns the source formula text for a cell, if any.
func (wb *Workbook) FormulaText(c cell.Coord) (string, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if id, ok := wb.formulas[c]; ok {
		return wb.in.Get(id), true
	}
	if id, ok := wb.opaqueFormulas[c]; ok {
		return wb.in.Get(id), true
	}
	return "", false
}

// PublishSnapshot refreshes and returns the immutable snapshot. In automatic
// calculation modes, a pending dirty recalculation runs first.
func (wb *Workbook) PublishSnapshot() *Snapshot {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.maybeAutoCalcLocked()
	return wb.publishLocked()
}

func (wb *Workbook) publishLocked() *Snapshot {
	wb.writeTile = nil
	tiles := make(map[storage.TileKey]*storage.Tile, len(wb.tiles))
	for k, t := range wb.tiles {
		tiles[k] = t
		wb.shared[k] = true
	}
	formulas := wb.pubFormulas
	var aggregates map[cell.Coord]formula.AggregateSet
	if wb.pubFormulasValid {
		aggregates = wb.pubAggregates
	} else {
		formulas = make(map[cell.Coord]uint32, len(wb.formulas))
		styleMeta := false
		for k, v := range wb.formulas {
			formulas[k] = v
			key := progKey{id: v, sheet: k.Sheet()}
			p := wb.programs[key]
			if p == nil {
				wb.ensureProgramLocked(k, v)
				p = wb.programs[key]
			}
			if p != nil {
				if p.StyleMeta {
					styleMeta = true
				}
				if p.Aggregates != formula.AggregateNone {
					if aggregates == nil {
						aggregates = make(map[cell.Coord]formula.AggregateSet)
					}
					aggregates[k] = p.Aggregates
				}
			}
		}
		wb.pubFormulas = formulas
		wb.pubAggregates = aggregates
		wb.pubFormulasValid = true
		wb.styleMetaKnown = true
		wb.styleMetaAny = styleMeta
	}
	opaque := make(map[cell.Coord]uint32, len(wb.opaqueFormulas))
	for k, v := range wb.opaqueFormulas {
		opaque[k] = v
	}
	rich := make(map[cell.Coord][]byte, len(wb.richText))
	for k, v := range wb.richText {
		rich[k] = append([]byte(nil), v...)
	}
	cellStyles := make(map[cell.Coord]uint32, len(wb.cellStyles))
	for k, v := range wb.cellStyles {
		cellStyles[k] = v
	}
	sheetMeta := make(map[uint16]SheetMeta, len(wb.sheetMeta))
	for k, v := range wb.sheetMeta {
		sheetMeta[k] = v.clone()
	}
	spills := make(map[cell.Coord]formula.RangeRect, len(wb.spills))
	for k, rec := range wb.spills {
		spills[k] = rec.rect
	}
	blockers := make(map[cell.Coord]cell.Coord, len(wb.spillBlockers))
	for k, v := range wb.spillBlockers {
		blockers[k] = v
	}
	arrayRefs := make(map[cell.Coord]formula.RangeRect, len(wb.arrayRects)+len(spills))
	for k, r := range wb.arrayRects {
		arrayRefs[k] = r
	}
	for k, r := range spills {
		if _, ok := arrayRefs[k]; !ok {
			arrayRefs[k] = r
		}
	}
	dataTables := make(map[cell.Coord]DataTable, len(wb.dataTables))
	for k, v := range wb.dataTables {
		dataTables[k] = v
	}
	var segments map[storage.ColumnKey][]*storage.ColumnSegment
	if len(wb.segments) > 0 {
		segments = make(map[storage.ColumnKey][]*storage.ColumnSegment, len(wb.segments))
		for k, list := range wb.segments {
			cp := append([]*storage.ColumnSegment(nil), list...)
			segments[k] = cp
			for _, seg := range cp {
				wb.segShared[seg] = true
			}
		}
	}
	s := &Snapshot{
		Tiles:                 tiles,
		Formulas:              formulas,
		OpaqueFormulas:        opaque,
		AggregateFormulas:     aggregates,
		RichText:              rich,
		CellStyles:            cellStyles,
		ColStyles:             cloneSheetStyleMap(wb.colStyles),
		RowStyles:             cloneSheetStyleMap(wb.rowStyles),
		SheetMeta:             sheetMeta,
		Sheets:                append([]Sheet(nil), wb.sheets...),
		Names:                 wb.namesListLocked(),
		NameVariants:          wb.nameVariantsListLocked(),
		NamedFunctions:        wb.namedFunctionsListLocked(),
		DataValidations:       wb.dataValidationsListLocked(),
		DataValidationMode:    wb.validationMode,
		ValidationAnnotations: wb.validationAnnotationsCopyLocked(),
		ConditionalFormats:    wb.conditionalFormatsListLocked(),
		ProtectedRanges:       wb.protectedRangesListLocked(),
		FilterViews:           wb.filterViewsListLocked(),
		AutoFilters:           wb.autoFiltersListLocked(),
		SortStates:            wb.sortStatesListLocked(),
		Comments:              wb.commentsListLocked(),
		ThreadedComments:      wb.threadedCommentsListLocked(),
		Hyperlinks:            wb.hyperlinksListLocked(),
		Charts:                wb.chartsListLocked(),
		RenderHints:           wb.renderHintsCopyLocked(),
		ExternalResolver:      wb.externalResolver,
		ExternalRefResolver:   wb.externalRefResolver,
		ExternalBookCaches:    wb.externalBookCachesListLocked(),
		PhoneticResolver:      wb.phoneticResolver,
		Clock:                 wb.clock,
		Relationships:         wb.relationshipsListLocked(),
		Joins:                 wb.joinsListLocked(),
		Reports:               wb.reportsListLocked(),
		MaxJoinRows:           wb.joinRowLimitLocked(),
		Tables:                wb.tablesListLocked(),
		ColumnFormulas:        wb.columnFormulasListLocked(),
		ColumnarTables:        wb.columnarTablesListLocked(),
		Pivots:                wb.pivotsListLocked(),
		Date1904:              wb.date1904,
		StylesXML:             wb.stylesXML,
		StyleFormats:          append([]string(nil), wb.styleFormats...),
		StyleSpecs:            cloneStyleSpecs(wb.styleSpecs),
		BaseStyleSpecs:        cloneStyleSpecs(wb.baseStyleSpecs),
		importedStyles:        wb.importedStylesLocked(),
		NamedStyles:           wb.namedCellStylesLocked(),
		NamedStylesModeled:    wb.namedStylesModeled,
		Theme:                 wb.theme,
		Spills:                spills,
		SpillBlockers:         blockers,
		ArrayRefs:             arrayRefs,
		ColumnSegments:        segments,
		DataTables:            dataTables,
		Scenarios:             wb.scenariosListLocked(),
		CalcMode:              wb.calcMode,
		ReferenceStyle:        wb.referenceStyle,
		Iterative:             wb.iterate,
		IterateCount:          wb.iterateCount,
		IterateDelta:          wb.iterateDelta,
		PrecisionAsDisplayed:  wb.precisionAsDisplayed,
		StructureProtected:    wb.structureProtected,
		StructureHash:         wb.structureHash,
		LockWindows:           wb.lockWindows,
		LockRevision:          wb.lockRevision,
		FilePath:              wb.fileName,
		Extras:                wb.extras.clone(),
		In:                    wb.in,
	}
	wb.snaps = append(wb.snaps, weak.Make(s))
	wb.snap.Store(s)
	return s
}

func (wb *Workbook) compactSnapsLocked() {
	live := wb.snaps[:0]
	for _, wp := range wb.snaps {
		if wp.Value() != nil {
			live = append(live, wp)
		}
	}
	for i := len(live); i < len(wb.snaps); i++ {
		wb.snaps[i] = weak.Pointer[Snapshot]{}
	}
	wb.snaps = live
}

// sheetIDLocked resolves a sheet name case-insensitively. INDIRECT uses it.
func (wb *Workbook) sheetIDLocked(name string) (uint16, bool) {
	for _, s := range wb.sheets {
		if strings.EqualFold(s.Name, name) {
			return s.ID, true
		}
	}
	return 0, false
}

func (wb *Workbook) cellLocked(c cell.Coord) cell.CellValue {
	t := wb.tiles[storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())]
	if t == nil {
		return cell.NewEmpty()
	}
	return t.Get(c.Row(), c.Col())
}

// tileForWrite returns a tile that is safe to mutate: if the tile is shared
// with a published snapshot, it is cloned first (copy-on-write). The last
// writable tile is cached because writes cluster within one tile.
func (wb *Workbook) tileForWrite(c cell.Coord) *storage.Tile {
	key := storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())
	if wb.writeTile != nil && wb.writeTileKey == key && wb.writeTileGen == wb.tileGen {
		return wb.writeTile
	}
	t := wb.tiles[key]
	if t == nil {
		t = &storage.Tile{}
		wb.tiles[key] = t
		wb.tileGen++
	} else if wb.shared[key] {
		clone := *t
		wb.tiles[key] = &clone
		delete(wb.shared, key)
		t = &clone
		wb.tileGen++
	}
	wb.writeTileKey = key
	wb.writeTile = t
	wb.writeTileGen = wb.tileGen
	return t
}

// replaceTilesLocked swaps the tile map and invalidates tile caches.
func (wb *Workbook) replaceTilesLocked(m map[storage.TileKey]*storage.Tile) {
	wb.tiles = m
	wb.tileGen++
	wb.writeTile = nil
}

// sortedFormulaCells returns formula cells in deterministic order.
func (wb *Workbook) sortedFormulaCells() []cell.Coord {
	out := make([]cell.Coord, 0, len(wb.formulas))
	for c := range wb.formulas {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
