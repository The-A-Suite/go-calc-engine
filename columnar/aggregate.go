package columnar

import (
	"fmt"
	"strconv"
)

// AggregateFunc selects a grouped aggregate function.
type AggregateFunc uint8

const (
	// AggCount counts non-null values (or all rows when Column is empty).
	AggCount AggregateFunc = iota
	// AggSum sums non-null numeric values.
	AggSum
	// AggMin returns the minimum non-null numeric value.
	AggMin
	// AggMax returns the maximum non-null numeric value.
	AggMax
	// AggMean returns the arithmetic mean of non-null numeric values.
	AggMean
)

func (f AggregateFunc) String() string {
	switch f {
	case AggCount:
		return "count"
	case AggSum:
		return "sum"
	case AggMin:
		return "min"
	case AggMax:
		return "max"
	case AggMean:
		return "mean"
	}
	return "unknown"
}

// Aggregate describes one grouped aggregation column.
type Aggregate struct {
	Column string // source column; may be empty for AggCount (row count)
	Func   AggregateFunc
	Name   string // output column name; default is "func_column" or "count"
}

func (a Aggregate) outputName() string {
	if a.Name != "" {
		return a.Name
	}
	if a.Func == AggCount && a.Column == "" {
		return "count"
	}
	return a.Func.String() + "_" + a.Column
}

// Sum returns the sum of non-null values in a numeric column. ok is false
// when the column is not numeric or has no non-null values.
func (c *Column) Sum() (sum float64, ok bool) {
	if c.kind != KindNumber {
		return 0, false
	}
	for i := 0; i < c.n; i++ {
		if v, valid := c.Number(i); valid {
			sum += v
			ok = true
		}
	}
	return sum, ok
}

// Min returns the minimum non-null value in a numeric column.
func (c *Column) Min() (min float64, ok bool) {
	if c.kind != KindNumber {
		return 0, false
	}
	for i := 0; i < c.n; i++ {
		if v, valid := c.Number(i); valid {
			if !ok || v < min {
				min = v
			}
			ok = true
		}
	}
	return min, ok
}

// Max returns the maximum non-null value in a numeric column.
func (c *Column) Max() (max float64, ok bool) {
	if c.kind != KindNumber {
		return 0, false
	}
	for i := 0; i < c.n; i++ {
		if v, valid := c.Number(i); valid {
			if !ok || v > max {
				max = v
			}
			ok = true
		}
	}
	return max, ok
}

// Mean returns the arithmetic mean of non-null values in a numeric column.
func (c *Column) Mean() (mean float64, ok bool) {
	if c.kind != KindNumber {
		return 0, false
	}
	var count int
	for i := 0; i < c.n; i++ {
		if v, valid := c.Number(i); valid {
			mean += v
			count++
		}
	}
	if count == 0 {
		return 0, false
	}
	return mean / float64(count), true
}

// Count returns the number of non-null values.
func (c *Column) Count() int {
	return c.n - c.NullCount()
}

type aggState struct {
	count  int
	sum    float64
	min    float64
	max    float64
	hasVal bool
}

func (s *aggState) addNumber(v float64) {
	if !s.hasVal {
		s.min, s.max = v, v
		s.hasVal = true
	} else {
		if v < s.min {
			s.min = v
		}
		if v > s.max {
			s.max = v
		}
	}
	s.count++
	s.sum += v
}

type groupPlan struct {
	keys []*Column
	aggs []Aggregate
	cols []*Column // source columns for aggs (nil for row-count AggCount)
}

type group struct {
	firstRow int
	aggs     []aggState
}

func encodeGroupKey(keys []*Column, row int) string {
	var out []byte
	for _, c := range keys {
		if c.IsNull(row) {
			out = append(out, 'n', '|')
			continue
		}
		switch c.kind {
		case KindNumber:
			v, _ := c.Number(row)
			out = append(out, 'f', ':')
			out = strconv.AppendFloat(out, v, 'g', -1, 64)
			out = append(out, '|')
		case KindBool:
			v, _ := c.Bool(row)
			out = append(out, 'b', ':')
			if v {
				out = append(out, '1')
			} else {
				out = append(out, '0')
			}
			out = append(out, '|')
		default:
			v, _ := c.String(row)
			out = append(out, 's', ':')
			out = strconv.AppendInt(out, int64(len(v)), 10)
			out = append(out, ':')
			out = append(out, v...)
			out = append(out, '|')
		}
	}
	return string(out)
}

// GroupBy groups rows by the key columns and computes the requested
// aggregates. Groups appear in first-seen row order. Key columns preserve
// their original types and nulls; aggregation columns are numeric. Null values
// are skipped by numeric aggregates; Sum/Min/Max/Mean produce null for an
// all-null group, while Count always produces a numeric count. With no key
// columns all rows form one group (and an empty table produces no groups).
func (t *Table) GroupBy(keys []string, aggs []Aggregate) (*Table, error) {
	plan := groupPlan{aggs: aggs}
	seenKeys := make(map[string]bool, len(keys))
	for _, name := range keys {
		if seenKeys[name] {
			return nil, fmt.Errorf("columnar: duplicate group key %q", name)
		}
		seenKeys[name] = true
		col, ok := t.Column(name)
		if !ok {
			return nil, fmt.Errorf("columnar: unknown group key %q", name)
		}
		plan.keys = append(plan.keys, col)
	}
	for i, a := range aggs {
		if a.Func < AggCount || a.Func > AggMean {
			return nil, fmt.Errorf("columnar: aggregate %d has invalid function %d", i, a.Func)
		}
		if a.Func == AggCount && a.Column == "" {
			plan.cols = append(plan.cols, nil)
			continue
		}
		if a.Column == "" {
			return nil, fmt.Errorf("columnar: aggregate %q requires a column", a.outputName())
		}
		col, ok := t.Column(a.Column)
		if !ok {
			return nil, fmt.Errorf("columnar: unknown aggregate column %q", a.Column)
		}
		if a.Func != AggCount && col.kind != KindNumber {
			return nil, fmt.Errorf("columnar: aggregate %q requires a numeric column, %q is %s",
				a.outputName(), a.Column, col.kind)
		}
		plan.cols = append(plan.cols, col)
	}

	var groups []*group
	groupByKey := make(map[string]int)
	for row := 0; row < t.n; row++ {
		k := encodeGroupKey(plan.keys, row)
		id, ok := groupByKey[k]
		if !ok {
			id = len(groups)
			groupByKey[k] = id
			groups = append(groups, &group{
				firstRow: row,
				aggs:     make([]aggState, len(aggs)),
			})
		}
		for ai, a := range aggs {
			src := plan.cols[ai]
			if a.Func == AggCount && a.Column == "" {
				groups[id].aggs[ai].count++ // counts rows, including nulls
				continue
			}
			if src.IsNull(row) {
				continue
			}
			switch a.Func {
			case AggCount:
				groups[id].aggs[ai].count++
			case AggSum, AggMin, AggMax, AggMean:
				v, _ := src.Number(row)
				groups[id].aggs[ai].addNumber(v)
			}
		}
	}

	outCols := make([]*Column, 0, len(keys)+len(aggs))
	for _, key := range plan.keys {
		b := newBuilderFor(key, key.name)
		for _, g := range groups {
			appendCellValueToBuilder(b, key, g.firstRow)
		}
		outCols = append(outCols, b.Build())
	}
	for ai, a := range aggs {
		b := NewNumberBuilder(a.outputName())
		for _, g := range groups {
			s := &g.aggs[ai]
			switch a.Func {
			case AggCount:
				b.AppendNumber(float64(s.count))
			case AggSum:
				if s.hasVal {
					b.AppendNumber(s.sum)
				} else {
					b.AppendNull()
				}
			case AggMin:
				if s.hasVal {
					b.AppendNumber(s.min)
				} else {
					b.AppendNull()
				}
			case AggMax:
				if s.hasVal {
					b.AppendNumber(s.max)
				} else {
					b.AppendNull()
				}
			case AggMean:
				if s.count > 0 {
					b.AppendNumber(s.sum / float64(s.count))
				} else {
					b.AppendNull()
				}
			}
		}
		outCols = append(outCols, b.Build())
	}
	return NewTable(t.name, outCols...)
}
