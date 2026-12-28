package engine

import (
	"fmt"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// SetStyles installs an imported xl/styles.xml document plus the number-format
// code for each cell style index. Importers call this; the document is written
// back verbatim so fonts, fills, borders, and number formats survive a
// round-trip without being modeled.
func (wb *Workbook) SetStyles(xml []byte, formats []string) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	pre := wb.beginFullEditLocked()
	wb.stylesXML = append([]byte(nil), xml...)
	wb.styleFormats = append([]string(nil), formats...)
	wb.importedStyles = nil
	wb.markStyleDirtyLocked()
	wb.commitFullEditLocked("SetStyles", pre)
}

// SetCellStyle stores a cell's style index (0 clears it back to the default).
func (wb *Workbook) SetCellStyle(c cell.Coord, style uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkCellFormatEditableLocked(c); err != nil {
		return err
	}
	c = wb.mergeAnchorLocked(c)
	if err := wb.checkStyle(style); err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	if style == 0 {
		delete(wb.cellStyles, c)
	} else {
		wb.cellStyles[c] = style
	}
	wb.markStyleDirtyLocked()
	wb.commitFullEditLocked("SetCellStyle", pre)
	return nil
}

// CellStyle returns the style index that applies to a cell, resolving a cell
// override first and then row/column defaults (0 when none).
func (wb *Workbook) CellStyle(c cell.Coord) uint32 {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.effectiveStyleLocked(c)
}

// NumberFormat returns the number-format code for a style index. Style 0 is
// "General"; unknown indices return "".
func (wb *Workbook) NumberFormat(style uint32) string {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.formatForStyleLocked(style)
}

// CellStyle returns the resolved style index for a cell from the snapshot.
func (s *Snapshot) CellStyle(c cell.Coord) uint32 {
	return s.effectiveStyle(c)
}

// NumberFormat returns the number-format code for a style index.
func (s *Snapshot) NumberFormat(style uint32) string {
	return s.formatForStyle(style)
}

func formatForStyle(formats []string, style uint32) string {
	if style == 0 {
		return "General"
	}
	if int(style) < len(formats) && formats[style] != "" {
		return formats[style]
	}
	return ""
}

// checkStyle reports an error when a caller references a style the workbook
// does not know.
func (wb *Workbook) checkStyle(style uint32) error {
	if style != 0 && int(style) >= len(wb.styleFormats) {
		if _, ok := wb.styleSpecs[style]; !ok {
			return fmt.Errorf("engine: style %d does not exist", style)
		}
	}
	return nil
}
