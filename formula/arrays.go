package formula

import (
	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// MaxArrayCells bounds a single intermediate ArrayMatrix working set
// (matches the architecture's 1 << 22 cells cap).
const MaxArrayCells = 1 << 22

// ArrayMatrix is a row-major in-memory array value. Data holds pointers to no
// Go heap objects (CellValue is pointer-free); arrays live for the duration of
// one VM Run and are referenced through slab-style handles.
type ArrayMatrix struct {
	Rows int
	Cols int
	Data []cell.CellValue
}

// liftArg is one lifted operand: either a scalar or a decoded array.
type liftArg struct {
	scalar cell.CellValue
	arr    *ArrayMatrix
	cv     cell.CellValue // original array handle when lifted from TypeArray
}

func (vm *VM) newArray(rows, cols int, data []cell.CellValue) cell.CellValue {
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	if rows < 0 || cols < 0 {
		return cell.NewError(cell.ErrValue)
	}
	if rows > int(cell.MaxRows) || cols > int(cell.MaxCols) {
		return cell.NewError(cell.ErrNum)
	}
	if rows > MaxArrayCells/cols {
		return cell.NewError(cell.ErrNum)
	}
	if len(data) != rows*cols {
		return cell.NewError(cell.ErrValue)
	}
	h := vm.slab.Alloc(&ArrayMatrix{Rows: rows, Cols: cols, Data: data})
	return cell.NewSlabValue(cell.TypeArray, uint32(h))
}

func (vm *VM) arrayOf(cv cell.CellValue) *ArrayMatrix {
	if cv.Type != cell.TypeArray || cv.Handle == 0 {
		return nil
	}
	obj, ok := vm.slab.TryGet(storage.Handle(cv.Handle))
	if !ok {
		return nil
	}
	arr, _ := obj.(*ArrayMatrix)
	return arr
}

func (vm *VM) refArray(rect RangeRect) (*ArrayMatrix, cell.ErrorCode) {
	rows := int(rect.R2-rect.R1) + 1
	cols := int(rect.C2-rect.C1) + 1
	if rows <= 0 || cols <= 0 {
		return nil, cell.ErrRef
	}
	if rows > int(cell.MaxRows) || cols > int(cell.MaxCols) || rows > MaxArrayCells/cols {
		return nil, cell.ErrNum
	}
	data := make([]cell.CellValue, 0, rows*cols)
	for r := rect.R1; r <= rect.R2; r++ {
		for c := rect.C1; c <= rect.C2; c++ {
			data = append(data, vm.src.CellAt(cell.MakeCoord(rect.Sheet, r, c)))
		}
	}
	return &ArrayMatrix{Rows: rows, Cols: cols, Data: data}, cell.ErrNone
}

// ReferenceArray materializes a reference result as a row-major array of its
// cell values, for CSE array formulas whose body is a plain reference
// ({=Sheet1!A1:C3}). Blank cells become 0, which is how Excel evaluates empty
// cells in an array context. It reports false for a non-reference, a 3-D
// reference, or a rectangle beyond the array working-set cap.
func (vm *VM) ReferenceArray(v Value) (rows, cols int, data []cell.CellValue, ok bool) {
	if v.Ref == nil || v.Span3D {
		return 0, 0, nil, false
	}
	arr, ec := vm.refArray(*v.Ref)
	if ec != cell.ErrNone {
		return 0, 0, nil, false
	}
	for i, cv := range arr.Data {
		if cv.Type == cell.TypeEmpty {
			arr.Data[i] = cell.NewNumber(0)
		}
	}
	return arr.Rows, arr.Cols, arr.Data, true
}

// liftArg converts a scalar, single-cell reference, array-backed value, or
// multi-cell reference into a scalar-or-array operand. Multi-cell references
// materialize into an ArrayMatrix for array lifting/broadcasting.
func (vm *VM) liftArg(v Value) (liftArg, cell.ErrorCode) {
	if v.Span3D {
		return liftArg{}, cell.ErrValue
	}
	if v.Ref != nil {
		rect := *v.Ref
		rows := int(rect.R2-rect.R1) + 1
		cols := int(rect.C2-rect.C1) + 1
		if rows == 1 && cols == 1 {
			return liftArg{scalar: vm.src.CellAt(cell.MakeCoord(rect.Sheet, rect.R1, rect.C1))}, cell.ErrNone
		}
		arr, ec := vm.refArray(rect)
		if ec != cell.ErrNone {
			return liftArg{}, ec
		}
		return liftArg{arr: arr}, cell.ErrNone
	}
	if v.Val.Type == cell.TypeArray {
		arr := vm.arrayOf(v.Val)
		if arr == nil {
			return liftArg{}, cell.ErrValue
		}
		return liftArg{arr: arr, cv: v.Val}, cell.ErrNone
	}
	return liftArg{scalar: v.Val}, cell.ErrNone
}

func (vm *VM) liftOperands(vals []Value) ([]liftArg, cell.ErrorCode) {
	out := make([]liftArg, len(vals))
	for i, v := range vals {
		a, ec := vm.liftArg(v)
		if ec != cell.ErrNone {
			return nil, ec
		}
		out[i] = a
	}
	return out, cell.ErrNone
}

func broadcastDims(args []liftArg) (rows, cols int, lifted bool) {
	for _, a := range args {
		if a.arr == nil {
			continue
		}
		lifted = true
		if a.arr.Rows > rows {
			rows = a.arr.Rows
		}
		if a.arr.Cols > cols {
			cols = a.arr.Cols
		}
	}
	return rows, cols, lifted
}

func (a liftArg) at(r, c, rows, cols int) (cell.CellValue, bool) {
	if a.arr == nil {
		return a.scalar, true
	}
	rr, cc := r, c
	if a.arr.Rows == 1 {
		rr = 0
	} else if r >= a.arr.Rows {
		// Arrays shorter than the broadcast rectangle pair by position for
		// the rows they cover; the excess positions become #N/A, matching
		// Excel ({1;2;3;4}*{1;2}).
		return cell.CellValue{}, false
	}
	if a.arr.Cols == 1 {
		cc = 0
	} else if c >= a.arr.Cols {
		return cell.CellValue{}, false
	}
	return a.arr.Data[rr*a.arr.Cols+cc], true
}

// evalLift applies fn element-wise over the broadcast union of args. Elements
// outside a non-broadcastable dimension become #N/A.
func (vm *VM) evalLift(args []liftArg, fn func([]cell.CellValue) cell.CellValue) cell.CellValue {
	rows, cols, _ := broadcastDims(args)
	if rows <= 0 {
		rows = 1
	}
	if cols <= 0 {
		cols = 1
	}
	if rows > int(cell.MaxRows) || cols > int(cell.MaxCols) || rows > MaxArrayCells/cols {
		return cell.NewError(cell.ErrNum)
	}
	data := make([]cell.CellValue, rows*cols)
	scalars := make([]cell.CellValue, len(args))
	idx := 0
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			if idx&255 == 0 && vm.pollCancel() {
				return cell.NewError(cell.ErrValue)
			}
			idx++
			ok := true
			for i, a := range args {
				v, in := a.at(r, c, rows, cols)
				if !in {
					ok = false
					break
				}
				scalars[i] = v
			}
			if !ok {
				data[r*cols+c] = cell.NewError(cell.ErrNA)
				continue
			}
			data[r*cols+c] = fn(scalars)
		}
	}
	return vm.newArray(rows, cols, data)
}

// liftCall runs an eager scalar built-in element-wise when any argument is an
// array (or materializes a multi-cell reference into an array).
func (vm *VM) liftCall(fn *Builtin, args []Value) (Value, bool) {
	lifted, ec := vm.liftOperands(args)
	if ec != cell.ErrNone {
		return Value{Val: cell.NewError(ec)}, true
	}
	if _, _, any := broadcastDims(lifted); !any {
		return Value{}, false
	}
	res := vm.evalLift(lifted, func(scalars []cell.CellValue) cell.CellValue {
		sargs := make([]Value, len(scalars))
		for i, c := range scalars {
			sargs[i] = Value{Val: c}
		}
		return fn.Fn(vm, sargs)
	})
	return Value{Val: res}, true
}

// liftSelected runs fn element-wise over the arguments listed in idx while
// passing the remaining arguments unchanged (for functions whose other
// arguments are collections, such as WORKDAY's holidays range). It reports
// whether any selected argument was an array.
func (vm *VM) liftSelected(args []Value, idx []int, fn func([]Value) cell.CellValue) (cell.CellValue, bool) {
	largs := make([]liftArg, len(idx))
	for i, ai := range idx {
		la, ec := vm.liftArg(args[ai])
		if ec != cell.ErrNone {
			return cell.NewError(ec), true
		}
		largs[i] = la
	}
	if _, _, lifted := broadcastDims(largs); !lifted {
		return cell.CellValue{}, false
	}
	return vm.evalLift(largs, func(scalars []cell.CellValue) cell.CellValue {
		sargs := append([]Value(nil), args...)
		for i, ai := range idx {
			sargs[ai] = Value{Val: scalars[i]}
		}
		return fn(sargs)
	}), true
}

func (vm *VM) liftBinary(a, b Value, fn func(cell.CellValue, cell.CellValue) cell.CellValue) (cell.CellValue, bool) {
	la, ec := vm.liftArg(a)
	if ec != cell.ErrNone {
		return cell.NewError(ec), true
	}
	lb, ec := vm.liftArg(b)
	if ec != cell.ErrNone {
		return cell.NewError(ec), true
	}
	args := []liftArg{la, lb}
	if _, _, lifted := broadcastDims(args); !lifted {
		return cell.CellValue{}, false
	}
	return vm.evalLift(args, func(scalars []cell.CellValue) cell.CellValue {
		return fn(scalars[0], scalars[1])
	}), true
}

func (vm *VM) liftUnary(a Value, fn func(cell.CellValue) cell.CellValue) (cell.CellValue, bool) {
	la, ec := vm.liftArg(a)
	if ec != cell.ErrNone {
		return cell.NewError(ec), true
	}
	if la.arr == nil {
		return cell.CellValue{}, false
	}
	return vm.evalLift([]liftArg{la}, func(scalars []cell.CellValue) cell.CellValue {
		return fn(scalars[0])
	}), true
}

// materializeLift returns a scalar or array CellValue representing l.
func (vm *VM) materializeLift(l liftArg) cell.CellValue {
	if l.arr == nil {
		return l.scalar
	}
	if l.cv.Type == cell.TypeArray {
		return l.cv
	}
	data := append([]cell.CellValue(nil), l.arr.Data...)
	return vm.newArray(l.arr.Rows, l.arr.Cols, data)
}

func (vm *VM) evalLiftThunk(t ArgThunk) (liftArg, error) {
	v, err := vm.EvalThunk(t)
	if err != nil {
		return liftArg{}, err
	}
	a, ec := vm.liftArg(v)
	if ec != cell.ErrNone {
		return liftArg{scalar: cell.NewError(ec)}, nil
	}
	return a, nil
}

func (vm *VM) isArrayValue(cv cell.CellValue) bool {
	return cv.Type == cell.TypeArray
}
