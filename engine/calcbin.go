package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/columnar"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

const (
	calcBinMagic           = "CALCBIN\x00"
	calcBinFormatVersion   = uint16(1)
	cellValueLayoutVersion = uint16(1)
	calcBinHeaderLen       = len(calcBinMagic) + 2 + 2 + 4 + 8 + 32
)

// ErrCalcBinVersion reports an incompatible .calcbin header (format version,
// cell layout, MaxArrayCells, or function-table hash mismatch).
var ErrCalcBinVersion = errors.New("engine: incompatible calcbin version")

// ErrCalcBinCorrupt reports a malformed archive or checksum mismatch.
var ErrCalcBinCorrupt = errors.New("engine: corrupt calcbin data")

type calcBinPayload struct {
	Sheets               []calcBinSheet
	Date1904             bool
	CalcMode             CalcMode
	ReferenceStyle       ReferenceStyle
	Iterative            bool
	IterateCount         int
	IterateDelta         float64
	MaxCalcPasses        int
	MaxJoinRows          int
	PrecisionAsDisplayed bool
	StructureProtected   bool
	StructureHash        PasswordHash
	LockWindows          bool
	LockRevision         bool
	Workers              int
	InputLocale          format.InputLocale
	StylesXML            []byte
	StyleFormats         []string
	StyleSpecs           map[uint32]CellStyleSpec
	BaseStyleSpecs       map[uint32]CellStyleSpec
	NamedStyles          []NamedCellStyle
	NamedStylesModeled   bool
	Theme                Theme
	Cells                []calcBinCell
	Formulas             []calcBinFormula
	OpaqueFormulas       []calcBinFormula
	RichText             []calcBinRich
	CellStyles           []calcBinStyle
	ColStyles            []calcBinSheetStyle
	RowStyles            []calcBinSheetStyle
	SheetMeta            map[uint16]SheetMeta
	Names                []calcBinName
	NamedFunctions       []NamedFunction
	DataValidations      []DataValidation
	DataValidationMode   DataValidationMode
	ConditionalFormats   []ConditionalFormat
	ProtectedRanges      []ProtectedRange
	FilterViews          []FilterView
	AutoFilters          []AutoFilter
	SortStates           []SortState
	Comments             []Comment
	ThreadedComments     []ThreadedComment
	Hyperlinks           []Hyperlink
	Charts               []Chart
	RenderHints          map[cell.Coord]formula.RenderHint
	ExternalBookCaches   []ExternalBookCache
	Relationships        []Relationship
	Joins                []JoinSpec
	Reports              []ReportSpec
	Tables               []Table
	ColumnarTables       []calcBinColumnarTable
	Spills               []calcBinRect
	ArrayRects           []calcBinRect
	DataTables           []DataTable
	Scenarios            []calcBinScenario
	Pivots               []calcBinPivot
	Extras               PackageExtras
	Epoch                uint64
	RandomSeed           uint64
	RandomEntropy        bool
}

type calcBinSheet struct {
	ID         uint16
	Name       string
	Visibility SheetVisibility
}

type calcBinCell struct {
	Sheet uint16
	Row   uint32
	Col   uint32
	Type  uint8
	Err   uint8
	Bool  bool
	Num   float64
	Str   string
	Ghost bool
}

type calcBinFormula struct {
	Sheet uint16
	Row   uint32
	Col   uint32
	Text  string
}

type calcBinStyle struct {
	Sheet uint16
	Row   uint32
	Col   uint32
	Style uint32
}

// calcBinSheetStyle stores one column or row default style entry (Index is the
// zero-based column or row).
type calcBinSheetStyle struct {
	Sheet uint16
	Index uint32
	Style uint32
}

type calcBinRich struct {
	Sheet uint16
	Row   uint32
	Col   uint32
	XML   []byte
}

type calcBinName struct {
	Name     string
	Sheet    int
	Formula  string
	Opaque   bool
	Variants []calcBinNameVariant `json:"variants,omitempty"`
}

type calcBinNameVariant struct {
	Sheet   uint16
	Formula string
}

type calcBinRect struct {
	AnchorSheet uint16
	AnchorRow   uint32
	AnchorCol   uint32
	Sheet       uint16
	R1          uint32
	C1          uint32
	R2          uint32
	C2          uint32
}

type calcBinScenario struct {
	Name    string
	Comment string
	User    string
	Locked  bool
	Hidden  bool
	Inputs  []calcBinScenarioInput
}

type calcBinScenarioInput struct {
	Sheet uint16
	Row   uint32
	Col   uint32
	Value calcBinCell
}

type calcBinPivot struct {
	Name             string
	Sheet            uint16
	R1, C1           uint32
	R2, C2           uint32
	Fields           []string
	RowFields        []string
	ColFields        []string
	DataFields       []PivotDataField
	Records          [][]calcBinPivotValue
	Source           *PivotSource
	CalculatedFields []PivotCalculatedField
	DataOnRows       bool
}

type calcBinPivotValue struct {
	Field string
	Value calcBinCell
}

type calcBinColumnarTable struct {
	Name    string
	Columns []calcBinColumnarColumn
}

type calcBinColumnarColumn struct {
	Name   string
	Kind   uint8
	Values []calcBinColumnarValue
}

type calcBinColumnarValue struct {
	Null bool
	Num  float64
	Bool bool
	Str  string
}

func encodeColumnarTable(t *columnar.Table) calcBinColumnarTable {
	out := calcBinColumnarTable{Name: t.Name()}
	for _, col := range t.Columns() {
		cc := calcBinColumnarColumn{Name: col.Name(), Kind: uint8(col.Kind())}
		cc.Values = make([]calcBinColumnarValue, col.Len())
		for r := 0; r < col.Len(); r++ {
			if col.IsNull(r) {
				cc.Values[r] = calcBinColumnarValue{Null: true}
				continue
			}
			v := calcBinColumnarValue{}
			switch col.Kind() {
			case columnar.KindNumber:
				v.Num, _ = col.Number(r)
			case columnar.KindBool:
				v.Bool, _ = col.Bool(r)
			case columnar.KindString:
				v.Str, _ = col.String(r)
			}
			cc.Values[r] = v
		}
		out.Columns = append(out.Columns, cc)
	}
	return out
}

func decodeColumnarTable(ct calcBinColumnarTable) (*columnar.Table, error) {
	cols := make([]*columnar.Column, 0, len(ct.Columns))
	for _, cc := range ct.Columns {
		kind := columnar.Kind(cc.Kind)
		var b *columnar.Builder
		switch kind {
		case columnar.KindNumber:
			b = columnar.NewNumberBuilder(cc.Name)
		case columnar.KindBool:
			b = columnar.NewBoolBuilder(cc.Name)
		case columnar.KindString:
			b = columnar.NewStringBuilder(cc.Name)
		default:
			return nil, fmt.Errorf("unknown column kind %d", cc.Kind)
		}
		for _, v := range cc.Values {
			if v.Null {
				b.AppendNull()
				continue
			}
			switch kind {
			case columnar.KindNumber:
				b.AppendNumber(v.Num)
			case columnar.KindBool:
				b.AppendBool(v.Bool)
			case columnar.KindString:
				b.AppendString(v.Str)
			}
		}
		cols = append(cols, b.Build())
	}
	return columnar.NewTable(ct.Name, cols...)
}

func encodeCellValue(v cell.CellValue, resolve func(uint32) string) calcBinCell {
	out := calcBinCell{
		Type: uint8(v.Type),
		Err:  uint8(v.Err),
		Bool: v.Bool,
		Num:  v.Num,
	}
	if v.Type == cell.TypeString {
		out.Str = resolve(v.Handle)
	}
	return out
}

func decodeCellValue(c calcBinCell, intern func(string) uint32) cell.CellValue {
	switch cell.ValueType(c.Type) {
	case cell.TypeEmpty:
		return cell.NewEmpty()
	case cell.TypeNumber:
		return cell.NewNumber(c.Num)
	case cell.TypeBool:
		return cell.NewBool(c.Bool)
	case cell.TypeString:
		return cell.NewString(intern(c.Str))
	case cell.TypeError:
		return cell.NewError(cell.ErrorCode(c.Err))
	default:
		return cell.NewError(cell.ErrValue)
	}
}

// MarshalCalcBin serializes wb into a versioned binary snapshot cache.
func MarshalCalcBin(wb *Workbook) ([]byte, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	payload := calcBinPayload{
		Date1904:             wb.date1904,
		CalcMode:             wb.calcMode,
		ReferenceStyle:       wb.referenceStyle,
		Iterative:            wb.iterate,
		IterateCount:         wb.iterateCount,
		IterateDelta:         wb.iterateDelta,
		MaxCalcPasses:        wb.maxCalcPasses,
		MaxJoinRows:          wb.maxJoinRows,
		PrecisionAsDisplayed: wb.precisionAsDisplayed,
		StructureProtected:   wb.structureProtected,
		StructureHash:        wb.structureHash,
		LockWindows:          wb.lockWindows,
		LockRevision:         wb.lockRevision,
		Workers:              wb.workers,
		InputLocale:          wb.inputLocale,
		StylesXML:            wb.stylesXML,
		StyleFormats:         append([]string(nil), wb.styleFormats...),
		StyleSpecs:           cloneStyleSpecs(wb.styleSpecs),
		BaseStyleSpecs:       cloneStyleSpecs(wb.baseStyleSpecs),
		NamedStyles:          cloneNamedStyles(wb.namedStyles),
		NamedStylesModeled:   wb.namedStylesModeled,
		Theme:                wb.theme,
		SheetMeta:            make(map[uint16]SheetMeta, len(wb.sheetMeta)),
		Extras:               wb.extras.clone(),
		Epoch:                wb.epoch,
		RandomSeed:           wb.randomSeed,
		RandomEntropy:        wb.randomEntropy,
	}
	for _, s := range wb.sheets {
		payload.Sheets = append(payload.Sheets, calcBinSheet{ID: s.ID, Name: s.Name, Visibility: s.Visibility})
	}
	for sid, meta := range wb.sheetMeta {
		payload.SheetMeta[sid] = meta.clone()
	}
	for _, n := range wb.namesListLocked() {
		bn := calcBinName{Name: n.Name, Sheet: n.Sheet, Formula: n.Formula, Opaque: n.Opaque}
		key := n.Name
		if n.Sheet >= 0 {
			key = fmt.Sprintf("%d!%s", n.Sheet, n.Name)
		}
		if e := wb.names[key]; e != nil && len(e.variants) > 0 {
			sheets := make([]int, 0, len(e.variants))
			for sheet := range e.variants {
				sheets = append(sheets, int(sheet))
			}
			sort.Ints(sheets)
			for _, sheet := range sheets {
				bn.Variants = append(bn.Variants, calcBinNameVariant{
					Sheet:   uint16(sheet),
					Formula: e.variants[uint16(sheet)],
				})
			}
		}
		payload.Names = append(payload.Names, bn)
	}
	payload.NamedFunctions = wb.namedFunctionsListLocked()
	payload.DataValidations = wb.dataValidationsListLocked()
	payload.DataValidationMode = wb.validationMode
	payload.ConditionalFormats = wb.conditionalFormatsListLocked()
	payload.ProtectedRanges = wb.protectedRangesListLocked()
	payload.FilterViews = wb.filterViewsListLocked()
	payload.AutoFilters = wb.autoFiltersListLocked()
	payload.SortStates = wb.sortStatesListLocked()
	payload.Comments = wb.commentsListLocked()
	payload.ThreadedComments = wb.threadedCommentsListLocked()
	payload.Hyperlinks = wb.hyperlinksListLocked()
	payload.Charts = wb.chartsListLocked()
	payload.Relationships = wb.relationshipsListLocked()
	payload.Joins = wb.joinsListLocked()
	payload.Reports = wb.reportsListLocked()
	if len(wb.renderHints) > 0 {
		payload.RenderHints = make(map[cell.Coord]formula.RenderHint, len(wb.renderHints))
		for k, v := range wb.renderHints {
			payload.RenderHints[k] = cloneRenderHint(v)
		}
	}
	payload.ExternalBookCaches = wb.externalBookCachesListLocked()
	payload.Tables = wb.tablesListLocked()
	for _, ct := range wb.columnarTablesListLocked() {
		payload.ColumnarTables = append(payload.ColumnarTables, encodeColumnarTable(ct))
	}

	// Cells: iterate tiles deterministically.
	tileKeys := make([]uint64, 0, len(wb.tiles))
	for k := range wb.tiles {
		tileKeys = append(tileKeys, uint64(k))
	}
	sort.Slice(tileKeys, func(i, j int) bool { return tileKeys[i] < tileKeys[j] })
	for _, rawKey := range tileKeys {
		key := storage.TileKey(rawKey)
		tile := wb.tiles[key]
		baseRow := key.TileRow() * storage.TileSize
		baseCol := key.TileCol() * storage.TileSize
		sh := key.Sheet()
		for idx := 0; idx < len(tile.Cells); idx++ {
			if !tile.IsPopulatedLocal(idx) {
				continue
			}
			row := baseRow + uint32(idx/storage.TileSize)
			col := baseCol + uint32(idx%storage.TileSize)
			val := tile.Cells[idx]
			if val.Type == cell.TypeEmpty {
				continue
			}
			c := encodeCellValue(val, wb.in.Get)
			c.Sheet = sh
			c.Row = row
			c.Col = col
			c.Ghost = tile.IsGhost(row, col)
			payload.Cells = append(payload.Cells, c)
		}
	}

	formulas := make([]cell.Coord, 0, len(wb.formulas))
	for c := range wb.formulas {
		formulas = append(formulas, c)
	}
	sort.Slice(formulas, func(i, j int) bool { return formulas[i] < formulas[j] })
	for _, c := range formulas {
		payload.Formulas = append(payload.Formulas, calcBinFormula{
			Sheet: c.Sheet(), Row: c.Row(), Col: c.Col(),
			Text: wb.in.Get(wb.formulas[c]),
		})
	}
	opaque := make([]cell.Coord, 0, len(wb.opaqueFormulas))
	for c := range wb.opaqueFormulas {
		opaque = append(opaque, c)
	}
	sort.Slice(opaque, func(i, j int) bool { return opaque[i] < opaque[j] })
	for _, c := range opaque {
		payload.OpaqueFormulas = append(payload.OpaqueFormulas, calcBinFormula{
			Sheet: c.Sheet(), Row: c.Row(), Col: c.Col(),
			Text: wb.in.Get(wb.opaqueFormulas[c]),
		})
	}
	richCoords := make([]cell.Coord, 0, len(wb.richText))
	for c := range wb.richText {
		richCoords = append(richCoords, c)
	}
	sort.Slice(richCoords, func(i, j int) bool { return richCoords[i] < richCoords[j] })
	for _, c := range richCoords {
		payload.RichText = append(payload.RichText, calcBinRich{
			Sheet: c.Sheet(), Row: c.Row(), Col: c.Col(),
			XML: append([]byte(nil), wb.richText[c]...),
		})
	}

	styles := make([]cell.Coord, 0, len(wb.cellStyles))
	for c := range wb.cellStyles {
		styles = append(styles, c)
	}
	sort.Slice(styles, func(i, j int) bool { return styles[i] < styles[j] })
	for _, c := range styles {
		payload.CellStyles = append(payload.CellStyles, calcBinStyle{
			Sheet: c.Sheet(), Row: c.Row(), Col: c.Col(), Style: wb.cellStyles[c],
		})
	}
	payload.ColStyles = encodeCalcBinSheetStyles(wb.colStyles)
	payload.RowStyles = encodeCalcBinSheetStyles(wb.rowStyles)

	spillAnchors := make([]cell.Coord, 0, len(wb.spills))
	for a := range wb.spills {
		spillAnchors = append(spillAnchors, a)
	}
	sort.Slice(spillAnchors, func(i, j int) bool { return spillAnchors[i] < spillAnchors[j] })
	for _, a := range spillAnchors {
		r := wb.spills[a].rect
		payload.Spills = append(payload.Spills, calcBinRect{
			AnchorSheet: a.Sheet(), AnchorRow: a.Row(), AnchorCol: a.Col(),
			Sheet: r.Sheet, R1: r.R1, C1: r.C1, R2: r.R2, C2: r.C2,
		})
	}
	arrayAnchors := make([]cell.Coord, 0, len(wb.arrayRects))
	for a := range wb.arrayRects {
		arrayAnchors = append(arrayAnchors, a)
	}
	sort.Slice(arrayAnchors, func(i, j int) bool { return arrayAnchors[i] < arrayAnchors[j] })
	for _, a := range arrayAnchors {
		r := wb.arrayRects[a]
		payload.ArrayRects = append(payload.ArrayRects, calcBinRect{
			AnchorSheet: a.Sheet(), AnchorRow: a.Row(), AnchorCol: a.Col(),
			Sheet: r.Sheet, R1: r.R1, C1: r.C1, R2: r.R2, C2: r.C2,
		})
	}
	tableAnchors := make([]cell.Coord, 0, len(wb.dataTables))
	for a := range wb.dataTables {
		tableAnchors = append(tableAnchors, a)
	}
	sort.Slice(tableAnchors, func(i, j int) bool { return tableAnchors[i] < tableAnchors[j] })
	for _, a := range tableAnchors {
		payload.DataTables = append(payload.DataTables, wb.dataTables[a].clone())
	}
	for _, sc := range wb.scenariosListLocked() {
		cs := calcBinScenario{
			Name:    sc.Name,
			Comment: sc.Comment,
			User:    sc.User,
			Locked:  sc.Locked,
			Hidden:  sc.Hidden,
		}
		for _, in := range sc.Inputs {
			cs.Inputs = append(cs.Inputs, calcBinScenarioInput{
				Sheet: in.Coord.Sheet(),
				Row:   in.Coord.Row(),
				Col:   in.Coord.Col(),
				Value: encodeCellValue(in.Value, wb.in.Get),
			})
		}
		payload.Scenarios = append(payload.Scenarios, cs)
	}
	for _, p := range wb.pivotsListLocked() {
		cp := calcBinPivot{
			Name:             p.Name,
			Sheet:            p.Sheet,
			R1:               p.R1,
			C1:               p.C1,
			R2:               p.R2,
			C2:               p.C2,
			Fields:           p.Fields,
			RowFields:        p.RowFields,
			ColFields:        p.ColFields,
			DataFields:       p.DataFields,
			CalculatedFields: p.CalculatedFields,
			DataOnRows:       p.DataOnRows,
		}
		if p.Source != nil {
			src := *p.Source
			cp.Source = &src
		}
		for _, rec := range p.Records {
			keys := make([]string, 0, len(rec))
			for k := range rec {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			row := make([]calcBinPivotValue, 0, len(keys))
			for _, k := range keys {
				row = append(row, calcBinPivotValue{Field: k, Value: encodeCellValue(rec[k], wb.in.Get)})
			}
			cp.Records = append(cp.Records, row)
		}
		payload.Pivots = append(payload.Pivots, cp)
	}

	var raw bytes.Buffer
	if err := gob.NewEncoder(&raw).Encode(&payload); err != nil {
		return nil, fmt.Errorf("engine: encode calcbin: %w", err)
	}
	body := raw.Bytes()
	sum := sha256.Sum256(body)
	out := make([]byte, 0, calcBinHeaderLen+len(body))
	out = append(out, calcBinMagic...)
	out = binary.LittleEndian.AppendUint16(out, calcBinFormatVersion)
	out = binary.LittleEndian.AppendUint16(out, cellValueLayoutVersion)
	out = binary.LittleEndian.AppendUint32(out, formula.MaxArrayCells)
	out = binary.LittleEndian.AppendUint64(out, formula.FuncTableHash())
	out = append(out, sum[:]...)
	out = append(out, body...)
	return out, nil
}

func encodeCalcBinSheetStyles(store map[uint16]map[uint32]uint32) []calcBinSheetStyle {
	if len(store) == 0 {
		return nil
	}
	sheets := make([]int, 0, len(store))
	for sh := range store {
		sheets = append(sheets, int(sh))
	}
	sort.Ints(sheets)
	var out []calcBinSheetStyle
	for _, sh := range sheets {
		m := store[uint16(sh)]
		indices := make([]uint32, 0, len(m))
		for idx := range m {
			indices = append(indices, idx)
		}
		sort.Slice(indices, func(i, j int) bool { return indices[i] < indices[j] })
		for _, idx := range indices {
			if m[idx] == 0 {
				continue
			}
			out = append(out, calcBinSheetStyle{Sheet: uint16(sh), Index: idx, Style: m[idx]})
		}
	}
	return out
}

// UnmarshalCalcBin decodes a .calcbin snapshot into a new workbook.
func UnmarshalCalcBin(data []byte) (*Workbook, error) {
	if len(data) < calcBinHeaderLen {
		return nil, ErrCalcBinCorrupt
	}
	if string(data[:len(calcBinMagic)]) != calcBinMagic {
		return nil, ErrCalcBinCorrupt
	}
	off := len(calcBinMagic)
	version := binary.LittleEndian.Uint16(data[off:])
	off += 2
	layout := binary.LittleEndian.Uint16(data[off:])
	off += 2
	maxCells := binary.LittleEndian.Uint32(data[off:])
	off += 4
	funcHash := binary.LittleEndian.Uint64(data[off:])
	off += 8
	var wantSum [32]byte
	copy(wantSum[:], data[off:off+32])
	off += 32
	if version != calcBinFormatVersion || layout != cellValueLayoutVersion ||
		maxCells != formula.MaxArrayCells || funcHash != formula.FuncTableHash() {
		return nil, ErrCalcBinVersion
	}
	body := data[off:]
	if got := sha256.Sum256(body); got != wantSum {
		return nil, ErrCalcBinCorrupt
	}
	var payload calcBinPayload
	if err := gob.NewDecoder(bytes.NewReader(body)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("engine: decode calcbin: %w", err)
	}
	if len(payload.Sheets) == 0 {
		return nil, fmt.Errorf("engine: calcbin has no sheets")
	}

	wb := NewBlank()
	wb.SetUndoEnabled(false)
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.sheets = make([]Sheet, 0, len(payload.Sheets))
	for _, s := range payload.Sheets {
		wb.sheets = append(wb.sheets, Sheet{ID: s.ID, Name: s.Name, Visibility: s.Visibility})
	}
	wb.date1904 = payload.Date1904
	wb.calcMode = payload.CalcMode
	if wb.calcMode > CalcAutoExceptTables {
		wb.calcMode = CalcManual
	}
	wb.referenceStyle = payload.ReferenceStyle
	if wb.referenceStyle > ReferenceStyleR1C1 {
		wb.referenceStyle = ReferenceStyleA1
	}
	wb.iterate = payload.Iterative
	wb.iterateCount = payload.IterateCount
	if wb.iterateCount <= 0 {
		wb.iterateCount = defaultIterateCount
	}
	wb.iterateDelta = payload.IterateDelta
	wb.maxCalcPasses = payload.MaxCalcPasses
	if wb.maxCalcPasses < 0 {
		wb.maxCalcPasses = 0
	}
	wb.maxJoinRows = payload.MaxJoinRows
	if wb.maxJoinRows < 0 {
		wb.maxJoinRows = 0
	}
	wb.precisionAsDisplayed = payload.PrecisionAsDisplayed
	wb.validationMode = payload.DataValidationMode
	if wb.validationMode > DataValidationModeBlock {
		wb.validationMode = DataValidationModeOff
	}
	wb.structureProtected = payload.StructureProtected
	wb.structureHash = payload.StructureHash
	wb.lockWindows = payload.LockWindows
	wb.lockRevision = payload.LockRevision
	if payload.Workers > 0 {
		wb.workers = payload.Workers
	}
	wb.inputLocale = payload.InputLocale.WithDefaults()
	wb.stylesXML = append([]byte(nil), payload.StylesXML...)
	wb.styleFormats = append([]string(nil), payload.StyleFormats...)
	wb.styleSpecs = cloneStyleSpecs(payload.StyleSpecs)
	wb.baseStyleSpecs = cloneStyleSpecs(payload.BaseStyleSpecs)
	wb.importedStyles = nil
	wb.namedStyles = cloneNamedStyles(payload.NamedStyles)
	wb.namedStylesModeled = payload.NamedStylesModeled
	wb.theme = payload.Theme
	wb.extras = payload.Extras.clone()
	wb.epoch = payload.Epoch
	wb.randomSeed = payload.RandomSeed
	wb.randomEntropy = payload.RandomEntropy
	wb.rngSalt = 0
	for sid, meta := range payload.SheetMeta {
		wb.sheetMeta[sid] = meta.clone()
	}
	for _, s := range payload.ColStyles {
		if s.Style == 0 {
			continue
		}
		m := wb.colStyles[s.Sheet]
		if m == nil {
			m = make(map[uint32]uint32)
			wb.colStyles[s.Sheet] = m
		}
		m[s.Index] = s.Style
	}
	for _, s := range payload.RowStyles {
		if s.Style == 0 {
			continue
		}
		m := wb.rowStyles[s.Sheet]
		if m == nil {
			m = make(map[uint32]uint32)
			wb.rowStyles[s.Sheet] = m
		}
		m[s.Index] = s.Style
	}
	intern := func(s string) uint32 {
		if s == "" {
			return 0
		}
		id, _ := wb.in.TryIntern(s)
		return id
	}
	for _, cs := range payload.Scenarios {
		display, key, err := normalizeScenarioName(cs.Name)
		if err != nil {
			return nil, fmt.Errorf("engine: calcbin scenario: %w", err)
		}
		sc := Scenario{
			Name:    display,
			Comment: cs.Comment,
			User:    cs.User,
			Locked:  cs.Locked,
			Hidden:  cs.Hidden,
		}
		for _, in := range cs.Inputs {
			sc.Inputs = append(sc.Inputs, ScenarioInput{
				Coord: cell.MakeCoord(in.Sheet, in.Row, in.Col),
				Value: decodeCellValue(in.Value, intern),
			})
		}
		if err := wb.validateScenarioInputsLocked(sc.Inputs); err != nil {
			return nil, fmt.Errorf("engine: calcbin scenario %q: %w", display, err)
		}
		sort.Slice(sc.Inputs, func(i, j int) bool { return sc.Inputs[i].Coord < sc.Inputs[j].Coord })
		wb.scenarios[key] = sc
	}
	for _, cp := range payload.Pivots {
		display, key, err := normalizePivotName(cp.Name)
		if err != nil {
			return nil, fmt.Errorf("engine: calcbin pivot: %w", err)
		}
		p := PivotTable{
			Name:             display,
			Sheet:            cp.Sheet,
			R1:               cp.R1,
			C1:               cp.C1,
			R2:               cp.R2,
			C2:               cp.C2,
			Fields:           append([]string(nil), cp.Fields...),
			RowFields:        append([]string(nil), cp.RowFields...),
			ColFields:        append([]string(nil), cp.ColFields...),
			DataFields:       append([]PivotDataField(nil), cp.DataFields...),
			CalculatedFields: append([]PivotCalculatedField(nil), cp.CalculatedFields...),
			DataOnRows:       cp.DataOnRows,
		}
		if cp.Source != nil {
			src := *cp.Source
			p.Source = &src
		}
		for _, row := range cp.Records {
			rec := make(PivotRecord, len(row))
			for _, kv := range row {
				rec[kv.Field] = decodeCellValue(kv.Value, intern)
			}
			p.Records = append(p.Records, rec)
		}
		wb.pivots[key] = p
	}
	for _, c := range payload.Cells {
		coord := cell.MakeCoord(c.Sheet, c.Row, c.Col)
		val := decodeCellValue(c, intern)
		if val.Type == cell.TypeEmpty {
			continue
		}
		tw := wb.tileForWrite(coord)
		tw.Set(coord.Row(), coord.Col(), val)
		if c.Ghost {
			tw.SetGhost(coord.Row(), coord.Col())
		}
	}
	for _, f := range payload.Formulas {
		coord := cell.MakeCoord(f.Sheet, f.Row, f.Col)
		id, ok := wb.in.TryIntern(f.Text)
		if !ok {
			return nil, fmt.Errorf("engine: string interner ceiling exceeded")
		}
		wb.formulas[coord] = id
		wb.invalidatePublishedFormulasLocked()
	}
	for _, f := range payload.OpaqueFormulas {
		coord := cell.MakeCoord(f.Sheet, f.Row, f.Col)
		id, ok := wb.in.TryIntern(f.Text)
		if !ok {
			return nil, fmt.Errorf("engine: string interner ceiling exceeded")
		}
		wb.opaqueFormulas[coord] = id
	}
	for _, r := range payload.RichText {
		coord := cell.MakeCoord(r.Sheet, r.Row, r.Col)
		wb.richText[coord] = append([]byte(nil), r.XML...)
	}
	for _, s := range payload.CellStyles {
		coord := cell.MakeCoord(s.Sheet, s.Row, s.Col)
		wb.cellStyles[coord] = s.Style
	}
	for _, n := range payload.Names {
		key := n.Name
		if n.Sheet >= 0 {
			key = fmt.Sprintf("%d!%s", n.Sheet, n.Name)
		}
		ctx := uint16(0)
		if n.Sheet >= 0 {
			ctx = uint16(n.Sheet)
		}
		var variants map[uint16]string
		if n.Sheet < 0 && len(n.Variants) > 0 {
			for _, v := range n.Variants {
				if v.Sheet == 0 || int(v.Sheet) >= len(wb.sheets) || v.Formula == n.Formula {
					continue
				}
				if variants == nil {
					variants = make(map[uint16]string)
				}
				variants[v.Sheet] = v.Formula
			}
		}
		wb.names[key] = &nameEntry{
			def:          DefinedName{Name: n.Name, Sheet: n.Sheet, Formula: n.Formula, Opaque: n.Opaque},
			key:          key,
			contextSheet: ctx,
			opaque:       n.Opaque,
			variants:     variants,
		}
	}
	for _, fn := range payload.NamedFunctions {
		name, err := normalizeName(fn.Name)
		if err != nil {
			return nil, fmt.Errorf("engine: calcbin named function %q: %w", fn.Name, err)
		}
		wb.namedFuncs[name] = fn.clone()
	}
	for _, dv := range payload.DataValidations {
		wb.validations[dv.ID] = dv.clone()
	}
	for _, cf := range payload.ConditionalFormats {
		wb.conditionalFormats[cf.ID] = cf.clone()
	}
	for _, pr := range payload.ProtectedRanges {
		wb.protectedRanges[pr.ID] = pr.clone()
	}
	for _, fv := range payload.FilterViews {
		wb.filterViews[fv.ID] = fv.clone()
	}
	for _, af := range payload.AutoFilters {
		wb.autoFilters[af.ID] = af.clone()
	}
	for _, c := range payload.Comments {
		wb.comments[c.coord()] = c
	}
	for _, tc := range payload.ThreadedComments {
		wb.threadedComments[tc.ID] = tc
	}
	for _, h := range payload.Hyperlinks {
		wb.hyperlinks[h.coord()] = h
	}
	for _, c := range payload.Charts {
		_, key, err := normalizeChart(c)
		if err != nil {
			return nil, fmt.Errorf("engine: calcbin chart %q: %w", c.Name, err)
		}
		wb.charts[key] = c.clone()
	}
	for _, rel := range payload.Relationships {
		_, key, err := normalizeRelationalName("relationship", rel.Name)
		if err != nil {
			return nil, fmt.Errorf("engine: calcbin relationship %q: %w", rel.Name, err)
		}
		wb.relationships[key] = rel.clone()
	}
	for _, js := range payload.Joins {
		_, key, err := normalizeRelationalName("join", js.Name)
		if err != nil {
			return nil, fmt.Errorf("engine: calcbin join %q: %w", js.Name, err)
		}
		wb.joins[key] = js.clone()
	}
	for _, spec := range payload.Reports {
		_, key, err := normalizeRelationalName("report", spec.Name)
		if err != nil {
			return nil, fmt.Errorf("engine: calcbin report %q: %w", spec.Name, err)
		}
		wb.reports[key] = spec.clone()
	}
	for k, v := range payload.RenderHints {
		wb.renderHints[k] = cloneRenderHint(v)
	}
	for _, cache := range payload.ExternalBookCaches {
		norm, err := normalizeExternalBookCache(cache)
		if err != nil {
			return nil, fmt.Errorf("engine: calcbin external book cache: %w", err)
		}
		stored := cloneExternalBookCache(norm)
		wb.externalBookCaches[externalBookKey(norm.Book)] = &stored
	}
	for _, t := range payload.Tables {
		_, key, err := normalizeTableName(t.Name)
		if err != nil {
			return nil, fmt.Errorf("engine: calcbin table %q: %w", t.Name, err)
		}
		wb.tables[key] = t.clone()
	}
	columnarSeen := make(map[string]bool, len(payload.ColumnarTables))
	for _, ct := range payload.ColumnarTables {
		tbl, err := decodeColumnarTable(ct)
		if err != nil {
			return nil, fmt.Errorf("engine: calcbin columnar table %q: %w", ct.Name, err)
		}
		name, key, err := normalizeTableName(tbl.Name())
		if err != nil {
			return nil, fmt.Errorf("engine: calcbin columnar table %q: %w", ct.Name, err)
		}
		if columnarSeen[key] {
			return nil, fmt.Errorf("engine: calcbin duplicate columnar table %q", name)
		}
		if _, clash := wb.tables[key]; clash {
			return nil, fmt.Errorf("engine: calcbin columnar table %q conflicts with table %q", name, name)
		}
		columnarSeen[key] = true
		wb.columnarTables[key] = tbl.WithName(name)
	}
	for _, ss := range payload.SortStates {
		if norm, err := wb.normalizeSortStateLocked(ss); err == nil {
			wb.sortStates[sortStateKeyFor(norm.Sheet, norm.Table)] = norm
		}
	}
	for _, r := range payload.Spills {
		anchor := cell.MakeCoord(r.AnchorSheet, r.AnchorRow, r.AnchorCol)
		wb.spills[anchor] = &spillRecord{rect: formula.RangeRect{
			Sheet: r.Sheet, R1: r.R1, C1: r.C1, R2: r.R2, C2: r.C2,
		}}
	}
	for _, r := range payload.ArrayRects {
		anchor := cell.MakeCoord(r.AnchorSheet, r.AnchorRow, r.AnchorCol)
		wb.arrayRects[anchor] = formula.RangeRect{
			Sheet: r.Sheet, R1: r.R1, C1: r.C1, R2: r.R2, C2: r.C2,
		}
	}
	for _, dt := range payload.DataTables {
		wb.dataTables[dt.Formula] = dt.clone()
	}
	wb.loadColumnFormulasFromExtrasLocked()
	if err := wb.recompileProgramsLocked(); err != nil {
		return nil, err
	}
	wb.invalidateGraphLocked()
	wb.publishLocked()
	return wb, nil
}

// SaveCalcBin writes wb to path as a .calcbin snapshot.
func SaveCalcBin(wb *Workbook, path string) error {
	data, err := MarshalCalcBin(wb)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// OpenCalcBin reads a .calcbin snapshot from path.
func OpenCalcBin(path string) (*Workbook, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return UnmarshalCalcBin(data)
}
