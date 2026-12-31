package formula

import (
	"math"
	"sort"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func (vm *VM) minMaxIfsSingle(values Value, ranges []Value, crits []cell.CellValue, minMode bool) cell.CellValue {
	if unusableRangeArg(values) || anyUnusableRangeArg(ranges...) {
		return cell.NewError(cell.ErrValue)
	}
	plan, height, width, ok := vm.criteriaPlanValues(ranges, crits)
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	mat := vm.matrixOf(values)
	if mat.rows != height || mat.cols != width {
		return cell.NewError(cell.ErrValue)
	}
	found := false
	best := 0.0
	for row := 0; row < height; row++ {
		for col := 0; col < width; col++ {
			if !vm.allMatch(plan, uint32(row), uint32(col)) {
				continue
			}
			sv := mat.vals[row*width+col]
			if sv.Type == cell.TypeError {
				return sv
			}
			if sv.Type != cell.TypeNumber {
				continue
			}
			if !found || (minMode && sv.Num < best) || (!minMode && sv.Num > best) {
				best, found = sv.Num, true
			}
		}
	}
	if !found {
		return cell.NewNumber(0)
	}
	return cell.NewNumber(best)
}

func minMaxIfs(vm *VM, args []Value, minMode bool) cell.CellValue {
	if len(args) < 3 || (len(args)-1)%2 != 0 {
		return cell.NewError(cell.ErrValue)
	}
	ranges, critIdx := ifsArgs(args, 1)
	if res, lifted := vm.liftCriteriaArgs(args, critIdx, func(crits []cell.CellValue) cell.CellValue {
		return vm.minMaxIfsSingle(args[0], ranges, crits, minMode)
	}); lifted {
		return res
	}
	crits := make([]cell.CellValue, len(critIdx))
	for i, idx := range critIdx {
		crits[i] = vm.scalar(args[idx])
	}
	return vm.minMaxIfsSingle(args[0], ranges, crits, minMode)
}

func builtinMinIfs(vm *VM, args []Value) cell.CellValue { return minMaxIfs(vm, args, true) }
func builtinMaxIfs(vm *VM, args []Value) cell.CellValue { return minMaxIfs(vm, args, false) }

func builtinModeMult(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	if len(nums) == 0 {
		return cell.NewError(cell.ErrNA)
	}
	counts := make(map[float64]int, len(nums))
	order := make([]float64, 0, len(nums))
	for _, x := range nums {
		if _, seen := counts[x]; !seen {
			order = append(order, x)
		}
		counts[x]++
	}
	bestCount := 0
	for _, c := range counts {
		if c > bestCount {
			bestCount = c
		}
	}
	if bestCount < 2 {
		return cell.NewError(cell.ErrNA)
	}
	var modes []float64
	for _, v := range order {
		if counts[v] == bestCount {
			if v == 0 {
				v = 0
			}
			modes = append(modes, v)
		}
	}
	data := make([]cell.CellValue, len(modes))
	for i, v := range modes {
		data[i] = cell.NewNumber(v)
	}
	return vm.newArray(len(modes), 1, data)
}

func builtinRankAvg(vm *VM, args []Value) cell.CellValue {
	target, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	nums, errp := vm.statNumbers(args[1:2])
	if errp != nil {
		return *errp
	}
	ascending := false
	if len(args) >= 3 {
		f, errv := vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		ascending = f != 0
	}
	better, ties := 0, 0
	for _, x := range nums {
		if x == target {
			ties++
			continue
		}
		if ascending {
			if x < target {
				better++
			}
		} else if x > target {
			better++
		}
	}
	if ties == 0 {
		return cell.NewError(cell.ErrNA)
	}
	return cell.NewNumber(float64(better) + (float64(ties)+1)/2)
}

func percentileExc(nums []float64, k float64) cell.CellValue {
	n := len(nums)
	if n == 0 || k <= 0 || k >= 1 || math.IsNaN(k) {
		return cell.NewError(cell.ErrNum)
	}
	pos := k * float64(n+1)
	if pos < 1 || pos > float64(n) {
		return cell.NewError(cell.ErrNum)
	}
	sorted := append([]float64(nil), nums...)
	sort.Float64s(sorted)
	lo := int(math.Floor(pos))
	frac := pos - float64(lo)
	if lo >= n {
		return cell.NewNumber(sorted[n-1])
	}
	return cell.NewNumber(sorted[lo-1] + frac*(sorted[lo]-sorted[lo-1]))
}

func builtinPercentileExc(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args[:1])
	if errp != nil {
		return *errp
	}
	k, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	return percentileExc(nums, k)
}

func builtinQuartileExc(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args[:1])
	if errp != nil {
		return *errp
	}
	q, errv := vm.intArg(args[1])
	if errv != nil {
		return *errv
	}
	if q < 1 || q > 3 {
		return cell.NewError(cell.ErrNum)
	}
	return percentileExc(nums, float64(q)/4)
}

// pairedNumbers extracts aligned numeric (x,y) pairs, skipping positions where
// either side is non-numeric and propagating cell errors.
func (vm *VM) pairedNumbers(a, b Value) (xs, ys []float64, errp *cell.CellValue) {
	_, _, va := vm.rectCells(a)
	_, _, vb := vm.rectCells(b)
	if len(va) != len(vb) {
		e := cell.NewError(cell.ErrNA)
		return nil, nil, &e
	}
	for i := range va {
		x, y := va[i], vb[i]
		if x.Type == cell.TypeError {
			e := x
			return nil, nil, &e
		}
		if y.Type == cell.TypeError {
			e := y
			return nil, nil, &e
		}
		if x.Type != cell.TypeNumber || y.Type != cell.TypeNumber {
			continue
		}
		xs = append(xs, x.Num)
		ys = append(ys, y.Num)
	}
	return xs, ys, nil
}

func pairSums(xs, ys []float64) (n int, mx, my, sxx, syy, sxy float64) {
	n = len(xs)
	if n == 0 {
		return
	}
	var sx, sy float64
	for i := range xs {
		sx += xs[i]
		sy += ys[i]
	}
	mx, my = sx/float64(n), sy/float64(n)
	for i := range xs {
		dx, dy := xs[i]-mx, ys[i]-my
		sxx += dx * dx
		syy += dy * dy
		sxy += dx * dy
	}
	return
}

func builtinCorrel(vm *VM, args []Value) cell.CellValue {
	xs, ys, errp := vm.pairedNumbers(args[0], args[1])
	if errp != nil {
		return *errp
	}
	n, _, _, sxx, syy, sxy := pairSums(xs, ys)
	if n < 2 || sxx == 0 || syy == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(sxy / math.Sqrt(sxx*syy))
}

func builtinPearson(vm *VM, args []Value) cell.CellValue {
	return builtinCorrel(vm, args)
}

func builtinProb(vm *VM, args []Value) cell.CellValue {
	xs, probs, errp := vm.pairedNumbers(args[0], args[1])
	if errp != nil {
		return *errp
	}
	lower, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	upper := lower
	if len(args) >= 4 && !argMissing(args, 3) {
		upper, errv = vm.numOf(args[3])
		if errv != nil {
			return *errv
		}
	}
	if len(xs) == 0 {
		return cell.NewError(cell.ErrNum)
	}
	sum := 0.0
	for _, p := range probs {
		if p <= 0 || p > 1 {
			return cell.NewError(cell.ErrNum)
		}
		sum += p
	}
	if math.Abs(sum-1) > 1e-9 {
		return cell.NewError(cell.ErrNum)
	}
	total := 0.0
	for i, x := range xs {
		if x >= lower && x <= upper {
			total += probs[i]
		}
	}
	return cell.NewNumber(total)
}

func covariance(vm *VM, args []Value, sample bool) cell.CellValue {
	xs, ys, errp := vm.pairedNumbers(args[0], args[1])
	if errp != nil {
		return *errp
	}
	n, _, _, _, _, sxy := pairSums(xs, ys)
	if sample {
		if n < 2 {
			return cell.NewError(cell.ErrDiv0)
		}
		return cell.NewNumber(sxy / float64(n-1))
	}
	if n == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(sxy / float64(n))
}

func builtinCovarianceP(vm *VM, args []Value) cell.CellValue { return covariance(vm, args, false) }
func builtinCovarianceS(vm *VM, args []Value) cell.CellValue { return covariance(vm, args, true) }

func (vm *VM) linearFit(ysArg, xsArg Value) (slope, intercept float64, errv *cell.CellValue) {
	ys, xs, errp := vm.pairedNumbers(ysArg, xsArg)
	if errp != nil {
		return 0, 0, errp
	}
	n, mx, my, sxx, _, sxy := pairSums(xs, ys)
	if n < 2 || sxx == 0 {
		e := cell.NewError(cell.ErrDiv0)
		return 0, 0, &e
	}
	slope = sxy / sxx
	intercept = my - slope*mx
	return slope, intercept, nil
}

func builtinSlope(vm *VM, args []Value) cell.CellValue {
	slope, _, errp := vm.linearFit(args[0], args[1])
	if errp != nil {
		return *errp
	}
	return cell.NewNumber(slope)
}

func builtinIntercept(vm *VM, args []Value) cell.CellValue {
	_, intercept, errp := vm.linearFit(args[0], args[1])
	if errp != nil {
		return *errp
	}
	return cell.NewNumber(intercept)
}

func builtinRsq(vm *VM, args []Value) cell.CellValue {
	xs, ys, errp := vm.pairedNumbers(args[0], args[1])
	if errp != nil {
		return *errp
	}
	n, _, _, sxx, syy, sxy := pairSums(xs, ys)
	if n < 2 || sxx == 0 || syy == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	r := sxy / math.Sqrt(sxx*syy)
	return cell.NewNumber(r * r)
}

func builtinForecastLinear(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	slope, intercept, errp := vm.linearFit(args[1], args[2])
	if errp != nil {
		return *errp
	}
	return cell.NewNumber(intercept + slope*x)
}
