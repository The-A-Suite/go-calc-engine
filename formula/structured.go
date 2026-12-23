package formula

import (
	"fmt"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// StructItem selects which part of a table a structured reference addresses.
type StructItem uint8

const (
	// StructData is the data body (excluding headers and totals).
	StructData StructItem = iota
	// StructAll includes headers, data rows, and totals.
	StructAll
	// StructHeaders is the header row only.
	StructHeaders
	// StructTotals is the totals row only.
	StructTotals
	// StructThisRow intersects with the formula cell's row.
	StructThisRow
)

// StructRef is a compiled structured-reference operand.
type StructRef struct {
	Table   string
	Column  string
	Column2 string
	Item    StructItem
}

// TableBinding is the runtime metadata for a table referenced by a structured
// reference. The rectangle includes header and totals rows.
type TableBinding struct {
	Key        string
	Sheet      uint16
	R1, C1     uint32
	R2, C2     uint32
	HeaderRows uint32
	TotalsRows uint32
	Columns    []string
}

// TableResolver resolves table names and locates the table containing a cell.
type TableResolver interface {
	ResolveTable(name string) (TableBinding, bool)
	TableAt(sheet uint16, row, col uint32) (TableBinding, bool)
}

// ColumnarTableBinding is the runtime data for a named columnar table exposed
// to formulas through structured references. Fields holds column names in
// order; Rows holds row-major cell data where empty cells represent nulls.
type ColumnarTableBinding struct {
	Fields []string
	Rows   [][]cell.CellValue
}

// ColumnarTableResolver resolves named columnar tables when a structured
// reference names a table unknown to the regular TableResolver. It is optional
// on a VM; structured references to columns of these tables evaluate to array
// values.
type ColumnarTableResolver interface {
	ResolveColumnarTable(name string) (ColumnarTableBinding, bool)
}

// parseStructRef parses a structured-reference token such as Table1[Amount],
// Table1[[#Headers],[Amount]], Table1[@Amount], or [@Amount].
func parseStructRef(raw string) (*StructRefNode, error) {
	open := strings.IndexByte(raw, '[')
	if open < 0 || !strings.HasSuffix(raw, "]") {
		return nil, fmt.Errorf("formula: malformed structured reference %q", raw)
	}
	table := strings.TrimSpace(raw[:open])
	content := raw[open+1 : len(raw)-1]
	if content == "" {
		return nil, fmt.Errorf("formula: empty structured reference %q", raw)
	}

	node := &StructRefNode{Table: table, Item: StructData}

	// Shorthand @Column / @[Column] / @ (entire row).
	if strings.HasPrefix(content, "@") {
		node.Item = StructThisRow
		rest := content[1:]
		if rest == "" {
			return node, nil
		}
		if strings.HasPrefix(rest, "[") {
			groups, seps, err := parseStructGroups(rest)
			if err != nil {
				return nil, fmt.Errorf("formula: malformed structured reference %q: %v", raw, err)
			}
			for _, g := range groups {
				if strings.HasPrefix(strings.TrimSpace(g), "#") {
					return nil, fmt.Errorf("formula: item specifier not allowed after '@' in %q", raw)
				}
			}
			if err := assignStructGroups(node, groups, seps); err != nil {
				return nil, fmt.Errorf("formula: malformed structured reference %q: %v", raw, err)
			}
			return node, nil
		}
		node.Column = unescapeStructColumn(rest)
		if node.Column == "" {
			return nil, fmt.Errorf("formula: empty column name in %q", raw)
		}
		return node, nil
	}

	// Nested brackets: either a list such as [#Headers],[Amount] or a column
	// range such as [Qty]:[Price].
	if strings.ContainsRune(content, '[') {
		groups, seps, err := parseStructGroups(content)
		if err != nil {
			return nil, fmt.Errorf("formula: malformed structured reference %q: %v", raw, err)
		}
		if err := assignStructGroups(node, groups, seps); err != nil {
			return nil, fmt.Errorf("formula: malformed structured reference %q: %v", raw, err)
		}
		return node, nil
	}

	trimmed := strings.TrimSpace(content)
	if strings.HasPrefix(trimmed, "#") {
		item, ok := parseStructItem(trimmed)
		if !ok {
			return nil, fmt.Errorf("formula: unknown structured reference item %q in %q", trimmed, raw)
		}
		node.Item = item
		return node, nil
	}

	col := unescapeStructColumn(content)
	if col == "" {
		return nil, fmt.Errorf("formula: empty column name in %q", raw)
	}
	node.Column = col
	return node, nil
}

// parseStructGroups parses a sequence of bracketed groups separated by ','
// or ':', returning each group's text and the separator that precedes it.
func parseStructGroups(s string) ([]string, []byte, error) {
	var groups []string
	var seps []byte
	i := 0
	for {
		for i < len(s) && isSpaceByte(s[i]) {
			i++
		}
		if i >= len(s) {
			if len(groups) == 0 {
				return nil, nil, fmt.Errorf("missing bracket group")
			}
			return groups, seps, nil
		}
		if s[i] != '[' {
			return nil, nil, fmt.Errorf("expected '[' at %d", i)
		}
		i++
		var b strings.Builder
		closed := false
		for i < len(s) {
			c := s[i]
			if c == '\'' {
				b.WriteByte(c)
				i++
				if i < len(s) {
					b.WriteByte(s[i])
					i++
				}
				continue
			}
			if c == ']' {
				i++
				closed = true
				break
			}
			if c == '[' {
				return nil, nil, fmt.Errorf("unexpected '[' at %d", i)
			}
			b.WriteByte(c)
			i++
		}
		if !closed {
			return nil, nil, fmt.Errorf("unterminated column bracket")
		}
		groups = append(groups, b.String())
		for i < len(s) && isSpaceByte(s[i]) {
			i++
		}
		if i >= len(s) {
			return groups, seps, nil
		}
		sep := s[i]
		if sep != ',' && sep != ':' {
			return nil, nil, fmt.Errorf("expected ',' or ':' at %d", i)
		}
		seps = append(seps, sep)
		i++
		for i < len(s) && isSpaceByte(s[i]) {
			i++
		}
		if i >= len(s) {
			return nil, nil, fmt.Errorf("missing group after %q", sep)
		}
	}
}

// assignStructGroups interprets parsed bracket groups as an optional item
// specifier plus an optional column or contiguous column range.
func assignStructGroups(node *StructRefNode, groups []string, seps []byte) error {
	selectorSeen := false
	prevCol := false
	cols := make([]string, 0, 2)
	colSeps := make([]byte, 0, 1)

	for idx, g := range groups {
		var sep byte
		if idx > 0 {
			sep = seps[idx-1]
		}
		trimmed := strings.TrimSpace(g)
		if strings.HasPrefix(trimmed, "#") {
			item, ok := parseStructItem(trimmed)
			if !ok {
				return fmt.Errorf("unknown item %q", trimmed)
			}
			if selectorSeen {
				return fmt.Errorf("multiple item specifiers")
			}
			if len(cols) > 0 {
				return fmt.Errorf("item specifier must precede columns")
			}
			node.Item = item
			selectorSeen = true
			prevCol = false
			continue
		}
		col := unescapeStructColumn(g)
		if col == "" {
			return fmt.Errorf("empty column name")
		}
		if prevCol {
			colSeps = append(colSeps, sep)
		}
		cols = append(cols, col)
		prevCol = true
	}

	switch len(cols) {
	case 0:
		return nil
	case 1:
		node.Column = cols[0]
		return nil
	case 2:
		if len(colSeps) != 1 || colSeps[0] != ':' {
			return fmt.Errorf("multiple columns require ':' range syntax")
		}
		node.Column = cols[0]
		node.Column2 = cols[1]
		return nil
	default:
		return fmt.Errorf("too many column specifiers")
	}
}

func parseStructItem(s string) (StructItem, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "#data":
		return StructData, true
	case "#all":
		return StructAll, true
	case "#headers":
		return StructHeaders, true
	case "#totals":
		return StructTotals, true
	case "#this row":
		return StructThisRow, true
	}
	return 0, false
}

// unescapeStructColumn removes Excel's apostrophe escapes from a column name.
func unescapeStructColumn(s string) string {
	if !strings.ContainsRune(s, '\'') {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			if i+1 < len(s) {
				i++
				b.WriteByte(s[i])
			} else {
				b.WriteByte('\'')
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// ResolveStructRef resolves a compiled structured reference against tables
// using the current cell context. It returns the referenced rectangle or an
// Excel error code (#NAME? unknown table, #REF! unknown column/section,
// #VALUE! missing or out-of-range current row).
func ResolveStructRef(tables TableResolver, ref StructRef, current cell.Coord, hasCurrent bool) (RangeRect, cell.ErrorCode) {
	if tables == nil {
		return RangeRect{}, cell.ErrName
	}
	var b TableBinding
	var ok bool
	if ref.Table == "" {
		if !hasCurrent {
			return RangeRect{}, cell.ErrName
		}
		b, ok = tables.TableAt(current.Sheet(), current.Row(), current.Col())
	} else {
		b, ok = tables.ResolveTable(ref.Table)
	}
	if !ok {
		return RangeRect{}, cell.ErrName
	}
	return structRefRect(b, ref, current, hasCurrent)
}

// ResolveTableData returns a table's data body (all columns, excluding header
// and totals rows). It reports false when the table has no data rows.
func ResolveTableData(t TableBinding) (RangeRect, bool) {
	r, ec := structRefRect(t, StructRef{Item: StructData}, cell.Coord(0), false)
	if ec != cell.ErrNone {
		return RangeRect{}, false
	}
	return r, true
}

func structRefRect(b TableBinding, ref StructRef, current cell.Coord, hasCurrent bool) (RangeRect, cell.ErrorCode) {
	if b.R1 > b.R2 || b.C1 > b.C2 || b.R2 >= cell.MaxRows || b.C2 >= cell.MaxCols {
		return RangeRect{}, cell.ErrRef
	}
	width := int(b.C2-b.C1) + 1
	colStart, colEnd := 0, width-1
	if ref.Column != "" {
		idx, ok := findTableColumn(b.Columns, ref.Column)
		if !ok {
			return RangeRect{}, cell.ErrRef
		}
		colStart, colEnd = idx, idx
		if ref.Column2 != "" {
			idx2, ok := findTableColumn(b.Columns, ref.Column2)
			if !ok {
				return RangeRect{}, cell.ErrRef
			}
			colEnd = idx2
			if colStart > colEnd {
				colStart, colEnd = colEnd, colStart
			}
		}
	}

	height := int(b.R2-b.R1) + 1
	h, t := int(b.HeaderRows), int(b.TotalsRows)
	if h < 0 || t < 0 || h+t > height {
		return RangeRect{}, cell.ErrRef
	}
	var r1, r2 uint32
	switch ref.Item {
	case StructData:
		if h+t >= height {
			return RangeRect{}, cell.ErrRef
		}
		r1 = b.R1 + uint32(h)
		r2 = b.R2 - uint32(t)
	case StructAll:
		r1, r2 = b.R1, b.R2
	case StructHeaders:
		if h == 0 {
			return RangeRect{}, cell.ErrRef
		}
		r1 = b.R1
		r2 = b.R1 + uint32(h) - 1
	case StructTotals:
		if t == 0 {
			return RangeRect{}, cell.ErrRef
		}
		r1 = b.R2 - uint32(t) + 1
		r2 = b.R2
	case StructThisRow:
		if !hasCurrent || current.Sheet() != b.Sheet {
			return RangeRect{}, cell.ErrValue
		}
		dataStart := b.R1 + uint32(h)
		dataEnd := b.R2 - uint32(t)
		if h+t >= height || current.Row() < dataStart || current.Row() > dataEnd {
			return RangeRect{}, cell.ErrValue
		}
		r1, r2 = current.Row(), current.Row()
	default:
		return RangeRect{}, cell.ErrRef
	}
	return RangeRect{
		Sheet: b.Sheet,
		R1:    r1,
		C1:    b.C1 + uint32(colStart),
		R2:    r2,
		C2:    b.C1 + uint32(colEnd),
	}, cell.ErrNone
}

func findTableColumn(cols []string, name string) (int, bool) {
	for i, c := range cols {
		if strings.EqualFold(c, name) {
			return i, true
		}
	}
	return 0, false
}

// columnarStructValue materializes a structured reference against a columnar
// table binding. Columnar tables have no sheet coordinates or totals row, so
// data, header, and all-section references yield array values; totals and
// this-row forms return #REF!/#VALUE!.
func (vm *VM) columnarStructValue(ref StructRef, b ColumnarTableBinding) (Value, cell.ErrorCode) {
	width := len(b.Fields)
	if width == 0 {
		return Value{}, cell.ErrRef
	}
	colStart, colEnd := 0, width-1
	if ref.Column != "" {
		idx, ok := findTableColumn(b.Fields, ref.Column)
		if !ok {
			return Value{}, cell.ErrRef
		}
		colStart, colEnd = idx, idx
		if ref.Column2 != "" {
			idx2, ok := findTableColumn(b.Fields, ref.Column2)
			if !ok {
				return Value{}, cell.ErrRef
			}
			colEnd = idx2
			if colStart > colEnd {
				colStart, colEnd = colEnd, colStart
			}
		}
	}
	cols := colEnd - colStart + 1
	var rows int
	header := false
	switch ref.Item {
	case StructData:
		rows = len(b.Rows)
		if rows == 0 {
			return Value{}, cell.ErrRef
		}
	case StructHeaders:
		rows = 1
		header = true
	case StructAll:
		rows = len(b.Rows) + 1
		header = true
	case StructTotals:
		return Value{}, cell.ErrRef
	case StructThisRow:
		return Value{}, cell.ErrValue
	default:
		return Value{}, cell.ErrRef
	}
	if errv := vm.matrixLimits(rows, cols); errv != nil {
		return Value{Val: *errv}, cell.ErrNone
	}
	data := make([]cell.CellValue, 0, rows*cols)
	if header {
		for ci := colStart; ci <= colEnd; ci++ {
			data = append(data, vm.strResult(b.Fields[ci]))
		}
	}
	if ref.Item != StructHeaders {
		for r := 0; r < len(b.Rows); r++ {
			for ci := colStart; ci <= colEnd; ci++ {
				if ci < len(b.Rows[r]) {
					data = append(data, b.Rows[r][ci])
				} else {
					data = append(data, cell.NewEmpty())
				}
			}
		}
	}
	if rows == 1 && cols == 1 {
		return Value{Val: data[0]}, cell.ErrNone
	}
	return Value{Val: vm.newArray(rows, cols, data)}, cell.ErrNone
}
