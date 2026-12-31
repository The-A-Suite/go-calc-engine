package engine

import (
	"context"
	"sort"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/columnar"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// EditCommand is one undoable mutation on the workbook history stack. PrePins
// and PostPins list the spill/CSE array anchors whose derived state must remain
// intact across undo and redo.
type EditCommand struct {
	Name     string
	PrePins  []cell.Coord
	PostPins []cell.Coord
	// PreSlabPins and PostSlabPins pin durable-slab handles (e.g. committed
	// spill ArrayMatrices) captured in the pre/post state so reclamation only
	// frees handles no active undo/redo command references.
	PreSlabPins  []storage.Handle
	PostSlabPins []storage.Handle

	applyPre  func()
	applyPost func()

	// preState/postState and preDelta/postDelta retain underlying snapshots
	// so interner sweeping can pin strings reachable from undo/redo history.
	preState  *wbState
	postState *wbState
	preDelta  *cellDelta
	postDelta *cellDelta
}

type undoGroup struct {
	name string
	pre  *wbState
}

// wbState is a full copy-on-write snapshot of mutable workbook state used by
// structural edits, goal seek, and transactional actions.
type wbState struct {
	tiles                map[storage.TileKey]*storage.Tile
	formulas             map[cell.Coord]uint32
	opaqueFormulas       map[cell.Coord]uint32
	richText             map[cell.Coord][]byte
	cellStyles           map[cell.Coord]uint32
	colStyles            map[uint16]map[uint32]uint32
	rowStyles            map[uint16]map[uint32]uint32
	sheetMeta            map[uint16]SheetMeta
	names                map[string]*nameEntry
	namedFuncs           map[string]NamedFunction
	validations          map[uint32]DataValidation
	validationMode       DataValidationMode
	validationIssues     map[cell.Coord][]DataValidationIssue
	conditionalFormats   map[uint32]ConditionalFormat
	protectedRanges      map[uint32]ProtectedRange
	filterViews          map[uint32]FilterView
	autoFilters          map[uint32]AutoFilter
	sortStates           map[sortStateKey]SortState
	comments             map[cell.Coord]Comment
	threadedComments     map[string]ThreadedComment
	hyperlinks           map[cell.Coord]Hyperlink
	charts               map[string]Chart
	renderHints          map[cell.Coord]RenderHint
	externalBookCaches   map[string]*ExternalBookCache
	relationships        map[string]Relationship
	joins                map[string]JoinSpec
	reports              map[string]ReportSpec
	tables               map[string]Table
	columnFormulas       map[uint16]map[uint32]ColumnFormula
	columnarTables       map[string]*columnar.Table
	pivots               map[string]PivotTable
	stylesXML            []byte
	styleFormats         []string
	styleSpecs           map[uint32]CellStyleSpec
	baseStyleSpecs       map[uint32]CellStyleSpec
	namedStyles          []NamedCellStyle
	namedStylesModeled   bool
	theme                Theme
	sheets               []Sheet
	programs             map[progKey]*formula.Program
	inputLocale          format.InputLocale
	date1904             bool
	clock                func() time.Time
	randomSeed           uint64
	randomEntropy        bool
	rngSalt              uint64
	epoch                uint64
	spills               map[cell.Coord]*spillRecord
	spillBlockers        map[cell.Coord]cell.Coord
	arrayRects           map[cell.Coord]formula.RangeRect
	segments             map[storage.ColumnKey][]*storage.ColumnSegment
	dataTables           map[cell.Coord]DataTable
	scenarios            map[string]Scenario
	calcMode             CalcMode
	precisionAsDisplayed bool
	referenceStyle       ReferenceStyle
	iterate              bool
	iterateCount         int
	iterateDelta         float64
	maxCalcPasses        int
	maxJoinRows          int
	workers              int
	extras               packageExtras
	structureProtected   bool
	structureHash        PasswordHash
	lockWindows          bool
	lockRevision         bool
}

func (wb *Workbook) captureStateLocked() *wbState {
	// Mark every live tile shared so subsequent copy-on-write mutations clone
	// before modifying, keeping the captured pointers immutable.
	wb.writeTile = nil
	for k := range wb.tiles {
		wb.shared[k] = true
	}
	tiles := make(map[storage.TileKey]*storage.Tile, len(wb.tiles))
	for k, t := range wb.tiles {
		tiles[k] = t
	}
	formulas := make(map[cell.Coord]uint32, len(wb.formulas))
	for k, v := range wb.formulas {
		formulas[k] = v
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
	names := make(map[string]*nameEntry, len(wb.names))
	for k, v := range wb.names {
		names[k] = v
	}
	namedFuncs := make(map[string]NamedFunction, len(wb.namedFuncs))
	for k, v := range wb.namedFuncs {
		namedFuncs[k] = v.clone()
	}
	validations := make(map[uint32]DataValidation, len(wb.validations))
	for k, v := range wb.validations {
		validations[k] = v.clone()
	}
	validationIssues := make(map[cell.Coord][]DataValidationIssue, len(wb.validationIssues))
	for k, v := range wb.validationIssues {
		validationIssues[k] = cloneValidationIssues(v)
	}
	conditionalFormats := make(map[uint32]ConditionalFormat, len(wb.conditionalFormats))
	for k, v := range wb.conditionalFormats {
		conditionalFormats[k] = v.clone()
	}
	protectedRanges := make(map[uint32]ProtectedRange, len(wb.protectedRanges))
	for k, v := range wb.protectedRanges {
		protectedRanges[k] = v.clone()
	}
	filterViews := make(map[uint32]FilterView, len(wb.filterViews))
	for k, v := range wb.filterViews {
		filterViews[k] = v.clone()
	}
	autoFilters := make(map[uint32]AutoFilter, len(wb.autoFilters))
	for k, v := range wb.autoFilters {
		autoFilters[k] = v.clone()
	}
	comments := make(map[cell.Coord]Comment, len(wb.comments))
	for k, v := range wb.comments {
		comments[k] = v
	}
	threadedComments := make(map[string]ThreadedComment, len(wb.threadedComments))
	for k, v := range wb.threadedComments {
		threadedComments[k] = v
	}
	hyperlinks := make(map[cell.Coord]Hyperlink, len(wb.hyperlinks))
	for k, v := range wb.hyperlinks {
		hyperlinks[k] = v
	}
	charts := make(map[string]Chart, len(wb.charts))
	for k, v := range wb.charts {
		charts[k] = v.clone()
	}
	renderHints := make(map[cell.Coord]RenderHint, len(wb.renderHints))
	for k, v := range wb.renderHints {
		renderHints[k] = cloneRenderHint(v)
	}
	externalBookCaches := make(map[string]*ExternalBookCache, len(wb.externalBookCaches))
	for k, v := range wb.externalBookCaches {
		cp := cloneExternalBookCache(*v)
		externalBookCaches[k] = &cp
	}
	relationships := make(map[string]Relationship, len(wb.relationships))
	for k, v := range wb.relationships {
		relationships[k] = v.clone()
	}
	joins := make(map[string]JoinSpec, len(wb.joins))
	for k, v := range wb.joins {
		joins[k] = v.clone()
	}
	reports := make(map[string]ReportSpec, len(wb.reports))
	for k, v := range wb.reports {
		reports[k] = v.clone()
	}
	tables := make(map[string]Table, len(wb.tables))
	for k, v := range wb.tables {
		tables[k] = v.clone()
	}
	columnarTables := make(map[string]*columnar.Table, len(wb.columnarTables))
	for k, v := range wb.columnarTables {
		columnarTables[k] = v
	}
	pivots := make(map[string]PivotTable, len(wb.pivots))
	for k, v := range wb.pivots {
		pivots[k] = v.clone()
	}
	programs := make(map[progKey]*formula.Program, len(wb.programs))
	for k, v := range wb.programs {
		programs[k] = v
	}
	spills := make(map[cell.Coord]*spillRecord, len(wb.spills))
	for k, rec := range wb.spills {
		cp := *rec
		spills[k] = &cp
	}
	arrays := make(map[cell.Coord]formula.RangeRect, len(wb.arrayRects))
	for k, v := range wb.arrayRects {
		arrays[k] = v
	}
	blockers := make(map[cell.Coord]cell.Coord, len(wb.spillBlockers))
	for k, v := range wb.spillBlockers {
		blockers[k] = v
	}
	dataTables := make(map[cell.Coord]DataTable, len(wb.dataTables))
	for k, v := range wb.dataTables {
		dataTables[k] = v
	}
	scenarios := make(map[string]Scenario, len(wb.scenarios))
	for k, v := range wb.scenarios {
		scenarios[k] = v.clone()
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
	return &wbState{
		tiles:                tiles,
		formulas:             formulas,
		opaqueFormulas:       opaque,
		richText:             rich,
		cellStyles:           cellStyles,
		colStyles:            cloneSheetStyleMap(wb.colStyles),
		rowStyles:            cloneSheetStyleMap(wb.rowStyles),
		sheetMeta:            sheetMeta,
		names:                names,
		namedFuncs:           namedFuncs,
		validations:          validations,
		validationMode:       wb.validationMode,
		validationIssues:     validationIssues,
		conditionalFormats:   conditionalFormats,
		protectedRanges:      protectedRanges,
		filterViews:          filterViews,
		autoFilters:          autoFilters,
		sortStates:           cloneSortStates(wb.sortStates),
		comments:             comments,
		threadedComments:     threadedComments,
		hyperlinks:           hyperlinks,
		charts:               charts,
		renderHints:          renderHints,
		externalBookCaches:   externalBookCaches,
		relationships:        relationships,
		joins:                joins,
		reports:              reports,
		tables:               tables,
		columnFormulas:       cloneColumnFormulas(wb.columnFormulas),
		columnarTables:       columnarTables,
		pivots:               pivots,
		stylesXML:            wb.stylesXML,
		styleFormats:         append([]string(nil), wb.styleFormats...),
		styleSpecs:           cloneStyleSpecs(wb.styleSpecs),
		baseStyleSpecs:       cloneStyleSpecs(wb.baseStyleSpecs),
		namedStyles:          cloneNamedStyles(wb.namedStyles),
		namedStylesModeled:   wb.namedStylesModeled,
		theme:                wb.theme,
		sheets:               append([]Sheet(nil), wb.sheets...),
		programs:             programs,
		inputLocale:          wb.inputLocale,
		date1904:             wb.date1904,
		clock:                wb.clock,
		randomSeed:           wb.randomSeed,
		randomEntropy:        wb.randomEntropy,
		rngSalt:              wb.rngSalt,
		epoch:                wb.epoch,
		spills:               spills,
		spillBlockers:        blockers,
		arrayRects:           arrays,
		segments:             segments,
		dataTables:           dataTables,
		scenarios:            scenarios,
		calcMode:             wb.calcMode,
		precisionAsDisplayed: wb.precisionAsDisplayed,
		referenceStyle:       wb.referenceStyle,
		iterate:              wb.iterate,
		iterateCount:         wb.iterateCount,
		iterateDelta:         wb.iterateDelta,
		maxCalcPasses:        wb.maxCalcPasses,
		maxJoinRows:          wb.maxJoinRows,
		workers:              wb.workers,
		extras:               wb.extras.clone(),
		structureProtected:   wb.structureProtected,
		structureHash:        wb.structureHash,
		lockWindows:          wb.lockWindows,
		lockRevision:         wb.lockRevision,
	}
}

func (wb *Workbook) restoreStateLocked(st *wbState) {
	tiles := make(map[storage.TileKey]*storage.Tile, len(st.tiles))
	for k, t := range st.tiles {
		tiles[k] = t
	}
	wb.replaceTilesLocked(tiles)
	wb.shared = make(map[storage.TileKey]bool, len(tiles))
	for k := range tiles {
		wb.shared[k] = true
	}
	formulas := make(map[cell.Coord]uint32, len(st.formulas))
	for k, v := range st.formulas {
		formulas[k] = v
	}
	wb.formulas = formulas
	wb.invalidatePublishedFormulasLocked()
	opaque := make(map[cell.Coord]uint32, len(st.opaqueFormulas))
	for k, v := range st.opaqueFormulas {
		opaque[k] = v
	}
	wb.opaqueFormulas = opaque
	rich := make(map[cell.Coord][]byte, len(st.richText))
	for k, v := range st.richText {
		rich[k] = append([]byte(nil), v...)
	}
	wb.richText = rich
	cellStyles := make(map[cell.Coord]uint32, len(st.cellStyles))
	for k, v := range st.cellStyles {
		cellStyles[k] = v
	}
	wb.cellStyles = cellStyles
	wb.colStyles = cloneSheetStyleMap(st.colStyles)
	if wb.colStyles == nil {
		wb.colStyles = make(map[uint16]map[uint32]uint32)
	}
	wb.rowStyles = cloneSheetStyleMap(st.rowStyles)
	if wb.rowStyles == nil {
		wb.rowStyles = make(map[uint16]map[uint32]uint32)
	}
	sheetMeta := make(map[uint16]SheetMeta, len(st.sheetMeta))
	for k, v := range st.sheetMeta {
		sheetMeta[k] = v.clone()
	}
	wb.sheetMeta = sheetMeta
	names := make(map[string]*nameEntry, len(st.names))
	for k, v := range st.names {
		names[k] = v
	}
	wb.names = names
	namedFuncs := make(map[string]NamedFunction, len(st.namedFuncs))
	for k, v := range st.namedFuncs {
		namedFuncs[k] = v.clone()
	}
	wb.namedFuncs = namedFuncs
	validations := make(map[uint32]DataValidation, len(st.validations))
	for k, v := range st.validations {
		validations[k] = v.clone()
	}
	wb.validations = validations
	wb.validationMode = st.validationMode
	validationIssues := make(map[cell.Coord][]DataValidationIssue, len(st.validationIssues))
	for k, v := range st.validationIssues {
		validationIssues[k] = cloneValidationIssues(v)
	}
	wb.validationIssues = validationIssues
	conditionalFormats := make(map[uint32]ConditionalFormat, len(st.conditionalFormats))
	for k, v := range st.conditionalFormats {
		conditionalFormats[k] = v.clone()
	}
	wb.conditionalFormats = conditionalFormats
	protectedRanges := make(map[uint32]ProtectedRange, len(st.protectedRanges))
	for k, v := range st.protectedRanges {
		protectedRanges[k] = v.clone()
	}
	wb.protectedRanges = protectedRanges
	filterViews := make(map[uint32]FilterView, len(st.filterViews))
	for k, v := range st.filterViews {
		filterViews[k] = v.clone()
	}
	wb.filterViews = filterViews
	autoFilters := make(map[uint32]AutoFilter, len(st.autoFilters))
	for k, v := range st.autoFilters {
		autoFilters[k] = v.clone()
	}
	wb.autoFilters = autoFilters
	comments := make(map[cell.Coord]Comment, len(st.comments))
	for k, v := range st.comments {
		comments[k] = v
	}
	wb.comments = comments
	threadedComments := make(map[string]ThreadedComment, len(st.threadedComments))
	for k, v := range st.threadedComments {
		threadedComments[k] = v
	}
	wb.threadedComments = threadedComments
	hyperlinks := make(map[cell.Coord]Hyperlink, len(st.hyperlinks))
	for k, v := range st.hyperlinks {
		hyperlinks[k] = v
	}
	wb.hyperlinks = hyperlinks
	charts := make(map[string]Chart, len(st.charts))
	for k, v := range st.charts {
		charts[k] = v.clone()
	}
	wb.charts = charts
	renderHints := make(map[cell.Coord]RenderHint, len(st.renderHints))
	for k, v := range st.renderHints {
		renderHints[k] = cloneRenderHint(v)
	}
	wb.renderHints = renderHints
	externalBookCaches := make(map[string]*ExternalBookCache, len(st.externalBookCaches))
	for k, v := range st.externalBookCaches {
		cp := cloneExternalBookCache(*v)
		externalBookCaches[k] = &cp
	}
	wb.externalBookCaches = externalBookCaches
	relationships := make(map[string]Relationship, len(st.relationships))
	for k, v := range st.relationships {
		relationships[k] = v.clone()
	}
	wb.relationships = relationships
	joins := make(map[string]JoinSpec, len(st.joins))
	for k, v := range st.joins {
		joins[k] = v.clone()
	}
	wb.joins = joins
	reports := make(map[string]ReportSpec, len(st.reports))
	for k, v := range st.reports {
		reports[k] = v.clone()
	}
	wb.reports = reports
	tables := make(map[string]Table, len(st.tables))
	for k, v := range st.tables {
		tables[k] = v.clone()
	}
	wb.tables = tables
	wb.columnFormulas = cloneColumnFormulas(st.columnFormulas)
	if wb.columnFormulas == nil {
		wb.columnFormulas = make(map[uint16]map[uint32]ColumnFormula)
	}
	columnarTables := make(map[string]*columnar.Table, len(st.columnarTables))
	for k, v := range st.columnarTables {
		columnarTables[k] = v
	}
	wb.columnarTables = columnarTables
	wb.sortStates = cloneSortStates(st.sortStates)
	pivots := make(map[string]PivotTable, len(st.pivots))
	for k, v := range st.pivots {
		pivots[k] = v.clone()
	}
	wb.pivots = pivots
	wb.stylesXML = st.stylesXML
	wb.styleFormats = append([]string(nil), st.styleFormats...)
	wb.styleSpecs = cloneStyleSpecs(st.styleSpecs)
	wb.baseStyleSpecs = cloneStyleSpecs(st.baseStyleSpecs)
	wb.importedStyles = nil
	wb.namedStyles = cloneNamedStyles(st.namedStyles)
	wb.namedStylesModeled = st.namedStylesModeled
	wb.theme = st.theme
	wb.sheets = append([]Sheet(nil), st.sheets...)
	programs := make(map[progKey]*formula.Program, len(st.programs))
	for k, v := range st.programs {
		programs[k] = v
	}
	wb.programs = programs
	wb.inputLocale = st.inputLocale
	wb.date1904 = st.date1904
	wb.clock = st.clock
	wb.randomSeed = st.randomSeed
	wb.randomEntropy = st.randomEntropy
	wb.rngSalt = st.rngSalt
	wb.epoch = st.epoch
	spills := make(map[cell.Coord]*spillRecord, len(st.spills))
	for k, rec := range st.spills {
		cp := *rec
		spills[k] = &cp
	}
	wb.spills = spills
	blockers := make(map[cell.Coord]cell.Coord, len(st.spillBlockers))
	for k, v := range st.spillBlockers {
		blockers[k] = v
	}
	wb.spillBlockers = blockers
	arrays := make(map[cell.Coord]formula.RangeRect, len(st.arrayRects))
	for k, v := range st.arrayRects {
		arrays[k] = v
	}
	wb.arrayRects = arrays
	if len(st.segments) > 0 {
		segs := make(map[storage.ColumnKey][]*storage.ColumnSegment, len(st.segments))
		for k, list := range st.segments {
			cp := append([]*storage.ColumnSegment(nil), list...)
			segs[k] = cp
			for _, seg := range cp {
				wb.segShared[seg] = true
			}
		}
		wb.segments = segs
	} else {
		wb.segments = make(map[storage.ColumnKey][]*storage.ColumnSegment)
	}
	wb.segWriteOK = false
	wb.segCacheOK = false
	wb.segDirtyCols = nil
	wb.segGen++
	dataTables := make(map[cell.Coord]DataTable, len(st.dataTables))
	for k, v := range st.dataTables {
		dataTables[k] = v
	}
	wb.dataTables = dataTables
	scenarios := make(map[string]Scenario, len(st.scenarios))
	for k, v := range st.scenarios {
		scenarios[k] = v.clone()
	}
	wb.scenarios = scenarios
	wb.calcMode = st.calcMode
	wb.precisionAsDisplayed = st.precisionAsDisplayed
	wb.referenceStyle = st.referenceStyle
	wb.iterate = st.iterate
	wb.iterateCount = st.iterateCount
	wb.iterateDelta = st.iterateDelta
	wb.maxCalcPasses = st.maxCalcPasses
	wb.maxJoinRows = st.maxJoinRows
	wb.workers = st.workers
	wb.extras = st.extras.clone()
	wb.structureProtected = st.structureProtected
	wb.structureHash = st.structureHash
	wb.lockWindows = st.lockWindows
	wb.lockRevision = st.lockRevision
	wb.markAllDirtyLocked()
	wb.invalidateGraphLocked()
}

// validationAnnotationSlot stores the annotate-mode issues recorded for a
// cell so single-cell undo/redo can restore them.
type validationAnnotationSlot struct {
	issues []DataValidationIssue
}

// cellDeltaCell captures one cell's value/formula state.
type cellDeltaCell struct {
	val        cell.CellValue
	formulaID  uint32
	hasFormula bool
	opaqueID   uint32
	hasOpaque  bool
	rich       []byte
	ghost      bool
	validation *validationAnnotationSlot
}

type spillSlot struct {
	present bool
	rec     spillRecord
}

type arraySlot struct {
	present bool
	rect    formula.RangeRect
}

// cellDelta is a sparse undo record for a single-cell formula/value edit and
// the spill/CSE footprints it may clear or create. Plain single-cell edits use
// the inline fast path (single/singleCoord/singleCell) and allocate no maps.
type cellDelta struct {
	single      bool
	singleCoord cell.Coord
	singleCell  cellDeltaCell
	cells       map[cell.Coord]cellDeltaCell
	anchors     []cell.Coord
	spills      map[cell.Coord]spillSlot
	arrays      map[cell.Coord]arraySlot
}

func (wb *Workbook) captureCellDeltaLocked(anchors ...cell.Coord) *cellDelta {
	if len(anchors) == 1 {
		a := anchors[0]
		if _, ok := wb.spills[a]; !ok {
			if _, ok := wb.arrayRects[a]; !ok {
				return &cellDelta{single: true, singleCoord: a, singleCell: wb.captureCellStateLocked(a)}
			}
		}
	}
	d := &cellDelta{
		cells:   make(map[cell.Coord]cellDeltaCell, len(anchors)),
		anchors: append([]cell.Coord(nil), anchors...),
	}
	addRect := func(rect formula.RangeRect) {
		for r := rect.R1; r <= rect.R2; r++ {
			for c := rect.C1; c <= rect.C2; c++ {
				coord := cell.MakeCoord(rect.Sheet, r, c)
				d.recordCell(wb, coord)
			}
		}
	}
	for _, anchor := range anchors {
		if rec, ok := wb.spills[anchor]; ok {
			if d.spills == nil {
				d.spills = make(map[cell.Coord]spillSlot)
			}
			d.spills[anchor] = spillSlot{present: true, rec: *rec}
			addRect(rec.rect)
		}
		if rect, ok := wb.arrayRects[anchor]; ok {
			if d.arrays == nil {
				d.arrays = make(map[cell.Coord]arraySlot)
			}
			d.arrays[anchor] = arraySlot{present: true, rect: rect}
			addRect(rect)
		}
		d.recordCell(wb, anchor)
	}
	return d
}

func (wb *Workbook) captureCellStateLocked(coord cell.Coord) cellDeltaCell {
	var id uint32
	var has bool
	if len(wb.formulas) > 0 {
		id, has = wb.formulas[coord]
	}
	var opaqueID uint32
	var hasOpaque bool
	if len(wb.opaqueFormulas) > 0 {
		opaqueID, hasOpaque = wb.opaqueFormulas[coord]
	}
	var rich []byte
	if len(wb.richText) > 0 {
		if raw, ok := wb.richText[coord]; ok {
			rich = append([]byte(nil), raw...)
		}
	}
	var val cell.CellValue
	ghost := false
	t := wb.tiles[storage.MakeTileKey(coord.Sheet(), coord.Row(), coord.Col())]
	if t != nil {
		val = t.Get(coord.Row(), coord.Col())
		ghost = t.IsGhost(coord.Row(), coord.Col())
	}
	var validation *validationAnnotationSlot
	if len(wb.validationIssues) > 0 {
		if issues, ok := wb.validationIssues[coord]; ok {
			validation = &validationAnnotationSlot{issues: cloneValidationIssues(issues)}
		}
	}
	return cellDeltaCell{
		val:        val,
		formulaID:  id,
		hasFormula: has,
		opaqueID:   opaqueID,
		hasOpaque:  hasOpaque,
		rich:       rich,
		ghost:      ghost,
		validation: validation,
	}
}

func (d *cellDelta) recordCell(wb *Workbook, coord cell.Coord) {
	if _, ok := d.cells[coord]; ok {
		return
	}
	d.cells[coord] = wb.captureCellStateLocked(coord)
}

func (wb *Workbook) restoreDeltaCellLocked(coord cell.Coord, entry cellDeltaCell) {
	tw := wb.tileForWrite(coord)
	tw.Set(coord.Row(), coord.Col(), entry.val)
	wb.syncSegmentCellLocked(coord, entry.val)
	if entry.ghost {
		tw.SetGhost(coord.Row(), coord.Col())
	} else {
		tw.ClearGhost(coord.Row(), coord.Col())
	}
	if entry.hasFormula {
		wb.formulas[coord] = entry.formulaID
		wb.ensureProgramLocked(coord, entry.formulaID)
	} else {
		delete(wb.formulas, coord)
	}
	wb.invalidatePublishedFormulasLocked()
	if entry.hasOpaque {
		wb.opaqueFormulas[coord] = entry.opaqueID
	} else {
		delete(wb.opaqueFormulas, coord)
	}
	if len(entry.rich) > 0 {
		wb.richText[coord] = append([]byte(nil), entry.rich...)
	} else {
		delete(wb.richText, coord)
	}
	if entry.validation != nil {
		if wb.validationIssues == nil {
			wb.validationIssues = make(map[cell.Coord][]DataValidationIssue)
		}
		wb.validationIssues[coord] = cloneValidationIssues(entry.validation.issues)
	} else {
		delete(wb.validationIssues, coord)
	}
}

func (wb *Workbook) applyCellDeltaLocked(d *cellDelta) {
	clearRect := func(rect formula.RangeRect, keep cell.Coord) {
		for r := rect.R1; r <= rect.R2; r++ {
			for c := rect.C1; c <= rect.C2; c++ {
				coord := cell.MakeCoord(rect.Sheet, r, c)
				if coord == keep {
					continue
				}
				// Cells owned by another active spill/CSE record (possibly an
				// overlapping array anchor) must stay intact.
				ownedElsewhere := false
				for other, rec := range wb.spills {
					if other != keep && coordInRect(coord, rec.rect) {
						ownedElsewhere = true
						break
					}
				}
				if !ownedElsewhere {
					for other, ar := range wb.arrayRects {
						if other != keep && coordInRect(coord, ar) {
							ownedElsewhere = true
							break
						}
					}
				}
				if ownedElsewhere {
					continue
				}
				tw := wb.tileForWrite(coord)
				tw.ClearGhost(coord.Row(), coord.Col())
				tw.Set(coord.Row(), coord.Col(), cell.NewEmpty())
				wb.syncSegmentCellLocked(coord, cell.NewEmpty())
				delete(wb.formulas, coord)
				wb.invalidatePublishedFormulasLocked()
			}
		}
	}
	var anchors []cell.Coord
	if d.single {
		anchors = []cell.Coord{d.singleCoord}
	} else {
		anchors = d.anchors
	}
	// Remove any current spill/CSE footprints for the touched anchors, including
	// ghosts created by calculations after the original edit.
	for _, anchor := range anchors {
		if rec, ok := wb.spills[anchor]; ok {
			clearRect(rec.rect, anchor)
		}
	}
	for _, anchor := range anchors {
		if rect, ok := wb.arrayRects[anchor]; ok {
			clearRect(rect, anchor)
		}
	}
	if d.single {
		wb.restoreDeltaCellLocked(d.singleCoord, d.singleCell)
	} else {
		coords := make([]cell.Coord, 0, len(d.cells))
		for coord := range d.cells {
			coords = append(coords, coord)
		}
		sort.Slice(coords, func(i, j int) bool { return coords[i] < coords[j] })
		for _, coord := range coords {
			wb.restoreDeltaCellLocked(coord, d.cells[coord])
		}
	}
	for _, anchor := range anchors {
		if slot, ok := d.spills[anchor]; ok && slot.present {
			cp := slot.rec
			wb.spills[anchor] = &cp
		} else {
			delete(wb.spills, anchor)
		}
		if slot, ok := d.arrays[anchor]; ok && slot.present {
			wb.arrayRects[anchor] = slot.rect
		} else {
			delete(wb.arrayRects, anchor)
		}
	}
	wb.markAllDirtyLocked()
}

func deltaPins(d *cellDelta) []cell.Coord {
	var out []cell.Coord
	for k, s := range d.spills {
		if s.present {
			out = append(out, k)
		}
	}
	for k, s := range d.arrays {
		if s.present {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func deltaSlabPins(d *cellDelta) []storage.Handle {
	var out []storage.Handle
	for _, s := range d.spills {
		if s.present && s.rec.arrayHandle != 0 {
			out = append(out, s.rec.arrayHandle)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func stateSlabPins(st *wbState) []storage.Handle {
	var out []storage.Handle
	for _, rec := range st.spills {
		if rec != nil && rec.arrayHandle != 0 {
			out = append(out, rec.arrayHandle)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func statePins(st *wbState) []cell.Coord {
	var out []cell.Coord
	for k := range st.spills {
		out = append(out, k)
	}
	for k := range st.arrayRects {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (wb *Workbook) pushUndoLocked(cmd EditCommand) {
	if len(wb.undoGroups) > 0 {
		return
	}
	wb.appendUndoLocked(cmd)
}

func (wb *Workbook) appendUndoLocked(cmd EditCommand) {
	wb.undoStack = append(wb.undoStack, cmd)
	// A new command truncates the redo tail; dropping the slice releases the
	// stored snapshots and their handle pins for reclamation.
	wb.redoStack = nil
	wb.trimUndoLocked()
	wb.sweepDurableHandlesLocked()
}

// sweepDurableHandlesLocked frees durable slab objects no longer referenced by
// active spills or any undo/redo command pin set.
func (wb *Workbook) sweepDurableHandlesLocked() {
	if wb.durable == nil || len(wb.spillSlabHandles) == 0 {
		return
	}
	live := make(map[storage.Handle]struct{}, len(wb.spills))
	for _, rec := range wb.spills {
		if rec != nil && rec.arrayHandle != 0 {
			live[rec.arrayHandle] = struct{}{}
		}
	}
	for _, stack := range [][]EditCommand{wb.undoStack, wb.redoStack} {
		for i := range stack {
			for _, h := range stack[i].PreSlabPins {
				live[h] = struct{}{}
			}
			for _, h := range stack[i].PostSlabPins {
				live[h] = struct{}{}
			}
		}
	}
	for h := range wb.spillSlabHandles {
		if _, ok := live[h]; ok {
			continue
		}
		if _, ok := wb.durable.TryGet(h); ok {
			wb.durable.Free(h)
		}
		delete(wb.spillSlabHandles, h)
	}
}

func (wb *Workbook) trimUndoLocked() {
	if wb.undoLimit <= 0 || len(wb.undoStack) <= wb.undoLimit {
		return
	}
	excess := len(wb.undoStack) - wb.undoLimit
	copy(wb.undoStack, wb.undoStack[excess:])
	for i := len(wb.undoStack) - excess; i < len(wb.undoStack); i++ {
		wb.undoStack[i] = EditCommand{}
	}
	wb.undoStack = wb.undoStack[:wb.undoLimit]
}

// cellStyleChange records one cell's style override before and after a style
// edit (0 means no override).
type cellStyleChange struct {
	coord cell.Coord
	pre   uint32
	post  uint32
}

// sheetStyleChange records one column or row default style before and after a
// style edit (0 means no default).
type sheetStyleChange struct {
	sheet uint16
	index uint32
	pre   uint32
	post  uint32
}

// styleSpecChange records a styleSpecs entry added or removed by a style edit.
type styleSpecChange struct {
	style   uint32
	pre     CellStyleSpec
	hasPre  bool
	post    CellStyleSpec
	hasPost bool
}

// styleDelta is a sparse undo record for style edits: changed per-cell style
// overrides, changed column/row default entries, and styleSpecs entries that
// were added or removed. Style-only edits use it instead of copying the full
// workbook state, so a 3M-cell style command holds only the changed entries.
type styleDelta struct {
	cells []cellStyleChange
	cols  []sheetStyleChange
	rows  []sheetStyleChange
	specs []styleSpecChange
}

func applySheetStyleDelta(store map[uint16]map[uint32]uint32, changes []sheetStyleChange, post bool) {
	if store == nil {
		return
	}
	for _, c := range changes {
		style := c.pre
		if post {
			style = c.post
		}
		if style == 0 {
			if m := store[c.sheet]; m != nil {
				delete(m, c.index)
				if len(m) == 0 {
					delete(store, c.sheet)
				}
			}
			continue
		}
		m := store[c.sheet]
		if m == nil {
			m = make(map[uint32]uint32)
			store[c.sheet] = m
		}
		m[c.index] = style
	}
}

// applyStyleDeltaLocked applies the pre (post=false) or post (post=true) side
// of a style delta.
func (wb *Workbook) applyStyleDeltaLocked(d *styleDelta, post bool) {
	if d == nil {
		return
	}
	for _, c := range d.cells {
		style := c.pre
		if post {
			style = c.post
		}
		if style == 0 {
			delete(wb.cellStyles, c.coord)
		} else {
			if wb.cellStyles == nil {
				wb.cellStyles = make(map[cell.Coord]uint32)
			}
			wb.cellStyles[c.coord] = style
		}
	}
	applySheetStyleDelta(wb.colStyles, d.cols, post)
	applySheetStyleDelta(wb.rowStyles, d.rows, post)
	for _, s := range d.specs {
		spec, has := s.pre, s.hasPre
		if post {
			spec, has = s.post, s.hasPost
		}
		if !has {
			delete(wb.styleSpecs, s.style)
			continue
		}
		if wb.styleSpecs == nil {
			wb.styleSpecs = make(map[uint32]CellStyleSpec)
		}
		wb.styleSpecs[s.style] = spec
	}
	wb.markStyleDirtyLocked()
}

// commitStyleDeltaLocked records a style delta as one undo command (when undo
// is enabled) and applies the automatic calculation policy.
func (wb *Workbook) commitStyleDeltaLocked(name string, d *styleDelta) {
	if d != nil && wb.undoEnabled {
		cmd := EditCommand{Name: name}
		cmd.applyPre = func() { wb.applyStyleDeltaLocked(d, false) }
		cmd.applyPost = func() { wb.applyStyleDeltaLocked(d, true) }
		wb.pushUndoLocked(cmd)
	}
	wb.maybeAutoCalcLocked()
}

// clearCellsLocked re-clears a set of cells (used to redo a ClearContents).
func (wb *Workbook) clearCellsLocked(anchors []cell.Coord) {
	for _, coord := range anchors {
		wb.setValueLocked(coord, cell.NewEmpty())
	}
	wb.markAllDirtyLocked()
	wb.invalidateGraphLocked()
}

// commitClearDeltaLocked records a clear-contents edit as a sparse cell delta:
// pre holds the cleared cells and any spill/array footprints; redo re-clears
// the anchors. PostDelta stays nil so the record only retains pre state.
func (wb *Workbook) commitClearDeltaLocked(name string, anchors []cell.Coord, pre *cellDelta) {
	if pre != nil && wb.undoEnabled {
		cmd := EditCommand{
			Name:        name,
			PrePins:     deltaPins(pre),
			PreSlabPins: deltaSlabPins(pre),
			preDelta:    pre,
		}
		cmd.applyPre = func() { wb.applyCellDeltaLocked(pre) }
		cmd.applyPost = func() { wb.clearCellsLocked(anchors) }
		wb.pushUndoLocked(cmd)
	}
	wb.maybeAutoCalcLocked()
}

func (wb *Workbook) beginCellEditLocked(anchors ...cell.Coord) *cellDelta {
	if !wb.undoEnabled {
		return nil
	}
	return wb.captureCellDeltaLocked(anchors...)
}

func (wb *Workbook) commitCellEditLocked(name string, anchors []cell.Coord, pre *cellDelta) {
	if pre != nil && wb.undoEnabled {
		post := wb.captureCellDeltaLocked(anchors...)
		cmd := EditCommand{
			Name:         name,
			PrePins:      deltaPins(pre),
			PostPins:     deltaPins(post),
			PreSlabPins:  deltaSlabPins(pre),
			PostSlabPins: deltaSlabPins(post),
			preDelta:     pre,
			postDelta:    post,
		}
		cmd.applyPre = func() { wb.applyCellDeltaLocked(pre) }
		cmd.applyPost = func() { wb.applyCellDeltaLocked(post) }
		wb.pushUndoLocked(cmd)
	}
	wb.maybeAutoCalcLocked()
}

func (wb *Workbook) beginFullEditLocked() *wbState {
	if !wb.undoEnabled {
		return nil
	}
	return wb.captureStateLocked()
}

func (wb *Workbook) commitFullEditLocked(name string, pre *wbState) {
	if len(wb.columnFormulas) > 0 {
		wb.syncColumnFormulasLocked()
	}
	if pre != nil && wb.undoEnabled {
		post := wb.captureStateLocked()
		cmd := EditCommand{
			Name:         name,
			PrePins:      statePins(pre),
			PostPins:     statePins(post),
			PreSlabPins:  stateSlabPins(pre),
			PostSlabPins: stateSlabPins(post),
			preState:     pre,
			postState:    post,
		}
		cmd.applyPre = func() { wb.restoreStateLocked(pre) }
		cmd.applyPost = func() { wb.restoreStateLocked(post) }
		wb.pushUndoLocked(cmd)
	}
	wb.maybeAutoCalcLocked()
}

// SetUndoEnabled toggles history recording. Bulk importers may disable it while
// loading a workbook and re-enable it for interactive edits.
func (wb *Workbook) SetUndoEnabled(on bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.undoEnabled = on
}

// UndoEnabled reports whether edits are recorded on the history stack.
func (wb *Workbook) UndoEnabled() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.undoEnabled
}

// CanUndo reports whether an undo command is available.
func (wb *Workbook) CanUndo() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return len(wb.undoStack) > 0
}

// CanRedo reports whether a redo command is available.
func (wb *Workbook) CanRedo() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return len(wb.redoStack) > 0
}

// UndoDepth reports the number of commands on the undo and redo stacks.
func (wb *Workbook) UndoDepth() (undo, redo int) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return len(wb.undoStack), len(wb.redoStack)
}

// LastCommand returns the name of the most recent undoable command.
func (wb *Workbook) LastCommand() string {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if len(wb.undoStack) == 0 {
		return ""
	}
	return wb.undoStack[len(wb.undoStack)-1].Name
}

// ClearHistory discards all undo and redo commands, releasing their snapshots.
func (wb *Workbook) ClearHistory() {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.undoStack = nil
	wb.redoStack = nil
	wb.undoGroups = nil
	wb.sweepDurableHandlesLocked()
}

// SetUndoDepthLimit caps the undo stack at n commands (0 removes the cap).
// Oldest commands beyond the cap are discarded immediately.
func (wb *Workbook) SetUndoDepthLimit(n int) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if n < 0 {
		n = 0
	}
	wb.undoLimit = n
	wb.trimUndoLocked()
	wb.sweepDurableHandlesLocked()
}

// UndoDepthLimit reports the configured undo stack cap (0 = unlimited).
func (wb *Workbook) UndoDepthLimit() int {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.undoLimit
}

// BeginUndoGroup starts a grouped undo command with the supplied user-facing
// name. Mutations until EndUndoGroup coalesce into one command; nested groups
// fold into the outermost group.
func (wb *Workbook) BeginUndoGroup(name string) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if name == "" {
		name = "Group"
	}
	if len(wb.undoGroups) == 0 {
		wb.undoGroups = append(wb.undoGroups, undoGroup{name: name, pre: wb.beginFullEditLocked()})
		return
	}
	wb.undoGroups = append(wb.undoGroups, undoGroup{name: name})
}

// EndUndoGroup closes the innermost group and reports whether a command was
// recorded (false for nested groups, no group open, or undo disabled).
func (wb *Workbook) EndUndoGroup() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	n := len(wb.undoGroups)
	if n == 0 {
		return false
	}
	g := wb.undoGroups[n-1]
	wb.undoGroups = wb.undoGroups[:n-1]
	if n > 1 {
		return false
	}
	if !wb.undoEnabled || g.pre == nil {
		return false
	}
	if len(wb.columnFormulas) > 0 {
		wb.syncColumnFormulasLocked()
	}
	post := wb.captureStateLocked()
	cmd := EditCommand{
		Name:         g.name,
		PrePins:      statePins(g.pre),
		PostPins:     statePins(post),
		PreSlabPins:  stateSlabPins(g.pre),
		PostSlabPins: stateSlabPins(post),
		preState:     g.pre,
		postState:    post,
	}
	cmd.applyPre = func() { wb.restoreStateLocked(g.pre) }
	cmd.applyPost = func() { wb.restoreStateLocked(post) }
	wb.appendUndoLocked(cmd)
	return true
}

// InUndoGroup reports whether an undo group is currently open.
func (wb *Workbook) InUndoGroup() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return len(wb.undoGroups) > 0
}

// Undo reverts the most recent edit and recalculates the restored workbook.
func (wb *Workbook) Undo() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if len(wb.undoStack) == 0 {
		return false
	}
	cmd := wb.undoStack[len(wb.undoStack)-1]
	wb.undoStack = wb.undoStack[:len(wb.undoStack)-1]
	cmd.applyPre()
	wb.redoStack = append(wb.redoStack, cmd)
	wb.recalcAfterHistoryLocked()
	return true
}

// Redo reapplies the most recently undone edit and recalculates.
func (wb *Workbook) Redo() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if len(wb.redoStack) == 0 {
		return false
	}
	cmd := wb.redoStack[len(wb.redoStack)-1]
	wb.redoStack = wb.redoStack[:len(wb.redoStack)-1]
	cmd.applyPost()
	wb.undoStack = append(wb.undoStack, cmd)
	wb.recalcAfterHistoryLocked()
	return true
}

func (wb *Workbook) recalcAfterHistoryLocked() {
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		wb.publishLocked()
	}
}

// pasteDelta is a sparse undo record for PasteSpecial. pre holds only the
// destination cells that were populated (or anchored spill/CSE/validation
// state) before the paste; the destination rectangle bounds let undo clear
// every pasted cell, and redo re-runs the paste from the restored source range
// instead of retaining millions of post-state cell snapshots. Column-width
// pastes still use a full-state snapshot.
type pasteDelta struct {
	sheet     uint16
	r1, c1    uint32
	r2, c2    uint32
	formats   bool
	pre       *cellDelta
	preStyles map[cell.Coord]uint32
}

// cellStateInterestingLocked reports whether a coordinate carries state that
// must be captured to restore it after a paste (anything beyond an empty
// unstyled cell).
func (wb *Workbook) cellStateInterestingLocked(c cell.Coord) bool {
	if _, ok := wb.formulas[c]; ok {
		return true
	}
	if _, ok := wb.opaqueFormulas[c]; ok {
		return true
	}
	if _, ok := wb.richText[c]; ok {
		return true
	}
	if _, ok := wb.spills[c]; ok {
		return true
	}
	if _, ok := wb.arrayRects[c]; ok {
		return true
	}
	if _, ok := wb.validationIssues[c]; ok {
		return true
	}
	key := storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())
	if t := wb.tiles[key]; t != nil {
		if t.Get(c.Row(), c.Col()).Type != cell.TypeEmpty || t.IsGhost(c.Row(), c.Col()) {
			return true
		}
	}
	return false
}

// capturePasteDeltaLocked records the sparse pre-state of a paste destination
// rectangle [r1,c1]-[r2,c2].
func (wb *Workbook) capturePasteDeltaLocked(sheet uint16, r1, c1, r2, c2 uint32, formats bool) *pasteDelta {
	d := &pasteDelta{sheet: sheet, r1: r1, c1: c1, r2: r2, c2: c2, formats: formats}
	seen := make(map[cell.Coord]struct{})
	var anchors []cell.Coord
	add := func(c cell.Coord) {
		if _, ok := seen[c]; ok {
			return
		}
		if !wb.cellStateInterestingLocked(c) {
			return
		}
		seen[c] = struct{}{}
		anchors = append(anchors, c)
	}
	for key, tile := range wb.tiles {
		if key.Sheet() != sheet || tile == nil {
			continue
		}
		tr1, tr2 := key.TileRow()*storage.TileSize, key.TileRow()*storage.TileSize+storage.TileSize-1
		tc1, tc2 := key.TileCol()*storage.TileSize, key.TileCol()*storage.TileSize+storage.TileSize-1
		if tr2 < r1 || tr1 > r2 || tc2 < c1 || tc1 > c2 {
			continue
		}
		baseR := key.TileRow() * storage.TileSize
		baseC := key.TileCol() * storage.TileSize
		for idx := 0; idx < storage.CellsPerTile; idx++ {
			if !tile.IsPopulatedLocal(idx) {
				continue
			}
			row := baseR + uint32(idx/storage.TileSize)
			col := baseC + uint32(idx%storage.TileSize)
			if row < r1 || row > r2 || col < c1 || col > c2 {
				continue
			}
			add(cell.MakeCoord(sheet, row, col))
		}
	}
	for c := range wb.formulas {
		if inRect(sheet, r1, c1, r2, c2, c) {
			add(c)
		}
	}
	for c := range wb.opaqueFormulas {
		if inRect(sheet, r1, c1, r2, c2, c) {
			add(c)
		}
	}
	for c := range wb.richText {
		if inRect(sheet, r1, c1, r2, c2, c) {
			add(c)
		}
	}
	for c := range wb.validationIssues {
		if inRect(sheet, r1, c1, r2, c2, c) {
			add(c)
		}
	}
	for c := range wb.spills {
		if inRect(sheet, r1, c1, r2, c2, c) {
			add(c)
		}
	}
	for c := range wb.arrayRects {
		if inRect(sheet, r1, c1, r2, c2, c) {
			add(c)
		}
	}
	// Merged destination cells write to their anchor, which can sit outside
	// the pasted rectangle; capture those anchors too.
	if merges := wb.sheetMeta[sheet].Merges; len(merges) > 0 {
		for _, m := range merges {
			if m.R2 < r1 || m.R1 > r2 || m.C2 < c1 || m.C1 > c2 {
				continue
			}
			add(cell.MakeCoord(sheet, m.R1, m.C1))
		}
	}
	d.pre = wb.captureCellDeltaLocked(anchors...)
	if formats {
		for coord, style := range wb.cellStyles {
			if style != 0 && inRect(sheet, r1, c1, r2, c2, coord) {
				if d.preStyles == nil {
					d.preStyles = make(map[cell.Coord]uint32)
				}
				d.preStyles[coord] = style
			}
		}
	}
	return d
}

// undoPasteDeltaLocked restores the pre-paste state of a sparse paste delta.
func (wb *Workbook) undoPasteDeltaLocked(d *pasteDelta) {
	if d == nil {
		return
	}
	// Drop spills/CSE arrays created inside the destination rectangle; their
	// footprints can extend past it.
	for anchor := range wb.spills {
		if inRect(d.sheet, d.r1, d.c1, d.r2, d.c2, anchor) {
			wb.clearSpillLocked(anchor)
		}
	}
	for anchor := range wb.arrayRects {
		if inRect(d.sheet, d.r1, d.c1, d.r2, d.c2, anchor) {
			wb.clearArrayRectsLocked(anchor)
		}
	}
	// Empty every pasted cell (merged cells store content at their anchor).
	for r := d.r1; r <= d.r2; r++ {
		for c := d.c1; c <= d.c2; c++ {
			coord := cell.MakeCoord(d.sheet, r, c)
			wb.setValueLocked(wb.mergeAnchorLocked(coord), cell.NewEmpty())
		}
	}
	wb.applyCellDeltaLocked(d.pre)
	if d.formats {
		for coord := range wb.cellStyles {
			if inRect(d.sheet, d.r1, d.c1, d.r2, d.c2, coord) {
				delete(wb.cellStyles, coord)
			}
		}
		for coord, style := range d.preStyles {
			if wb.cellStyles == nil {
				wb.cellStyles = make(map[cell.Coord]uint32)
			}
			wb.cellStyles[coord] = style
		}
		wb.markStyleDirtyLocked()
	}
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
}
