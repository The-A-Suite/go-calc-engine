package formula

import (
	"strings"
	"unicode"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// RangeVersionSource is implemented by cell sources that can report a
// mutation version for a rectangle. When present, exact-match lookup hash
// indices are cached per (range, version) across VM runs. Sources without it
// still cache indices within a single Run, and the cache is cleared at the
// start of each Run so host mutations are never observed stale.
type RangeVersionSource interface {
	RangeVersion(sheet uint16, r1, c1, r2, c2 uint32) uint64
}

// DefaultLookupCacheSize is the default per-VM capacity of the exact-match
// lookup index cache.
const DefaultLookupCacheSize = 256

type lookupCacheKey struct {
	rect    RangeRect
	version uint64
}

type lookupCacheEntry struct {
	idx    *lookupIndex
	issued uint64
}

type lookupValueKey struct {
	typ cell.ValueType
	num float64
	b   bool
	str string
}

type lookupIndex struct {
	first    map[lookupValueKey]int32
	last     map[lookupValueKey]int32
	hasEmpty bool
	hasError bool
}

// lookupIndexFor returns a cached exact-match index for a 1-D rectangle, or
// nil when the rectangle is not one-dimensional.
func (vm *VM) lookupIndexFor(rect RangeRect) *lookupIndex {
	version := uint64(0)
	if src, ok := vm.src.(RangeVersionSource); ok {
		version = src.RangeVersion(rect.Sheet, rect.R1, rect.C1, rect.R2, rect.C2)
	}
	key := lookupCacheKey{rect: rect, version: version}
	if vm.lookupCache != nil {
		if e := vm.lookupCache[key]; e != nil {
			vm.lookupCacheClock++
			e.issued = vm.lookupCacheClock
			vm.lookupHits++
			return e.idx
		}
	}
	idx := vm.buildLookupIndex(rect)
	if idx == nil {
		return nil
	}
	vm.storeLookupIndex(key, idx)
	return idx
}

func (vm *VM) lookupCacheCapacity() int {
	if vm.lookupCacheCap > 0 {
		return vm.lookupCacheCap
	}
	return DefaultLookupCacheSize
}

// SetLookupCacheSize changes this VM's lookup-index LRU capacity. Non-positive
// values restore DefaultLookupCacheSize; entries beyond the new capacity are
// evicted least-recently-used first.
func (vm *VM) SetLookupCacheSize(n int) {
	if n <= 0 {
		n = DefaultLookupCacheSize
	}
	vm.lookupCacheCap = n
	for len(vm.lookupCache) > n {
		vm.evictOneLookupIndex()
	}
}

func (vm *VM) storeLookupIndex(key lookupCacheKey, idx *lookupIndex) {
	limit := vm.lookupCacheCapacity()
	if vm.lookupCache == nil {
		vm.lookupCache = make(map[lookupCacheKey]*lookupCacheEntry)
	}
	if _, exists := vm.lookupCache[key]; !exists {
		for len(vm.lookupCache) >= limit {
			if !vm.evictOneLookupIndex() {
				break
			}
		}
	}
	vm.lookupCacheClock++
	vm.lookupCache[key] = &lookupCacheEntry{idx: idx, issued: vm.lookupCacheClock}
}

func (vm *VM) evictOneLookupIndex() bool {
	var (
		evictKey    lookupCacheKey
		evictIssued uint64
		found       bool
	)
	for k, e := range vm.lookupCache {
		if !found || e.issued < evictIssued {
			evictKey, evictIssued, found = k, e.issued, true
		}
	}
	if !found {
		return false
	}
	delete(vm.lookupCache, evictKey)
	return true
}

func (vm *VM) resetLookupCache() {
	if len(vm.lookupCache) > 0 {
		clear(vm.lookupCache)
	}
	vm.lookupCacheClock = 0
}

func (vm *VM) lookupSourceVersioned() bool {
	_, ok := vm.src.(RangeVersionSource)
	return ok
}

func (vm *VM) buildLookupIndex(rect RangeRect) *lookupIndex {
	rows := int(rect.R2-rect.R1) + 1
	cols := int(rect.C2-rect.C1) + 1
	if (rows != 1 && cols != 1) || rows <= 0 || cols <= 0 {
		return nil
	}
	idx := &lookupIndex{
		first: make(map[lookupValueKey]int32),
		last:  make(map[lookupValueKey]int32),
	}
	n := rows
	if cols > n {
		n = cols
	}
	for i := 0; i < n; i++ {
		var c cell.Coord
		if rows == 1 {
			c = cell.MakeCoord(rect.Sheet, rect.R1, rect.C1+uint32(i))
		} else {
			c = cell.MakeCoord(rect.Sheet, rect.R1+uint32(i), rect.C1)
		}
		cv := vm.src.CellAt(c)
		switch cv.Type {
		case cell.TypeEmpty:
			idx.hasEmpty = true
		case cell.TypeError:
			idx.hasError = true
		default:
			k, ok := lookupKeyOf(cv, vm.resolve)
			if !ok {
				idx.hasError = true
				continue
			}
			if _, exists := idx.first[k]; !exists {
				idx.first[k] = int32(i)
			}
			idx.last[k] = int32(i)
		}
	}
	return idx
}

// lookupKeyOf maps a non-error, non-empty value to a comparable lookup key
// whose equality matches cell.Equal (case-insensitive text, same-type values).
func lookupKeyOf(c cell.CellValue, res cell.StringResolver) (lookupValueKey, bool) {
	switch c.Type {
	case cell.TypeNumber:
		if c.Num == 0 {
			c.Num = 0 // normalize -0.0
		}
		return lookupValueKey{typ: cell.TypeNumber, num: c.Num}, true
	case cell.TypeBool:
		return lookupValueKey{typ: cell.TypeBool, b: c.Bool}, true
	case cell.TypeString:
		return lookupValueKey{typ: cell.TypeString, str: foldLookupString(res(c.Handle))}, true
	}
	return lookupValueKey{}, false
}

// foldLookupString maps each rune to the minimum member of its Unicode
// simple-fold cycle, so equal keys exist iff strings.EqualFold would match.
func foldLookupString(s string) string {
	if isASCII(s) {
		lower := make([]byte, len(s))
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			lower[i] = c
		}
		return string(lower)
	}
	var b strings.Builder
	for _, r := range s {
		min := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < min {
				min = f
			}
		}
		b.WriteRune(min)
	}
	return b.String()
}

// lookupWildcardPattern reports whether a lookup text needs linear wildcard
// matching rather than the exact-match hash index.
func lookupWildcardPattern(lookup cell.CellValue, res cell.StringResolver) bool {
	if lookup.Type != cell.TypeString {
		return false
	}
	pat := res(lookup.Handle)
	return containsWildcard(pat) || strings.IndexByte(pat, '~') >= 0
}

// lookupEmptyUnsafe reports whether indexing could diverge from Excel's
// non-transitive empty equality (empty matches 0, "", and FALSE).
func lookupEmptyUnsafe(lookup cell.CellValue, idx *lookupIndex, res cell.StringResolver) bool {
	if lookup.Type == cell.TypeEmpty {
		return true
	}
	if !idx.hasEmpty {
		return false
	}
	eq, _, hasErr := cell.Equal(lookup, cell.NewEmpty(), res)
	return hasErr || eq
}

// lookupIndexLookup finds the first/last offset for lookup, returning found
// and whether the cache is applicable. ok is false when the caller must fall
// back to its linear scan to preserve exact semantics.
func (vm *VM) lookupIndexFind(idx *lookupIndex, lookup cell.CellValue, reverse bool) (offset int, found bool, ok bool) {
	if idx == nil || lookup.Type == cell.TypeError || lookupWildcardPattern(lookup, vm.resolve) {
		return 0, false, false
	}
	if lookupEmptyUnsafe(lookup, idx, vm.resolve) {
		return 0, false, false
	}
	key, serializable := lookupKeyOf(lookup, vm.resolve)
	if !serializable {
		return 0, false, false
	}
	table := idx.first
	if reverse {
		table = idx.last
	}
	if off, hit := table[key]; hit {
		return int(off), true, true
	}
	return 0, false, true
}
