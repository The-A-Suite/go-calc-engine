package engine

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Theme holds a workbook theme color scheme. Colors use #RRGGBB form in
// SpreadsheetML theme-index order: lt1, dk1, lt2, dk2, accent1..accent6,
// hlink, folHlink.
type Theme struct {
	Name   string
	Colors [12]string
}

var defaultThemeColors = [12]string{
	"#FFFFFF", // 0 lt1
	"#000000", // 1 dk1
	"#E7E6E6", // 2 lt2
	"#44546A", // 3 dk2
	"#4472C4", // 4 accent1
	"#ED7D31", // 5 accent2
	"#A5A5A5", // 6 accent3
	"#FFC000", // 7 accent4
	"#5B9BD5", // 8 accent5
	"#70AD47", // 9 accent6
	"#0563C1", // 10 hlink
	"#954F72", // 11 folHlink
}

// defaultIndexedColors is the standard 64-entry OOXML indexed color palette.
var defaultIndexedColors = [64]string{
	"#000000", "#FFFFFF", "#FF0000", "#00FF00", "#0000FF", "#FFFF00", "#FF00FF", "#00FFFF",
	"#000000", "#FFFFFF", "#FF0000", "#00FF00", "#0000FF", "#FFFF00", "#FF00FF", "#00FFFF",
	"#800000", "#008000", "#000080", "#808000", "#800080", "#008080", "#C0C0C0", "#808080",
	"#9999FF", "#993366", "#FFFFCC", "#CCFFFF", "#660066", "#FF8080", "#0066CC", "#CCCCFF",
	"#000080", "#FF00FF", "#FFFF00", "#00FFFF", "#800080", "#800000", "#008080", "#0000FF",
	"#00CCFF", "#CCFFFF", "#CCFFCC", "#FFFF99", "#99CCFF", "#FF99CC", "#CC99FF", "#FFCC99",
	"#3366FF", "#33CCCC", "#99CC00", "#FFCC00", "#FF9900", "#FF6600", "#666699", "#969696",
	"#003366", "#339966", "#003300", "#333300", "#993300", "#993366", "#333399", "#333333",
}

// DefaultTheme returns Excel's default Office theme palette.
func DefaultTheme() Theme {
	return Theme{Name: "Office Theme", Colors: defaultThemeColors}
}

// IndexedColor returns the standard OOXML indexed palette color for 0..63, or
// "" for out-of-range indices.
func IndexedColor(index int) string {
	if index < 0 || index >= len(defaultIndexedColors) {
		return ""
	}
	return defaultIndexedColors[index]
}

func normalizeThemeColor(s string) (string, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return "", nil
	}
	raw = strings.TrimPrefix(raw, "#")
	raw = strings.ToUpper(raw)
	if len(raw) == 8 && strings.HasPrefix(raw, "FF") {
		raw = raw[2:]
	}
	if len(raw) != 6 {
		return "", fmt.Errorf("engine: invalid theme color %q", s)
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'F')) {
			return "", fmt.Errorf("engine: invalid theme color %q", s)
		}
	}
	return "#" + raw, nil
}

// ResolveColor returns the #RRGGBB color for a SpreadsheetML theme color index
// with an optional tint, or "" when the index or color is unset. A zero Theme
// falls back to DefaultTheme.
func (t Theme) ResolveColor(index int, tint float64) string {
	if index < 0 || index >= len(t.Colors) {
		return ""
	}
	colors := t.Colors
	if colors == ([12]string{}) {
		colors = defaultThemeColors
	}
	base, err := normalizeThemeColor(colors[index])
	if err != nil || base == "" {
		return ""
	}
	if tint == 0 || math.IsNaN(tint) || math.IsInf(tint, 0) {
		return base
	}
	return ApplyColorTint(base, tint)
}

// ApplyColorTint lightens (positive tint) or darkens (negative tint) an
// OOXML #RRGGBB color using Excel's HSL luminance transformation.
func ApplyColorTint(color string, tint float64) string {
	if math.IsNaN(tint) || math.IsInf(tint, 0) || tint == 0 {
		if normalized, err := normalizeThemeColor(color); err == nil && normalized != "" {
			return normalized
		}
		return ""
	}
	if tint < -1 {
		tint = -1
	} else if tint > 1 {
		tint = 1
	}
	r, g, b, ok := parseThemeRGB(color)
	if !ok {
		return ""
	}
	h, s, l := themeRGBToHSL(r, g, b)
	if tint < 0 {
		l = l * (1 + tint)
	} else {
		l = l*(1-tint) + tint
	}
	if l < 0 {
		l = 0
	} else if l > 1 {
		l = 1
	}
	r, g, b = themeHSLToRGB(h, s, l)
	return formatThemeHex(r, g, b)
}

func parseThemeRGB(color string) (r, g, b float64, ok bool) {
	normalized, err := normalizeThemeColor(color)
	if err != nil || normalized == "" {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(normalized[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return float64((v>>16)&0xFF) / 255, float64((v>>8)&0xFF) / 255, float64(v&0xFF) / 255, true
}

func formatThemeHex(r, g, b float64) string {
	toByte := func(v float64) uint8 {
		if v < 0 {
			v = 0
		} else if v > 1 {
			v = 1
		}
		return uint8(math.Round(v * 255))
	}
	return fmt.Sprintf("#%02X%02X%02X", toByte(r), toByte(g), toByte(b))
}

func themeRGBToHSL(r, g, b float64) (h, s, l float64) {
	max := math.Max(r, math.Max(g, b))
	min := math.Min(r, math.Min(g, b))
	l = (max + min) / 2
	if max == min {
		return 0, 0, l
	}
	d := max - min
	if l > 0.5 {
		s = d / (2 - max - min)
	} else {
		s = d / (max + min)
	}
	switch max {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h / 6, s, l
}

func themeHSLToRGB(h, s, l float64) (r, g, b float64) {
	if s == 0 {
		return l, l, l
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	return themeHueToRGB(p, q, h+1.0/3), themeHueToRGB(p, q, h), themeHueToRGB(p, q, h-1.0/3)
}

func themeHueToRGB(p, q, t float64) float64 {
	if t < 0 {
		t++
	}
	if t > 1 {
		t--
	}
	switch {
	case t < 1.0/6:
		return p + (q-p)*6*t
	case t < 0.5:
		return q
	case t < 2.0/3:
		return p + (q-p)*(2.0/3-t)*6
	default:
		return p
	}
}

// SetTheme installs the workbook theme color scheme used to resolve theme
// colors in imported styles. A zero theme clears it back to DefaultTheme.
func (wb *Workbook) SetTheme(theme Theme) error {
	normalized := Theme{Name: strings.TrimSpace(theme.Name)}
	for i, c := range theme.Colors {
		norm, err := normalizeThemeColor(c)
		if err != nil {
			return err
		}
		normalized.Colors[i] = norm
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	pre := wb.beginFullEditLocked()
	wb.theme = normalized
	for idx, spec := range wb.styleSpecs {
		wb.styleSpecs[idx] = refreshStyleSpecThemeColors(spec, normalized)
	}
	wb.importedStyles = nil
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetTheme", pre)
	return nil
}

// Theme returns the workbook theme color scheme.
func (wb *Workbook) Theme() Theme {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.theme
}
