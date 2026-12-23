package format

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/internal/xnum"
)

// numSection is one parsed section of an Excel number format.
type numSection struct {
	prefix   string
	intPat   string
	fracPat  string
	suffix   string
	grouping bool
	scale    int // trailing commas: divide by 1000 each
	percent  int
	seenDot  bool

	sci           bool
	sciAlwaysSign bool
	sciDigits     int

	fillChar     rune
	fillInPrefix bool
}

// Number renders x with an Excel number format pattern: up to four sections
// (positive;negative;zero;text), conditions (`[>=1000]`), literals/escapes,
// colors, currency symbols, fixed decimals, grouping, trailing-comma scaling,
// percent, scientific notation, fractions and fill/skip placeholders. Date/time
// patterns delegate to Date.
func Number(x float64, pattern string) (string, error) {
	return formatNumber(x, pattern, 0)
}

// NumberWidth is Number with width-aware `*c` fill: pad characters are repeated
// between the prefix and the number until the output reaches width runes.
func NumberWidth(x float64, pattern string, width int) (string, error) {
	return formatNumber(x, pattern, width)
}

func formatNumber(x float64, pattern string, width int) (string, error) {
	return formatNumberSep(x, pattern, width, ".", ",")
}

func formatNumberSep(x float64, pattern string, width int, decimalSep, groupSep string) (string, error) {
	if strings.EqualFold(pattern, "General") {
		return General(x), nil
	}
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return "#NUM!", nil
	}
	if pattern == "" {
		return "", nil
	}
	if IsDatePattern(pattern) {
		return Date(x, pattern)
	}

	sections := splitSections(pattern)
	if len(sections) > 4 {
		return "", fmt.Errorf("format: %d sections (max 4)", len(sections))
	}
	sec, err := selectSection(sections, x)
	if err != nil {
		return "", err
	}
	negative := x < 0
	autoSign := negative && len(sections) == 1

	if fs, ok, err := parseFraction(sec); err != nil {
		return "", err
	} else if ok {
		v := math.Abs(x)
		out := fs.renderSep(v, groupSep)
		if autoSign && v != 0 {
			out = "-" + out
		}
		return out, nil
	}

	ns, err := parseSection(sec)
	if err != nil {
		return "", err
	}

	v := math.Abs(x)
	for i := 0; i < ns.percent; i++ {
		v *= 100
	}
	for i := 0; i < ns.scale; i++ {
		v /= 1000
	}
	if math.IsInf(v, 0) {
		return "#NUM!", nil
	}

	var body string
	rendersZero := v == 0
	if ns.sci {
		body = ns.renderScientificSep(v, decimalSep, groupSep)
	} else {
		decimals := countPlaceholders(ns.fracPat)
		v = roundHalfAway(v, decimals)
		rendersZero = v == 0
		body = ns.renderBodySep(v, decimals, decimalSep, groupSep)
	}

	sign := ""
	if autoSign && !rendersZero {
		sign = "-"
	}
	prefix, suffix := ns.prefix, ns.suffix
	if width > 0 && ns.fillChar != 0 {
		total := len([]rune(sign + prefix + body + suffix))
		if total < width {
			pad := strings.Repeat(string(ns.fillChar), width-total)
			if ns.fillInPrefix {
				prefix += pad
			} else {
				suffix = pad + suffix
			}
		}
	}
	return sign + prefix + body + suffix, nil
}

// splitSections splits on ';' while respecting quoted literals, bracket tokens
// and backslash escapes.
func splitSections(p string) []string {
	var out []string
	var b strings.Builder
	inQuote, inBracket, escaped := false, false, false
	for _, r := range p {
		if escaped {
			b.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && !inQuote {
			escaped = true
			b.WriteRune(r)
			continue
		}
		switch r {
		case '"':
			inQuote = !inQuote
			b.WriteRune(r)
		case '[':
			if !inQuote {
				inBracket = true
			}
			b.WriteRune(r)
		case ']':
			if !inQuote {
				inBracket = false
			}
			b.WriteRune(r)
		case ';':
			if inQuote || inBracket {
				b.WriteRune(r)
			} else {
				out = append(out, b.String())
				b.Reset()
			}
		default:
			b.WriteRune(r)
		}
	}
	return append(out, b.String())
}

// splitScientific separates a mantissa from an E+/E- exponent part.
func splitScientific(s string) (mantissa, exponent string, ok bool) {
	r := []rune(s)
	inQuote, inBracket, escaped := false, false, false
	for i := 0; i < len(r); i++ {
		c := r[i]
		if escaped {
			escaped = false
			continue
		}
		if inQuote {
			if c == '"' {
				inQuote = false
			}
			continue
		}
		switch c {
		case '"':
			inQuote = true
		case '[':
			inBracket = true
		case ']':
			inBracket = false
		case '\\':
			escaped = true
		case 'E', 'e':
			if !inBracket && i+1 < len(r) && (r[i+1] == '+' || r[i+1] == '-') {
				return string(r[:i]), string(r[i:]), true
			}
		}
	}
	return s, "", false
}

func parseSection(s string) (numSection, error) {
	var ns numSection

	mant, expPart, sci := splitScientific(s)
	expSuffix := ""
	if sci {
		ns.sci = true
		r := []rune(expPart)
		if len(r) < 3 {
			return ns, fmt.Errorf("format: invalid scientific exponent")
		}
		ns.sciAlwaysSign = r[1] == '+'
		j := 2
		for j < len(r) && r[j] == '0' {
			j++
		}
		if j == 2 {
			return ns, fmt.Errorf("format: scientific exponent needs digits")
		}
		ns.sciDigits = j - 2
		expSuffix = string(r[j:])
	}
	if err := ns.parseMantissa(mant); err != nil {
		return ns, err
	}
	ns.suffix += expSuffix
	return ns, nil
}

func (ns *numSection) parseMantissa(s string) error {
	const (
		phasePrefix = iota
		phaseInt
		phaseFrac
		phaseSuffix
	)
	phase := phasePrefix
	r := []rune(s)

	literal := func(t string) {
		if phase == phasePrefix {
			ns.prefix += t
		} else {
			ns.suffix += t
		}
	}

	for i := 0; i < len(r); i++ {
		switch c := r[i]; c {
		case '"':
			var b strings.Builder
			i++
			for i < len(r) && r[i] != '"' {
				b.WriteRune(r[i])
				i++
			}
			if i >= len(r) {
				return fmt.Errorf("format: unterminated quoted literal")
			}
			literal(b.String())
		case '\\':
			if i+1 >= len(r) {
				return fmt.Errorf("format: dangling escape")
			}
			i++
			literal(string(r[i]))
		case '_':
			if i+1 < len(r) {
				i++
			}
			literal(" ")
		case '*':
			if i+1 < len(r) {
				if ns.fillChar == 0 {
					ns.fillChar = r[i+1]
					ns.fillInPrefix = phase == phasePrefix
				}
				i++
			}
			literal(" ")
			if phase == phaseInt || phase == phaseFrac {
				phase = phaseSuffix
			}
		case '[':
			var b strings.Builder
			i++
			for i < len(r) && r[i] != ']' {
				b.WriteRune(r[i])
				i++
			}
			if i >= len(r) {
				return fmt.Errorf("format: unterminated bracket token")
			}
			content := b.String()
			switch {
			case isColorToken(content):
			case strings.HasPrefix(content, "$"):
				sym := content[1:]
				if k := strings.IndexByte(sym, '-'); k >= 0 {
					sym = sym[:k]
				}
				literal(sym)
			default:
				if _, ok, _ := parseCondition(content); !ok {
					return fmt.Errorf("format: unsupported bracket token %q", content)
				}
			}
		case '0', '#', '?':
			switch phase {
			case phasePrefix:
				phase = phaseInt
				ns.intPat += string(c)
			case phaseInt:
				ns.intPat += string(c)
			case phaseFrac:
				ns.fracPat += string(c)
			default:
				literal(string(c))
			}
		case '.':
			if phase == phasePrefix || phase == phaseInt {
				phase = phaseFrac
				ns.seenDot = true
			} else {
				literal(".")
				phase = phaseSuffix
			}
		case ',':
			if phase == phaseInt || phase == phaseFrac {
				if i+1 < len(r) && isFracPlaceholder(r[i+1]) {
					ns.grouping = true
				} else {
					ns.scale++
				}
			} else {
				literal(",")
			}
		case '%':
			ns.percent++
			literal("%")
			if phase == phaseInt || phase == phaseFrac {
				phase = phaseSuffix
			}
		default:
			literal(string(c))
			if phase == phaseInt || phase == phaseFrac {
				phase = phaseSuffix
			}
		}
	}
	return nil
}

func isColorToken(s string) bool {
	switch strings.ToLower(s) {
	case "black", "blue", "cyan", "green", "magenta", "red", "white", "yellow":
		return true
	}
	if len(s) > 5 && strings.EqualFold(s[:5], "color") {
		_, err := strconv.Atoi(s[5:])
		return err == nil
	}
	return false
}

func countPlaceholders(pat string) int {
	n := 0
	for i := 0; i < len(pat); i++ {
		if pat[i] == '0' || pat[i] == '#' || pat[i] == '?' {
			n++
		}
	}
	return n
}

func roundHalfAway(v float64, decimals int) float64 {
	return xnum.RoundHalfAway(v, decimals)
}

func (s numSection) renderBodySep(v float64, decimals int, decimalSep, groupSep string) string {
	if decimalSep == "" {
		decimalSep = "."
	}
	if groupSep == "" {
		groupSep = ","
	}
	formatted := strconv.FormatFloat(v, 'f', decimals, 64)
	intDigits, fracDigits := formatted, ""
	if dot := strings.IndexByte(formatted, '.'); dot >= 0 {
		intDigits, fracDigits = formatted[:dot], formatted[dot+1:]
	}

	// '#' alone means an all-optional integer part: zero renders as nothing.
	if intDigits == "0" && !strings.ContainsRune(s.intPat, '0') {
		intDigits = ""
	}
	if required := strings.Count(s.intPat, "0"); len(intDigits) < required {
		intDigits = strings.Repeat("0", required-len(intDigits)) + intDigits
	}
	if s.grouping {
		intDigits = groupThousandsSep(intDigits, groupSep)
	}

	var b strings.Builder
	b.WriteString(intDigits)
	if s.seenDot {
		b.WriteString(decimalSep)
	}
	b.WriteString(renderFractionDigits(s.fracPat, fracDigits))
	return b.String()
}

func (s numSection) renderScientificSep(v float64, decimalSep, groupSep string) string {
	decimals := countPlaceholders(s.fracPat)
	intDigits := len(s.intPat)
	if intDigits < 1 {
		intDigits = 1
	}

	exp := 0
	mant := v
	if v != 0 {
		exp = decimalExponent(v)
		if intDigits > 1 {
			exp = floorDivInt(exp, intDigits) * intDigits
		}
		mant = roundHalfAway(v/math.Pow(10, float64(exp)), decimals)
		if limit := math.Pow(10, float64(intDigits)); mant >= limit {
			exp += intDigits
			mant /= limit
		}
	}
	body := s.renderBodySep(mant, decimals, decimalSep, groupSep)

	sign := ""
	if exp < 0 {
		sign = "-"
	} else if s.sciAlwaysSign {
		sign = "+"
	}
	absExp := exp
	if absExp < 0 {
		absExp = -absExp
	}
	digits := s.sciDigits
	if digits < 1 {
		digits = 2
	}
	return body + "E" + sign + padInt(absExp, digits)
}

func decimalExponent(v float64) int {
	s := strconv.FormatFloat(v, 'e', -1, 64)
	i := strings.IndexByte(s, 'e')
	e, _ := strconv.Atoi(s[i+1:])
	return e
}

func floorDivInt(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// renderFractionDigits drops trailing optional zeros ('#') and renders trailing
// '?' positions as spaces, while keeping all required ('0') digits.
func renderFractionDigits(pat, digits string) string {
	if len(pat) == 0 {
		return ""
	}
	last := -1
	for i := 0; i < len(pat); i++ {
		if pat[i] == '0' || (i < len(digits) && digits[i] != '0') {
			last = i
		}
	}
	var b strings.Builder
	for i := 0; i <= last && i < len(digits); i++ {
		b.WriteByte(digits[i])
	}
	for i := last + 1; i < len(pat); i++ {
		if pat[i] == '?' {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

func groupThousandsSep(s, sep string) string {
	if len(s) <= 3 {
		return s
	}
	if sep == "" {
		sep = ","
	}
	var b strings.Builder
	first := len(s) % 3
	if first > 0 {
		b.WriteString(s[:first])
	}
	for i := first; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteString(sep)
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
