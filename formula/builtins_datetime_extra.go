package formula

import (
	"math"
	"strings"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func isLeapYear(y int) bool {
	return y%4 == 0 && (y%100 != 0 || y%400 == 0)
}

func daysInYear(y int) int {
	if isLeapYear(y) {
		return 366
	}
	return 365
}

type dateParts struct {
	y, m, d int
}

func (vm *VM) serialParts(serial float64) (dateParts, bool) {
	y, m, d, ok := vm.serialDate(serial)
	return dateParts{y: y, m: m, d: d}, ok
}

func weekStartForReturnType(typ int) (int, bool) {
	switch typ {
	case 1:
		return 0, true // Sunday
	case 2, 11:
		return 1, true // Monday
	case 12:
		return 2, true
	case 13:
		return 3, true
	case 14:
		return 4, true
	case 15:
		return 5, true
	case 16:
		return 6, true
	case 17:
		return 0, true
	}
	return 0, false
}

func isoWeekNumber(y, m, d int) int {
	_, w := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC).ISOWeek()
	return w
}

func builtinWeeknum(vm *VM, args []Value) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	y, m, d, ok := vm.serialDate(f)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	typ := 1
	if len(args) >= 2 {
		t, errv := vm.intArg(args[1])
		if errv != nil {
			return *errv
		}
		typ = t
	}
	if typ == 21 {
		return cell.NewNumber(float64(isoWeekNumber(y, m, d)))
	}
	start, ok := weekStartForReturnType(typ)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	jan1, ec := vm.dateToSerial(y, 1, 1)
	if ec != cell.ErrNone {
		return cell.NewError(cell.ErrNum)
	}
	jan1Wd := weekdayIndexFor(vm.dateSystem, int64(jan1))
	dayOfYear := int(math.Floor(f)) - jan1
	offset := (jan1Wd - start + 7) % 7
	week := (dayOfYear+offset)/7 + 1
	return cell.NewNumber(float64(week))
}

func builtinIsoWeeknum(vm *VM, args []Value) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	y, m, d, ok := vm.serialDate(f)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(float64(isoWeekNumber(y, m, d)))
}

func days360(a, b dateParts, european bool) float64 {
	y1, m1, d1 := a.y, a.m, a.d
	y2, m2, d2 := b.y, b.m, b.d
	origD1, origD2 := d1, d2
	if european {
		if d1 == 31 {
			d1 = 30
		}
		if d2 == 31 {
			d2 = 30
		}
	} else {
		if m1 == 2 && origD1 == daysInMonth(y1, 2) {
			d1 = 30
		}
		if d1 == 31 {
			d1 = 30
		}
		if m2 == 2 && origD2 == daysInMonth(y2, 2) && m1 == 2 && origD1 == daysInMonth(y1, 2) {
			d2 = 30
		}
		if d2 == 31 {
			if d1 == 30 {
				d2 = 30
			} else {
				d2 = 1
				m2++
				if m2 > 12 {
					m2 = 1
					y2++
				}
			}
		}
	}
	return float64(360*(y2-y1) + 30*(m2-m1) + (d2 - d1))
}

func builtinDays360(vm *VM, args []Value) cell.CellValue {
	start, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	end, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	a, ok := vm.serialParts(start)
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	b, ok := vm.serialParts(end)
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	european := false
	if len(args) >= 3 {
		m, ec := cell.ToBool(vm.scalar(args[2]), vm.resolve)
		if ec != cell.ErrNone {
			return cell.NewError(ec)
		}
		european = m
	}
	return cell.NewNumber(days360(a, b, european))
}

func builtinDateValue(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	f, ok := parseDateValueText(s, vm.inputLocale, vm.dateSystem, vm.currentYear())
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	return cell.NewNumber(f)
}

func builtinTimeValue(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	f, ok := parseDateTimeText(strings.TrimSpace(s), vm.inputLocale, vm.dateSystem, vm.currentYear())
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	frac := f - math.Floor(f)
	return cell.NewNumber(frac)
}

func leapDayInInterval(a, b dateParts) bool {
	for y := a.y; y <= b.y; y++ {
		if !isLeapYear(y) {
			continue
		}
		afterStart := y > a.y || (y == a.y && (a.m < 2 || (a.m == 2 && a.d <= 29)))
		beforeEnd := y < b.y || (y == b.y && (b.m > 2 || (b.m == 2 && b.d >= 29)))
		if afterStart && beforeEnd {
			return true
		}
	}
	return false
}

func builtinYearFrac(vm *VM, args []Value) cell.CellValue {
	start, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	end, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	a, ok := vm.serialParts(start)
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	b, ok := vm.serialParts(end)
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	basis := 0
	if len(args) >= 3 {
		v, errv := vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		basis = int(math.Trunc(v))
	}
	if basis < 0 || basis > 4 {
		return cell.NewError(cell.ErrNum)
	}
	startFloor := math.Floor(start)
	endFloor := math.Floor(end)
	sign := 1.0
	if endFloor < startFloor {
		a, b = b, a
		startFloor, endFloor = endFloor, startFloor
		sign = -1
	}
	actual := endFloor - startFloor
	if actual == 0 {
		return cell.NewNumber(0)
	}
	var frac float64
	switch basis {
	case 0:
		frac = days360(a, b, false) / 360
	case 4:
		frac = days360(a, b, true) / 360
	case 2:
		frac = actual / 360
	case 3:
		frac = actual / 365
	case 1:
		var denom float64
		if actual <= 366 {
			if leapDayInInterval(a, b) {
				denom = 366
			} else {
				denom = 365
			}
		} else {
			// Actual/actual spanning more than one year averages the lengths
			// of all calendar years from the start year through the end year
			// inclusive (Excel's YEARFRAC basis-1 rule).
			years := b.y - a.y + 1
			if years < 1 {
				years = 1
			}
			sum := 0
			for y := a.y; y <= b.y; y++ {
				sum += daysInYear(y)
			}
			denom = float64(sum) / float64(years)
		}
		frac = actual / denom
	}
	return cell.NewNumber(sign * frac)
}

// weekendSpec marks weekend weekdays indexed by weekdayIndexFor (0=Sunday).
type weekendSpec [7]bool

func defaultWeekend() weekendSpec {
	var spec weekendSpec
	spec[0] = true
	spec[6] = true
	return spec
}

func parseWeekendValue(vm *VM, v Value) (weekendSpec, cell.ErrorCode) {
	cv := vm.scalar(v)
	if cv.Type == cell.TypeError {
		return weekendSpec{}, cv.Err
	}
	if cv.Type == cell.TypeString {
		s := vm.resolve(cv.Handle)
		if len(s) != 7 {
			return weekendSpec{}, cell.ErrValue
		}
		var spec weekendSpec
		count := 0
		for i := 0; i < 7; i++ {
			switch s[i] {
			case '0':
			case '1':
				wd := (i + 1) % 7 // Monday=1 ... Sunday=0
				spec[wd] = true
				count++
			default:
				return weekendSpec{}, cell.ErrValue
			}
		}
		if count == 7 {
			return weekendSpec{}, cell.ErrValue
		}
		return spec, cell.ErrNone
	}
	f, ec := cell.ToNumber(cv, vm.resolve)
	if ec != cell.ErrNone {
		return weekendSpec{}, cell.ErrValue
	}
	code := int(math.Trunc(f))
	var spec weekendSpec
	switch code {
	case 1:
		spec[0], spec[6] = true, true
	case 2:
		spec[0], spec[1] = true, true
	case 3:
		spec[1], spec[2] = true, true
	case 4:
		spec[2], spec[3] = true, true
	case 5:
		spec[3], spec[4] = true, true
	case 6:
		spec[4], spec[5] = true, true
	case 7:
		spec[5], spec[6] = true, true
	case 11:
		spec[0] = true
	case 12:
		spec[1] = true
	case 13:
		spec[2] = true
	case 14:
		spec[3] = true
	case 15:
		spec[4] = true
	case 16:
		spec[5] = true
	case 17:
		spec[6] = true
	default:
		return weekendSpec{}, cell.ErrNum
	}
	return spec, cell.ErrNone
}

func (vm *VM) weekendArg(args []Value, idx int) (weekendSpec, *cell.CellValue) {
	if len(args) <= idx {
		return defaultWeekend(), nil
	}
	spec, ec := parseWeekendValue(vm, args[idx])
	if ec != cell.ErrNone {
		e := cell.NewError(ec)
		return weekendSpec{}, &e
	}
	return spec, nil
}

func builtinNetworkDaysIntl(vm *VM, args []Value) cell.CellValue {
	if res, lifted := vm.liftSelected(args, []int{0, 1}, func(sargs []Value) cell.CellValue {
		return builtinNetworkDaysIntlOne(vm, sargs)
	}); lifted {
		return res
	}
	return builtinNetworkDaysIntlOne(vm, args)
}

func builtinNetworkDaysIntlOne(vm *VM, args []Value) cell.CellValue {
	start, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	end, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if _, _, _, ok := vm.serialDate(start); !ok {
		return cell.NewError(cell.ErrValue)
	}
	if _, _, _, ok := vm.serialDate(end); !ok {
		return cell.NewError(cell.ErrValue)
	}
	spec, errWeekend := vm.weekendArg(args, 2)
	if errWeekend != nil {
		return *errWeekend
	}
	holidays := map[int64]bool{}
	if len(args) >= 4 {
		h, errp := vm.holidaySet(args[3:4])
		if errp != nil {
			return *errp
		}
		holidays = h
	}
	a, b := int64(math.Floor(start)), int64(math.Floor(end))
	sign := int64(1)
	if a > b {
		a, b = b, a
		sign = -1
	}
	count := int64(0)
	for n := a; n <= b; n++ {
		wd := weekdayIndexFor(vm.dateSystem, n)
		if spec[wd] || holidays[n] {
			continue
		}
		count++
	}
	return cell.NewNumber(float64(sign * count))
}

func builtinWorkdayIntl(vm *VM, args []Value) cell.CellValue {
	if res, lifted := vm.liftSelected(args, []int{0, 1}, func(sargs []Value) cell.CellValue {
		return builtinWorkdayIntlOne(vm, sargs)
	}); lifted {
		return res
	}
	return builtinWorkdayIntlOne(vm, args)
}

func builtinWorkdayIntlOne(vm *VM, args []Value) cell.CellValue {
	start, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	days, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if _, _, _, ok := vm.serialDate(start); !ok {
		return cell.NewError(cell.ErrNum)
	}
	maxSerial := float64(cell.MaxSerialFor(vm.dateSystem))
	if math.IsNaN(days) || math.Abs(days) > maxSerial {
		return cell.NewError(cell.ErrNum)
	}
	spec, errWeekend := vm.weekendArg(args, 2)
	if errWeekend != nil {
		return *errWeekend
	}
	holidays := map[int64]bool{}
	if len(args) >= 4 {
		h, errp := vm.holidaySet(args[3:4])
		if errp != nil {
			return *errp
		}
		holidays = h
	}
	cur := int64(math.Floor(start))
	remaining := int(math.Abs(math.Trunc(days)))
	step := int64(1)
	if days < 0 {
		step = -1
	}
	for remaining > 0 {
		cur += step
		if cur < 0 || cur > int64(cell.MaxSerialFor(vm.dateSystem)) {
			return cell.NewError(cell.ErrNum)
		}
		wd := weekdayIndexFor(vm.dateSystem, cur)
		if spec[wd] || holidays[cur] {
			continue
		}
		remaining--
	}
	return cell.NewNumber(float64(cur))
}
