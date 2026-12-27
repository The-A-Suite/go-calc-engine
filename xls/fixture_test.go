package xls

import (
	"encoding/binary"
	"math"
	"sort"
	"testing"
	"unicode/utf16"
)

func put16(b []byte, off int, v uint16) {
	binary.LittleEndian.PutUint16(b[off:], v)
}

func put32(b []byte, off int, v uint32) {
	binary.LittleEndian.PutUint32(b[off:], v)
}

func put64(b []byte, off int, v uint64) {
	binary.LittleEndian.PutUint64(b[off:], v)
}

func recBytes(id uint16, data []byte) []byte {
	out := make([]byte, 4+len(data))
	put16(out, 0, id)
	put16(out, 2, uint16(len(data)))
	copy(out[4:], data)
	return out
}

func bofData(dt uint16) []byte {
	d := make([]byte, 16)
	put16(d, 0, 0x0600)
	put16(d, 2, dt)
	put16(d, 4, 0x0DBB)
	put16(d, 6, 0x07CC)
	return d
}

func shortUnicodeBytes(s string) []byte {
	runes := []rune(s)
	high := false
	for _, r := range runes {
		if r > 0xFF {
			high = true
			break
		}
	}
	out := make([]byte, 0, 2+len(runes)*2)
	out = append(out, byte(len(runes)))
	if high {
		out = append(out, 1)
		for _, u := range utf16.Encode(runes) {
			out = append(out, byte(u), byte(u>>8))
		}
	} else {
		out = append(out, 0)
		for _, r := range runes {
			out = append(out, byte(r))
		}
	}
	return out
}

func unicodeBytes(s string) []byte {
	runes := []rune(s)
	high := false
	for _, r := range runes {
		if r > 0xFF {
			high = true
			break
		}
	}
	out := make([]byte, 0, 3+len(runes)*2)
	out = append(out, byte(len(runes)), byte(len(runes)>>8))
	if high {
		out = append(out, 1)
		for _, u := range utf16.Encode(runes) {
			out = append(out, byte(u), byte(u>>8))
		}
	} else {
		out = append(out, 0)
		for _, r := range runes {
			out = append(out, byte(r))
		}
	}
	return out
}

// Test fonts: indices 0..3 are the four standard fonts (0-based FontIndex),
// index 4 is referenced by FontIndex 5 (one-based).
func testFonts() [][]byte {
	mk := func(height, grbit, icv, weight, sss uint16, uls byte, name string) []byte {
		d := make([]byte, 14)
		put16(d, 0, height)
		put16(d, 2, grbit)
		put16(d, 4, icv)
		put16(d, 6, weight)
		put16(d, 8, sss)
		d[10] = uls
		d = append(d, shortUnicodeBytes(name)...)
		return d
	}
	return [][]byte{
		mk(200, 0, 0x7FFF, 400, 0, 0, "Arial"),
		mk(200, 0, 0x7FFF, 700, 0, 0, "Arial"),
		mk(200, 0x0006, 0x7FFF, 400, 0, 0, "Arial"),
		mk(200, 0x0006, 0x7FFF, 700, 0, 0, "Arial"),
		mk(280, 0x000E, 10, 700, 0, 1, "Tahoma"),
	}
}

type testXF struct {
	ifnt                                 uint16
	ifmt                                 uint16
	align                                byte
	dgLeft, dgRight, dgTop, dgBottom     byte
	icvLeft, icvRight, icvTop, icvBottom byte
	icvFore, icvBack                     byte
	fls                                  byte
}

func (x testXF) bytes() []byte {
	b := make([]byte, 20)
	put16(b, 0, x.ifnt)
	put16(b, 2, x.ifmt)
	put16(b, 4, 0x0001)
	b[6] = x.align
	put16(b, 10, uint16(x.dgLeft)|uint16(x.dgRight)<<4|uint16(x.dgTop)<<8|uint16(x.dgBottom)<<12)
	put16(b, 12, uint16(x.icvLeft)|uint16(x.icvRight)<<7)
	tail := uint32(x.icvTop) | uint32(x.icvBottom)<<7 | uint32(x.fls)<<26
	put32(b, 14, tail)
	put16(b, 18, uint16(x.icvFore)|uint16(x.icvBack)<<7)
	return b
}

func defaultTestXFs() []testXF {
	return []testXF{
		{ifnt: 0, ifmt: 0, align: 0x20}, // 0: style XF
		{ifnt: 0, ifmt: 0, align: 0x20}, // 1: default cell XF
		{ // 2: styled cell XF (extra font 5, #,##0.00, center/wrap, fill yellow, bottom border)
			ifnt: 5, ifmt: 4, align: 0x1A,
			dgBottom: 1, icvBottom: 8,
			fls: 1, icvFore: 13, icvBack: 0x41,
		},
		{ifnt: 0, ifmt: 164, align: 0x20}, // 3: custom date format
		{ifnt: 0, ifmt: 9, align: 0x23},   // 4: percent, right aligned
	}
}

type xlSheetSpec struct {
	name    string
	state   byte
	dt      byte
	records [][]byte
}

type xlSpec struct {
	date1904    bool
	sst         []string
	sstSegments [][]byte
	formats     map[uint16]string
	xfs         []testXF
	sheets      []xlSheetSpec
}

func buildSST(strings []string) []byte {
	d := make([]byte, 8)
	put32(d, 0, uint32(len(strings)))
	put32(d, 4, uint32(len(strings)))
	for _, s := range strings {
		d = append(d, unicodeBytes(s)...)
	}
	return d
}

func buildWorkbookStream(t *testing.T, spec xlSpec) []byte {
	t.Helper()
	xfs := spec.xfs
	if xfs == nil {
		xfs = defaultTestXFs()
	}
	fonts := testFonts()

	sheetStreams := make([][]byte, len(spec.sheets))
	for i, sh := range spec.sheets {
		var s []byte
		s = append(s, recBytes(recBOF, bofData(0x0010))...)
		for _, r := range sh.records {
			s = append(s, r...)
		}
		s = append(s, recBytes(recEOF, nil)...)
		sheetStreams[i] = s
	}

	buildGlobals := func(offsets []uint32) []byte {
		var out []byte
		out = append(out, recBytes(recBOF, bofData(0x0005))...)
		cp := make([]byte, 2)
		put16(cp, 0, 1200)
		out = append(out, recBytes(recCodePage, cp)...)
		if spec.date1904 {
			dm := make([]byte, 2)
			put16(dm, 0, 1)
			out = append(out, recBytes(recDateMode, dm)...)
		}
		for _, f := range fonts {
			out = append(out, recBytes(recFont, f)...)
		}
		if len(spec.formats) > 0 {
			keys := make([]int, 0, len(spec.formats))
			for k := range spec.formats {
				keys = append(keys, int(k))
			}
			sort.Ints(keys)
			for _, k := range keys {
				d := make([]byte, 2)
				put16(d, 0, uint16(k))
				d = append(d, unicodeBytes(spec.formats[uint16(k)])...)
				out = append(out, recBytes(recFormat, d)...)
			}
		}
		for _, x := range xfs {
			out = append(out, recBytes(recXF, x.bytes())...)
		}
		// Self-referencing SupBook + one XTI per sheet.
		sb := make([]byte, 4)
		put16(sb, 0, uint16(len(spec.sheets)))
		put16(sb, 2, 0x0401)
		out = append(out, recBytes(recSupBook, sb)...)
		es := make([]byte, 2+6*len(spec.sheets))
		put16(es, 0, uint16(len(spec.sheets)))
		for i := range spec.sheets {
			off := 2 + i*6
			put16(es, off, 0)
			put16(es, off+2, uint16(i))
			put16(es, off+4, uint16(i))
		}
		out = append(out, recBytes(recExternSheet, es)...)
		if spec.sstSegments != nil {
			for i, seg := range spec.sstSegments {
				id := uint16(recContinue)
				if i == 0 {
					id = recSST
				}
				out = append(out, recBytes(id, seg)...)
			}
		} else if len(spec.sst) > 0 {
			out = append(out, recBytes(recSST, buildSST(spec.sst))...)
		}
		for i, sh := range spec.sheets {
			d := make([]byte, 6)
			put32(d, 0, offsets[i])
			d[4] = sh.state
			d[5] = sh.dt
			d = append(d, shortUnicodeBytes(sh.name)...)
			out = append(out, recBytes(recBoundSheet, d)...)
		}
		out = append(out, recBytes(recEOF, nil)...)
		return out
	}

	zeroOffsets := make([]uint32, len(spec.sheets))
	g0 := buildGlobals(zeroOffsets)
	offsets := make([]uint32, len(spec.sheets))
	cur := len(g0)
	for i := range sheetStreams {
		offsets[i] = uint32(cur)
		cur += len(sheetStreams[i])
	}
	g1 := buildGlobals(offsets)
	if len(g1) != len(g0) {
		t.Fatalf("globals size changed after patching offsets: %d != %d", len(g1), len(g0))
	}
	out := append([]byte{}, g1...)
	for _, s := range sheetStreams {
		out = append(out, s...)
	}
	return out
}

// --- sheet record builders ---

func rowRec(row, heightTwips uint16, hidden, unsynced bool) []byte {
	d := make([]byte, 16)
	put16(d, 0, row)
	put16(d, 6, heightTwips)
	var flags byte
	if hidden {
		flags |= 0x20
	}
	if unsynced {
		flags |= 0x40
	}
	d[12] = flags
	d[13] = 1 // reserved3 MUST be 1
	return recBytes(recRow, d)
}

func colInfoRec(first, last, width256 uint16, hidden, userSet bool) []byte {
	d := make([]byte, 12)
	put16(d, 0, first)
	put16(d, 2, last)
	put16(d, 4, width256)
	var flags byte
	if hidden {
		flags |= 0x01
	}
	if userSet {
		flags |= 0x02
	}
	d[8] = flags
	return recBytes(recColInfo, d)
}

func mergedCellsRec(rects [][4]uint16) []byte {
	d := make([]byte, 2+len(rects)*8)
	put16(d, 0, uint16(len(rects)))
	for i, r := range rects {
		off := 2 + i*8
		put16(d, off, r[0])
		put16(d, off+2, r[1])
		put16(d, off+4, r[2])
		put16(d, off+6, r[3])
	}
	return recBytes(recMergedCell, d)
}

func labelSSTRec(row, col, xf uint16, idx uint32) []byte {
	d := make([]byte, 10)
	put16(d, 0, row)
	put16(d, 2, col)
	put16(d, 4, xf)
	put32(d, 6, idx)
	return recBytes(recLabelSST, d)
}

func labelRec(id, row, col, xf uint16, s string) []byte {
	d := make([]byte, 6)
	put16(d, 0, row)
	put16(d, 2, col)
	put16(d, 4, xf)
	d = append(d, unicodeBytes(s)...)
	return recBytes(id, d)
}

func numberRec(row, col, xf uint16, v float64) []byte {
	d := make([]byte, 14)
	put16(d, 0, row)
	put16(d, 2, col)
	put16(d, 4, xf)
	put64(d, 6, math.Float64bits(v))
	return recBytes(recNumber, d)
}

func encodeRKInt(n int32) uint32 {
	return uint32(n)<<2 | 0x02
}

func rkRec(row, col, xf uint16, rk uint32) []byte {
	d := make([]byte, 10)
	put16(d, 0, row)
	put16(d, 2, col)
	put16(d, 4, xf)
	put32(d, 6, rk)
	return recBytes(recRK, d)
}

func mulRKRec(row, colFirst uint16, xfs []uint16, rks []uint32) []byte {
	d := make([]byte, 4+len(rks)*6+2)
	put16(d, 0, row)
	put16(d, 2, colFirst)
	for i, rk := range rks {
		off := 4 + i*6
		put16(d, off, xfs[i])
		put32(d, off+2, rk)
	}
	put16(d, 4+len(rks)*6, colFirst+uint16(len(rks)-1))
	return recBytes(recMulRK, d)
}

func boolErrRec(row, col, xf uint16, value byte, isErr bool) []byte {
	d := make([]byte, 8)
	put16(d, 0, row)
	put16(d, 2, col)
	put16(d, 4, xf)
	d[6] = value
	if isErr {
		d[7] = 1
	}
	return recBytes(recBoolErr, d)
}

func blankRec(row, col, xf uint16) []byte {
	d := make([]byte, 6)
	put16(d, 0, row)
	put16(d, 2, col)
	put16(d, 4, xf)
	return recBytes(recBlank, d)
}

func formulaNumVal(f float64) [8]byte {
	var v [8]byte
	put64(v[:], 0, math.Float64bits(f))
	return v
}

func formulaStringVal() [8]byte {
	var v [8]byte
	v[0] = 0x00
	v[6], v[7] = 0xFF, 0xFF
	return v
}

func formulaRec(row, col, xf uint16, val [8]byte, flags uint16, tokens []byte) []byte {
	d := make([]byte, 0, 22+len(tokens))
	head := make([]byte, 6)
	put16(head, 0, row)
	put16(head, 2, col)
	put16(head, 4, xf)
	d = append(d, head...)
	d = append(d, val[:]...)
	meta := make([]byte, 8)
	put16(meta, 0, flags)
	put16(meta, 6, uint16(len(tokens)))
	d = append(d, meta...)
	d = append(d, tokens...)
	return recBytes(recFormula, d)
}

func stringRec(s string) []byte {
	return recBytes(recString, unicodeBytes(s))
}

func shrFmlaRec(rowFirst, rowLast uint16, colFirst, colLast byte, cUse byte, tokens []byte) []byte {
	d := make([]byte, 10)
	put16(d, 0, rowFirst)
	put16(d, 2, rowLast)
	d[4] = colFirst
	d[5] = colLast
	d[6] = 0
	d[7] = cUse
	put16(d, 8, uint16(len(tokens)))
	d = append(d, tokens...)
	return recBytes(recShrFmla, d)
}

// --- Ptg token builders ---

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func ptgInt(v uint16) []byte {
	d := make([]byte, 3)
	d[0] = 0x1E
	put16(d, 1, v)
	return d
}

func ptgStr(s string) []byte {
	d := []byte{0x17}
	d = append(d, shortUnicodeBytes(s)...)
	return d
}

func ptgRef(row, col uint16, rowRel, colRel bool) []byte {
	colRaw := col & 0x3FFF
	if rowRel {
		colRaw |= 0x8000
	}
	if colRel {
		colRaw |= 0x4000
	}
	d := make([]byte, 5)
	d[0] = 0x24
	put16(d, 1, row)
	put16(d, 3, colRaw)
	return d
}

func ptgRefN(rowRaw, colBits uint16, rowRel, colRel bool) []byte {
	colRaw := colBits & 0x3FFF
	if rowRel {
		colRaw |= 0x8000
	}
	if colRel {
		colRaw |= 0x4000
	}
	d := make([]byte, 5)
	d[0] = 0x2C
	put16(d, 1, rowRaw)
	put16(d, 3, colRaw)
	return d
}

func ptgArea(row1, row2, col1, col2 uint16, r1rel, c1rel, r2rel, c2rel bool) []byte {
	c1raw := col1 & 0x3FFF
	if r1rel {
		c1raw |= 0x8000
	}
	if c1rel {
		c1raw |= 0x4000
	}
	c2raw := col2 & 0x3FFF
	if r2rel {
		c2raw |= 0x8000
	}
	if c2rel {
		c2raw |= 0x4000
	}
	d := make([]byte, 9)
	d[0] = 0x25
	put16(d, 1, row1)
	put16(d, 3, row2)
	put16(d, 5, c1raw)
	put16(d, 7, c2raw)
	return d
}

func ptgRef3d(ixti, row, col uint16, rowRel, colRel bool) []byte {
	colRaw := col & 0x3FFF
	if rowRel {
		colRaw |= 0x8000
	}
	if colRel {
		colRaw |= 0x4000
	}
	d := make([]byte, 7)
	d[0] = 0x3A
	put16(d, 1, ixti)
	put16(d, 3, row)
	put16(d, 5, colRaw)
	return d
}

func ptgFuncVar(id uint16, cparams byte) []byte {
	d := make([]byte, 4)
	d[0] = 0x22
	d[1] = cparams
	put16(d, 2, id)
	return d
}

// --- OLE2 compound-file writer for tests ---

func cfbDirEntryBytes(name string, objType byte, start uint32, size uint64, child uint32) []byte {
	e := make([]byte, 128)
	units := utf16.Encode([]rune(name))
	for i, u := range units {
		if i >= 31 {
			break
		}
		put16(e, i*2, u)
	}
	put16(e, 64, uint16((len(units)+1)*2))
	e[66] = objType
	e[67] = 0x01
	put32(e, 68, sectorFree)
	put32(e, 72, sectorFree)
	put32(e, 76, child)
	put32(e, 116, start)
	put64(e, 120, size)
	return e
}

func writeCFB(t *testing.T, streamName string, stream []byte) []byte {
	t.Helper()
	const (
		sectorSize = 512
		miniSize   = 64
		cutoff     = 4096
	)
	useMini := len(stream) < cutoff

	var sectors [][]byte
	var fat []uint32
	allocSector := func() uint32 {
		id := uint32(len(sectors))
		sectors = append(sectors, make([]byte, sectorSize))
		fat = append(fat, sectorFree)
		return id
	}
	writeChain := func(data []byte) uint32 {
		if len(data) == 0 {
			return sectorEnd
		}
		n := (len(data) + sectorSize - 1) / sectorSize
		first := allocSector()
		cur := first
		for i := 0; i < n; i++ {
			if i > 0 {
				next := allocSector()
				fat[cur] = next
				cur = next
			}
			start := i * sectorSize
			end := start + sectorSize
			if end > len(data) {
				end = len(data)
			}
			copy(sectors[cur], data[start:end])
		}
		fat[cur] = sectorEnd
		return first
	}

	var wbStart, rootStart, miniFatStart uint32
	var rootSize uint64
	var numMiniFat uint32
	if useMini {
		nMini := (len(stream) + miniSize - 1) / miniSize
		miniData := make([]byte, nMini*miniSize)
		copy(miniData, stream)
		rootStart = writeChain(miniData)
		rootSize = uint64(len(miniData))
		// MiniFAT entries.
		nEntries := nMini
		if nEntries < 128 {
			nEntries = 128
		}
		miniFat := make([]byte, nEntries*4)
		for i := 0; i < nMini; i++ {
			if i == nMini-1 {
				put32(miniFat, i*4, sectorEnd)
			} else {
				put32(miniFat, i*4, uint32(i+1))
			}
		}
		for i := nMini; i < nEntries; i++ {
			put32(miniFat, i*4, sectorFree)
		}
		if len(miniFat) > sectorSize {
			t.Fatalf("test mini stream too large for one mini FAT sector")
		}
		miniFatStart = writeChain(miniFat)
		numMiniFat = 1
		wbStart = 0
	} else {
		wbStart = writeChain(stream)
		rootStart = sectorEnd
	}

	dirID := allocSector()
	fatID := allocSector()
	fat[fatID] = sectorFAT
	fat[dirID] = sectorEnd

	var dir []byte
	dir = append(dir, cfbDirEntryBytes("Root Entry", 5, rootStart, rootSize, 1)...)
	dir = append(dir, cfbDirEntryBytes(streamName, 2, wbStart, uint64(len(stream)), sectorFree)...)
	dir = append(dir, make([]byte, 128)...)
	dir = append(dir, make([]byte, 128)...)
	copy(sectors[dirID], dir)

	if len(fat) > sectorSize/4 {
		t.Fatalf("test compound file needs more than one FAT sector (%d entries)", len(fat))
	}
	fatSector := make([]byte, sectorSize)
	for i := range fatSector {
		fatSector[i] = 0xFF
	}
	for i, v := range fat {
		put32(fatSector, i*4, v)
	}
	copy(sectors[fatID], fatSector)

	header := make([]byte, 512)
	copy(header, []byte(cfbSignature))
	put16(header, 26, 3) // major version
	put16(header, 28, 0xFFFE)
	put16(header, 30, 9) // sector shift
	put16(header, 32, 6) // mini sector shift
	put32(header, 44, 1) // num FAT sectors
	put32(header, 48, dirID)
	put32(header, 56, cutoff)
	if useMini {
		put32(header, 60, miniFatStart)
		put32(header, 64, numMiniFat)
	} else {
		put32(header, 60, sectorEnd)
		put32(header, 64, 0)
	}
	put32(header, 68, sectorEnd)
	put32(header, 72, 0)
	for i := 0; i < 109; i++ {
		put32(header, 76+i*4, sectorFree)
	}
	put32(header, 76, fatID)

	out := append([]byte{}, header...)
	for _, s := range sectors {
		out = append(out, s...)
	}
	return out
}

func buildXLSBytes(t *testing.T, spec xlSpec) []byte {
	t.Helper()
	stream := buildWorkbookStream(t, spec)
	if len(stream) >= 4096 {
		t.Fatalf("test workbook stream unexpectedly large (%d bytes); tests assume the mini-stream path", len(stream))
	}
	return writeCFB(t, "Workbook", stream)
}
