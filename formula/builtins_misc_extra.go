package formula

import (
	"math"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func builtinClean(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	var b strings.Builder
	for _, r := range s {
		if r >= 32 {
			b.WriteRune(r)
		}
	}
	return vm.strResult(b.String())
}

func builtinUnichar(vm *VM, args []Value) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	code := int(math.Trunc(f))
	if code < 1 || code > 0x10FFFF || utf16.IsSurrogate(rune(code)) {
		return cell.NewError(cell.ErrValue)
	}
	return vm.strResult(string(rune(code)))
}

func builtinUnicode(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	if s == "" {
		return cell.NewError(cell.ErrValue)
	}
	r, _ := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return cell.NewError(cell.ErrValue)
	}
	return cell.NewNumber(float64(r))
}

func builtinIsNonText(vm *VM, args []Value) cell.CellValue {
	return infoPredicate(vm, args, func(c cell.CellValue) bool { return c.Type != cell.TypeString })
}

// builtinT returns text unchanged, propagates errors, and yields "" for all
// other value types.
func builtinT(vm *VM, args []Value) cell.CellValue {
	c := vm.scalar(args[0])
	if c.Type == cell.TypeError {
		return c
	}
	if c.Type == cell.TypeString {
		return c
	}
	return vm.strResult("")
}

func builtinMunit(vm *VM, args []Value) cell.CellValue {
	n, errv := vm.intArg(args[0])
	if errv != nil {
		return *errv
	}
	if n < 1 {
		return cell.NewError(cell.ErrValue)
	}
	if n > int(cell.MaxRows) || n > int(cell.MaxCols) || n > MaxArrayCells/n {
		return cell.NewError(cell.ErrNum)
	}
	data := make([]cell.CellValue, n*n)
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			if i == j {
				data[i*n+j] = cell.NewNumber(1)
			} else {
				data[i*n+j] = cell.NewNumber(0)
			}
		}
	}
	return vm.newArray(n, n, data)
}

// builtinXMatch implements XMATCH(lookup_value, lookup_array, [match_mode],
// [search_mode]), returning the 1-based position or #N/A.
func builtinXMatch(vm *VM, args []Value) cell.CellValue {
	lookup := vm.scalar(args[0])
	if lookup.Type == cell.TypeError {
		return lookup
	}
	if len(args[1].Areas) > 1 {
		return cell.NewError(cell.ErrValue)
	}
	vals, ok := vm.rectValues(args[1])
	if !ok {
		return cell.NewError(cell.ErrNA)
	}
	matchMode := 0
	if len(args) >= 3 {
		m, errv := vm.intArg(args[2])
		if errv != nil {
			return *errv
		}
		matchMode = m
	}
	searchMode := 1
	if len(args) >= 4 {
		s, errv := vm.intArg(args[3])
		if errv != nil {
			return *errv
		}
		searchMode = s
	}
	if matchMode != -1 && matchMode != 0 && matchMode != 1 && matchMode != 2 {
		return cell.NewError(cell.ErrValue)
	}

	reverse := searchMode == -1
	if args[1].Ref != nil && !(matchMode == 2 && lookupWildcardPattern(lookup, vm.resolve)) {
		if idx := vm.lookupIndexFor(*args[1].Ref); idx != nil {
			if off, found, usable := vm.lookupIndexFind(idx, lookup, reverse); usable {
				if found {
					return cell.NewNumber(float64(off + 1))
				}
				if matchMode == 0 || matchMode == 2 {
					return cell.NewError(cell.ErrNA)
				}
			}
		}
	}

	equal := func(i int) bool {
		var (
			eq     bool
			hasErr bool
		)
		if matchMode == 2 {
			eq, _, hasErr = lookupEqual(lookup, vals[i], vm.resolve)
		} else {
			eq, _, hasErr = lookupEqualLiteral(lookup, vals[i], vm.resolve)
		}
		return !hasErr && eq
	}
	if reverse {
		for i := len(vals) - 1; i >= 0; i-- {
			if equal(i) {
				return cell.NewNumber(float64(i + 1))
			}
		}
	} else {
		for i := range vals {
			if equal(i) {
				return cell.NewNumber(float64(i + 1))
			}
		}
	}
	if matchMode == -1 || matchMode == 1 {
		best := -1
		for i, v := range vals {
			if v.Type == cell.TypeError || v.Type == cell.TypeEmpty {
				continue
			}
			cmp, _, hasErr := cell.Compare(v, lookup, vm.resolve)
			if hasErr {
				continue
			}
			switch matchMode {
			case -1:
				if cmp < 0 && (best < 0 || compareCells(v, vals[best], vm) > 0) {
					best = i
				}
			case 1:
				if cmp > 0 && (best < 0 || compareCells(v, vals[best], vm) < 0) {
					best = i
				}
			}
		}
		if best >= 0 {
			return cell.NewNumber(float64(best + 1))
		}
	}
	return cell.NewError(cell.ErrNA)
}
