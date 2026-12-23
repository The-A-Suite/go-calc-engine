package storage

import "testing"

type treeObj struct {
	name     string
	children []Handle
}

func TestTransientSlabAllocResetStale(t *testing.T) {
	s := NewTransientSlab()
	h := s.Alloc(&box{1})
	if s.Live() != 1 {
		t.Fatalf("Live = %d, want 1", s.Live())
	}
	if _, ok := s.TryGet(h); !ok {
		t.Fatal("live handle not found")
	}
	s.Reset()
	if s.Live() != 0 {
		t.Fatalf("Live after reset = %d, want 0", s.Live())
	}
	if _, ok := s.TryGet(h); ok {
		t.Fatal("stale transient handle still resolves after reset")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on stale transient Get")
		}
	}()
	s.Get(h)
}

func TestDurableSlabAllocSetFree(t *testing.T) {
	s := NewDurableSlab()
	h := s.Alloc(nil)
	s.Set(h, &box{9})
	if b, ok := s.Get(h).(*box); !ok || b.v != 9 {
		t.Fatalf("Get = %+v", s.Get(h))
	}
	if s.Live() != 1 {
		t.Fatalf("Live = %d", s.Live())
	}
	s.Free(h)
	if s.Live() != 0 {
		t.Fatalf("Live after free = %d", s.Live())
	}
	if _, ok := s.TryGet(h); ok {
		t.Fatal("freed handle resolved")
	}
}

func TestCopyPromoteHandleSharedGraph(t *testing.T) {
	src := NewTransientSlab()
	shared := src.Alloc(&box{5})
	root := src.Alloc(&treeObj{name: "root", children: []Handle{shared, shared}})
	dst := NewDurableSlab()
	clone := func(obj any, promote func(Handle) Handle) any {
		switch o := obj.(type) {
		case *box:
			return &box{v: o.v}
		case *treeObj:
			cp := &treeObj{name: o.name}
			for _, ch := range o.children {
				cp.children = append(cp.children, promote(ch))
			}
			return cp
		}
		return obj
	}
	h := CopyPromoteHandle(src, dst, root, clone)
	got, ok := dst.Get(h).(*treeObj)
	if !ok {
		t.Fatalf("promoted = %T", dst.Get(h))
	}
	if got.name != "root" || len(got.children) != 2 {
		t.Fatalf("promoted obj = %+v", got)
	}
	if got.children[0] != got.children[1] {
		t.Fatalf("shared child duplicated: %#x vs %#x", got.children[0], got.children[1])
	}
	child, ok := dst.Get(got.children[0]).(*box)
	if !ok || child.v != 5 {
		t.Fatalf("child = %+v", dst.Get(got.children[0]))
	}
	if dst.Live() != 2 {
		t.Fatalf("Live = %d, want 2", dst.Live())
	}
	// Source arena reset must not affect promoted durable objects.
	src.Reset()
	if dst.Get(h).(*treeObj).name != "root" {
		t.Fatal("durable object corrupted by transient reset")
	}
}

func TestCopyPromoteHandleCyclicGraph(t *testing.T) {
	src := NewTransientSlab()
	node := src.Alloc(&treeObj{name: "self"})
	nodeObj := node
	_ = nodeObj
	// Wire a self-cycle by mutating the object before promotion.
	obj := src.Get(node).(*treeObj)
	obj.children = []Handle{node}
	dst := NewDurableSlab()
	clone := func(o any, promote func(Handle) Handle) any {
		t := o.(*treeObj)
		cp := &treeObj{name: t.name}
		for _, ch := range t.children {
			cp.children = append(cp.children, promote(ch))
		}
		return cp
	}
	h := CopyPromoteHandle(src, dst, node, clone)
	got := dst.Get(h).(*treeObj)
	if len(got.children) != 1 || got.children[0] != h {
		t.Fatalf("cycle not preserved: %+v (root %#x)", got, h)
	}
}
