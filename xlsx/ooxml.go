package xlsx

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"
)

// decodeOOXMLText decodes Excel's _xHHHH_ escape sequences used for control
// characters and literal underscore-x sequences in OOXML strings.
func decodeOOXMLText(s string) string {
	if !strings.Contains(s, "_x") && !strings.Contains(s, "_X") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if i+7 <= len(s) && s[i] == '_' && (s[i+1] == 'x' || s[i+1] == 'X') && s[i+6] == '_' {
			if code, err := strconv.ParseUint(s[i+2:i+6], 16, 16); err == nil {
				b.WriteRune(rune(code))
				i += 7
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// encodeOOXMLText escapes control characters as _xHHHH_ and escapes literal
// _xHHHH prefixes as _x005F_xHHHH for round-tripping through XML. A trailing
// underscore is not required: escaping the next control character can otherwise
// complete a literal _xHHHH prefix into an unintended escape sequence.
func encodeOOXMLText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == '_' && i+6 <= len(s) && (s[i+1] == 'x' || s[i+1] == 'X') {
			if _, err := strconv.ParseUint(s[i+2:i+6], 16, 16); err == nil {
				b.WriteString("_x005F_")
				i++
				continue
			}
		}
		if r < 0x20 && r != '\t' && r != '\n' {
			b.WriteString("_x")
			hex := strconv.FormatUint(uint64(r), 16)
			for k := len(hex); k < 4; k++ {
				b.WriteByte('0')
			}
			b.WriteString(strings.ToUpper(hex))
			b.WriteByte('_')
			i += size
			continue
		}
		b.WriteString(s[i : i+size])
		i += size
	}
	return b.String()
}

// rawXMLChild is one verbatim top-level child element of an OOXML document.
type rawXMLChild struct {
	Name string
	Raw  string
}

// extractRootAttrs returns the root element's xmlns declarations and
// mc:Ignorable-style compatibility attributes verbatim. Preserved child
// elements such as sheetFormatPr may use prefixes (x14ac:) declared on the
// original root, so the writer must carry these declarations over.
func extractRootAttrs(data []byte) []string {
	i := 0
	for i < len(data) {
		idx := bytes.IndexByte(data[i:], '<')
		if idx < 0 {
			return nil
		}
		p := i + idx
		if end, ok := skipXMLSpecial(data, p); ok {
			if end < 0 {
				return nil
			}
			i = end
			continue
		}
		if bytes.HasPrefix(data[p:], []byte("</")) {
			return nil
		}
		_, tagEnd := scanTagEnd(data, p)
		if tagEnd < 0 {
			return nil
		}
		end := tagEnd - 1
		for end > p && (data[end-1] == '/' || isXMLSpaceByte(data[end-1])) {
			end--
		}
		return rootAttrsFromTag(string(data[p+1 : end]))
	}
	return nil
}

func rootAttrsFromRawTag(raw []byte) []string {
	raw = bytes.TrimSpace(raw)
	if len(raw) < 2 || raw[0] != '<' || raw[len(raw)-1] != '>' {
		return nil
	}
	body := bytes.TrimSpace(raw[1 : len(raw)-1])
	if len(body) > 0 && body[len(body)-1] == '/' {
		body = bytes.TrimSpace(body[:len(body)-1])
	}
	return rootAttrsFromTag(string(body))
}

func rootAttrsFromTag(tag string) []string {
	i := 0
	for i < len(tag) && !isXMLSpaceByte(tag[i]) {
		i++
	}
	var out []string
	for i < len(tag) {
		for i < len(tag) && isXMLSpaceByte(tag[i]) {
			i++
		}
		if i >= len(tag) {
			break
		}
		nameStart := i
		for i < len(tag) && tag[i] != '=' && !isXMLSpaceByte(tag[i]) {
			i++
		}
		name := strings.TrimSpace(tag[nameStart:i])
		for i < len(tag) && isXMLSpaceByte(tag[i]) {
			i++
		}
		if i >= len(tag) || tag[i] != '=' {
			break
		}
		i++
		for i < len(tag) && isXMLSpaceByte(tag[i]) {
			i++
		}
		if i >= len(tag) {
			break
		}
		q := tag[i]
		if q != '"' && q != '\'' {
			break
		}
		i++
		valStart := i
		for i < len(tag) && tag[i] != q {
			i++
		}
		val := tag[valStart:i]
		if i < len(tag) {
			i++
		}
		if name == "xmlns" || strings.HasPrefix(name, "xmlns:") || strings.HasSuffix(name, ":Ignorable") {
			out = append(out, name+"="+string(q)+val+string(q))
		}
	}
	return out
}

func isXMLSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}

// isLambdaFormulaText reports whether a formula body starts with the LAMBDA
// special form, used to restore workbook named-function metadata.
func isLambdaFormulaText(text string) bool {
	t := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "=")))
	return strings.HasPrefix(t, "LAMBDA(")
}

// extractUnknownChildren scans an XML document and returns raw byte slices of
// direct children of the root element whose local names are not handled.
func extractUnknownChildren(data []byte, handled map[string]bool) []rawXMLChild {
	var out []rawXMLChild
	rootSeen := false
	i := 0
	for i < len(data) {
		idx := bytes.IndexByte(data[i:], '<')
		if idx < 0 {
			break
		}
		p := i + idx
		if end, ok := skipXMLSpecial(data, p); ok {
			if end < 0 {
				break
			}
			i = end
			continue
		}
		if bytes.HasPrefix(data[p:], []byte("</")) {
			if rootSeen {
				break
			}
			if _, end := scanTagEnd(data, p); end > 0 {
				i = end
				continue
			}
			break
		}
		self, tagEnd := scanTagEnd(data, p)
		if tagEnd < 0 {
			break
		}
		if !rootSeen {
			rootSeen = true
			if self {
				break
			}
			i = tagEnd
			continue
		}
		name := localNameOfTag(data[p:tagEnd])
		if self {
			if !handled[name] {
				out = append(out, rawXMLChild{Name: name, Raw: string(data[p:tagEnd])})
			}
			i = tagEnd
			continue
		}
		end := findElementEnd(data, tagEnd)
		if end < 0 {
			break
		}
		if !handled[name] {
			out = append(out, rawXMLChild{Name: name, Raw: string(data[p:end])})
		}
		i = end
	}
	return out
}

// skipXMLSpecial advances past comments, CDATA, processing instructions, and
// declarations. ok is false when data[p] starts a normal tag.
func skipXMLSpecial(data []byte, p int) (end int, ok bool) {
	switch {
	case bytes.HasPrefix(data[p:], []byte("<!--")):
		idx := bytes.Index(data[p+4:], []byte("-->"))
		if idx < 0 {
			return -1, true
		}
		return p + 4 + idx + 3, true
	case bytes.HasPrefix(data[p:], []byte("<![CDATA[")):
		idx := bytes.Index(data[p+9:], []byte("]]>"))
		if idx < 0 {
			return -1, true
		}
		return p + 9 + idx + 3, true
	case bytes.HasPrefix(data[p:], []byte("<?")):
		idx := bytes.Index(data[p+2:], []byte("?>"))
		if idx < 0 {
			return -1, true
		}
		return p + 2 + idx + 2, true
	case bytes.HasPrefix(data[p:], []byte("<!")):
		idx := bytes.IndexByte(data[p+2:], '>')
		if idx < 0 {
			return -1, true
		}
		return p + 2 + idx + 1, true
	}
	return 0, false
}

// scanTagEnd returns the offset just past the '>' ending the tag at start and
// whether the tag is self-closing. Quotes inside attributes are honored.
func scanTagEnd(data []byte, start int) (selfClosing bool, end int) {
	var quote byte
	for i := start + 1; i < len(data); i++ {
		c := data[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '>':
			j := i - 1
			for j > start && (data[j] == ' ' || data[j] == '\t' || data[j] == '\n' || data[j] == '\r') {
				j--
			}
			return j > start && data[j] == '/', i + 1
		}
	}
	return false, -1
}

func localNameOfTag(tag []byte) string {
	s := strings.TrimSpace(string(tag))
	s = strings.TrimPrefix(s, "<")
	s = strings.TrimSuffix(s, ">")
	s = strings.TrimSuffix(s, "/")
	end := len(s)
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '/' {
			end = i
			break
		}
	}
	name := s[:end]
	if k := strings.IndexByte(name, ':'); k >= 0 {
		name = name[k+1:]
	}
	return name
}

// findElementEnd scans from the start of an element's content to the offset
// just past its matching closing tag.
func findElementEnd(data []byte, from int) int {
	depth := 1
	i := from
	for i < len(data) {
		idx := bytes.IndexByte(data[i:], '<')
		if idx < 0 {
			return -1
		}
		p := i + idx
		if end, ok := skipXMLSpecial(data, p); ok {
			if end < 0 {
				return -1
			}
			i = end
			continue
		}
		if bytes.HasPrefix(data[p:], []byte("</")) {
			_, end := scanTagEnd(data, p)
			if end < 0 {
				return -1
			}
			depth--
			if depth == 0 {
				return end
			}
			i = end
			continue
		}
		self, end := scanTagEnd(data, p)
		if end < 0 {
			return -1
		}
		if !self {
			depth++
		}
		i = end
	}
	return -1
}

func isXMLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// patchXMLAttr replaces an attribute value inside an opening tag string, or
// inserts the attribute before the tag's closing '>' / '/>'.
func patchXMLAttr(tag, name, val string) string {
	i := 1
	for i < len(tag) {
		for i < len(tag) && isXMLSpace(tag[i]) {
			i++
		}
		if i >= len(tag) || tag[i] == '/' || tag[i] == '>' {
			break
		}
		start := i
		for i < len(tag) && !isXMLSpace(tag[i]) && tag[i] != '=' && tag[i] != '>' && tag[i] != '/' {
			i++
		}
		if i == start {
			break
		}
		attr := tag[start:i]
		for i < len(tag) && isXMLSpace(tag[i]) {
			i++
		}
		if i < len(tag) && tag[i] == '=' {
			i++
			for i < len(tag) && isXMLSpace(tag[i]) {
				i++
			}
			if i < len(tag) && (tag[i] == '"' || tag[i] == '\'') {
				quote := tag[i]
				i++
				valStart := i
				for i < len(tag) && tag[i] != quote {
					i++
				}
				valEnd := i
				if i < len(tag) {
					i++
				}
				if attr == name {
					return tag[:valStart] + val + tag[valEnd:]
				}
				continue
			}
		}
	}
	k := strings.LastIndexByte(tag, '>')
	if k < 0 {
		return tag
	}
	insert := ` ` + name + `="` + val + `"`
	if k > 0 && tag[k-1] == '/' {
		return tag[:k-1] + insert + tag[k-1:]
	}
	return tag[:k] + insert + tag[k:]
}

// removeXMLAttr removes an attribute from an opening tag string when present.
func removeXMLAttr(tag, name string) string {
	i := 1
	for i < len(tag) {
		for i < len(tag) && isXMLSpace(tag[i]) {
			i++
		}
		if i >= len(tag) || tag[i] == '/' || tag[i] == '>' {
			break
		}
		start := i
		for i < len(tag) && !isXMLSpace(tag[i]) && tag[i] != '=' && tag[i] != '>' && tag[i] != '/' {
			i++
		}
		if i == start {
			break
		}
		attr := tag[start:i]
		for i < len(tag) && isXMLSpace(tag[i]) {
			i++
		}
		attrEnd := i
		if i < len(tag) && tag[i] == '=' {
			i++
			for i < len(tag) && isXMLSpace(tag[i]) {
				i++
			}
			if i < len(tag) && (tag[i] == '"' || tag[i] == '\'') {
				quote := tag[i]
				i++
				for i < len(tag) && tag[i] != quote {
					i++
				}
				if i < len(tag) {
					i++
				}
				attrEnd = i
			}
		}
		if attr == name {
			// Remove the preceding whitespace along with the attribute.
			cut := start
			for cut > 0 && isXMLSpace(tag[cut-1]) {
				cut--
			}
			return tag[:cut] + tag[attrEnd:]
		}
	}
	return tag
}

func elementLocalName(raw string) string {
	k := strings.IndexByte(raw, '<')
	if k < 0 {
		return ""
	}
	rest := raw[k+1:]
	end := strings.IndexAny(rest, " \t\n\r/>")
	if end < 0 {
		end = len(rest)
	}
	name := rest[:end]
	if c := strings.IndexByte(name, ':'); c >= 0 {
		name = name[c+1:]
	}
	return name
}
