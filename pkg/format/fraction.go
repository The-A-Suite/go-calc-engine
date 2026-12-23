package format

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/internal/xnum"
)

// fractionSpec is a parsed fraction format such as "# ?/?", "# ??/??" or "# ?/8".
type fractionSpec struct {
	prefix   string
	intPat   string
	grouping bool
	sep      string
	numPat   string
	denPat   string
	denWidth int
	fixedDen int
	improper bool
	suffix   string
}

// parseFraction recognizes a fraction section. It returns ok=false when the
// section has no unquoted slash, so the caller falls back to numeric parsing.
func parseFraction(sec string) (*fractionSpec, bool, error) {
	runes, lit, err := flattenFormat(sec)
	if err != nil {
		return nil, false, err
	}
	slash := -1
	for i := range runes {
		if !lit[i] && runes[i] == '/' {
			slash = i
			break
		}
	}
	if slash < 0 {
		return nil, false, nil
	}

	// Numerator: placeholder run immediately before the slash.
	numEnd := slash
	numStart := numEnd
	for numStart > 0 && !lit[numStart-1] && isFracPlaceholder(runes[numStart-1]) {
		numStart--
	}
	if numStart == numEnd {
		return nil, false, nil
	}
	fs := &fractionSpec{numPat: string(runes[numStart:numEnd])}

	// Separator spaces and integer part before the numerator.
	k := numStart - 1
	for k >= 0 && lit[k] && runes[k] == ' ' {
		k--
	}
	if k < numStart-1 {
		fs.sep = " "
	} else {
		fs.sep = ""
	}
	intPart := string(runes[:k+1])

	// Denominator: placeholders (variable) or digits (fixed).
	d := slash + 1
	for d < len(runes) && lit[d] && runes[d] == ' ' {
		d++
	}
	denStart := d
	for d < len(runes) && !lit[d] && isFracPlaceholder(runes[d]) {
		d++
	}
	if d > denStart {
		fs.denPat = string(runes[denStart:d])
		fs.denWidth = len(fs.denPat)
	} else {
		fixedStart := d
		for d < len(runes) && !lit[d] && runes[d] >= '0' && runes[d] <= '9' {
			d++
		}
		if d == fixedStart {
			return nil, false, nil
		}
		den, err := strconv.Atoi(string(runes[fixedStart:d]))
		if err != nil || den == 0 {
			return nil, false, fmt.Errorf("format: invalid fraction denominator")
		}
		fs.fixedDen = den
		fs.denWidth = d - fixedStart
	}
	fs.suffix = string(runes[d:])

	fs.prefix, fs.intPat, fs.grouping = splitFractionInt(intPart)
	fs.improper = fs.intPat == ""
	return fs, true, nil
}

func isFracPlaceholder(r rune) bool { return r == '0' || r == '#' || r == '?' }

// isStructuralFormatRune reports whether r participates in the numeric pattern
// rather than being display text; those runes are not marked literal.
func isStructuralFormatRune(r rune) bool {
	if r >= '0' && r <= '9' {
		return true
	}
	switch r {
	case '0', '#', '?', '/', '.', ',', '%':
		return true
	}
	return false
}

// splitFractionInt separates literal prefix from the integer placeholder part,
// treating commas as grouping.
func splitFractionInt(s string) (prefix, intPat string, grouping bool) {
	seenPlaceholder := false
	for _, r := range s {
		switch {
		case r == '0' || r == '#' || r == '?':
			seenPlaceholder = true
			intPat += string(r)
		case r == ',' && seenPlaceholder:
			grouping = true
		case !seenPlaceholder:
			prefix += string(r)
		default:
			prefix += string(r)
		}
	}
	return prefix, intPat, grouping
}

func (fs *fractionSpec) renderSep(v float64, groupSep string) string {
	if fs.improper {
		return fs.renderImproper(v)
	}

	whole := int64(math.Floor(v))
	frac := v - float64(whole)
	var num, den int
	if fs.fixedDen > 0 {
		num, den = int(math.Round(xnum.Snap(frac*float64(fs.fixedDen)))), fs.fixedDen
	} else {
		num, den = approximateFraction(frac, pow10i(len(fs.denPat))-1)
	}
	if num == den && den > 0 {
		whole++
		num = 0
	}

	intText := renderFractionIntSep(fs.intPat, fs.grouping, whole, groupSep)
	if num == 0 {
		if intText == "" {
			intText = "0"
		}
		return fs.prefix + intText + fs.sep + fs.zeroFractionText() + fs.suffix
	}
	fracText := fs.padNum(num) + "/" + fs.padDen(den)
	if intText != "" {
		return fs.prefix + intText + fs.sep + fracText + fs.suffix
	}
	return fs.prefix + fracText + fs.suffix
}

func (fs *fractionSpec) renderImproper(v float64) string {
	var num, den int
	if fs.fixedDen > 0 {
		num, den = int(math.Round(xnum.Snap(v*float64(fs.fixedDen)))), fs.fixedDen
	} else {
		num, den = approximateFraction(v, pow10i(len(fs.denPat))-1)
	}
	if num == 0 {
		return fs.prefix + "0/" + fs.padDen(den) + fs.suffix
	}
	return fs.prefix + fs.padNum(num) + "/" + fs.padDen(den) + fs.suffix
}

// approximateFraction finds p/q with 1 <= q <= maxQ minimizing |x - p/q|.
// Ties prefer the smaller denominator, which yields reduced forms.
func approximateFraction(x float64, maxQ int) (int, int) {
	if maxQ < 1 {
		maxQ = 1
	}
	bestP, bestQ := 0, 1
	bestErr := math.Inf(1)
	for q := 1; q <= maxQ; q++ {
		p := int(math.Round(xnum.Snap(x * float64(q))))
		e := math.Abs(x - float64(p)/float64(q))
		if e < bestErr-1e-12 {
			bestErr, bestP, bestQ = e, p, q
		}
	}
	return bestP, bestQ
}

func (fs *fractionSpec) padNum(v int) string {
	return padFractionValue(v, fs.numPat, len(fs.numPat))
}

func (fs *fractionSpec) padDen(v int) string {
	if fs.fixedDen > 0 {
		return strconv.Itoa(v)
	}
	return padFractionValue(v, fs.denPat, fs.denWidth)
}

func (fs *fractionSpec) zeroFractionText() string {
	if !strings.ContainsRune(fs.numPat, '0') && !strings.ContainsRune(fs.denPat, '0') {
		return strings.Repeat(" ", len(fs.numPat)) + " " + strings.Repeat(" ", fs.denWidth)
	}
	num := padFractionValue(0, fs.numPat, len(fs.numPat))
	den := padFractionValue(0, fs.denPat, fs.denWidth)
	return num + "/" + den
}

func padFractionValue(v int, pat string, width int) string {
	s := strconv.Itoa(v)
	if len(s) >= width {
		return s
	}
	if strings.ContainsRune(pat, '0') {
		return strings.Repeat("0", width-len(s)) + s
	}
	return strings.Repeat(" ", width-len(s)) + s
}

func renderFractionIntSep(pat string, grouping bool, whole int64, groupSep string) string {
	if pat == "" {
		return ""
	}
	digits := strconv.FormatInt(whole, 10)
	if digits == "0" && !strings.ContainsRune(pat, '0') {
		return ""
	}
	if required := strings.Count(pat, "0"); len(digits) < required {
		digits = strings.Repeat("0", required-len(digits)) + digits
	}
	if grouping {
		digits = groupThousandsSep(digits, groupSep)
	}
	return digits
}

func pow10i(n int) int {
	p := 1
	for range n {
		p *= 10
	}
	return p
}

// flattenFormat expands quotes, escapes, fill/skip tokens and bracket symbols
// into plain runes, marking quoted/escaped/bracket output as literal so
// structural characters (such as '/') can be distinguished from text.
func flattenFormat(s string) (runes []rune, literal []bool, err error) {
	r := []rune(s)
	add := func(rs []rune, isLit bool) {
		for _, c := range rs {
			runes = append(runes, c)
			literal = append(literal, isLit)
		}
	}
	for i := 0; i < len(r); i++ {
		switch c := r[i]; c {
		case '"':
			i++
			start := i
			for i < len(r) && r[i] != '"' {
				i++
			}
			if i >= len(r) {
				return nil, nil, fmt.Errorf("format: unterminated quoted literal")
			}
			add(r[start:i], true)
		case '\\':
			if i+1 >= len(r) {
				return nil, nil, fmt.Errorf("format: dangling escape")
			}
			i++
			add([]rune{r[i]}, true)
		case '_', '*':
			if i+1 < len(r) {
				i++
			}
			add([]rune{' '}, true)
		case '[':
			j := i + 1
			var b strings.Builder
			for j < len(r) && r[j] != ']' {
				b.WriteRune(r[j])
				j++
			}
			if j >= len(r) {
				return nil, nil, fmt.Errorf("format: unterminated bracket token")
			}
			content := b.String()
			switch {
			case isColorToken(content):
			case strings.HasPrefix(content, "$"):
				sym := content[1:]
				if k := strings.IndexByte(sym, '-'); k >= 0 {
					sym = sym[:k]
				}
				add([]rune(sym), true)
			default:
				if _, ok, _ := parseCondition(content); ok {
					// conditions are handled during section selection
				} else {
					return nil, nil, fmt.Errorf("format: unsupported bracket token %q", content)
				}
			}
			i = j
		default:
			runes = append(runes, c)
			literal = append(literal, !isStructuralFormatRune(c))
		}
	}
	return runes, literal, nil
}
