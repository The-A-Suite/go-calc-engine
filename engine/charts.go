package engine

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// ChartSeries references one chart series: an optional name formula/reference
// and a value range. When NameLiteral is true, Name is a literal display name
// rather than a cell reference/formula. Color is an optional #RRGGBB series
// color; empty uses the renderer palette.
type ChartSeries struct {
	Name        string
	NameLiteral bool
	Values      string
	Color       string
}

// Chart is a simple authored chart anchored to a worksheet rectangle, or
// hosted on a chart sheet when ChartSheet is true (Sheet identifies the chart
// sheet and the anchor rectangle is ignored). Type is "column" (default),
// "bar", "line", "area", "pie", "doughnut", "scatter", "radar", or "heatmap";
// Categories and series Values are A1-style range references (sheet-qualified
// or local). For scatter charts Categories supplies the X values and Values
// supplies the Y values. Grouping applies to column/bar ("clustered",
// "stacked", "percentStacked") and line/area ("standard", "stacked",
// "percentStacked"). Legend is "right" (default), "left", "top", "bottom", or
// "none". HoleSize is the doughnut hole percentage (default 50). The optional
// axis bounds lock the category (numeric X for scatter) and value axis scales;
// they are not available for pie/doughnut/heatmap, and radar supports only the
// value axis bounds.
type Chart struct {
	Name              string
	Sheet             uint16
	ChartSheet        bool
	R1, C1            uint32
	R2, C2            uint32
	Type              string
	Title             string
	Categories        string
	Series            []ChartSeries
	Grouping          string
	Legend            string
	DataLabels        bool
	CategoryAxisTitle string
	ValueAxisTitle    string
	CategoryAxisMin   *float64
	CategoryAxisMax   *float64
	ValueAxisMin      *float64
	ValueAxisMax      *float64
	HoleSize          uint8
	ScatterStyle      string
}

func (c Chart) clone() Chart {
	out := c
	out.Series = append([]ChartSeries(nil), c.Series...)
	out.CategoryAxisMin = cloneFloat64(c.CategoryAxisMin)
	out.CategoryAxisMax = cloneFloat64(c.CategoryAxisMax)
	out.ValueAxisMin = cloneFloat64(c.ValueAxisMin)
	out.ValueAxisMax = cloneFloat64(c.ValueAxisMax)
	return out
}

func cloneFloat64(v *float64) *float64 {
	if v == nil {
		return nil
	}
	n := *v
	return &n
}

func normalizeChartColor(s string) (string, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return "", nil
	}
	raw = strings.ToUpper(strings.TrimPrefix(raw, "#"))
	switch len(raw) {
	case 3:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	case 6:
	case 8:
		raw = raw[2:]
	default:
		return "", fmt.Errorf("invalid color %q", s)
	}
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'A' && ch <= 'F')) {
			return "", fmt.Errorf("invalid color %q", s)
		}
	}
	return "#" + raw, nil
}

func normalizeChartAxisBounds(axis string, minV, maxV *float64) (*float64, *float64, error) {
	var lo, hi *float64
	if minV != nil {
		v := *minV
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, nil, fmt.Errorf("%s axis minimum must be a finite number", axis)
		}
		lo = &v
	}
	if maxV != nil {
		v := *maxV
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, nil, fmt.Errorf("%s axis maximum must be a finite number", axis)
		}
		hi = &v
	}
	if lo != nil && hi != nil && *lo >= *hi {
		return nil, nil, fmt.Errorf("%s axis minimum must be less than maximum", axis)
	}
	return lo, hi, nil
}

func normalizeChart(c Chart) (Chart, string, error) {
	name := strings.TrimSpace(c.Name)
	if name == "" {
		return Chart{}, "", fmt.Errorf("engine: chart name must not be empty")
	}
	c.Name = name
	r1, r2 := c.R1, c.R2
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	c1, c2 := c.C1, c.C2
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
		return Chart{}, "", fmt.Errorf("engine: chart %q range out of bounds", name)
	}
	c.R1, c.C1, c.R2, c.C2 = r1, c1, r2, c2
	c.Type = strings.ToLower(strings.TrimSpace(c.Type))
	switch c.Type {
	case "":
		c.Type = "column"
	case "column", "bar", "line", "area", "pie", "doughnut", "scatter", "radar", "heatmap":
	default:
		return Chart{}, "", fmt.Errorf("engine: chart %q has invalid type %q", name, c.Type)
	}
	switch c.Type {
	case "pie", "doughnut", "heatmap":
		if c.CategoryAxisMin != nil || c.CategoryAxisMax != nil || c.ValueAxisMin != nil || c.ValueAxisMax != nil {
			return Chart{}, "", fmt.Errorf("engine: chart %q type %q does not support axis bounds", name, c.Type)
		}
	case "radar":
		if c.CategoryAxisMin != nil || c.CategoryAxisMax != nil {
			return Chart{}, "", fmt.Errorf("engine: chart %q type %q only supports value axis bounds", name, c.Type)
		}
	}
	var err error
	c.CategoryAxisMin, c.CategoryAxisMax, err = normalizeChartAxisBounds("category", c.CategoryAxisMin, c.CategoryAxisMax)
	if err != nil {
		return Chart{}, "", fmt.Errorf("engine: chart %q %w", name, err)
	}
	c.ValueAxisMin, c.ValueAxisMax, err = normalizeChartAxisBounds("value", c.ValueAxisMin, c.ValueAxisMax)
	if err != nil {
		return Chart{}, "", fmt.Errorf("engine: chart %q %w", name, err)
	}
	grouping := strings.ToLower(strings.TrimSpace(c.Grouping))
	if grouping == "percentstacked" {
		grouping = "percentStacked"
	}
	switch c.Type {
	case "column", "bar":
		if grouping == "" {
			grouping = "clustered"
		}
		switch grouping {
		case "clustered", "stacked", "percentStacked":
		default:
			return Chart{}, "", fmt.Errorf("engine: chart %q has invalid grouping %q", name, c.Grouping)
		}
	case "line", "area":
		if grouping == "" {
			grouping = "standard"
		}
		switch grouping {
		case "standard", "stacked", "percentStacked":
		default:
			return Chart{}, "", fmt.Errorf("engine: chart %q has invalid grouping %q", name, c.Grouping)
		}
	default:
		if grouping != "" {
			return Chart{}, "", fmt.Errorf("engine: chart %q type %q does not support grouping", name, c.Type)
		}
	}
	c.Grouping = grouping
	legend := strings.ToLower(strings.TrimSpace(c.Legend))
	if legend == "" {
		legend = "right"
	}
	switch legend {
	case "right", "left", "top", "bottom", "none":
	default:
		return Chart{}, "", fmt.Errorf("engine: chart %q has invalid legend %q", name, c.Legend)
	}
	c.Legend = legend
	c.CategoryAxisTitle = strings.TrimSpace(c.CategoryAxisTitle)
	c.ValueAxisTitle = strings.TrimSpace(c.ValueAxisTitle)
	if (c.Type == "pie" || c.Type == "doughnut") && (c.CategoryAxisTitle != "" || c.ValueAxisTitle != "") {
		return Chart{}, "", fmt.Errorf("engine: chart %q type %q does not support axis titles", name, c.Type)
	}
	if c.Type == "doughnut" {
		if c.HoleSize == 0 {
			c.HoleSize = 50
		}
		if c.HoleSize > 90 {
			return Chart{}, "", fmt.Errorf("engine: chart %q hole size %d out of range", name, c.HoleSize)
		}
	} else if c.HoleSize != 0 {
		return Chart{}, "", fmt.Errorf("engine: chart %q type %q does not support hole size", name, c.Type)
	}
	c.Title = strings.TrimSpace(c.Title)
	if c.Type == "scatter" {
		switch strings.ToLower(strings.TrimSpace(c.ScatterStyle)) {
		case "", "linemarker":
			c.ScatterStyle = "lineMarker"
		case "marker":
			c.ScatterStyle = "marker"
		case "line":
			c.ScatterStyle = "line"
		case "smooth":
			c.ScatterStyle = "smooth"
		case "smoothmarker":
			c.ScatterStyle = "smoothMarker"
		default:
			return Chart{}, "", fmt.Errorf("engine: chart %q has invalid scatter style %q", name, c.ScatterStyle)
		}
	} else if strings.TrimSpace(c.ScatterStyle) != "" {
		return Chart{}, "", fmt.Errorf("engine: chart %q type %q does not support scatter style", name, c.Type)
	}
	c.Categories = strings.TrimSpace(strings.TrimPrefix(c.Categories, "="))
	if len(c.Series) == 0 {
		return Chart{}, "", fmt.Errorf("engine: chart %q requires at least one series", name)
	}
	c.Series = append([]ChartSeries(nil), c.Series...)
	for i := range c.Series {
		ser := &c.Series[i]
		ser.Name = strings.TrimSpace(strings.TrimPrefix(ser.Name, "="))
		ser.Values = strings.TrimSpace(strings.TrimPrefix(ser.Values, "="))
		if ser.Values == "" {
			return Chart{}, "", fmt.Errorf("engine: chart %q series %d requires Values", name, i+1)
		}
		color, cerr := normalizeChartColor(ser.Color)
		if cerr != nil {
			return Chart{}, "", fmt.Errorf("engine: chart %q series %d: %w", name, i+1, cerr)
		}
		ser.Color = color
	}
	return c, strings.ToLower(name), nil
}

// SetChart adds or replaces an authored chart.
func (wb *Workbook) SetChart(c Chart) error {
	normalized, key, err := normalizeChart(c)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(normalized.Sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: chart %q sheet %d does not exist", normalized.Name, normalized.Sheet)
	}
	pre := wb.beginFullEditLocked()
	if wb.charts == nil {
		wb.charts = make(map[string]Chart)
	}
	wb.charts[key] = normalized
	wb.publishLocked()
	wb.commitFullEditLocked("SetChart", pre)
	return nil
}

// DeleteChart removes a chart by case-insensitive name.
func (wb *Workbook) DeleteChart(name string) bool {
	key := strings.ToLower(strings.TrimSpace(name))
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.charts[key]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.charts, key)
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteChart", pre)
	return true
}

// Chart returns a chart by case-insensitive name.
func (wb *Workbook) Chart(name string) (Chart, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	wb.mu.Lock()
	defer wb.mu.Unlock()
	c, ok := wb.charts[key]
	if !ok {
		return Chart{}, false
	}
	return c.clone(), true
}

// Charts returns all authored charts sorted by name.
func (wb *Workbook) Charts() []Chart {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.chartsListLocked()
}

func (wb *Workbook) chartsListLocked() []Chart {
	out := make([]Chart, 0, len(wb.charts))
	for _, c := range wb.charts {
		out = append(out, c.clone())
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

// Chart returns a snapshot chart by case-insensitive name.
func (s *Snapshot) Chart(name string) (Chart, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, c := range s.Charts {
		if strings.ToLower(c.Name) == key {
			return c.clone(), true
		}
	}
	return Chart{}, false
}
