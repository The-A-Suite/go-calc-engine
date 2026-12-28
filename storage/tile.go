// Package storage provides the sparse tiled grid, columnar segments, and
// generational object slab backing workbook cell storage.
package storage

import "github.com/The-A-Suite/go-calc-engine/cell"

// Tile geometry: 16x16 = 256 cells per tile. Small tiles keep narrow sheets
// (a handful of columns) from paying for a wide 64-column block per tile.
const (
	TileBits     = 4
	TileSize     = 1 << TileBits
	CellsPerTile = TileSize * TileSize
)

// TileKey identifies a tile: (SheetID << 32) | (Row>>TileBits << 16) | (Col>>TileBits).
type TileKey uint64

// MakeTileKey packs the tile key for a cell coordinate.
func MakeTileKey(sheet uint16, row, col uint32) TileKey {
	return TileKey(uint64(sheet)<<32 |
		uint64(row>>TileBits)<<16 |
		uint64(col>>TileBits))
}

// Sheet returns the sheet id encoded in the key.
func (k TileKey) Sheet() uint16 { return uint16(uint64(k) >> 32) }

// TileRow returns the tile's row index (row >> TileBits).
func (k TileKey) TileRow() uint32 { return uint32((uint64(k) >> 16) & 0xFFFF) }

// TileCol returns the tile's column index (col >> TileBits).
func (k TileKey) TileCol() uint32 { return uint32(uint64(k) & 0xFFFF) }

// Tile holds a flat, cache-friendly block of cells plus bitsets.
type Tile struct {
	Cells           [CellsPerTile]cell.CellValue
	PopulatedMask   [TileSize]uint64 // one row-major word per tile-local row; bit = local column
	SpillGhostMask  [TileSize]uint64 // one row-major word per tile-local row; bit = local column
	MutationVersion uint64
}

// LocalIndex maps worksheet row/col to the tile-local slot.
func LocalIndex(row, col uint32) int {
	return int((row&(TileSize-1))<<TileBits | (col & (TileSize - 1)))
}

// Set writes v at row/col and updates the populated mask and mutation version.
func (t *Tile) Set(row, col uint32, v cell.CellValue) {
	cell.AssertStoredValid(v)
	idx := LocalIndex(row, col)
	t.Cells[idx] = v
	lr := row & (TileSize - 1)
	bit := uint64(1) << (col & (TileSize - 1))
	if v.Type == cell.TypeEmpty {
		t.PopulatedMask[lr] &^= bit
	} else {
		t.PopulatedMask[lr] |= bit
	}
	t.MutationVersion++
}

// Get reads the value at row/col.
func (t *Tile) Get(row, col uint32) cell.CellValue {
	return t.Cells[LocalIndex(row, col)]
}

// IsPopulated reports whether row/col holds a non-empty value.
func (t *Tile) IsPopulated(row, col uint32) bool {
	return t.PopulatedMask[row&(TileSize-1)]&(uint64(1)<<(col&(TileSize-1))) != 0
}

// IsPopulatedLocal reports whether the dense tile-local slot idx (row-major
// with stride TileSize) holds a non-empty value.
func (t *Tile) IsPopulatedLocal(idx int) bool {
	if idx < 0 || idx >= CellsPerTile {
		return false
	}
	return t.PopulatedMask[idx>>TileBits]&(uint64(1)<<(uint(idx)&(TileSize-1))) != 0
}

// SetGhost marks row/col as an active dynamic-array spill ghost cell.
func (t *Tile) SetGhost(row, col uint32) {
	t.SpillGhostMask[row&(TileSize-1)] |= uint64(1) << (col & (TileSize - 1))
}

// ClearGhost clears the spill ghost bit for row/col.
func (t *Tile) ClearGhost(row, col uint32) {
	t.SpillGhostMask[row&(TileSize-1)] &^= uint64(1) << (col & (TileSize - 1))
}

// IsGhost reports whether row/col is an active spill ghost cell.
func (t *Tile) IsGhost(row, col uint32) bool {
	return t.SpillGhostMask[row&(TileSize-1)]&(uint64(1)<<(col&(TileSize-1))) != 0
}
