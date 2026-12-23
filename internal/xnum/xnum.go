// Package xnum holds Excel's 15-significant-digit numeric helpers.
package xnum

import (
	"math"
	"strconv"
)

// Snap rounds x to 15 significant decimal digits. Excel computes with 15-digit
// decimals, so snapping removes binary representation noise (for example
// 2.675*100 evaluating to 267.49999999999997) before decimal rounding.
func Snap(x float64) float64 {
	if x == 0 || math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	f, err := strconv.ParseFloat(strconv.FormatFloat(x, 'g', 15, 64), 64)
	if err != nil {
		return x
	}
	return f
}

// RoundHalfAway rounds x to decimals places, ties away from zero, after
// snapping to 15 significant digits.
func RoundHalfAway(x float64, decimals int) float64 {
	if decimals > 308 {
		return x
	}
	if decimals < -308 {
		return 0
	}
	p := math.Pow(10, float64(decimals))
	return math.Round(Snap(x*p)) / p
}
