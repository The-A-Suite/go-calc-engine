package formula

import (
	"math"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// finArg reads an optional numeric argument, substituting def when absent.
func (vm *VM) finArg(args []Value, i int, def float64) (float64, *cell.CellValue) {
	if i >= len(args) {
		return def, nil
	}
	return vm.numOf(args[i])
}

// finType reads an optional payment-type argument (0 = end, 1 = beginning).
func (vm *VM) finType(args []Value, i int) (int, *cell.CellValue) {
	if i >= len(args) {
		return 0, nil
	}
	t, errv := vm.intArg(args[i])
	if errv != nil {
		return 0, errv
	}
	if t != 0 && t != 1 {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	return t, nil
}

// pmtValue is the shared annuity payment formula.
func pmtValue(rate, nper, pv, fv float64, typ int) (float64, cell.ErrorCode) {
	if rate == 0 {
		if nper == 0 {
			return 0, cell.ErrNum
		}
		return -(pv + fv) / nper, cell.ErrNone
	}
	p := math.Pow(1+rate, nper)
	den := (1 + float64(typ)*rate) * (p - 1)
	if den == 0 {
		return 0, cell.ErrNum
	}
	return -(pv*p + fv) * rate / den, cell.ErrNone
}

// fvValue is the shared future-value formula.
func fvValue(rate, nper, pmt, pv float64, typ int) (float64, cell.ErrorCode) {
	if rate == 0 {
		return -(pv + pmt*nper), cell.ErrNone
	}
	p := math.Pow(1+rate, nper)
	return -(pv*p + pmt*(1+float64(typ)*rate)*(p-1)/rate), cell.ErrNone
}

// pvValue is the shared present-value formula.
func pvValue(rate, nper, pmt, fv float64, typ int) (float64, cell.ErrorCode) {
	if rate == 0 {
		return -(fv + pmt*nper), cell.ErrNone
	}
	p := math.Pow(1+rate, nper)
	if p == 0 {
		return 0, cell.ErrDiv0
	}
	return -(fv + pmt*(1+float64(typ)*rate)*(p-1)/rate) / p, cell.ErrNone
}

// nperValue solves for the number of periods.
func nperValue(rate, pmt, pv, fv float64, typ int) (float64, cell.ErrorCode) {
	if rate == 0 {
		if pmt == 0 {
			return 0, cell.ErrDiv0
		}
		return -(pv + fv) / pmt, cell.ErrNone
	}
	if rate <= -1 {
		return 0, cell.ErrNum
	}
	z := pmt * (1 + float64(typ)*rate) / rate
	num := z - fv
	den := pv + z
	if den == 0 || num == 0 || num/den <= 0 {
		return 0, cell.ErrNum
	}
	n := math.Log(num/den) / math.Log(1+rate)
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, cell.ErrNum
	}
	return n, cell.ErrNone
}

func builtinPmt(vm *VM, args []Value) cell.CellValue {
	rate, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	nper, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	pv, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	fv, errv := vm.finArg(args, 3, 0)
	if errv != nil {
		return *errv
	}
	typ, errv := vm.finType(args, 4)
	if errv != nil {
		return *errv
	}
	out, ec := pmtValue(rate, nper, pv, fv, typ)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

func builtinFv(vm *VM, args []Value) cell.CellValue {
	rate, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	nper, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	pmt, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	pv, errv := vm.finArg(args, 3, 0)
	if errv != nil {
		return *errv
	}
	typ, errv := vm.finType(args, 4)
	if errv != nil {
		return *errv
	}
	out, ec := fvValue(rate, nper, pmt, pv, typ)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

func builtinPv(vm *VM, args []Value) cell.CellValue {
	rate, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	nper, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	pmt, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	fv, errv := vm.finArg(args, 3, 0)
	if errv != nil {
		return *errv
	}
	typ, errv := vm.finType(args, 4)
	if errv != nil {
		return *errv
	}
	out, ec := pvValue(rate, nper, pmt, fv, typ)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

func builtinNper(vm *VM, args []Value) cell.CellValue {
	rate, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	pmt, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	pv, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	fv, errv := vm.finArg(args, 3, 0)
	if errv != nil {
		return *errv
	}
	typ, errv := vm.finType(args, 4)
	if errv != nil {
		return *errv
	}
	out, ec := nperValue(rate, pmt, pv, fv, typ)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

// rateEquation is the balance equation RATE solves for.
func rateEquation(rate, nper, pmt, pv, fv float64, typ int) float64 {
	if rate == 0 {
		return pv + pmt*nper + fv
	}
	p := math.Pow(1+rate, nper)
	return pv*p + pmt*(1+float64(typ)*rate)*(p-1)/rate + fv
}

// confirmsRoot checks that f actually crosses zero at r. Newton can wander to
// a boundary where f merely underflows (for example a "root" pinned at
// rate = -1), which Excel reports as #NUM!.
func confirmsRoot(f func(float64) float64, r float64) bool {
	d := math.Max(1e-6, math.Abs(r)*1e-6)
	lo := r - d
	if lo <= -1 {
		lo = -1 + 1e-9
	}
	yl := f(lo)
	yh := f(r + d)
	if math.IsNaN(yl) || math.IsInf(yl, 0) || math.IsNaN(yh) || math.IsInf(yh, 0) {
		return false
	}
	if f(r) == 0 {
		return true
	}
	return (yl < 0) != (yh < 0)
}

// solveRoot finds a root of f near guess using Newton's method and falls back
// to a bracketed bisection scan when Newton stalls.
func solveRoot(f func(float64) float64, guess float64) (float64, bool) {
	r := guess
	if r <= -1 || math.IsNaN(r) || math.IsInf(r, 0) {
		r = 0.1
	}
	for i := 0; i < 100; i++ {
		y := f(r)
		if math.IsNaN(y) || math.IsInf(y, 0) {
			break
		}
		if math.Abs(y) < 1e-10 && confirmsRoot(f, r) {
			return r, true
		}
		h := math.Max(1e-7, math.Abs(r)*1e-6)
		d := (f(r+h) - f(r-h)) / (2 * h)
		if d == 0 || math.IsNaN(d) || math.IsInf(d, 0) {
			break
		}
		next := r - y/d
		if next <= -1 || math.IsNaN(next) || math.IsInf(next, 0) {
			break
		}
		if math.Abs(next-r) < 1e-12 {
			r = next
			if math.Abs(f(r)) < 1e-7 && confirmsRoot(f, r) {
				return r, true
			}
			break
		}
		r = next
	}

	candidates := []float64{
		-0.999999, -0.99, -0.9, -0.75, -0.5, -0.25, -0.1, -0.01, 0,
		0.01, 0.05, 0.1, 0.2, 0.5, 1, 2, 5, 10, 100, 1000, 1e4, 1e6,
	}
	prevR := candidates[0]
	prevY := f(prevR)
	for _, cr := range candidates[1:] {
		cy := f(cr)
		bad := math.IsNaN(cy) || math.IsInf(cy, 0)
		if !bad && !math.IsNaN(prevY) && !math.IsInf(prevY, 0) && (prevY < 0) != (cy < 0) {
			lo, hi, flo := prevR, cr, prevY
			for i := 0; i < 200; i++ {
				mid := (lo + hi) / 2
				fm := f(mid)
				if math.Abs(fm) < 1e-10 {
					return mid, true
				}
				if (flo < 0) != (fm < 0) {
					hi = mid
				} else {
					lo, flo = mid, fm
				}
			}
			return (lo + hi) / 2, true
		}
		prevR, prevY = cr, cy
	}
	return 0, false
}

func builtinRate(vm *VM, args []Value) cell.CellValue {
	nper, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	pmt, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	pv, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	fv, errv := vm.finArg(args, 3, 0)
	if errv != nil {
		return *errv
	}
	typ, errv := vm.finType(args, 4)
	if errv != nil {
		return *errv
	}
	guess, errv := vm.finArg(args, 5, 0.1)
	if errv != nil {
		return *errv
	}
	if nper <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	out, ok := solveRoot(func(r float64) float64 {
		return rateEquation(r, nper, pmt, pv, fv, typ)
	}, guess)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func builtinNpv(vm *VM, args []Value) cell.CellValue {
	rate, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if rate == -1 {
		return cell.NewError(cell.ErrDiv0)
	}
	nums, errp := vm.statNumbers(args[1:])
	if errp != nil {
		return *errp
	}
	sum := 0.0
	factor := 1.0
	for _, c := range nums {
		factor /= 1 + rate
		sum += c * factor
	}
	return cell.NewNumber(sum)
}

func builtinIrr(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args[0:1])
	if errp != nil {
		return *errp
	}
	if len(nums) == 0 {
		return cell.NewError(cell.ErrNum)
	}
	guess, errv := vm.finArg(args, 1, 0.1)
	if errv != nil {
		return *errv
	}
	hasPos, hasNeg := false, false
	for _, c := range nums {
		if c > 0 {
			hasPos = true
		}
		if c < 0 {
			hasNeg = true
		}
	}
	if !hasPos || !hasNeg {
		return cell.NewError(cell.ErrNum)
	}
	out, ok := solveRoot(func(r float64) float64 {
		sum := 0.0
		factor := 1.0
		for _, c := range nums {
			factor /= 1 + r
			sum += c * factor
		}
		return sum
	}, guess)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

// ipmtValue computes the interest part of the payment for one period.
func ipmtValue(rate float64, per int, nper, pv, fv float64, typ int) (float64, cell.ErrorCode) {
	if per < 1 || float64(per) > nper {
		return 0, cell.ErrNum
	}
	pmt, ec := pmtValue(rate, nper, pv, fv, typ)
	if ec != cell.ErrNone {
		return 0, ec
	}
	if rate == 0 {
		return 0, cell.ErrNone
	}
	if typ == 1 {
		if per == 1 {
			return 0, cell.ErrNone
		}
		k := per - 2
		p := math.Pow(1+rate, float64(k))
		balance := pv*p + pmt*(1+rate)*(p-1)/rate
		return -(balance + pmt) * rate, cell.ErrNone
	}
	p := math.Pow(1+rate, float64(per-1))
	balance := pv*p + pmt*(p-1)/rate
	return -balance * rate, cell.ErrNone
}

func builtinIpmt(vm *VM, args []Value) cell.CellValue {
	rate, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	per, errv := vm.intArg(args[1])
	if errv != nil {
		return *errv
	}
	nper, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	pv, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	fv, errv := vm.finArg(args, 4, 0)
	if errv != nil {
		return *errv
	}
	typ, errv := vm.finType(args, 5)
	if errv != nil {
		return *errv
	}
	out, ec := ipmtValue(rate, per, nper, pv, fv, typ)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

func builtinPpmt(vm *VM, args []Value) cell.CellValue {
	rate, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	per, errv := vm.intArg(args[1])
	if errv != nil {
		return *errv
	}
	nper, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	pv, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	fv, errv := vm.finArg(args, 4, 0)
	if errv != nil {
		return *errv
	}
	typ, errv := vm.finType(args, 5)
	if errv != nil {
		return *errv
	}
	pmt, ec := pmtValue(rate, nper, pv, fv, typ)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	interest, ec := ipmtValue(rate, per, nper, pv, fv, typ)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(pmt - interest)
}
