package ods

import (
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// openFormulaToExcel converts an ODF table:formula value (OpenFormula syntax
// such as "of:=SUM([.A1:.A3])") into canonical en-US Excel formula text
// without the leading '='.
func openFormulaToExcel(src string) (string, error) {
	s := strings.TrimSpace(src)
	// Strip the formula namespace prefix (of:, oooc:, msoxl:, ...).
	if i := strings.IndexByte(s, ':'); i > 0 {
		switch strings.ToLower(strings.TrimSpace(s[:i])) {
		case "of", "oooc", "msoxl", "ods":
			s = s[i+1:]
		}
	}
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "=")

	var b strings.Builder
	arrayDepth := 0
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '"':
			end, ok := scanQuoted(s, i, '"')
			if !ok {
				return "", fmt.Errorf("ods: unterminated string in formula")
			}
			b.WriteString(s[i:end])
			i = end
		case c == '[':
			end, content, ok := scanBracket(s, i)
			if !ok {
				return "", fmt.Errorf("ods: unterminated reference in formula")
			}
			ref, err := odsReferenceToExcel(content)
			if err != nil {
				return "", err
			}
			b.WriteString(ref)
			i = end
		case c == '{':
			arrayDepth++
			b.WriteByte(c)
			i++
		case c == '}':
			if arrayDepth > 0 {
				arrayDepth--
			}
			b.WriteByte(c)
			i++
		case c == ';':
			b.WriteByte(',')
			i++
		case c == '|':
			if arrayDepth > 0 {
				b.WriteByte(';')
			} else {
				b.WriteByte('|')
			}
			i++
		case isFormulaIdentStart(c):
			j := i + 1
			for j < len(s) && isFormulaIdentPart(s[j]) {
				j++
			}
			ident := s[i:j]
			upper := strings.ToUpper(ident)
			switch {
			case strings.HasPrefix(upper, "COM.MICROSOFT."):
				ident = ident[len("COM.MICROSOFT."):]
			case strings.HasPrefix(upper, "ORG.OPENOFFICE."):
				ident = ident[len("ORG.OPENOFFICE."):]
			}
			b.WriteString(ident)
			i = j
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), nil
}

// excelFormulaToOpenFormula converts canonical Excel formula text into an ODF
// table:formula value ("of:=...").
func excelFormulaToOpenFormula(src string) (string, error) {
	s := strings.TrimSpace(src)
	s = strings.TrimPrefix(s, "=")

	var b strings.Builder
	braceDepth := 0
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '"':
			end, ok := scanQuoted(s, i, '"')
			if !ok {
				return "", fmt.Errorf("ods: unterminated string in formula")
			}
			b.WriteString(s[i:end])
			i = end
		case c == '[':
			if end, book, sheet, ref, ok := parseUnquotedExternalReference(s, i); ok {
				b.WriteString(excelExternalToODS(book, sheet, ref))
				i = end
				continue
			}
			b.WriteByte(c)
			i++
		case c == '\'':
			if end, book, sheet, ref, ok := parseQuotedExternalReference(s, i); ok {
				b.WriteString(excelExternalToODS(book, sheet, ref))
				i = end
				continue
			}
			if end, sheet, sheet2, hasSpan, ref, ok := parseQuotedSheetSpanReference(s, i); ok {
				if hasSpan {
					b.WriteString(excelReferenceToODSSpan(sheet, sheet2, ref))
				} else {
					b.WriteString(excelReferenceToODS(sheet, ref))
				}
				i = end
				continue
			}
			end, ok := scanQuoted(s, i, '\'')
			if !ok {
				b.WriteByte(c)
				i++
				continue
			}
			b.WriteString(s[i:end])
			i = end
		case isFormulaIdentStart(c):
			if end, sheet, sheet2, hasSpan, ref, ok := parseUnquotedSheetSpanReference(s, i); ok {
				if hasSpan {
					b.WriteString(excelReferenceToODSSpan(sheet, sheet2, ref))
				} else {
					b.WriteString(excelReferenceToODS(sheet, ref))
				}
				i = end
				continue
			}
			if end, ref, ok := parseExcelReference(s, i); ok {
				b.WriteString(excelReferenceToODS("", ref))
				i = end
				continue
			}
			j := i + 1
			for j < len(s) && isFormulaIdentPart(s[j]) {
				j++
			}
			b.WriteString(s[i:j])
			i = j
		case c >= '0' && c <= '9':
			if end, ref, ok := parseExcelReference(s, i); ok {
				b.WriteString(excelReferenceToODS("", ref))
				i = end
				continue
			}
			b.WriteByte(c)
			i++
		case c == ',':
			b.WriteByte(';')
			i++
		case c == ';':
			if braceDepth > 0 {
				b.WriteByte('|')
			} else {
				b.WriteByte(';')
			}
			i++
		case c == '{':
			braceDepth++
			b.WriteByte(c)
			i++
		case c == '}':
			if braceDepth > 0 {
				braceDepth--
			}
			b.WriteByte(c)
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
	return "of:=" + b.String(), nil
}

func isFormulaIdentStart(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_' || c == '$'
}

func isFormulaIdentPart(c byte) bool {
	return isFormulaIdentStart(c) || (c >= '0' && c <= '9') || c == '.'
}

// scanQuoted scans a quoted segment starting at i. The quote character is
// escaped by doubling it.
func scanQuoted(s string, i int, quote byte) (int, bool) {
	j := i + 1
	for j < len(s) {
		if s[j] == quote {
			if j+1 < len(s) && s[j+1] == quote {
				j += 2
				continue
			}
			return j + 1, true
		}
		j++
	}
	return len(s), false
}

// scanBracket scans an ODS reference segment "[...]" starting at i.
func scanBracket(s string, i int) (int, string, bool) {
	j := i + 1
	for j < len(s) {
		switch s[j] {
		case '\'':
			end, ok := scanQuoted(s, j, '\'')
			if !ok {
				return 0, "", false
			}
			j = end
		case ']':
			return j + 1, s[i+1 : j], true
		default:
			j++
		}
	}
	return 0, "", false
}

// odsReferenceToExcel converts the content of an ODS reference bracket, such
// as ".A1:.B2", "$Sheet2.$A$1", "['file:///Book.ods'#$Sheet.A1]", or a 3-D
// span "$Sheet2.A1:$Sheet3.B1", into Excel A1 notation.
func odsReferenceToExcel(content string) (string, error) {
	content = strings.TrimSpace(content)
	if hash := indexOutsideQuotes(content, '#'); hash >= 0 {
		bookPart := strings.TrimSpace(content[:hash])
		rest := strings.TrimSpace(content[hash+1:])
		book := parseODSExternalBook(bookPart)
		if book == "" || rest == "" {
			return "", fmt.Errorf("ods: invalid reference [%s]", content)
		}
		parts := splitOutsideQuotes(rest, ':')
		switch len(parts) {
		case 1:
			ep, err := parseODSEndpoint(parts[0])
			if err != nil {
				return "", err
			}
			return formatExcelExternalRef(book, ep.sheet, ep.ref), nil
		case 2:
			a, err := parseODSEndpoint(parts[0])
			if err != nil {
				return "", err
			}
			b, err := parseODSEndpoint(parts[1])
			if err != nil {
				return "", err
			}
			sheet := a.sheet
			if b.sheet != "" && sheet != "" && !strings.EqualFold(sheet, b.sheet) {
				return "", fmt.Errorf("ods: external range spans sheets %q and %q", sheet, b.sheet)
			}
			if sheet == "" {
				sheet = b.sheet
			}
			return formatExcelExternalRef(book, sheet, a.ref+":"+b.ref), nil
		default:
			return "", fmt.Errorf("ods: invalid reference [%s]", content)
		}
	}
	parts := splitOutsideQuotes(content, ':')
	switch len(parts) {
	case 1:
		ep, err := parseODSEndpoint(parts[0])
		if err != nil {
			return "", err
		}
		return formatExcelRef(ep.sheet, ep.ref), nil
	case 2:
		a, err := parseODSEndpoint(parts[0])
		if err != nil {
			return "", err
		}
		b, err := parseODSEndpoint(parts[1])
		if err != nil {
			return "", err
		}
		if a.sheet != "" && b.sheet != "" && !strings.EqualFold(a.sheet, b.sheet) {
			ref := a.ref
			if !strings.EqualFold(a.ref, b.ref) {
				ref = a.ref + ":" + b.ref
			}
			return formatExcelSheetSpanRef(a.sheet, b.sheet, ref), nil
		}
		sheet := a.sheet
		if sheet == "" {
			sheet = b.sheet
		}
		return formatExcelRef(sheet, a.ref+":"+b.ref), nil
	default:
		return "", fmt.Errorf("ods: invalid reference [%s]", content)
	}
}

func indexOutsideQuotes(s string, target byte) int {
	inQuote := false
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			if inQuote {
				if i+1 < len(s) && s[i+1] == '\'' {
					i++
					continue
				}
				inQuote = false
			} else {
				inQuote = true
			}
			continue
		}
		if !inQuote && s[i] == target {
			return i
		}
	}
	return -1
}

// parseODSExternalBook extracts the workbook file name from an OpenFormula
// external-reference target such as 'file:///tmp/Book1.ods'.
func parseODSExternalBook(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSpace(strings.TrimPrefix(s, "$"))
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		s = unquoteSingle(s)
	}
	if s == "" {
		return ""
	}
	decoded := s
	if u, err := url.Parse(s); err == nil && u.Path != "" {
		decoded = u.Path
	}
	if unesc, err := url.PathUnescape(decoded); err == nil {
		decoded = unesc
	}
	base := path.Base(strings.ReplaceAll(decoded, "\\", "/"))
	if base == "." || base == "/" || base == "" {
		base = path.Base(s)
	}
	return base
}

func formatExcelExternalRef(book, sheet, ref string) string {
	book = strings.TrimSpace(book)
	sheet = strings.TrimSpace(sheet)
	if sheet == "" {
		return "[" + book + "]!" + ref
	}
	if excelSheetSimple(sheet) && excelBookSimple(book) {
		return "[" + book + "]" + sheet + "!" + ref
	}
	escSheet := strings.ReplaceAll(sheet, "'", "''")
	escBook := strings.ReplaceAll(book, "'", "''")
	return "'[" + escBook + "]" + escSheet + "'!" + ref
}

func excelBookSimple(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '.' || c == '-') {
			return false
		}
	}
	return true
}

func formatExcelSheetSpanRef(first, second, ref string) string {
	if excelSheetSimple(first) && excelSheetSimple(second) {
		return first + ":" + second + "!" + ref
	}
	esc := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	return "'" + esc(first) + ":" + esc(second) + "'!" + ref
}

type odsEndpoint struct {
	sheet string
	ref   string
}

func parseODSEndpoint(s string) (odsEndpoint, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return odsEndpoint{}, fmt.Errorf("ods: empty reference")
	}
	sheet := ""
	refPart := ""
	if s[0] == '.' {
		refPart = s[1:]
	} else {
		rest := s
		rest = strings.TrimPrefix(rest, "$")
		if rest == "" {
			return odsEndpoint{}, fmt.Errorf("ods: invalid reference %q", s)
		}
		if rest[0] == '\'' {
			end, ok := scanQuoted(rest, 0, '\'')
			if !ok || end >= len(rest) || rest[end] != '.' {
				return odsEndpoint{}, fmt.Errorf("ods: invalid reference %q", s)
			}
			sheet = unquoteSingle(rest[:end])
			refPart = rest[end+1:]
		} else {
			dot := strings.IndexByte(rest, '.')
			if dot < 0 {
				return odsEndpoint{}, fmt.Errorf("ods: invalid reference %q", s)
			}
			sheet = rest[:dot]
			refPart = rest[dot+1:]
		}
	}
	if !validExcelRefText(refPart) {
		return odsEndpoint{}, fmt.Errorf("ods: invalid reference %q", s)
	}
	return odsEndpoint{sheet: sheet, ref: refPart}, nil
}

// validExcelRefText checks cell, whole-column, whole-row, and range forms.
func validExcelRefText(s string) bool {
	if s == "" {
		return false
	}
	if strings.Contains(s, ":") {
		parts := strings.Split(s, ":")
		if len(parts) != 2 {
			return false
		}
		return validExcelEndpoint(parts[0]) && validExcelEndpoint(parts[1])
	}
	return validExcelEndpoint(s)
}

func validExcelEndpoint(s string) bool {
	if s == "" {
		return false
	}
	t := strings.TrimPrefix(s, "$")
	if t == "" {
		return false
	}
	// Cell: letters + optional $ + digits.
	i := 0
	for i < len(t) && isASCIILetter(t[i]) {
		i++
	}
	letters := t[:i]
	if len(letters) >= 1 && len(letters) <= 3 {
		rest := t[i:]
		rest = strings.TrimPrefix(rest, "$")
		if rest == "" {
			// Whole-column endpoint.
			_, ok := cell.ColumnIndex(letters)
			return ok
		}
		if !allDigits(rest) {
			return false
		}
		if _, ok := cell.ColumnIndex(letters); !ok {
			return false
		}
		row, err := strconv.Atoi(rest)
		return err == nil && row >= 1 && row <= cell.MaxRows
	}
	// Whole-row endpoint: optional $ then digits.
	t = strings.TrimPrefix(s, "$")
	if allDigits(t) && t != "" {
		row, err := strconv.Atoi(t)
		return err == nil && row >= 1 && row <= cell.MaxRows
	}
	return false
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isASCIILetter(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func formatExcelRef(sheet, ref string) string {
	if sheet == "" {
		return ref
	}
	return quoteExcelSheet(sheet) + "!" + ref
}

func quoteExcelSheet(name string) string {
	if excelSheetSimple(name) {
		return name
	}
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

func excelSheetSimple(name string) bool {
	if name == "" || (name[0] >= '0' && name[0] <= '9') {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

// excelReferenceToODSSpan renders an Excel 3-D sheet-span reference
// (Sheet1:Sheet3!A1:B2) as an OpenFormula bracket reference.
func excelReferenceToODSSpan(first, second, ref string) string {
	parts := strings.Split(ref, ":")
	firstPrefix := "$" + quoteODSSheet(first)
	secondPrefix := "$" + quoteODSSheet(second)
	if len(parts) == 1 {
		return "[" + firstPrefix + "." + parts[0] + ":" + secondPrefix + "." + parts[0] + "]"
	}
	return "[" + firstPrefix + "." + parts[0] + ":" + secondPrefix + "." + parts[1] + "]"
}

// excelExternalToODS renders an Excel external workbook reference
// ([Book.xlsx]Sheet!A1:B2) as an OpenFormula bracket reference.
func excelExternalToODS(book, sheet, ref string) string {
	book = strings.TrimSpace(book)
	bookURL := book
	if !strings.Contains(bookURL, "://") {
		bookURL = "file:///" + strings.TrimPrefix(bookURL, "/")
	}
	quoteURL := "'" + strings.ReplaceAll(bookURL, "'", "''") + "'"
	sheetPart := "$" + quoteODSSheet(sheet)
	parts := strings.SplitN(ref, ":", 2)
	if len(parts) == 1 {
		return "[" + quoteURL + "#" + sheetPart + "." + parts[0] + "]"
	}
	return "[" + quoteURL + "#" + sheetPart + "." + parts[0] + ":." + parts[1] + "]"
}

func quoteODSSheet(name string) string {
	simple := name != ""
	if simple {
		c := name[0]
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_') {
			simple = false
		}
	}
	if simple {
		for i := 0; i < len(name); i++ {
			c := name[i]
			if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_') {
				simple = false
				break
			}
		}
	}
	if simple {
		return name
	}
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

func unquoteSingle(s string) string {
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}

// splitOutsideQuotes splits s on sep outside single-quoted sheet names.
func splitOutsideQuotes(s string, sep byte) []string {
	var parts []string
	start := 0
	for i := 0; i < len(s); {
		if s[i] == '\'' {
			end, ok := scanQuoted(s, i, '\'')
			if ok {
				i = end
				continue
			}
		}
		if s[i] == sep {
			parts = append(parts, s[start:i])
			start = i + 1
		}
		i++
	}
	parts = append(parts, s[start:])
	return parts
}

// --- Excel-to-OpenFormula reference scanning ---

type excelRefKind uint8

const (
	excelRefCell excelRefKind = iota
	excelRefColumn
	excelRefRow
)

type excelEndpoint struct {
	end  int
	text string
	kind excelRefKind
}

// parseExcelEndpoint parses one A1 endpoint (cell, column label, or row label).
func parseExcelEndpoint(s string, i int) (excelEndpoint, bool) {
	start := i
	if i < len(s) && s[i] == '$' {
		i++
	}
	if i >= len(s) {
		return excelEndpoint{}, false
	}
	// Try a column label followed by an optional row.
	if isASCIILetter(s[i]) {
		j := i
		for j < len(s) && isASCIILetter(s[j]) {
			j++
		}
		letters := s[i:j]
		if len(letters) <= 3 {
			if _, ok := cell.ColumnIndex(letters); ok {
				k := j
				if k < len(s) && s[k] == '$' {
					k++
				}
				digitsStart := k
				for k < len(s) && s[k] >= '0' && s[k] <= '9' {
					k++
				}
				if k > digitsStart {
					row, err := strconv.Atoi(s[digitsStart:k])
					if err == nil && row >= 1 && row <= cell.MaxRows {
						return excelEndpoint{end: k, text: s[start:k], kind: excelRefCell}, true
					}
					return excelEndpoint{}, false
				}
				return excelEndpoint{end: j, text: s[start:j], kind: excelRefColumn}, true
			}
		}
		return excelEndpoint{}, false
	}
	// Row-only endpoint.
	if s[i] >= '0' && s[i] <= '9' {
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		row, err := strconv.Atoi(s[i:j])
		if err != nil || row < 1 || row > cell.MaxRows {
			return excelEndpoint{}, false
		}
		return excelEndpoint{end: j, text: s[start:j], kind: excelRefRow}, true
	}
	return excelEndpoint{}, false
}

func refBoundaryOK(s string, end int) bool {
	if end < len(s) {
		c := s[end]
		if isASCIILetter(c) || (c >= '0' && c <= '9') || c == '_' || c == '$' || c == '.' {
			return false
		}
	}
	// Reject function-call-like "LOG10(".
	j := end
	for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
		j++
	}
	if j < len(s) && s[j] == '(' {
		return false
	}
	return true
}

// parseExcelReference parses an A1 cell, range, whole-column or whole-row
// reference starting at i.
func parseExcelReference(s string, i int) (int, string, bool) {
	first, ok := parseExcelEndpoint(s, i)
	if !ok || !refBoundaryOK(s, first.end) {
		return 0, "", false
	}
	if first.kind == excelRefColumn || first.kind == excelRefRow {
		if first.end >= len(s) || s[first.end] != ':' {
			return 0, "", false
		}
		second, ok := parseExcelEndpoint(s, first.end+1)
		if !ok || second.kind != first.kind || !refBoundaryOK(s, second.end) {
			return 0, "", false
		}
		return second.end, first.text + ":" + second.text, true
	}
	if first.end < len(s) && s[first.end] == ':' {
		second, ok := parseExcelEndpoint(s, first.end+1)
		if !ok || second.kind != excelRefCell || !refBoundaryOK(s, second.end) {
			return 0, "", false
		}
		return second.end, first.text + ":" + second.text, true
	}
	return first.end, first.text, true
}

func parseUnquotedExternalReference(s string, i int) (end int, book, sheet, ref string, ok bool) {
	if i >= len(s) || s[i] != '[' {
		return 0, "", "", "", false
	}
	closeRel := strings.IndexByte(s[i+1:], ']')
	if closeRel <= 0 {
		return 0, "", "", "", false
	}
	bookEnd := i + 1 + closeRel
	book = s[i+1 : bookEnd]
	j := bookEnd + 1
	sheetStart := j
	for j < len(s) {
		c := s[j]
		if c == '!' {
			break
		}
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '.') {
			return 0, "", "", "", false
		}
		j++
	}
	if j >= len(s) || j == sheetStart {
		return 0, "", "", "", false
	}
	sheet = s[sheetStart:j]
	refEnd, refText, ok := parseExcelReference(s, j+1)
	if !ok {
		return 0, "", "", "", false
	}
	return refEnd, book, sheet, refText, true
}

func parseQuotedExternalReference(s string, i int) (end int, book, sheet, ref string, ok bool) {
	qend, ok := scanQuoted(s, i, '\'')
	if !ok {
		return 0, "", "", "", false
	}
	content := unquoteSingle(s[i:qend])
	open := strings.IndexByte(content, '[')
	if open < 0 {
		return 0, "", "", "", false
	}
	closeRel := strings.IndexByte(content[open+1:], ']')
	if closeRel < 0 {
		return 0, "", "", "", false
	}
	book = content[open+1 : open+1+closeRel]
	sheet = content[open+1+closeRel+1:]
	if book == "" || sheet == "" {
		return 0, "", "", "", false
	}
	j := qend
	for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
		j++
	}
	if j >= len(s) || s[j] != '!' {
		return 0, "", "", "", false
	}
	refEnd, refText, ok := parseExcelReference(s, j+1)
	if !ok {
		return 0, "", "", "", false
	}
	return refEnd, book, sheet, refText, true
}

func parseQuotedSheetSpanReference(s string, i int) (end int, sheet, sheet2 string, hasSpan bool, ref string, ok bool) {
	qend, ok := scanQuoted(s, i, '\'')
	if !ok {
		return 0, "", "", false, "", false
	}
	first := unquoteSingle(s[i:qend])
	j := qend
	for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
		j++
	}
	if j < len(s) && s[j] == ':' {
		j++
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		var second string
		if j < len(s) && s[j] == '\'' {
			qend2, ok2 := scanQuoted(s, j, '\'')
			if !ok2 {
				return 0, "", "", false, "", false
			}
			second = unquoteSingle(s[j:qend2])
			j = qend2
		} else {
			start := j
			for j < len(s) && (isASCIILetter(s[j]) || (s[j] >= '0' && s[j] <= '9') || s[j] == '_' || s[j] == '.') {
				j++
			}
			if j == start {
				return 0, "", "", false, "", false
			}
			second = s[start:j]
		}
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		if j >= len(s) || s[j] != '!' {
			return 0, "", "", false, "", false
		}
		refEnd, refText, ok2 := parseExcelReference(s, j+1)
		if !ok2 {
			return 0, "", "", false, "", false
		}
		return refEnd, first, second, true, refText, true
	}
	if j >= len(s) || s[j] != '!' {
		return 0, "", "", false, "", false
	}
	if colon := strings.IndexByte(first, ':'); colon > 0 && colon < len(first)-1 {
		refEnd, refText, ok2 := parseExcelReference(s, j+1)
		if !ok2 {
			return 0, "", "", false, "", false
		}
		return refEnd, first[:colon], first[colon+1:], true, refText, true
	}
	refEnd, refText, ok2 := parseExcelReference(s, j+1)
	if !ok2 {
		return 0, "", "", false, "", false
	}
	return refEnd, first, "", false, refText, true
}

func parseUnquotedSheetSpanReference(s string, i int) (end int, sheet, sheet2 string, hasSpan bool, ref string, ok bool) {
	j := i
	if j >= len(s) || !(isASCIILetter(s[j]) || s[j] == '_') {
		return 0, "", "", false, "", false
	}
	j++
	for j < len(s) && (isASCIILetter(s[j]) || (s[j] >= '0' && s[j] <= '9') || s[j] == '_' || s[j] == '.') {
		j++
	}
	first := s[i:j]
	for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
		j++
	}
	if j < len(s) && s[j] == ':' {
		j++
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		var second string
		if j < len(s) && s[j] == '\'' {
			qend, ok2 := scanQuoted(s, j, '\'')
			if !ok2 {
				return 0, "", "", false, "", false
			}
			second = unquoteSingle(s[j:qend])
			j = qend
		} else {
			start := j
			for j < len(s) && (isASCIILetter(s[j]) || (s[j] >= '0' && s[j] <= '9') || s[j] == '_' || s[j] == '.') {
				j++
			}
			if j == start {
				return 0, "", "", false, "", false
			}
			second = s[start:j]
		}
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		if j >= len(s) || s[j] != '!' {
			return 0, "", "", false, "", false
		}
		refEnd, refText, ok2 := parseExcelReference(s, j+1)
		if !ok2 {
			return 0, "", "", false, "", false
		}
		return refEnd, first, second, true, refText, true
	}
	if j >= len(s) || s[j] != '!' {
		return 0, "", "", false, "", false
	}
	refEnd, refText, ok2 := parseExcelReference(s, j+1)
	if !ok2 {
		return 0, "", "", false, "", false
	}
	return refEnd, first, "", false, refText, true
}

// excelReferenceToODS renders an Excel reference as an OpenFormula bracket
// reference. sheet may be empty for the current sheet.
func excelReferenceToODS(sheet, ref string) string {
	parts := strings.Split(ref, ":")
	if sheet == "" {
		if len(parts) == 1 {
			return "[." + parts[0] + "]"
		}
		return "[." + parts[0] + ":." + parts[1] + "]"
	}
	prefix := "$" + quoteODSSheet(sheet)
	if len(parts) == 1 {
		return "[" + prefix + "." + parts[0] + "]"
	}
	return "[" + prefix + "." + parts[0] + ":" + prefix + "." + parts[1] + "]"
}
