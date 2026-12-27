package xlsx

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

type xmlSheetView struct {
	ShowGridLines string `xml:"showGridLines,attr"`
	ZoomScale     string `xml:"zoomScale,attr"`
}

type xmlPageSetup struct {
	Orientation string `xml:"orientation,attr"`
	PaperSize   string `xml:"paperSize,attr"`
	Scale       string `xml:"scale,attr"`
	FitToWidth  string `xml:"fitToWidth,attr"`
	FitToHeight string `xml:"fitToHeight,attr"`
}

type xmlPageMargins struct {
	Left   string `xml:"left,attr"`
	Right  string `xml:"right,attr"`
	Top    string `xml:"top,attr"`
	Bottom string `xml:"bottom,attr"`
	Header string `xml:"header,attr"`
	Footer string `xml:"footer,attr"`
}

type xmlHeaderFooterEl struct {
	OddHeader string `xml:"oddHeader"`
	OddFooter string `xml:"oddFooter"`
}

type xmlPrintOptions struct {
	HorizontalCentered string `xml:"horizontalCentered,attr"`
	VerticalCentered   string `xml:"verticalCentered,attr"`
	Headings           string `xml:"headings,attr"`
	GridLines          string `xml:"gridLines,attr"`
}

type xmlSheetPr struct {
	TabColor *struct {
		RGB string `xml:"rgb,attr"`
	} `xml:"tabColor"`
	PageSetUpPr *struct {
		FitToPage string `xml:"fitToPage,attr"`
	} `xml:"pageSetUpPr"`
}

func parseTabColorRGB(raw string) (string, bool) {
	s := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
	if len(s) != 6 && len(s) != 8 {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'F')) {
			return "", false
		}
	}
	if len(s) == 6 || strings.HasPrefix(s, "FF") {
		return "#" + s[len(s)-6:], true
	}
	return "#" + s, true
}

func updateSheetTabColor(wb *engine.Workbook, sheet uint16, color string) error {
	meta := wb.SheetMeta(sheet)
	meta.TabColor = color
	return wb.SetSheetMeta(sheet, meta)
}

func parseLayoutFloat(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, true
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return 0, false
	}
	return f, true
}

func parseLayoutUint16(s string) (uint16, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, true
	}
	n, err := strconv.ParseUint(s, 10, 16)
	if err != nil {
		return 0, false
	}
	return uint16(n), true
}

func updatePageSetup(wb *engine.Workbook, sheet uint16, fn func(*engine.PageSetup)) error {
	meta := wb.SheetMeta(sheet)
	page := meta.Page
	if page == nil {
		page = &engine.PageSetup{}
	}
	fn(page)
	return wb.SetPageSetup(sheet, page)
}

func applySheetPageElement(wb *engine.Workbook, sheet uint16, raw string) (bool, error) {
	switch elementLocalName(raw) {
	case "sheetPr":
		var x xmlSheetPr
		if err := xml.Unmarshal([]byte(raw), &x); err != nil {
			return false, nil
		}
		hasPage := x.PageSetUpPr != nil
		hasTab := x.TabColor != nil
		if !hasPage && !hasTab {
			return false, nil
		}
		// Children we do not model (outlinePr, extLst) or themed/indexed tab
		// colors stay verbatim as preserved page elements.
		if strings.Contains(raw, "outlinePr") || strings.Contains(raw, "extLst") {
			return false, nil
		}
		tabColor := ""
		if hasTab {
			parsed, ok := parseTabColorRGB(x.TabColor.RGB)
			if !ok {
				return false, nil
			}
			tabColor = parsed
		}
		if hasPage {
			if err := updatePageSetup(wb, sheet, func(p *engine.PageSetup) {
				p.FitToPage = parseXMLBool(x.PageSetUpPr.FitToPage)
			}); err != nil {
				return false, nil
			}
		}
		if hasTab {
			if err := updateSheetTabColor(wb, sheet, tabColor); err != nil {
				return false, nil
			}
		}
		return true, nil
	case "printOptions":
		var x xmlPrintOptions
		if err := xml.Unmarshal([]byte(raw), &x); err != nil {
			return false, nil
		}
		if err := updatePageSetup(wb, sheet, func(p *engine.PageSetup) {
			p.CenterHorizontally = parseXMLBool(x.HorizontalCentered)
			p.CenterVertically = parseXMLBool(x.VerticalCentered)
			p.PrintHeadings = parseXMLBool(x.Headings)
			p.PrintGridLines = parseXMLBool(x.GridLines)
		}); err != nil {
			return false, nil
		}
		return true, nil
	case "pageMargins":
		var x xmlPageMargins
		if err := xml.Unmarshal([]byte(raw), &x); err != nil {
			return false, nil
		}
		left, ok1 := parseLayoutFloat(x.Left)
		right, ok2 := parseLayoutFloat(x.Right)
		top, ok3 := parseLayoutFloat(x.Top)
		bottom, ok4 := parseLayoutFloat(x.Bottom)
		header, ok5 := parseLayoutFloat(x.Header)
		footer, ok6 := parseLayoutFloat(x.Footer)
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
			return false, nil
		}
		if err := updatePageSetup(wb, sheet, func(p *engine.PageSetup) {
			p.Margins = &engine.PageMargins{Left: left, Right: right, Top: top, Bottom: bottom, Header: header, Footer: footer}
		}); err != nil {
			return false, nil
		}
		return true, nil
	case "pageSetup":
		var x xmlPageSetup
		if err := xml.Unmarshal([]byte(raw), &x); err != nil {
			return false, nil
		}
		orient := strings.ToLower(strings.TrimSpace(x.Orientation))
		if orient != "" && orient != "portrait" && orient != "landscape" {
			return false, nil
		}
		paper, ok1 := parseLayoutUint16(x.PaperSize)
		scale, ok2 := parseLayoutUint16(x.Scale)
		fw, ok3 := parseLayoutUint16(x.FitToWidth)
		fh, ok4 := parseLayoutUint16(x.FitToHeight)
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return false, nil
		}
		if err := updatePageSetup(wb, sheet, func(p *engine.PageSetup) {
			p.Orientation = orient
			p.PaperSize = paper
			p.Scale = scale
			p.FitToWidth = fw
			p.FitToHeight = fh
		}); err != nil {
			return false, nil
		}
		return true, nil
	case "headerFooter":
		var x xmlHeaderFooterEl
		if err := xml.Unmarshal([]byte(raw), &x); err != nil {
			return false, nil
		}
		if err := updatePageSetup(wb, sheet, func(p *engine.PageSetup) {
			p.Header = decodeOOXMLText(x.OddHeader)
			p.Footer = decodeOOXMLText(x.OddFooter)
		}); err != nil {
			return false, nil
		}
		return true, nil
	}
	return false, nil
}

func stripSheetQualifier(body string) string {
	inQuote := false
	last := -1
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c == '\'' {
			if inQuote && i+1 < len(body) && body[i+1] == '\'' {
				i++
				continue
			}
			inQuote = !inQuote
			continue
		}
		if c == '!' && !inQuote {
			last = i
		}
	}
	if last >= 0 {
		return body[last+1:]
	}
	return body
}

func splitTopLevelComma(s string) []string {
	var parts []string
	inQuote := false
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\'' {
			if inQuote && i+1 < len(s) && s[i+1] == '\'' {
				i++
				continue
			}
			inQuote = !inQuote
			continue
		}
		if c == ',' && !inQuote {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	parts = append(parts, s[start:])
	return parts
}

func applyPrintDefinedName(wb *engine.Workbook, sheet int, name, body string) bool {
	if sheet < 0 || sheet >= len(wb.Sheets()) {
		return false
	}
	parts := splitTopLevelComma(body)
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "_xlnm.print_area":
		for _, part := range parts {
			cleaned := strings.ReplaceAll(strings.TrimSpace(stripSheetQualifier(strings.TrimSpace(part))), "$", "")
			if cleaned == "" {
				continue
			}
			rect, ok := parseMergeRef(uint16(sheet), cleaned)
			if !ok {
				continue
			}
			area := rangeRef(rect.R1, rect.C1, rect.R2, rect.C2)
			_ = updatePageSetup(wb, uint16(sheet), func(p *engine.PageSetup) { p.PrintArea = area })
			return true
		}
	case "_xlnm.print_titles":
		var rows, cols []string
		for _, part := range parts {
			cleaned := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(stripSheetQualifier(strings.TrimSpace(part))), "$", ""))
			if cleaned == "" {
				continue
			}
			bounds := strings.SplitN(cleaned, ":", 2)
			if len(bounds) != 2 {
				continue
			}
			if bounds[0] != "" && bounds[0][0] >= '0' && bounds[0][0] <= '9' {
				rows = append(rows, cleaned)
			} else {
				cols = append(cols, cleaned)
			}
		}
		if len(rows) == 0 && len(cols) == 0 {
			return false
		}
		_ = updatePageSetup(wb, uint16(sheet), func(p *engine.PageSetup) {
			if len(rows) > 0 {
				p.PrintTitlesRows = strings.Join(rows, ",")
			}
			if len(cols) > 0 {
				p.PrintTitlesCols = strings.Join(cols, ",")
			}
		})
		return true
	}
	return false
}

func sheetNameRef(name string) string {
	needsQuote := name == ""
	for i := 0; i < len(name); i++ {
		c := name[i]
		ok := c == '_' || c == '.' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
		if !ok {
			needsQuote = true
			break
		}
	}
	if name != "" && name[0] >= '0' && name[0] <= '9' {
		needsQuote = true
	}
	if needsQuote {
		return "'" + strings.ReplaceAll(name, "'", "''") + "'"
	}
	return name
}

func appendPrintDefinedNames(b *strings.Builder, snap *engine.Snapshot) int {
	count := 0
	for i, sheet := range snap.Sheets {
		meta, ok := snap.SheetMeta[uint16(i)]
		if !ok || meta.Page == nil {
			continue
		}
		page := meta.Page
		ref := sheetNameRef(sheet.Name)
		if area := strings.TrimSpace(page.PrintArea); area != "" {
			cleaned := strings.ReplaceAll(stripSheetQualifier(area), "$", "")
			if rect, ok := parseMergeRef(uint16(i), cleaned); ok {
				// Rows are 1-based in A1 notation.
				body := fmt.Sprintf("%s!$%s$%d:$%s$%d", ref,
					cell.ColumnName(rect.C1), rect.R1+1, cell.ColumnName(rect.C2), rect.R2+1)
				fmt.Fprintf(b, `<definedName name="_xlnm.Print_Area" localSheetId="%d">%s</definedName>`,
					i, esc(encodeOOXMLText(body)))
				count++
			}
		}
		var titles []string
		for _, part := range strings.Split(page.PrintTitlesRows, ",") {
			part = strings.TrimSpace(strings.ReplaceAll(part, "$", ""))
			if part == "" {
				continue
			}
			bounds := strings.SplitN(part, ":", 2)
			if len(bounds) == 2 {
				titles = append(titles, fmt.Sprintf("%s!$%s:$%s", ref, bounds[0], bounds[1]))
			}
		}
		for _, part := range strings.Split(page.PrintTitlesCols, ",") {
			part = strings.TrimSpace(strings.ReplaceAll(part, "$", ""))
			if part == "" {
				continue
			}
			bounds := strings.SplitN(part, ":", 2)
			if len(bounds) == 2 {
				titles = append(titles, fmt.Sprintf("%s!$%s:$%s", ref, strings.ToUpper(bounds[0]), strings.ToUpper(bounds[1])))
			}
		}
		if len(titles) > 0 {
			fmt.Fprintf(b, `<definedName name="_xlnm.Print_Titles" localSheetId="%d">%s</definedName>`,
				i, esc(encodeOOXMLText(strings.Join(titles, ","))))
			count++
		}
	}
	return count
}

func sheetPrXML(meta engine.SheetMeta) string {
	var b strings.Builder
	if meta.TabColor != "" {
		fmt.Fprintf(&b, `<tabColor rgb="%s"/>`, esc(engineColorToARGB(meta.TabColor)))
	}
	if meta.Page != nil && meta.Page.FitToPage {
		b.WriteString(`<pageSetUpPr fitToPage="1"/>`)
	}
	if b.Len() == 0 {
		return ""
	}
	return `<sheetPr>` + b.String() + `</sheetPr>`
}

func printOptionsXML(page *engine.PageSetup) string {
	if page == nil {
		return ""
	}
	var attrs []string
	if page.CenterHorizontally {
		attrs = append(attrs, `horizontalCentered="1"`)
	}
	if page.CenterVertically {
		attrs = append(attrs, `verticalCentered="1"`)
	}
	if page.PrintHeadings {
		attrs = append(attrs, `headings="1"`)
	}
	if page.PrintGridLines {
		attrs = append(attrs, `gridLines="1"`)
	}
	if len(attrs) == 0 {
		return ""
	}
	return `<printOptions ` + strings.Join(attrs, " ") + `/>`
}

func pageMarginsXML(page *engine.PageSetup) string {
	if page == nil || page.Margins == nil {
		return ""
	}
	m := page.Margins
	return fmt.Sprintf(`<pageMargins left="%s" right="%s" top="%s" bottom="%s" header="%s" footer="%s"/>`,
		formatNumber(m.Left), formatNumber(m.Right), formatNumber(m.Top),
		formatNumber(m.Bottom), formatNumber(m.Header), formatNumber(m.Footer))
}

func pageSetupXML(page *engine.PageSetup) string {
	if page == nil {
		return ""
	}
	var attrs []string
	if page.Orientation != "" {
		attrs = append(attrs, `orientation="`+esc(page.Orientation)+`"`)
	}
	if page.PaperSize != 0 {
		attrs = append(attrs, fmt.Sprintf(`paperSize="%d"`, page.PaperSize))
	}
	if page.Scale != 0 {
		attrs = append(attrs, fmt.Sprintf(`scale="%d"`, page.Scale))
	}
	if page.FitToWidth != 0 {
		attrs = append(attrs, fmt.Sprintf(`fitToWidth="%d"`, page.FitToWidth))
	}
	if page.FitToHeight != 0 {
		attrs = append(attrs, fmt.Sprintf(`fitToHeight="%d"`, page.FitToHeight))
	}
	if len(attrs) == 0 {
		return ""
	}
	return `<pageSetup ` + strings.Join(attrs, " ") + `/>`
}

func headerFooterXML(page *engine.PageSetup) string {
	if page == nil {
		return ""
	}
	if page.Header == "" && page.Footer == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<headerFooter>`)
	if page.Header != "" {
		b.WriteString(`<oddHeader>`)
		b.WriteString(esc(encodeOOXMLText(page.Header)))
		b.WriteString(`</oddHeader>`)
	}
	if page.Footer != "" {
		b.WriteString(`<oddFooter>`)
		b.WriteString(esc(encodeOOXMLText(page.Footer)))
		b.WriteString(`</oddFooter>`)
	}
	b.WriteString(`</headerFooter>`)
	return b.String()
}
