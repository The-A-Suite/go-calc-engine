// Package csv reads and writes delimited text (.csv/.tsv) as workbooks.
//
// Open/Read sniff the delimiter (comma, semicolon, tab, pipe), the encoding
// (UTF-8 with or without BOM, UTF-16LE/BE, Latin-1), and the locale decimal
// separator (a comma in semicolon-delimited European/Malaysian exports). Each
// record becomes a spreadsheet row, with numbers, booleans, and Excel errors
// coerced to typed cells unless TextOnly is set. Save/Write/Marshal serialize
// one sheet as evaluated cell values: numbers stay numeric, formulas are
// written as their computed values, and styles are not represented.
package csv

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

// Options configures CSV/TSV reading and writing. Zero values select
// auto-detection on read and UTF-8, comma, dot-decimal, LF on write.
type Options struct {
	// Delimiter is the field separator. On read, 0 auto-detects it from the
	// data (or uses tab for .tsv/.tab paths). On write, 0 defaults to ','
	// (tab for .tsv/.tab paths passed to Save).
	Delimiter rune

	// DecimalSeparator is the decimal mark used when parsing and formatting
	// numbers. On read, 0 auto-detects a comma decimal separator. On write,
	// 0 uses '.'.
	DecimalSeparator rune

	// Encoding selects the text encoding: "", "auto" (detect on read),
	// "utf-8", "utf-8-bom", "utf-16le", "utf-16be", or "latin-1". On write,
	// "" defaults to "utf-8".
	Encoding string

	// TextOnly disables type inference on read: every non-empty field is
	// imported as a string instead of a number, boolean, or error value.
	TextOnly bool

	// SheetName is the name of the sheet created on read. When empty, Open
	// derives it from the file name and Read uses "Sheet1".
	SheetName string

	// Sheet selects the 0-based sheet written by Save/Write/Marshal. The zero
	// value writes the first sheet. CSV cannot represent multiple sheets, so
	// callers should warn before saving a multi-sheet workbook.
	Sheet uint16

	// QuoteAll quotes every written field, not only fields that need it.
	QuoteAll bool

	// LineEnding selects the record separator on write: "" or "\n" (default),
	// "\r\n" (alias "crlf"), or "\r" (alias "cr").
	LineEnding string
}

// Dialect describes the layout detected by Sniff.
type Dialect struct {
	Delimiter        rune
	DecimalSeparator rune
	Encoding         string
}

// Sniff detects the delimiter, decimal separator, and encoding of delimited
// text. It never fails; when nothing conclusive is found it returns comma
// delimiters, a dot decimal separator, and UTF-8.
func Sniff(data []byte) Dialect {
	enc, text := decodeAuto(data)
	delim := detectDelimiter(text)
	if delim == 0 {
		delim = ','
	}
	dec := rune('.')
	if delim != ',' {
		dec = detectDecimalSeparator(text, delim)
	}
	return Dialect{Delimiter: delim, DecimalSeparator: dec, Encoding: enc}
}

// Open reads a .csv or .tsv file from disk into a single-sheet workbook.
func Open(path string, opts Options) (*engine.Workbook, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	o := opts
	if o.SheetName == "" {
		o.SheetName = sheetNameFromPath(path)
	}
	wb, err := readData(data, o, delimiterForPath(path))
	if err != nil {
		return nil, err
	}
	wb.SetFileName(path)
	return wb, nil
}

// Read parses delimited text from r into a single-sheet workbook.
func Read(r io.Reader, opts Options) (*engine.Workbook, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return readData(data, opts, 0)
}

// Save writes sheet opts.Sheet of wb to path as CSV/TSV.
func Save(wb *engine.Workbook, path string, opts Options) error {
	data, err := marshal(wb, opts, delimiterForPath(path))
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Write serializes sheet opts.Sheet of wb to w as CSV.
func Write(wb *engine.Workbook, w io.Writer, opts Options) error {
	data, err := Marshal(wb, opts)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// Marshal serializes sheet opts.Sheet of wb to CSV bytes.
func Marshal(wb *engine.Workbook, opts Options) ([]byte, error) {
	return marshal(wb, opts, 0)
}

// delimiterForPath returns the extension-implied delimiter, or 0 when the
// path does not select one.
func delimiterForPath(path string) rune {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".tsv", ".tab":
		return '\t'
	}
	return 0
}

func sheetNameFromPath(path string) string {
	base := filepath.Base(path)
	return sanitizeSheetName(strings.TrimSuffix(base, filepath.Ext(base)))
}

// sanitizeSheetName approximates Excel's sheet-name rules: at most 31
// characters, no []:*?/\ characters, and no leading/trailing apostrophes.
func sanitizeSheetName(name string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		switch r {
		case '[', ']', ':', '*', '?', '/', '\\':
			continue
		}
		b.WriteRune(r)
	}
	s := strings.TrimSpace(b.String())
	s = strings.Trim(s, "'")
	s = strings.TrimSpace(s)
	if s == "" {
		return "Sheet1"
	}
	if runes := []rune(s); len(runes) > 31 {
		s = strings.TrimSpace(string(runes[:31]))
		if s == "" {
			return "Sheet1"
		}
	}
	return s
}

func validDelimiter(d rune) error {
	switch d {
	case 0, '"', '\r', '\n':
		return fmt.Errorf("csv: invalid delimiter %q", d)
	}
	return nil
}
