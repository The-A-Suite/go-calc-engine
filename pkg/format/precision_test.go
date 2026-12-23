package format

import "testing"

func TestRoundToFormat(t *testing.T) {
	cases := []struct {
		x       float64
		pattern string
		want    float64
		ok      bool
	}{
		{1.236, "0.00", 1.24, true},
		{1.5, "0", 2, true},
		{1234, "#,##0,", 1000, true},
		{0.1234, "0.0%", 0.123, true},
		{-1.236, "0.00;(0.00)", -1.24, true},
		{1.236, "General", 1.236, false},
		{1.236, "", 1.236, false},
		{45292, "yyyy-mm-dd", 45292, false},
		{1234.5, "0.00E+00", 1234.5, false},
		{1.25, "# ?/?", 1.25, false},
	}
	for _, tc := range cases {
		got, ok := RoundToFormat(tc.x, tc.pattern)
		if ok != tc.ok || got != tc.want {
			t.Errorf("RoundToFormat(%v, %q) = %v, %v; want %v, %v", tc.x, tc.pattern, got, ok, tc.want, tc.ok)
		}
	}
}
