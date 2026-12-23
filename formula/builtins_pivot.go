package formula

import "github.com/The-A-Suite/go-calc-engine/cell"

// PivotFilter is one field/item pair passed to GETPIVOTDATA.
type PivotFilter struct {
	Field string
	Item  string
}

// PivotQuery is a resolved GETPIVOTDATA request. Either Anchor identifies a
// cell inside the pivot table (HasAnchor true) or Table names the pivot table.
type PivotQuery struct {
	Anchor    cell.Coord
	HasAnchor bool
	Table     string
	DataField string
	Filters   []PivotFilter
}

// PivotResolver resolves GETPIVOTDATA queries. It is optional on a VM.
type PivotResolver interface {
	ResolvePivot(q PivotQuery) cell.CellValue
}

// SetPivots installs the pivot-table resolver used by GETPIVOTDATA.
func (vm *VM) SetPivots(pr PivotResolver) { vm.pivots = pr }

func builtinGetPivotData(vm *VM, args []Value) cell.CellValue {
	dataField, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	q := PivotQuery{DataField: dataField}
	if ref := args[1].Ref; ref != nil {
		q.Anchor = cell.MakeCoord(ref.Sheet, ref.R1, ref.C1)
		q.HasAnchor = true
	} else {
		table, errv := vm.textOf(args[1])
		if errv != nil {
			return *errv
		}
		q.Table = table
	}
	if (len(args)-2)%2 != 0 {
		return cell.NewError(cell.ErrValue)
	}
	for i := 2; i < len(args); i += 2 {
		field, errv := vm.textOf(args[i])
		if errv != nil {
			return *errv
		}
		item, errv := vm.textOf(args[i+1])
		if errv != nil {
			return *errv
		}
		q.Filters = append(q.Filters, PivotFilter{Field: field, Item: item})
	}
	if vm.pivots == nil {
		return cell.NewError(cell.ErrRef)
	}
	return vm.pivots.ResolvePivot(q)
}
