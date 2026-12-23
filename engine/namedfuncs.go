package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/formula"
)

// NamedFunctionParameter describes one named-function argument. Name matches
// the LAMBDA parameter (case-insensitively); Description is editor metadata.
type NamedFunctionParameter struct {
	Name        string
	Description string
}

// NamedFunction is a Google Sheets-style named function: a workbook-scoped
// LAMBDA with optional description/help metadata. It is also installed as a
// workbook defined name so formulas can call it directly.
type NamedFunction struct {
	Name        string
	Formula     string
	Description string
	HelpURL     string
	Parameters  []NamedFunctionParameter
}

func (f NamedFunction) clone() NamedFunction {
	out := f
	out.Parameters = append([]NamedFunctionParameter(nil), f.Parameters...)
	return out
}

// SetNamedFunction defines or replaces a named function. The formula must be a
// LAMBDA expression. Parameter metadata, when supplied, must match the LAMBDA
// parameter list; otherwise parameter names are derived from the LAMBDA.
func (wb *Workbook) SetNamedFunction(fn NamedFunction) error {
	name, err := normalizeName(fn.Name)
	if err != nil {
		return err
	}
	text := strings.TrimSpace(fn.Formula)
	if text == "" {
		return fmt.Errorf("engine: named function %q requires a formula", fn.Name)
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	node, err := formula.ParseWithSheets(text, 0, wb.sheetResolverLocked())
	if err != nil {
		return err
	}
	call, ok := node.(*formula.CallNode)
	if !ok || !strings.EqualFold(call.Name, "LAMBDA") {
		return fmt.Errorf("engine: named function %q must be a LAMBDA", fn.Name)
	}
	params, err := namedFunctionParameters(fn, call)
	if err != nil {
		return err
	}
	prog, err := compileDeferredFormula(node)
	if err != nil {
		return err
	}
	pre := wb.beginFullEditLocked()
	wb.names[name] = &nameEntry{
		def:          DefinedName{Name: name, Sheet: -1, Formula: text},
		key:          name,
		contextSheet: 0,
		prog:         prog,
	}
	if wb.namedFuncs == nil {
		wb.namedFuncs = make(map[string]NamedFunction)
	}
	wb.namedFuncs[name] = NamedFunction{
		Name:        name,
		Formula:     text,
		Description: strings.TrimSpace(fn.Description),
		HelpURL:     strings.TrimSpace(fn.HelpURL),
		Parameters:  params,
	}
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetNamedFunction", pre)
	return nil
}

func namedFunctionParameters(fn NamedFunction, call *formula.CallNode) ([]NamedFunctionParameter, error) {
	if len(call.Args) < 2 {
		return nil, fmt.Errorf("engine: named function %q LAMBDA requires a body", fn.Name)
	}
	expected := make([]string, 0, len(call.Args)-1)
	for _, arg := range call.Args[:len(call.Args)-1] {
		switch a := arg.(type) {
		case *formula.NameNode:
			if a.Sheet != -1 {
				return nil, fmt.Errorf("engine: named function %q has an invalid LAMBDA parameter", fn.Name)
			}
			expected = append(expected, strings.ToUpper(strings.TrimSpace(a.Name)))
		case *formula.OptionalParamNode:
			expected = append(expected, strings.ToUpper(strings.TrimSpace(a.Name)))
		default:
			return nil, fmt.Errorf("engine: named function %q has an invalid LAMBDA parameter", fn.Name)
		}
	}
	if len(fn.Parameters) == 0 {
		out := make([]NamedFunctionParameter, len(expected))
		for i, n := range expected {
			out[i] = NamedFunctionParameter{Name: n}
		}
		return out, nil
	}
	if len(fn.Parameters) != len(expected) {
		return nil, fmt.Errorf("engine: named function %q has %d parameter descriptions, want %d",
			fn.Name, len(fn.Parameters), len(expected))
	}
	out := make([]NamedFunctionParameter, len(expected))
	for i, p := range fn.Parameters {
		n := strings.ToUpper(strings.TrimSpace(p.Name))
		if n == "" || n != expected[i] {
			return nil, fmt.Errorf("engine: named function %q parameter %d is %q, want %q",
				fn.Name, i+1, p.Name, expected[i])
		}
		out[i] = NamedFunctionParameter{Name: n, Description: strings.TrimSpace(p.Description)}
	}
	return out, nil
}

// DeleteNamedFunction removes a named function (and its defined name) and
// reports whether it existed.
func (wb *Workbook) DeleteNamedFunction(name string) bool {
	normalized, err := normalizeName(name)
	if err != nil {
		return false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.namedFuncs[normalized]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.namedFuncs, normalized)
	delete(wb.names, normalized)
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteNamedFunction", pre)
	return true
}

// NamedFunctions returns a sorted copy of the workbook's named functions.
func (wb *Workbook) NamedFunctions() []NamedFunction {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.namedFunctionsListLocked()
}

func (wb *Workbook) namedFunctionsListLocked() []NamedFunction {
	if len(wb.namedFuncs) == 0 {
		return nil
	}
	out := make([]NamedFunction, 0, len(wb.namedFuncs))
	for _, fn := range wb.namedFuncs {
		out = append(out, fn.clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// NamedFunction looks up a named function case-insensitively.
func (wb *Workbook) NamedFunction(name string) (NamedFunction, bool) {
	normalized, err := normalizeName(name)
	if err != nil {
		return NamedFunction{}, false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	fn, ok := wb.namedFuncs[normalized]
	if !ok {
		return NamedFunction{}, false
	}
	return fn.clone(), true
}

// NamedFunction looks up a named function on a snapshot.
func (s *Snapshot) NamedFunction(name string) (NamedFunction, bool) {
	normalized, err := normalizeName(name)
	if err != nil {
		return NamedFunction{}, false
	}
	for _, fn := range s.NamedFunctions {
		if fn.Name == normalized {
			return fn.clone(), true
		}
	}
	return NamedFunction{}, false
}
