package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

type xmlTheme struct {
	Name          string `xml:"name,attr"`
	ThemeElements struct {
		ClrScheme struct {
			Dk1      xmlThemeColorSlot `xml:"dk1"`
			Lt1      xmlThemeColorSlot `xml:"lt1"`
			Dk2      xmlThemeColorSlot `xml:"dk2"`
			Lt2      xmlThemeColorSlot `xml:"lt2"`
			Accent1  xmlThemeColorSlot `xml:"accent1"`
			Accent2  xmlThemeColorSlot `xml:"accent2"`
			Accent3  xmlThemeColorSlot `xml:"accent3"`
			Accent4  xmlThemeColorSlot `xml:"accent4"`
			Accent5  xmlThemeColorSlot `xml:"accent5"`
			Accent6  xmlThemeColorSlot `xml:"accent6"`
			Hlink    xmlThemeColorSlot `xml:"hlink"`
			FolHlink xmlThemeColorSlot `xml:"folHlink"`
		} `xml:"clrScheme"`
	} `xml:"themeElements"`
}

type xmlThemeColorSlot struct {
	SrgbClr *struct {
		Val string `xml:"val,attr"`
	} `xml:"srgbClr"`
	SysClr *struct {
		Val     string `xml:"val,attr"`
		LastClr string `xml:"lastClr,attr"`
	} `xml:"sysClr"`
}

func (s xmlThemeColorSlot) hex() string {
	if s.SrgbClr != nil {
		return normalizeThemeHex(s.SrgbClr.Val)
	}
	if s.SysClr != nil {
		if h := normalizeThemeHex(s.SysClr.LastClr); h != "" {
			return h
		}
		switch strings.ToLower(strings.TrimSpace(s.SysClr.Val)) {
		case "windowtext":
			return "#000000"
		case "window":
			return "#FFFFFF"
		default:
			return normalizeThemeHex(s.SysClr.Val)
		}
	}
	return ""
}

func normalizeThemeHex(v string) string {
	raw := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(v), "#"))
	if len(raw) != 6 {
		return ""
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'F')) {
			return ""
		}
	}
	return "#" + raw
}

// parseThemeXML decodes a DrawingML theme part into the SpreadsheetML theme
// color-index order: lt1, dk1, lt2, dk2, accent1..accent6, hlink, folHlink.
func parseThemeXML(data []byte) (engine.Theme, bool) {
	var doc xmlTheme
	if err := xml.Unmarshal(data, &doc); err != nil {
		return engine.Theme{}, false
	}
	cs := doc.ThemeElements.ClrScheme
	theme := engine.Theme{Name: strings.TrimSpace(doc.Name)}
	theme.Colors = [12]string{
		cs.Lt1.hex(),
		cs.Dk1.hex(),
		cs.Lt2.hex(),
		cs.Dk2.hex(),
		cs.Accent1.hex(),
		cs.Accent2.hex(),
		cs.Accent3.hex(),
		cs.Accent4.hex(),
		cs.Accent5.hex(),
		cs.Accent6.hex(),
		cs.Hlink.hex(),
		cs.FolHlink.hex(),
	}
	nonEmpty := false
	for _, c := range theme.Colors {
		if c != "" {
			nonEmpty = true
			break
		}
	}
	if !nonEmpty {
		return engine.Theme{}, false
	}
	return theme, true
}

// loadWorkbookTheme reads the workbook theme part via the workbook
// relationships, falling back to xl/theme/theme1.xml.
func loadWorkbookTheme(files map[string]*zip.File, rels xmlRelationships) (engine.Theme, bool) {
	path := ""
	for _, rel := range rels.Relationships {
		if strings.HasSuffix(rel.Type, "/theme") {
			path = partPath(rel.Target)
			break
		}
	}
	if path == "" && findPart(files, "xl/theme/theme1.xml") != nil {
		path = "xl/theme/theme1.xml"
	}
	if path == "" || findPart(files, path) == nil {
		return engine.Theme{}, false
	}
	data, err := readPart(files, path)
	if err != nil {
		return engine.Theme{}, false
	}
	return parseThemeXML(data)
}

// ooxmlColor captures the color expression forms used by styles and
// conditional formatting: RGB, theme index + tint, and indexed palette entry.
type ooxmlColor struct {
	RGB     string `xml:"rgb,attr"`
	Theme   *int   `xml:"theme,attr"`
	Indexed *int   `xml:"indexed,attr"`
	Tint    string `xml:"tint,attr"`
}

type styleColorResolver struct {
	theme   engine.Theme
	indexed [64]string
}

func newStyleColorResolver(theme engine.Theme, stylesXML []byte) styleColorResolver {
	var indexed [64]string
	for i := range indexed {
		indexed[i] = engine.IndexedColor(i)
	}
	if len(stylesXML) > 0 {
		var doc struct {
			Colors struct {
				IndexedColors struct {
					RGBColor []struct {
						RGB string `xml:"rgb,attr"`
					} `xml:"rgbColor"`
				} `xml:"indexedColors"`
			} `xml:"colors"`
		}
		if xml.Unmarshal(stylesXML, &doc) == nil {
			for i, c := range doc.Colors.IndexedColors.RGBColor {
				if i >= len(indexed) {
					break
				}
				if hex := argbToEngineColor(c.RGB); hex != "" {
					indexed[i] = hex
				}
			}
		}
	}
	return styleColorResolver{theme: theme, indexed: indexed}
}

func (r styleColorResolver) resolve(c ooxmlColor) string {
	if strings.TrimSpace(c.RGB) != "" {
		return argbToEngineColor(c.RGB)
	}
	tint := 0.0
	if s := strings.TrimSpace(c.Tint); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			tint = v
		}
	}
	if c.Theme != nil {
		return r.theme.ResolveColor(*c.Theme, tint)
	}
	if c.Indexed != nil {
		idx := *c.Indexed
		if idx >= 0 && idx < len(r.indexed) {
			base := r.indexed[idx]
			if base == "" {
				return ""
			}
			if tint == 0 {
				return base
			}
			return engine.ApplyColorTint(base, tint)
		}
	}
	return ""
}
