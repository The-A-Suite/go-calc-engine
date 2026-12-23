package storage

import "testing"

type box struct{ v int }

func TestSlabAllocGetFree(t *testing.T) {
	s := NewSlab()
	h := s.Alloc(&box{7})
	if h == NullHandle {
		t.Fatal("Alloc returned NullHandle")
	}
	if h.Slot() == 0 {
		t.Fatal("slot 0 must be reserved")
	}
	b, ok := s.Get(h).(*box)
	if !ok || b.v != 7 {
		t.Fatalf("Get = %+v", s.Get(h))
	}
	if s.Live() != 1 {
		t.Fatalf("Live = %d, want 1", s.Live())
	}

	s.Free(h)
	if s.Live() != 0 {
		t.Fatalf("Live after free = %d, want 0", s.Live())
	}
}

func TestSlabReuseBumpsGeneration(t *testing.T) {
	s := NewSlab()
	h1 := s.Alloc(&box{1})
	s.Free(h1)
	h2 := s.Alloc(&box{2})
	if h1.Slot() != h2.Slot() {
		t.Fatalf("expected slot reuse: %#x vs %#x", h1, h2)
	}
	if h1.Gen() == h2.Gen() {
		t.Fatalf("generation should bump on reuse: %#x vs %#x", h1, h2)
	}
}

func TestSlabStaleHandlePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on stale handle")
		}
	}()
	s := NewSlab()
	h := s.Alloc(&box{1})
	s.Free(h)
	s.Get(h) // stale generation
}

func TestSlabDoubleFreePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on double free")
		}
	}()
	s := NewSlab()
	h := s.Alloc(&box{1})
	s.Free(h)
	s.Free(h)
}
