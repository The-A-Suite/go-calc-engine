package engine

import (
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestSheetsBuiltinsInWorkbook(t *testing.T) {
	wb := New()
	setText := func(r uint32, s string) {
		t.Helper()
		if err := wb.SetValue(at(r, 0), cell.NewString(wb.Intern(s))); err != nil {
			t.Fatal(err)
		}
	}
	setText(0, "a,b,,c")
	setText(1, "abc123def")
	setText(2, "a1")
	setText(3, "bb")
	if err := wb.SetValue(at(0, 1), cell.NewNumber(10)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(at(1, 1), cell.NewNumber(20)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(at(0, 2), cell.NewNumber(1)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(at(1, 2), cell.NewNumber(3)); err != nil {
		t.Fatal(err)
	}

	_ = wb.SetFormula(at(5, 0), `=SPLIT(A1,",")`)                    // A6:C6
	_ = wb.SetFormula(at(6, 0), `=REGEXEXTRACT(A2,"([a-z]+)(\d+)")`) // A7:B7
	_ = wb.SetFormula(at(7, 0), `=REGEXREPLACE(A2,"\d","X")`)        // A8
	_ = wb.SetFormula(at(8, 0), `=FLATTEN(B1:B2)`)                   // A9:A10
	_ = wb.SetFormula(at(10, 0), `=AVERAGE.WEIGHTED(B1:B2,C1:C2)`)   // A11
	_ = wb.SetFormula(at(11, 0), `=ARRAYFORMULA(B1:B2*2)`)           // A12:A13
	_ = wb.SetFormula(at(13, 0), `=JOIN("-",B1:B2)`)                 // A14
	_ = wb.SetFormula(at(14, 0), `=COUNTUNIQUE({1;2;2;3})`)          // A15
	_ = wb.SetFormula(at(15, 0), `=ISEMAIL("a@example.com")`)        // A16
	_ = wb.SetFormula(at(16, 0), `=REGEXMATCH(A3,"\d")`)             // A17
	_ = wb.SetFormula(at(16, 1), `=REGEXMATCH(A4,"\d")`)             // B17

	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	textAt := func(r, c uint32) string {
		t.Helper()
		v := wb.Get(at(r, c))
		if v.Type != cell.TypeString {
			t.Fatalf("(%d,%d) = %+v, want string", r, c, v)
		}
		return wb.String(v.Handle)
	}
	if textAt(5, 0) != "a" || textAt(5, 1) != "b" || textAt(5, 2) != "c" {
		t.Fatalf("SPLIT spill = %q %q %q", textAt(5, 0), textAt(5, 1), textAt(5, 2))
	}
	if v := wb.Get(at(5, 3)); v.Type != cell.TypeEmpty {
		t.Fatalf("SPLIT removed empty D6 = %+v", v)
	}
	if textAt(6, 0) != "abc" || textAt(6, 1) != "123" {
		t.Fatalf("REGEXEXTRACT spill = %q %q", textAt(6, 0), textAt(6, 1))
	}
	if textAt(7, 0) != "abcXXXdef" {
		t.Fatalf("REGEXREPLACE = %q", textAt(7, 0))
	}
	if wb.Get(at(8, 0)).Num != 10 || wb.Get(at(9, 0)).Num != 20 {
		t.Fatalf("FLATTEN = %v %v", wb.Get(at(8, 0)).Num, wb.Get(at(9, 0)).Num)
	}
	if wb.Get(at(10, 0)).Num != 17.5 {
		t.Fatalf("AVERAGE.WEIGHTED = %v", wb.Get(at(10, 0)).Num)
	}
	if wb.Get(at(11, 0)).Num != 20 || wb.Get(at(12, 0)).Num != 40 {
		t.Fatalf("ARRAYFORMULA spill = %v %v", wb.Get(at(11, 0)).Num, wb.Get(at(12, 0)).Num)
	}
	if textAt(13, 0) != "10-20" {
		t.Fatalf("JOIN = %q", textAt(13, 0))
	}
	if wb.Get(at(14, 0)).Num != 3 {
		t.Fatalf("COUNTUNIQUE = %v", wb.Get(at(14, 0)).Num)
	}
	if !wb.Get(at(15, 0)).Bool {
		t.Fatalf("ISEMAIL = %+v", wb.Get(at(15, 0)))
	}
	if !wb.Get(at(16, 0)).Bool || wb.Get(at(16, 1)).Bool {
		t.Fatalf("lifted REGEXMATCH = %+v %+v", wb.Get(at(16, 0)), wb.Get(at(16, 1)))
	}
}

func TestNamedFunctionWorkbook(t *testing.T) {
	wb := New()
	fn := NamedFunction{
		Name:        "Double",
		Formula:     "=LAMBDA(x, x*2)",
		Description: "Doubles a value",
		HelpURL:     "https://example.com/double",
		Parameters: []NamedFunctionParameter{
			{Name: "x", Description: "The value to double"},
		},
	}
	if err := wb.SetNamedFunction(fn); err != nil {
		t.Fatalf("SetNamedFunction: %v", err)
	}
	got, ok := wb.NamedFunction("double")
	if !ok || got.Name != "DOUBLE" || got.Description != "Doubles a value" ||
		len(got.Parameters) != 1 || got.Parameters[0].Name != "X" ||
		got.Parameters[0].Description != "The value to double" {
		t.Fatalf("NamedFunction = %+v, %v", got, ok)
	}
	all := wb.NamedFunctions()
	if len(all) != 1 || all[0].Name != "DOUBLE" {
		t.Fatalf("NamedFunctions = %+v", all)
	}
	snap := wb.PublishSnapshot()
	if sfn, ok := snap.NamedFunction("DOUBLE"); !ok || sfn.Description != "Doubles a value" {
		t.Fatalf("snapshot NamedFunction = %+v, %v", sfn, ok)
	}
	if len(snap.NamedFunctions) != 1 {
		t.Fatalf("snapshot NamedFunctions = %+v", snap.NamedFunctions)
	}

	if err := wb.SetValue(at(0, 0), cell.NewNumber(21)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(at(0, 1), "=Double(A1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if wb.Get(at(0, 1)).Num != 42 {
		t.Fatalf("Double(21) = %v", wb.Get(at(0, 1)).Num)
	}

	// Derive parameters automatically when metadata is omitted.
	if err := wb.SetNamedFunction(NamedFunction{Name: "Triple", Formula: "=LAMBDA(x, x*3)"}); err != nil {
		t.Fatalf("SetNamedFunction derive: %v", err)
	}
	derived, _ := wb.NamedFunction("triple")
	if len(derived.Parameters) != 1 || derived.Parameters[0].Name != "X" {
		t.Fatalf("derived parameters = %+v", derived.Parameters)
	}

	// Invalid definitions are rejected.
	if err := wb.SetNamedFunction(NamedFunction{Name: "Bad", Formula: "=1+1"}); err == nil {
		t.Fatal("non-LAMBDA named function accepted")
	}
	if err := wb.SetNamedFunction(NamedFunction{
		Name:       "BadParams",
		Formula:    "=LAMBDA(x, x)",
		Parameters: []NamedFunctionParameter{{Name: "y"}},
	}); err == nil {
		t.Fatal("mismatched parameter metadata accepted")
	}

	// calcbin round-trips metadata and formula behavior.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	rfn, ok := reloaded.NamedFunction("double")
	if !ok || rfn.Description != "Doubles a value" || len(rfn.Parameters) != 1 {
		t.Fatalf("calcbin named function = %+v, %v", rfn, ok)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	if reloaded.Get(at(0, 1)).Num != 42 {
		t.Fatalf("calcbin Double(21) = %v", reloaded.Get(at(0, 1)).Num)
	}

	// Delete removes both metadata and the callable name; deferred calls
	// resolve to #NAME? until the name is defined again.
	if !wb.DeleteNamedFunction("double") {
		t.Fatal("DeleteNamedFunction returned false")
	}
	if _, ok := wb.NamedFunction("double"); ok {
		t.Fatal("named function still present after delete")
	}
	if err := wb.SetFormula(at(0, 2), "=Double(A1)"); err != nil {
		t.Fatalf("SetFormula after delete: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if v := wb.Get(at(0, 2)); v.Type != cell.TypeError || v.Err != cell.ErrName {
		t.Fatalf("deleted named function call = %+v, want #NAME?", v)
	}
}

func TestNamedFunctionUndo(t *testing.T) {
	wb := New()
	if err := wb.SetNamedFunction(NamedFunction{Name: "Inc", Formula: "=LAMBDA(x, x+1)"}); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(wb.LastCommand(), "SetNamedFunction") {
		t.Fatalf("LastCommand = %q", wb.LastCommand())
	}
	if !wb.Undo() {
		t.Fatal("undo SetNamedFunction failed")
	}
	if _, ok := wb.NamedFunction("inc"); ok {
		t.Fatal("named function still present after undo")
	}
	if !wb.Redo() {
		t.Fatal("redo SetNamedFunction failed")
	}
	if _, ok := wb.NamedFunction("inc"); !ok {
		t.Fatal("named function missing after redo")
	}
}
