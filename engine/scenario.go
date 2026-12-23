package engine

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// ScenarioInput assigns one input cell value for a what-if scenario.
type ScenarioInput struct {
	Coord cell.Coord
	Value cell.CellValue
}

// Scenario is a named set of input-cell assignments used for sensitivity
// analysis without permanently mutating the workbook. Comment, User, Locked,
// and Hidden mirror the OOXML scenario attributes so scenario metadata
// round-trips through .xlsx and .calcbin.
type Scenario struct {
	Name    string
	Inputs  []ScenarioInput
	Comment string
	User    string
	Locked  bool
	Hidden  bool
}

func (s Scenario) clone() Scenario {
	out := s
	out.Inputs = append([]ScenarioInput(nil), s.Inputs...)
	return out
}

// ScenarioResult holds the requested output values for one evaluated scenario.
type ScenarioResult struct {
	Name    string
	Outputs []cell.CellValue
}

func normalizeScenarioName(name string) (display, key string, err error) {
	display = strings.TrimSpace(name)
	if display == "" {
		return "", "", fmt.Errorf("engine: scenario name must not be empty")
	}
	return display, strings.ToLower(display), nil
}

func (wb *Workbook) validateScenarioInputsLocked(inputs []ScenarioInput) error {
	seen := make(map[cell.Coord]bool, len(inputs))
	for _, in := range inputs {
		cell.AssertStoredValid(in.Value)
		if int(in.Coord.Sheet()) >= len(wb.sheets) {
			return fmt.Errorf("engine: scenario input sheet %d does not exist", in.Coord.Sheet())
		}
		if seen[in.Coord] {
			return fmt.Errorf("engine: duplicate scenario input %v", in.Coord)
		}
		seen[in.Coord] = true
	}
	return nil
}

// SetScenario stores or replaces a named what-if scenario.
func (wb *Workbook) SetScenario(s Scenario) error {
	display, key, err := normalizeScenarioName(s.Name)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.validateScenarioInputsLocked(s.Inputs); err != nil {
		return err
	}
	for _, in := range s.Inputs {
		if err := wb.checkSheetPermissionLocked(in.Coord.Sheet(), permScenarios); err != nil {
			return err
		}
	}
	cp := s.clone()
	cp.Name = display
	sort.Slice(cp.Inputs, func(i, j int) bool { return cp.Inputs[i].Coord < cp.Inputs[j].Coord })
	pre := wb.beginFullEditLocked()
	wb.scenarios[key] = cp
	wb.commitFullEditLocked("SetScenario", pre)
	return nil
}

// DeleteScenario removes a named scenario.
func (wb *Workbook) DeleteScenario(name string) bool {
	key := strings.ToLower(strings.TrimSpace(name))
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.scenarios[key]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.scenarios, key)
	wb.commitFullEditLocked("DeleteScenario", pre)
	return true
}

// Scenario looks up a stored scenario by name (case-insensitive).
func (wb *Workbook) Scenario(name string) (Scenario, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	wb.mu.Lock()
	defer wb.mu.Unlock()
	s, ok := wb.scenarios[key]
	if !ok {
		return Scenario{}, false
	}
	return s.clone(), true
}

// Scenarios returns stored scenarios sorted by name.
func (wb *Workbook) Scenarios() []Scenario {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.scenariosListLocked()
}

func (wb *Workbook) scenariosListLocked() []Scenario {
	out := make([]Scenario, 0, len(wb.scenarios))
	for _, s := range wb.scenarios {
		out = append(out, s.clone())
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// EvaluateScenario temporarily applies inputs, recalculates the workbook,
// and returns the values of outputs. The workbook state is restored before
// returning, so no scenario inputs or recalculated values persist.
func (wb *Workbook) EvaluateScenario(inputs []ScenarioInput, outputs []cell.Coord) ([]cell.CellValue, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.evaluateScenarioInputsLocked(inputs, outputs)
}

func (wb *Workbook) evaluateScenarioInputsLocked(inputs []ScenarioInput, outputs []cell.Coord) ([]cell.CellValue, error) {
	if err := wb.validateScenarioInputsLocked(inputs); err != nil {
		return nil, err
	}
	for _, out := range outputs {
		if int(out.Sheet()) >= len(wb.sheets) {
			return nil, fmt.Errorf("engine: scenario output sheet %d does not exist", out.Sheet())
		}
	}
	pre := wb.captureStateLocked()
	rollback := func(err error) ([]cell.CellValue, error) {
		wb.restoreStateLocked(pre)
		wb.publishLocked()
		return nil, err
	}
	for _, in := range inputs {
		if err := wb.checkCellEditableLocked(in.Coord); err != nil {
			return rollback(err)
		}
		coord := wb.mergeAnchorLocked(in.Coord)
		if wb.isGhostLocked(coord) {
			return rollback(ErrSpillProtected)
		}
		wb.setValueLocked(coord, in.Value)
	}
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		return rollback(err)
	}
	results := make([]cell.CellValue, len(outputs))
	for i, out := range outputs {
		results[i] = wb.cellLocked(out)
	}
	wb.restoreStateLocked(pre)
	wb.publishLocked()
	return results, nil
}

// ApplyScenario evaluates a stored scenario and returns its output values
// without changing the workbook.
func (wb *Workbook) ApplyScenario(name string, outputs []cell.Coord) ([]cell.CellValue, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(name))
	s, ok := wb.scenarios[key]
	if !ok {
		return nil, fmt.Errorf("engine: scenario %q does not exist", name)
	}
	return wb.evaluateScenarioInputsLocked(s.Inputs, outputs)
}

// EvaluateScenarios evaluates each scenario in order against the same base
// workbook state and returns outputs aligned with scenarios.
func (wb *Workbook) EvaluateScenarios(scenarios []Scenario, outputs []cell.Coord) ([]ScenarioResult, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	results := make([]ScenarioResult, 0, len(scenarios))
	for _, s := range scenarios {
		vals, err := wb.evaluateScenarioInputsLocked(s.Inputs, outputs)
		if err != nil {
			return nil, err
		}
		results = append(results, ScenarioResult{Name: s.Name, Outputs: vals})
	}
	return results, nil
}
