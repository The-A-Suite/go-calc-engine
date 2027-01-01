package formula

import (
	"math"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// builtinRows implements ROWS(array). A scalar operand is a 1x1 array.
func builtinRows(vm *VM, args []Value) cell.CellValue {
	if len(args[0].Areas) > 1 {
		return cell.NewError(cell.ErrValue)
	}
	if args[0].Ref == nil {
		if vm.isArrayValue(args[0].Val) {
			if arr := vm.arrayOf(args[0].Val); arr != nil {
				return cell.NewNumber(float64(arr.Rows))
			}
		}
		return cell.NewNumber(1)
	}
	return cell.NewNumber(float64(args[0].Ref.R2-args[0].Ref.R1) + 1)
}

// builtinColumns implements COLUMNS(array). A scalar operand is a 1x1 array.
func builtinColumns(vm *VM, args []Value) cell.CellValue {
	if len(args[0].Areas) > 1 {
		return cell.NewError(cell.ErrValue)
	}
	if args[0].Ref == nil {
		if vm.isArrayValue(args[0].Val) {
			if arr := vm.arrayOf(args[0].Val); arr != nil {
				return cell.NewNumber(float64(arr.Cols))
			}
		}
		return cell.NewNumber(1)
	}
	return cell.NewNumber(float64(args[0].Ref.C2-args[0].Ref.C1) + 1)
}

// refRect returns the rectangle behind a reference argument. External
// workbook references resolved from a closed workbook's cache carry their
// values as an array, but their address is still known through ExtShape.
func refRect(v Value) (RangeRect, bool) {
	if v.Ref != nil {
		return *v.Ref, true
	}
	if v.ExtShape != nil {
		return *v.ExtShape, true
	}
	return RangeRect{}, false
}

// builtinRow implements ROW([reference]). With no argument it reports the row
// of the cell being evaluated.
func builtinRow(vm *VM, args []Value) cell.CellValue {
	if len(args) == 0 {
		c, ok := vm.currentCell()
		if !ok {
			return cell.NewError(cell.ErrValue)
		}
		return cell.NewNumber(float64(c.Row()) + 1)
	}
	if len(args[0].Areas) > 1 {
		return cell.NewError(cell.ErrValue)
	}
	rect, ok := refRect(args[0])
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	height := int(rect.R2-rect.R1) + 1
	if height == 1 {
		return cell.NewNumber(float64(rect.R1) + 1)
	}
	if height > MaxArrayCells {
		return cell.NewError(cell.ErrNum)
	}
	// ROW(reference) returns one row number per row (a vertical array), not
	// the row number replicated across the reference's columns.
	data := make([]cell.CellValue, height)
	for r := 0; r < height; r++ {
		data[r] = cell.NewNumber(float64(rect.R1) + float64(r) + 1)
	}
	return vm.newArray(height, 1, data)
}

// builtinColumn implements COLUMN([reference]). With no argument it reports
// the column of the cell being evaluated.
func builtinColumn(vm *VM, args []Value) cell.CellValue {
	if len(args) == 0 {
		c, ok := vm.currentCell()
		if !ok {
			return cell.NewError(cell.ErrValue)
		}
		return cell.NewNumber(float64(c.Col()) + 1)
	}
	if len(args[0].Areas) > 1 {
		return cell.NewError(cell.ErrValue)
	}
	rect, ok := refRect(args[0])
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	width := int(rect.C2-rect.C1) + 1
	if width == 1 {
		return cell.NewNumber(float64(rect.C1) + 1)
	}
	if width > MaxArrayCells {
		return cell.NewError(cell.ErrNum)
	}
	// COLUMN(reference) returns one column number per column (a horizontal
	// array), not the column number replicated across the reference's rows.
	data := make([]cell.CellValue, width)
	for c := 0; c < width; c++ {
		data[c] = cell.NewNumber(float64(rect.C1) + float64(c) + 1)
	}
	return vm.newArray(1, width, data)
}

// builtinOffset implements OFFSET(reference, rows, cols, [height], [width]).
// Negative height/width grow the range up/left, as Excel does. Omitted
// arguments keep their Excel defaults: rows/cols 0, height/width from the
// reference's own size. Array arguments lift element-wise into a grid of
// references (an area grid consumed by SUBTOTAL and friends).
func builtinOffset(vm *VM, args []Value) Value {
	if len(args[0].Areas) > 1 {
		return Value{Val: cell.NewError(cell.ErrValue)}
	}
	if args[0].Ref == nil {
		return Value{Val: cell.NewError(cell.ErrValue)}
	}
	rect := *args[0].Ref
	omitted := func(v Value) bool { return v.Ref == nil && v.Val.Type == cell.TypeOmitted }
	defaults := [4]float64{
		0, 0,
		float64(int(rect.R2-rect.R1) + 1),
		float64(int(rect.C2-rect.C1) + 1),
	}
	var largs [4]liftArg
	for i := 0; i < 4; i++ {
		idx := i + 1
		if idx >= len(args) || omitted(args[idx]) {
			largs[i] = liftArg{scalar: cell.NewNumber(defaults[i])}
			continue
		}
		la, ec := vm.liftArg(args[idx])
		if ec != cell.ErrNone {
			return Value{Val: cell.NewError(ec)}
		}
		largs[i] = la
	}
	if gridRows, gridCols, lifted := broadcastDims(largs[:]); lifted {
		if gridRows > int(cell.MaxRows) || gridCols > int(cell.MaxCols) ||
			gridRows > MaxArrayCells/gridCols {
			return Value{Val: cell.NewError(cell.ErrNum)}
		}
		areas := make([]RangeRect, 0, gridRows*gridCols)
		nums := [4]float64{}
		for r := 0; r < gridRows; r++ {
			for c := 0; c < gridCols; c++ {
				for i := range largs {
					v, in := largs[i].at(r, c, gridRows, gridCols)
					if in && v.Type == cell.TypeError {
						return Value{Val: v}
					}
					var f float64
					if in {
						var ec cell.ErrorCode
						f, ec = cell.ToNumber(v, vm.resolve)
						if ec != cell.ErrNone {
							return Value{Val: cell.NewError(ec)}
						}
					} else {
						return Value{Val: cell.NewError(cell.ErrNA)}
					}
					nums[i] = f
				}
				grown, ec := offsetRect(rect, int(math.Trunc(nums[0])), int(math.Trunc(nums[1])),
					int(math.Trunc(nums[2])), int(math.Trunc(nums[3])))
				if ec != cell.ErrNone {
					return Value{Val: cell.NewError(ec)}
				}
				areas = append(areas, grown)
			}
		}
		return Value{Areas: areas, AreaRows: gridRows, AreaCols: gridCols}
	}
	var nums [4]int
	for i := range largs {
		f, ec := cell.ToNumber(largs[i].scalar, vm.resolve)
		if ec != cell.ErrNone {
			return Value{Val: cell.NewError(ec)}
		}
		nums[i] = int(math.Trunc(f))
	}
	grown, ec := offsetRect(rect, nums[0], nums[1], nums[2], nums[3])
	if ec != cell.ErrNone {
		return Value{Val: cell.NewError(ec)}
	}
	return Value{Ref: &grown}
}

// offsetRect computes the shifted rectangle for scalar offset arguments.
func offsetRect(rect RangeRect, rows, cols, height, width int) (RangeRect, cell.ErrorCode) {
	if height == 0 || width == 0 {
		return RangeRect{}, cell.ErrRef
	}
	r1 := int(rect.R1) + rows
	c1 := int(rect.C1) + cols
	r2 := r1
	c2 := c1
	if height > 0 {
		r2 = r1 + height - 1
	} else {
		r1 += height + 1
	}
	if width > 0 {
		c2 = c1 + width - 1
	} else {
		c1 += width + 1
	}
	if r1 < 0 || c1 < 0 || r2 < r1 || c2 < c1 || r2 >= cell.MaxRows || c2 >= cell.MaxCols {
		return RangeRect{}, cell.ErrRef
	}
	return RangeRect{
		Sheet: rect.Sheet,
		R1:    uint32(r1), C1: uint32(c1),
		R2: uint32(r2), C2: uint32(c2),
	}, cell.ErrNone
}

// builtinIndirect implements INDIRECT(ref_text, [a1]). It parses A1 or R1C1
// reference text (optionally sheet-qualified) into a reference.
func builtinIndirect(vm *VM, args []Value) Value {
	text, errp := vm.textOf(args[0])
	if errp != nil {
		return Value{Val: *errp}
	}
	a1 := true
	if len(args) >= 2 {
		b, ec := cell.ToBool(vm.scalar(args[1]), vm.resolve)
		if ec != cell.ErrNone {
			return Value{Val: cell.NewError(ec)}
		}
		a1 = b
	}

	sheet, refText, ok := vm.resolveIndirectSheet(strings.TrimSpace(text))
	if !ok {
		return Value{Val: cell.NewError(cell.ErrRef)}
	}
	rect, ok := parseReferenceText(refText, a1, sheet, vm)
	if !ok {
		return Value{Val: cell.NewError(cell.ErrRef)}
	}
	return Value{Ref: &rect}
}

// resolveIndirectSheet splits an optional "Sheet!" prefix and resolves it to a
// sheet index. Without a prefix the current sheet is used.
func (vm *VM) resolveIndirectSheet(s string) (uint16, string, bool) {
	if i := strings.LastIndexByte(s, '!'); i >= 0 {
		name := strings.TrimSpace(s[:i])
		rest := strings.TrimSpace(s[i+1:])
		if len(name) >= 2 && name[0] == '\'' && name[len(name)-1] == '\'' {
			name = strings.ReplaceAll(name[1:len(name)-1], "''", "'")
		}
		res, ok := vm.src.(SheetResolver)
		if !ok {
			return 0, "", false
		}
		id, found := res.SheetID(name)
		if !found {
			return 0, "", false
		}
		return id, rest, true
	}
	if c, ok := vm.currentCell(); ok {
		return c.Sheet(), s, true
	}
	return 0, s, true
}

// parseReferenceText parses "A1", "$B$2:$C$3", whole A:A / 1:1 ranges, or
// their R1C1 equivalents.
func parseReferenceText(s string, a1 bool, sheet uint16, vm *VM) (RangeRect, bool) {
	parts := strings.Split(s, ":")
	if len(parts) > 2 {
		return RangeRect{}, false
	}
	if len(parts) == 2 {
		if a1 {
			if rect, ok := parseA1WholeRange(parts[0], parts[1], sheet); ok {
				return rect, true
			}
		} else if rect, ok := parseR1C1WholeRange(parts[0], parts[1], sheet, vm); ok {
			return rect, true
		}
	}
	r1, c1, ok := parseRefPoint(parts[0], a1, vm)
	if !ok {
		return RangeRect{}, false
	}
	r2, c2 := r1, c1
	if len(parts) == 2 {
		r2, c2, ok = parseRefPoint(parts[1], a1, vm)
		if !ok {
			return RangeRect{}, false
		}
	}
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	return RangeRect{
		Sheet: sheet,
		R1:    uint32(r1), C1: uint32(c1),
		R2: uint32(r2), C2: uint32(c2),
	}, true
}

func parseRefPoint(s string, a1 bool, vm *VM) (int, int, bool) {
	if a1 {
		return parseA1Point(s)
	}
	return parseR1C1Point(s, vm)
}

func parseA1ColAxis(s string) (uint32, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "$")
	if s == "" {
		return 0, false
	}
	col := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch >= 'a' && ch <= 'z' {
			ch -= 'a' - 'A'
		}
		if ch < 'A' || ch > 'Z' {
			return 0, false
		}
		col = col*26 + int(ch-'A') + 1
		if col > cell.MaxCols {
			return 0, false
		}
	}
	return uint32(col - 1), true
}

func parseA1RowAxis(s string) (uint32, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "$")
	if s == "" || !allDigits(s) {
		return 0, false
	}
	row, err := strconv.Atoi(s)
	if err != nil || row < 1 || row > cell.MaxRows {
		return 0, false
	}
	return uint32(row - 1), true
}

// parseA1WholeRange parses a whole-column (A:C) or whole-row (1:3) reference.
func parseA1WholeRange(left, right string, sheet uint16) (RangeRect, bool) {
	if c1, ok := parseA1ColAxis(left); ok {
		if c2, ok := parseA1ColAxis(right); ok {
			if c1 > c2 {
				c1, c2 = c2, c1
			}
			return RangeRect{Sheet: sheet, R1: 0, R2: cell.MaxRows - 1, C1: c1, C2: c2}, true
		}
	}
	if r1, ok := parseA1RowAxis(left); ok {
		if r2, ok := parseA1RowAxis(right); ok {
			if r1 > r2 {
				r1, r2 = r2, r1
			}
			return RangeRect{Sheet: sheet, R1: r1, R2: r2, C1: 0, C2: cell.MaxCols - 1}, true
		}
	}
	return RangeRect{}, false
}

// parseR1C1WholeRange parses an R1C1 row/column shorthand range such as
// R1:R3 or C[-1]:C.
func parseR1C1WholeRange(left, right string, sheet uint16, vm *VM) (RangeRect, bool) {
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	baseRow, baseCol := uint32(0), uint32(0)
	if cur, ok := vm.currentCell(); ok {
		baseRow, baseCol = cur.Row(), cur.Col()
	}
	a, n1, ok1 := parseR1C1Single(left, baseRow, baseCol)
	if !ok1 || n1 != len(left) {
		return RangeRect{}, false
	}
	b, n2, ok2 := parseR1C1Single(right, baseRow, baseCol)
	if !ok2 || n2 != len(right) {
		return RangeRect{}, false
	}
	if a.kind == 0 || a.kind != b.kind {
		return RangeRect{}, false
	}
	switch a.kind {
	case 1:
		if a.row < 0 || b.row < 0 || a.row >= int(cell.MaxRows) || b.row >= int(cell.MaxRows) {
			return RangeRect{}, false
		}
		r1, r2 := a.row, b.row
		if r1 > r2 {
			r1, r2 = r2, r1
		}
		return RangeRect{Sheet: sheet, R1: uint32(r1), R2: uint32(r2), C1: 0, C2: cell.MaxCols - 1}, true
	default:
		if a.col < 0 || b.col < 0 || a.col >= int(cell.MaxCols) || b.col >= int(cell.MaxCols) {
			return RangeRect{}, false
		}
		c1, c2 := a.col, b.col
		if c1 > c2 {
			c1, c2 = c2, c1
		}
		return RangeRect{Sheet: sheet, R1: 0, R2: cell.MaxRows - 1, C1: uint32(c1), C2: uint32(c2)}, true
	}
}

func parseA1Point(s string) (int, int, bool) {
	s = strings.TrimSpace(s)
	i := 0
	if i < len(s) && s[i] == '$' {
		i++
	}
	start := i
	col := 0
	for i < len(s) {
		ch := s[i]
		if ch >= 'a' && ch <= 'z' {
			ch -= 'a' - 'A'
		}
		if ch < 'A' || ch > 'Z' {
			break
		}
		col = col*26 + int(ch-'A') + 1
		if col > cell.MaxCols {
			return 0, 0, false
		}
		i++
	}
	if i == start {
		return 0, 0, false
	}
	if i < len(s) && s[i] == '$' {
		i++
	}
	start = i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == start || i != len(s) {
		return 0, 0, false
	}
	row, err := strconv.Atoi(s[start:i])
	if err != nil || row < 1 || row > cell.MaxRows || col < 1 || col > cell.MaxCols {
		return 0, 0, false
	}
	return row - 1, col - 1, true
}

// r1c1Part is one coordinate of an R1C1 reference: absolute ("3"), relative
// ("[2]"), or empty (same row/column as the current cell).
type r1c1Part struct {
	empty bool
	abs   bool
	n     int
}

func parseR1C1Point(s string, vm *VM) (int, int, bool) {
	if len(s) < 2 || (s[0] != 'R' && s[0] != 'r') {
		return 0, 0, false
	}
	rowPart, i, ok := parseR1C1Part(s, 1)
	if !ok {
		return 0, 0, false
	}
	if i >= len(s) || (s[i] != 'C' && s[i] != 'c') {
		return 0, 0, false
	}
	colPart, i, ok := parseR1C1Part(s, i+1)
	if !ok || i != len(s) {
		return 0, 0, false
	}

	cur, hasCur := vm.currentCell()
	resolve := func(p r1c1Part, base uint32, max int) (int, bool) {
		switch {
		case p.abs:
			return p.n - 1, p.n >= 1 && p.n <= max
		case p.empty:
			return int(base), hasCur
		default:
			if !hasCur {
				return 0, false
			}
			v := int(base) + p.n
			return v, v >= 0 && v < max
		}
	}
	row, ok := resolve(rowPart, cur.Row(), cell.MaxRows)
	if !ok {
		return 0, 0, false
	}
	col, ok := resolve(colPart, cur.Col(), cell.MaxCols)
	if !ok {
		return 0, 0, false
	}
	return row, col, true
}

func parseR1C1Part(s string, i int) (r1c1Part, int, bool) {
	if i >= len(s) {
		return r1c1Part{empty: true}, i, true
	}
	if s[i] == '[' {
		j := strings.IndexByte(s[i:], ']')
		if j < 0 {
			return r1c1Part{}, i, false
		}
		n, err := strconv.Atoi(s[i+1 : i+j])
		if err != nil {
			return r1c1Part{}, i, false
		}
		return r1c1Part{n: n}, i + j + 1, true
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == start {
		return r1c1Part{empty: true}, i, true
	}
	n, err := strconv.Atoi(s[start:i])
	if err != nil {
		return r1c1Part{}, i, false
	}
	return r1c1Part{abs: true, n: n}, i, true
}

// builtinAddress implements ADDRESS(row_num, column_num, [abs_num], [a1],
// [sheet_text]). abs_num: 1 = $A$1, 2 = A$1, 3 = $A1, 4 = A1.
func builtinAddress(vm *VM, args []Value) cell.CellValue {
	row, errv := vm.intArg(args[0])
	if errv != nil {
		return *errv
	}
	col, errv := vm.intArg(args[1])
	if errv != nil {
		return *errv
	}
	if row < 1 || row > cell.MaxRows || col < 1 || col > cell.MaxCols {
		return cell.NewError(cell.ErrValue)
	}

	absNum := 1
	if len(args) >= 3 {
		a, errv := vm.intArg(args[2])
		if errv != nil {
			return *errv
		}
		absNum = a
	}
	if absNum < 1 || absNum > 4 {
		return cell.NewError(cell.ErrValue)
	}

	a1 := true
	if len(args) >= 4 {
		b, ec := cell.ToBool(vm.scalar(args[3]), vm.resolve)
		if ec != cell.ErrNone {
			return cell.NewError(ec)
		}
		a1 = b
	}

	ref := addressText(row, col, absNum, a1)
	if len(args) >= 5 {
		sheet, errp := vm.textOf(args[4])
		if errp != nil {
			return *errp
		}
		if sheet != "" {
			ref = sheet + "!" + ref
		}
	}
	return vm.strResult(ref)
}

func addressText(row, col, absNum int, a1 bool) string {
	letters := columnLetters(col)
	if a1 {
		switch absNum {
		case 1:
			return "$" + letters + "$" + strconv.Itoa(row)
		case 2:
			return letters + "$" + strconv.Itoa(row)
		case 3:
			return "$" + letters + strconv.Itoa(row)
		default:
			return letters + strconv.Itoa(row)
		}
	}

	r := strconv.Itoa(row)
	c := strconv.Itoa(col)
	switch absNum {
	case 1:
		return "R" + r + "C" + c
	case 2:
		return "R" + r + "C[" + c + "]"
	case 3:
		return "R[" + r + "]C" + c
	default:
		return "R[" + r + "]C[" + c + "]"
	}
}

// columnLetters converts a 1-based column number to its spreadsheet letters.
func columnLetters(col int) string {
	var buf [4]byte
	i := len(buf)
	for col > 0 {
		col--
		i--
		buf[i] = byte('A' + col%26)
		col /= 26
	}
	return string(buf[i:])
}
