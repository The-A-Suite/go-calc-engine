package format

import (
	"math"
	"strings"
)

// RoundToFormat rounds x to the decimal precision displayed by an Excel numeric
// format pattern (accounting for percent scaling and trailing-comma scaling).
// It backs Precision As Displayed. ok is false for General, date/time, text,
// fraction, and scientific patterns, or patterns without fixed decimal
// precision, in which case x is returned unchanged.
func RoundToFormat(x float64, pattern string) (float64, bool) {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x, false
	}
	if pattern == "" || strings.EqualFold(pattern, "General") || IsDatePattern(pattern) {
		return x, false
	}
	sections := splitSections(pattern)
	if len(sections) == 0 || len(sections) > 4 {
		return x, false
	}
	sec, err := selectSection(sections, x)
	if err != nil {
		return x, false
	}
	if _, ok, err := parseFraction(sec); err != nil || ok {
		return x, false
	}
	ns, err := parseSection(sec)
	if err != nil || ns.sci {
		return x, false
	}
	if ns.intPat == "" && ns.fracPat == "" {
		return x, false
	}
	decimals := countPlaceholders(ns.fracPat)
	adj := decimals + 2*ns.percent - 3*ns.scale
	if adj > 300 || adj < -300 {
		return x, false
	}
	factor := math.Pow10(adj)
	if factor == 0 || math.IsInf(factor, 0) {
		return x, false
	}
	rounded := math.Round(x*factor) / factor
	if rounded == 0 {
		rounded = 0
	}
	return rounded, true
}
