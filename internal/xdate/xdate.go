// Package xdate implements Excel's 1900 date-system serial conversions. It is
// shared by cell (coercion) and pkg/format (rendering) so both agree on the
// phantom 1900 leap day and year handling. The 1904 system is not modeled yet.
package xdate

import "math"

// ErrorCode is a format-independent subset of Excel's errors.
type ErrorCode uint8

const (
	ErrNone ErrorCode = iota
	ErrValue
	ErrNum
)

// MaxSerial is 9999-12-31 in the 1900 system.
const MaxSerial = 2958465

// System selects the workbook date system.
type System uint8

const (
	// Sys1900 is Excel's default 1900 date system (with the phantom leap day).
	Sys1900 System = iota
	// Sys1904 starts at serial 0 = 1904-01-01 and has no phantom leap day.
	Sys1904
)

// Offset1904 is the serial difference between the two systems.
const Offset1904 = 1462

// MaxSerial1904 is 9999-12-31 in the 1904 system.
const MaxSerial1904 = MaxSerial - Offset1904

var (
	// serialBaseEarly anchors serials 0..59 (1900-01-00 .. 1900-02-28).
	serialBaseEarly = daysFromCivil(1899, 12, 31)
	// serialBaseLate anchors serials 61+ after the phantom leap day.
	serialBaseLate = daysFromCivil(1899, 12, 30)
	// serialBase1904 is serial 0 in the 1904 system.
	serialBase1904 = daysFromCivil(1904, 1, 1)
)

// DateToSerial converts a DATE(y, m, d) triple to a 1900-system serial.
func DateToSerial(year, month, day int) (int, ErrorCode) {
	return DateToSerialSys(Sys1900, year, month, day)
}

// DateToSerialSys converts a DATE(y, m, d) triple in the given date system.
// Arguments may overflow (month 13 or day 32 roll forward) and years 0..1899
// are interpreted as 1900..3799, matching Excel. Results before the system's
// epoch or on the phantom 1900-02-29 yield ErrValue; results after
// 9999-12-31 yield ErrNum.
func DateToSerialSys(sys System, year, month, day int) (int, ErrorCode) {
	if year < 0 || year > 9999 {
		return 0, ErrNum
	}
	if year < 1900 {
		year += 1900
	}
	y := year + floorDiv(month-1, 12)
	m := floorMod(month-1, 12) + 1

	if sys == Sys1904 {
		if y < 1904 {
			return 0, ErrValue
		}
		serial := daysFromCivil(y, m, 1) - serialBase1904 + day - 1
		if serial < 0 {
			return 0, ErrValue
		}
		if serial > MaxSerial1904 {
			return 0, ErrNum
		}
		return serial, ErrNone
	}

	if y < 1900 {
		return 0, ErrValue
	}

	var first int
	if y == 1900 && m <= 2 {
		first = daysFromCivil(y, m, 1) - serialBaseEarly
	} else {
		first = daysFromCivil(y, m, 1) - serialBaseLate
	}

	serial := first + day - 1
	if serial < 1 || serial == 60 {
		return 0, ErrValue
	}
	if serial > MaxSerial {
		return 0, ErrNum
	}
	return serial, ErrNone
}

// SerialToDate extracts the calendar date part of a 1900-system serial.
func SerialToDate(serial float64) (year, month, day int, code ErrorCode) {
	return SerialToDateSys(Sys1900, serial)
}

// SerialToDateSys extracts the calendar date part of a serial in the given
// system. Serial 60 maps to the phantom 1900-02-29 and serial 0 to
// 1900-01-00 in the 1900 system. Negative or out-of-range serials yield
// ErrNum.
func SerialToDateSys(sys System, serial float64) (year, month, day int, code ErrorCode) {
	if math.IsNaN(serial) || math.IsInf(serial, 0) {
		return 0, 0, 0, ErrNum
	}
	n := math.Floor(serial)
	if sys == Sys1904 {
		if n < 0 || n > MaxSerial1904 {
			return 0, 0, 0, ErrNum
		}
		year, month, day = civilFromDays(serialBase1904 + int(n))
		return year, month, day, ErrNone
	}
	if n < 0 || n > MaxSerial {
		return 0, 0, 0, ErrNum
	}
	switch i := int(n); {
	case i == 0:
		return 1900, 1, 0, ErrNone
	case i == 60:
		return 1900, 2, 29, ErrNone
	case i <= 59:
		year, month, day = civilFromDays(serialBaseEarly + i)
	default:
		year, month, day = civilFromDays(serialBaseLate + i)
	}
	return year, month, day, ErrNone
}

// MaxSerialFor returns the largest valid serial in sys.
func MaxSerialFor(sys System) int {
	if sys == Sys1904 {
		return MaxSerial1904
	}
	return MaxSerial
}

func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func floorMod(a, b int) int { return a - floorDiv(a, b)*b }

// daysFromCivil returns days since 1970-01-01 for a proleptic Gregorian date
// (Howard Hinnant's algorithm; no time.Duration overflow).
func daysFromCivil(y, m, d int) int {
	if m <= 2 {
		y--
	}
	era := floorDiv(y, 400)
	yoe := y - era*400
	mp := m
	if m > 2 {
		mp -= 3
	} else {
		mp += 9
	}
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// civilFromDays is the inverse of daysFromCivil.
func civilFromDays(z int) (y, m, d int) {
	z += 719468
	era := floorDiv(z, 146097)
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	y = yoe + era*400
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d = doy - (153*mp+2)/5 + 1
	if mp < 10 {
		m = mp + 3
	} else {
		m = mp - 9
	}
	if m <= 2 {
		y++
	}
	return y, m, d
}
