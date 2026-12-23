package storage

import "math/bits"

// ColumnKey identifies a worksheet column for columnar segment storage.
type ColumnKey struct {
	Sheet uint16
	Col   uint32
}

// ColumnSegment is a promoted vertical run of numeric/empty cells in one
// column. Values is indexed by row - StartRow and ValidMask marks which rows
// hold numeric values (populated numeric) versus empty holes.
type ColumnSegment struct {
	StartRow  int32
	EndRow    int32
	Values    []float64
	ValidMask []uint64
}

// Len returns the number of rows covered by the segment.
func (s *ColumnSegment) Len() int {
	if s.EndRow < s.StartRow {
		return 0
	}
	return int(s.EndRow-s.StartRow) + 1
}

// ContainsRow reports whether row lies in [StartRow, EndRow].
func (s *ColumnSegment) ContainsRow(row uint32) bool {
	r := int64(row)
	return r >= int64(s.StartRow) && r <= int64(s.EndRow)
}

// Index returns the Values/mask index for row, or -1 when row is outside.
func (s *ColumnSegment) Index(row uint32) int {
	if !s.ContainsRow(row) {
		return -1
	}
	return int(int64(row) - int64(s.StartRow))
}

// IsValidIndex reports whether the slot at idx holds a numeric value.
func (s *ColumnSegment) IsValidIndex(idx int) bool {
	return s.ValidMask[idx>>6]&(uint64(1)<<uint(idx&63)) != 0
}

// At returns the numeric value at row and whether the slot is populated.
func (s *ColumnSegment) At(row uint32) (float64, bool) {
	idx := s.Index(row)
	if idx < 0 || !s.IsValidIndex(idx) {
		return 0, false
	}
	return s.Values[idx], true
}

// SetNumeric stores a numeric value at row.
func (s *ColumnSegment) SetNumeric(row uint32, v float64) bool {
	idx := s.Index(row)
	if idx < 0 {
		return false
	}
	s.Values[idx] = v
	s.ValidMask[idx>>6] |= uint64(1) << uint(idx&63)
	return true
}

// ClearRow marks row as an empty hole.
func (s *ColumnSegment) ClearRow(row uint32) bool {
	idx := s.Index(row)
	if idx < 0 {
		return false
	}
	s.Values[idx] = 0
	s.ValidMask[idx>>6] &^= uint64(1) << uint(idx&63)
	return true
}

// NumericCount returns the number of populated numeric slots.
func (s *ColumnSegment) NumericCount() int {
	n := 0
	for _, w := range s.ValidMask {
		n += bits.OnesCount64(w)
	}
	return n
}

// Clone deep-copies the segment.
func (s *ColumnSegment) Clone() *ColumnSegment {
	out := &ColumnSegment{
		StartRow:  s.StartRow,
		EndRow:    s.EndRow,
		Values:    append([]float64(nil), s.Values...),
		ValidMask: append([]uint64(nil), s.ValidMask...),
	}
	return out
}

// Slice returns a new segment covering [startRow, endRow] within s (copying
// values and mask bits). It returns nil when the range is empty or invalid.
func (s *ColumnSegment) Slice(startRow, endRow int32) *ColumnSegment {
	if startRow < s.StartRow {
		startRow = s.StartRow
	}
	if endRow > s.EndRow {
		endRow = s.EndRow
	}
	if endRow < startRow {
		return nil
	}
	n := int(endRow-startRow) + 1
	out := &ColumnSegment{
		StartRow:  startRow,
		EndRow:    endRow,
		Values:    make([]float64, n),
		ValidMask: make([]uint64, (n+63)/64),
	}
	base := int(startRow - s.StartRow)
	for i := 0; i < n; i++ {
		if s.IsValidIndex(base + i) {
			out.Values[i] = s.Values[base+i]
			out.ValidMask[i>>6] |= uint64(1) << uint(i&63)
		}
	}
	return out
}

// AllValidInRange reports whether every slot in [start, end] (indexes into
// Values) is populated.
func (s *ColumnSegment) AllValidInRange(start, end int) bool {
	if start < 0 || end >= len(s.Values) || end < start {
		return false
	}
	mask := s.ValidMask
	firstWord := start >> 6
	lastWord := end >> 6
	if firstWord == lastWord {
		bitsN := uint(end-start) + 1
		want := uint64(1)<<bitsN - 1
		if bitsN == 64 {
			want = ^uint64(0)
		}
		return mask[firstWord]&(want<<uint(start&63)) == want<<uint(start&63)
	}
	if start&63 != 0 {
		want := ^uint64(0) << uint(start&63)
		if mask[firstWord]&want != want {
			return false
		}
		firstWord++
	}
	for w := firstWord; w < lastWord; w++ {
		if mask[w] != ^uint64(0) {
			return false
		}
	}
	lastBits := uint(end&63) + 1
	if lastBits == 64 {
		return true
	}
	want := uint64(1)<<lastBits - 1
	return mask[lastWord]&want == want
}
