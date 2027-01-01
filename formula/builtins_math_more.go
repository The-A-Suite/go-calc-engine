package formula

import (
	"math"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func builtinHypot(vm *VM, args []Value) cell.CellValue {
	r := vm.collectNumbers(args)
	if r.hasErr {
		return r.errVal
	}
	h := 0.0
	for _, x := range r.nums {
		h = math.Hypot(h, x)
	}
	return cell.NewNumber(h)
}

// builtinProduct implements PRODUCT(number1, ...). Unlike SUM it multiplies,
// so an empty argument list returns 0 (Excel's behavior) rather than 1.
func builtinProduct(vm *VM, args []Value) cell.CellValue {
	r := vm.collectNumbers(args)
	if r.hasErr {
		return r.errVal
	}
	if len(r.nums) == 0 {
		return cell.NewNumber(0)
	}
	product := 1.0
	for _, x := range r.nums {
		product *= x
	}
	return cell.NewNumber(product)
}

// rectCells materializes an argument as a row-major rectangle. A scalar is a
// 1x1 rectangle so shape checks stay uniform.
func (vm *VM) rectCells(v Value) (rows, cols int, vals []cell.CellValue) {
	if v.Ref == nil {
		if v.Val.Type == cell.TypeArray {
			if arr := vm.arrayOf(v.Val); arr != nil {
				return arr.Rows, arr.Cols, arr.Data
			}
			return 1, 1, []cell.CellValue{cell.NewError(cell.ErrValue)}
		}
		return 1, 1, []cell.CellValue{v.Val}
	}
	rect := *v.Ref
	rows = int(rect.R2-rect.R1) + 1
	cols = int(rect.C2-rect.C1) + 1
	areas := v.Areas
	if len(areas) == 0 {
		areas = []RangeRect{rect}
	}
	vals = make([]cell.CellValue, 0, rows*cols*len(areas))
	for _, area := range areas {
		for r := uint32(0); r < uint32(rows); r++ {
			for c := uint32(0); c < uint32(cols); c++ {
				ar, ac := area.R1+r, area.C1+c
				if ar > area.R2 || ac > area.C2 {
					vals = append(vals, cell.NewEmpty())
					continue
				}
				vals = append(vals, vm.src.CellAt(cell.MakeCoord(area.Sheet, ar, ac)))
			}
		}
	}
	rows *= len(areas)
	return rows, cols, vals
}

// builtinSumProduct implements SUMPRODUCT(array1, ...). Every argument must
// have the same dimensions; non-numeric entries inside references count as 0
// and errors propagate.
func builtinSumProduct(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	acc := make([]float64, len(vals))
	direct := args[0].Ref == nil && !vm.isArrayValue(args[0].Val)
	for i, c := range vals {
		f, ev := sumProductOperand(c, direct, vm.resolve)
		if ev != nil {
			return *ev
		}
		acc[i] = f
	}
	for _, arg := range args[1:] {
		r2, c2, v2 := vm.rectCells(arg)
		if r2 != rows || c2 != cols {
			return cell.NewError(cell.ErrValue)
		}
		direct := arg.Ref == nil && !vm.isArrayValue(arg.Val)
		for i, c := range v2 {
			f, ev := sumProductOperand(c, direct, vm.resolve)
			if ev != nil {
				return *ev
			}
			acc[i] *= f
		}
	}
	sum := 0.0
	for _, x := range acc {
		sum += x
	}
	return cell.NewNumber(sum)
}

// sumProductOperand maps one array entry to a factor. Direct scalar arguments
// are coerced with the normal arithmetic rules; entries read from a reference
// follow SUMPRODUCT's array rules (text and blanks are zero, logicals are 1/0).
func sumProductOperand(c cell.CellValue, direct bool, res cell.StringResolver) (float64, *cell.CellValue) {
	if direct {
		f, ec := cell.ToNumber(c, res)
		if ec != cell.ErrNone {
			e := cell.NewError(ec)
			return 0, &e
		}
		return f, nil
	}
	switch c.Type {
	case cell.TypeError:
		e := c
		return 0, &e
	case cell.TypeNumber:
		return c.Num, nil
	case cell.TypeBool:
		if c.Bool {
			return 1, nil
		}
		return 0, nil
	}
	return 0, nil
}

func builtinPi(vm *VM, args []Value) cell.CellValue {
	return cell.NewNumber(math.Pi)
}

const (
	maxInt64Value = int64(^uint64(0) >> 1)
	maxInt64Float = float64(1 << 63)
)

// integerArgs collects non-negative integer operands (truncated), rejecting
// negatives and values outside int64.
func integerArgs(vm *VM, args []Value) ([]int64, *cell.CellValue) {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return nil, errp
	}
	out := make([]int64, 0, len(nums))
	for _, f := range nums {
		if f < 0 || f >= maxInt64Float {
			e := cell.NewError(cell.ErrNum)
			return nil, &e
		}
		out = append(out, int64(math.Trunc(f)))
	}
	return out, nil
}

func gcdInt(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func builtinGcd(vm *VM, args []Value) cell.CellValue {
	vals, errp := integerArgs(vm, args)
	if errp != nil {
		return *errp
	}
	g := int64(0)
	for _, v := range vals {
		g = gcdInt(g, v)
	}
	return cell.NewNumber(float64(g))
}

func builtinLcm(vm *VM, args []Value) cell.CellValue {
	vals, errp := integerArgs(vm, args)
	if errp != nil {
		return *errp
	}
	l := int64(1)
	for _, v := range vals {
		if v == 0 || l == 0 {
			l = 0
			continue
		}
		g := gcdInt(l, v)
		l /= g
		if l > maxInt64Value/v {
			return cell.NewError(cell.ErrNum)
		}
		l *= v
	}
	return cell.NewNumber(float64(l))
}

func builtinFact(vm *VM, args []Value) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	n := math.Trunc(f)
	if n < 0 || n > 170 {
		return cell.NewError(cell.ErrNum)
	}
	result := 1.0
	for i := 2.0; i <= n; i++ {
		result *= i
	}
	return cell.NewNumber(result)
}

// builtinSubtotal implements SUBTOTAL(function_num, ref1, ...). The 100-series
// ignores manually hidden rows; nested SUBTOTAL cells in references are always
// skipped.
func builtinSubtotal(vm *VM, args []Value) cell.CellValue {
	fn, errv := vm.intArg(args[0])
	if errv != nil {
		return *errv
	}
	ignoreHidden := false
	if fn >= 101 && fn <= 111 {
		fn -= 100
		ignoreHidden = true
	}
	if fn < 1 || fn > 11 {
		return cell.NewError(cell.ErrValue)
	}
	// An OFFSET call with array arguments yields a grid of references; Excel
	// lifts SUBTOTAL over that grid (one subtotal per area).
	for i := 1; i < len(args); i++ {
		if args[i].AreaRows <= 0 && args[i].AreaCols <= 0 {
			continue
		}
		grid := args[i]
		rows, cols := grid.AreaRows, grid.AreaCols
		if rows <= 0 || cols <= 0 || rows*cols != len(grid.Areas) {
			return cell.NewError(cell.ErrValue)
		}
		data := make([]cell.CellValue, len(grid.Areas))
		for k, area := range grid.Areas {
			subArgs := append([]Value(nil), args...)
			a := area
			subArgs[i] = Value{Ref: &a}
			data[k] = builtinSubtotal(vm, subArgs)
		}
		return vm.newArray(rows, cols, data)
	}
	items, errp := vm.aggregateItems(args[1:], aggFilter{
		ignoreNested:     true,
		subtotalOnly:     true,
		ignoreHidden:     ignoreHidden,
		skipFilterHidden: !ignoreHidden,
	})
	if errp != nil {
		return *errp
	}
	if fn == 2 { // COUNT
		n := 0
		for _, it := range items {
			if it.direct {
				switch it.val.Type {
				case cell.TypeNumber, cell.TypeBool:
					n++
				case cell.TypeString:
					if _, ec := cell.ToNumber(it.val, vm.resolve); ec == cell.ErrNone {
						n++
					}
				}
			} else if it.val.Type == cell.TypeNumber {
				n++
			}
		}
		return cell.NewNumber(float64(n))
	}
	if fn == 3 { // COUNTA
		n := 0
		for _, it := range items {
			if it.val.Type != cell.TypeEmpty {
				n++
			}
		}
		return cell.NewNumber(float64(n))
	}
	nums, errp := aggregateNumbers(vm, items)
	if errp != nil {
		return *errp
	}
	switch fn {
	case 1: // AVERAGE
		if len(nums) == 0 {
			return cell.NewError(cell.ErrDiv0)
		}
		sum := 0.0
		for _, x := range nums {
			sum += x
		}
		return cell.NewNumber(sum / float64(len(nums)))
	case 4: // MAX
		if len(nums) == 0 {
			return cell.NewNumber(0)
		}
		m := nums[0]
		for _, x := range nums[1:] {
			if x > m {
				m = x
			}
		}
		return cell.NewNumber(m)
	case 5: // MIN
		if len(nums) == 0 {
			return cell.NewNumber(0)
		}
		m := nums[0]
		for _, x := range nums[1:] {
			if x < m {
				m = x
			}
		}
		return cell.NewNumber(m)
	case 6: // PRODUCT
		if len(nums) == 0 {
			return cell.NewNumber(0)
		}
		p := 1.0
		for _, x := range nums {
			p *= x
		}
		return cell.NewNumber(p)
	case 7, 8: // STDEV.S / STDEV.P
		v, ec := varianceOf(nums, fn == 7)
		if ec != cell.ErrNone {
			return cell.NewError(ec)
		}
		return cell.NewNumber(math.Sqrt(v))
	case 9: // SUM
		return sumNumbers(nums)
	case 10, 11: // VAR.S / VAR.P
		v, ec := varianceOf(nums, fn == 10)
		if ec != cell.ErrNone {
			return cell.NewError(ec)
		}
		return cell.NewNumber(v)
	}
	return cell.NewError(cell.ErrValue)
}
