package format

import "testing"

func TestIsDatePattern(t *testing.T) {
	cases := []struct {
		pattern string
		want    bool
	}{
		{"yyyy-mm-dd", true},
		{"hh:mm:ss", true},
		{"mmmmm", true},
		{"AM/PM", true},
		{"[h]:mm", true},
		{"#,##0.00", false},
		{"0.00%", false},
		{"General", false},
		{`0.00" days"`, false}, // quoted letters are literals
		{"[Red]0.00", false},
	}
	for _, c := range cases {
		if got := IsDatePattern(c.pattern); got != c.want {
			t.Errorf("IsDatePattern(%q) = %v, want %v", c.pattern, got, c.want)
		}
	}
}

func TestText(t *testing.T) {
	if got, err := Text("abc", `0.00;0;0;"x"@`); err != nil || got != "xabc" {
		t.Errorf(`Text("abc", ...) = (%q,%v), want "xabc"`, got, err)
	}
	if got, err := Text("abc", "0.00"); err != nil || got != "abc" {
		t.Errorf(`Text("abc", "0.00") = (%q,%v), want "abc"`, got, err)
	}
	if got, err := Text("", "0;0;0;@"); err != nil || got != "" {
		t.Errorf(`Text("", ...) = (%q,%v), want ""`, got, err)
	}
	if got, err := Text("abc", "General"); err != nil || got != "abc" {
		t.Errorf(`Text("abc", "General") = (%q,%v), want "abc"`, got, err)
	}
	if _, err := Text("abc", `0;0;0;"x`); err == nil {
		t.Error("unterminated text section should fail")
	}
}
