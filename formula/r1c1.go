package formula

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// ToR1C1 converts A1 references in src to R1C1 notation relative to anchor.
// Absolute ($) components become R<n>/C<n>, relative components become
// R[<offset>]/C[<offset>] (bare R/C when the offset is zero). Whole-column and
// whole-row ranges convert to R1C1 shorthand (A:A -> C1 or C[-1], A:C ->
// C1:C3, 1:1 -> R1, 1:3 -> R1:R3). Strings, structured references, sheet
// qualifiers, operators, and the leading '=' are preserved. The anchor supplies
// both the base row/column and the parse sheet.
func ToR1C1(src string, sheets SheetResolver, anchor cell.Coord) (string, error) {
	prefix := ""
	work := src
	if strings.HasPrefix(work, "=") {
		prefix = "="
		work = work[1:]
	}
	lex, err := NewLexerWithSheets(work, anchor.Sheet(), sheets)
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
	baseRow, baseCol := anchor.Row(), anchor.Col()
	for i := 0; i < len(toks); {
		if whole, consume, ok := recognizeWholeRef(toks, i, anchor.Sheet()); ok {
			var text string
			if whole.wholeCol {
				a := r1c1Axis('C', whole.wholeAbs1, whole.Coord.Col(), baseCol)
				b := r1c1Axis('C', whole.wholeAbs2, whole.Coord2.Col(), baseCol)
				if a == b {
					text = a
				} else {
					text = a + ":" + b
				}
			} else {
				a := r1c1Axis('R', whole.wholeAbs1, whole.Coord.Row(), baseRow)
				b := r1c1Axis('R', whole.wholeAbs2, whole.Coord2.Row(), baseRow)
				if a == b {
					text = a
				} else {
					text = a + ":" + b
				}
			}
			edits = append(edits, rewriteEdit{start: whole.Pos, end: whole.wholeEnd, text: text})
			i += consume
			continue
		}
		tok := toks[i]
		i++
		if tok.Kind != TokRef {
			continue
		}
		end := tok.Pos + len(tok.Text)
		absCol, absRow := a1AbsFlags(tok.Text)
		row, col := uint32(tok.Coord.Row()), uint32(tok.Coord.Col())
		text := r1c1Axis('R', absRow, row, baseRow) + r1c1Axis('C', absCol, col, baseCol)
		edits = append(edits, rewriteEdit{start: tok.Pos, end: end, text: text})
	}
	var b strings.Builder
	b.WriteString(prefix)
	last := 0
	for _, e := range edits {
		if e.start < last || e.end < e.start || e.end > len(work) {
			return "", fmt.Errorf("formula: invalid reference position while converting to R1C1")
		}
		b.WriteString(work[last:e.start])
		b.WriteString(e.text)
		last = e.end
	}
	b.WriteString(work[last:])
	out := b.String()
	if len(out) > MaxFormulaChars+len(prefix) {
		return "", fmt.Errorf("formula: converted formula exceeds %d characters", MaxFormulaChars)
	}
	return out, nil
}

func a1AbsFlags(text string) (absCol, absRow bool) {
	if strings.HasPrefix(text, "$") {
		absCol = true
		text = text[1:]
	}
	if strings.IndexByte(text, '$') >= 0 {
		absRow = true
	}
	return absCol, absRow
}

func r1c1Axis(letter byte, abs bool, pos, base uint32) string {
	if abs {
		return string(letter) + strconv.FormatUint(uint64(pos)+1, 10)
	}
	off := int64(pos) - int64(base)
	if off == 0 {
		return string(letter)
	}
	return string(letter) + "[" + strconv.FormatInt(off, 10) + "]"
}

// FromR1C1 converts R1C1 cell/range references in src to A1 notation resolved
// at anchor. Strings, structured references, sheet qualifiers, function names,
// operators, and the leading '=' are preserved. References whose resolved
// row/column falls outside the worksheet become #REF!.
func FromR1C1(src string, anchor cell.Coord) (string, error) {
	prefix := ""
	work := src
	if strings.HasPrefix(work, "=") {
		prefix = "="
		work = work[1:]
	}
	baseRow, baseCol := anchor.Row(), anchor.Col()
	var b strings.Builder
	b.WriteString(prefix)
	for i := 0; i < len(work); {
		c := work[i]
		switch {
		case c == '"':
			j := i + 1
			closed := false
			for j < len(work) {
				if work[j] == '"' {
					if j+1 < len(work) && work[j+1] == '"' {
						j += 2
						continue
					}
					j++
					closed = true
					break
				}
				j++
			}
			if !closed {
				return "", fmt.Errorf("formula: unterminated string at %d", i)
			}
			b.WriteString(work[i:j])
			i = j
		case c == '\'':
			j := i + 1
			closed := false
			for j < len(work) {
				if work[j] == '\'' {
					if j+1 < len(work) && work[j+1] == '\'' {
						j += 2
						continue
					}
					j++
					closed = true
					break
				}
				j++
			}
			if !closed {
				return "", fmt.Errorf("formula: unterminated sheet name at %d", i)
			}
			b.WriteString(work[i:j])
			i = j
		case c == '[':
			j := i + 1
			depth := 1
			for j < len(work) && depth > 0 {
				ch := work[j]
				if ch == '\'' && j+1 < len(work) {
					j += 2
					continue
				}
				switch ch {
				case '[':
					depth++
				case ']':
					depth--
				}
				j++
			}
			if depth != 0 {
				return "", fmt.Errorf("formula: unterminated bracket at %d", i)
			}
			b.WriteString(work[i:j])
			i = j
		case c == 'R' || c == 'r' || c == 'C' || c == 'c':
			if i > 0 && (isIdentPart(work[i-1]) || work[i-1] == '.') {
				b.WriteByte(c)
				i++
				continue
			}
			if repl, n, ok := parseFromR1C1Ref(work[i:], baseRow, baseCol); ok {
				b.WriteString(repl)
				i += n
				continue
			}
			b.WriteByte(c)
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
	out := b.String()
	if len(out) > MaxFormulaChars+len(prefix) {
		return "", fmt.Errorf("formula: converted formula exceeds %d characters", MaxFormulaChars)
	}
	return out, nil
}

type r1c1AxisPart struct {
	abs bool
	n   int
}

func parseR1C1AxisPart(s string, i int) (part r1c1AxisPart, next int, ok bool) {
	if i >= len(s) {
		return r1c1AxisPart{}, i, true
	}
	switch s[i] {
	case '[':
		j := strings.IndexByte(s[i:], ']')
		if j < 0 {
			return r1c1AxisPart{}, i, false
		}
		num := s[i+1 : i+j]
		if num == "" || num == "+" || num == "-" {
			return r1c1AxisPart{}, i, false
		}
		n, err := strconv.Atoi(num)
		if err != nil {
			return r1c1AxisPart{}, i, false
		}
		return r1c1AxisPart{n: n}, i + j + 1, true
	default:
		if s[i] < '0' || s[i] > '9' {
			return r1c1AxisPart{}, i, true
		}
		start := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		n, err := strconv.Atoi(s[start:i])
		if err != nil || n < 1 {
			return r1c1AxisPart{}, i, false
		}
		return r1c1AxisPart{abs: true, n: n}, i, true
	}
}

func resolveR1C1Axis(p r1c1AxisPart, base uint32) int {
	if p.abs {
		return p.n - 1
	}
	return int(base) + p.n
}

type r1c1Ref struct {
	kind   int // 0 cell, 1 row-only, 2 column-only
	row    int
	col    int
	rowAbs bool
	colAbs bool
}

func r1c1TokenBoundary(s string, end int) bool {
	if end >= len(s) {
		return true
	}
	c := s[end]
	if isIdentPart(c) || c == '.' || c == '(' || c == '[' {
		return false
	}
	j := end
	for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
		j++
	}
	if j < len(s) && s[j] == '!' {
		return false
	}
	return true
}

func parseR1C1Single(s string, baseRow, baseCol uint32) (r1c1Ref, int, bool) {
	if len(s) == 0 {
		return r1c1Ref{}, 0, false
	}
	switch s[0] {
	case 'R', 'r':
		rowPart, next, ok := parseR1C1AxisPart(s, 1)
		if !ok {
			return r1c1Ref{}, 0, false
		}
		if next < len(s) && (s[next] == 'C' || s[next] == 'c') {
			colPart, end, ok := parseR1C1AxisPart(s, next+1)
			if !ok || !r1c1TokenBoundary(s, end) {
				return r1c1Ref{}, 0, false
			}
			return r1c1Ref{
				kind:   0,
				row:    resolveR1C1Axis(rowPart, baseRow),
				col:    resolveR1C1Axis(colPart, baseCol),
				rowAbs: rowPart.abs,
				colAbs: colPart.abs,
			}, end, true
		}
		if !r1c1TokenBoundary(s, next) {
			return r1c1Ref{}, 0, false
		}
		return r1c1Ref{kind: 1, row: resolveR1C1Axis(rowPart, baseRow), rowAbs: rowPart.abs}, next, true
	case 'C', 'c':
		colPart, end, ok := parseR1C1AxisPart(s, 1)
		if !ok || !r1c1TokenBoundary(s, end) {
			return r1c1Ref{}, 0, false
		}
		return r1c1Ref{kind: 2, col: resolveR1C1Axis(colPart, baseCol), colAbs: colPart.abs}, end, true
	}
	return r1c1Ref{}, 0, false
}

func formatR1C1Cell(r r1c1Ref) (string, bool) {
	if r.row < 0 || r.row >= int(cell.MaxRows) || r.col < 0 || r.col >= int(cell.MaxCols) {
		return "#REF!", false
	}
	var b strings.Builder
	if r.colAbs {
		b.WriteByte('$')
	}
	b.WriteString(cell.ColumnName(uint32(r.col)))
	if r.rowAbs {
		b.WriteByte('$')
	}
	b.WriteString(strconv.Itoa(r.row + 1))
	return b.String(), true
}

func formatR1C1Whole(r r1c1Ref) (string, bool) {
	if r.kind == 1 {
		if r.row < 0 || r.row >= int(cell.MaxRows) {
			return "#REF!", false
		}
		label := formatWholeRow(r.rowAbs, uint32(r.row))
		return label + ":" + label, true
	}
	if r.col < 0 || r.col >= int(cell.MaxCols) {
		return "#REF!", false
	}
	label := formatWholeCol(r.colAbs, uint32(r.col))
	return label + ":" + label, true
}

// parseFromR1C1Ref parses a cell or whole row/column R1C1 reference (and an
// optional :range) at the start of s and returns its A1 replacement.
func parseFromR1C1Ref(s string, baseRow, baseCol uint32) (string, int, bool) {
	first, end1, ok := parseR1C1Single(s, baseRow, baseCol)
	if !ok {
		return "", 0, false
	}
	// Look for a range separator.
	j := end1
	for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
		j++
	}
	if j < len(s) && s[j] == ':' {
		k := j + 1
		for k < len(s) && (s[k] == ' ' || s[k] == '\t') {
			k++
		}
		if second, end2, ok2 := parseR1C1Single(s[k:], baseRow, baseCol); ok2 {
			switch {
			case first.kind == 0 && second.kind == 0:
				a, okA := formatR1C1Cell(first)
				b, okB := formatR1C1Cell(second)
				if !okA || !okB {
					return "#REF!", k + end2, true
				}
				return a + ":" + b, k + end2, true
			case first.kind == 1 && second.kind == 1:
				if first.row < 0 || first.row >= int(cell.MaxRows) ||
					second.row < 0 || second.row >= int(cell.MaxRows) {
					return "#REF!", k + end2, true
				}
				return formatWholeRow(first.rowAbs, uint32(first.row)) + ":" +
					formatWholeRow(second.rowAbs, uint32(second.row)), k + end2, true
			case first.kind == 2 && second.kind == 2:
				if first.col < 0 || first.col >= int(cell.MaxCols) ||
					second.col < 0 || second.col >= int(cell.MaxCols) {
					return "#REF!", k + end2, true
				}
				return formatWholeCol(first.colAbs, uint32(first.col)) + ":" +
					formatWholeCol(second.colAbs, uint32(second.col)), k + end2, true
			}
		}
	}
	if first.kind == 0 {
		text, _ := formatR1C1Cell(first)
		return text, end1, true
	}
	text, _ := formatR1C1Whole(first)
	return text, end1, true
}
