package cell

import "strings"

// Excel grid limits (2^20 rows x 2^14 columns).
const (
	MaxRows   = 1 << 20
	MaxCols   = 1 << 14
	MaxSheets = 1 << 16
)

// Coord is a 50-bit pure cell coordinate: [63..50]=0, [49..34]=Sheet,
// [33..14]=Row, [13..0]=Col. Only immutable spatial coordinates are packed
// here; per-cell runtime flags live in tile bitsets, never in the key.
type Coord uint64

const (
	coordColBits   = 14
	coordRowBits   = 20
	coordSheetBits = 16

	coordRowShift   = coordColBits
	coordSheetShift = coordColBits + coordRowBits

	coordColMask   = uint64(1)<<coordColBits - 1
	coordRowMask   = uint64(1)<<coordRowBits - 1
	coordSheetMask = uint64(1)<<coordSheetBits - 1
)

// MakeCoord packs a coordinate. It panics if row/col are out of bounds,
// because an out-of-bounds coordinate is an engine invariant violation, not a
// recoverable spreadsheet error (formula-level out-of-range refs yield #REF!
// before reaching here).
func MakeCoord(sheet uint16, row, col uint32) Coord {
	if row >= MaxRows || col >= MaxCols {
		panic("cell: coordinate out of bounds")
	}
	return Coord(uint64(sheet)<<coordSheetShift |
		uint64(row)<<coordRowShift |
		uint64(col))
}

// Sheet returns the 0-based sheet id.
func (c Coord) Sheet() uint16 { return uint16((uint64(c) >> coordSheetShift) & coordSheetMask) }

// Row returns the 0-based row.
func (c Coord) Row() uint32 { return uint32((uint64(c) >> coordRowShift) & coordRowMask) }

// Col returns the 0-based column.
func (c Coord) Col() uint32 { return uint32(uint64(c) & coordColMask) }

// IsCanonical reports whether the 14 high bits are zero.
func (c Coord) IsCanonical() bool { return uint64(c)>>(coordSheetShift+coordSheetBits) == 0 }

// ColumnIndex converts a column name (A..XFD, case-insensitive) to a 0-based
// index using bijective base-26.
func ColumnIndex(name string) (uint32, bool) {
	if len(name) == 0 || len(name) > 3 {
		return 0, false
	}
	var n uint32
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c < 'A' || c > 'Z' {
			return 0, false
		}
		n = n*26 + uint32(c-'A'+1)
	}
	if n == 0 || n-1 >= MaxCols {
		return 0, false
	}
	return n - 1, true
}

// ColumnName converts a 0-based column index to its A1 column name.
func ColumnName(col uint32) string {
	col++
	var buf [3]byte
	i := len(buf)
	for col > 0 {
		col--
		i--
		buf[i] = byte('A' + col%26)
		col /= 26
	}
	return string(buf[i:])
}

// ParseA1 parses an A1-style reference (e.g. "B7", "$A$1") on the given sheet.
// Absolute markers ($) are accepted and ignored; sheet qualifiers are not
// handled here (see the formula lexer).
func ParseA1(s string, sheet uint16) (Coord, bool) {
	if s == "" {
		return 0, false
	}
	// Strip absolute markers.
	if strings.IndexByte(s, '$') >= 0 {
		b := make([]byte, 0, len(s))
		for i := 0; i < len(s); i++ {
			if s[i] != '$' {
				b = append(b, s[i])
			}
		}
		s = string(b)
	}

	i := 0
	for i < len(s) && isAlpha(s[i]) {
		i++
	}
	if i == 0 || i == len(s) {
		return 0, false
	}
	col, ok := ColumnIndex(s[:i])
	if !ok {
		return 0, false
	}

	var row uint64
	for j := i; j < len(s); j++ {
		if s[j] < '0' || s[j] > '9' {
			return 0, false
		}
		row = row*10 + uint64(s[j]-'0')
		if row > MaxRows {
			return 0, false
		}
	}
	if row == 0 {
		return 0, false
	}
	return MakeCoord(sheet, uint32(row-1), col), true
}

func isAlpha(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}
