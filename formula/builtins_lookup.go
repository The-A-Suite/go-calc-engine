package formula

import (
	"math"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// intArg evaluates an argument and truncates it toward zero.
func (vm *VM) intArg(v Value) (int, *cell.CellValue) {
	f, errv := vm.numOf(v)
	if errv != nil {
		return 0, errv
	}
	return int(math.Trunc(f)), nil
}

// lookupEqual compares a lookup key to an array element. Text lookups support
// Excel wildcards; everything else follows the equality rules, except that a
// blank cell only matches a blank lookup value (never 0, "" or FALSE), which
// is how Excel lookup functions treat empty cells.
func lookupEqual(lookup, v cell.CellValue, res cell.StringResolver) (bool, cell.CellValue, bool) {
	if lookup.Type == cell.TypeEmpty || v.Type == cell.TypeEmpty {
		return lookup.Type == cell.TypeEmpty && v.Type == cell.TypeEmpty, cell.CellValue{}, false
	}
	if lookup.Type == cell.TypeString && v.Type == cell.TypeString {
		pat := res(lookup.Handle)
		if containsWildcard(pat) || strings.IndexByte(pat, '~') >= 0 {
			return wildcardMatch(pat, res(v.Handle)), cell.CellValue{}, false
		}
	}
	return cell.Equal(lookup, v, res)
}

// lookupEqualLiteral is lookupEqual without wildcard expansion, for exact
// XLOOKUP/XMATCH matching where "*" and "?" are ordinary characters.
func lookupEqualLiteral(lookup, v cell.CellValue, res cell.StringResolver) (bool, cell.CellValue, bool) {
	if lookup.Type == cell.TypeEmpty || v.Type == cell.TypeEmpty {
		return lookup.Type == cell.TypeEmpty && v.Type == cell.TypeEmpty, cell.CellValue{}, false
	}
	return cell.Equal(lookup, v, res)
}

// normalizeLookupKey coerces a blank lookup value to 0 for the classic lookup
// functions (MATCH/VLOOKUP/HLOOKUP/LOOKUP): Excel matches a blank lookup value
// against numeric 0, but not against blank cells or empty text.
func normalizeLookupKey(lookup cell.CellValue) cell.CellValue {
	if lookup.Type == cell.TypeEmpty {
		return cell.NewNumber(0)
	}
	return lookup
}

// rectValues materializes a single-row or single-column reference. It returns
// false when the reference is 2-D after dereferencing, which MATCH rejects.
func (vm *VM) rectValues(v Value) ([]cell.CellValue, bool) {
	if v.Ref == nil {
		if vm.isArrayValue(v.Val) {
			arr := vm.arrayOf(v.Val)
			if arr == nil || (arr.Rows != 1 && arr.Cols != 1) {
				return nil, false
			}
			return append([]cell.CellValue(nil), arr.Data...), true
		}
		return []cell.CellValue{v.Val}, true
	}
	rect := *v.Ref
	height := int(rect.R2-rect.R1) + 1
	width := int(rect.C2-rect.C1) + 1
	if height != 1 && width != 1 {
		return nil, false
	}
	n := height
	if width > n {
		n = width
	}
	vals := make([]cell.CellValue, 0, n)
	for i := 0; i < n; i++ {
		var c cell.Coord
		if height == 1 {
			c = cell.MakeCoord(rect.Sheet, rect.R1, rect.C1+uint32(i))
		} else {
			c = cell.MakeCoord(rect.Sheet, rect.R1+uint32(i), rect.C1)
		}
		vals = append(vals, vm.src.CellAt(c))
	}
	return vals, true
}

// matchTypeArg resolves MATCH's optional match_type argument.
func matchTypeArg(vm *VM, args []Value) (int, *cell.CellValue) {
	matchType := 1
	if len(args) >= 3 {
		f, errv := vm.numOf(args[2])
		if errv != nil {
			return 0, errv
		}
		switch {
		case f > 0:
			matchType = 1
		case f < 0:
			matchType = -1
		default:
			matchType = 0
		}
	}
	return matchType, nil
}

// matchLookupVector materializes MATCH's lookup_array as a 1-D vector.
// References must be a single row or column. Array values may also be 2-D as
// long as every row is identical (searched across the row) or every column is
// identical (searched down the column), which is how Excel treats the arrays
// produced by ROW(range)/COLUMN(range). Other 2-D arrays yield #N/A.
func (vm *VM) matchLookupVector(v Value) ([]cell.CellValue, bool) {
	if v.Ref != nil {
		return vm.rectValues(v)
	}
	if !vm.isArrayValue(v.Val) {
		return []cell.CellValue{v.Val}, true
	}
	arr := vm.arrayOf(v.Val)
	if arr == nil || arr.Rows <= 0 || arr.Cols <= 0 {
		return nil, false
	}
	if arr.Rows == 1 || arr.Cols == 1 {
		return append([]cell.CellValue(nil), arr.Data...), true
	}
	rowUniform := true
	for r := 1; r < arr.Rows && rowUniform; r++ {
		for c := 0; c < arr.Cols; c++ {
			if arr.Data[r*arr.Cols+c] != arr.Data[c] {
				rowUniform = false
				break
			}
		}
	}
	if rowUniform {
		return append([]cell.CellValue(nil), arr.Data[:arr.Cols]...), true
	}
	colUniform := true
	for c := 1; c < arr.Cols && colUniform; c++ {
		for r := 0; r < arr.Rows; r++ {
			if arr.Data[r*arr.Cols+c] != arr.Data[r*arr.Cols] {
				colUniform = false
				break
			}
		}
	}
	if !colUniform {
		return nil, false
	}
	vals := make([]cell.CellValue, arr.Rows)
	for r := 0; r < arr.Rows; r++ {
		vals[r] = arr.Data[r*arr.Cols]
	}
	return vals, true
}

// matchInVector runs one MATCH lookup against a resolved lookup vector.
func matchInVector(vm *VM, raw cell.CellValue, vals []cell.CellValue, matchType int) cell.CellValue {
	lookup := normalizeLookupKey(raw)
	if lookup.Type == cell.TypeError {
		return lookup
	}
	if matchType == 0 {
		for i, v := range vals {
			if v.Type == cell.TypeError {
				continue
			}
			eq, _, _ := lookupEqual(lookup, v, vm.resolve)
			if eq {
				return cell.NewNumber(float64(i + 1))
			}
		}
		return cell.NewError(cell.ErrNA)
	}
	best := -1
	for i, v := range vals {
		if v.Type == cell.TypeError {
			continue
		}
		if v.Type == cell.TypeEmpty {
			continue
		}
		// Approximate MATCH skips entries of a different type instead of
		// treating them as larger (Excel finds 3 in {FALSE,FALSE,44936,...}).
		if v.Type != lookup.Type {
			continue
		}
		cmp, _, hasErr := cell.Compare(v, lookup, vm.resolve)
		if hasErr {
			continue
		}
		if (matchType > 0 && cmp <= 0) || (matchType < 0 && cmp >= 0) {
			best = i
			continue
		}
		break
	}
	if best < 0 {
		return cell.NewError(cell.ErrNA)
	}
	return cell.NewNumber(float64(best + 1))
}

// builtinMatch implements MATCH(lookup, array, [match_type]) for exact and
// approximate ascending/descending searches.
func builtinMatch(vm *VM, args []Value) cell.CellValue {
	matchType, errv := matchTypeArg(vm, args)
	if errv != nil {
		return *errv
	}
	if len(args[1].Areas) > 1 {
		return cell.NewError(cell.ErrValue)
	}
	// A bare error value as the lookup array (MATCH(x,#REF!,0)) propagates
	// its error instead of being searched as a one-element array.
	if args[1].Ref == nil && args[1].Val.Type == cell.TypeError {
		return args[1].Val
	}

	// Array lookup values are matched element-wise against the lookup vector,
	// returning an array of the same shape. This applies to both computed
	// arrays (ROW/COLUMN, array expressions) and multi-cell references.
	if args[0].Ref == nil && vm.isArrayValue(args[0].Val) {
		if arr := vm.arrayOf(args[0].Val); arr != nil && (arr.Rows > 1 || arr.Cols > 1) {
			vals, ok := vm.matchLookupVector(args[1])
			if !ok {
				return cell.NewError(cell.ErrNA)
			}
			data := make([]cell.CellValue, len(arr.Data))
			for i, el := range arr.Data {
				data[i] = matchInVector(vm, el, vals, matchType)
			}
			return vm.newArray(arr.Rows, arr.Cols, data)
		}
	}
	if args[0].Ref != nil && !args[0].Span3D && len(args[0].Areas) == 0 {
		rect := *args[0].Ref
		rows := int(rect.R2-rect.R1) + 1
		cols := int(rect.C2-rect.C1) + 1
		if rows > 1 || cols > 1 {
			if rows > MaxArrayCells/cols {
				return cell.NewError(cell.ErrNum)
			}
			vals, ok := vm.matchLookupVector(args[1])
			if !ok {
				return cell.NewError(cell.ErrNA)
			}
			data := make([]cell.CellValue, 0, rows*cols)
			for r := rect.R1; r <= rect.R2; r++ {
				for c := rect.C1; c <= rect.C2; c++ {
					el := vm.src.CellAt(cell.MakeCoord(rect.Sheet, r, c))
					data = append(data, matchInVector(vm, el, vals, matchType))
				}
			}
			return vm.newArray(rows, cols, data)
		}
	}

	lookup := normalizeLookupKey(vm.scalar(args[0]))
	if lookup.Type == cell.TypeError {
		return lookup
	}
	vals, ok := vm.matchLookupVector(args[1])
	if !ok {
		return cell.NewError(cell.ErrNA)
	}

	if matchType == 0 {
		if args[1].Ref != nil && !lookupWildcardPattern(lookup, vm.resolve) {
			if idx := vm.lookupIndexFor(*args[1].Ref); idx != nil && !idx.hasError {
				if off, found, usable := vm.lookupIndexFind(idx, lookup, false); usable {
					if found {
						return cell.NewNumber(float64(off + 1))
					}
					return cell.NewError(cell.ErrNA)
				}
			}
		}
	}
	return matchInVector(vm, lookup, vals, matchType)
}

// lookupTable resolves a lookup table argument to its dimensions and a cell
// accessor. Excel accepts both references and inline array constants
// (VLOOKUP(x,{1,1;8,2},2)). A bare error value is propagated as an error.
func (vm *VM) lookupTable(v Value) (rows, cols int, cellAt func(r, c int) cell.CellValue, errv *cell.CellValue) {
	if v.Ref != nil {
		rect := *v.Ref
		rows = int(rect.R2-rect.R1) + 1
		cols = int(rect.C2-rect.C1) + 1
		cellAt = func(r, c int) cell.CellValue {
			return vm.src.CellAt(cell.MakeCoord(rect.Sheet, rect.R1+uint32(r), rect.C1+uint32(c)))
		}
		return rows, cols, cellAt, nil
	}
	if len(v.Areas) == 0 && v.Val.Type == cell.TypeError {
		e := v.Val
		return 0, 0, nil, &e
	}
	if vm.isArrayValue(v.Val) {
		if arr := vm.arrayOf(v.Val); arr != nil && arr.Rows > 0 && arr.Cols > 0 {
			cols = arr.Cols
			cellAt = func(r, c int) cell.CellValue { return arr.Data[r*cols+c] }
			return arr.Rows, arr.Cols, cellAt, nil
		}
	}
	na := cell.NewError(cell.ErrNA)
	return 0, 0, nil, &na
}

// builtinVLookup implements VLOOKUP(lookup, table, col_index, [range_lookup]).
// Approximate mode assumes the first column is sorted ascending, as Excel does.
func builtinVLookup(vm *VM, args []Value) cell.CellValue {
	lookup := normalizeLookupKey(vm.scalar(args[0]))
	if lookup.Type == cell.TypeError {
		return lookup
	}
	if len(args[1].Areas) > 1 {
		return cell.NewError(cell.ErrValue)
	}

	col, errv := vm.intArg(args[2])
	if errv != nil {
		return *errv
	}
	if col < 1 {
		return cell.NewError(cell.ErrValue)
	}
	height, width, tableAt, tableErr := vm.lookupTable(args[1])
	if tableErr != nil {
		return *tableErr
	}
	if col > width {
		return cell.NewError(cell.ErrRef)
	}

	approx := true
	if len(args) >= 4 {
		b, ec := cell.ToBool(vm.scalar(args[3]), vm.resolve)
		if ec != cell.ErrNone {
			return cell.NewError(ec)
		}
		approx = b
	}

	resultAt := func(i int) cell.CellValue {
		return tableAt(i, col-1)
	}

	if !approx {
		if args[1].Ref != nil && !lookupWildcardPattern(lookup, vm.resolve) {
			rect := *args[1].Ref
			keyRect := RangeRect{Sheet: rect.Sheet, R1: rect.R1, C1: rect.C1, R2: rect.R2, C2: rect.C1}
			if idx := vm.lookupIndexFor(keyRect); idx != nil {
				if off, found, usable := vm.lookupIndexFind(idx, lookup, false); usable {
					if found {
						return resultAt(off)
					}
					return cell.NewError(cell.ErrNA)
				}
			}
		}
		for i := 0; i < height; i++ {
			key := tableAt(i, 0)
			eq, _, hasErr := lookupEqual(lookup, key, vm.resolve)
			if hasErr {
				continue
			}
			if eq {
				return resultAt(i)
			}
		}
		return cell.NewError(cell.ErrNA)
	}

	best := -1
	for i := 0; i < height; i++ {
		key := tableAt(i, 0)
		if key.Type == cell.TypeError {
			return key
		}
		if key.Type == cell.TypeEmpty {
			continue
		}
		cmp, ev, hasErr := cell.Compare(key, lookup, vm.resolve)
		if hasErr {
			return ev
		}
		if cmp <= 0 {
			best = i
			continue
		}
		break
	}
	if best < 0 {
		return cell.NewError(cell.ErrNA)
	}
	return resultAt(best)
}

// lookupVector extracts a single-row or single-column reference as values.
func lookupVector(vm *VM, v Value) ([]cell.CellValue, bool) {
	if v.Ref == nil {
		return nil, false
	}
	r := *v.Ref
	rows := int(r.R2-r.R1) + 1
	cols := int(r.C2-r.C1) + 1
	if rows != 1 && cols != 1 {
		return nil, false
	}
	n := rows * cols
	out := make([]cell.CellValue, 0, n)
	for i := 0; i < n; i++ {
		var coord cell.Coord
		if rows == 1 {
			coord = cell.MakeCoord(r.Sheet, r.R1, r.C1+uint32(i))
		} else {
			coord = cell.MakeCoord(r.Sheet, r.R1+uint32(i), r.C1)
		}
		out = append(out, vm.src.CellAt(coord))
	}
	return out, true
}

// builtinLookup implements LOOKUP(value, lookup_vector, [result_vector]) and
// the array form LOOKUP(value, array) using approximate ascending matching.
func builtinLookup(vm *VM, args []Value) cell.CellValue {
	key := normalizeLookupKey(vm.scalar(args[0]))
	if key.Type == cell.TypeError {
		return key
	}
	if len(args[1].Areas) > 1 || (len(args) == 3 && len(args[2].Areas) > 1) {
		return cell.NewError(cell.ErrValue)
	}
	if len(args) == 3 {
		lookup, ok := vm.rectValues(args[1])
		if !ok {
			return cell.NewError(cell.ErrNA)
		}
		result, ok := vm.rectValues(args[2])
		if !ok {
			return cell.NewError(cell.ErrValue)
		}
		best := -1
		for i, v := range lookup {
			if v.Type == cell.TypeEmpty || v.Type == cell.TypeError {
				continue
			}
			cmp, _, hasErr := cell.Compare(v, key, vm.resolve)
			if hasErr {
				continue
			}
			if cmp <= 0 {
				best = i
			}
		}
		// Excel pairs lookup and result vectors positionally even when the
		// result vector is shorter or longer; an index past its end is #N/A.
		if best < 0 || best >= len(result) {
			return cell.NewError(cell.ErrNA)
		}
		return result[best]
	}
	if len(args) != 2 {
		return cell.NewError(cell.ErrValue)
	}
	if args[1].Ref != nil {
		r := *args[1].Ref
		rows := int(r.R2-r.R1) + 1
		cols := int(r.C2-r.C1) + 1
		if rows == 1 || cols == 1 {
			lookup, ok := lookupVector(vm, args[1])
			if !ok {
				return cell.NewError(cell.ErrNA)
			}
			best := -1
			for i, v := range lookup {
				if v.Type == cell.TypeEmpty || v.Type == cell.TypeError {
					continue
				}
				cmp, _, hasErr := cell.Compare(v, key, vm.resolve)
				if hasErr {
					continue
				}
				if cmp <= 0 {
					best = i
				}
			}
			if best < 0 {
				return cell.NewError(cell.ErrNA)
			}
			return lookup[best]
		}
		// Array form: taller arrays search the first column and return the
		// last column; wider arrays search the first row and return the last row.
		var searchCoord, resultCoord func(i int) cell.Coord
		if rows >= cols {
			searchCoord = func(i int) cell.Coord { return cell.MakeCoord(r.Sheet, r.R1+uint32(i), r.C1) }
			resultCoord = func(i int) cell.Coord { return cell.MakeCoord(r.Sheet, r.R1+uint32(i), r.C2) }
		} else {
			searchCoord = func(i int) cell.Coord { return cell.MakeCoord(r.Sheet, r.R1, r.C1+uint32(i)) }
			resultCoord = func(i int) cell.Coord { return cell.MakeCoord(r.Sheet, r.R2, r.C1+uint32(i)) }
		}
		n := rows
		if cols > rows {
			n = cols
		}
		best := -1
		for i := 0; i < n; i++ {
			v := vm.src.CellAt(searchCoord(i))
			if v.Type == cell.TypeEmpty || v.Type == cell.TypeError {
				continue
			}
			cmp, _, hasErr := cell.Compare(v, key, vm.resolve)
			if hasErr {
				continue
			}
			if cmp <= 0 {
				best = i
			}
		}
		if best < 0 {
			return cell.NewError(cell.ErrNA)
		}
		return vm.src.CellAt(resultCoord(best))
	}
	if vm.isArrayValue(args[1].Val) {
		rows, cols, vals := vm.rectCells(args[1])
		if rows == 1 || cols == 1 {
			best := -1
			for i, v := range vals {
				if v.Type == cell.TypeEmpty || v.Type == cell.TypeError {
					continue
				}
				cmp, _, hasErr := cell.Compare(v, key, vm.resolve)
				if hasErr {
					continue
				}
				if cmp <= 0 {
					best = i
				}
			}
			if best < 0 {
				return cell.NewError(cell.ErrNA)
			}
			return vals[best]
		}
		// Array form over a computed array: taller arrays search the first
		// column and return the last column; wider arrays search the first
		// row and return the last row.
		n := rows
		useCol := rows >= cols
		if !useCol {
			n = cols
		}
		best := -1
		for i := 0; i < n; i++ {
			var v cell.CellValue
			if useCol {
				v = vals[i*cols]
			} else {
				v = vals[i]
			}
			if v.Type == cell.TypeEmpty || v.Type == cell.TypeError {
				continue
			}
			cmp, _, hasErr := cell.Compare(v, key, vm.resolve)
			if hasErr {
				continue
			}
			if cmp <= 0 {
				best = i
			}
		}
		if best < 0 {
			return cell.NewError(cell.ErrNA)
		}
		if useCol {
			return vals[best*cols+cols-1]
		}
		return vals[(rows-1)*cols+best]
	}
	return cell.NewError(cell.ErrValue)
}

// indexOrdinal evaluates an INDEX row_num/column_num argument. Omitted and
// blank arguments act as 0 (whole column/row), as Excel does.
func (vm *VM) indexOrdinal(v Value) (int, *cell.CellValue) {
	sv := vm.scalar(v)
	if sv.Type == cell.TypeEmpty || sv.Type == cell.TypeOmitted {
		return 0, nil
	}
	return vm.intArg(v)
}

// builtinIndex implements INDEX(array, row_num, [column_num], [area_num]) for
// 1-D and 2-D values and references. For a union reference, area_num selects
// the area. A zero row/column on a reference returns a reference to the whole
// column/row (recorded as a dynamic dependency); on an array value it returns
// the corresponding sub-array.
func builtinIndex(vm *VM, args []Value) Value {
	if len(args) >= 2 {
		// Excel lifts INDEX element-wise when row_num/column_num are arrays
		// (for example INDEX(ucode, SMALL(...)) pulling a list of rows).
		rl, ec := vm.liftArg(args[1])
		if ec != cell.ErrNone {
			return Value{Val: cell.NewError(ec)}
		}
		if rl.arr != nil && rl.arr.Rows*rl.arr.Cols == 1 {
			rl = liftArg{scalar: rl.arr.Data[0]}
		}
		var cl liftArg
		hasCol := len(args) >= 3
		if hasCol {
			cl, ec = vm.liftArg(args[2])
			if ec != cell.ErrNone {
				return Value{Val: cell.NewError(ec)}
			}
			if cl.arr != nil && cl.arr.Rows*cl.arr.Cols == 1 {
				cl = liftArg{scalar: cl.arr.Data[0]}
			}
		}
		if rl.arr != nil || (hasCol && cl.arr != nil) {
			lifts := []liftArg{rl}
			if hasCol {
				lifts = append(lifts, cl)
			}
			rows, cols, _ := broadcastDims(lifts)
			if rows <= 0 {
				rows = 1
			}
			if cols <= 0 {
				cols = 1
			}
			out := make([]cell.CellValue, rows*cols)
			callArgs := make([]Value, len(args))
			copy(callArgs, args)
			for r := 0; r < rows; r++ {
				for c := 0; c < cols; c++ {
					rv, _ := rl.at(r, c, rows, cols)
					callArgs[1] = Value{Val: rv}
					if hasCol {
						cv, _ := cl.at(r, c, rows, cols)
						callArgs[2] = Value{Val: cv}
					}
					out[r*cols+c] = vm.scalar(builtinIndex(vm, callArgs))
				}
			}
			return Value{Val: vm.newArray(rows, cols, out)}
		}
	}
	if args[0].Ref == nil && vm.isArrayValue(args[0].Val) {
		arr := vm.arrayOf(args[0].Val)
		if arr == nil {
			return Value{Val: cell.NewError(cell.ErrValue)}
		}
		if len(args) >= 4 {
			area, errv := vm.intArg(args[3])
			if errv != nil {
				return Value{Val: *errv}
			}
			if area != 1 {
				return Value{Val: cell.NewError(cell.ErrRef)}
			}
		}
		row, errv := vm.indexOrdinal(args[1])
		if errv != nil {
			return Value{Val: *errv}
		}
		if row < 0 {
			return Value{Val: cell.NewError(cell.ErrValue)}
		}
		col := 0
		if len(args) >= 3 {
			c, errv := vm.indexOrdinal(args[2])
			if errv != nil {
				return Value{Val: *errv}
			}
			col = c
			if col < 0 {
				return Value{Val: cell.NewError(cell.ErrValue)}
			}
		} else {
			switch {
			case arr.Rows == 1:
				col, row = row, 1
			case arr.Cols == 1:
				col = 1
			default:
				// A single index into a 2-D array selects the whole row.
				col = 0
			}
		}
		if row > arr.Rows || col > arr.Cols {
			return Value{Val: cell.NewError(cell.ErrRef)}
		}
		switch {
		case row == 0 && col == 0:
			data := make([]cell.CellValue, len(arr.Data))
			copy(data, arr.Data)
			return Value{Val: vm.newArray(arr.Rows, arr.Cols, data)}
		case row == 0:
			data := make([]cell.CellValue, arr.Rows)
			for r := 0; r < arr.Rows; r++ {
				data[r] = arr.Data[r*arr.Cols+col-1]
			}
			return Value{Val: vm.newArray(arr.Rows, 1, data)}
		case col == 0:
			data := make([]cell.CellValue, arr.Cols)
			copy(data, arr.Data[(row-1)*arr.Cols:row*arr.Cols])
			return Value{Val: vm.newArray(1, arr.Cols, data)}
		}
		return Value{Val: arr.Data[(row-1)*arr.Cols+(col-1)]}
	}
	if args[0].Ref == nil {
		row, errv := vm.indexOrdinal(args[1])
		if errv != nil {
			return Value{Val: *errv}
		}
		col := 1
		if len(args) >= 3 {
			c, errv := vm.indexOrdinal(args[2])
			if errv != nil {
				return Value{Val: *errv}
			}
			col = c
		}
		if row != 1 || col != 1 {
			return Value{Val: cell.NewError(cell.ErrRef)}
		}
		return Value{Val: vm.scalar(args[0])}
	}

	areas := args[0].Areas
	if len(areas) == 0 {
		areas = []RangeRect{*args[0].Ref}
	}
	area := 1
	if len(args) >= 4 {
		a, errv := vm.intArg(args[3])
		if errv != nil {
			return Value{Val: *errv}
		}
		area = a
	}
	if area < 1 || area > len(areas) {
		return Value{Val: cell.NewError(cell.ErrRef)}
	}
	rect := areas[area-1]
	row, errv := vm.indexOrdinal(args[1])
	if errv != nil {
		return Value{Val: *errv}
	}
	if row < 0 {
		return Value{Val: cell.NewError(cell.ErrValue)}
	}

	height := int(rect.R2-rect.R1) + 1
	width := int(rect.C2-rect.C1) + 1

	col := 0
	if len(args) >= 3 {
		c, errv := vm.indexOrdinal(args[2])
		if errv != nil {
			return Value{Val: *errv}
		}
		col = c
		if col < 0 {
			return Value{Val: cell.NewError(cell.ErrValue)}
		}
	} else {
		switch {
		case height == 1: // a single row: the index is the column
			col, row = row, 1
		case width == 1:
			col = 1
		default:
			// A single index into a 2-D range selects the whole row.
			col = 0
		}
	}
	if row > height || col > width {
		return Value{Val: cell.NewError(cell.ErrRef)}
	}
	if col == 0 && width == 1 {
		col = 1
	}
	if row == 0 && height == 1 {
		row = 1
	}
	switch {
	case row == 0 && col == 0:
		return Value{Ref: &rect}
	case row == 0:
		r := RangeRect{
			Sheet: rect.Sheet,
			R1:    rect.R1, R2: rect.R2,
			C1: rect.C1 + uint32(col-1), C2: rect.C1 + uint32(col-1),
		}
		return Value{Ref: &r}
	case col == 0:
		r := RangeRect{
			Sheet: rect.Sheet,
			R1:    rect.R1 + uint32(row-1), R2: rect.R1 + uint32(row-1),
			C1: rect.C1, C2: rect.C2,
		}
		return Value{Ref: &r}
	}
	return Value{Val: vm.src.CellAt(cell.MakeCoord(rect.Sheet, rect.R1+uint32(row-1), rect.C1+uint32(col-1)))}
}
