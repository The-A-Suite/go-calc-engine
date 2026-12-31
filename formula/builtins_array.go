package formula

import "github.com/The-A-Suite/go-calc-engine/cell"

// builtinCountBlank counts empty cells and empty-string cells in its argument.
func builtinCountBlank(vm *VM, args []Value) cell.CellValue {
	n := 0
	blank := func(c cell.CellValue) {
		switch c.Type {
		case cell.TypeEmpty:
			n++
		case cell.TypeString:
			if vm.resolve(c.Handle) == "" {
				n++
			}
		}
	}
	for _, arg := range args {
		if unusableRangeArg(arg) {
			return cell.NewError(cell.ErrValue)
		}
		if arg.Ref != nil || vm.isArrayValue(arg.Val) {
			vm.eachCell(arg, blank)
		} else {
			blank(arg.Val)
		}
	}
	return cell.NewNumber(float64(n))
}

// builtinTranspose returns the transposed array. Empty range cells become 0,
// matching Excel's TRANSPOSE behavior.
func builtinTranspose(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if args[0].Ref != nil {
		for i, c := range vals {
			if c.Type == cell.TypeEmpty {
				vals[i] = cell.NewNumber(0)
			}
		}
	}
	if rows > 0 && cols > 0 && cols > MaxArrayCells/rows {
		return cell.NewError(cell.ErrNum)
	}
	out := make([]cell.CellValue, rows*cols)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			out[c*rows+r] = vals[r*cols+c]
		}
	}
	return vm.newArray(cols, rows, out)
}

// builtinMMult multiplies two numeric matrices, requiring array1.Cols ==
// array2.Rows.
func builtinMMult(vm *VM, args []Value) cell.CellValue {
	r1, c1, v1 := vm.rectCells(args[0])
	r2, c2, v2 := vm.rectCells(args[1])
	if c1 != r2 {
		return cell.NewError(cell.ErrValue)
	}
	a, errv := numericMatrix(v1)
	if errv != nil {
		return *errv
	}
	b, errv := numericMatrix(v2)
	if errv != nil {
		return *errv
	}
	if r1 > 0 && c2 > MaxArrayCells/r1 {
		return cell.NewError(cell.ErrNum)
	}
	if r1 > int(cell.MaxRows) || c2 > int(cell.MaxCols) {
		return cell.NewError(cell.ErrNum)
	}
	out := make([]cell.CellValue, r1*c2)
	for i := 0; i < r1; i++ {
		for j := 0; j < c2; j++ {
			sum := 0.0
			for k := 0; k < c1; k++ {
				sum += a[i*c1+k] * b[k*c2+j]
			}
			out[i*c2+j] = cell.NewNumber(sum)
		}
	}
	return vm.newArray(r1, c2, out)
}

func numericMatrix(vals []cell.CellValue) ([]float64, *cell.CellValue) {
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
