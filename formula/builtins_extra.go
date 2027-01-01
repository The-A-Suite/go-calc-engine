package formula

import (
	"math"
	"strings"
	"unicode/utf16"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/internal/xnum"
)

func (vm *VM) strResult(s string) cell.CellValue {
	return vm.internString(s)
}

// internString interns a computed string, returning #NUM! when the interner
// byte ceiling is exceeded. Worker VMs allocate local handles for deterministic
// coordinator-side canonicalization.
func (vm *VM) internString(s string) cell.CellValue {
	if s == "" {
		return cell.NewString(0)
	}
	if vm.localStrings != nil {
		vm.localStrings = append(vm.localStrings, s)
		return cell.NewString(localStrFlag | uint32(len(vm.localStrings)-1))
	}
	id, ok := vm.in.TryIntern(s)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewString(id)
}

func (vm *VM) textOf(v Value) (string, *cell.CellValue) {
	sv := vm.scalar(v)
	if sv.Type == cell.TypeError {
		return "", &sv
	}
	s, ec := cell.ToString(sv, vm.resolve)
	if ec != cell.ErrNone {
		e := cell.NewError(ec)
		return "", &e
	}
	return s, nil
}

// numOf coerces a scalar argument to a number. Like Excel's arithmetic
// coercion, text that parses as a date or time is converted to its serial
// value before failing (for example INT("01/09/2020") = 43839).
func (vm *VM) numOf(v Value) (float64, *cell.CellValue) {
	sv := vm.scalar(v)
	if sv.Type == cell.TypeError {
		return 0, &sv
	}
	f, ec := cell.ToNumber(sv, vm.resolve)
	if ec != cell.ErrNone {
		if sv.Type == cell.TypeString {
			if df, ok := parseDateTimeText(vm.resolve(sv.Handle), vm.inputLocale, vm.dateSystem, vm.currentYear()); ok {
				return df, nil
			}
		}
		e := cell.NewError(ec)
		return 0, &e
	}
	return f, nil
}

// coerceDateArith converts date/time text operands to their serial value for
// arithmetic operators. Excel coerces recognized date/time strings in numeric
// contexts (e.g. =--"1 January 2023" and ="1 January 2023"+0), while plain
// numeric text stays a string for the cell operators to parse themselves.
func (vm *VM) coerceDateArith(cv cell.CellValue) cell.CellValue {
	if cv.Type != cell.TypeString {
		return cv
	}
	s := vm.resolve(cv.Handle)
	if strings.TrimSpace(s) == "" {
		return cv
	}
	if _, ec := cell.ToNumber(cv, vm.resolve); ec == cell.ErrNone {
		return cv
	}
	if f, ok := parseDateTimeText(s, vm.inputLocale, vm.dateSystem, vm.currentYear()); ok {
		return cell.NewNumber(f)
	}
	return cv
}

// utf16Len counts UTF-16 code units (Excel's character unit), so an astral
// character such as an emoji counts as 2.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func unitsOf(s string) []uint16 {
	if isASCII(s) {
		out := make([]uint16, len(s))
		for i := 0; i < len(s); i++ {
			out[i] = uint16(s[i])
		}
		return out
	}
	return utf16.Encode([]rune(s))
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func stringOfUnits(u []uint16) string { return string(utf16.Decode(u)) }

func builtinLen(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(float64(utf16Len(s)))
}

func builtinLeft(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	n := 1
	if len(args) >= 2 {
		f, errv := vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
		n = int(math.Trunc(f))
	}
	if n < 0 {
		return cell.NewError(cell.ErrValue)
	}
	u := unitsOf(s)
	if n == 0 {
		return vm.strResult("")
	}
	if n >= len(u) {
		return vm.strResult(s)
	}
	return vm.strResult(stringOfUnits(u[:n]))
}

func builtinRight(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	n := 1
	if len(args) >= 2 {
		f, errv := vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
		n = int(math.Trunc(f))
	}
	if n < 0 {
		return cell.NewError(cell.ErrValue)
	}
	u := unitsOf(s)
	if n == 0 {
		return vm.strResult("")
	}
	if n >= len(u) {
		return vm.strResult(s)
	}
	return vm.strResult(stringOfUnits(u[len(u)-n:]))
}

func builtinMid(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	fs, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	fl, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	start := int(math.Trunc(fs))
	n := int(math.Trunc(fl))
	if start < 1 || n < 0 {
		return cell.NewError(cell.ErrValue)
	}
	u := unitsOf(s)
	begin := start - 1
	if begin >= len(u) {
		return vm.strResult("")
	}
	end := begin + n
	if end > len(u) {
		end = len(u)
	}
	return vm.strResult(stringOfUnits(u[begin:end]))
}

func builtinFind(vm *VM, args []Value) cell.CellValue {
	needle, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	hay, errv := vm.textOf(args[1])
	if errv != nil {
		return *errv
	}
	start := 1
	if len(args) >= 3 {
		f, errv := vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		start = int(math.Trunc(f))
	}
	hn := unitsOf(needle)
	hh := unitsOf(hay)
	if start < 1 || start > len(hh) {
		if start == 1 && len(hh) == 0 && len(hn) == 0 {
			return cell.NewNumber(1)
		}
		return cell.NewError(cell.ErrValue)
	}
	for i := start - 1; i+len(hn) <= len(hh); i++ {
		match := true
		for j := range hn {
			if hh[i+j] != hn[j] {
				match = false
				break
			}
		}
		if match {
			return cell.NewNumber(float64(i + 1))
		}
	}
	return cell.NewError(cell.ErrValue)
}

func builtinTrim(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	var b strings.Builder
	pending := false
	for _, r := range s {
		if r == ' ' {
			pending = true
			continue
		}
		if pending && b.Len() > 0 {
			b.WriteByte(' ')
		}
		pending = false
		b.WriteRune(r)
	}
	return vm.strResult(b.String())
}

func builtinUpper(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	return vm.strResult(localeUpper(s, vm.inputLocale.CaseLocale))
}

func builtinLower(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	return vm.strResult(localeLower(s, vm.inputLocale.CaseLocale))
}

func builtinConcat(vm *VM, args []Value) cell.CellValue {
	var b strings.Builder
	for _, arg := range args {
		if arg.Ref != nil || vm.isArrayValue(arg.Val) {
			var errVal *cell.CellValue
			vm.eachCell(arg, func(c cell.CellValue) {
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
				b.WriteString(s)
			})
			if errVal != nil {
				return *errVal
			}
			continue
		}
		if arg.Val.Type == cell.TypeError {
			return arg.Val
		}
		s, ec := cell.ToString(arg.Val, vm.resolve)
		if ec != cell.ErrNone {
			return cell.NewError(ec)
		}
		b.WriteString(s)
	}
	return vm.strResult(b.String())
}

func logicalAggregate(vm *VM, args []Value, isAnd bool) cell.CellValue {
	seen := false
	result := isAnd
	var errVal *cell.CellValue

	apply := func(b bool) {
		seen = true
		if isAnd {
			result = result && b
		} else {
			result = result || b
		}
	}

	consume := func(c cell.CellValue, direct bool) {
		if errVal != nil {
			return
		}
		switch c.Type {
		case cell.TypeError:
			e := c
			errVal = &e
		case cell.TypeBool:
			apply(c.Bool)
		case cell.TypeNumber:
			apply(c.Num != 0)
		case cell.TypeString:
			if !direct {
				return // text inside references is ignored
			}
			b, ec := cell.ToBool(c, vm.resolve)
			if ec != cell.ErrNone {
				e := cell.NewError(ec)
				errVal = &e
				return
			}
			apply(b)
		}
	}

	for _, arg := range args {
		if arg.Ref != nil || vm.isArrayValue(arg.Val) {
			vm.eachCell(arg, func(c cell.CellValue) { consume(c, false) })
		} else {
			consume(arg.Val, true)
		}
		if errVal != nil {
			return *errVal
		}
	}
	if !seen {
		return cell.NewError(cell.ErrValue)
	}
	return cell.NewBool(result)
}

func builtinAnd(vm *VM, args []Value) cell.CellValue { return logicalAggregate(vm, args, true) }
func builtinOr(vm *VM, args []Value) cell.CellValue  { return logicalAggregate(vm, args, false) }

func builtinNot(vm *VM, args []Value) cell.CellValue {
	sv := vm.scalar(args[0])
	if sv.Type == cell.TypeError {
		return sv
	}
	b, ec := cell.ToBool(sv, vm.resolve)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewBool(!b)
}

func builtinTrue(vm *VM, args []Value) cell.CellValue  { return cell.NewBool(true) }
func builtinFalse(vm *VM, args []Value) cell.CellValue { return cell.NewBool(false) }

func infoPredicate(vm *VM, args []Value, pred func(cell.CellValue) bool) cell.CellValue {
	return cell.NewBool(pred(vm.scalar(args[0])))
}

func builtinIsBlank(vm *VM, args []Value) cell.CellValue {
	return infoPredicate(vm, args, func(c cell.CellValue) bool { return c.Type == cell.TypeEmpty })
}

func builtinIsNumber(vm *VM, args []Value) cell.CellValue {
	return infoPredicate(vm, args, func(c cell.CellValue) bool { return c.Type == cell.TypeNumber })
}

func builtinIsText(vm *VM, args []Value) cell.CellValue {
	return infoPredicate(vm, args, func(c cell.CellValue) bool { return c.Type == cell.TypeString })
}

func builtinIsLogical(vm *VM, args []Value) cell.CellValue {
	return infoPredicate(vm, args, func(c cell.CellValue) bool { return c.Type == cell.TypeBool })
}

func builtinIsError(vm *VM, args []Value) cell.CellValue {
	return infoPredicate(vm, args, func(c cell.CellValue) bool { return c.Type == cell.TypeError })
}

func builtinIsErr(vm *VM, args []Value) cell.CellValue {
	return infoPredicate(vm, args, func(c cell.CellValue) bool {
		return c.Type == cell.TypeError && c.Err != cell.ErrNA
	})
}

func builtinIsNA(vm *VM, args []Value) cell.CellValue {
	return infoPredicate(vm, args, func(c cell.CellValue) bool {
		return c.Type == cell.TypeError && c.Err == cell.ErrNA
	})
}

func builtinRound(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	d, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	n := int(math.Trunc(d))
	if n > 308 {
		return cell.NewNumber(x)
	}
	if n < -308 {
		return cell.NewNumber(0)
	}
	return cell.NewNumber(xnum.RoundHalfAway(x, n))
}

// roundDirected rounds away from zero (up=true) or toward zero at num_digits.
func roundDirected(vm *VM, args []Value, up bool) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	n := 0
	if len(args) >= 2 {
		d, errv := vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
		n = int(math.Trunc(d))
	}
	if n > 308 {
		return cell.NewNumber(x)
	}
	if n < -308 {
		return cell.NewNumber(0)
	}
	p := math.Pow(10, float64(n))
	a := xnum.Snap(math.Abs(x) * p)
	var r float64
	if up {
		r = math.Ceil(a)
	} else {
		r = math.Floor(a)
	}
	r /= p
	if x < 0 {
		r = -r
	}
	return cell.NewNumber(r)
}

func builtinRoundUp(vm *VM, args []Value) cell.CellValue {
	return roundDirected(vm, args, true)
}

func builtinRoundDown(vm *VM, args []Value) cell.CellValue {
	return roundDirected(vm, args, false)
}

func builtinTrunc(vm *VM, args []Value) cell.CellValue {
	return roundDirected(vm, args, false)
}

func builtinInt(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(math.Floor(x))
}

func builtinMod(vm *VM, args []Value) cell.CellValue {
	a, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	b, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if b == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(a - b*math.Floor(a/b))
}

func builtinPower(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	y, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	return cell.Pow(cell.NewNumber(x), cell.NewNumber(y), vm.resolve)
}

func builtinSqrt(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if x < 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(math.Sqrt(x))
}

func builtinSign(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	switch {
	case x > 0:
		return cell.NewNumber(1)
	case x < 0:
		return cell.NewNumber(-1)
	}
	return cell.NewNumber(0)
}

func builtinExp(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(math.Exp(x))
}

func builtinLn(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if x <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(math.Log(x))
}

func builtinLog(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	base := 10.0
	if len(args) >= 2 {
		b, errv := vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
		base = b
	}
	if x <= 0 || base <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	if base == 1 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(math.Log(x) / math.Log(base))
}

func builtinLog10(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if x <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(math.Log10(x))
}

// builtinCeiling rounds toward +infinity to a multiple of significance; legacy
// Excel rejects a positive number with a negative significance.
func builtinCeiling(vm *VM, args []Value) cell.CellValue {
	n, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	s, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if s == 0 {
		return cell.NewNumber(0)
	}
	if n > 0 && s < 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(math.Ceil(xnum.Snap(n/s)) * s)
}

// builtinFloor rounds toward -infinity to a multiple of significance.
func builtinFloor(vm *VM, args []Value) cell.CellValue {
	n, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	s, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if s == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	if n > 0 && s < 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(math.Floor(xnum.Snap(n/s)) * s)
}

func builtinMRound(vm *VM, args []Value) cell.CellValue {
	n, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	m, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if m == 0 {
		return cell.NewNumber(0)
	}
	if (n > 0 && m < 0) || (n < 0 && m > 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(math.Round(xnum.Snap(n/m)) * m)
}

// ceilingFloorMath implements CEILING.MATH / FLOOR.MATH: significance is taken
// as absolute; for negative numbers mode 0 rounds toward zero and non-zero mode
// rounds away from zero.
func ceilingFloorMath(vm *VM, args []Value, up bool) cell.CellValue {
	n, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	sig := 1.0
	if len(args) >= 2 {
		s, errv := vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
		sig = math.Abs(s)
	}
	mode := 0
	if len(args) >= 3 {
		m, errv := vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		mode = int(math.Trunc(m))
	}
	if sig == 0 {
		return cell.NewNumber(0)
	}
	q := xnum.Snap(n / sig)
	if up {
		if n < 0 && mode != 0 {
			return cell.NewNumber(math.Floor(q) * sig)
		}
		return cell.NewNumber(math.Ceil(q) * sig)
	}
	if n < 0 && mode != 0 {
		return cell.NewNumber(math.Ceil(q) * sig)
	}
	return cell.NewNumber(math.Floor(q) * sig)
}

func builtinCeilingMath(vm *VM, args []Value) cell.CellValue {
	return ceilingFloorMath(vm, args, true)
}

func builtinFloorMath(vm *VM, args []Value) cell.CellValue {
	return ceilingFloorMath(vm, args, false)
}
