package formula

import (
	"errors"
	"fmt"
	"sync"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// ValueSpec is a transport-friendly cell value with plain string text. Hosts
// use it to return values from external-data resolvers and custom functions
// without touching the workbook interner.
type ValueSpec struct {
	Type cell.ValueType
	Num  float64
	Bool bool
	Text string
	Err  cell.ErrorCode
}

func SpecEmpty() ValueSpec                    { return ValueSpec{Type: cell.TypeEmpty} }
func SpecNumber(f float64) ValueSpec          { return ValueSpec{Type: cell.TypeNumber, Num: f} }
func SpecBool(b bool) ValueSpec               { return ValueSpec{Type: cell.TypeBool, Bool: b} }
func SpecString(s string) ValueSpec           { return ValueSpec{Type: cell.TypeString, Text: s} }
func SpecError(code cell.ErrorCode) ValueSpec { return ValueSpec{Type: cell.TypeError, Err: code} }

func (vm *VM) specOf(v cell.CellValue) ValueSpec {
	switch v.Type {
	case cell.TypeNumber:
		return SpecNumber(v.Num)
	case cell.TypeBool:
		return SpecBool(v.Bool)
	case cell.TypeString:
		return SpecString(vm.resolve(v.Handle))
	case cell.TypeError:
		return SpecError(v.Err)
	default:
		return SpecEmpty()
	}
}

func (vm *VM) specOfValue(v Value) ValueSpec {
	return vm.specOf(vm.scalar(v))
}

func (vm *VM) cellFromSpec(s ValueSpec) cell.CellValue {
	switch s.Type {
	case cell.TypeNumber:
		return cell.NewNumber(s.Num)
	case cell.TypeBool:
		return cell.NewBool(s.Bool)
	case cell.TypeString:
		return vm.internString(s.Text)
	case cell.TypeError:
		if s.Err == cell.ErrNone {
			return cell.NewError(cell.ErrValue)
		}
		return cell.NewError(s.Err)
	default:
		return cell.NewEmpty()
	}
}

// ExternalResult is the result of an external-data lookup. Rows, when
// non-nil, supplies a rectangular array result and takes precedence over Value.
type ExternalResult struct {
	Value ValueSpec
	Rows  [][]ValueSpec
	// FromCache marks a result served from a workbook's saved external-link
	// cache (a closed workbook) rather than live data. Excel cannot use such
	// references as criteria ranges, so SUMIF/COUNTIF-family functions return
	// #VALUE! for them; the VM carries this flag into those built-ins.
	FromCache bool
}

// ExternalResolver performs host-provided lookups for Google Sheets-style
// external functions (IMPORTDATA, IMPORTHTML, IMPORTXML, IMPORTFEED,
// IMPORTRANGE, GOOGLEFINANCE, GOOGLETRANSLATE, DETECTLANGUAGE). Returning an
// error surfaces as #CONNECT!.
type ExternalResolver interface {
	ResolveExternal(function string, args []string) (ExternalResult, error)
}

// ExternalRefResolver resolves external workbook references such as
// [Book1.xlsx]Sheet1!A1:B2. Resolvers receive the workbook and sheet names as
// written plus the normalized rectangle; returning an error surfaces #REF!.
type ExternalRefResolver interface {
	ResolveExternalRef(book, sheet string, r1, c1, r2, c2 uint32) (ExternalResult, error)
}

// SetExternalResolver installs the host resolver used by external-data
// functions.
func (vm *VM) SetExternalResolver(r ExternalResolver) { vm.external = r }

// SetPhoneticResolver installs the host resolver used by PHONETIC.
func (vm *VM) SetPhoneticResolver(r PhoneticResolver) { vm.phonetic = r }

// SetExternalRefResolver installs the host resolver used by external workbook
// references. A resolver installed with SetExternalResolver is also consulted
// when it implements ExternalRefResolver.
func (vm *VM) SetExternalRefResolver(r ExternalRefResolver) { vm.externalRefs = r }

func externalArgStrings(vm *VM, args []Value) ([]string, *cell.CellValue) {
	out := make([]string, len(args))
	for i, a := range args {
		if a.Ref == nil && !vm.isArrayValue(a.Val) && (a.Val.Type == cell.TypeEmpty || a.Val.Type == cell.TypeOmitted) {
			out[i] = ""
			continue
		}
		s, errv := vm.textOf(a)
		if errv != nil {
			return nil, errv
		}
		out[i] = s
	}
	return out, nil
}

func externalCall(vm *VM, args []Value, function string) cell.CellValue {
	if vm.external == nil {
		return cell.NewError(cell.ErrConnect)
	}
	strs, errv := externalArgStrings(vm, args)
	if errv != nil {
		return *errv
	}
	res, err := vm.external.ResolveExternal(function, strs)
	if err != nil {
		return cell.NewError(cell.ErrConnect)
	}
	return vm.externalResultValue(res)
}

// externalCallOptional routes a function through the installed ExternalResolver
// when present, allowing host-backed CALL/REGISTER* implementations without
// changing the legacy no-resolver error code.
func externalCallOptional(vm *VM, args []Value, function string, errCode cell.ErrorCode) (cell.CellValue, bool) {
	if vm.external == nil {
		return cell.CellValue{}, false
	}
	strs, errv := externalArgStrings(vm, args)
	if errv != nil {
		return *errv, true
	}
	res, err := vm.external.ResolveExternal(function, strs)
	if err != nil {
		return cell.NewError(errCode), true
	}
	return vm.externalResultValue(res), true
}

// PhoneticResolver supplies reading text for PHONETIC (for example Japanese
// furigana stored by the host). Returning ok=false falls back to the input.
type PhoneticResolver interface {
	ResolvePhonetic(text string) (reading string, ok bool)
}

// externalResultValue converts a resolver's result into a VM cell value.
func (vm *VM) externalResultValue(res ExternalResult) cell.CellValue {
	if res.Rows != nil {
		if len(res.Rows) == 0 || len(res.Rows[0]) == 0 {
			return cell.NewError(cell.ErrCalc)
		}
		rows, cols := len(res.Rows), len(res.Rows[0])
		if errv := vm.matrixLimits(rows, cols); errv != nil {
			return *errv
		}
		data := make([]cell.CellValue, 0, rows*cols)
		for _, row := range res.Rows {
			if len(row) != cols {
				return cell.NewError(cell.ErrValue)
			}
			for _, spec := range row {
				data = append(data, vm.cellFromSpec(spec))
			}
		}
		return vm.newArray(rows, cols, data)
	}
	return vm.cellFromSpec(res.Value)
}

func builtinImportData(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "IMPORTDATA")
}
func builtinImportHTML(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "IMPORTHTML")
}
func builtinImportXML(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "IMPORTXML")
}
func builtinImportFeed(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "IMPORTFEED")
}
func builtinImportRange(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "IMPORTRANGE")
}
func builtinGoogleFinance(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "GOOGLEFINANCE")
}
func builtinGoogleTranslate(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "GOOGLETRANSLATE")
}
func builtinDetectLanguage(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "DETECTLANGUAGE")
}

// CustomFunction is a host-registered scalar function. Arguments arrive as
// resolved ValueSpecs (arrays are scalar-lifted by the VM), and the returned
// ValueSpec is converted back into an engine cell value. Register functions at
// startup before concurrent workbook use.
type CustomFunction struct {
	Name    string
	MinArgs int
	MaxArgs int // -1 = variadic
	Fn      func(args []ValueSpec) (ValueSpec, error)
}

var customMu sync.Mutex

// RegisterFunction registers a host custom function under name. Names are
// case-insensitive and cannot shadow existing built-ins.
func RegisterFunction(cf CustomFunction) error {
	name := normalizeFunctionName(cf.Name)
	if name == "" {
		return fmt.Errorf("formula: custom function name must not be empty")
	}
	if cf.Fn == nil {
		return fmt.Errorf("formula: custom function %q has nil implementation", name)
	}
	if cf.MinArgs < 0 || (cf.MaxArgs >= 0 && cf.MaxArgs < cf.MinArgs) {
		return fmt.Errorf("formula: custom function %q has invalid arity", name)
	}
	customMu.Lock()
	defer customMu.Unlock()
	if _, exists := funcIndex[name]; exists {
		return fmt.Errorf("formula: function %q is already registered", name)
	}
	fn := cf.Fn
	impl := func(vm *VM, args []Value) cell.CellValue {
		specs := make([]ValueSpec, len(args))
		for i, a := range args {
			specs[i] = vm.specOfValue(a)
		}
		out, err := fn(specs)
		if err != nil {
			return cell.NewError(cell.ErrValue)
		}
		return vm.cellFromSpec(out)
	}
	funcIndex[name] = uint16(len(funcTable))
	funcTable = append(funcTable, Builtin{Name: name, MinArgs: cf.MinArgs, MaxArgs: cf.MaxArgs, Fn: impl})
	return nil
}

func normalizeFunctionName(name string) string {
	var b []byte
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9' && i > 0) || (c == '_' && i > 0) || c == '.' {
			b = append(b, c)
		}
	}
	return string(b)
}

// RenderHint is a UI rendering request recorded by formulas such as IMAGE and
// SPARKLINE. The host renders it; the engine stores the hint in snapshots.
type RenderHint struct {
	Kind  string
	Args  []string
	Range *RangeRect
}

func (vm *VM) addRenderHint(h RenderHint) {
	h.Args = append([]string(nil), h.Args...)
	if h.Range != nil {
		r := *h.Range
		h.Range = &r
	}
	vm.renderHints = append(vm.renderHints, h)
}

// TakeRenderHints returns and clears render hints recorded during the most
// recent RunRaw.
func (vm *VM) TakeRenderHints() []RenderHint {
	out := vm.renderHints
	vm.renderHints = nil
	return out
}

func builtinImage(vm *VM, args []Value) cell.CellValue {
	url, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	strs, errv := externalArgStrings(vm, args)
	if errv != nil {
		return *errv
	}
	vm.addRenderHint(RenderHint{Kind: "image", Args: strs})
	return vm.strResult(url)
}

func builtinSparkline(vm *VM, args []Value) cell.CellValue {
	hint := RenderHint{Kind: "sparkline"}
	if args[0].Ref != nil {
		r := *args[0].Ref
		hint.Range = &r
		for _, a := range args[1:] {
			s, errv := vm.textOf(a)
			if errv != nil {
				return *errv
			}
			hint.Args = append(hint.Args, s)
		}
	} else {
		for _, a := range args {
			if a.Ref != nil {
				r := *a.Ref
				hint.Range = &r
				continue
			}
			s, errv := vm.textOf(a)
			if errv != nil {
				return *errv
			}
			hint.Args = append(hint.Args, s)
		}
	}
	vm.addRenderHint(hint)
	return vm.strResult("")
}

// ErrExternalUnavailable is reserved for hosts that want to classify missing
// external data in their own resolvers.
var ErrExternalUnavailable = errors.New("formula: external data unavailable")
