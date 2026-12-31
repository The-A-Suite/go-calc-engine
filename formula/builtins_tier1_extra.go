package formula

import (
	"runtime"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// builtinIsRef reports whether the unevaluated argument is a reference.
func builtinIsRef(vm *VM, args []Value) cell.CellValue {
	return cell.NewBool(args[0].Ref != nil || len(args[0].Areas) > 0)
}

// builtinAreas reports the number of areas in a reference. A parenthesized
// union such as (A1:A2,B1:B2) yields one area per operand.
func builtinAreas(vm *VM, args []Value) cell.CellValue {
	if args[0].Span3D {
		return cell.NewNumber(1)
	}
	if n := len(args[0].Areas); n > 0 {
		return cell.NewNumber(float64(n))
	}
	if args[0].Ref != nil {
		return cell.NewNumber(1)
	}
	sv := vm.scalar(args[0])
	if sv.Type == cell.TypeError {
		return sv
	}
	return cell.NewError(cell.ErrValue)
}

// builtinSingle implements SINGLE(value): scalars and single-cell references
// pass through, while ranges use implicit intersection.
func builtinSingle(vm *VM, args []Value) cell.CellValue {
	if args[0].Span3D || len(args[0].Areas) > 1 {
		return cell.NewError(cell.ErrValue)
	}
	if args[0].Ref == nil {
		if vm.isArrayValue(args[0].Val) {
			return cell.NewError(cell.ErrValue)
		}
		return args[0].Val
	}
	ref := *args[0].Ref
	if ref.R1 == ref.R2 && ref.C1 == ref.C2 {
		return vm.src.CellAt(cell.MakeCoord(ref.Sheet, ref.R1, ref.C1))
	}
	return vm.implicitIntersect(args[0])
}

// builtinHyperlink returns the friendly name when supplied, otherwise the
// link location, propagating errors from either argument. Excel renders the
// result as text (a blank link cell yields "", not 0).
func builtinHyperlink(vm *VM, args []Value) cell.CellValue {
	link := vm.scalar(args[0])
	if link.Type == cell.TypeError {
		return link
	}
	chosen := link
	if len(args) >= 2 {
		friendly := vm.scalar(args[1])
		if friendly.Type == cell.TypeError {
			return friendly
		}
		chosen = friendly
	}
	s, ec := cell.ToString(chosen, vm.resolve)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return vm.strResult(s)
}

// builtinInfo implements INFO(type_text) with stable workbook metadata.
func builtinInfo(vm *VM, args []Value) cell.CellValue {
	kind, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "directory":
		return vm.strResult("")
	case "numfile":
		if vm.meta != nil {
			return cell.NewNumber(float64(vm.meta.SheetCount()))
		}
		return cell.NewNumber(1)
	case "origin":
		return vm.strResult("$A$1")
	case "osversion":
		return vm.strResult(runtime.GOOS)
	case "recalc":
		return vm.strResult("Automatic")
	case "release":
		return vm.strResult("16.0")
	case "system":
		return vm.strResult("pcdos")
	case "memavail", "memused", "totmem":
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		switch strings.ToLower(strings.TrimSpace(kind)) {
		case "memused":
			return cell.NewNumber(float64(ms.Alloc))
		case "memavail":
			if ms.Sys > ms.Alloc {
				return cell.NewNumber(float64(ms.Sys - ms.Alloc))
			}
			return cell.NewNumber(0)
		default:
			return cell.NewNumber(float64(ms.Sys))
		}
	default:
		return cell.NewError(cell.ErrValue)
	}
}
