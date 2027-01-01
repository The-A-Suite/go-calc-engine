package formula

import (
	"context"
	"fmt"
	"math"
	randv2 "math/rand/v2"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// localStrFlag marks string handles allocated in a worker VM's private string
// table before the coordinator canonicalizes them into the workbook interner.
const localStrFlag uint32 = 1 << 31

// CellSource resolves cell values for reference operands.
type CellSource interface {
	CellAt(coord cell.Coord) cell.CellValue
}

// RangeScanner is optionally implemented by sources that can scan a rectangle
// directly over tile storage; every cell (including empty cells) is visited in
// row-major order.
type RangeScanner interface {
	ScanRange(sheet uint16, r1, c1, r2, c2 uint32, visit func(cell.CellValue))
}

// UsedRangeSource optionally reports the last used row and column of a sheet.
// Criteria functions clamp whole-column/whole-row ranges to this extent when
// the criterion cannot match empty cells, avoiding a scan of a million cells
// for COUNTIF(B:B, x) style formulas.
type UsedRangeSource interface {
	UsedRange(sheet uint16) (maxRow, maxCol uint32, ok bool)
}

// RangeStats summarizes numeric cells over a rectangle.
type RangeStats struct {
	Sum    float64
	Count  int
	Min    float64
	Max    float64
	HasErr bool
	Err    cell.CellValue
}

// RangeStatsSource optionally provides a fast numeric aggregation path shared
// by SUM/AVERAGE/MIN/MAX/COUNT.
type RangeStatsSource interface {
	RangeStats(sheet uint16, r1, c1, r2, c2 uint32) RangeStats
}

// SheetResolver is implemented by sources that can map a sheet name to its
// index; INDIRECT uses it for sheet-qualified reference text.
type SheetResolver interface {
	SheetID(name string) (uint16, bool)
}

// SheetNameResolver optionally maps a sheet id back to its display name so
// structural rewrites can retarget 3D sheet-span endpoints.
type SheetNameResolver interface {
	SheetName(id uint16) string
}

// NameBinding is a compiled defined-name body. Key identifies the binding
// (scope + name) for cycle detection.
type NameBinding struct {
	Key  string
	Prog *Program
}

// NameResolver resolves defined names visible from a sheet.
type NameResolver interface {
	ResolveName(sheet uint16, name string) (NameBinding, bool)
}

// Value is a runtime operand: either a scalar or a reference to a rectangle.
// Areas holds multiple disjoint rectangles for a union reference or, when
// AreaRows/AreaCols are set, a row-major grid of rectangles produced by an
// OFFSET call with array arguments (an array of references); Ref points at the
// first area so existing scalar/reference helpers keep working.
type Value struct {
	Val      cell.CellValue
	Ref      *RangeRect
	Areas    []RangeRect
	AreaRows int
	AreaCols int
	Span3D   bool
	// ExternalCache marks a value resolved from a closed workbook's
	// external-link cache (see ExternalResult.FromCache).
	ExternalCache bool
	// ExtShape is the rectangle of an external workbook reference resolved to
	// cached values. The values live in Val, but ROW/COLUMN still report the
	// reference's own geometry.
	ExtShape *RangeRect
}

// VM executes compiled bytecode against a CellSource.
type VM struct {
	in               *intern.Interner
	src              CellSource
	prog             *Program
	stack            []Value
	inputLocale      format.InputLocale
	dateSystem       cell.DateSystem
	names            NameResolver
	tables           TableResolver
	columnarTables   ColumnarTableResolver
	meta             MetaResolver
	rowVisibility    RowVisibilityResolver
	columnVisibility ColumnVisibilityResolver
	pivots           PivotResolver
	external         ExternalResolver
	externalRefs     ExternalRefResolver
	phonetic         PhoneticResolver
	relationships    RelationshipResolver
	joins            JoinResolver
	renderHints      []RenderHint
	slab             *storage.TransientSlab
	nameStack        map[string]bool
	nameDepth        int
	nameSheet        uint16
	hasNameSheet     bool
	now              func() time.Time
	cur              cell.Coord
	hasCur           bool
	waveNow          time.Time
	hasWaveNow       bool
	waveLocal        bool
	dynamicDeps      []RangeRect
	lookupCache      map[lookupCacheKey]*lookupCacheEntry
	lookupCacheClock uint64
	lookupCacheCap   int
	lookupHits       uint64
	rngSeed          uint64
	rngEpoch         uint64
	rng              *randv2.Rand
	callFunc         uint16
	callPC           int
	volatileMemo     map[volatileKey]cell.CellValue
	scopes           []map[string]Value
	callDepth        int
	tailIters        int
	ctx              context.Context
	aborted          error
	instrCount       uint32
	localStrings     []string
	legacyOps        bool
	legacySuppress   int
}

func (vm *VM) currentYear() int {
	if vm.now != nil {
		return vm.now().Year()
	}
	return time.Now().Year()
}

// SetLegacyOps enables legacy Excel implicit intersection for range operands
// of operators and criteria arguments in non-CSE formulas loaded from .xlsx
// workbooks authored for pre-dynamic-array Excel.
func (vm *VM) SetLegacyOps(enabled bool) { vm.legacyOps = enabled }

// legacyArrayContext describes which arguments of a legacy array-context
// function suspend implicit intersection.
type legacyArrayContext uint8

const (
	legacyArrayNoArgs legacyArrayContext = iota
	legacyArrayArg0
	legacyArrayAllArgs
)

// legacyArrayContextFuncs lists functions whose arguments Excel evaluates in
// array context even in legacy (non-CSE, non-dynamic) formulas. Range operands
// inside them never implicit-intersect: SUMPRODUCT and LOOKUP are the classic
// legacy array functions, INDEX(array, ...) wraps an array expression without
// CSE, and the dynamic-array-era functions only exist in array-evaluated
// formulas.
var legacyArrayContextFuncs = map[string]legacyArrayContext{
	"SUMPRODUCT": legacyArrayAllArgs,
	"LOOKUP":     legacyArrayAllArgs,
	"INDEX":      legacyArrayArg0,

	"FILTER":          legacyArrayAllArgs,
	"SORT":            legacyArrayAllArgs,
	"SORTBY":          legacyArrayAllArgs,
	"UNIQUE":          legacyArrayAllArgs,
	"HSTACK":          legacyArrayAllArgs,
	"VSTACK":          legacyArrayAllArgs,
	"TOCOL":           legacyArrayAllArgs,
	"TOROW":           legacyArrayAllArgs,
	"WRAPROWS":        legacyArrayAllArgs,
	"WRAPCOLS":        legacyArrayAllArgs,
	"TAKE":            legacyArrayAllArgs,
	"DROP":            legacyArrayAllArgs,
	"EXPAND":          legacyArrayAllArgs,
	"CHOOSECOLS":      legacyArrayAllArgs,
	"CHOOSEROWS":      legacyArrayAllArgs,
	"SEQUENCE":        legacyArrayAllArgs,
	"RANDARRAY":       legacyArrayAllArgs,
	"TEXTSPLIT":       legacyArrayAllArgs,
	"TEXTBEFORE":      legacyArrayAllArgs,
	"TEXTAFTER":       legacyArrayAllArgs,
	"VALUETOTEXT":     legacyArrayAllArgs,
	"ARRAYTOTEXT":     legacyArrayAllArgs,
	"MAP":             legacyArrayAllArgs,
	"REDUCE":          legacyArrayAllArgs,
	"SCAN":            legacyArrayAllArgs,
	"BYROW":           legacyArrayAllArgs,
	"BYCOL":           legacyArrayAllArgs,
	"MAKEARRAY":       legacyArrayAllArgs,
	"GROUPBY":         legacyArrayAllArgs,
	"PIVOTBY":         legacyArrayAllArgs,
	"ANCHORARRAY":     legacyArrayAllArgs,
	"TRIMRANGE":       legacyArrayAllArgs,
	"XLOOKUP":         legacyArrayAllArgs,
	"XMATCH":          legacyArrayAllArgs,
	"TEXTJOIN":        legacyArrayAllArgs,
	"CONCAT":          legacyArrayAllArgs,
	"AGGREGATE":       legacyArrayAllArgs,
	"MAXIFS":          legacyArrayAllArgs,
	"MINIFS":          legacyArrayAllArgs,
	"ARRAYFORMULA":    legacyArrayAllArgs,
	"ARRAY_CONSTRAIN": legacyArrayAllArgs,
	"FLATTEN":         legacyArrayAllArgs,
	"PERCENTOF":       legacyArrayAllArgs,
	"STOCKHISTORY":    legacyArrayAllArgs,
}

func legacyArrayContextArg(name string) legacyArrayContext {
	return legacyArrayContextFuncs[name]
}

// legacyRangeOperand collapses a multi-cell range reference used as an
// operand to the implicit-intersection cell, matching legacy Excel formulas.
// Array-context function arguments (SUMPRODUCT, LOOKUP, INDEX, modern
// dynamic-array functions) suspend the conversion.
func (vm *VM) legacyRangeOperand(v Value) Value {
	if !vm.legacyOps || vm.legacySuppress > 0 || v.Ref == nil || v.Span3D || len(v.Areas) > 0 {
		return v
	}
	ref := *v.Ref
	if ref.R1 == ref.R2 && ref.C1 == ref.C2 {
		return v
	}
	return Value{Val: vm.implicitIntersect(v)}
}

// NewVM returns an execution context.
func NewVM(in *intern.Interner, src CellSource) *VM {
	return &VM{
		in:          in,
		src:         src,
		inputLocale: format.InputEN,
		dateSystem:  cell.Date1900,
		now:         time.Now,
		slab:        storage.NewTransientSlab(),
	}
}

// SetDateSystem selects the workbook date epoch used by date functions and
// date formatting.
func (vm *VM) SetDateSystem(sys cell.DateSystem) { vm.dateSystem = sys }

// LookupCacheHits reports the number of exact-match lookup hash cache hits
// accumulated by this VM.
func (vm *VM) LookupCacheHits() uint64 { return vm.lookupHits }

// ResetLookupCacheHits clears the lookup cache hit counter.
func (vm *VM) ResetLookupCacheHits() { vm.lookupHits = 0 }

// Slab exposes the worker-local transient slab used for per-evaluation
// arrays and closures.
func (vm *VM) Slab() *storage.TransientSlab { return vm.slab }

// SetNames installs the defined-name resolver used by OpLoadName.
func (vm *VM) SetNames(nr NameResolver) { vm.names = nr }

// SetTables installs the table resolver used by structured references.
func (vm *VM) SetTables(tr TableResolver) { vm.tables = tr }

// SetColumnarTables installs the resolver used by structured references to
// named columnar tables.
func (vm *VM) SetColumnarTables(r ColumnarTableResolver) { vm.columnarTables = r }

// DateSystem reports the active workbook date epoch.
func (vm *VM) DateSystem() cell.DateSystem { return vm.dateSystem }

// formatSys maps the cell date system to pkg/format's equivalent.
func formatSys(sys cell.DateSystem) format.DateSystem {
	if sys == cell.Date1904 {
		return format.Date1904
	}
	return format.Date1900
}

// SetInputLocale configures localized numeric-text parsing, NUMBERVALUE
// defaults, and locale-aware case conversion.
func (vm *VM) SetInputLocale(loc format.InputLocale) { vm.inputLocale = loc }

// SetClock injects a deterministic clock for TODAY and NOW.
func (vm *VM) SetClock(clock func() time.Time) {
	if clock != nil {
		vm.now = clock
	}
}

// SetContext installs a cancellation context. Long-running evaluation polls it
// cooperatively and aborts with the context error.
func (vm *VM) SetContext(ctx context.Context) { vm.ctx = ctx }

// EnableLocalInterning routes newly allocated string handles into a per-VM
// table flagged with localStrFlag, letting the engine's coordinator intern
// results in deterministic coordinate order after parallel evaluation.
func (vm *VM) EnableLocalInterning() {
	if vm.localStrings == nil {
		vm.localStrings = []string{}
	}
}

// ResetLocalStrings clears the per-VM local string table.
func (vm *VM) ResetLocalStrings() { vm.localStrings = vm.localStrings[:0] }

// LocalStrings exposes the per-VM local string table for handle translation.
func (vm *VM) LocalStrings() []string { return vm.localStrings }

// checkCancel reports a pending context cancellation, if any.
func (vm *VM) checkCancel() error {
	if vm.ctx == nil {
		return nil
	}
	select {
	case <-vm.ctx.Done():
		return vm.ctx.Err()
	default:
		return nil
	}
}

// pollCancel records cancellation for code paths whose signature cannot return
// an error; the bytecode loop notices vm.aborted and unwinds with the error.
func (vm *VM) pollCancel() bool {
	if err := vm.checkCancel(); err != nil {
		if vm.aborted == nil {
			vm.aborted = err
		}
		return true
	}
	return false
}

// SetWaveNow pins TODAY/NOW to t for all subsequent Run calls until the next
// call. A recalculation wave uses this so every cell observes one timestamp.
func (vm *VM) SetWaveNow(t time.Time) {
	vm.waveNow = t
	vm.hasWaveNow = true
	vm.waveLocal = false
}

// DynamicDeps returns the references resolved by reference-returning calls
// (OFFSET, INDIRECT) during the most recent Run.
func (vm *VM) DynamicDeps() []RangeRect {
	if len(vm.dynamicDeps) == 0 {
		return nil
	}
	return append([]RangeRect(nil), vm.dynamicDeps...)
}

// SetCurrentCell records the cell a formula is being evaluated in, enabling
// zero-argument ROW/COLUMN and relative R1C1 references in INDIRECT.
func (vm *VM) SetCurrentCell(c cell.Coord) {
	vm.cur = c
	vm.hasCur = true
}

func (vm *VM) currentCell() (cell.Coord, bool) { return vm.cur, vm.hasCur }

func (vm *VM) resolve(id uint32) string {
	if vm.localStrings != nil && id&localStrFlag != 0 {
		idx := id &^ localStrFlag
		if int(idx) < len(vm.localStrings) {
			return vm.localStrings[idx]
		}
		return ""
	}
	return vm.in.Get(id)
}

func (vm *VM) push(v Value) { vm.stack = append(vm.stack, v) }

func (vm *VM) pop() Value {
	v := vm.stack[len(vm.stack)-1]
	vm.stack = vm.stack[:len(vm.stack)-1]
	return v
}

// scalar dereferences a reference to its top-left cell; scalars pass through.
// An array in scalar context yields its top-left element.
func (vm *VM) scalar(v Value) cell.CellValue {
	if v.Span3D {
		return cell.NewError(cell.ErrValue)
	}
	if v.Ref == nil {
		if v.Val.Type == cell.TypeArray {
			if arr := vm.arrayOf(v.Val); arr != nil && len(arr.Data) > 0 {
				return arr.Data[0]
			}
			return cell.NewError(cell.ErrValue)
		}
		return v.Val
	}
	return vm.src.CellAt(cell.MakeCoord(v.Ref.Sheet, v.Ref.R1, v.Ref.C1))
}

// eachCell invokes fn for every cell of a reference or array, or once for a
// scalar. Union references visit each area in order, including overlapping
// cells (matching Excel's union semantics).
func (vm *VM) eachCell(v Value, fn func(cell.CellValue)) {
	if len(v.Areas) > 0 {
		for i := range v.Areas {
			vm.scanRect(v.Areas[i], fn)
		}
		return
	}
	if v.Ref != nil {
		vm.scanRect(*v.Ref, fn)
		return
	}
	if v.Val.Type == cell.TypeArray {
		if arr := vm.arrayOf(v.Val); arr != nil {
			for _, c := range arr.Data {
				fn(c)
			}
			return
		}
		fn(cell.NewError(cell.ErrValue))
		return
	}
	fn(v.Val)
}

func (vm *VM) scanRect(rect RangeRect, fn func(cell.CellValue)) {
	if sc, ok := vm.src.(RangeScanner); ok {
		sc.ScanRange(rect.Sheet, rect.R1, rect.C1, rect.R2, rect.C2, fn)
		return
	}
	for r := rect.R1; r <= rect.R2; r++ {
		for col := rect.C1; col <= rect.C2; col++ {
			fn(vm.src.CellAt(cell.MakeCoord(rect.Sheet, r, col)))
		}
	}
}

// implicitIntersect implements the @ operator. Scalars pass through; a
// single-cell reference yields its value; a range intersects the current
// formula cell's row or column. Without a current cell (standalone Evaluate)
// the top-left cell is used.
func (vm *VM) implicitIntersect(v Value) cell.CellValue {
	if v.Span3D {
		return cell.NewError(cell.ErrValue)
	}
	if v.Ref == nil {
		if v.Val.Type == cell.TypeArray {
			return cell.NewError(cell.ErrValue)
		}
		return v.Val
	}
	ref := v.Ref
	if ref.R1 == ref.R2 && ref.C1 == ref.C2 {
		return vm.src.CellAt(cell.MakeCoord(ref.Sheet, ref.R1, ref.C1))
	}
	cur, ok := vm.currentCell()
	if !ok {
		return vm.scalar(v)
	}
	row, col := cur.Row(), cur.Col()
	switch {
	case ref.R1 == ref.R2:
		if col < ref.C1 || col > ref.C2 {
			return cell.NewError(cell.ErrValue)
		}
		return vm.src.CellAt(cell.MakeCoord(ref.Sheet, ref.R1, col))
	case ref.C1 == ref.C2:
		if row < ref.R1 || row > ref.R2 {
			return cell.NewError(cell.ErrValue)
		}
		return vm.src.CellAt(cell.MakeCoord(ref.Sheet, row, ref.C1))
	default:
		if row < ref.R1 || row > ref.R2 || col < ref.C1 || col > ref.C2 {
			return cell.NewError(cell.ErrValue)
		}
		return vm.src.CellAt(cell.MakeCoord(ref.Sheet, row, col))
	}
}

func (vm *VM) constValue(k Const) cell.CellValue {
	switch k.Type {
	case cell.TypeNumber:
		return cell.NewNumber(k.Num)
	case cell.TypeBool:
		return cell.NewBool(k.Bool)
	case cell.TypeString:
		return vm.internString(k.Str)
	case cell.TypeError:
		return cell.NewError(k.Err)
	}
	return cell.NewEmpty()
}

// Run executes the program and returns the final scalar result. Top-level
// array results scalarize to their top-left element until a workbook commits
// spills; use RunRaw to observe an ArrayMatrix result directly.
func (vm *VM) Run(p *Program) (cell.CellValue, error) {
	v, err := vm.RunRaw(p)
	if err != nil {
		return cell.CellValue{}, err
	}
	return vm.Resolve(v), nil
}

// evalFastBinary evaluates a simple `cell op number` program for a numeric
// cell operand; non-numeric operands fall back to the bytecode path.
func (vm *VM) evalFastBinary(p *Program) (Value, bool) {
	a := vm.src.CellAt(p.Refs[p.fastRef])
	if a.Type != cell.TypeNumber {
		return Value{}, false
	}
	x, y := a.Num, p.fastConst
	if p.fastConstLeft {
		x, y = y, x
	}
	var r float64
	ec := cell.ErrNone
	switch p.fastOp {
	case OpAdd:
		r = x + y
	case OpSub:
		r = x - y
	case OpMul:
		r = x * y
	case OpDiv:
		if y == 0 {
			ec = cell.ErrDiv0
		} else {
			r = x / y
		}
	default:
		return Value{}, false
	}
	if ec == cell.ErrNone && !(r <= math.MaxFloat64 && r >= -math.MaxFloat64) {
		ec = cell.ErrNum
	}
	if ec != cell.ErrNone {
		return Value{Val: cell.NewError(ec)}, true
	}
	return Value{Val: cell.NewNumber(r)}, true
}

// RunRaw executes the program and returns the final Value, preserving
// reference, array, and lambda handles for the caller. Handles remain valid
// until the next Run call on this VM.
func (vm *VM) RunRaw(p *Program) (Value, error) {
	if !vm.lookupSourceVersioned() {
		vm.resetLookupCache()
	}
	if p.fastBinary {
		vm.dynamicDeps = vm.dynamicDeps[:0]
		vm.renderHints = vm.renderHints[:0]
		if v, ok := vm.evalFastBinary(p); ok {
			return v, nil
		}
	}
	vm.prog = p
	vm.stack = vm.stack[:0]
	vm.slab.Reset()
	vm.scopes = vm.scopes[:0]
	vm.callDepth = 0
	vm.tailIters = 0
	vm.aborted = nil
	vm.instrCount = 0
	vm.dynamicDeps = vm.dynamicDeps[:0]
	vm.renderHints = vm.renderHints[:0]
	if !vm.hasWaveNow {
		vm.waveNow = vm.clockBase()
		vm.hasWaveNow = true
		vm.waveLocal = true
	}
	if vm.nameStack != nil {
		clear(vm.nameStack)
	}
	vm.nameDepth = 0
	vm.legacySuppress = 0
	vm.resetVolatile()
	v, err := vm.exec(0, len(p.Code))
	if vm.waveLocal {
		vm.hasWaveNow = false
		vm.waveLocal = false
	}
	if err != nil {
		return Value{}, err
	}
	return v, nil
}

// Resolve scalarizes a top-level Value: references and arrays yield their
// top-left element; a bare lambda is rejected with #VALUE! and a nested array
// element with #CALC!.
func (vm *VM) Resolve(v Value) cell.CellValue {
	if v.Ref != nil {
		return vm.scalar(v)
	}
	switch v.Val.Type {
	case cell.TypeOmitted:
		return cell.NewEmpty()
	case cell.TypeLambda:
		return cell.NewError(cell.ErrValue)
	case cell.TypeArray:
		arr := vm.arrayOf(v.Val)
		if arr == nil || len(arr.Data) == 0 {
			return cell.NewError(cell.ErrValue)
		}
		el := arr.Data[0]
		if el.Type == cell.TypeArray {
			return cell.NewError(cell.ErrCalc)
		}
		if el.Type == cell.TypeLambda {
			return cell.NewError(cell.ErrValue)
		}
		return el
	default:
		return v.Val
	}
}

// ArrayMatrixOf returns the ArrayMatrix behind a TypeArray value.
func (vm *VM) ArrayMatrixOf(cv cell.CellValue) *ArrayMatrix {
	return vm.arrayOf(cv)
}

// CanonicalizeString translates a worker-local string handle into a shared
// interner handle using local; shared handles and non-strings pass through.
func CanonicalizeString(v cell.CellValue, local []string, intern func(string) (uint32, bool)) cell.CellValue {
	if v.Type != cell.TypeString || v.Handle&localStrFlag == 0 {
		return v
	}
	idx := v.Handle &^ localStrFlag
	if int(idx) >= len(local) {
		return cell.NewError(cell.ErrValue)
	}
	s := local[idx]
	if s == "" {
		return cell.NewString(0)
	}
	id, ok := intern(s)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewString(id)
}

// evalProgram runs a nested program (a defined-name body) while preserving the
// caller's program pointer.
func (vm *VM) evalProgram(p *Program) (Value, error) {
	saved := vm.prog
	vm.prog = p
	v, err := vm.exec(0, len(p.Code))
	vm.prog = saved
	return v, err
}

// nameLookupSheet is the sheet used to resolve an unqualified name: the
// enclosing name's scope during expansion, otherwise the current cell's sheet.
func (vm *VM) nameLookupSheet() uint16 {
	if vm.hasNameSheet {
		return vm.nameSheet
	}
	if c, ok := vm.currentCell(); ok {
		return c.Sheet()
	}
	return 0
}

// EvalThunk evaluates a compiled argument thunk on demand.
func (vm *VM) EvalThunk(t ArgThunk) (Value, error) {
	return vm.exec(t.Start, t.End)
}

// execFrame is one suspended VM execution frame on the heap-backed call stack.
// Keeping closure call frames here (instead of on the Go stack) lets non-tail
// LAMBDA recursion reach Excel's depth without exhausting the native stack.
type execFrame struct {
	prog   *Program
	end    int
	ip     int
	base   int
	scopes []map[string]Value
	lambda bool
}

// exec runs [start, end) and returns the single value it leaves, restoring the
// operand stack to its entry depth afterwards (so nested thunk evaluation can
// share the stack safely).
func (vm *VM) exec(start, end int) (Value, error) {
	base := len(vm.stack)
	p := vm.prog
	ip := start
	var frames []execFrame
	lambdaFrame := false
	entryProg := vm.prog
	entryScopes := vm.scopes
	entryDepth := vm.callDepth
	defer func() {
		vm.prog = entryProg
		vm.scopes = entryScopes
		vm.callDepth = entryDepth
	}()

	for {
		for ; ip < end; ip++ {
			if vm.aborted != nil {
				return Value{}, vm.aborted
			}
			vm.instrCount++
			if vm.ctx != nil && vm.instrCount&1023 == 0 {
				if err := vm.checkCancel(); err != nil {
					vm.aborted = err
					return Value{}, err
				}
			}
			ins := p.Code[ip]
			switch ins.Op {
			case OpPushConst:
				k := p.Consts[ins.A]
				if k.Type == cell.TypeNumber {
					vm.push(Value{Val: cell.NewNumber(k.Num)})
					break
				}
				vm.push(Value{Val: vm.constValue(k)})

			case OpLoadCell:
				vm.push(Value{Val: vm.src.CellAt(p.Refs[ins.A])})

			case OpLoadRange:
				rect := p.Ranges[ins.A]
				vm.push(Value{Ref: &rect})

			case OpLoadShapeRange:
				rect := p.ShapeRanges[ins.A]
				vm.push(Value{Ref: &rect})

			case OpLoadRange3D:
				rects := p.Ranges3D[ins.A].Rects()
				if len(rects) == 1 {
					r := rects[0]
					vm.push(Value{Ref: &r})
					break
				}
				vm.push(Value{Ref: &rects[0], Areas: rects, Span3D: true})

			case OpLoadExternalRef:
				ref := p.ExternalRefs[ins.A]
				resolver := vm.externalRefs
				if resolver == nil {
					if r, ok := vm.external.(ExternalRefResolver); ok {
						resolver = r
					}
				}
				if resolver == nil {
					vm.push(Value{Val: cell.NewError(cell.ErrRef)})
					break
				}
				out, err := resolver.ResolveExternalRef(ref.Book, ref.Sheet, ref.R1, ref.C1, ref.R2, ref.C2)
				if err != nil {
					vm.push(Value{Val: cell.NewError(cell.ErrRef)})
					break
				}
				shape := RangeRect{R1: ref.R1, C1: ref.C1, R2: ref.R2, C2: ref.C2}
				vm.push(Value{Val: vm.externalResultValue(out), ExternalCache: out.FromCache, ExtShape: &shape})

			case OpAdd, OpSub, OpMul, OpDiv, OpPow:
				top := len(vm.stack)
				b := vm.stack[top-1]
				a := vm.stack[top-2]
				if vm.legacyOps {
					a = vm.legacyRangeOperand(a)
					b = vm.legacyRangeOperand(b)
				}
				if a.Ref == nil && b.Ref == nil && len(a.Areas) == 0 && len(b.Areas) == 0 &&
					a.Val.Type == cell.TypeNumber && b.Val.Type == cell.TypeNumber {
					x, y := a.Val.Num, b.Val.Num
					var r float64
					ec := cell.ErrNone
					switch ins.Op {
					case OpAdd:
						r = x + y
					case OpSub:
						r = x - y
					case OpMul:
						r = x * y
					case OpDiv:
						if y == 0 {
							ec = cell.ErrDiv0
						} else {
							r = x / y
						}
					default:
						r = math.Pow(x, y)
					}
					var res cell.CellValue
					if ec == cell.ErrNone && !(r <= math.MaxFloat64 && r >= -math.MaxFloat64) {
						ec = cell.ErrNum
					}
					if ec != cell.ErrNone {
						res = cell.NewError(ec)
					} else {
						res = cell.NewNumber(r)
					}
					vm.stack[top-2] = Value{Val: res}
					vm.stack = vm.stack[:top-1]
					break
				}
				vm.stack = vm.stack[:top-2]
				apply := func(av, bv cell.CellValue) cell.CellValue {
					av = vm.coerceDateArith(av)
					bv = vm.coerceDateArith(bv)
					switch ins.Op {
					case OpAdd:
						return cell.Add(av, bv, vm.resolve)
					case OpSub:
						return cell.Sub(av, bv, vm.resolve)
					case OpMul:
						return cell.Mul(av, bv, vm.resolve)
					case OpDiv:
						return cell.Div(av, bv, vm.resolve)
					default:
						return cell.Pow(av, bv, vm.resolve)
					}
				}
				if res, lifted := vm.liftBinary(a, b, apply); lifted {
					vm.push(Value{Val: res})
				} else {
					vm.push(Value{Val: apply(vm.scalar(a), vm.scalar(b))})
				}

			case OpConcat:
				b := vm.pop()
				a := vm.pop()
				if vm.legacyOps {
					a = vm.legacyRangeOperand(a)
					b = vm.legacyRangeOperand(b)
				}
				apply := func(av, bv cell.CellValue) cell.CellValue {
					s, ec := cell.ConcatStrings(av, bv, vm.resolve)
					if ec != cell.ErrNone {
						return cell.NewError(ec)
					}
					return vm.internString(s)
				}
				if res, lifted := vm.liftBinary(a, b, apply); lifted {
					vm.push(Value{Val: res})
				} else {
					vm.push(Value{Val: apply(vm.scalar(a), vm.scalar(b))})
				}

			case OpEq, OpNeq, OpLt, OpLte, OpGt, OpGte:
				b := vm.pop()
				a := vm.pop()
				if vm.legacyOps {
					a = vm.legacyRangeOperand(a)
					b = vm.legacyRangeOperand(b)
				}
				apply := func(av, bv cell.CellValue) cell.CellValue {
					switch ins.Op {
					case OpEq:
						eq, ev, e := cell.Equal(av, bv, vm.resolve)
						if e {
							return ev
						}
						return cell.NewBool(eq)
					case OpNeq:
						eq, ev, e := cell.Equal(av, bv, vm.resolve)
						if e {
							return ev
						}
						return cell.NewBool(!eq)
					}
					cmp, ev, hasErr := cell.Compare(av, bv, vm.resolve)
					if hasErr {
						return ev
					}
					switch ins.Op {
					case OpLt:
						return cell.NewBool(cmp < 0)
					case OpLte:
						return cell.NewBool(cmp <= 0)
					case OpGt:
						return cell.NewBool(cmp > 0)
					default:
						return cell.NewBool(cmp >= 0)
					}
				}
				if res, lifted := vm.liftBinary(a, b, apply); lifted {
					vm.push(Value{Val: res})
				} else {
					vm.push(Value{Val: apply(vm.scalar(a), vm.scalar(b))})
				}

			case OpNegate:
				a := vm.pop()
				if vm.legacyOps {
					a = vm.legacyRangeOperand(a)
				}
				apply := func(av cell.CellValue) cell.CellValue {
					return cell.Negate(vm.coerceDateArith(av), vm.resolve)
				}
				if res, lifted := vm.liftUnary(a, apply); lifted {
					vm.push(Value{Val: res})
				} else {
					vm.push(Value{Val: apply(vm.scalar(a))})
				}

			case OpPercent:
				a := vm.pop()
				if vm.legacyOps {
					a = vm.legacyRangeOperand(a)
				}
				apply := func(av cell.CellValue) cell.CellValue {
					return cell.Percent(vm.coerceDateArith(av), vm.resolve)
				}
				if res, lifted := vm.liftUnary(a, apply); lifted {
					vm.push(Value{Val: res})
				} else {
					vm.push(Value{Val: apply(vm.scalar(a))})
				}

			case OpMakeArray:
				rows, cols := int(ins.A), int(ins.B)
				n := rows * cols
				if n > len(vm.stack)-base {
					return Value{}, fmt.Errorf("formula: stack underflow on array constant")
				}
				vals := make([]Value, n)
				copy(vals, vm.stack[len(vm.stack)-n:])
				vm.stack = vm.stack[:len(vm.stack)-n]
				data := make([]cell.CellValue, n)
				for i, v := range vals {
					if v.Ref != nil {
						data[i] = vm.scalar(v)
					} else if v.Val.Type == cell.TypeArray {
						data[i] = cell.NewError(cell.ErrValue)
					} else {
						data[i] = v.Val
					}
				}
				vm.push(Value{Val: vm.newArray(rows, cols, data)})

			case OpIntersect:
				a := vm.pop()
				vm.push(Value{Val: vm.implicitIntersect(a)})

			case OpMakeUnion:
				n := int(ins.A)
				if n <= 0 || n > len(vm.stack)-base {
					return Value{}, fmt.Errorf("formula: invalid union operand count")
				}
				vals := make([]Value, n)
				copy(vals, vm.stack[len(vm.stack)-n:])
				vm.stack = vm.stack[:len(vm.stack)-n]
				var areas []RangeRect
				invalid := false
				for _, v := range vals {
					if len(v.Areas) > 0 {
						// Multi-sheet 3D spans expand to one area per sheet.
						areas = append(areas, v.Areas...)
						continue
					}
					if v.Ref != nil {
						areas = append(areas, *v.Ref)
						continue
					}
					invalid = true
					break
				}
				if invalid || len(areas) == 0 {
					vm.push(Value{Val: cell.NewError(cell.ErrValue)})
					continue
				}
				first := areas[0]
				vm.push(Value{Ref: &first, Areas: areas})

			case OpJump:
				ip = int(ins.A) - 1

			case OpCall:
				argc := int(ins.B)
				if argc > len(vm.stack)-base {
					return Value{}, fmt.Errorf("formula: stack underflow on call")
				}
				args := make([]Value, argc)
				copy(args, vm.stack[len(vm.stack)-argc:])
				vm.stack = vm.stack[:len(vm.stack)-argc]
				fn := builtinByID(uint16(ins.A))
				if fn == nil {
					return Value{}, fmt.Errorf("formula: invalid function id %d", ins.A)
				}
				if !fn.AcceptOmitted {
					for i := range args {
						if args[i].Ref == nil && args[i].Val.Type == cell.TypeOmitted {
							args[i] = Value{Val: cell.NewEmpty()}
						}
					}
				}
				vm.callFunc = uint16(ins.A)
				vm.callPC = ip
				if !fn.ArrayAware {
					if res, lifted := vm.liftCall(fn, args); lifted {
						if vm.aborted != nil {
							return Value{}, vm.aborted
						}
						vm.push(res)
						continue
					}
				}
				if fn.Fn == nil {
					return Value{}, fmt.Errorf("formula: invalid function id %d", ins.A)
				}
				res := fn.Fn(vm, args)
				if vm.aborted != nil {
					return Value{}, vm.aborted
				}
				vm.push(Value{Val: res})

			case OpCallLazy:
				argc := int(ins.C)
				off := int(ins.B)
				if argc < 0 || off < 0 || off+argc > len(p.Thunks) {
					return Value{}, fmt.Errorf("formula: invalid thunk range")
				}
				fn := builtinByID(uint16(ins.A))
				if fn == nil || fn.LazyFn == nil {
					return Value{}, fmt.Errorf("formula: invalid lazy function id %d", ins.A)
				}
				res, err := fn.LazyFn(vm, p.Thunks[off:off+argc])
				if err != nil {
					return Value{}, err
				}
				vm.push(Value{Val: res})

			case OpCallRef:
				argc := int(ins.B)
				if argc > len(vm.stack)-base {
					return Value{}, fmt.Errorf("formula: stack underflow on call")
				}
				args := make([]Value, argc)
				copy(args, vm.stack[len(vm.stack)-argc:])
				vm.stack = vm.stack[:len(vm.stack)-argc]
				fn := builtinByID(uint16(ins.A))
				if fn == nil || fn.RefFn == nil {
					return Value{}, fmt.Errorf("formula: invalid reference function id %d", ins.A)
				}
				res := fn.RefFn(vm, args)
				if res.Ref != nil {
					vm.dynamicDeps = append(vm.dynamicDeps, *res.Ref)
				}
				vm.push(res)

			case OpLoadStructRef:
				ref := p.StructRefs[ins.A]
				cur, hasCur := vm.currentCell()
				ec := cell.ErrName
				if vm.tables != nil {
					rect, rectEC := ResolveStructRef(vm.tables, ref, cur, hasCur)
					if rectEC == cell.ErrNone {
						vm.push(Value{Ref: &rect})
						continue
					}
					ec = rectEC
				}
				if ec == cell.ErrName && vm.columnarTables != nil && ref.Table != "" {
					if b, ok := vm.columnarTables.ResolveColumnarTable(ref.Table); ok {
						val, vec := vm.columnarStructValue(ref, b)
						if vec != cell.ErrNone {
							vm.push(Value{Val: cell.NewError(vec)})
						} else {
							vm.push(val)
						}
						continue
					}
				}
				vm.push(Value{Val: cell.NewError(ec)})

			case OpLegacySuspend:
				vm.legacySuppress++

			case OpLegacyResume:
				if vm.legacySuppress > 0 {
					vm.legacySuppress--
				}

			case OpPushOmitted:
				vm.push(Value{Val: cell.CellValue{Type: cell.TypeOmitted}})

			case OpEnterScope:
				vm.scopes = append(vm.scopes, make(map[string]Value))

			case OpLeaveScope:
				if len(vm.scopes) > 0 {
					vm.scopes = vm.scopes[:len(vm.scopes)-1]
				}

			case OpBindLocal:
				name := p.Locals[ins.A]
				vm.bindLocal(name, vm.pop())

			case OpMakeLambda:
				if int(ins.A) >= len(p.Lambdas) {
					return Value{}, fmt.Errorf("formula: invalid lambda id %d", ins.A)
				}
				def := p.Lambdas[ins.A]
				vm.push(Value{Val: vm.newLambda(def.Params, def.Body, vm.captureScopes())})

			case OpCallClosure:
				argc := int(ins.A)
				if argc+1 > len(vm.stack)-base {
					return Value{}, fmt.Errorf("formula: stack underflow on closure call")
				}
				args := make([]Value, argc)
				copy(args, vm.stack[len(vm.stack)-argc:])
				vm.stack = vm.stack[:len(vm.stack)-argc]
				callee := vm.pop()
				if callee.Ref == nil && callee.Val.Type == cell.TypeError {
					vm.push(Value{Val: callee.Val})
					continue
				}
				if callee.Ref != nil || callee.Val.Type != cell.TypeLambda {
					vm.push(Value{Val: cell.NewError(cell.ErrValue)})
					continue
				}
				if ins.B != 0 {
					// Tail-position closure calls reuse the current frame. The
					// enclosing body is abandoned, so a ready value simply finishes
					// this frame and a closure body continues in place.
					vm.tailIters++
					if vm.tailIters >= MaxTailIterations {
						vm.push(Value{Val: cell.NewError(cell.ErrNum)})
						ip = end
						continue
					}
					if vm.tailIters&63 == 0 {
						if err := vm.checkCancel(); err != nil {
							vm.aborted = err
							return Value{}, err
						}
					}
					call, immediate, done := vm.prepareLambdaCall(callee.Val, args)
					if done {
						vm.push(immediate)
						ip = end
						continue
					}
					if vm.callDepth > maxLambdaCallFrames(call.params) {
						vm.push(Value{Val: cell.NewError(cell.ErrNum)})
						ip = end
						continue
					}
					vm.stack = vm.stack[:base]
					vm.scopes = call.scopes
					p = call.body
					vm.prog = p
					end = len(p.Code)
					ip = -1
					continue
				}
				if vm.tailIters >= MaxTailIterations {
					vm.push(Value{Val: cell.NewError(cell.ErrNum)})
					continue
				}
				call, immediate, done := vm.prepareLambdaCall(callee.Val, args)
				if done {
					vm.push(immediate)
					continue
				}
				nextDepth := vm.callDepth + 1
				if nextDepth > maxLambdaCallFrames(call.params) {
					vm.push(Value{Val: cell.NewError(cell.ErrNum)})
					continue
				}
				frames = append(frames, execFrame{
					prog:   p,
					end:    end,
					ip:     ip + 1,
					base:   base,
					scopes: vm.scopes,
					lambda: lambdaFrame,
				})
				vm.callDepth = nextDepth
				lambdaFrame = true
				base = len(vm.stack)
				vm.scopes = call.scopes
				p = call.body
				vm.prog = p
				end = len(p.Code)
				ip = -1
				continue

			case OpSpillRef:
				a := vm.pop()
				vm.push(vm.resolveSpillRef(a))

			case OpLoadName:
				nr := p.Names[ins.A]
				if lv, ok := vm.lookupLocal(nr.Name); ok {
					vm.push(lv)
					continue
				}
				sheet := vm.nameLookupSheet()
				if nr.Sheet >= 0 {
					sheet = uint16(nr.Sheet)
				}
				var b NameBinding
				var ok bool
				if vm.names != nil {
					b, ok = vm.names.ResolveName(sheet, nr.Name)
				}
				if !ok {
					// A bare table name refers to the table's data body.
					if t, found := vm.resolveBareTable(nr.Name); found {
						vm.push(t)
						continue
					}
					vm.push(Value{Val: cell.NewError(cell.ErrName)})
					continue
				}
				if b.Prog == nil {
					vm.push(Value{Val: cell.NewError(cell.ErrName)})
					continue
				}
				if vm.nameStack[b.Key] {
					vm.push(Value{Val: cell.NewError(cell.ErrName)})
					continue
				}
				if vm.nameDepth >= MaxNestingDepth {
					vm.push(Value{Val: cell.NewError(cell.ErrNum)})
					continue
				}
				if vm.nameStack == nil {
					vm.nameStack = make(map[string]bool)
				}
				vm.nameStack[b.Key] = true
				vm.nameDepth++
				savedSheet, savedHas := vm.nameSheet, vm.hasNameSheet
				vm.nameSheet, vm.hasNameSheet = sheet, true
				v, err := vm.evalProgram(b.Prog)
				vm.nameSheet, vm.hasNameSheet = savedSheet, savedHas
				delete(vm.nameStack, b.Key)
				vm.nameDepth--
				if err != nil {
					return Value{}, err
				}
				vm.push(v)

			case OpHalt:
				ip = end

			default:
				return Value{}, fmt.Errorf("formula: unknown opcode %d", ins.Op)
			}
		}
		// Current frame finished (OpHalt or end of a thunk range).
		if len(vm.stack) <= base {
			return Value{}, fmt.Errorf("formula: program produced no result")
		}
		top := vm.stack[len(vm.stack)-1]
		vm.stack = vm.stack[:base]
		if lambdaFrame {
			vm.callDepth--
			lambdaFrame = false
		}
		if len(frames) == 0 {
			return top, nil
		}
		fr := frames[len(frames)-1]
		frames = frames[:len(frames)-1]
		p = fr.prog
		end = fr.end
		ip = fr.ip
		base = fr.base
		vm.scopes = fr.scopes
		lambdaFrame = fr.lambda
		vm.prog = p
		vm.push(top)
	}
}

// resolveBareTable resolves a bare identifier that is not a defined name as a
// table's data body. found reports whether a table with that name exists.
func (vm *VM) resolveBareTable(name string) (Value, bool) {
	if vm.tables != nil {
		if b, ok := vm.tables.ResolveTable(name); ok {
			rect, ok := ResolveTableData(b)
			if !ok {
				return Value{Val: cell.NewError(cell.ErrRef)}, true
			}
			return Value{Ref: &rect}, true
		}
	}
	if vm.columnarTables != nil {
		if b, ok := vm.columnarTables.ResolveColumnarTable(name); ok {
			v, ec := vm.columnarStructValue(StructRef{Table: name, Item: StructData}, b)
			if ec != cell.ErrNone {
				return Value{Val: cell.NewError(ec)}, true
			}
			return v, true
		}
	}
	return Value{}, false
}

// Evaluate parses, compiles and runs a formula in one call.
func Evaluate(formula string, sheet uint16, src CellSource, in *intern.Interner) (cell.CellValue, error) {
	n, err := Parse(formula, sheet)
	if err != nil {
		return cell.CellValue{}, err
	}
	p, err := Compile(n)
	if err != nil {
		return cell.CellValue{}, err
	}
	return NewVM(in, src).Run(p)
}
