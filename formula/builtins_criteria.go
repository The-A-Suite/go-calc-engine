package formula

import (
	"math"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// criteria is a parsed COUNTIF/SUMIF criterion. Excel criteria are strings with
// an optional comparison prefix ("*", ">", "<=", ...) and optional wildcards.
type criteria struct {
	op   critOp
	kind critKind
	num  float64
	text string // lowercased
	wild bool   // text contains an unescaped * or ?
	b    bool
	err  cell.ErrorCode
}

type critOp uint8

const (
	critEq critOp = iota
	critNe
	critLt
	critLe
	critGt
	critGe
)

type critKind uint8

const (
	critEmptyKind critKind = iota
	critNumberKind
	critTextKind
	critBoolKind
	critErrorKind
)

func parseCriteria(v cell.CellValue, res cell.StringResolver) criteria {
	switch v.Type {
	case cell.TypeNumber:
		return criteria{op: critEq, kind: critNumberKind, num: v.Num}
	case cell.TypeBool:
		return criteria{op: critEq, kind: critBoolKind, b: v.Bool}
	case cell.TypeError:
		return criteria{op: critEq, kind: critErrorKind, err: v.Err}
	case cell.TypeEmpty:
		// A blank criteria cell behaves like the criterion 0 (Excel matches
		// numeric zeros, not blank or empty-text cells).
		return criteria{op: critEq, kind: critNumberKind, num: 0}
	case cell.TypeString:
		return parseCriteriaText(res(v.Handle))
	}
	return criteria{op: critEq, kind: critEmptyKind}
}

func parseCriteriaText(s string) criteria {
	c := criteria{op: critEq, kind: critTextKind}
	rest := s
	switch {
	case strings.HasPrefix(s, "<="):
		c.op, rest = critLe, s[2:]
	case strings.HasPrefix(s, ">="):
		c.op, rest = critGe, s[2:]
	case strings.HasPrefix(s, "<>"):
		c.op, rest = critNe, s[2:]
	case strings.HasPrefix(s, "<"):
		c.op, rest = critLt, s[1:]
	case strings.HasPrefix(s, ">"):
		c.op, rest = critGt, s[1:]
	case strings.HasPrefix(s, "="):
		c.op, rest = critEq, s[1:]
	}

	if rest == "" {
		c.kind = critEmptyKind
		return c
	}
	if f, err := strconv.ParseFloat(strings.TrimSpace(rest), 64); err == nil &&
		!math.IsNaN(f) && !math.IsInf(f, 0) {
		c.kind, c.num = critNumberKind, f
		return c
	}
	if strings.EqualFold(rest, "TRUE") {
		c.kind, c.b = critBoolKind, true
		return c
	}
	if strings.EqualFold(rest, "FALSE") {
		c.kind, c.b = critBoolKind, false
		return c
	}
	// A criterion naming an error literal ("#N/A", "<>#N/A") matches error
	// cells by their error code; cells with another error match "<>#N/A" and
	// propagate when they contribute to SUMIF/SUMIFS.
	if code, ok := cell.ErrFromLiteral(strings.ToUpper(strings.TrimSpace(rest))); ok {
		c.kind, c.err = critErrorKind, code
		return c
	}
	c.kind, c.text = critTextKind, strings.ToLower(rest)
	c.wild = containsWildcard(rest) || strings.IndexByte(rest, '~') >= 0
	return c
}

// matches reports whether a cell satisfies the criterion. Type mismatches behave
// as "not equal": text criteria never match numbers and vice versa. Blank cells
// satisfy "<>" criteria for a non-blank operand (Excel's documented quirk) but
// are otherwise skipped.
// matchesEmpty reports whether the criterion accepts blank cells.
func (c criteria) matchesEmpty() bool {
	return c.matches(cell.NewEmpty(), nil)
}

// clampWholeRange trims a reference that reaches the end of the sheet to the
// sheet's used extent. Callers use it only when the criterion rejects blank
// cells, so cells past the used extent can never match.
func (vm *VM) clampWholeRange(v Value) Value {
	if v.Ref == nil {
		return v
	}
	rect := *v.Ref
	needRows := rect.R2 == cell.MaxRows-1
	needCols := rect.C2 == cell.MaxCols-1
	if !needRows && !needCols {
		return v
	}
	used, ok := vm.src.(UsedRangeSource)
	if !ok {
		return v
	}
	maxRow, maxCol, ok := used.UsedRange(rect.Sheet)
	if !ok {
		return v
	}
	if needRows {
		if maxRow < rect.R1 {
			maxRow = rect.R1
		}
		rect.R2 = maxRow
	}
	if needCols {
		if maxCol < rect.C1 {
			maxCol = rect.C1
		}
		rect.C2 = maxCol
	}
	v.Ref = &rect
	return v
}

func (c criteria) matches(v cell.CellValue, res cell.StringResolver) bool {
	switch v.Type {
	case cell.TypeEmpty:
		if c.kind == critEmptyKind {
			return c.op == critEq || c.op == critLe || c.op == critGe
		}
		return c.op == critNe
	case cell.TypeError:
		if c.kind != critErrorKind {
			return false
		}
		eq := v.Err == c.err
		return (c.op == critEq && eq) || (c.op == critNe && !eq)
	case cell.TypeNumber:
		switch c.kind {
		case critNumberKind:
			return c.compareNum(v.Num)
		case critEmptyKind:
			return c.op == critNe
		default:
			return c.op == critNe
		}
	case cell.TypeBool:
		switch c.kind {
		case critBoolKind:
			if c.op == critEq {
				return v.Bool == c.b
			}
			if c.op == critNe {
				return v.Bool != c.b
			}
			return false
		case critEmptyKind:
			return c.op == critNe
		default:
			return c.op == critNe
		}
	case cell.TypeString:
		s := res(v.Handle)
		switch c.kind {
		case critTextKind:
			if c.op == critEq || c.op == critNe {
				eq := strings.EqualFold(s, c.text)
				if c.wild {
					eq = wildcardMatch(c.text, s)
				}
				return (c.op == critEq) == eq
			}
			return c.compareOrder(strings.Compare(strings.ToLower(s), c.text))
		case critNumberKind:
			// Numeric criteria also match numeric text cells (Excel treats
			// "0009", "9", and the number 9 as equal in COUNTIF).
			if n, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil &&
				!math.IsNaN(n) && !math.IsInf(n, 0) {
				return c.compareNum(n)
			}
			return c.op == critNe
		case critEmptyKind:
			if c.op == critEq {
				return s == ""
			}
			if c.op == critNe {
				return s != ""
			}
			return false
		default:
			return c.op == critNe
		}
	}
	return false
}

func (c criteria) compareNum(x float64) bool {
	switch c.op {
	case critEq:
		return x == c.num
	case critNe:
		return x != c.num
	case critLt:
		return x < c.num
	case critLe:
		return x <= c.num
	case critGt:
		return x > c.num
	case critGe:
		return x >= c.num
	}
	return false
}

func (c criteria) compareOrder(cmp int) bool {
	switch c.op {
	case critEq:
		return cmp == 0
	case critNe:
		return cmp != 0
	case critLt:
		return cmp < 0
	case critLe:
		return cmp <= 0
	case critGt:
		return cmp > 0
	case critGe:
		return cmp >= 0
	}
	return false
}

// containsWildcard reports whether s has an unescaped * or ?.
func containsWildcard(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '~':
			i++ // skip the escaped character
		case '*', '?':
			return true
		}
	}
	return false
}

// wildcardMatch implements Excel's * / ? / ~ wildcard matching, case-folded.
func wildcardMatch(pattern, s string) bool {
	type token struct {
		kind byte // '*', '?', or 'c' for a literal
		ch   rune
	}

	p := []rune(strings.ToLower(pattern))
	toks := make([]token, 0, len(p))
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '~':
			if i+1 < len(p) {
				i++
				toks = append(toks, token{kind: 'c', ch: p[i]})
			} else {
				toks = append(toks, token{kind: 'c', ch: '~'})
			}
		case '*':
			toks = append(toks, token{kind: '*'})
		case '?':
			toks = append(toks, token{kind: '?'})
		default:
			toks = append(toks, token{kind: 'c', ch: p[i]})
		}
	}

	str := []rune(strings.ToLower(s))
	prev := make([]bool, len(str)+1)
	prev[0] = true
	for _, tk := range toks {
		cur := make([]bool, len(str)+1)
		switch tk.kind {
		case '*':
			cur[0] = prev[0]
			for j := 1; j <= len(str); j++ {
				cur[j] = prev[j] || cur[j-1]
			}
		case '?':
			for j := 1; j <= len(str); j++ {
				cur[j] = prev[j-1]
			}
		default:
			for j := 1; j <= len(str); j++ {
				cur[j] = prev[j-1] && str[j-1] == tk.ch
			}
		}
		prev = cur
	}
	return prev[len(str)]
}

// liftCriteriaArgs evaluates a criteria built-in element-wise when any
// criteria argument is an array or multi-cell reference. The callback receives
// one scalar criterion per lifted axis; mismatched shapes pad with #N/A.
func (vm *VM) liftCriteriaArgs(args []Value, critIdx []int, eval func([]cell.CellValue) cell.CellValue) (cell.CellValue, bool) {
	if vm.legacyOps {
		// Legacy Excel scalarizes multi-cell criteria references in ordinary
		// formulas by implicit intersection; a failed intersection becomes an
		// error criterion that matches no ordinary cell.
		for _, idx := range critIdx {
			v := args[idx]
			if v.Ref == nil || v.Span3D || len(v.Areas) > 0 {
				continue
			}
			ref := *v.Ref
			if ref.R1 == ref.R2 && ref.C1 == ref.C2 {
				continue
			}
			args[idx] = Value{Val: vm.implicitIntersect(v)}
		}
	}
	lifted := make([]liftArg, len(critIdx))
	anyArray := false
	for j, idx := range critIdx {
		a, ec := vm.liftArg(args[idx])
		if ec != cell.ErrNone {
			return cell.NewError(ec), true
		}
		lifted[j] = a
		if a.arr != nil {
			anyArray = true
		}
	}
	if !anyArray {
		return cell.CellValue{}, false
	}
	rows, cols, _ := broadcastDims(lifted)
	if rows <= 0 {
		rows = 1
	}
	if cols <= 0 {
		cols = 1
	}
	if errv := vm.matrixLimits(rows, cols); errv != nil {
		return *errv, true
	}
	data := make([]cell.CellValue, rows*cols)
	crits := make([]cell.CellValue, len(lifted))
	na := cell.NewError(cell.ErrNA)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			ok := true
			for j, a := range lifted {
				v, in := a.at(r, c, rows, cols)
				if !in {
					ok = false
					break
				}
				crits[j] = v
			}
			if !ok {
				data[r*cols+c] = na
				continue
			}
			data[r*cols+c] = eval(crits)
		}
	}
	return vm.newArray(rows, cols, data), true
}

// criteriaRangeCheck reports an error result for criteria-function range
// arguments that cannot be used. A reference into a closed external workbook
// (served from its link cache) yields #VALUE!, matching Excel's documented
// limit; a bare error value (a literal #REF! range, for example) propagates
// its own error. A reference to a cell holding an error stays a reference and
// is handled by the criteria machinery instead.
func criteriaRangeCheck(args ...Value) (cell.CellValue, bool) {
	for _, a := range args {
		if a.ExternalCache {
			return cell.NewError(cell.ErrValue), true
		}
		if a.Ref == nil && len(a.Areas) == 0 && a.Val.Type == cell.TypeError {
			return a.Val, true
		}
	}
	return cell.CellValue{}, false
}

func (vm *VM) countIfSingle(rangeArg Value, critVal cell.CellValue) cell.CellValue {
	if errv, bad := criteriaRangeCheck(rangeArg); bad {
		return errv
	}
	crit := parseCriteria(critVal, vm.resolve)
	if !crit.matchesEmpty() {
		rangeArg = vm.clampWholeRange(rangeArg)
	}
	n := 0
	vm.eachCell(rangeArg, func(c cell.CellValue) {
		if crit.matches(c, vm.resolve) {
			n++
		}
	})
	return cell.NewNumber(float64(n))
}

func builtinCountIf(vm *VM, args []Value) cell.CellValue {
	if res, lifted := vm.liftCriteriaArgs(args, []int{1}, func(crits []cell.CellValue) cell.CellValue {
		return vm.countIfSingle(args[0], crits[0])
	}); lifted {
		return res
	}
	return vm.countIfSingle(args[0], vm.scalar(args[1]))
}

// aggregateIf walks a single-criterion range and accumulates the sum and count
// of numeric values in sumArg whose position matches. sumArg is anchored at its
// top-left and expanded to the criteria range's shape, as Excel does; when
// hasSum is false the criteria range itself supplies the values.
func (vm *VM) aggregateIf(rng, sumArg Value, crit criteria, hasSum bool) (sum float64, count int, errVal cell.CellValue) {
	if !crit.matchesEmpty() {
		rng = vm.clampWholeRange(rng)
	}
	rows, cols, vals := vm.rectCells(rng)
	var sumRef *RangeRect
	var sumRows, sumCols int
	var sumVals []cell.CellValue
	sumIsArray := false
	if hasSum {
		switch {
		case sumArg.Ref != nil:
			r := *sumArg.Ref
			sumRef = &r
		case vm.isArrayValue(sumArg.Val):
			sumRows, sumCols, sumVals = vm.rectCells(sumArg)
			sumIsArray = true
		}
	}
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			cv := vals[row*cols+col]
			if !crit.matches(cv, vm.resolve) {
				continue
			}
			var sv cell.CellValue
			switch {
			case sumRef != nil:
				sr := sumRef.R1 + uint32(row)
				sc := sumRef.C1 + uint32(col)
				if sr >= cell.MaxRows || sc >= cell.MaxCols {
					continue
				}
				sv = vm.src.CellAt(cell.MakeCoord(sumRef.Sheet, sr, sc))
			case sumIsArray:
				if row >= sumRows || col >= sumCols {
					continue
				}
				sv = sumVals[row*sumCols+col]
			case hasSum:
				sv = vm.scalar(sumArg)
			default:
				sv = cv
			}
			if sv.Type == cell.TypeError {
				return 0, 0, sv
			}
			if sv.Type == cell.TypeNumber {
				sum += sv.Num
				count++
			}
		}
	}
	return sum, count, cell.CellValue{}
}

func (vm *VM) sumIfSingle(rangeArg, sumArg Value, hasSum bool, critVal cell.CellValue) cell.CellValue {
	rangeArgs := []Value{rangeArg}
	if hasSum {
		rangeArgs = append(rangeArgs, sumArg)
	}
	if errv, bad := criteriaRangeCheck(rangeArgs...); bad {
		return errv
	}
	crit := parseCriteria(critVal, vm.resolve)
	sum, _, errVal := vm.aggregateIf(rangeArg, sumArg, crit, hasSum)
	if errVal.Type == cell.TypeError {
		return errVal
	}
	return cell.NewNumber(sum)
}

func builtinSumIf(vm *VM, args []Value) cell.CellValue {
	hasSum := len(args) >= 3
	var sumArg Value
	if hasSum {
		sumArg = args[2]
	}
	// An OFFSET area grid as the sum range lifts into an array of SUMIFs, one
	// per area (SUM(SUMIF(range,crit,OFFSET(range,,{1,2,3})))).
	if hasSum && sumArg.AreaRows > 0 && sumArg.AreaCols > 0 {
		rows, cols := sumArg.AreaRows, sumArg.AreaCols
		if rows*cols != len(sumArg.Areas) {
			return cell.NewError(cell.ErrValue)
		}
		data := make([]cell.CellValue, len(sumArg.Areas))
		for k, area := range sumArg.Areas {
			sub := append([]Value(nil), args...)
			a := area
			sub[2] = Value{Ref: &a}
			data[k] = builtinSumIf(vm, sub)
		}
		return vm.newArray(rows, cols, data)
	}
	if res, lifted := vm.liftCriteriaArgs(args, []int{1}, func(crits []cell.CellValue) cell.CellValue {
		return vm.sumIfSingle(args[0], sumArg, hasSum, crits[0])
	}); lifted {
		return res
	}
	return vm.sumIfSingle(args[0], sumArg, hasSum, vm.scalar(args[1]))
}

func (vm *VM) averageIfSingle(rangeArg, avgArg Value, hasAvg bool, critVal cell.CellValue) cell.CellValue {
	rangeArgs := []Value{rangeArg}
	if hasAvg {
		rangeArgs = append(rangeArgs, avgArg)
	}
	if errv, bad := criteriaRangeCheck(rangeArgs...); bad {
		return errv
	}
	crit := parseCriteria(critVal, vm.resolve)
	sum, count, errVal := vm.aggregateIf(rangeArg, avgArg, crit, hasAvg)
	if errVal.Type == cell.TypeError {
		return errVal
	}
	if count == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(sum / float64(count))
}

func builtinAverageIf(vm *VM, args []Value) cell.CellValue {
	hasAvg := len(args) >= 3
	var avgArg Value
	if hasAvg {
		avgArg = args[2]
	}
	if res, lifted := vm.liftCriteriaArgs(args, []int{1}, func(crits []cell.CellValue) cell.CellValue {
		return vm.averageIfSingle(args[0], avgArg, hasAvg, crits[0])
	}); lifted {
		return res
	}
	return vm.averageIfSingle(args[0], avgArg, hasAvg, vm.scalar(args[1]))
}

// valueMatrix is a materialized rectangular operand for criteria functions.
type valueMatrix struct {
	rows, cols int
	vals       []cell.CellValue
}

func (vm *VM) matrixOf(v Value) valueMatrix {
	rows, cols, vals := vm.rectCells(v)
	return valueMatrix{rows: rows, cols: cols, vals: vals}
}

// ifsCriteria pairs a materialized criteria range with its criterion.
type ifsCriteria struct {
	mat  valueMatrix
	crit criteria
}

// criteriaPlanValues validates criteria ranges against the shape of the first
// range and pairs each with a scalar criterion value.
func (vm *VM) criteriaPlanValues(ranges []Value, crits []cell.CellValue) (plan []ifsCriteria, height, width int, ok bool) {
	if len(ranges) == 0 || len(ranges) != len(crits) {
		return nil, 0, 0, false
	}
	plan = make([]ifsCriteria, len(ranges))
	for i, rng := range ranges {
		mat := vm.matrixOf(rng)
		if i == 0 {
			height, width = mat.rows, mat.cols
		} else if mat.rows != height || mat.cols != width {
			return nil, 0, 0, false
		}
		plan[i] = ifsCriteria{mat: mat, crit: parseCriteria(crits[i], vm.resolve)}
	}
	return plan, height, width, true
}

func (vm *VM) allMatch(plan []ifsCriteria, row, col uint32) bool {
	idx := int(row)*plan[0].mat.cols + int(col)
	for _, ic := range plan {
		if !ic.crit.matches(ic.mat.vals[idx], vm.resolve) {
			return false
		}
	}
	return true
}

// aggregateIfs sums and counts numeric cells of values where every criteria
// range matches at the same position. All ranges must share one shape.
func (vm *VM) aggregateIfs(values valueMatrix, plan []ifsCriteria, height, width int) (sum float64, count int, errVal cell.CellValue) {
	for row := 0; row < height; row++ {
		for col := 0; col < width; col++ {
			if !vm.allMatch(plan, uint32(row), uint32(col)) {
				continue
			}
			sv := values.vals[row*width+col]
			if sv.Type == cell.TypeError {
				return 0, 0, sv
			}
			if sv.Type == cell.TypeNumber {
				sum += sv.Num
				count++
			}
		}
	}
	return sum, count, cell.CellValue{}
}

func (vm *VM) countIfsSingle(ranges []Value, crits []cell.CellValue) cell.CellValue {
	if errv, bad := criteriaRangeCheck(ranges...); bad {
		return errv
	}
	plan, height, width, ok := vm.criteriaPlanValues(ranges, crits)
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	n := 0
	for row := 0; row < height; row++ {
		for col := 0; col < width; col++ {
			if vm.allMatch(plan, uint32(row), uint32(col)) {
				n++
			}
		}
	}
	return cell.NewNumber(float64(n))
}

func (vm *VM) sumIfsSingle(values Value, ranges []Value, crits []cell.CellValue) cell.CellValue {
	if errv, bad := criteriaRangeCheck(append([]Value{values}, ranges...)...); bad {
		return errv
	}
	plan, height, width, ok := vm.criteriaPlanValues(ranges, crits)
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	mat := vm.matrixOf(values)
	if mat.rows != height || mat.cols != width {
		return cell.NewError(cell.ErrValue)
	}
	sum, _, errVal := vm.aggregateIfs(mat, plan, height, width)
	if errVal.Type == cell.TypeError {
		return errVal
	}
	return cell.NewNumber(sum)
}

func (vm *VM) averageIfsSingle(values Value, ranges []Value, crits []cell.CellValue) cell.CellValue {
	if errv, bad := criteriaRangeCheck(append([]Value{values}, ranges...)...); bad {
		return errv
	}
	plan, height, width, ok := vm.criteriaPlanValues(ranges, crits)
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	mat := vm.matrixOf(values)
	if mat.rows != height || mat.cols != width {
		return cell.NewError(cell.ErrValue)
	}
	sum, count, errVal := vm.aggregateIfs(mat, plan, height, width)
	if errVal.Type == cell.TypeError {
		return errVal
	}
	if count == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(sum / float64(count))
}

// ifsArgs splits a variadic (range, criteria) argument list starting at start.
func ifsArgs(args []Value, start int) (ranges []Value, critIdx []int) {
	for i := start; i+1 < len(args); i += 2 {
		ranges = append(ranges, args[i])
		critIdx = append(critIdx, i+1)
	}
	return ranges, critIdx
}

func builtinCountIfs(vm *VM, args []Value) cell.CellValue {
	if len(args)%2 != 0 {
		return cell.NewError(cell.ErrValue)
	}
	ranges, critIdx := ifsArgs(args, 0)
	if len(ranges) == 0 {
		return cell.NewError(cell.ErrValue)
	}
	if res, lifted := vm.liftCriteriaArgs(args, critIdx, func(crits []cell.CellValue) cell.CellValue {
		return vm.countIfsSingle(ranges, crits)
	}); lifted {
		return res
	}
	crits := make([]cell.CellValue, len(critIdx))
	for i, idx := range critIdx {
		crits[i] = vm.scalar(args[idx])
	}
	return vm.countIfsSingle(ranges, crits)
}

func builtinSumIfs(vm *VM, args []Value) cell.CellValue {
	if len(args) < 3 || (len(args)-1)%2 != 0 {
		return cell.NewError(cell.ErrValue)
	}
	ranges, critIdx := ifsArgs(args, 1)
	if res, lifted := vm.liftCriteriaArgs(args, critIdx, func(crits []cell.CellValue) cell.CellValue {
		return vm.sumIfsSingle(args[0], ranges, crits)
	}); lifted {
		return res
	}
	crits := make([]cell.CellValue, len(critIdx))
	for i, idx := range critIdx {
		crits[i] = vm.scalar(args[idx])
	}
	return vm.sumIfsSingle(args[0], ranges, crits)
}

func builtinAverageIfs(vm *VM, args []Value) cell.CellValue {
	if len(args) < 3 || (len(args)-1)%2 != 0 {
		return cell.NewError(cell.ErrValue)
	}
	ranges, critIdx := ifsArgs(args, 1)
	if res, lifted := vm.liftCriteriaArgs(args, critIdx, func(crits []cell.CellValue) cell.CellValue {
		return vm.averageIfsSingle(args[0], ranges, crits)
	}); lifted {
		return res
	}
	crits := make([]cell.CellValue, len(critIdx))
	for i, idx := range critIdx {
		crits[i] = vm.scalar(args[idx])
	}
	return vm.averageIfsSingle(args[0], ranges, crits)
}
