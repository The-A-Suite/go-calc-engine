package engine

import (
	"encoding/xml"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// ColorRefKind identifies an optional OOXML color reference stored alongside
// a resolved #RRGGBB style color.
type ColorRefKind uint8

const (
	// ColorRefNone means the color is written as resolved RGB.
	ColorRefNone ColorRefKind = iota
	// ColorRefTheme references the workbook theme palette by index + tint.
	ColorRefTheme
	// ColorRefIndexed references the OOXML indexed color palette by index + tint.
	ColorRefIndexed
)

// ColorRef keeps a theme or indexed color reference so style edits preserve
// the original OOXML reference instead of rewriting it as resolved RGB.
type ColorRef struct {
	Kind  ColorRefKind
	Index int
	Tint  float64
}

func normalizeColorRef(ref ColorRef) (ColorRef, error) {
	switch ref.Kind {
	case ColorRefNone:
		return ColorRef{}, nil
	case ColorRefTheme:
		if ref.Index < 0 || ref.Index > 11 {
			return ColorRef{}, fmt.Errorf("engine: theme color index %d out of range", ref.Index)
		}
	case ColorRefIndexed:
		if ref.Index < 0 || ref.Index > 63 {
			return ColorRef{}, fmt.Errorf("engine: indexed color %d out of range", ref.Index)
		}
	default:
		return ColorRef{}, fmt.Errorf("engine: invalid color reference kind %d", ref.Kind)
	}
	if math.IsNaN(ref.Tint) || math.IsInf(ref.Tint, 0) {
		return ColorRef{}, fmt.Errorf("engine: invalid color tint")
	}
	if ref.Tint < -1 {
		ref.Tint = -1
	} else if ref.Tint > 1 {
		ref.Tint = 1
	}
	if ref.Tint == 0 {
		ref.Tint = 0
	}
	return ref, nil
}

// NamedCellStyle describes one <cellStyle> entry in styles.xml. It names a
// base style (cellStyleXfs index) and optional built-in style id.
type NamedCellStyle struct {
	Name          string
	XfID          uint32
	BuiltinID     int
	HasBuiltinID  bool
	CustomBuiltin bool
}

func (s NamedCellStyle) clone() NamedCellStyle { return s }

// StyleApplyFlags records the apply* flags on an imported cell xf that control
// which component groups override the linked base style.
type StyleApplyFlags struct {
	NumberFormat bool
	Font         bool
	Fill         bool
	Border       bool
	Alignment    bool
	Protection   bool
}

// CellStyleLink describes how an imported cell xf inherits from cellStyleXfs.
type CellStyleLink struct {
	BaseXfID uint32
	HasBase  bool
	Apply    StyleApplyFlags
}

// BorderLine describes one cell border edge.
type BorderLine struct {
	Style    string   // thin, medium, thick, dashed, dotted, double, ...
	Color    string   // optional #RRGGBB/#AARRGGBB
	ColorRef ColorRef // optional theme/indexed reference preserved on write
}

// CellBorders groups the modeled border edges of a cell style.
type CellBorders struct {
	Top, Bottom, Left, Right BorderLine
	Diagonal                 BorderLine
	DiagonalUp               bool
	DiagonalDown             bool
}

// CellStyleSpec is a modeled cell style that can be authored headlessly and
// written to .xlsx styles.xml (fonts, fills/patterns, borders, alignment,
// number format, and protection). It is independent of imported style indices.
// Unlocked emits <protection locked="0"/> (Excel's default is locked) and
// Hidden emits <protection hidden="1"/> for hidden formulas.
// FontColorRef/FillColorRef/FillBgColorRef and border ColorRefs preserve
// imported theme/indexed references.
type CellStyleSpec struct {
	NumberFormat   string
	FontName       string // empty writes Calibri
	Bold           bool
	Italic         bool
	Underline      bool
	Strike         bool
	VertAlign      string // "", "superscript", "subscript"
	FontSize       float64
	FontColor      string
	FontColorRef   ColorRef
	FillPattern    string // "", "none", "solid", "gray125", ...
	FillColor      string // pattern foreground color (solid fill color)
	FillColorRef   ColorRef
	FillBgColor    string // pattern background color
	FillBgColorRef ColorRef
	HAlign         string // left, center, right, general, justify
	VAlign         string // top, center, bottom
	WrapText       bool
	TextRotation   int // 0..180 or 255 (vertical)
	Indent         int // 0..250
	ShrinkToFit    bool
	Borders        CellBorders
	Unlocked       bool
	Hidden         bool
}

func (s CellStyleSpec) isZero() bool {
	return s == (CellStyleSpec{})
}

func normalizeStyleColor(s string) (string, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return "", nil
	}
	raw = strings.TrimPrefix(raw, "#")
	raw = strings.ToUpper(raw)
	switch len(raw) {
	case 3:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	case 6:
	case 8:
	default:
		return "", fmt.Errorf("engine: invalid color %q", s)
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'F')) {
			return "", fmt.Errorf("engine: invalid color %q", s)
		}
	}
	return "#" + raw, nil
}

func normalizeBorderLine(b BorderLine) (BorderLine, error) {
	style := strings.TrimSpace(b.Style)
	if style == "" {
		return BorderLine{}, nil
	}
	allowed := map[string]string{
		"thin": "thin", "medium": "medium", "thick": "thick",
		"dashed": "dashed", "dotted": "dotted", "double": "double",
		"hair": "hair", "mediumdashed": "mediumDashed",
		"dashdot": "dashDot", "mediumdashdot": "mediumDashDot",
		"dashdotdot": "dashDotDot", "mediumdashdotdot": "mediumDashDotDot",
		"slantdashdot": "slantDashDot",
	}
	norm, ok := allowed[strings.ToLower(strings.ReplaceAll(style, "_", ""))]
	if !ok {
		return BorderLine{}, fmt.Errorf("engine: invalid border style %q", b.Style)
	}
	color, err := normalizeStyleColor(b.Color)
	if err != nil {
		return BorderLine{}, err
	}
	ref, err := normalizeColorRef(b.ColorRef)
	if err != nil {
		return BorderLine{}, err
	}
	return BorderLine{Style: norm, Color: color, ColorRef: ref}, nil
}

func normalizeCellStyleSpec(spec CellStyleSpec) (CellStyleSpec, error) {
	if spec.NumberFormat == "General" {
		spec.NumberFormat = ""
	}
	spec.FontName = strings.TrimSpace(spec.FontName)
	if spec.FontSize != 0 {
		if math.IsNaN(spec.FontSize) || math.IsInf(spec.FontSize, 0) || spec.FontSize < 1 || spec.FontSize > 409 {
			return CellStyleSpec{}, fmt.Errorf("engine: invalid font size %v", spec.FontSize)
		}
	}
	switch strings.ToLower(strings.TrimSpace(spec.VertAlign)) {
	case "", "baseline":
		spec.VertAlign = ""
	case "superscript", "subscript":
		spec.VertAlign = strings.ToLower(strings.TrimSpace(spec.VertAlign))
	default:
		return CellStyleSpec{}, fmt.Errorf("engine: invalid font vertical alignment %q", spec.VertAlign)
	}
	var err error
	if spec.FontColor, err = normalizeStyleColor(spec.FontColor); err != nil {
		return CellStyleSpec{}, err
	}
	if spec.FillColor, err = normalizeStyleColor(spec.FillColor); err != nil {
		return CellStyleSpec{}, err
	}
	if spec.FillBgColor, err = normalizeStyleColor(spec.FillBgColor); err != nil {
		return CellStyleSpec{}, err
	}
	if spec.FontColorRef, err = normalizeColorRef(spec.FontColorRef); err != nil {
		return CellStyleSpec{}, err
	}
	if spec.FillColorRef, err = normalizeColorRef(spec.FillColorRef); err != nil {
		return CellStyleSpec{}, err
	}
	if spec.FillBgColorRef, err = normalizeColorRef(spec.FillBgColorRef); err != nil {
		return CellStyleSpec{}, err
	}
	pattern, ok := normalizeFillPattern(spec.FillPattern)
	if !ok {
		return CellStyleSpec{}, fmt.Errorf("engine: invalid fill pattern %q", spec.FillPattern)
	}
	spec.FillPattern = pattern
	switch strings.ToLower(strings.TrimSpace(spec.HAlign)) {
	case "":
		spec.HAlign = ""
	case "left", "center", "right", "general", "justify":
		spec.HAlign = strings.ToLower(strings.TrimSpace(spec.HAlign))
	default:
		return CellStyleSpec{}, fmt.Errorf("engine: invalid horizontal alignment %q", spec.HAlign)
	}
	switch strings.ToLower(strings.TrimSpace(spec.VAlign)) {
	case "":
		spec.VAlign = ""
	case "top", "center", "bottom":
		spec.VAlign = strings.ToLower(strings.TrimSpace(spec.VAlign))
	default:
		return CellStyleSpec{}, fmt.Errorf("engine: invalid vertical alignment %q", spec.VAlign)
	}
	if spec.TextRotation < 0 || (spec.TextRotation > 180 && spec.TextRotation != 255) {
		return CellStyleSpec{}, fmt.Errorf("engine: invalid text rotation %d", spec.TextRotation)
	}
	if spec.Indent < 0 || spec.Indent > 250 {
		return CellStyleSpec{}, fmt.Errorf("engine: invalid indent %d", spec.Indent)
	}
	if spec.Borders.Top, err = normalizeBorderLine(spec.Borders.Top); err != nil {
		return CellStyleSpec{}, err
	}
	if spec.Borders.Bottom, err = normalizeBorderLine(spec.Borders.Bottom); err != nil {
		return CellStyleSpec{}, err
	}
	if spec.Borders.Left, err = normalizeBorderLine(spec.Borders.Left); err != nil {
		return CellStyleSpec{}, err
	}
	if spec.Borders.Right, err = normalizeBorderLine(spec.Borders.Right); err != nil {
		return CellStyleSpec{}, err
	}
	if spec.Borders.Diagonal, err = normalizeBorderLine(spec.Borders.Diagonal); err != nil {
		return CellStyleSpec{}, err
	}
	return spec, nil
}

var fillPatternNames = map[string]string{
	"": "", "none": "", "solid": "solid", "mediumgray": "mediumGray",
	"darkgray": "darkGray", "lightgray": "lightGray",
	"darkhorizontal": "darkHorizontal", "darkvertical": "darkVertical",
	"darkdown": "darkDown", "darkup": "darkUp",
	"darkgrid": "darkGrid", "darktrellis": "darkTrellis",
	"lighthorizontal": "lightHorizontal", "lightvertical": "lightVertical",
	"lightdown": "lightDown", "lightup": "lightUp",
	"lightgrid": "lightGrid", "lighttrellis": "lightTrellis",
	"gray125": "gray125", "gray0625": "gray0625",
}

func normalizeFillPattern(pattern string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(pattern))
	norm, ok := fillPatternNames[key]
	if !ok {
		return "", false
	}
	return norm, true
}

func (wb *Workbook) nextStyleSpecIndexLocked() uint32 {
	base := uint32(len(wb.styleFormats))
	if base == 0 {
		base = 1
	}
	var maxIdx int64 = -1
	for idx := range wb.styleSpecs {
		if int64(idx) > maxIdx {
			maxIdx = int64(idx)
		}
	}
	if maxIdx+1 >= int64(base) {
		return uint32(maxIdx + 1)
	}
	return base
}

// SetCellStyleSpec authors a modeled cell style and assigns it to coord. A
// zero spec clears the cell's style back to default. It returns the assigned
// style index.
func (wb *Workbook) SetCellStyleSpec(c cell.Coord, spec CellStyleSpec) (uint32, error) {
	norm, err := normalizeCellStyleSpec(spec)
	if err != nil {
		return 0, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkCellFormatEditableLocked(c); err != nil {
		return 0, err
	}
	c = wb.mergeAnchorLocked(c)
	preStyle := wb.cellStyles[c]
	if norm.isZero() {
		var delta *styleDelta
		if wb.undoEnabled {
			delta = &styleDelta{cells: []cellStyleChange{{coord: c, pre: preStyle, post: 0}}}
		}
		delete(wb.cellStyles, c)
		wb.markStyleDirtyLocked()
		wb.publishLocked()
		wb.commitStyleDeltaLocked("SetCellStyleSpec", delta)
		return 0, nil
	}
	style, created := wb.styleIndexForSpecLocked(norm)
	var delta *styleDelta
	if wb.undoEnabled {
		delta = &styleDelta{cells: []cellStyleChange{{coord: c, pre: preStyle, post: style}}}
		if created {
			delta.specs = []styleSpecChange{{style: style, hasPost: true, post: norm}}
		}
	}
	wb.cellStyles[c] = style
	wb.markStyleDirtyLocked()
	wb.publishLocked()
	wb.commitStyleDeltaLocked("SetCellStyleSpec", delta)
	return style, nil
}

// StyleSpecResolver computes the modeled style a rectangle style pass assigns
// to one cell. existing is the cell's current modeled style (zero when the
// cell has no modeled style).
type StyleSpecResolver func(coord cell.Coord, existing CellStyleSpec) CellStyleSpec

// SetCellStyleSpecRect authors modeled cell styles for every cell in the
// inclusive rectangle on sheet as a single publish and one undo record. It is
// the bulk counterpart of SetCellStyleSpec for range formatting: resolve is
// called once per cell with that cell's current modeled style, and a returned
// zero spec clears the cell's style. Merged cells resolve to their anchor. No
// cell is changed when any cell in the rectangle rejects formatting or the
// resolver returns an invalid spec. It returns the number of cells styled.
func (wb *Workbook) SetCellStyleSpecRect(sheet uint16, r1, c1, r2, c2 uint32, resolve StyleSpecResolver) (int, error) {
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
		return 0, fmt.Errorf("engine: style rectangle out of bounds")
	}
	if resolve == nil {
		return 0, fmt.Errorf("engine: nil style resolver")
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheetPermissionLocked(sheet, permFormatCells); err != nil {
		return 0, err
	}
	for r := r1; r <= r2; r++ {
		for c := c1; c <= c2; c++ {
			if wb.rangeProtectedLocked(cell.MakeCoord(sheet, r, c)) {
				return 0, ErrRangeProtected
			}
		}
	}
	type rectStyle struct {
		coord cell.Coord
		style uint32 // 0 clears the cell's modeled style
	}
	assignments := make([]rectStyle, 0, int(uint64(r2-r1+1)*uint64(c2-c1+1)))
	known := make(map[CellStyleSpec]uint32, len(wb.styleSpecs))
	takenIdx := make(map[uint32]bool, len(wb.styleSpecs)+1)
	for idx, spec := range wb.styleSpecs {
		takenIdx[idx] = true
		if _, dup := known[spec]; !dup {
			known[spec] = idx
		}
	}
	nextIdx := wb.nextStyleSpecIndexLocked()
	var newStyles map[uint32]CellStyleSpec
	for r := r1; r <= r2; r++ {
		for c := c1; c <= c2; c++ {
			coord := cell.MakeCoord(sheet, r, c)
			anchor := wb.mergeAnchorLocked(coord)
			existing, _ := wb.styleSpecLocked(wb.effectiveStyleLocked(anchor))
			norm, err := normalizeCellStyleSpec(resolve(coord, existing))
			if err != nil {
				return 0, err
			}
			var style uint32
			if !norm.isZero() {
				idx, ok := known[norm]
				if !ok {
					for takenIdx[nextIdx] {
						nextIdx++
					}
					idx = nextIdx
					nextIdx++
					takenIdx[idx] = true
					known[norm] = idx
					if newStyles == nil {
						newStyles = make(map[uint32]CellStyleSpec)
					}
					newStyles[idx] = norm
				}
				style = idx
			}
			assignments = append(assignments, rectStyle{coord: anchor, style: style})
		}
	}
	var delta *styleDelta
	if wb.undoEnabled {
		delta = &styleDelta{cells: make([]cellStyleChange, 0, len(assignments))}
		for _, a := range assignments {
			delta.cells = append(delta.cells, cellStyleChange{coord: a.coord, pre: wb.cellStyles[a.coord], post: a.style})
		}
		if len(newStyles) > 0 {
			indices := make([]uint32, 0, len(newStyles))
			for idx := range newStyles {
				indices = append(indices, idx)
			}
			sort.Slice(indices, func(i, j int) bool { return indices[i] < indices[j] })
			delta.specs = make([]styleSpecChange, 0, len(indices))
			for _, idx := range indices {
				delta.specs = append(delta.specs, styleSpecChange{style: idx, hasPost: true, post: newStyles[idx]})
			}
		}
	}
	if len(newStyles) > 0 {
		if wb.styleSpecs == nil {
			wb.styleSpecs = make(map[uint32]CellStyleSpec, len(newStyles))
		}
		for idx, spec := range newStyles {
			wb.styleSpecs[idx] = spec
		}
	}
	if wb.cellStyles == nil && len(assignments) > 0 {
		wb.cellStyles = make(map[cell.Coord]uint32, len(assignments))
	}
	for _, a := range assignments {
		if a.style == 0 {
			delete(wb.cellStyles, a.coord)
		} else {
			wb.cellStyles[a.coord] = a.style
		}
	}
	wb.markStyleDirtyLocked()
	wb.publishLocked()
	wb.commitStyleDeltaLocked("SetCellStyleSpecRect", delta)
	return len(assignments), nil
}

// SetStyleSpec replaces a modeled style record at an existing style index.
// It edits imported cellXfs records in place (parser fonts/fills/borders and
// alignment are read back through StyleSpec) while authored style indices
// continue to append new definitions. The spec is normalized like
// SetCellStyleSpec; use an empty spec to model an unformatted record.
func (wb *Workbook) SetStyleSpec(style uint32, spec CellStyleSpec) error {
	norm, err := normalizeCellStyleSpec(spec)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.styleSpecs[style]; !ok && style != 0 && int(style) >= len(wb.styleFormats) {
		if _, ok := wb.importedStylesLocked().styleSpec(style); !ok {
			return fmt.Errorf("engine: style %d does not exist", style)
		}
	}
	pre := wb.beginFullEditLocked()
	if wb.styleSpecs == nil {
		wb.styleSpecs = make(map[uint32]CellStyleSpec)
	}
	wb.styleSpecs[style] = norm
	wb.markStyleDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetStyleSpec", pre)
	return nil
}

// StyleSpec returns a modeled style by index. Modeled overrides win; otherwise
// style records parsed from imported styles.xml are returned for non-zero
// indices.
func (wb *Workbook) StyleSpec(style uint32) (CellStyleSpec, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.styleSpecLocked(style)
}

func (wb *Workbook) styleSpecLocked(style uint32) (CellStyleSpec, bool) {
	if spec, ok := wb.styleSpecs[style]; ok {
		return spec, true
	}
	if style == 0 || len(wb.stylesXML) == 0 {
		return CellStyleSpec{}, false
	}
	return wb.importedStylesLocked().styleSpec(style)
}

// StyleSpecAt returns the modeled style that applies to coord, resolving a
// cell override first and then row/column defaults.
func (wb *Workbook) StyleSpecAt(coord cell.Coord) (CellStyleSpec, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.styleSpecLocked(wb.effectiveStyleLocked(coord))
}

// StyleSpec returns a modeled style by index on a snapshot.
func (s *Snapshot) StyleSpec(style uint32) (CellStyleSpec, bool) {
	return s.styleSpec(style)
}

func (s *Snapshot) styleSpec(style uint32) (CellStyleSpec, bool) {
	if spec, ok := s.StyleSpecs[style]; ok {
		return spec, true
	}
	return s.importedStyleSpec(style)
}

// importedStyleSpec resolves a cell style from the imported styles.xml table
// cached on the snapshot (or parses directly when the snapshot was built
// without a cache).
func (s *Snapshot) importedStyleSpec(style uint32) (CellStyleSpec, bool) {
	if style == 0 || len(s.StylesXML) == 0 {
		return CellStyleSpec{}, false
	}
	if s.importedStyles != nil {
		return s.importedStyles.styleSpec(style)
	}
	return parseImportedStyleSpec(s.StylesXML, s.StyleFormats, s.Theme, s.BaseStyleSpecs, style)
}

// StyleSpecAt returns the modeled style that applies to coord on a snapshot,
// resolving a cell override first and then row/column defaults.
func (s *Snapshot) StyleSpecAt(coord cell.Coord) (CellStyleSpec, bool) {
	return s.styleSpec(s.effectiveStyle(coord))
}

// BaseStyleSpec returns the cellStyleXfs base style at index. Modeled
// overrides win; otherwise the imported base xf is parsed.
func (wb *Workbook) BaseStyleSpec(index uint32) (CellStyleSpec, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if spec, ok := wb.baseStyleSpecs[index]; ok {
		return spec, true
	}
	return wb.importedStylesLocked().baseStyleSpec(index)
}

// BaseStyleSpec returns the base style at index on a snapshot.
func (s *Snapshot) BaseStyleSpec(index uint32) (CellStyleSpec, bool) {
	if spec, ok := s.BaseStyleSpecs[index]; ok {
		return spec, true
	}
	if len(s.StylesXML) == 0 {
		return CellStyleSpec{}, false
	}
	if s.importedStyles != nil {
		return s.importedStyles.baseStyleSpec(index)
	}
	return parseImportedBaseStyleSpec(s.StylesXML, s.Theme, index)
}

func (wb *Workbook) baseStyleExistsLocked(index uint32) bool {
	if _, ok := wb.baseStyleSpecs[index]; ok {
		return true
	}
	if _, ok := wb.importedStylesLocked().baseStyleSpec(index); ok {
		return true
	}
	return index == 0 && len(strings.TrimSpace(string(wb.stylesXML))) == 0
}

// AddBaseStyleSpec appends a new modeled cellStyleXfs base style record and
// returns its index. The new record can be referenced by SetNamedCellStyle to
// author custom named cell styles.
func (wb *Workbook) AddBaseStyleSpec(spec CellStyleSpec) (uint32, error) {
	norm, err := normalizeCellStyleSpec(spec)
	if err != nil {
		return 0, err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	index := uint32(0)
	for wb.baseStyleExistsLocked(index) {
		index++
	}
	pre := wb.beginFullEditLocked()
	if wb.baseStyleSpecs == nil {
		wb.baseStyleSpecs = make(map[uint32]CellStyleSpec)
	}
	wb.baseStyleSpecs[index] = norm
	wb.importedStyles = nil
	wb.markStyleDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("AddBaseStyleSpec", pre)
	return index, nil
}

// SetBaseStyleSpec replaces a modeled cellStyleXfs base style record.
// Cell styles linked to that base inherit the updated components unless their
// apply* flag overrides the component group.
func (wb *Workbook) SetBaseStyleSpec(index uint32, spec CellStyleSpec) error {
	norm, err := normalizeCellStyleSpec(spec)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if !wb.baseStyleExistsLocked(index) {
		return fmt.Errorf("engine: base style %d does not exist", index)
	}
	pre := wb.beginFullEditLocked()
	if wb.baseStyleSpecs == nil {
		wb.baseStyleSpecs = make(map[uint32]CellStyleSpec)
	}
	wb.baseStyleSpecs[index] = norm
	wb.importedStyles = nil
	wb.markStyleDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetBaseStyleSpec", pre)
	return nil
}

func cloneNamedStyles(in []NamedCellStyle) []NamedCellStyle {
	if len(in) == 0 {
		return nil
	}
	out := make([]NamedCellStyle, len(in))
	copy(out, in)
	return out
}

func (wb *Workbook) namedCellStylesLocked() []NamedCellStyle {
	if wb.namedStylesModeled {
		return cloneNamedStyles(wb.namedStyles)
	}
	return cloneNamedStyles(wb.importedStylesLocked().named)
}

// NamedCellStyles returns cellStyles entries: modeled overrides when present,
// otherwise entries parsed from the imported styles.xml.
func (wb *Workbook) NamedCellStyles() []NamedCellStyle {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.namedCellStylesLocked()
}

func findNamedCellStyle(styles []NamedCellStyle, name string) (NamedCellStyle, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return NamedCellStyle{}, false
	}
	for _, style := range styles {
		if strings.EqualFold(style.Name, name) {
			return style.clone(), true
		}
	}
	return NamedCellStyle{}, false
}

// NamedCellStyle looks up a named cell style case-insensitively.
func (wb *Workbook) NamedCellStyle(name string) (NamedCellStyle, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return findNamedCellStyle(wb.namedCellStylesLocked(), name)
}

// NamedCellStyles returns the snapshot's named cell styles.
func (s *Snapshot) NamedCellStyles() []NamedCellStyle {
	return cloneNamedStyles(s.NamedStyles)
}

// NamedCellStyle looks up a named cell style on a snapshot.
func (s *Snapshot) NamedCellStyle(name string) (NamedCellStyle, bool) {
	return findNamedCellStyle(s.NamedStyles, name)
}

// SetNamedCellStyle adds or replaces a named cell style by case-insensitive
// name. XfID must reference an existing cellStyleXfs base style.
func (wb *Workbook) SetNamedCellStyle(style NamedCellStyle) error {
	name := strings.TrimSpace(style.Name)
	if name == "" {
		return fmt.Errorf("engine: named cell style requires a name")
	}
	if style.HasBuiltinID && style.BuiltinID < 0 {
		return fmt.Errorf("engine: invalid builtin style id %d", style.BuiltinID)
	}
	style.Name = name
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if !wb.baseStyleExistsLocked(style.XfID) {
		return fmt.Errorf("engine: base style %d does not exist", style.XfID)
	}
	pre := wb.beginFullEditLocked()
	if !wb.namedStylesModeled {
		wb.namedStyles = wb.namedCellStylesLocked()
		if len(wb.namedStyles) == 0 && len(strings.TrimSpace(string(wb.stylesXML))) == 0 {
			wb.namedStyles = []NamedCellStyle{{
				Name: "Normal", XfID: 0, BuiltinID: 0, HasBuiltinID: true,
			}}
		}
		wb.namedStylesModeled = true
	}
	replaced := false
	for i := range wb.namedStyles {
		if strings.EqualFold(wb.namedStyles[i].Name, name) {
			wb.namedStyles[i] = style.clone()
			replaced = true
			break
		}
	}
	if !replaced {
		wb.namedStyles = append(wb.namedStyles, style.clone())
	}
	wb.markStyleDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetNamedCellStyle", pre)
	return nil
}

// DeleteNamedCellStyle removes a named cell style by case-insensitive name.
func (wb *Workbook) DeleteNamedCellStyle(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	styles := wb.namedCellStylesLocked()
	idx := -1
	for i := range styles {
		if strings.EqualFold(styles[i].Name, name) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	pre := wb.beginFullEditLocked()
	wb.namedStylesModeled = true
	next := make([]NamedCellStyle, 0, len(styles)-1)
	next = append(next, styles[:idx]...)
	next = append(next, styles[idx+1:]...)
	wb.namedStyles = next
	wb.markStyleDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteNamedCellStyle", pre)
	return true
}

// CellStyleLink returns the imported cellXfs base-style link and apply flags
// for a style index.
func (wb *Workbook) CellStyleLink(style uint32) (CellStyleLink, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return parseImportedStyleLink(wb.stylesXML, style)
}

// CellStyleLink returns the base-style link for a style index on a snapshot.
func (s *Snapshot) CellStyleLink(style uint32) (CellStyleLink, bool) {
	return parseImportedStyleLink(s.StylesXML, style)
}

type importedStyleSheet struct {
	NumFmts struct {
		NumFmt []importedNumFmt `xml:"numFmt"`
	} `xml:"numFmts"`
	Fonts struct {
		Font []importedFont `xml:"font"`
	} `xml:"fonts"`
	Fills struct {
		Fill []importedFill `xml:"fill"`
	} `xml:"fills"`
	Borders struct {
		Border []importedBorder `xml:"border"`
	} `xml:"borders"`
	CellStyleXfs struct {
		Xf []importedXf `xml:"xf"`
	} `xml:"cellStyleXfs"`
	CellXfs struct {
		Xf []importedXf `xml:"xf"`
	} `xml:"cellXfs"`
	CellStyles struct {
		CellStyle []importedCellStyle `xml:"cellStyle"`
	} `xml:"cellStyles"`
	Colors struct {
		IndexedColors struct {
			RGBColor []importedIndexedColor `xml:"rgbColor"`
		} `xml:"indexedColors"`
	} `xml:"colors"`
}

type importedNumFmt struct {
	ID   int    `xml:"numFmtId,attr"`
	Code string `xml:"formatCode,attr"`
}

type importedCellStyle struct {
	Name          string `xml:"name,attr"`
	XfID          uint32 `xml:"xfId,attr"`
	BuiltinID     *int   `xml:"builtinId,attr"`
	CustomBuiltin string `xml:"customBuiltin,attr"`
}

type importedIndexedColor struct {
	RGB string `xml:"rgb,attr"`
}

type importedFont struct {
	B         *struct{}     `xml:"b"`
	I         *struct{}     `xml:"i"`
	U         *struct{}     `xml:"u"`
	Strike    *struct{}     `xml:"strike"`
	VertAlign importedVal   `xml:"vertAlign"`
	Sz        importedVal   `xml:"sz"`
	Color     importedColor `xml:"color"`
	Name      importedVal   `xml:"name"`
}

type importedVal struct {
	Val string `xml:"val,attr"`
}

type importedColor struct {
	RGB     string `xml:"rgb,attr"`
	Theme   *int   `xml:"theme,attr"`
	Indexed *int   `xml:"indexed,attr"`
	Tint    string `xml:"tint,attr"`
}

type importedFill struct {
	PatternFill struct {
		PatternType string        `xml:"patternType,attr"`
		FgColor     importedColor `xml:"fgColor"`
		BgColor     importedColor `xml:"bgColor"`
	} `xml:"patternFill"`
}

type importedBorder struct {
	DiagonalUp   string             `xml:"diagonalUp,attr"`
	DiagonalDown string             `xml:"diagonalDown,attr"`
	Left         importedBorderEdge `xml:"left"`
	Right        importedBorderEdge `xml:"right"`
	Top          importedBorderEdge `xml:"top"`
	Bottom       importedBorderEdge `xml:"bottom"`
	Diagonal     importedBorderEdge `xml:"diagonal"`
}

type importedBorderEdge struct {
	Style string        `xml:"style,attr"`
	Color importedColor `xml:"color"`
}

type importedAlignment struct {
	Horizontal   string `xml:"horizontal,attr"`
	Vertical     string `xml:"vertical,attr"`
	WrapText     string `xml:"wrapText,attr"`
	TextRotation string `xml:"textRotation,attr"`
	Indent       string `xml:"indent,attr"`
	ShrinkToFit  string `xml:"shrinkToFit,attr"`
}

type importedProtection struct {
	Locked string `xml:"locked,attr"`
	Hidden string `xml:"hidden,attr"`
}

type importedXf struct {
	NumFmtID          int                `xml:"numFmtId,attr"`
	FontID            int                `xml:"fontId,attr"`
	FillID            int                `xml:"fillId,attr"`
	BorderID          int                `xml:"borderId,attr"`
	XfID              *int               `xml:"xfId,attr"`
	ApplyNumberFormat string             `xml:"applyNumberFormat,attr"`
	ApplyFont         string             `xml:"applyFont,attr"`
	ApplyFill         string             `xml:"applyFill,attr"`
	ApplyBorder       string             `xml:"applyBorder,attr"`
	ApplyAlignment    string             `xml:"applyAlignment,attr"`
	ApplyProtection   string             `xml:"applyProtection,attr"`
	Alignment         importedAlignment  `xml:"alignment"`
	Protection        importedProtection `xml:"protection"`
}

func importedRGBColor(rgb string) string {
	raw := strings.ToUpper(strings.TrimSpace(rgb))
	if len(raw) == 8 && strings.HasPrefix(raw, "FF") {
		raw = raw[2:]
	}
	out, err := normalizeStyleColor(raw)
	if err != nil {
		return ""
	}
	return out
}

type styleColorResolver struct {
	theme   Theme
	indexed [64]string
}

func newStyleColorResolver(theme Theme, doc *importedStyleSheet) styleColorResolver {
	indexed := defaultIndexedColors
	if doc != nil {
		for i, c := range doc.Colors.IndexedColors.RGBColor {
			if i >= len(indexed) {
				break
			}
			if norm := importedRGBColor(c.RGB); norm != "" {
				indexed[i] = norm
			}
		}
	}
	return styleColorResolver{theme: theme, indexed: indexed}
}

func importedColorTint(s string) float64 {
	tint := 0.0
	if raw := strings.TrimSpace(s); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			tint = v
		}
	}
	return tint
}

func (r styleColorResolver) resolveWithRef(c importedColor) (string, ColorRef) {
	if rgb := importedRGBColor(c.RGB); rgb != "" {
		return rgb, ColorRef{}
	}
	tint := importedColorTint(c.Tint)
	if c.Theme != nil {
		hex := r.theme.ResolveColor(*c.Theme, tint)
		var ref ColorRef
		if *c.Theme >= 0 && *c.Theme <= 11 {
			ref = ColorRef{Kind: ColorRefTheme, Index: *c.Theme, Tint: tint}
		}
		return hex, ref
	}
	if c.Indexed != nil {
		idx := *c.Indexed
		if idx >= 0 && idx < len(r.indexed) {
			base := r.indexed[idx]
			var hex string
			if base != "" {
				if tint == 0 {
					hex = base
				} else {
					hex = ApplyColorTint(base, tint)
				}
			}
			var ref ColorRef
			if idx <= 63 {
				ref = ColorRef{Kind: ColorRefIndexed, Index: idx, Tint: tint}
			}
			return hex, ref
		}
	}
	return "", ColorRef{}
}

func importedBool(v string) bool {
	s := strings.TrimSpace(v)
	return s == "1" || strings.EqualFold(s, "true")
}

var importedBuiltinNumFmt = map[int]string{
	0: "General", 1: "0", 2: "0.00", 3: "#,##0", 4: "#,##0.00",
	9: "0%", 10: "0.00%", 11: "0.00E+00", 12: "# ?/?", 13: "# ??/??",
	14: "mm-dd-yy", 15: "d-mmm-yy", 16: "d-mmm", 17: "mmm-yy",
	18: "h:mm AM/PM", 19: "h:mm:ss AM/PM", 20: "h:mm", 21: "h:mm:ss",
	22: "m/d/yy h:mm", 37: "#,##0 ;(#,##0)", 38: "#,##0 ;[Red](#,##0)",
	39: "#,##0.00;(#,##0.00)", 40: "#,##0.00;[Red](#,##0.00)",
	45: "mm:ss", 46: "[h]:mm:ss", 47: "mmss.0", 48: "##0.0E+0", 49: "@",
}

func importedApplyFlag(v string) bool {
	s := strings.TrimSpace(v)
	if s == "" {
		return true
	}
	return importedBool(s)
}

func importedStyleApplyFlags(xf importedXf) StyleApplyFlags {
	return StyleApplyFlags{
		NumberFormat: importedApplyFlag(xf.ApplyNumberFormat),
		Font:         importedApplyFlag(xf.ApplyFont),
		Fill:         importedApplyFlag(xf.ApplyFill),
		Border:       importedApplyFlag(xf.ApplyBorder),
		Alignment:    importedApplyFlag(xf.ApplyAlignment),
		Protection:   importedApplyFlag(xf.ApplyProtection),
	}
}

func parseImportedXfNumFmt(doc *importedStyleSheet, xf importedXf) string {
	for _, nf := range doc.NumFmts.NumFmt {
		if nf.ID == xf.NumFmtID {
			return strings.TrimSpace(nf.Code)
		}
	}
	return importedBuiltinNumFmt[xf.NumFmtID]
}

func parseImportedXfSpec(doc *importedStyleSheet, resolver styleColorResolver, numFmt string, xf importedXf) CellStyleSpec {
	var spec CellStyleSpec
	if code := strings.TrimSpace(numFmt); code != "" && !strings.EqualFold(code, "General") {
		spec.NumberFormat = code
	}
	if xf.FontID >= 0 && xf.FontID < len(doc.Fonts.Font) {
		f := doc.Fonts.Font[xf.FontID]
		spec.FontName = strings.TrimSpace(f.Name.Val)
		spec.Bold = f.B != nil
		spec.Italic = f.I != nil
		spec.Underline = f.U != nil
		spec.Strike = f.Strike != nil
		if v, ok := normalizeVertAlign(f.VertAlign.Val); ok {
			spec.VertAlign = v
		}
		if v, err := strconv.ParseFloat(strings.TrimSpace(f.Sz.Val), 64); err == nil &&
			!math.IsNaN(v) && !math.IsInf(v, 0) && v >= 1 && v <= 409 {
			spec.FontSize = v
		}
		spec.FontColor, spec.FontColorRef = resolver.resolveWithRef(f.Color)
	}
	if xf.FillID >= 0 && xf.FillID < len(doc.Fills.Fill) {
		fill := doc.Fills.Fill[xf.FillID]
		if pattern, ok := normalizeFillPattern(fill.PatternFill.PatternType); ok {
			spec.FillPattern = pattern
			if pattern != "" {
				spec.FillColor, spec.FillColorRef = resolver.resolveWithRef(fill.PatternFill.FgColor)
				spec.FillBgColor, spec.FillBgColorRef = resolver.resolveWithRef(fill.PatternFill.BgColor)
			}
		}
	}
	if xf.BorderID >= 0 && xf.BorderID < len(doc.Borders.Border) {
		b := doc.Borders.Border[xf.BorderID]
		spec.Borders = CellBorders{
			Left:         importedBorderLine(b.Left, resolver),
			Right:        importedBorderLine(b.Right, resolver),
			Top:          importedBorderLine(b.Top, resolver),
			Bottom:       importedBorderLine(b.Bottom, resolver),
			Diagonal:     importedBorderLine(b.Diagonal, resolver),
			DiagonalUp:   importedBool(b.DiagonalUp),
			DiagonalDown: importedBool(b.DiagonalDown),
		}
	}
	if v := strings.ToLower(strings.TrimSpace(xf.Alignment.Horizontal)); v != "" {
		spec.HAlign = v
	}
	if v := strings.ToLower(strings.TrimSpace(xf.Alignment.Vertical)); v != "" {
		spec.VAlign = v
	}
	spec.WrapText = importedBool(xf.Alignment.WrapText)
	if v, err := strconv.Atoi(strings.TrimSpace(xf.Alignment.TextRotation)); err == nil && (v >= 0 && v <= 180 || v == 255) {
		spec.TextRotation = v
	}
	if v, err := strconv.Atoi(strings.TrimSpace(xf.Alignment.Indent)); err == nil && v >= 0 && v <= 250 {
		spec.Indent = v
	}
	spec.ShrinkToFit = importedBool(xf.Alignment.ShrinkToFit)
	if v := strings.TrimSpace(xf.Protection.Locked); v != "" && !importedBool(v) {
		spec.Unlocked = true
	}
	spec.Hidden = importedBool(xf.Protection.Hidden)
	return spec
}

func normalizeVertAlign(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "baseline":
		return "", true
	case "superscript", "subscript":
		return strings.ToLower(strings.TrimSpace(v)), true
	default:
		return "", false
	}
}

func mergeInheritedStyle(base, cell CellStyleSpec, apply StyleApplyFlags) CellStyleSpec {
	out := base
	if apply.NumberFormat {
		out.NumberFormat = cell.NumberFormat
	}
	if apply.Font {
		out.FontName = cell.FontName
		out.Bold = cell.Bold
		out.Italic = cell.Italic
		out.Underline = cell.Underline
		out.Strike = cell.Strike
		out.VertAlign = cell.VertAlign
		out.FontSize = cell.FontSize
		out.FontColor = cell.FontColor
		out.FontColorRef = cell.FontColorRef
	}
	if apply.Fill {
		out.FillPattern = cell.FillPattern
		out.FillColor = cell.FillColor
		out.FillColorRef = cell.FillColorRef
		out.FillBgColor = cell.FillBgColor
		out.FillBgColorRef = cell.FillBgColorRef
	}
	if apply.Border {
		out.Borders = cell.Borders
	}
	if apply.Alignment {
		out.HAlign = cell.HAlign
		out.VAlign = cell.VAlign
		out.WrapText = cell.WrapText
		out.TextRotation = cell.TextRotation
		out.Indent = cell.Indent
		out.ShrinkToFit = cell.ShrinkToFit
	}
	if apply.Protection {
		out.Unlocked = cell.Unlocked
		out.Hidden = cell.Hidden
	}
	return out
}

// parseImportedStyleSpec decodes a non-zero cellXfs record from styles.xml
// into a CellStyleSpec, resolving RGB, theme+tint, and indexed colors and
// applying cellStyleXfs inheritance for components whose apply* flag is off.
func parseImportedStyleSpec(stylesXML []byte, formats []string, theme Theme, baseOverrides map[uint32]CellStyleSpec, style uint32) (CellStyleSpec, bool) {
	if style == 0 || len(strings.TrimSpace(string(stylesXML))) == 0 {
		return CellStyleSpec{}, false
	}
	var doc importedStyleSheet
	if err := xml.Unmarshal(stylesXML, &doc); err != nil {
		return CellStyleSpec{}, false
	}
	return importedStyleSpecFromDoc(&doc, newStyleColorResolver(theme, &doc), formats, baseOverrides, style)
}

// importedStyleSpecFromDoc resolves one cellXfs record from an already decoded
// styles document.
func importedStyleSpecFromDoc(doc *importedStyleSheet, resolver styleColorResolver, formats []string, baseOverrides map[uint32]CellStyleSpec, style uint32) (CellStyleSpec, bool) {
	if style == 0 || int(style) >= len(doc.CellXfs.Xf) {
		return CellStyleSpec{}, false
	}
	xf := doc.CellXfs.Xf[style]
	numFmt := ""
	if int(style) < len(formats) {
		numFmt = formats[style]
	}
	if strings.TrimSpace(numFmt) == "" {
		numFmt = parseImportedXfNumFmt(doc, xf)
	}
	cellSpec := parseImportedXfSpec(doc, resolver, numFmt, xf)
	spec := cellSpec
	if xf.XfID != nil && *xf.XfID >= 0 && *xf.XfID < len(doc.CellStyleXfs.Xf) {
		baseIndex := uint32(*xf.XfID)
		baseSpec, ok := baseOverrides[baseIndex]
		if !ok {
			baseXf := doc.CellStyleXfs.Xf[*xf.XfID]
			baseSpec = parseImportedXfSpec(doc, resolver, parseImportedXfNumFmt(doc, baseXf), baseXf)
		}
		spec = mergeInheritedStyle(baseSpec, cellSpec, importedStyleApplyFlags(xf))
	}
	if norm, err := normalizeCellStyleSpec(spec); err == nil {
		spec = norm
	}
	return spec, true
}

// parseImportedBaseStyleSpec decodes a cellStyleXfs broad style record.
func parseImportedBaseStyleSpec(stylesXML []byte, theme Theme, index uint32) (CellStyleSpec, bool) {
	if len(strings.TrimSpace(string(stylesXML))) == 0 {
		return CellStyleSpec{}, false
	}
	var doc importedStyleSheet
	if err := xml.Unmarshal(stylesXML, &doc); err != nil {
		return CellStyleSpec{}, false
	}
	return importedBaseStyleSpecFromDoc(&doc, newStyleColorResolver(theme, &doc), index)
}

// importedBaseStyleSpecFromDoc resolves one cellStyleXfs record from an
// already decoded styles document.
func importedBaseStyleSpecFromDoc(doc *importedStyleSheet, resolver styleColorResolver, index uint32) (CellStyleSpec, bool) {
	if int(index) >= len(doc.CellStyleXfs.Xf) {
		return CellStyleSpec{}, false
	}
	xf := doc.CellStyleXfs.Xf[index]
	spec := parseImportedXfSpec(doc, resolver, parseImportedXfNumFmt(doc, xf), xf)
	if norm, err := normalizeCellStyleSpec(spec); err == nil {
		spec = norm
	}
	return spec, true
}

// importedStyleCache holds the cellXfs and cellStyleXfs specs decoded once from
// xl/styles.xml. Sheets with imported styles resolve every visible cell through
// this table instead of re-decoding the whole styles document per lookup.
// Caches are immutable once built; invalidating wb.importedStyles builds a new
// cache so previously published snapshots keep their table.
type importedStyleCache struct {
	specs map[uint32]CellStyleSpec
	base  map[uint32]CellStyleSpec
	named []NamedCellStyle
}

func (c *importedStyleCache) styleSpec(style uint32) (CellStyleSpec, bool) {
	if c == nil || style == 0 {
		return CellStyleSpec{}, false
	}
	spec, ok := c.specs[style]
	return spec, ok
}

func (c *importedStyleCache) baseStyleSpec(index uint32) (CellStyleSpec, bool) {
	if c == nil {
		return CellStyleSpec{}, false
	}
	spec, ok := c.base[index]
	return spec, ok
}

// buildImportedStyleCache decodes stylesXML once and pre-resolves every
// non-zero cellXfs record and every cellStyleXfs record. A malformed or empty
// document yields an empty cache, matching the per-lookup parser.
func buildImportedStyleCache(stylesXML []byte, formats []string, theme Theme, baseOverrides map[uint32]CellStyleSpec) *importedStyleCache {
	cache := &importedStyleCache{
		specs: make(map[uint32]CellStyleSpec),
		base:  make(map[uint32]CellStyleSpec),
	}
	if len(strings.TrimSpace(string(stylesXML))) == 0 {
		return cache
	}
	var doc importedStyleSheet
	if err := xml.Unmarshal(stylesXML, &doc); err != nil {
		return cache
	}
	resolver := newStyleColorResolver(theme, &doc)
	cache.named = namedCellStylesFromDoc(&doc)
	for i := range doc.CellStyleXfs.Xf {
		if spec, ok := importedBaseStyleSpecFromDoc(&doc, resolver, uint32(i)); ok {
			cache.base[uint32(i)] = spec
		}
	}
	for i := range doc.CellXfs.Xf {
		if i == 0 {
			continue
		}
		if spec, ok := importedStyleSpecFromDoc(&doc, resolver, formats, baseOverrides, uint32(i)); ok {
			cache.specs[uint32(i)] = spec
		}
	}
	return cache
}

// importedStylesLocked returns the parsed imported styles table, decoding
// styles.xml on first use after any invalidation.
func (wb *Workbook) importedStylesLocked() *importedStyleCache {
	if wb.importedStyles == nil {
		wb.importedStyles = buildImportedStyleCache(wb.stylesXML, wb.styleFormats, wb.theme, wb.baseStyleSpecs)
	}
	return wb.importedStyles
}

func parseImportedStyleLink(stylesXML []byte, style uint32) (CellStyleLink, bool) {
	if len(strings.TrimSpace(string(stylesXML))) == 0 {
		return CellStyleLink{}, false
	}
	var doc importedStyleSheet
	if err := xml.Unmarshal(stylesXML, &doc); err != nil {
		return CellStyleLink{}, false
	}
	if int(style) >= len(doc.CellXfs.Xf) {
		return CellStyleLink{}, false
	}
	xf := doc.CellXfs.Xf[style]
	link := CellStyleLink{Apply: importedStyleApplyFlags(xf)}
	if xf.XfID != nil && *xf.XfID >= 0 && *xf.XfID < len(doc.CellStyleXfs.Xf) {
		link.HasBase = true
		link.BaseXfID = uint32(*xf.XfID)
	}
	return link, true
}

func parseNamedCellStyles(stylesXML []byte) []NamedCellStyle {
	if len(strings.TrimSpace(string(stylesXML))) == 0 {
		return nil
	}
	var doc importedStyleSheet
	if err := xml.Unmarshal(stylesXML, &doc); err != nil {
		return nil
	}
	return namedCellStylesFromDoc(&doc)
}

func namedCellStylesFromDoc(doc *importedStyleSheet) []NamedCellStyle {
	if len(doc.CellStyles.CellStyle) == 0 {
		return nil
	}
	out := make([]NamedCellStyle, 0, len(doc.CellStyles.CellStyle))
	for _, cs := range doc.CellStyles.CellStyle {
		name := strings.TrimSpace(cs.Name)
		if name == "" {
			continue
		}
		ns := NamedCellStyle{
			Name:          name,
			XfID:          cs.XfID,
			CustomBuiltin: importedBool(cs.CustomBuiltin),
		}
		if cs.BuiltinID != nil {
			ns.HasBuiltinID = true
			ns.BuiltinID = *cs.BuiltinID
		}
		out = append(out, ns)
	}
	return out
}

// importedUnlockedStylesLocked reports which imported style indices unlock
// their cells for a range-style scan, honoring inherited cellStyleXfs
// protection. Authored styleSpecs win in the caller.
func (wb *Workbook) importedUnlockedStylesLocked() map[uint32]bool {
	cache := wb.importedStylesLocked()
	var out map[uint32]bool
	for idx, spec := range cache.specs {
		if spec.Unlocked {
			if out == nil {
				out = make(map[uint32]bool)
			}
			out[idx] = true
		}
	}
	return out
}

// cellUnlockedWithSetLocked reports whether a cell's style is unlocked using a
// precomputed imported-style unlock set.
func (wb *Workbook) cellUnlockedWithSetLocked(c cell.Coord, imported map[uint32]bool) bool {
	style := wb.effectiveStyleLocked(c)
	if spec, ok := wb.styleSpecs[style]; ok {
		return spec.Unlocked
	}
	if style == 0 {
		return false
	}
	return imported[style]
}

// cellUnlockedLocked reports whether a cell's style marks it unlocked.
func (wb *Workbook) cellUnlockedLocked(c cell.Coord) bool {
	style := wb.effectiveStyleLocked(c)
	if spec, ok := wb.styleSpecs[style]; ok {
		return spec.Unlocked
	}
	if style == 0 || len(wb.stylesXML) == 0 {
		return false
	}
	if spec, ok := wb.importedStylesLocked().styleSpec(style); ok {
		return spec.Unlocked
	}
	return false
}

// cellFormulaHiddenLocked reports whether a cell's style hides its formula.
func (wb *Workbook) cellFormulaHiddenLocked(c cell.Coord) bool {
	style := wb.effectiveStyleLocked(c)
	if spec, ok := wb.styleSpecs[style]; ok {
		return spec.Hidden
	}
	if style == 0 || len(wb.stylesXML) == 0 {
		return false
	}
	if spec, ok := wb.importedStylesLocked().styleSpec(style); ok {
		return spec.Hidden
	}
	return false
}

// FormulaHidden reports whether the cell's modeled style hides its formula
// (OOXML style protection hidden="1").
func (wb *Workbook) FormulaHidden(c cell.Coord) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.cellFormulaHiddenLocked(c)
}

// FormulaHidden reports whether the snapshot cell's modeled style hides its
// formula.
func (s *Snapshot) FormulaHidden(c cell.Coord) bool {
	style := s.effectiveStyle(c)
	if spec, ok := s.StyleSpecs[style]; ok {
		return spec.Hidden
	}
	if spec, ok := s.importedStyleSpec(style); ok {
		return spec.Hidden
	}
	return false
}

// CellLocked reports whether the cell is locked by sheet protection. Cells
// whose style sets Unlocked are not locked; all other cells default to locked.
func (wb *Workbook) CellLocked(c cell.Coord) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return !wb.cellUnlockedLocked(c)
}

// CellLocked reports whether the snapshot cell is locked by sheet protection.
func (s *Snapshot) CellLocked(c cell.Coord) bool {
	style := s.effectiveStyle(c)
	if spec, ok := s.StyleSpecs[style]; ok {
		return !spec.Unlocked
	}
	if spec, ok := s.importedStyleSpec(style); ok {
		return !spec.Unlocked
	}
	return true
}

func importedBorderLine(e importedBorderEdge, resolver styleColorResolver) BorderLine {
	style := strings.TrimSpace(e.Style)
	if style == "" {
		return BorderLine{}
	}
	color, ref := resolver.resolveWithRef(e.Color)
	line, err := normalizeBorderLine(BorderLine{Style: style, Color: color, ColorRef: ref})
	if err != nil {
		return BorderLine{}
	}
	return line
}

func cloneStyleSpecs(in map[uint32]CellStyleSpec) map[uint32]CellStyleSpec {
	if len(in) == 0 {
		return nil
	}
	out := make(map[uint32]CellStyleSpec, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// refreshStyleSpecThemeColors re-resolves theme-reference colors in a modeled
// style after SetTheme changes the palette.
func refreshStyleSpecThemeColors(spec CellStyleSpec, theme Theme) CellStyleSpec {
	resolve := func(color string, ref ColorRef) string {
		if ref.Kind != ColorRefTheme {
			return color
		}
		if hex := theme.ResolveColor(ref.Index, ref.Tint); hex != "" {
			return hex
		}
		return color
	}
	spec.FontColor = resolve(spec.FontColor, spec.FontColorRef)
	spec.FillColor = resolve(spec.FillColor, spec.FillColorRef)
	spec.FillBgColor = resolve(spec.FillBgColor, spec.FillBgColorRef)
	edges := []*BorderLine{
		&spec.Borders.Top, &spec.Borders.Bottom, &spec.Borders.Left,
		&spec.Borders.Right, &spec.Borders.Diagonal,
	}
	for _, edge := range edges {
		edge.Color = resolve(edge.Color, edge.ColorRef)
	}
	return spec
}

func (wb *Workbook) formatForStyleLocked(style uint32) string {
	if style == 0 {
		if spec, ok := wb.styleSpecs[0]; ok && spec.NumberFormat != "" {
			return spec.NumberFormat
		}
		return "General"
	}
	if spec, ok := wb.styleSpecs[style]; ok {
		return spec.NumberFormat
	}
	if len(wb.baseStyleSpecs) > 0 {
		if spec, ok := wb.importedStylesLocked().styleSpec(style); ok && spec.NumberFormat != "" {
			return spec.NumberFormat
		}
	}
	return formatForStyle(wb.styleFormats, style)
}

func (s *Snapshot) formatForStyle(style uint32) string {
	if style == 0 {
		if spec, ok := s.StyleSpecs[0]; ok && spec.NumberFormat != "" {
			return spec.NumberFormat
		}
		return "General"
	}
	if spec, ok := s.StyleSpecs[style]; ok {
		return spec.NumberFormat
	}
	if len(s.BaseStyleSpecs) > 0 {
		if spec, ok := s.importedStyleSpec(style); ok && spec.NumberFormat != "" {
			return spec.NumberFormat
		}
	}
	return formatForStyle(s.StyleFormats, style)
}
