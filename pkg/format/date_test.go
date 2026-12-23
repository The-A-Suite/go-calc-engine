package format

import "testing"

func serial(days, h, m, s int, frac float64) float64 {
	return float64(days) + (float64(h*3600+m*60+s)+frac)/86400
}

func TestDate(t *testing.T) {
	// 45292 is 2024-01-01 (a Monday in Excel's calendar).
	cases := []struct {
		serial  float64
		pattern string
		want    string
	}{
		{45292, "yyyy-mm-dd", "2024-01-01"},
		{45292, "yyyy/m/d", "2024/1/1"},
		{45292, "yy", "24"},
		{45292, "mmm", "Jan"},
		{45292, "mmmm", "January"},
		{45292, "mmmmm", "J"},
		{45292, "ddd", "Mon"},
		{45292, "dddd", "Monday"},
		{45292, `"Date: "yyyy-mm-dd`, "Date: 2024-01-01"},
		{serial(45292, 13, 45, 30, 0), "yyyy-mm-dd hh:mm:ss", "2024-01-01 13:45:30"},
		{serial(45292, 13, 45, 30, 0), "h:mm", "13:46"}, // rounds to the minute
		{serial(45292, 13, 5, 0, 0), "h:mm AM/PM", "1:05 PM"},
		{serial(45292, 0, 0, 0, 0), "h:mm AM/PM", "12:00 AM"},
		{serial(45292, 12, 0, 0, 0), "h:mm AM/PM", "12:00 PM"},
		{serial(45292, 13, 5, 0, 0), "h:mm am/pm", "1:05 pm"},
		{serial(45292, 13, 45, 30, 0.25), "ss.00", "30.25"},
		{serial(45292, 13, 45, 30, 0), "hh:mm:ss.000", "13:45:30.000"},
		{1.5, "[h]:mm", "36:00"},
		{0.5, "[m]", "720"},
		{0.5, "[s]", "43200"},
		{60, "yyyy-mm-dd", "1900-02-29"}, // phantom leap day
		{60, "dddd", "Wednesday"},
		{1, "dddd", "Sunday"}, // Excel's 1900 weekday quirk
		{45292, "yyyy-mm-dd hh:mm", "2024-01-01 00:00"},
		// 23:59:40 rounds to the next day at minute precision.
		{serial(45292, 23, 59, 40, 0), "yyyy-mm-dd hh:mm", "2024-01-02 00:00"},
		{45292, "General", "45292"},
		{45292, "[>=40000]yyyy-mm-dd;0", "2024-01-01"},
		{45292, "[$-F800]", "Monday, January 1, 2024"},
		{0.5, "[$-F400]", "12:00:00 PM"},
		{-1, "yyyy-mm-dd", "#####"},      // negative serials display hashes
		{9999999, "yyyy-mm-dd", "#####"}, // out of range
	}
	for _, c := range cases {
		got, err := Date(c.serial, c.pattern)
		if err != nil {
			t.Errorf("Date(%v, %q): %v", c.serial, c.pattern, err)
			continue
		}
		if got != c.want {
			t.Errorf("Date(%v, %q) = %q, want %q", c.serial, c.pattern, got, c.want)
		}
	}
}

func TestDateErrors(t *testing.T) {
	for _, c := range []struct {
		serial  float64
		pattern string
	}{
		{45292, `yyyy"unterminated`},
		{45292, "yyyy\\"},
	} {
		if _, err := Date(c.serial, c.pattern); err == nil {
			t.Errorf("Date(%v, %q) should fail", c.serial, c.pattern)
		}
	}
}

func TestDate1904System(t *testing.T) {
	cases := []struct {
		serial  float64
		pattern string
		want    string
	}{
		{0, "yyyy-mm-dd", "1904-01-01"},
		{0, "dddd", "Friday"},
		{31, "yyyy-mm-dd", "1904-02-01"},
		{43830, "yyyy-mm-dd", "2024-01-01"},
	}
	for _, c := range cases {
		got, err := DateLocaleSystem(c.serial, c.pattern, English, Date1904)
		if err != nil {
			t.Errorf("DateLocaleSystem(%v, %q): %v", c.serial, c.pattern, err)
			continue
		}
		if got != c.want {
			t.Errorf("DateLocaleSystem(%v, %q) = %q, want %q", c.serial, c.pattern, got, c.want)
		}
	}
}

func TestDateLocale(t *testing.T) {
	var fr Locale
	fr.Months[0] = "janvier"
	fr.MonthsAbbr[0] = "janv."
	fr.Weekdays[0] = "dimanche"
	fr.WeekdaysAbbr[0] = "dim."
	fr.AM, fr.PM = "Matin", "Soir"

	cases := []struct {
		serial  float64
		pattern string
		want    string
	}{
		{45292, "mmmm d yyyy", "janvier 1 2024"},
		{45292, "mmm", "janv."},
		{1, "dddd", "dimanche"}, // serial 1 is Sunday in Excel's calendar
		{1, "ddd", "dim."},
		{serial(45292, 13, 0, 0, 0), "h:mm AM/PM", "1:00 Soir"},
	}
	for _, c := range cases {
		got, err := DateLocale(c.serial, c.pattern, fr)
		if err != nil {
			t.Errorf("DateLocale(%v, %q): %v", c.serial, c.pattern, err)
			continue
		}
		if got != c.want {
			t.Errorf("DateLocale(%v, %q) = %q, want %q", c.serial, c.pattern, got, c.want)
		}
	}
}
