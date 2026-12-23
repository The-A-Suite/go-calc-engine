package xlsx

import (
	"fmt"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

const themeContentType = "application/vnd.openxmlformats-officedocument.theme+xml"

type themeWritePlan struct {
	Part            string
	Content         string
	Write           bool
	GenRel          *engine.PackageRel
	ContentTypePart string
}

func themeIsZero(theme engine.Theme) bool {
	return strings.TrimSpace(theme.Name) == "" && theme.Colors == ([12]string{})
}

func resolvedThemeColors(theme engine.Theme) [12]string {
	colors := theme.Colors
	defaults := engine.DefaultTheme().Colors
	for i := range colors {
		if strings.TrimSpace(colors[i]) == "" {
			colors[i] = defaults[i]
		}
	}
	return colors
}

func themeSRGB(color string) string {
	return strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(color), "#"))
}

func themeClrSchemeXML(name string, theme engine.Theme) string {
	if strings.TrimSpace(name) == "" {
		name = "Office Theme"
	}
	colors := resolvedThemeColors(theme)
	slots := []struct {
		tag string
		idx int
	}{
		{"dk1", 1}, {"lt1", 0}, {"dk2", 3}, {"lt2", 2},
		{"accent1", 4}, {"accent2", 5}, {"accent3", 6},
		{"accent4", 7}, {"accent5", 8}, {"accent6", 9},
		{"hlink", 10}, {"folHlink", 11},
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<a:clrScheme name="%s">`, esc(name))
	for _, slot := range slots {
		fmt.Fprintf(&b, `<a:%s><a:srgbClr val="%s"/></a:%s>`,
			slot.tag, esc(themeSRGB(colors[slot.idx])), slot.tag)
	}
	b.WriteString(`</a:clrScheme>`)
	return b.String()
}

func themeXML(theme engine.Theme) string {
	name := strings.TrimSpace(theme.Name)
	if name == "" {
		name = "Office Theme"
	}
	var b strings.Builder
	b.WriteString(xmlHeader)
	fmt.Fprintf(&b, `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="%s">`, esc(name))
	b.WriteString(`<a:themeElements>`)
	b.WriteString(themeClrSchemeXML(name, theme))
	b.WriteString(`<a:fontScheme name="Office">` +
		`<a:majorFont><a:latin typeface="Calibri Light"/><a:ea typeface=""/><a:cs typeface=""/></a:majorFont>` +
		`<a:minorFont><a:latin typeface="Calibri"/><a:ea typeface=""/><a:cs typeface=""/></a:minorFont>` +
		`</a:fontScheme>`)
	b.WriteString(`<a:fmtScheme name="Office">` +
		`<a:fillStyleLst>` +
		`<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>` +
		`<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>` +
		`<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>` +
		`</a:fillStyleLst>` +
		`<a:lnStyleLst>` +
		`<a:ln w="6350" cap="flat" cmpd="sng" algn="ctr"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:prstDash val="solid"/></a:ln>` +
		`<a:ln w="12700" cap="flat" cmpd="sng" algn="ctr"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:prstDash val="solid"/></a:ln>` +
		`<a:ln w="19050" cap="flat" cmpd="sng" algn="ctr"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:prstDash val="solid"/></a:ln>` +
		`</a:lnStyleLst>` +
		`<a:effectStyleLst>` +
		`<a:effectStyle><a:effectLst/></a:effectStyle>` +
		`<a:effectStyle><a:effectLst/></a:effectStyle>` +
		`<a:effectStyle><a:effectLst/></a:effectStyle>` +
		`</a:effectStyleLst>` +
		`<a:bgFillStyleLst>` +
		`<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>` +
		`<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>` +
		`<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>` +
		`</a:bgFillStyleLst>` +
		`</a:fmtScheme>`)
	b.WriteString(`</a:themeElements></a:theme>`)
	return b.String()
}

// updateThemeXML patches the root theme name and clrScheme colors in an
// existing DrawingML theme part while preserving its other style schemes.
func updateThemeXML(original []byte, theme engine.Theme) string {
	raw := string(original)
	name := strings.TrimSpace(theme.Name)
	if name == "" {
		name = "Office Theme"
	}
	themeStart := strings.Index(raw, "<a:theme")
	if themeStart < 0 {
		return themeXML(theme)
	}
	_, themeEnd := scanTagEnd([]byte(raw), themeStart)
	if themeEnd <= 0 {
		return themeXML(theme)
	}
	tag := patchXMLAttr(raw[themeStart:themeEnd], "name", esc(name))
	raw = raw[:themeStart] + tag + raw[themeEnd:]

	csStart := strings.Index(raw, "<a:clrScheme")
	if csStart < 0 {
		return themeXML(theme)
	}
	csSelf, csEnd := scanTagEnd([]byte(raw), csStart)
	if csEnd <= 0 {
		return themeXML(theme)
	}
	scheme := themeClrSchemeXML(name, theme)
	if csSelf {
		return raw[:csStart] + scheme + raw[csEnd:]
	}
	closeRel := strings.Index(raw[csEnd:], "</a:clrScheme>")
	if closeRel < 0 {
		return themeXML(theme)
	}
	closePos := csEnd + closeRel + len("</a:clrScheme>")
	return raw[:csStart] + scheme + raw[closePos:]
}

func findThemePart(extras engine.PackageExtras) (path string, hasRel, hasContentType bool) {
	for _, rel := range extras.WorkbookRels {
		if strings.HasSuffix(rel.Type, "/theme") && strings.TrimSpace(rel.Target) != "" {
			path = partPath(rel.Target)
			hasRel = true
			break
		}
	}
	if path == "" {
		for name := range extras.Parts {
			if strings.EqualFold(name, "xl/theme/theme1.xml") {
				path = name
				break
			}
		}
	} else {
		for name := range extras.Parts {
			if strings.EqualFold(name, path) {
				path = name
				break
			}
		}
	}
	if path == "" {
		return "", hasRel, false
	}
	target := "/" + strings.TrimPrefix(path, "/")
	for _, o := range extras.ContentTypeOverrides {
		if strings.EqualFold(strings.TrimSpace(o.PartName), target) &&
			strings.EqualFold(strings.TrimSpace(o.ContentType), themeContentType) {
			hasContentType = true
			break
		}
	}
	return path, hasRel, hasContentType
}

func planThemeWrite(snap *engine.Snapshot, extras engine.PackageExtras, usedWB map[string]bool) themeWritePlan {
	path, hasRel, hasContentType := findThemePart(extras)
	if path == "" {
		if themeIsZero(snap.Theme) {
			return themeWritePlan{}
		}
		path = "xl/theme/theme1.xml"
	}
	original, hasOriginal := extras.Parts[path]
	write := false
	content := ""
	if hasOriginal {
		parsed, ok := parseThemeXML(original)
		switch {
		case ok && parsed == snap.Theme:
			write = false
		case ok:
			content = updateThemeXML(original, snap.Theme)
			write = true
		case !themeIsZero(snap.Theme):
			content = themeXML(snap.Theme)
			write = true
		}
	} else if !themeIsZero(snap.Theme) {
		content = themeXML(snap.Theme)
		write = true
	}
	if !write {
		return themeWritePlan{}
	}
	plan := themeWritePlan{Part: path, Content: content, Write: true}
	if !hasContentType {
		plan.ContentTypePart = path
	}
	if !hasRel {
		plan.GenRel = &engine.PackageRel{
			ID:     allocRelID(usedWB),
			Type:   nsRelationships + "/theme",
			Target: strings.TrimPrefix(path, "xl/"),
		}
	}
	return plan
}
