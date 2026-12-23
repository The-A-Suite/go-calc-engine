package engine

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/columnar"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

// SetColumnarTable stores a named immutable columnar table on the workbook,
// replacing any existing table with the same case-insensitive name. The table
// is addressable from formulas through structured references (for example
// Sales[Amount]) and TABLEJOIN, participates in snapshots, undo/redo, and
// .calcbin/.xlsx persistence, and marks dependent formulas dirty.
func (wb *Workbook) SetColumnarTable(tbl *columnar.Table) error {
	if tbl == nil {
		return fmt.Errorf("engine: columnar table must not be nil")
	}
	name, key, err := normalizeTableName(tbl.Name())
	if err != nil {
		return err
	}
	tbl = tbl.WithName(name)
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, exists := wb.tables[key]; exists {
		return fmt.Errorf("engine: columnar table %q conflicts with table %q", name, name)
	}
	pre := wb.beginFullEditLocked()
	wb.columnarTables[key] = tbl
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetColumnarTable", pre)
	return nil
}

// DeleteColumnarTable removes a named columnar table and reports whether it
// existed.
func (wb *Workbook) DeleteColumnarTable(name string) bool {
	_, key, err := normalizeTableName(name)
	if err != nil {
		return false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.columnarTables[key]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.columnarTables, key)
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteColumnarTable", pre)
	return true
}

// ColumnarTableByName returns a stored columnar table by case-insensitive
// name. Tables are immutable.
func (wb *Workbook) ColumnarTableByName(name string) (*columnar.Table, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.columnarTableLocked(name)
}

func (wb *Workbook) columnarTableLocked(name string) (*columnar.Table, bool) {
	t, ok := wb.columnarTables[strings.ToLower(strings.TrimSpace(name))]
	return t, ok
}

// ColumnarTables returns all stored columnar tables sorted by name.
func (wb *Workbook) ColumnarTables() []*columnar.Table {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.columnarTablesListLocked()
}

func (wb *Workbook) columnarTablesListLocked() []*columnar.Table {
	out := make([]*columnar.Table, 0, len(wb.columnarTables))
	for _, t := range wb.columnarTables {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i].Name()), strings.ToLower(out[j].Name())
		if li != lj {
			return li < lj
		}
		return out[i].Name() < out[j].Name()
	})
	return out
}

// ColumnarTableByName returns a stored snapshot columnar table by
// case-insensitive name.
func (s *Snapshot) ColumnarTableByName(name string) (*columnar.Table, bool) {
	want := strings.ToLower(strings.TrimSpace(name))
	for _, t := range s.ColumnarTables {
		if strings.ToLower(t.Name()) == want {
			return t, true
		}
	}
	return nil, false
}

func columnarBinding(t *columnar.Table, intern func(string) (uint32, bool)) formula.ColumnarTableBinding {
	cols := t.Columns()
	fields := t.Names()
	rows := make([][]cell.CellValue, t.Len())
	for r := 0; r < t.Len(); r++ {
		row := make([]cell.CellValue, len(cols))
		for j, c := range cols {
			if c.IsNull(r) {
				row[j] = cell.NewEmpty()
				continue
			}
			switch c.Kind() {
			case columnar.KindNumber:
				v, _ := c.Number(r)
				row[j] = cell.NewNumber(v)
			case columnar.KindBool:
				v, _ := c.Bool(r)
				row[j] = cell.NewBool(v)
			default:
				s, _ := c.String(r)
				if s == "" {
					row[j] = cell.NewString(0)
				} else if id, ok := intern(s); ok {
					row[j] = cell.NewString(id)
				} else {
					row[j] = cell.NewError(cell.ErrNum)
				}
			}
		}
		rows[r] = row
	}
	return formula.ColumnarTableBinding{Fields: fields, Rows: rows}
}

// ResolveColumnarTable implements formula.ColumnarTableResolver for live
// evaluation while the workbook lock is already held.
func (s tableSource) ResolveColumnarTable(name string) (formula.ColumnarTableBinding, bool) {
	t, ok := s.wb.columnarTableLocked(name)
	if !ok {
		return formula.ColumnarTableBinding{}, false
	}
	return columnarBinding(t, s.wb.in.TryIntern), true
}

// ResolveColumnarTable implements formula.ColumnarTableResolver for snapshots.
func (r snapshotTableResolver) ResolveColumnarTable(name string) (formula.ColumnarTableBinding, bool) {
	t, ok := r.s.ColumnarTableByName(name)
	if !ok {
		return formula.ColumnarTableBinding{}, false
	}
	return columnarBinding(t, r.s.In.TryIntern), true
}

func columnarTableJoin(t *columnar.Table, intern func(string) (uint32, bool)) formula.JoinTable {
	b := columnarBinding(t, intern)
	return formula.JoinTable{Fields: b.Fields, Rows: b.Rows}
}

// ColumnarTable converts a rectangular range into a columnar.Table for
// structured analytics. headers names each column (left to right); a nil
// headers slice uses spreadsheet column letters. The whole range is data; no
// header row is skipped.
//
// Column types are inferred per column: a column containing only numbers
// (plus empty cells) becomes KindNumber, only booleans becomes KindBool, and
// everything else becomes KindString (numbers rendered with General format,
// booleans as TRUE/FALSE, errors as their Excel literal). Empty cells become
// nulls.
func (s *Snapshot) ColumnarTable(sheet uint16, r1, c1, r2, c2 uint32, headers []string) (*columnar.Table, error) {
	if err := validateRange(len(s.Sheets), sheet, r1, c1, r2, c2); err != nil {
		return nil, err
	}
	ncols := int(c2-c1) + 1
	if headers != nil && len(headers) != ncols {
		return nil, fmt.Errorf("engine: headers count %d does not match range columns %d", len(headers), ncols)
	}
	cols := make([]*columnar.Column, ncols)
	for j := 0; j < ncols; j++ {
		col := c1 + uint32(j)
		name := cell.ColumnName(col)
		if headers != nil {
			name = headers[j]
		}
		kind := inferColumnKind(s, sheet, r1, r2, col)
		b := newColumnBuilder(name, kind)
		for r := r1; r <= r2; r++ {
			v := s.CellAt(cell.MakeCoord(sheet, r, col))
			appendCellValue(b, v, kind, s.In)
		}
		cols[j] = b.Build()
	}
	return columnar.NewTable(s.SheetName(sheet), cols...)
}

// ColumnarTableFromTable converts a named workbook table into a
// columnar.Table using its data rows (excluding header and totals rows) and
// table column names.
func (s *Snapshot) ColumnarTableFromTable(name string) (*columnar.Table, error) {
	var found *Table
	for i := range s.Tables {
		if strings.EqualFold(s.Tables[i].Name, name) {
			found = &s.Tables[i]
			break
		}
	}
	if found == nil {
		return nil, fmt.Errorf("engine: table %q not found", name)
	}
	dataStart := found.R1 + found.HeaderRows
	dataEnd := found.R2
	if found.TotalsRows > 0 && dataEnd >= found.TotalsRows {
		dataEnd -= found.TotalsRows
	}
	if dataStart > dataEnd {
		// Header-only/empty table: create empty columns from the schema.
		cols := make([]*columnar.Column, len(found.Columns))
		for i, colName := range found.Columns {
			cols[i] = columnar.NewStringBuilder(colName).Build()
		}
		return columnar.NewTable(found.Name, cols...)
	}
	tbl, err := s.ColumnarTable(found.Sheet, dataStart, found.C1, dataEnd, found.C2, found.Columns)
	if err != nil {
		return nil, err
	}
	return tbl.WithName(found.Name), nil
}

func inferColumnKind(s *Snapshot, sheet uint16, r1, r2, col uint32) columnar.Kind {
	kind := columnar.KindNumber
	seen := false
	for r := r1; r <= r2; r++ {
		v := s.CellAt(cell.MakeCoord(sheet, r, col))
		switch v.Type {
		case cell.TypeEmpty:
			continue
		case cell.TypeNumber:
			if seen && kind != columnar.KindNumber {
				return columnar.KindString
			}
			seen = true
		case cell.TypeBool:
			if !seen {
				kind = columnar.KindBool
				seen = true
			} else if kind != columnar.KindBool {
				return columnar.KindString
			}
		default:
			return columnar.KindString
		}
	}
	if !seen {
		return columnar.KindString
	}
	return kind
}

func newColumnBuilder(name string, kind columnar.Kind) *columnar.Builder {
	switch kind {
	case columnar.KindBool:
		return columnar.NewBoolBuilder(name)
	case columnar.KindString:
		return columnar.NewStringBuilder(name)
	default:
		return columnar.NewNumberBuilder(name)
	}
}

func appendCellValue(b *columnar.Builder, v cell.CellValue, kind columnar.Kind, in *intern.Interner) {
	if v.Type == cell.TypeEmpty {
		b.AppendNull()
		return
	}
	switch kind {
	case columnar.KindNumber:
		b.AppendNumber(v.Num)
	case columnar.KindBool:
		b.AppendBool(v.Bool)
	default:
		switch v.Type {
		case cell.TypeString:
			if in != nil {
				b.AppendString(in.Get(v.Handle))
			} else {
				b.AppendString("")
			}
		case cell.TypeNumber:
			b.AppendString(strconv.FormatFloat(v.Num, 'g', -1, 64))
		case cell.TypeBool:
			if v.Bool {
				b.AppendString("TRUE")
			} else {
				b.AppendString("FALSE")
			}
		case cell.TypeError:
			b.AppendString(v.Err.Literal())
		default:
			b.AppendString(v.Type.String())
		}
	}
}
