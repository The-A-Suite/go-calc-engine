package formula

import (
	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

// promoteCellValue rewrites a slab-backed cell value's handle through promote.
func promoteCellValue(cv cell.CellValue, promote func(storage.Handle) storage.Handle) cell.CellValue {
	if cv.Handle == 0 {
		return cv
	}
	switch cv.Type {
	case cell.TypeArray, cell.TypeLambda, cell.TypeEntity, cell.TypeReference:
		nh := promote(storage.Handle(cv.Handle))
		cv.Handle = uint32(nh)
	}
	return cv
}

func promoteValue(v Value, promote func(storage.Handle) storage.Handle) Value {
	out := Value{Val: promoteCellValue(v.Val, promote), Span3D: v.Span3D, AreaRows: v.AreaRows, AreaCols: v.AreaCols}
	if v.Ref != nil {
		cp := *v.Ref
		out.Ref = &cp
	}
	if v.ExtShape != nil {
		cp := *v.ExtShape
		out.ExtShape = &cp
	}
	if len(v.Areas) > 0 {
		out.Areas = append([]RangeRect(nil), v.Areas...)
	}
	return out
}

// cloneSlabObject deep-copies objects stored in a transient slab for
// promotion to a durable slab: ArrayMatrix backing slices are copied and
// lambda closures copy their captured bindings, recursively promoting any
// nested slab handles through promote (which is memoized by the promoter).
func cloneSlabObject(obj any, promote func(storage.Handle) storage.Handle) any {
	switch o := obj.(type) {
	case *ArrayMatrix:
		data := make([]cell.CellValue, len(o.Data))
		for i, el := range o.Data {
			data[i] = promoteCellValue(el, promote)
		}
		return &ArrayMatrix{Rows: o.Rows, Cols: o.Cols, Data: data}
	case *lambdaClosure:
		cp := &lambdaClosure{
			params:   append([]LambdaParam(nil), o.params...),
			body:     o.body,
			selfName: o.selfName,
		}
		if o.captured != nil {
			cp.captured = make(map[string]Value, len(o.captured))
			for k, v := range o.captured {
				cp.captured[k] = promoteValue(v, promote)
			}
		}
		return cp
	default:
		return obj
	}
}

// CopyPromoteArrayHandle deep-copies the transient slab object behind h (an
// ArrayMatrix, lambdaClosure, or graph thereof) into dst using a visited set.
func CopyPromoteArrayHandle(src *storage.TransientSlab, dst *storage.DurableSlab, h storage.Handle) storage.Handle {
	return storage.CopyPromoteHandle(src, dst, h, cloneSlabObject)
}

// PromoteValueToDurable promotes a slab-backed cell value from src into dst.
func PromoteValueToDurable(cv cell.CellValue, promoter *storage.SlabPromoter) cell.CellValue {
	if cv.Handle == 0 {
		return cv
	}
	switch cv.Type {
	case cell.TypeArray, cell.TypeLambda, cell.TypeEntity, cell.TypeReference:
		nh := promoter.Promote(storage.Handle(cv.Handle), cloneSlabObject)
		cv.Handle = uint32(nh)
	}
	return cv
}
