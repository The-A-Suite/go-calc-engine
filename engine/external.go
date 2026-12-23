package engine

import (
	"fmt"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// RenderHint aliases formula.RenderHint for host consumers.
type RenderHint = formula.RenderHint

// SetExternalResolver installs the host resolver for external-data functions.
// It marks the workbook dirty so volatile external formulas re-evaluate on the
// next calculation.
func (wb *Workbook) SetExternalResolver(r formula.ExternalResolver) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.externalResolver = r
	wb.markAllDirtyLocked()
	wb.publishLocked()
}

// ExternalResolver returns the installed external-data resolver.
func (wb *Workbook) ExternalResolver() formula.ExternalResolver {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.externalResolver
}

// SetExternalRefResolver installs the host resolver used by external workbook
// references such as [Book1.xlsx]Sheet1!A1. It marks the workbook dirty so
// external formulas re-evaluate on the next calculation.
func (wb *Workbook) SetExternalRefResolver(r formula.ExternalRefResolver) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.externalRefResolver = r
	wb.markAllDirtyLocked()
	wb.publishLocked()
}

// ExternalRefResolver returns the installed external workbook reference
// resolver.
func (wb *Workbook) ExternalRefResolver() formula.ExternalRefResolver {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.externalRefResolver
}

// SetPhoneticResolver installs the host resolver used by PHONETIC. It marks
// the workbook dirty so phonetic formulas refresh on the next calculation.
func (wb *Workbook) SetPhoneticResolver(r formula.PhoneticResolver) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.phoneticResolver = r
	wb.markAllDirtyLocked()
	wb.publishLocked()
}

// PhoneticResolver returns the installed PHONETIC resolver.
func (wb *Workbook) PhoneticResolver() formula.PhoneticResolver {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.phoneticResolver
}

// InvalidateExternalData marks volatile/external formulas dirty so the next
// Calculate or automatic read refreshes cached external values.
func (wb *Workbook) InvalidateExternalData() {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.markAllDirtyLocked()
	wb.publishLocked()
}

// RenderHints returns a copy of the workbook's current render hints.
func (wb *Workbook) RenderHints() map[cell.Coord]RenderHint {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.renderHintsCopyLocked()
}

func (wb *Workbook) renderHintsCopyLocked() map[cell.Coord]RenderHint {
	if len(wb.renderHints) == 0 {
		return nil
	}
	out := make(map[cell.Coord]RenderHint, len(wb.renderHints))
	for k, v := range wb.renderHints {
		out[k] = cloneRenderHint(v)
	}
	return out
}

func cloneRenderHint(h RenderHint) RenderHint {
	out := h
	out.Args = append([]string(nil), h.Args...)
	if h.Range != nil {
		r := *h.Range
		out.Range = &r
	}
	return out
}

// RenderHintAt returns the render hint for one cell.
func (wb *Workbook) RenderHintAt(coord cell.Coord) (RenderHint, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	h, ok := wb.renderHints[coord]
	if !ok {
		return RenderHint{}, false
	}
	return cloneRenderHint(h), true
}

// SetRenderHint attaches a render hint to a cell (for hosts that populate hints
// manually). The operation is undoable and validated against the sheet index.
func (wb *Workbook) SetRenderHint(coord cell.Coord, hint RenderHint) error {
	if hint.Kind == "" {
		return fmt.Errorf("engine: render hint requires a kind")
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(coord.Sheet()) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", coord.Sheet())
	}
	pre := wb.beginFullEditLocked()
	wb.renderHints[coord] = cloneRenderHint(hint)
	wb.publishLocked()
	wb.commitFullEditLocked("SetRenderHint", pre)
	return nil
}

// DeleteRenderHint removes a render hint from a cell.
func (wb *Workbook) DeleteRenderHint(coord cell.Coord) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.renderHints[coord]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.renderHints, coord)
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteRenderHint", pre)
	return true
}

// setCalcRenderHintsLocked records hints produced while evaluating a cell.
func (wb *Workbook) setCalcRenderHintsLocked(coord cell.Coord, hints []formula.RenderHint) {
	if len(hints) == 0 {
		if wb.renderHints != nil {
			delete(wb.renderHints, coord)
		}
		return
	}
	if wb.renderHints == nil {
		wb.renderHints = make(map[cell.Coord]RenderHint)
	}
	wb.renderHints[coord] = cloneRenderHint(hints[len(hints)-1])
}

// RenderHintAt returns a render hint from a snapshot.
func (s *Snapshot) RenderHintAt(coord cell.Coord) (RenderHint, bool) {
	h, ok := s.RenderHints[coord]
	if !ok {
		return RenderHint{}, false
	}
	return cloneRenderHint(h), true
}
