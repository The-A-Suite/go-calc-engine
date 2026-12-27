package engine

import (
	"sort"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// CircularReferences returns the dependency cycles among formula cells as
// strongly-connected components, each sorted by coordinate. A self-referencing
// cell appears as a one-element component. Components are sorted by their
// first coordinate.
//
// Only static precedences are considered; dynamic references (OFFSET/INDIRECT)
// that introduce cycles at evaluation time are not reported here.
func (wb *Workbook) CircularReferences() [][]cell.Coord {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	nodes, adj, err := wb.ensureFullGraphLocked()
	if err != nil || len(nodes) == 0 {
		return nil
	}
	comps := stronglyConnected(nodes, adj)
	var out [][]cell.Coord
	for _, comp := range comps {
		if len(comp) > 1 {
			out = append(out, comp)
			continue
		}
		c := comp[0]
		for _, dep := range adj[c] {
			if dep == c {
				out = append(out, comp)
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) == 0 || len(out[j]) == 0 {
			return len(out[i]) < len(out[j])
		}
		return out[i][0] < out[j][0]
	})
	return out
}
