package csv

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

type field struct {
	text   string
	quoted bool
}

type record []field

// scanRecords parses text into records with delimiter delim, invoking fn for
// each complete record. When limit > 0 it stops after limit records.
func scanRecords(text string, delim rune, limit int, fn func(rec record) error) error {
	delimStr := string(delim)
	delimLen := len(delimStr)
	i, n := 0, len(text)
	count := 0
	for i < n {
		if limit > 0 && count >= limit {
			return nil
		}
		rec := make(record, 0, 4)
		for {
			f, next := parseField(text, i, delimStr)
			rec = append(rec, f)
			i = next
			if i >= n {
				break
			}
			if strings.HasPrefix(text[i:], delimStr) {
				i += delimLen
				continue
			}
			if text[i] == '\r' {
				i++
				if i < n && text[i] == '\n' {
					i++
				}
			} else if text[i] == '\n' {
				i++
			}
			break
		}
		count++
		if err := fn(rec); err != nil {
			return err
		}
	}
	return nil
}

// parseField parses one field starting at i, returning the field and the byte
// offset where the delimiter, record terminator, or EOF begins.
func parseField(text string, i int, delimStr string) (field, int) {
	n := len(text)
	if i >= n {
		return field{}, n
	}
	if text[i] != '"' {
		start := i
		for i < n {
			c := text[i]
			if c == '\n' || c == '\r' {
				break
			}
			if c == delimStr[0] && strings.HasPrefix(text[i:], delimStr) {
				break
			}
			i++
		}
		return field{text: text[start:i]}, i
	}

	i++
	var b strings.Builder
	for i < n {
		c := text[i]
		if c == '"' {
			if i+1 < n && text[i+1] == '"' {
				b.WriteByte('"')
				i += 2
				continue
			}
			i++
			break
		}
		b.WriteByte(c)
		i++
	}
	// Leniently absorb stray characters between a closing quote and the next
	// delimiter or line break.
	for i < n {
		c := text[i]
		if c == '\n' || c == '\r' {
			break
		}
		if c == delimStr[0] && strings.HasPrefix(text[i:], delimStr) {
			break
		}
		b.WriteByte(c)
		i++
	}
	return field{text: b.String(), quoted: true}, i
}

func readData(data []byte, opts Options, extDelim rune) (*engine.Workbook, error) {
	text, _, err := decodeBytes(data, opts.Encoding)
	if err != nil {
		return nil, err
	}
	delim := opts.Delimiter
	if delim == 0 {
		if extDelim != 0 {
			delim = extDelim
		} else {
			delim = detectDelimiter(text)
			if delim == 0 {
				delim = ','
			}
		}
	}
	if err := validDelimiter(delim); err != nil {
		return nil, err
	}
	dec := opts.DecimalSeparator
	if dec == 0 {
		if delim == ',' {
			dec = '.'
		} else {
			dec = detectDecimalSeparator(text, delim)
		}
	} else {
		if dec != '.' && dec != ',' {
			return nil, fmt.Errorf("csv: invalid decimal separator %q", dec)
		}
		if dec == delim {
			return nil, fmt.Errorf("csv: decimal separator %q matches delimiter", dec)
		}
	}

	wb := engine.NewBlank()
	wb.SetUndoEnabled(false)
	if _, err := wb.AddSheet(sanitizeSheetName(opts.SheetName)); err != nil {
		return nil, err
	}
	row := uint32(0)
	err = scanRecords(text, delim, 0, func(rec record) error {
		if row >= cell.MaxRows {
			return fmt.Errorf("csv: too many rows (max %d)", cell.MaxRows)
		}
		if len(rec) > cell.MaxCols {
			return fmt.Errorf("csv: row %d has %d fields (max %d)", row+1, len(rec), cell.MaxCols)
		}
		for col, f := range rec {
			if f.text == "" && !f.quoted {
				continue
			}
			coord := cell.MakeCoord(0, row, uint32(col))
			v := fieldValue(wb, f, opts.TextOnly, dec)
			if err := wb.SetValue(coord, v); err != nil {
				return fmt.Errorf("csv: row %d column %d: %w", row+1, col+1, err)
			}
		}
		row++
		return nil
	})
	if err != nil {
		return nil, err
	}
	wb.SetUndoEnabled(true)
	return wb, nil
}

func fieldValue(wb *engine.Workbook, f field, textOnly bool, decimal rune) cell.CellValue {
	if textOnly || (f.text == "" && f.quoted) {
		return cell.NewString(wb.Intern(f.text))
	}
	if v, ok := inferValue(f.text, decimal); ok {
		return v
	}
	return cell.NewString(wb.Intern(f.text))
}

func inferValue(text string, decimal rune) (cell.CellValue, bool) {
	t := strings.TrimSpace(text)
	if t == "" {
		return cell.CellValue{}, false
	}
	switch strings.ToUpper(t) {
	case "TRUE":
		return cell.NewBool(true), true
	case "FALSE":
		return cell.NewBool(false), true
	}
	if code, ok := cell.ErrFromLiteral(strings.ToUpper(t)); ok {
		return cell.NewError(code), true
	}
	if n, ok := parseNumber(t, decimal); ok {
		return cell.NewNumber(n), true
	}
	return cell.CellValue{}, false
}

// parseNumber parses a locale-aware numeric literal. decimal selects whether
// ',' or '.' is the decimal mark; the other character is accepted only as a
// valid thousands grouping separator.
func parseNumber(s string, decimal rune) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	sign := ""
	if s[0] == '+' || s[0] == '-' {
		sign = s[:1]
		s = s[1:]
	}
	if s == "" {
		return 0, false
	}
	exp := ""
	if idx := strings.IndexAny(s, "eE"); idx >= 0 {
		exp = s[idx:]
		s = s[:idx]
	}
	if s == "" {
		return 0, false
	}
	var norm string
	var ok bool
	if decimal == ',' {
		norm, ok = normalizeCommaDecimal(s)
	} else {
		norm, ok = normalizeDotDecimal(s)
	}
	if !ok {
		return 0, false
	}
	lit := sign + norm + exp
	if !validDecimalLiteral(lit) {
		return 0, false
	}
	f, err := strconv.ParseFloat(lit, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func normalizeDotDecimal(body string) (string, bool) {
	intPart, fracPart, hasFrac := strings.Cut(body, ".")
	if strings.Contains(fracPart, ".") || strings.Contains(fracPart, ",") {
		return "", false
	}
	if strings.Contains(intPart, ",") {
		if !validGrouping(intPart, ',') {
			return "", false
		}
		intPart = strings.ReplaceAll(intPart, ",", "")
	}
	if hasFrac {
		return intPart + "." + fracPart, true
	}
	return intPart, true
}

func normalizeCommaDecimal(body string) (string, bool) {
	if intPart, fracPart, hasComma := strings.Cut(body, ","); hasComma {
		if strings.Contains(fracPart, ",") || strings.Contains(fracPart, ".") {
			return "", false
		}
		if strings.Contains(intPart, ".") {
			if !validGrouping(intPart, '.') {
				return "", false
			}
			intPart = strings.ReplaceAll(intPart, ".", "")
		}
		return intPart + "." + fracPart, true
	}
	if strings.Contains(body, ".") {
		if validGrouping(body, '.') {
			return strings.ReplaceAll(body, ".", ""), true
		}
		// Tolerate a dot decimal mark such as "1.5" in mixed data.
		return body, true
	}
	return body, true
}

// validGrouping reports whether s is digits split into groups by sep with a
// 1-3 digit leading group and 3-digit following groups.
func validGrouping(s string, sep byte) bool {
	parts := strings.Split(s, string(sep))
	if len(parts) < 2 {
		return false
	}
	for i, p := range parts {
		if p == "" {
			return false
		}
		if i == 0 {
			if len(p) > 3 {
				return false
			}
		} else if len(p) != 3 {
			return false
		}
		for j := 0; j < len(p); j++ {
			if p[j] < '0' || p[j] > '9' {
				return false
			}
		}
	}
	return true
}

func validDecimalLiteral(s string) bool {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		expDigits := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			expDigits++
		}
		if expDigits == 0 {
			return false
		}
	}
	return i == len(s)
}

var delimiterCandidates = []rune{',', ';', '\t', '|'}

var (
	commaDecimalPattern = regexp.MustCompile(`^[+-]?(?:[0-9]+|[0-9]{1,3}(?:\.[0-9]{3})+),[0-9]+(?:[eE][+-]?[0-9]+)?$`)
	dotDecimalPattern   = regexp.MustCompile(`^[+-]?(?:[0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)\.[0-9]+(?:[eE][+-]?[0-9]+)?$`)
)

type detectorScore struct {
	valid       bool
	delim       rune
	consistency float64
	residue     int
	modeCols    int
	pref        int
}

// detectDelimiter picks the candidate delimiter with the most consistent
// column count, breaking ties by fewer foreign delimiter characters inside
// fields and then by column count and candidate order.
func detectDelimiter(text string) rune {
	best := detectorScore{}
	for idx, d := range delimiterCandidates {
		recs := make([]record, 0, 50)
		_ = scanRecords(text, d, 50, func(rec record) error {
			if len(rec) == 1 && rec[0].text == "" && !rec[0].quoted {
				return nil
			}
			recs = append(recs, rec)
			return nil
		})
		if len(recs) == 0 {
			continue
		}
		counts := make(map[int]int, 4)
		for _, rec := range recs {
			counts[len(rec)]++
		}
		modeCols, modeFreq := 0, 0
		for cols, freq := range counts {
			if freq > modeFreq || (freq == modeFreq && cols > modeCols) {
				modeCols, modeFreq = cols, freq
			}
		}
		if modeCols < 2 {
			continue
		}
		sc := detectorScore{
			valid:       true,
			delim:       d,
			consistency: float64(modeFreq) / float64(len(recs)),
			residue:     countResidue(recs, d),
			modeCols:    modeCols,
			pref:        idx,
		}
		if !best.valid || betterDetectorScore(sc, best) {
			best = sc
		}
	}
	if !best.valid {
		return 0
	}
	return best.delim
}

func betterDetectorScore(a, b detectorScore) bool {
	if a.consistency != b.consistency {
		return a.consistency > b.consistency
	}
	if a.residue != b.residue {
		return a.residue < b.residue
	}
	if a.modeCols != b.modeCols {
		return a.modeCols > b.modeCols
	}
	return a.pref < b.pref
}

// countResidue counts candidate delimiter characters appearing unquoted
// inside fields; digit-comma-digit sequences are ignored so a comma decimal
// separator does not penalize a semicolon-delimited file.
func countResidue(recs []record, delim rune) int {
	n := 0
	for _, rec := range recs {
		for _, f := range rec {
			if f.quoted {
				continue
			}
			for _, other := range delimiterCandidates {
				if other == delim {
					continue
				}
				if other == ',' {
					n += countCommaResidue(f.text)
				} else {
					n += strings.Count(f.text, string(other))
				}
			}
		}
	}
	return n
}

func countCommaResidue(s string) int {
	count := 0
	for i := 0; i < len(s); i++ {
		if s[i] != ',' {
			continue
		}
		if i > 0 && i+1 < len(s) && isASCIIDigit(s[i-1]) && isASCIIDigit(s[i+1]) {
			continue
		}
		count++
	}
	return count
}

func isASCIIDigit(c byte) bool { return c >= '0' && c <= '9' }

func detectDecimalSeparator(text string, delim rune) rune {
	if delim == ',' {
		return '.'
	}
	commaMatches, dotMatches := 0, 0
	_ = scanRecords(text, delim, 50, func(rec record) error {
		for _, f := range rec {
			t := strings.TrimSpace(f.text)
			if t == "" {
				continue
			}
			if commaDecimalPattern.MatchString(t) {
				commaMatches++
			} else if dotDecimalPattern.MatchString(t) {
				dotMatches++
			}
		}
		return nil
	})
	if commaMatches > dotMatches {
		return ','
	}
	return '.'
}
