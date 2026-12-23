package format

import (
	"math"
	"testing"
)

func TestGeneral(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{0, "0"},
		{math.Copysign(0, -1), "0"},
		{1, "1"},
		{-1, "-1"},
		{100, "100"},
		{1.5, "1.5"},
		{1234.5678, "1234.5678"},
		{1.0 / 3.0, "0.333333333333333"},
		{2.0 / 3.0, "0.666666666666667"},
		{0.1 + 0.2, "0.3"},
		{2.675, "2.675"},
		{1.2345678901234567, "1.23456789012346"}, // rounds to 15 significant digits
		{0.0001, "0.0001"},
		{0.000123456789012345, "0.000123456789012345"},
		{0.00001, "1E-05"},
		{-0.00001, "-1E-05"},
		{1e-7, "1E-07"},
		{12345678901, "12345678901"}, // exponent 10 stays fixed
		{123456789012, "1.23457E+11"},
		{-123456789012, "-1.23457E+11"},
		{1e11, "1E+11"},
		{999999999999, "1E+12"}, // rounds into the next decade
		{1e15, "1E+15"},
		{1234567890123456, "1.23457E+15"},
		{math.Inf(1), "#NUM!"},
		{math.NaN(), "#NUM!"},
	}
	for _, c := range cases {
		if got := General(c.in); got != c.want {
			t.Errorf("General(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}
