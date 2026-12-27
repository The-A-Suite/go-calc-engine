package xls

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
)

const (
	cfbSignature = "\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"

	sectorFree  = 0xFFFFFFFF
	sectorEnd   = 0xFFFFFFFE
	sectorFAT   = 0xFFFFFFFD
	sectorDIFAT = 0xFFFFFFFC

	dirEntrySize = 128
)

type cfbDirEntry struct {
	name        string
	objType     byte
	startSector uint32
	size        uint64
}

type cfbFile struct {
	data           []byte
	sectorSize     int
	miniSectorSize int
	miniCutoff     uint64
	fat            []uint32
	miniFAT        []uint32
	entries        []cfbDirEntry
	rootIndex      int
	miniStream     []byte
}

func u16(b []byte, off int) uint16 {
	if off < 0 || off+2 > len(b) {
		return 0
	}
	return binary.LittleEndian.Uint16(b[off:])
}

func u32(b []byte, off int) uint32 {
	if off < 0 || off+4 > len(b) {
		return 0
	}
	return binary.LittleEndian.Uint32(b[off:])
}

func u64(b []byte, off int) uint64 {
	if off < 0 || off+8 > len(b) {
		return 0
	}
	return binary.LittleEndian.Uint64(b[off:])
}

func openCFB(data []byte) (*cfbFile, error) {
	if len(data) < 512 {
		return nil, fmt.Errorf("xls: compound file too small")
	}
	if string(data[:8]) != cfbSignature {
		return nil, fmt.Errorf("xls: not an OLE2 compound document")
	}
	if binary.LittleEndian.Uint16(data[28:30]) != 0xFFFE {
		return nil, fmt.Errorf("xls: unsupported compound-file byte order")
	}
	majorVersion := binary.LittleEndian.Uint16(data[26:28])
	sectorShift := binary.LittleEndian.Uint16(data[30:32])
	if sectorShift != 9 && sectorShift != 12 {
		return nil, fmt.Errorf("xls: unsupported sector shift %d", sectorShift)
	}
	miniShift := binary.LittleEndian.Uint16(data[32:34])
	if miniShift > sectorShift || miniShift < 1 {
		return nil, fmt.Errorf("xls: invalid mini sector shift %d", miniShift)
	}
	c := &cfbFile{
		data:           data,
		sectorSize:     1 << sectorShift,
		miniSectorSize: 1 << miniShift,
		miniCutoff:     uint64(binary.LittleEndian.Uint32(data[56:60])),
	}
	if c.miniCutoff == 0 {
		c.miniCutoff = 4096
	}
	numFat := binary.LittleEndian.Uint32(data[44:48])
	firstDir := binary.LittleEndian.Uint32(data[48:52])
	firstMiniFat := binary.LittleEndian.Uint32(data[60:64])
	numMiniFat := binary.LittleEndian.Uint32(data[64:68])
	firstDifat := binary.LittleEndian.Uint32(data[68:72])
	numDifat := binary.LittleEndian.Uint32(data[72:76])

	if err := c.readFAT(numFat, firstDifat, numDifat); err != nil {
		return nil, err
	}
	if err := c.readDirectory(firstDir, majorVersion); err != nil {
		return nil, err
	}
	if c.rootIndex < 0 || c.rootIndex >= len(c.entries) {
		return nil, fmt.Errorf("xls: compound file has no root entry")
	}
	if err := c.readMiniFAT(firstMiniFat, numMiniFat); err != nil {
		return nil, err
	}
	root := &c.entries[c.rootIndex]
	if root.size > 0 {
		mini, err := c.readRegularChain(root.startSector, root.size)
		if err != nil {
			return nil, fmt.Errorf("xls: read mini stream: %w", err)
		}
		c.miniStream = mini
	}
	return c, nil
}

func (c *cfbFile) sector(id uint32) ([]byte, error) {
	if id >= sectorDIFAT {
		return nil, fmt.Errorf("xls: invalid sector id 0x%X", id)
	}
	off := (uint64(id) + 1) * uint64(c.sectorSize)
	if off+uint64(c.sectorSize) > uint64(len(c.data)) {
		return nil, fmt.Errorf("xls: sector %d out of range", id)
	}
	return c.data[off : off+uint64(c.sectorSize)], nil
}

func (c *cfbFile) readFAT(numFat, firstDifat, numDifat uint32) error {
	difat := make([]uint32, 0, numFat)
	remaining := int(numFat)
	for i := 0; i < 109 && remaining > 0; i++ {
		id := binary.LittleEndian.Uint32(c.data[76+i*4:])
		if id == sectorFree || id == sectorEnd {
			break
		}
		difat = append(difat, id)
		remaining--
	}
	seen := make(map[uint32]bool)
	sid := firstDifat
	for remaining > 0 && numDifat > 0 && sid != sectorEnd && sid != sectorFree {
		if seen[sid] {
			return fmt.Errorf("xls: DIFAT chain cycle")
		}
		seen[sid] = true
		sec, err := c.sector(sid)
		if err != nil {
			return err
		}
		entries := c.sectorSize / 4
		for i := 0; i < entries-1 && remaining > 0; i++ {
			id := binary.LittleEndian.Uint32(sec[i*4:])
			if id == sectorFree || id == sectorEnd {
				continue
			}
			difat = append(difat, id)
			remaining--
		}
		sid = binary.LittleEndian.Uint32(sec[(entries-1)*4:])
	}
	if remaining > 0 {
		return fmt.Errorf("xls: FAT sector table is truncated")
	}
	entriesPerSector := c.sectorSize / 4
	fat := make([]uint32, 0, len(difat)*entriesPerSector)
	for _, fatSid := range difat {
		sec, err := c.sector(fatSid)
		if err != nil {
			return fmt.Errorf("xls: FAT sector: %w", err)
		}
		for i := 0; i < c.sectorSize; i += 4 {
			fat = append(fat, binary.LittleEndian.Uint32(sec[i:]))
		}
	}
	c.fat = fat
	return nil
}

func (c *cfbFile) readAllChain(start uint32) ([]byte, error) {
	var out []byte
	sid := start
	visited := 0
	limit := len(c.fat) + 1
	for sid != sectorEnd && sid != sectorFree {
		if sid >= sectorDIFAT || int(sid) >= len(c.fat) {
			return nil, fmt.Errorf("xls: invalid chain sector 0x%X", sid)
		}
		sec, err := c.sector(sid)
		if err != nil {
			return nil, err
		}
		out = append(out, sec...)
		sid = c.fat[sid]
		visited++
		if visited > limit {
			return nil, fmt.Errorf("xls: FAT chain cycle")
		}
	}
	return out, nil
}

func (c *cfbFile) readRegularChain(start uint32, size uint64) ([]byte, error) {
	if size == 0 {
		return nil, nil
	}
	out := make([]byte, 0, min(int(size), 1<<20))
	sid := start
	visited := 0
	limit := len(c.fat) + 1
	for uint64(len(out)) < size {
		if sid == sectorEnd || sid == sectorFree || sid >= sectorDIFAT {
			return nil, fmt.Errorf("xls: stream chain ended early")
		}
		if int(sid) >= len(c.fat) {
			return nil, fmt.Errorf("xls: invalid stream sector 0x%X", sid)
		}
		sec, err := c.sector(sid)
		if err != nil {
			return nil, err
		}
		need := size - uint64(len(out))
		if need > uint64(len(sec)) {
			need = uint64(len(sec))
		}
		out = append(out, sec[:need]...)
		if uint64(len(out)) >= size {
			break
		}
		sid = c.fat[sid]
		visited++
		if visited > limit {
			return nil, fmt.Errorf("xls: FAT chain cycle")
		}
	}
	return out, nil
}

func (c *cfbFile) readDirectory(firstDir uint32, majorVersion uint16) error {
	raw, err := c.readAllChain(firstDir)
	if err != nil {
		return fmt.Errorf("xls: directory: %w", err)
	}
	c.rootIndex = -1
	for off := 0; off+dirEntrySize <= len(raw); off += dirEntrySize {
		e := raw[off : off+dirEntrySize]
		objType := e[66]
		if objType == 0 {
			continue
		}
		nameLen := int(binary.LittleEndian.Uint16(e[64:66]))
		if nameLen < 2 {
			nameLen = 2
		}
		if nameLen > 64 {
			nameLen = 64
		}
		units := nameLen/2 - 1
		nameBytes := e[:units*2]
		name := decodeUTF16Units(nameBytes)
		start := binary.LittleEndian.Uint32(e[116:120])
		size := binary.LittleEndian.Uint64(e[120:128])
		if majorVersion == 3 {
			size &= 0xFFFFFFFF
		}
		entry := cfbDirEntry{name: name, objType: objType, startSector: start, size: size}
		if objType == 5 && c.rootIndex < 0 {
			c.rootIndex = len(c.entries)
		}
		c.entries = append(c.entries, entry)
	}
	if len(c.entries) == 0 {
		return fmt.Errorf("xls: compound file directory is empty")
	}
	return nil
}

func (c *cfbFile) readMiniFAT(firstMiniFat, numMiniFat uint32) error {
	if numMiniFat == 0 || firstMiniFat == sectorEnd || firstMiniFat == sectorFree {
		return nil
	}
	raw, err := c.readRegularChain(firstMiniFat, uint64(numMiniFat)*uint64(c.sectorSize))
	if err != nil {
		return fmt.Errorf("xls: mini FAT: %w", err)
	}
	mini := make([]uint32, 0, len(raw)/4)
	for i := 0; i+4 <= len(raw); i += 4 {
		mini = append(mini, binary.LittleEndian.Uint32(raw[i:]))
	}
	c.miniFAT = mini
	return nil
}

func (c *cfbFile) stream(name string) ([]byte, error) {
	idx := -1
	for i := range c.entries {
		if c.entries[i].objType == 2 && c.entries[i].name == name {
			idx = i
			break
		}
	}
	if idx < 0 {
		for i := range c.entries {
			if c.entries[i].objType == 2 && strings.EqualFold(c.entries[i].name, name) {
				idx = i
				break
			}
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("xls: stream %q not found", name)
	}
	e := &c.entries[idx]
	if e.size == 0 {
		return nil, nil
	}
	if e.size < c.miniCutoff {
		return c.readMiniChain(e.startSector, e.size)
	}
	return c.readRegularChain(e.startSector, e.size)
}

func (c *cfbFile) readMiniChain(start uint32, size uint64) ([]byte, error) {
	out := make([]byte, 0, min(int(size), 1<<20))
	sid := start
	visited := 0
	limit := len(c.miniFAT) + 1
	for uint64(len(out)) < size {
		if sid == sectorEnd || sid == sectorFree || sid >= sectorDIFAT {
			return nil, fmt.Errorf("xls: mini stream chain ended early")
		}
		off := uint64(sid) * uint64(c.miniSectorSize)
		if off+uint64(c.miniSectorSize) > uint64(len(c.miniStream)) {
			return nil, fmt.Errorf("xls: mini sector %d out of range", sid)
		}
		sec := c.miniStream[off : off+uint64(c.miniSectorSize)]
		need := size - uint64(len(out))
		if need > uint64(len(sec)) {
			need = uint64(len(sec))
		}
		out = append(out, sec[:need]...)
		if uint64(len(out)) >= size {
			break
		}
		if int(sid) >= len(c.miniFAT) {
			return nil, fmt.Errorf("xls: mini FAT index %d out of range", sid)
		}
		sid = c.miniFAT[sid]
		visited++
		if visited > limit {
			return nil, fmt.Errorf("xls: mini FAT chain cycle")
		}
	}
	return out, nil
}

func decodeUTF16Units(b []byte) string {
	if len(b)%2 != 0 {
		b = b[:len(b)-1]
	}
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+2 <= len(b); i += 2 {
		u := binary.LittleEndian.Uint16(b[i:])
		if u == 0 {
			break
		}
		units = append(units, u)
	}
	return string(utf16.Decode(units))
}
