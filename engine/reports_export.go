package engine

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// MaterializeOptions controls how datasets are written to sheets/CSV.
type MaterializeOptions struct {
	NoHeader bool
}

func (wb *Workbook) stringCellLocked(s string) (cell.CellValue, error) {
	if s == "" {
		return cell.NewString(0), nil
	}
	id, ok := wb.in.TryIntern(s)
	if !ok {
		return cell.CellValue{}, fmt.Errorf("engine: string interner ceiling exceeded")
	}
	return cell.NewString(id), nil
}

func (wb *Workbook) writeDatasetLocked(dst cell.Coord, fields []string, records []PivotRecord, includeHeader bool, undoName string) (CellRange, error) {
	if len(fields) == 0 {
		return CellRange{}, nil
	}
	rows := len(records)
	if includeHeader {
		rows++
	}
	if rows == 0 {
		return CellRange{}, nil
	}
	cols := len(fields)
	r2 := int64(dst.Row()) + int64(rows) - 1
	c2 := int64(dst.Col()) + int64(cols) - 1
	if r2 >= int64(cell.MaxRows) || c2 >= int64(cell.MaxCols) {
		return CellRange{}, fmt.Errorf("engine: materialized range out of bounds")
	}
	if err := wb.checkDestinationGhosts(dst.Sheet(), dst.Row(), dst.Col(), uint32(rows), uint32(cols)); err != nil {
		return CellRange{}, err
	}
	if err := wb.checkRangeEditableLocked(dst.Sheet(), dst.Row(), dst.Col(), uint32(r2), uint32(c2)); err != nil {
		return CellRange{}, err
	}
	var headerCells []cell.CellValue
	if includeHeader {
		headerCells = make([]cell.CellValue, cols)
		for i, f := range fields {
			v, err := wb.stringCellLocked(f)
			if err != nil {
				return CellRange{}, err
			}
			headerCells[i] = v
		}
	}
	pre := wb.captureStateLocked()
	rowIdx := 0
	if includeHeader {
		for i, v := range headerCells {
			wb.setValueLocked(cell.MakeCoord(dst.Sheet(), dst.Row(), dst.Col()+uint32(i)), v)
		}
		rowIdx = 1
	}
	for _, rec := range records {
		r := dst.Row() + uint32(rowIdx)
		for i, field := range fields {
			v, ok := rec[field]
			if !ok {
				v = cell.NewEmpty()
			}
			wb.setValueLocked(cell.MakeCoord(dst.Sheet(), r, dst.Col()+uint32(i)), v)
		}
		rowIdx++
	}
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked(undoName, pre)
	return CellRange{
		R1: dst.Row(), C1: dst.Col(),
		R2: uint32(r2), C2: uint32(c2),
	}, nil
}

func (wb *Workbook) writeMatrixLocked(dst cell.Coord, matrix [][]cell.CellValue, undoName string) (CellRange, error) {
	return wb.writeMatrixWithHookLocked(dst, matrix, undoName, nil)
}

func (wb *Workbook) writeMatrixWithHookLocked(dst cell.Coord, matrix [][]cell.CellValue, undoName string, hook func(CellRange)) (CellRange, error) {
	if len(matrix) == 0 {
		return CellRange{}, nil
	}
	rows := len(matrix)
	cols := 0
	for _, row := range matrix {
		if len(row) > cols {
			cols = len(row)
		}
	}
	if cols == 0 {
		return CellRange{}, nil
	}
	r2 := int64(dst.Row()) + int64(rows) - 1
	c2 := int64(dst.Col()) + int64(cols) - 1
	if r2 >= int64(cell.MaxRows) || c2 >= int64(cell.MaxCols) {
		return CellRange{}, fmt.Errorf("engine: materialized range out of bounds")
	}
	if err := wb.checkDestinationGhosts(dst.Sheet(), dst.Row(), dst.Col(), uint32(rows), uint32(cols)); err != nil {
		return CellRange{}, err
	}
	if err := wb.checkRangeEditableLocked(dst.Sheet(), dst.Row(), dst.Col(), uint32(r2), uint32(c2)); err != nil {
		return CellRange{}, err
	}
	pre := wb.captureStateLocked()
	for r, row := range matrix {
		for c := 0; c < cols; c++ {
			v := cell.NewEmpty()
			if c < len(row) {
				v = row[c]
			}
			wb.setValueLocked(cell.MakeCoord(dst.Sheet(), dst.Row()+uint32(r), dst.Col()+uint32(c)), v)
		}
	}
	rect := CellRange{
		R1: dst.Row(), C1: dst.Col(),
		R2: uint32(r2), C2: uint32(c2),
	}
	if hook != nil {
		hook(rect)
	}
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked(undoName, pre)
	return rect, nil
}

// WriteJoinToSheet writes a saved join or defined table (with header by
// default) starting at dst and returns the written rectangle.
func (wb *Workbook) WriteJoinToSheet(sourceName string, dst cell.Coord, opts MaterializeOptions) (CellRange, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	res, err := wb.relationalCatalogLocked().evaluateSource(sourceName, map[string]bool{})
	if err != nil {
		return CellRange{}, err
	}
	return wb.writeDatasetLocked(dst, res.Fields, res.Records, !opts.NoHeader, "WriteJoinToSheet")
}

// WriteReportToSheet evaluates a saved report and writes its fields/records
// (including any configured total row) starting at dst.
func (wb *Workbook) WriteReportToSheet(reportName string, dst cell.Coord, opts MaterializeOptions) (CellRange, error) {
	_, key, err := normalizeRelationalName("report", reportName)
	if err != nil {
		return CellRange{}, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	spec, ok := wb.reports[key]
	if !ok {
		return CellRange{}, fmt.Errorf("engine: report %q does not exist", reportName)
	}
	res, err := evaluateReportCatalog(wb.relationalCatalogLocked(), spec)
	if err != nil {
		return CellRange{}, err
	}
	return wb.writeDatasetLocked(dst, res.Fields, res.Records, !opts.NoHeader, "WriteReportToSheet")
}

// WriteTableCSV writes a defined table's data rows as CSV.
func (wb *Workbook) WriteTableCSV(tableName string, w io.Writer, opts MaterializeOptions) error {
	_, key, err := normalizeTableName(tableName)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	t, ok := wb.tables[key]
	if !ok {
		return fmt.Errorf("engine: table %q does not exist", tableName)
	}
	records := make([]PivotRecord, 0)
	if start, end, hasData := tableDataBounds(t); hasData {
		for r := start; r <= end; r++ {
			records = append(records, tableRowValuesLocked(t, r, func(c cell.Coord) cell.CellValue { return wb.cellLocked(c) }))
		}
	}
	return wb.writeDatasetCSVLocked(w, t.Columns, records, !opts.NoHeader)
}

func (wb *Workbook) cellTextLocked(v cell.CellValue) string {
	switch v.Type {
	case cell.TypeNumber:
		return cell.FormatGeneral(v.Num)
	case cell.TypeBool:
		if v.Bool {
			return "TRUE"
		}
		return "FALSE"
	case cell.TypeString:
		return wb.in.Get(v.Handle)
	case cell.TypeError:
		return v.Err.Literal()
	default:
		return ""
	}
}

func (wb *Workbook) writeDatasetCSVLocked(w io.Writer, fields []string, records []PivotRecord, includeHeader bool) error {
	cw := csv.NewWriter(w)
	if includeHeader {
		if err := cw.Write(fields); err != nil {
			return err
		}
	}
	for _, rec := range records {
		row := make([]string, len(fields))
		for i, f := range fields {
			v, ok := rec[f]
			if !ok {
				row[i] = ""
			} else {
				row[i] = wb.cellTextLocked(v)
			}
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func (wb *Workbook) writeDatasetJSONLocked(w io.Writer, fields []string, records []PivotRecord) error {
	type payload struct {
		Fields []string         `json:"fields"`
		Rows   []map[string]any `json:"rows"`
	}
	out := payload{Fields: append([]string(nil), fields...), Rows: make([]map[string]any, 0, len(records))}
	for _, rec := range records {
		row := make(map[string]any, len(fields))
		for _, f := range fields {
			v, ok := rec[f]
			if !ok {
				row[f] = nil
				continue
			}
			switch v.Type {
			case cell.TypeNumber:
				row[f] = v.Num
			case cell.TypeBool:
				row[f] = v.Bool
			case cell.TypeString:
				row[f] = wb.in.Get(v.Handle)
			case cell.TypeError:
				row[f] = v.Err.Literal()
			default:
				row[f] = nil
			}
		}
		out.Rows = append(out.Rows, row)
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}

// WriteJoinCSV writes a saved join or defined table as CSV.
func (wb *Workbook) WriteJoinCSV(sourceName string, w io.Writer, opts MaterializeOptions) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	res, err := wb.relationalCatalogLocked().evaluateSource(sourceName, map[string]bool{})
	if err != nil {
		return err
	}
	return wb.writeDatasetCSVLocked(w, res.Fields, res.Records, !opts.NoHeader)
}

// WriteReportCSV evaluates a saved report and writes it as CSV.
func (wb *Workbook) WriteReportCSV(reportName string, w io.Writer, opts MaterializeOptions) error {
	_, key, err := normalizeRelationalName("report", reportName)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	spec, ok := wb.reports[key]
	if !ok {
		return fmt.Errorf("engine: report %q does not exist", reportName)
	}
	res, err := evaluateReportCatalog(wb.relationalCatalogLocked(), spec)
	if err != nil {
		return err
	}
	return wb.writeDatasetCSVLocked(w, res.Fields, res.Records, !opts.NoHeader)
}

// WriteJoinJSON writes a saved join or defined table as a JSON object with
// fields and rows.
func (wb *Workbook) WriteJoinJSON(sourceName string, w io.Writer) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	res, err := wb.relationalCatalogLocked().evaluateSource(sourceName, map[string]bool{})
	if err != nil {
		return err
	}
	return wb.writeDatasetJSONLocked(w, res.Fields, res.Records)
}

// WriteReportJSON evaluates a saved report and writes it as a JSON object with
// fields and rows.
func (wb *Workbook) WriteReportJSON(reportName string, w io.Writer) error {
	_, key, err := normalizeRelationalName("report", reportName)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	spec, ok := wb.reports[key]
	if !ok {
		return fmt.Errorf("engine: report %q does not exist", reportName)
	}
	res, err := evaluateReportCatalog(wb.relationalCatalogLocked(), spec)
	if err != nil {
		return err
	}
	return wb.writeDatasetJSONLocked(w, res.Fields, res.Records)
}

// WriteTableJSON writes a defined table's data rows as a JSON object with
// fields and rows.
func (wb *Workbook) WriteTableJSON(tableName string, w io.Writer) error {
	_, key, err := normalizeTableName(tableName)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	t, ok := wb.tables[key]
	if !ok {
		return fmt.Errorf("engine: table %q does not exist", tableName)
	}
	records := make([]PivotRecord, 0)
	if start, end, hasData := tableDataBounds(t); hasData {
		for r := start; r <= end; r++ {
			records = append(records, tableRowValuesLocked(t, r, func(c cell.Coord) cell.CellValue { return wb.cellLocked(c) }))
		}
	}
	return wb.writeDatasetJSONLocked(w, t.Columns, records)
}

// WriteRangeCSV writes a sheet rectangle as CSV using General/formatted scalar
// text.
func (wb *Workbook) WriteRangeCSV(sheet uint16, r1, c1, r2, c2 uint32, w io.Writer) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	r1, c1, r2, c2, err := normalizeRect(r1, c1, r2, c2)
	if err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	for r := r1; r <= r2; r++ {
		row := make([]string, 0, c2-c1+1)
		for c := c1; c <= c2; c++ {
			row = append(row, wb.cellTextLocked(wb.cellLocked(cell.MakeCoord(sheet, r, c))))
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// MaterializePivot writes a computed pivot grid to a sheet. Single-data-field
// pivots write a header row (unless NoHeader is set) plus row/column labels and
// values; multiple data fields are emitted as stacked blocks with a title row.
func (wb *Workbook) MaterializePivot(pivotName string, dst cell.Coord, opts MaterializeOptions) (CellRange, error) {
	key := strings.ToLower(strings.TrimSpace(pivotName))
	wb.mu.Lock()
	defer wb.mu.Unlock()
	p, ok := wb.pivots[key]
	if !ok {
		return CellRange{}, fmt.Errorf("engine: pivot table %q does not exist", pivotName)
	}
	if err := wb.checkSheetPermissionLocked(p.Sheet, permPivotTables); err != nil {
		return CellRange{}, err
	}
	_, matrix, _, err := wb.preparePivotRenderLocked(p, opts)
	if err != nil {
		return CellRange{}, err
	}
	return wb.writeMatrixLocked(dst, matrix, "MaterializePivot")
}

type pivotDataBlockLayout struct {
	dataFieldIndex int
	dataStartRow   int
	rows           int
	cols           int
}

func (wb *Workbook) buildPivotMatrixLocked(grid PivotResult, opts MaterializeOptions) ([][]cell.CellValue, []pivotDataBlockLayout, error) {
	matrix := make([][]cell.CellValue, 0)
	blocks := make([]pivotDataBlockLayout, 0, len(grid.DataFields))
	for di, df := range grid.DataFields {
		block := pivotDataBlockLayout{
			dataFieldIndex: di,
			rows:           len(grid.RowKeys),
			cols:           len(grid.ColKeys),
		}
		if len(grid.DataFields) > 1 {
			title, err := wb.stringCellLocked(df.Name)
			if err != nil {
				return nil, nil, err
			}
			matrix = append(matrix, []cell.CellValue{title})
		}
		if !opts.NoHeader {
			header := make([]cell.CellValue, 1+len(grid.ColKeys))
			header[0] = cell.NewEmpty()
			for ci, ck := range grid.ColKeys {
				label, err := wb.stringCellLocked(strings.Join(ck, " | "))
				if err != nil {
					return nil, nil, err
				}
				header[1+ci] = label
			}
			matrix = append(matrix, header)
		}
		block.dataStartRow = len(matrix)
		for ri, rk := range grid.RowKeys {
			label, err := wb.stringCellLocked(strings.Join(rk, " | "))
			if err != nil {
				return nil, nil, err
			}
			row := make([]cell.CellValue, 1+len(grid.ColKeys))
			row[0] = label
			for ci := range grid.ColKeys {
				v := cell.NewEmpty()
				if di < len(grid.Values) && ri < len(grid.Values[di]) && ci < len(grid.Values[di][ri]) {
					v = grid.Values[di][ri][ci]
				}
				row[1+ci] = v
			}
			matrix = append(matrix, row)
		}
		blocks = append(blocks, block)
	}
	return matrix, blocks, nil
}

func (wb *Workbook) preparePivotRenderLocked(p PivotTable, opts MaterializeOptions) (PivotResult, [][]cell.CellValue, []pivotDataBlockLayout, error) {
	grid := buildPivotGrid(p, wb.in.Get)
	matrix, blocks, err := wb.buildPivotMatrixLocked(grid, opts)
	if err != nil {
		return PivotResult{}, nil, nil, err
	}
	return grid, matrix, blocks, nil
}

func pivotOutputRange(p PivotTable, matrix [][]cell.CellValue) (CellRange, error) {
	rows := len(matrix)
	if rows == 0 {
		return CellRange{}, nil
	}
	cols := 0
	for _, row := range matrix {
		if len(row) > cols {
			cols = len(row)
		}
	}
	if cols == 0 {
		return CellRange{}, nil
	}
	r2 := int64(p.R1) + int64(rows) - 1
	c2 := int64(p.C1) + int64(cols) - 1
	if r2 >= int64(cell.MaxRows) || c2 >= int64(cell.MaxCols) {
		return CellRange{}, fmt.Errorf("engine: rendered pivot table %q range out of bounds", p.Name)
	}
	return CellRange{R1: p.R1, C1: p.C1, R2: uint32(r2), C2: uint32(c2)}, nil
}

func (wb *Workbook) renderPivotOutputLocked(key string, p PivotTable, matrix [][]cell.CellValue, undoName string, afterWrite func()) (CellRange, error) {
	if len(matrix) == 0 {
		return CellRange{}, nil
	}
	newRect, err := pivotOutputRange(p, matrix)
	if err != nil {
		return CellRange{}, err
	}
	oldRows := int64(p.R2-p.R1) + 1
	oldCols := int64(p.C2-p.C1) + 1
	newRows := int64(newRect.R2-newRect.R1) + 1
	newCols := int64(newRect.C2-newRect.C1) + 1
	rows, cols := oldRows, oldCols
	if newRows > rows {
		rows = newRows
	}
	if newCols > cols {
		cols = newCols
	}
	writeMat := make([][]cell.CellValue, rows)
	empty := cell.NewEmpty()
	for r := 0; r < int(rows); r++ {
		row := make([]cell.CellValue, cols)
		for c := range row {
			row[c] = empty
		}
		if r < len(matrix) {
			copy(row, matrix[r])
		}
		writeMat[r] = row
	}
	dst := cell.MakeCoord(p.Sheet, p.R1, p.C1)
	_, err = wb.writeMatrixWithHookLocked(dst, writeMat, undoName, func(CellRange) {
		updated := p.clone()
		updated.R1, updated.C1 = newRect.R1, newRect.C1
		updated.R2, updated.C2 = newRect.R2, newRect.C2
		wb.pivots[key] = updated
		if afterWrite != nil {
			afterWrite()
		}
	})
	if err != nil {
		return CellRange{}, err
	}
	return newRect, nil
}

func pivotChartSheetRef(name string) string {
	needsQuote := name == ""
	for i := 0; i < len(name); i++ {
		c := name[i]
		ok := c == '_' || c == '.' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
		if !ok {
			needsQuote = true
			break
		}
	}
	if name != "" && name[0] >= '0' && name[0] <= '9' {
		needsQuote = true
	}
	if needsQuote {
		return "'" + strings.ReplaceAll(name, "'", "''") + "'"
	}
	return name
}

func pivotChartRangeRef(sheetName string, r1, c1, r2, c2 uint32) string {
	ref := func(r, c uint32) string {
		return cell.ColumnName(c) + strconv.FormatUint(uint64(r)+1, 10)
	}
	return pivotChartSheetRef(sheetName) + "!" + ref(r1, c1) + ":" + ref(r2, c2)
}

// RenderPivot writes a pivot table's computed output cells into its modeled
// rectangle (R1..C2), clears stale cells from the previous modeled rectangle,
// and updates the model rectangle to the rendered output range. The write is
// one undoable edit respecting protection and spill-ghost checks.
func (wb *Workbook) RenderPivot(name string, opts MaterializeOptions) (CellRange, error) {
	_, key, err := normalizePivotName(name)
	if err != nil {
		return CellRange{}, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	p, ok := wb.pivots[key]
	if !ok {
		return CellRange{}, fmt.Errorf("engine: pivot table %q does not exist", name)
	}
	if err := wb.checkSheetPermissionLocked(p.Sheet, permPivotTables); err != nil {
		return CellRange{}, err
	}
	_, matrix, _, err := wb.preparePivotRenderLocked(p, opts)
	if err != nil {
		return CellRange{}, err
	}
	return wb.renderPivotOutputLocked(key, p, matrix, "RenderPivot", nil)
}

// CreatePivotChart renders a pivot table's output cells into its modeled
// rectangle and registers an authored chart from the rendered grid. chart
// supplies the chart name, target sheet/anchor rectangle, type, title, legend,
// and formatting; Categories/Series are generated from the rendered pivot
// output (all value fields and column keys become series). A missing chart
// name defaults to "<pivot> Chart", and a zero anchor defaults to a rectangle
// below the rendered pivot. Rendering and chart registration are one undoable
// edit; the returned Chart is the normalized registered model.
func (wb *Workbook) CreatePivotChart(pivotName string, chart Chart) (Chart, error) {
	_, key, err := normalizePivotName(pivotName)
	if err != nil {
		return Chart{}, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	p, ok := wb.pivots[key]
	if !ok {
		return Chart{}, fmt.Errorf("engine: pivot table %q does not exist", pivotName)
	}
	if err := wb.checkSheetPermissionLocked(p.Sheet, permPivotTables); err != nil {
		return Chart{}, err
	}
	grid, matrix, blocks, err := wb.preparePivotRenderLocked(p, MaterializeOptions{})
	if err != nil {
		return Chart{}, err
	}
	if len(matrix) == 0 || len(grid.DataFields) == 0 {
		return Chart{}, fmt.Errorf("engine: pivot table %q has no rendered output to chart", p.Name)
	}
	if len(grid.RowKeys) == 0 || len(grid.ColKeys) == 0 {
		return Chart{}, fmt.Errorf("engine: pivot table %q has no rendered rows or columns to chart", p.Name)
	}
	outRect, err := pivotOutputRange(p, matrix)
	if err != nil {
		return Chart{}, err
	}
	if strings.TrimSpace(chart.Name) == "" {
		chart.Name = p.Name + " Chart"
	}
	if int(chart.Sheet) >= len(wb.sheets) {
		return Chart{}, fmt.Errorf("engine: chart %q sheet %d does not exist", chart.Name, chart.Sheet)
	}
	if chart.R1 == 0 && chart.C1 == 0 && chart.R2 == 0 && chart.C2 == 0 {
		r1 := int64(outRect.R2) + 2
		if r1+14 >= int64(cell.MaxRows) {
			return Chart{}, fmt.Errorf("engine: no space below pivot table %q for a default chart anchor", p.Name)
		}
		c1 := outRect.C1
		c2 := c1 + 7
		if c2 >= cell.MaxCols {
			c2 = cell.MaxCols - 1
		}
		chart.R1, chart.C1 = uint32(r1), c1
		chart.R2, chart.C2 = uint32(r1+14), c2
	}
	sheetName := wb.sheets[p.Sheet].Name
	catR1 := outRect.R1 + uint32(blocks[0].dataStartRow)
	catR2 := catR1 + uint32(len(grid.RowKeys)) - 1
	chart.Categories = pivotChartRangeRef(sheetName, catR1, outRect.C1, catR2, outRect.C1)
	chart.Series = make([]ChartSeries, 0, len(blocks)*len(grid.ColKeys))
	for _, block := range blocks {
		df := grid.DataFields[block.dataFieldIndex]
		baseName := strings.TrimSpace(df.Name)
		if baseName == "" {
			baseName = strings.TrimSpace(df.Field)
		}
		for ci, ck := range grid.ColKeys {
			label := baseName
			if joined := strings.TrimSpace(strings.Join(ck, " | ")); joined != "" {
				if label == "" {
					label = joined
				} else {
					label = label + " - " + joined
				}
			}
			col := outRect.C1 + 1 + uint32(ci)
			r1 := outRect.R1 + uint32(block.dataStartRow)
			r2 := r1 + uint32(block.rows) - 1
			chart.Series = append(chart.Series, ChartSeries{
				Name:        label,
				NameLiteral: true,
				Values:      pivotChartRangeRef(sheetName, r1, col, r2, col),
			})
		}
	}
	normalized, chartKey, err := normalizeChart(chart)
	if err != nil {
		return Chart{}, err
	}
	_, err = wb.renderPivotOutputLocked(key, p, matrix, "CreatePivotChart", func() {
		if wb.charts == nil {
			wb.charts = make(map[string]Chart)
		}
		wb.charts[chartKey] = normalized.clone()
	})
	if err != nil {
		return Chart{}, err
	}
	return normalized.clone(), nil
}
