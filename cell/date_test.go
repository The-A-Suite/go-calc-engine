package cell

import "testing"

func TestDateToSerial(t *testing.T) {
	cases := []struct {
		y, m, d int
		want    int
		code    ErrorCode
	}{
		{1900, 1, 1, 1, ErrNone},
		{1900, 2, 28, 59, ErrNone},
		{1900, 3, 1, 61, ErrNone},
		{2024, 1, 1, 45292, ErrNone},
		{2024, 1, 0, 45291, ErrNone},  // day underflow
		{2024, 13, 1, 45658, ErrNone}, // month overflow -> 2025-01-01
		{1900, 1, 60, 0, ErrValue},    // would land on the phantom day
		{1900, 2, 29, 0, ErrValue},    // phantom 1900 leap day
		{1900, 1, 0, 0, ErrValue},     // before the epoch
		{9999, 12, 31, 2958465, ErrNone},
		{9999, 12, 32, 0, ErrNum},
		{9999, 13, 1, 0, ErrNum},
		{10000, 1, 1, 0, ErrNum},
		{-1, 1, 1, 0, ErrNum},
	}
	for _, c := range cases {
		got, code := DateToSerial(c.y, c.m, c.d)
		if got != c.want || code != c.code {
			t.Errorf("DateToSerial(%d,%d,%d) = (%d,%v), want (%d,%v)",
				c.y, c.m, c.d, got, code, c.want, c.code)
		}
	}
}

func TestDateTwoDigitYearWindow(t *testing.T) {
	// DATE adds 1900 to years in 0..1899 rather than using the 29/30 cutoff.
	y, m, d, code := SerialToDate(float64(mustSerial(t, 24, 1, 1)))
	if code != ErrNone || y != 1924 || m != 1 || d != 1 {
		t.Fatalf("DATE(24,1,1) = %d-%d-%d (%v), want 1924-01-01", y, m, d, code)
	}
}

func mustSerial(t *testing.T, y, m, d int) int {
	t.Helper()
	s, code := DateToSerial(y, m, d)
	if code != ErrNone {
		t.Fatalf("DateToSerial(%d,%d,%d) = %v", y, m, d, code)
	}
	return s
}

func TestSerialToDate(t *testing.T) {
	cases := []struct {
		serial  float64
		y, m, d int
		code    ErrorCode
	}{
		{0, 1900, 1, 0, ErrNone},
		{1, 1900, 1, 1, ErrNone},
		{59, 1900, 2, 28, ErrNone},
		{60, 1900, 2, 29, ErrNone},
		{61, 1900, 3, 1, ErrNone},
		{45292.75, 2024, 1, 1, ErrNone}, // time part ignored
		{2958465, 9999, 12, 31, ErrNone},
		{-1, 0, 0, 0, ErrNum},
		{2958466, 0, 0, 0, ErrNum},
	}
	for _, c := range cases {
		y, m, d, code := SerialToDate(c.serial)
		if y != c.y || m != c.m || d != c.d || code != c.code {
			t.Errorf("SerialToDate(%v) = (%d,%d,%d,%v), want (%d,%d,%d,%v)",
				c.serial, y, m, d, code, c.y, c.m, c.d, c.code)
		}
	}
}

func TestDateSerialRoundTrip(t *testing.T) {
	for serial := 1; serial <= 100; serial++ {
		if serial == 60 {
			continue // phantom day has no civil date
		}
		y, m, d, code := SerialToDate(float64(serial))
		if code != ErrNone {
			t.Fatalf("SerialToDate(%d) = %v", serial, code)
		}
		got, code := DateToSerial(y, m, d)
		if code != ErrNone || got != serial {
			t.Fatalf("round trip %d -> %d-%d-%d -> %d (%v)", serial, y, m, d, got, code)
		}
	}
	for serial := 2958400; serial <= 2958465; serial++ {
		y, m, d, _ := SerialToDate(float64(serial))
		if got, code := DateToSerial(y, m, d); code != ErrNone || got != serial {
			t.Fatalf("round trip %d -> %d-%d-%d -> %d (%v)", serial, y, m, d, got, code)
		}
	}
}

func TestDate1904System(t *testing.T) {
	cases := []struct {
		y, m, d int
		want    int
		code    ErrorCode
	}{
		{1904, 1, 1, 0, ErrNone},
		{1904, 1, 2, 1, ErrNone},
		{1904, 3, 1, 60, ErrNone}, // 1904 really is a leap year
		{2024, 1, 1, 43830, ErrNone},
		{9999, 12, 31, MaxSerialFor(Date1904), ErrNone},
		{1904, 1, 0, 0, ErrValue}, // before the 1904 epoch
		{1903, 12, 31, 0, ErrValue},
		{1900, 1, 1, 0, ErrValue},
		{9999, 12, 32, 0, ErrNum},
	}
	for _, c := range cases {
		got, code := DateToSerialSys(Date1904, c.y, c.m, c.d)
		if got != c.want || code != c.code {
			t.Errorf("DateToSerialSys(1904,%d,%d,%d) = (%d,%v), want (%d,%v)",
				c.y, c.m, c.d, got, code, c.want, c.code)
		}
	}

	dates := []struct {
		serial  float64
		y, m, d int
	}{
		{0, 1904, 1, 1},
		{59, 1904, 2, 29},
		{60, 1904, 3, 1},
		{43830, 2024, 1, 1},
	}
	for _, c := range dates {
		y, m, d, code := SerialToDateSys(Date1904, c.serial)
		if code != ErrNone || y != c.y || m != c.m || d != c.d {
			t.Errorf("SerialToDateSys(1904,%v) = %d-%d-%d (%v), want %d-%d-%d",
				c.serial, y, m, d, code, c.y, c.m, c.d)
		}
	}
	if _, _, _, code := SerialToDateSys(Date1904, -1); code != ErrNum {
		t.Errorf("SerialToDateSys(1904,-1) = %v, want #NUM!", code)
	}
	if got := mustSerial1904(t, 2024, 1, 1); got != 43830 {
		t.Errorf("1904 serial for 2024-01-01 = %d, want 43830", got)
	}
	if got := mustSerial(t, 2024, 1, 1); got != 45292 {
		t.Errorf("1900 serial for 2024-01-01 = %d, want 45292", got)
	}
	if delta := mustSerial(t, 2024, 1, 1) - mustSerial1904(t, 2024, 1, 1); delta != Serial1904Offset {
		t.Errorf("serial offset = %d, want %d", delta, Serial1904Offset)
	}
}

func mustSerial1904(t *testing.T, y, m, d int) int {
	t.Helper()
	s, code := DateToSerialSys(Date1904, y, m, d)
	if code != ErrNone {
		t.Fatalf("DateToSerialSys(1904,%d,%d,%d) = %v", y, m, d, code)
	}
	return s
}
