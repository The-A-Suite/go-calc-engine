package formula

import "github.com/The-A-Suite/go-calc-engine/cell"

// isOmittedValue reports whether a runtime Value is TypeOmitted.
func isOmittedValue(v Value) bool {
	return v.Ref == nil && v.Val.Type == cell.TypeOmitted
}

// lambdaArg validates that args[i] holds a lambda closure.
func (vm *VM) lambdaArg(args []Value, i int) (cell.CellValue, *cell.CellValue) {
	if i >= len(args) {
		e := cell.NewError(cell.ErrValue)
		return cell.CellValue{}, &e
	}
	v := args[i]
	if v.Ref == nil && v.Val.Type == cell.TypeError {
		e := v.Val
		return cell.CellValue{}, &e
	}
	if v.Ref != nil || v.Val.Type != cell.TypeLambda {
		e := cell.NewError(cell.ErrValue)
		return cell.CellValue{}, &e
	}
	return v.Val, nil
}

// valueToElement converts a closure return Value into an ArrayMatrix element.
// Omitted results become Empty; references and arrays become their value form.
func (vm *VM) valueToElement(v Value) cell.CellValue {
	if v.Ref != nil {
		rect := *v.Ref
		if rect.R1 == rect.R2 && rect.C1 == rect.C2 {
			return vm.scalar(v)
		}
		rows, cols, data := vm.rectCells(v)
		return vm.newArray(rows, cols, append([]cell.CellValue(nil), data...))
	}
	if v.Val.Type == cell.TypeOmitted {
		return cell.NewEmpty()
	}
	return v.Val
}

// invokeCombinator invokes a lambda with scalar/array arguments and converts
// the result to an array element.
func (vm *VM) invokeCombinator(fn cell.CellValue, args []Value) (cell.CellValue, error) {
	res, err := vm.invokeClosure(fn, args)
	if err != nil {
		return cell.NewError(cell.ErrValue), err
	}
	return vm.valueToElement(res), nil
}

// scalarLambdaResult invokes a lambda and requires a scalar result (#CALC! for
// multi-cell arrays).
func (vm *VM) scalarLambdaResult(fn cell.CellValue, args []Value) (cell.CellValue, error) {
	res, err := vm.invokeClosure(fn, args)
	if err != nil {
		return cell.NewError(cell.ErrValue), err
	}
	if res.Ref != nil {
		rect := *res.Ref
		if rect.R1 != rect.R2 || rect.C1 != rect.C2 {
			return cell.NewError(cell.ErrCalc), nil
		}
		return vm.scalar(res), nil
	}
	switch res.Val.Type {
	case cell.TypeArray:
		arr := vm.arrayOf(res.Val)
		if arr == nil || arr.Rows*arr.Cols != 1 {
			return cell.NewError(cell.ErrCalc), nil
		}
		return arr.Data[0], nil
	case cell.TypeOmitted:
		return cell.NewEmpty(), nil
	default:
		return res.Val, nil
	}
}

func builtinIsOmitted(vm *VM, args []Value) cell.CellValue {
	return cell.NewBool(isOmittedValue(args[0]))
}

// builtinMakeArray implements MAKEARRAY(rows, cols, lambda).
func builtinMakeArray(vm *VM, args []Value) cell.CellValue {
	rows, errv := vm.dimOf(args[0])
	if errv != nil {
		return *errv
	}
	cols, errv := vm.dimOf(args[1])
	if errv != nil {
		return *errv
	}
	if errv := vm.matrixLimits(rows, cols); errv != nil {
		return *errv
	}
	fn, errv := vm.lambdaArg(args, 2)
	if errv != nil {
		return *errv
	}
	data := make([]cell.CellValue, rows*cols)
	idx := 0
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			if idx&63 == 0 && vm.pollCancel() {
				return cell.NewError(cell.ErrValue)
			}
			idx++
			v, err := vm.invokeCombinator(fn, []Value{
				{Val: cell.NewNumber(float64(r + 1))},
				{Val: cell.NewNumber(float64(c + 1))},
			})
			if err != nil {
				if vm.aborted == nil {
					vm.aborted = err
				}
				return cell.NewError(cell.ErrValue)
			}
			data[r*cols+c] = v
		}
	}
	return vm.newArray(rows, cols, data)
}

// builtinMap implements MAP(array1, [array2, ...], lambda).
func builtinMap(vm *VM, args []Value) cell.CellValue {
	fn, errv := vm.lambdaArg(args, len(args)-1)
	if errv != nil {
		return *errv
	}
	type input struct {
		rows, cols int
		vals       []cell.CellValue
	}
	inputs := make([]input, len(args)-1)
	unionRows, unionCols := 1, 1
	for i := 0; i < len(args)-1; i++ {
		r, c, v := vm.rectCells(args[i])
		inputs[i] = input{r, c, v}
		if r > unionRows {
			unionRows = r
		}
		if c > unionCols {
			unionCols = c
		}
	}
	if errv := vm.matrixLimits(unionRows, unionCols); errv != nil {
		return *errv
	}
	na := cell.NewError(cell.ErrNA)
	data := make([]cell.CellValue, unionRows*unionCols)
	step := make([]Value, len(inputs))
	idx := 0
	for r := 0; r < unionRows; r++ {
		for c := 0; c < unionCols; c++ {
			if idx&63 == 0 && vm.pollCancel() {
				return cell.NewError(cell.ErrValue)
			}
			idx++
			ok := true
			for i, in := range inputs {
				rr, cc := r, c
				if in.rows == 1 {
					rr = 0
				} else if in.rows != unionRows {
					ok = false
					break
				}
				if in.cols == 1 {
					cc = 0
				} else if in.cols != unionCols {
					ok = false
					break
				}
				step[i] = Value{Val: in.vals[rr*in.cols+cc]}
			}
			if !ok {
				data[r*unionCols+c] = na
				continue
			}
			v, err := vm.invokeCombinator(fn, step)
			if err != nil {
				if vm.aborted == nil {
					vm.aborted = err
				}
				return cell.NewError(cell.ErrValue)
			}
			data[r*unionCols+c] = v
		}
	}
	return vm.newArray(unionRows, unionCols, data)
}

// produceFold implements REDUCE (scan=false) and SCAN (scan=true).
func produceFold(vm *VM, args []Value, scan bool) cell.CellValue {
	omitted := isOmittedValue(args[0])
	rows, cols, vals := vm.rectCells(args[1])
	if rows == 0 || cols == 0 || len(vals) == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	fn, errv := vm.lambdaArg(args, 2)
	if errv != nil {
		return *errv
	}
	var acc cell.CellValue
	start := 0
	if omitted {
		acc = vals[0]
		start = 1
	} else {
		acc = vm.scalar(args[0])
	}
	var out []cell.CellValue
	if scan {
		out = make([]cell.CellValue, len(vals))
	}
	for i := start; i < len(vals); i++ {
		if i&63 == 0 && vm.pollCancel() {
			return cell.NewError(cell.ErrValue)
		}
		v, err := vm.invokeCombinator(fn, []Value{
			{Val: acc},
			{Val: vals[i]},
		})
		if err != nil {
			if vm.aborted == nil {
				vm.aborted = err
			}
			return cell.NewError(cell.ErrValue)
		}
		acc = v
		if scan {
			out[i] = acc
		}
	}
	if scan {
		if omitted {
			out[0] = vals[0]
		}
		return vm.newArray(rows, cols, out)
	}
	return acc
}

func builtinReduce(vm *VM, args []Value) cell.CellValue { return produceFold(vm, args, false) }
func builtinScan(vm *VM, args []Value) cell.CellValue   { return produceFold(vm, args, true) }

func builtinByRow(vm *VM, args []Value) cell.CellValue { return builtinByAxis(vm, args, true) }
func builtinByCol(vm *VM, args []Value) cell.CellValue { return builtinByAxis(vm, args, false) }

func builtinByAxis(vm *VM, args []Value, byRow bool) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	fn, errv := vm.lambdaArg(args, 1)
	if errv != nil {
		return *errv
	}
	if byRow {
		out := make([]cell.CellValue, rows)
		for r := 0; r < rows; r++ {
			if r&63 == 0 && vm.pollCancel() {
				return cell.NewError(cell.ErrValue)
			}
			slice := append([]cell.CellValue(nil), vals[r*cols:(r+1)*cols]...)
			arg := Value{Val: vm.newArray(1, cols, slice)}
			if arg.Val.Type == cell.TypeError {
				return arg.Val
			}
			v, err := vm.scalarLambdaResult(fn, []Value{arg})
			if err != nil {
				if vm.aborted == nil {
					vm.aborted = err
				}
				return cell.NewError(cell.ErrValue)
			}
			out[r] = v
		}
		return vm.newArray(rows, 1, out)
	}
	out := make([]cell.CellValue, cols)
	for c := 0; c < cols; c++ {
		if c&63 == 0 && vm.pollCancel() {
			return cell.NewError(cell.ErrValue)
		}
		slice := make([]cell.CellValue, rows)
		for r := 0; r < rows; r++ {
			slice[r] = vals[r*cols+c]
		}
		arg := Value{Val: vm.newArray(rows, 1, slice)}
		if arg.Val.Type == cell.TypeError {
			return arg.Val
		}
		v, err := vm.scalarLambdaResult(fn, []Value{arg})
		if err != nil {
			if vm.aborted == nil {
				vm.aborted = err
			}
			return cell.NewError(cell.ErrValue)
		}
		out[c] = v
	}
	return vm.newArray(1, cols, out)
}
