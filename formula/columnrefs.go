package formula

import (
	"fmt"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// ExpandColumnRefs rewrites the column-formula reference sugar into canonical
// A1 references relative to the formula cell at (row, col):
//
//	CELL!B    -> B{row+1}       (same row, column B)
//	CELL!A:C  -> A{row+1}:C{row+1}
//	CELL!     -> cell to the left in the same row
//	COL!B     -> B:B            (entire column B)
//	COL!A:C   -> A:C
//	COL!      -> entire column immediately to the left
//
// Tokens inside string literals and quoted sheet names are left untouched.
// If the workbook has a real sheet named CELL or COL, that qualifier is treated
// as a normal sheet reference instead.
func ExpandColumnRefs(src string, sheet uint16, row, col uint32, sheets SheetResolver) (string, error) {
	if !strings.ContainsRune(strings.ToUpper(src), '!') {
		return src, nil
	}
	cellSheet := false
	colSheet := false
	if sheets != nil {
		if _, ok := sheets.SheetID("CELL"); ok {
			cellSheet = true
		}
		if _, ok := sheets.SheetID("COL"); ok {
			colSheet = true
		}
	}
	if cellSheet && colSheet {
		return src, nil
	}
	var b strings.Builder
	b.Grow(len(src))
	for i := 0; i < len(src); {
		c := src[i]
		switch c {
		case '"':
			b.WriteByte(c)
			i++
			for i < len(src) {
				b.WriteByte(src[i])
				if src[i] == '"' {
					if i+1 < len(src) && src[i+1] == '"' {
						b.WriteByte(src[i+1])
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case '\'':
			b.WriteByte(c)
			i++
			for i < len(src) {
				b.WriteByte(src[i])
				if src[i] == '\'' {
					if i+1 < len(src) && src[i+1] == '\'' {
						b.WriteByte(src[i+1])
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case '[':
			// Preserve structured references verbatim.
			depth := 0
			for i < len(src) {
				ch := src[i]
				b.WriteByte(ch)
				i++
				if ch == '\'' && i < len(src) {
					b.WriteByte(src[i])
					i++
					continue
				}
				if ch == '[' {
					depth++
				} else if ch == ']' {
					depth--
					if depth == 0 {
						break
					}
				}
			}
		default:
			if isColumnRefStart(src, i) {
				if kw, end, ok := matchColumnKeyword(src, i); ok {
					skip := kw == "CELL" && cellSheet || kw == "COL" && colSheet
					if !skip {
						expanded, next, err := expandColumnToken(src, kw, end+1, row, col)
						if err != nil {
							return "", err
						}
						if next >= 0 {
							b.WriteString(expanded)
							i = next
							continue
						}
					}
				}
			}
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), nil
}

func isColumnRefStart(src string, i int) bool {
	if i > 0 {
		prev := src[i-1]
		if isIdentPart(prev) || prev == '.' {
			return false
		}
	}
	return true
}

func matchColumnKeyword(src string, i int) (kw string, end int, ok bool) {
	if i+4 < len(src) && strings.EqualFold(src[i:i+4], "CELL") && src[i+4] == '!' {
		return "CELL", i + 4, true
	}
	if i+3 < len(src) && strings.EqualFold(src[i:i+3], "COL") && src[i+3] == '!' {
		return "COL", i + 3, true
	}
	return "", 0, false
}

type columnRefPart struct {
	abs bool
	col uint32
	ok  bool
}

func parseColumnPart(s string, i int) (columnRefPart, int) {
	if i < len(s) && s[i] == '$' {
		abs, next := true, i+1
		part, end := parseColumnLetters(s, next)
		part.abs = abs
		return part, end
	}
	return parseColumnLetters(s, i)
}

func parseColumnLetters(s string, i int) (columnRefPart, int) {
	start := i
	for i < len(s) && ((s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= 'a' && s[i] <= 'z')) {
		i++
	}
	if i == start {
		return columnRefPart{}, i
	}
	col, ok := cell.ColumnIndex(strings.ToUpper(s[start:i]))
	if !ok {
		return columnRefPart{}, i
	}
	return columnRefPart{col: col, ok: true}, i
}

func formatColumnPart(p columnRefPart) string {
	name := cell.ColumnName(p.col)
	if p.abs {
		return "$" + name
	}
	return name
}

func expandColumnToken(src, kw string, i int, row, col uint32) (string, int, error) {
	first, next := parseColumnPart(src, i)
	// Reject malformed forms such as CELL!B2 or CELL!B!A.
	if next < len(src) && (isIdentPart(src[next]) || src[next] == '!') {
		return "", 0, fmt.Errorf("formula: invalid %s! column reference near %q", kw, src[i:min(next+1, len(src))])
	}
	hasRange := false
	second := columnRefPart{}
	if first.ok && next < len(src) && src[next] == ':' {
		second, next = parseColumnPart(src, next+1)
		if !second.ok {
			return "", 0, fmt.Errorf("formula: invalid %s! column range", kw)
		}
		hasRange = true
		if next < len(src) && (isIdentPart(src[next]) || src[next] == '!') {
			return "", 0, fmt.Errorf("formula: invalid %s! column range", kw)
		}
	}
	if !first.ok && !hasRange {
		// Bare CELL! / COL! uses the immediately-left column.
		if i < len(src) && (isIdentPart(src[i]) || src[i] == '$' || src[i] == ':') {
			return "", 0, fmt.Errorf("formula: invalid %s! column reference", kw)
		}
		if col == 0 {
			return "", 0, fmt.Errorf("formula: %s! has no column to the left", kw)
		}
		left := col - 1
		if kw == "COL" {
			return cell.ColumnName(left) + ":" + cell.ColumnName(left), next, nil
		}
		rowRef := fmt.Sprintf("%s%d", cell.ColumnName(left), row+1)
		return rowRef, next, nil
	}
	if kw == "COL" {
		if hasRange {
			return formatColumnPart(first) + ":" + formatColumnPart(second), next, nil
		}
		return formatColumnPart(first) + ":" + formatColumnPart(first), next, nil
	}
	// CELL
	rowText := fmt.Sprintf("%d", row+1)
	if hasRange {
		a := formatColumnPart(first) + rowText
		b := formatColumnPart(second) + rowText
		return a + ":" + b, next, nil
	}
	return formatColumnPart(first) + rowText, next, nil
}

// ParseWithCoord parses a formula after expanding column-formula reference
// sugar relative to the cell at (row, col).
func ParseWithCoord(src string, sheet uint16, sheets SheetResolver, row, col uint32) (Node, error) {
	expanded, err := ExpandColumnRefs(src, sheet, row, col, sheets)
	if err != nil {
		return nil, err
	}
	return ParseWithSheets(expanded, sheet, sheets)
}
