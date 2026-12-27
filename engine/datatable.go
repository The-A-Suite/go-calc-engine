package engine

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// DataTable describes an Excel what-if data table. Formula is the corner cell
// containing the output formula, and R1/C1..R2/C2 is the result body rectangle.
// Body cells hold cached values that are recomputed during calculation; the
// =TABLE(...) marker text is not stored as a cell formula, so FormulaText
// reports no formula for body cells.
// When HasRowInput is set, values in the row margin immediately above the body
// (body.R1-1) are substituted into RowInput for each body column. When
// HasColInput is set, values in the column margin immediately left of the body
// (body.C1-1) are substituted into ColInput for each body row.
type DataTable struct {
	Formula     cell.Coord
	R1, C1      uint32
	R2, C2      uint32
	RowInput    cell.Coord
	HasRowInput bool
	ColInput    cell.Coord
	HasColInput bool
}

func (dt DataTable) bodyRect() formula.RangeRect {
	return formula.RangeRect{
		Sheet: dt.Formula.Sheet(),
		R1:    dt.R1, C1: dt.C1,
		R2: dt.R2, C2: dt.C2,
	}
}

func (dt DataTable) clone() DataTable { return dt }

func (wb *Workbook) validateDataTableLocked(dt DataTable) error {
	if err := wb.validateDataTableGeometryLocked(dt); err != nil {
		return err
	}
	body := dt.bodyRect()
	for otherFormula, other := range wb.dataTables {
		if otherFormula == dt.Formula {
			continue
		}
		if rectsIntersect(body, other.bodyRect()) {
			return fmt.Errorf("engine: data table body overlaps existing data table %v", otherFormula)
		}
	}
	return nil
}

func (wb *Workbook) validateDataTableGeometryLocked(dt DataTable) error {
	if int(dt.Formula.Sheet()) >= len(wb.sheets) {
		return fmt.Errorf("engine: data table formula sheet %d does not exist", dt.Formula.Sheet())
	}
	if !dt.HasRowInput && !dt.HasColInput {
		return fmt.Errorf("engine: data table needs a row or column input cell")
	}
	if dt.R2 < dt.R1 || dt.C2 < dt.C1 {
		return fmt.Errorf("engine: data table body rectangle is empty or inverted")
	}
	if uint64(dt.R2) >= uint64(cell.MaxRows) || uint64(dt.C2) >= uint64(cell.MaxCols) {
		return fmt.Errorf("engine: data table body is out of worksheet bounds")
	}
	if dt.HasRowInput {
		if int(dt.RowInput.Sheet()) >= len(wb.sheets) {
			return fmt.Errorf("engine: data table row input sheet %d does not exist", dt.RowInput.Sheet())
		}
	}
	if dt.HasColInput {
		if int(dt.ColInput.Sheet()) >= len(wb.sheets) {
			return fmt.Errorf("engine: data table column input sheet %d does not exist", dt.ColInput.Sheet())
		}
	}
	if dt.HasRowInput && dt.HasColInput {
		if dt.R1 != dt.Formula.Row()+1 || dt.C1 != dt.Formula.Col()+1 {
			return fmt.Errorf("engine: 2D data table body must start one row and one column after the corner formula")
		}
		if dt.RowInput == dt.ColInput {
			return fmt.Errorf("engine: data table row and column input cells must differ")
		}
	} else if dt.HasRowInput {
		if dt.R1 != dt.Formula.Row() || dt.C1 != dt.Formula.Col()+1 {
			return fmt.Errorf("engine: row-oriented data table body must start one column right of the formula on the same row")
		}
		if dt.Formula.Row() < 1 {
			return fmt.Errorf("engine: row-oriented data table needs a row margin above the body")
		}
	} else {
		if dt.C1 != dt.Formula.Col() || dt.R1 != dt.Formula.Row()+1 {
			return fmt.Errorf("engine: column-oriented data table body must start one row below the formula in the same column")
		}
		if dt.Formula.Col() < 1 {
			return fmt.Errorf("engine: column-oriented data table needs a column margin left of the body")
		}
	}
	if _, ok := wb.formulas[dt.Formula]; !ok {
		return fmt.Errorf("engine: data table corner cell %v does not contain a formula", dt.Formula)
	}
	body := dt.bodyRect()
	if dt.HasRowInput && coordInRect(dt.RowInput, body) {
		return fmt.Errorf("engine: data table row input cell cannot be inside its body")
	}
	if dt.HasColInput && coordInRect(dt.ColInput, body) {
		return fmt.Errorf("engine: data table column input cell cannot be inside its body")
	}
	return nil
}

func (wb *Workbook) setDataTableLocked(dt DataTable) error {
	if err := wb.validateDataTableLocked(dt); err != nil {
		return err
	}
	for r := dt.R1; r <= dt.R2; r++ {
		for c := dt.C1; c <= dt.C2; c++ {
			coord := cell.MakeCoord(dt.Formula.Sheet(), r, c)
			wb.setValueLocked(coord, cell.NewEmpty())
		}
	}
	wb.dataTables[dt.Formula] = dt.clone()
	wb.depIndex = nil // data table margin dependencies are embedded in the index
	wb.markAllDirtyLocked()
	return nil
}

// SetDataTable installs or replaces a 1D/2D what-if data table.
func (wb *Workbook) SetDataTable(dt DataTable) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkCellEditableLocked(dt.Formula); err != nil {
		return err
	}
	if err := wb.validateDataTableLocked(dt); err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	if err := wb.setDataTableLocked(dt); err != nil {
		if pre != nil {
			wb.restoreStateLocked(pre)
		}
		return err
	}
	wb.commitFullEditLocked("SetDataTable", pre)
	return nil
}

// DeleteDataTable removes the data table owned by formula and clears its body.
func (wb *Workbook) DeleteDataTable(formulaCoord cell.Coord) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	dt, ok := wb.dataTables[formulaCoord]
	if !ok {
		return false
	}
	if err := wb.checkCellEditableLocked(formulaCoord); err != nil {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.dataTables, formulaCoord)
	wb.depIndex = nil
	for r := dt.R1; r <= dt.R2; r++ {
		for c := dt.C1; c <= dt.C2; c++ {
			coord := cell.MakeCoord(formulaCoord.Sheet(), r, c)
			wb.setValueLocked(coord, cell.NewEmpty())
		}
	}
	wb.markAllDirtyLocked()
	wb.commitFullEditLocked("DeleteDataTable", pre)
	return true
}

// DataTables returns installed data tables sorted by corner formula coordinate.
func (wb *Workbook) DataTables() []DataTable {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	out := make([]DataTable, 0, len(wb.dataTables))
	for _, dt := range wb.dataTables {
		out = append(out, dt.clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Formula < out[j].Formula })
	return out
}

// parseTableFormula detects a =TABLE(rowInput, colInput) array formula and
// extracts its row/column input cells. omitted arguments are returned as nil.
func parseTableFormula(text string, sheet uint16, sheets formula.SheetResolver) (rowInput, colInput *cell.Coord, isTable bool, err error) {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "=") {
		trimmed = strings.TrimSpace(trimmed[1:])
	}
	if len(trimmed) < 5 || !strings.EqualFold(trimmed[:5], "TABLE") {
		return nil, nil, false, nil
	}
	rest := strings.TrimSpace(trimmed[5:])
	if !strings.HasPrefix(rest, "(") {
		return nil, nil, false, nil
	}
	node, err := formula.ParseWithSheets(text, sheet, sheets)
	if err != nil {
		return nil, nil, true, err
	}
	call, ok := node.(*formula.CallNode)
	if !ok || !strings.EqualFold(call.Name, "TABLE") {
		return nil, nil, false, nil
	}
	if len(call.Args) != 2 {
		return nil, nil, true, fmt.Errorf("engine: TABLE expects two arguments (row input, column input)")
	}
	argCoord := func(n formula.Node) (*cell.Coord, error) {
		switch v := n.(type) {
		case *formula.OmittedNode:
			return nil, nil
		case *formula.RefNode:
			c := v.Coord
			return &c, nil
		default:
			return nil, fmt.Errorf("engine: TABLE arguments must be cell references or omitted")
		}
	}
	rowInput, err = argCoord(call.Args[0])
	if err != nil {
		return nil, nil, true, err
	}
	colInput, err = argCoord(call.Args[1])
	if err != nil {
		return nil, nil, true, err
	}
	if rowInput == nil && colInput == nil {
		return nil, nil, true, fmt.Errorf("engine: TABLE needs a row or column input cell")
	}
	return rowInput, colInput, true, nil
}

// tableEvaluator evaluates formulas against a CellSource overlay where the
// trial input cells are substituted. It recursively evaluates referenced
// formula cells with fresh VMs so nested RunRaw calls never share VM state.
type tableEvaluator struct {
	wb         *Workbook
	ctx        context.Context
	waveNow    time.Time
	overrides  map[cell.Coord]cell.CellValue
	cache      map[cell.Coord]cell.CellValue
	inProgress map[cell.Coord]bool
	err        error
}

func (e *tableEvaluator) SheetID(name string) (uint16, bool) { return e.wb.sheetIDLocked(name) }

func (e *tableEvaluator) SheetCount() int { return len(e.wb.sheets) }

func (e *tableEvaluator) FormulaText(c cell.Coord) (string, bool) {
	if id, ok := e.wb.formulas[c]; ok {
		return e.wb.in.Get(id), true
	}
	if id, ok := e.wb.opaqueFormulas[c]; ok {
		return e.wb.in.Get(id), true
	}
	return "", false
}

func (e *tableEvaluator) ColumnWidth(sheet uint16, col uint32) (float64, bool) {
	w, ok := e.wb.sheetMeta[sheet].ColWidths[col]
	return w, ok
}

func (e *tableEvaluator) CellFormat(c cell.Coord) string {
	return e.wb.formatForStyleLocked(e.wb.effectiveStyleLocked(c))
}

func (e *tableEvaluator) CellInfo(c cell.Coord) formula.CellInfo {
	return e.wb.cellInfoLocked(c)
}

func (e *tableEvaluator) AggregateFormula(c cell.Coord) formula.AggregateSet {
	return e.wb.aggregateFormulaLocked(c)
}

func (e *tableEvaluator) RowHidden(sheet uint16, row uint32) bool {
	return e.wb.sheetMeta[sheet].HiddenRows[row]
}

func (e *tableEvaluator) ColHidden(sheet uint16, col uint32) bool {
	return e.wb.sheetMeta[sheet].HiddenCols[col]
}

func (e *tableEvaluator) SpillRange(c cell.Coord) (formula.RangeRect, bool) {
	if rec, ok := e.wb.spills[c]; ok {
		return rec.rect, true
	}
	if rect, ok := e.wb.arrayRects[c]; ok {
		return rect, true
	}
	return formula.RangeRect{}, false
}

func (e *tableEvaluator) CellAt(c cell.Coord) cell.CellValue {
	v, err := e.evalCell(c)
	if err != nil {
		if e.err == nil {
			e.err = err
		}
		return cell.NewError(cell.ErrValue)
	}
	return v
}

func (e *tableEvaluator) evalCell(c cell.Coord) (cell.CellValue, error) {
	if e.err != nil {
		return cell.CellValue{}, e.err
	}
	if v, ok := e.overrides[c]; ok {
		return v, nil
	}
	if v, ok := e.cache[c]; ok {
		return v, nil
	}
	id, ok := e.wb.formulas[c]
	if !ok {
		return e.wb.cellLocked(c), nil
	}
	if e.inProgress[c] {
		return cell.NewNumber(0), nil
	}
	prog := e.wb.programs[progKey{id: id, sheet: c.Sheet()}]
	if prog == nil {
		return e.wb.cellLocked(c), nil
	}
	e.inProgress[c] = true
	defer delete(e.inProgress, c)
	vm := e.wb.newCalcVMWithSource(e.ctx, e.waveNow, e)
	vm.SetCurrentCell(c)
	raw, err := vm.RunRaw(prog)
	if err != nil {
		return cell.CellValue{}, err
	}
	if e.err != nil {
		return cell.CellValue{}, e.err
	}
	val := vm.Resolve(raw)
	e.cache[c] = val
	return val, nil
}

// computeDataTablesLocked fills every data table body cell by evaluating its
// corner formula with the row/column margin values substituted.
func (wb *Workbook) computeDataTablesLocked(ctx context.Context, waveNow time.Time) error {
	if len(wb.dataTables) == 0 {
		return nil
	}
	keys := make([]cell.Coord, 0, len(wb.dataTables))
	for k := range wb.dataTables {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	for _, formulaCoord := range keys {
		dt := wb.dataTables[formulaCoord]
		if _, ok := wb.formulas[dt.Formula]; !ok {
			for r := dt.R1; r <= dt.R2; r++ {
				for c := dt.C1; c <= dt.C2; c++ {
					wb.setCellValueLocked(cell.MakeCoord(dt.Formula.Sheet(), r, c), cell.NewError(cell.ErrRef))
				}
			}
			continue
		}
		for r := dt.R1; r <= dt.R2; r++ {
			for c := dt.C1; c <= dt.C2; c++ {
				overrides := make(map[cell.Coord]cell.CellValue, 2)
				if dt.HasRowInput {
					margin := cell.MakeCoord(dt.Formula.Sheet(), dt.R1-1, c)
					overrides[dt.RowInput] = wb.cellLocked(margin)
				}
				if dt.HasColInput {
					margin := cell.MakeCoord(dt.Formula.Sheet(), r, dt.C1-1)
					overrides[dt.ColInput] = wb.cellLocked(margin)
				}
				ev := &tableEvaluator{
					wb:         wb,
					ctx:        ctx,
					waveNow:    waveNow,
					overrides:  overrides,
					cache:      make(map[cell.Coord]cell.CellValue),
					inProgress: make(map[cell.Coord]bool),
				}
				val, err := ev.evalCell(dt.Formula)
				if err != nil {
					return err
				}
				if ev.err != nil {
					return ev.err
				}
				wb.setCellValueLocked(cell.MakeCoord(dt.Formula.Sheet(), r, c), val)
			}
		}
	}
	return nil
}
