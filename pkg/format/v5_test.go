package format

import "testing"

func TestCJKTagsAndWeekdayTokens(t *testing.T) {
	const serial = 45292 // 2024-01-01, Monday
	cases := []struct {
		serial  float64
		pattern string
		want    string
	}{
		{serial, `[$-411]aaaa`, "月曜日"},
		{serial, `[$-411]aaa`, "月"},
		{serial, `[$-411]yyyy"年"m"月"d"日"`, "2024年1月1日"},
		{serial, `[$-804]aaa`, "一"},
		{serial, `[$-404]aaaa`, "星期一"},
		{serial, `[$-412]aaa`, "월"},
		{serial, `[$-407]dddd`, "Montag"},
		{serial, `[$-40C]mmmm`, "janvier"},
		{serial, `[$-409]dddd`, "Monday"},
		{serial, "aaa", "aaa"},
	}
	for _, tc := range cases {
		got, err := Date(tc.serial, tc.pattern)
		if err != nil {
			t.Fatalf("Date(%s): %v", tc.pattern, err)
		}
		if got != tc.want {
			t.Errorf("Date(%q) = %q, want %q", tc.pattern, got, tc.want)
		}
	}
	if got, err := DateLocale(serial, "aaaa", Japanese); err != nil || got != "月曜日" {
		t.Fatalf("DateLocale Japanese aaaa = %q, %v", got, err)
	}
}

func TestJapaneseEraFormatting(t *testing.T) {
	cases := []struct {
		serial float64
		want   string
	}{
		{45292, "令和6年1月1日"},  // 2024-01-01
		{32516, "平成1年1月8日"},  // 1989-01-08
		{32515, "昭和64年1月7日"}, // 1989-01-07
	}
	for _, tc := range cases {
		got, err := Date(tc.serial, `[$-1010411]ggge"年"m"月"d"日"`)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("Date(%v) = %q, want %q", tc.serial, got, tc.want)
		}
	}
	if _, err := Date(45292, `[$-1080000]yyyy-mm-dd`); err == nil {
		t.Fatal("expected error for unsupported calendar")
	}
}
