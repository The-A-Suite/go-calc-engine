package formula

import (
	"math"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func builtinQuotient(vm *VM, args []Value) cell.CellValue {
	a, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	b, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if b == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(math.Trunc(a / b))
}

func roundAwayToParity(x float64, even bool) cell.CellValue {
	sign := 1.0
	if x < 0 {
		sign = -1
	}
	m := math.Ceil(math.Abs(x))
	if even {
		if int64(m)%2 != 0 {
			m++
		}
	} else {
		if int64(m)%2 == 0 {
			m++
		}
	}
	return cell.NewNumber(sign * m)
}

func builtinEven(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return roundAwayToParity(x, true)
}

func builtinOdd(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return roundAwayToParity(x, false)
}

func builtinRadians(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(x * math.Pi / 180)
}

func builtinDegrees(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(x * 180 / math.Pi)
}

func mathUnary(vm *VM, args []Value, fn func(float64) float64) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(fn(x))
}

func builtinSin(vm *VM, args []Value) cell.CellValue  { return mathUnary(vm, args, math.Sin) }
func builtinCos(vm *VM, args []Value) cell.CellValue  { return mathUnary(vm, args, math.Cos) }
func builtinTan(vm *VM, args []Value) cell.CellValue  { return mathUnary(vm, args, math.Tan) }
func builtinAsin(vm *VM, args []Value) cell.CellValue { return mathUnary(vm, args, math.Asin) }
func builtinAcos(vm *VM, args []Value) cell.CellValue { return mathUnary(vm, args, math.Acos) }
func builtinAtan(vm *VM, args []Value) cell.CellValue { return mathUnary(vm, args, math.Atan) }
func builtinSinh(vm *VM, args []Value) cell.CellValue { return mathUnary(vm, args, math.Sinh) }
func builtinCosh(vm *VM, args []Value) cell.CellValue { return mathUnary(vm, args, math.Cosh) }
func builtinTanh(vm *VM, args []Value) cell.CellValue { return mathUnary(vm, args, math.Tanh) }

// builtinAtan2 implements ATAN2(x_num, y_num) which returns atan(y_num/x_num).
func builtinAtan2(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	y, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if x == 0 && y == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(math.Atan2(y, x))
}

func builtinFactDouble(vm *VM, args []Value) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	n := math.Trunc(f)
	if n < 0 || n > 300 {
		return cell.NewError(cell.ErrNum)
	}
	result := 1.0
	for i := n; i > 1; i -= 2 {
		result *= i
	}
	return cell.NewNumber(result)
}

func builtinCombin(vm *VM, args []Value) cell.CellValue {
	nf, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	kf, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	n := int64(math.Trunc(nf))
	k := int64(math.Trunc(kf))
	if n < 0 || k < 0 || k > n {
		return cell.NewError(cell.ErrNum)
	}
	if k > n-k {
		k = n - k
	}
	result := 1.0
	for i := int64(1); i <= k; i++ {
		result *= float64(n - k + i)
		result /= float64(i)
	}
	return cell.NewNumber(result)
}

func builtinPermut(vm *VM, args []Value) cell.CellValue {
	nf, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	kf, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	n := int64(math.Trunc(nf))
	k := int64(math.Trunc(kf))
	if n < 0 || k < 0 || k > n {
		return cell.NewError(cell.ErrNum)
	}
	result := 1.0
	for i := int64(0); i < k; i++ {
		result *= float64(n - i)
	}
	return cell.NewNumber(result)
}

func builtinAveDev(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	if len(nums) == 0 {
		return cell.NewError(cell.ErrNum)
	}
	sum := 0.0
	for _, x := range nums {
		sum += x
	}
	mean := sum / float64(len(nums))
	dev := 0.0
	for _, x := range nums {
		dev += math.Abs(x - mean)
	}
	return cell.NewNumber(dev / float64(len(nums)))
}

func builtinDevSq(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	if len(nums) == 0 {
		return cell.NewError(cell.ErrNum)
	}
	sum := 0.0
	for _, x := range nums {
		sum += x
	}
	mean := sum / float64(len(nums))
	ss := 0.0
	for _, x := range nums {
		d := x - mean
		ss += d * d
	}
	return cell.NewNumber(ss)
}
