// Package columnar provides a small, zero-dependency typed column store for
// structured analytics alongside the spreadsheet grid. It supports nullable
// numeric/bool/string columns, filtering/projection/take/sort, column
// aggregates, and grouped aggregations with stable first-seen group order.
package columnar

// Kind identifies a column's physical value type.
type Kind uint8

const (
	// KindNumber stores float64 values (matching Excel's numeric model).
	KindNumber Kind = iota
	// KindBool stores boolean values.
	KindBool
	// KindString stores string values.
	KindString
)

// String returns the kind name.
func (k Kind) String() string {
	switch k {
	case KindNumber:
		return "number"
	case KindBool:
		return "bool"
	case KindString:
		return "string"
	}
	return "unknown"
}

// Column is an immutable, nullable typed column.
type Column struct {
	name  string
	kind  Kind
	n     int
	valid []uint64 // bit i == 1 when row i is non-null
	nums  []float64
	bools []bool
	strs  []string
}

// Name returns the column name.
func (c *Column) Name() string { return c.name }

// Kind returns the column's physical type.
func (c *Column) Kind() Kind { return c.kind }

// Len returns the number of rows, including nulls.
func (c *Column) Len() int { return c.n }

// NullCount returns the number of null entries.
func (c *Column) NullCount() int {
	count := 0
	for i := 0; i < c.n; i++ {
		if c.IsNull(i) {
			count++
		}
	}
	return count
}

func (c *Column) isValid(row int) bool {
	if row < 0 || row >= c.n {
		return false
	}
	word := row >> 6
	if word >= len(c.valid) {
		return false
	}
	return c.valid[word]&(uint64(1)<<uint(row&63)) != 0
}

// IsNull reports whether row is null (or out of range).
func (c *Column) IsNull(row int) bool { return !c.isValid(row) }

// Number returns the numeric value at row and whether it is non-null. For
// non-number columns it returns (0, false).
func (c *Column) Number(row int) (float64, bool) {
	if c.kind != KindNumber || !c.isValid(row) {
		return 0, false
	}
	return c.nums[row], true
}

// Bool returns the boolean value at row and whether it is non-null. For
// non-bool columns it returns (false, false).
func (c *Column) Bool(row int) (bool, bool) {
	if c.kind != KindBool || !c.isValid(row) {
		return false, false
	}
	return c.bools[row], true
}

// String returns the string value at row and whether it is non-null. For
// non-string columns it returns ("", false).
func (c *Column) String(row int) (string, bool) {
	if c.kind != KindString || !c.isValid(row) {
		return "", false
	}
	return c.strs[row], true
}

// Builder accumulates a nullable column of one physical kind.
type Builder struct {
	name  string
	kind  Kind
	n     int
	valid []uint64
	nums  []float64
	bools []bool
	strs  []string
}

// NewNumberBuilder starts a numeric column builder.
func NewNumberBuilder(name string) *Builder {
	return &Builder{name: name, kind: KindNumber}
}

// NewBoolBuilder starts a boolean column builder.
func NewBoolBuilder(name string) *Builder {
	return &Builder{name: name, kind: KindBool}
}

// NewStringBuilder starts a string column builder.
func NewStringBuilder(name string) *Builder {
	return &Builder{name: name, kind: KindString}
}

func (b *Builder) setValid(row int) {
	word := row >> 6
	if word >= len(b.valid) {
		b.valid = append(b.valid, make([]uint64, word+1-len(b.valid))...)
	}
	b.valid[word] |= uint64(1) << uint(row&63)
}

// Len returns the number of appended rows.
func (b *Builder) Len() int { return b.n }

// AppendNull appends a null value.
func (b *Builder) AppendNull() {
	switch b.kind {
	case KindNumber:
		b.nums = append(b.nums, 0)
	case KindBool:
		b.bools = append(b.bools, false)
	case KindString:
		b.strs = append(b.strs, "")
	}
	b.n++
}

// AppendNumber appends a non-null numeric value. It panics if the builder is
// not a number builder.
func (b *Builder) AppendNumber(v float64) {
	if b.kind != KindNumber {
		panic("columnar: AppendNumber on non-number builder")
	}
	b.setValid(b.n)
	b.nums = append(b.nums, v)
	b.n++
}

// AppendBool appends a non-null boolean value. It panics if the builder is
// not a bool builder.
func (b *Builder) AppendBool(v bool) {
	if b.kind != KindBool {
		panic("columnar: AppendBool on non-bool builder")
	}
	b.setValid(b.n)
	b.bools = append(b.bools, v)
	b.n++
}

// AppendString appends a non-null string value. It panics if the builder is
// not a string builder.
func (b *Builder) AppendString(v string) {
	if b.kind != KindString {
		panic("columnar: AppendString on non-string builder")
	}
	b.setValid(b.n)
	b.strs = append(b.strs, v)
	b.n++
}

// Build returns the immutable column. The builder should not be reused after
// Build.
func (b *Builder) Build() *Column {
	c := &Column{name: b.name, kind: b.kind, n: b.n}
	if b.n > 0 {
		c.valid = b.valid
	}
	switch b.kind {
	case KindNumber:
		c.nums = b.nums
	case KindBool:
		c.bools = b.bools
	case KindString:
		c.strs = b.strs
	}
	return c
}

func appendCellValueToBuilder(b *Builder, src *Column, row int) {
	if src.IsNull(row) {
		b.AppendNull()
		return
	}
	switch src.kind {
	case KindNumber:
		v, _ := src.Number(row)
		b.AppendNumber(v)
	case KindBool:
		v, _ := src.Bool(row)
		b.AppendBool(v)
	case KindString:
		v, _ := src.String(row)
		b.AppendString(v)
	}
}
