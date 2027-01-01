package formula

import (
	"math"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

type aggItem struct {
	val    cell.CellValue
	direct bool
}

// AggregateFormulaResolver optionally reports which SUBTOTAL/AGGREGATE calls
// appear in a cell's formula. When implemented by the CellSource or by the
// installed MetaResolver, nested-cell filtering uses these flags instead of
// inspecting formula text.
type AggregateFormulaResolver interface {
	AggregateFormula(coord cell.Coord) AggregateSet
}

func (vm *VM) aggregateFormula(coord cell.Coord) AggregateSet {
	if r, ok := vm.src.(AggregateFormulaResolver); ok {
		return r.AggregateFormula(coord)
	}
	if r, ok := vm.meta.(AggregateFormulaResolver); ok {
		return r.AggregateFormula(coord)
	}
	if vm.meta == nil {
		return AggregateNone
	}
	text, ok := vm.meta.FormulaText(coord)
	if !ok {
		return AggregateNone
	}
	return aggregateFormulaFromText(text)
}

// aggregateFormulaFromText scans formula text for SUBTOTAL/AGGREGATE calls
// outside string literals, quoted sheet names, and bracketed references.
func aggregateFormulaFromText(text string) AggregateSet {
	var set AggregateSet
	for i := 0; i < len(text); {
		switch c := text[i]; {
		case c == '"':
			i++
			for i < len(text) {
				if text[i] == '"' {
					if i+1 < len(text) && text[i+1] == '"' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case c == '\'':
			i++
			for i < len(text) {
				if text[i] == '\'' {
					if i+1 < len(text) && text[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case c == '[':
			depth := 1
			i++
			for i < len(text) && depth > 0 {
				switch text[i] {
				case '[':
					depth++
				case ']':
					depth--
				}
				i++
			}
		case isIdentStart(c):
			start := i
			for i < len(text) && isIdentPart(text[i]) {
				i++
			}
			j := i
			for j < len(text) && isFormulaSpace(text[j]) {
				j++
			}
			if j >= len(text) || text[j] != '(' {
				continue
			}
			// Ignore sheet-qualified names such as Sheet1!SUBTOTAL(...).
			k := start - 1
			for k >= 0 && isFormulaSpace(text[k]) {
				k--
			}
			if k >= 0 && text[k] == '!' {
				continue
			}
			switch stripFuturePrefix(strings.ToUpper(text[start:i])) {
			case "SUBTOTAL":
				set |= AggregateSubtotal
			case "AGGREGATE":
				set |= AggregateAggregate
			}
		default:
			i++
		}
	}
	return set
}

func isFormulaSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// isNestedAggregateCell reports whether the cell's formula contains a SUBTOTAL
// or AGGREGATE call, used by AGGREGATE options 0..3 to skip nested aggregates.
func (vm *VM) isNestedAggregateCell(coord cell.Coord) bool {
	return vm.aggregateFormula(coord)&(AggregateSubtotal|AggregateAggregate) != 0
}

// isSubtotalCell reports whether the cell's formula contains a SUBTOTAL call,
// used by SUBTOTAL to ignore nested subtotals.
func (vm *VM) isSubtotalCell(coord cell.Coord) bool {
	return vm.aggregateFormula(coord)&AggregateSubtotal != 0
}

type aggFilter struct {
	ignoreNested     bool
	subtotalOnly     bool
	ignoreHidden     bool
	skipFilterHidden bool
	ignoreErrors     bool
}

// aggregateItems flattens the reference/array arguments of SUBTOTAL/AGGREGATE,
// applying nested-aggregate, hidden-row, and error filtering.
func (vm *VM) aggregateItems(args []Value, f aggFilter) ([]aggItem, *cell.CellValue) {
	var items []aggItem
	var firstErr *cell.CellValue
	add := func(c cell.CellValue, direct bool) bool {
		if c.Type == cell.TypeError {
			if f.ignoreErrors {
				return true
			}
			if firstErr == nil {
				e := c
				firstErr = &e
			}
			return false
		}
		items = append(items, aggItem{val: c, direct: direct})
		return true
	}
	for _, arg := range args {
		if arg.Ref != nil || len(arg.Areas) > 0 {
			areas := arg.Areas
			if len(areas) == 0 {
				areas = []RangeRect{*arg.Ref}
			}
			for _, rect := range areas {
				var filterMask map[uint32]bool
				if f.skipFilterHidden {
					filterMask = vm.filterHiddenRows(rect.Sheet)
				}
				for r := rect.R1; r <= rect.R2; r++ {
					if f.ignoreHidden && vm.rowHidden(rect.Sheet, r) {
						continue
					}
					if filterMask[r] {
						continue
					}
					for col := rect.C1; col <= rect.C2; col++ {
						if f.ignoreHidden && vm.colHidden(rect.Sheet, col) {
							continue
						}
						coord := cell.MakeCoord(rect.Sheet, r, col)
						if f.ignoreNested {
							if f.subtotalOnly {
								if vm.isSubtotalCell(coord) {
									continue
								}
							} else if vm.isNestedAggregateCell(coord) {
								continue
							}
						}
						if !add(vm.src.CellAt(coord), false) {
							return nil, firstErr
						}
					}
				}
			}
			continue
		}
		if vm.isArrayValue(arg.Val) {
			arr := vm.arrayOf(arg.Val)
			if arr == nil {
				e := cell.NewError(cell.ErrValue)
				return nil, &e
			}
			for _, c := range arr.Data {
				if !add(c, false) {
					return nil, firstErr
				}
			}
			continue
		}
		if !add(arg.Val, true) {
			return nil, firstErr
		}
	}
	return items, nil
}

func aggregateNumbers(vm *VM, items []aggItem) ([]float64, *cell.CellValue) {
	nums := make([]float64, 0, len(items))
	for _, it := range items {
		if it.direct {
			switch it.val.Type {
			case cell.TypeNumber:
				nums = append(nums, it.val.Num)
			case cell.TypeBool, cell.TypeString:
				f, ec := cell.ToNumber(it.val, vm.resolve)
				if ec != cell.ErrNone {
					e := cell.NewError(ec)
					return nil, &e
				}
				nums = append(nums, f)
			}
			continue
		}
		if it.val.Type == cell.TypeNumber {
			nums = append(nums, it.val.Num)
		}
	}
	return nums, nil
}

func sumNumbers(nums []float64) cell.CellValue {
	sum := 0.0
	for _, x := range nums {
		sum += x
	}
	if math.IsInf(sum, 0) || math.IsNaN(sum) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(sum)
}

func medianOf(nums []float64) cell.CellValue {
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

// aggregateOrderStat evaluates AGGREGATE functions 14..19 (LARGE, SMALL,
// PERCENTILE, QUARTILE) for one k value over the already filtered numbers.
func aggregateOrderStat(fn int, nums []float64, k float64) cell.CellValue {
	switch fn {
	case 14, 15:
		ki := int(math.Trunc(k))
		if ki < 1 || ki > len(nums) {
			return cell.NewError(cell.ErrNum)
		}
		sort.Float64s(nums)
		if fn == 14 {
			return cell.NewNumber(nums[len(nums)-ki])
		}
		return cell.NewNumber(nums[ki-1])
	case 16:
		return percentileInc(nums, k)
	case 17:
		q := int(math.Trunc(k))
		if q < 0 || q > 4 {
			return cell.NewError(cell.ErrNum)
		}
		return percentileInc(nums, float64(q)/4)
	case 18:
		return percentileExc(nums, k)
	default:
		q := int(math.Trunc(k))
		if q < 1 || q > 3 {
			return cell.NewError(cell.ErrNum)
		}
		return percentileExc(nums, float64(q)/4)
	}
}

// builtinAggregate implements AGGREGATE(function_num, options, ref1, ...).
func builtinAggregate(vm *VM, args []Value) cell.CellValue {
	fn, errv := vm.intArg(args[0])
	if errv != nil {
		return *errv
	}
	opt, errv := vm.intArg(args[1])
	if errv != nil {
		return *errv
	}
	if fn < 1 || fn > 19 || opt < 0 || opt > 7 {
		return cell.NewError(cell.ErrValue)
	}
	ignoreErrors := opt == 2 || opt == 3 || opt == 6 || opt == 7
	ignoreNested := opt <= 3
	ignoreHidden := opt == 1 || opt == 3 || opt == 5 || opt == 7
	filter := aggFilter{ignoreNested: ignoreNested, ignoreHidden: ignoreHidden, ignoreErrors: ignoreErrors}

	if fn >= 14 {
		if len(args) != 4 {
			return cell.NewError(cell.ErrValue)
		}
		items, errp := vm.aggregateItems(args[2:3], filter)
		if errp != nil {
			return *errp
		}
		nums, errp := aggregateNumbers(vm, items)
		if errp != nil {
			return *errp
		}
		// k may be an array (e.g. {1,2}); Excel returns an array of results in
		// the same shape, which spills or feeds element-wise operations.
		if args[3].Ref != nil || vm.isArrayValue(args[3].Val) {
			rows, cols, kvals := vm.rectCells(args[3])
			if rows*cols != 1 {
				out := make([]cell.CellValue, 0, len(kvals))
				for _, kv := range kvals {
					k, errv := vm.numOf(Value{Val: kv})
					if errv != nil {
						out = append(out, *errv)
						continue
					}
					out = append(out, aggregateOrderStat(fn, nums, k))
				}
				return vm.newArray(rows, cols, out)
			}
			if len(kvals) == 1 {
				k, errv := vm.numOf(Value{Val: kvals[0]})
				if errv != nil {
					return *errv
				}
				return aggregateOrderStat(fn, nums, k)
			}
		}
		k, errv := vm.numOf(args[3])
		if errv != nil {
			return *errv
		}
		return aggregateOrderStat(fn, nums, k)
	}

	items, errp := vm.aggregateItems(args[2:], filter)
	if errp != nil {
		return *errp
	}
	switch fn {
	case 2: // COUNT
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
	case 3: // COUNTA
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
	case 12: // MEDIAN
		return medianOf(nums)
	case 13: // MODE.SNGL
		return modeSingleOf(nums)
	}
	return cell.NewError(cell.ErrValue)
}
