package xlsx

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

type styleDocScan struct {
	counts      map[string]int
	numFmts     map[string]int
	numFmtIDs   map[int]bool
	maxNumFmtID int
}

func scanStyleDoc(raw string) (styleDocScan, error) {
	out := styleDocScan{
		counts:    make(map[string]int),
		numFmts:   make(map[string]int),
		numFmtIDs: make(map[int]bool),
	}
	dec := xml.NewDecoder(strings.NewReader(raw))
	var stack []string
	section := ""
	for {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				break
			}
			return styleDocScan{}, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			level := len(stack)
			name := t.Name.Local
			if level == 1 {
				section = name
			} else if level == 2 && section != "" {
				out.counts[section]++
				if section == "numFmts" && name == "numFmt" {
					id := -1
					code := ""
					for _, a := range t.Attr {
						switch a.Name.Local {
						case "numFmtId":
							if v, err := strconv.Atoi(strings.TrimSpace(a.Value)); err == nil {
								id = v
							}
						case "formatCode":
							code = a.Value
						}
					}
					if id >= 0 {
						out.numFmtIDs[id] = true
						if id > out.maxNumFmtID {
							out.maxNumFmtID = id
						}
						out.numFmts[code] = id
					}
				}
			}
			stack = append(stack, name)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			if len(stack) == 1 {
				section = ""
			}
		}
	}
	return out, nil
}

func findStylesSection(doc, section string) (start, tagEnd int, selfClosing, ok bool) {
	needle := "<" + section
	for idx := 0; idx < len(doc); {
		rel := strings.Index(doc[idx:], needle)
		if rel < 0 {
			return 0, 0, false, false
		}
		pos := idx + rel
		after := pos + len(needle)
		if after >= len(doc) {
			return 0, 0, false, false
		}
		c := doc[after]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '>' || c == '/' {
			self, end := scanTagEnd([]byte(doc), pos)
			if end < 0 {
				return 0, 0, false, false
			}
			return pos, end, self, true
		}
		idx = after
	}
	return 0, 0, false, false
}

func stylesSectionOrder() []string {
	return []string{
		"numFmts", "fonts", "fills", "borders", "cellStyleXfs", "cellXfs",
		"cellStyles", "dxfs", "tableStyles", "colors", "extLst",
	}
}

func insertStylesSection(doc, section, entries string, count int) string {
	tag := fmt.Sprintf(`<%s count="%d">%s</%s>`, section, count, entries, section)
	order := stylesSectionOrder()
	pos := -1
	for i, name := range order {
		if name == section {
			pos = i
			break
		}
	}
	if pos >= 0 {
		for _, later := range order[pos+1:] {
			if start, _, _, ok := findStylesSection(doc, later); ok {
				return doc[:start] + tag + doc[start:]
			}
		}
	}
	if end := strings.LastIndex(doc, "</styleSheet>"); end >= 0 {
		return doc[:end] + tag + doc[end:]
	}
	return doc + tag
}

// addStylesSection appends entries to an existing stylesheet section (updating
// its count attribute) or inserts a new section when absent.
func addStylesSection(doc, section string, entries []string, currentCount int) string {
	if len(entries) == 0 {
		return doc
	}
	joined := strings.Join(entries, "")
	newCount := currentCount + len(entries)
	start, tagEnd, self, ok := findStylesSection(doc, section)
	if !ok {
		return insertStylesSection(doc, section, joined, newCount)
	}
	tag := patchXMLAttr(doc[start:tagEnd], "count", strconv.Itoa(newCount))
	if self {
		tagBody := strings.TrimSuffix(tag, "/>")
		replacement := tagBody + ">" + joined + "</" + section + ">"
		return doc[:start] + replacement + doc[tagEnd:]
	}
	closeTag := "</" + section + ">"
	rel := strings.Index(doc[tagEnd:], closeTag)
	if rel < 0 {
		return doc
	}
	closePos := tagEnd + rel
	return doc[:start] + tag + doc[tagEnd:closePos] + joined + doc[closePos:]
}

// styleColorAttrs renders color attributes for a resolved RGB color or a
// preserved theme/indexed reference.
func styleColorAttrs(ref engine.ColorRef, color string) string {
	switch ref.Kind {
	case engine.ColorRefTheme:
		if ref.Tint != 0 {
			return fmt.Sprintf(`theme="%d" tint="%s"`, ref.Index, formatNumber(ref.Tint))
		}
		return fmt.Sprintf(`theme="%d"`, ref.Index)
	case engine.ColorRefIndexed:
		if ref.Tint != 0 {
			return fmt.Sprintf(`indexed="%d" tint="%s"`, ref.Index, formatNumber(ref.Tint))
		}
		return fmt.Sprintf(`indexed="%d"`, ref.Index)
	default:
		if color == "" {
			return ""
		}
		return `rgb="` + esc(engineColorToARGB(color)) + `"`
	}
}

func specFontXML(spec engine.CellStyleSpec) string {
	var b strings.Builder
	b.WriteString(`<font>`)
	if spec.Bold {
		b.WriteString(`<b/>`)
	}
	if spec.Italic {
		b.WriteString(`<i/>`)
	}
	if spec.Strike {
		b.WriteString(`<strike/>`)
	}
	if spec.Underline {
		b.WriteString(`<u/>`)
	}
	if spec.VertAlign != "" {
		fmt.Fprintf(&b, `<vertAlign val="%s"/>`, esc(spec.VertAlign))
	}
	size := spec.FontSize
	if size == 0 {
		size = 11
	}
	fmt.Fprintf(&b, `<sz val="%s"/>`, formatNumber(size))
	if attrs := styleColorAttrs(spec.FontColorRef, spec.FontColor); attrs != "" {
		fmt.Fprintf(&b, `<color %s/>`, attrs)
	}
	name := spec.FontName
	if name == "" {
		name = "Calibri"
	}
	fmt.Fprintf(&b, `<name val="%s"/></font>`, esc(encodeOOXMLText(name)))
	return b.String()
}

func specHasFill(spec engine.CellStyleSpec) bool {
	return spec.FillPattern != "" || spec.FillColor != "" ||
		spec.FillColorRef.Kind != engine.ColorRefNone ||
		spec.FillBgColor != "" || spec.FillBgColorRef.Kind != engine.ColorRefNone
}

func specFillXML(spec engine.CellStyleSpec) string {
	pattern := spec.FillPattern
	if pattern == "" {
		pattern = "solid"
	}
	var inner strings.Builder
	if pattern == "solid" {
		attrs := styleColorAttrs(spec.FillColorRef, spec.FillColor)
		if attrs == "" {
			attrs = `rgb="FF000000"`
		}
		fmt.Fprintf(&inner, `<fgColor %s/>`, attrs)
		bg := styleColorAttrs(spec.FillBgColorRef, spec.FillBgColor)
		if bg == "" {
			bg = `indexed="64"`
		}
		fmt.Fprintf(&inner, `<bgColor %s/>`, bg)
	} else {
		if attrs := styleColorAttrs(spec.FillColorRef, spec.FillColor); attrs != "" {
			fmt.Fprintf(&inner, `<fgColor %s/>`, attrs)
		}
		if attrs := styleColorAttrs(spec.FillBgColorRef, spec.FillBgColor); attrs != "" {
			fmt.Fprintf(&inner, `<bgColor %s/>`, attrs)
		}
	}
	if inner.Len() == 0 {
		return fmt.Sprintf(`<fill><patternFill patternType="%s"/></fill>`, esc(pattern))
	}
	return fmt.Sprintf(`<fill><patternFill patternType="%s">%s</patternFill></fill>`, esc(pattern), inner.String())
}

func borderEdgeXML(tag string, line engine.BorderLine) string {
	if line.Style == "" {
		return "<" + tag + "/>"
	}
	if attrs := styleColorAttrs(line.ColorRef, line.Color); attrs != "" {
		return fmt.Sprintf(`<%s style="%s"><color %s/></%s>`,
			tag, esc(line.Style), attrs, tag)
	}
	return fmt.Sprintf(`<%s style="%s"/>`, tag, esc(line.Style))
}

func specBorderXML(b engine.CellBorders) string {
	var out strings.Builder
	out.WriteString(`<border`)
	if b.DiagonalUp {
		out.WriteString(` diagonalUp="1"`)
	}
	if b.DiagonalDown {
		out.WriteString(` diagonalDown="1"`)
	}
	out.WriteString(`>`)
	out.WriteString(borderEdgeXML("left", b.Left))
	out.WriteString(borderEdgeXML("right", b.Right))
	out.WriteString(borderEdgeXML("top", b.Top))
	out.WriteString(borderEdgeXML("bottom", b.Bottom))
	out.WriteString(borderEdgeXML("diagonal", b.Diagonal))
	out.WriteString(`</border>`)
	return out.String()
}

// augmentStylesDoc appends modeled cell-style definitions, patches base
// cellStyleXfs styles, emits modeled named cell styles, and appends
// conditional-formatting dxf entries without rewriting unrelated content.
// It returns the stylesheet document and the dxfId assigned to each CF rule.
func augmentStylesDoc(imported string, specs map[uint32]engine.CellStyleSpec, baseSpecs map[uint32]engine.CellStyleSpec, namedStyles []engine.NamedCellStyle, namedStylesModeled bool, cfRules []engine.ConditionalFormat, autoFilters []engine.AutoFilter, theme engine.Theme) (string, map[uint32]int, map[string]int, error) {
	base := imported
	if strings.TrimSpace(base) == "" {
		base = stylesXML
	}
	dxfIDs := make(map[uint32]int)
	colorDxfIDs := make(map[string]int)
	colorStyles := make(map[string]engine.ConditionalFormatStyle)
	for _, af := range autoFilters {
		for _, col := range af.Columns {
			if col.ColorFilter != nil {
				colorStyles[autoFilterColorDxfKey(col.ColorFilter)] = autoFilterColorDxfStyle(col.ColorFilter)
			}
		}
	}
	needsDxf := len(colorStyles) > 0
	for _, cf := range cfRules {
		if cfNeedsDxf(cf) {
			needsDxf = true
			break
		}
	}
	if len(specs) == 0 && len(baseSpecs) == 0 && !namedStylesModeled && !needsDxf {
		return base, dxfIDs, colorDxfIDs, nil
	}
	scan, err := scanStyleDoc(base)
	if err != nil {
		return "", nil, nil, fmt.Errorf("xlsx: parse styles.xml: %w", err)
	}
	indexes := make([]uint32, 0, len(specs))
	for idx := range specs {
		indexes = append(indexes, idx)
	}
	sort.Slice(indexes, func(i, j int) bool { return indexes[i] < indexes[j] })
	baseIndexes := make([]uint32, 0, len(baseSpecs))
	for idx := range baseSpecs {
		baseIndexes = append(baseIndexes, idx)
	}
	sort.Slice(baseIndexes, func(i, j int) bool { return baseIndexes[i] < baseIndexes[j] })

	fontsCount := scan.counts["fonts"]
	fillsCount := scan.counts["fills"]
	bordersCount := scan.counts["borders"]
	rawXfCount := scan.counts["cellXfs"]
	xfCount := rawXfCount
	if xfCount == 0 {
		xfCount = 1
	}
	numFmtsCount := scan.counts["numFmts"]
	nextNumFmtID := 164
	if scan.maxNumFmtID >= nextNumFmtID {
		nextNumFmtID = scan.maxNumFmtID + 1
	}
	var numFmtEntries, fontEntries, fillEntries, borderEntries, xfEntries []string
	replacements := make(map[int]string)
	baseReplacements := make(map[int]string)
	expectedXf := xfCount

	buildXfXML := func(spec engine.CellStyleSpec, includeXfID bool) string {
		fontID := 0
		if spec.FontName != "" || spec.Bold || spec.Italic || spec.Underline ||
			spec.Strike || spec.VertAlign != "" || spec.FontColor != "" ||
			spec.FontColorRef.Kind != engine.ColorRefNone || spec.FontSize > 0 {
			fontEntries = append(fontEntries, specFontXML(spec))
			fontID = fontsCount + len(fontEntries) - 1
		}
		fillID := 0
		if specHasFill(spec) {
			fillEntries = append(fillEntries, specFillXML(spec))
			fillID = fillsCount + len(fillEntries) - 1
		}
		borderID := 0
		if spec.Borders.Top.Style != "" || spec.Borders.Bottom.Style != "" ||
			spec.Borders.Left.Style != "" || spec.Borders.Right.Style != "" ||
			spec.Borders.Diagonal.Style != "" {
			borderEntries = append(borderEntries, specBorderXML(spec.Borders))
			borderID = bordersCount + len(borderEntries) - 1
		}
		numFmtID := 0
		if code := strings.TrimSpace(spec.NumberFormat); code != "" {
			if existing, ok := scan.numFmts[code]; ok {
				numFmtID = existing
			} else {
				numFmtID = nextNumFmtID
				nextNumFmtID++
				scan.numFmts[code] = numFmtID
				scan.numFmtIDs[numFmtID] = true
				numFmtEntries = append(numFmtEntries,
					fmt.Sprintf(`<numFmt numFmtId="%d" formatCode="%s"/>`, numFmtID, esc(encodeOOXMLText(code))))
			}
		}
		var align strings.Builder
		var alignAttrs []string
		if spec.HAlign != "" {
			alignAttrs = append(alignAttrs, `horizontal="`+esc(spec.HAlign)+`"`)
		}
		if spec.VAlign != "" {
			alignAttrs = append(alignAttrs, `vertical="`+esc(spec.VAlign)+`"`)
		}
		if spec.WrapText {
			alignAttrs = append(alignAttrs, `wrapText="1"`)
		}
		if spec.TextRotation != 0 {
			alignAttrs = append(alignAttrs, fmt.Sprintf(`textRotation="%d"`, spec.TextRotation))
		}
		if spec.Indent != 0 {
			alignAttrs = append(alignAttrs, fmt.Sprintf(`indent="%d"`, spec.Indent))
		}
		if spec.ShrinkToFit {
			alignAttrs = append(alignAttrs, `shrinkToFit="1"`)
		}
		if len(alignAttrs) > 0 {
			align.WriteString(`<alignment `)
			align.WriteString(strings.Join(alignAttrs, " "))
			align.WriteString(`/>`)
		}
		var xf strings.Builder
		fmt.Fprintf(&xf, `<xf numFmtId="%d" fontId="%d" fillId="%d" borderId="%d"`,
			numFmtID, fontID, fillID, borderID)
		if includeXfID {
			xf.WriteString(` xfId="0"`)
		}
		if numFmtID != 0 {
			xf.WriteString(` applyNumberFormat="1"`)
		}
		if fontID != 0 {
			xf.WriteString(` applyFont="1"`)
		}
		if fillID != 0 {
			xf.WriteString(` applyFill="1"`)
		}
		if borderID != 0 {
			xf.WriteString(` applyBorder="1"`)
		}
		hasAlign := align.Len() > 0
		hasProtection := spec.Unlocked || spec.Hidden
		if hasAlign {
			xf.WriteString(` applyAlignment="1"`)
		}
		if hasProtection {
			xf.WriteString(` applyProtection="1"`)
		}
		if hasAlign || hasProtection {
			xf.WriteString(`>`)
			if hasAlign {
				xf.WriteString(align.String())
			}
			if hasProtection {
				xf.WriteString(`<protection`)
				if spec.Unlocked {
					xf.WriteString(` locked="0"`)
				}
				if spec.Hidden {
					xf.WriteString(` hidden="1"`)
				}
				xf.WriteString(`/>`)
			}
			xf.WriteString(`</xf>`)
		} else {
			xf.WriteString(`/>`)
		}
		return xf.String()
	}

	rawBaseXfCount := scan.counts["cellStyleXfs"]
	var newBaseEntries []string
	for _, idx := range baseIndexes {
		if int(idx) < rawBaseXfCount {
			baseReplacements[int(idx)] = buildXfXML(baseSpecs[idx], false)
			continue
		}
		for int(idx) > rawBaseXfCount+len(newBaseEntries) {
			newBaseEntries = append(newBaseEntries, `<xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>`)
		}
		if int(idx) != rawBaseXfCount+len(newBaseEntries) {
			return "", nil, nil, fmt.Errorf("xlsx: base style index %d overlaps an existing cellStyleXfs entry", idx)
		}
		newBaseEntries = append(newBaseEntries, buildXfXML(baseSpecs[idx], false))
	}

	for _, idx := range indexes {
		editExisting := int(idx) < rawXfCount
		if !editExisting {
			if int(idx) < expectedXf {
				return "", nil, nil, fmt.Errorf("xlsx: style index %d overlaps an existing cellXfs entry", idx)
			}
			for int(idx) > expectedXf {
				xfEntries = append(xfEntries, `<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>`)
				expectedXf++
			}
		}
		xf := buildXfXML(specs[idx], true)
		if editExisting {
			replacements[int(idx)] = xf
		} else {
			xfEntries = append(xfEntries, xf)
			expectedXf++
		}
	}

	dxfCount := scan.counts["dxfs"]
	var dxfEntries []string
	existingDxfs := styleDxfs([]byte(base), newStyleColorResolver(theme, []byte(base)))
	for _, cf := range cfRules {
		if !cfNeedsDxf(cf) {
			continue
		}
		found := -1
		for i, st := range existingDxfs {
			if st == cf.Style {
				found = i
				break
			}
		}
		if found >= 0 {
			dxfIDs[cf.ID] = found
			continue
		}
		dxfIDs[cf.ID] = dxfCount + len(dxfEntries)
		dxfEntries = append(dxfEntries, dxfXML(cf.Style))
		existingDxfs = append(existingDxfs, cf.Style)
	}
	colorKeys := make([]string, 0, len(colorStyles))
	for key := range colorStyles {
		colorKeys = append(colorKeys, key)
	}
	sort.Strings(colorKeys)
	for _, key := range colorKeys {
		st := colorStyles[key]
		found := -1
		for i, existing := range existingDxfs {
			if existing == st {
				found = i
				break
			}
		}
		if found < 0 {
			found = dxfCount + len(dxfEntries)
			dxfEntries = append(dxfEntries, dxfXML(st))
			existingDxfs = append(existingDxfs, st)
		}
		colorDxfIDs[key] = found
	}

	doc := base
	doc = addStylesSection(doc, "numFmts", numFmtEntries, numFmtsCount)
	doc = addStylesSection(doc, "fonts", fontEntries, fontsCount)
	doc = addStylesSection(doc, "fills", fillEntries, fillsCount)
	doc = addStylesSection(doc, "borders", borderEntries, bordersCount)
	doc = addStylesSection(doc, "cellXfs", xfEntries, xfCount)
	doc = addStylesSection(doc, "dxfs", dxfEntries, dxfCount)
	if len(newBaseEntries) > 0 {
		doc = addStylesSection(doc, "cellStyleXfs", newBaseEntries, rawBaseXfCount)
	}
	if len(baseReplacements) > 0 {
		doc, err = replaceXfEntries(doc, "cellStyleXfs", baseReplacements)
		if err != nil {
			return "", nil, nil, err
		}
	}
	if len(replacements) > 0 {
		doc, err = replaceXfEntries(doc, "cellXfs", replacements)
		if err != nil {
			return "", nil, nil, err
		}
	}
	if namedStylesModeled {
		doc = setStylesSection(doc, "cellStyles", namedStylesXML(namedStyles))
	}
	return doc, dxfIDs, colorDxfIDs, nil
}

func namedStylesXML(styles []engine.NamedCellStyle) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<cellStyles count="%d">`, len(styles))
	for _, style := range styles {
		fmt.Fprintf(&b, `<cellStyle name="%s" xfId="%d"`, esc(style.Name), style.XfID)
		if style.HasBuiltinID {
			fmt.Fprintf(&b, ` builtinId="%d"`, style.BuiltinID)
		}
		if style.CustomBuiltin {
			b.WriteString(` customBuiltin="1"`)
		}
		b.WriteString(`/>`)
	}
	b.WriteString(`</cellStyles>`)
	return b.String()
}

func insertStylesTag(doc, section, tag string) string {
	order := stylesSectionOrder()
	pos := -1
	for i, name := range order {
		if name == section {
			pos = i
			break
		}
	}
	if pos >= 0 {
		for _, later := range order[pos+1:] {
			if start, _, _, ok := findStylesSection(doc, later); ok {
				return doc[:start] + tag + doc[start:]
			}
		}
	}
	if end := strings.LastIndex(doc, "</styleSheet>"); end >= 0 {
		return doc[:end] + tag + doc[end:]
	}
	return doc + tag
}

func setStylesSection(doc, section, tag string) string {
	start, tagEnd, self, ok := findStylesSection(doc, section)
	if !ok {
		return insertStylesTag(doc, section, tag)
	}
	if self {
		return doc[:start] + tag + doc[tagEnd:]
	}
	closeTag := "</" + section + ">"
	rel := strings.Index(doc[tagEnd:], closeTag)
	if rel < 0 {
		return doc
	}
	end := tagEnd + rel + len(closeTag)
	return doc[:start] + tag + doc[end:]
}

// replaceXfEntries replaces selected direct <xf> children of a styleSheet
// xf section with regenerated records, preserving count and other content.
func replaceXfEntries(doc, section string, replacements map[int]string) (string, error) {
	_, tagEnd, selfClosing, ok := findStylesSection(doc, section)
	if !ok || selfClosing {
		return "", fmt.Errorf("xlsx: styles.xml has no %s entries to edit", section)
	}
	closeTag := "</" + section + ">"
	closeRel := strings.Index(doc[tagEnd:], closeTag)
	if closeRel < 0 {
		return "", fmt.Errorf("xlsx: styles.xml %s is not closed", section)
	}
	closePos := tagEnd + closeRel
	data := []byte(doc)
	var b strings.Builder
	b.WriteString(doc[:tagEnd])
	i := tagEnd
	idx := 0
	for i < closePos {
		rel := bytes.IndexByte(data[i:closePos], '<')
		if rel < 0 {
			break
		}
		p := i + rel
		if end, special := skipXMLSpecial(data, p); special {
			if end < 0 || end > closePos {
				return "", fmt.Errorf("xlsx: malformed styles.xml %s", section)
			}
			b.WriteString(doc[i:end])
			i = end
			continue
		}
		if bytes.HasPrefix(data[p:], []byte("</")) {
			break
		}
		self, end := scanTagEnd(data, p)
		if end < 0 || end > closePos {
			return "", fmt.Errorf("xlsx: malformed styles.xml %s", section)
		}
		elemEnd := end
		if !self {
			elemEnd = findElementEnd(data, end)
			if elemEnd < 0 || elemEnd > closePos {
				return "", fmt.Errorf("xlsx: malformed styles.xml %s", section)
			}
		}
		b.WriteString(doc[i:p])
		if repl, ok := replacements[idx]; ok {
			b.WriteString(repl)
		} else {
			b.WriteString(doc[p:elemEnd])
		}
		idx++
		i = elemEnd
	}
	b.WriteString(doc[i:])
	if idx == 0 {
		return "", fmt.Errorf("xlsx: styles.xml %s has no entries", section)
	}
	return b.String(), nil
}
