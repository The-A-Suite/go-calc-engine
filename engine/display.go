package engine

import (
	"fmt"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

// Display returns the formatted display text plus structured format metadata
// (selected section, color, accounting padding/fill, condition) for a cell.
func (wb *Workbook) Display(coord cell.Coord) (format.DisplayResult, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(coord.Sheet()) >= len(wb.sheets) {
		return format.DisplayResult{}, fmt.Errorf("engine: sheet %d does not exist", coord.Sheet())
	}
	wb.maybeAutoCalcLocked()
	opts := format.DisplayOptions{}
	if wb.date1904 {
		opts.DateSystem = format.Date1904
	}
	return wb.displayLocked(coord, opts)
}

// DisplayWithOptions is Display with explicit rendering options (width-aware
// fill, locale, date system, and decimal/grouping separators).
func (wb *Workbook) DisplayWithOptions(coord cell.Coord, opts format.DisplayOptions) (format.DisplayResult, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(coord.Sheet()) >= len(wb.sheets) {
		return format.DisplayResult{}, fmt.Errorf("engine: sheet %d does not exist", coord.Sheet())
	}
	wb.maybeAutoCalcLocked()
	if opts.DateSystem == 0 && wb.date1904 {
		opts.DateSystem = format.Date1904
	}
	return wb.displayLocked(coord, opts)
}

func (wb *Workbook) displayLocked(coord cell.Coord, opts format.DisplayOptions) (format.DisplayResult, error) {
	v := wb.cellLocked(coord)
	pattern := wb.formatForStyleLocked(wb.effectiveStyleLocked(coord))
	text := ""
	if v.Type == cell.TypeString {
		text = wb.in.Get(v.Handle)
	}
	return displayCellValue(v, text, pattern, opts)
}

// Display returns the formatted display text plus structured format metadata
// from an immutable snapshot.
func (s *Snapshot) Display(coord cell.Coord) (format.DisplayResult, error) {
	if int(coord.Sheet()) >= len(s.Sheets) {
		return format.DisplayResult{}, fmt.Errorf("engine: sheet %d does not exist", coord.Sheet())
	}
	opts := format.DisplayOptions{}
	if s.Date1904 {
		opts.DateSystem = format.Date1904
	}
	return s.display(coord, opts)
}

// DisplayWithOptions is Snapshot.Display with explicit rendering options.
func (s *Snapshot) DisplayWithOptions(coord cell.Coord, opts format.DisplayOptions) (format.DisplayResult, error) {
	if int(coord.Sheet()) >= len(s.Sheets) {
		return format.DisplayResult{}, fmt.Errorf("engine: sheet %d does not exist", coord.Sheet())
	}
	if opts.DateSystem == 0 && s.Date1904 {
		opts.DateSystem = format.Date1904
	}
	return s.display(coord, opts)
}

func (s *Snapshot) display(coord cell.Coord, opts format.DisplayOptions) (format.DisplayResult, error) {
	v := s.CellAt(coord)
	pattern := s.formatForStyle(s.effectiveStyle(coord))
	text := ""
	if v.Type == cell.TypeString && s.In != nil {
		text = s.In.Get(v.Handle)
	}
	return displayCellValue(v, text, pattern, opts)
}

func displayCellValue(v cell.CellValue, text, pattern string, opts format.DisplayOptions) (format.DisplayResult, error) {
	if pattern == "" {
		pattern = "General"
	}
	switch v.Type {
	case cell.TypeNumber:
		return format.DisplayNumber(v.Num, pattern, opts)
	case cell.TypeString:
		return format.DisplayText(text, pattern)
	case cell.TypeBool:
		if v.Bool {
			return plainDisplay("TRUE", pattern)
		}
		return plainDisplay("FALSE", pattern)
	case cell.TypeError:
		return plainDisplay(v.Err.Literal(), pattern)
	default:
		return plainDisplay("", pattern)
	}
}

// plainDisplay returns text unchanged while still reporting format metadata
// (used for booleans, errors, and empty cells, which Excel does not transform
// through the text section).
func plainDisplay(text, pattern string) (format.DisplayResult, error) {
	meta, err := format.ParseFormatMeta(pattern)
	if err != nil {
		return format.DisplayResult{}, err
	}
	sec := format.SectionMeta{}
	if len(meta.Sections) > 0 {
		sec = meta.Sections[0]
	}
	return format.DisplayResult{Text: text, Meta: sec, Format: meta}, nil
}
