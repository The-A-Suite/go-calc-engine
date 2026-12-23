package formula

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// argMissing reports whether an optional argument was omitted or left empty.
func argMissing(args []Value, i int) bool {
	if i >= len(args) {
		return true
	}
	v := args[i]
	if v.Ref != nil {
		return false
	}
	return v.Val.Type == cell.TypeEmpty || v.Val.Type == cell.TypeOmitted
}

// dimOf evaluates a dimension argument and truncates it toward zero.
func (vm *VM) dimOf(v Value) (int, *cell.CellValue) {
	f, errv := vm.numOf(v)
	if errv != nil {
		return 0, errv
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	if f > float64(MaxArrayCells)+1 || f < -float64(MaxArrayCells)-1 {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	return int(math.Trunc(f)), nil
}

func (vm *VM) matrixLimits(rows, cols int) *cell.CellValue {
	if rows < 0 || cols < 0 {
		e := cell.NewError(cell.ErrValue)
		return &e
	}
	if rows == 0 || cols == 0 {
		e := cell.NewError(cell.ErrCalc)
		return &e
	}
	if rows > int(cell.MaxRows) || cols > int(cell.MaxCols) || rows > MaxArrayCells/cols {
		e := cell.NewError(cell.ErrNum)
		return &e
	}
	return nil
}

func (vm *VM) boolArg(v Value, def bool) (bool, *cell.CellValue) {
	if v.Ref == nil && (v.Val.Type == cell.TypeEmpty || v.Val.Type == cell.TypeOmitted) {
		return def, nil
	}
	sv := vm.scalar(v)
	if sv.Type == cell.TypeError {
		return false, &sv
	}
	b, ec := cell.ToBool(sv, vm.resolve)
	if ec != cell.ErrNone {
		e := cell.NewError(ec)
		return false, &e
	}
	return b, nil
}

// builtinSequence implements SEQUENCE(rows, [columns], [start], [step]).
func builtinSequence(vm *VM, args []Value) cell.CellValue {
	rows, errv := vm.dimOf(args[0])
	if errv != nil {
		return *errv
	}
	cols := 1
	if !argMissing(args, 1) {
		c, errv := vm.dimOf(args[1])
		if errv != nil {
			return *errv
		}
		cols = c
	}
	if errv := vm.matrixLimits(rows, cols); errv != nil {
		return *errv
	}
	start := 1.0
	if !argMissing(args, 2) {
		f, errv := vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		start = f
	}
	step := 1.0
	if !argMissing(args, 3) {
		f, errv := vm.numOf(args[3])
		if errv != nil {
			return *errv
		}
		step = f
	}
	if vm.pollCancel() {
		return cell.NewError(cell.ErrValue)
	}
	data := make([]cell.CellValue, rows*cols)
	for i := range data {
		if i&63 == 0 && vm.pollCancel() {
			return cell.NewError(cell.ErrValue)
		}
		data[i] = cell.NewNumber(start + step*float64(i))
	}
	return vm.newArray(rows, cols, data)
}

// builtinRandArray implements RANDARRAY([rows], [columns], [min], [max], [whole_number]).
func builtinRandArray(vm *VM, args []Value) cell.CellValue {
	rows := 1
	if !argMissing(args, 0) {
		r, errv := vm.dimOf(args[0])
		if errv != nil {
			return *errv
		}
		rows = r
	}
	cols := 1
	if !argMissing(args, 1) {
		c, errv := vm.dimOf(args[1])
		if errv != nil {
			return *errv
		}
		cols = c
	}
	if errv := vm.matrixLimits(rows, cols); errv != nil {
		return *errv
	}
	minV, maxV := 0.0, 1.0
	if !argMissing(args, 2) {
		f, errv := vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		minV = f
	}
	if !argMissing(args, 3) {
		f, errv := vm.numOf(args[3])
		if errv != nil {
			return *errv
		}
		maxV = f
	}
	whole := false
	if !argMissing(args, 4) {
		b, errv := vm.boolArg(args[4], false)
		if errv != nil {
			return *errv
		}
		whole = b
	}
	if minV > maxV {
		return cell.NewError(cell.ErrValue)
	}
	if whole && (minV != math.Trunc(minV) || maxV != math.Trunc(maxV)) {
		return cell.NewError(cell.ErrValue)
	}
	var lo, hi int64
	if whole {
		if math.Abs(minV) > 1<<53 || math.Abs(maxV) > 1<<53 {
			return cell.NewError(cell.ErrNum)
		}
		lo, hi = int64(minV), int64(maxV)
	}
	if vm.rng == nil {
		vm.resetRandom()
	}
	if vm.pollCancel() {
		return cell.NewError(cell.ErrValue)
	}
	data := make([]cell.CellValue, rows*cols)
	for i := range data {
		if i&63 == 0 && vm.pollCancel() {
			return cell.NewError(cell.ErrValue)
		}
		if whole {
			span := hi - lo + 1
			if span <= 0 {
				return cell.NewError(cell.ErrNum)
			}
			data[i] = cell.NewNumber(float64(lo + vm.rng.Int64N(span)))
			continue
		}
		data[i] = cell.NewNumber(minV + vm.rng.Float64()*(maxV-minV))
	}
	return vm.newArray(rows, cols, data)
}

// builtinFilter implements FILTER(array, include, [if_empty]).
func builtinFilter(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	incRows, incCols, incVals := vm.rectCells(args[1])
	if (incRows != 1 && incCols != 1) || len(incVals) == 0 {
		return cell.NewError(cell.ErrValue)
	}
	n := len(incVals)
	byRows := false
	switch {
	case incCols == 1 && incRows == rows:
		byRows = true
	case incRows == 1 && incCols == cols:
		byRows = false
	default:
		return cell.NewError(cell.ErrValue)
	}
	keep := make([]bool, n)
	for i, c := range incVals {
		if c.Type == cell.TypeError {
			return c
		}
		b, ec := cell.ToBool(c, vm.resolve)
		if ec != cell.ErrNone {
			return cell.NewError(ec)
		}
		keep[i] = b
	}

	var out []cell.CellValue
	outRows, outCols := 0, 0
	if byRows {
		for r := 0; r < rows; r++ {
			if keep[r] {
				outRows++
				out = append(out, vals[r*cols:(r+1)*cols]...)
			}
		}
		outCols = cols
	} else {
		for c := 0; c < cols; c++ {
			if keep[c] {
				outCols++
			}
		}
		outRows = rows
		if outCols > 0 {
			out = make([]cell.CellValue, 0, outRows*outCols)
			for r := 0; r < outRows; r++ {
				for c := 0; c < cols; c++ {
					if keep[c] {
						out = append(out, vals[r*cols+c])
					}
				}
			}
		}
	}
	if outRows == 0 || outCols == 0 {
		if len(args) >= 3 && !argMissing(args, 2) {
			return vm.materializeResult(args[2])
		}
		return cell.NewError(cell.ErrCalc)
	}
	return vm.newArray(outRows, outCols, out)
}

// materializeResult converts a Value into a computed CellValue/array suitable
// for returning from a built-in.
func (vm *VM) materializeResult(v Value) cell.CellValue {
	if v.Ref == nil {
		if v.Val.Type == cell.TypeArray {
			rows, cols, data := vm.rectCells(v)
			return vm.newArray(rows, cols, append([]cell.CellValue(nil), data...))
		}
		return v.Val
	}
	rows, cols, data := vm.rectCells(v)
	return vm.newArray(rows, cols, append([]cell.CellValue(nil), data...))
}

// sortRank orders values as Number (and Empty) < Text < Boolean < Error.
func sortRank(c cell.CellValue) int {
	switch c.Type {
	case cell.TypeEmpty, cell.TypeNumber:
		return 0
	case cell.TypeString:
		return 1
	case cell.TypeBool:
		return 2
	case cell.TypeError:
		return 3
	}
	return 4
}

// sortCompare compares two values for SORT/SORTBY. Errors always compare equal
// so stable sorting preserves their original relative order.
func sortCompare(a, b cell.CellValue, res cell.StringResolver) int {
	ra, rb := sortRank(a), sortRank(b)
	if ra == 3 || rb == 3 {
		switch {
		case ra == 3 && rb == 3:
			return 0
		case ra == 3:
			return 1
		default:
			return -1
		}
	}
	if ra != rb {
		if ra < rb {
			return -1
		}
		return 1
	}
	switch ra {
	case 0:
		xa, xb := 0.0, 0.0
		if a.Type == cell.TypeNumber {
			xa = a.Num
		}
		if b.Type == cell.TypeNumber {
			xb = b.Num
		}
		switch {
		case xa < xb:
			return -1
		case xa > xb:
			return 1
		}
		return 0
	case 1:
		return strings.Compare(strings.ToLower(res(a.Handle)), strings.ToLower(res(b.Handle)))
	case 2:
		ba, bb := 0, 0
		if a.Bool {
			ba = 1
		}
		if b.Bool {
			bb = 1
		}
		return ba - bb
	}
	return 0
}

// builtinSort implements SORT(array, [sort_index], [sort_order], [by_col]).
func builtinSort(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	idx := 1
	if !argMissing(args, 1) {
		i, errv := vm.intArg(args[1])
		if errv != nil {
			return *errv
		}
		idx = i
	}
	order := 1
	if !argMissing(args, 2) {
		o, errv := vm.intArg(args[2])
		if errv != nil {
			return *errv
		}
		order = o
	}
	if order != 1 && order != -1 {
		return cell.NewError(cell.ErrValue)
	}
	byCol := false
	if !argMissing(args, 3) {
		b, errv := vm.boolArg(args[3], false)
		if errv != nil {
			return *errv
		}
		byCol = b
	}
	out := append([]cell.CellValue(nil), vals...)
	if byCol {
		if idx < 1 || idx > rows {
			return cell.NewError(cell.ErrValue)
		}
		orderIdx := make([]int, cols)
		for i := range orderIdx {
			orderIdx[i] = i
		}
		row := idx - 1
		sort.SliceStable(orderIdx, func(i, j int) bool {
			cmp := sortCompare(vals[row*cols+orderIdx[i]], vals[row*cols+orderIdx[j]], vm.resolve)
			return order > 0 && cmp < 0 || order < 0 && cmp > 0
		})
		for r := 0; r < rows; r++ {
			for c := 0; c < cols; c++ {
				out[r*cols+c] = vals[r*cols+orderIdx[c]]
			}
		}
	} else {
		if idx < 1 || idx > cols {
			return cell.NewError(cell.ErrValue)
		}
		orderIdx := make([]int, rows)
		for i := range orderIdx {
			orderIdx[i] = i
		}
		col := idx - 1
		sort.SliceStable(orderIdx, func(i, j int) bool {
			cmp := sortCompare(vals[orderIdx[i]*cols+col], vals[orderIdx[j]*cols+col], vm.resolve)
			return order > 0 && cmp < 0 || order < 0 && cmp > 0
		})
		for r := 0; r < rows; r++ {
			copy(out[r*cols:(r+1)*cols], vals[orderIdx[r]*cols:(orderIdx[r]+1)*cols])
		}
	}
	return vm.newArray(rows, cols, out)
}

type sortByKey struct {
	vals  []cell.CellValue
	order int
}

// builtinSortBy implements SORTBY(array, by_array1, [sort_order1], ...).
func builtinSortBy(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	var keys []sortByKey
	byRows := true
	orientationSet := false
	for i := 1; i < len(args); {
		kRows, kCols, kVals := vm.rectCells(args[i])
		if (kRows != 1 && kCols != 1) || len(kVals) == 0 {
			return cell.NewError(cell.ErrValue)
		}
		var thisByRows bool
		n := len(kVals)
		switch {
		case kCols == 1 && kRows == rows:
			thisByRows = true
		case kRows == 1 && kCols == cols:
			thisByRows = false
		default:
			return cell.NewError(cell.ErrValue)
		}
		if n != rows && n != cols {
			return cell.NewError(cell.ErrValue)
		}
		if orientationSet && thisByRows != byRows {
			return cell.NewError(cell.ErrValue)
		}
		byRows, orientationSet = thisByRows, true
		order := 1
		if i+1 < len(args) {
			o, errv := vm.intArg(args[i+1])
			if errv != nil {
				return *errv
			}
			if o != 1 && o != -1 {
				return cell.NewError(cell.ErrValue)
			}
			order = o
			i += 2
		} else {
			i++
		}
		keys = append(keys, sortByKey{vals: kVals, order: order})
	}
	if len(keys) == 0 {
		return cell.NewError(cell.ErrValue)
	}
	if byRows {
		if len(keys[0].vals) != rows {
			return cell.NewError(cell.ErrValue)
		}
		orderIdx := make([]int, rows)
		for i := range orderIdx {
			orderIdx[i] = i
		}
		sort.SliceStable(orderIdx, func(i, j int) bool {
			for _, k := range keys {
				cmp := sortCompare(k.vals[orderIdx[i]], k.vals[orderIdx[j]], vm.resolve)
				if cmp != 0 {
					return (k.order > 0 && cmp < 0) || (k.order < 0 && cmp > 0)
				}
			}
			return false
		})
		out := make([]cell.CellValue, 0, rows*cols)
		for _, r := range orderIdx {
			out = append(out, vals[r*cols:(r+1)*cols]...)
		}
		return vm.newArray(rows, cols, out)
	}
	if len(keys[0].vals) != cols {
		return cell.NewError(cell.ErrValue)
	}
	orderIdx := make([]int, cols)
	for i := range orderIdx {
		orderIdx[i] = i
	}
	sort.SliceStable(orderIdx, func(i, j int) bool {
		for _, k := range keys {
			cmp := sortCompare(k.vals[orderIdx[i]], k.vals[orderIdx[j]], vm.resolve)
			if cmp != 0 {
				return (k.order > 0 && cmp < 0) || (k.order < 0 && cmp > 0)
			}
		}
		return false
	})
	out := make([]cell.CellValue, rows*cols)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			out[r*cols+c] = vals[r*cols+orderIdx[c]]
		}
	}
	return vm.newArray(rows, cols, out)
}

func valueKey(c cell.CellValue, res cell.StringResolver) string {
	switch c.Type {
	case cell.TypeEmpty:
		return "E"
	case cell.TypeNumber:
		bits := math.Float64bits(c.Num)
		if c.Num == 0 {
			bits = 0
		}
		return "N" + strconv.FormatUint(bits, 16)
	case cell.TypeString:
		return "S" + strings.ToLower(res(c.Handle))
	case cell.TypeBool:
		if c.Bool {
			return "B1"
		}
		return "B0"
	case cell.TypeError:
		return "E" + strconv.Itoa(int(c.Err))
	}
	return "?"
}

// builtinUnique implements UNIQUE(array, [by_col], [exactly_once]).
func builtinUnique(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	byCol := false
	if !argMissing(args, 1) {
		b, errv := vm.boolArg(args[1], false)
		if errv != nil {
			return *errv
		}
		byCol = b
	}
	exactlyOnce := false
	if !argMissing(args, 2) {
		b, errv := vm.boolArg(args[2], false)
		if errv != nil {
			return *errv
		}
		exactlyOnce = b
	}
	allEmpty := true
	for _, c := range vals {
		if c.Type != cell.TypeEmpty {
			allEmpty = false
			break
		}
	}
	if allEmpty {
		return cell.NewError(cell.ErrCalc)
	}
	n := rows
	if byCol {
		n = cols
	}
	keys := make([]string, n)
	counts := make(map[string]int, n)
	for k := 0; k < n; k++ {
		var b strings.Builder
		if byCol {
			for r := 0; r < rows; r++ {
				b.WriteString(valueKey(vals[r*cols+k], vm.resolve))
				b.WriteByte('\x1f')
			}
		} else {
			for c := 0; c < cols; c++ {
				b.WriteString(valueKey(vals[k*cols+c], vm.resolve))
				b.WriteByte('\x1f')
			}
		}
		keys[k] = b.String()
		counts[keys[k]]++
	}
	var keep []int
	seen := make(map[string]bool)
	for k := 0; k < n; k++ {
		if exactlyOnce {
			if counts[keys[k]] == 1 && !seen[keys[k]] {
				keep = append(keep, k)
				seen[keys[k]] = true
			}
			continue
		}
		if !seen[keys[k]] {
			seen[keys[k]] = true
			keep = append(keep, k)
		}
	}
	if len(keep) == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	if byCol {
		out := make([]cell.CellValue, rows*len(keep))
		for r := 0; r < rows; r++ {
			for j, c := range keep {
				out[r*len(keep)+j] = vals[r*cols+c]
			}
		}
		return vm.newArray(rows, len(keep), out)
	}
	out := make([]cell.CellValue, 0, len(keep)*cols)
	for _, r := range keep {
		out = append(out, vals[r*cols:(r+1)*cols]...)
	}
	return vm.newArray(len(keep), cols, out)
}

// builtinHStack implements HSTACK(array1, ...).
func builtinHStack(vm *VM, args []Value) cell.CellValue {
	type mat struct {
		rows, cols int
		vals       []cell.CellValue
	}
	var mats []mat
	maxRows, totalCols := 0, 0
	addMat := func(arg Value) {
		r, c, v := vm.rectCells(arg)
		mats = append(mats, mat{r, c, v})
		if r > maxRows {
			maxRows = r
		}
		totalCols += c
	}
	for _, arg := range args {
		if arg.Span3D && len(arg.Areas) > 1 {
			// Excel places each sheet of a 3D reference side by side.
			for i := range arg.Areas {
				area := arg.Areas[i]
				addMat(Value{Ref: &area})
			}
			continue
		}
		addMat(arg)
	}
	if errv := vm.matrixLimits(maxRows, totalCols); errv != nil {
		return *errv
	}
	na := cell.NewError(cell.ErrNA)
	out := make([]cell.CellValue, maxRows*totalCols)
	for i := range out {
		out[i] = na
	}
	colOff := 0
	for _, m := range mats {
		for r := 0; r < m.rows; r++ {
			copy(out[r*totalCols+colOff:r*totalCols+colOff+m.cols], m.vals[r*m.cols:(r+1)*m.cols])
		}
		colOff += m.cols
	}
	return vm.newArray(maxRows, totalCols, out)
}

// builtinVStack implements VSTACK(array1, ...).
func builtinVStack(vm *VM, args []Value) cell.CellValue {
	type mat struct {
		rows, cols int
		vals       []cell.CellValue
	}
	mats := make([]mat, len(args))
	maxCols, totalRows := 0, 0
	for i, arg := range args {
		r, c, v := vm.rectCells(arg)
		mats[i] = mat{r, c, v}
		if c > maxCols {
			maxCols = c
		}
		totalRows += r
	}
	if errv := vm.matrixLimits(totalRows, maxCols); errv != nil {
		return *errv
	}
	na := cell.NewError(cell.ErrNA)
	out := make([]cell.CellValue, totalRows*maxCols)
	for i := range out {
		out[i] = na
	}
	rowOff := 0
	for _, m := range mats {
		for r := 0; r < m.rows; r++ {
			copy(out[(rowOff+r)*maxCols:(rowOff+r)*maxCols+m.cols], m.vals[r*m.cols:(r+1)*m.cols])
		}
		rowOff += m.rows
	}
	return vm.newArray(totalRows, maxCols, out)
}

func builtinToCol(vm *VM, args []Value) cell.CellValue { return builtinToVector(vm, args, true) }
func builtinToRow(vm *VM, args []Value) cell.CellValue { return builtinToVector(vm, args, false) }

func builtinToVector(vm *VM, args []Value, toCol bool) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	ignore := 0
	if !argMissing(args, 1) {
		i, errv := vm.intArg(args[1])
		if errv != nil {
			return *errv
		}
		ignore = i
	}
	if ignore < 0 || ignore > 3 {
		return cell.NewError(cell.ErrValue)
	}
	byCol := false
	if !argMissing(args, 2) {
		b, errv := vm.boolArg(args[2], false)
		if errv != nil {
			return *errv
		}
		byCol = b
	}
	ignoreBlank := ignore == 1 || ignore == 3
	ignoreErr := ignore == 2 || ignore == 3
	collect := func(c cell.CellValue) bool {
		if ignoreBlank && c.Type == cell.TypeEmpty {
			return false
		}
		if ignoreErr && c.Type == cell.TypeError {
			return false
		}
		return true
	}
	var out []cell.CellValue
	if byCol {
		for c := 0; c < cols; c++ {
			for r := 0; r < rows; r++ {
				v := vals[r*cols+c]
				if collect(v) {
					out = append(out, v)
				}
			}
		}
	} else {
		for _, v := range vals {
			if collect(v) {
				out = append(out, v)
			}
		}
	}
	if len(out) == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	if errv := vm.matrixLimits(len(out), 1); errv != nil {
		return *errv
	}
	if toCol {
		return vm.newArray(len(out), 1, out)
	}
	return vm.newArray(1, len(out), out)
}

func builtinWrapCols(vm *VM, args []Value) cell.CellValue { return builtinWrap(vm, args, true) }
func builtinWrapRows(vm *VM, args []Value) cell.CellValue { return builtinWrap(vm, args, false) }

func builtinWrap(vm *VM, args []Value, toCols bool) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	if rows != 1 && cols != 1 {
		return cell.NewError(cell.ErrValue)
	}
	wrapF, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if math.IsNaN(wrapF) || math.IsInf(wrapF, 0) || wrapF <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	wrap := int(math.Trunc(wrapF))
	if wrap <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	pad := cell.NewError(cell.ErrNA)
	if len(args) >= 3 && !argMissing(args, 2) {
		pad = vm.scalar(args[2])
	}
	n := len(vals)
	if toCols {
		outCols := (n + wrap - 1) / wrap
		if errv := vm.matrixLimits(wrap, outCols); errv != nil {
			return *errv
		}
		out := make([]cell.CellValue, wrap*outCols)
		for i := range out {
			out[i] = pad
		}
		for i, v := range vals {
			out[(i%wrap)*outCols+i/wrap] = v
		}
		return vm.newArray(wrap, outCols, out)
	}
	outRows := (n + wrap - 1) / wrap
	if errv := vm.matrixLimits(outRows, wrap); errv != nil {
		return *errv
	}
	out := make([]cell.CellValue, outRows*wrap)
	for i := range out {
		out[i] = pad
	}
	copy(out, vals)
	return vm.newArray(outRows, wrap, out)
}

// resolveTakeDropBounds computes the selected row/col interval.
func takeRange(n, count int, take bool) (start, end int, ok bool) {
	if take {
		if count == 0 {
			return 0, 0, false
		}
		if count > 0 {
			if count > n {
				count = n
			}
			return 0, count, true
		}
		count = -count
		if count > n {
			count = n
		}
		return n - count, n, true
	}
	if count == 0 {
		return 0, n, true
	}
	if count > 0 {
		if count >= n {
			return 0, 0, false
		}
		return count, n, true
	}
	count = -count
	if count >= n {
		return 0, 0, false
	}
	return 0, n - count, true
}

func builtinTake(vm *VM, args []Value) cell.CellValue { return builtinTakeDrop(vm, args, true) }
func builtinDrop(vm *VM, args []Value) cell.CellValue { return builtinTakeDrop(vm, args, false) }

func builtinTakeDrop(vm *VM, args []Value, take bool) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	rc, errv := vm.intArg(args[1])
	if errv != nil {
		return *errv
	}
	r1, r2, ok := takeRange(rows, rc, take)
	if !ok {
		return cell.NewError(cell.ErrCalc)
	}
	c1, c2, ok := 0, cols, true
	if !argMissing(args, 2) {
		cc, errv := vm.intArg(args[2])
		if errv != nil {
			return *errv
		}
		c1, c2, ok = takeRange(cols, cc, take)
	}
	if !ok || r2 <= r1 || c2 <= c1 {
		return cell.NewError(cell.ErrCalc)
	}
	out := make([]cell.CellValue, 0, (r2-r1)*(c2-c1))
	for r := r1; r < r2; r++ {
		out = append(out, vals[r*cols+c1:r*cols+c2]...)
	}
	return vm.newArray(r2-r1, c2-c1, out)
}

// builtinExpand implements EXPAND(array, rows, [columns], [pad_with]).
func builtinExpand(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	newRows, errv := vm.dimOf(args[1])
	if errv != nil {
		return *errv
	}
	newCols := cols
	if !argMissing(args, 2) {
		c, errv := vm.dimOf(args[2])
		if errv != nil {
			return *errv
		}
		newCols = c
	}
	if errv := vm.matrixLimits(newRows, newCols); errv != nil {
		return *errv
	}
	if newRows < rows || newCols < cols {
		return cell.NewError(cell.ErrValue)
	}
	pad := cell.NewError(cell.ErrNA)
	if len(args) >= 4 && !argMissing(args, 3) {
		pad = vm.scalar(args[3])
	}
	out := make([]cell.CellValue, newRows*newCols)
	for i := range out {
		out[i] = pad
	}
	for r := 0; r < rows; r++ {
		copy(out[r*newCols:r*newCols+cols], vals[r*cols:(r+1)*cols])
	}
	return vm.newArray(newRows, newCols, out)
}

// resolveIndexArg maps a 1-based (or negative from-end) index to a 0-based one.
func resolveIndexArg(idx, dim int) (int, bool) {
	if idx == 0 {
		return 0, false
	}
	if idx > 0 {
		if idx > dim {
			return 0, false
		}
		return idx - 1, true
	}
	if -idx > dim {
		return 0, false
	}
	return dim + idx, true
}

func builtinChooseCols(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	idxs := make([]int, 0, len(args)-1)
	for _, a := range args[1:] {
		i, errv := vm.intArg(a)
		if errv != nil {
			return *errv
		}
		ci, ok := resolveIndexArg(i, cols)
		if !ok {
			return cell.NewError(cell.ErrValue)
		}
		idxs = append(idxs, ci)
	}
	out := make([]cell.CellValue, 0, rows*len(idxs))
	for r := 0; r < rows; r++ {
		for _, c := range idxs {
			out = append(out, vals[r*cols+c])
		}
	}
	return vm.newArray(rows, len(idxs), out)
}

func builtinChooseRows(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	idxs := make([]int, 0, len(args)-1)
	for _, a := range args[1:] {
		i, errv := vm.intArg(a)
		if errv != nil {
			return *errv
		}
		ri, ok := resolveIndexArg(i, rows)
		if !ok {
			return cell.NewError(cell.ErrValue)
		}
		idxs = append(idxs, ri)
	}
	out := make([]cell.CellValue, 0, len(idxs)*cols)
	for _, r := range idxs {
		out = append(out, vals[r*cols:(r+1)*cols]...)
	}
	return vm.newArray(len(idxs), cols, out)
}
