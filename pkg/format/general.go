// Package format renders spreadsheet values with Excel number formats.
package format

import (
	"math"
	"strconv"
	"strings"
)

// generalDigits is the precision Excel's General format keeps.
const generalDigits = 15

// General renders x the way Excel's General format does: at most 15
// significant digits, switching to scientific notation when the decimal
// exponent is below -4 or at least 11. Scientific output keeps 6 significant
// digits with trailing zeros stripped (e.g. 123456789012 -> "1.23457E+11").
// Negative zero renders as "0"; NaN and infinities render as "#NUM!" (they
// cannot be stored in a cell).
func General(x float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return "#NUM!"
	}
	if x == 0 {
		return "0" // also normalizes -0.0
	}

	sign := ""
	if x < 0 {
		sign = "-"
		x = -x
	}

	// Determine the exponent after rounding to 15 significant digits, so a
	// value such as 999999999999 that rounds into the next decade switches to
	// scientific notation correctly.
	rounded, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'e', generalDigits-1, 64), 64)
	_, exp, _ := strings.Cut(strconv.FormatFloat(rounded, 'e', -1, 64), "e")
	e, _ := strconv.Atoi(exp)

	if e < -4 || e >= 11 {
		s := strconv.FormatFloat(x, 'E', 5, 64)
		m, ex, _ := strings.Cut(s, "E")
		return sign + trimFraction(m) + "E" + ex
	}

	decimals := generalDigits - 1 - e
	if decimals < 0 {
		decimals = 0
	}
	return sign + trimFraction(strconv.FormatFloat(rounded, 'f', decimals, 64))
}

// trimFraction removes a trailing decimal point and insignificant zeros.
func trimFraction(s string) string {
	if !strings.ContainsRune(s, '.') {
		return s
	}
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}
