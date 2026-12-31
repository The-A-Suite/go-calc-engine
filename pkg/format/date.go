package format

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/The-A-Suite/go-calc-engine/internal/xdate"
)

// DateSystem selects the date epoch used to interpret a serial.
type DateSystem uint8

const (
	// Date1900 is Excel's default 1900-system epoch.
	Date1900 DateSystem = iota
	// Date1904 starts at serial 0 = 1904-01-01.
	Date1904
)

// Date renders a 1900-system serial with an Excel date/time format pattern.
// Supported tokens: yyyy/yy, m/mm/mmm/mmmm/mmmmm, d/dd/ddd/dddd, h/hh, m/mm
// (minutes when adjacent to an hour or second token), s/ss, fractional seconds
// (.0, .00, ...), AM/PM and A/P, and elapsed [h]/[m]/[s]. Quoted text, escapes
// and colors are handled like Number. Negative or out-of-range serials render
// as "#####", matching Excel's cell display.
func Date(serial float64, pattern string) (string, error) {
	return DateLocaleSystem(serial, pattern, English, Date1900)
}

// DateLocale is Date with localized month/weekday/AM-PM names.
func DateLocale(serial float64, pattern string, loc Locale) (string, error) {
	return DateLocaleSystem(serial, pattern, loc, Date1900)
}

// DateLocaleSystem is DateLocale with an explicit date epoch.
func DateLocaleSystem(serial float64, pattern string, loc Locale, sys DateSystem) (string, error) {
	if strings.EqualFold(pattern, "General") {
		return General(serial), nil
	}
	if math.IsNaN(serial) || math.IsInf(serial, 0) {
		return "#NUM!", nil
	}
	if serial < 0 {
		return "#####", nil
	}

	sections := splitSections(pattern)
	if len(sections) > 4 {
		return "", fmt.Errorf("format: %d sections (max 4)", len(sections))
	}
	sec, err := selectSection(sections, serial)
	if err != nil {
		return "", err
	}
	ctx := resolveDateContext(pattern, loc)
	if ctx.err != nil {
		return "", ctx.err
	}
	toks, err := tokenizeDatePatternCtx(sec, ctx)
	if err != nil {
		return "", err
	}
	return renderDate(toks, serial, ctx, sys)
}

// dateContext carries locale/calendar flags derived from [$locale] tags in a
// date format pattern.
type dateContext struct {
	locale       Locale
	cjk          bool
	era          bool
	calendar     Calendar
	bPrefix      bool
	nativeDigits [10]rune
	err          error
}

func resolveDateContext(pattern string, loc Locale) dateContext {
	ctx := dateContext{locale: loc, cjk: loc.CJK, calendar: loc.Calendar}
	if ctx.calendar == CalendarJapanese {
		ctx.era = true
	}
	if len(pattern) > 2 && (pattern[0] == 'B' || pattern[0] == 'b') {
		next := rune(pattern[2])
		if (pattern[1] == '1' || pattern[1] == '2') &&
			(isDateLetter(next) || next == 'a' || next == 'A' || next == 'g' || next == 'G' || next == 'e' || next == 'E') {
			ctx.bPrefix = true
			if pattern[1] == '2' {
				ctx.calendar = CalendarHijri
			} else {
				ctx.calendar = CalendarGregorian
			}
		}
	}
	r := []rune(pattern)
	for i := 0; i < len(r); i++ {
		switch r[i] {
		case '"':
			i++
			for i < len(r) && r[i] != '"' {
				i++
			}
		case '\\':
			i++
		case '[':
			j := i + 1
			var b strings.Builder
			for j < len(r) && r[j] != ']' {
				b.WriteRune(r[j])
				j++
			}
			if j >= len(r) {
				return ctx
			}
			content := b.String()
			if strings.HasPrefix(content, "$-") {
				applyLocaleTag(&ctx, strings.ToLower(strings.TrimSpace(content[2:])))
			}
			i = j
		}
	}
	return ctx
}

// localeForLCID maps a normalized (lowercase, no leading zeros) LCID to its
// built-in display locale table.
func localeForLCID(code string) (Locale, bool) {
	code = strings.TrimLeft(strings.ToLower(strings.TrimSpace(code)), "0")
	if code == "" {
		return Locale{}, false
	}
	loc, ok := localeByLCID[code]
	return loc, ok
}

var localeByLCID = map[string]Locale{
	"409": English, "809": English, "c09": English, "1009": English,
	"407": German, "807": German, "c07": German,
	"40c": French, "80c": French, "c0c": French,
	"40a": Spanish, "c0a": Spanish,
	"410": Italian,
	"416": Portuguese, "816": Portuguese,
	"413": Dutch,
	"411": Japanese,
	"804": Chinese, "404": ChineseTraditional, "412": Korean,
	"41e": Thai,
	"419": Russian, "422": Ukrainian,
	"415": Polish, "41f": Turkish, "41d": Swedish,
	"414": Norwegian, "814": Norwegian, "406": Danish, "40b": Finnish,
	"405": Czech, "408": Greek, "40d": Hebrew, "401": Arabic,
	"40e": Hungarian, "418": Romanian, "421": Indonesian,
	"42a": Vietnamese, "439": Hindi,
}

func normalizeCalendarCode(code string) (string, bool) {
	c := strings.TrimLeft(code, "0")
	if c == "" {
		c = "0"
	}
	switch c {
	case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "a", "b", "e", "11", "12", "13":
		return c, true
	}
	return c, false
}

// splitExtendedLCID splits an extended [$-xxyyzzzz] locale tag into its
// native-digit prefix, calendar code, and LCID suffix, tolerating omitted
// leading zero groups as Excel writes them.
func splitExtendedLCID(code string) (digits, calendar, lcid string, ok bool) {
	try := func(calStart, calEnd, lcidStart int) (string, string, string, bool) {
		if calEnd > len(code) || lcidStart > len(code) {
			return "", "", "", false
		}
		l := len(code) - lcidStart
		if l != 3 && l != 4 {
			return "", "", "", false
		}
		cal := code[calStart:calEnd]
		lcid := code[lcidStart:]
		if _, ok := normalizeCalendarCode(cal); !ok || !isHexCode(lcid) {
			return "", "", "", false
		}
		digits := ""
		if calStart > 0 {
			digits = code[:calStart]
		}
		return digits, cal, lcid, true
	}
	for _, span := range [][3]int{
		{2, 4, 4}, // xx + two-digit calendar + 3/4-digit LCID
		{0, 2, 2}, // omitted xx + two-digit calendar + 3/4-digit LCID
		{2, 3, 3}, // xx + one-digit calendar + 3/4-digit LCID
		{0, 1, 1}, // omitted xx + one-digit calendar + 4-digit LCID
	} {
		if digits, cal, lcid, ok := try(span[0], span[1], span[2]); ok {
			return digits, cal, lcid, true
		}
	}
	return "", "", "", false
}

var nativeDigitSets = map[string]string{
	"02": "٠١٢٣٤٥٦٧٨٩",
	"03": "۰۱۲۳۴۵۶۷۸۹",
	"04": "०१२३४५६७८९",
	"05": "০১২৩৪৫৬৭৮৯",
	"06": "੦੧੨੩੪੫੬੭੮੯",
	"07": "૦૧૨૩૪૫૬૭૮૯",
	"08": "୦୧୨୩୪୫୬୭୮୯",
	"09": "௦௧௨௩௪௫௬௭௮௯",
	"0a": "౦౧౨౩౪౫౬౭౮౯",
	"0b": "೦೧೨೩೪೫೬೭೮೯",
	"0c": "൦൧൨൩൪൫൬൭൮൯",
	"0d": "๐๑๒๓๔๕๖๗๘๙",
	"0e": "໐໑໒໓໔໕໖໗໘໙",
	"0f": "༠༡༢༣༤༥༦༧༨༩",
	"10": "၀၁၂၃၄၅၆၇၈၉",
	"12": "០១២៣៤៥៦៧៨៩",
}

func nativeDigitSet(code string) ([10]rune, bool) {
	var out [10]rune
	s, ok := nativeDigitSets[code]
	if !ok {
		return out, false
	}
	i := 0
	for _, r := range s {
		if i >= len(out) {
			break
		}
		out[i] = r
		i++
	}
	return out, i == len(out)
}

func applyLocaleTag(ctx *dateContext, code string) {
	simple := code
	if len(code) <= 4 {
		simple = strings.TrimLeft(code, "0")
	}
	switch simple {
	case "f800", "f400":
		return
	case "1010411", "411":
		ctx.era = true
		ctx.cjk = true
		ctx.locale = Japanese
		ctx.calendar = CalendarJapanese
		return
	case "1070000":
		ctx.locale = Hijri
		ctx.calendar = CalendarHijri
		return
	case "41e":
		ctx.locale = Thai
		ctx.calendar = CalendarThai
		return
	case "804":
		ctx.cjk = true
		ctx.locale = Chinese
		return
	case "404":
		ctx.cjk = true
		ctx.locale = ChineseTraditional
		return
	case "412":
		ctx.cjk = true
		ctx.locale = Korean
		return
	}
	if len(code) <= 4 {
		if loc, ok := localeForLCID(simple); ok {
			ctx.locale = loc
		}
		return
	}
	if !isHexCode(code) {
		return
	}
	if code == "1080000" {
		ctx.err = fmt.Errorf("format: unsupported calendar %q", code)
		return
	}
	digits, cal, lcid, ok := splitExtendedLCID(code)
	if !ok {
		ctx.err = fmt.Errorf("format: unsupported calendar %q", code)
		return
	}
	if d, ok := nativeDigitSet(digits); ok {
		ctx.nativeDigits = d
	}
	cal, _ = normalizeCalendarCode(cal)
	loc, hasLoc := localeForLCID(lcid)
	switch cal {
	case "0", "1", "2", "9", "a", "b":
		if hasLoc {
			ctx.locale = loc
		}
	case "3":
		ctx.era = true
		ctx.cjk = true
		ctx.calendar = CalendarJapanese
		if hasLoc {
			ctx.locale = loc
		} else {
			ctx.locale = Japanese
		}
	case "4":
		ctx.cjk = true
		ctx.calendar = CalendarTaiwan
		if hasLoc {
			ctx.locale = loc
		} else {
			ctx.locale = ChineseTraditional
		}
	case "5":
		ctx.cjk = true
		ctx.calendar = CalendarKorean
		if hasLoc {
			ctx.locale = loc
		} else {
			ctx.locale = Korean
		}
	case "6":
		ctx.calendar = CalendarHijri
		if hasLoc {
			ctx.locale = loc
		} else if strings.TrimLeft(lcid, "0") == "" {
			ctx.locale = Hijri
		}
	case "7":
		ctx.calendar = CalendarThai
		if hasLoc {
			ctx.locale = loc
		} else {
			ctx.locale = Thai
		}
	case "8":
		ctx.calendar = CalendarHebrew
		if hasLoc {
			ctx.locale = loc
		} else {
			ctx.locale = Hebrew
		}
	default:
		ctx.err = fmt.Errorf("format: unsupported calendar %q", code)
	}
}

func isHexCode(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

type dtKind uint8

const (
	dtLiteral dtKind = iota
	dtYear
	dtMonth
	dtDay
	dtWeekday
	dtHour
	dtMinute
	dtSecond
	dtFracSecond
	dtAMPM
	dtElapsedHour
	dtElapsedMinute
	dtElapsedSecond
	dtCJKWeekday
	dtEraName
	dtEraYear
)

type dtToken struct {
	kind  dtKind
	count int
	text  string
}

func tokenizeDatePatternCtx(p string, ctx dateContext) ([]dtToken, error) {
	r := []rune(p)
	var toks []dtToken

	addLiteral := func(s string) {
		if s == "" {
			return
		}
		if n := len(toks); n > 0 && toks[n-1].kind == dtLiteral {
			toks[n-1].text += s
			return
		}
		toks = append(toks, dtToken{kind: dtLiteral, text: s})
	}

	start := 0
	if ctx.bPrefix && len(r) >= 2 && (r[0] == 'B' || r[0] == 'b') && (r[1] == '1' || r[1] == '2') {
		start = 2
	}
	for i := start; i < len(r); {
		switch c := r[i]; {
		case c == '"':
			i++
			var b strings.Builder
			for i < len(r) && r[i] != '"' {
				b.WriteRune(r[i])
				i++
			}
			if i >= len(r) {
				return nil, fmt.Errorf("format: unterminated quoted literal")
			}
			i++
			addLiteral(b.String())
		case c == '\\':
			if i+1 >= len(r) {
				return nil, fmt.Errorf("format: dangling escape")
			}
			addLiteral(string(r[i+1]))
			i += 2
		case c == '_' || c == '*':
			if i+1 < len(r) {
				i++
			}
			addLiteral(" ")
			i++
		case c == '[':
			j := i + 1
			var b strings.Builder
			for j < len(r) && r[j] != ']' {
				b.WriteRune(r[j])
				j++
			}
			if j >= len(r) {
				return nil, fmt.Errorf("format: unterminated bracket token")
			}
			content := b.String()
			switch strings.ToLower(content) {
			case "h", "hh":
				toks = append(toks, dtToken{kind: dtElapsedHour, count: len(content)})
			case "m", "mm":
				toks = append(toks, dtToken{kind: dtElapsedMinute, count: len(content)})
			case "s", "ss":
				toks = append(toks, dtToken{kind: dtElapsedSecond, count: len(content)})
			case "$-f800": // system long date
				sub, err := tokenizeDatePatternCtx("dddd, mmmm d, yyyy", ctx)
				if err != nil {
					return nil, err
				}
				toks = append(toks, sub...)
			case "$-f400": // system time
				sub, err := tokenizeDatePatternCtx("h:mm:ss AM/PM", ctx)
				if err != nil {
					return nil, err
				}
				toks = append(toks, sub...)
			default:
				switch {
				case isColorToken(content):
					// no plain-text output
				case strings.HasPrefix(content, "$-"):
					// Locale/calendar tags were resolved by resolveDateContext.
				case strings.HasPrefix(content, "$"):
					sym := content[1:]
					if k := strings.IndexByte(sym, '-'); k >= 0 {
						sym = sym[:k]
					}
					addLiteral(sym)
				default:
					if _, ok, _ := parseCondition(content); !ok {
						return nil, fmt.Errorf("format: unsupported bracket token %q", content)
					}
					// conditions were already consumed by section selection
				}
			}
			i = j + 1
		case c == '.' && i+1 < len(r) && r[i+1] == '0' && lastKind(toks) == dtSecond:
			j := i + 1
			for j < len(r) && r[j] == '0' {
				j++
			}
			addLiteral(".")
			toks = append(toks, dtToken{kind: dtFracSecond, count: j - i - 1})
			i = j
		case matchFold(r, i, "AM/PM"):
			toks = append(toks, dtToken{kind: dtAMPM, count: 5, text: string(r[i : i+5])})
			i += 5
		case matchFold(r, i, "A/P"):
			toks = append(toks, dtToken{kind: dtAMPM, count: 3, text: string(r[i : i+3])})
			i += 3
		case c == 'n' || c == 'N':
			return nil, fmt.Errorf("format: invalid token in %q", p)
		case isDateLetter(c) || c == 'e' || c == 'E' || (ctx.cjk && (c == 'a' || c == 'A')) ||
			(ctx.era && (c == 'g' || c == 'G')):
			start := i
			lower := unicode.ToLower(c)
			for i < len(r) && unicode.ToLower(r[i]) == lower {
				i++
			}
			n := i - start
			switch lower {
			case 'y':
				toks = append(toks, dtToken{kind: dtYear, count: n})
			case 'm':
				toks = append(toks, dtToken{kind: dtMonth, count: n})
			case 'd':
				if n >= 3 {
					toks = append(toks, dtToken{kind: dtWeekday, count: n})
				} else {
					toks = append(toks, dtToken{kind: dtDay, count: n})
				}
			case 'h':
				toks = append(toks, dtToken{kind: dtHour, count: n})
			case 's':
				toks = append(toks, dtToken{kind: dtSecond, count: n})
			case 'a':
				if ctx.cjk && (n == 3 || n == 4) {
					toks = append(toks, dtToken{kind: dtCJKWeekday, count: n})
				} else {
					addLiteral(strings.Repeat("a", n))
				}
			case 'g':
				toks = append(toks, dtToken{kind: dtEraName, count: n})
			case 'e':
				if ctx.era {
					toks = append(toks, dtToken{kind: dtEraYear, count: n})
				} else {
					// Excel's "e" year token always renders the full year.
					toks = append(toks, dtToken{kind: dtYear, count: 4})
				}
			}
		default:
			addLiteral(string(c))
			i++
		}
	}

	// Disambiguate m/mm: minutes when the nearest previous non-literal token is
	// an hour or the nearest next non-literal token is a second; otherwise
	// months. Separators such as ':' or '/' are ignored.
	for idx := range toks {
		if toks[idx].kind != dtMonth {
			continue
		}
		prevHour := prevNonLiteral(toks, idx) == dtHour
		nextSecond := nextNonLiteral(toks, idx) == dtSecond
		if prevHour || nextSecond {
			toks[idx].kind = dtMinute
		}
	}
	return toks, nil
}

func prevNonLiteral(toks []dtToken, idx int) dtKind {
	for i := idx - 1; i >= 0; i-- {
		switch toks[i].kind {
		case dtLiteral:
			continue
		case dtElapsedHour:
			return dtHour
		case dtElapsedSecond:
			return dtSecond
		default:
			return toks[i].kind
		}
	}
	return dtLiteral
}

func nextNonLiteral(toks []dtToken, idx int) dtKind {
	for i := idx + 1; i < len(toks); i++ {
		switch toks[i].kind {
		case dtLiteral:
			continue
		case dtElapsedHour:
			return dtHour
		case dtElapsedSecond:
			return dtSecond
		default:
			return toks[i].kind
		}
	}
	return dtLiteral
}

func lastKind(toks []dtToken) dtKind {
	if len(toks) == 0 {
		return dtLiteral
	}
	return toks[len(toks)-1].kind
}

func matchFold(r []rune, i int, lit string) bool {
	lr := []rune(lit)
	if i+len(lr) > len(r) {
		return false
	}
	for k, c := range lr {
		if unicode.ToLower(r[i+k]) != unicode.ToLower(c) {
			return false
		}
	}
	return true
}

func isDateLetter(c rune) bool {
	switch unicode.ToLower(c) {
	case 'y', 'm', 'd', 'h', 's':
		return true
	}
	return false
}

type dateParts struct {
	y, m, d   int
	weekday   int
	hour      int
	minute    int
	second    int
	fracTicks int64
	fracWidth int
	elapsedH  int64
	elapsedM  int64
	elapsedS  int64
}

func renderDate(toks []dtToken, serial float64, ctx dateContext, sys DateSystem) (string, error) {
	loc := ctx.locale.withDefaults()
	hasTime := false
	hasSecond, hasMinute, hasHour, hasAMPM := false, false, false, false
	fracWidth := 0
	for _, t := range toks {
		switch t.kind {
		case dtFracSecond:
			if t.count > fracWidth {
				fracWidth = t.count
			}
			hasTime, hasSecond = true, true
		case dtSecond, dtElapsedSecond:
			hasTime, hasSecond = true, true
		case dtMinute, dtElapsedMinute:
			hasTime, hasMinute = true, true
		case dtHour, dtElapsedHour:
			hasTime, hasHour = true, true
		case dtAMPM:
			hasTime, hasAMPM = true, true
		}
	}
	if fracWidth > 9 {
		return "", fmt.Errorf("format: more than 9 fractional-second digits")
	}

	var p dateParts
	var dayIdx int64
	if !hasTime {
		dayIdx = int64(math.Floor(serial))
	} else {
		rounded := serial
		switch {
		case fracWidth > 0:
			scale := math.Pow(10, float64(fracWidth))
			rounded = math.Round(serial*86400*scale) / (86400 * scale)
		case hasSecond:
			rounded = math.Round(serial*86400) / 86400
		case hasMinute:
			rounded = math.Round(serial*1440) / 1440
		case hasHour:
			rounded = math.Round(serial*24) / 24
		}

		dayIdx = int64(math.Floor(rounded))
		frac := rounded - float64(dayIdx)
		ticksPerSec := int64(1)
		if fracWidth > 0 {
			ticksPerSec = int64(math.Pow10(fracWidth))
		}
		ticksPerDay := 86400 * ticksPerSec
		ticks := int64(math.Round(frac * float64(ticksPerDay)))
		if ticks >= ticksPerDay {
			dayIdx++
			ticks -= ticksPerDay
		}
		secOfDay := ticks / ticksPerSec
		p.hour = int((secOfDay / 3600) % 24)
		p.minute = int((secOfDay / 60) % 60)
		p.second = int(secOfDay % 60)
		if fracWidth > 0 {
			p.fracTicks = ticks % ticksPerSec
			p.fracWidth = fracWidth
		}
		p.elapsedH = dayIdx*24 + secOfDay/3600
		p.elapsedM = dayIdx*1440 + secOfDay/60
		p.elapsedS = dayIdx*86400 + secOfDay
	}

	xsys := xdate.Sys1900
	if sys == Date1904 {
		xsys = xdate.Sys1904
	}
	y, m, d, ec := xdate.SerialToDateSys(xsys, float64(dayIdx))
	if ec != xdate.ErrNone {
		return "#####", nil
	}
	p.y, p.m, p.d = y, m, d
	p.weekday = weekdayIndexFor(sys, dayIdx)
	switch ctx.calendar {
	case CalendarHijri:
		p.y, p.m, p.d = gregorianToHijri(y, m, d)
	case CalendarThai:
		p.y += thaiBuddhistOffset
	case CalendarTaiwan:
		p.y -= taiwanYearOffset
	case CalendarKorean:
		p.y += koreanYearOffset
	case CalendarHebrew:
		p.y, p.m, p.d = gregorianToHebrew(y, m, d)
	}

	var b strings.Builder
	for _, t := range toks {
		switch t.kind {
		case dtLiteral:
			b.WriteString(t.text)
		case dtYear:
			if t.count <= 2 {
				b.WriteString(padInt(p.y%100, 2))
			} else if ctx.calendar == CalendarTaiwan || ctx.calendar == CalendarKorean {
				b.WriteString(strconv.Itoa(p.y))
			} else {
				b.WriteString(padInt(p.y, 4))
			}
		case dtMonth:
			switch {
			case t.count == 1:
				b.WriteString(strconv.Itoa(p.m))
			case t.count == 2:
				b.WriteString(padInt(p.m, 2))
			default:
				b.WriteString(calendarMonthName(ctx, loc, p, t.count))
			}
		case dtDay:
			switch {
			case t.count == 1:
				b.WriteString(strconv.Itoa(p.d))
			case t.count == 2:
				b.WriteString(padInt(p.d, 2))
			default:
				if t.count >= 4 {
					b.WriteString(loc.Weekdays[p.weekday])
				} else {
					b.WriteString(loc.WeekdaysAbbr[p.weekday])
				}
			}
		case dtWeekday:
			if t.count >= 4 {
				b.WriteString(loc.Weekdays[p.weekday])
			} else {
				b.WriteString(loc.WeekdaysAbbr[p.weekday])
			}
		case dtHour:
			h := p.hour
			if hasAMPM {
				h %= 12
				if h == 0 {
					h = 12
				}
			}
			if t.count >= 2 {
				b.WriteString(padInt(h, 2))
			} else {
				b.WriteString(strconv.Itoa(h))
			}
		case dtMinute:
			if t.count >= 2 {
				b.WriteString(padInt(p.minute, 2))
			} else {
				b.WriteString(strconv.Itoa(p.minute))
			}
		case dtSecond:
			if t.count >= 2 {
				b.WriteString(padInt(p.second, 2))
			} else {
				b.WriteString(strconv.Itoa(p.second))
			}
		case dtFracSecond:
			b.WriteString(fracString(p.fracTicks, p.fracWidth, t.count))
		case dtAMPM:
			am, pm := loc.AM, loc.PM
			if len([]rune(t.text)) == 3 { // A/P
				am, pm = firstRune(am), firstRune(pm)
			}
			label := am
			if p.hour >= 12 {
				label = pm
			}
			if t.text == strings.ToLower(t.text) {
				label = strings.ToLower(label)
			}
			b.WriteString(label)
		case dtCJKWeekday:
			if t.count >= 4 {
				b.WriteString(loc.Weekdays[p.weekday])
			} else {
				b.WriteString(loc.WeekdaysAbbr[p.weekday])
			}
		case dtEraName:
			era, _ := japaneseEra(p.y, p.m, p.d)
			if t.count == 1 {
				b.WriteString(firstRune(era))
			} else {
				b.WriteString(era)
			}
		case dtEraYear:
			_, start := japaneseEra(p.y, p.m, p.d)
			ey := p.y - start + 1
			if t.count >= 2 {
				b.WriteString(padInt(ey, 2))
			} else {
				b.WriteString(strconv.Itoa(ey))
			}
		case dtElapsedHour:
			b.WriteString(padInt64(p.elapsedH, t.count))
		case dtElapsedMinute:
			b.WriteString(padInt64(p.elapsedM, t.count))
		case dtElapsedSecond:
			b.WriteString(padInt64(p.elapsedS, t.count))
		}
	}
	out := b.String()
	if ctx.nativeDigits[0] != 0 {
		var nb strings.Builder
		for _, r := range out {
			if r >= '0' && r <= '9' {
				r = ctx.nativeDigits[r-'0']
			}
			nb.WriteRune(r)
		}
		out = nb.String()
	}
	return out, nil
}

func sameDateNames(a, b Locale) bool {
	return a.Months == b.Months && a.MonthsAbbr == b.MonthsAbbr &&
		a.Weekdays == b.Weekdays && a.WeekdaysAbbr == b.WeekdaysAbbr
}

func calendarMonthName(ctx dateContext, loc Locale, p dateParts, count int) string {
	if ctx.calendar == CalendarHijri && p.m >= 1 && p.m <= 12 {
		switch {
		case sameDateNames(loc, Arabic):
			return arabicHijriMonths[p.m-1]
		case sameDateNames(loc, English):
			if count == 3 {
				return Hijri.MonthsAbbr[p.m-1]
			}
			return Hijri.Months[p.m-1]
		}
	}
	if ctx.calendar == CalendarHijri && p.m >= 1 && p.m <= len(loc.Months) {
		if count == 3 {
			return loc.MonthsAbbr[p.m-1]
		}
		if count == 4 {
			return loc.Months[p.m-1]
		}
		return firstRune(loc.Months[p.m-1])
	}
	if ctx.calendar == CalendarHebrew {
		return hebrewMonthName(p.m, p.y)
	}
	if p.m < 1 || p.m > len(loc.Months) {
		return ""
	}
	switch {
	case count == 3:
		return loc.MonthsAbbr[p.m-1]
	case count == 4:
		return loc.Months[p.m-1]
	default:
		return firstRune(loc.Months[p.m-1])
	}
}

// japaneseEra returns the Japanese era name and first Gregorian year covering
// the given date.
func japaneseEra(y, m, d int) (name string, startYear int) {
	date := y*10000 + m*100 + d
	switch {
	case date >= 20190501:
		return "令和", 2019
	case date >= 19890108:
		return "平成", 1989
	case date >= 19261225:
		return "昭和", 1926
	case date >= 19120730:
		return "大正", 1912
	default:
		return "明治", 1868
	}
}

// weekdayIndexFor maps a day number in sys to Excel's weekday, where serial 1
// (1900-01-01) is Sunday and the phantom day 60 is Wednesday. In the 1904
// system serial 0 (1904-01-01) is Friday, matching the 1462-day offset.
func weekdayIndexFor(sys DateSystem, day int64) int {
	if sys == Date1904 {
		day += xdate.Offset1904
	}
	wd := (day - 1) % 7
	if wd < 0 {
		wd += 7
	}
	return int(wd)
}

func fracString(ticks int64, width, want int) string {
	s := padInt64(ticks, width)
	if want <= len(s) {
		return s[:want]
	}
	return s + strings.Repeat("0", want-len(s))
}

func padInt(v, width int) string {
	s := strconv.Itoa(v)
	for len(s) < width {
		s = "0" + s
	}
	return s
}

func padInt64(v int64, width int) string {
	s := strconv.FormatInt(v, 10)
	for len(s) < width {
		s = "0" + s
	}
	return s
}

func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}
