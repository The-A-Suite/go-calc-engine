package engine

import (
	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

// ReferenceStyle selects the reference notation a host displays and accepts
// for formula input. Formulas themselves are always stored canonically in A1
// notation, matching OOXML formula storage.
type ReferenceStyle uint8

const (
	// ReferenceStyleA1 is the default A1 reference style.
	ReferenceStyleA1 ReferenceStyle = iota
	// ReferenceStyleR1C1 selects R1C1 display/input conventions.
	ReferenceStyleR1C1
)

// SetReferenceStyle sets the workbook reference-style preference. The style is
// presentation and input metadata only: formulas remain stored canonically in
// A1. The change participates in undo/redo and persists through snapshots,
// .calcbin, and .xlsx calcPr refMode.
func (wb *Workbook) SetReferenceStyle(style ReferenceStyle) {
	if style != ReferenceStyleR1C1 {
		style = ReferenceStyleA1
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if wb.referenceStyle == style {
		return
	}
	pre := wb.beginFullEditLocked()
	wb.referenceStyle = style
	wb.publishLocked()
	wb.commitFullEditLocked("SetReferenceStyle", pre)
}

// ReferenceStyle reports the workbook reference-style preference.
func (wb *Workbook) ReferenceStyle() ReferenceStyle {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.referenceStyle
}

// SetR1C1Formula converts an R1C1 formula relative to c into canonical A1
// notation and stores the resulting formula in c.
func (wb *Workbook) SetR1C1Formula(c cell.Coord, text string) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkCellEditableLocked(c); err != nil {
		return err
	}
	c = wb.mergeAnchorLocked(c)
	if wb.isGhostLocked(c) {
		return ErrSpillProtected
	}
	canonical, err := formula.FromR1C1(text, c)
	if err != nil {
		return err
	}
	var issues []DataValidationIssue
	if candidate, ok := wb.validationFormulaCandidateLocked(canonical, c.Sheet(), c); ok {
		var verr error
		issues, verr = wb.validationIssuesForWriteLocked(c, candidate)
		if verr != nil {
			return verr
		}
	}
	full, preFull, pre := wb.beginFormulaAwareEditLocked(c.Sheet(), c)
	if err := wb.setFormulaLocked(c, canonical); err != nil {
		if full && preFull != nil {
			wb.restoreStateLocked(preFull)
		}
		return err
	}
	wb.applyValidationIssuesLocked(c, issues)
	wb.commitFormulaAwareEditLocked("SetR1C1Formula", full, preFull, []cell.Coord{c}, pre)
	return nil
}

func convertToR1C1(text string, c cell.Coord, sheets formula.SheetResolver) (string, bool) {
	out, err := formula.ToR1C1(text, sheets, c)
	if err != nil {
		return "", false
	}
	return out, true
}

func (wb *Workbook) formulaTextLocked(c cell.Coord) (string, bool) {
	if id, ok := wb.formulas[c]; ok {
		return wb.in.Get(id), true
	}
	if id, ok := wb.opaqueFormulas[c]; ok {
		return wb.in.Get(id), true
	}
	return "", false
}

// R1C1FormulaText returns the R1C1 representation of a cell's stored A1
// formula relative to that cell. It returns false when the cell has no formula
// or when the stored text cannot be converted.
func (wb *Workbook) R1C1FormulaText(c cell.Coord) (string, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	text, ok := wb.formulaTextLocked(c)
	if !ok {
		return "", false
	}
	return convertToR1C1(text, c, wb.sheetResolverLocked())
}

// R1C1FormulaText returns the R1C1 representation of a cell's stored formula
// relative to that cell, using the snapshot's sheet table.
func (s *Snapshot) R1C1FormulaText(c cell.Coord) (string, bool) {
	text, ok := s.FormulaText(c)
	if !ok {
		return "", false
	}
	return convertToR1C1(text, c, snapshotSheetResolver{s})
}
