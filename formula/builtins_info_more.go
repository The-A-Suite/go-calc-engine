package formula

import (
	"math"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// builtinXor returns TRUE when an odd number of logical arguments are TRUE.
func builtinXor(vm *VM, args []Value) cell.CellValue {
	seen := false
	odd := false
	var errVal *cell.CellValue

	consume := func(c cell.CellValue, direct bool) {
		if errVal != nil {
			return
		}
		switch c.Type {
		case cell.TypeError:
			e := c
			errVal = &e
		case cell.TypeBool:
			seen = true
			if c.Bool {
				odd = !odd
			}
		case cell.TypeNumber:
			seen = true
			if c.Num != 0 {
				odd = !odd
			}
		case cell.TypeString:
			if !direct {
				return
			}
			b, ec := cell.ToBool(c, vm.resolve)
			if ec != cell.ErrNone {
				e := cell.NewError(ec)
				errVal = &e
				return
			}
			seen = true
			if b {
				odd = !odd
			}
		}
	}

	for _, arg := range args {
		if arg.Ref != nil || vm.isArrayValue(arg.Val) {
			vm.eachCell(arg, func(c cell.CellValue) { consume(c, false) })
		} else {
			consume(arg.Val, true)
		}
		if errVal != nil {
			return *errVal
		}
	}
	if !seen {
		return cell.NewError(cell.ErrValue)
	}
	return cell.NewBool(odd)
}

func builtinIsEven(vm *VM, args []Value) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewBool(math.Mod(math.Trunc(f), 2) == 0)
}

func builtinIsOdd(vm *VM, args []Value) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewBool(math.Mod(math.Trunc(f), 2) != 0)
}

// builtinN implements N(value): numbers pass through, logicals become 1/0,
// text and blanks become 0, and errors propagate.
func builtinN(vm *VM, args []Value) cell.CellValue {
	c := vm.scalar(args[0])
	switch c.Type {
	case cell.TypeError:
		return c
	case cell.TypeNumber:
		return c
	case cell.TypeBool:
		if c.Bool {
			return cell.NewNumber(1)
		}
		return cell.NewNumber(0)
	}
	return cell.NewNumber(0)
}

func builtinNA(vm *VM, args []Value) cell.CellValue {
	return cell.NewError(cell.ErrNA)
}

// builtinType reports Excel's TYPE code: 1 number, 2 text, 4 logical,
// 16 error, 64 array or multi-cell reference, and 128 compound data (LAMBDA
// or rich-value entity). A single-cell reference reports the cell value's
// type.
func builtinType(vm *VM, args []Value) cell.CellValue {
	v := args[0]
	if v.Ref != nil {
		rect := *v.Ref
		if rect.R2 != rect.R1 || rect.C2 != rect.C1 || len(v.Areas) > 1 || v.Span3D {
			return cell.NewNumber(64)
		}
	}
	if vm.isArrayValue(v.Val) {
		return cell.NewNumber(64)
	}
	c := vm.scalar(v)
	switch c.Type {
	case cell.TypeEmpty, cell.TypeNumber, cell.TypeOmitted:
		return cell.NewNumber(1)
	case cell.TypeString:
		return cell.NewNumber(2)
	case cell.TypeBool:
		return cell.NewNumber(4)
	case cell.TypeError:
		return cell.NewNumber(16)
	case cell.TypeArray, cell.TypeReference:
		return cell.NewNumber(64)
	case cell.TypeLambda, cell.TypeEntity:
		return cell.NewNumber(128)
	}
	return cell.NewNumber(1)
}

// builtinErrorType maps an error value to Excel's ERROR.TYPE code.
func builtinErrorType(vm *VM, args []Value) cell.CellValue {
	c := vm.scalar(args[0])
	if c.Type != cell.TypeError {
		return cell.NewError(cell.ErrNA)
	}
	switch c.Err {
	case cell.ErrNull:
		return cell.NewNumber(1)
	case cell.ErrDiv0:
		return cell.NewNumber(2)
	case cell.ErrValue:
		return cell.NewNumber(3)
	case cell.ErrRef:
		return cell.NewNumber(4)
	case cell.ErrName:
		return cell.NewNumber(5)
	case cell.ErrNum:
		return cell.NewNumber(6)
	case cell.ErrNA:
		return cell.NewNumber(7)
	case cell.ErrGettingData:
		return cell.NewNumber(8)
	}
	return cell.NewError(cell.ErrNA)
}
