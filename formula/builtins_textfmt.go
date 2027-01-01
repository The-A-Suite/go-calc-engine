package formula

import (
	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

// builtinText implements TEXT(value, format_text) using the same renderer as
// cell display: date formats route to format.Date, numeric formats to
// format.Number, and text/logical values use the fourth (text) section.
func builtinText(vm *VM, args []Value) cell.CellValue {
	val := vm.scalar(args[0])
	if val.Type == cell.TypeError {
		return val
	}
	fv := vm.scalar(args[1])
	if fv.Type == cell.TypeError {
		return fv
	}
	pat, ec := cell.ToString(fv, vm.resolve)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}

	switch val.Type {
	case cell.TypeString:
		s := vm.resolve(val.Handle)
		if format.IsDatePattern(pat) {
			if f, ok := parseDateTimeText(s, vm.inputLocale, vm.dateSystem, vm.currentYear()); ok {
				out, err := format.DateLocaleSystem(f, pat, format.English, formatSys(vm.dateSystem))
				if err == nil {
					return vm.strResult(out)
				}
			}
		}
		// Numeric text (including surrounding spaces) is coerced to a number,
		// and date text used with a numeric format becomes its serial value.
		// Non-numeric text falls through to the format's text section.
		var num float64
		haveNum := false
		if f, ec := cell.ToNumber(val, vm.resolve); ec == cell.ErrNone {
			num, haveNum = f, true
		} else if f, ok := parseDateTimeText(s, vm.inputLocale, vm.dateSystem, vm.currentYear()); ok {
			num, haveNum = f, true
		}
		if haveNum {
			var (
				out string
				err error
			)
			if format.IsDatePattern(pat) {
				out, err = format.DateLocaleSystem(num, pat, format.English, formatSys(vm.dateSystem))
			} else {
				out, err = format.Number(num, pat)
			}
			if err != nil {
				return cell.NewError(cell.ErrValue)
			}
			return vm.strResult(out)
		}
		out, err := format.Text(s, pat)
		if err != nil {
			return cell.NewError(cell.ErrValue)
		}
		return vm.strResult(out)
	case cell.TypeBool:
		s, _ := cell.ToString(val, vm.resolve)
		out, err := format.Text(s, pat)
		if err != nil {
			return cell.NewError(cell.ErrValue)
		}
		return vm.strResult(out)
	}

	num, ec := cell.ToNumber(val, vm.resolve)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	var (
		out string
		err error
	)
	if format.IsDatePattern(pat) {
		out, err = format.DateLocaleSystem(num, pat, format.English, formatSys(vm.dateSystem))
	} else {
		out, err = format.Number(num, pat)
	}
	if err != nil {
		return cell.NewError(cell.ErrValue)
	}
	return vm.strResult(out)
}
