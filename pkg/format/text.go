package format

import (
	"fmt"
	"strings"
	"unicode"
)

// IsDatePattern reports whether pattern uses date/time tokens (outside quoted
// literals) rather than numeric placeholders, so callers can route a serial to
// Date instead of Number.
func IsDatePattern(pattern string) bool {
	if strings.EqualFold(pattern, "General") {
		return false
	}
	ctx := resolveDateContext(pattern, English)
	if ctx.err != nil {
		// Unsupported calendars route to the date renderer so TEXT() returns
		// #VALUE! rather than mis-formatting as a number.
		return true
	}
	r := []rune(pattern)
	hasPlaceholder := hasNumericPlaceholder(pattern)
	inQuote := false
	for i := 0; i < len(r); i++ {
		c := r[i]
		if inQuote {
			if c == '"' {
				inQuote = false
			}
			continue
		}
		switch c {
		case '"':
			inQuote = true
		case '\\':
			i++
		case '_', '*':
			i++
		case '[':
			j := i + 1
			var b strings.Builder
			for j < len(r) && r[j] != ']' {
				b.WriteRune(r[j])
				j++
			}
			if j >= len(r) {
				return false
			}
			switch strings.ToLower(b.String()) {
			case "h", "hh", "m", "mm", "s", "ss", "$-f800", "$-f400":
				return true
			}
			i = j
		default:
			switch unicode.ToLower(c) {
			case 'y', 'm', 'd', 'h', 's':
				return true
			case 'n':
				// Excel rejects an unquoted "n" run in a format (TEXT gives
				// #VALUE!); route it to the date renderer so the tokenizer
				// reports the error.
				return true
			case 'a':
				if ctx.cjk {
					return true
				}
			case 'g':
				if ctx.era {
					return true
				}
			case 'e':
				// "e"/"eeee" is Excel's alternate year token; scientific
				// formats such as 0.00E+00 carry numeric placeholders and stay
				// on the numeric renderer.
				if ctx.era || !hasPlaceholder {
					return true
				}
			}
		}
	}
	return false
}

// hasNumericPlaceholder reports whether pattern contains a numeric
// placeholder (0, #, ?) outside quoted literals and bracket tokens.
func hasNumericPlaceholder(pattern string) bool {
	r := []rune(pattern)
	inQuote := false
	for i := 0; i < len(r); i++ {
		c := r[i]
		if inQuote {
			if c == '"' {
				inQuote = false
			}
			continue
		}
		switch c {
		case '"':
			inQuote = true
		case '\\', '_', '*':
			i++
		case '[':
			for i < len(r) && r[i] != ']' {
				i++
			}
		case '0', '#', '?':
			return true
		}
	}
	return false
}

// Text renders a text value with the fourth (text) section of a format, where
// '@' is replaced by the value. Formats without a fourth section return the
// value unchanged, matching TEXT()'s plain-string behavior.
func Text(s, pattern string) (string, error) {
	if strings.EqualFold(pattern, "General") {
		return s, nil
	}
	sections := splitSections(pattern)
	if len(sections) < 4 {
		return s, nil
	}
	return renderTextSection(sections[3], s)
}

func renderTextSection(sec, s string) (string, error) {
	r := []rune(sec)
	var b strings.Builder
	for i := 0; i < len(r); i++ {
		switch c := r[i]; c {
		case '@':
			b.WriteString(s)
		case '"':
			i++
			for i < len(r) && r[i] != '"' {
				b.WriteRune(r[i])
				i++
			}
			if i >= len(r) {
				return "", fmt.Errorf("format: unterminated quoted literal")
			}
		case '\\':
			if i+1 >= len(r) {
				return "", fmt.Errorf("format: dangling escape")
			}
			i++
			b.WriteRune(r[i])
		case '_', '*':
			if i+1 < len(r) {
				i++
			}
			b.WriteByte(' ')
		case '[':
			var lit strings.Builder
			i++
			for i < len(r) && r[i] != ']' {
				lit.WriteRune(r[i])
				i++
			}
			if i >= len(r) {
				return "", fmt.Errorf("format: unterminated bracket token")
			}
			content := lit.String()
			switch {
			case isColorToken(content):
			case strings.HasPrefix(content, "$"):
				sym := content[1:]
				if k := strings.IndexByte(sym, '-'); k >= 0 {
					sym = sym[:k]
				}
				b.WriteString(sym)
			default:
				return "", fmt.Errorf("format: unsupported bracket token %q", content)
			}
		default:
			b.WriteRune(c)
		}
	}
	return b.String(), nil
}
