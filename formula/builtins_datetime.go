package formula

import (
	"math"
	"strings"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// weekdayIndexFor maps a day serial in sys to Excel's weekday: 0 = Sunday,
// with serial 1 (1900-01-01) treated as Sunday and the phantom day 60 as
// Wednesday. In the 1904 system serial 0 (1904-01-01) is Friday.
func weekdayIndexFor(sys cell.DateSystem, serial int64) int {
	if sys == cell.Date1904 {
		serial += cell.Serial1904Offset
	}
	return int(((serial-1)%7 + 7) % 7)
}

func (vm *VM) serialToDate(serial float64) (y, m, d int, ec cell.ErrorCode) {
	return cell.SerialToDateSys(vm.dateSystem, serial)
}

func (vm *VM) dateToSerial(y, m, d int) (int, cell.ErrorCode) {
	return cell.DateToSerialSys(vm.dateSystem, y, m, d)
}

// serialDate extracts a calendar date, reporting whether serial is valid in
// the active workbook date system.
func (vm *VM) serialDate(serial float64) (y, m, d int, ok bool) {
	y, m, d, ec := vm.serialToDate(math.Floor(serial))
	return y, m, d, ec == cell.ErrNone
}

func builtinWeekday(vm *VM, args []Value) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if f < 0 {
		return cell.NewError(cell.ErrNum)
	}
	if _, _, _, ec := vm.serialToDate(f); ec != cell.ErrNone {
		return cell.NewError(cell.ErrNum)
	}
	wd := weekdayIndexFor(vm.dateSystem, int64(math.Floor(f))) + 1 // 1 = Sunday .. 7 = Saturday

	typ := 1
	if len(args) >= 2 {
		t, errv := vm.intArg(args[1])
		if errv != nil {
			return *errv
		}
		typ = t
	}
	switch typ {
	case 1:
		return cell.NewNumber(float64(wd))
	case 2, 11:
		return cell.NewNumber(float64((wd+5)%7 + 1)) // Monday = 1
	case 3:
		return cell.NewNumber(float64((wd + 5) % 7)) // Monday = 0
	case 12, 13, 14, 15, 16, 17:
		start := typ - 10 // 1 = Monday, ..., 7 = Sunday
		startWd := start%7 + 1
		return cell.NewNumber(float64((wd-startWd+7)%7 + 1))
	}
	return cell.NewError(cell.ErrNum)
}

func daysInMonth(y, m int) int {
	return time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func floorDivInt(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// shiftMonths moves a date by whole months, clamping the day to the target
// month's length.
func (vm *VM) shiftMonths(serial, months float64, endOfMonth bool) (int, cell.ErrorCode) {
	y, m, d, ok := vm.serialDate(serial)
	if !ok {
		return 0, cell.ErrNum
	}
	total := y*12 + (m - 1) + int(math.Trunc(months))
	ny := floorDivInt(total, 12)
	nm := total - ny*12 + 1
	if ny < 1900 || ny > 9999 {
		return 0, cell.ErrNum
	}
	if endOfMonth {
		d = daysInMonth(ny, nm)
	} else if last := daysInMonth(ny, nm); d > last {
		d = last
	}
	out, ec := vm.dateToSerial(ny, nm, d)
	if ec != cell.ErrNone {
		return 0, cell.ErrNum
	}
	return out, cell.ErrNone
}

func builtinEdate(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	months, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	out, ec := vm.shiftMonths(s, months, false)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(float64(out))
}

func builtinEomonth(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	months, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	out, ec := vm.shiftMonths(s, months, true)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(float64(out))
}

func builtinDays(vm *VM, args []Value) cell.CellValue {
	end, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	start, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if _, _, _, ok := vm.serialDate(end); !ok {
		return cell.NewError(cell.ErrNum)
	}
	if _, _, _, ok := vm.serialDate(start); !ok {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(math.Floor(end) - math.Floor(start))
}

// holidaySet collects whole-day serials from holiday arguments.
func (vm *VM) holidaySet(args []Value) (map[int64]bool, *cell.CellValue) {
	set := make(map[int64]bool)
	for _, arg := range args {
		nums, errp := vm.statNumbers([]Value{arg})
		if errp != nil {
			return nil, errp
		}
		for _, n := range nums {
			if n >= 0 {
				set[int64(math.Floor(n))] = true
			}
		}
	}
	return set, nil
}

func builtinNetworkDays(vm *VM, args []Value) cell.CellValue {
	if res, lifted := vm.liftSelected(args, []int{0, 1}, func(sargs []Value) cell.CellValue {
		return builtinNetworkDaysOne(vm, sargs)
	}); lifted {
		return res
	}
	return builtinNetworkDaysOne(vm, args)
}

func builtinNetworkDaysOne(vm *VM, args []Value) cell.CellValue {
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
	holidays := map[int64]bool{}
	if len(args) >= 3 {
		h, errp := vm.holidaySet(args[2:3])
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
		if wd == 0 || wd == 6 {
			continue
		}
		if holidays[n] {
			continue
		}
		count++
	}
	return cell.NewNumber(float64(sign * count))
}

func builtinWorkday(vm *VM, args []Value) cell.CellValue {
	if res, lifted := vm.liftSelected(args, []int{0, 1}, func(sargs []Value) cell.CellValue {
		return builtinWorkdayOne(vm, sargs)
	}); lifted {
		return res
	}
	return builtinWorkdayOne(vm, args)
}

func builtinWorkdayOne(vm *VM, args []Value) cell.CellValue {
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
	// The bound keeps the int conversion below safe and matches the active
	// date system's last valid serial.
	maxSerial := float64(cell.MaxSerialFor(vm.dateSystem))
	if math.IsNaN(days) || math.Abs(days) > maxSerial {
		return cell.NewError(cell.ErrNum)
	}
	holidays := map[int64]bool{}
	if len(args) >= 3 {
		h, errp := vm.holidaySet(args[2:3])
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
		if (wd == 0 || wd == 6) || holidays[cur] {
			continue
		}
		remaining--
	}
	return cell.NewNumber(float64(cur))
}

func builtinTime(vm *VM, args []Value) cell.CellValue {
	h, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	m, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	s, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	if h < 0 || m < 0 || s < 0 {
		return cell.NewError(cell.ErrNum)
	}
	secs := float64(float64(int(math.Trunc(h)))*3600+float64(int(math.Trunc(m)))*60) + s
	secs = math.Mod(secs, 86400)
	return cell.NewNumber(secs / 86400)
}

func timePart(vm *VM, args []Value, part int) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if f < 0 {
		return cell.NewError(cell.ErrNum)
	}
	frac := f - math.Floor(f)
	secs := int(math.Floor(frac*86400 + 1e-7))
	if secs >= 86400 {
		secs -= 86400
	}
	switch part {
	case 0:
		return cell.NewNumber(float64(secs / 3600))
	case 1:
		return cell.NewNumber(float64((secs / 60) % 60))
	}
	return cell.NewNumber(float64(secs % 60))
}

func builtinHour(vm *VM, args []Value) cell.CellValue   { return timePart(vm, args, 0) }
func builtinMinute(vm *VM, args []Value) cell.CellValue { return timePart(vm, args, 1) }
func builtinSecond(vm *VM, args []Value) cell.CellValue { return timePart(vm, args, 2) }

func (vm *VM) clockBase() time.Time {
	if vm.now == nil {
		return time.Now()
	}
	return vm.now()
}

func (vm *VM) clock() time.Time {
	if vm.hasWaveNow {
		return vm.waveNow
	}
	return vm.clockBase()
}

func clockSerial(t time.Time, withTime bool, sys cell.DateSystem) (float64, cell.ErrorCode) {
	y, m, d := t.Date()
	serial, ec := cell.DateToSerialSys(sys, y, int(m), d)
	if ec != cell.ErrNone {
		return 0, ec
	}
	out := float64(serial)
	if withTime {
		h, mi, s := t.Clock()
		out += (float64(h*3600+mi*60+s) + float64(t.Nanosecond())/1e9) / 86400
	}
	return out, cell.ErrNone
}

func builtinToday(vm *VM, args []Value) cell.CellValue {
	serial, ec := clockSerial(vm.clock(), false, vm.dateSystem)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(serial)
}

func builtinNow(vm *VM, args []Value) cell.CellValue {
	serial, ec := clockSerial(vm.clock(), true, vm.dateSystem)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(serial)
}

// builtinDatedif implements DATEDIF(start, end, unit). Excel's "MD" unit keeps
// its historical quirk: a negative day difference is made positive by adding
// the length of the month before the end date, which can yield a negative
// result when the start day is larger than the month length.
func builtinDatedif(vm *VM, args []Value) cell.CellValue {
	start, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	end, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	unit, errv := vm.textOf(args[2])
	if errv != nil {
		return *errv
	}
	sy, sm, sd, ok := vm.serialDate(start)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	ey, em, ed, ok := vm.serialDate(end)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	s := int64(math.Floor(start))
	e := int64(math.Floor(end))
	if s > e {
		return cell.NewError(cell.ErrNum)
	}

	switch strings.ToUpper(strings.TrimSpace(unit)) {
	case "D":
		return cell.NewNumber(float64(e - s))
	case "Y":
		years := ey - sy
		if em < sm || (em == sm && ed < sd) {
			years--
		}
		return cell.NewNumber(float64(years))
	case "M":
		months := (ey-sy)*12 + (em - sm)
		if ed < sd {
			months--
		}
		return cell.NewNumber(float64(months))
	case "MD":
		days := ed - sd
		if days < 0 {
			py, pm := ey, em-1
			if pm == 0 {
				pm = 12
				py--
			}
			days += daysInMonth(py, pm)
		}
		return cell.NewNumber(float64(days))
	case "YM":
		months := em - sm
		if ed < sd {
			months--
		}
		if months < 0 {
			months += 12
		}
		return cell.NewNumber(float64(months))
	case "YD":
		target, ec := vm.dateToSerial(ey, sm, sd)
		if ec != cell.ErrNone || int64(target) > e {
			if ey-1 < 1900 {
				return cell.NewError(cell.ErrNum)
			}
			target, ec = vm.dateToSerial(ey-1, sm, sd)
			if ec != cell.ErrNone {
				return cell.NewError(cell.ErrNum)
			}
		}
		return cell.NewNumber(float64(e - int64(target)))
	}
	return cell.NewError(cell.ErrNum)
}
