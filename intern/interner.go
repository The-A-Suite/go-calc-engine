// Package intern provides a concurrent string interner.
//
// IDs are stable while the string is live. ID 0 is permanently reserved for
// the empty string, so CellValue{Type: TypeString, Handle: 0} unambiguously
// represents "" (distinct from TypeEmpty).
package intern

import "sync"

// MaxInternedBytes is the default heap ceiling for interned string contents
// (512 MB). Intern returns false from TryIntern once a new string would push
// allocated bytes past the configured limit.
const MaxInternedBytes int64 = 512 << 20

const sweepThresholdPercent = 85

// Interner is a bidirectional string<->uint32 pool safe for concurrent use.
// It tracks allocated string bytes, per-entry last-seen epochs, and supports
// epoch-based sweeping of unreferenced strings. Swept slots are recycled so
// slot metadata is bounded by the peak live string count.
type Interner struct {
	mu       sync.RWMutex
	strs     []string
	lastSeen []uint64
	ids      map[string]uint32
	free     []uint32
	bytes    int64
	maxBytes int64
	epoch    uint64
}

// New returns an interner with slot 0 reserved for "" and the default ceiling.
func New() *Interner {
	return &Interner{
		strs:     make([]string, 1),
		lastSeen: make([]uint64, 1),
		ids:      make(map[string]uint32),
		maxBytes: MaxInternedBytes,
	}
}

// Intern returns the stable ID for s, allocating one if needed. It returns 0
// when a new string would exceed the configured byte ceiling.
func (in *Interner) Intern(s string) uint32 {
	id, _ := in.TryIntern(s)
	return id
}

// TryIntern returns the stable ID for s, allocating one if needed. ok is false
// when adding a new string would exceed the configured byte ceiling; existing
// entries always resolve.
func (in *Interner) TryIntern(s string) (id uint32, ok bool) {
	if s == "" {
		return 0, true
	}

	in.mu.RLock()
	id, found := in.ids[s]
	in.mu.RUnlock()
	if found {
		return id, true
	}

	in.mu.Lock()
	defer in.mu.Unlock()
	if id, found = in.ids[s]; found {
		return id, true
	}
	if in.maxBytes > 0 && in.bytes+int64(len(s)) > in.maxBytes {
		return 0, false
	}
	if n := len(in.free); n > 0 {
		id = in.free[n-1]
		in.free = in.free[:n-1]
		in.strs[id] = s
		in.lastSeen[id] = in.epoch
	} else {
		id = uint32(len(in.strs))
		in.strs = append(in.strs, s)
		in.lastSeen = append(in.lastSeen, in.epoch)
	}
	in.ids[s] = id
	in.bytes += int64(len(s))
	return id, true
}

// Get resolves id back to its string; unknown or swept IDs resolve to "".
func (in *Interner) Get(id uint32) string {
	in.mu.RLock()
	defer in.mu.RUnlock()
	if int(id) >= len(in.strs) {
		return ""
	}
	return in.strs[id]
}

// Len reports the number of live interned strings, including the reserved slot.
func (in *Interner) Len() int {
	in.mu.RLock()
	defer in.mu.RUnlock()
	return len(in.ids) + 1
}

// Bytes reports the total byte length of live interned strings.
func (in *Interner) Bytes() int64 {
	in.mu.RLock()
	defer in.mu.RUnlock()
	return in.bytes
}

// EstimatedOverheadBytes estimates the non-payload structural bytes used by
// the interner's slot arrays, ID map entries, and free list. Go runtime map
// and slice headers are implementation-dependent, so this is an estimate.
func (in *Interner) EstimatedOverheadBytes() int64 {
	in.mu.RLock()
	defer in.mu.RUnlock()
	return in.overheadLocked()
}

func (in *Interner) overheadLocked() int64 {
	const (
		stringHeaderBytes = 16
		lastSeenBytes     = 8
		mapEntryEstimate  = 32
		freeEntryBytes    = 4
	)
	return int64(len(in.strs))*stringHeaderBytes +
		int64(len(in.lastSeen))*lastSeenBytes +
		int64(len(in.ids))*mapEntryEstimate +
		int64(len(in.free))*freeEntryBytes
}

// MemoryBytes returns payload bytes plus EstimatedOverheadBytes.
func (in *Interner) MemoryBytes() int64 {
	in.mu.RLock()
	defer in.mu.RUnlock()
	return in.bytes + in.overheadLocked()
}

// MaxBytes reports the configured byte ceiling.
func (in *Interner) MaxBytes() int64 {
	in.mu.RLock()
	defer in.mu.RUnlock()
	return in.maxBytes
}

// SetMaxBytes configures the byte ceiling. A non-positive limit restores
// MaxInternedBytes.
func (in *Interner) SetMaxBytes(limit int64) {
	if limit <= 0 {
		limit = MaxInternedBytes
	}
	in.mu.Lock()
	in.maxBytes = limit
	in.mu.Unlock()
}

// NeedsSweep reports whether allocated bytes have reached the 85% sweep
// threshold of the configured ceiling.
func (in *Interner) NeedsSweep() bool {
	in.mu.RLock()
	defer in.mu.RUnlock()
	return in.maxBytes > 0 && in.bytes*100 >= in.maxBytes*sweepThresholdPercent
}

// SetEpoch records the current epoch stamped onto newly interned strings.
func (in *Interner) SetEpoch(epoch uint64) {
	in.mu.Lock()
	in.epoch = epoch
	in.mu.Unlock()
}

// Epoch reports the current epoch.
func (in *Interner) Epoch() uint64 {
	in.mu.RLock()
	defer in.mu.RUnlock()
	return in.epoch
}

// LastSeen reports the epoch in which id was last interned or marked live.
func (in *Interner) LastSeen(id uint32) uint64 {
	in.mu.RLock()
	defer in.mu.RUnlock()
	if int(id) >= len(in.lastSeen) {
		return 0
	}
	return in.lastSeen[id]
}

// SweepEpoch reclaims strings not reported live for the given epoch. The live
// callback is called for each live entry; returning true marks the entry seen
// in epoch and keeps it, returning false removes it from the pool, releases
// its byte accounting, and recycles its slot ID for future allocations. The ID
// map is rebuilt after reclamation to drop tombstones and excess buckets. It
// returns the number of entries freed.
func (in *Interner) SweepEpoch(epoch uint64, live func(id uint32) bool) int {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.epoch = epoch
	freed := 0
	for id := 1; id < len(in.strs); id++ {
		s := in.strs[id]
		if s == "" {
			continue
		}
		if live != nil && live(uint32(id)) {
			in.lastSeen[id] = epoch
			continue
		}
		delete(in.ids, s)
		in.bytes -= int64(len(s))
		in.strs[id] = ""
		in.lastSeen[id] = 0
		in.free = append(in.free, uint32(id))
		freed++
	}
	if freed > 0 {
		ids := make(map[string]uint32, len(in.ids))
		for id := 1; id < len(in.strs); id++ {
			if s := in.strs[id]; s != "" {
				ids[s] = uint32(id)
			}
		}
		in.ids = ids
	}
	return freed
}
