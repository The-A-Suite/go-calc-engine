// Package xlsx reads and writes an OOXML .xlsx subset: multiple sheets, cell
// values (numbers, text, booleans, errors), formulas with cached values
// (including shared-formula translation on read and compression on write), the
// 1904 date-system flag, defined names, table definitions (`xl/tables/*.xml`),
// cell styles/number formats, merged cells, custom column widths and row
// heights, and frozen panes.
//
// Worksheet parts are decoded with a streaming XML token reader instead of a
// full DOM, and each sheet is parsed once for shared-formula masters and
// metadata plus once for cell application. Imported xl/styles.xml is written
// back verbatim unless selected styles are edited; modeled cell styles, number
// formats, protection flags, and theme/indexed/tint colors resolve through the
// workbook Theme palette parsed from xl/theme/theme1.xml.
// Unknown ZIP parts, content types, relationships, and raw unknown
// worksheet/workbook elements are preserved through engine.PackageExtras,
// _xHHHH_ escapes and future-function prefixes round-trip, and calcChain.xml
// is omitted so Excel regenerates it. Table parts are regenerated from the
// workbook table model. Not handled: authoring brand-new styles, 3D
// references, and data-table what-if formula elements. Formulas the engine
// cannot compile (including unresolvable shared groups) fall back to their
// cached value on read.
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

const (
	nsSpreadsheetML = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	nsRelationships = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsPkgRels       = "http://schemas.openxmlformats.org/package/2006/relationships"
	xmlHeader       = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
)

// esc escapes text for XML content and attribute values.
func esc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// partPath normalizes a relationship target to a zip entry name.
func partPath(target string) string {
	t := strings.TrimSpace(strings.TrimPrefix(target, "/"))
	if strings.HasPrefix(t, "xl/") {
		return t
	}
	// Workbook relationships are relative to the xl/ directory.
	return "xl/" + t
}

// findPart locates a ZIP part by exact name, falling back to a case-insensitive
// match because real-world packages sometimes disagree on part-name case.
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

func openPart(files map[string]*zip.File, name string) (io.ReadCloser, error) {
	f := findPart(files, name)
	if f == nil {
		return nil, fmt.Errorf("xlsx: missing part %q", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("xlsx: open part %q: %w", name, err)
	}
	return rc, nil
}

func readPart(files map[string]*zip.File, name string) ([]byte, error) {
	rc, err := openPart(files, name)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, fmt.Errorf("xlsx: read part %q: %w", name, err)
	}
	return data, nil
}
