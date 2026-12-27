package xls

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"unicode/utf16"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

const (
	recBOF         = 0x0809
	recEOF         = 0x000A
	recBoundSheet  = 0x0085
	recCodePage    = 0x0042
	recDateMode    = 0x0022
	recFont        = 0x0031
	recFormat      = 0x041E
	recXF          = 0x00E0
	recSST         = 0x00FC
	recContinue    = 0x003C
	recExternSheet = 0x0017
	recSupBook     = 0x01AE
	recPalette     = 0x0092

	recRow        = 0x0208
	recColInfo    = 0x007D
	recDefColW    = 0x0055
	recMergedCell = 0x00E5
	recLabelSST   = 0x00FD
	recLabel      = 0x0204
	recRString    = 0x00D6
	recNumber     = 0x0203
	recRK         = 0x027E
	recMulRK      = 0x00BD
	recFormula    = 0x0006
	recString     = 0x0207
	recBoolErr    = 0x0205
	recBlank      = 0x0201
	recMulBlank   = 0x00BE
	recShrFmla    = 0x04BC
)

type biffRecord struct {
	id   uint16
	data []byte
	pos  int
}

type boundSheet struct {
	name  string
	pos   uint32
	state byte
	dt    byte
}

type fontRec struct {
	height    uint16
	italic    bool
	strike    bool
	bold      bool
	icv       uint16
	sss       uint16
	uls       byte
	underline bool
	name      string
}

type xfRec struct {
	ifnt      uint16
	ifmt      uint16
	alc       byte
	alcV      byte
	wrap      bool
	dgLeft    byte
	dgRight   byte
	dgTop     byte
	dgBottom  byte
	icvLeft   byte
	icvRight  byte
	icvTop    byte
	icvBottom byte
	icvFore   byte
	icvBack   byte
	fls       byte
}

type supBook struct {
	internal bool
	ctab     uint16
}

type xti struct {
	iSupBook  uint16
	itabFirst int16
	itabLast  int16
}

type globals struct {
	sheets   []boundSheet
	sst      []string
	formats  map[uint16]string
	fonts    []fontRec
	xfs      []xfRec
	palette  map[int]string
	date1904 bool
	xti      []xti
	supBooks []supBook
}

func readRecordAt(stream []byte, pos int) (biffRecord, int, error) {
	if pos < 0 || pos+4 > len(stream) {
		return biffRecord{}, pos, fmt.Errorf("xls: truncated record header at offset %d", pos)
	}
	id := binary.LittleEndian.Uint16(stream[pos:])
	size := int(binary.LittleEndian.Uint16(stream[pos+2:]))
	end := pos + 4 + size
	if end > len(stream) || end < pos {
		return biffRecord{}, pos, fmt.Errorf("xls: truncated record 0x%04X at offset %d", id, pos)
	}
	return biffRecord{id: id, data: stream[pos+4 : end], pos: pos}, end, nil
}

func collectContinued(stream []byte, next int, first []byte) ([][]byte, int, error) {
	segs := [][]byte{first}
	pos := next
	for pos+4 <= len(stream) && binary.LittleEndian.Uint16(stream[pos:]) == recContinue {
		rec, np, err := readRecordAt(stream, pos)
		if err != nil {
			return nil, pos, err
		}
		segs = append(segs, rec.data)
		pos = np
	}
	return segs, pos, nil
}

func parseGlobals(stream []byte) (*globals, error) {
	rec, next, err := readRecordAt(stream, 0)
	if err != nil {
		return nil, err
	}
	if rec.id != recBOF {
		return nil, fmt.Errorf("xls: expected workbook globals BOF, got record 0x%04X", rec.id)
	}
	if len(rec.data) < 4 {
		return nil, fmt.Errorf("xls: truncated BOF record")
	}
	version := binary.LittleEndian.Uint16(rec.data[0:2])
	dt := binary.LittleEndian.Uint16(rec.data[2:4])
	if version != 0x0600 {
		return nil, fmt.Errorf("xls: unsupported BIFF version 0x%04X (BIFF8 required)", version)
	}
	if dt != 0x0005 {
		return nil, fmt.Errorf("xls: expected workbook globals substream, got type 0x%04X", dt)
	}
	g := &globals{
		formats: make(map[uint16]string),
		palette: make(map[int]string, len(defaultPalette)),
	}
	for k, v := range defaultPalette {
		g.palette[k] = v
	}
	pos := next
	for pos < len(stream) {
		rec, next, err := readRecordAt(stream, pos)
		if err != nil {
			return nil, err
		}
		switch rec.id {
		case recEOF:
			pos = next
			if len(g.sheets) == 0 {
				return nil, fmt.Errorf("xls: workbook has no sheets")
			}
			return g, nil
		case recSST:
			segs, np, err := collectContinued(stream, next, rec.data)
			if err != nil {
				return nil, err
			}
			sst, err := parseSST(segs)
			if err != nil {
				return nil, err
			}
			g.sst = sst
			pos = np
			continue
		case recDateMode:
			if len(rec.data) >= 2 && binary.LittleEndian.Uint16(rec.data) == 1 {
				g.date1904 = true
			}
		case recBoundSheet:
			bs, err := parseBoundSheet(rec.data)
			if err != nil {
				return nil, err
			}
			g.sheets = append(g.sheets, bs)
		case recFont:
			f, err := parseFontRecord(rec.data)
			if err != nil {
				return nil, err
			}
			g.fonts = append(g.fonts, f)
		case recFormat:
			if len(rec.data) < 5 {
				return nil, fmt.Errorf("xls: truncated FORMAT record")
			}
			ifmt := binary.LittleEndian.Uint16(rec.data[0:2])
			s, _, err := parseXLUnicodeString(rec.data, 2)
			if err != nil {
				return nil, fmt.Errorf("xls: FORMAT record: %w", err)
			}
			g.formats[ifmt] = s
		case recXF:
			xf, err := parseXFRecord(rec.data)
			if err != nil {
				return nil, err
			}
			g.xfs = append(g.xfs, xf)
		case recPalette:
			parsePaletteRecord(g, rec.data)
		case recSupBook:
			if len(rec.data) < 4 {
				return nil, fmt.Errorf("xls: truncated SUPBOOK record")
			}
			ctab := binary.LittleEndian.Uint16(rec.data[0:2])
			cch := binary.LittleEndian.Uint16(rec.data[2:4])
			g.supBooks = append(g.supBooks, supBook{internal: cch == 0x0401, ctab: ctab})
		case recExternSheet:
			if len(rec.data) < 2 {
				return nil, fmt.Errorf("xls: truncated EXTERNSHEET record")
			}
			count := int(binary.LittleEndian.Uint16(rec.data[0:2]))
			if 2+count*6 > len(rec.data) {
				return nil, fmt.Errorf("xls: truncated EXTERNSHEET XTI list")
			}
			g.xti = make([]xti, count)
			for i := 0; i < count; i++ {
				off := 2 + i*6
				g.xti[i] = xti{
					iSupBook:  binary.LittleEndian.Uint16(rec.data[off:]),
					itabFirst: int16(binary.LittleEndian.Uint16(rec.data[off+2:])),
					itabLast:  int16(binary.LittleEndian.Uint16(rec.data[off+4:])),
				}
			}
		case recCodePage, recContinue:
			// Unused for BIFF8 Unicode strings.
		}
		pos = next
	}
	if len(g.sheets) == 0 {
		return nil, fmt.Errorf("xls: workbook has no sheets")
	}
	return g, nil
}

func parseBoundSheet(data []byte) (boundSheet, error) {
	if len(data) < 8 {
		return boundSheet{}, fmt.Errorf("xls: truncated BOUNDSHEET record")
	}
	bs := boundSheet{
		pos:   binary.LittleEndian.Uint32(data[0:4]),
		state: data[4] & 0x03,
		dt:    data[5],
	}
	name, _, err := parseShortUnicodeString(data, 6)
	if err != nil {
		return boundSheet{}, fmt.Errorf("xls: BOUNDSHEET name: %w", err)
	}
	bs.name = name
	return bs, nil
}

func parseFontRecord(data []byte) (fontRec, error) {
	if len(data) < 16 {
		return fontRec{}, fmt.Errorf("xls: truncated FONT record")
	}
	f := fontRec{
		height: binary.LittleEndian.Uint16(data[0:2]),
		icv:    binary.LittleEndian.Uint16(data[4:6]),
		sss:    binary.LittleEndian.Uint16(data[8:10]),
		uls:    data[10],
	}
	grbit := binary.LittleEndian.Uint16(data[2:4])
	weight := binary.LittleEndian.Uint16(data[6:8])
	f.italic = grbit&0x0002 != 0
	f.strike = grbit&0x0008 != 0
	f.bold = weight >= 700
	f.underline = f.uls != 0
	name, _, err := parseShortUnicodeString(data, 14)
	if err != nil {
		return fontRec{}, fmt.Errorf("xls: FONT name: %w", err)
	}
	f.name = name
	return f, nil
}

func parseXFRecord(data []byte) (xfRec, error) {
	if len(data) < 20 {
		return xfRec{}, fmt.Errorf("xls: truncated XF record")
	}
	xf := xfRec{
		ifnt: binary.LittleEndian.Uint16(data[0:2]),
		ifmt: binary.LittleEndian.Uint16(data[2:4]),
	}
	align := data[6]
	xf.alc = align & 0x07
	xf.wrap = align&0x08 != 0
	xf.alcV = (align >> 4) & 0x07
	borders := binary.LittleEndian.Uint16(data[10:12])
	xf.dgLeft = byte(borders & 0x0F)
	xf.dgRight = byte((borders >> 4) & 0x0F)
	xf.dgTop = byte((borders >> 8) & 0x0F)
	xf.dgBottom = byte((borders >> 12) & 0x0F)
	borderColors := binary.LittleEndian.Uint16(data[12:14])
	xf.icvLeft = byte(borderColors & 0x7F)
	xf.icvRight = byte((borderColors >> 7) & 0x7F)
	tail := binary.LittleEndian.Uint32(data[14:18])
	xf.icvTop = byte(tail & 0x7F)
	xf.icvBottom = byte((tail >> 7) & 0x7F)
	xf.fls = byte((tail >> 26) & 0x3F)
	fillColors := binary.LittleEndian.Uint16(data[18:20])
	xf.icvFore = byte(fillColors & 0x7F)
	xf.icvBack = byte((fillColors >> 7) & 0x7F)
	return xf, nil
}

func parsePaletteRecord(g *globals, data []byte) {
	if len(data) < 2 {
		return
	}
	count := int(binary.LittleEndian.Uint16(data))
	for i := 0; i < count; i++ {
		off := 2 + i*4
		if off+4 > len(data) {
			return
		}
		b, gr, r := data[off], data[off+1], data[off+2]
		g.palette[8+i] = fmt.Sprintf("#%02X%02X%02X", r, gr, b)
	}
}

func parseShortUnicodeString(data []byte, off int) (string, int, error) {
	if off+2 > len(data) {
		return "", off, fmt.Errorf("truncated short string header")
	}
	cch := int(data[off])
	flags := data[off+1]
	return readUnicodeChars(data, off+2, cch, flags&1 != 0)
}

func parseXLUnicodeString(data []byte, off int) (string, int, error) {
	if off+3 > len(data) {
		return "", off, fmt.Errorf("truncated string header")
	}
	cch := int(binary.LittleEndian.Uint16(data[off:]))
	flags := data[off+2]
	return readUnicodeChars(data, off+3, cch, flags&1 != 0)
}

func readUnicodeChars(data []byte, off, cch int, high bool) (string, int, error) {
	size := cch
	if high {
		size = cch * 2
	}
	if off < 0 || off+size > len(data) {
		return "", off, fmt.Errorf("string characters out of bounds")
	}
	s := decodeBiffChars(data[off:off+size], high)
	return s, off + size, nil
}

func decodeBiffChars(raw []byte, high bool) string {
	if !high {
		units := make([]uint16, len(raw))
		for i, b := range raw {
			units[i] = uint16(b)
		}
		return string(utf16.Decode(units))
	}
	n := len(raw) / 2
	units := make([]uint16, n)
	for i := 0; i < n; i++ {
		units[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	return string(utf16.Decode(units))
}

// segReader reads a logical BIFF8 record payload spread over an SST/STRING
// record and its CONTINUE records.
type segReader struct {
	segs [][]byte
	idx  int
	pos  int
}

func newSegReader(segs [][]byte) *segReader { return &segReader{segs: segs} }

func (r *segReader) nextSegment() bool {
	for {
		r.idx++
		r.pos = 0
		if r.idx >= len(r.segs) {
			return false
		}
		if len(r.segs[r.idx]) > 0 {
			return true
		}
	}
}

func (r *segReader) readBytes(n int) ([]byte, error) {
	if n < 0 {
		return nil, fmt.Errorf("negative read")
	}
	out := make([]byte, 0, n)
	for len(out) < n {
		if r.idx >= len(r.segs) {
			return nil, io.ErrUnexpectedEOF
		}
		seg := r.segs[r.idx]
		if r.pos >= len(seg) {
			if !r.nextSegment() {
				return nil, io.ErrUnexpectedEOF
			}
			continue
		}
		take := len(seg) - r.pos
		if take > n-len(out) {
			take = n - len(out)
		}
		out = append(out, seg[r.pos:r.pos+take]...)
		r.pos += take
	}
	return out, nil
}

func (r *segReader) readByte() (byte, error) {
	b, err := r.readBytes(1)
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

func (r *segReader) readCharsContinued(cch int, high bool) (string, error) {
	units := make([]uint16, 0, cch)
	for len(units) < cch {
		if r.idx >= len(r.segs) {
			return "", io.ErrUnexpectedEOF
		}
		seg := r.segs[r.idx]
		if r.pos >= len(seg) {
			if !r.nextSegment() {
				return "", io.ErrUnexpectedEOF
			}
			seg = r.segs[r.idx]
			if len(seg) == 0 {
				continue
			}
			grbit := seg[0]
			r.pos = 1
			high = grbit&1 != 0
			continue
		}
		if high {
			if r.pos+2 > len(seg) {
				return "", io.ErrUnexpectedEOF
			}
			units = append(units, binary.LittleEndian.Uint16(seg[r.pos:]))
			r.pos += 2
		} else {
			units = append(units, uint16(seg[r.pos]))
			r.pos++
		}
	}
	return string(utf16.Decode(units)), nil
}

func parseSST(segs [][]byte) ([]string, error) {
	r := newSegReader(segs)
	hdr, err := r.readBytes(8)
	if err != nil {
		return nil, fmt.Errorf("xls: SST header: %w", err)
	}
	unique := int(binary.LittleEndian.Uint32(hdr[4:8]))
	if unique < 0 || unique > 1_000_000 {
		return nil, fmt.Errorf("xls: invalid SST unique string count %d", unique)
	}
	out := make([]string, 0, min(unique, 1024))
	for i := 0; i < unique; i++ {
		h, err := r.readBytes(3)
		if err != nil {
			return nil, fmt.Errorf("xls: SST string %d header: %w", i, err)
		}
		cch := int(binary.LittleEndian.Uint16(h[0:2]))
		flags := h[2]
		high := flags&0x01 != 0
		rich := flags&0x08 != 0
		ext := flags&0x04 != 0
		var cRun int
		var cbExt int
		if rich {
			b, err := r.readBytes(2)
			if err != nil {
				return nil, fmt.Errorf("xls: SST string %d runs: %w", i, err)
			}
			cRun = int(binary.LittleEndian.Uint16(b))
		}
		if ext {
			b, err := r.readBytes(4)
			if err != nil {
				return nil, fmt.Errorf("xls: SST string %d ext: %w", i, err)
			}
			cbExt = int(binary.LittleEndian.Uint32(b))
		}
		s, err := r.readCharsContinued(cch, high)
		if err != nil {
			return nil, fmt.Errorf("xls: SST string %d chars: %w", i, err)
		}
		if rich {
			if _, err := r.readBytes(cRun * 4); err != nil {
				return nil, fmt.Errorf("xls: SST string %d run data: %w", i, err)
			}
		}
		if ext {
			if _, err := r.readBytes(cbExt); err != nil {
				return nil, fmt.Errorf("xls: SST string %d ext data: %w", i, err)
			}
		}
		out = append(out, s)
	}
	return out, nil
}

func parseStringRecord(segs [][]byte) (string, error) {
	r := newSegReader(segs)
	h, err := r.readBytes(3)
	if err != nil {
		return "", fmt.Errorf("xls: STRING header: %w", err)
	}
	cch := int(binary.LittleEndian.Uint16(h[0:2]))
	high := h[2]&0x01 != 0
	s, err := r.readCharsContinued(cch, high)
	if err != nil {
		return "", fmt.Errorf("xls: STRING characters: %w", err)
	}
	return s, nil
}

type cellKey struct {
	row uint16
	col uint16
}

type formulaCell struct {
	row, col    uint32
	xf          uint16
	cached      cell.CellValue
	tokens      []byte
	needsString bool
}

type styleApplier struct {
	wb     *engine.Workbook
	g      *globals
	styles []appliedXF
	reg    map[engine.CellStyleSpec]uint32
}

type appliedXF struct {
	ready      bool
	ok         bool
	registered bool
	spec       engine.CellStyleSpec
	index      uint32
}

func newStyleApplier(wb *engine.Workbook, g *globals) *styleApplier {
	return &styleApplier{
		wb:     wb,
		g:      g,
		styles: make([]appliedXF, len(g.xfs)),
		reg:    make(map[engine.CellStyleSpec]uint32),
	}
}

func (a *styleApplier) specFor(xf uint16) (engine.CellStyleSpec, bool) {
	if int(xf) >= len(a.styles) {
		return engine.CellStyleSpec{}, false
	}
	st := &a.styles[xf]
	if !st.ready {
		st.ready = true
		st.spec, st.ok = a.g.styleSpec(int(xf))
	}
	return st.spec, st.ok
}

func (a *styleApplier) apply(coord cell.Coord, xf uint16) error {
	if int(xf) >= len(a.styles) {
		return nil
	}
	st := &a.styles[xf]
	if !st.ready {
		st.ready = true
		st.spec, st.ok = a.g.styleSpec(int(xf))
	}
	if !st.ok {
		return nil
	}
	if !st.registered {
		if idx, ok := a.reg[st.spec]; ok {
			st.index = idx
			st.registered = true
		} else {
			idx, err := a.wb.SetCellStyleSpec(coord, st.spec)
			if err != nil {
				st.ok = false
				return nil
			}
			a.reg[st.spec] = idx
			st.index = idx
			st.registered = true
			return nil
		}
	}
	return a.wb.SetCellStyle(coord, st.index)
}

func parseWorkbook(stream []byte) (*engine.Workbook, error) {
	g, err := parseGlobals(stream)
	if err != nil {
		return nil, err
	}
	wb := engine.NewBlank()
	wb.SetUndoEnabled(false)
	if g.date1904 {
		wb.SetDate1904(true)
	}
	ids := make([]uint16, len(g.sheets))
	for i, bs := range g.sheets {
		id, err := wb.AddSheet(bs.name)
		if err != nil {
			return nil, fmt.Errorf("xls: add sheet %q: %w", bs.name, err)
		}
		ids[i] = id
	}
	applier := newStyleApplier(wb, g)
	for i, bs := range g.sheets {
		if bs.dt != 0x00 {
			continue
		}
		if int(bs.pos) >= len(stream) {
			return nil, fmt.Errorf("xls: sheet %q substream offset %d out of range", bs.name, bs.pos)
		}
		if err := parseSheet(g, wb, ids[i], applier, stream, int(bs.pos)); err != nil {
			return nil, fmt.Errorf("xls: sheet %q: %w", bs.name, err)
		}
	}
	for i, bs := range g.sheets {
		switch bs.state {
		case 1:
			if err := wb.SetSheetVisibility(ids[i], engine.SheetHidden); err != nil {
				return nil, err
			}
		case 2:
			if err := wb.SetSheetVisibility(ids[i], engine.SheetVeryHidden); err != nil {
				return nil, err
			}
		}
	}
	wb.SetUndoEnabled(true)
	return wb, nil
}

func parseSheet(g *globals, wb *engine.Workbook, sheetID uint16, applier *styleApplier, stream []byte, start int) error {
	rec, next, err := readRecordAt(stream, start)
	if err != nil {
		return err
	}
	if rec.id != recBOF {
		return fmt.Errorf("expected BOF at sheet start, got 0x%04X", rec.id)
	}
	if len(rec.data) < 4 {
		return fmt.Errorf("truncated BOF record")
	}
	if dt := binary.LittleEndian.Uint16(rec.data[2:4]); dt != 0x0010 {
		// Chart/macro/dialog substreams are not imported into cells.
		return nil
	}

	var meta engine.SheetMeta
	shared := make(map[cellKey][]byte)
	var formulas []formulaCell
	rowStyles := make(map[uint32]uint16)
	colStyles := make(map[uint32]uint16)
	lastStringIdx := -1
	defaultColWidth := 8.0

	pos := next
	for pos < len(stream) {
		rec, next, err := readRecordAt(stream, pos)
		if err != nil {
			return err
		}
		pos = next
		if rec.id != recString && rec.id != recFormula {
			lastStringIdx = -1
		}
		switch rec.id {
		case recEOF:
			goto done
		case recRow:
			applyRowRecord(&meta, rec.data)
			if row, xf, ok := rowRecordXF(rec.data); ok && row < cell.MaxRows {
				rowStyles[row] = xf
			}
		case recDefColW:
			if len(rec.data) >= 2 {
				defaultColWidth = float64(binary.LittleEndian.Uint16(rec.data))
			}
		case recColInfo:
			applyColInfoRecord(&meta, rec.data, defaultColWidth)
			if first, last, xf, ok := colInfoRecordXF(rec.data); ok {
				for c := first; c <= last && c < cell.MaxCols; c++ {
					colStyles[c] = xf
				}
			}
		case recMergedCell:
			parseMergedCells(&meta, rec.data)
		case recLabelSST:
			row, col, xf, idx, err := parseLabelSST(rec.data)
			if err != nil {
				return err
			}
			if int(idx) >= len(g.sst) {
				return fmt.Errorf("SST index %d out of range", idx)
			}
			coord := cell.MakeCoord(sheetID, row, col)
			if err := applier.apply(coord, xf); err != nil {
				return err
			}
			if err := wb.SetValue(coord, cell.NewString(wb.Intern(g.sst[idx]))); err != nil {
				return err
			}
		case recLabel, recRString:
			row, col, xf, s, err := parseLabelRecord(rec.data)
			if err != nil {
				return err
			}
			coord := cell.MakeCoord(sheetID, row, col)
			if err := applier.apply(coord, xf); err != nil {
				return err
			}
			if err := wb.SetValue(coord, cell.NewString(wb.Intern(s))); err != nil {
				return err
			}
		case recNumber:
			if len(rec.data) < 14 {
				return fmt.Errorf("truncated NUMBER record")
			}
			row := uint32(binary.LittleEndian.Uint16(rec.data[0:2]))
			col := uint32(binary.LittleEndian.Uint16(rec.data[2:4]))
			xf := binary.LittleEndian.Uint16(rec.data[4:6])
			f := math.Float64frombits(binary.LittleEndian.Uint64(rec.data[6:14]))
			if err := setNumericCell(wb, applier, sheetID, row, col, xf, f); err != nil {
				return err
			}
		case recRK:
			row, col, xf, v, err := parseRKRecord(rec.data)
			if err != nil {
				return err
			}
			if err := setNumericCell(wb, applier, sheetID, row, col, xf, v); err != nil {
				return err
			}
		case recMulRK:
			if err := parseMulRKRecord(wb, applier, sheetID, rec.data); err != nil {
				return err
			}
		case recBoolErr:
			if len(rec.data) < 8 {
				return fmt.Errorf("truncated BOOLERR record")
			}
			row := uint32(binary.LittleEndian.Uint16(rec.data[0:2]))
			col := uint32(binary.LittleEndian.Uint16(rec.data[2:4]))
			xf := binary.LittleEndian.Uint16(rec.data[4:6])
			coord := cell.MakeCoord(sheetID, row, col)
			if err := applier.apply(coord, xf); err != nil {
				return err
			}
			var v cell.CellValue
			if rec.data[7] != 0 {
				code, ok := biffErrorCode(rec.data[6])
				if !ok {
					code = cell.ErrUnknown
				}
				v = cell.NewError(code)
			} else {
				v = cell.NewBool(rec.data[6] != 0)
			}
			if err := wb.SetValue(coord, v); err != nil {
				return err
			}
		case recBlank:
			if len(rec.data) < 6 {
				return fmt.Errorf("truncated BLANK record")
			}
			row := uint32(binary.LittleEndian.Uint16(rec.data[0:2]))
			col := uint32(binary.LittleEndian.Uint16(rec.data[2:4]))
			xf := binary.LittleEndian.Uint16(rec.data[4:6])
			if err := applier.apply(cell.MakeCoord(sheetID, row, col), xf); err != nil {
				return err
			}
		case recMulBlank:
			if len(rec.data) < 6 {
				return fmt.Errorf("truncated MULBLANK record")
			}
			row := uint32(binary.LittleEndian.Uint16(rec.data[0:2]))
			colFirst := int(binary.LittleEndian.Uint16(rec.data[2:4]))
			count := (len(rec.data) - 6) / 2
			for i := 0; i < count; i++ {
				if colFirst+i >= cell.MaxCols {
					break
				}
				xf := binary.LittleEndian.Uint16(rec.data[4+i*2:])
				if err := applier.apply(cell.MakeCoord(sheetID, row, uint32(colFirst+i)), xf); err != nil {
					return err
				}
			}
		case recFormula:
			fc, needsString, err := parseFormulaRecord(wb, rec.data)
			if err != nil {
				return err
			}
			formulas = append(formulas, fc)
			if needsString {
				lastStringIdx = len(formulas) - 1
			} else {
				lastStringIdx = -1
			}
		case recString:
			if lastStringIdx >= 0 && lastStringIdx < len(formulas) {
				segs, np, err := collectContinued(stream, next, rec.data)
				if err != nil {
					return err
				}
				s, err := parseStringRecord(segs)
				if err != nil {
					return err
				}
				formulas[lastStringIdx].cached = cell.NewString(wb.Intern(s))
				pos = np
				lastStringIdx = -1
			}
		case recShrFmla:
			key, tokens, err := parseShrFmlaRecord(rec.data)
			if err != nil {
				return err
			}
			shared[key] = tokens
		case recContinue:
			// Stray continuation record; ignore.
		}
	}

done:
	for i := range formulas {
		fc := &formulas[i]
		coord := cell.MakeCoord(sheetID, fc.row, fc.col)
		if err := applier.apply(coord, fc.xf); err != nil {
			return err
		}
		tokens := fc.tokens
		if len(tokens) >= 5 && tokens[0] == 0x01 {
			target := cellKey{
				row: binary.LittleEndian.Uint16(tokens[1:3]),
				col: binary.LittleEndian.Uint16(tokens[3:5]),
			}
			if st, ok := shared[target]; ok {
				tokens = st
			} else {
				tokens = nil
			}
		}
		if val, ok := literalTokenValue(wb, tokens); ok {
			if val.Type != cell.TypeEmpty {
				if err := wb.SetValue(coord, val); err != nil {
					return err
				}
			}
			continue
		}
		formulaText := ""
		if len(tokens) > 0 {
			if s, err := decodeFormula(g, tokens, fc.row, fc.col); err == nil && s != "" {
				formulaText = s
			}
		}
		if formulaText != "" {
			if err := wb.SetFormula(coord, formulaText); err == nil {
				continue
			}
		}
		if fc.cached.Type != cell.TypeEmpty {
			if err := wb.SetValue(coord, fc.cached); err != nil {
				return err
			}
		}
	}
	if err := applyDefaultStyles(wb, applier, sheetID, colStyles, rowStyles); err != nil {
		return err
	}
	if hasSheetMeta(meta) {
		if err := wb.SetSheetMeta(sheetID, meta); err != nil {
			return err
		}
	}
	return nil
}

// applyDefaultStyles maps BIFF8 ROW/COLINFO XF defaults onto engine row and
// column default styles, skipping XFs whose modeled spec is empty.
func applyDefaultStyles(wb *engine.Workbook, applier *styleApplier, sheetID uint16, colXFs, rowXFs map[uint32]uint16) error {
	if len(colXFs) > 0 {
		specs := make(map[uint32]engine.CellStyleSpec)
		for col, xf := range colXFs {
			if spec, ok := applier.specFor(xf); ok && spec != (engine.CellStyleSpec{}) {
				specs[col] = spec
			}
		}
		if len(specs) > 0 {
			if err := wb.SetColumnStyleSpecs(sheetID, specs); err != nil {
				return err
			}
		}
	}
	if len(rowXFs) > 0 {
		specs := make(map[uint32]engine.CellStyleSpec)
		for row, xf := range rowXFs {
			if spec, ok := applier.specFor(xf); ok && spec != (engine.CellStyleSpec{}) {
				specs[row] = spec
			}
		}
		if len(specs) > 0 {
			if err := wb.SetRowStyleSpecs(sheetID, specs); err != nil {
				return err
			}
		}
	}
	return nil
}

// rowRecordXF extracts the XF index from a BIFF8 ROW record.
func rowRecordXF(data []byte) (uint32, uint16, bool) {
	if len(data) < 16 {
		return 0, 0, false
	}
	row := uint32(binary.LittleEndian.Uint16(data[0:2]))
	xf := binary.LittleEndian.Uint16(data[14:16]) & 0x0FFF
	if xf == 0 {
		return 0, 0, false
	}
	return row, xf, true
}

// colInfoRecordXF extracts the column range and XF index from a BIFF8 COLINFO record.
func colInfoRecordXF(data []byte) (uint32, uint32, uint16, bool) {
	if len(data) < 12 {
		return 0, 0, 0, false
	}
	first := uint32(binary.LittleEndian.Uint16(data[0:2]))
	last := uint32(binary.LittleEndian.Uint16(data[2:4]))
	xf := binary.LittleEndian.Uint16(data[6:8]) & 0x0FFF
	if xf == 0 || first > 255 || first > last {
		return 0, 0, 0, false
	}
	if last > 255 {
		last = 255
	}
	return first, last, xf, true
}

// literalTokenValue reports whether tokens consist of a single literal token.
// Excel and LibreOffice store constant boolean/error/string cells as FORMULA
// records with a bare literal token; those are values, not formulas.
func literalTokenValue(wb *engine.Workbook, tokens []byte) (cell.CellValue, bool) {
	if len(tokens) < 2 {
		return cell.CellValue{}, false
	}
	switch tokens[0] {
	case 0x1C: // ptgErr
		if len(tokens) != 2 {
			return cell.CellValue{}, false
		}
		code, ok := biffErrorCode(tokens[1])
		if !ok {
			return cell.CellValue{}, false
		}
		return cell.NewError(code), true
	case 0x1D: // ptgBool
		if len(tokens) != 2 {
			return cell.CellValue{}, false
		}
		return cell.NewBool(tokens[1] != 0), true
	case 0x1E: // ptgInt
		if len(tokens) != 3 {
			return cell.CellValue{}, false
		}
		return cell.NewNumber(float64(binary.LittleEndian.Uint16(tokens[1:3]))), true
	case 0x1F: // ptgNum
		if len(tokens) != 9 {
			return cell.CellValue{}, false
		}
		f := math.Float64frombits(binary.LittleEndian.Uint64(tokens[1:9]))
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return cell.CellValue{}, false
		}
		return cell.NewNumber(f), true
	case 0x17: // ptgStr
		if len(tokens) < 3 {
			return cell.CellValue{}, false
		}
		cch := int(tokens[1])
		high := tokens[2]&1 != 0
		size := cch
		if high {
			size *= 2
		}
		if len(tokens) != 3+size {
			return cell.CellValue{}, false
		}
		return cell.NewString(wb.Intern(decodeBiffChars(tokens[3:], high))), true
	}
	return cell.CellValue{}, false
}

func hasSheetMeta(m engine.SheetMeta) bool {
	return len(m.Merges) > 0 || len(m.ColWidths) > 0 || len(m.RowHeights) > 0 ||
		len(m.HiddenRows) > 0 || len(m.HiddenCols) > 0
}

func setNumericCell(wb *engine.Workbook, applier *styleApplier, sheetID uint16, row, col uint32, xf uint16, f float64) error {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	coord := cell.MakeCoord(sheetID, row, col)
	if err := applier.apply(coord, xf); err != nil {
		return err
	}
	return wb.SetValue(coord, cell.NewNumber(f))
}

func parseLabelSST(data []byte) (row, col uint32, xf uint16, idx uint32, err error) {
	if len(data) < 10 {
		return 0, 0, 0, 0, fmt.Errorf("truncated LABELSST record")
	}
	return uint32(binary.LittleEndian.Uint16(data[0:2])),
		uint32(binary.LittleEndian.Uint16(data[2:4])),
		binary.LittleEndian.Uint16(data[4:6]),
		binary.LittleEndian.Uint32(data[6:10]),
		nil
}

func parseLabelRecord(data []byte) (row, col uint32, xf uint16, s string, err error) {
	if len(data) < 9 {
		return 0, 0, 0, "", fmt.Errorf("truncated LABEL/RSTRING record")
	}
	row = uint32(binary.LittleEndian.Uint16(data[0:2]))
	col = uint32(binary.LittleEndian.Uint16(data[2:4]))
	xf = binary.LittleEndian.Uint16(data[4:6])
	s, _, err = parseXLUnicodeString(data, 6)
	if err != nil {
		return 0, 0, 0, "", err
	}
	return row, col, xf, s, nil
}

func parseRKRecord(data []byte) (row, col uint32, xf uint16, value float64, err error) {
	if len(data) < 10 {
		return 0, 0, 0, 0, fmt.Errorf("truncated RK record")
	}
	row = uint32(binary.LittleEndian.Uint16(data[0:2]))
	col = uint32(binary.LittleEndian.Uint16(data[2:4]))
	xf = binary.LittleEndian.Uint16(data[4:6])
	value = decodeRK(binary.LittleEndian.Uint32(data[6:10]))
	return row, col, xf, value, nil
}

func decodeRK(rk uint32) float64 {
	var v float64
	if rk&0x02 != 0 {
		v = float64(int32(rk) >> 2)
	} else {
		v = math.Float64frombits(uint64(rk&0xFFFFFFFC) << 32)
	}
	if rk&0x01 != 0 {
		v /= 100
	}
	return v
}

func parseMulRKRecord(wb *engine.Workbook, applier *styleApplier, sheetID uint16, data []byte) error {
	if len(data) < 6 {
		return fmt.Errorf("truncated MULRK record")
	}
	row := uint32(binary.LittleEndian.Uint16(data[0:2]))
	colFirst := int(binary.LittleEndian.Uint16(data[2:4]))
	count := (len(data) - 6) / 6
	for i := 0; i < count; i++ {
		off := 4 + i*6
		if off+6 > len(data)-2 {
			break
		}
		col := colFirst + i
		if col >= cell.MaxCols {
			break
		}
		xf := binary.LittleEndian.Uint16(data[off:])
		v := decodeRK(binary.LittleEndian.Uint32(data[off+2:]))
		if err := setNumericCell(wb, applier, sheetID, row, uint32(col), xf, v); err != nil {
			return err
		}
	}
	return nil
}

func parseFormulaRecord(wb *engine.Workbook, data []byte) (formulaCell, bool, error) {
	if len(data) < 22 {
		return formulaCell{}, false, fmt.Errorf("truncated FORMULA record")
	}
	fc := formulaCell{
		row: uint32(binary.LittleEndian.Uint16(data[0:2])),
		col: uint32(binary.LittleEndian.Uint16(data[2:4])),
		xf:  binary.LittleEndian.Uint16(data[4:6]),
	}
	cached, needsString, err := parseFormulaValue(wb, data[6:14])
	if err != nil {
		return formulaCell{}, false, err
	}
	fc.cached = cached
	fc.needsString = needsString
	cce := int(binary.LittleEndian.Uint16(data[20:22]))
	if 22+cce > len(data) {
		return formulaCell{}, false, fmt.Errorf("truncated FORMULA token stream")
	}
	fc.tokens = append([]byte(nil), data[22:22+cce]...)
	return fc, needsString, nil
}

func parseFormulaValue(wb *engine.Workbook, val []byte) (cell.CellValue, bool, error) {
	if len(val) < 8 {
		return cell.CellValue{}, false, fmt.Errorf("truncated FORMULA value")
	}
	if val[6] == 0xFF && val[7] == 0xFF {
		switch val[0] {
		case 0x00:
			return cell.NewEmpty(), true, nil
		case 0x01:
			return cell.NewBool(val[2] != 0), false, nil
		case 0x02:
			code, ok := biffErrorCode(val[2])
			if !ok {
				code = cell.ErrUnknown
			}
			return cell.NewError(code), false, nil
		case 0x03:
			return cell.NewString(wb.Intern("")), false, nil
		default:
			return cell.CellValue{}, false, fmt.Errorf("unknown formula value type 0x%02X", val[0])
		}
	}
	f := math.Float64frombits(binary.LittleEndian.Uint64(val))
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return cell.NewError(cell.ErrNum), false, nil
	}
	return cell.NewNumber(f), false, nil
}

func parseShrFmlaRecord(data []byte) (cellKey, []byte, error) {
	if len(data) < 10 {
		return cellKey{}, nil, fmt.Errorf("truncated SHRFMLA record")
	}
	key := cellKey{
		row: binary.LittleEndian.Uint16(data[0:2]),
		col: uint16(data[4]),
	}
	cce := int(binary.LittleEndian.Uint16(data[8:10]))
	if 10+cce > len(data) {
		return cellKey{}, nil, fmt.Errorf("truncated SHRFMLA formula")
	}
	tokens := append([]byte(nil), data[10:10+cce]...)
	return key, tokens, nil
}

func applyRowRecord(meta *engine.SheetMeta, data []byte) {
	if len(data) < 16 {
		return
	}
	row := binary.LittleEndian.Uint16(data[0:2])
	heightTwips := binary.LittleEndian.Uint16(data[6:8])
	flags := data[12]
	hidden := flags&0x20 != 0
	unsynced := flags&0x40 != 0
	if unsynced && heightTwips > 0 {
		if meta.RowHeights == nil {
			meta.RowHeights = make(map[uint32]float64)
		}
		meta.RowHeights[uint32(row)] = float64(heightTwips) / 20
	}
	if hidden {
		if meta.HiddenRows == nil {
			meta.HiddenRows = make(map[uint32]bool)
		}
		meta.HiddenRows[uint32(row)] = true
	}
}

func applyColInfoRecord(meta *engine.SheetMeta, data []byte, defaultColWidth float64) {
	if len(data) < 12 {
		return
	}
	first := uint32(binary.LittleEndian.Uint16(data[0:2]))
	last := uint32(binary.LittleEndian.Uint16(data[2:4]))
	width := binary.LittleEndian.Uint16(data[4:6])
	flags := data[8]
	hidden := flags&0x01 != 0
	userSet := flags&0x02 != 0
	if first > 255 {
		return
	}
	if last > 255 {
		last = 255
	}
	if first > last {
		return
	}
	// Writers such as LibreOffice leave fUserSet clear even for custom widths;
	// treat widths within one character of DefColWidth as the default width.
	defaultUnits := defaultColWidth * 256
	defWidth := !userSet && math.Abs(float64(width)-defaultUnits) <= 256
	storeWidth := width > 0 && !defWidth
	if storeWidth || hidden {
		for c := first; c <= last; c++ {
			if storeWidth {
				if meta.ColWidths == nil {
					meta.ColWidths = make(map[uint32]float64)
				}
				meta.ColWidths[c] = float64(width) / 256
			}
			if hidden {
				if meta.HiddenCols == nil {
					meta.HiddenCols = make(map[uint32]bool)
				}
				meta.HiddenCols[c] = true
			}
		}
	}
}

func parseMergedCells(meta *engine.SheetMeta, data []byte) {
	if len(data) < 2 {
		return
	}
	count := int(binary.LittleEndian.Uint16(data[0:2]))
	for i := 0; i < count; i++ {
		off := 2 + i*8
		if off+8 > len(data) {
			return
		}
		m := engine.MergeRange{
			R1: uint32(binary.LittleEndian.Uint16(data[off:])),
			R2: uint32(binary.LittleEndian.Uint16(data[off+2:])),
			C1: uint32(binary.LittleEndian.Uint16(data[off+4:])),
			C2: uint32(binary.LittleEndian.Uint16(data[off+6:])),
		}
		if m.R2 >= cell.MaxRows || m.C2 >= cell.MaxCols {
			continue
		}
		meta.Merges = append(meta.Merges, m)
	}
}
