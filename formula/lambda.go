package formula

import (
	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// MaxTailIterations bounds runaway tail-position closure iteration.
const MaxTailIterations = 1 << 20

// lambdaClosure is the runtime representation of a LAMBDA value. Captured
// bindings are copied by value at closure creation time (§7.1).
type lambdaClosure struct {
	params   []LambdaParam
	body     *Program
	captured map[string]Value
	selfName string
}

// SpillResolver is implemented by workbook sources that know active dynamic
// array spill rectangles. The `#` spill reference operator resolves anchors
// through it.
type SpillResolver interface {
	SpillRange(coord cell.Coord) (RangeRect, bool)
}

func (vm *VM) newLambda(params []LambdaParam, body *Program, captured map[string]Value) cell.CellValue {
	if captured == nil {
		captured = map[string]Value{}
	}
	h := vm.slab.Alloc(&lambdaClosure{
		params:   params,
		body:     body,
		captured: captured,
	})
	return cell.NewSlabValue(cell.TypeLambda, uint32(h))
}

func (vm *VM) lambdaOf(cv cell.CellValue) *lambdaClosure {
	if cv.Type != cell.TypeLambda || cv.Handle == 0 {
		return nil
	}
	obj, ok := vm.slab.TryGet(storage.Handle(cv.Handle))
	if !ok {
		return nil
	}
	clo, _ := obj.(*lambdaClosure)
	return clo
}

func (vm *VM) lookupLocal(name string) (Value, bool) {
	for i := len(vm.scopes) - 1; i >= 0; i-- {
		if v, ok := vm.scopes[i][name]; ok {
			return v, true
		}
	}
	return Value{}, false
}

// captureScopes snapshots every visible lexical binding into one map.
func (vm *VM) captureScopes() map[string]Value {
	out := make(map[string]Value)
	for _, frame := range vm.scopes {
		for k, v := range frame {
			out[k] = v
		}
	}
	return out
}

// bindLocal stores a LET binding in the innermost scope frame. Binding a
// lambda also records its self name so recursive calls resolve through the
// captured environment.
func (vm *VM) bindLocal(name string, v Value) {
	if len(vm.scopes) == 0 {
		vm.scopes = append(vm.scopes, make(map[string]Value))
	}
	vm.scopes[len(vm.scopes)-1][name] = v
	if v.Ref == nil && v.Val.Type == cell.TypeLambda {
		if clo := vm.lambdaOf(v.Val); clo != nil && clo.selfName == "" {
			clo.selfName = name
			clo.captured[name] = v
		}
	}
}

func (vm *VM) omittedValue() Value {
	return Value{Val: cell.CellValue{Type: cell.TypeOmitted}}
}

// MaxLambdaRecursion is the recursion boundary observed in Excel 16.0 for
// non-tail LAMBDA calls: a one-parameter LAMBDA may recurse 5,460 levels
// (5,461 active call frames including the entry call), and each additional
// parameter reduces the limit by one.
const MaxLambdaRecursion = 5460

func maxLambdaCallFrames(params int) int {
	if params < 1 {
		params = 1
	}
	return MaxLambdaRecursion + 2 - params
}

// lambdaCall holds the execution state prepared for a closure body.
type lambdaCall struct {
	body   *Program
	scopes []map[string]Value
	params int
}

// prepareLambdaCall validates a closure invocation and either returns an
// immediate result (partial application or an error value) or the body and
// lexical scopes to execute.
func (vm *VM) prepareLambdaCall(cv cell.CellValue, args []Value) (lambdaCall, Value, bool) {
	clo := vm.lambdaOf(cv)
	if clo == nil {
		return lambdaCall{}, Value{Val: cell.NewError(cell.ErrValue)}, true
	}
	required := 0
	for _, p := range clo.params {
		if !p.Optional {
			required++
		}
	}
	if len(args) < required {
		// Partial application: bind supplied arguments and return a closure
		// over the remaining parameters.
		captured := make(map[string]Value, len(clo.captured)+len(args))
		for k, v := range clo.captured {
			captured[k] = v
		}
		for i, a := range args {
			captured[clo.params[i].Name] = a
		}
		remaining := append([]LambdaParam(nil), clo.params[len(args):]...)
		next := &lambdaClosure{
			params:   remaining,
			body:     clo.body,
			captured: captured,
			selfName: clo.selfName,
		}
		h := vm.slab.Alloc(next)
		return lambdaCall{}, Value{Val: cell.NewSlabValue(cell.TypeLambda, uint32(h))}, true
	}
	if len(args) > len(clo.params) {
		return lambdaCall{}, Value{Val: cell.NewError(cell.ErrValue)}, true
	}
	paramFrame := make(map[string]Value, len(clo.params))
	for i, p := range clo.params {
		if i < len(args) {
			paramFrame[p.Name] = args[i]
		} else {
			paramFrame[p.Name] = vm.omittedValue()
		}
	}
	capturedFrame := clo.captured
	if capturedFrame == nil {
		capturedFrame = map[string]Value{}
	}
	return lambdaCall{
		body:   clo.body,
		scopes: []map[string]Value{capturedFrame, paramFrame},
		params: len(clo.params),
	}, Value{}, false
}

// callLambda invokes (or curries) a closure value from Go-level builtins.
// Direct bytecode closure calls run on the VM's explicit frame stack in exec.
func (vm *VM) callLambda(cv cell.CellValue, args []Value) (Value, error) {
	clo := vm.lambdaOf(cv)
	if clo == nil {
		return Value{Val: cell.NewError(cell.ErrValue)}, nil
	}
	if vm.tailIters&63 == 0 {
		if err := vm.checkCancel(); err != nil {
			return Value{}, err
		}
	}
	savedDepth := vm.callDepth
	vm.callDepth++
	if vm.callDepth > maxLambdaCallFrames(len(clo.params)) || vm.tailIters >= MaxTailIterations {
		vm.callDepth = savedDepth
		return Value{Val: cell.NewError(cell.ErrNum)}, nil
	}
	call, immediate, done := vm.prepareLambdaCall(cv, args)
	if done {
		vm.callDepth = savedDepth
		return immediate, nil
	}
	savedScopes := vm.scopes
	savedProg := vm.prog
	vm.scopes = call.scopes
	vm.prog = call.body
	v, err := vm.exec(0, len(call.body.Code))
	vm.scopes = savedScopes
	vm.prog = savedProg
	vm.callDepth = savedDepth
	return v, err
}

// invokeClosure evaluates a lambda combinator call step. It returns the raw
// Value (arrays and references preserved); callers scalarize when needed.
func (vm *VM) invokeClosure(cv cell.CellValue, args []Value) (Value, error) {
	if cv.Type == cell.TypeError {
		return Value{Val: cv}, nil
	}
	if cv.Type != cell.TypeLambda {
		return Value{Val: cell.NewError(cell.ErrValue)}, nil
	}
	return vm.callLambda(cv, args)
}

// resolveSpillRef implements the postfix `#` operator. A single-cell reference
// resolves its workbook spill footprint; a multi-cell reference is accepted
// when it exactly names an existing spill/CSE footprint; an array value is
// already a spill range and passes through unchanged (so SEQUENCE(3)# and
// LET(x, SEQUENCE(3), SUM(x#)) work).
func (vm *VM) resolveSpillRef(v Value) Value {
	if v.Ref == nil {
		switch v.Val.Type {
		case cell.TypeArray:
			return v
		case cell.TypeError:
			return v
		}
		return Value{Val: cell.NewError(cell.ErrRef)}
	}
	rect := *v.Ref
	single := rect.R1 == rect.R2 && rect.C1 == rect.C2
	anchor := cell.MakeCoord(rect.Sheet, rect.R1, rect.C1)
	if sr, ok := vm.src.(SpillResolver); ok {
		if spill, found := sr.SpillRange(anchor); found {
			if single {
				return Value{Ref: &spill}
			}
			if rect.R1 == spill.R1 && rect.R2 == spill.R2 && rect.C1 == spill.C1 && rect.C2 == spill.C2 {
				return Value{Ref: &spill}
			}
			return Value{Val: cell.NewError(cell.ErrRef)}
		}
	}
	if !single {
		return Value{Val: cell.NewError(cell.ErrRef)}
	}
	if cv := vm.src.CellAt(anchor); cv.Type == cell.TypeError && cv.Err == cell.ErrSpill {
		return Value{Val: cv}
	}
	return Value{Val: cell.NewError(cell.ErrRef)}
}
