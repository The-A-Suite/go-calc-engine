package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

func TestCopyPromoteArrayHandleSharedGraph(t *testing.T) {
	src := storage.NewTransientSlab()
	child := src.Alloc(&ArrayMatrix{Rows: 1, Cols: 2, Data: []cell.CellValue{cell.NewNumber(3), cell.NewNumber(4)}})
	childVal := cell.NewSlabValue(cell.TypeArray, uint32(child))
	root := src.Alloc(&ArrayMatrix{Rows: 1, Cols: 2, Data: []cell.CellValue{childVal, childVal}})

	dst := storage.NewDurableSlab()
	promoted := CopyPromoteArrayHandle(src, dst, root)
	got, ok := dst.Get(promoted).(*ArrayMatrix)
	if !ok {
		t.Fatalf("promoted = %T", dst.Get(promoted))
	}
	if got.Data[0].Type != cell.TypeArray || got.Data[0].Handle == 0 {
		t.Fatalf("child handle not promoted: %+v", got.Data[0])
	}
	if got.Data[0].Handle != got.Data[1].Handle {
		t.Fatalf("shared child duplicated: %d vs %d", got.Data[0].Handle, got.Data[1].Handle)
	}
	childObj, ok := dst.Get(storage.Handle(got.Data[0].Handle)).(*ArrayMatrix)
	if !ok || childObj.Rows != 1 || childObj.Cols != 2 || childObj.Data[0].Num != 3 || childObj.Data[1].Num != 4 {
		t.Fatalf("promoted child = %+v", dst.Get(storage.Handle(got.Data[0].Handle)))
	}
	if dst.Live() != 2 {
		t.Fatalf("durable Live = %d, want 2", dst.Live())
	}
	// Reset the transient arena; promoted durable graph stays intact.
	src.Reset()
	if arr := dst.Get(promoted).(*ArrayMatrix); arr.Rows != 1 {
		t.Fatal("durable graph corrupted")
	}
}

func TestCopyPromoteCyclicLambdaClosure(t *testing.T) {
	src := storage.NewTransientSlab()
	clo := &lambdaClosure{captured: map[string]Value{}}
	h := src.Alloc(clo)
	clo.captured["self"] = Value{Val: cell.NewSlabValue(cell.TypeLambda, uint32(h))}
	clo.captured["nums"] = Value{Val: cell.NewSlabValue(cell.TypeArray, uint32(src.Alloc(&ArrayMatrix{Rows: 1, Cols: 1, Data: []cell.CellValue{cell.NewNumber(7)}})))}

	dst := storage.NewDurableSlab()
	promoted := CopyPromoteArrayHandle(src, dst, h)
	got, ok := dst.Get(promoted).(*lambdaClosure)
	if !ok {
		t.Fatalf("promoted = %T", dst.Get(promoted))
	}
	self := got.captured["self"].Val
	if storage.Handle(self.Handle) != promoted {
		t.Fatalf("cycle not memoized: self=%d root=%d", self.Handle, promoted)
	}
	nums := got.captured["nums"].Val
	arr, ok := dst.Get(storage.Handle(nums.Handle)).(*ArrayMatrix)
	if !ok || arr.Data[0].Num != 7 {
		t.Fatalf("captured array = %+v", dst.Get(storage.Handle(nums.Handle)))
	}
	if dst.Live() != 2 {
		t.Fatalf("durable Live = %d, want 2", dst.Live())
	}
}

func TestVMTransientSlabResetPerRun(t *testing.T) {
	vm := NewVM(intern.New(), mapSource{})
	prog := mustProgram(t, "=SEQUENCE(2,2)")
	raw, err := vm.RunRaw(prog)
	if err != nil {
		t.Fatal(err)
	}
	if raw.Val.Type != cell.TypeArray || raw.Val.Handle == 0 {
		t.Fatalf("raw = %+v", raw.Val)
	}
	h := storage.Handle(raw.Val.Handle)
	if _, ok := vm.Slab().TryGet(h); !ok {
		t.Fatal("array handle not in transient slab")
	}
	if _, err := vm.RunRaw(prog); err != nil {
		t.Fatal(err)
	}
	if _, ok := vm.Slab().TryGet(h); ok {
		t.Fatal("transient handle survived RunRaw reset")
	}
}
