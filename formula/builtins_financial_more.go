package formula

import (
	"math"
	"slices"
	"strconv"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func (vm *VM) basisArg(args []Value, idx int) (int, *cell.CellValue) {
	if len(args) <= idx || argMissing(args, idx) {
		return 0, nil
	}
	f, errv := vm.numOf(args[idx])
	if errv != nil {
		return 0, errv
	}
	b := int(math.Trunc(f))
	if b < 0 || b > 4 {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	return b, nil
}

func (vm *VM) freqArg(args []Value, idx int) (int, *cell.CellValue) {
	f, errv := vm.numOf(args[idx])
	if errv != nil {
		return 0, errv
	}
	freq := int(math.Trunc(f))
	if freq != 1 && freq != 2 && freq != 4 {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	return freq, nil
}

type couponSchedule struct {
	pcd, ncd          float64
	num               int
	days, daybs, ncnt float64
}

func (vm *VM) couponDetails(settle, maturity float64, freq, basis int) (couponSchedule, *cell.CellValue) {
	var out couponSchedule
	mp, ok := vm.serialParts(maturity)
	if !ok {
		e := cell.NewError(cell.ErrNum)
		return out, &e
	}
	if _, ok := vm.serialParts(settle); !ok {
		e := cell.NewError(cell.ErrNum)
		return out, &e
	}
	if settle >= maturity {
		e := cell.NewError(cell.ErrNum)
		return out, &e
	}
	eom := mp.d == daysInMonth(mp.y, mp.m)
	stepMonths := 12 / freq
	prev := maturity
	found := false
	for k := 1; k <= 200000; k++ {
		cur, ec := vm.shiftMonths(maturity, -float64(k*stepMonths), eom)
		if ec != cell.ErrNone {
			break
		}
		curF := float64(cur)
		if curF <= settle {
			out.pcd = curF
			out.ncd = prev
			out.num = k
			found = true
			break
		}
		prev = curF
	}
	if !found {
		e := cell.NewError(cell.ErrNum)
		return out, &e
	}
	ap, _ := vm.serialParts(out.pcd)
	as, _ := vm.serialParts(settle)
	an, _ := vm.serialParts(out.ncd)
	switch basis {
	case 0, 2, 4:
		out.days = 360 / float64(freq)
	case 3:
		out.days = 365 / float64(freq)
	default:
		out.days = math.Floor(out.ncd) - math.Floor(out.pcd)
		if out.days <= 0 {
			out.days = 360 / float64(freq)
		}
	}
	switch basis {
	case 0:
		out.daybs = days360(ap, as, false)
	case 4:
		out.daybs = days360(ap, as, true)
	default:
		out.daybs = math.Floor(settle) - math.Floor(out.pcd)
	}
	switch basis {
	case 0:
		out.ncnt = days360(as, an, false)
	case 4:
		out.ncnt = days360(as, an, true)
	default:
		out.ncnt = math.Floor(out.ncd) - math.Floor(settle)
	}
	if out.days <= 0 {
		e := cell.NewError(cell.ErrNum)
		return out, &e
	}
	return out, nil
}

func bondPriceValue(vm *VM, settle, maturity, rate, yld, redemption float64, freq, basis int) (float64, *cell.CellValue) {
	if rate < 0 || redemption <= 0 {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	y := yld / float64(freq)
	if 1+y <= 0 {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	info, errv := vm.couponDetails(settle, maturity, freq, basis)
	if errv != nil {
		return 0, errv
	}
	coupon := 100 * rate / float64(freq)
	aFrac := info.daybs / info.days
	dscFrac := info.ncnt / info.days
	n := info.num
	base := 1 + y
	var price float64
	if n == 1 {
		price = (redemption+coupon)/(1+y*dscFrac) - coupon*aFrac
	} else {
		sum := 0.0
		for k := 1; k <= n; k++ {
			exp := float64(k-1) + dscFrac
			sum += coupon / math.Pow(base, exp)
		}
		sum += redemption / math.Pow(base, float64(n-1)+dscFrac)
		price = sum - coupon*aFrac
	}
	if math.IsNaN(price) || math.IsInf(price, 0) {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	return price, nil
}

func builtinPrice(vm *VM, args []Value) cell.CellValue {
	settle, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	maturity, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	rate, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	yld, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	redemption, errv := vm.numOf(args[4])
	if errv != nil {
		return *errv
	}
	freq, errv := vm.freqArg(args, 5)
	if errv != nil {
		return *errv
	}
	basis, errv := vm.basisArg(args, 6)
	if errv != nil {
		return *errv
	}
	out, errv := bondPriceValue(vm, settle, maturity, rate, yld, redemption, freq, basis)
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(out)
}

func solveYieldGeneric(priceAt func(float64) (float64, bool), target float64, loLimit float64) (float64, bool) {
	lo := loLimit
	flo, ok := priceAt(lo)
	if !ok {
		lo = -0.999
		flo, ok = priceAt(lo)
		if !ok {
			return 0, false
		}
	}
	hi := 1.0
	var fhi float64
	found := false
	for range 80 {
		fhi, ok = priceAt(hi)
		if !ok {
			hi = (lo + hi) / 2
			continue
		}
		if (flo-target)*(fhi-target) <= 0 {
			found = true
			break
		}
		if fhi > target {
			// Try lower yields; expand hi upward while price still above target.
			hi *= 2
			if hi > 1e6 {
				break
			}
			continue
		}
		break
	}
	if !found {
		return 0, false
	}
	a, b := lo, hi
	fa := flo - target
	for range 200 {
		mid := (a + b) / 2
		fm, ok := priceAt(mid)
		if !ok {
			b = mid
			continue
		}
		if math.Abs(fm-target) < 1e-12 {
			return mid, true
		}
		if (fa < 0) != (fm-target < 0) {
			b = mid
		} else {
			a, fa = mid, fm-target
		}
	}
	return (a + b) / 2, true
}

func builtinYield(vm *VM, args []Value) cell.CellValue {
	settle, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	maturity, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	rate, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	pr, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	redemption, errv := vm.numOf(args[4])
	if errv != nil {
		return *errv
	}
	freq, errv := vm.freqArg(args, 5)
	if errv != nil {
		return *errv
	}
	basis, errv := vm.basisArg(args, 6)
	if errv != nil {
		return *errv
	}
	if pr <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	if _, errv := vm.couponDetails(settle, maturity, freq, basis); errv != nil {
		return *errv
	}
	out, ok := solveYieldGeneric(func(y float64) (float64, bool) {
		v, e := bondPriceValue(vm, settle, maturity, rate, y, redemption, freq, basis)
		return v, e == nil
	}, pr, -float64(freq)+1e-6)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func builtinPriceMat(vm *VM, args []Value) cell.CellValue {
	settle, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	maturity, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	issue, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	rate, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	yld, errv := vm.numOf(args[4])
	if errv != nil {
		return *errv
	}
	basis, errv := vm.basisArg(args, 5)
	if errv != nil {
		return *errv
	}
	if issue > settle || settle >= maturity || rate < 0 {
		return cell.NewError(cell.ErrNum)
	}
	yfIM, errv := financialYearFrac(vm, issue, maturity, basis)
	if errv != nil {
		return *errv
	}
	yfSM, errv := financialYearFrac(vm, settle, maturity, basis)
	if errv != nil {
		return *errv
	}
	yfIS, errv := financialYearFrac(vm, issue, settle, basis)
	if errv != nil {
		return *errv
	}
	if yfSM <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	price := (100+100*rate*yfIM)/(1+yld*yfSM) - 100*rate*yfIS
	return cell.NewNumber(price)
}

func builtinYieldMat(vm *VM, args []Value) cell.CellValue {
	settle, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	maturity, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	issue, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	rate, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	pr, errv := vm.numOf(args[4])
	if errv != nil {
		return *errv
	}
	basis, errv := vm.basisArg(args, 5)
	if errv != nil {
		return *errv
	}
	if issue > settle || settle >= maturity || rate < 0 || pr <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	yfIM, errv := financialYearFrac(vm, issue, maturity, basis)
	if errv != nil {
		return *errv
	}
	yfSM, errv := financialYearFrac(vm, settle, maturity, basis)
	if errv != nil {
		return *errv
	}
	yfIS, errv := financialYearFrac(vm, issue, settle, basis)
	if errv != nil {
		return *errv
	}
	denom := pr + 100*rate*yfIS
	if yfSM <= 0 || denom <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	yld := ((100+100*rate*yfIM)/denom - 1) / yfSM
	return cell.NewNumber(yld)
}

func durationValue(vm *VM, args []Value, modified bool) cell.CellValue {
	settle, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	maturity, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	couponRate, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	yld, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	freq, errv := vm.freqArg(args, 4)
	if errv != nil {
		return *errv
	}
	basis, errv := vm.basisArg(args, 5)
	if errv != nil {
		return *errv
	}
	if couponRate < 0 {
		return cell.NewError(cell.ErrNum)
	}
	y := yld / float64(freq)
	if 1+y <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	info, errv := vm.couponDetails(settle, maturity, freq, basis)
	if errv != nil {
		return *errv
	}
	dscFrac := info.ncnt / info.days
	coupon := 100 * couponRate / float64(freq)
	base := 1 + y
	pvSum, weighted := 0.0, 0.0
	for k := 1; k <= info.num; k++ {
		exp := float64(k-1) + dscFrac
		cf := coupon
		if k == info.num {
			cf += 100
		}
		pv := cf / math.Pow(base, exp)
		pvSum += pv
		weighted += pv * (exp / float64(freq))
	}
	if pvSum == 0 {
		return cell.NewError(cell.ErrNum)
	}
	dur := weighted / pvSum
	if modified {
		dur /= base
	}
	return cell.NewNumber(dur)
}

func builtinDuration(vm *VM, args []Value) cell.CellValue {
	return durationValue(vm, args, false)
}

func builtinMDuration(vm *VM, args []Value) cell.CellValue {
	return durationValue(vm, args, true)
}

func couponFunction(vm *VM, args []Value, which int) cell.CellValue {
	settle, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	maturity, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	freq, errv := vm.freqArg(args, 2)
	if errv != nil {
		return *errv
	}
	basis, errv := vm.basisArg(args, 3)
	if errv != nil {
		return *errv
	}
	info, errv := vm.couponDetails(settle, maturity, freq, basis)
	if errv != nil {
		return *errv
	}
	switch which {
	case 0:
		return cell.NewNumber(info.days)
	case 1:
		return cell.NewNumber(info.daybs)
	case 2:
		return cell.NewNumber(info.ncnt)
	case 3:
		return cell.NewNumber(info.ncd)
	case 4:
		return cell.NewNumber(info.pcd)
	default:
		return cell.NewNumber(float64(info.num))
	}
}

func builtinCoupDays(vm *VM, args []Value) cell.CellValue   { return couponFunction(vm, args, 0) }
func builtinCoupDayBS(vm *VM, args []Value) cell.CellValue  { return couponFunction(vm, args, 1) }
func builtinCoupDaysNC(vm *VM, args []Value) cell.CellValue { return couponFunction(vm, args, 2) }
func builtinCoupNCD(vm *VM, args []Value) cell.CellValue    { return couponFunction(vm, args, 3) }
func builtinCoupPCD(vm *VM, args []Value) cell.CellValue    { return couponFunction(vm, args, 4) }
func builtinCoupNum(vm *VM, args []Value) cell.CellValue    { return couponFunction(vm, args, 5) }

func builtinAccrint(vm *VM, args []Value) cell.CellValue {
	issue, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	firstInterest, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	settle, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	rate, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	par, errv := vm.numOf(args[4])
	if errv != nil {
		return *errv
	}
	freq, errv := vm.freqArg(args, 5)
	if errv != nil {
		return *errv
	}
	_ = freq
	basis, errv := vm.basisArg(args, 6)
	if errv != nil {
		return *errv
	}
	calcMethod := true
	if len(args) >= 8 && !argMissing(args, 7) {
		b, errb := vm.boolArg(args[7], true)
		if errb != nil {
			return *errb
		}
		calcMethod = b
	}
	if rate <= 0 || par <= 0 || issue >= settle || firstInterest <= issue {
		return cell.NewError(cell.ErrNum)
	}
	start := issue
	if !calcMethod {
		start = firstInterest
	}
	yf, errv := financialYearFrac(vm, start, settle, basis)
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(par * rate * yf)
}

func builtinAccrintM(vm *VM, args []Value) cell.CellValue {
	issue, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	settle, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	rate, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	par, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	basis, errv := vm.basisArg(args, 4)
	if errv != nil {
		return *errv
	}
	if rate <= 0 || par <= 0 || issue >= settle {
		return cell.NewError(cell.ErrNum)
	}
	yf, errv := financialYearFrac(vm, issue, settle, basis)
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(par * rate * yf)
}

func amorLincValue(vm *VM, args []Value, degressive bool) cell.CellValue {
	cost, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	purchased, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	firstPeriod, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	salvage, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	periodRaw, errv := vm.numOf(args[4])
	if errv != nil {
		return *errv
	}
	rate, errv := vm.numOf(args[5])
	if errv != nil {
		return *errv
	}
	basis, errv := vm.basisArg(args, 6)
	if errv != nil {
		return *errv
	}
	period := math.Trunc(periodRaw)
	if cost <= 0 || salvage < 0 || salvage >= cost || rate <= 0 || period < 0 || purchased > firstPeriod {
		return cell.NewError(cell.ErrNum)
	}
	// Excel's basis 2 is not supported for the French depreciation functions.
	if basis == 2 {
		return cell.NewError(cell.ErrNum)
	}
	frac, errv := financialYearFrac(vm, purchased, firstPeriod, basis)
	if errv != nil {
		return *errv
	}
	dRate := rate
	if degressive {
		life := 1 / rate
		switch {
		case life < 3:
			dRate = rate
		case life < 5:
			dRate = rate * 1.5
		case life <= 6:
			dRate = rate * 2
		default:
			dRate = rate * 2.5
		}
	}
	totalDepreciable := cost - salvage
	firstDep := cost * dRate * frac
	if firstDep > totalDepreciable {
		firstDep = totalDepreciable
	}
	if period == 0 {
		if degressive {
			return cell.NewNumber(math.Round(firstDep))
		}
		return cell.NewNumber(firstDep)
	}
	book := cost - firstDep
	var dep float64
	maxPeriods := int(math.Ceil(1/rate)) + 2
	if int(period) > maxPeriods {
		return cell.NewNumber(0)
	}
	for k := 1; k <= int(period); k++ {
		if degressive {
			dep = book * dRate
		} else {
			dep = cost * rate
		}
		if dep > book-salvage {
			dep = book - salvage
		}
		if dep < 0 {
			dep = 0
		}
		book -= dep
	}
	if degressive {
		return cell.NewNumber(math.Round(dep))
	}
	return cell.NewNumber(dep)
}

func excelRound15(x float64) float64 {
	s := strconv.FormatFloat(x, 'g', 15, 64)
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return v
	}
	return x
}

func excelRound(x float64) float64 {
	r := excelRound15(x)
	return math.Copysign(math.Round(math.Abs(r)), r)
}

// amorDegrcFirstPeriodDays returns the day count and year length Excel's
// AMORDEGRC uses for the first (prorated) period.
func (vm *VM) amorDegrcFirstPeriodDays(start, end float64, basis int) (float64, float64, bool) {
	a, ok := vm.serialParts(start)
	if !ok {
		return 0, 0, false
	}
	b, ok := vm.serialParts(end)
	if !ok {
		return 0, 0, false
	}
	if basis == 1 || basis == 3 {
		sa, sb := math.Floor(start), math.Floor(end)
		if isLeapYear(a.y) && a.m == 2 && a.d >= 28 {
			sa -= float64(a.d - 28)
		}
		if isLeapYear(b.y) && b.m == 2 && b.d >= 28 {
			sb -= float64(b.d - 28)
		}
		yearDays := 365.0
		if basis == 1 && isLeapYear(a.y) {
			yearDays = 366
		}
		return sb - sa, yearDays, true
	}
	startDay, endDay := a.d, b.d
	if basis == 0 {
		isEndOfFebruary := func(d dateParts) bool {
			return d.m == 2 && d.d == daysInMonth(d.y, 2)
		}
		if isEndOfFebruary(b) && isEndOfFebruary(a) {
			endDay = 30
		}
		if endDay == 31 && startDay >= 30 {
			endDay = 30
		}
		if startDay == 31 || isEndOfFebruary(a) {
			startDay = 30
		}
	} else {
		if startDay > 30 {
			startDay = 30
		}
		if endDay > 30 {
			endDay = 30
		}
	}
	days := float64((b.y-a.y)*360 + (b.m-a.m)*30 + (endDay - startDay))
	return days, 360, true
}

const amorSkipThreshold = 10000

type amorSkip struct {
	periods int
	book    float64
}

func skipAmorRegularPeriods(countedPeriod, lastRegular, book, salvage, rate float64) amorSkip {
	periods := int(math.Floor(lastRegular - countedPeriod))
	if periods >= amorSkipThreshold && rate > 0 && rate < 1 && book > salvage && salvage > 0 {
		maxSkip := int(math.Floor(math.Log(salvage/book)/math.Log(1-rate))) - 1
		if maxSkip < periods {
			periods = maxSkip
		}
	}
	if periods < amorSkipThreshold || rate <= 0 || rate >= 1 || book <= salvage {
		return amorSkip{book: book}
	}
	return amorSkip{periods: periods, book: book * math.Pow(1-rate, float64(periods))}
}

func builtinAmorDegrc(vm *VM, args []Value) cell.CellValue {
	cost, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	purchased, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	firstPeriod, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	salvage, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	period, errv := vm.numOf(args[4])
	if errv != nil {
		return *errv
	}
	rate, errv := vm.numOf(args[5])
	if errv != nil {
		return *errv
	}
	basis, errv := vm.basisArg(args, 6)
	if errv != nil {
		return *errv
	}
	if basis == 2 || cost <= 0 || salvage < 0 || cost < salvage ||
		math.Floor(purchased) > math.Floor(firstPeriod) || period < 0 || rate <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	if 1/rate <= 2 {
		return cell.NewError(cell.ErrNum)
	}
	life := math.Ceil(1 / rate)
	if cost == salvage || period > life {
		return cell.NewNumber(0)
	}
	coeff := 2.5
	switch {
	case life <= 4:
		coeff = 1.5
	case life <= 6:
		coeff = 2
	}
	depRate := rate * coeff
	days, yearDays, ok := vm.amorDegrcFirstPeriodDays(purchased, firstPeriod, basis)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	prorated := days / yearDays * depRate * cost
	lastPeriods := life
	if prorated != 0 {
		lastPeriods = life + 1
	}
	firstRaw := prorated
	if firstRaw == 0 {
		firstRaw = cost * depRate
	}
	firstDep := excelRound(math.Min(firstRaw, cost-salvage))
	if period == 0 {
		return cell.NewNumber(firstDep)
	}
	book := cost - firstDep
	r := depRate
	dep := 0.0
	for counted := 2.0; counted <= period+1; counted++ {
		skipped := skipAmorRegularPeriods(counted, math.Min(period+1, lastPeriods-3), book, salvage, r)
		counted += float64(skipped.periods)
		book = skipped.book
		isSecondToLast := math.Abs(lastPeriods-counted-2) < 1e-4
		var scheduled float64
		if isSecondToLast {
			scheduled = book * 0.5
			r = 1
		} else {
			scheduled = r * book
		}
		if book < salvage {
			dep = 0
		} else {
			dep = scheduled
		}
		book -= dep
		if dep == 0 && book <= salvage {
			return cell.NewNumber(0)
		}
	}
	return cell.NewNumber(excelRound(dep))
}

func builtinAmorLinc(vm *VM, args []Value) cell.CellValue {
	return amorLincValue(vm, args, false)
}

// oddPeriodPrice builds a discounted cash-flow price for odd first/last coupon
// schedules using the selected day-count basis.
func oddBondPrice(vm *VM, settle, maturity float64, coupons []float64, dates []float64, accruedStart float64, rate, yld float64, redemption float64, freq, basis int) (float64, *cell.CellValue) {
	y := yld / float64(freq)
	if 1+y <= 0 {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	pv := 0.0
	for i, d := range dates {
		if d <= settle {
			continue
		}
		yf, errv := financialYearFrac(vm, settle, d, basis)
		if errv != nil {
			return 0, errv
		}
		exp := yf * float64(freq)
		cf := coupons[i]
		if d == maturity {
			cf += redemption
		}
		pv += cf / math.Pow(1+y, exp)
	}
	accruedYF, errv := financialYearFrac(vm, accruedStart, settle, basis)
	if errv != nil {
		return 0, errv
	}
	accrued := 100 * rate * accruedYF
	if accrued < 0 {
		accrued = 0
	}
	out := pv - accrued
	if math.IsNaN(out) || math.IsInf(out, 0) {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	return out, nil
}

func oddLastSchedule(vm *VM, settle, maturity, lastInterest float64, rate float64, freq, basis int) ([]float64, []float64, float64, *cell.CellValue) {
	if settle >= maturity || lastInterest >= maturity || lastInterest <= 0 || settle <= 0 || rate < 0 {
		e := cell.NewError(cell.ErrNum)
		return nil, nil, 0, &e
	}
	liParts, ok := vm.serialParts(lastInterest)
	if !ok {
		e := cell.NewError(cell.ErrNum)
		return nil, nil, 0, &e
	}
	eom := liParts.d == daysInMonth(liParts.y, liParts.m)
	stepMonths := 12 / freq
	var dates []float64
	cur := lastInterest
	for k := range 200000 {
		dates = append(dates, cur)
		if cur <= settle {
			break
		}
		next, ec := vm.shiftMonths(lastInterest, -float64((k+1)*stepMonths), eom)
		if ec != cell.ErrNone {
			break
		}
		cur = float64(next)
	}
	// Reverse into ascending order.
	for i, j := 0, len(dates)-1; i < j; i, j = i+1, j-1 {
		dates[i], dates[j] = dates[j], dates[i]
	}
	// Remove any dates at or before settlement (except keep alignment).
	var outDates, coupons []float64
	finalCoupon := 100 * rate * mustYearFrac(vm, lastInterest, maturity, basis)
	for _, d := range dates {
		if d <= settle {
			continue
		}
		outDates = append(outDates, d)
		coupons = append(coupons, 100*rate/float64(freq))
	}
	outDates = append(outDates, maturity)
	coupons = append(coupons, finalCoupon)
	// Accrued from the most recent coupon date at or before settlement.
	accruedStart := lastInterest
	for _, d := range dates {
		if d <= settle && d >= accruedStart {
			accruedStart = d
		}
	}
	if len(dates) > 0 && dates[0] <= settle {
		// Find the latest coupon date <= settlement.
		latest := float64(0)
		for _, d := range dates {
			if d <= settle && d > latest {
				latest = d
			}
		}
		if latest > 0 {
			accruedStart = latest
		}
	}
	return outDates, coupons, accruedStart, nil
}

func mustYearFrac(vm *VM, start, end float64, basis int) float64 {
	yf, errv := financialYearFrac(vm, start, end, basis)
	if errv != nil {
		return 0
	}
	return yf
}

func builtinOddLPrice(vm *VM, args []Value) cell.CellValue {
	settle, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	maturity, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	lastInterest, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	rate, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	yld, errv := vm.numOf(args[4])
	if errv != nil {
		return *errv
	}
	redemption, errv := vm.numOf(args[5])
	if errv != nil {
		return *errv
	}
	freq, errv := vm.freqArg(args, 6)
	if errv != nil {
		return *errv
	}
	basis, errv := vm.basisArg(args, 7)
	if errv != nil {
		return *errv
	}
	dates, coupons, accruedStart, errv := oddLastSchedule(vm, settle, maturity, lastInterest, rate, freq, basis)
	if errv != nil {
		return *errv
	}
	out, errv := oddBondPrice(vm, settle, maturity, coupons, dates, accruedStart, rate, yld, redemption, freq, basis)
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(out)
}

func builtinOddLYield(vm *VM, args []Value) cell.CellValue {
	settle, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	maturity, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	lastInterest, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	rate, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	pr, errv := vm.numOf(args[4])
	if errv != nil {
		return *errv
	}
	redemption, errv := vm.numOf(args[5])
	if errv != nil {
		return *errv
	}
	freq, errv := vm.freqArg(args, 6)
	if errv != nil {
		return *errv
	}
	basis, errv := vm.basisArg(args, 7)
	if errv != nil {
		return *errv
	}
	if pr <= 0 || redemption <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	dates, coupons, accruedStart, errv := oddLastSchedule(vm, settle, maturity, lastInterest, rate, freq, basis)
	if errv != nil {
		return *errv
	}
	out, ok := solveYieldGeneric(func(y float64) (float64, bool) {
		v, e := oddBondPrice(vm, settle, maturity, coupons, dates, accruedStart, rate, y, redemption, freq, basis)
		return v, e == nil
	}, pr, -float64(freq)+1e-6)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func oddFirstSchedule(vm *VM, settle, maturity, issue, firstCoupon, rate float64, freq, basis int) ([]float64, []float64, float64, *cell.CellValue) {
	if settle >= maturity || issue >= firstCoupon || firstCoupon > maturity ||
		issue >= settle || settle >= firstCoupon || rate < 0 {
		e := cell.NewError(cell.ErrNum)
		return nil, nil, 0, &e
	}
	fcParts, ok := vm.serialParts(firstCoupon)
	if !ok {
		e := cell.NewError(cell.ErrNum)
		return nil, nil, 0, &e
	}
	eom := fcParts.d == daysInMonth(fcParts.y, fcParts.m)
	stepMonths := 12 / freq
	var allDates []float64
	cur := firstCoupon
	for k := range 200000 {
		if cur > maturity {
			break
		}
		allDates = append(allDates, cur)
		next, ec := vm.shiftMonths(firstCoupon, float64((k+1)*stepMonths), eom)
		if ec != cell.ErrNone {
			break
		}
		cur = float64(next)
	}
	var dates, coupons []float64
	for _, d := range allDates {
		if d <= settle {
			continue
		}
		cf := 100 * rate / float64(freq)
		if d == firstCoupon {
			cf = 100 * rate * mustYearFrac(vm, issue, firstCoupon, basis)
		}
		if d == maturity {
			cf += 0
		}
		dates = append(dates, d)
		coupons = append(coupons, cf)
	}
	// Final redemption at maturity if maturity was not already a coupon date.
	hasMaturity := slices.Contains(allDates, maturity)
	if !hasMaturity {
		dates = append(dates, maturity)
		coupons = append(coupons, 100*rate/math.Max(1, float64(freq)))
	}
	accruedStart := issue
	for _, d := range allDates {
		if d <= settle && d > accruedStart {
			accruedStart = d
		}
	}
	return dates, coupons, accruedStart, nil
}

func builtinOddFPrice(vm *VM, args []Value) cell.CellValue {
	settle, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	maturity, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	issue, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	firstCoupon, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	rate, errv := vm.numOf(args[4])
	if errv != nil {
		return *errv
	}
	yld, errv := vm.numOf(args[5])
	if errv != nil {
		return *errv
	}
	redemption, errv := vm.numOf(args[6])
	if errv != nil {
		return *errv
	}
	freq, errv := vm.freqArg(args, 7)
	if errv != nil {
		return *errv
	}
	basis, errv := vm.basisArg(args, 8)
	if errv != nil {
		return *errv
	}
	dates, coupons, accruedStart, errv := oddFirstSchedule(vm, settle, maturity, issue, firstCoupon, rate, freq, basis)
	if errv != nil {
		return *errv
	}
	out, errv := oddBondPrice(vm, settle, maturity, coupons, dates, accruedStart, rate, yld, redemption, freq, basis)
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(out)
}

func builtinOddFYield(vm *VM, args []Value) cell.CellValue {
	settle, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	maturity, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	issue, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	firstCoupon, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	rate, errv := vm.numOf(args[4])
	if errv != nil {
		return *errv
	}
	pr, errv := vm.numOf(args[5])
	if errv != nil {
		return *errv
	}
	redemption, errv := vm.numOf(args[6])
	if errv != nil {
		return *errv
	}
	freq, errv := vm.freqArg(args, 7)
	if errv != nil {
		return *errv
	}
	basis, errv := vm.basisArg(args, 8)
	if errv != nil {
		return *errv
	}
	if pr <= 0 || redemption <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	dates, coupons, accruedStart, errv := oddFirstSchedule(vm, settle, maturity, issue, firstCoupon, rate, freq, basis)
	if errv != nil {
		return *errv
	}
	out, ok := solveYieldGeneric(func(y float64) (float64, bool) {
		v, e := oddBondPrice(vm, settle, maturity, coupons, dates, accruedStart, rate, y, redemption, freq, basis)
		return v, e == nil
	}, pr, -float64(freq)+1e-6)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func tbillDays(vm *VM, settle, maturity float64) (float64, *cell.CellValue) {
	if _, ok := vm.serialParts(settle); !ok {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	if _, ok := vm.serialParts(maturity); !ok {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	if settle >= maturity {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	dsm := math.Floor(maturity) - math.Floor(settle)
	if dsm > 365 {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	return dsm, nil
}

func builtinTBillEq(vm *VM, args []Value) cell.CellValue {
	settle, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	maturity, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	discount, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	if discount <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	dsm, errv := tbillDays(vm, settle, maturity)
	if errv != nil {
		return *errv
	}
	den := 360 - discount*dsm
	if den <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(365 * discount / den)
}

func builtinTBillPrice(vm *VM, args []Value) cell.CellValue {
	settle, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	maturity, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	discount, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	if discount <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	dsm, errv := tbillDays(vm, settle, maturity)
	if errv != nil {
		return *errv
	}
	price := 100 * (1 - discount*dsm/360)
	if price <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(price)
}

func builtinTBillYield(vm *VM, args []Value) cell.CellValue {
	settle, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	maturity, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	pr, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	if pr <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	dsm, errv := tbillDays(vm, settle, maturity)
	if errv != nil {
		return *errv
	}
	if dsm == 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber((100 - pr) / pr * 360 / dsm)
}

func cumulativePayment(vm *VM, args []Value, principal bool) cell.CellValue {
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
	startRaw, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	endRaw, errv := vm.numOf(args[4])
	if errv != nil {
		return *errv
	}
	typ, errv := vm.finType(args, 5)
	if errv != nil {
		return *errv
	}
	start, end := int(math.Trunc(startRaw)), int(math.Trunc(endRaw))
	if rate <= 0 || nper <= 0 || pv <= 0 || start < 1 || end < start || float64(end) > nper {
		return cell.NewError(cell.ErrNum)
	}
	pmt, ec := pmtValue(rate, nper, pv, 0, typ)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	sum := 0.0
	for per := start; per <= end; per++ {
		if principal {
			interest, ec := ipmtValue(rate, per, nper, pv, 0, typ)
			if ec != cell.ErrNone {
				return cell.NewError(ec)
			}
			sum += pmt - interest
		} else {
			interest, ec := ipmtValue(rate, per, nper, pv, 0, typ)
			if ec != cell.ErrNone {
				return cell.NewError(ec)
			}
			sum += interest
		}
	}
	return cell.NewNumber(sum)
}

func builtinCumIPMT(vm *VM, args []Value) cell.CellValue {
	return cumulativePayment(vm, args, false)
}

func builtinCumPrinc(vm *VM, args []Value) cell.CellValue {
	return cumulativePayment(vm, args, true)
}

func builtinISPMT(vm *VM, args []Value) cell.CellValue {
	rate, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	per, errv := vm.numOf(args[1])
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
	if nper == 0 || per < 0 || per > nper {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(pv * rate * (per/nper - 1))
}

func builtinPDuration(vm *VM, args []Value) cell.CellValue {
	rate, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	pv, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	fv, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	if rate <= 0 || pv <= 0 || fv <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber((math.Log(fv) - math.Log(pv)) / math.Log1p(rate))
}

func builtinRRI(vm *VM, args []Value) cell.CellValue {
	nper, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	pv, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	fv, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	if nper <= 0 || pv <= 0 || fv < 0 {
		return cell.NewError(cell.ErrNum)
	}
	ratio := fv / pv
	if ratio < 0 {
		return cell.NewError(cell.ErrNum)
	}
	out := math.Pow(ratio, 1/nper) - 1
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func builtinFVSchedule(vm *VM, args []Value) cell.CellValue {
	principal, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	rates, errp := flattenedNumbers(vm, args[1])
	if errp != nil {
		return *errp
	}
	out := principal
	for _, r := range rates {
		out *= 1 + r
	}
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func builtinStockHistory(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "STOCKHISTORY")
}
