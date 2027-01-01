package formula

import (
	"math"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

// MetaResolver exposes workbook metadata used by CELL, FORMULATEXT, ISFORMULA,
// SHEET, and SHEETS. It is optional on a CellSource.
type MetaResolver interface {
	SheetCount() int
	FormulaText(coord cell.Coord) (string, bool)
	ColumnWidth(sheet uint16, col uint32) (float64, bool)
	CellFormat(coord cell.Coord) string
}

// SetMeta installs the workbook metadata resolver.
func (vm *VM) SetMeta(m MetaResolver) { vm.meta = m }

// CellInfo carries style-derived metadata used by CELL("prefix"),
// CELL("protect"), CELL("color"), and CELL("parentheses").
type CellInfo struct {
	HAlign        string
	Locked        bool
	NegativeColor bool
	Parentheses   bool
}

// CellInfoResolver optionally exposes style-derived CELL metadata. When no
// resolver is installed the engine default (locked, no color/parentheses) is
// used.
type CellInfoResolver interface {
	CellInfo(coord cell.Coord) CellInfo
}

func (vm *VM) cellInfo(coord cell.Coord) CellInfo {
	if r, ok := vm.src.(CellInfoResolver); ok {
		return r.CellInfo(coord)
	}
	if r, ok := vm.meta.(CellInfoResolver); ok {
		return r.CellInfo(coord)
	}
	return CellInfo{Locked: true}
}

func (vm *VM) cellPrefix(coord cell.Coord) string {
	v := vm.src.CellAt(coord)
	if v.Type != cell.TypeString || vm.resolve(v.Handle) == "" {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(vm.cellInfo(coord).HAlign)) {
	case "", "general", "left":
		return "'"
	case "right":
		return `"`
	case "center", "centercontinuous":
		return "^"
	case "fill":
		return `\`
	default:
		return ""
	}
}

// WorkbookInfoResolver optionally exposes the workbook file path and sheet
// display name for CELL("filename"). The result is formatted as
// path\[file]Sheet, or just the sheet name when no file path is set.
type WorkbookInfoResolver interface {
	FileName() string
	SheetName(sheet uint16) string
}

// RowVisibilityResolver is optionally implemented by a CellSource to expose
// hidden rows for SUBTOTAL/AGGREGATE hidden-row filtering.
type RowVisibilityResolver interface {
	RowHidden(sheet uint16, row uint32) bool
}

// ColumnVisibilityResolver is optionally implemented by a CellSource to expose
// hidden columns for SUBTOTAL/AGGREGATE hidden-row/column filtering.
type ColumnVisibilityResolver interface {
	ColHidden(sheet uint16, col uint32) bool
}

// FilterHiddenRowsResolver optionally exposes rows hidden specifically by an
// active AutoFilter (not manually hidden rows). SUBTOTAL 1-11 ignores these
// rows while still counting manually hidden rows, whereas 101-111 ignore both.
type FilterHiddenRowsResolver interface {
	FilterHiddenRows(sheet uint16) map[uint32]bool
}

// SetRowVisibility installs a hidden-row resolver used by SUBTOTAL/AGGREGATE
// hidden-row filtering. When nil, the VM uses its cell source or metadata
// resolver if it implements RowVisibilityResolver.
func (vm *VM) SetRowVisibility(r RowVisibilityResolver) { vm.rowVisibility = r }

func (vm *VM) filterHiddenRows(sheet uint16) map[uint32]bool {
	if r, ok := vm.rowVisibility.(FilterHiddenRowsResolver); ok {
		return r.FilterHiddenRows(sheet)
	}
	if r, ok := vm.src.(FilterHiddenRowsResolver); ok {
		return r.FilterHiddenRows(sheet)
	}
	if r, ok := vm.meta.(FilterHiddenRowsResolver); ok {
		return r.FilterHiddenRows(sheet)
	}
	return nil
}

// SetColumnVisibility installs a hidden-column resolver used by
// SUBTOTAL/AGGREGATE hidden-column filtering. When nil, the VM uses its cell
// source or metadata resolver if it implements ColumnVisibilityResolver.
func (vm *VM) SetColumnVisibility(c ColumnVisibilityResolver) { vm.columnVisibility = c }

func (vm *VM) rowHidden(sheet uint16, row uint32) bool {
	if vm.rowVisibility != nil {
		return vm.rowVisibility.RowHidden(sheet, row)
	}
	if rv, ok := vm.src.(RowVisibilityResolver); ok {
		return rv.RowHidden(sheet, row)
	}
	if rv, ok := vm.meta.(RowVisibilityResolver); ok {
		return rv.RowHidden(sheet, row)
	}
	return false
}

func (vm *VM) colHidden(sheet uint16, col uint32) bool {
	if vm.columnVisibility != nil {
		return vm.columnVisibility.ColHidden(sheet, col)
	}
	if cv, ok := vm.src.(ColumnVisibilityResolver); ok {
		return cv.ColHidden(sheet, col)
	}
	if cv, ok := vm.meta.(ColumnVisibilityResolver); ok {
		return cv.ColHidden(sheet, col)
	}
	return false
}

func builtinSheet(vm *VM, args []Value) cell.CellValue {
	if len(args) == 0 {
		c, ok := vm.currentCell()
		if !ok {
			return cell.NewError(cell.ErrValue)
		}
		return cell.NewNumber(float64(c.Sheet()) + 1)
	}
	if args[0].Ref != nil {
		return cell.NewNumber(float64(args[0].Ref.Sheet) + 1)
	}
	v := vm.scalar(args[0])
	if v.Type == cell.TypeError {
		return v
	}
	if v.Type == cell.TypeString {
		if sr, ok := vm.src.(SheetResolver); ok {
			if id, found := sr.SheetID(vm.resolve(v.Handle)); found {
				return cell.NewNumber(float64(id) + 1)
			}
		}
		return cell.NewError(cell.ErrNA)
	}
	return cell.NewError(cell.ErrNA)
}

func builtinSheets(vm *VM, args []Value) cell.CellValue {
	if len(args) == 0 {
		if vm.meta == nil {
			return cell.NewNumber(1)
		}
		return cell.NewNumber(float64(vm.meta.SheetCount()))
	}
	if args[0].Ref != nil || vm.isArrayValue(args[0].Val) {
		return cell.NewNumber(1)
	}
	return cell.NewError(cell.ErrValue)
}

func builtinFormulaText(vm *VM, args []Value) cell.CellValue {
	if args[0].Ref == nil {
		return cell.NewError(cell.ErrValue)
	}
	if vm.meta == nil {
		return cell.NewError(cell.ErrValue)
	}
	ref := *args[0].Ref
	coord := cell.MakeCoord(ref.Sheet, ref.R1, ref.C1)
	text, ok := vm.meta.FormulaText(coord)
	if !ok {
		return cell.NewError(cell.ErrNA)
	}
	if !strings.HasPrefix(text, "=") {
		text = "=" + text
	}
	return vm.strResult(text)
}

func builtinIsFormula(vm *VM, args []Value) cell.CellValue {
	if args[0].Ref == nil {
		return cell.NewError(cell.ErrValue)
	}
	if vm.meta == nil {
		return cell.NewBool(false)
	}
	ref := *args[0].Ref
	_, ok := vm.meta.FormulaText(cell.MakeCoord(ref.Sheet, ref.R1, ref.C1))
	return cell.NewBool(ok)
}

// cellFormatCode maps a number-format code to Excel's CELL("format") summary
// code (G, F0/F2, C0/C2, P0/P2, S0/S2, ",0"/",2", or D1..D9 for dates/times),
// appending "-" for negative-value color formats and "()" for positive/all
// parentheses formats.
func cellFormatCode(code string) string {
	base := baseCellFormatCode(code)
	if format.UsesNegativeColor(code) {
		base += "-"
	}
	if format.UsesParentheses(code) {
		base += "()"
	}
	return base
}

func baseCellFormatCode(code string) string {
	code = strings.TrimSpace(code)
	if code == "" || strings.EqualFold(code, "General") || code == "@" {
		return "G"
	}
	if format.IsDatePattern(code) {
		return cellDateFormatCode(code)
	}
	decimals := func(section string) string {
		i := strings.IndexByte(section, '.')
		if i < 0 {
			return "0"
		}
		n := 0
		for j := i + 1; j < len(section); j++ {
			if section[j] == '0' || section[j] == '#' || section[j] == '?' {
				n++
				continue
			}
			break
		}
		return strconv.Itoa(n)
	}
	section := code
	if i := strings.IndexByte(section, ';'); i >= 0 {
		section = section[:i]
	}
	lower := strings.ToLower(section)
	switch {
	case strings.Contains(section, "%"):
		return "P" + decimals(section)
	case strings.Contains(lower, "e+") || strings.Contains(lower, "e-"):
		return "S" + decimals(section)
	case strings.ContainsAny(section, "$€£¥") || strings.Contains(section, "[$"):
		return "C" + decimals(section)
	case strings.Contains(section, "/") &&
		(strings.Contains(section, "?") || strings.Contains(section, "#")):
		return "G"
	case strings.Contains(section, ","):
		return "," + decimals(section)
	default:
		return "F" + decimals(section)
	}
}

// cellDateFormatCode classifies a date/time format into Excel's D1..D9 codes:
// D1..D5 are date variants and D6..D9 are time variants (AM/PM and seconds
// distinguish D6/D7 from D8/D9).
func cellDateFormatCode(code string) string {
	section := code
	if i := strings.IndexByte(section, ';'); i >= 0 {
		section = section[:i]
	}
	lower := strings.ToLower(section)
	var plain strings.Builder
	var y, m, d, h, s int
	ampm := false
	for i := 0; i < len(section); i++ {
		c := section[i]
		switch c {
		case '"':
			i++
			for i < len(section) && section[i] != '"' {
				i++
			}
		case '\\', '_', '*':
			i++
		case '[':
			j := i + 1
			for j < len(section) && section[j] != ']' {
				j++
			}
			if j < len(section) {
				content := strings.ToLower(section[i+1 : j])
				switch content {
				case "h", "hh":
					h++
				case "m", "mm":
					m++
				case "s", "ss":
					s++
				}
				i = j
			}
		default:
			lc := c
			if lc >= 'A' && lc <= 'Z' {
				lc += 'a' - 'A'
			}
			switch lc {
			case 'y':
				y++
				plain.WriteByte(lc)
			case 'm':
				m++
				plain.WriteByte(lc)
			case 'd':
				d++
				plain.WriteByte(lc)
			case 'h':
				h++
				plain.WriteByte(lc)
			case 's':
				s++
				plain.WriteByte(lc)
			case 'a':
				rest := strings.ToLower(section[i:])
				if strings.HasPrefix(rest, "am/pm") || strings.HasPrefix(rest, "a/p") {
					ampm = true
					plain.WriteByte(lc)
					if strings.HasPrefix(rest, "am/pm") {
						i += 4
					}
				}
			}
		}
	}
	hasTime := h > 0 || s > 0 || ampm
	hasDate := y > 0 || d > 0 || (m > 0 && !hasTime)
	if hasTime && !hasDate {
		switch {
		case ampm && s > 0:
			return "D6"
		case ampm:
			return "D7"
		case s > 0:
			return "D8"
		default:
			return "D9"
		}
	}
	if hasDate && !hasTime {
		pattern := plain.String()
		monthName := strings.Contains(pattern, "mmm")
		switch {
		case monthName && d > 0 && y > 0:
			return "D1"
		case monthName && d > 0:
			return "D2"
		case monthName && y > 0:
			return "D3"
		case strings.Contains(lower, "mm-dd-yy"):
			return "D5"
		}
	}
	return "D4"
}

func builtinCell(vm *VM, args []Value) cell.CellValue {
	info, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	info = strings.ToLower(strings.TrimSpace(info))
	var coord cell.Coord
	if len(args) >= 2 {
		if args[1].Ref == nil || len(args[1].Areas) > 1 {
			return cell.NewError(cell.ErrValue)
		}
		ref := *args[1].Ref
		coord = cell.MakeCoord(ref.Sheet, ref.R1, ref.C1)
	} else {
		c, ok := vm.currentCell()
		if !ok {
			return cell.NewError(cell.ErrValue)
		}
		coord = c
	}
	switch info {
	case "address":
		return vm.strResult("$" + cell.ColumnName(coord.Col()) + "$" + strconv.FormatUint(uint64(coord.Row())+1, 10))
	case "col":
		return cell.NewNumber(float64(coord.Col()) + 1)
	case "row":
		return cell.NewNumber(float64(coord.Row()) + 1)
	case "contents":
		v := vm.src.CellAt(coord)
		if v.Type == cell.TypeEmpty {
			return cell.NewNumber(0)
		}
		return v
	case "type":
		v := vm.src.CellAt(coord)
		switch v.Type {
		case cell.TypeEmpty:
			return vm.strResult("b")
		case cell.TypeString:
			return vm.strResult("l")
		default:
			return vm.strResult("v")
		}
	case "prefix":
		return vm.strResult(vm.cellPrefix(coord))
	case "protect":
		if vm.cellInfo(coord).Locked {
			return cell.NewNumber(1)
		}
		return cell.NewNumber(0)
	case "color":
		if vm.cellInfo(coord).NegativeColor {
			return cell.NewNumber(1)
		}
		return cell.NewNumber(0)
	case "parentheses":
		if vm.cellInfo(coord).Parentheses {
			return cell.NewNumber(1)
		}
		return cell.NewNumber(0)
	case "width":
		width := 8.43
		if vm.meta != nil {
			if w, ok := vm.meta.ColumnWidth(coord.Sheet(), coord.Col()); ok {
				width = w
			}
		}
		return cell.NewNumber(math.Round(width))
	case "format":
		code := ""
		if vm.meta != nil {
			code = vm.meta.CellFormat(coord)
		}
		return vm.strResult(cellFormatCode(code))
	case "filename":
		return vm.strResult(vm.cellFileName(coord.Sheet()))
	default:
		return cell.NewError(cell.ErrValue)
	}
}

// cellFileName formats CELL("filename") as path\[workbook]Sheet.
func (vm *VM) cellFileName(sheet uint16) string {
	var info WorkbookInfoResolver
	if r, ok := vm.src.(WorkbookInfoResolver); ok {
		info = r
	} else if r, ok := vm.meta.(WorkbookInfoResolver); ok {
		info = r
	}
	if info == nil {
		return ""
	}
	sheetName := info.SheetName(sheet)
	file := info.FileName()
	if file == "" {
		return sheetName
	}
	dir, base := "", file
	if i := strings.LastIndexAny(file, `/\`); i >= 0 {
		dir, base = file[:i+1], file[i+1:]
	}
	if base == "" {
		return sheetName
	}
	return dir + "[" + base + "]" + sheetName
}
