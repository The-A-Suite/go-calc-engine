// Package storage provides the sparse tiled grid, columnar segments, and
// generational object slab backing workbook cell storage.
package storage

import "github.com/The-A-Suite/go-calc-engine/cell"

// Tile geometry: 64x64 = 4096 cells per tile.
const (
	TileSize     = 64
	CellsPerTile = TileSize * TileSize
)

// TileKey identifies a tile: (SheetID << 32) | (Row>>6 << 16) | (Col>>6).
type TileKey uint64

// MakeTileKey packs the tile key for a cell coordinate.
func MakeTileKey(sheet uint16, row, col uint32) TileKey {
	return TileKey(uint64(sheet)<<32 |
		uint64(row>>6)<<16 |
		uint64(col>>6))
}

// Sheet returns the sheet id encoded in the key.
func (k TileKey) Sheet() uint16 { return uint16(uint64(k) >> 32) }

// TileRow returns the tile's row index (row >> 6).
func (k TileKey) TileRow() uint32 { return uint32((uint64(k) >> 16) & 0x3FFF) }

// TileCol returns the tile's column index (col >> 6).
func (k TileKey) TileCol() uint32 { return uint32(uint64(k) & 0xFF) }

// Tile holds a flat, cache-friendly block of cells plus bitsets.
type Tile struct {
	Cells           [CellsPerTile]cell.CellValue
	PopulatedMask   [TileSize]uint64
	SpillGhostMask  [TileSize]uint64
	MutationVersion uint64
}

// LocalIndex maps worksheet row/col to the tile-local slot.
func LocalIndex(row, col uint32) int {
	return int((row&(TileSize-1))<<6 | (col & (TileSize - 1)))
}

// Set writes v at row/col and updates the populated mask and mutation version.
func (t *Tile) Set(row, col uint32, v cell.CellValue) {
	cell.AssertStoredValid(v)
	idx := LocalIndex(row, col)
	t.Cells[idx] = v
	if v.Type == cell.TypeEmpty {
		t.PopulatedMask[idx>>6] &^= 1 << (uint(idx) & 63)
	} else {
		t.PopulatedMask[idx>>6] |= 1 << (uint(idx) & 63)
	}
	t.MutationVersion++
}

// Get reads the value at row/col.
func (t *Tile) Get(row, col uint32) cell.CellValue {
	return t.Cells[LocalIndex(row, col)]
}

// IsPopulated reports whether row/col holds a non-empty value.
func (t *Tile) IsPopulated(row, col uint32) bool {
	idx := LocalIndex(row, col)
	return t.PopulatedMask[idx>>6]&(1<<uint(idx&63)) != 0
}

// SetGhost marks row/col as an active dynamic-array spill ghost cell.
func (t *Tile) SetGhost(row, col uint32) {
	idx := LocalIndex(row, col)
	t.SpillGhostMask[idx>>6] |= 1 << (uint(idx) & 63)
}

// ClearGhost clears the spill ghost bit for row/col.
func (t *Tile) ClearGhost(row, col uint32) {
	idx := LocalIndex(row, col)
	t.SpillGhostMask[idx>>6] &^= 1 << (uint(idx) & 63)
}

// IsGhost reports whether row/col is an active spill ghost cell.
func (t *Tile) IsGhost(row, col uint32) bool {
	idx := LocalIndex(row, col)
	return t.SpillGhostMask[idx>>6]&(1<<(uint(idx)&63)) != 0
}
