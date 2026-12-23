package cell

import "github.com/The-A-Suite/go-calc-engine/internal/xdate"

// Excel's default 1900 date system. Serial 1 is 1900-01-01; serial 60 is the
// phantom 1900-02-29 (Lotus compatibility), so every date on or after
// 1900-03-01 is shifted one day from the Gregorian calendar. Serial 0 is
// 1900-01-00, a value that can be read but not constructed.
//
// The 1904 system starts at serial 0 = 1904-01-01 and has no phantom day. The
// conversion itself lives in internal/xdate so pkg/format can share it.

// DateSystem selects a workbook's serial-date epoch.
type DateSystem = xdate.System

const (
	// Date1900 is Excel's default date system.
	Date1900 = xdate.Sys1900
	// Date1904 is the legacy Mac date system.
	Date1904 = xdate.Sys1904
)

// Serial1904Offset is the serial difference between the two date systems.
const Serial1904Offset = xdate.Offset1904

// MaxSerialFor returns the largest valid serial in sys.
func MaxSerialFor(sys DateSystem) int { return xdate.MaxSerialFor(sys) }

// DateToSerial converts a DATE(y, m, d) triple to a 1900-system serial.
func DateToSerial(year, month, day int) (int, ErrorCode) {
	return DateToSerialSys(Date1900, year, month, day)
}

// DateToSerialSys converts a DATE(y, m, d) triple in the given date system.
func DateToSerialSys(sys DateSystem, year, month, day int) (int, ErrorCode) {
	serial, ec := xdate.DateToSerialSys(sys, year, month, day)
	return serial, mapDateError(ec)
}

// SerialToDate extracts the calendar date part of a 1900-system serial.
func SerialToDate(serial float64) (year, month, day int, code ErrorCode) {
	return SerialToDateSys(Date1900, serial)
}

// SerialToDateSys extracts the calendar date part of a serial in the given
// date system.
func SerialToDateSys(sys DateSystem, serial float64) (year, month, day int, code ErrorCode) {
	year, month, day, ec := xdate.SerialToDateSys(sys, serial)
	return year, month, day, mapDateError(ec)
}

func mapDateError(ec xdate.ErrorCode) ErrorCode {
	switch ec {
	case xdate.ErrValue:
		return ErrValue
	case xdate.ErrNum:
		return ErrNum
	}
	return ErrNone
}
