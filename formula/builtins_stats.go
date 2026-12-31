package formula

import (
	"math"
	"sort"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// statNumbers collects numeric operands, returning the first error instead.
func (vm *VM) statNumbers(args []Value) ([]float64, *cell.CellValue) {
	r := vm.collectNumbers(args)
	if r.hasErr {
		return nil, &r.errVal
	}
	return r.nums, nil
}

func builtinMedian(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	if len(nums) == 0 {
		return cell.NewError(cell.ErrNum)
	}
	sort.Float64s(nums)
	n := len(nums)
	if n%2 == 1 {
		return cell.NewNumber(nums[n/2])
	}
	return cell.NewNumber((nums[n/2-1] + nums[n/2]) / 2)
}

func builtinModeSingle(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	return modeSingleOf(nums)
}

func modeSingleOf(nums []float64) cell.CellValue {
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
	// Excel returns the tied value that appears first in the data.
	for _, v := range order {
		if counts[v] == bestCount {
			if v == 0 {
				v = 0 // normalize -0.0
			}
			return cell.NewNumber(v)
		}
	}
	return cell.NewError(cell.ErrNA)
}

// varianceOf returns the sample or population variance, with Excel's error for
// too few data points.
func varianceOf(nums []float64, sample bool) (float64, cell.ErrorCode) {
	n := len(nums)
	if sample && n < 2 {
		return 0, cell.ErrDiv0
	}
	if n == 0 {
		return 0, cell.ErrDiv0
	}
	sum := 0.0
	for _, x := range nums {
		sum += x
	}
	mean := sum / float64(n)
	ss := 0.0
	for _, x := range nums {
		d := x - mean
		ss += d * d
	}
	if sample {
		return ss / float64(n-1), cell.ErrNone
	}
	return ss / float64(n), cell.ErrNone
}

func statVariance(vm *VM, args []Value, sample bool) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	v, ec := varianceOf(nums, sample)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(v)
}

func statStdev(vm *VM, args []Value, sample bool) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	v, ec := varianceOf(nums, sample)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(math.Sqrt(v))
}

func builtinStdevS(vm *VM, args []Value) cell.CellValue { return statStdev(vm, args, true) }
func builtinStdevP(vm *VM, args []Value) cell.CellValue { return statStdev(vm, args, false) }
func builtinVarS(vm *VM, args []Value) cell.CellValue   { return statVariance(vm, args, true) }
func builtinVarP(vm *VM, args []Value) cell.CellValue   { return statVariance(vm, args, false) }

func builtinLarge(vm *VM, args []Value) cell.CellValue {
	return kthValue(vm, args, true)
}

func builtinSmall(vm *VM, args []Value) cell.CellValue {
	return kthValue(vm, args, false)
}

func kthValue(vm *VM, args []Value, largest bool) cell.CellValue {
	nums, errp := vm.statNumbers(args[:1])
	if errp != nil {
		return *errp
	}
	// An array k (e.g. SMALL(values, ROW(...))) returns an array of results.
	if args[1].Ref != nil || vm.isArrayValue(args[1].Val) {
		rows, cols, kvals := vm.rectCells(args[1])
		if rows*cols > 1 {
			sorted := append([]float64(nil), nums...)
			sort.Float64s(sorted)
			out := make([]cell.CellValue, 0, len(kvals))
			for _, kv := range kvals {
				fk, errv := vm.numOf(Value{Val: kv})
				if errv != nil {
					out = append(out, *errv)
					continue
				}
				k := int(math.Trunc(fk))
				if k < 1 || k > len(sorted) {
					out = append(out, cell.NewError(cell.ErrNum))
					continue
				}
				if largest {
					out = append(out, cell.NewNumber(sorted[len(sorted)-k]))
				} else {
					out = append(out, cell.NewNumber(sorted[k-1]))
				}
			}
			return vm.newArray(rows, cols, out)
		}
	}
	f, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	k := int(math.Trunc(f))
	if k < 1 || k > len(nums) {
		return cell.NewError(cell.ErrNum)
	}
	sort.Float64s(nums)
	if largest {
		return cell.NewNumber(nums[len(nums)-k])
	}
	return cell.NewNumber(nums[k-1])
}

func builtinRankEq(vm *VM, args []Value) cell.CellValue {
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
	found := false
	better := 0
	for _, x := range nums {
		if x == target {
			found = true
		}
		if ascending {
			if x < target {
				better++
			}
		} else if x > target {
			better++
		}
	}
	if !found {
		return cell.NewError(cell.ErrNA)
	}
	return cell.NewNumber(float64(better + 1))
}

func builtinPercentileInc(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args[:1])
	if errp != nil {
		return *errp
	}
	f, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	return percentileInc(nums, f)
}

func builtinQuartileInc(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args[:1])
	if errp != nil {
		return *errp
	}
	f, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	q := int(math.Trunc(f))
	if q < 0 || q > 4 {
		return cell.NewError(cell.ErrNum)
	}
	return percentileInc(nums, float64(q)/4)
}

func percentileInc(nums []float64, k float64) cell.CellValue {
	if len(nums) == 0 || k < 0 || k > 1 {
		return cell.NewError(cell.ErrNum)
	}
	sort.Float64s(nums)
	if len(nums) == 1 {
		return cell.NewNumber(nums[0])
	}
	pos := float64(len(nums)-1) * k
	lo := int(math.Floor(pos))
	hi := lo + 1
	if hi >= len(nums) {
		hi = len(nums) - 1
	}
	frac := pos - float64(lo)
	return cell.NewNumber(nums[lo] + frac*(nums[hi]-nums[lo]))
}
