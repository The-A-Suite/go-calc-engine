package xls

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// ftabEntry maps a BIFF8 Ftab function index to its Excel name and fixed
// arity (-1 for variable-arity or unknown fixed arity).
type ftabEntry struct {
	name  string
	arity int
}

// ftab covers the BIFF8 built-in function table through index 0x0067. Function
// calls with unknown indices make formula recovery fail over to the cached
// cell value.
var ftab = map[uint16]ftabEntry{
	0x0000: {"COUNT", -1},
	0x0001: {"IF", -1},
	0x0002: {"ISNA", 1},
	0x0003: {"ISERROR", 1},
	0x0004: {"SUM", -1},
	0x0005: {"AVERAGE", -1},
	0x0006: {"MIN", -1},
	0x0007: {"MAX", -1},
	0x0008: {"ROW", -1},
	0x0009: {"COLUMN", -1},
	0x000A: {"NA", 0},
	0x000B: {"NPV", -1},
	0x000C: {"STDEV", -1},
	0x000D: {"DOLLAR", -1},
	0x000E: {"FIXED", -1},
	0x000F: {"SIN", 1},
	0x0010: {"COS", 1},
	0x0011: {"TAN", 1},
	0x0012: {"ATAN", 1},
	0x0013: {"PI", 0},
	0x0014: {"SQRT", 1},
	0x0015: {"EXP", 1},
	0x0016: {"LN", 1},
	0x0017: {"LOG10", 1},
	0x0018: {"ABS", 1},
	0x0019: {"INT", 1},
	0x001A: {"SIGN", 1},
	0x001B: {"ROUND", 2},
	0x001C: {"LOOKUP", -1},
	0x001D: {"INDEX", -1},
	0x001E: {"REPT", 2},
	0x001F: {"MID", 3},
	0x0020: {"LEN", 1},
	0x0021: {"VALUE", 1},
	0x0022: {"TRUE", 0},
	0x0023: {"FALSE", 0},
	0x0024: {"AND", -1},
	0x0025: {"OR", -1},
	0x0026: {"NOT", 1},
	0x0027: {"MOD", 2},
	0x0028: {"DCOUNT", -1},
	0x0029: {"DSUM", -1},
	0x002A: {"DAVERAGE", -1},
	0x002B: {"DMIN", -1},
	0x002C: {"DMAX", -1},
	0x002D: {"DSTDEV", -1},
	0x002E: {"VAR", -1},
	0x002F: {"DVAR", -1},
	0x0030: {"TEXT", 2},
	0x0031: {"LINEST", -1},
	0x0032: {"TREND", -1},
	0x0033: {"LOGEST", -1},
	0x0034: {"GROWTH", -1},
	0x0035: {"GOTO", -1},
	0x0036: {"HALT", -1},
	0x0037: {"RETURN", -1},
	0x0038: {"PV", -1},
	0x0039: {"FV", -1},
	0x003A: {"NPER", -1},
	0x003B: {"PMT", -1},
	0x003C: {"RATE", -1},
	0x003D: {"MIRR", 3},
	0x003E: {"IRR", -1},
	0x003F: {"RAND", 0},
	0x0040: {"MATCH", -1},
	0x0041: {"DATE", 3},
	0x0042: {"TIME", 3},
	0x0043: {"DAY", 1},
	0x0044: {"MONTH", 1},
	0x0045: {"YEAR", 1},
	0x0046: {"WEEKDAY", -1},
	0x0047: {"HOUR", 1},
	0x0048: {"MINUTE", 1},
	0x0049: {"SECOND", 1},
	0x004A: {"NOW", 0},
	0x004B: {"AREAS", 1},
	0x004C: {"ROWS", 1},
	0x004D: {"COLUMNS", 1},
	0x004E: {"OFFSET", -1},
	0x004F: {"ABSREF", 2},
	0x0050: {"RELREF", 2},
	0x0051: {"ARGUMENT", -1},
	0x0052: {"SEARCH", -1},
	0x0053: {"TRANSPOSE", 1},
	0x0054: {"ERROR", -1},
	0x0055: {"STEP", 0},
	0x0056: {"TYPE", 1},
	0x0057: {"ECHO", -1},
	0x0058: {"SET.NAME", -1},
	0x0059: {"CALLER", 0},
	0x005A: {"DEREF", 1},
	0x005B: {"WINDOWS", -1},
	0x005C: {"SERIES", -1},
	0x005D: {"DOCUMENTS", -1},
	0x005E: {"ACTIVE.CELL", 0},
	0x005F: {"SELECTION", 0},
	0x0060: {"RESULT", -1},
	0x0061: {"ATAN2", 2},
	0x0062: {"ASIN", 1},
	0x0063: {"ACOS", 1},
	0x0064: {"CHOOSE", -1},
	0x0065: {"HLOOKUP", -1},
	0x0066: {"VLOOKUP", -1},
	0x0067: {"LINKS", -1},
}

func biffErrorCode(b byte) (cell.ErrorCode, bool) {
	switch b {
	case 0x00:
		return cell.ErrNull, true
	case 0x07:
		return cell.ErrDiv0, true
	case 0x0F:
		return cell.ErrValue, true
	case 0x17:
		return cell.ErrRef, true
	case 0x1D:
		return cell.ErrName, true
	case 0x24:
		return cell.ErrNum, true
	case 0x2A:
		return cell.ErrNA, true
	}
	return 0, false
}

type formulaDecoder struct {
	g         *globals
	tokens    []byte
	pos       int
	anchorRw  uint32
	anchorCol uint32
	stack     []string
}

// decodeFormula reconstructs canonical Excel formula text (without a leading
// '=') from a BIFF8 Ptg token stream. anchorRow/anchorCol are the 0-based
// coordinates of the cell being evaluated and are used to expand PtgRefN /
// PtgAreaN relative offsets.
func decodeFormula(g *globals, tokens []byte, anchorRow, anchorCol uint32) (string, error) {
	d := &formulaDecoder{g: g, tokens: tokens, anchorRw: anchorRow, anchorCol: anchorCol}
	for d.pos < len(tokens) {
		if err := d.step(); err != nil {
			return "", err
		}
	}
	if len(d.stack) != 1 {
		return "", fmt.Errorf("xls: formula stack has %d values", len(d.stack))
	}
	out := stripOuterParens(d.stack[0])
	if out == "" {
		return "", fmt.Errorf("xls: empty decoded formula")
	}
	return out, nil
}

func (d *formulaDecoder) push(s string) { d.stack = append(d.stack, s) }

func (d *formulaDecoder) pop() (string, error) {
	if len(d.stack) == 0 {
		return "", fmt.Errorf("xls: formula stack underflow")
	}
	s := d.stack[len(d.stack)-1]
	d.stack = d.stack[:len(d.stack)-1]
	return s, nil
}

func (d *formulaDecoder) binary(op string) error {
	r, err := d.pop()
	if err != nil {
		return err
	}
	l, err := d.pop()
	if err != nil {
		return err
	}
	d.push("(" + l + op + r + ")")
	return nil
}

func (d *formulaDecoder) call(name string, n int) error {
	if n < 0 {
		return fmt.Errorf("xls: unknown arity for function %s", name)
	}
	if len(d.stack) < n {
		return fmt.Errorf("xls: not enough arguments for %s", name)
	}
	args := make([]string, n)
	for i := n - 1; i >= 0; i-- {
		s, err := d.pop()
		if err != nil {
			return err
		}
		args[i] = s
	}
	d.push(name + "(" + strings.Join(args, ",") + ")")
	return nil
}

func (d *formulaDecoder) readBytes(n int) ([]byte, error) {
	if n < 0 || d.pos+n > len(d.tokens) {
		return nil, fmt.Errorf("xls: truncated formula token")
	}
	b := d.tokens[d.pos : d.pos+n]
	d.pos += n
	return b, nil
}

func (d *formulaDecoder) step() error {
	if d.pos >= len(d.tokens) {
		return fmt.Errorf("xls: unexpected end of formula")
	}
	b := d.tokens[d.pos]
	d.pos++
	base := b
	if b >= 0x20 {
		base = 0x20 + (b-0x20)%0x20
	}
	switch base {
	case 0x01: // ptgExp
		return fmt.Errorf("xls: unresolved ptgExp")
	case 0x03:
		return d.binary("+")
	case 0x04:
		return d.binary("-")
	case 0x05:
		return d.binary("*")
	case 0x06:
		return d.binary("/")
	case 0x07:
		return d.binary("^")
	case 0x08:
		return d.binary("&")
	case 0x09:
		return d.binary("<")
	case 0x0A:
		return d.binary("<=")
	case 0x0B:
		return d.binary("=")
	case 0x0C:
		return d.binary(">=")
	case 0x0D:
		return d.binary(">")
	case 0x0E:
		return d.binary("<>")
	case 0x0F:
		return d.binary(" ")
	case 0x10:
		return d.binary(",")
	case 0x11:
		return d.binary(":")
	case 0x12: // unary plus
		x, err := d.pop()
		if err != nil {
			return err
		}
		d.push("+" + x)
		return nil
	case 0x13: // unary minus
		x, err := d.pop()
		if err != nil {
			return err
		}
		d.push("-" + x)
		return nil
	case 0x14: // percent
		x, err := d.pop()
		if err != nil {
			return err
		}
		d.push(x + "%")
		return nil
	case 0x15: // paren
		x, err := d.pop()
		if err != nil {
			return err
		}
		d.push("(" + x + ")")
		return nil
	case 0x16: // missarg
		d.push("")
		return nil
	case 0x17: // ptgStr: ShortXLUnicodeString
		hdr, err := d.readBytes(2)
		if err != nil {
			return err
		}
		cch := int(hdr[0])
		high := hdr[1]&1 != 0
		n := cch
		if high {
			n *= 2
		}
		raw, err := d.readBytes(n)
		if err != nil {
			return err
		}
		s := decodeBiffChars(raw, high)
		d.push(`"` + strings.ReplaceAll(s, `"`, `""`) + `"`)
		return nil
	case 0x19: // ptgAttr
		flags, err := d.readBytes(1)
		if err != nil {
			return err
		}
		if flags[0]&0x04 != 0 { // attrChoose: count followed by (count+1) offsets
			raw, err := d.readBytes(2)
			if err != nil {
				return err
			}
			n := int(binary.LittleEndian.Uint16(raw))
			if _, err := d.readBytes(2 * (n + 1)); err != nil {
				return err
			}
			return nil
		}
		// Every other PtgAttr carries a 2-byte data field (space type,
		// jump/if offset, or reserved for semi/sum). It must be consumed
		// even when the attribute itself produces no output.
		if _, err := d.readBytes(2); err != nil {
			return err
		}
		if flags[0]&0x10 != 0 { // attrSum wraps the preceding argument
			x, err := d.pop()
			if err != nil {
				return err
			}
			d.push("SUM(" + x + ")")
		}
		return nil
	case 0x1C: // ptgErr
		raw, err := d.readBytes(1)
		if err != nil {
			return err
		}
		code, ok := biffErrorCode(raw[0])
		if !ok {
			return fmt.Errorf("xls: unknown error code 0x%02X", raw[0])
		}
		d.push(code.Literal())
		return nil
	case 0x1D: // ptgBool
		raw, err := d.readBytes(1)
		if err != nil {
			return err
		}
		if raw[0] != 0 {
			d.push("TRUE")
		} else {
			d.push("FALSE")
		}
		return nil
	case 0x1E: // ptgInt
		raw, err := d.readBytes(2)
		if err != nil {
			return err
		}
		d.push(strconv.Itoa(int(binary.LittleEndian.Uint16(raw))))
		return nil
	case 0x1F: // ptgNum
		raw, err := d.readBytes(8)
		if err != nil {
			return err
		}
		f := math.Float64frombits(binary.LittleEndian.Uint64(raw))
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return fmt.Errorf("xls: invalid numeric literal in formula")
		}
		d.push(formatFormulaNumber(f))
		return nil
	case 0x21: // ptgFunc
		raw, err := d.readBytes(2)
		if err != nil {
			return err
		}
		id := binary.LittleEndian.Uint16(raw)
		ent, ok := ftab[id]
		if !ok || ent.arity < 0 {
			return fmt.Errorf("xls: unsupported or variable-arity ptgFunc 0x%04X", id)
		}
		return d.call(ent.name, ent.arity)
	case 0x22: // ptgFuncVar
		raw, err := d.readBytes(3)
		if err != nil {
			return err
		}
		cparams := int(raw[0])
		tab := binary.LittleEndian.Uint16(raw[1:])
		if tab&0x8000 != 0 {
			return fmt.Errorf("xls: cetab function calls are not supported")
		}
		id := tab & 0x7FFF
		ent, ok := ftab[id]
		if !ok {
			return fmt.Errorf("xls: unsupported function index 0x%04X", id)
		}
		return d.call(ent.name, cparams)
	case 0x24: // ptgRef
		raw, err := d.readBytes(4)
		if err != nil {
			return err
		}
		row := binary.LittleEndian.Uint16(raw[0:2])
		colRaw := binary.LittleEndian.Uint16(raw[2:4])
		rowRel := colRaw&0x8000 != 0
		colRel := colRaw&0x4000 != 0
		col := colRaw & 0x3FFF
		d.push(formatCellRef(int(row), int(col), rowRel, colRel))
		return nil
	case 0x2C: // ptgRefN
		raw, err := d.readBytes(4)
		if err != nil {
			return err
		}
		rowRaw := binary.LittleEndian.Uint16(raw[0:2])
		colRaw := binary.LittleEndian.Uint16(raw[2:4])
		rowRel := colRaw&0x8000 != 0
		colRel := colRaw&0x4000 != 0
		row, col := d.resolveLocRel(rowRaw, colRaw, rowRel, colRel)
		d.push(formatCellRef(row, col, rowRel, colRel))
		return nil
	case 0x25: // ptgArea
		raw, err := d.readBytes(8)
		if err != nil {
			return err
		}
		d.push(formatAreaRef(
			int(binary.LittleEndian.Uint16(raw[0:2])),
			int(binary.LittleEndian.Uint16(raw[2:4])),
			binary.LittleEndian.Uint16(raw[4:6]),
			binary.LittleEndian.Uint16(raw[6:8]),
			false,
		))
		return nil
	case 0x2D: // ptgAreaN
		raw, err := d.readBytes(8)
		if err != nil {
			return err
		}
		d.push(d.formatAreaRel(
			binary.LittleEndian.Uint16(raw[0:2]),
			binary.LittleEndian.Uint16(raw[2:4]),
			binary.LittleEndian.Uint16(raw[4:6]),
			binary.LittleEndian.Uint16(raw[6:8]),
		))
		return nil
	case 0x3A: // ptgRef3d
		raw, err := d.readBytes(6)
		if err != nil {
			return err
		}
		ixti := binary.LittleEndian.Uint16(raw[0:2])
		prefix, err := d.g.sheetPrefix(ixti)
		if err != nil {
			return err
		}
		row := binary.LittleEndian.Uint16(raw[2:4])
		colRaw := binary.LittleEndian.Uint16(raw[4:6])
		rowRel := colRaw&0x8000 != 0
		colRel := colRaw&0x4000 != 0
		col := colRaw & 0x3FFF
		d.push(prefix + formatCellRef(int(row), int(col), rowRel, colRel))
		return nil
	case 0x3B: // ptgArea3d
		raw, err := d.readBytes(10)
		if err != nil {
			return err
		}
		ixti := binary.LittleEndian.Uint16(raw[0:2])
		prefix, err := d.g.sheetPrefix(ixti)
		if err != nil {
			return err
		}
		area := formatAreaRef(
			int(binary.LittleEndian.Uint16(raw[2:4])),
			int(binary.LittleEndian.Uint16(raw[4:6])),
			binary.LittleEndian.Uint16(raw[6:8]),
			binary.LittleEndian.Uint16(raw[8:10]),
			false,
		)
		d.push(prefix + area)
		return nil
	default:
		return fmt.Errorf("xls: unsupported formula token 0x%02X", b)
	}
}

func (d *formulaDecoder) resolveLocRel(rowRaw, colRaw uint16, rowRel, colRel bool) (int, int) {
	row := int(rowRaw)
	if rowRel {
		row = wrapRow(int(d.anchorRw) + int(int16(rowRaw)))
	}
	colBits := int(colRaw & 0x3FFF)
	col := colBits
	if colRel {
		off := colBits
		if off >= 0x2000 {
			off -= 0x4000
		}
		col = wrapCol(int(d.anchorCol) + off)
	}
	return row, col
}

func (d *formulaDecoder) formatAreaRel(rowFirst, rowLast, colFirstRaw, colLastRaw uint16) string {
	r1 := int(rowFirst)
	r2 := int(rowLast)
	if colFirstRaw&0x8000 != 0 {
		r1 = wrapRow(int(d.anchorRw) + int(int16(rowFirst)))
	}
	if colLastRaw&0x8000 != 0 {
		r2 = wrapRow(int(d.anchorRw) + int(int16(rowLast)))
	}
	c1 := int(colFirstRaw & 0x3FFF)
	if colFirstRaw&0x4000 != 0 {
		off := int(colFirstRaw & 0x3FFF)
		if off >= 0x2000 {
			off -= 0x4000
		}
		c1 = wrapCol(int(d.anchorCol) + off)
	}
	c2 := int(colLastRaw & 0x3FFF)
	if colLastRaw&0x4000 != 0 {
		off := int(colLastRaw & 0x3FFF)
		if off >= 0x2000 {
			off -= 0x4000
		}
		c2 = wrapCol(int(d.anchorCol) + off)
	}
	return buildAreaRef(r1, r2, c1, c2, colFirstRaw, colLastRaw)
}

// formatAreaRef formats a non-relative PtgArea (row/col coordinates with
// relative flags carried in the column words).
func formatAreaRef(rowFirst, rowLast int, colFirstRaw, colLastRaw uint16, _ bool) string {
	return buildAreaRef(rowFirst, rowLast, int(colFirstRaw&0x3FFF), int(colLastRaw&0x3FFF), colFirstRaw, colLastRaw)
}

func buildAreaRef(r1, r2, c1, c2 int, firstRaw, lastRaw uint16) string {
	row1Rel := firstRaw&0x8000 != 0
	col1Rel := firstRaw&0x4000 != 0
	row2Rel := lastRaw&0x8000 != 0
	col2Rel := lastRaw&0x4000 != 0
	if r1 == 0 && r2 == 0xFFFF {
		return formatColRef(c1, col1Rel) + ":" + formatColRef(c2, col2Rel)
	}
	if c1 == 0 && c2 == 0xFF {
		return formatRowRef(r1, row1Rel) + ":" + formatRowRef(r2, row2Rel)
	}
	return formatCellRef(r1, c1, row1Rel, col1Rel) + ":" + formatCellRef(r2, c2, row2Rel, col2Rel)
}

func formatCellRef(row, col int, rowRel, colRel bool) string {
	if row < 0 || col < 0 {
		return "#REF!"
	}
	colName := cell.ColumnName(uint32(col))
	if !colRel {
		colName = "$" + colName
	}
	rowPart := strconv.Itoa(row + 1)
	if !rowRel {
		rowPart = "$" + rowPart
	}
	return colName + rowPart
}

func formatColRef(col int, colRel bool) string {
	if col < 0 {
		return "#REF!"
	}
	name := cell.ColumnName(uint32(col))
	if !colRel {
		name = "$" + name
	}
	return name
}

func formatRowRef(row int, rowRel bool) string {
	if row < 0 {
		return "#REF!"
	}
	s := strconv.Itoa(row + 1)
	if !rowRel {
		s = "$" + s
	}
	return s
}

func wrapRow(v int) int {
	v %= 0x10000
	if v < 0 {
		v += 0x10000
	}
	return v
}

func wrapCol(v int) int {
	v %= 0x100
	if v < 0 {
		v += 0x100
	}
	return v
}

func formatFormulaNumber(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

func stripOuterParens(s string) string {
	for len(s) >= 2 && s[0] == '(' && s[len(s)-1] == ')' {
		depth := 0
		ok := true
		inStr := false
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c == '"' {
				if inStr && i+1 < len(s) && s[i+1] == '"' {
					i++
					continue
				}
				inStr = !inStr
				continue
			}
			if inStr {
				continue
			}
			switch c {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 && i != len(s)-1 {
					ok = false
				}
			}
			if !ok {
				break
			}
		}
		if !ok || depth != 0 {
			break
		}
		s = s[1 : len(s)-1]
	}
	return s
}

func (g *globals) sheetPrefix(ixti uint16) (string, error) {
	if int(ixti) >= len(g.xti) {
		return "", fmt.Errorf("xls: XTI index %d out of range", ixti)
	}
	x := g.xti[ixti]
	if int(x.iSupBook) >= len(g.supBooks) {
		return "", fmt.Errorf("xls: SupBook index %d out of range", x.iSupBook)
	}
	if !g.supBooks[x.iSupBook].internal {
		return "", fmt.Errorf("xls: external workbook references are not supported")
	}
	first, last := int(x.itabFirst), int(x.itabLast)
	if first < 0 || last < 0 || first >= len(g.sheets) || last >= len(g.sheets) || last < first {
		return "", fmt.Errorf("xls: invalid sheet reference span %d..%d", first, last)
	}
	if first == last {
		return quoteExcelSheet(g.sheets[first].name) + "!", nil
	}
	return quoteExcelSheetSpan(g.sheets[first].name, g.sheets[last].name) + "!", nil
}

func quoteExcelSheet(name string) string {
	simple := name != "" && !(name[0] >= '0' && name[0] <= '9')
	if simple {
		for i := 0; i < len(name); i++ {
			c := name[i]
			if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '.') {
				simple = false
				break
			}
		}
	}
	if simple {
		return name
	}
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

func quoteExcelSheetSpan(first, last string) string {
	if quoteExcelSheet(first) == first && quoteExcelSheet(last) == last {
		return first + ":" + last
	}
	combined := first + ":" + last
	return "'" + strings.ReplaceAll(combined, "'", "''") + "'"
}
