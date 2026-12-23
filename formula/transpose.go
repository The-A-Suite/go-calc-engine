package formula

import (
	"github.com/The-A-Suite/go-calc-engine/cell"
)

// TransposeFormula rewrites fully relative A1 references in src for a
// copy-transpose from source cell (srcRow, srcCol) to destination cell
// (dstRow, dstCol). Fully relative references swap row and column axes: a
// relative row offset becomes a relative column offset (and vice versa), range
// orientations swap, and whole column references become whole row references.
// Absolute and mixed references are not transposed: their absolute components
// stay fixed while any relative component receives the normal copy offset
// (destination minus source). References that fall outside the worksheet become
// #REF!. The leading '=' is preserved.
func TransposeFormula(src string, sheet uint16, sheets SheetResolver, srcRow, srcCol, dstRow, dstCol int) (string, error) {
	rowDelta := int64(dstRow) - int64(srcRow)
	colDelta := int64(dstCol) - int64(srcCol)
	return rewriteFormula(src, sheet, sheets, rewriteOptions{}, rewriteCallbacks{
		ref: func(work string, a Token, single bool, b Token) ([]rewriteEdit, bool) {
			if a.wholeCol || a.wholeRow {
				if a.wholeCol {
					if a.wholeAbs1 || a.wholeAbs2 {
						toCol := func(abs bool, col uint32) (string, bool) {
							c := int64(col)
							if !abs {
								c += colDelta
							}
							if c < 0 || c >= int64(cell.MaxCols) {
								return "", false
							}
							return formatWholeCol(abs, uint32(c)), true
						}
						aText, ok1 := toCol(a.wholeAbs1, a.Coord.Col())
						bText, ok2 := toCol(a.wholeAbs2, a.Coord2.Col())
						if !ok1 || !ok2 {
							return wholeRefError(work, a), true
						}
						return rewriteWholeEdits(work, a, aText, bText, false, ""), true
					}
					toRow := func(col uint32) (string, bool) {
						row := int64(dstRow) + int64(col) - int64(srcCol)
						if row < 0 || row >= int64(cell.MaxRows) {
							return "", false
						}
						return formatWholeRow(false, uint32(row)), true
					}
					aText, ok1 := toRow(a.Coord.Col())
					bText, ok2 := toRow(a.Coord2.Col())
					if !ok1 || !ok2 {
						return wholeRefError(work, a), true
					}
					return rewriteWholeEdits(work, a, aText, bText, false, ""), true
				}
				if a.wholeAbs1 || a.wholeAbs2 {
					toRow := func(abs bool, row uint32) (string, bool) {
						r := int64(row)
						if !abs {
							r += rowDelta
						}
						if r < 0 || r >= int64(cell.MaxRows) {
							return "", false
						}
						return formatWholeRow(abs, uint32(r)), true
					}
					aText, ok1 := toRow(a.wholeAbs1, a.Coord.Row())
					bText, ok2 := toRow(a.wholeAbs2, a.Coord2.Row())
					if !ok1 || !ok2 {
						return wholeRefError(work, a), true
					}
					return rewriteWholeEdits(work, a, aText, bText, false, ""), true
				}
				toCol := func(row uint32) (string, bool) {
					col := int64(dstCol) + int64(row) - int64(srcRow)
					if col < 0 || col >= int64(cell.MaxCols) {
						return "", false
					}
					return formatWholeCol(false, uint32(col)), true
				}
				aText, ok1 := toCol(a.Coord.Row())
				bText, ok2 := toCol(a.Coord2.Row())
				if !ok1 || !ok2 {
					return wholeRefError(work, a), true
				}
				return rewriteWholeEdits(work, a, aText, bText, false, ""), true
			}

			mapPoint := func(t Token) (row, col int64, absCol, absRow, ok bool) {
				absCol, absRow = refAbs(t.Text)
				oldRow, oldCol := int64(t.Coord.Row()), int64(t.Coord.Col())
				if !absCol && !absRow {
					// Fully relative references swap axes.
					row = int64(dstRow) + oldCol - int64(srcCol)
					col = int64(dstCol) + oldRow - int64(srcRow)
				} else {
					// Absolute/mixed references copy normally: absolute
					// components stay fixed, relative components shift by the
					// row/column destination delta.
					row, col = oldRow, oldCol
					if !absRow {
						row += rowDelta
					}
					if !absCol {
						col += colDelta
					}
				}
				if row < 0 || row >= int64(cell.MaxRows) || col < 0 || col >= int64(cell.MaxCols) {
					return 0, 0, false, false, false
				}
				return row, col, absCol, absRow, true
			}

			if single {
				row, col, absCol, absRow, ok := mapPoint(a)
				if !ok {
					return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}, true
				}
				return []rewriteEdit{{a.Pos, refEnd(a), formatRefParts(absCol, absRow, row, col)}}, true
			}
			aRow, aCol, aAbsCol, aAbsRow, okA := mapPoint(a)
			bRow, bCol, bAbsCol, bAbsRow, okB := mapPoint(b)
			if !okA || !okB {
				return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
			}
			bStart := b.Pos
			if b.HasSheet {
				bStart = fullRefStart(work, b)
			}
			return []rewriteEdit{
				{a.Pos, refEnd(a), formatRefParts(aAbsCol, aAbsRow, aRow, aCol)},
				{bStart, refEnd(b), formatRefParts(bAbsCol, bAbsRow, bRow, bCol)},
			}, true
		},
	})
}
