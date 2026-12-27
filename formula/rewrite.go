package formula

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// Axis selects rows or columns for structural reference rewriting.
type Axis uint8

const (
	// AxisRow rewrites row coordinates.
	AxisRow Axis = iota
	// AxisCol rewrites column coordinates.
	AxisCol
)

type rewriteEdit struct {
	start int
	end   int
	text  string
}

// RewriteContext supplies table and name context for structural rewrites.
// RemovedTables and RemovedColumns invalidate structured/table references;
// ActiveTable resolves unqualified structured references such as [@Qty] for
// the formula's cell; QualifyTable prefixes unqualified structured references
// when a formula moves (for example across sheets); LocalNames and
// SourceSheetName qualify unqualified sheet-local names in moved formulas.
// KnownNames lists defined names so removed-table bare names do not shadow
// them.
type RewriteContext struct {
	RemovedTables   map[string]bool
	RemovedColumns  map[string]map[string]bool
	ActiveTable     string
	QualifyTable    string
	LocalNames      map[string]bool
	SourceSheetName string
	KnownNames      map[string]bool
}

type rewriteOptions struct {
	ctx      *RewriteContext
	tolerant bool
}

// RewriteOption configures structural formula rewriting.
type RewriteOption func(*rewriteOptions)

// WithStructContext supplies table/name context for a rewrite.
func WithStructContext(ctx RewriteContext) RewriteOption {
	return func(o *rewriteOptions) {
		cp := ctx
		o.ctx = &cp
	}
}

// WithTolerant enables best-effort tokenization for opaque formulas that
// contain unsupported syntax, rewriting recognizable references around it.
func WithTolerant() RewriteOption {
	return func(o *rewriteOptions) { o.tolerant = true }
}

func applyRewriteOptions(opts []RewriteOption) rewriteOptions {
	var cfg rewriteOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

type rewriteCallbacks struct {
	ref       func(work string, a Token, single bool, b Token) ([]rewriteEdit, bool)
	structRef func(tok Token) []rewriteEdit
	name      func(work string, tok Token, isCall bool) []rewriteEdit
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

func wholeColToken(tok Token) (col uint32, abs, ok bool) {
	if tok.Kind != TokIdent {
		return 0, false, false
	}
	s := tok.Text
	if strings.HasPrefix(s, "$") {
		abs = true
		s = s[1:]
	}
	if !allColumnLetters(s) {
		return 0, false, false
	}
	col, ok = cell.ColumnIndex(s)
	if !ok {
		return 0, false, false
	}
	return col, abs, true
}

func wholeRowToken(tok Token) (row uint32, abs, ok bool) {
	s := tok.Text
	switch tok.Kind {
	case TokNumber:
		if !allDigits(s) {
			return 0, false, false
		}
	case TokIdent:
		if strings.HasPrefix(s, "$") {
			abs = true
			s = s[1:]
		}
		if !allDigits(s) {
			return 0, false, false
		}
	default:
		return 0, false, false
	}
	n, ok := parseWholeRowDigits(s)
	if !ok {
		return 0, false, false
	}
	return n - 1, abs, true
}

func formatWholeCol(abs bool, col uint32) string {
	s := cell.ColumnName(col)
	if abs {
		return "$" + s
	}
	return s
}

func formatWholeRow(abs bool, row uint32) string {
	s := strconv.FormatUint(uint64(row)+1, 10)
	if abs {
		return "$" + s
	}
	return s
}

func makeWholeToken(first, second Token, formulaSheet uint16, isCol bool, a, b uint32, abs1, abs2 bool) Token {
	sheet := formulaSheet
	hasSheet := false
	if first.HasSheet {
		sheet = first.Sheet
		hasSheet = true
	} else if second.HasSheet {
		sheet = second.Sheet
		hasSheet = true
	}
	var c1, c2 cell.Coord
	if isCol {
		c1 = cell.MakeCoord(sheet, 0, a)
		c2 = cell.MakeCoord(sheet, 0, b)
	} else {
		c1 = cell.MakeCoord(sheet, a, 0)
		c2 = cell.MakeCoord(sheet, b, 0)
	}
	return Token{
		Kind:          TokRef,
		Text:          first.Text,
		Pos:           first.Pos,
		Coord:         c1,
		Coord2:        c2,
		Sheet:         sheet,
		SheetEnd:      first.SheetEnd,
		HasSheet:      hasSheet,
		HasSheetSpan:  first.HasSheetSpan,
		ExtBook:       first.ExtBook,
		ExtSheet:      first.ExtSheet,
		HasExt:        first.HasExt,
		wholeCol:      isCol,
		wholeRow:      !isCol,
		wholeFirstEnd: first.Pos + len(first.Text),
		wholeMid:      second.Pos,
		wholeEnd:      second.Pos + len(second.Text),
		wholeAbs1:     abs1,
		wholeAbs2:     abs2,
	}
}

// recognizeWholeRef detects A:C or 1:3 token runs and synthesizes a single
// whole-column/whole-row TokRef token spanning both endpoints.
func recognizeWholeRef(toks []Token, i int, formulaSheet uint16) (Token, int, bool) {
	if i+2 >= len(toks) || toks[i+1].Kind != TokColon {
		return Token{}, 0, false
	}
	first, second := toks[i], toks[i+2]
	if a, abs1, ok1 := wholeColToken(first); ok1 {
		if b, abs2, ok2 := wholeColToken(second); ok2 {
			return makeWholeToken(first, second, formulaSheet, true, a, b, abs1, abs2), 3, true
		}
	}
	if a, abs1, ok1 := wholeRowToken(first); ok1 {
		if b, abs2, ok2 := wholeRowToken(second); ok2 {
			return makeWholeToken(first, second, formulaSheet, false, a, b, abs1, abs2), 3, true
		}
	}
	return Token{}, 0, false
}

func wholeRefError(work string, tok Token) []rewriteEdit {
	return []rewriteEdit{{fullRefStart(work, tok), tok.wholeEnd, "#REF!"}}
}

// rewriteWholeEdits replaces a whole range's endpoint labels. When replaceQual
// is set, the leading qualifier is replaced as well (empty qual removes it).
func rewriteWholeEdits(work string, tok Token, aText, bText string, replaceQual bool, qual string) []rewriteEdit {
	sep := work[tok.wholeFirstEnd:tok.wholeMid]
	if !strings.Contains(sep, ":") || strings.Contains(sep, "!") {
		sep = ":"
	}
	if replaceQual {
		return []rewriteEdit{{fullRefStart(work, tok), tok.wholeEnd, qual + aText + sep + bText}}
	}
	return []rewriteEdit{
		{tok.Pos, tok.wholeFirstEnd, aText},
		{tok.wholeMid, tok.wholeEnd, bText},
	}
}

func wholeInsideCol(tok Token, r1, c1, r2, c2 uint32) bool {
	if r1 != 0 || r2 != cell.MaxRows-1 {
		return false
	}
	a, b := tok.Coord.Col(), tok.Coord2.Col()
	return a >= c1 && a <= c2 && b >= c1 && b <= c2
}

func wholeInsideRow(tok Token, r1, c1, r2, c2 uint32) bool {
	if c1 != 0 || c2 != cell.MaxCols-1 {
		return false
	}
	a, b := tok.Coord.Row(), tok.Coord2.Row()
	return a >= r1 && a <= r2 && b >= r1 && b <= r2
}

// RewriteInsert rewrites references in text for an insertion of count
// rows/columns at position at on targetSheet. Relative and absolute references
// alike move; ranges spanning the insertion point expand.
func RewriteInsert(text string, formulaSheet, targetSheet uint16, sheets SheetResolver, axis Axis, at, count uint32, opts ...RewriteOption) (string, error) {
	if count == 0 {
		return text, nil
	}
	cfg := applyRewriteOptions(opts)
	return rewriteFormula(text, formulaSheet, sheets, cfg, rewriteCallbacks{
		ref: func(work string, a Token, single bool, b Token) ([]rewriteEdit, bool) {
			if !refTouchesSheet(a, b, single, formulaSheet, targetSheet) {
				return nil, false
			}
			if a.wholeCol {
				if axis != AxisCol {
					return nil, false
				}
				c1, c2 := int64(a.Coord.Col()), int64(a.Coord2.Col())
				clo, chi := minMax(c1, c2)
				if clo >= int64(at) {
					clo += int64(count)
					chi += int64(count)
				} else if chi >= int64(at) {
					chi += int64(count)
				}
				if chi >= int64(cell.MaxCols) {
					return wholeRefError(work, a), true
				}
				n1, n2 := orderPair(c1 <= c2, clo, chi)
				return rewriteWholeEdits(work, a,
					formatWholeCol(a.wholeAbs1, uint32(n1)),
					formatWholeCol(a.wholeAbs2, uint32(n2)), false, ""), true
			}
			if a.wholeRow {
				if axis != AxisRow {
					return nil, false
				}
				r1, r2 := int64(a.Coord.Row()), int64(a.Coord2.Row())
				rlo, rhi := minMax(r1, r2)
				if rlo >= int64(at) {
					rlo += int64(count)
					rhi += int64(count)
				} else if rhi >= int64(at) {
					rhi += int64(count)
				}
				if rhi >= int64(cell.MaxRows) {
					return wholeRefError(work, a), true
				}
				n1, n2 := orderPair(r1 <= r2, rlo, rhi)
				return rewriteWholeEdits(work, a,
					formatWholeRow(a.wholeAbs1, uint32(n1)),
					formatWholeRow(a.wholeAbs2, uint32(n2)), false, ""), true
			}
			if single {
				absCol, absRow := refAbs(a.Text)
				row, col := int64(a.Coord.Row()), int64(a.Coord.Col())
				if axis == AxisRow {
					if row >= int64(at) {
						row += int64(count)
					}
				} else if col >= int64(at) {
					col += int64(count)
				}
				if row >= int64(cell.MaxRows) || col >= int64(cell.MaxCols) {
					return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}, true
				}
				return []rewriteEdit{{a.Pos, refEnd(a), formatRefParts(absCol, absRow, row, col)}}, true
			}
			absColA, absRowA := refAbs(a.Text)
			absColB, absRowB := refAbs(b.Text)
			aRow, aCol := int64(a.Coord.Row()), int64(a.Coord.Col())
			bRow, bCol := int64(b.Coord.Row()), int64(b.Coord.Col())
			rlo, rhi := minMax(aRow, bRow)
			clo, chi := minMax(aCol, bCol)
			if axis == AxisRow {
				if rlo >= int64(at) {
					rlo += int64(count)
					rhi += int64(count)
				} else if rhi >= int64(at) {
					rhi += int64(count)
				}
			} else {
				if clo >= int64(at) {
					clo += int64(count)
					chi += int64(count)
				} else if chi >= int64(at) {
					chi += int64(count)
				}
			}
			if rhi >= int64(cell.MaxRows) || chi >= int64(cell.MaxCols) {
				return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
			}
			aRow2, bRow2 := orderPair(aRow <= bRow, rlo, rhi)
			aCol2, bCol2 := orderPair(aCol <= bCol, clo, chi)
			return []rewriteEdit{
				{a.Pos, refEnd(a), formatRefParts(absColA, absRowA, aRow2, aCol2)},
				{b.Pos, refEnd(b), formatRefParts(absColB, absRowB, bRow2, bCol2)},
			}, true
		},
	})
}

// RewriteDelete rewrites references in text for a deletion of count
// rows/columns starting at position at on targetSheet. References inside the
// deleted span become #REF!; ranges shrink around the deletion.
func RewriteDelete(text string, formulaSheet, targetSheet uint16, sheets SheetResolver, axis Axis, at, count uint32, opts ...RewriteOption) (string, error) {
	if count == 0 {
		return text, nil
	}
	cfg := applyRewriteOptions(opts)
	delLo, delHi := int64(at), int64(at)+int64(count)-1
	return rewriteFormula(text, formulaSheet, sheets, cfg, rewriteCallbacks{
		ref: func(work string, a Token, single bool, b Token) ([]rewriteEdit, bool) {
			if !refTouchesSheet(a, b, single, formulaSheet, targetSheet) {
				return nil, false
			}
			if a.wholeCol {
				if axis != AxisCol {
					return nil, false
				}
				c1, c2 := int64(a.Coord.Col()), int64(a.Coord2.Col())
				clo, chi := minMax(c1, c2)
				nlo, nhi, ok := deleteSpan(clo, chi, delLo, delHi, int64(count))
				if !ok {
					return wholeRefError(work, a), true
				}
				n1, n2 := orderPair(c1 <= c2, nlo, nhi)
				return rewriteWholeEdits(work, a,
					formatWholeCol(a.wholeAbs1, uint32(n1)),
					formatWholeCol(a.wholeAbs2, uint32(n2)), false, ""), true
			}
			if a.wholeRow {
				if axis != AxisRow {
					return nil, false
				}
				r1, r2 := int64(a.Coord.Row()), int64(a.Coord2.Row())
				rlo, rhi := minMax(r1, r2)
				nlo, nhi, ok := deleteSpan(rlo, rhi, delLo, delHi, int64(count))
				if !ok {
					return wholeRefError(work, a), true
				}
				n1, n2 := orderPair(r1 <= r2, nlo, nhi)
				return rewriteWholeEdits(work, a,
					formatWholeRow(a.wholeAbs1, uint32(n1)),
					formatWholeRow(a.wholeAbs2, uint32(n2)), false, ""), true
			}
			if single {
				absCol, absRow := refAbs(a.Text)
				row, col := int64(a.Coord.Row()), int64(a.Coord.Col())
				v := row
				if axis == AxisCol {
					v = col
				}
				if v >= delLo && v <= delHi {
					return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}, true
				}
				if v > delHi {
					v -= int64(count)
					if axis == AxisRow {
						row = v
					} else {
						col = v
					}
				}
				return []rewriteEdit{{a.Pos, refEnd(a), formatRefParts(absCol, absRow, row, col)}}, true
			}
			absColA, absRowA := refAbs(a.Text)
			absColB, absRowB := refAbs(b.Text)
			aRow, aCol := int64(a.Coord.Row()), int64(a.Coord.Col())
			bRow, bCol := int64(b.Coord.Row()), int64(b.Coord.Col())
			rlo, rhi := minMax(aRow, bRow)
			clo, chi := minMax(aCol, bCol)
			if axis == AxisRow {
				var ok bool
				rlo, rhi, ok = deleteSpan(rlo, rhi, delLo, delHi, int64(count))
				if !ok {
					return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
				}
			} else {
				var ok bool
				clo, chi, ok = deleteSpan(clo, chi, delLo, delHi, int64(count))
				if !ok {
					return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
				}
			}
			aRow2, bRow2 := orderPair(aRow <= bRow, rlo, rhi)
			aCol2, bCol2 := orderPair(aCol <= bCol, clo, chi)
			return []rewriteEdit{
				{a.Pos, refEnd(a), formatRefParts(absColA, absRowA, aRow2, aCol2)},
				{b.Pos, refEnd(b), formatRefParts(absColB, absRowB, bRow2, bCol2)},
			}, true
		},
		structRef: func(tok Token) []rewriteEdit { return structRefRemoved(tok, cfg.ctx) },
		name: func(_ string, tok Token, isCall bool) []rewriteEdit {
			if tok.HasSheet || tok.HasExt || isCall {
				return nil
			}
			return bareTableRemoved(tok, cfg.ctx)
		},
	})
}

// RewriteDeleteSheet rewrites references in text that point at deleted sheet
// to #REF!. sheets must still resolve the deleted sheet's name.
func RewriteDeleteSheet(text string, formulaSheet, deleted uint16, sheets SheetResolver, opts ...RewriteOption) (string, error) {
	return rewriteDeleteSheet(text, formulaSheet, deleted, sheets, false, opts...)
}

// RewriteDeleteSheetKeepRelative rewrites only explicitly sheet-qualified
// references to deleted sheet to #REF!, leaving unqualified references intact.
// It is used for workbook-scoped names whose unqualified references resolve
// per calling sheet.
func RewriteDeleteSheetKeepRelative(text string, deleted uint16, sheets SheetResolver, opts ...RewriteOption) (string, error) {
	return rewriteDeleteSheet(text, 0, deleted, sheets, true, opts...)
}

// RewriteRenameSheet rewrites sheet-qualified references to the renamed
// sheet's old name to newName. sheets must still resolve the old name table.
// Unqualified references are left intact because they follow the sheet itself.
func RewriteRenameSheet(text string, formulaSheet, renamed uint16, newName string, sheets SheetResolver, opts ...RewriteOption) (string, error) {
	cfg := applyRewriteOptions(opts)
	work := text
	if strings.HasPrefix(work, "=") {
		work = work[1:]
	}
	qual := sheetQualifier(newName)
	spanQualifier := func(lo, hi uint16) (string, bool) {
		namer, ok := sheets.(SheetNameResolver)
		if !ok {
			return "", false
		}
		n1, n2 := namer.SheetName(lo), namer.SheetName(hi)
		if lo == renamed {
			n1 = newName
		}
		if hi == renamed {
			n2 = newName
		}
		if n1 == "" || n2 == "" {
			return "", false
		}
		return sheetSpanQualifier(n1, n2), true
	}
	renameQual := func(tok Token) []rewriteEdit {
		if !tok.HasSheet || tok.HasExt {
			return nil
		}
		start := qualifierStart(work, tok.Pos)
		if start >= tok.Pos {
			return nil
		}
		if tok.HasSheetSpan {
			lo, hi := tok.Sheet, tok.SheetEnd
			if lo > hi {
				lo, hi = hi, lo
			}
			if renamed != lo && renamed != hi {
				return nil
			}
			q, ok := spanQualifier(lo, hi)
			if !ok {
				return nil
			}
			return []rewriteEdit{{start, tok.Pos, q}}
		}
		if tok.Sheet != renamed {
			return nil
		}
		return []rewriteEdit{{start, tok.Pos, qual}}
	}
	return rewriteFormula(text, formulaSheet, sheets, cfg, rewriteCallbacks{
		ref: func(_ string, a Token, single bool, b Token) ([]rewriteEdit, bool) {
			if single {
				if es := renameQual(a); len(es) > 0 {
					return es, true
				}
				return nil, false
			}
			var edits []rewriteEdit
			if a.HasSheet {
				edits = append(edits, renameQual(a)...)
			}
			if b.HasSheet && b.Pos != a.Pos {
				edits = append(edits, renameQual(b)...)
			}
			return edits, len(edits) > 0
		},
		structRef: func(tok Token) []rewriteEdit {
			return renameQual(tok)
		},
		name: func(_ string, tok Token, isCall bool) []rewriteEdit {
			if isCall {
				return nil
			}
			return renameQual(tok)
		},
	})
}

func rewriteDeleteSheet(text string, formulaSheet, deleted uint16, sheets SheetResolver, preserveUnqualified bool, opts ...RewriteOption) (string, error) {
	cfg := applyRewriteOptions(opts)
	return rewriteFormula(text, formulaSheet, sheets, cfg, rewriteCallbacks{
		ref: func(work string, a Token, single bool, b Token) ([]rewriteEdit, bool) {
			if preserveUnqualified && !a.HasSheet && !b.HasSheet {
				return nil, false
			}
			refErr := func() []rewriteEdit {
				if single || a.wholeCol || a.wholeRow {
					return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}
				}
				return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}
			}
			lo, hi := refSheetSpan(a, b, single, formulaSheet)
			if lo > hi {
				lo, hi = hi, lo
			}
			if is3DRef(a, b, single) {
				if deleted < lo || deleted > hi {
					return nil, false
				}
				if single || a.HasSheetSpan {
					newLo, newHi, ok := deleteSheetSpan(lo, hi, deleted)
					if !ok {
						return refErr(), true
					}
					if deleted != lo && deleted != hi {
						// Interior sheet deletion leaves the span text unchanged:
						// the surviving endpoint names still resolve to the same
						// sheets after re-indexing.
						return nil, false
					}
					qual, ok := rewriteSpanQualifier(sheets, newLo, newHi)
					if !ok {
						return refErr(), true
					}
					return []rewriteEdit{{qualifierStart(work, a.Pos), a.Pos, qual}}, true
				}
				// Explicit endpoint qualifiers: replace references touching the
				// deleted sheet rather than guessing new endpoint names.
				if (a.HasSheet && a.Sheet == deleted) || (b.HasSheet && b.Sheet == deleted) {
					return refErr(), true
				}
				return nil, false
			}
			sh := effectiveRefSheet(a, b, single, formulaSheet)
			if a.wholeCol || a.wholeRow {
				if sh != deleted {
					return nil, false
				}
				return wholeRefError(work, a), true
			}
			if !single && a.HasSheet && b.HasSheet && a.Sheet != b.Sheet {
				if a.Sheet == deleted || b.Sheet == deleted {
					return refErr(), true
				}
				return nil, false
			}
			if sh != deleted {
				return nil, false
			}
			return refErr(), true
		},
		structRef: func(tok Token) []rewriteEdit { return structRefRemoved(tok, cfg.ctx) },
		name: func(work string, tok Token, isCall bool) []rewriteEdit {
			if tok.HasExt {
				return nil
			}
			if tok.HasSheet {
				return deleteSheetQualifiedNameEdits(work, tok, isCall, deleted, sheets)
			}
			if isCall {
				return nil
			}
			return bareTableRemoved(tok, cfg.ctx)
		},
	})
}

type moveRangeEndpoint struct {
	row, col       int64
	absCol, absRow bool
}

func moveEndpoint(t Token, inside bool, dr, dc int) (moveRangeEndpoint, bool) {
	absCol, absRow := refAbs(t.Text)
	ep := moveRangeEndpoint{
		row: int64(t.Coord.Row()), col: int64(t.Coord.Col()),
		absCol: absCol, absRow: absRow,
	}
	if inside {
		ep.row += int64(dr)
		ep.col += int64(dc)
		if ep.row < 0 || ep.row >= int64(cell.MaxRows) || ep.col < 0 || ep.col >= int64(cell.MaxCols) {
			return ep, false
		}
	}
	return ep, true
}

func pickAbs(useFirst, first, second bool) bool {
	if useFirst {
		return first
	}
	return second
}

// partialMoveRangeEdits updates range references whose endpoints partially
// overlap a moved rectangle (matching Excel endpoint/bookend tracking): an
// endpoint inside the moved rectangle translates, while an endpoint outside
// stays; the resulting rectangle is normalized.
func partialMoveRangeEdits(work string, a, b Token, aInside, bInside bool, dr, dc int) ([]rewriteEdit, bool) {
	ea, okA := moveEndpoint(a, aInside, dr, dc)
	eb, okB := moveEndpoint(b, bInside, dr, dc)
	if !okA || !okB {
		return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
	}
	rlo, rhi := minMax(ea.row, eb.row)
	clo, chi := minMax(ea.col, eb.col)
	aFirstRow := ea.row <= eb.row
	aFirstCol := ea.col <= eb.col
	tlAbsRow := pickAbs(aFirstRow, ea.absRow, eb.absRow)
	tlAbsCol := pickAbs(aFirstCol, ea.absCol, eb.absCol)
	brAbsRow := pickAbs(aFirstRow, eb.absRow, ea.absRow)
	brAbsCol := pickAbs(aFirstCol, eb.absCol, ea.absCol)
	return []rewriteEdit{
		{a.Pos, refEnd(a), formatRefParts(tlAbsCol, tlAbsRow, rlo, clo)},
		{b.Pos, refEnd(b), formatRefParts(brAbsCol, brAbsRow, rhi, chi)},
	}, true
}

// RewriteMove rewrites references in text that point inside the source
// rectangle so they point at the moved destination rectangle (dr rows down and
// dc columns right on the same sheet). Absolute references move too, matching
// Excel's cut/paste semantics. Fully contained ranges translate; partially
// overlapping ranges update moved endpoints and normalize the rectangle.
func RewriteMove(text string, formulaSheet, sheet uint16, sheets SheetResolver, r1, c1, r2, c2 uint32, dr, dc int, opts ...RewriteOption) (string, error) {
	cfg := applyRewriteOptions(opts)
	return rewriteFormula(text, formulaSheet, sheets, cfg, rewriteCallbacks{
		ref: func(work string, a Token, single bool, b Token) ([]rewriteEdit, bool) {
			if is3DRef(a, b, single) || effectiveRefSheet(a, b, single, formulaSheet) != sheet {
				return nil, false
			}
			if a.wholeCol || a.wholeRow {
				if a.wholeCol {
					if wholeInsideCol(a, r1, c1, r2, c2) {
						c1v := int64(a.Coord.Col()) + int64(dc)
						c2v := int64(a.Coord2.Col()) + int64(dc)
						if c1v < 0 || c1v >= int64(cell.MaxCols) || c2v < 0 || c2v >= int64(cell.MaxCols) {
							return wholeRefError(work, a), true
						}
						return rewriteWholeEdits(work, a,
							formatWholeCol(a.wholeAbs1, uint32(c1v)),
							formatWholeCol(a.wholeAbs2, uint32(c2v)), false, ""), true
					}
					if r1 == 0 && r2 == cell.MaxRows-1 && dc != 0 {
						inA := a.Coord.Col() >= c1 && a.Coord.Col() <= c2
						inB := a.Coord2.Col() >= c1 && a.Coord2.Col() <= c2
						if inA || inB {
							c1v := int64(a.Coord.Col())
							c2v := int64(a.Coord2.Col())
							if inA {
								c1v += int64(dc)
							}
							if inB {
								c2v += int64(dc)
							}
							if c1v < 0 || c1v >= int64(cell.MaxCols) || c2v < 0 || c2v >= int64(cell.MaxCols) {
								return wholeRefError(work, a), true
							}
							lo, hi := minMax(c1v, c2v)
							aFirst := c1v <= c2v
							abs1 := pickAbs(aFirst, a.wholeAbs1, a.wholeAbs2)
							abs2 := pickAbs(aFirst, a.wholeAbs2, a.wholeAbs1)
							return rewriteWholeEdits(work, a,
								formatWholeCol(abs1, uint32(lo)),
								formatWholeCol(abs2, uint32(hi)), false, ""), true
						}
					}
					return nil, false
				}
				if wholeInsideRow(a, r1, c1, r2, c2) {
					r1v := int64(a.Coord.Row()) + int64(dr)
					r2v := int64(a.Coord2.Row()) + int64(dr)
					if r1v < 0 || r1v >= int64(cell.MaxRows) || r2v < 0 || r2v >= int64(cell.MaxRows) {
						return wholeRefError(work, a), true
					}
					return rewriteWholeEdits(work, a,
						formatWholeRow(a.wholeAbs1, uint32(r1v)),
						formatWholeRow(a.wholeAbs2, uint32(r2v)), false, ""), true
				}
				if c1 == 0 && c2 == cell.MaxCols-1 && dr != 0 {
					inA := a.Coord.Row() >= r1 && a.Coord.Row() <= r2
					inB := a.Coord2.Row() >= r1 && a.Coord2.Row() <= r2
					if inA || inB {
						r1v := int64(a.Coord.Row())
						r2v := int64(a.Coord2.Row())
						if inA {
							r1v += int64(dr)
						}
						if inB {
							r2v += int64(dr)
						}
						if r1v < 0 || r1v >= int64(cell.MaxRows) || r2v < 0 || r2v >= int64(cell.MaxRows) {
							return wholeRefError(work, a), true
						}
						lo, hi := minMax(r1v, r2v)
						aFirst := r1v <= r2v
						abs1 := pickAbs(aFirst, a.wholeAbs1, a.wholeAbs2)
						abs2 := pickAbs(aFirst, a.wholeAbs2, a.wholeAbs1)
						return rewriteWholeEdits(work, a,
							formatWholeRow(abs1, uint32(lo)),
							formatWholeRow(abs2, uint32(hi)), false, ""), true
					}
				}
				return nil, false
			}
			inside := func(t Token) bool {
				return t.Coord.Row() >= r1 && t.Coord.Row() <= r2 && t.Coord.Col() >= c1 && t.Coord.Col() <= c2
			}
			if single {
				if !inside(a) {
					return nil, false
				}
				absCol, absRow := refAbs(a.Text)
				nr := int64(a.Coord.Row()) + int64(dr)
				nc := int64(a.Coord.Col()) + int64(dc)
				if nr < 0 || nr >= int64(cell.MaxRows) || nc < 0 || nc >= int64(cell.MaxCols) {
					return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}, true
				}
				return []rewriteEdit{{a.Pos, refEnd(a), formatRefParts(absCol, absRow, nr, nc)}}, true
			}
			aInside, bInside := inside(a), inside(b)
			if !aInside && !bInside {
				return nil, false
			}
			if !aInside || !bInside {
				return partialMoveRangeEdits(work, a, b, aInside, bInside, dr, dc)
			}
			absColA, absRowA := refAbs(a.Text)
			absColB, absRowB := refAbs(b.Text)
			aRow := int64(a.Coord.Row()) + int64(dr)
			aCol := int64(a.Coord.Col()) + int64(dc)
			bRow := int64(b.Coord.Row()) + int64(dr)
			bCol := int64(b.Coord.Col()) + int64(dc)
			if aRow < 0 || aRow >= int64(cell.MaxRows) || aCol < 0 || aCol >= int64(cell.MaxCols) ||
				bRow < 0 || bRow >= int64(cell.MaxRows) || bCol < 0 || bCol >= int64(cell.MaxCols) {
				return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
			}
			return []rewriteEdit{
				{a.Pos, refEnd(a), formatRefParts(absColA, absRowA, aRow, aCol)},
				{b.Pos, refEnd(b), formatRefParts(absColB, absRowB, bRow, bCol)},
			}, true
		},
	})
}

// RewriteMoveTo rewrites references in text that point inside the source
// rectangle on srcSheet so they point at the moved destination rectangle on
// dstSheet. References outside the source rectangle are untouched. dstName is
// the display name of dstSheet, used when a qualifier is required.
func RewriteMoveTo(text string, formulaSheet, srcSheet, dstSheet uint16, dstName string, sheets SheetResolver, r1, c1, r2, c2 uint32, dstRow, dstCol uint32, opts ...RewriteOption) (string, error) {
	if srcSheet == dstSheet {
		dr := int(dstRow) - int(r1)
		dc := int(dstCol) - int(c1)
		return RewriteMove(text, formulaSheet, srcSheet, sheets, r1, c1, r2, c2, dr, dc, opts...)
	}
	cfg := applyRewriteOptions(opts)
	qual := ""
	if dstSheet != formulaSheet {
		qual = sheetQualifier(dstName)
	}
	return rewriteFormula(text, formulaSheet, sheets, cfg, rewriteCallbacks{
		ref: func(work string, a Token, single bool, b Token) ([]rewriteEdit, bool) {
			if is3DRef(a, b, single) || effectiveRefSheet(a, b, single, formulaSheet) != srcSheet {
				return nil, false
			}
			if a.wholeCol || a.wholeRow {
				replaceQual := a.HasSheet || dstSheet != formulaSheet
				if a.wholeCol {
					if !wholeInsideCol(a, r1, c1, r2, c2) {
						return nil, false
					}
					n1 := int64(dstCol) + int64(a.Coord.Col()-c1)
					n2 := int64(dstCol) + int64(a.Coord2.Col()-c1)
					if n1 < 0 || n1 >= int64(cell.MaxCols) || n2 < 0 || n2 >= int64(cell.MaxCols) {
						return wholeRefError(work, a), true
					}
					return rewriteWholeEdits(work, a,
						formatWholeCol(a.wholeAbs1, uint32(n1)),
						formatWholeCol(a.wholeAbs2, uint32(n2)), replaceQual, qual), true
				}
				if !wholeInsideRow(a, r1, c1, r2, c2) {
					return nil, false
				}
				n1 := int64(dstRow) + int64(a.Coord.Row()-r1)
				n2 := int64(dstRow) + int64(a.Coord2.Row()-r1)
				if n1 < 0 || n1 >= int64(cell.MaxRows) || n2 < 0 || n2 >= int64(cell.MaxRows) {
					return wholeRefError(work, a), true
				}
				return rewriteWholeEdits(work, a,
					formatWholeRow(a.wholeAbs1, uint32(n1)),
					formatWholeRow(a.wholeAbs2, uint32(n2)), replaceQual, qual), true
			}
			inside := func(t Token) bool {
				return t.Coord.Row() >= r1 && t.Coord.Row() <= r2 && t.Coord.Col() >= c1 && t.Coord.Col() <= c2
			}
			if single {
				if !inside(a) {
					return nil, false
				}
				absCol, absRow := refAbs(a.Text)
				nr := int64(dstRow) + int64(a.Coord.Row()-r1)
				nc := int64(dstCol) + int64(a.Coord.Col()-c1)
				if nr < 0 || nr >= int64(cell.MaxRows) || nc < 0 || nc >= int64(cell.MaxCols) {
					return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}, true
				}
				return []rewriteEdit{{fullRefStart(work, a), refEnd(a), qual + formatRefParts(absCol, absRow, nr, nc)}}, true
			}
			if !inside(a) || !inside(b) {
				return nil, false
			}
			absColA, absRowA := refAbs(a.Text)
			absColB, absRowB := refAbs(b.Text)
			aRow := int64(dstRow) + int64(a.Coord.Row()-r1)
			aCol := int64(dstCol) + int64(a.Coord.Col()-c1)
			bRow := int64(dstRow) + int64(b.Coord.Row()-r1)
			bCol := int64(dstCol) + int64(b.Coord.Col()-c1)
			if aRow < 0 || aRow >= int64(cell.MaxRows) || aCol < 0 || aCol >= int64(cell.MaxCols) ||
				bRow < 0 || bRow >= int64(cell.MaxRows) || bCol < 0 || bCol >= int64(cell.MaxCols) {
				return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
			}
			bStart := b.Pos
			if b.HasSheet {
				bStart = fullRefStart(work, b)
			}
			return []rewriteEdit{
				{fullRefStart(work, a), refEnd(a), qual + formatRefParts(absColA, absRowA, aRow, aCol)},
				{bStart, refEnd(b), formatRefParts(absColB, absRowB, bRow, bCol)},
			}, true
		},
	})
}

// RewriteMovedFormula rewrites a formula that itself moves from srcSheet to
// dstSheet as part of a cut/paste. References inside the moved rectangle are
// translated to the destination coordinates (unqualified for the new sheet);
// unqualified references to other cells that remain on srcSheet gain a srcName
// qualifier so they keep pointing at the source sheet.
func RewriteMovedFormula(text string, srcSheet, dstSheet uint16, srcName, dstName string, sheets SheetResolver, r1, c1, r2, c2 uint32, dstRow, dstCol uint32, opts ...RewriteOption) (string, error) {
	if srcSheet == dstSheet {
		dr := int(dstRow) - int(r1)
		dc := int(dstCol) - int(c1)
		return RewriteMove(text, srcSheet, srcSheet, sheets, r1, c1, r2, c2, dr, dc, opts...)
	}
	cfg := applyRewriteOptions(opts)
	srcQual := sheetQualifier(srcName)
	ctxSrcQual := srcQual
	if cfg.ctx != nil && strings.TrimSpace(cfg.ctx.SourceSheetName) != "" {
		ctxSrcQual = sheetQualifier(cfg.ctx.SourceSheetName)
	}
	return rewriteFormula(text, srcSheet, sheets, cfg, rewriteCallbacks{
		ref: func(work string, a Token, single bool, b Token) ([]rewriteEdit, bool) {
			if is3DRef(a, b, single) {
				return nil, false
			}
			sh := effectiveRefSheet(a, b, single, srcSheet)
			if sh != srcSheet {
				return nil, false
			}
			if a.wholeCol || a.wholeRow {
				if a.wholeCol {
					if wholeInsideCol(a, r1, c1, r2, c2) {
						n1 := int64(dstCol) + int64(a.Coord.Col()-c1)
						n2 := int64(dstCol) + int64(a.Coord2.Col()-c1)
						if n1 < 0 || n1 >= int64(cell.MaxCols) || n2 < 0 || n2 >= int64(cell.MaxCols) {
							return wholeRefError(work, a), true
						}
						return rewriteWholeEdits(work, a,
							formatWholeCol(a.wholeAbs1, uint32(n1)),
							formatWholeCol(a.wholeAbs2, uint32(n2)), a.HasSheet, ""), true
					}
				} else if wholeInsideRow(a, r1, c1, r2, c2) {
					n1 := int64(dstRow) + int64(a.Coord.Row()-r1)
					n2 := int64(dstRow) + int64(a.Coord2.Row()-r1)
					if n1 < 0 || n1 >= int64(cell.MaxRows) || n2 < 0 || n2 >= int64(cell.MaxRows) {
						return wholeRefError(work, a), true
					}
					return rewriteWholeEdits(work, a,
						formatWholeRow(a.wholeAbs1, uint32(n1)),
						formatWholeRow(a.wholeAbs2, uint32(n2)), a.HasSheet, ""), true
				}
				if a.HasSheet {
					return nil, false
				}
				return []rewriteEdit{{a.Pos, a.Pos, srcQual}}, true
			}
			inside := func(t Token) bool {
				return t.Coord.Row() >= r1 && t.Coord.Row() <= r2 && t.Coord.Col() >= c1 && t.Coord.Col() <= c2
			}
			if single {
				if !inside(a) {
					if a.HasSheet {
						return nil, false
					}
					absCol, absRow := refAbs(a.Text)
					return []rewriteEdit{{a.Pos, refEnd(a), srcQual + formatRefParts(absCol, absRow, int64(a.Coord.Row()), int64(a.Coord.Col()))}}, true
				}
				absCol, absRow := refAbs(a.Text)
				nr := int64(dstRow) + int64(a.Coord.Row()-r1)
				nc := int64(dstCol) + int64(a.Coord.Col()-c1)
				if nr < 0 || nr >= int64(cell.MaxRows) || nc < 0 || nc >= int64(cell.MaxCols) {
					return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}, true
				}
				return []rewriteEdit{{fullRefStart(work, a), refEnd(a), formatRefParts(absCol, absRow, nr, nc)}}, true
			}
			if inside(a) && inside(b) {
				absColA, absRowA := refAbs(a.Text)
				absColB, absRowB := refAbs(b.Text)
				aRow := int64(dstRow) + int64(a.Coord.Row()-r1)
				aCol := int64(dstCol) + int64(a.Coord.Col()-c1)
				bRow := int64(dstRow) + int64(b.Coord.Row()-r1)
				bCol := int64(dstCol) + int64(b.Coord.Col()-c1)
				if aRow < 0 || aRow >= int64(cell.MaxRows) || aCol < 0 || aCol >= int64(cell.MaxCols) ||
					bRow < 0 || bRow >= int64(cell.MaxRows) || bCol < 0 || bCol >= int64(cell.MaxCols) {
					return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
				}
				bStart := b.Pos
				if b.HasSheet {
					bStart = fullRefStart(work, b)
				}
				return []rewriteEdit{
					{fullRefStart(work, a), refEnd(a), formatRefParts(absColA, absRowA, aRow, aCol)},
					{bStart, refEnd(b), formatRefParts(absColB, absRowB, bRow, bCol)},
				}, true
			}
			if a.HasSheet || b.HasSheet {
				return nil, false
			}
			return []rewriteEdit{{a.Pos, refEnd(a), srcQual + work[a.Pos:refEnd(a)]}}, true
		},
		structRef: func(tok Token) []rewriteEdit { return structRefQualify(tok, cfg.ctx) },
		name: func(_ string, tok Token, isCall bool) []rewriteEdit {
			if isCall || tok.HasSheet || tok.HasExt || cfg.ctx == nil || len(cfg.ctx.LocalNames) == 0 {
				return nil
			}
			if !cfg.ctx.LocalNames[strings.ToLower(tok.Text)] {
				return nil
			}
			return []rewriteEdit{{tok.Pos, tok.Pos, ctxSrcQual}}
		},
	})
}

func sheetNameSimple(name string) bool {
	if len(name) == 0 {
		return false
	}
	c0 := name[0]
	if !((c0 >= 'A' && c0 <= 'Z') || (c0 >= 'a' && c0 <= 'z') || c0 == '_') {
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

func sheetQualifier(name string) string {
	if sheetNameSimple(name) {
		return name + "!"
	}
	return "'" + strings.ReplaceAll(name, "'", "''") + "'!"
}

// sheetSpanQualifier formats a 3D sheet-span prefix. Excel wraps the whole
// "First:Last" pair in quotes when either sheet name needs quoting.
func sheetSpanQualifier(n1, n2 string) string {
	if n1 == n2 {
		return sheetQualifier(n1)
	}
	if sheetNameSimple(n1) && sheetNameSimple(n2) {
		return n1 + ":" + n2 + "!"
	}
	esc := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	return "'" + esc(n1) + ":" + esc(n2) + "'!"
}

func structRefRemoved(tok Token, ctx *RewriteContext) []rewriteEdit {
	if ctx == nil {
		return nil
	}
	sr, err := parseStructRef(tok.Text)
	if err != nil {
		return nil
	}
	table := strings.ToLower(strings.TrimSpace(sr.Table))
	if table == "" {
		table = strings.ToLower(strings.TrimSpace(ctx.ActiveTable))
	}
	if table == "" {
		return nil
	}
	removed := ctx.RemovedTables != nil && ctx.RemovedTables[table]
	if !removed && len(ctx.RemovedColumns) > 0 {
		if cols := ctx.RemovedColumns[table]; len(cols) > 0 {
			if sr.Column != "" && cols[strings.ToLower(sr.Column)] {
				removed = true
			}
			if sr.Column2 != "" && cols[strings.ToLower(sr.Column2)] {
				removed = true
			}
		}
	}
	if !removed {
		return nil
	}
	return []rewriteEdit{{tok.Pos, tok.Pos + len(tok.Text), "#REF!"}}
}

func structRefQualify(tok Token, ctx *RewriteContext) []rewriteEdit {
	if ctx == nil || strings.TrimSpace(ctx.QualifyTable) == "" {
		return nil
	}
	sr, err := parseStructRef(tok.Text)
	if err != nil {
		return nil
	}
	if strings.TrimSpace(sr.Table) != "" {
		return nil
	}
	return []rewriteEdit{{tok.Pos, tok.Pos, ctx.QualifyTable}}
}

func bareTableRemoved(tok Token, ctx *RewriteContext) []rewriteEdit {
	if ctx == nil || len(ctx.RemovedTables) == 0 || tok.Kind != TokIdent || tok.HasSheet || tok.HasExt {
		return nil
	}
	name := strings.ToLower(strings.TrimSpace(tok.Text))
	if name == "" || !ctx.RemovedTables[name] {
		return nil
	}
	if ctx.KnownNames != nil && ctx.KnownNames[name] {
		return nil
	}
	return []rewriteEdit{{tok.Pos, tok.Pos + len(tok.Text), "#REF!"}}
}

func deleteSheetQualifiedNameEdits(work string, tok Token, isCall bool, deleted uint16, sheets SheetResolver) []rewriteEdit {
	if isCall || !tok.HasSheet || tok.HasExt {
		return nil
	}
	lo, hi := tok.Sheet, tok.Sheet
	if tok.HasSheetSpan {
		hi = tok.SheetEnd
	}
	if lo > hi {
		lo, hi = hi, lo
	}
	if deleted < lo || deleted > hi {
		return nil
	}
	refErr := func() []rewriteEdit {
		return []rewriteEdit{{qualifierStart(work, tok.Pos), tok.Pos + len(tok.Text), "#REF!"}}
	}
	if tok.HasSheetSpan {
		newLo, newHi, ok := deleteSheetSpan(lo, hi, deleted)
		if !ok {
			return refErr()
		}
		if deleted != lo && deleted != hi {
			return nil
		}
		qual, ok := rewriteSpanQualifier(sheets, newLo, newHi)
		if !ok {
			return refErr()
		}
		return []rewriteEdit{{qualifierStart(work, tok.Pos), tok.Pos, qual}}
	}
	return refErr()
}

func lexRewriteTokens(work string, formulaSheet uint16, sheets SheetResolver, tolerant bool) ([]Token, error) {
	lex, err := NewLexerWithSheets(work, formulaSheet, sheets)
	if err != nil {
		return nil, err
	}
	var toks []Token
	for {
		save := lex.pos
		tok, err := lex.Next()
		if err != nil {
			if !tolerant {
				return nil, err
			}
			if save >= len(work) {
				break
			}
			switch work[save] {
			case '"', '\'':
				// Unterminated string or quoted sheet: leave the remainder
				// untouched rather than rewriting text inside it.
				return toks, nil
			}
			lex.pos = save + 1
			continue
		}
		if tok.Kind == TokEOF {
			break
		}
		toks = append(toks, tok)
	}
	return toks, nil
}

// rewriteFormula tokenizes text, computes edits through callbacks, and applies
// them while preserving the optional leading '=' and all non-reference text.
func rewriteFormula(text string, formulaSheet uint16, sheets SheetResolver, cfg rewriteOptions, cb rewriteCallbacks) (string, error) {
	prefix := ""
	work := text
	if strings.HasPrefix(work, "=") {
		prefix = "="
		work = work[1:]
	}
	toks, err := lexRewriteTokens(work, formulaSheet, sheets, cfg.tolerant)
	if err != nil {
		return "", err
	}
	edits, err := rewriteRefs(work, toks, formulaSheet, cfg.ctx, cb)
	if err != nil {
		return "", err
	}
	if len(edits) == 0 {
		return text, nil
	}
	var b strings.Builder
	b.WriteString(prefix)
	last := 0
	for _, e := range edits {
		if e.start < last || e.end < e.start || e.end > len(work) {
			return "", fmt.Errorf("formula: overlapping reference rewrite")
		}
		b.WriteString(work[last:e.start])
		b.WriteString(e.text)
		last = e.end
	}
	b.WriteString(work[last:])
	out := b.String()
	if len(out) > MaxFormulaChars+len(prefix) {
		return "", fmt.Errorf("formula: rewritten formula exceeds %d characters", MaxFormulaChars)
	}
	return out, nil
}

// rewriteRefs walks the token stream and dispatches cell references, whole
// row/column ranges, structured references, and names to the callbacks.
func rewriteRefs(work string, toks []Token, formulaSheet uint16, ctx *RewriteContext, cb rewriteCallbacks) ([]rewriteEdit, error) {
	var edits []rewriteEdit
	consumeHash := func(next int, es []rewriteEdit) []rewriteEdit {
		if len(es) == 0 || next >= len(toks) || toks[next].Kind != TokHash {
			return es
		}
		last := &es[len(es)-1]
		if last.text == "#REF!" && last.end == toks[next].Pos {
			last.end = toks[next].Pos + len(toks[next].Text)
		}
		return es
	}
	hasBinders := false
	if cb.name != nil {
		for i := 0; i+1 < len(toks); i++ {
			if toks[i].Kind == TokIdent && !toks[i].HasSheet && !toks[i].HasExt &&
				(toks[i].Text == "LET" || toks[i].Text == "LAMBDA") && toks[i+1].Kind == TokLParen {
				hasBinders = true
				break
			}
		}
	}
	for i := 0; i < len(toks); {
		if whole, consume, ok := recognizeWholeRef(toks, i, formulaSheet); ok {
			if !whole.HasExt && cb.ref != nil {
				es, _ := cb.ref(work, whole, false, whole)
				es = consumeHash(i+consume, es)
				edits = append(edits, es...)
			}
			i += consume
			continue
		}
		tok := toks[i]
		switch tok.Kind {
		case TokStructRef:
			if cb.structRef != nil {
				if es := cb.structRef(tok); len(es) > 0 {
					edits = append(edits, es...)
				}
			}
			i++
			continue
		case TokIdent:
			if tok.HasExt {
				i++
				continue
			}
			nextIsCall := i+1 < len(toks) && toks[i+1].Kind == TokLParen
			if cb.name != nil && (tok.HasSheet || (!nextIsCall && !hasBinders)) {
				if es := cb.name(work, tok, nextIsCall); len(es) > 0 {
					edits = append(edits, es...)
				}
			}
			i++
			continue
		case TokRef:
			if tok.HasExt {
				// External workbook references are host-resolved and preserved
				// verbatim by structural edits.
				if i+2 < len(toks) && toks[i+1].Kind == TokColon && toks[i+2].Kind == TokRef {
					i += 3
				} else {
					i++
				}
				continue
			}
			if i+2 < len(toks) && toks[i+1].Kind == TokColon && toks[i+2].Kind == TokRef {
				if cb.ref != nil {
					es, _ := cb.ref(work, tok, false, toks[i+2])
					es = consumeHash(i+3, es)
					edits = append(edits, es...)
				}
				i += 3
				continue
			}
			if cb.ref != nil {
				es, _ := cb.ref(work, tok, true, tok)
				es = consumeHash(i+1, es)
				edits = append(edits, es...)
			}
			i++
			continue
		default:
			i++
		}
	}
	return edits, nil
}

// refSheetSpan reports the inclusive sheet-id span covered by a reference.
func refSheetSpan(a, b Token, single bool, formulaSheet uint16) (uint16, uint16) {
	if single {
		if a.HasSheet {
			if a.HasSheetSpan {
				return a.Sheet, a.SheetEnd
			}
			return a.Sheet, a.Sheet
		}
		return formulaSheet, formulaSheet
	}
	if a.HasSheet {
		if a.HasSheetSpan {
			return a.Sheet, a.SheetEnd
		}
		if b.HasSheet {
			return a.Sheet, b.Sheet
		}
		return a.Sheet, a.Sheet
	}
	if b.HasSheet {
		if b.HasSheetSpan {
			return b.Sheet, b.SheetEnd
		}
		return b.Sheet, b.Sheet
	}
	return formulaSheet, formulaSheet
}

func is3DRef(a, b Token, single bool) bool {
	if single {
		return a.HasSheetSpan
	}
	if a.HasSheetSpan || b.HasSheetSpan {
		return true
	}
	return a.HasSheet && b.HasSheet && a.Sheet != b.Sheet
}

func refTouchesSheet(a, b Token, single bool, formulaSheet, target uint16) bool {
	lo, hi := refSheetSpan(a, b, single, formulaSheet)
	if lo > hi {
		lo, hi = hi, lo
	}
	return target >= lo && target <= hi
}

// deleteSheetSpan adjusts a sheet-id span around a deleted sheet. ok is false
// when the span consisted only of the deleted sheet.
func deleteSheetSpan(lo, hi, deleted uint16) (uint16, uint16, bool) {
	if deleted < lo || deleted > hi {
		return lo, hi, true
	}
	if lo == hi {
		return 0, 0, false
	}
	if deleted == lo {
		return lo + 1, hi, true
	}
	if deleted == hi {
		return lo, hi - 1, true
	}
	return lo, hi, true
}

// rewriteSpanQualifier builds the new 3D qualifier for span endpoints newLo
// and newHi using the pre-delete resolver's sheet names.
func rewriteSpanQualifier(sheets SheetResolver, newLo, newHi uint16) (string, bool) {
	namer, ok := sheets.(SheetNameResolver)
	if !ok {
		return "", false
	}
	n1, n2 := namer.SheetName(newLo), namer.SheetName(newHi)
	if n1 == "" || n2 == "" {
		return "", false
	}
	return sheetSpanQualifier(n1, n2), true
}

func effectiveRefSheet(a, b Token, single bool, formulaSheet uint16) uint16 {
	if single {
		if a.HasSheet {
			return a.Sheet
		}
		return formulaSheet
	}
	if a.HasSheet {
		return a.Sheet
	}
	if b.HasSheet {
		return b.Sheet
	}
	return formulaSheet
}

func refEnd(tok Token) int { return tok.Pos + len(tok.Text) }

// fullRefStart returns the start of a reference token including any sheet
// qualifier prefix, so replacing it with #REF! removes the qualifier too.
func fullRefStart(work string, tok Token) int {
	if !tok.HasSheet {
		return tok.Pos
	}
	return qualifierStart(work, tok.Pos)
}

func fullRangeStart(work string, a, _ Token) int {
	if a.HasSheet {
		return qualifierStart(work, a.Pos)
	}
	return a.Pos
}

// qualifierStart scans backwards from a reference's A1 text to include
// "Sheet!", "'My Sheet'!", or 3D "Sheet1:Sheet3!" / "'S 1:S 3'!" qualifiers.
func qualifierStart(work string, refPos int) int {
	i := refPos - 1
	for i >= 0 && (work[i] == ' ' || work[i] == '\t') {
		i--
	}
	if i < 0 || work[i] != '!' {
		return refPos
	}
	i--
	start, ok := scanSheetNameBack(work, i)
	if !ok {
		return refPos
	}
	j := start - 1
	for j >= 0 && (work[j] == ' ' || work[j] == '\t') {
		j--
	}
	if j >= 0 && work[j] == ':' {
		j--
		for j >= 0 && (work[j] == ' ' || work[j] == '\t') {
			j--
		}
		if s2, ok := scanSheetNameBack(work, j); ok {
			start = s2
		}
	}
	return start
}

// scanSheetNameBack scans a quoted or unquoted sheet name ending at index i
// and returns its start index.
func scanSheetNameBack(work string, i int) (int, bool) {
	if i < 0 || i >= len(work) {
		return 0, false
	}
	if work[i] == '\'' {
		j := i - 1
		for j >= 0 {
			if work[j] == '\'' {
				if j-1 >= 0 && work[j-1] == '\'' {
					j -= 2
					continue
				}
				return j, true
			}
			j--
		}
		return 0, false
	}
	j := i
	for j >= 0 && isSheetNameChar(work[j]) {
		j--
	}
	if j == i {
		return 0, false
	}
	return j + 1, true
}

func isSheetNameChar(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '.'
}

func refAbs(text string) (absCol, absRow bool) {
	if strings.HasPrefix(text, "$") {
		absCol = true
		text = text[1:]
	}
	if strings.IndexByte(text, '$') >= 0 {
		absRow = true
	}
	return absCol, absRow
}

func formatRefParts(absCol, absRow bool, row, col int64) string {
	var b strings.Builder
	if absCol {
		b.WriteByte('$')
	}
	b.WriteString(cell.ColumnName(uint32(col)))
	if absRow {
		b.WriteByte('$')
	}
	b.WriteString(strconv.FormatInt(row+1, 10))
	return b.String()
}

func minMax(a, b int64) (int64, int64) {
	if a <= b {
		return a, b
	}
	return b, a
}

func orderPair(forward bool, lo, hi int64) (int64, int64) {
	if forward {
		return lo, hi
	}
	return hi, lo
}

// deleteSpan transforms an inclusive [lo,hi] coordinate span for a deletion of
// [delLo,delHi] of length count. ok is false when the whole span is deleted.
func deleteSpan(lo, hi, delLo, delHi, count int64) (int64, int64, bool) {
	if hi < delLo {
		return lo, hi, true
	}
	if lo > delHi {
		return lo - count, hi - count, true
	}
	if lo >= delLo && hi <= delHi {
		return 0, 0, false
	}
	if lo < delLo && hi > delHi {
		return lo, hi - count, true
	}
	if lo < delLo {
		return lo, delLo - 1, true
	}
	// lo is inside the deleted span and hi lies past it.
	return delLo, hi - count, true
}
