package storage

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestTileSetGetMaskVersion(t *testing.T) {
	var tile Tile

	if tile.IsPopulated(5, 9) {
		t.Fatal("fresh tile should be empty")
	}
	tile.Set(5, 9, cell.NewNumber(42))
	if v := tile.Get(5, 9); v.Type != cell.TypeNumber || v.Num != 42 {
		t.Fatalf("Get = %+v", v)
	}
	if !tile.IsPopulated(5, 9) {
		t.Fatal("PopulatedMask not set")
	}
	if tile.MutationVersion != 1 {
		t.Fatalf("MutationVersion = %d, want 1", tile.MutationVersion)
	}
}

func TestTileClearOnEmpty(t *testing.T) {
	var tile Tile
	tile.Set(1, 1, cell.NewNumber(1))
	tile.Set(1, 1, cell.NewEmpty())
	if tile.IsPopulated(1, 1) {
		t.Fatal("writing empty should clear the populated bit")
	}
	if tile.MutationVersion != 2 {
		t.Fatalf("MutationVersion = %d, want 2", tile.MutationVersion)
	}
}

func TestTileKeyDistinct(t *testing.T) {
	a := MakeTileKey(0, 0, 0)
	b := MakeTileKey(0, 64, 0)
	c := MakeTileKey(0, 0, 64)
	d := MakeTileKey(1, 0, 0)
	keys := map[TileKey]bool{a: true}
	for _, k := range []TileKey{b, c, d} {
		if keys[k] {
			t.Fatalf("tile key collision: %#x", k)
		}
		keys[k] = true
	}
}

func TestLocalIndex(t *testing.T) {
	if got := LocalIndex(0, 0); got != 0 {
		t.Fatalf("LocalIndex(0,0) = %d", got)
	}
	if got := LocalIndex(TileSize-1, TileSize-1); got != CellsPerTile-1 {
		t.Fatalf("LocalIndex(TileSize-1,TileSize-1) = %d", got)
	}
	if a, b := LocalIndex(TileSize+1, 2), LocalIndex(1, 2); a != b {
		t.Fatal("rows 1 and TileSize+1 share a tile-local slot (they live in different tiles)")
	}
}

func TestTileIsPopulatedLocal(t *testing.T) {
	var tile Tile
	row, col := uint32(TileSize+3), uint32(TileSize+5)
	tile.Set(row, col, cell.NewNumber(7))
	idx := LocalIndex(row, col)
	if !tile.IsPopulatedLocal(idx) {
		t.Fatalf("IsPopulatedLocal(%d) = false, want true", idx)
	}
	if tile.IsPopulatedLocal(idx + 1) {
		t.Fatalf("IsPopulatedLocal(%d) = true for empty slot", idx+1)
	}
	tile.Set(row, col, cell.NewEmpty())
	if tile.IsPopulatedLocal(idx) {
		t.Fatalf("IsPopulatedLocal(%d) = true after clearing", idx)
	}
}
