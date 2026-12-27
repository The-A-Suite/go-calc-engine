// Package ods reads and writes OpenDocument Spreadsheet (.ods) files.
//
// Open/Read decode content.xml and styles.xml into an engine workbook: multiple
// sheets, cell values (numbers, text, booleans, dates, times, errors),
// formulas translated from OpenFormula to canonical Excel syntax (including
// 3-D sheet spans and external workbook references), merged cells, column
// widths, row heights, frozen panes, hidden rows/columns, a modeled subset of
// cell styles (fonts, fill, alignment, borders, and single- or multi-section
// number/date formats including fractions, scientific, and elapsed time),
// cell comments, rich-text runs, defined names, database ranges (tables),
// content validations, conditional formatting (calcext: cell/text/top-bottom/
// average/duplicate/color-scale/data-bar/icon-set/date-is), and sheet/cell
// protection metadata. Save/Write/Marshal emit a complete ODF 1.3 package (mimetype,
// manifest, content.xml, styles.xml, meta.xml) from a workbook snapshot,
// translating structured table references and formulas back to OpenFormula and
// serializing cell values and modeled features. Unmodeled package parts and
// XML constructs (embedded charts, drawings, pivot tables, and their styles)
// are preserved through engine.PackageExtras.ODSRaw.
package ods

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

const (
	nsOffice    = "urn:oasis:names:tc:opendocument:xmlns:office:1.0"
	nsTable     = "urn:oasis:names:tc:opendocument:xmlns:table:1.0"
	nsText      = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"
	nsStyle     = "urn:oasis:names:tc:opendocument:xmlns:style:1.0"
	nsFo        = "urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
	nsNumber    = "urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0"
	nsCalcext   = "urn:org:documentfoundation:names:experimental:calc:xmlns:calcext:1.0"
	nsManifest  = "urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"
	nsMeta      = "urn:oasis:names:tc:opendocument:xmlns:meta:1.0"
	nsSvg       = "urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
	odsMimeType = "application/vnd.oasis.opendocument.spreadsheet"
)

// Open reads an .ods file from disk.
func Open(path string) (*engine.Workbook, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	wb, err := Read(f, info.Size())
	if err != nil {
		return nil, err
	}
	wb.SetFileName(path)
	return wb, nil
}

// Read parses an .ods archive into a new workbook.
func Read(r io.ReaderAt, size int64) (*engine.Workbook, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("ods: open archive: %w", err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}
	raw := &engine.ODSRaw{}
	for _, f := range zr.File {
		if isCorePart(f.Name) || strings.HasSuffix(f.Name, "/") {
			continue
		}
		data, err := readPart(f)
		if err != nil {
			return nil, err
		}
		if raw.Parts == nil {
			raw.Parts = make(map[string][]byte)
		}
		raw.Parts[f.Name] = data
	}
	if mf := findPart(files, "META-INF/manifest.xml"); mf != nil {
		data, err := readPart(mf)
		if err != nil {
			return nil, err
		}
		raw.Manifest = parseManifestEntries(data)
	}
	reg := newStyleRegistry()
	rc := newRawXMLCollector(raw)
	seenStyles := make(map[string]bool)
	if f := findPart(files, "styles.xml"); f != nil {
		data, err := readPart(f)
		if err != nil {
			return nil, err
		}
		if err := parseStylesXML(data, reg); err != nil {
			return nil, err
		}
		if err := collectRawStyles(data, seenStyles, raw, rc); err != nil {
			return nil, err
		}
	}
	content, err := readPart(findPart(files, "content.xml"))
	if err != nil {
		if findPart(files, "content.xml") == nil {
			return nil, fmt.Errorf("ods: missing content.xml")
		}
		return nil, err
	}
	if err := collectRawStyles(content, seenStyles, raw, rc); err != nil {
		return nil, err
	}
	return parseContentXML(content, reg, raw, rc)
}

func isCorePart(name string) bool {
	switch strings.ToLower(name) {
	case "mimetype", "meta-inf/manifest.xml", "content.xml", "styles.xml", "meta.xml":
		return true
	}
	return false
}

// parseManifestEntries extracts non-core manifest file entries so preserved
// auxiliary parts keep their media types across round-trips.
func parseManifestEntries(data []byte) []engine.ODSManifestEntry {
	d := xml.NewDecoder(bytes.NewReader(data))
	var out []engine.ODSManifestEntry
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return out
		}
		if err != nil {
			return out
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "file-entry" {
			continue
		}
		attrs := attrMap(start.Attr)
		fullPath := strings.TrimSpace(attrs["full-path"])
		if fullPath == "" || fullPath == "/" || isCorePart(fullPath) {
			if err := d.Skip(); err != nil {
				return out
			}
			continue
		}
		out = append(out, engine.ODSManifestEntry{
			FullPath:  fullPath,
			Version:   strings.TrimSpace(attrs["version"]),
			MediaType: strings.TrimSpace(attrs["media-type"]),
		})
		if err := d.Skip(); err != nil {
			return out
		}
	}
}

// Save writes wb to path as .ods.
func Save(wb *engine.Workbook, path string) error {
	data, err := Marshal(wb)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Write writes wb as .ods to w.
func Write(wb *engine.Workbook, w io.Writer) error {
	data, err := Marshal(wb)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func findPart(files map[string]*zip.File, name string) *zip.File {
	if f, ok := files[name]; ok {
		return f
	}
	for n, f := range files {
		if strings.EqualFold(n, name) {
			return f
		}
	}
	return nil
}

func readPart(f *zip.File) ([]byte, error) {
	if f == nil {
		return nil, fmt.Errorf("ods: missing part")
	}
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("ods: open part %q: %w", f.Name, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, fmt.Errorf("ods: read part %q: %w", f.Name, err)
	}
	return data, nil
}
