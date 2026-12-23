package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// Hyperlink associates a cell with an external URL (Target) or an internal
// workbook reference (Location). RelID preserves the imported .xlsx
// relationship id so unchanged external links can reuse their relationship.
type Hyperlink struct {
	Sheet    uint16
	Row      uint32
	Col      uint32
	Target   string
	Location string
	Tooltip  string
	Display  string
	RelID    string
}

func (h Hyperlink) coord() cell.Coord {
	return cell.MakeCoord(h.Sheet, h.Row, h.Col)
}

func normalizeHyperlink(h Hyperlink) (Hyperlink, error) {
	h.Target = strings.TrimSpace(h.Target)
	h.Location = strings.TrimSpace(h.Location)
	if h.Target == "" && h.Location == "" {
		return Hyperlink{}, fmt.Errorf("engine: hyperlink requires Target or Location")
	}
	if h.Row >= cell.MaxRows || h.Col >= cell.MaxCols {
		return Hyperlink{}, fmt.Errorf("engine: hyperlink cell out of bounds")
	}
	return h, nil
}

// SetHyperlink adds or replaces a cell hyperlink.
func (wb *Workbook) SetHyperlink(h Hyperlink) error {
	normalized, err := normalizeHyperlink(h)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(normalized.Sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", normalized.Sheet)
	}
	if err := wb.checkSheetPermissionLocked(normalized.Sheet, permInsertHyperlinks); err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	wb.hyperlinks[normalized.coord()] = normalized
	wb.publishLocked()
	wb.commitFullEditLocked("SetHyperlink", pre)
	return nil
}

// DeleteHyperlink removes a cell hyperlink and reports whether it existed.
func (wb *Workbook) DeleteHyperlink(sheet uint16, row, col uint32) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return false
	}
	coord := cell.MakeCoord(sheet, row, col)
	if _, ok := wb.hyperlinks[coord]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.hyperlinks, coord)
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteHyperlink", pre)
	return true
}

// Hyperlink returns the cell hyperlink at the coordinate.
func (wb *Workbook) Hyperlink(sheet uint16, row, col uint32) (Hyperlink, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	h, ok := wb.hyperlinks[cell.MakeCoord(sheet, row, col)]
	return h, ok
}

// Hyperlinks returns all cell hyperlinks sorted by sheet, row, and column.
func (wb *Workbook) Hyperlinks() []Hyperlink {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.hyperlinksListLocked()
}

func (wb *Workbook) hyperlinksListLocked() []Hyperlink {
	out := make([]Hyperlink, 0, len(wb.hyperlinks))
	for _, h := range wb.hyperlinks {
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sheet != out[j].Sheet {
			return out[i].Sheet < out[j].Sheet
		}
		if out[i].Row != out[j].Row {
			return out[i].Row < out[j].Row
		}
		return out[i].Col < out[j].Col
	})
	return out
}

// Hyperlink returns a snapshot cell hyperlink.
func (s *Snapshot) Hyperlink(sheet uint16, row, col uint32) (Hyperlink, bool) {
	for _, h := range s.Hyperlinks {
		if h.Sheet == sheet && h.Row == row && h.Col == col {
			return h, true
		}
	}
	return Hyperlink{}, false
}
