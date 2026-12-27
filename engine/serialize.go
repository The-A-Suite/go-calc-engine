package engine

import (
	"fmt"
	"strconv"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

// CellValueData is a JSON-friendly projection of a scalar cell value. Strings
// and error literals are resolved so no interned or slab handles leak into a
// transport payload.
type CellValueData struct {
	Kind   string  `json:"kind"`
	Number float64 `json:"number,omitempty"`
	Bool   bool    `json:"bool,omitempty"`
	Text   string  `json:"text,omitempty"`
	Error  string  `json:"error,omitempty"`
}

// CellUpdate is a JSON-friendly view of a single changed cell.
type CellUpdate struct {
	Sheet uint16        `json:"sheet"`
	Row   uint32        `json:"row"`
	Col   uint32        `json:"col"`
	Ref   string        `json:"ref"`
	Old   CellValueData `json:"old"`
	New   CellValueData `json:"new"`
}

// PatchUpdate is a JSON-friendly projection of a recalculation patch. Cells is
// sorted in the same deterministic order as Patch.Cells.
type PatchUpdate struct {
	SchemaVersion uint16       `json:"schemaVersion"`
	Epoch         uint64       `json:"epoch"`
	DurationNs    int64        `json:"durationNs"`
	DirtyCount    int          `json:"dirtyCount"`
	EvalCount     int          `json:"evalCount"`
	Cells         []CellUpdate `json:"cells"`
}

// DisplayCell is a JSON-friendly formatted cell for a UI viewport or range
// render. Value carries the resolved raw result; Display and Meta carry the
// engine's Excel-compatible rendered text and presentation metadata.
type DisplayCell struct {
	Sheet   uint16             `json:"sheet"`
	Row     uint32             `json:"row"`
	Col     uint32             `json:"col"`
	Ref     string             `json:"ref"`
	Value   CellValueData      `json:"value"`
	Display string             `json:"display"`
	Meta    format.SectionMeta `json:"meta"`
}

func cellRef(c cell.Coord) string {
	return cell.ColumnName(c.Col()) + strconv.FormatUint(uint64(c.Row())+1, 10)
}

func formatCellValue(v cell.CellValue, in *intern.Interner) CellValueData {
	out := CellValueData{Kind: v.Type.String()}
	switch v.Type {
	case cell.TypeNumber:
		out.Number = v.Num
	case cell.TypeBool:
		out.Bool = v.Bool
	case cell.TypeString:
		if in != nil {
			out.Text = in.Get(v.Handle)
		}
	case cell.TypeError:
		out.Error = v.Err.Literal()
	}
	return out
}

func encodePatch(p Patch, in *intern.Interner) PatchUpdate {
	out := PatchUpdate{
		SchemaVersion: p.SchemaVersion,
		Epoch:         p.Epoch,
		DurationNs:    p.DurationNs,
		DirtyCount:    p.DirtyCount,
		EvalCount:     p.EvalCount,
		Cells:         make([]CellUpdate, 0, len(p.Cells)),
	}
	for _, pc := range p.Cells {
		out.Cells = append(out.Cells, CellUpdate{
			Sheet: pc.Coord.Sheet(),
			Row:   pc.Coord.Row(),
			Col:   pc.Coord.Col(),
			Ref:   cellRef(pc.Coord),
			Old:   formatCellValue(pc.Old, in),
			New:   formatCellValue(pc.New, in),
		})
	}
	return out
}

// EncodePatch converts a recalculation patch into a JSON-friendly update with
// interned string handles resolved against the snapshot. The snapshot should
// represent the state after the calculation that produced p (usually
// wb.PublishSnapshot()).
func (s *Snapshot) EncodePatch(p Patch) PatchUpdate {
	var in *intern.Interner
	if s != nil {
		in = s.In
	}
	return encodePatch(p, in)
}

// EncodePatch converts a recalculation patch into a JSON-friendly update with
// interned string handles resolved against the workbook's interner.
func (wb *Workbook) EncodePatch(p Patch) PatchUpdate {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return encodePatch(p, wb.in)
}

func validateRange(sheetCount int, sheet uint16, r1, c1, r2, c2 uint32) error {
	if int(sheet) >= sheetCount {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	if r1 > r2 || c1 > c2 {
		return fmt.Errorf("engine: invalid range (%d,%d)-(%d,%d)", r1, c1, r2, c2)
	}
	if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
		return fmt.Errorf("engine: range out of bounds (%d,%d)-(%d,%d)", r1, c1, r2, c2)
	}
	return nil
}

// ViewportCells returns formatted, non-empty-or-styled cells in the inclusive
// rectangle in row-major order. Empty unstyled coordinates are omitted (a UI
// can render them as blank); cells with a style index are included so their
// formatting metadata reaches the viewport. The snapshot is read without
// locking.
func (s *Snapshot) ViewportCells(sheet uint16, r1, c1, r2, c2 uint32, opts format.DisplayOptions) ([]DisplayCell, error) {
	if err := validateRange(len(s.Sheets), sheet, r1, c1, r2, c2); err != nil {
		return nil, err
	}
	if opts.DateSystem == 0 && s.Date1904 {
		opts.DateSystem = format.Date1904
	}
	var out []DisplayCell
	for r := r1; r <= r2; r++ {
		for c := c1; c <= c2; c++ {
			coord := cell.MakeCoord(sheet, r, c)
			v := s.CellAt(coord)
			style := s.effectiveStyle(coord)
			if v.Type == cell.TypeEmpty && style == 0 {
				continue
			}
			pattern := s.formatForStyle(style)
			text := ""
			if v.Type == cell.TypeString && s.In != nil {
				text = s.In.Get(v.Handle)
			}
			res, err := displayCellValue(v, text, pattern, opts)
			if err != nil {
				return nil, err
			}
			out = append(out, DisplayCell{
				Sheet:   sheet,
				Row:     r,
				Col:     c,
				Ref:     cellRef(coord),
				Value:   formatCellValue(v, s.In),
				Display: res.Text,
				Meta:    res.Meta,
			})
		}
	}
	return out, nil
}

// ViewportCells returns formatted cells from the live workbook after applying
// the pending automatic calculation policy, using the same sparse row-major
// contract as Snapshot.ViewportCells.
func (wb *Workbook) ViewportCells(sheet uint16, r1, c1, r2, c2 uint32, opts format.DisplayOptions) ([]DisplayCell, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := validateRange(len(wb.sheets), sheet, r1, c1, r2, c2); err != nil {
		return nil, err
	}
	wb.maybeAutoCalcLocked()
	if opts.DateSystem == 0 && wb.date1904 {
		opts.DateSystem = format.Date1904
	}
	var out []DisplayCell
	for r := r1; r <= r2; r++ {
		for c := c1; c <= c2; c++ {
			coord := cell.MakeCoord(sheet, r, c)
			v := wb.cellLocked(coord)
			style := wb.effectiveStyleLocked(coord)
			if v.Type == cell.TypeEmpty && style == 0 {
				continue
			}
			pattern := wb.formatForStyleLocked(style)
			text := ""
			if v.Type == cell.TypeString {
				text = wb.in.Get(v.Handle)
			}
			res, err := displayCellValue(v, text, pattern, opts)
			if err != nil {
				return nil, err
			}
			out = append(out, DisplayCell{
				Sheet:   sheet,
				Row:     r,
				Col:     c,
				Ref:     cellRef(coord),
				Value:   formatCellValue(v, wb.in),
				Display: res.Text,
				Meta:    res.Meta,
			})
		}
	}
	return out, nil
}
