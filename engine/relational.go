package engine

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// DefaultMaxJoinRows is the default maximum number of output rows a single
// join evaluation may produce (Excel's worksheet row limit).
const DefaultMaxJoinRows = 1 << 20

// ErrJoinRowLimit is wrapped by errors returned when a join evaluation would
// exceed the configured output row cap.
var ErrJoinRowLimit = errors.New("engine: join row limit exceeded")

func normalizeRelationalName(kind, name string) (display, key string, err error) {
	display = strings.TrimSpace(name)
	if display == "" {
		return "", "", fmt.Errorf("engine: %s name must not be empty", kind)
	}
	return display, strings.ToLower(display), nil
}

// relationalCatalog abstracts workbook/snapshot access for table reads, join
// evaluation, relationship lookups, and reports.
type relationalCatalog struct {
	tableByName   func(string) (Table, bool)
	joinByName    func(string) (JoinSpec, bool)
	relationships map[string]Relationship
	cellAt        func(cell.Coord) cell.CellValue
	resolve       func(uint32) string
	intern        func(string) (uint32, bool)
	maxJoinRows   int
}

func (c *relationalCatalog) joinRowLimit() int {
	if c.maxJoinRows > 0 {
		return c.maxJoinRows
	}
	return DefaultMaxJoinRows
}

func (wb *Workbook) joinRowLimitLocked() int {
	if wb.maxJoinRows > 0 {
		return wb.maxJoinRows
	}
	return DefaultMaxJoinRows
}

func (wb *Workbook) relationalCatalogLocked() *relationalCatalog {
	return &relationalCatalog{
		tableByName: func(name string) (Table, bool) { return wb.tableLocked(name) },
		joinByName: func(name string) (JoinSpec, bool) {
			_, key, err := normalizeRelationalName("join", name)
			if err != nil {
				return JoinSpec{}, false
			}
			js, ok := wb.joins[key]
			if !ok {
				return JoinSpec{}, false
			}
			return js.clone(), true
		},
		relationships: wb.relationships,
		cellAt:        func(c cell.Coord) cell.CellValue { return liveSource{wb: wb}.CellAt(c) },
		resolve:       wb.in.Get,
		intern:        wb.in.TryIntern,
		maxJoinRows:   wb.joinRowLimitLocked(),
	}
}

func (s *Snapshot) relationalCatalog() *relationalCatalog {
	rels := make(map[string]Relationship, len(s.Relationships))
	for _, rel := range s.Relationships {
		rels[strings.ToLower(rel.Name)] = rel.clone()
	}
	return &relationalCatalog{
		tableByName: s.Table,
		joinByName: func(name string) (JoinSpec, bool) {
			_, key, err := normalizeRelationalName("join", name)
			if err != nil {
				return JoinSpec{}, false
			}
			for _, js := range s.Joins {
				if strings.ToLower(js.Name) == key {
					return js.clone(), true
				}
			}
			return JoinSpec{}, false
		},
		relationships: rels,
		cellAt:        s.CellAt,
		resolve:       s.In.Get,
		intern:        s.In.TryIntern,
		maxJoinRows:   s.MaxJoinRows,
	}
}

type baseTableRow struct {
	Row uint32
	Rec PivotRecord
}

func (c *relationalCatalog) readBaseTableRows(t Table, qualifier string) ([]string, []baseTableRow) {
	fields := make([]string, len(t.Columns))
	for i, col := range t.Columns {
		if qualifier != "" {
			fields[i] = qualifier + "." + col
		} else {
			fields[i] = col
		}
	}
	start := t.R1
	if t.HeaderRows > 0 {
		start += t.HeaderRows
	}
	end := t.R2
	if t.TotalsRows > 0 && t.R2 >= t.TotalsRows {
		end = t.R2 - t.TotalsRows
	}
	rows := make([]baseTableRow, 0)
	for row := start; row <= end && row <= t.R2; row++ {
		rec := make(PivotRecord, len(fields))
		has := false
		for i := range fields {
			v := c.cellAt(cell.MakeCoord(t.Sheet, row, t.C1+uint32(i)))
			if v.Type != cell.TypeEmpty {
				has = true
			}
			rec[fields[i]] = v
		}
		if has {
			rows = append(rows, baseTableRow{Row: row, Rec: rec})
		}
	}
	return fields, rows
}

func (c *relationalCatalog) readBaseTable(t Table, qualifier string) ([]string, []PivotRecord) {
	fields, rows := c.readBaseTableRows(t, qualifier)
	records := make([]PivotRecord, len(rows))
	for i := range rows {
		records[i] = rows[i].Rec
	}
	return fields, records
}

func fieldSuffix(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return name[i+1:]
	}
	return name
}

// matchRelationalField resolves want against fields, preferring an exact
// case-insensitive match and then a unique suffix after the last dot.
func matchRelationalField(fields []string, want string) (int, bool, error) {
	want = strings.TrimSpace(want)
	if want == "" {
		return -1, false, fmt.Errorf("empty field name")
	}
	for i, f := range fields {
		if strings.EqualFold(f, want) {
			return i, true, nil
		}
	}
	var matches []int
	for i, f := range fields {
		if strings.EqualFold(fieldSuffix(f), want) {
			matches = append(matches, i)
		}
	}
	switch len(matches) {
	case 0:
		return -1, false, nil
	case 1:
		return matches[0], true, nil
	default:
		return -1, false, fmt.Errorf("field %q is ambiguous", want)
	}
}

func matchRelationalFieldExact(fields []string, want string) (int, bool) {
	want = strings.TrimSpace(want)
	if want == "" {
		return -1, false
	}
	for i, f := range fields {
		if strings.EqualFold(f, want) {
			return i, true
		}
	}
	return -1, false
}

func matchRelationalFieldSuffix(fields []string, want string) (int, bool, error) {
	want = strings.TrimSpace(want)
	if want == "" {
		return -1, false, fmt.Errorf("empty field name")
	}
	var matches []int
	for i, f := range fields {
		if strings.EqualFold(fieldSuffix(f), want) {
			matches = append(matches, i)
		}
	}
	switch len(matches) {
	case 0:
		return -1, false, nil
	case 1:
		return matches[0], true, nil
	default:
		return -1, false, fmt.Errorf("field %q is ambiguous", want)
	}
}

func resolveRelationalKeyIndex(fields []string, want string) (int, error) {
	idx, ok, err := matchRelationalField(fields, want)
	if err != nil {
		return -1, err
	}
	if !ok {
		return -1, fmt.Errorf("field %q not found", want)
	}
	return idx, nil
}

func relationalKeyOf(v cell.CellValue, resolve cell.StringResolver) (string, bool) {
	switch v.Type {
	case cell.TypeNumber:
		f := v.Num
		if f == 0 {
			f = 0
		}
		return "n:" + strconv.FormatFloat(f, 'g', -1, 64), true
	case cell.TypeString:
		return "s:" + strings.ToLower(resolve(v.Handle)), true
	case cell.TypeBool:
		if v.Bool {
			return "b:1", true
		}
		return "b:0", true
	default:
		return "", false
	}
}

func recordKeyByIndex(rec PivotRecord, fields []string, keyIdx []int, resolve cell.StringResolver) (string, bool) {
	if len(keyIdx) == 0 {
		return "", false
	}
	parts := make([]string, len(keyIdx))
	for i, fi := range keyIdx {
		if fi < 0 || fi >= len(fields) {
			return "", false
		}
		v, ok := rec[fields[fi]]
		if !ok {
			return "", false
		}
		k, ok := relationalKeyOf(v, resolve)
		if !ok {
			return "", false
		}
		parts[i] = k
	}
	if len(parts) == 1 {
		return parts[0], true
	}
	return strings.Join(parts, "\x1f"), true
}

type joinOutSource struct {
	right bool
	idx   int
}

type resolvedJoin struct {
	spec        JoinSpec
	leftFields  []string
	rightFields []string
	outFields   []string
	outSources  []joinOutSource
	leftKeys    []int
	rightKeys   []int
}

func normalizeJoinType(t JoinType) (JoinType, error) {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(string(t)), " ", "")) {
	case "", "inner":
		return JoinInner, nil
	case "left", "leftouter":
		return JoinLeft, nil
	case "right", "rightouter":
		return JoinRight, nil
	case "full", "outer", "fullouter":
		return JoinFull, nil
	default:
		return "", fmt.Errorf("engine: invalid join type %q", t)
	}
}

func (c *relationalCatalog) resolveSourceFields(name, alias string, stack map[string]bool) ([]string, error) {
	_, key, err := normalizeRelationalName("source", name)
	if err != nil {
		return nil, err
	}
	if js, ok := c.joinByName(name); ok {
		if strings.TrimSpace(alias) != "" {
			return nil, fmt.Errorf("engine: alias %q cannot be applied to joined source %q", alias, js.Name)
		}
		if stack[key] {
			return nil, fmt.Errorf("engine: join cycle involving %q", js.Name)
		}
		stack[key] = true
		rj, err := c.resolveJoin(js, stack)
		delete(stack, key)
		if err != nil {
			return nil, err
		}
		return rj.outFields, nil
	}
	t, ok := c.tableByName(name)
	if !ok {
		return nil, fmt.Errorf("engine: table or join %q does not exist", name)
	}
	q := t.Name
	if alias := strings.TrimSpace(alias); alias != "" {
		q = alias
	}
	fields := make([]string, len(t.Columns))
	for i, col := range t.Columns {
		fields[i] = q + "." + col
	}
	return fields, nil
}

func (c *relationalCatalog) resolveJoin(spec JoinSpec, stack map[string]bool) (resolvedJoin, error) {
	if strings.TrimSpace(spec.Left) == "" || strings.TrimSpace(spec.Right) == "" {
		return resolvedJoin{}, fmt.Errorf("engine: join requires Left and Right sources")
	}
	joinType, err := normalizeJoinType(spec.Type)
	if err != nil {
		return resolvedJoin{}, err
	}
	spec.Type = joinType
	leftFields, err := c.resolveSourceFields(spec.Left, spec.LeftAlias, stack)
	if err != nil {
		return resolvedJoin{}, err
	}
	rightFields, err := c.resolveSourceFields(spec.Right, spec.RightAlias, stack)
	if err != nil {
		return resolvedJoin{}, err
	}
	seen := make(map[string]string, len(leftFields)+len(rightFields))
	for _, f := range leftFields {
		lower := strings.ToLower(f)
		if prev, ok := seen[lower]; ok {
			return resolvedJoin{}, fmt.Errorf("engine: duplicate join field %q (conflicts with %q)", f, prev)
		}
		seen[lower] = f
	}
	for _, f := range rightFields {
		lower := strings.ToLower(f)
		if prev, ok := seen[lower]; ok {
			return resolvedJoin{}, fmt.Errorf("engine: duplicate join field %q (conflicts with %q); use aliases", f, prev)
		}
		seen[lower] = f
	}
	if len(spec.LeftKey) == 0 || len(spec.RightKey) == 0 {
		return resolvedJoin{}, fmt.Errorf("engine: join requires LeftKey and RightKey")
	}
	if len(spec.LeftKey) != len(spec.RightKey) {
		return resolvedJoin{}, fmt.Errorf("engine: join LeftKey and RightKey have different lengths")
	}
	leftKeys := make([]int, len(spec.LeftKey))
	rightKeys := make([]int, len(spec.RightKey))
	for i := range spec.LeftKey {
		idx, err := resolveRelationalKeyIndex(leftFields, spec.LeftKey[i])
		if err != nil {
			return resolvedJoin{}, fmt.Errorf("engine: join LeftKey %q: %w", spec.LeftKey[i], err)
		}
		leftKeys[i] = idx
		idx, err = resolveRelationalKeyIndex(rightFields, spec.RightKey[i])
		if err != nil {
			return resolvedJoin{}, fmt.Errorf("engine: join RightKey %q: %w", spec.RightKey[i], err)
		}
		rightKeys[i] = idx
	}
	rj := resolvedJoin{
		spec:        spec.clone(),
		leftFields:  leftFields,
		rightFields: rightFields,
		leftKeys:    leftKeys,
		rightKeys:   rightKeys,
	}
	outSeen := make(map[string]bool)
	addOut := func(src joinOutSource, canonical, as string) error {
		name := strings.TrimSpace(as)
		if name == "" {
			name = canonical
		}
		if name == "" {
			return fmt.Errorf("engine: join output field has an empty name")
		}
		lower := strings.ToLower(name)
		if outSeen[lower] {
			return fmt.Errorf("engine: duplicate join output field %q", name)
		}
		outSeen[lower] = true
		rj.outFields = append(rj.outFields, name)
		rj.outSources = append(rj.outSources, src)
		return nil
	}
	if len(spec.Columns) == 0 {
		for i, f := range leftFields {
			if err := addOut(joinOutSource{idx: i}, f, ""); err != nil {
				return resolvedJoin{}, err
			}
		}
		for i, f := range rightFields {
			if err := addOut(joinOutSource{right: true, idx: i}, f, ""); err != nil {
				return resolvedJoin{}, err
			}
		}
	} else {
		for _, jc := range spec.Columns {
			col := strings.TrimSpace(jc.Column)
			if col == "" {
				return resolvedJoin{}, fmt.Errorf("engine: join column selection requires Column")
			}
			li, lExact := matchRelationalFieldExact(leftFields, col)
			ri, rExact := matchRelationalFieldExact(rightFields, col)
			if lExact || rExact {
				if lExact && rExact {
					return resolvedJoin{}, fmt.Errorf("engine: join column %q is ambiguous between left and right sources", col)
				}
				if lExact {
					if err := addOut(joinOutSource{idx: li}, leftFields[li], jc.As); err != nil {
						return resolvedJoin{}, err
					}
				} else {
					if err := addOut(joinOutSource{right: true, idx: ri}, rightFields[ri], jc.As); err != nil {
						return resolvedJoin{}, err
					}
				}
				continue
			}
			li, lfound, lerr := matchRelationalFieldSuffix(leftFields, col)
			if lerr != nil {
				return resolvedJoin{}, fmt.Errorf("engine: join column %q: %w", col, lerr)
			}
			ri, rfound, rerr := matchRelationalFieldSuffix(rightFields, col)
			if rerr != nil {
				return resolvedJoin{}, fmt.Errorf("engine: join column %q: %w", col, rerr)
			}
			if lfound && rfound {
				return resolvedJoin{}, fmt.Errorf("engine: join column %q is ambiguous between left and right sources", col)
			}
			if !lfound && !rfound {
				return resolvedJoin{}, fmt.Errorf("engine: join column %q not found", col)
			}
			if lfound {
				if err := addOut(joinOutSource{idx: li}, leftFields[li], jc.As); err != nil {
					return resolvedJoin{}, err
				}
			} else {
				if err := addOut(joinOutSource{right: true, idx: ri}, rightFields[ri], jc.As); err != nil {
					return resolvedJoin{}, err
				}
			}
		}
	}
	return rj, nil
}

func (c *relationalCatalog) readSource(name, alias string, stack map[string]bool) ([]string, []PivotRecord, error) {
	if _, ok := c.joinByName(name); ok {
		if strings.TrimSpace(alias) != "" {
			return nil, nil, fmt.Errorf("engine: alias %q cannot be applied to joined source %q", alias, name)
		}
		res, err := c.evaluateJoinByName(name, stack)
		if err != nil {
			return nil, nil, err
		}
		return res.Fields, res.Records, nil
	}
	t, ok := c.tableByName(name)
	if !ok {
		return nil, nil, fmt.Errorf("engine: table or join %q does not exist", name)
	}
	q := t.Name
	if alias := strings.TrimSpace(alias); alias != "" {
		q = alias
	}
	fields, records := c.readBaseTable(t, q)
	return fields, records, nil
}

func (c *relationalCatalog) evaluateJoinByName(name string, stack map[string]bool) (JoinResult, error) {
	_, key, err := normalizeRelationalName("join", name)
	if err != nil {
		return JoinResult{}, err
	}
	js, ok := c.joinByName(name)
	if !ok {
		return JoinResult{}, fmt.Errorf("engine: join %q does not exist", name)
	}
	if stack[key] {
		return JoinResult{}, fmt.Errorf("engine: join cycle involving %q", js.Name)
	}
	stack[key] = true
	defer delete(stack, key)
	return c.evaluateJoinSpec(js, stack)
}

func (c *relationalCatalog) evaluateJoinSpec(spec JoinSpec, stack map[string]bool) (JoinResult, error) {
	rj, err := c.resolveJoin(spec, stack)
	if err != nil {
		return JoinResult{}, err
	}
	leftFields, leftRecs, err := c.readSource(spec.Left, spec.LeftAlias, stack)
	if err != nil {
		return JoinResult{}, err
	}
	rightFields, rightRecs, err := c.readSource(spec.Right, spec.RightAlias, stack)
	if err != nil {
		return JoinResult{}, err
	}
	if len(leftFields) != len(rj.leftFields) || len(rightFields) != len(rj.rightFields) {
		return JoinResult{}, fmt.Errorf("engine: join %q source fields changed", spec.Name)
	}
	rightIndex := make(map[string][]int, len(rightRecs))
	for ri, rec := range rightRecs {
		key, ok := recordKeyByIndex(rec, rightFields, rj.rightKeys, c.resolve)
		if !ok {
			continue
		}
		rightIndex[key] = append(rightIndex[key], ri)
	}
	records := make([]PivotRecord, 0)
	joinType := rj.spec.Type
	trackRight := joinType == JoinRight || joinType == JoinFull
	matchedRight := make([]bool, len(rightRecs))
	limit := c.joinRowLimit()
	appendRow := func(left, right PivotRecord) error {
		if len(records) >= limit {
			return fmt.Errorf("engine: join %q exceeded %d rows: %w", spec.Name, limit, ErrJoinRowLimit)
		}
		rec := make(PivotRecord, len(rj.outFields))
		for i, src := range rj.outSources {
			var v cell.CellValue = cell.NewEmpty()
			if src.right {
				if right != nil && src.idx >= 0 && src.idx < len(rj.rightFields) {
					v = right[rj.rightFields[src.idx]]
				}
			} else if left != nil && src.idx >= 0 && src.idx < len(rj.leftFields) {
				v = left[rj.leftFields[src.idx]]
			}
			rec[rj.outFields[i]] = v
		}
		records = append(records, rec)
		return nil
	}
	for _, lr := range leftRecs {
		matched := false
		key, ok := recordKeyByIndex(lr, rj.leftFields, rj.leftKeys, c.resolve)
		if ok {
			for _, ri := range rightIndex[key] {
				matched = true
				if trackRight {
					matchedRight[ri] = true
				}
				if err := appendRow(lr, rightRecs[ri]); err != nil {
					return JoinResult{}, err
				}
			}
		}
		if !matched && (joinType == JoinLeft || joinType == JoinFull) {
			if err := appendRow(lr, nil); err != nil {
				return JoinResult{}, err
			}
		}
	}
	if trackRight {
		for ri, rr := range rightRecs {
			if matchedRight[ri] {
				continue
			}
			if err := appendRow(nil, rr); err != nil {
				return JoinResult{}, err
			}
		}
	}
	name := strings.TrimSpace(spec.Name)
	return JoinResult{
		Name:    name,
		Fields:  append([]string(nil), rj.outFields...),
		Records: records,
	}, nil
}

func (c *relationalCatalog) evaluateSource(name string, stack map[string]bool) (JoinResult, error) {
	if _, ok := c.joinByName(name); ok {
		return c.evaluateJoinByName(name, stack)
	}
	t, ok := c.tableByName(name)
	if !ok {
		return JoinResult{}, fmt.Errorf("engine: table or join %q does not exist", name)
	}
	fields, records := c.readBaseTable(t, t.Name)
	return JoinResult{
		Name:    t.Name,
		Fields:  fields,
		Records: records,
	}, nil
}

func (c *relationalCatalog) validateSource(name string) error {
	_, err := c.resolveSourceFields(name, "", map[string]bool{})
	return err
}

// joinSource adapts the workbook to formula.JoinResolver for TABLEJOIN.
type joinSource struct{ wb *Workbook }

func (s joinSource) ResolveJoin(name string) (formula.JoinTable, bool) {
	cat := s.wb.relationalCatalogLocked()
	res, err := cat.evaluateSource(name, map[string]bool{})
	if err != nil {
		if t, ok := s.wb.columnarTableLocked(name); ok {
			return columnarTableJoin(t, s.wb.in.TryIntern), true
		}
		return formula.JoinTable{}, false
	}
	rows := make([][]cell.CellValue, len(res.Records))
	for i, rec := range res.Records {
		row := make([]cell.CellValue, len(res.Fields))
		for j, f := range res.Fields {
			if v, ok := rec[f]; ok {
				row[j] = v
			} else {
				row[j] = cell.NewEmpty()
			}
		}
		rows[i] = row
	}
	return formula.JoinTable{
		Fields: append([]string(nil), res.Fields...),
		Rows:   rows,
	}, true
}

// snapshotJoinResolver adapts a snapshot to formula.JoinResolver.
type snapshotJoinResolver struct{ s *Snapshot }

func (r snapshotJoinResolver) ResolveJoin(name string) (formula.JoinTable, bool) {
	cat := r.s.relationalCatalog()
	res, err := cat.evaluateSource(name, map[string]bool{})
	if err != nil {
		if t, ok := r.s.ColumnarTableByName(name); ok {
			return columnarTableJoin(t, r.s.In.TryIntern), true
		}
		return formula.JoinTable{}, false
	}
	rows := make([][]cell.CellValue, len(res.Records))
	for i, rec := range res.Records {
		row := make([]cell.CellValue, len(res.Fields))
		for j, f := range res.Fields {
			if v, ok := rec[f]; ok {
				row[j] = v
			} else {
				row[j] = cell.NewEmpty()
			}
		}
		rows[i] = row
	}
	return formula.JoinTable{
		Fields: append([]string(nil), res.Fields...),
		Rows:   rows,
	}, true
}

func validPivotAggregation(agg string) bool {
	norm := strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(strings.TrimSpace(agg)))
	switch norm {
	case "", "sum", "count", "countnums", "countnumbers", "average", "avg", "mean",
		"min", "max", "product", "var", "varp", "stddev", "stddevp":
		return true
	default:
		return false
	}
}

func sortRelationIssues(issues []RelationshipIssue) {
	sort.SliceStable(issues, func(i, j int) bool {
		a, b := issues[i], issues[j]
		if a.Sheet != b.Sheet {
			return a.Sheet < b.Sheet
		}
		if a.Row != b.Row {
			return a.Row < b.Row
		}
		return a.Message < b.Message
	})
}

// clone helpers copy slice fields for stored relational specs.
func cloneStringSlice(in []string) []string {
	if in == nil {
		return nil
	}
	return append([]string(nil), in...)
}
