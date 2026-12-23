package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// ReportFilter constrains a source record in a report before grouping.
type ReportFilter struct {
	Field         string
	Operator      FilterOperator
	Value         string
	Value2        string
	CaseSensitive bool
}

// ReportSort orders report output rows by a group or measure field.
type ReportSort struct {
	Field         string
	Descending    bool
	CaseSensitive bool
}

// ReportValueMode controls a report measure's post-aggregation presentation.
type ReportValueMode string

const (
	ReportValueRaw ReportValueMode = ""
	// ReportValuePercentOfTotal presents each numeric measure as a fraction of
	// the grand total (1.0 = 100%) and yields #DIV/0! when the total is zero,
	// including in a grand-total row.
	ReportValuePercentOfTotal ReportValueMode = "percentOfTotal"
	ReportValueRunningTotal   ReportValueMode = "runningTotal"
)

// ReportMeasure computes one aggregated output field.
type ReportMeasure struct {
	Name        string
	Field       string
	Aggregation string
	ShowAs      ReportValueMode
}

// ReportSpec defines a saved grouped report over a join or defined table.
type ReportSpec struct {
	Name       string
	Source     string
	GroupBy    []string
	Measures   []ReportMeasure
	Filters    []ReportFilter
	Sort       []ReportSort
	Limit      int
	TotalRow   bool
	TotalLabel string
}

func normalizeReportValueMode(m ReportValueMode) (ReportValueMode, error) {
	norm := strings.ToLower(strings.TrimSpace(string(m)))
	norm = strings.NewReplacer("_", "", "-", "", " ", "").Replace(norm)
	switch norm {
	case "", "raw", "none", "value":
		return ReportValueRaw, nil
	case "percentoftotal", "percentofgrandtotal", "percent", "percenttotal":
		return ReportValuePercentOfTotal, nil
	case "runningtotal", "running":
		return ReportValueRunningTotal, nil
	default:
		return "", fmt.Errorf("engine: invalid report value mode %q", m)
	}
}

func (r ReportSpec) clone() ReportSpec {
	out := r
	out.GroupBy = cloneStringSlice(r.GroupBy)
	if r.Measures != nil {
		out.Measures = append([]ReportMeasure(nil), r.Measures...)
	}
	if r.Filters != nil {
		out.Filters = append([]ReportFilter(nil), r.Filters...)
	}
	if r.Sort != nil {
		out.Sort = append([]ReportSort(nil), r.Sort...)
	}
	return out
}

// ReportResult is an evaluated grouped report.
type ReportResult struct {
	Name    string
	Fields  []string
	Records []PivotRecord
}

func normalizeReportSpec(spec ReportSpec, sourceFields []string) (ReportSpec, string, string, error) {
	display, key, err := normalizeRelationalName("report", spec.Name)
	if err != nil {
		return ReportSpec{}, "", "", err
	}
	spec.Name = display
	spec.Source = strings.TrimSpace(spec.Source)
	if spec.Source == "" {
		return ReportSpec{}, "", "", fmt.Errorf("engine: report %q requires a Source", display)
	}
	group := make([]string, 0, len(spec.GroupBy))
	groupSeen := make(map[string]bool)
	for i, g := range spec.GroupBy {
		idx, ok, err := matchRelationalField(sourceFields, g)
		if err != nil {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q GroupBy %d: %w", display, i+1, err)
		}
		if !ok {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q GroupBy %q not found", display, g)
		}
		canonical := sourceFields[idx]
		lower := strings.ToLower(canonical)
		if groupSeen[lower] {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q has duplicate GroupBy %q", display, canonical)
		}
		groupSeen[lower] = true
		group = append(group, canonical)
	}
	measures := make([]ReportMeasure, 0, len(spec.Measures))
	usedOut := make(map[string]bool, len(group)+len(spec.Measures))
	for _, g := range group {
		usedOut[strings.ToLower(g)] = true
	}
	for i, m := range spec.Measures {
		field := strings.TrimSpace(m.Field)
		if field == "" {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q measure %d requires Field", display, i+1)
		}
		idx, ok, err := matchRelationalField(sourceFields, field)
		if err != nil {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q measure %d: %w", display, i+1, err)
		}
		if !ok {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q measure %d field %q not found", display, i+1, field)
		}
		canonical := sourceFields[idx]
		agg := strings.TrimSpace(m.Aggregation)
		if agg == "" {
			agg = "sum"
		}
		if !validPivotAggregation(agg) {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q measure %d has invalid aggregation %q", display, i+1, m.Aggregation)
		}
		name := strings.TrimSpace(m.Name)
		if name == "" {
			name = canonical
		}
		lower := strings.ToLower(name)
		if usedOut[lower] {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q has duplicate output field %q", display, name)
		}
		usedOut[lower] = true
		showAs, err := normalizeReportValueMode(m.ShowAs)
		if err != nil {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q measure %d: %w", display, i+1, err)
		}
		measures = append(measures, ReportMeasure{Name: name, Field: canonical, Aggregation: agg, ShowAs: showAs})
	}
	if len(group) == 0 && len(measures) == 0 {
		return ReportSpec{}, "", "", fmt.Errorf("engine: report %q requires at least one GroupBy or measure", display)
	}
	filters := make([]ReportFilter, 0, len(spec.Filters))
	for i, f := range spec.Filters {
		op := f.Operator
		if op == "" {
			op = FilterEqual
		}
		if op == FilterCustom {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q filter %d: custom filters are not supported", display, i+1)
		}
		if !validFilterOperator(op) {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q filter %d has invalid operator %q", display, i+1, f.Operator)
		}
		idx, ok, err := matchRelationalField(sourceFields, f.Field)
		if err != nil {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q filter %d: %w", display, i+1, err)
		}
		if !ok {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q filter %d field %q not found", display, i+1, f.Field)
		}
		canonical := sourceFields[idx]
		filters = append(filters, ReportFilter{
			Field:         canonical,
			Operator:      op,
			Value:         f.Value,
			Value2:        f.Value2,
			CaseSensitive: f.CaseSensitive,
		})
	}
	outFields := append([]string(nil), group...)
	for _, m := range measures {
		outFields = append(outFields, m.Name)
	}
	sortKeys := make([]ReportSort, 0, len(spec.Sort))
	for i, s := range spec.Sort {
		idx, ok, err := matchRelationalField(outFields, s.Field)
		if err != nil {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q sort %d: %w", display, i+1, err)
		}
		if !ok {
			return ReportSpec{}, "", "", fmt.Errorf("engine: report %q sort %d field %q not found", display, i+1, s.Field)
		}
		sortKeys = append(sortKeys, ReportSort{
			Field:         outFields[idx],
			Descending:    s.Descending,
			CaseSensitive: s.CaseSensitive,
		})
	}
	if spec.Limit < 0 {
		return ReportSpec{}, "", "", fmt.Errorf("engine: report %q limit must not be negative", display)
	}
	spec.TotalLabel = strings.TrimSpace(spec.TotalLabel)
	if spec.TotalLabel == "" {
		spec.TotalLabel = "Total"
	}
	spec.GroupBy = group
	spec.Measures = measures
	spec.Filters = filters
	spec.Sort = sortKeys
	return spec, display, key, nil
}

// SetReport defines or replaces a saved report.
func (wb *Workbook) SetReport(spec ReportSpec) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	cat := wb.relationalCatalogLocked()
	source := strings.TrimSpace(spec.Source)
	if source == "" {
		return fmt.Errorf("engine: report %q requires a Source", spec.Name)
	}
	sourceFields, err := cat.resolveSourceFields(source, "", map[string]bool{})
	if err != nil {
		return err
	}
	normalized, _, key, err := normalizeReportSpec(spec, sourceFields)
	if err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	if wb.reports == nil {
		wb.reports = make(map[string]ReportSpec)
	}
	wb.reports[key] = normalized
	wb.publishLocked()
	wb.commitFullEditLocked("SetReport", pre)
	return nil
}

// DeleteReport removes a saved report by case-insensitive name.
func (wb *Workbook) DeleteReport(name string) bool {
	_, key, err := normalizeRelationalName("report", name)
	if err != nil {
		return false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.reports[key]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.reports, key)
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteReport", pre)
	return true
}

// Report returns a saved report by case-insensitive name.
func (wb *Workbook) Report(name string) (ReportSpec, bool) {
	_, key, err := normalizeRelationalName("report", name)
	if err != nil {
		return ReportSpec{}, false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	spec, ok := wb.reports[key]
	if !ok {
		return ReportSpec{}, false
	}
	return spec.clone(), true
}

// Reports returns all saved reports sorted by case-insensitive name.
func (wb *Workbook) Reports() []ReportSpec {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.reportsListLocked()
}

func (wb *Workbook) reportsListLocked() []ReportSpec {
	if len(wb.reports) == 0 {
		return nil
	}
	out := make([]ReportSpec, 0, len(wb.reports))
	for _, spec := range wb.reports {
		out = append(out, spec.clone())
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li != lj {
			return li < lj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Report looks up a saved report on a snapshot.
func (s *Snapshot) Report(name string) (ReportSpec, bool) {
	_, key, err := normalizeRelationalName("report", name)
	if err != nil {
		return ReportSpec{}, false
	}
	for _, spec := range s.Reports {
		if strings.ToLower(spec.Name) == key {
			return spec.clone(), true
		}
	}
	return ReportSpec{}, false
}

// EvaluateReport evaluates a saved report.
func (wb *Workbook) EvaluateReport(name string) (ReportResult, error) {
	_, key, err := normalizeRelationalName("report", name)
	if err != nil {
		return ReportResult{}, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	spec, ok := wb.reports[key]
	if !ok {
		return ReportResult{}, fmt.Errorf("engine: report %q does not exist", name)
	}
	return evaluateReportCatalog(wb.relationalCatalogLocked(), spec)
}

// EvaluateReportSpec evaluates an ad-hoc report without saving it.
func (wb *Workbook) EvaluateReportSpec(spec ReportSpec) (ReportResult, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return evaluateReportCatalog(wb.relationalCatalogLocked(), spec)
}

// EvaluateReport evaluates a saved report against a snapshot.
func (s *Snapshot) EvaluateReport(name string) (ReportResult, error) {
	spec, ok := s.Report(name)
	if !ok {
		return ReportResult{}, fmt.Errorf("engine: report %q does not exist", name)
	}
	return evaluateReportCatalog(s.relationalCatalog(), spec)
}

// EvaluateReportSpec evaluates an ad-hoc report against a snapshot.
func (s *Snapshot) EvaluateReportSpec(spec ReportSpec) (ReportResult, error) {
	return evaluateReportCatalog(s.relationalCatalog(), spec)
}

func matchReportFilter(v cell.CellValue, f ReportFilter, resolve cell.StringResolver) bool {
	if v.Type == cell.TypeError {
		return false
	}
	switch f.Operator {
	case FilterEmpty:
		return isFilterEmpty(v, resolve)
	case FilterNotEmpty:
		return !isFilterEmpty(v, resolve)
	}
	ctx := filterEvalContext{resolve: resolve}
	switch f.Operator {
	case FilterEqual:
		cmp, ok := filterCompare(ctx, v, f.Value, f.CaseSensitive)
		return ok && cmp == 0
	case FilterNotEqual:
		cmp, ok := filterCompare(ctx, v, f.Value, f.CaseSensitive)
		return ok && cmp != 0
	case FilterGreaterThan:
		cmp, ok := filterCompare(ctx, v, f.Value, f.CaseSensitive)
		return ok && cmp > 0
	case FilterGreaterThanOrEqual:
		cmp, ok := filterCompare(ctx, v, f.Value, f.CaseSensitive)
		return ok && cmp >= 0
	case FilterLessThan:
		cmp, ok := filterCompare(ctx, v, f.Value, f.CaseSensitive)
		return ok && cmp < 0
	case FilterLessThanOrEqual:
		cmp, ok := filterCompare(ctx, v, f.Value, f.CaseSensitive)
		return ok && cmp <= 0
	case FilterBetween:
		cmp1, ok1 := filterCompare(ctx, v, f.Value, f.CaseSensitive)
		cmp2, ok2 := filterCompare(ctx, v, f.Value2, f.CaseSensitive)
		if !ok1 || !ok2 {
			return false
		}
		order := strings.Compare(strings.ToLower(f.Value), strings.ToLower(f.Value2))
		if f.CaseSensitive {
			order = strings.Compare(f.Value, f.Value2)
		}
		if order <= 0 {
			return cmp1 >= 0 && cmp2 <= 0
		}
		return cmp2 >= 0 && cmp1 <= 0
	case FilterContains, FilterNotContains, FilterBeginsWith, FilterEndsWith:
		vs, ec := cell.ToString(v, resolve)
		if ec != cell.ErrNone {
			return false
		}
		needle := f.Value
		if !f.CaseSensitive {
			vs = strings.ToLower(vs)
			needle = strings.ToLower(needle)
		}
		switch f.Operator {
		case FilterContains:
			return strings.Contains(vs, needle)
		case FilterNotContains:
			return !strings.Contains(vs, needle)
		case FilterBeginsWith:
			return strings.HasPrefix(vs, needle)
		case FilterEndsWith:
			return strings.HasSuffix(vs, needle)
		}
	}
	return false
}

func compareStringTuple(a, b []string) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		al, bl := strings.ToLower(a[i]), strings.ToLower(b[i])
		if al < bl {
			return -1
		}
		if al > bl {
			return 1
		}
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	default:
		return 0
	}
}

func filterReportRecords(cat *relationalCatalog, records []PivotRecord, filters []ReportFilter) []PivotRecord {
	filtered := make([]PivotRecord, 0, len(records))
	for _, rec := range records {
		keep := true
		for _, f := range filters {
			v, ok := rec[f.Field]
			if !ok || !matchReportFilter(v, f, cat.resolve) {
				keep = false
				break
			}
		}
		if keep {
			filtered = append(filtered, rec)
		}
	}
	return filtered
}

func prepareReportCatalog(cat *relationalCatalog, spec ReportSpec) (ReportSpec, string, JoinResult, []PivotRecord, error) {
	res, err := cat.evaluateSource(spec.Source, map[string]bool{})
	if err != nil {
		return ReportSpec{}, "", JoinResult{}, nil, err
	}
	normalized, display, _, err := normalizeReportSpec(spec, res.Fields)
	if err != nil {
		return ReportSpec{}, "", JoinResult{}, nil, err
	}
	filtered := filterReportRecords(cat, res.Records, normalized.Filters)
	return normalized, display, res, filtered, nil
}

func reportMeasureValues(records []PivotRecord, field string) []cell.CellValue {
	vals := make([]cell.CellValue, 0, len(records))
	for _, rec := range records {
		if v, ok := rec[field]; ok {
			vals = append(vals, v)
		}
	}
	return vals
}

func evaluateReportCatalog(cat *relationalCatalog, spec ReportSpec) (ReportResult, error) {
	normalized, display, _, filtered, err := prepareReportCatalog(cat, spec)
	if err != nil {
		return ReportResult{}, err
	}
	type groupEntry struct {
		keyVals     []string
		groupValues PivotRecord
		records     []PivotRecord
	}
	groups := make(map[string]*groupEntry)
	order := make([]*groupEntry, 0)
	if len(normalized.GroupBy) == 0 {
		order = append(order, &groupEntry{groupValues: PivotRecord{}, records: filtered})
	} else {
		for _, rec := range filtered {
			keyParts := make([]string, len(normalized.GroupBy))
			keyVals := make([]string, len(normalized.GroupBy))
			for i, f := range normalized.GroupBy {
				v, ok := rec[f]
				if !ok {
					v = cell.NewEmpty()
				}
				k, ok := relationalKeyOf(v, cat.resolve)
				if !ok {
					k = "x:empty"
				}
				keyParts[i] = k
				s, ec := cell.ToString(v, cat.resolve)
				if ec != cell.ErrNone {
					s = ""
				}
				keyVals[i] = s
			}
			key := strings.Join(keyParts, "\x1f")
			ge := groups[key]
			if ge == nil {
				ge = &groupEntry{keyVals: keyVals, groupValues: make(PivotRecord, len(normalized.GroupBy))}
				for _, f := range normalized.GroupBy {
					v, ok := rec[f]
					if !ok {
						v = cell.NewEmpty()
					}
					ge.groupValues[f] = v
				}
				groups[key] = ge
				order = append(order, ge)
			}
			ge.records = append(ge.records, rec)
		}
		sort.SliceStable(order, func(i, j int) bool {
			return compareStringTuple(order[i].keyVals, order[j].keyVals) < 0
		})
	}
	fields := append([]string(nil), normalized.GroupBy...)
	for _, m := range normalized.Measures {
		fields = append(fields, m.Name)
	}
	records := make([]PivotRecord, 0, len(order))
	for _, ge := range order {
		rec := make(PivotRecord, len(fields))
		for f, v := range ge.groupValues {
			rec[f] = v
		}
		for _, m := range normalized.Measures {
			rec[m.Name] = aggregatePivotValues(m.Aggregation, reportMeasureValues(ge.records, m.Field), cat.resolve)
		}
		records = append(records, rec)
	}
	totals := make([]cell.CellValue, len(normalized.Measures))
	for mi, m := range normalized.Measures {
		totals[mi] = aggregatePivotValues(m.Aggregation, reportMeasureValues(filtered, m.Field), cat.resolve)
	}
	if len(normalized.Sort) > 0 {
		sort.SliceStable(records, func(i, j int) bool {
			for _, k := range normalized.Sort {
				vi := records[i][k.Field]
				vj := records[j][k.Field]
				if cmp := compareSortValues(vi, vj, k.Descending, k.CaseSensitive, cat.resolve); cmp != 0 {
					return cmp < 0
				}
			}
			return false
		})
	}
	for mi, m := range normalized.Measures {
		switch m.ShowAs {
		case ReportValuePercentOfTotal:
			totalNum, totalOK := 0.0, false
			if totals[mi].Type == cell.TypeNumber {
				totalNum, totalOK = totals[mi].Num, true
			}
			for _, rec := range records {
				v := rec[m.Name]
				if v.Type != cell.TypeNumber {
					continue
				}
				if !totalOK || totalNum == 0 {
					rec[m.Name] = cell.NewError(cell.ErrDiv0)
				} else {
					rec[m.Name] = cell.NewNumber(v.Num / totalNum)
				}
			}
		case ReportValueRunningTotal:
			running := 0.0
			for _, rec := range records {
				v := rec[m.Name]
				if v.Type != cell.TypeNumber {
					continue
				}
				running += v.Num
				rec[m.Name] = cell.NewNumber(running)
			}
		}
	}
	if normalized.Limit > 0 && len(records) > normalized.Limit {
		records = records[:normalized.Limit]
	}
	if normalized.TotalRow {
		totalRec := make(PivotRecord, len(fields))
		for _, f := range normalized.GroupBy {
			totalRec[f] = cell.NewEmpty()
		}
		if len(normalized.GroupBy) > 0 {
			id, ok := cat.intern(normalized.TotalLabel)
			if !ok {
				return ReportResult{}, fmt.Errorf("engine: string interner ceiling exceeded")
			}
			totalRec[normalized.GroupBy[0]] = cell.NewString(id)
		}
		for mi, m := range normalized.Measures {
			v := totals[mi]
			if m.ShowAs == ReportValuePercentOfTotal {
				if v.Type == cell.TypeNumber {
					if v.Num == 0 {
						v = cell.NewError(cell.ErrDiv0)
					} else {
						v = cell.NewNumber(1)
					}
				}
			}
			totalRec[m.Name] = v
		}
		records = append(records, totalRec)
	}
	return ReportResult{Name: display, Fields: fields, Records: records}, nil
}

// DrillReport returns the joined/table records behind a grouped report row. The
// group fields are read from groupValues (typically one ReportResult record);
// report filters are applied first.
func (wb *Workbook) DrillReport(reportName string, groupValues PivotRecord) (JoinResult, error) {
	_, key, err := normalizeRelationalName("report", reportName)
	if err != nil {
		return JoinResult{}, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	spec, ok := wb.reports[key]
	if !ok {
		return JoinResult{}, fmt.Errorf("engine: report %q does not exist", reportName)
	}
	return drillReportCatalog(wb.relationalCatalogLocked(), spec, groupValues)
}

// DrillReport drills into a saved report on a snapshot.
func (s *Snapshot) DrillReport(reportName string, groupValues PivotRecord) (JoinResult, error) {
	spec, ok := s.Report(reportName)
	if !ok {
		return JoinResult{}, fmt.Errorf("engine: report %q does not exist", reportName)
	}
	return drillReportCatalog(s.relationalCatalog(), spec, groupValues)
}

func drillReportCatalog(cat *relationalCatalog, spec ReportSpec, groupValues PivotRecord) (JoinResult, error) {
	normalized, _, source, filtered, err := prepareReportCatalog(cat, spec)
	if err != nil {
		return JoinResult{}, err
	}
	matched := make([]PivotRecord, 0)
	for _, rec := range filtered {
		ok := true
		for _, field := range normalized.GroupBy {
			want, exists := lookupPivotField(groupValues, field)
			if !exists {
				return JoinResult{}, fmt.Errorf("engine: report %q drill-down missing group field %q", normalized.Name, field)
			}
			recV := rec[field]
			wantKey, ok1 := relationalKeyOf(want, cat.resolve)
			recKey, ok2 := relationalKeyOf(recV, cat.resolve)
			if !ok1 || !ok2 || wantKey != recKey {
				ok = false
				break
			}
		}
		if ok {
			matched = append(matched, rec)
		}
	}
	return JoinResult{
		Name:    source.Name,
		Fields:  append([]string(nil), source.Fields...),
		Records: matched,
	}, nil
}
