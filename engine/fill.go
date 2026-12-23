package engine

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

// FillSeriesType selects how new fill cells are generated.
type FillSeriesType uint8

const (
	// FillAuto detects linear numeric series and month-name series, falling
	// back to copy.
	FillAuto FillSeriesType = iota
	// FillCopy repeats the seed pattern with relative formula translation.
	FillCopy
	// FillLinear extends a numeric arithmetic series.
	FillLinear
	// FillDays extends date serials (or numbers) by a day step.
	FillDays
	// FillWeekdays extends date serials skipping Saturday and Sunday.
	FillWeekdays
	// FillMonths extends month-name strings or date serials by months.
	FillMonths
	// FillYears extends numeric years or date-styled serials by years.
	FillYears
)

// FillOptions configures FillSeries.
type FillOptions struct {
	Type FillSeriesType
	// Step overrides the derived step for linear/day/month/year series.
	// Zero means derive from the seed (or 1 when the seed cannot derive one).
	Step float64
}

var monthFull = [...]string{"January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December"}
var monthAbbr = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun",
	"Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

type monthStyle struct {
	abbr bool
	mode int // 0 canonical, 1 upper, 2 lower
}

func parseMonthName(s string) (idx int, style monthStyle, ok bool) {
	for i := range monthFull {
		if strings.EqualFold(s, monthFull[i]) {
			return i, monthStyle{abbr: false, mode: caseMode(s)}, true
		}
		if strings.EqualFold(s, monthAbbr[i]) {
			return i, monthStyle{abbr: true, mode: caseMode(s)}, true
		}
	}
	return 0, monthStyle{}, false
}

func caseMode(s string) int {
	if s == strings.ToUpper(s) {
		return 1
	}
	if s == strings.ToLower(s) {
		return 2
	}
	return 0
}

func formatMonthName(idx int, style monthStyle) string {
	var name string
	if style.abbr {
		name = monthAbbr[idx]
	} else {
		name = monthFull[idx]
	}
	switch style.mode {
	case 1:
		return strings.ToUpper(name)
	case 2:
		return strings.ToLower(name)
	}
	return name
}

func fillItemAt(byCoord map[cell.Coord]rangeCellContent, sheet uint16, rowAxis bool, fixed, pos uint32) rangeCellContent {
	var coord cell.Coord
	if rowAxis {
		coord = cell.MakeCoord(sheet, pos, fixed)
	} else {
		coord = cell.MakeCoord(sheet, fixed, pos)
	}
	if item, ok := byCoord[coord]; ok {
		return item
	}
	return rangeCellContent{coord: coord}
}

func fillItemBlank(item rangeCellContent) bool {
	return item.val.Type == cell.TypeEmpty && !item.hasFormula && len(item.rich) == 0
}

func fillCoord(sheet uint16, rowAxis bool, fixed, pos uint32) cell.Coord {
	if rowAxis {
		return cell.MakeCoord(sheet, pos, fixed)
	}
	return cell.MakeCoord(sheet, fixed, pos)
}

// FillSeries extends the seed rectangle (r1,c1)-(r2,c2) on sheet toward dst.
// The extended rectangle is the bounding box of the seed and dst and must grow
// along exactly one axis. Seed cells are left untouched; new cells are copied
// or generated according to opts.Type. The operation records a single "Fill"
// undo command.
func (wb *Workbook) FillSeries(sheet uint16, r1, c1, r2, c2 uint32, dst cell.Coord, opts FillOptions) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	if dst.Sheet() != sheet {
		return fmt.Errorf("engine: fill destination must be on the source sheet")
	}
	r1, c1, r2, c2, err := normalizeRect(r1, c1, r2, c2)
	if err != nil {
		return err
	}
	bR1, bR2 := r1, r2
	if dst.Row() < bR1 {
		bR1 = dst.Row()
	}
	if dst.Row() > bR2 {
		bR2 = dst.Row()
	}
	bC1, bC2 := c1, c2
	if dst.Col() < bC1 {
		bC1 = dst.Col()
	}
	if dst.Col() > bC2 {
		bC2 = dst.Col()
	}
	growRows := bR1 < r1 || bR2 > r2
	growCols := bC1 < c1 || bC2 > c2
	if !growRows && !growCols {
		return nil
	}
	if growRows && growCols {
		return fmt.Errorf("engine: fill range must extend along one axis")
	}
	if bR2 >= cell.MaxRows || bC2 >= cell.MaxCols {
		return fmt.Errorf("engine: fill range out of bounds")
	}
	if err := wb.checkRangeEditableLocked(sheet, bR1, bC1, bR2, bC2); err != nil {
		return err
	}
	if err := wb.checkDestinationGhosts(sheet, bR1, bC1, bR2-bR1+1, bC2-bC1+1); err != nil {
		return err
	}
	pre := wb.captureStateLocked()
	rollback := func(err error) error {
		wb.restoreStateLocked(pre)
		return err
	}
	content := wb.collectRangeLocked(sheet, r1, c1, r2, c2, false)
	byCoord := make(map[cell.Coord]rangeCellContent, len(content))
	for _, item := range content {
		byCoord[item.coord] = item
	}
	resolver := wb.sheetResolverLocked()
	if growRows {
		for col := c1; col <= c2; col++ {
			if err := wb.fillLineLocked(sheet, true, col, r1, r2, bR1, bR2, byCoord, resolver, opts); err != nil {
				return rollback(err)
			}
		}
	} else {
		for row := r1; row <= r2; row++ {
			if err := wb.fillLineLocked(sheet, false, row, c1, c2, bC1, bC2, byCoord, resolver, opts); err != nil {
				return rollback(err)
			}
		}
	}
	if err := wb.recompileProgramsLocked(); err != nil {
		return rollback(err)
	}
	wb.markAllDirtyLocked()
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		return rollback(err)
	}
	if wb.undoEnabled {
		wb.commitFullEditLocked("Fill", pre)
	}
	return nil
}

type numFillEntry struct {
	pos uint32
	val float64
}

type monthFillEntry struct {
	pos uint32
	idx int // 0..11 for names, absolute year*12+month-1 for date serials
}

type dateFillEntry struct {
	pos              uint32
	year, month, day int
}

func (wb *Workbook) fillLineLocked(sheet uint16, rowAxis bool, fixed uint32, seedStart, seedEnd, targetStart, targetEnd uint32, byCoord map[cell.Coord]rangeCellContent, resolver formula.SheetResolver, opts FillOptions) error {
	seedLen := int64(seedEnd) - int64(seedStart) + 1
	patternPos := func(p uint32) uint32 {
		off := (int64(p) - int64(seedStart)) % seedLen
		if off < 0 {
			off += seedLen
		}
		return uint32(int64(seedStart) + off)
	}
	itemAt := func(p uint32) rangeCellContent {
		return fillItemAt(byCoord, sheet, rowAxis, fixed, p)
	}
	patternItemAt := func(p uint32) rangeCellContent {
		return itemAt(patternPos(p))
	}
	clearTarget := func(coord cell.Coord) {
		wb.setValueLocked(coord, cell.NewEmpty())
		delete(wb.cellStyles, coord)
		delete(wb.richText, coord)
	}
	writePattern := func(target uint32, srcPos uint32) error {
		targetCoord := fillCoord(sheet, rowAxis, fixed, target)
		src := itemAt(srcPos)
		clearTarget(targetCoord)
		candidate := cell.NewEmpty()
		shift := int64(target) - int64(srcPos)
		if src.hasFormula {
			dRow, dCol := int(shift), 0
			if !rowAxis {
				dRow, dCol = 0, int(shift)
			}
			text, err := formula.ShiftFormula(src.formulaText, sheet, resolver, dRow, dCol)
			if src.opaque {
				if err != nil {
					text = src.formulaText
				}
				if err := wb.setOpaqueFormulaLocked(targetCoord, text, src.val); err != nil {
					return err
				}
				candidate = src.val
			} else {
				if err != nil {
					return err
				}
				if err := wb.setFormulaLocked(targetCoord, text); err != nil {
					return err
				}
				if preview, ok := wb.validationFormulaCandidateLocked(text, targetCoord.Sheet(), targetCoord); ok {
					candidate = preview
				}
			}
		} else if src.val.Type != cell.TypeEmpty || len(src.rich) > 0 {
			wb.setValueLocked(targetCoord, src.val)
			candidate = src.val
			if len(src.rich) > 0 {
				wb.richText[targetCoord] = append([]byte(nil), src.rich...)
			}
		}
		if err := wb.checkValidationAfterWriteLocked(targetCoord, candidate); err != nil {
			return err
		}
		if src.hasStyle {
			wb.cellStyles[targetCoord] = src.style
		} else {
			delete(wb.cellStyles, targetCoord)
		}
		return nil
	}
	writeValue := func(target uint32, pattern rangeCellContent, v cell.CellValue) error {
		targetCoord := fillCoord(sheet, rowAxis, fixed, target)
		clearTarget(targetCoord)
		wb.setValueLocked(targetCoord, v)
		if err := wb.checkValidationAfterWriteLocked(targetCoord, v); err != nil {
			return err
		}
		if pattern.hasStyle {
			wb.cellStyles[targetCoord] = pattern.style
		}
		return nil
	}
	fillCopy := func() error {
		for p := targetStart; p <= targetEnd; p++ {
			if p >= seedStart && p <= seedEnd {
				continue
			}
			if err := writePattern(p, patternPos(p)); err != nil {
				return err
			}
			if p == math.MaxUint32 {
				break
			}
		}
		return nil
	}

	seedNonBlank := 0
	numericCount := 0
	monthNamesAll := true
	var monthEntries []monthFillEntry
	var monthStyleHint monthStyle
	for p := seedStart; p <= seedEnd; p++ {
		item := itemAt(p)
		if fillItemBlank(item) {
			continue
		}
		seedNonBlank++
		if item.val.Type == cell.TypeNumber {
			numericCount++
		}
		if item.val.Type == cell.TypeString {
			if idx, st, ok := parseMonthName(wb.in.Get(item.val.Handle)); ok {
				if len(monthEntries) == 0 {
					monthStyleHint = st
				}
				monthEntries = append(monthEntries, monthFillEntry{pos: p, idx: idx})
			} else {
				monthNamesAll = false
			}
		} else {
			monthNamesAll = false
		}
		if p == math.MaxUint32 {
			break
		}
	}
	typ := opts.Type
	if typ == FillAuto {
		switch {
		case seedNonBlank > 0 && numericCount == seedNonBlank && numericCount >= 2:
			typ = FillLinear
		case seedNonBlank > 0 && monthNamesAll:
			typ = FillMonths
		default:
			typ = FillCopy
		}
	}
	if typ == FillCopy {
		return fillCopy()
	}

	// Numeric linear/day/year series.
	if typ == FillLinear || typ == FillDays || typ == FillYears {
		entries := make([]numFillEntry, 0, seedNonBlank)
		var dateEntries []dateFillEntry
		dateStyled := false
		for p := seedStart; p <= seedEnd; p++ {
			item := itemAt(p)
			if item.val.Type != cell.TypeNumber {
				continue
			}
			entries = append(entries, numFillEntry{pos: p, val: item.val.Num})
			if typ == FillYears {
				pattern := wb.formatForStyleLocked(item.style)
				if format.IsDatePattern(pattern) {
					dateStyled = true
				}
				y, m, d, ec := cell.SerialToDateSys(wb.dateSystemLocked(), item.val.Num)
				if ec == cell.ErrNone {
					dateEntries = append(dateEntries, dateFillEntry{pos: p, year: y, month: m, day: d})
				}
			}
		}
		if typ == FillYears && dateStyled && len(dateEntries) > 0 {
			base := dateEntries[0]
			stepSet := opts.Step != 0
			step := opts.Step
			if !stepSet && len(dateEntries) >= 2 {
				last := dateEntries[len(dateEntries)-1]
				pp := int64(last.pos) - int64(base.pos)
				if pp != 0 {
					step = float64(last.year-base.year) / float64(pp)
					stepSet = true
				}
			}
			if !stepSet {
				step = 1
			}
			for p := targetStart; p <= targetEnd; p++ {
				if p >= seedStart && p <= seedEnd {
					continue
				}
				y := base.year + int(math.Round(step*float64(int64(p)-int64(base.pos))))
				d := base.day
				if dm := daysInMonth(y, base.month); d > dm {
					d = dm
				}
				serial, ec := cell.DateToSerialSys(wb.dateSystemLocked(), y, base.month, d)
				v := cell.NewNumber(float64(serial))
				if ec != cell.ErrNone {
					v = cell.NewError(ec)
				}
				if err := writeValue(p, patternItemAt(p), v); err != nil {
					return err
				}
				if p == math.MaxUint32 {
					break
				}
			}
			return nil
		}
		if len(entries) == 0 {
			return fillCopy()
		}
		base := entries[0]
		stepSet := opts.Step != 0
		step := opts.Step
		if !stepSet && len(entries) >= 2 {
			last := entries[len(entries)-1]
			pp := int64(last.pos) - int64(base.pos)
			if pp != 0 {
				step = (last.val - base.val) / float64(pp)
				stepSet = true
			}
		}
		if !stepSet {
			step = 1
		}
		for p := targetStart; p <= targetEnd; p++ {
			if p >= seedStart && p <= seedEnd {
				continue
			}
			v := base.val + step*float64(int64(p)-int64(base.pos))
			if err := writeValue(p, patternItemAt(p), cell.NewNumber(v)); err != nil {
				return err
			}
			if p == math.MaxUint32 {
				break
			}
		}
		return nil
	}

	if typ == FillWeekdays {
		var nums []numFillEntry
		for p := seedStart; p <= seedEnd; p++ {
			item := itemAt(p)
			if item.val.Type == cell.TypeNumber {
				nums = append(nums, numFillEntry{pos: p, val: item.val.Num})
			}
		}
		if len(nums) == 0 {
			return fillCopy()
		}
		if targetEnd > seedEnd {
			serial := nums[len(nums)-1].val
			for p := seedEnd + 1; p <= targetEnd; p++ {
				next, err := nextWeekdaySerial(wb.dateSystemLocked(), serial, 1)
				if err != nil {
					return err
				}
				serial = next
				if err := writeValue(p, patternItemAt(p), cell.NewNumber(serial)); err != nil {
					return err
				}
				if p == math.MaxUint32 {
					break
				}
			}
		}
		if targetStart < seedStart {
			serial := nums[0].val
			p := seedStart - 1
			for {
				prev, err := nextWeekdaySerial(wb.dateSystemLocked(), serial, -1)
				if err != nil {
					return err
				}
				serial = prev
				if err := writeValue(p, patternItemAt(p), cell.NewNumber(serial)); err != nil {
					return err
				}
				if p == targetStart {
					break
				}
				p--
			}
		}
		return nil
	}

	if typ == FillMonths {
		if len(monthEntries) >= 1 && monthNamesAll {
			base := monthEntries[0]
			stepSet := opts.Step != 0
			step := int(math.Round(opts.Step))
			if !stepSet && len(monthEntries) >= 2 {
				last := monthEntries[len(monthEntries)-1]
				diff := last.idx - base.idx
				for diff > 6 {
					diff -= 12
				}
				for diff < -6 {
					diff += 12
				}
				pp := int(last.pos) - int(base.pos)
				if pp > 0 && diff%pp == 0 {
					step = diff / pp
				} else {
					step = diff
				}
				stepSet = true
			}
			if !stepSet {
				step = 1
			}
			for p := targetStart; p <= targetEnd; p++ {
				if p >= seedStart && p <= seedEnd {
					continue
				}
				idx := base.idx + step*int(int64(p)-int64(base.pos))
				idx %= 12
				if idx < 0 {
					idx += 12
				}
				label := formatMonthName(idx, monthStyleHint)
				id, ok := wb.in.TryIntern(label)
				if !ok {
					return fmt.Errorf("engine: string interner ceiling exceeded")
				}
				if err := writeValue(p, patternItemAt(p), cell.NewString(id)); err != nil {
					return err
				}
				if p == math.MaxUint32 {
					break
				}
			}
			return nil
		}
		// Numeric date serials advanced by months.
		var dates []monthFillEntry
		var dateBase dateFillEntry
		for p := seedStart; p <= seedEnd; p++ {
			item := itemAt(p)
			if item.val.Type != cell.TypeNumber {
				continue
			}
			y, m, d, ec := cell.SerialToDateSys(wb.dateSystemLocked(), item.val.Num)
			if ec != cell.ErrNone {
				continue
			}
			dates = append(dates, monthFillEntry{pos: p, idx: y*12 + m - 1})
			if len(dates) == 1 {
				dateBase = dateFillEntry{pos: p, year: y, month: m, day: d}
			}
		}
		if len(dates) == 0 {
			return fillCopy()
		}
		base := dates[0]
		stepSet := opts.Step != 0
		step := int(math.Round(opts.Step))
		if !stepSet && len(dates) >= 2 {
			last := dates[len(dates)-1]
			pp := int64(last.pos) - int64(base.pos)
			if pp != 0 {
				step = int(math.Round(float64(last.idx-base.idx) / float64(pp)))
				stepSet = true
			}
		}
		if !stepSet {
			step = 1
		}
		for p := targetStart; p <= targetEnd; p++ {
			if p >= seedStart && p <= seedEnd {
				continue
			}
			absMonth := int64(base.idx) + int64(step)*(int64(p)-int64(base.pos))
			y := int(absMonth / 12)
			m := int(absMonth%12) + 1
			if m <= 0 {
				m += 12
				y--
			}
			d := dateBase.day
			if dm := daysInMonth(y, m); d > dm {
				d = dm
			}
			serial, ec := cell.DateToSerialSys(wb.dateSystemLocked(), y, m, d)
			v := cell.NewNumber(float64(serial))
			if ec != cell.ErrNone {
				v = cell.NewError(ec)
			}
			if err := writeValue(p, patternItemAt(p), v); err != nil {
				return err
			}
			if p == math.MaxUint32 {
				break
			}
		}
		return nil
	}

	return fillCopy()
}

func nextWeekdaySerial(sys cell.DateSystem, serial float64, dir int) (float64, error) {
	for i := 0; i < 10; i++ {
		serial += float64(dir)
		y, m, d, ec := cell.SerialToDateSys(sys, serial)
		if ec != cell.ErrNone {
			return 0, fmt.Errorf("engine: weekday fill date out of range")
		}
		wd := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC).Weekday()
		if wd != time.Saturday && wd != time.Sunday {
			return serial, nil
		}
	}
	return 0, fmt.Errorf("engine: weekday fill failed to find a weekday")
}

func daysInMonth(year, month int) int {
	switch month {
	case 1, 3, 5, 7, 8, 10, 12:
		return 31
	case 4, 6, 9, 11:
		return 30
	case 2:
		if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
			return 29
		}
		return 28
	}
	return 30
}
