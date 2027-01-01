package formula

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

func builtinProper(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	caseLocale := vm.inputLocale.CaseLocale
	var b strings.Builder
	runes := []rune(s)
	for i := 0; i < len(runes); {
		if !unicode.IsLetter(runes[i]) {
			b.WriteRune(runes[i])
			i++
			continue
		}
		j := i + 1
		for j < len(runes) && unicode.IsLetter(runes[j]) {
			j++
		}
		b.WriteString(localeUpper(string(runes[i]), caseLocale))
		if j > i+1 {
			b.WriteString(localeLower(string(runes[i+1:j]), caseLocale))
		}
		i = j
	}
	return vm.strResult(b.String())
}

func builtinRept(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	f, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	n := int(math.Trunc(f))
	if n < 0 {
		return cell.NewError(cell.ErrValue)
	}
	if n == 0 || s == "" {
		return vm.strResult("")
	}
	if utf16Len(s) > 32767/n {
		return cell.NewError(cell.ErrValue)
	}
	return vm.strResult(strings.Repeat(s, n))
}

func builtinExact(vm *VM, args []Value) cell.CellValue {
	a, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	b, errv := vm.textOf(args[1])
	if errv != nil {
		return *errv
	}
	return cell.NewBool(a == b)
}

// ANSI (Windows-1252) characters for codes 0x80..0x9F that differ from Latin-1.
var cp1252Extra = map[int]rune{
	0x80: '€', 0x82: '‚', 0x83: 'ƒ', 0x84: '„', 0x85: '…', 0x86: '†', 0x87: '‡',
	0x88: 'ˆ', 0x89: '‰', 0x8A: 'Š', 0x8B: '‹', 0x8C: 'Œ', 0x8E: 'Ž',
	0x91: '‘', 0x92: '’', 0x93: '“', 0x94: '”', 0x95: '•', 0x96: '–', 0x97: '—',
	0x98: '˜', 0x99: '™', 0x9A: 'š', 0x9B: '›', 0x9C: 'œ', 0x9E: 'ž', 0x9F: 'Ÿ',
}

func builtinChar(vm *VM, args []Value) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	n := int(math.Trunc(f))
	if n < 1 || n > 255 {
		return cell.NewError(cell.ErrValue)
	}
	if r, ok := cp1252Extra[n]; ok {
		return vm.strResult(string(r))
	}
	return vm.strResult(string(rune(n)))
}

func builtinCode(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	for _, r := range s {
		return cell.NewNumber(float64(ansiCode(r)))
	}
	return cell.NewError(cell.ErrValue)
}

func ansiCode(r rune) int {
	for code, mapped := range cp1252Extra {
		if mapped == r {
			return code
		}
	}
	if r <= 0xFF {
		return int(r)
	}
	return int('?') // not representable in the ANSI code page
}

func builtinTextJoin(vm *VM, args []Value) cell.CellValue {
	sep, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	ignoreEmpty, ec := cell.ToBool(vm.scalar(args[1]), vm.resolve)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}

	parts := make([]string, 0, len(args))
	var errVal *cell.CellValue
	add := func(c cell.CellValue) {
		if errVal != nil {
			return
		}
		if c.Type == cell.TypeError {
			e := c
			errVal = &e
			return
		}
		s, ec := cell.ToString(c, vm.resolve)
		if ec != cell.ErrNone {
			e := cell.NewError(ec)
			errVal = &e
			return
		}
		if ignoreEmpty && s == "" {
			return
		}
		parts = append(parts, s)
	}
	for _, arg := range args[2:] {
		if arg.Ref != nil || vm.isArrayValue(arg.Val) {
			vm.eachCell(arg, add)
		} else {
			add(arg.Val)
		}
		if errVal != nil {
			return *errVal
		}
	}
	return vm.strResult(strings.Join(parts, sep))
}

func builtinSubstitute(vm *VM, args []Value) cell.CellValue {
	text, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	old, errv := vm.textOf(args[1])
	if errv != nil {
		return *errv
	}
	neu, errv := vm.textOf(args[2])
	if errv != nil {
		return *errv
	}
	if old == "" {
		return vm.strResult(text)
	}
	if len(args) < 4 {
		return vm.strResult(strings.ReplaceAll(text, old, neu))
	}
	f, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	n := int(math.Trunc(f))
	if n < 1 {
		return cell.NewError(cell.ErrValue)
	}
	return vm.strResult(replaceNth(text, old, neu, n))
}

func replaceNth(s, old, neu string, n int) string {
	offset := 0
	for i := 0; i < n; i++ {
		k := strings.Index(s[offset:], old)
		if k < 0 {
			return s
		}
		if i == n-1 {
			idx := offset + k
			return s[:idx] + neu + s[idx+len(old):]
		}
		offset += k + len(old)
	}
	return s
}

func builtinSearch(vm *VM, args []Value) cell.CellValue {
	needle, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	hay, errv := vm.textOf(args[1])
	if errv != nil {
		return *errv
	}
	start := 1
	if len(args) >= 3 {
		f, errv := vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		start = int(math.Trunc(f))
	}
	hr := []rune(hay)
	unitPos := make([]int, len(hr)+1)
	for i, r := range hr {
		unitPos[i+1] = unitPos[i] + utf16RuneLen(r)
	}
	totalUnits := unitPos[len(hr)]
	if start < 1 || start > totalUnits {
		if start == 1 && totalUnits == 0 && needle == "" {
			return cell.NewNumber(1)
		}
		return cell.NewError(cell.ErrValue)
	}
	from := 0
	for from < len(hr) && unitPos[from] < start-1 {
		from++
	}
	for i := from; i <= len(hr); i++ {
		if wildcardPrefix(needle, string(hr[i:])) {
			return cell.NewNumber(float64(unitPos[i] + 1))
		}
	}
	return cell.NewError(cell.ErrValue)
}

func utf16RuneLen(r rune) int {
	if r > 0xFFFF {
		return 2
	}
	return 1
}

// wildcardPrefix reports whether pattern matches a prefix of s using Excel's
// * / ? / ~ wildcards, case-insensitively.
func wildcardPrefix(pattern, s string) bool {
	type token struct {
		kind byte // '*', '?', or 'c' for a literal
		ch   rune
	}

	p := []rune(strings.ToLower(pattern))
	toks := make([]token, 0, len(p))
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '~':
			if i+1 < len(p) {
				i++
				toks = append(toks, token{kind: 'c', ch: p[i]})
			} else {
				toks = append(toks, token{kind: 'c', ch: '~'})
			}
		case '*':
			toks = append(toks, token{kind: '*'})
		case '?':
			toks = append(toks, token{kind: '?'})
		default:
			toks = append(toks, token{kind: 'c', ch: p[i]})
		}
	}

	str := []rune(strings.ToLower(s))
	cur := make([]bool, len(str)+1)
	cur[0] = true
	for _, tk := range toks {
		next := make([]bool, len(str)+1)
		switch tk.kind {
		case '*':
			reach := false
			for j := 0; j <= len(str); j++ {
				if cur[j] {
					reach = true
				}
				next[j] = reach
			}
		case '?':
			for j := 1; j <= len(str); j++ {
				next[j] = cur[j-1]
			}
		default:
			for j := 1; j <= len(str); j++ {
				next[j] = cur[j-1] && str[j-1] == tk.ch
			}
		}
		cur = next
	}
	for _, ok := range cur {
		if ok {
			return true
		}
	}
	return false
}

func builtinValue(vm *VM, args []Value) cell.CellValue {
	v := vm.scalar(args[0])
	switch v.Type {
	case cell.TypeError:
		return v
	case cell.TypeNumber:
		return v
	case cell.TypeEmpty:
		return cell.NewNumber(0)
	case cell.TypeBool:
		return cell.NewError(cell.ErrValue)
	}
	f, ok := parseValueText(vm.resolve(v.Handle), vm.inputLocale, vm.dateSystem, vm.currentYear())
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	return cell.NewNumber(f)
}

// parseValueText parses the text forms VALUE accepts: decimals with grouping,
// currency symbols and percents, parentheses for negatives, ISO/en-US dates,
// clocks (with optional AM/PM) and date-time combinations.
func parseValueText(s string, loc format.InputLocale, sys cell.DateSystem, currentYear int) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	neg := false
	if len(s) >= 2 && s[0] == '(' && s[len(s)-1] == ')' {
		neg = true
		s = strings.TrimSpace(s[1 : len(s)-1])
	}

	if f, ok := parseDateTimeText(s, loc, sys, currentYear); ok {
		if neg {
			f = -f
		}
		return f, true
	}

	percent := false
	if strings.HasSuffix(s, "%") {
		percent = true
		s = strings.TrimSpace(strings.TrimSuffix(s, "%"))
	}
	if loc.CurrencySymbol != "" {
		s = strings.TrimSpace(strings.TrimPrefix(s, loc.CurrencySymbol))
	}
	s = strings.TrimSpace(strings.TrimLeft(s, "$€£¥"))
	if strings.HasPrefix(s, "-") {
		neg = !neg
		s = strings.TrimSpace(s[1:])
	} else if strings.HasPrefix(s, "+") {
		s = strings.TrimSpace(s[1:])
	}
	s = normalizeNumberText(s, loc)
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	if percent {
		f /= 100
	}
	if neg {
		f = -f
	}
	return f, true
}

func normalizeNumberText(s string, loc format.InputLocale) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == ' ' || r == '\u00A0':
			// grouping or padding
		case loc.Thousands != 0 && r == loc.Thousands:
			// grouping separator
		case loc.Decimal != 0 && r == loc.Decimal:
			b.WriteByte('.')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func atoiOK(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

// builtinReplace implements REPLACE(old_text, start_num, num_chars, new_text)
// using UTF-16 code units, Excel's character unit.
func builtinReplace(vm *VM, args []Value) cell.CellValue {
	text, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	start, errv := vm.intArg(args[1])
	if errv != nil {
		return *errv
	}
	count, errv := vm.intArg(args[2])
	if errv != nil {
		return *errv
	}
	neu, errv := vm.textOf(args[3])
	if errv != nil {
		return *errv
	}
	if start < 1 || count < 0 {
		return cell.NewError(cell.ErrValue)
	}
	u := unitsOf(text)
	nu := unitsOf(neu)
	from := start - 1
	if from > len(u) {
		from = len(u)
	}
	to := from + count
	if to > len(u) {
		to = len(u)
	}
	out := make([]uint16, 0, len(u)-(to-from)+len(nu))
	out = append(out, u[:from]...)
	out = append(out, nu...)
	out = append(out, u[to:]...)
	return vm.strResult(stringOfUnits(out))
}

// builtinNumberValue implements NUMBERVALUE(text, [decimal_separator],
// [group_separator]). Spaces are ignored, group separators are dropped, only
// one decimal separator is allowed, and each trailing percent sign divides by
// 100.
func builtinNumberValue(vm *VM, args []Value) cell.CellValue {
	text, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	loc := vm.inputLocale.WithDefaults()
	decimalSep := string(loc.Decimal)
	groupSep := string(loc.Thousands)
	if len(args) >= 2 {
		if decimalSep, errv = vm.textOf(args[1]); errv != nil {
			return *errv
		}
	}
	if len(args) >= 3 {
		if groupSep, errv = vm.textOf(args[2]); errv != nil {
			return *errv
		}
	}
	if utf16Len(decimalSep) != 1 || utf16Len(groupSep) != 1 || decimalSep == groupSep {
		return cell.NewError(cell.ErrValue)
	}

	s := strings.TrimSpace(text)
	percent := 0
	for strings.HasSuffix(s, "%") {
		percent++
		s = strings.TrimSpace(s[:len(s)-1])
	}
	if s == "" {
		return cell.NewError(cell.ErrValue)
	}

	var b strings.Builder
	decimalSeen := false
	hasDigit := false
	for _, r := range s {
		ch := string(r)
		switch {
		case r == ' ' || r == '\u00A0' || ch == groupSep:
			// Ignored padding and grouping.
		case ch == decimalSep:
			if decimalSeen {
				return cell.NewError(cell.ErrValue)
			}
			decimalSeen = true
			b.WriteByte('.')
		case r >= '0' && r <= '9':
			hasDigit = true
			b.WriteRune(r)
		case (r == '+' || r == '-') && b.Len() == 0:
			b.WriteRune(r)
		default:
			return cell.NewError(cell.ErrValue)
		}
	}
	if !hasDigit {
		return cell.NewError(cell.ErrValue)
	}
	f, err := strconv.ParseFloat(b.String(), 64)
	if err != nil {
		return cell.NewError(cell.ErrValue)
	}
	for i := 0; i < percent; i++ {
		f /= 100
	}
	return cell.NewNumber(f)
}
