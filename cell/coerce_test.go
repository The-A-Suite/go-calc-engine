package cell

import (
	"math"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/intern"
)

func resolverFor(in *intern.Interner) StringResolver { return in.Get }

func TestToNumberMatrix(t *testing.T) {
	in := intern.New()
	res := resolverFor(in)

	cases := []struct {
		name string
		v    CellValue
		want float64
		ec   ErrorCode
	}{
		{"empty", NewEmpty(), 0, ErrNone},
		{"number", NewNumber(42), 42, ErrNone},
		{"bool true", NewBool(true), 1, ErrNone},
		{"bool false", NewBool(false), 0, ErrNone},
		{"numeric text", NewString(in.Intern("42")), 42, ErrNone},
		{"non-numeric text", NewString(in.Intern("abc")), 0, ErrValue},
		{"error", NewError(ErrNA), 0, ErrNA},
	}
	for _, c := range cases {
		got, ec := ToNumber(c.v, res)
		if got != c.want || ec != c.ec {
			t.Errorf("%s: ToNumber = (%v,%v), want (%v,%v)", c.name, got, ec, c.want, c.ec)
		}
	}
}

func TestEqualityQuirks(t *testing.T) {
	in := intern.New()
	res := resolverFor(in)

	cases := []struct {
		a, b CellValue
		want bool
	}{
		{NewEmpty(), NewNumber(0), true},
		{NewEmpty(), NewString(0), true},
		{NewEmpty(), NewBool(false), true},
		{NewNumber(0), NewString(0), false},
		{NewNumber(0), NewBool(false), false},
		{NewString(0), NewBool(false), false},
		{NewString(in.Intern("Apple")), NewString(in.Intern("apple")), true},
		{NewBool(true), NewBool(true), true},
		{NewNumber(1), NewNumber(2), false},
	}
	for i, c := range cases {
		eq, _, hasErr := Equal(c.a, c.b, res)
		if hasErr || eq != c.want {
			t.Errorf("case %d: Equal = (%v,hasErr=%v), want %v", i, eq, hasErr, c.want)
		}
	}
}

func TestEqualPropagatesError(t *testing.T) {
	in := intern.New()
	_, errVal, hasErr := Equal(NewError(ErrDiv0), NewNumber(1), resolverFor(in))
	if !hasErr || errVal.Err != ErrDiv0 {
		t.Fatal("expected #DIV/0! propagation")
	}
}

func TestCompareTypeOrder(t *testing.T) {
	in := intern.New()
	res := resolverFor(in)

	// Number < Text < Boolean.
	if cmp, _, _ := Compare(NewNumber(999), NewString(in.Intern("a")), res); cmp >= 0 {
		t.Error("number should sort before text")
	}
	if cmp, _, _ := Compare(NewString(in.Intern("zzz")), NewBool(true), res); cmp >= 0 {
		t.Error("text should sort before boolean")
	}
}

func TestArithmetic(t *testing.T) {
	in := intern.New()
	res := resolverFor(in)

	if v := Add(NewNumber(1), NewBool(true), res); v.Type != TypeNumber || v.Num != 2 {
		t.Errorf("1+TRUE = %+v, want 2", v)
	}
	if v := Add(NewEmpty(), NewNumber(1), res); v.Num != 1 {
		t.Errorf("empty+1 = %+v, want 1", v)
	}
	if v := Div(NewNumber(1), NewNumber(0), res); v.Type != TypeError || v.Err != ErrDiv0 {
		t.Errorf("1/0 = %+v, want #DIV/0!", v)
	}
	if v := Pow(NewNumber(-1), NewNumber(0.5), res); v.Type != TypeError || v.Err != ErrNum {
		t.Errorf("(-1)^0.5 = %+v, want #NUM!", v)
	}
	if v := Mul(NewNumber(1e308), NewNumber(10), res); v.Type != TypeError || v.Err != ErrNum {
		t.Errorf("1e308*10 = %+v, want #NUM!", v)
	}
}

func TestNegateAndPercent(t *testing.T) {
	in := intern.New()
	res := resolverFor(in)

	if v := Negate(NewNumber(5), res); v.Num != -5 {
		t.Errorf("Negate(5) = %+v", v)
	}
	if v := Percent(NewNumber(50), res); v.Num != 0.5 {
		t.Errorf("Percent(50) = %+v", v)
	}
}

func TestConcat(t *testing.T) {
	in := intern.New()
	res := resolverFor(in)

	if s, ec := ConcatStrings(NewNumber(42), NewBool(true), res); ec != ErrNone || s != "42TRUE" {
		t.Errorf("concat = (%q,%v)", s, ec)
	}
	if _, ec := ConcatStrings(NewError(ErrNA), NewNumber(1), res); ec != ErrNA {
		t.Errorf("concat error propagation = %v, want #N/A", ec)
	}
}

func TestFormatGeneral(t *testing.T) {
	if got := FormatGeneral(0.1 + 0.2); got != "0.3" {
		t.Errorf("FormatGeneral(0.1+0.2) = %q, want %q", got, "0.3")
	}
	if got := FormatGeneral(math.Inf(1)); got == "" {
		t.Error("FormatGeneral(Inf) should not be empty")
	}
}
