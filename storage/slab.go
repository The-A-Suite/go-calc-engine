package storage

import "fmt"

// Handle is a packed slab reference: bits 31..8 = SlotIndex, bits 7..0 =
// Generation. NullHandle (0) is the reserved invalid handle.
type Handle uint32

// NullHandle is the reserved invalid handle (slot 0).
const NullHandle Handle = 0

// MakeHandle packs a slot and generation.
func MakeHandle(slot uint32, gen uint8) Handle {
	if slot == 0 || slot > 0xFFFFFF {
		panic("storage: slot index out of range")
	}
	return Handle(slot<<8 | uint32(gen))
}

// Slot returns the 24-bit slot index.
func (h Handle) Slot() uint32 { return uint32(h) >> 8 }

// Gen returns the 8-bit generation counter.
func (h Handle) Gen() uint8 { return uint8(h) }

// Slab is a generational object slab. v1 uses this single-tier form; the
// two-tier Transient/Durable split is introduced in v4 behind the same API.
type Slab struct {
	slots []any
	gens  []uint8
	free  []uint32
}

// NewSlab returns a slab with slot 0 reserved.
func NewSlab() *Slab {
	return &Slab{
		slots: make([]any, 1),
		gens:  make([]uint8, 1),
	}
}

// Alloc stores obj and returns its handle.
func (s *Slab) Alloc(obj any) Handle {
	if n := len(s.free); n > 0 {
		slot := s.free[n-1]
		s.free = s.free[:n-1]
		s.slots[slot] = obj
		return MakeHandle(slot, s.gens[slot])
	}
	slot := uint32(len(s.slots))
	s.slots = append(s.slots, obj)
	s.gens = append(s.gens, 0)
	return MakeHandle(slot, s.gens[slot])
}

// Get returns the object for h, panicking on a stale generation (an engine
// invariant violation, never a spreadsheet error).
func (s *Slab) Get(h Handle) any {
	slot := h.Slot()
	if slot == 0 || int(slot) >= len(s.slots) {
		panic(fmt.Sprintf("storage: slab handle %#x has invalid slot", uint32(h)))
	}
	if s.gens[slot] != h.Gen() {
		panic(fmt.Sprintf("storage: stale slab handle %#x (slot gen %d, handle gen %d)",
			uint32(h), s.gens[slot], h.Gen()))
	}
	return s.slots[slot]
}

// Free releases h, bumping the slot generation so stale handles are detected.
func (s *Slab) Free(h Handle) {
	slot := h.Slot()
	if slot == 0 || int(slot) >= len(s.slots) {
		panic(fmt.Sprintf("storage: free of invalid slab handle %#x", uint32(h)))
	}
	if s.gens[slot] != h.Gen() {
		panic(fmt.Sprintf("storage: free of stale slab handle %#x", uint32(h)))
	}
	s.slots[slot] = nil
	s.gens[slot]++
	s.free = append(s.free, slot)
}

// Live reports the number of currently allocated slots.
func (s *Slab) Live() int { return len(s.slots) - 1 - len(s.free) }

// TransientSlab is a worker-local bump arena for per-evaluation objects
// (intermediate arrays, closures, references). Reset reclaims every slot in
// O(1) by advancing the arena epoch, so handles from a previous evaluation
// fail generation validation.
type TransientSlab struct {
	objects []any
	epoch   uint8
	live    int
}

// NewTransientSlab returns an empty transient arena.
func NewTransientSlab() *TransientSlab {
	return &TransientSlab{epoch: 1}
}

// Alloc bump-allocates obj and returns its handle.
func (s *TransientSlab) Alloc(obj any) Handle {
	slot := uint32(len(s.objects) + 1)
	s.objects = append(s.objects, obj)
	s.live++
	return MakeHandle(slot, s.epoch)
}

// Get returns the object behind h, panicking on a stale handle.
func (s *TransientSlab) Get(h Handle) any {
	obj, ok := s.TryGet(h)
	if !ok {
		panic(fmt.Sprintf("storage: stale transient slab handle %#x (epoch %d, handle gen %d)",
			uint32(h), s.epoch, h.Gen()))
	}
	return obj
}

// TryGet returns the object behind h and whether h is live in this epoch.
func (s *TransientSlab) TryGet(h Handle) (any, bool) {
	slot := h.Slot()
	if slot == 0 || int(slot) > len(s.objects) || h.Gen() != s.epoch {
		return nil, false
	}
	return s.objects[slot-1], true
}

// Reset reclaims all transient objects for the next evaluation.
func (s *TransientSlab) Reset() {
	for i := range s.objects {
		s.objects[i] = nil
	}
	s.objects = s.objects[:0]
	s.live = 0
	s.epoch++
	if s.epoch == 0 {
		s.epoch = 1
	}
}

// Live reports the number of objects allocated since the last Reset.
func (s *TransientSlab) Live() int { return s.live }

// DurableSlab is the coordinator-owned generational slab for committed
// workbook objects (spill arrays, stored closures/entities).
type DurableSlab struct {
	slots []any
	gens  []uint8
	free  []uint32
}

// NewDurableSlab returns a durable slab with slot 0 reserved.
func NewDurableSlab() *DurableSlab {
	return &DurableSlab{
		slots: make([]any, 1),
		gens:  make([]uint8, 1),
	}
}

// Alloc stores obj and returns its generational handle.
func (s *DurableSlab) Alloc(obj any) Handle {
	if n := len(s.free); n > 0 {
		slot := s.free[n-1]
		s.free = s.free[:n-1]
		s.slots[slot] = obj
		return MakeHandle(slot, s.gens[slot])
	}
	slot := uint32(len(s.slots))
	s.slots = append(s.slots, obj)
	s.gens = append(s.gens, 0)
	return MakeHandle(slot, s.gens[slot])
}

// Get returns the object for h, panicking on a stale generation.
func (s *DurableSlab) Get(h Handle) any {
	slot := h.Slot()
	if slot == 0 || int(slot) >= len(s.slots) {
		panic(fmt.Sprintf("storage: durable slab handle %#x has invalid slot", uint32(h)))
	}
	if s.gens[slot] != h.Gen() {
		panic(fmt.Sprintf("storage: stale durable slab handle %#x (slot gen %d, handle gen %d)",
			uint32(h), s.gens[slot], h.Gen()))
	}
	return s.slots[slot]
}

// TryGet returns the object behind h and whether h is live.
func (s *DurableSlab) TryGet(h Handle) (any, bool) {
	slot := h.Slot()
	if slot == 0 || int(slot) >= len(s.slots) || s.gens[slot] != h.Gen() {
		return nil, false
	}
	if s.slots[slot] == nil {
		return nil, false
	}
	return s.slots[slot], true
}

// Set replaces the object stored at a live handle (used to fill reserved
// placeholder slots during cyclic graph promotion).
func (s *DurableSlab) Set(h Handle, obj any) {
	slot := h.Slot()
	if slot == 0 || int(slot) >= len(s.slots) {
		panic(fmt.Sprintf("storage: durable slab set of invalid handle %#x", uint32(h)))
	}
	if s.gens[slot] != h.Gen() {
		panic(fmt.Sprintf("storage: durable slab set of stale handle %#x", uint32(h)))
	}
	s.slots[slot] = obj
}

// Free releases h, bumping the slot generation so stale handles are detected.
func (s *DurableSlab) Free(h Handle) {
	slot := h.Slot()
	if slot == 0 || int(slot) >= len(s.slots) {
		panic(fmt.Sprintf("storage: free of invalid durable slab handle %#x", uint32(h)))
	}
	if s.gens[slot] != h.Gen() {
		panic(fmt.Sprintf("storage: free of stale durable slab handle %#x", uint32(h)))
	}
	s.slots[slot] = nil
	s.gens[slot]++
	s.free = append(s.free, slot)
}

// Live reports the number of currently allocated slots.
func (s *DurableSlab) Live() int { return len(s.slots) - 1 - len(s.free) }

// SlabCloneFunc deep-copies obj for durable promotion. promote maps a
// transitive slab handle to its promoted durable handle (memoized by the
// promoter, including in-progress placeholders for cyclic graphs).
type SlabCloneFunc func(obj any, promote func(Handle) Handle) any

// SlabPromoter performs graph copy-promotion from a TransientSlab into a
// DurableSlab using a visited map so shared or cyclic handles are copied once.
type SlabPromoter struct {
	src     *TransientSlab
	dst     *DurableSlab
	visited map[Handle]Handle
}

// NewSlabPromoter returns a copy-promotion session.
func NewSlabPromoter(src *TransientSlab, dst *DurableSlab) *SlabPromoter {
	return &SlabPromoter{src: src, dst: dst, visited: make(map[Handle]Handle)}
}

// Promote deep-copies h and its transitive slab graph into dst.
func (p *SlabPromoter) Promote(h Handle, clone SlabCloneFunc) Handle {
	if h == NullHandle {
		return NullHandle
	}
	if out, ok := p.visited[h]; ok {
		return out
	}
	obj := p.src.Get(h)
	// Reserve the durable slot before descending so cycles terminate.
	out := p.dst.Alloc(nil)
	p.visited[h] = out
	var promoted any
	if clone != nil {
		promoted = clone(obj, func(child Handle) Handle { return p.Promote(child, clone) })
	} else {
		promoted = obj
	}
	p.dst.Set(out, promoted)
	return out
}

// CopyPromoteHandle deep-copies h from src into dst with visited-set
// memoization in a single call.
func CopyPromoteHandle(src *TransientSlab, dst *DurableSlab, h Handle, clone SlabCloneFunc) Handle {
	return NewSlabPromoter(src, dst).Promote(h, clone)
}
