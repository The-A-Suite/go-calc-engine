package formula

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func builtinAnchorArray(vm *VM, args []Value) cell.CellValue {
	resolved := vm.resolveSpillRef(args[0])
	if resolved.Ref == nil && resolved.Val.Type != cell.TypeArray && resolved.Val.Type != cell.TypeError {
		return resolved.Val
	}
	return vm.materializeResult(resolved)
}

func trimFlagArg(vm *VM, args []Value, idx int) (int, *cell.CellValue) {
	if len(args) <= idx || argMissing(args, idx) {
		return 3, nil
	}
	f, errv := vm.numOf(args[idx])
	if errv != nil {
		return 0, errv
	}
	v := int(math.Trunc(f))
	if v < 0 || v > 3 {
		e := cell.NewError(cell.ErrValue)
		return 0, &e
	}
	return v, nil
}

func builtinTrimRange(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	trimRows, errv := trimFlagArg(vm, args, 1)
	if errv != nil {
		return *errv
	}
	trimCols, errv := trimFlagArg(vm, args, 2)
	if errv != nil {
		return *errv
	}
	blank := func(c cell.CellValue) bool {
		if c.Type == cell.TypeEmpty {
			return true
		}
		if c.Type == cell.TypeString && vm.resolve(c.Handle) == "" {
			return true
		}
		return false
	}
	rowBlank := func(r int) bool {
		for c := 0; c < cols; c++ {
			if !blank(vals[r*cols+c]) {
				return false
			}
		}
		return true
	}
	colBlank := func(c int) bool {
		for r := 0; r < rows; r++ {
			if !blank(vals[r*cols+c]) {
				return false
			}
		}
		return true
	}
	top, bottom := 0, rows-1
	if trimRows&1 != 0 {
		for top <= bottom && rowBlank(top) {
			top++
		}
	}
	if trimRows&2 != 0 {
		for bottom >= top && rowBlank(bottom) {
			bottom--
		}
	}
	left, right := 0, cols-1
	if trimCols&1 != 0 {
		for left <= right && colBlank(left) {
			left++
		}
	}
	if trimCols&2 != 0 {
		for right >= left && colBlank(right) {
			right--
		}
	}
	if top > bottom || left > right {
		return cell.NewError(cell.ErrCalc)
	}
	newRows := bottom - top + 1
	newCols := right - left + 1
	out := make([]cell.CellValue, 0, newRows*newCols)
	for r := top; r <= bottom; r++ {
		for c := left; c <= right; c++ {
			out = append(out, vals[r*cols+c])
		}
	}
	return vm.newArray(newRows, newCols, out)
}

func builtinFieldValue(vm *VM, args []Value) cell.CellValue {
	value, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	field, errv := vm.textOf(args[1])
	if errv != nil {
		return *errv
	}
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		var obj map[string]interface{}
		if err := json.Unmarshal([]byte(trimmed), &obj); err == nil {
			for k, v := range obj {
				if !strings.EqualFold(strings.TrimSpace(k), strings.TrimSpace(field)) {
					continue
				}
				switch x := v.(type) {
				case string:
					return vm.strResult(x)
				case float64:
					return cell.NewNumber(x)
				case bool:
					return cell.NewBool(x)
				}
			}
		}
	}
	for _, line := range strings.FieldsFunc(trimmed, func(r rune) bool { return r == '\n' || r == '\r' }) {
		sep := strings.IndexAny(line, ":=")
		if sep < 0 {
			continue
		}
		key := strings.TrimSpace(line[:sep])
		if !strings.EqualFold(key, strings.TrimSpace(field)) {
			continue
		}
		raw := strings.TrimSpace(line[sep+1:])
		if f, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return cell.NewNumber(f)
		}
		if b, ok := parseBoolText(raw); ok {
			return cell.NewBool(b)
		}
		return vm.strResult(raw)
	}
	return cell.NewError(cell.ErrField)
}

func parseBoolText(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

func builtinPY(vm *VM, args []Value) cell.CellValue {
	if vm.external == nil {
		return cell.NewError(cell.ErrBlocked)
	}
	return externalCall(vm, args, "PY")
}

func builtinRTD(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "RTD")
}

func builtinCall(vm *VM, args []Value) cell.CellValue {
	if v, ok := externalCallOptional(vm, args, "CALL", cell.ErrValue); ok {
		return v
	}
	return cell.NewError(cell.ErrValue)
}

func builtinRegisterID(vm *VM, args []Value) cell.CellValue {
	if v, ok := externalCallOptional(vm, args, "REGISTER.ID", cell.ErrValue); ok {
		return v
	}
	return cell.NewError(cell.ErrValue)
}

func builtinRegister(vm *VM, args []Value) cell.CellValue {
	if v, ok := externalCallOptional(vm, args, "REGISTER", cell.ErrValue); ok {
		return v
	}
	return cell.NewError(cell.ErrValue)
}

func builtinCubeKPIMember(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "CUBEKPIMEMBER")
}
func builtinCubeMember(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "CUBEMEMBER")
}
func builtinCubeMemberProperty(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "CUBEMEMBERPROPERTY")
}
func builtinCubeRankedMember(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "CUBERANKEDMEMBER")
}
func builtinCubeSet(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "CUBESET")
}
func builtinCubeSetCount(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "CUBESETCOUNT")
}
func builtinCubeValue(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "CUBEVALUE")
}

var euroRates = map[string]float64{
	"EUR": 1,
	"ATS": 13.7603,
	"BEF": 40.3399,
	"CYP": 0.585274,
	"DEM": 1.95583,
	"EEK": 15.6466,
	"ESP": 166.386,
	"FIM": 5.94573,
	"FRF": 6.55957,
	"GRD": 340.750,
	"HRK": 7.53450,
	"IEP": 0.787564,
	"ITL": 1936.27,
	"LTL": 3.45280,
	"LUF": 40.3399,
	"LVL": 0.702804,
	"MTL": 0.429300,
	"NLG": 2.20371,
	"PTE": 200.482,
	"SIT": 239.640,
	"SKK": 30.1260,
}

func roundDecimals(x float64, places int) float64 {
	if places < 0 {
		places = 0
	}
	scale := math.Pow10(places)
	return math.Round(x*scale) / scale
}

func builtinEuroConvert(vm *VM, args []Value) cell.CellValue {
	amount, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	from, errv := vm.textOf(args[1])
	if errv != nil {
		return *errv
	}
	to, errv := vm.textOf(args[2])
	if errv != nil {
		return *errv
	}
	from = strings.ToUpper(strings.TrimSpace(from))
	to = strings.ToUpper(strings.TrimSpace(to))
	fr, okFrom := euroRates[from]
	tr, okTo := euroRates[to]
	if !okFrom || !okTo {
		return cell.NewError(cell.ErrValue)
	}
	fullPrecision := false
	if len(args) >= 4 && !argMissing(args, 3) {
		b, errb := vm.boolArg(args[3], false)
		if errb != nil {
			return *errb
		}
		fullPrecision = b
	}
	triPrecision := 3
	if len(args) >= 5 && !argMissing(args, 4) {
		p, errv := vm.numOf(args[4])
		if errv != nil {
			return *errv
		}
		triPrecision = int(math.Trunc(p))
		if triPrecision < 0 {
			return cell.NewError(cell.ErrNum)
		}
	}
	eur := amount / fr
	if !fullPrecision {
		eur = roundDecimals(eur, triPrecision)
	}
	out := eur * tr
	if !fullPrecision {
		out = roundDecimals(out, 2)
	}
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}
