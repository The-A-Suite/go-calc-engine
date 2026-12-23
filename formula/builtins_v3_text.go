package formula

import (
	"math"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// delimStrings collects one or more delimiter strings from an argument.
func (vm *VM) delimStrings(v Value) ([]string, *cell.CellValue) {
	if v.Ref == nil && !vm.isArrayValue(v.Val) {
		sv := vm.scalar(v)
		if sv.Type == cell.TypeError {
			return nil, &sv
		}
		s, ec := cell.ToString(sv, vm.resolve)
		if ec != cell.ErrNone {
			e := cell.NewError(ec)
			return nil, &e
		}
		return []string{s}, nil
	}
	rows, cols, vals := vm.rectCells(v)
	if rows != 1 && cols != 1 {
		e := cell.NewError(cell.ErrValue)
		return nil, &e
	}
	out := make([]string, 0, len(vals))
	for _, c := range vals {
		if c.Type == cell.TypeError {
			e := c
			return nil, &e
		}
		s, ec := cell.ToString(c, vm.resolve)
		if ec != cell.ErrNone {
			e := cell.NewError(ec)
			return nil, &e
		}
		out = append(out, s)
	}
	return out, nil
}

// splitByDelims splits s at every non-empty delimiter occurrence. Delimiters
// are matched left-to-right, choosing the earliest (and longest on ties).
func splitByDelims(s string, delims []string, caseInsensitive bool) []string {
	var ds []string
	for _, d := range delims {
		if d != "" {
			ds = append(ds, d)
		}
	}
	if len(ds) == 0 {
		return []string{s}
	}
	hay := s
	matchDelims := ds
	if caseInsensitive {
		hay = strings.ToLower(s)
		matchDelims = make([]string, len(ds))
		for i, d := range ds {
			matchDelims[i] = strings.ToLower(d)
		}
	}
	var out []string
	pos := 0
	for pos <= len(hay) {
		bestIdx, bestLen := -1, 0
		for _, d := range matchDelims {
			if d == "" {
				continue
			}
			idx := strings.Index(hay[pos:], d)
			if idx < 0 {
				continue
			}
			idx += pos
			if bestIdx < 0 || idx < bestIdx || (idx == bestIdx && len(d) > bestLen) {
				bestIdx, bestLen = idx, len(d)
			}
		}
		if bestIdx < 0 {
			out = append(out, s[pos:])
			break
		}
		out = append(out, s[pos:bestIdx])
		pos = bestIdx + bestLen
		if pos == len(s) {
			out = append(out, "")
			break
		}
	}
	return out
}

// builtinTextSplit implements TEXTSPLIT(text, col_delimiter, [row_delimiter],
// [ignore_empty], [match_mode], [pad_with]).
func builtinTextSplit(vm *VM, args []Value) cell.CellValue {
	text, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	var colDelims []string
	if !argMissing(args, 1) {
		d, errv := vm.delimStrings(args[1])
		if errv != nil {
			return *errv
		}
		colDelims = d
	}
	var rowDelims []string
	if !argMissing(args, 2) {
		d, errv := vm.delimStrings(args[2])
		if errv != nil {
			return *errv
		}
		rowDelims = d
	}
	ignoreEmpty := false
	if !argMissing(args, 3) {
		b, errv := vm.boolArg(args[3], false)
		if errv != nil {
			return *errv
		}
		ignoreEmpty = b
	}
	matchMode := 0
	if !argMissing(args, 4) {
		m, errv := vm.intArg(args[4])
		if errv != nil {
			return *errv
		}
		matchMode = m
	}
	if matchMode != 0 && matchMode != 1 {
		return cell.NewError(cell.ErrValue)
	}
	pad := cell.NewError(cell.ErrNA)
	if len(args) >= 6 && !argMissing(args, 5) {
		pad = vm.scalar(args[5])
	}
	ci := matchMode == 1

	hasRowDelim := false
	for _, d := range rowDelims {
		if d != "" {
			hasRowDelim = true
			break
		}
	}
	var rowStrings []string
	if hasRowDelim {
		rowStrings = splitByDelims(text, rowDelims, ci)
	} else {
		rowStrings = []string{text}
	}

	var grid [][]cell.CellValue
	maxCols := 0
	for _, rs := range rowStrings {
		var cells []string
		if len(colDelims) > 0 {
			cells = splitByDelims(rs, colDelims, ci)
		} else {
			cells = []string{rs}
		}
		if ignoreEmpty {
			filtered := cells[:0]
			for _, s := range cells {
				if s != "" {
					filtered = append(filtered, s)
				}
			}
			cells = filtered
			if len(cells) == 0 {
				continue
			}
		}
		row := make([]cell.CellValue, len(cells))
		for i, s := range cells {
			row[i] = vm.strResult(s)
			if row[i].Type == cell.TypeError {
				return row[i]
			}
		}
		if len(row) > maxCols {
			maxCols = len(row)
		}
		grid = append(grid, row)
	}
	if len(grid) == 0 || maxCols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	if errv := vm.matrixLimits(len(grid), maxCols); errv != nil {
		return *errv
	}
	data := make([]cell.CellValue, len(grid)*maxCols)
	for i := range data {
		data[i] = pad
	}
	for r, row := range grid {
		copy(data[r*maxCols:r*maxCols+len(row)], row)
	}
	return vm.newArray(len(grid), maxCols, data)
}

// findDelimOccurrence returns the earliest delimiter match at or after from.
func findDelimOccurrence(hay string, delims []string, from int) (idx, length int) {
	bestIdx, bestLen := -1, 0
	for _, d := range delims {
		if d == "" {
			continue
		}
		i := strings.Index(hay[from:], d)
		if i < 0 {
			continue
		}
		i += from
		if bestIdx < 0 || i < bestIdx || (i == bestIdx && len(d) > bestLen) {
			bestIdx, bestLen = i, len(d)
		}
	}
	return bestIdx, bestLen
}

// builtinTextBefore / builtinTextAfter share the TEXTBEFORE/TEXTAFTER contract.
func builtinTextBefore(vm *VM, args []Value) cell.CellValue {
	return builtinTextSlice(vm, args, true)
}

func builtinTextAfter(vm *VM, args []Value) cell.CellValue {
	return builtinTextSlice(vm, args, false)
}

func builtinTextSlice(vm *VM, args []Value, before bool) cell.CellValue {
	text, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	delims, errv := vm.delimStrings(args[1])
	if errv != nil {
		return *errv
	}
	instance := 1
	if !argMissing(args, 2) {
		n, errv := vm.intArg(args[2])
		if errv != nil {
			return *errv
		}
		instance = n
	}
	if instance == 0 {
		return cell.NewError(cell.ErrValue)
	}
	matchMode := 0
	if !argMissing(args, 3) {
		m, errv := vm.intArg(args[3])
		if errv != nil {
			return *errv
		}
		matchMode = m
	}
	if matchMode != 0 && matchMode != 1 {
		return cell.NewError(cell.ErrValue)
	}
	matchEnd := false
	if !argMissing(args, 4) {
		b, errv := vm.boolArg(args[4], false)
		if errv != nil {
			return *errv
		}
		matchEnd = b
	}
	notFound := cell.NewError(cell.ErrNA)
	if len(args) >= 6 && !argMissing(args, 5) {
		notFound = vm.scalar(args[5])
	}

	hay := text
	ds := delims
	if matchMode == 1 {
		hay = strings.ToLower(text)
		ds = make([]string, len(delims))
		for i, d := range delims {
			ds[i] = strings.ToLower(d)
		}
	}

	type occ struct{ idx, length int }
	var occs []occ
	for pos := 0; pos <= len(hay); {
		idx, ln := findDelimOccurrence(hay, ds, pos)
		if idx < 0 {
			break
		}
		occs = append(occs, occ{idx, ln})
		pos = idx + ln
		if ln == 0 {
			break
		}
	}
	var target *occ
	switch {
	case instance > 0:
		if instance <= len(occs) {
			target = &occs[instance-1]
		}
	case instance < 0:
		if -instance <= len(occs) {
			target = &occs[len(occs)+instance]
		}
	}
	if target == nil {
		if matchEnd {
			if before {
				return vm.strResult(text)
			}
			return vm.strResult("")
		}
		return notFound
	}
	if before {
		return vm.strResult(text[:target.idx])
	}
	return vm.strResult(text[target.idx+target.length:])
}

// valueText formats one value per VALUETOTEXT's concise (0) or strict (1) rules.
func (vm *VM) valueText(c cell.CellValue, strict bool) (string, cell.ErrorCode) {
	switch c.Type {
	case cell.TypeError:
		return c.Err.Literal(), cell.ErrNone
	case cell.TypeString:
		s := vm.resolve(c.Handle)
		if strict {
			return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`, cell.ErrNone
		}
		return s, cell.ErrNone
	case cell.TypeEmpty:
		return "", cell.ErrNone
	case cell.TypeBool:
		if c.Bool {
			return "TRUE", cell.ErrNone
		}
		return "FALSE", cell.ErrNone
	case cell.TypeNumber:
		return cell.FormatGeneral(c.Num), cell.ErrNone
	}
	return "", cell.ErrValue
}

func builtinValueToText(vm *VM, args []Value) cell.CellValue {
	strict := false
	if len(args) >= 2 && !argMissing(args, 1) {
		f, errv := vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
		switch int(math.Trunc(f)) {
		case 0:
		case 1:
			strict = true
		default:
			return cell.NewError(cell.ErrValue)
		}
	}
	sv := vm.scalar(args[0])
	if sv.Type == cell.TypeArray {
		sv = cell.NewError(cell.ErrValue)
	}
	s, ec := vm.valueText(sv, strict)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return vm.strResult(s)
}

func builtinArrayToText(vm *VM, args []Value) cell.CellValue {
	strict := false
	if len(args) >= 2 && !argMissing(args, 1) {
		f, errv := vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
		switch int(math.Trunc(f)) {
		case 0:
		case 1:
			strict = true
		default:
			return cell.NewError(cell.ErrValue)
		}
	}
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	var b strings.Builder
	if strict {
		b.WriteByte('{')
	}
	for r := 0; r < rows; r++ {
		if strict && r > 0 {
			b.WriteByte(';')
		}
		for c := 0; c < cols; c++ {
			if strict {
				if c > 0 {
					b.WriteByte(',')
				}
			} else if r > 0 || c > 0 {
				b.WriteString(", ")
			}
			s, ec := vm.valueText(vals[r*cols+c], strict)
			if ec != cell.ErrNone {
				return cell.NewError(ec)
			}
			b.WriteString(s)
		}
	}
	if strict {
		b.WriteByte('}')
	}
	return vm.strResult(b.String())
}
