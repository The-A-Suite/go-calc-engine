package ods

import (
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

func attrMap(attrs []xml.Attr) map[string]string {
	out := make(map[string]string, len(attrs))
	for _, a := range attrs {
		out[a.Name.Local] = a.Value
	}
	return out
}

func truthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "1", "yes":
		return true
	}
	return false
}

func atoiDefault(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}

func parseFloatDefault(s string, def float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return def
	}
	return v
}

func escXML(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// --- style layers and registry ---

type styleLayer struct {
	spec engine.CellStyleSpec
	set  map[string]bool
}

func newStyleLayer() *styleLayer {
	return &styleLayer{set: make(map[string]bool)}
}

func (l *styleLayer) applyTo(dst *engine.CellStyleSpec) {
	if l.set["numFmt"] {
		dst.NumberFormat = l.spec.NumberFormat
	}
	if l.set["fontName"] {
		dst.FontName = l.spec.FontName
	}
	if l.set["bold"] {
		dst.Bold = l.spec.Bold
	}
	if l.set["italic"] {
		dst.Italic = l.spec.Italic
	}
	if l.set["underline"] {
		dst.Underline = l.spec.Underline
	}
	if l.set["strike"] {
		dst.Strike = l.spec.Strike
	}
	if l.set["vertAlign"] {
		dst.VertAlign = l.spec.VertAlign
	}
	if l.set["fontSize"] {
		dst.FontSize = l.spec.FontSize
	}
	if l.set["fontColor"] {
		dst.FontColor = l.spec.FontColor
	}
	if l.set["fillColor"] {
		dst.FillColor = l.spec.FillColor
	}
	if l.set["fillPattern"] {
		dst.FillPattern = l.spec.FillPattern
	}
	if l.set["hAlign"] {
		dst.HAlign = l.spec.HAlign
	}
	if l.set["vAlign"] {
		dst.VAlign = l.spec.VAlign
	}
	if l.set["wrap"] {
		dst.WrapText = l.spec.WrapText
	}
	if l.set["borderTop"] {
		dst.Borders.Top = l.spec.Borders.Top
	}
	if l.set["borderBottom"] {
		dst.Borders.Bottom = l.spec.Borders.Bottom
	}
	if l.set["borderLeft"] {
		dst.Borders.Left = l.spec.Borders.Left
	}
	if l.set["borderRight"] {
		dst.Borders.Right = l.spec.Borders.Right
	}
	if l.set["unlocked"] {
		dst.Unlocked = l.spec.Unlocked
	}
	if l.set["hidden"] {
		dst.Hidden = l.spec.Hidden
	}
}

type odsStyleRecord struct {
	name        string
	displayName string
	family      string
	parent      string
	data        string
	layer       *styleLayer
	colCM       float64
	hasCol      bool
	rowCM       float64
	hasRow      bool
}

type resolveResult struct {
	spec engine.CellStyleSpec
	ok   bool
}

type styleRegistry struct {
	cellStyles    map[string]*odsStyleRecord
	colStyles     map[string]*odsStyleRecord
	rowStyles     map[string]*odsStyleRecord
	textStyles    map[string]*odsStyleRecord
	defaultCell   *styleLayer
	numberFormats map[string]string
	dataStyles    map[string]*xmlNode
	formatCache   map[string]string
	resolved      map[string]resolveResult
}

func newStyleRegistry() *styleRegistry {
	return &styleRegistry{
		cellStyles:    make(map[string]*odsStyleRecord),
		colStyles:     make(map[string]*odsStyleRecord),
		rowStyles:     make(map[string]*odsStyleRecord),
		textStyles:    make(map[string]*odsStyleRecord),
		numberFormats: make(map[string]string),
		dataStyles:    make(map[string]*xmlNode),
		formatCache:   make(map[string]string),
		resolved:      make(map[string]resolveResult),
	}
}

func (reg *styleRegistry) addStyle(rec *odsStyleRecord) {
	if rec == nil || rec.name == "" {
		return
	}
	switch rec.family {
	case "table-cell":
		reg.cellStyles[rec.name] = rec
		if rec.displayName != "" && rec.displayName != rec.name {
			reg.cellStyles[rec.displayName] = rec
		}
	case "table-column":
		reg.colStyles[rec.name] = rec
	case "table-row":
		reg.rowStyles[rec.name] = rec
	case "text":
		reg.textStyles[rec.name] = rec
		if rec.displayName != "" && rec.displayName != rec.name {
			reg.textStyles[rec.displayName] = rec
		}
	}
}

// resolveTextStyle resolves a text style (used by rich-text spans) into
// run-level formatting.
func (reg *styleRegistry) resolveTextStyle(name string) engine.RichTextRun {
	run := engine.RichTextRun{}
	if name == "" {
		return run
	}
	var chain []*odsStyleRecord
	seen := make(map[string]bool)
	for cur := name; cur != "" && !seen[cur]; {
		seen[cur] = true
		rec := reg.textStyles[cur]
		if rec == nil {
			break
		}
		chain = append(chain, rec)
		cur = rec.parent
	}
	var spec engine.CellStyleSpec
	for i := len(chain) - 1; i >= 0; i-- {
		chain[i].layer.applyTo(&spec)
	}
	run.Bold = spec.Bold
	run.Italic = spec.Italic
	run.Underline = spec.Underline
	run.Strike = spec.Strike
	run.FontName = spec.FontName
	run.FontSize = spec.FontSize
	run.Color = spec.FontColor
	return run
}

func (reg *styleRegistry) addDataStyle(name string, node *xmlNode) {
	if name == "" || node == nil {
		return
	}
	reg.dataStyles[name] = node
	reg.formatCache = make(map[string]string)
}

// resolveDataStyleFormat renders the Excel number format for a named ODS data
// style, expanding style:map value() condition maps into Excel multi-section
// formats (positive;negative;zero;text).
func (reg *styleRegistry) resolveDataStyleFormat(name string) string {
	if name == "" {
		return ""
	}
	if f, ok := reg.formatCache[name]; ok {
		return f
	}
	node := reg.dataStyles[name]
	if node == nil {
		if f, ok := reg.numberFormats[name]; ok {
			return f
		}
		return ""
	}
	visited := map[string]bool{name: true}
	f := dataStyleNodeToExcelWith(node, func(target string) string {
		if target == "" || visited[target] {
			return ""
		}
		visited[target] = true
		defer delete(visited, target)
		return reg.resolveDataStyleFormat(target)
	}, 0)
	reg.formatCache[name] = f
	return f
}

func (reg *styleRegistry) resolveCellStyle(name string) (engine.CellStyleSpec, bool) {
	if name == "" {
		return engine.CellStyleSpec{}, false
	}
	if r, ok := reg.resolved[name]; ok {
		return r.spec, r.ok
	}
	var chain []*odsStyleRecord
	seen := make(map[string]bool)
	dataStyle := ""
	for cur := name; cur != "" && !seen[cur]; {
		seen[cur] = true
		rec := reg.cellStyles[cur]
		if rec == nil {
			break
		}
		chain = append(chain, rec)
		if dataStyle == "" && rec.data != "" {
			dataStyle = rec.data
		}
		cur = rec.parent
	}
	var spec engine.CellStyleSpec
	if reg.defaultCell != nil {
		reg.defaultCell.applyTo(&spec)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		chain[i].layer.applyTo(&spec)
	}
	if dataStyle != "" {
		if f := reg.resolveDataStyleFormat(dataStyle); f != "" {
			spec.NumberFormat = f
		}
	}
	if spec == (engine.CellStyleSpec{}) {
		r := resolveResult{ok: false}
		reg.resolved[name] = r
		return engine.CellStyleSpec{}, false
	}
	r := resolveResult{spec: spec, ok: true}
	reg.resolved[name] = r
	return spec, true
}

func (reg *styleRegistry) columnWidthCM(name string) (float64, bool) {
	seen := make(map[string]bool)
	for cur := name; cur != "" && !seen[cur]; {
		seen[cur] = true
		rec := reg.colStyles[cur]
		if rec == nil {
			break
		}
		if rec.hasCol {
			return rec.colCM, true
		}
		cur = rec.parent
	}
	return 0, false
}

func (reg *styleRegistry) rowHeightCM(name string) (float64, bool) {
	seen := make(map[string]bool)
	for cur := name; cur != "" && !seen[cur]; {
		seen[cur] = true
		rec := reg.rowStyles[cur]
		if rec == nil {
			break
		}
		if rec.hasRow {
			return rec.rowCM, true
		}
		cur = rec.parent
	}
	return 0, false
}

// --- style element parsing ---

func parseStyleElement(d *xml.Decoder, start xml.StartElement) (*odsStyleRecord, error) {
	attrs := attrMap(start.Attr)
	rec := &odsStyleRecord{
		name:        attrs["name"],
		displayName: attrs["display-name"],
		family:      attrs["family"],
		parent:      attrs["parent-style-name"],
		data:        attrs["data-style-name"],
		layer:       newStyleLayer(),
	}
	depth := 1
	for depth > 0 {
		tok, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			props := attrMap(t.Attr)
			switch t.Name.Local {
			case "table-cell-properties":
				applyTableCellProps(rec.layer, props)
			case "text-properties":
				applyTextProps(rec.layer, props)
			case "paragraph-properties":
				applyParagraphProps(rec.layer, props)
			case "table-column-properties":
				if v, ok := props["column-width"]; ok {
					if cm, ok2 := parseLengthToCM(v); ok2 && cm > 0 {
						rec.colCM = cm
						rec.hasCol = true
					}
				}
			case "table-row-properties":
				if v, ok := props["row-height"]; ok {
					if cm, ok2 := parseLengthToCM(v); ok2 && cm > 0 {
						rec.rowCM = cm
						rec.hasRow = true
					}
				}
			}
		case xml.EndElement:
			depth--
		}
	}
	return rec, nil
}

func applyTableCellProps(layer *styleLayer, attrs map[string]string) {
	if v, ok := attrs["background-color"]; ok {
		if c, ok2 := parseODSColor(v); ok2 {
			layer.spec.FillColor = c
			layer.spec.FillPattern = "solid"
			layer.set["fillColor"] = true
			layer.set["fillPattern"] = true
		} else if strings.EqualFold(strings.TrimSpace(v), "transparent") {
			layer.spec.FillColor = ""
			layer.spec.FillPattern = ""
			layer.set["fillColor"] = true
			layer.set["fillPattern"] = true
		}
	}
	if v, ok := attrs["border"]; ok {
		b := parseODSBorder(v)
		layer.spec.Borders.Top = b
		layer.spec.Borders.Bottom = b
		layer.spec.Borders.Left = b
		layer.spec.Borders.Right = b
		layer.set["borderTop"] = true
		layer.set["borderBottom"] = true
		layer.set["borderLeft"] = true
		layer.set["borderRight"] = true
	}
	for attr, key := range map[string]string{
		"border-top":    "borderTop",
		"border-bottom": "borderBottom",
		"border-left":   "borderLeft",
		"border-right":  "borderRight",
	} {
		if v, ok := attrs[attr]; ok {
			b := parseODSBorder(v)
			switch key {
			case "borderTop":
				layer.spec.Borders.Top = b
			case "borderBottom":
				layer.spec.Borders.Bottom = b
			case "borderLeft":
				layer.spec.Borders.Left = b
			case "borderRight":
				layer.spec.Borders.Right = b
			}
			layer.set[key] = true
		}
	}
	if v, ok := attrs["wrap-option"]; ok {
		layer.spec.WrapText = strings.EqualFold(strings.TrimSpace(v), "wrap")
		layer.set["wrap"] = true
	}
	if v, ok := attrs["vertical-align"]; ok {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "top":
			layer.spec.VAlign = "top"
		case "middle":
			layer.spec.VAlign = "center"
		case "bottom":
			layer.spec.VAlign = "bottom"
		}
		if layer.spec.VAlign != "" {
			layer.set["vAlign"] = true
		}
	}
	if v, ok := attrs["cell-protect"]; ok {
		u := strings.ToLower(strings.TrimSpace(v))
		protected := u == "protected" || strings.Contains(u, "protected ") || strings.Contains(u, "protected-")
		hidden := strings.Contains(u, "formula-hidden") || u == "hidden"
		layer.spec.Unlocked = !protected
		layer.spec.Hidden = hidden
		layer.set["unlocked"] = true
		layer.set["hidden"] = true
	}
}

func applyTextProps(layer *styleLayer, attrs map[string]string) {
	if v, ok := attrs["font-weight"]; ok {
		u := strings.ToLower(strings.TrimSpace(v))
		bold := u == "bold" || u == "bolder"
		if n, err := strconv.Atoi(u); err == nil && n >= 600 {
			bold = true
		}
		layer.spec.Bold = bold
		layer.set["bold"] = true
	}
	if v, ok := attrs["font-style"]; ok {
		u := strings.ToLower(strings.TrimSpace(v))
		layer.spec.Italic = u == "italic" || u == "oblique"
		layer.set["italic"] = true
	}
	if v, ok := attrs["text-underline-style"]; ok {
		u := strings.ToLower(strings.TrimSpace(v))
		layer.spec.Underline = u != "" && u != "none"
		layer.set["underline"] = true
	}
	if v, ok := attrs["strike-through"]; ok {
		u := strings.ToLower(strings.TrimSpace(v))
		layer.spec.Strike = u == "true" || u == "solid" || u == "1"
		layer.set["strike"] = true
	} else if v, ok := attrs["text-line-through-type"]; ok {
		u := strings.ToLower(strings.TrimSpace(v))
		layer.spec.Strike = u != "" && u != "none" && u != "false"
		layer.set["strike"] = true
	}
	if v, ok := attrs["color"]; ok {
		if c, ok2 := parseODSColor(v); ok2 {
			layer.spec.FontColor = c
			layer.set["fontColor"] = true
		}
	}
	if v, ok := attrs["font-size"]; ok {
		if pt, ok2 := parseLengthToPT(v); ok2 && pt > 0 {
			layer.spec.FontSize = pt
			layer.set["fontSize"] = true
		}
	}
	if v, ok := attrs["font-family"]; ok {
		name := strings.Trim(strings.TrimSpace(v), "'\"")
		if name != "" {
			layer.spec.FontName = name
			layer.set["fontName"] = true
		}
	}
	if v, ok := attrs["text-position"]; ok {
		u := strings.ToLower(strings.TrimSpace(v))
		switch {
		case strings.HasPrefix(u, "super"):
			layer.spec.VertAlign = "superscript"
			layer.set["vertAlign"] = true
		case strings.HasPrefix(u, "sub"):
			layer.spec.VertAlign = "subscript"
			layer.set["vertAlign"] = true
		}
	}
}

func applyParagraphProps(layer *styleLayer, attrs map[string]string) {
	if v, ok := attrs["text-align"]; ok {
		var align string
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "start", "left":
			align = "left"
		case "center":
			align = "center"
		case "end", "right":
			align = "right"
		case "justify":
			align = "justify"
		default:
			return
		}
		layer.spec.HAlign = align
		layer.set["hAlign"] = true
	}
}

// --- lengths, colors, borders ---

func splitLength(s string) (float64, string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, "", false
	}
	i := 0
	if s[0] == '+' || s[0] == '-' {
		i++
	}
	for i < len(s) && ((s[i] >= '0' && s[i] <= '9') || s[i] == '.') {
		i++
	}
	if i == 0 {
		return 0, "", false
	}
	v, err := strconv.ParseFloat(s[:i], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, "", false
	}
	return v, strings.ToLower(strings.TrimSpace(s[i:])), true
}

func parseLengthToCM(s string) (float64, bool) {
	v, unit, ok := splitLength(s)
	if !ok {
		return 0, false
	}
	switch unit {
	case "", "cm":
		return v, true
	case "mm":
		return v / 10, true
	case "in":
		return v * 2.54, true
	case "pt":
		return v * 2.54 / 72, true
	case "pc":
		return v * 2.54 / 6, true
	case "px":
		return v * 2.54 / 96, true
	}
	return 0, false
}

func parseLengthToPT(s string) (float64, bool) {
	v, unit, ok := splitLength(s)
	if !ok {
		return 0, false
	}
	switch unit {
	case "", "pt":
		return v, true
	case "cm":
		return v * 72 / 2.54, true
	case "mm":
		return v * 72 / 25.4, true
	case "in":
		return v * 72, true
	case "pc":
		return v * 12, true
	case "px":
		return v * 0.75, true
	}
	return 0, false
}

// Column widths are stored in engine metadata as character counts; ODS uses
// physical lengths. The conversion is approximate but inverse-consistent.
const cmPerColumnChar = 0.2117

func columnCharsFromCM(cm float64) float64 { return cm / cmPerColumnChar }
func columnCMFromChars(chars float64) float64 {
	return chars * cmPerColumnChar
}

func rowHeightPTFromCM(cm float64) float64 { return cm * 72 / 2.54 }
func rowHeightCMFromPT(pt float64) float64 { return pt * 2.54 / 72 }

func parseODSColor(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "transparent") {
		return "", false
	}
	if strings.HasPrefix(s, "#") {
		hex := strings.ToUpper(s[1:])
		if len(hex) == 3 || len(hex) == 6 || len(hex) == 8 {
			for i := 0; i < len(hex); i++ {
				c := hex[i]
				if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'F')) {
					return "", false
				}
			}
			return "#" + hex, true
		}
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "rgb(") && strings.HasSuffix(lower, ")") {
		inner := s[4 : len(s)-1]
		parts := strings.Split(inner, ",")
		if len(parts) == 3 {
			var rgb [3]int
			for i, p := range parts {
				n, err := strconv.Atoi(strings.TrimSpace(p))
				if err != nil || n < 0 || n > 255 {
					return "", false
				}
				rgb[i] = n
			}
			return fmt.Sprintf("#%02X%02X%02X", rgb[0], rgb[1], rgb[2]), true
		}
	}
	return "", false
}

// odsColor converts an engine color (#RRGGBB or #AARRGGBB) to ODS #rrggbb.
func odsColor(c string) string {
	c = strings.TrimSpace(c)
	if c == "" {
		return ""
	}
	hex := strings.ToUpper(strings.TrimPrefix(c, "#"))
	if len(hex) == 8 {
		hex = hex[2:]
	}
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) != 6 {
		return ""
	}
	for i := 0; i < len(hex); i++ {
		ch := hex[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'A' && ch <= 'F')) {
			return ""
		}
	}
	return "#" + strings.ToLower(hex)
}

func parseODSBorder(s string) engine.BorderLine {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "none") {
		return engine.BorderLine{}
	}
	fields := strings.Fields(s)
	if len(fields) == 0 || strings.EqualFold(fields[0], "none") {
		return engine.BorderLine{}
	}
	widthCM := 0.035
	if cm, ok := parseLengthToCM(fields[0]); ok && cm > 0 {
		widthCM = cm
	}
	lineStyle := "solid"
	if len(fields) >= 2 {
		lineStyle = strings.ToLower(fields[1])
	}
	color := ""
	for _, f := range fields[1:] {
		if strings.HasPrefix(f, "#") || strings.HasPrefix(strings.ToLower(f), "rgb(") {
			if c, ok := parseODSColor(f); ok {
				color = c
				break
			}
		}
	}
	style := ""
	switch lineStyle {
	case "none":
		return engine.BorderLine{}
	case "double":
		style = "double"
	case "dotted":
		style = "dotted"
	case "dashed":
		style = "dashed"
	case "solid":
		switch {
		case widthCM <= 0.025:
			style = "hair"
		case widthCM <= 0.06:
			style = "thin"
		case widthCM <= 0.11:
			style = "medium"
		default:
			style = "thick"
		}
	default:
		style = "thin"
	}
	return engine.BorderLine{Style: style, Color: color}
}

func odsBorder(line engine.BorderLine) string {
	if line.Style == "" {
		return ""
	}
	width := "0.035"
	style := "solid"
	switch line.Style {
	case "hair":
		width = "0.018"
	case "thin":
		width = "0.035"
	case "medium":
		width = "0.088"
	case "thick":
		width = "0.141"
	case "dashed", "dashDot", "dashDotDot", "slantDashDot":
		width, style = "0.035", "dashed"
	case "mediumDashed", "mediumDashDot", "mediumDashDotDot":
		width, style = "0.088", "dashed"
	case "dotted":
		width, style = "0.035", "dotted"
	case "double":
		width, style = "0.106", "double"
	}
	color := odsColor(line.Color)
	if color == "" {
		color = "#000000"
	}
	return width + "cm " + style + " " + color
}

// --- number/date data style parsing (ODS -> Excel format) ---

func dataStyleNodeToExcel(node *xmlNode) string {
	return dataStyleNodeToExcelWith(node, nil, 0)
}

func dataStyleNodeToExcelWith(node *xmlNode, lookup func(string) string, depth int) string {
	if node == nil || depth > 6 {
		return ""
	}
	if maps := dataStyleValueMaps(node); len(maps) > 0 {
		if out, ok := dataStyleMultiSection(node, maps, lookup, depth); ok {
			return out
		}
	}
	return dataStylePattern(node)
}

type dataStyleMapEntry struct {
	condition string
	target    string
}

func dataStyleValueMaps(node *xmlNode) []dataStyleMapEntry {
	var out []dataStyleMapEntry
	for _, ch := range node.Children {
		if ch.Name.Local != "map" {
			continue
		}
		attrs := attrMap(ch.Attrs)
		cond := strings.TrimSpace(attrs["condition"])
		if classifyValueCondition(cond) == "" {
			continue
		}
		out = append(out, dataStyleMapEntry{condition: cond, target: strings.TrimSpace(attrs["apply-style-name"])})
	}
	return out
}

func classifyValueCondition(cond string) string {
	c := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(cond), " ", ""), "\t", ""))
	switch c {
	case "value()>0", "value()>=1":
		return "pos"
	case "value()<0", "value()<=-1":
		return "neg"
	case "value()=0", "value()==0":
		return "zero"
	case "value()>=0":
		return "nonneg"
	}
	return ""
}

func nodeHasTextContent(node *xmlNode) bool {
	for _, ch := range node.Children {
		if ch.Name.Local == "text-content" {
			return true
		}
	}
	return false
}

func nodeHasTextLiteral(node *xmlNode) bool {
	for _, ch := range node.Children {
		if ch.Name.Local == "text" && strings.TrimSpace(ch.Text) != "" {
			return true
		}
	}
	return false
}

func dataStyleMultiSection(node *xmlNode, maps []dataStyleMapEntry, lookup func(string) string, depth int) (string, bool) {
	if lookup == nil {
		return "", false
	}
	targets := make(map[string]string, 4)
	present := make(map[string]bool, 4)
	for _, m := range maps {
		kind := classifyValueCondition(m.condition)
		if kind == "" || m.target == "" {
			continue
		}
		present[kind] = true
		targets[kind] = lookup(m.target)
	}
	if len(present) == 0 {
		return "", false
	}
	base := dataStylePattern(node)
	textSection := ""
	if node.Name.Local == "text-style" && nodeHasTextLiteral(node) {
		textSection = base
	}
	if present["pos"] && present["neg"] {
		pos, neg := targets["pos"], targets["neg"]
		zero, zeroPresent := targets["zero"], present["zero"]
		if !zeroPresent {
			if textSection != "" {
				zero = pos
			} else {
				zero = base
			}
		}
		if textSection != "" {
			return strings.Join([]string{pos, neg, zero, textSection}, ";"), true
		}
		if zero == pos && zero != "" {
			if neg == pos {
				return pos, true
			}
			return pos + ";" + neg, true
		}
		return pos + ";" + neg + ";" + zero, true
	}
	if present["nonneg"] {
		pos := targets["nonneg"]
		neg := base
		if neg == "" || neg == pos {
			return pos, true
		}
		return pos + ";" + neg, true
	}
	if present["neg"] {
		neg := targets["neg"]
		pos := base
		if pos == "" {
			return neg, true
		}
		if pos == neg {
			return pos, true
		}
		return pos + ";" + neg, true
	}
	return "", false
}

// dataStylePattern renders the element's own formatting elements, ignoring
// style:map conditions.
func dataStylePattern(node *xmlNode) string {
	kind := node.Name.Local
	switch kind {
	case "text-style":
		if len(node.Children) == 0 {
			return "@"
		}
	case "boolean-style":
		return ""
	}
	rootAttrs := attrMap(node.Attrs)
	elapsed := false
	if v, ok := rootAttrs["truncate-on-overflow"]; ok {
		elapsed = !truthy(v)
	}
	hasHours, hasMinutes, hasSeconds := false, false, false
	for _, ch := range node.Children {
		switch ch.Name.Local {
		case "hours":
			hasHours = true
		case "minutes":
			hasMinutes = true
		case "seconds":
			hasSeconds = true
		}
	}
	wrapKind := byte(0)
	if elapsed {
		switch {
		case hasHours:
			wrapKind = 'h'
		case hasMinutes:
			wrapKind = 'm'
		case hasSeconds:
			wrapKind = 's'
		}
	}
	var b strings.Builder
	for _, ch := range node.Children {
		switch ch.Name.Local {
		case "text", "embedded-text":
			b.WriteString(excelLiteralText(ch.Text))
		case "number":
			attrs := attrMap(ch.Attrs)
			dec := atoiDefault(attrs["decimal-places"], 0)
			minDec := atoiDefault(attrs["min-decimal-places"], dec)
			b.WriteString(odsNumberToExcelPattern(
				truthy(attrs["grouping"]),
				atoiDefault(attrs["min-integer-digits"], 1),
				dec, minDec,
			))
		case "scientific-number":
			attrs := attrMap(ch.Attrs)
			dec := atoiDefault(attrs["decimal-places"], 0)
			minDec := atoiDefault(attrs["min-decimal-places"], dec)
			exp := atoiDefault(attrs["min-exponent-digits"], 1)
			if exp < 1 {
				exp = 1
			}
			sign := byte('+')
			if v, ok := attrs["forced-exponent-sign"]; ok && !truthy(v) {
				sign = '-'
			}
			b.WriteString(odsNumberToExcelPattern(
				truthy(attrs["grouping"]),
				atoiDefault(attrs["min-integer-digits"], 1),
				dec, minDec,
			))
			b.WriteByte('E')
			b.WriteByte(sign)
			b.WriteString(strings.Repeat("0", exp))
		case "fraction":
			attrs := attrMap(ch.Attrs)
			minInt := atoiDefault(attrs["min-integer-digits"], 0)
			minNum := atoiDefault(attrs["min-numerator-digits"], 1)
			if minNum < 1 {
				minNum = 1
			}
			if minInt > 0 {
				b.WriteString(strings.Repeat("0", minInt))
			} else {
				b.WriteByte('#')
			}
			b.WriteByte(' ')
			b.WriteString(strings.Repeat("?", minNum))
			b.WriteByte('/')
			if denom := atoiDefault(attrs["denominator-value"], 0); denom > 0 {
				b.WriteString(strconv.Itoa(denom))
			} else {
				minDen := atoiDefault(attrs["min-denominator-digits"], 1)
				if minDen < 1 {
					minDen = 1
				}
				b.WriteString(strings.Repeat("?", minDen))
			}
		case "currency-symbol":
			sym := strings.TrimSpace(ch.Text)
			if sym == "" && kind == "currency-style" {
				sym = "$"
			}
			b.WriteString(excelLiteralText(sym))
		case "year":
			if strings.ToLower(attrMap(ch.Attrs)["style"]) == "short" {
				b.WriteString("yy")
			} else {
				b.WriteString("yyyy")
			}
		case "month":
			a := attrMap(ch.Attrs)
			textual := truthy(a["textual"])
			style := strings.ToLower(a["style"])
			switch {
			case textual && style == "long":
				b.WriteString("mmmm")
			case textual:
				b.WriteString("mmm")
			case style == "short":
				b.WriteString("m")
			default:
				b.WriteString("mm")
			}
		case "day":
			if strings.ToLower(attrMap(ch.Attrs)["style"]) == "short" {
				b.WriteString("d")
			} else {
				b.WriteString("dd")
			}
		case "hours":
			tok := "hh"
			if strings.ToLower(attrMap(ch.Attrs)["style"]) == "short" {
				tok = "h"
			}
			if wrapKind == 'h' {
				b.WriteString("[" + tok + "]")
			} else {
				b.WriteString(tok)
			}
		case "minutes":
			tok := "mm"
			if strings.ToLower(attrMap(ch.Attrs)["style"]) == "short" {
				tok = "m"
			}
			if wrapKind == 'm' {
				b.WriteString("[" + tok + "]")
			} else {
				b.WriteString(tok)
			}
		case "seconds":
			a := attrMap(ch.Attrs)
			tok := "ss"
			if strings.ToLower(a["style"]) == "short" {
				tok = "s"
			}
			if wrapKind == 's' {
				tok = "[" + tok + "]"
			}
			b.WriteString(tok)
			if dec := atoiDefault(a["decimal-places"], 0); dec > 0 {
				b.WriteString("." + strings.Repeat("0", dec))
			}
		case "am-pm":
			b.WriteString("AM/PM")
		case "day-of-week":
			if strings.ToLower(attrMap(ch.Attrs)["style"]) == "long" {
				b.WriteString("dddd")
			} else {
				b.WriteString("ddd")
			}
		case "text-content":
			b.WriteString("@")
		}
	}
	out := b.String()
	if kind == "percentage-style" && !strings.Contains(out, "%") {
		out += "%"
	}
	return out
}

func odsNumberToExcelPattern(grouping bool, minInt, decimals, minDecimals int) string {
	if minInt < 0 {
		minInt = 0
	}
	if decimals < 0 {
		decimals = 0
	}
	if minDecimals < 0 {
		minDecimals = decimals
	}
	if minDecimals > decimals {
		minDecimals = decimals
	}
	var intPart string
	if grouping {
		intPart = "#,##0"
		if minInt > 1 {
			intPart = "#,##" + strings.Repeat("0", minInt)
		}
	} else if minInt == 0 {
		intPart = "#"
	} else {
		intPart = strings.Repeat("0", minInt)
	}
	if decimals > 0 {
		return intPart + "." + strings.Repeat("0", minDecimals) + strings.Repeat("#", decimals-minDecimals)
	}
	return intPart
}

func excelLiteralText(text string) string {
	if text == "" {
		return ""
	}
	needQuote := false
	for _, r := range text {
		if unicode.IsLetter(r) || (r >= '0' && r <= '9') || r == '#' || r == '?' || r == '@' ||
			r == '"' || r == '\\' || r == '[' || r == ']' || r == ';' || r == '_' || r == '*' {
			needQuote = true
			break
		}
	}
	if !needQuote {
		return text
	}
	return `"` + strings.ReplaceAll(text, `"`, `""`) + `"`
}

// --- Excel format -> ODS data style XML (write direction) ---

type xlFormatToken struct {
	kind    byte // y m d h i s a n t p T
	n       int
	text    string
	pat     string
	dec     int
	elapsed bool
}

// isElapsedFormatToken reports whether an Excel bracket token such as [h],
// [hh], [mm], or [ss] denotes cumulative elapsed time.
func isElapsedFormatToken(content string) bool {
	u := strings.ToLower(strings.TrimSpace(content))
	if len(u) < 1 || len(u) > 2 {
		return false
	}
	ch := u[0]
	if ch != 'h' && ch != 'm' && ch != 's' {
		return false
	}
	for i := 0; i < len(u); i++ {
		if u[i] != ch {
			return false
		}
	}
	return true
}

func hasElapsedFormatToken(sec string) bool {
	for i := 0; i < len(sec); i++ {
		if sec[i] != '[' {
			continue
		}
		end := strings.IndexByte(sec[i:], ']')
		if end < 0 {
			return false
		}
		if isElapsedFormatToken(sec[i+1 : i+end]) {
			return true
		}
		i += end
	}
	return false
}

func firstFormatSection(pattern string) string {
	inQuote := false
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c == '\\' {
			i++
			continue
		}
		if c == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			continue
		}
		if c == ';' {
			return pattern[:i]
		}
	}
	return pattern
}

func asciiLowerByte(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

func isAMPMAt(s string) bool {
	return hasPrefixFold(s, "AM/PM") || hasPrefixFold(s, "A/P")
}

func tokenizeExcelFormat(sec string, dateMode bool) []xlFormatToken {
	var toks []xlFormatToken
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			toks = append(toks, xlFormatToken{kind: 't', text: lit.String()})
			lit.Reset()
		}
	}
	for i := 0; i < len(sec); {
		c := sec[i]
		switch {
		case c == '"':
			j := i + 1
			for j < len(sec) {
				if sec[j] == '"' {
					if j+1 < len(sec) && sec[j+1] == '"' {
						j += 2
						continue
					}
					break
				}
				j++
			}
			content := sec[i+1 : j]
			if j < len(sec) {
				j++
			}
			lit.WriteString(strings.ReplaceAll(content, `""`, `"`))
			i = j
		case c == '\\':
			if i+1 < len(sec) {
				lit.WriteByte(sec[i+1])
				i += 2
			} else {
				i++
			}
		case c == '_' || c == '*':
			i += 2
			if i > len(sec) {
				i = len(sec)
			}
		case c == '[':
			end := strings.IndexByte(sec[i:], ']')
			if end < 0 {
				lit.WriteByte(c)
				i++
				break
			}
			content := sec[i+1 : i+end]
			if isElapsedFormatToken(content) {
				flush()
				u := strings.ToLower(strings.TrimSpace(content))
				toks = append(toks, xlFormatToken{kind: u[0], n: len(u), elapsed: true})
			} else if strings.HasPrefix(content, "$") {
				sym := content[1:]
				if idx := strings.IndexAny(sym, "-"); idx >= 0 {
					sym = sym[:idx]
				}
				lit.WriteString(sym)
			}
			i += end + 1
		case !dateMode && (c == '0' || c == '#' || c == '?' || c == ',' || c == '.'):
			flush()
			j := i
			for j < len(sec) && (sec[j] == '0' || sec[j] == '#' || sec[j] == '?' || sec[j] == ',' || sec[j] == '.') {
				j++
			}
			toks = append(toks, xlFormatToken{kind: 'n', pat: sec[i:j]})
			i = j
		case c == '%':
			flush()
			toks = append(toks, xlFormatToken{kind: 'p'})
			i++
		case c == '@':
			flush()
			toks = append(toks, xlFormatToken{kind: 'T'})
			i++
		case dateMode && isDateFormatLetter(c):
			flush()
			lc := asciiLowerByte(c)
			j := i + 1
			for j < len(sec) && isDateFormatLetter(sec[j]) && asciiLowerByte(sec[j]) == lc {
				j++
			}
			tok := xlFormatToken{kind: lc, n: j - i}
			if lc == 's' && j < len(sec) && sec[j] == '.' {
				k := j + 1
				for k < len(sec) && (sec[k] == '0' || sec[k] == '#') {
					k++
				}
				if k > j+1 {
					tok.dec = k - (j + 1)
					j = k
				}
			}
			toks = append(toks, tok)
			i = j
		case dateMode && (c == 'a' || c == 'A') && isAMPMAt(sec[i:]):
			flush()
			if hasPrefixFold(sec[i:], "AM/PM") {
				i += 5
			} else {
				i += 3
			}
			toks = append(toks, xlFormatToken{kind: 'a'})
		default:
			lit.WriteByte(c)
			i++
		}
	}
	flush()
	return toks
}

func isDateFormatLetter(c byte) bool {
	switch asciiLowerByte(c) {
	case 'y', 'm', 'd', 'h', 's':
		return true
	}
	return false
}

func disambiguateMinuteTokens(toks []xlFormatToken) []xlFormatToken {
	for i := range toks {
		if toks[i].kind != 'm' {
			continue
		}
		var prev, next byte
		for j := i - 1; j >= 0; j-- {
			if isDateTokenKind(toks[j].kind) {
				prev = toks[j].kind
				break
			}
		}
		for j := i + 1; j < len(toks); j++ {
			if isDateTokenKind(toks[j].kind) {
				next = toks[j].kind
				break
			}
		}
		if prev == 'h' || next == 's' {
			toks[i].kind = 'i'
		}
	}
	return toks
}

func isDateTokenKind(k byte) bool {
	switch k {
	case 'y', 'm', 'd', 'h', 'i', 's':
		return true
	}
	return false
}

type odsDataStyleSection struct {
	kind      string
	body      string
	rootAttrs string
}

func (s odsDataStyleSection) render(name string) string {
	return fmt.Sprintf(`<number:%s style:name="%s"%s>%s</number:%s>`,
		s.kind, escXML(name), s.rootAttrs, s.body, s.kind)
}

type odsStyleMap struct {
	condition string
	target    string
}

func (s odsDataStyleSection) renderWithMaps(name string, maps []odsStyleMap) string {
	var b strings.Builder
	b.WriteString(s.renderStart(name))
	b.WriteString(s.body)
	for _, m := range maps {
		b.WriteString(`<style:map style:condition="` + escXML(m.condition) +
			`" style:apply-style-name="` + escXML(m.target) + `"/>`)
	}
	b.WriteString("</number:")
	b.WriteString(s.kind)
	b.WriteByte('>')
	return b.String()
}

func (s odsDataStyleSection) renderStart(name string) string {
	return fmt.Sprintf(`<number:%s style:name="%s"%s>`, s.kind, escXML(name), s.rootAttrs)
}

func emptyODSDataSection() odsDataStyleSection {
	return odsDataStyleSection{kind: "number-style", body: "<number:text/>"}
}

// splitFormatSections splits an Excel number format into its up-to-four
// sections, respecting quoted literals, backslash escapes, and bracketed
// tokens.
func splitFormatSections(pattern string) []string {
	var sections []string
	start := 0
	inQuote := false
	bracketDepth := 0
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch {
		case c == '\\':
			i++
		case c == '"':
			inQuote = !inQuote
		case inQuote:
		case c == '[':
			bracketDepth++
		case c == ']' && bracketDepth > 0:
			bracketDepth--
		case c == ';' && bracketDepth == 0:
			sections = append(sections, pattern[start:i])
			start = i + 1
		}
	}
	sections = append(sections, pattern[start:])
	if len(sections) > 4 {
		sections = sections[:4]
	}
	return sections
}

// excelFormatToODSStyles renders one or more ODS data style elements for an
// Excel number format. Multi-section formats become a base style plus
// style:map value() condition maps and secondary Pn styles, matching
// LibreOffice's ODF encoding.
func excelFormatToODSStyles(pattern, baseName string) (string, bool) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || strings.EqualFold(pattern, "General") {
		return "", false
	}
	sections := splitFormatSections(pattern)
	dataStyleSection := func(sec string) odsDataStyleSection {
		if st, ok := formatSectionStyle(sec); ok {
			return st
		}
		return emptyODSDataSection()
	}
	switch len(sections) {
	case 1:
		st, ok := formatSectionStyle(sections[0])
		if !ok {
			return "", false
		}
		return st.render(baseName), true
	case 2:
		pos, okPos := formatSectionStyle(sections[0])
		neg, okNeg := formatSectionStyle(sections[1])
		if !okPos && !okNeg {
			return "", false
		}
		if !okPos {
			pos = emptyODSDataSection()
		}
		if !okNeg {
			neg = emptyODSDataSection()
		}
		maps := []odsStyleMap{{"value()>=0", baseName + "P0"}}
		return neg.renderWithMaps(baseName, maps) + pos.render(baseName+"P0"), true
	case 3:
		pos := dataStyleSection(sections[0])
		neg := dataStyleSection(sections[1])
		zero := dataStyleSection(sections[2])
		maps := []odsStyleMap{
			{"value()>0", baseName + "P0"},
			{"value()<0", baseName + "P1"},
		}
		return zero.renderWithMaps(baseName, maps) +
			pos.render(baseName+"P0") + neg.render(baseName+"P1"), true
	default:
		pos := dataStyleSection(sections[0])
		neg := dataStyleSection(sections[1])
		zero := dataStyleSection(sections[2])
		text, okText := formatSectionStyle(sections[3])
		if !okText {
			text = emptyODSDataSection()
		} else if text.kind == "number-style" && !strings.Contains(sections[3], "0#?") {
			// Literal-only fourth sections format text values.
			text.kind = "text-style"
		}
		maps := []odsStyleMap{
			{"value()>0", baseName + "P0"},
			{"value()<0", baseName + "P1"},
			{"value()=0", baseName + "P2"},
		}
		return text.renderWithMaps(baseName, maps) +
			pos.render(baseName+"P0") + neg.render(baseName+"P1") + zero.render(baseName+"P2"), true
	}
}

// excelFormatToODSDataStyle renders a single-section ODS data style element
// for an Excel number format.
func excelFormatToODSDataStyle(pattern, name string) (string, bool) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || strings.EqualFold(pattern, "General") {
		return "", false
	}
	st, ok := formatSectionStyle(firstFormatSection(pattern))
	if !ok {
		return "", false
	}
	return st.render(name), true
}

func parseExcelNumberPattern(pat string) (grouping bool, minInt, minDec, decimals int) {
	grouping = strings.Contains(pat, ",")
	cleaned := strings.ReplaceAll(pat, ",", "")
	intPart, fracPart, hasDot := strings.Cut(cleaned, ".")
	if hasDot {
		decimals = len(fracPart)
	}
	for i := 0; i < len(intPart); i++ {
		if intPart[i] == '0' {
			minInt++
		}
	}
	for i := 0; i < len(fracPart); i++ {
		if fracPart[i] == '0' {
			minDec++
		}
	}
	return grouping, minInt, minDec, decimals
}

func numberElementXML(grouping bool, minInt, minDec, decimals int) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<number:number number:decimal-places="%d" number:min-decimal-places="%d" number:min-integer-digits="%d"`,
		decimals, minDec, minInt)
	if grouping {
		b.WriteString(` number:grouping="true"`)
	}
	b.WriteString("/>")
	return b.String()
}

// parseScientificPattern recognizes plain scientific formats such as
// 0.00E+00 and 0.0E-0.
func parseScientificPattern(sec string) (grouping bool, minInt, minDec, decimals, expDigits int, forced bool, ok bool) {
	s := strings.TrimSpace(sec)
	inQuote := false
	idx := -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			continue
		}
		if c == 'e' || c == 'E' {
			idx = i
			break
		}
	}
	if idx <= 0 || idx+2 >= len(s) {
		return false, 0, 0, 0, 0, false, false
	}
	prefix := s[:idx]
	for i := 0; i < len(prefix); i++ {
		switch prefix[i] {
		case '0', '#', '?', ',', '.':
		default:
			return false, 0, 0, 0, 0, false, false
		}
	}
	if !strings.ContainsAny(prefix, "0#?") {
		return false, 0, 0, 0, 0, false, false
	}
	rest := s[idx+1:]
	forced = true
	if rest[0] == '+' {
		rest = rest[1:]
	} else if rest[0] == '-' {
		forced = false
		rest = rest[1:]
	}
	if rest == "" {
		return false, 0, 0, 0, 0, false, false
	}
	for i := 0; i < len(rest); i++ {
		if rest[i] != '0' && rest[i] != '#' {
			return false, 0, 0, 0, 0, false, false
		}
		if rest[i] == '0' {
			expDigits++
		}
	}
	if expDigits < 1 {
		expDigits = len(rest)
	}
	grouping, minInt, minDec, decimals = parseExcelNumberPattern(prefix)
	return grouping, minInt, minDec, decimals, expDigits, forced, true
}

// parseFractionPattern recognizes # ?/?, # ??/??, and fixed-denominator forms.
func parseFractionPattern(sec string) (minInt, minNum, minDen, denomValue int, ok bool) {
	s := strings.TrimSpace(sec)
	if s == "" {
		return 0, 0, 0, 0, false
	}
	slash := strings.LastIndexByte(s, '/')
	if slash < 0 || slash == len(s)-1 {
		return 0, 0, 0, 0, false
	}
	right := strings.TrimSpace(s[slash+1:])
	if right == "" {
		return 0, 0, 0, 0, false
	}
	denomValue, minDen = 0, 0
	for i := 0; i < len(right); i++ {
		c := right[i]
		if c >= '0' && c <= '9' {
			continue
		}
		if c == '?' {
			minDen++
			continue
		}
		return 0, 0, 0, 0, false
	}
	if minDen < len(right) {
		v, err := strconv.Atoi(right)
		if err != nil || v <= 0 {
			return 0, 0, 0, 0, false
		}
		denomValue = v
	} else if minDen == 0 {
		minDen = 1
	}
	left := strings.TrimSpace(s[:slash])
	if left == "" {
		return 0, 0, 0, 0, false
	}
	// The numerator is the trailing run of '?' in the left side.
	i := len(left)
	for i > 0 && left[i-1] == '?' {
		i--
	}
	minNum = len(left) - i
	if minNum == 0 {
		return 0, 0, 0, 0, false
	}
	intPart := strings.TrimSpace(left[:i])
	for j := 0; j < len(intPart); j++ {
		switch intPart[j] {
		case '0':
			minInt++
		case '#', '?', ',', ' ':
		default:
			return 0, 0, 0, 0, false
		}
	}
	return minInt, minNum, minDen, denomValue, true
}

// formatSectionStyle renders one Excel number-format section as an ODS data
// style element body.
func formatSectionStyle(sec string) (odsDataStyleSection, bool) {
	if strings.TrimSpace(sec) == "" {
		return emptyODSDataSection(), true
	}
	if grouping, minInt, minDec, decimals, exp, forced, ok := parseScientificPattern(sec); ok {
		var b strings.Builder
		fmt.Fprintf(&b, `<number:scientific-number number:decimal-places="%d" number:min-decimal-places="%d" number:min-integer-digits="%d" number:min-exponent-digits="%d" number:forced-exponent-sign="%t"`,
			decimals, minDec, minInt, exp, forced)
		if grouping {
			b.WriteString(` number:grouping="true"`)
		}
		b.WriteString("/>")
		return odsDataStyleSection{kind: "number-style", body: b.String()}, true
	}
	if minInt, minNum, minDen, denomValue, ok := parseFractionPattern(sec); ok {
		var b strings.Builder
		fmt.Fprintf(&b, `<number:fraction number:min-integer-digits="%d" number:min-numerator-digits="%d" number:min-denominator-digits="%d"`,
			minInt, minNum, minDen)
		if denomValue > 0 {
			fmt.Fprintf(&b, ` number:denominator-value="%d"`, denomValue)
		}
		b.WriteString("/>")
		return odsDataStyleSection{kind: "number-style", body: b.String()}, true
	}
	dateMode := format.IsDatePattern(sec) || hasElapsedFormatToken(sec)
	toks := disambiguateMinuteTokens(tokenizeExcelFormat(sec, dateMode))

	var body strings.Builder
	hasNum := false
	hasPercent := false
	hasText := false
	hasDatePart := false
	hasTimePart := false
	hasElapsed := false

	for _, tok := range toks {
		switch tok.kind {
		case 't':
			if tok.text != "" {
				body.WriteString("<number:text>" + escXML(tok.text) + "</number:text>")
			}
		case 'p':
			hasPercent = true
			body.WriteString("<number:text>%</number:text>")
		case 'T':
			hasText = true
			body.WriteString("<number:text-content/>")
		case 'n':
			hasNum = true
			grouping, minInt, minDec, decimals := parseExcelNumberPattern(tok.pat)
			body.WriteString(numberElementXML(grouping, minInt, minDec, decimals))
		case 'y':
			hasDatePart = true
			style := "long"
			if tok.n == 2 {
				style = "short"
			}
			body.WriteString(`<number:year number:style="` + style + `"/>`)
		case 'm':
			if tok.elapsed {
				hasTimePart = true
				hasElapsed = true
				style := "short"
				if tok.n >= 2 {
					style = "long"
				}
				body.WriteString(`<number:minutes number:style="` + style + `"/>`)
				break
			}
			hasDatePart = true
			switch {
			case tok.n >= 3:
				style := "short"
				if tok.n >= 4 {
					style = "long"
				}
				body.WriteString(`<number:month number:textual="true" number:style="` + style + `"/>`)
			case tok.n == 2:
				body.WriteString(`<number:month number:style="long"/>`)
			default:
				body.WriteString(`<number:month number:style="short"/>`)
			}
		case 'd':
			hasDatePart = true
			switch {
			case tok.n >= 4:
				body.WriteString(`<number:day-of-week number:style="long"/>`)
			case tok.n == 3:
				body.WriteString(`<number:day-of-week number:style="short"/>`)
			case tok.n == 2:
				body.WriteString(`<number:day number:style="long"/>`)
			default:
				body.WriteString(`<number:day number:style="short"/>`)
			}
		case 'h':
			hasTimePart = true
			if tok.elapsed {
				hasElapsed = true
			}
			style := "short"
			if tok.n >= 2 {
				style = "long"
			}
			body.WriteString(`<number:hours number:style="` + style + `"/>`)
		case 'i':
			hasTimePart = true
			if tok.elapsed {
				hasElapsed = true
			}
			style := "short"
			if tok.n >= 2 {
				style = "long"
			}
			body.WriteString(`<number:minutes number:style="` + style + `"/>`)
		case 's':
			hasTimePart = true
			if tok.elapsed {
				hasElapsed = true
			}
			style := "short"
			if tok.n >= 2 {
				style = "long"
			}
			attr := ""
			if tok.dec > 0 {
				attr = fmt.Sprintf(` number:decimal-places="%d"`, tok.dec)
			}
			body.WriteString(`<number:seconds number:style="` + style + `"` + attr + `/>`)
		case 'a':
			hasTimePart = true
			body.WriteString(`<number:am-pm/>`)
		}
	}

	kind := ""
	switch {
	case hasDatePart:
		kind = "date-style"
	case hasTimePart:
		kind = "time-style"
	case hasPercent:
		kind = "percentage-style"
	case hasText && !hasNum:
		kind = "text-style"
	case hasNum:
		kind = "number-style"
	default:
		if body.Len() == 0 {
			return odsDataStyleSection{}, false
		}
		kind = "number-style"
	}
	if body.Len() == 0 {
		return odsDataStyleSection{}, false
	}
	section := odsDataStyleSection{kind: kind, body: body.String()}
	if hasElapsed && kind == "time-style" {
		section.rootAttrs = ` number:truncate-on-overflow="false"`
	}
	return section, true
}
