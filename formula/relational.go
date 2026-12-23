package formula

import (
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// RelationshipQuery is a resolved RELATED request: look up key in the
// relationship's source table and return column from the matching target row.
type RelationshipQuery struct {
	Relationship string
	Key          ValueSpec
	Column       string
}

// RelationshipResolver resolves relationship lookups for RELATED. It is
// optional on a VM; without one RELATED returns #REF!.
type RelationshipResolver interface {
	ResolveRelationship(q RelationshipQuery) cell.CellValue
}

// SetRelationships installs the relationship resolver used by RELATED.
func (vm *VM) SetRelationships(rr RelationshipResolver) { vm.relationships = rr }

// JoinTable is a resolved named join or table used by TABLEJOIN.
type JoinTable struct {
	Fields []string
	Rows   [][]cell.CellValue
}

// JoinResolver resolves named joins/tables for TABLEJOIN. It is optional on a
// VM; without one TABLEJOIN returns #REF!.
type JoinResolver interface {
	ResolveJoin(name string) (JoinTable, bool)
}

// SetJoins installs the join resolver used by TABLEJOIN.
func (vm *VM) SetJoins(jr JoinResolver) { vm.joins = jr }

// builtinRelated implements RELATED(relationship, key, column).
func builtinRelated(vm *VM, args []Value) cell.CellValue {
	name, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	key := vm.specOfValue(args[1])
	if key.Type == cell.TypeError {
		return cell.NewError(key.Err)
	}
	column, errv := vm.textOf(args[2])
	if errv != nil {
		return *errv
	}
	if vm.relationships == nil {
		return cell.NewError(cell.ErrRef)
	}
	return vm.relationships.ResolveRelationship(RelationshipQuery{
		Relationship: name,
		Key:          key,
		Column:       column,
	})
}

// builtinTableJoin implements TABLEJOIN(join_name, [include_header], [column,
// ...]). By default the first output row contains field names.
func builtinTableJoin(vm *VM, args []Value) cell.CellValue {
	name, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	if vm.joins == nil {
		return cell.NewError(cell.ErrRef)
	}
	jt, ok := vm.joins.ResolveJoin(name)
	if !ok {
		return cell.NewError(cell.ErrRef)
	}
	includeHeader := true
	columns := make([]string, 0, len(args))
	idx := 1
	if idx < len(args) && !argMissing(args, idx) {
		sv := vm.scalar(args[idx])
		if sv.Type == cell.TypeError {
			return sv
		}
		if sv.Type == cell.TypeBool {
			includeHeader = sv.Bool
			idx++
		}
	}
	for ; idx < len(args); idx++ {
		if argMissing(args, idx) {
			continue
		}
		col, errv := vm.textOf(args[idx])
		if errv != nil {
			return *errv
		}
		columns = append(columns, col)
	}
	if len(columns) == 0 {
		columns = append(columns, jt.Fields...)
	}
	selected := make([]int, len(columns))
	for i, want := range columns {
		found := -1
		for j, f := range jt.Fields {
			if strings.EqualFold(strings.TrimSpace(want), strings.TrimSpace(f)) {
				found = j
				break
			}
		}
		if found < 0 {
			return cell.NewError(cell.ErrRef)
		}
		selected[i] = found
	}
	cols := len(selected)
	rows := len(jt.Rows)
	if includeHeader {
		rows++
	}
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrNA)
	}
	if errv := vm.matrixLimits(rows, cols); errv != nil {
		return *errv
	}
	data := make([]cell.CellValue, 0, rows*cols)
	if includeHeader {
		for _, ci := range selected {
			data = append(data, vm.strResult(jt.Fields[ci]))
		}
	}
	for _, row := range jt.Rows {
		for _, ci := range selected {
			if ci < len(row) {
				data = append(data, row[ci])
			} else {
				data = append(data, cell.NewEmpty())
			}
		}
	}
	return vm.newArray(rows, cols, data)
}
