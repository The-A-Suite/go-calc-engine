package formula

import (
	"math"
	"net/mail"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// sheetsTextArg extracts a text argument for the Google Sheets compatibility
// functions. Numbers and booleans are rejected with #VALUE!, matching Sheets'
// REGEX* behavior, while truly empty cells become "".
func (vm *VM) sheetsTextArg(v Value) (string, *cell.CellValue) {
	sv := vm.scalar(v)
	if sv.Type == cell.TypeError {
		return "", &sv
	}
	switch sv.Type {
	case cell.TypeEmpty:
		return "", nil
	case cell.TypeString:
		return vm.resolve(sv.Handle), nil
	default:
		e := cell.NewError(cell.ErrValue)
		return "", &e
	}
}

func builtinRegexMatch(vm *VM, args []Value) cell.CellValue {
	text, errv := vm.sheetsTextArg(args[0])
	if errv != nil {
		return *errv
	}
	pattern, errv := vm.sheetsTextArg(args[1])
	if errv != nil {
		return *errv
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return cell.NewError(cell.ErrValue)
	}
	return cell.NewBool(re.MatchString(text))
}

// builtinRegexExtract implements Sheets REGEXEXTRACT. With no capture groups
// it returns the whole match; one group returns that group; multiple groups
// spill as a horizontal array. No match yields #N/A.
func builtinRegexExtract(vm *VM, args []Value) cell.CellValue {
	text, errv := vm.sheetsTextArg(args[0])
	if errv != nil {
		return *errv
	}
	pattern, errv := vm.sheetsTextArg(args[1])
	if errv != nil {
		return *errv
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return cell.NewError(cell.ErrValue)
	}
	m := re.FindStringSubmatch(text)
	if m == nil {
		return cell.NewError(cell.ErrNA)
	}
	if len(m) == 1 {
		return vm.strResult(m[0])
	}
	if len(m) == 2 {
		return vm.strResult(m[1])
	}
	if errv := vm.matrixLimits(1, len(m)-1); errv != nil {
		return *errv
	}
	data := make([]cell.CellValue, len(m)-1)
	for i := 1; i < len(m); i++ {
		data[i-1] = vm.strResult(m[i])
		if data[i-1].Type == cell.TypeError {
			return data[i-1]
		}
	}
	return vm.newArray(1, len(data), data)
}

func builtinRegexReplace(vm *VM, args []Value) cell.CellValue {
	text, errv := vm.sheetsTextArg(args[0])
	if errv != nil {
		return *errv
	}
	pattern, errv := vm.sheetsTextArg(args[1])
	if errv != nil {
		return *errv
	}
	replacement, errv := vm.sheetsTextArg(args[2])
	if errv != nil {
		return *errv
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return cell.NewError(cell.ErrValue)
	}
	return vm.strResult(re.ReplaceAllString(text, replacement))
}

// builtinArrayFormula materializes a scalar, reference, or array so the
// existing spill machinery can apply it over a range.
func builtinArrayFormula(vm *VM, args []Value) cell.CellValue {
	return vm.materializeResult(args[0])
}

func builtinArrayConstrain(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	wantRows, errv := vm.dimOf(args[1])
	if errv != nil {
		return *errv
	}
	wantCols, errv := vm.dimOf(args[2])
	if errv != nil {
		return *errv
	}
	if wantRows <= 0 || wantCols <= 0 {
		return cell.NewError(cell.ErrValue)
	}
	if wantRows > rows {
		wantRows = rows
	}
	if wantCols > cols {
		wantCols = cols
	}
	out := make([]cell.CellValue, wantRows*wantCols)
	for r := 0; r < wantRows; r++ {
		copy(out[r*wantCols:(r+1)*wantCols], vals[r*cols:r*cols+wantCols])
	}
	return vm.newArray(wantRows, wantCols, out)
}

// builtinFlatten implements Google Sheets FLATTEN: all values from one or more
// ranges/arrays into a single column in row-major order.
func builtinFlatten(vm *VM, args []Value) cell.CellValue {
	var out []cell.CellValue
	for _, arg := range args {
		rows, cols, vals := vm.rectCells(arg)
		if rows == 0 || cols == 0 {
			continue
		}
		out = append(out, vals...)
	}
	if len(out) == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	if errv := vm.matrixLimits(len(out), 1); errv != nil {
		return *errv
	}
	return vm.newArray(len(out), 1, out)
}

// builtinSplit implements Google Sheets SPLIT(text, delimiter, [split_by_each],
// [remove_empty_text]). split_by_each defaults to TRUE and remove_empty_text
// defaults to TRUE.
func builtinSplit(vm *VM, args []Value) cell.CellValue {
	text, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	delim, errv := vm.textOf(args[1])
	if errv != nil {
		return *errv
	}
	if delim == "" {
		return cell.NewError(cell.ErrValue)
	}
	splitByEach := true
	if len(args) >= 3 && !argMissing(args, 2) {
		b, errv := vm.boolArg(args[2], true)
		if errv != nil {
			return *errv
		}
		splitByEach = b
	}
	removeEmpty := true
	if len(args) >= 4 && !argMissing(args, 3) {
		b, errv := vm.boolArg(args[3], true)
		if errv != nil {
			return *errv
		}
		removeEmpty = b
	}
	var delims []string
	if splitByEach {
		for _, r := range delim {
			delims = append(delims, string(r))
		}
	} else {
		delims = []string{delim}
	}
	parts := splitByDelims(text, delims, false)
	if removeEmpty {
		filtered := parts[:0]
		for _, p := range parts {
			if p != "" {
				filtered = append(filtered, p)
			}
		}
		parts = filtered
	}
	if len(parts) == 0 {
		return vm.strResult("")
	}
	if errv := vm.matrixLimits(1, len(parts)); errv != nil {
		return *errv
	}
	data := make([]cell.CellValue, len(parts))
	for i, p := range parts {
		data[i] = vm.strResult(p)
		if data[i].Type == cell.TypeError {
			return data[i]
		}
	}
	return vm.newArray(1, len(parts), data)
}

// builtinJoin implements Google Sheets JOIN(delimiter, value_or_array, ...).
func builtinJoin(vm *VM, args []Value) cell.CellValue {
	sep, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	parts := make([]string, 0, len(args))
	var errVal *cell.CellValue
	add := func(c cell.CellValue) {
		if errVal != nil {
			return
		}
		if c.Type == cell.TypeError {
			e := c
			errVal = &e
			return
		}
		s, ec := cell.ToString(c, vm.resolve)
		if ec != cell.ErrNone {
			e := cell.NewError(ec)
			errVal = &e
			return
		}
		parts = append(parts, s)
	}
	for _, arg := range args[1:] {
		vm.eachCell(arg, add)
		if errVal != nil {
			return *errVal
		}
	}
	return vm.strResult(strings.Join(parts, sep))
}

func builtinSortN(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	n := 1
	if !argMissing(args, 1) {
		v, errv := vm.intArg(args[1])
		if errv != nil {
			return *errv
		}
		n = v
	}
	mode := 0
	if !argMissing(args, 2) {
		v, errv := vm.intArg(args[2])
		if errv != nil {
			return *errv
		}
		mode = v
	}
	if n <= 0 || mode < 0 || mode > 3 {
		return cell.NewError(cell.ErrValue)
	}
	type sortKeySpec struct {
		col int
		asc bool
	}
	var keys []sortKeySpec
	for i := 3; i < len(args); i++ {
		col, errv := vm.intArg(args[i])
		if errv != nil {
			return *errv
		}
		if col < 1 || col > cols {
			return cell.NewError(cell.ErrValue)
		}
		asc := true
		if i+1 < len(args) && !argMissing(args, i+1) {
			b, errv := vm.boolArg(args[i+1], true)
			if errv != nil {
				return *errv
			}
			asc = b
			i++
		}
		keys = append(keys, sortKeySpec{col: col - 1, asc: asc})
	}
	if len(keys) == 0 {
		keys = []sortKeySpec{{col: 0, asc: true}}
	}
	order := make([]int, rows)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		for _, k := range keys {
			cmp := sortCompare(vals[order[i]*cols+k.col], vals[order[j]*cols+k.col], vm.resolve)
			if cmp != 0 {
				if k.asc {
					return cmp < 0
				}
				return cmp > 0
			}
		}
		return false
	})
	// Build sorted rows (indices into vals).
	sorted := make([]int, rows)
	copy(sorted, order)
	isTie := func(a, b int) bool {
		for _, k := range keys {
			if sortCompare(vals[a*cols+k.col], vals[b*cols+k.col], vm.resolve) != 0 {
				return false
			}
		}
		return true
	}
	rowKey := func(r int) string {
		var b strings.Builder
		for c := 0; c < cols; c++ {
			b.WriteString(valueKey(vals[r*cols+c], vm.resolve))
			b.WriteByte('\x1f')
		}
		return b.String()
	}
	dedupe := mode == 2 || mode == 3
	ties := mode == 1 || mode == 3
	base := sorted
	if dedupe {
		seen := make(map[string]bool, len(sorted))
		unique := make([]int, 0, len(sorted))
		for _, r := range sorted {
			k := rowKey(r)
			if !seen[k] {
				seen[k] = true
				unique = append(unique, r)
			}
		}
		base = unique
	}
	take := n
	if take > len(base) {
		take = len(base)
	}
	selected := make([]int, 0, take)
	selected = append(selected, base[:take]...)
	if ties && take > 0 && take < len(base) {
		anchor := base[take-1]
		for _, r := range base[take:] {
			if !isTie(anchor, r) {
				break
			}
			selected = append(selected, r)
		}
	}
	if len(selected) == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	if errv := vm.matrixLimits(len(selected), cols); errv != nil {
		return *errv
	}
	out := make([]cell.CellValue, 0, len(selected)*cols)
	for _, r := range selected {
		out = append(out, vals[r*cols:(r+1)*cols]...)
	}
	return vm.newArray(len(selected), cols, out)
}

func builtinCountUnique(vm *VM, args []Value) cell.CellValue {
	seen := make(map[string]struct{})
	add := func(c cell.CellValue) {
		if c.Type == cell.TypeEmpty {
			return
		}
		seen[valueKey(c, vm.resolve)] = struct{}{}
	}
	for _, arg := range args {
		if arg.Ref != nil || vm.isArrayValue(arg.Val) {
			vm.eachCell(arg, add)
		} else {
			add(arg.Val)
		}
	}
	return cell.NewNumber(float64(len(seen)))
}

func builtinCountUniqueIfs(vm *VM, args []Value) cell.CellValue {
	if len(args) < 3 || (len(args)-1)%2 != 0 {
		return cell.NewError(cell.ErrValue)
	}
	values := vm.matrixOf(args[0])
	ranges := make([]Value, 0, (len(args)-1)/2)
	crits := make([]cell.CellValue, 0, (len(args)-1)/2)
	for i := 1; i < len(args); i += 2 {
		ranges = append(ranges, args[i])
		crits = append(crits, vm.scalar(args[i+1]))
	}
	plan, height, width, ok := vm.criteriaPlanValues(ranges, crits)
	if !ok || values.rows != height || values.cols != width {
		return cell.NewError(cell.ErrValue)
	}
	seen := make(map[string]struct{})
	for row := 0; row < height; row++ {
		for col := 0; col < width; col++ {
			if !vm.allMatch(plan, uint32(row), uint32(col)) {
				continue
			}
			cv := values.vals[row*width+col]
			if cv.Type == cell.TypeEmpty {
				continue
			}
			seen[valueKey(cv, vm.resolve)] = struct{}{}
		}
	}
	return cell.NewNumber(float64(len(seen)))
}

// builtinAverageWeighted implements Google Sheets AVERAGE.WEIGHTED:
// pairs of (values, weights), supporting additional pairs.
func builtinAverageWeighted(vm *VM, args []Value) cell.CellValue {
	if len(args) < 2 || len(args)%2 != 0 {
		return cell.NewError(cell.ErrValue)
	}
	var sum, weightSum float64
	for i := 0; i < len(args); i += 2 {
		vr, vc, vv := vm.rectCells(args[i])
		wr, wc, wv := vm.rectCells(args[i+1])
		if vr != wr || vc != wc {
			return cell.NewError(cell.ErrValue)
		}
		for j := range vv {
			v, w := vv[j], wv[j]
			if v.Type == cell.TypeError {
				return v
			}
			if w.Type == cell.TypeError {
				return w
			}
			if v.Type != cell.TypeNumber || w.Type != cell.TypeNumber {
				continue
			}
			sum += v.Num * w.Num
			weightSum += w.Num
		}
	}
	if weightSum == 0 || math.IsNaN(weightSum) || math.IsInf(weightSum, 0) {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(sum / weightSum)
}

func builtinToText(vm *VM, args []Value) cell.CellValue {
	sv := vm.scalar(args[0])
	if sv.Type == cell.TypeError {
		return sv
	}
	s, ec := vm.valueText(sv, false)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return vm.strResult(s)
}

// The Sheets TO_* formatting functions are value-level identities in a headless
// engine: numeric, boolean, text, and empty values pass through, while errors
// propagate. Formatting itself remains a display concern.
func builtinToPureNumber(vm *VM, args []Value) cell.CellValue {
	return vm.scalar(args[0])
}

func builtinToPercent(vm *VM, args []Value) cell.CellValue {
	return vm.scalar(args[0])
}

func builtinToDollars(vm *VM, args []Value) cell.CellValue {
	return vm.scalar(args[0])
}

func builtinToDate(vm *VM, args []Value) cell.CellValue {
	return vm.scalar(args[0])
}

func builtinIsEmail(vm *VM, args []Value) cell.CellValue {
	sv := vm.scalar(args[0])
	if sv.Type == cell.TypeError {
		return sv
	}
	if sv.Type != cell.TypeString {
		return cell.NewBool(false)
	}
	s := strings.TrimSpace(vm.resolve(sv.Handle))
	if s == "" || strings.ContainsAny(s, " \t\r\n") {
		return cell.NewBool(false)
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s || !strings.Contains(s, "@") {
		return cell.NewBool(false)
	}
	return cell.NewBool(true)
}

func builtinIsURL(vm *VM, args []Value) cell.CellValue {
	sv := vm.scalar(args[0])
	if sv.Type == cell.TypeError {
		return sv
	}
	if sv.Type != cell.TypeString {
		return cell.NewBool(false)
	}
	s := strings.TrimSpace(vm.resolve(sv.Handle))
	if s == "" || strings.ContainsAny(s, " \t\r\n") {
		return cell.NewBool(false)
	}
	u, err := url.ParseRequestURI(s)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return cell.NewBool(false)
	}
	return cell.NewBool(true)
}
