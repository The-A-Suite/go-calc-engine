package ods

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

const (
	nsDraw         = "urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
	nsXLink        = "http://www.w3.org/1999/xlink"
	nsDC           = "http://purl.org/dc/elements/1.1/"
	nsLoext        = "urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0"
	nsTableooo     = "http://openoffice.org/2009/table"
	nsChart        = "urn:oasis:names:tc:opendocument:xmlns:chart:1.0"
	nsPresentation = "urn:oasis:names:tc:opendocument:xmlns:presentation:1.0"
	nsConfig       = "urn:oasis:names:tc:opendocument:xmlns:config:1.0"
	nsOoo          = "http://openoffice.org/2004/office"
	nsDr3d         = "urn:oasis:names:tc:opendocument:xmlns:dr3d:1.0"
	nsOf           = "urn:oasis:names:tc:opendocument:xmlns:of:1.2"
	nsGce          = "urn:a-suite:go-calc-engine:ods:1.0"
)

// odsNamespacePrefixes maps well-known ODF namespace URIs to the prefixes used
// when re-serializing preserved raw XML. Additional namespaces encountered in
// preserved fragments are assigned generated prefixes and emitted on the
// document root.
var odsNamespacePrefixes = map[string]string{
	nsOffice:       "office",
	nsTable:        "table",
	nsText:         "text",
	nsStyle:        "style",
	nsFo:           "fo",
	nsNumber:       "number",
	nsCalcext:      "calcext",
	nsManifest:     "manifest",
	nsMeta:         "meta",
	nsSvg:          "svg",
	nsDraw:         "draw",
	nsXLink:        "xlink",
	nsDC:           "dc",
	nsLoext:        "loext",
	nsTableooo:     "tableooo",
	nsChart:        "chart",
	nsPresentation: "presentation",
	nsConfig:       "config",
	nsOoo:          "ooo",
	nsDr3d:         "dr3d",
	nsOf:           "of",
	nsGce:          "gce",
}

type rawXMLCollector struct {
	raw      *engine.ODSRaw
	byPrefix map[string]string // prefix -> URI
}

func newRawXMLCollector(raw *engine.ODSRaw) *rawXMLCollector {
	c := &rawXMLCollector{raw: raw, byPrefix: make(map[string]string)}
	for uri, prefix := range odsNamespacePrefixes {
		c.byPrefix[prefix] = uri
	}
	for prefix, uri := range raw.Namespaces {
		c.byPrefix[prefix] = uri
	}
	return c
}

// prefixFor returns the prefix used for uri, registering a generated prefix
// when the URI is not one of the well-known ODF namespaces.
func (c *rawXMLCollector) prefixFor(uri string) string {
	if uri == "" {
		return ""
	}
	if p, ok := odsNamespacePrefixes[uri]; ok {
		return p
	}
	for p, u := range c.byPrefix {
		if u == uri {
			return p
		}
	}
	if c.raw.Namespaces == nil {
		c.raw.Namespaces = make(map[string]string)
	}
	for n := 1; ; n++ {
		p := fmt.Sprintf("ns%d", n)
		if _, used := c.byPrefix[p]; used {
			continue
		}
		c.byPrefix[p] = uri
		c.raw.Namespaces[p] = uri
		return p
	}
}

func (c *rawXMLCollector) qname(name xml.Name) string {
	if name.Space == "" {
		return name.Local
	}
	return c.prefixFor(name.Space) + ":" + name.Local
}

func (c *rawXMLCollector) writeStart(b *strings.Builder, start xml.StartElement) {
	b.WriteByte('<')
	b.WriteString(c.qname(start.Name))
	for _, a := range start.Attr {
		if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
			continue
		}
		b.WriteByte(' ')
		if a.Name.Space != "" {
			b.WriteString(c.prefixFor(a.Name.Space))
			b.WriteByte(':')
		}
		b.WriteString(a.Name.Local)
		b.WriteString(`="`)
		b.WriteString(escXML(a.Value))
		b.WriteByte('"')
	}
	b.WriteByte('>')
}

// capture consumes the element started by start and returns its XML
// serialization using canonical ODF namespace prefixes.
func (c *rawXMLCollector) capture(d *xml.Decoder, start xml.StartElement) (string, error) {
	var b strings.Builder
	c.writeStart(&b, start)
	depth := 1
	for depth > 0 {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			c.writeStart(&b, t)
			depth++
		case xml.EndElement:
			depth--
			b.WriteString("</")
			b.WriteString(c.qname(t.Name))
			b.WriteByte('>')
		case xml.CharData:
			var eb bytes.Buffer
			_ = xml.EscapeText(&eb, []byte(t))
			b.Write(eb.Bytes())
		case xml.Comment:
			b.WriteString("<!--")
			b.WriteString(strings.ReplaceAll(string(t), "--", "- -"))
			b.WriteString("-->")
		}
	}
	return b.String(), nil
}

func shouldPreserveStyle(family string) bool {
	switch family {
	case "table-cell", "table-column", "table-row", "table":
		return false
	}
	return true
}

// collectRawStyles scans an XML part (content.xml or styles.xml) and preserves
// non-table style definitions so unmodeled drawings/charts that reference them
// keep their formatting after a round-trip.
func collectRawStyles(data []byte, seen map[string]bool, raw *engine.ODSRaw, c *rawXMLCollector) error {
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := d.Token()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "style":
			attrs := attrMap(start.Attr)
			family := attrs["family"]
			if !shouldPreserveStyle(family) {
				continue
			}
			name := attrs["name"]
			if name != "" && seen[name] {
				if err := d.Skip(); err != nil {
					return err
				}
				continue
			}
			rawXML, err := c.capture(d, start)
			if err != nil {
				return err
			}
			if name != "" {
				seen[name] = true
			}
			raw.Styles = append(raw.Styles, rawXML)
		case "default-style":
			attrs := attrMap(start.Attr)
			if !shouldPreserveStyle(attrs["family"]) || attrs["family"] == "" {
				continue
			}
			rawXML, err := c.capture(d, start)
			if err != nil {
				return err
			}
			raw.DefaultStyles = append(raw.DefaultStyles, rawXML)
		}
	}
}

// rootNamespaceAttrs renders xmlns:* declarations for every namespace mapping
// that can appear in the generated content/styles documents, including
// generated prefixes for preserved raw XML.
func rootNamespaceAttrs(raw *engine.ODSRaw) string {
	uriByPrefix := make(map[string]string, len(odsNamespacePrefixes)+len(raw.Namespaces))
	for uri, prefix := range odsNamespacePrefixes {
		uriByPrefix[prefix] = uri
	}
	for prefix, uri := range raw.Namespaces {
		if _, exists := uriByPrefix[prefix]; !exists {
			uriByPrefix[prefix] = uri
		}
	}
	prefixes := make([]string, 0, len(uriByPrefix))
	for prefix := range uriByPrefix {
		prefixes = append(prefixes, prefix)
	}
	sort.Strings(prefixes)
	var b strings.Builder
	for _, prefix := range prefixes {
		b.WriteString(` xmlns:`)
		b.WriteString(prefix)
		b.WriteString(`="`)
		b.WriteString(escXML(uriByPrefix[prefix]))
		b.WriteByte('"')
	}
	return b.String()
}

// preservedManifestXML returns manifest file entries for preserved parts.
func preservedManifestEntries(raw engine.ODSRaw) []engine.ODSManifestEntry {
	entries := append([]engine.ODSManifestEntry(nil), raw.Manifest...)
	covered := make(map[string]bool, len(entries))
	for _, e := range entries {
		covered[strings.TrimPrefix(e.FullPath, "/")] = true
	}
	names := make([]string, 0, len(raw.Parts))
	for name := range raw.Parts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if covered[name] || covered[name+"/"] {
			continue
		}
		media := "application/octet-stream"
		lower := strings.ToLower(name)
		switch {
		case strings.HasSuffix(lower, ".xml"):
			media = "text/xml"
		case strings.HasSuffix(lower, ".png"):
			media = "image/png"
		case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
			media = "image/jpeg"
		case strings.HasSuffix(lower, ".svg"):
			media = "image/svg+xml"
		case strings.HasSuffix(lower, ".rdf"):
			media = "application/rdf+xml"
		case strings.HasPrefix(name, "Object ") && strings.HasSuffix(name, "/content.xml"):
			media = "text/xml"
		}
		entries = append(entries, engine.ODSManifestEntry{FullPath: name, MediaType: media})
	}
	return entries
}
