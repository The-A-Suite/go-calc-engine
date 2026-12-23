package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// PivotSource identifies the worksheet rectangle or saved join/table that
// feeds a pivot cache. When Join is non-empty it takes precedence over the
// rectangle fields. For rectangle sources, HasHeader controls whether the
// first source row supplies field names. Name holds a worksheetSource name
// (a defined name or table name) when the imported cache was not anchored to
// an explicit sheet rectangle.
type PivotSource struct {
	Sheet     uint16
	R1, C1    uint32
	R2, C2    uint32
	HasHeader bool
	Join      string
	Name      string
}

// PivotCalculatedField is a per-record formula evaluated over source field
// names during RefreshPivot. The result is stored as an additional field and
// can be used by PivotDataField.
type PivotCalculatedField struct {
	Name    string
	Formula string
}

// PivotResult is a computed pivot grid. Values is indexed by
// [dataFieldIndex][rowKeyIndex][colKeyIndex].
type PivotResult struct {
	Name       string
	RowFields  []string
	ColFields  []string
	DataFields []PivotDataField
	RowKeys    [][]string
	ColKeys    [][]string
	Values     [][][]cell.CellValue
}

type emptyCellSource struct{}

func (emptyCellSource) CellAt(cell.Coord) cell.CellValue { return cell.NewEmpty() }

type pivotConstNameResolver struct {
	rec     PivotRecord
	resolve cell.StringResolver
}

func (r pivotConstNameResolver) ResolveName(_ uint16, name string) (formula.NameBinding, bool) {
	v, ok := lookupPivotField(r.rec, name)
	if !ok {
		return formula.NameBinding{}, false
	}
	return formula.NameBinding{
		Key:  strings.ToUpper(strings.TrimSpace(name)),
		Prog: pivotConstProgram(v, r.resolve),
	}, true
}

func pivotConstProgram(v cell.CellValue, resolve cell.StringResolver) *formula.Program {
	c := formula.Const{}
	switch v.Type {
	case cell.TypeNumber:
		c.Type = cell.TypeNumber
		c.Num = v.Num
	case cell.TypeBool:
		c.Type = cell.TypeBool
		c.Bool = v.Bool
	case cell.TypeString:
		c.Type = cell.TypeString
		c.Str = resolve(v.Handle)
	case cell.TypeError:
		c.Type = cell.TypeError
		c.Err = v.Err
	default:
		c.Type = cell.TypeEmpty
	}
	return &formula.Program{
		Code:   []formula.Instruction{{Op: formula.OpPushConst, A: 0}, {Op: formula.OpHalt}},
		Consts: []formula.Const{c},
	}
}

func pivotHeaderName(v cell.CellValue, idx int, resolve cell.StringResolver) string {
	switch v.Type {
	case cell.TypeString:
		if s := strings.TrimSpace(resolve(v.Handle)); s != "" {
			return s
		}
	case cell.TypeNumber:
		s := cell.FormatGeneral(v.Num)
		if s != "" {
			return s
		}
	case cell.TypeBool:
		if v.Bool {
			return "TRUE"
		}
		return "FALSE"
	}
	return fmt.Sprintf("Column%d", idx+1)
}

func (wb *Workbook) refreshPivotLocked(p PivotTable) (PivotTable, error) {
	if p.Source == nil {
		return p, fmt.Errorf("engine: pivot table %q has no source range", p.Name)
	}
	src := *p.Source
	src.Join = strings.TrimSpace(src.Join)
	if src.Join == "" && strings.TrimSpace(src.Name) != "" {
		return p, fmt.Errorf("engine: pivot table %q source uses named range %q", p.Name, strings.TrimSpace(src.Name))
	}
	var fields []string
	seen := make(map[string]bool)
	records := make([]PivotRecord, 0)
	evalSheet := src.Sheet
	currentCoord := cell.MakeCoord(src.Sheet, 0, 0)
	if src.Join != "" {
		joined, err := wb.relationalCatalogLocked().evaluateSource(src.Join, map[string]bool{})
		if err != nil {
			return p, fmt.Errorf("engine: pivot table %q source: %w", p.Name, err)
		}
		fields = append([]string(nil), joined.Fields...)
		for _, name := range fields {
			key := strings.ToLower(name)
			if seen[key] {
				return p, fmt.Errorf("engine: pivot table %q source has duplicate field %q", p.Name, name)
			}
			seen[key] = true
		}
		for _, rec := range joined.Records {
			hasValue := false
			for _, f := range fields {
				if v, ok := rec[f]; ok && v.Type != cell.TypeEmpty {
					hasValue = true
					break
				}
			}
			if hasValue {
				records = append(records, rec)
			}
		}
		evalSheet = p.Sheet
		if int(evalSheet) >= len(wb.sheets) {
			evalSheet = 0
		}
		currentCoord = cell.MakeCoord(evalSheet, 0, 0)
	} else {
		if int(src.Sheet) >= len(wb.sheets) {
			return p, fmt.Errorf("engine: pivot table %q source sheet %d does not exist", p.Name, src.Sheet)
		}
		if src.R1 > src.R2 {
			src.R1, src.R2 = src.R2, src.R1
		}
		if src.C1 > src.C2 {
			src.C1, src.C2 = src.C2, src.C1
		}
		if src.R2 >= cell.MaxRows || src.C2 >= cell.MaxCols {
			return p, fmt.Errorf("engine: pivot table %q source range out of bounds", p.Name)
		}
		width := int(src.C2-src.C1) + 1
		fields = make([]string, width)
		seen = make(map[string]bool, width)
		if src.HasHeader {
			for i := 0; i < width; i++ {
				name := pivotHeaderName(liveSource{wb: wb}.CellAt(cell.MakeCoord(src.Sheet, src.R1, src.C1+uint32(i))), i, wb.in.Get)
				key := strings.ToLower(name)
				if seen[key] {
					return p, fmt.Errorf("engine: pivot table %q source has duplicate field %q", p.Name, name)
				}
				seen[key] = true
				fields[i] = name
			}
		} else {
			for i := 0; i < width; i++ {
				name := fmt.Sprintf("Column%d", i+1)
				seen[strings.ToLower(name)] = true
				fields[i] = name
			}
		}
		dataStart := src.R1
		if src.HasHeader {
			dataStart++
		}
		for row := dataStart; row <= src.R2; row++ {
			rec := make(PivotRecord, width)
			hasValue := false
			for i, field := range fields {
				v := liveSource{wb: wb}.CellAt(cell.MakeCoord(src.Sheet, row, src.C1+uint32(i)))
				if v.Type != cell.TypeEmpty {
					hasValue = true
				}
				rec[field] = v
			}
			if hasValue {
				records = append(records, rec)
			}
		}
		currentCoord = cell.MakeCoord(src.Sheet, dataStart, src.C1)
	}
	for _, cf := range p.CalculatedFields {
		name := strings.TrimSpace(cf.Name)
		if name == "" {
			return p, fmt.Errorf("engine: pivot table %q calculated field requires a name", p.Name)
		}
		if strings.TrimSpace(cf.Formula) == "" {
			return p, fmt.Errorf("engine: pivot table %q calculated field %q requires a formula", p.Name, name)
		}
		lower := strings.ToLower(name)
		if seen[lower] {
			return p, fmt.Errorf("engine: pivot table %q calculated field %q collides with another field", p.Name, name)
		}
		seen[lower] = true
		text := strings.TrimSpace(cf.Formula)
		if !strings.HasPrefix(text, "=") {
			text = "=" + text
		}
		node, err := formula.ParseWithSheets(text, evalSheet, wb.sheetResolverLocked())
		if err != nil {
			return p, fmt.Errorf("engine: pivot calculated field %q: %w", name, err)
		}
		prog, err := formula.CompileWithNames(node, func(n string) bool {
			key := strings.ToLower(strings.TrimSpace(n))
			return seen[key] && !strings.EqualFold(key, lower)
		})
		if err != nil {
			return p, fmt.Errorf("engine: pivot calculated field %q: %w", name, err)
		}
		for ri := range records {
			vm := formula.NewVM(wb.in, emptyCellSource{})
			vm.SetInputLocale(wb.inputLocale)
			vm.SetDateSystem(wb.dateSystemLocked())
			vm.SetClock(wb.clock)
			vm.SetCurrentCell(currentCoord)
			vm.SetNames(pivotConstNameResolver{rec: records[ri], resolve: wb.in.Get})
			raw, runErr := vm.RunRaw(prog)
			if runErr != nil || raw.Val.Type == cell.TypeLambda {
				records[ri][name] = cell.NewError(cell.ErrValue)
				continue
			}
			records[ri][name] = vm.Resolve(raw)
		}
		fields = append(fields, name)
	}
	fieldSet := make(map[string]bool, len(fields))
	for _, f := range fields {
		fieldSet[strings.ToLower(f)] = true
	}
	for i, df := range p.DataFields {
		fieldName := strings.TrimSpace(df.Field)
		if fieldName == "" {
			fieldName = strings.TrimSpace(df.Name)
		}
		if !fieldSet[strings.ToLower(fieldName)] {
			return p, fmt.Errorf("engine: pivot table %q data field %d references unknown field %q", p.Name, i+1, fieldName)
		}
		if strings.TrimSpace(df.Name) == "" {
			p.DataFields[i].Name = fieldName
		}
		if strings.TrimSpace(df.Aggregation) == "" {
			p.DataFields[i].Aggregation = "sum"
		}
	}
	out := p.clone()
	out.Fields = append([]string(nil), fields...)
	out.Records = records
	out.Source = &src
	return out, nil
}

// RefreshPivot rebuilds a pivot table's cached records from its Source range
// (and evaluates its CalculatedFields).
func (wb *Workbook) RefreshPivot(name string) (PivotTable, error) {
	_, key, err := normalizePivotName(name)
	if err != nil {
		return PivotTable{}, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	p, ok := wb.pivots[key]
	if !ok {
		return PivotTable{}, fmt.Errorf("engine: pivot table %q does not exist", name)
	}
	if err := wb.checkSheetPermissionLocked(p.Sheet, permPivotTables); err != nil {
		return PivotTable{}, err
	}
	refreshed, err := wb.refreshPivotLocked(p)
	if err != nil {
		return PivotTable{}, err
	}
	pre := wb.beginFullEditLocked()
	wb.pivots[key] = refreshed
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("RefreshPivot", pre)
	return refreshed.clone(), nil
}

// RefreshPivots refreshes every pivot table that has a Source range and
// returns the number refreshed. Any error leaves the workbook unchanged.
func (wb *Workbook) RefreshPivots() (int, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	keys := make([]string, 0, len(wb.pivots))
	for k, p := range wb.pivots {
		if p.Source != nil {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return 0, nil
	}
	sort.Strings(keys)
	refreshed := make(map[string]PivotTable, len(keys))
	for _, k := range keys {
		p, err := wb.refreshPivotLocked(wb.pivots[k])
		if err != nil {
			return 0, err
		}
		refreshed[k] = p
	}
	pre := wb.beginFullEditLocked()
	for k, p := range refreshed {
		wb.pivots[k] = p
	}
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("RefreshPivots", pre)
	return len(refreshed), nil
}

func pivotKeyTuple(rec PivotRecord, fields []string, resolve cell.StringResolver) ([]string, string) {
	if len(fields) == 0 {
		return []string{}, ""
	}
	vals := make([]string, len(fields))
	for i, f := range fields {
		v, ok := lookupPivotField(rec, f)
		if !ok {
			v = cell.NewEmpty()
		}
		s, ec := cell.ToString(v, resolve)
		if ec != cell.ErrNone {
			s = ""
		}
		vals[i] = s
	}
	return vals, strings.Join(vals, "\x1f")
}

func sortPivotKeyTuples(keys [][]string) {
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		n := len(a)
		if len(b) < n {
			n = len(b)
		}
		for k := 0; k < n; k++ {
			al, bl := strings.ToLower(a[k]), strings.ToLower(b[k])
			if al != bl {
				return al < bl
			}
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return len(a) < len(b)
	})
}

// PivotGrid computes a deterministic pivot grid from a pivot's cached records.
func (wb *Workbook) PivotGrid(name string) (PivotResult, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	wb.mu.Lock()
	defer wb.mu.Unlock()
	p, ok := wb.pivots[key]
	if !ok {
		return PivotResult{}, fmt.Errorf("engine: pivot table %q does not exist", name)
	}
	return buildPivotGrid(p, wb.in.Get), nil
}

// PivotGrid computes a deterministic pivot grid from a snapshot pivot model.
func (s *Snapshot) PivotGrid(name string) (PivotResult, error) {
	p, ok := s.PivotTable(name)
	if !ok {
		return PivotResult{}, fmt.Errorf("engine: pivot table %q does not exist", name)
	}
	return buildPivotGrid(p, s.In.Get), nil
}

func buildPivotGrid(p PivotTable, resolve cell.StringResolver) PivotResult {
	res := PivotResult{
		Name:       p.Name,
		RowFields:  append([]string(nil), p.RowFields...),
		ColFields:  append([]string(nil), p.ColFields...),
		DataFields: append([]PivotDataField(nil), p.DataFields...),
	}
	rowMap := make(map[string][]string)
	colMap := make(map[string][]string)
	// First pass: collect unique row/column key tuples.
	rowKeys := make([][]string, 0)
	colKeys := make([][]string, 0)
	for _, rec := range p.Records {
		rk, rs := pivotKeyTuple(rec, p.RowFields, resolve)
		if _, ok := rowMap[rs]; !ok {
			rowMap[rs] = rk
			rowKeys = append(rowKeys, rk)
		}
		ck, cs := pivotKeyTuple(rec, p.ColFields, resolve)
		if _, ok := colMap[cs]; !ok {
			colMap[cs] = ck
			colKeys = append(colKeys, ck)
		}
	}
	if len(p.RowFields) == 0 && len(rowKeys) == 0 {
		rowKeys = append(rowKeys, []string{})
		rowMap[""] = []string{}
	}
	if len(p.ColFields) == 0 && len(colKeys) == 0 {
		colKeys = append(colKeys, []string{})
		colMap[""] = []string{}
	}
	sortPivotKeyTuples(rowKeys)
	sortPivotKeyTuples(colKeys)
	rowIdx := make(map[string]int, len(rowKeys))
	for i, rk := range rowKeys {
		rowIdx[strings.Join(rk, "\x1f")] = i
	}
	colIdx := make(map[string]int, len(colKeys))
	for i, ck := range colKeys {
		colIdx[strings.Join(ck, "\x1f")] = i
	}
	nRows, nCols := len(rowKeys), len(colKeys)
	buckets := make([][][][]cell.CellValue, len(p.DataFields))
	values := make([][][]cell.CellValue, len(p.DataFields))
	for di := range p.DataFields {
		buckets[di] = make([][][]cell.CellValue, nRows)
		for r := 0; r < nRows; r++ {
			buckets[di][r] = make([][]cell.CellValue, nCols)
		}
		values[di] = make([][]cell.CellValue, nRows)
		for r := 0; r < nRows; r++ {
			values[di][r] = make([]cell.CellValue, nCols)
		}
	}
	for _, rec := range p.Records {
		_, rs := pivotKeyTuple(rec, p.RowFields, resolve)
		_, cs := pivotKeyTuple(rec, p.ColFields, resolve)
		ri, rok := rowIdx[rs]
		ci, cok := colIdx[cs]
		if !rok || !cok {
			continue
		}
		for di, df := range p.DataFields {
			field := df.Field
			if strings.TrimSpace(field) == "" {
				field = df.Name
			}
			if v, ok := lookupPivotField(rec, field); ok {
				buckets[di][ri][ci] = append(buckets[di][ri][ci], v)
			}
		}
	}
	for di, df := range p.DataFields {
		for r := 0; r < nRows; r++ {
			for c := 0; c < nCols; c++ {
				vals := buckets[di][r][c]
				if len(vals) == 0 {
					values[di][r][c] = cell.NewEmpty()
					continue
				}
				values[di][r][c] = aggregatePivotValues(df.Aggregation, vals, resolve)
			}
		}
	}
	res.RowKeys = rowKeys
	res.ColKeys = colKeys
	res.Values = values
	return res
}

func equalKeySlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func drillPivotRecords(p PivotTable, rowKeys, colKeys []string, resolve cell.StringResolver) JoinResult {
	matched := make([]PivotRecord, 0)
	for _, rec := range p.Records {
		rk, _ := pivotKeyTuple(rec, p.RowFields, resolve)
		ck, _ := pivotKeyTuple(rec, p.ColFields, resolve)
		if equalKeySlice(rk, rowKeys) && equalKeySlice(ck, colKeys) {
			matched = append(matched, rec)
		}
	}
	return JoinResult{
		Name:    p.Name,
		Fields:  append([]string(nil), p.Fields...),
		Records: matched,
	}
}

// DrillPivot returns the cached records matching a pivot row-key/column-key
// tuple (for example one RowKeys/ColKeys element from PivotGrid).
func (wb *Workbook) DrillPivot(name string, rowKeys, colKeys []string) (JoinResult, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	wb.mu.Lock()
	defer wb.mu.Unlock()
	p, ok := wb.pivots[key]
	if !ok {
		return JoinResult{}, fmt.Errorf("engine: pivot table %q does not exist", name)
	}
	return drillPivotRecords(p, rowKeys, colKeys, wb.in.Get), nil
}

// DrillPivot drills into a pivot table on a snapshot.
func (s *Snapshot) DrillPivot(name string, rowKeys, colKeys []string) (JoinResult, error) {
	p, ok := s.PivotTable(name)
	if !ok {
		return JoinResult{}, fmt.Errorf("engine: pivot table %q does not exist", name)
	}
	return drillPivotRecords(p, rowKeys, colKeys, s.In.Get), nil
}
