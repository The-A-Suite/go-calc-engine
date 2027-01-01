package formula

import "github.com/The-A-Suite/go-calc-engine/cell"

func builtinDate(vm *VM, args []Value) cell.CellValue {
	y, errv := vm.intArg(args[0])
	if errv != nil {
		return *errv
	}
	m, errv := vm.intArg(args[1])
	if errv != nil {
		return *errv
	}
	if m < -32767 || m > 32766 {
		return cell.NewError(cell.ErrNum)
	}
	d, errv := vm.intArg(args[2])
	if errv != nil {
		return *errv
	}
	if d < -32768 || d > 32767 {
		d = 32767
	}
	serial, ec := vm.dateToSerial(y, m, d)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(float64(serial))
}

func builtinYear(vm *VM, args []Value) cell.CellValue  { return datePart(vm, args[0], 0) }
func builtinMonth(vm *VM, args []Value) cell.CellValue { return datePart(vm, args[0], 1) }
func builtinDay(vm *VM, args []Value) cell.CellValue   { return datePart(vm, args[0], 2) }

func datePart(vm *VM, v Value, part int) cell.CellValue {
	f, errv := vm.numOf(v)
	if sv := vm.scalar(v); sv.Type == cell.TypeString {
		if df, ok := parseDateTimeText(vm.resolve(sv.Handle), vm.inputLocale, vm.dateSystem, vm.currentYear()); ok {
			f, errv = df, nil
		}
	}
	if errv != nil {
		return *errv
	}
	y, m, d, ec := vm.serialToDate(f)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	switch part {
	case 0:
		return cell.NewNumber(float64(y))
	case 1:
		return cell.NewNumber(float64(m))
	}
	return cell.NewNumber(float64(d))
}
