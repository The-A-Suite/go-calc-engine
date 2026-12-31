package formula

import "github.com/The-A-Suite/go-calc-engine/cell"

// builtinHLookup implements HLOOKUP(lookup, table, row_index, [range_lookup]).
func builtinHLookup(vm *VM, args []Value) cell.CellValue {
	lookup := normalizeLookupKey(vm.scalar(args[0]))
	if lookup.Type == cell.TypeError {
		return lookup
	}
	if len(args[1].Areas) > 1 {
		return cell.NewError(cell.ErrValue)
	}
	row, errv := vm.intArg(args[2])
	if errv != nil {
		return *errv
	}
	if row < 1 {
		return cell.NewError(cell.ErrValue)
	}
	if args[1].Ref == nil {
		return cell.NewError(cell.ErrNA)
	}
	rect := *args[1].Ref
	height := int(rect.R2-rect.R1) + 1
	if row > height {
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

	width := int(rect.C2-rect.C1) + 1
	resultAt := func(i int) cell.CellValue {
		return vm.src.CellAt(cell.MakeCoord(rect.Sheet, rect.R1+uint32(row-1), rect.C1+uint32(i)))
	}

	if !approx {
		if !lookupWildcardPattern(lookup, vm.resolve) {
			keyRect := RangeRect{Sheet: rect.Sheet, R1: rect.R1, C1: rect.C1, R2: rect.R1, C2: rect.C2}
			if idx := vm.lookupIndexFor(keyRect); idx != nil {
				if off, found, usable := vm.lookupIndexFind(idx, lookup, false); usable {
					if found {
						return resultAt(off)
					}
					return cell.NewError(cell.ErrNA)
				}
			}
		}
		for i := 0; i < width; i++ {
			key := vm.src.CellAt(cell.MakeCoord(rect.Sheet, rect.R1, rect.C1+uint32(i)))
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
	for i := 0; i < width; i++ {
		key := vm.src.CellAt(cell.MakeCoord(rect.Sheet, rect.R1, rect.C1+uint32(i)))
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

// builtinXLookup implements XLOOKUP(lookup, lookup_array, return_array,
// [if_not_found], [match_mode], [search_mode]) for single-row/column arrays.
// match_mode: 0 exact (default), -1 exact/next smaller, 1 exact/next larger,
// 2 wildcard. search_mode -1 searches last-to-first; binary modes fall back to
// a linear scan of the same direction.
func builtinXLookup(vm *VM, args []Value) cell.CellValue {
	lookup := vm.scalar(args[0])
	if lookup.Type == cell.TypeError {
		return lookup
	}
	if len(args[1].Areas) > 1 || len(args[2].Areas) > 1 {
		return cell.NewError(cell.ErrValue)
	}
	lookupVals, ok := vm.rectValues(args[1])
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	returnVals, ok := vm.rectValues(args[2])
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	sizeMismatch := len(lookupVals) != len(returnVals)
	resultAt := func(i int) cell.CellValue {
		if sizeMismatch || i < 0 || i >= len(returnVals) {
			return cell.NewError(cell.ErrValue)
		}
		return returnVals[i]
	}

	isOmitted := func(v Value) bool {
		return v.Ref == nil && v.Val.Type == cell.TypeOmitted
	}
	notFound := cell.NewError(cell.ErrNA)
	if len(args) >= 4 && !isOmitted(args[3]) {
		notFound = vm.scalar(args[3])
	}
	matchMode := 0
	if len(args) >= 5 && !isOmitted(args[4]) {
		m, errv := vm.intArg(args[4])
		if errv != nil {
			return *errv
		}
		matchMode = m
	}
	searchMode := 1
	if len(args) >= 6 && !isOmitted(args[5]) {
		s, errv := vm.intArg(args[5])
		if errv != nil {
			return *errv
		}
		searchMode = s
	}

	equal := func(i int) bool {
		var (
			eq     bool
			hasErr bool
		)
		if matchMode == 2 {
			eq, _, hasErr = lookupEqual(lookup, lookupVals[i], vm.resolve)
		} else {
			eq, _, hasErr = lookupEqualLiteral(lookup, lookupVals[i], vm.resolve)
		}
		return !hasErr && eq
	}

	if args[1].Ref != nil && !(matchMode == 2 && lookupWildcardPattern(lookup, vm.resolve)) {
		if idx := vm.lookupIndexFor(*args[1].Ref); idx != nil {
			if off, found, ok := vm.lookupIndexFind(idx, lookup, searchMode == -1); ok {
				if found {
					return resultAt(off)
				}
				if matchMode == 0 || matchMode == 2 {
					return notFound
				}
			}
		}
	}

	if searchMode == -1 {
		for i := len(lookupVals) - 1; i >= 0; i-- {
			if equal(i) {
				return resultAt(i)
			}
		}
	} else {
		for i := range lookupVals {
			if equal(i) {
				return resultAt(i)
			}
		}
	}

	if matchMode == -1 || matchMode == 1 {
		best := -1
		for i, v := range lookupVals {
			if v.Type == cell.TypeError || v.Type == cell.TypeEmpty {
				continue
			}
			cmp, _, hasErr := cell.Compare(v, lookup, vm.resolve)
			if hasErr {
				continue
			}
			switch matchMode {
			case -1: // exact or next smaller: keep the largest below
				if cmp < 0 {
					if best < 0 || compareCells(v, lookupVals[best], vm) > 0 {
						best = i
					}
				}
			case 1: // exact or next larger: keep the smallest above
				if cmp > 0 {
					if best < 0 || compareCells(v, lookupVals[best], vm) < 0 {
						best = i
					}
				}
			}
		}
		if best >= 0 {
			return resultAt(best)
		}
	}
	return notFound
}

func compareCells(a, b cell.CellValue, vm *VM) int {
	cmp, _, hasErr := cell.Compare(a, b, vm.resolve)
	if hasErr {
		return 0
	}
	return cmp
}
