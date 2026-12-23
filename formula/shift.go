package formula

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// ShiftFormula translates relative A1 references in src by dRow rows and dCol
// columns, preserving absolute ($) components, sheet qualifiers, strings, and
// everything else. References shifted outside the worksheet become #REF!.
// The leading '=' is preserved when present.
func ShiftFormula(src string, sheet uint16, sheets SheetResolver, dRow, dCol int) (string, error) {
	if dRow == 0 && dCol == 0 {
		return src, nil
	}
	prefix := ""
	work := src
	if strings.HasPrefix(work, "=") {
		prefix = "="
		work = work[1:]
	}
	lex, err := NewLexerWithSheets(work, sheet, sheets)
	if err != nil {
		return "", err
	}
	var toks []Token
	for {
		tok, err := lex.Next()
		if err != nil {
			return "", err
		}
		if tok.Kind == TokEOF {
			break
		}
		toks = append(toks, tok)
	}
	var edits []rewriteEdit
	for i := 0; i < len(toks); {
		if whole, consume, ok := recognizeWholeRef(toks, i, sheet); ok {
			if whole.HasExt {
				i += consume
				continue
			}
			if whole.wholeCol {
				shiftCol := func(abs bool, col uint32) (string, bool) {
					if abs {
						return formatWholeCol(true, col), true
					}
					n := int64(col) + int64(dCol)
					if n < 0 || n >= int64(cell.MaxCols) {
						return "", false
					}
					return formatWholeCol(false, uint32(n)), true
				}
				aText, ok1 := shiftCol(whole.wholeAbs1, whole.Coord.Col())
				bText, ok2 := shiftCol(whole.wholeAbs2, whole.Coord2.Col())
				if !ok1 || !ok2 {
					edits = append(edits, wholeRefError(work, whole)...)
				} else {
					edits = append(edits, rewriteWholeEdits(work, whole, aText, bText, false, "")...)
				}
			} else {
				shiftRow := func(abs bool, row uint32) (string, bool) {
					if abs {
						return formatWholeRow(true, row), true
					}
					n := int64(row) + int64(dRow)
					if n < 0 || n >= int64(cell.MaxRows) {
						return "", false
					}
					return formatWholeRow(false, uint32(n)), true
				}
				aText, ok1 := shiftRow(whole.wholeAbs1, whole.Coord.Row())
				bText, ok2 := shiftRow(whole.wholeAbs2, whole.Coord2.Row())
				if !ok1 || !ok2 {
					edits = append(edits, wholeRefError(work, whole)...)
				} else {
					edits = append(edits, rewriteWholeEdits(work, whole, aText, bText, false, "")...)
				}
			}
			i += consume
			continue
		}
		tok := toks[i]
		if tok.HasExt {
			if i+2 < len(toks) && toks[i+1].Kind == TokColon && toks[i+2].Kind == TokRef {
				i += 3
			} else {
				i++
			}
			continue
		}
		if tok.Kind == TokRef {
			end := tok.Pos + len(tok.Text)
			edits = append(edits, rewriteEdit{
				start: tok.Pos,
				end:   end,
				text:  shiftRefText(tok.Text, int(tok.Coord.Row()), int(tok.Coord.Col()), dRow, dCol),
			})
		}
		i++
	}
	var b strings.Builder
	b.WriteString(prefix)
	last := 0
	for _, e := range edits {
		if e.start < last || e.end < e.start || e.end > len(work) {
			return "", fmt.Errorf("formula: invalid reference position while shifting")
		}
		b.WriteString(work[last:e.start])
		b.WriteString(e.text)
		last = e.end
	}
	b.WriteString(work[last:])
	out := b.String()
	if len(out) > MaxFormulaChars+len(prefix) {
		return "", fmt.Errorf("formula: shifted formula exceeds %d characters", MaxFormulaChars)
	}
	return out, nil
}

// shiftRefText rebuilds one reference token after applying relative shifts.
// original carries the '$' absolute markers from the source text.
func shiftRefText(original string, row, col, dRow, dCol int) string {
	absCol := strings.HasPrefix(original, "$")
	body := original
	if absCol {
		body = body[1:]
	}
	absRow := strings.IndexByte(body, '$') >= 0

	newRow, newCol := row, col
	if !absRow {
		newRow += dRow
	}
	if !absCol {
		newCol += dCol
	}
	if newRow < 0 || newRow >= int(cell.MaxRows) || newCol < 0 || newCol >= int(cell.MaxCols) {
		return "#REF!"
	}

	var b strings.Builder
	if absCol {
		b.WriteByte('$')
	}
	b.WriteString(cell.ColumnName(uint32(newCol)))
	if absRow {
		b.WriteByte('$')
	}
	b.WriteString(strconv.Itoa(newRow + 1))
	return b.String()
}
