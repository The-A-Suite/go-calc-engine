package formula

import (
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

// parseDateValueText parses DATEVALUE text, accepting localized numeric dates,
// localized month names/weekdays, and optional trailing times.
func parseDateValueText(s string, loc format.InputLocale, sys cell.DateSystem, currentYear int) (float64, bool) {
	s = strings.TrimSpace(s)
	loc = loc.WithDefaults()
	if d, ok := parseDateSerial(s, loc, sys, currentYear); ok {
		return float64(d), true
	}
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == 'T' {
			if d, ok := parseDateSerial(strings.TrimSpace(s[:i]), loc, sys, currentYear); ok {
				return float64(d), true
			}
		}
	}
	return 0, false
}

// parseDateTimeText parses localized date/time text for VALUE and TIMEVALUE.
func parseDateTimeText(s string, loc format.InputLocale, sys cell.DateSystem, currentYear int) (float64, bool) {
	s = strings.TrimSpace(s)
	loc = loc.WithDefaults()
	if i := strings.IndexByte(s, 'T'); i > 0 {
		if d, ok := parseDateSerial(s[:i], loc, sys, currentYear); ok {
			if t, ok := parseClock(strings.TrimSpace(s[i+1:]), loc); ok {
				return float64(d) + t, true
			}
		}
	}
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' {
			if d, ok := parseDateSerial(strings.TrimSpace(s[:i]), loc, sys, currentYear); ok {
				if t, ok := parseClock(strings.TrimSpace(s[i+1:]), loc); ok {
					return float64(d) + t, true
				}
			}
		}
	}
	if strings.Contains(s, ":") {
		return parseClock(s, loc)
	}
	if loc.TimeSep != 0 && loc.TimeSep != ':' && strings.ContainsRune(s, loc.TimeSep) {
		if d, ok := parseDateSerial(s, loc, sys, currentYear); ok {
			return float64(d), true
		}
		return parseClock(s, loc)
	}
	if d, ok := parseDateSerial(s, loc, sys, currentYear); ok {
		return float64(d), true
	}
	if t, ok := parseClock(s, loc); ok {
		return t, true
	}
	return 0, false
}

// parseDateSerial parses a localized date into an Excel date serial.
func parseDateSerial(s string, loc format.InputLocale, sys cell.DateSystem, currentYear int) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	loc = loc.WithDefaults()
	if y, m, d, ok := parseNumericDate(s, loc); ok {
		if !validDateYMD(y, m, d, sys) {
			return 0, false
		}
		return dateSerialFromYMD(y, m, d, sys)
	}
	if y, m, d, ok := parseNamedMonthDate(s, loc, currentYear); ok {
		if !validDateYMD(y, m, d, sys) {
			return 0, false
		}
		return dateSerialFromYMD(y, m, d, sys)
	}
	return 0, false
}

// validDateYMD rejects calendar-invalid text dates (e.g. month 15 from a
// day-first string read under an MDY locale) instead of normalizing overflow
// the way the DATE() function does.
func validDateYMD(y, m, d int, sys cell.DateSystem) bool {
	if m < 1 || m > 12 || d < 1 {
		return false
	}
	if sys == cell.Date1900 && y == 1900 && m == 2 && d == 29 {
		return true
	}
	return d <= daysInMonth(y, m)
}

func dateSerialFromYMD(y, m, d int, sys cell.DateSystem) (int, bool) {
	if sys == cell.Date1900 && y == 1900 && m == 2 && d == 29 {
		return 60, true // phantom leap day can be parsed but not constructed
	}
	serial, ec := cell.DateToSerialSys(sys, y, m, d)
	if ec != cell.ErrNone {
		return 0, false
	}
	return serial, true
}

func parseNumericDate(s string, loc format.InputLocale) (int, int, int, bool) {
	seps := make([]rune, 0, 3)
	addSep := func(r rune) {
		if r == 0 {
			return
		}
		for _, e := range seps {
			if e == r {
				return
			}
		}
		seps = append(seps, r)
	}
	addSep(loc.DateSep)
	addSep('/')
	addSep('-')
	// Locale-specific separators such as '.' only apply when the locale
	// prefers them; '/' and '-' remain universally accepted.
	var parts []string
	for _, sep := range seps {
		if !strings.ContainsRune(s, sep) {
			continue
		}
		p := strings.Split(s, string(sep))
		if len(p) == 3 {
			parts = p
			break
		}
	}
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	parsePart := func(part string) (int, int, bool) {
		p := strings.TrimSpace(part)
		if p == "" {
			return 0, 0, false
		}
		for i := 0; i < len(p); i++ {
			if p[i] < '0' || p[i] > '9' {
				return 0, 0, false
			}
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return 0, 0, false
		}
		return n, len(p), true
	}
	v0, l0, ok := parsePart(parts[0])
	if !ok {
		return 0, 0, 0, false
	}
	v1, l1, ok := parsePart(parts[1])
	if !ok {
		return 0, 0, 0, false
	}
	v2, l2, ok := parsePart(parts[2])
	if !ok {
		return 0, 0, 0, false
	}
	var y, m, d int
	switch {
	case l0 == 4:
		if l1 > 2 || l2 > 2 {
			return 0, 0, 0, false
		}
		y, m, d = v0, v1, v2
	case l2 == 4 || (l0 >= 1 && l0 <= 2 && l2 == 2):
		if l1 > 2 || (l2 != 4 && l2 > 2) {
			return 0, 0, 0, false
		}
		if loc.DateOrder == format.DateOrderYMD {
			return 0, 0, 0, false
		}
		y = expandTwoDigitYear(v2, l2)
		if loc.DateOrder == format.DateOrderDMY {
			d, m = v0, v1
		} else {
			m, d = v0, v1
		}
	default:
		return 0, 0, 0, false
	}
	return y, m, d, true
}

func expandTwoDigitYear(y, digits int) int {
	if digits != 2 && !(digits == 1 && y < 10) {
		return y
	}
	if y < 30 {
		return 2000 + y
	}
	return 1900 + y
}

func parseNamedMonthDate(s string, loc format.InputLocale, currentYear int) (int, int, int, bool) {
	trimmed := stripWeekdayPrefix(separateCompactDateParts(strings.TrimSpace(s)), loc.Locale)
	tokens := strings.FieldsFunc(trimmed, func(r rune) bool {
		return isDateDelimiter(r) || r == '\''
	})
	if len(tokens) < 2 {
		return 0, 0, 0, false
	}
	month := -1
	var nums []string
	for _, tok := range tokens {
		if idx, ok := matchMonthToken(tok, loc.Locale); ok {
			if month >= 0 && month != idx {
				return 0, 0, 0, false
			}
			month = idx
			continue
		}
		if isWeekdayToken(tok, loc.Locale) || isDateConnector(tok) {
			continue
		}
		numTok, ok := stripOrdinalSuffix(tok)
		if !ok || !allDigits(numTok) {
			return 0, 0, 0, false
		}
		nums = append(nums, numTok)
	}
	if month < 0 || len(nums) == 0 || len(nums) > 2 {
		return 0, 0, 0, false
	}
	if len(nums) == 1 {
		// Month plus a single number: Excel reads 0 as year 2000 ("January0"),
		// 1..31 as the day in the current year ("January26"), 2-digit values
		// above 31 and 4-digit values as the year.
		n := nums[0]
		v, ok := atoiOK(n)
		if !ok {
			return 0, 0, 0, false
		}
		year, day := currentYear, 1
		if year <= 0 {
			year = time.Now().Year()
		}
		switch {
		case len(n) >= 4:
			year = v
		case v == 0:
			year = 2000
		case v > 31:
			year = expandTwoDigitYear(v, len(n))
		default:
			day = v
		}
		return year, month + 1, day, true
	}
	var dayStr, yearStr string
	for _, n := range nums {
		switch {
		case len(n) == 4:
			if yearStr != "" {
				return 0, 0, 0, false
			}
			yearStr = n
		case dayStr == "":
			dayStr = n
		case yearStr == "":
			yearStr = n
		default:
			return 0, 0, 0, false
		}
	}
	if dayStr == "" || yearStr == "" || len(yearStr) > 4 {
		return 0, 0, 0, false
	}
	day, ok := atoiOK(dayStr)
	if !ok {
		return 0, 0, 0, false
	}
	year, ok := atoiOK(yearStr)
	if !ok {
		return 0, 0, 0, false
	}
	if len(yearStr) <= 2 {
		year = expandTwoDigitYear(year, len(yearStr))
	}
	return year, month + 1, day, true
}

func isDateDelimiter(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '\u00A0', ',', '/', '-', '.':
		return true
	}
	return false
}

// separateCompactDateParts inserts a space at letter/digit boundaries so
// compact month-year forms Excel accepts ("1-JAN2026", "1JAN2026",
// "JAN2026") tokenize like their delimited equivalents. Ordinal suffixes
// ("1st", "2nd", "3rd", "4th") stay attached to their number.
func separateCompactDateParts(s string) string {
	runes := []rune(s)
	var b strings.Builder
	for i, r := range runes {
		if i > 0 {
			prev := runes[i-1]
			prevDigit := prev >= '0' && prev <= '9'
			curDigit := r >= '0' && r <= '9'
			prevLetter := !prevDigit && (prev >= 'A' && prev <= 'Z' || prev >= 'a' && prev <= 'z')
			curLetter := !curDigit && (r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z')
			if (prevLetter && curDigit) || (prevDigit && curLetter) {
				if prevDigit && curLetter && hasOrdinalSuffix(runes[i:]) {
					b.WriteRune(r)
					continue
				}
				b.WriteByte(' ')
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}

// hasOrdinalSuffix reports whether runes starts with a day ordinal suffix
// (English st/nd/rd/th, French er/e/eme, Spanish/Portuguese º/ª) that must
// stay attached to its number.
func hasOrdinalSuffix(runes []rune) bool {
	if len(runes) == 0 {
		return false
	}
	switch runes[0] {
	case 'º', 'ª':
		return true
	}
	n := 0
	for n < len(runes) {
		r := runes[n]
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			n++
			continue
		}
		break
	}
	if n == 0 {
		return false
	}
	switch strings.ToLower(string(runes[:n])) {
	case "st", "nd", "rd", "th", "er", "e", "eme":
		return true
	}
	return false
}

func stripWeekdayPrefix(s string, loc format.Locale) string {
	if s == "" {
		return s
	}
	candidates := make([]string, 0, 14)
	candidates = append(candidates, loc.Weekdays[:]...)
	candidates = append(candidates, loc.WeekdaysAbbr[:]...)
	sort.SliceStable(candidates, func(i, j int) bool { return len(candidates[i]) > len(candidates[j]) })
	for _, name := range candidates {
		if name == "" || len(name) > len(s) || !strings.EqualFold(s[:len(name)], name) {
			continue
		}
		rest := s[len(name):]
		if rest == "" {
			return ""
		}
		r, _ := utf8.DecodeRuneInString(rest)
		if isDateDelimiter(r) {
			return strings.TrimLeftFunc(rest, isDateDelimiter)
		}
	}
	return s
}

func matchMonthToken(tok string, loc format.Locale) (int, bool) {
	for i := 0; i < len(loc.Months); i++ {
		if dateWordEqual(tok, loc.Months[i]) || dateWordEqual(tok, loc.MonthsAbbr[i]) {
			return i, true
		}
	}
	return 0, false
}

func isWeekdayToken(tok string, loc format.Locale) bool {
	for i := 0; i < len(loc.Weekdays); i++ {
		if dateWordEqual(tok, loc.Weekdays[i]) || dateWordEqual(tok, loc.WeekdaysAbbr[i]) {
			return true
		}
	}
	return false
}

func dateWordEqual(a, b string) bool {
	na, nb := foldDateWord(a), foldDateWord(b)
	return na != "" && na == nb
}

func foldDateWord(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, ".", "")
	return strings.ToLower(s)
}

func isDateConnector(tok string) bool {
	switch foldDateWord(tok) {
	case "de", "del", "of", "the", "den", "der", "le", "la":
		return true
	}
	return false
}

func stripOrdinalSuffix(tok string) (string, bool) {
	i := 0
	for i < len(tok) && tok[i] >= '0' && tok[i] <= '9' {
		i++
	}
	if i == 0 {
		return "", false
	}
	if i == len(tok) {
		return tok, true
	}
	suffix := strings.ToLower(tok[i:])
	switch suffix {
	case "er", "e", "st", "nd", "rd", "th", "º", "ª", "eme":
		return tok[:i], true
	}
	return "", false
}

// parseClock parses localized time text with optional locale AM/PM markers and
// time separator.
func parseClock(s string, loc format.InputLocale) (float64, bool) {
	s = strings.TrimSpace(s)
	loc = loc.WithDefaults()
	amMarkers, pmMarkers := clockMarkers(loc)
	ampm := 0 // 1 = AM, 2 = PM
	if rest, ok := stripClockSuffix(s, amMarkers); ok {
		ampm, s = 1, rest
	} else if rest, ok := stripClockSuffix(s, pmMarkers); ok {
		ampm, s = 2, rest
	} else if rest, ok := stripClockPrefix(s, amMarkers); ok {
		ampm, s = 1, rest
	} else if rest, ok := stripClockPrefix(s, pmMarkers); ok {
		ampm, s = 2, rest
	}
	sep := ':'
	if !strings.Contains(s, ":") && loc.TimeSep != 0 && loc.TimeSep != ':' && strings.ContainsRune(s, loc.TimeSep) {
		sep = loc.TimeSep
	}
	parts := strings.Split(s, string(sep))
	if len(parts) < 2 || len(parts) > 3 {
		if len(parts) == 1 && ampm != 0 {
			h, ok := atoiOK(parts[0])
			if !ok {
				return 0, false
			}
			if ampm == 2 && h < 12 {
				h += 12
			}
			if ampm == 1 && h == 12 {
				h = 0
			}
			if h < 0 || h > 23 {
				return 0, false
			}
			return float64(h*3600) / 86400, true
		}
		return 0, false
	}
	h, ok := atoiOK(parts[0])
	if !ok {
		return 0, false
	}
	m, ok := atoiOK(parts[1])
	if !ok {
		return 0, false
	}
	sec := 0.0
	if len(parts) == 3 {
		secText := strings.TrimSpace(parts[2])
		if loc.Decimal != 0 && loc.Decimal != '.' {
			secText = strings.ReplaceAll(secText, string(loc.Decimal), ".")
		}
		f, err := strconv.ParseFloat(secText, 64)
		if err != nil {
			return 0, false
		}
		sec = f
	}
	if ampm == 2 && h < 12 {
		h += 12
	}
	if ampm == 1 && h == 12 {
		h = 0
	}
	if h < 0 || h > 23 || m < 0 || m > 59 || sec < 0 || sec >= 60 {
		return 0, false
	}
	return (float64(h*3600+m*60) + sec) / 86400, true
}

func clockMarkers(loc format.InputLocale) (am, pm []string) {
	am = sortedClockMarkers([]string{
		loc.Locale.AM, "AM", "A.M.", "A.M", "A. M.", "A. M", "a.m.", "a.m", "a. m.", "a. m",
	})
	pm = sortedClockMarkers([]string{
		loc.Locale.PM, "PM", "P.M.", "P.M", "P. M.", "P. M", "p.m.", "p.m", "p. m.", "p. m",
	})
	return am, pm
}

func sortedClockMarkers(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, m := range in {
		m = strings.TrimSpace(m)
		if m == "" {
			continue
		}
		key := strings.ToLower(m)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

func stripClockSuffix(s string, markers []string) (string, bool) {
	for _, m := range markers {
		if len(s) < len(m) || !strings.EqualFold(s[len(s)-len(m):], m) {
			continue
		}
		rest := strings.TrimSpace(s[:len(s)-len(m)])
		if rest == "" || (rest[0] >= '0' && rest[0] <= '9') {
			return rest, true
		}
	}
	return "", false
}

func stripClockPrefix(s string, markers []string) (string, bool) {
	for _, m := range markers {
		if len(s) < len(m) || !strings.EqualFold(s[:len(m)], m) {
			continue
		}
		rest := strings.TrimSpace(s[len(m):])
		if rest == "" || (rest[0] >= '0' && rest[0] <= '9') {
			return rest, true
		}
	}
	return "", false
}
