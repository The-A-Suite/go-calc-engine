package cell

import (
	"math"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

// StringResolver maps an interned string ID back to its value.
type StringResolver func(id uint32) string

// FormatGeneral renders f the way Excel's General format would for display and
// text coercion, borrowing pkg/format's 15-significant-digit rules.
func FormatGeneral(f float64) string { return format.General(f) }

// ToNumber coerces v to a number per the arithmetic coercion rules (§5.1).
func ToNumber(v CellValue, res StringResolver) (float64, ErrorCode) {
	switch v.Type {
	case TypeEmpty:
		return 0, ErrNone
	case TypeNumber:
		return v.Num, ErrNone
	case TypeBool:
		if v.Bool {
			return 1, ErrNone
		}
		return 0, ErrNone
	case TypeString:
		s := strings.TrimSpace(res(v.Handle))
		if s == "" {
			return 0, ErrValue
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, ErrValue
		}
		return f, ErrNone
	case TypeError:
		return 0, v.Err
	}
	return 0, ErrValue
}

// ToString coerces v to text per the concatenation/text coercion rules (§5.1).
func ToString(v CellValue, res StringResolver) (string, ErrorCode) {
	switch v.Type {
	case TypeEmpty:
		return "", ErrNone
	case TypeNumber:
		return format.NumberToText(v.Num), ErrNone
	case TypeBool:
		if v.Bool {
			return "TRUE", ErrNone
		}
		return "FALSE", ErrNone
	case TypeString:
		return res(v.Handle), ErrNone
	case TypeError:
		return "", v.Err
	}
	return "", ErrValue
}

// ToBool coerces v to a logical value per the IF-condition rules (§5.1).
func ToBool(v CellValue, res StringResolver) (bool, ErrorCode) {
	switch v.Type {
	case TypeEmpty:
		return false, ErrNone
	case TypeNumber:
		return v.Num != 0, ErrNone
	case TypeBool:
		return v.Bool, ErrNone
	case TypeString:
		if res(v.Handle) == "" {
			return false, ErrNone
		}
		return false, ErrValue
	case TypeError:
		return false, v.Err
	}
	return false, ErrValue
}

// numericBinary applies fn after coercing both operands, propagating errors and
// converting NaN/Inf results to #NUM!.
func numericBinary(a, b CellValue, res StringResolver, fn func(x, y float64) (float64, ErrorCode)) CellValue {
	if a.Type == TypeError {
		return a
	}
	if b.Type == TypeError {
		return b
	}
	x, ec := ToNumber(a, res)
	if ec != ErrNone {
		return NewError(ec)
	}
	y, ec := ToNumber(b, res)
	if ec != ErrNone {
		return NewError(ec)
	}
	r, ec := fn(x, y)
	if ec != ErrNone {
		return NewError(ec)
	}
	if math.IsNaN(r) || math.IsInf(r, 0) {
		return NewError(ErrNum)
	}
	return NewNumber(r)
}

// Add returns a+b.
func Add(a, b CellValue, res StringResolver) CellValue {
	return numericBinary(a, b, res, func(x, y float64) (float64, ErrorCode) { return x + y, ErrNone })
}

// Sub returns a-b.
func Sub(a, b CellValue, res StringResolver) CellValue {
	return numericBinary(a, b, res, func(x, y float64) (float64, ErrorCode) { return x - y, ErrNone })
}

// Mul returns a*b.
func Mul(a, b CellValue, res StringResolver) CellValue {
	return numericBinary(a, b, res, func(x, y float64) (float64, ErrorCode) { return x * y, ErrNone })
}

// Div returns a/b; division by zero yields #DIV/0!.
func Div(a, b CellValue, res StringResolver) CellValue {
	return numericBinary(a, b, res, func(x, y float64) (float64, ErrorCode) {
		if y == 0 {
			return 0, ErrDiv0
		}
		return x / y, ErrNone
	})
}

// Pow returns a^b; 0^0 and NaN/Inf results collapse to #NUM!.
func Pow(a, b CellValue, res StringResolver) CellValue {
	return numericBinary(a, b, res, func(x, y float64) (float64, ErrorCode) {
		if x == 0 && y == 0 {
			return 0, ErrNum
		}
		return math.Pow(x, y), ErrNone
	})
}

// Negate returns -v.
func Negate(v CellValue, res StringResolver) CellValue {
	if v.Type == TypeError {
		return v
	}
	x, ec := ToNumber(v, res)
	if ec != ErrNone {
		return NewError(ec)
	}
	return NewNumber(-x)
}

// Percent returns v/100 (the postfix % operator).
func Percent(v CellValue, res StringResolver) CellValue {
	if v.Type == TypeError {
		return v
	}
	x, ec := ToNumber(v, res)
	if ec != ErrNone {
		return NewError(ec)
	}
	return NewNumber(x / 100)
}

// ConcatStrings returns the concatenation of a and b as text.
func ConcatStrings(a, b CellValue, res StringResolver) (string, ErrorCode) {
	sa, ec := ToString(a, res)
	if ec != ErrNone {
		return "", ec
	}
	sb, ec := ToString(b, res)
	if ec != ErrNone {
		return "", ec
	}
	return sa + sb, ErrNone
}

func typeRank(t ValueType) int {
	switch t {
	case TypeEmpty, TypeNumber:
		return 0
	case TypeString:
		return 1
	case TypeBool:
		return 2
	case TypeError:
		return 3
	}
	return 4
}

// compareNum rounds x to the 15 significant decimal digits Excel keeps for
// numeric comparisons, so values that differ only in floating-point dust
// (for example 0.1+0.2 versus 0.3) compare equal as they do in Excel.
func compareNum(x float64) float64 {
	if x == 0 || math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	f, err := strconv.ParseFloat(strconv.FormatFloat(x, 'e', 14, 64), 64)
	if err != nil {
		return x
	}
	return f
}

// Compare orders a and b per the Excel type sort order
// Number < Text < Boolean < Error (§5.2). It returns (cmp, errVal, hasErr);
// any TypeError operand propagates.
func Compare(a, b CellValue, res StringResolver) (int, CellValue, bool) {
	if a.Type == TypeError {
		return 0, a, true
	}
	if b.Type == TypeError {
		return 0, b, true
	}

	ra, rb := typeRank(a.Type), typeRank(b.Type)
	if ra != rb {
		return ra - rb, CellValue{}, false
	}

	switch ra {
	case 0: // number (empty sorts as 0)
		xa, xb := compareNum(a.Num), compareNum(b.Num)
		switch {
		case xa < xb:
			return -1, CellValue{}, false
		case xa > xb:
			return 1, CellValue{}, false
		}
		return 0, CellValue{}, false
	case 1: // text
		sa := strings.ToLower(res(a.Handle))
		sb := strings.ToLower(res(b.Handle))
		return strings.Compare(sa, sb), CellValue{}, false
	case 2: // bool
		ba, bb := 0, 0
		if a.Bool {
			ba = 1
		}
		if b.Bool {
			bb = 1
		}
		return ba - bb, CellValue{}, false
	}
	return 0, CellValue{}, false
}

// Equal implements Excel's non-transitive equality quirks (§5.2):
// Empty equals 0, "", and FALSE, but 0, "", and FALSE are mutually unequal.
func Equal(a, b CellValue, res StringResolver) (bool, CellValue, bool) {
	if a.Type == TypeError {
		return false, a, true
	}
	if b.Type == TypeError {
		return false, b, true
	}

	if a.Type == TypeEmpty || b.Type == TypeEmpty {
		other := a
		if a.Type == TypeEmpty {
			other = b
		}
		switch other.Type {
		case TypeEmpty:
			return true, CellValue{}, false
		case TypeNumber:
			return other.Num == 0, CellValue{}, false
		case TypeString:
			return res(other.Handle) == "", CellValue{}, false
		case TypeBool:
			return !other.Bool, CellValue{}, false
		}
		return false, CellValue{}, false
	}

	if a.Type != b.Type {
		return false, CellValue{}, false
	}

	switch a.Type {
	case TypeNumber:
		return compareNum(a.Num) == compareNum(b.Num), CellValue{}, false
	case TypeBool:
		return a.Bool == b.Bool, CellValue{}, false
	case TypeString:
		return strings.EqualFold(res(a.Handle), res(b.Handle)), CellValue{}, false
	}
	return false, CellValue{}, false
}
