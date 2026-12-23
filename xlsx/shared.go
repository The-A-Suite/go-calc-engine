package xlsx

import (
	"sort"
	"strconv"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// sharedFormulaCell describes a cell's membership in a compressed shared
// formula group. The master cell carries the group's formula text and range;
// slave cells reference the group by si only.
type sharedFormulaCell struct {
	si     int
	master bool
	ref    string
}

type sharedCandidate struct {
	coords     []cell.Coord
	masterText string
	ref        string
	origBytes  int
	savings    int
}

func sharedEligible(snap *engine.Snapshot, oc outCell) bool {
	if oc.formula == "" {
		return false
	}
	if _, ok := snap.ArrayRefs[oc.coord]; ok {
		return false
	}
	if _, ok := snap.OpaqueFormulas[oc.coord]; ok {
		return false
	}
	return true
}

func shiftMatches(masterText string, sheet uint16, lookup sheetLookup, dr, dc int, want string) bool {
	shifted, err := formula.ShiftFormula(masterText, sheet, lookup, dr, dc)
	return err == nil && shifted == want
}

func outCellCoords(cells []outCell) []cell.Coord {
	out := make([]cell.Coord, len(cells))
	for i := range cells {
		out[i] = cells[i].coord
	}
	return out
}

// planSharedFormulas groups translated-equivalent formulas into shared-formula
// groups when doing so reduces the serialized worksheet size. Candidates are
// detected along horizontal and vertical runs, then selected deterministically
// without overlaps.
func planSharedFormulas(snap *engine.Snapshot, sheet uint16, cells []outCell, lookup sheetLookup) map[cell.Coord]sharedFormulaCell {
	if len(cells) < 2 {
		return nil
	}
	formulaByCoord := make(map[cell.Coord]string, len(cells))
	eligible := make(map[cell.Coord]bool, len(cells))
	for _, oc := range cells {
		if sharedEligible(snap, oc) {
			eligible[oc.coord] = true
			formulaByCoord[oc.coord] = oc.formula
		}
	}
	if len(formulaByCoord) < 2 {
		return nil
	}

	var cands []sharedCandidate
	addCandidate := func(coords []cell.Coord) {
		if len(coords) < 2 {
			return
		}
		master := coords[0]
		masterText := formulaByCoord[master]
		orig := 0
		for _, co := range coords {
			text := formulaByCoord[co]
			dr := int(co.Row()) - int(master.Row())
			dc := int(co.Col()) - int(master.Col())
			if (dr != 0 || dc != 0) && !shiftMatches(masterText, sheet, lookup, dr, dc, text) {
				return
			}
			orig += 7 + len(esc(encodeOOXMLText(text)))
		}
		last := coords[len(coords)-1]
		ref := rangeRef(master.Row(), master.Col(), last.Row(), last.Col())
		cands = append(cands, sharedCandidate{
			coords:     coords,
			masterText: masterText,
			ref:        ref,
			origBytes:  orig,
		})
	}

	// Horizontal runs: adjacent cells in the same row.
	type sharedRowSeg struct {
		startCol, endCol uint32
		coords           []cell.Coord
		startText        string
	}
	rowSegs := make(map[uint32][]sharedRowSeg)
	var rowOrder []uint32
	for i := 0; i < len(cells); {
		row := cells[i].coord.Row()
		j := i + 1
		for j < len(cells) && cells[j].coord.Row() == row {
			j++
		}
		rowOrder = append(rowOrder, row)
		addSeg := func(coords []cell.Coord) {
			if len(coords) == 0 {
				return
			}
			addCandidate(coords)
			rowSegs[row] = append(rowSegs[row], sharedRowSeg{
				startCol:  coords[0].Col(),
				endCol:    coords[len(coords)-1].Col(),
				coords:    coords,
				startText: formulaByCoord[coords[0]],
			})
		}
		runStart := -1
		for k := i; k < j; k++ {
			oc := cells[k]
			if !eligible[oc.coord] {
				if runStart >= 0 {
					addSeg(outCellCoords(cells[runStart:k]))
					runStart = -1
				}
				continue
			}
			if runStart < 0 {
				runStart = k
				continue
			}
			prev := cells[k-1]
			if oc.coord.Col() != prev.coord.Col()+1 || !eligible[prev.coord] ||
				!shiftMatches(prev.formula, sheet, lookup, 0, 1, oc.formula) {
				addSeg(outCellCoords(cells[runStart:k]))
				runStart = k
			}
		}
		if runStart >= 0 {
			addSeg(outCellCoords(cells[runStart:j]))
		}
		i = j
	}

	// Vertical runs: adjacent cells in the same column.
	type verticalRun struct {
		last     cell.Coord
		lastText string
		coords   []cell.Coord
	}
	states := make(map[uint32]*verticalRun)
	for _, oc := range cells {
		col := oc.coord.Col()
		if !eligible[oc.coord] {
			if st, ok := states[col]; ok {
				addCandidate(st.coords)
				delete(states, col)
			}
			continue
		}
		st := states[col]
		if st != nil && st.last.Row()+1 == oc.coord.Row() &&
			shiftMatches(st.lastText, sheet, lookup, 1, 0, oc.formula) {
			st.coords = append(st.coords, oc.coord)
			st.last = oc.coord
			st.lastText = oc.formula
			continue
		}
		if st != nil {
			addCandidate(st.coords)
		}
		states[col] = &verticalRun{
			last:     oc.coord,
			lastText: oc.formula,
			coords:   []cell.Coord{oc.coord},
		}
	}
	for _, st := range states {
		addCandidate(st.coords)
	}

	// Rectangular blocks: consecutive rows with identical horizontal segment
	// bounds and matching vertical translation form one 2-D shared group.
	type rectState struct {
		coords        []cell.Coord
		rowCount      int
		lastRow       uint32
		lastStartText string
	}
	active := make(map[[2]uint32]*rectState)
	finalize := func(st *rectState) {
		if st != nil && st.rowCount > 1 {
			addCandidate(st.coords)
		}
	}
	for _, row := range rowOrder {
		next := make(map[[2]uint32]*rectState)
		for _, seg := range rowSegs[row] {
			key := [2]uint32{seg.startCol, seg.endCol}
			if st := active[key]; st != nil && st.lastRow+1 == row &&
				shiftMatches(st.lastStartText, sheet, lookup, 1, 0, seg.startText) {
				st.coords = append(st.coords, seg.coords...)
				st.rowCount++
				st.lastRow = row
				st.lastStartText = seg.startText
				next[key] = st
				continue
			}
			next[key] = &rectState{
				coords:        append([]cell.Coord(nil), seg.coords...),
				rowCount:      1,
				lastRow:       row,
				lastStartText: seg.startText,
			}
		}
		for key, st := range active {
			if next[key] != st {
				finalize(st)
			}
		}
		active = next
	}
	for _, st := range active {
		finalize(st)
	}
	if len(cands) == 0 {
		return nil
	}

	// Estimate serialized savings. Digits use the maximum si width so a kept
	// group never grows the output.
	digits := len(strconv.Itoa(len(cands)))
	if digits < 1 {
		digits = 1
	}
	kept := cands[:0]
	for _, c := range cands {
		masterOpen := len(`<f t="shared" ref="`) + len(c.ref) + len(`" si="`) + digits + len(`">`)
		slaveLen := len(`<f t="shared" si="`) + digits + len(`"/>`)
		sharedBytes := masterOpen + len(esc(encodeOOXMLText(c.masterText))) + len(`</f>`) + (len(c.coords)-1)*slaveLen
		c.savings = c.origBytes - sharedBytes
		if c.savings > 0 {
			kept = append(kept, c)
		}
	}
	cands = kept
	if len(cands) == 0 {
		return nil
	}

	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if a.savings != b.savings {
			return a.savings > b.savings
		}
		ar, ac := a.coords[0].Row(), a.coords[0].Col()
		br, bc := b.coords[0].Row(), b.coords[0].Col()
		if ar != br {
			return ar < br
		}
		if ac != bc {
			return ac < bc
		}
		if len(a.coords) != len(b.coords) {
			return len(a.coords) > len(b.coords)
		}
		return a.ref < b.ref
	})

	result := make(map[cell.Coord]sharedFormulaCell)
	used := make(map[cell.Coord]bool)
	si := 0
	for _, c := range cands {
		overlap := false
		for _, co := range c.coords {
			if used[co] {
				overlap = true
				break
			}
		}
		if overlap {
			continue
		}
		for idx, co := range c.coords {
			used[co] = true
			if idx == 0 {
				result[co] = sharedFormulaCell{si: si, master: true, ref: c.ref}
			} else {
				result[co] = sharedFormulaCell{si: si}
			}
		}
		si++
	}
	if len(result) == 0 {
		return nil
	}
	return result
}
