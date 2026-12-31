package format

import (
	"math"
	"testing"
)

func TestNumberIntPlaceholderGroups(t *testing.T) {
	cases := []struct {
		in      float64
		pattern string
		want    string
	}{
		{610, `0\/00`, "6/10"},
		{61, `0\/00`, "0/61"},
		{6.1, `0\/00`, "0/06"},
		{610, `00\/00`, "06/10"},
		{610, `0\-00`, "6-10"},
		{610, `0\.00`, "6.10"},
		{610, "0", "610"},
	}
	for _, c := range cases {
		got, err := Number(c.in, c.pattern)
		if err != nil {
			t.Errorf("Number(%v, %q) error: %v", c.in, c.pattern, err)
			continue
		}
		if got != c.want {
			t.Errorf("Number(%v, %q) = %q, want %q", c.in, c.pattern, got, c.want)
		}
	}
}

func TestNumber(t *testing.T) {
	cases := []struct {
		in      float64
		pattern string
		want    string
	}{
		{1234.5, "0.00", "1234.50"},
		{1234.5, "#,##0.00", "1,234.50"},
		{-1234.5, "#,##0.00", "-1,234.50"},
		{-1234.5, "#,##0.00;(#,##0.00)", "(1,234.50)"},
		{-1234.5, "#,##0.00;[Red]-#,##0.00", "-1,234.50"},
		{0, `0.00;[Red]-0.00;"zero"`, "zero"},
		{1.5, "0.##", "1.5"},
		{1, "0.##", "1."},
		{1.567, "0.00", "1.57"},
		{2.675, "0.00", "2.68"}, // 15-digit snapping before rounding
		{1.5, "0.??", "1.5 "},
		{1.5, "0.00", "1.50"},
		{0.5, "0", "1"}, // rounds half away from zero
		{0.125, "0.00%", "12.50%"},
		{0.5, "0%", "50%"},
		{1234.5, "$#,##0.00", "$1,234.50"},
		{1234.5, "[$€-2]#,##0.00", "€1,234.50"},
		{1234.5, "[Red]#,##0.00", "1,234.50"},
		{1234.5, `#,##0.00" kg"`, "1,234.50 kg"},
		{1234.5, `#,##0.00\ kg`, "1,234.50 kg"},
		{1234.5, "#,##0.00_)", "1,234.50 "},
		{0, "#", ""},
		{0, "0", "0"},
		{0.5, "#.##", ".5"},
		{-0.0001, "0.00", "0.00"}, // never renders "-0.00"
		{math.Copysign(0, -1), "0.00", "0.00"},
		{1.23, "General", "1.23"},

		// Trailing-comma scaling.
		{1234567, "#,##0,", "1,235"},
		{1234567, "0.0,,", "1.2"},

		// Scientific notation.
		{12345, "0.00E+00", "1.23E+04"},
		{0.00012345, "0.00E+00", "1.23E-04"},
		{12345, "##0.0E+0", "12.3E+3"},
		{12345, "0.0E-0", "1.2E4"},
		{0, "0.00E+00", "0.00E+00"},

		// Fractions.
		{2.5, "# ?/?", "2 1/2"},
		{2, "# ?/?", "2    "},
		{0.5, "# ?/?", "1/2"},
		{2.5, "# ?/4", "2 2/4"},
		{0.25, "# ?/?", "1/4"},
		{1.5, "?/2", "3/2"},
		{0, "?/2", "0/2"},

		// Conditional sections.
		{1500, "[>=1000]#,##0;0", "1,500"},
		{500, "[>=1000]#,##0;0", "500"},
		{-5, "[>=1000]0;[<0](0);0", "(5)"},
		{1500, "[Red][>=1000]#,##0;[Blue][<0](#,##0);0", "1,500"},

		// Date patterns route to Date.
		{45292, "yyyy-mm-dd", "2024-01-01"},
		{1, "[h]:mm", "24:00"},
	}
	for _, c := range cases {
		got, err := Number(c.in, c.pattern)
		if err != nil {
			t.Errorf("Number(%v, %q): %v", c.in, c.pattern, err)
			continue
		}
		if got != c.want {
			t.Errorf("Number(%v, %q) = %q, want %q", c.in, c.pattern, got, c.want)
		}
	}
}

func TestNumberErrors(t *testing.T) {
	for _, pattern := range []string{
		`0.00"unterminated`,
		"0.00\\",
		"0;0;0;0;0",
	} {
		if _, err := Number(1, pattern); err == nil {
			t.Errorf("Number(1, %q) should fail", pattern)
		}
	}
}

func TestNumberWidth(t *testing.T) {
	got, err := NumberWidth(1234.5, "$* #,##0.00", 12)
	if err != nil {
		t.Fatalf("NumberWidth: %v", err)
	}
	if got != "$   1,234.50" {
		t.Errorf("NumberWidth = %q, want %q", got, "$   1,234.50")
	}
}
