package formula

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// Database functions operate on a header row plus data rows and a criteria
// range with matching headers. Criteria rows are OR-combined; columns within a
// criteria row are AND-combined.
func databaseFieldIndex(vm *VM, dbRows, dbCols int, db []cell.CellValue, fieldArg Value) (int, *cell.CellValue) {
	if dbRows < 2 || dbCols < 1 {
		e := cell.NewError(cell.ErrValue)
		return 0, &e
	}
	sv := vm.scalar(fieldArg)
	if sv.Type == cell.TypeError {
		return 0, &sv
	}
	if sv.Type == cell.TypeNumber {
		idx := int(math.Trunc(sv.Num))
		if idx < 1 || idx > dbCols {
			e := cell.NewError(cell.ErrValue)
			return 0, &e
		}
		return idx - 1, nil
	}
	name, ec := cell.ToString(sv, vm.resolve)
	if ec != cell.ErrNone {
		e := cell.NewError(cell.ErrValue)
		return 0, &e
	}
	for c := 0; c < dbCols; c++ {
		h := db[c]
		if hs, ec := cell.ToString(h, vm.resolve); ec == cell.ErrNone && strings.EqualFold(strings.TrimSpace(hs), strings.TrimSpace(name)) {
			return c, nil
		}
	}
	e := cell.NewError(cell.ErrValue)
	return 0, &e
}

func databaseMatchRows(vm *VM, args []Value) (dbRows, dbCols int, db []cell.CellValue, fieldIdx int, matched []int, errv *cell.CellValue) {
	dbRows, dbCols, db = vm.rectCells(args[0])
	fieldIdx, errv = databaseFieldIndex(vm, dbRows, dbCols, db, args[1])
	if errv != nil {
		return
	}
	critRows, critCols, crit := vm.rectCells(args[2])
	if critRows < 2 || critCols < 1 {
		e := cell.NewError(cell.ErrValue)
		errv = &e
		return
	}
	type critCol struct {
		dbCol int
		crit  criteria
	}
	plans := make([][]critCol, critRows-1)
	for cr := 1; cr < critRows; cr++ {
		for cc := 0; cc < critCols; cc++ {
			ch := crit[cc]
			chText, ec := cell.ToString(ch, vm.resolve)
			if ec != cell.ErrNone {
				continue
			}
			dbCol := -1
			for c := 0; c < dbCols; c++ {
				dh, ec := cell.ToString(db[c], vm.resolve)
				if ec == cell.ErrNone && strings.EqualFold(strings.TrimSpace(dh), strings.TrimSpace(chText)) {
					dbCol = c
					break
				}
			}
			if dbCol < 0 {
				e := cell.NewError(cell.ErrValue)
				errv = &e
				return
			}
			val := crit[cr*critCols+cc]
			if val.Type == cell.TypeEmpty {
				continue
			}
			if val.Type == cell.TypeString && strings.TrimSpace(vm.resolve(val.Handle)) == "" {
				continue
			}
			plans[cr-1] = append(plans[cr-1], critCol{dbCol: dbCol, crit: parseCriteria(val, vm.resolve)})
		}
	}
	for r := 1; r < dbRows; r++ {
		rowMatch := false
		for _, plan := range plans {
			if len(plan) == 0 {
				rowMatch = true
				break
			}
			ok := true
			for _, pc := range plan {
				if !pc.crit.matches(db[r*dbCols+pc.dbCol], vm.resolve) {
					ok = false
					break
				}
			}
			if ok {
				rowMatch = true
				break
			}
		}
		if rowMatch {
			matched = append(matched, r)
		}
	}
	return
}

func databaseValues(vm *VM, args []Value) ([]cell.CellValue, *cell.CellValue) {
	dbRows, dbCols, db, fieldIdx, matched, errv := databaseMatchRows(vm, args)
	if errv != nil {
		return nil, errv
	}
	_ = dbRows
	vals := make([]cell.CellValue, 0, len(matched))
	for _, r := range matched {
		vals = append(vals, db[r*dbCols+fieldIdx])
	}
	return vals, nil
}

func databaseNumbers(vm *VM, vals []cell.CellValue) ([]float64, *cell.CellValue) {
	nums := make([]float64, 0, len(vals))
	for _, v := range vals {
		if v.Type == cell.TypeError {
			cp := v
			return nil, &cp
		}
		if v.Type == cell.TypeEmpty {
			continue
		}
		f, ec := cell.ToNumber(v, vm.resolve)
		if ec == cell.ErrNone {
			nums = append(nums, f)
		}
	}
	return nums, nil
}

func builtinDSum(vm *VM, args []Value) cell.CellValue {
	vals, errv := databaseValues(vm, args)
	if errv != nil {
		return *errv
	}
	nums, errv := databaseNumbers(vm, vals)
	if errv != nil {
		return *errv
	}
	sum := 0.0
	for _, f := range nums {
		sum += f
	}
	return cell.NewNumber(sum)
}

func builtinDAverage(vm *VM, args []Value) cell.CellValue {
	vals, errv := databaseValues(vm, args)
	if errv != nil {
		return *errv
	}
	nums, errv := databaseNumbers(vm, vals)
	if errv != nil {
		return *errv
	}
	if len(nums) == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	sum := 0.0
	for _, f := range nums {
		sum += f
	}
	return cell.NewNumber(sum / float64(len(nums)))
}

func builtinDCount(vm *VM, args []Value) cell.CellValue {
	vals, errv := databaseValues(vm, args)
	if errv != nil {
		return *errv
	}
	nums, errv := databaseNumbers(vm, vals)
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(float64(len(nums)))
}

func builtinDCountA(vm *VM, args []Value) cell.CellValue {
	vals, errv := databaseValues(vm, args)
	if errv != nil {
		return *errv
	}
	count := 0
	for _, v := range vals {
		if v.Type != cell.TypeEmpty {
			if v.Type == cell.TypeString && vm.resolve(v.Handle) == "" {
				continue
			}
			count++
		}
	}
	return cell.NewNumber(float64(count))
}

func builtinDGet(vm *VM, args []Value) cell.CellValue {
	vals, errv := databaseValues(vm, args)
	if errv != nil {
		return *errv
	}
	if len(vals) == 0 {
		return cell.NewError(cell.ErrValue)
	}
	if len(vals) > 1 {
		return cell.NewError(cell.ErrNum)
	}
	return vals[0]
}

func builtinDMax(vm *VM, args []Value) cell.CellValue {
	vals, errv := databaseValues(vm, args)
	if errv != nil {
		return *errv
	}
	nums, errv := databaseNumbers(vm, vals)
	if errv != nil {
		return *errv
	}
	if len(nums) == 0 {
		return cell.NewNumber(0)
	}
	maxV := nums[0]
	for _, f := range nums[1:] {
		if f > maxV {
			maxV = f
		}
	}
	return cell.NewNumber(maxV)
}

func builtinDMin(vm *VM, args []Value) cell.CellValue {
	vals, errv := databaseValues(vm, args)
	if errv != nil {
		return *errv
	}
	nums, errv := databaseNumbers(vm, vals)
	if errv != nil {
		return *errv
	}
	if len(nums) == 0 {
		return cell.NewNumber(0)
	}
	minV := nums[0]
	for _, f := range nums[1:] {
		if f < minV {
			minV = f
		}
	}
	return cell.NewNumber(minV)
}

func builtinDProduct(vm *VM, args []Value) cell.CellValue {
	vals, errv := databaseValues(vm, args)
	if errv != nil {
		return *errv
	}
	nums, errv := databaseNumbers(vm, vals)
	if errv != nil {
		return *errv
	}
	if len(nums) == 0 {
		return cell.NewNumber(0)
	}
	prod := 1.0
	for _, f := range nums {
		prod *= f
	}
	return cell.NewNumber(prod)
}

func databaseVariance(vm *VM, args []Value, population, sqrt bool) cell.CellValue {
	vals, errv := databaseValues(vm, args)
	if errv != nil {
		return *errv
	}
	nums, errv := databaseNumbers(vm, vals)
	if errv != nil {
		return *errv
	}
	n := len(nums)
	if population {
		if n == 0 {
			return cell.NewError(cell.ErrDiv0)
		}
	} else if n < 2 {
		return cell.NewError(cell.ErrDiv0)
	}
	mean := 0.0
	for _, f := range nums {
		mean += f
	}
	mean /= float64(n)
	ss := 0.0
	for _, f := range nums {
		d := f - mean
		ss += d * d
	}
	denom := float64(n)
	if !population {
		denom = float64(n - 1)
	}
	v := ss / denom
	if sqrt {
		v = math.Sqrt(v)
	}
	return cell.NewNumber(v)
}

func builtinDStdev(vm *VM, args []Value) cell.CellValue {
	return databaseVariance(vm, args, false, true)
}
func builtinDStdevp(vm *VM, args []Value) cell.CellValue {
	return databaseVariance(vm, args, true, true)
}
func builtinDVar(vm *VM, args []Value) cell.CellValue {
	return databaseVariance(vm, args, false, false)
}
func builtinDVarP(vm *VM, args []Value) cell.CellValue {
	return databaseVariance(vm, args, true, false)
}

// flattenedNumbers gathers numeric values from one argument (range or array).
func flattenedNumbers(vm *VM, v Value) ([]float64, *cell.CellValue) {
	_, _, vals := vm.rectCells(v)
	out := make([]float64, 0, len(vals))
	for _, cv := range vals {
		if cv.Type == cell.TypeError {
			cp := cv
			return nil, &cp
		}
		if cv.Type == cell.TypeEmpty {
			continue
		}
		if f, ec := cell.ToNumber(cv, vm.resolve); ec == cell.ErrNone {
			out = append(out, f)
		}
	}
	return out, nil
}

// builtinPercentOf implements PERCENTOF(data_subset, data_all).
func builtinPercentOf(vm *VM, args []Value) cell.CellValue {
	subset, errv := flattenedNumbers(vm, args[0])
	if errv != nil {
		return *errv
	}
	all, errv := flattenedNumbers(vm, args[1])
	if errv != nil {
		return *errv
	}
	var subSum, allSum float64
	for _, f := range subset {
		subSum += f
	}
	for _, f := range all {
		allSum += f
	}
	if allSum == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(subSum / allSum)
}

// builtinRegexTest implements REGEXTEST(text, pattern, [case_sensitivity]).
func builtinRegexTest(vm *VM, args []Value) cell.CellValue {
	text, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	pat, errv := vm.textOf(args[1])
	if errv != nil {
		return *errv
	}
	ignoreCase := false
	if len(args) >= 3 && !argMissing(args, 2) {
		sv := vm.scalar(args[2])
		if sv.Type == cell.TypeError {
			return sv
		}
		if sv.Type == cell.TypeBool {
			ignoreCase = sv.Bool
		} else if f, ec := cell.ToNumber(sv, vm.resolve); ec == cell.ErrNone {
			ignoreCase = math.Trunc(f) != 0
		} else {
			return cell.NewError(cell.ErrValue)
		}
	}
	if ignoreCase {
		pat = "(?i)" + pat
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return cell.NewError(cell.ErrValue)
	}
	return cell.NewBool(re.MatchString(text))
}

var romanTable = []struct {
	val int
	sym string
}{
	{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"},
	{100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"},
	{10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"},
}

func builtinRoman(vm *VM, args []Value) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if f < 0 || f > 3999 {
		return cell.NewError(cell.ErrValue)
	}
	n := int(math.Trunc(f))
	var b strings.Builder
	for n > 0 {
		for _, e := range romanTable {
			if n >= e.val {
				b.WriteString(e.sym)
				n -= e.val
				break
			}
		}
	}
	return vm.strResult(b.String())
}

func builtinArabic(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	s = strings.ToUpper(strings.TrimSpace(s))
	sign := 1.0
	if strings.HasPrefix(s, "-") {
		sign = -1
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if s == "" {
		return cell.NewNumber(0)
	}
	vals := map[byte]int{'I': 1, 'V': 5, 'X': 10, 'L': 50, 'C': 100, 'D': 500, 'M': 1000}
	total := 0
	for i := 0; i < len(s); i++ {
		v := vals[s[i]]
		if v == 0 {
			return cell.NewError(cell.ErrValue)
		}
		if i+1 < len(s) {
			if next := vals[s[i+1]]; next > v {
				total -= v
				continue
			}
		}
		total += v
	}
	if total < 0 || total > 3999 {
		return cell.NewError(cell.ErrValue)
	}
	return cell.NewNumber(sign * float64(total))
}

func builtinBase(vm *VM, args []Value) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	radix, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	minLen := 0.0
	if len(args) >= 3 {
		minLen, errv = vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
	}
	if f < 0 || f >= 9.007199254740992e15 || radix < 2 || radix > 36 || minLen < 0 || minLen > 255 {
		return cell.NewError(cell.ErrNum)
	}
	n := int64(math.Trunc(f))
	r := int(math.Trunc(radix))
	out := ""
	if n == 0 {
		out = "0"
	} else {
		digits := "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
		for n > 0 {
			out = string(digits[n%int64(r)]) + out
			n /= int64(r)
		}
	}
	for len(out) < int(math.Trunc(minLen)) {
		out = "0" + out
	}
	if len(out) > 255 {
		return cell.NewError(cell.ErrNum)
	}
	return vm.strResult(out)
}

func builtinDecimal(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	radix, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if radix < 2 || radix > 36 {
		return cell.NewError(cell.ErrNum)
	}
	r := int64(math.Trunc(radix))
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return cell.NewNumber(0)
	}
	digits := "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var total float64
	for i := 0; i < len(s); i++ {
		idx := strings.IndexByte(digits, s[i])
		if idx < 0 || int64(idx) >= r {
			return cell.NewError(cell.ErrNum)
		}
		total = total*float64(r) + float64(idx)
	}
	return cell.NewNumber(total)
}

func formatDecimalText(num float64, decimals int, commas bool) string {
	scale := math.Pow(10, float64(decimals))
	rounded := math.Round(num*scale) / scale
	if decimals < 0 {
		rounded = math.Round(num/scale) * scale
		decimals = 0
	}
	if rounded == 0 {
		rounded = 0
	}
	s := strconv.FormatFloat(math.Abs(rounded), 'f', decimals, 64)
	if commas {
		parts := strings.SplitN(s, ".", 2)
		intPart := parts[0]
		var b strings.Builder
		for i, ch := range intPart {
			if i > 0 && (len(intPart)-i)%3 == 0 {
				b.WriteByte(',')
			}
			b.WriteRune(ch)
		}
		if len(parts) == 2 {
			s = b.String() + "." + parts[1]
		} else {
			s = b.String()
		}
	}
	if num < 0 && rounded != 0 {
		return "-" + s
	}
	return s
}

func builtinFixed(vm *VM, args []Value) cell.CellValue {
	num, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	decimals := 2.0
	if len(args) >= 2 && !argMissing(args, 1) {
		decimals, errv = vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
	}
	noCommas := false
	if len(args) >= 3 && !argMissing(args, 2) {
		b, errv := vm.boolArg(args[2], false)
		if errv != nil {
			return *errv
		}
		noCommas = b
	}
	return vm.strResult(formatDecimalText(num, int(math.Trunc(decimals)), !noCommas))
}

func builtinDollar(vm *VM, args []Value) cell.CellValue {
	num, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	decimals := 2.0
	if len(args) >= 2 && !argMissing(args, 1) {
		decimals, errv = vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
	}
	text := formatDecimalText(num, int(math.Trunc(decimals)), true)
	if strings.HasPrefix(text, "-") {
		return vm.strResult("($" + strings.TrimPrefix(text, "-") + ")")
	}
	return vm.strResult("$" + text)
}

func financialYearFrac(vm *VM, start, end float64, basis int) (float64, *cell.CellValue) {
	res := builtinYearFrac(vm, []Value{
		{Val: cell.NewNumber(start)},
		{Val: cell.NewNumber(end)},
		{Val: cell.NewNumber(float64(basis))},
	})
	if res.Type == cell.TypeError {
		return 0, &res
	}
	return res.Num, nil
}

func builtinDollarDe(vm *VM, args []Value) cell.CellValue {
	fracDollar, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	fraction, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if fraction < 0 || fracDollar < 0 {
		return cell.NewError(cell.ErrNum)
	}
	if fraction == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	denom := math.Pow(10, math.Ceil(math.Log10(fraction)))
	whole := math.Trunc(fracDollar)
	frac := fracDollar - whole
	return cell.NewNumber(whole + frac*denom/fraction)
}

func builtinDollarFr(vm *VM, args []Value) cell.CellValue {
	decDollar, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	fraction, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if fraction < 0 || decDollar < 0 {
		return cell.NewError(cell.ErrNum)
	}
	if fraction == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	denom := math.Pow(10, math.Ceil(math.Log10(fraction)))
	whole := math.Trunc(decDollar)
	frac := decDollar - whole
	return cell.NewNumber(whole + frac*fraction/denom)
}

func discountedArgs(vm *VM, args []Value) (settle, maturity, p1, p2, basis float64, errv *cell.CellValue) {
	vals := [5]float64{}
	for i := 0; i < 4; i++ {
		f, e := vm.numOf(args[i])
		if e != nil {
			return 0, 0, 0, 0, 0, e
		}
		vals[i] = f
	}
	basis = 0
	if len(args) >= 5 && !argMissing(args, 4) {
		f, e := vm.numOf(args[4])
		if e != nil {
			return 0, 0, 0, 0, 0, e
		}
		basis = math.Trunc(f)
	}
	if basis < 0 || basis > 4 {
		e := cell.NewError(cell.ErrNum)
		return 0, 0, 0, 0, 0, &e
	}
	return vals[0], vals[1], vals[2], vals[3], basis, nil
}

func builtinDisc(vm *VM, args []Value) cell.CellValue {
	settle, maturity, pr, redemption, basis, errv := discountedArgs(vm, args)
	if errv != nil {
		return *errv
	}
	if settle >= maturity || pr <= 0 || redemption <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	yf, errv := financialYearFrac(vm, settle, maturity, int(basis))
	if errv != nil || yf <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber((redemption - pr) / redemption / yf)
}

func builtinPriceDisc(vm *VM, args []Value) cell.CellValue {
	settle, maturity, discount, redemption, basis, errv := discountedArgs(vm, args)
	if errv != nil {
		return *errv
	}
	if settle >= maturity || discount <= 0 || redemption <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	yf, errv := financialYearFrac(vm, settle, maturity, int(basis))
	if errv != nil {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(redemption - discount*redemption*yf)
}

func builtinYieldDisc(vm *VM, args []Value) cell.CellValue {
	settle, maturity, pr, redemption, basis, errv := discountedArgs(vm, args)
	if errv != nil {
		return *errv
	}
	if settle >= maturity || pr <= 0 || redemption <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	yf, errv := financialYearFrac(vm, settle, maturity, int(basis))
	if errv != nil || yf <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber((redemption - pr) / pr / yf)
}

func builtinIntRate(vm *VM, args []Value) cell.CellValue {
	settle, maturity, investment, redemption, basis, errv := discountedArgs(vm, args)
	if errv != nil {
		return *errv
	}
	if settle >= maturity || investment <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	yf, errv := financialYearFrac(vm, settle, maturity, int(basis))
	if errv != nil || yf <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber((redemption - investment) / investment / yf)
}

func builtinReceived(vm *VM, args []Value) cell.CellValue {
	settle, maturity, investment, discount, basis, errv := discountedArgs(vm, args)
	if errv != nil {
		return *errv
	}
	if settle >= maturity || investment <= 0 || discount <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	yf, errv := financialYearFrac(vm, settle, maturity, int(basis))
	if errv != nil {
		return cell.NewError(cell.ErrNum)
	}
	denom := 1 - discount*yf
	if denom <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(investment / denom)
}

func cellGroupKey(vm *VM, cv cell.CellValue) string {
	switch cv.Type {
	case cell.TypeEmpty:
		return "e:"
	case cell.TypeNumber:
		return "n:" + strconv.FormatFloat(cv.Num, 'g', -1, 64)
	case cell.TypeBool:
		if cv.Bool {
			return "b:1"
		}
		return "b:0"
	case cell.TypeError:
		return "x:" + cv.Err.Literal()
	case cell.TypeString:
		return "s:" + strings.ToLower(vm.resolve(cv.Handle))
	default:
		return "o:"
	}
}

func cellGroupLabel(vm *VM, cv cell.CellValue) string {
	switch cv.Type {
	case cell.TypeEmpty:
		return ""
	case cell.TypeNumber:
		return strconv.FormatFloat(cv.Num, 'g', -1, 64)
	case cell.TypeBool:
		if cv.Bool {
			return "TRUE"
		}
		return "FALSE"
	case cell.TypeError:
		return cv.Err.Literal()
	case cell.TypeString:
		return vm.resolve(cv.Handle)
	default:
		return ""
	}
}

func groupHeaderOption(vm *VM, args []Value, idx int) (bool, *cell.CellValue) {
	if len(args) <= idx || argMissing(args, idx) {
		return false, nil
	}
	sv := vm.scalar(args[idx])
	if sv.Type == cell.TypeError {
		return false, &sv
	}
	if sv.Type == cell.TypeBool {
		return sv.Bool, nil
	}
	f, ec := cell.ToNumber(sv, vm.resolve)
	if ec != cell.ErrNone {
		e := cell.NewError(cell.ErrValue)
		return false, &e
	}
	n := int(math.Trunc(f))
	if n < 0 || n > 3 {
		e := cell.NewError(cell.ErrValue)
		return false, &e
	}
	return n > 0, nil
}

// builtinGroupBy implements GROUPBY(row_fields, values, function,
// [field_headers]): grouped aggregates in sorted group order.
func builtinGroupBy(vm *VM, args []Value) cell.CellValue {
	rfRows, rfCols, rf := vm.rectCells(args[0])
	vRows, vCols, vals := vm.rectCells(args[1])
	fn, errv := vm.lambdaArg(args, 2)
	if errv != nil {
		return *errv
	}
	if rfRows != vRows || rfCols < 1 || vCols < 1 {
		return cell.NewError(cell.ErrValue)
	}
	withHeaders, errv := groupHeaderOption(vm, args, 3)
	if errv != nil {
		return *errv
	}
	startRow := 0
	if withHeaders {
		startRow = 1
	}
	type group struct {
		rows []int
	}
	groups := make(map[string]*group)
	var order []string
	for r := startRow; r < rfRows; r++ {
		var kb strings.Builder
		for c := 0; c < rfCols; c++ {
			kb.WriteString(cellGroupKey(vm, rf[r*rfCols+c]))
			kb.WriteByte(0)
		}
		key := kb.String()
		g := groups[key]
		if g == nil {
			g = &group{}
			groups[key] = g
			order = append(order, key)
		}
		g.rows = append(g.rows, r)
	}
	sort.Strings(order)
	outCols := rfCols + vCols
	headerRow := 0
	if withHeaders {
		headerRow = 1
	}
	outRows := headerRow + len(order)
	if errv := vm.matrixLimits(outRows, outCols); errv != nil {
		return *errv
	}
	data := make([]cell.CellValue, outRows*outCols)
	if withHeaders {
		for c := 0; c < rfCols; c++ {
			data[c] = rf[c]
		}
		for c := 0; c < vCols; c++ {
			data[rfCols+c] = vals[c]
		}
	}
	for gi, key := range order {
		g := groups[key]
		rowOff := (gi + headerRow) * outCols
		for c := 0; c < rfCols; c++ {
			data[rowOff+c] = rf[g.rows[0]*rfCols+c]
		}
		for vc := 0; vc < vCols; vc++ {
			colVals := make([]cell.CellValue, len(g.rows))
			for i, r := range g.rows {
				colVals[i] = vals[r*vCols+vc]
			}
			argV := vm.newArray(len(g.rows), 1, colVals)
			if argV.Type == cell.TypeError {
				return argV
			}
			res, err := vm.scalarLambdaResult(fn, []Value{{Val: argV}})
			if err != nil {
				if vm.aborted == nil {
					vm.aborted = err
				}
				return cell.NewError(cell.ErrValue)
			}
			data[rowOff+rfCols+vc] = res
		}
	}
	return vm.newArray(outRows, outCols, data)
}

// builtinPivotBy implements PIVOTBY(row_fields, col_fields, values, function,
// [field_headers]): a matrix crossing row groups with column groups.
func builtinPivotBy(vm *VM, args []Value) cell.CellValue {
	rfRows, rfCols, rf := vm.rectCells(args[0])
	cfRows, cfCols, cf := vm.rectCells(args[1])
	vRows, vCols, vals := vm.rectCells(args[2])
	fn, errv := vm.lambdaArg(args, 3)
	if errv != nil {
		return *errv
	}
	if rfRows != cfRows || rfRows != vRows || rfCols < 1 || cfCols < 1 || vCols < 1 {
		return cell.NewError(cell.ErrValue)
	}
	withHeaders, errv := groupHeaderOption(vm, args, 4)
	if errv != nil {
		return *errv
	}
	startRow := 0
	if withHeaders {
		startRow = 1
	}
	type groupInfo struct {
		rows []int
	}
	rowGroups := make(map[string]*groupInfo)
	colGroups := make(map[string]*groupInfo)
	var rowOrder, colOrder []string
	rowLabels := make(map[string]string)
	colLabels := make(map[string]string)
	for r := startRow; r < rfRows; r++ {
		var rkb strings.Builder
		for c := 0; c < rfCols; c++ {
			rkb.WriteString(cellGroupKey(vm, rf[r*rfCols+c]))
			rkb.WriteByte(0)
		}
		rkey := rkb.String()
		if rowGroups[rkey] == nil {
			rowGroups[rkey] = &groupInfo{}
			rowOrder = append(rowOrder, rkey)
			var parts []string
			for c := 0; c < rfCols; c++ {
				parts = append(parts, cellGroupLabel(vm, rf[r*rfCols+c]))
			}
			rowLabels[rkey] = strings.Join(parts, " | ")
		}
		rowGroups[rkey].rows = append(rowGroups[rkey].rows, r)
		var ckb strings.Builder
		for c := 0; c < cfCols; c++ {
			ckb.WriteString(cellGroupKey(vm, cf[r*cfCols+c]))
			ckb.WriteByte(0)
		}
		ckey := ckb.String()
		if colGroups[ckey] == nil {
			colGroups[ckey] = &groupInfo{}
			colOrder = append(colOrder, ckey)
			var parts []string
			for c := 0; c < cfCols; c++ {
				parts = append(parts, cellGroupLabel(vm, cf[r*cfCols+c]))
			}
			colLabels[ckey] = strings.Join(parts, " | ")
		}
		colGroups[ckey].rows = append(colGroups[ckey].rows, r)
	}
	sort.Strings(rowOrder)
	sort.Strings(colOrder)
	outRows := 1 + len(rowOrder)
	outCols := 1 + len(colOrder)*vCols
	if errv := vm.matrixLimits(outRows, outCols); errv != nil {
		return *errv
	}
	data := make([]cell.CellValue, outRows*outCols)
	for gi, ckey := range colOrder {
		baseLabel := colLabels[ckey]
		for vc := 0; vc < vCols; vc++ {
			label := baseLabel
			if withHeaders {
				if vh := cellGroupLabel(vm, vals[vc]); vh != "" {
					label = label + " " + vh
				}
			}
			data[1+(gi*vCols+vc)] = vm.internString(label)
		}
	}
	for ri, rkey := range rowOrder {
		rowOff := (ri + 1) * outCols
		data[rowOff] = vm.internString(rowLabels[rkey])
		rowSet := make(map[int]bool)
		for _, r := range rowGroups[rkey].rows {
			rowSet[r] = true
		}
		for gi, ckey := range colOrder {
			var cellRows []int
			for _, r := range colGroups[ckey].rows {
				if rowSet[r] {
					cellRows = append(cellRows, r)
				}
			}
			for vc := 0; vc < vCols; vc++ {
				if len(cellRows) == 0 {
					data[rowOff+1+gi*vCols+vc] = cell.NewEmpty()
					continue
				}
				colVals := make([]cell.CellValue, len(cellRows))
				for i, r := range cellRows {
					colVals[i] = vals[r*vCols+vc]
				}
				argV := vm.newArray(len(cellRows), 1, colVals)
				if argV.Type == cell.TypeError {
					return argV
				}
				res, err := vm.scalarLambdaResult(fn, []Value{{Val: argV}})
				if err != nil {
					if vm.aborted == nil {
						vm.aborted = err
					}
					return cell.NewError(cell.ErrValue)
				}
				data[rowOff+1+gi*vCols+vc] = res
			}
		}
	}
	return vm.newArray(outRows, outCols, data)
}
