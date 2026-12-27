// Package xls reads legacy Excel Binary File Format (.xls, BIFF8 / Excel
// 97-2003) workbooks into the engine workbook model. Writing .xls is not
// supported; use .xlsx for authoring.
//
// The importer reads the OLE2 compound document (Workbook stream), workbook
// globals (sheets, shared strings, fonts, XF styles, number formats, date
// mode, external sheet references), and worksheet records: values, bools,
// errors, shared/rich strings, merges, column widths, row heights, hidden
// rows/columns, and formulas reconstructed from BIFF8 Ptg token streams
// (including shared formulas and cross-sheet references). Formulas the token
// decoder cannot reconstruct fall back to their cached result values.
package xls

import (
	"fmt"
	"io"
	"os"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

// Open reads an .xls file from disk into a workbook.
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

// Read parses an .xls compound document from r into a new workbook.
func Read(r io.ReaderAt, size int64) (*engine.Workbook, error) {
	data, err := io.ReadAll(io.NewSectionReader(r, 0, size))
	if err != nil {
		return nil, err
	}
	cfb, err := openCFB(data)
	if err != nil {
		return nil, err
	}
	stream, err := cfb.stream("Workbook")
	if err != nil {
		if _, bookErr := cfb.stream("Book"); bookErr == nil {
			return nil, fmt.Errorf("xls: BIFF5/BIFF7 workbooks are not supported (BIFF8 required)")
		}
		return nil, err
	}
	return parseWorkbook(stream)
}
