package storage

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func BenchmarkTileGet(b *testing.B) {
	var tile Tile
	for r := uint32(0); r < TileSize; r++ {
		tile.Set(r, r, cell.NewNumber(float64(r)))
	}
	b.ReportAllocs()
	var sink cell.CellValue
	for i := 0; i < b.N; i++ {
		idx := uint32(i) & (TileSize - 1)
		sink = tile.Get(idx, idx)
	}
	_ = sink
}

func BenchmarkObjSlabAlloc(b *testing.B) {
	s := NewSlab()
	obj := &box{7}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		h := s.Alloc(obj)
		if s.Get(h) != obj {
			b.Fatal("slab returned wrong object")
		}
		s.Free(h)
	}
}
