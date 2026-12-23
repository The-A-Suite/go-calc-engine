package formula

import (
	"math"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func builtinSln(vm *VM, args []Value) cell.CellValue {
	cost, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	salvage, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	life, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	if life == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber((cost - salvage) / life)
}

func builtinSyd(vm *VM, args []Value) cell.CellValue {
	cost, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	salvage, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	life, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	per, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	if life <= 0 || per <= 0 || per > life {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber((cost - salvage) * (life - per + 1) * 2 / (life * (life + 1)))
}

func builtinDB(vm *VM, args []Value) cell.CellValue {
	cost, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	salvage, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	life, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	period, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	month := 12.0
	if len(args) >= 5 {
		month, errv = vm.numOf(args[4])
		if errv != nil {
			return *errv
		}
	}
	if cost < 0 || salvage < 0 || life <= 0 || period <= 0 ||
		month <= 0 || month > 12 || period > life+1 {
		return cell.NewError(cell.ErrNum)
	}
	if cost == 0 {
		if salvage > 0 {
			return cell.NewError(cell.ErrNum)
		}
		return cell.NewNumber(0)
	}
	rate := round3(1 - math.Pow(salvage/cost, 1/life))
	book := cost
	var dep float64
	for i := 1.0; i <= period; i++ {
		if i == 1 {
			dep = cost * rate * month / 12
		} else if i > life {
			dep = book * rate * (12 - month) / 12
		} else {
			dep = book * rate
		}
		book -= dep
	}
	return cell.NewNumber(dep)
}

func round3(x float64) float64 {
	return math.Round(x*1000) / 1000
}

func builtinVdb(vm *VM, args []Value) cell.CellValue {
	cost, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	salvage, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	life, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	startPeriod, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	endPeriod, errv := vm.numOf(args[4])
	if errv != nil {
		return *errv
	}
	factor := 2.0
	if len(args) >= 6 && !argMissing(args, 5) {
		factor, errv = vm.numOf(args[5])
		if errv != nil {
			return *errv
		}
	}
	noSwitch := false
	if len(args) >= 7 && !argMissing(args, 6) {
		b, errb := vm.boolArg(args[6], false)
		if errb != nil {
			return *errb
		}
		noSwitch = b
	}
	if cost < 0 || salvage < 0 || life <= 0 || startPeriod < 0 ||
		endPeriod < startPeriod || endPeriod > life || factor <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	if cost == salvage || endPeriod == startPeriod {
		return cell.NewNumber(0)
	}
	rate := factor / life
	book := cost
	switched := false
	slDep := 0.0
	total := 0.0
	lastPeriod := int(math.Ceil(endPeriod))
	for n := 1; n <= lastPeriod; n++ {
		remaining := life - float64(n-1)
		if remaining <= 0 {
			break
		}
		var dep float64
		if !noSwitch && !switched {
			sl := (book - salvage) / remaining
			ddb := book * rate
			if max := book - salvage; ddb > max {
				ddb = max
			}
			if ddb < 0 {
				ddb = 0
			}
			if sl > ddb {
				switched = true
				slDep = sl
			} else {
				dep = ddb
			}
		} else if switched {
			dep = slDep
		} else {
			dep = book * rate
		}
		if switched {
			dep = slDep
		}
		if max := book - salvage; dep > max {
			dep = max
		}
		if dep < 0 {
			dep = 0
		}
		ovStart := math.Max(startPeriod, float64(n-1))
		ovEnd := math.Min(endPeriod, float64(n))
		if ovEnd > ovStart {
			total += dep * (ovEnd - ovStart)
		}
		book -= dep
	}
	return cell.NewNumber(total)
}

func builtinDDB(vm *VM, args []Value) cell.CellValue {
	cost, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	salvage, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	life, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	period, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	factor := 2.0
	if len(args) >= 5 {
		factor, errv = vm.numOf(args[4])
		if errv != nil {
			return *errv
		}
	}
	if cost < 0 || salvage < 0 || life <= 0 || period < 1 || period > life || factor <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	rate := factor / life
	book := cost
	var dep float64
	last := int(math.Ceil(period))
	for i := 1; i <= last; i++ {
		d := math.Min(book*rate, book-salvage)
		if d < 0 {
			d = 0
		}
		if float64(i) <= period {
			dep = d
			book -= d
		} else {
			dep = d * (period - float64(i-1))
			book -= dep
		}
	}
	return cell.NewNumber(dep)
}

func builtinEffect(vm *VM, args []Value) cell.CellValue {
	nominal, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	npery, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	n := math.Trunc(npery)
	if nominal <= 0 || n < 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(math.Pow(1+nominal/n, n) - 1)
}

func builtinNominal(vm *VM, args []Value) cell.CellValue {
	effect, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	npery, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	n := math.Trunc(npery)
	if effect <= 0 || n < 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(n * (math.Pow(1+effect, 1/n) - 1))
}

func builtinMirr(vm *VM, args []Value) cell.CellValue {
	values, errv := vm.financeSeries(args[0])
	if errv != nil {
		return *errv
	}
	financeRate, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	reinvestRate, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	if financeRate <= -1 || reinvestRate <= -1 {
		return cell.NewError(cell.ErrNum)
	}
	n := len(values)
	if n < 2 {
		return cell.NewError(cell.ErrDiv0)
	}
	hasPos, hasNeg := false, false
	var pv, fv float64
	for i, v := range values {
		switch {
		case v > 0:
			hasPos = true
			fv += v * math.Pow(1+reinvestRate, float64(n-1-i))
		case v < 0:
			hasNeg = true
			pv += v / math.Pow(1+financeRate, float64(i))
		}
	}
	if !hasPos || !hasNeg || pv == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	out := math.Pow(-fv/pv, 1/float64(n-1)) - 1
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

// financeSeries reads a range/array as an ordered numeric series; errors
// propagate, blanks become 0, logicals become 1/0, and other text is #VALUE!.
func (vm *VM) financeSeries(v Value) ([]float64, *cell.CellValue) {
	_, _, vals := vm.rectCells(v)
	out := make([]float64, len(vals))
	for i, c := range vals {
		switch c.Type {
		case cell.TypeError:
			e := c
			return nil, &e
		case cell.TypeNumber:
			out[i] = c.Num
		case cell.TypeEmpty:
			out[i] = 0
		case cell.TypeBool:
			if c.Bool {
				out[i] = 1
			}
		default:
			e := cell.NewError(cell.ErrValue)
			return nil, &e
		}
	}
	return out, nil
}

func xnPv(rate float64, values, dates []float64) (float64, cell.ErrorCode) {
	if rate <= -1 {
		return 0, cell.ErrNum
	}
	if len(values) != len(dates) || len(values) == 0 {
		return 0, cell.ErrNum
	}
	d0 := dates[0]
	sum := 0.0
	for i, v := range values {
		if dates[i] < d0 {
			return 0, cell.ErrNum
		}
		exp := (dates[i] - d0) / 365
		sum += v / math.Pow(1+rate, exp)
	}
	if math.IsNaN(sum) || math.IsInf(sum, 0) {
		return 0, cell.ErrNum
	}
	return sum, cell.ErrNone
}

func builtinXnpv(vm *VM, args []Value) cell.CellValue {
	rate, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	values, errv := vm.financeSeries(args[1])
	if errv != nil {
		return *errv
	}
	dates, errv := vm.financeSeries(args[2])
	if errv != nil {
		return *errv
	}
	out, ec := xnPv(rate, values, dates)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

func builtinXirr(vm *VM, args []Value) cell.CellValue {
	values, errv := vm.financeSeries(args[0])
	if errv != nil {
		return *errv
	}
	dates, errv := vm.financeSeries(args[1])
	if errv != nil {
		return *errv
	}
	if len(values) != len(dates) || len(values) == 0 {
		return cell.NewError(cell.ErrNum)
	}
	guess := 0.1
	if len(args) >= 3 {
		g, errv := vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		guess = g
	}
	d0 := dates[0]
	hasPos, hasNeg := false, false
	for i, v := range values {
		if dates[i] < d0 {
			return cell.NewError(cell.ErrNum)
		}
		if v > 0 {
			hasPos = true
		}
		if v < 0 {
			hasNeg = true
		}
	}
	if !hasPos || !hasNeg {
		return cell.NewError(cell.ErrNum)
	}
	fn := func(rate float64) float64 {
		sum := 0.0
		for i, v := range values {
			sum += v / math.Pow(1+rate, (dates[i]-d0)/365)
		}
		return sum
	}
	out, ok := solveRoot(fn, guess)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}
