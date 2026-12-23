package columnar

import (
	"fmt"
	"sort"
)

// Table is an immutable collection of equal-length named columns.
type Table struct {
	name string
	cols []*Column
	idx  map[string]int
	n    int
}

// NewTable builds a table from columns. Column names must be non-empty and
// unique, and every column must have the same length.
func NewTable(name string, columns ...*Column) (*Table, error) {
	if len(columns) == 0 {
		return nil, fmt.Errorf("columnar: table %q has no columns", name)
	}
	t := &Table{name: name, cols: append([]*Column(nil), columns...), idx: make(map[string]int, len(columns))}
	for i, c := range columns {
		if c == nil {
			return nil, fmt.Errorf("columnar: column %d is nil", i)
		}
		if c.name == "" {
			return nil, fmt.Errorf("columnar: column %d has an empty name", i)
		}
		if _, dup := t.idx[c.name]; dup {
			return nil, fmt.Errorf("columnar: duplicate column %q", c.name)
		}
		if i == 0 {
			t.n = c.n
		} else if c.n != t.n {
			return nil, fmt.Errorf("columnar: column %q has %d rows, want %d", c.name, c.n, t.n)
		}
		t.idx[c.name] = i
	}
	return t, nil
}

// Name returns the table name.
func (t *Table) Name() string { return t.name }

// WithName returns a shallow copy of the table with a different name. Columns
// are immutable and shared.
func (t *Table) WithName(name string) *Table {
	c := *t
	c.name = name
	return &c
}

// Len returns the number of rows.
func (t *Table) Len() int { return t.n }

// NumColumns returns the number of columns.
func (t *Table) NumColumns() int { return len(t.cols) }

// Columns returns the columns in order.
func (t *Table) Columns() []*Column { return append([]*Column(nil), t.cols...) }

// Names returns the column names in order.
func (t *Table) Names() []string {
	names := make([]string, len(t.cols))
	for i, c := range t.cols {
		names[i] = c.name
	}
	return names
}

// Column returns a column by name.
func (t *Table) Column(name string) (*Column, bool) {
	i, ok := t.idx[name]
	if !ok {
		return nil, false
	}
	return t.cols[i], true
}

// Select returns a table containing the named columns in the requested order.
// Columns are shared because they are immutable.
func (t *Table) Select(names ...string) (*Table, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("columnar: Select requires at least one column")
	}
	cols := make([]*Column, 0, len(names))
	for _, name := range names {
		c, ok := t.Column(name)
		if !ok {
			return nil, fmt.Errorf("columnar: unknown column %q", name)
		}
		cols = append(cols, c)
	}
	return NewTable(t.name, cols...)
}

func (t *Table) gather(indices []int) (*Table, error) {
	cols := make([]*Column, len(t.cols))
	for ci, src := range t.cols {
		b := newBuilderFor(src, src.name)
		for _, row := range indices {
			if row < 0 || row >= t.n {
				return nil, fmt.Errorf("columnar: row index %d out of range [0,%d)", row, t.n)
			}
			appendCellValueToBuilder(b, src, row)
		}
		cols[ci] = b.Build()
	}
	return NewTable(t.name, cols...)
}

func newBuilderFor(c *Column, name string) *Builder {
	switch c.kind {
	case KindBool:
		return NewBoolBuilder(name)
	case KindString:
		return NewStringBuilder(name)
	default:
		return NewNumberBuilder(name)
	}
}

// Filter keeps rows for which pred returns true. The predicate receives the
// zero-based row index.
func (t *Table) Filter(pred func(row int) bool) *Table {
	indices := make([]int, 0, t.n)
	for i := 0; i < t.n; i++ {
		if pred(i) {
			indices = append(indices, i)
		}
	}
	out, err := t.gather(indices)
	if err != nil {
		// The indices are generated in-range; only an internal bug can hit this.
		panic(err)
	}
	return out
}

// Take gathers rows in the given index order. Out-of-range indices return an
// error; duplicate indices are allowed.
func (t *Table) Take(indices []int) (*Table, error) {
	return t.gather(indices)
}

// SortBy returns rows sorted by the named column (ascending unless desc).
// Null values always sort after non-null values, regardless of direction. The
// sort is stable.
func (t *Table) SortBy(name string, desc bool) (*Table, error) {
	col, ok := t.Column(name)
	if !ok {
		return nil, fmt.Errorf("columnar: unknown column %q", name)
	}
	order := make([]int, t.n)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := order[i], order[j]
		an, bn := col.IsNull(a), col.IsNull(b)
		if an || bn {
			if an != bn {
				return !an // non-null before null
			}
			return false
		}
		cmp := compareColumnValues(col, a, b)
		if desc {
			return cmp > 0
		}
		return cmp < 0
	})
	return t.gather(order)
}

func compareColumnValues(c *Column, a, b int) int {
	switch c.kind {
	case KindNumber:
		av, _ := c.Number(a)
		bv, _ := c.Number(b)
		switch {
		case av < bv:
			return -1
		case av > bv:
			return 1
		default:
			return 0
		}
	case KindBool:
		av, _ := c.Bool(a)
		bv, _ := c.Bool(b)
		switch {
		case !av && bv:
			return -1
		case av && !bv:
			return 1
		default:
			return 0
		}
	default:
		av, _ := c.String(a)
		bv, _ := c.String(b)
		switch {
		case av < bv:
			return -1
		case av > bv:
			return 1
		default:
			return 0
		}
	}
}
