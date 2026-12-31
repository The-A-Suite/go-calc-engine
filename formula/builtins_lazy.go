package formula

import (
	"math"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// lazyScalar evaluates a thunk on demand and dereferences it to a scalar.
func (vm *VM) lazyScalar(t ArgThunk) (cell.CellValue, error) {
	v, err := vm.EvalThunk(t)
	if err != nil {
		return cell.CellValue{}, err
	}
	return vm.scalar(v), nil
}

// ifBranchValue materializes a selected IF branch. An omitted branch argument
// (for example IF(cond,"x",)) yields a blank value in Excel: it displays as 0
// but concatenates as "".
func (vm *VM) ifBranchValue(l liftArg) cell.CellValue {
	if l.arr == nil && l.scalar.Type == cell.TypeOmitted {
		return cell.NewEmpty()
	}
	return vm.materializeLift(l)
}

func builtinIF(vm *VM, th []ArgThunk) (cell.CellValue, error) {
	condArg, err := vm.evalLiftThunk(th[0])
	if err != nil {
		return cell.CellValue{}, err
	}
	if condArg.arr == nil {
		cond := condArg.scalar
		if cond.Type == cell.TypeError {
			return cond, nil
		}
		b, ec := cell.ToBool(cond, vm.resolve)
		if ec != cell.ErrNone {
			return cell.NewError(ec), nil
		}
		if b {
			v, err := vm.evalLiftThunk(th[1])
			if err != nil {
				return cell.CellValue{}, err
			}
			return vm.ifBranchValue(v), nil
		}
		if len(th) >= 3 {
			v, err := vm.evalLiftThunk(th[2])
			if err != nil {
				return cell.CellValue{}, err
			}
			return vm.ifBranchValue(v), nil
		}
		return cell.NewBool(false), nil
	}

	trueArg, err := vm.evalLiftThunk(th[1])
	if err != nil {
		return cell.CellValue{}, err
	}
	falseArg := liftArg{scalar: cell.NewBool(false)}
	if len(th) >= 3 {
		falseArg, err = vm.evalLiftThunk(th[2])
		if err != nil {
			return cell.CellValue{}, err
		}
	}
	args := []liftArg{condArg, trueArg, falseArg}
	res := vm.evalLift(args, func(scalars []cell.CellValue) cell.CellValue {
		cond := scalars[0]
		if cond.Type == cell.TypeError {
			return cond
		}
		b, ec := cell.ToBool(cond, vm.resolve)
		if ec != cell.ErrNone {
			return cell.NewError(ec)
		}
		if b {
			return scalars[1]
		}
		return scalars[2]
	})
	return res, nil
}

func builtinIFS(vm *VM, th []ArgThunk) (cell.CellValue, error) {
	if len(th)%2 != 0 {
		return cell.NewError(cell.ErrValue), nil
	}
	for i := 0; i < len(th); i += 2 {
		condArg, err := vm.evalLiftThunk(th[i])
		if err != nil {
			return cell.CellValue{}, err
		}
		if condArg.arr != nil {
			return cell.NewError(cell.ErrValue), nil
		}
		cond := condArg.scalar
		if cond.Type == cell.TypeError {
			return cond, nil
		}
		b, ec := cell.ToBool(cond, vm.resolve)
		if ec != cell.ErrNone {
			return cell.NewError(ec), nil
		}
		if b {
			v, err := vm.evalLiftThunk(th[i+1])
			if err != nil {
				return cell.CellValue{}, err
			}
			return vm.materializeLift(v), nil
		}
	}
	return cell.NewError(cell.ErrNA), nil
}

func builtinIFError(vm *VM, th []ArgThunk) (cell.CellValue, error) {
	return builtinIFErrorMode(vm, th, false)
}

func builtinIFNA(vm *VM, th []ArgThunk) (cell.CellValue, error) {
	return builtinIFErrorMode(vm, th, true)
}

func builtinIFErrorMode(vm *VM, th []ArgThunk, naOnly bool) (cell.CellValue, error) {
	isCaught := func(v cell.CellValue) bool {
		if v.Type != cell.TypeError {
			return false
		}
		return !naOnly || v.Err == cell.ErrNA
	}
	a, err := vm.evalLiftThunk(th[0])
	if err != nil {
		return cell.CellValue{}, err
	}
	if a.arr == nil {
		v := a.scalar
		if !isCaught(v) {
			return v, nil
		}
		b, err := vm.evalLiftThunk(th[1])
		if err != nil {
			return cell.CellValue{}, err
		}
		return vm.materializeLift(b), nil
	}
	b, err := vm.evalLiftThunk(th[1])
	if err != nil {
		return cell.CellValue{}, err
	}
	args := []liftArg{a, b}
	res := vm.evalLift(args, func(scalars []cell.CellValue) cell.CellValue {
		if isCaught(scalars[0]) {
			return scalars[1]
		}
		return scalars[0]
	})
	return res, nil
}

func builtinChoose(vm *VM, th []ArgThunk) (cell.CellValue, error) {
	iv, err := vm.lazyScalar(th[0])
	if err != nil {
		return cell.CellValue{}, err
	}
	if iv.Type == cell.TypeError {
		return iv, nil
	}
	n, ec := cell.ToNumber(iv, vm.resolve)
	if ec != cell.ErrNone {
		return cell.NewError(ec), nil
	}
	idx := int(math.Trunc(n))
	if idx < 1 || idx >= len(th) {
		return cell.NewError(cell.ErrValue), nil
	}
	v, err := vm.evalLiftThunk(th[idx])
	if err != nil {
		return cell.CellValue{}, err
	}
	return vm.materializeLift(v), nil
}

func builtinSwitch(vm *VM, th []ArgThunk) (cell.CellValue, error) {
	exprArg, err := vm.evalLiftThunk(th[0])
	if err != nil {
		return cell.CellValue{}, err
	}
	if exprArg.arr != nil {
		return cell.NewError(cell.ErrValue), nil
	}
	expr := exprArg.scalar
	if expr.Type == cell.TypeError {
		return expr, nil
	}
	i := 1
	for ; i+1 < len(th); i += 2 {
		cv, err := vm.lazyScalar(th[i])
		if err != nil {
			return cell.CellValue{}, err
		}
		eq, ev, hasErr := cell.Equal(expr, cv, vm.resolve)
		if hasErr {
			return ev, nil
		}
		if eq {
			v, err := vm.evalLiftThunk(th[i+1])
			if err != nil {
				return cell.CellValue{}, err
			}
			return vm.materializeLift(v), nil
		}
	}
	if i < len(th) {
		v, err := vm.evalLiftThunk(th[i])
		if err != nil {
			return cell.CellValue{}, err
		}
		return vm.materializeLift(v), nil
	}
	return cell.NewError(cell.ErrNA), nil
}
