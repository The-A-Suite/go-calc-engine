package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestOpaqueFormulaRoundTripAndUndo(t *testing.T) {
	wb := New()
	text := `=WEBSERVICE("http://example.com")`
	if err := wb.SetOpaqueFormula(at(0, 0), text, cell.NewString(wb.Intern("cached"))); err != nil {
		t.Fatal(err)
	}
	if got, ok := wb.FormulaText(at(0, 0)); !ok || got != text {
		t.Fatalf("FormulaText = %q, %v", got, ok)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeString || wb.String(v.Handle) != "cached" {
		t.Fatalf("cached value = %+v", v)
	}
	snap := wb.PublishSnapshot()
	if _, ok := snap.OpaqueFormulas[at(0, 0)]; !ok {
		t.Fatal("snapshot missing opaque formula")
	}
	if got, ok := snap.FormulaText(at(0, 0)); !ok || got != text {
		t.Fatalf("snapshot FormulaText = %q, %v", got, ok)
	}

	// Undo/redo restores the opaque formula and cached value.
	if !wb.Undo() {
		t.Fatal("Undo failed")
	}
	if _, ok := wb.FormulaText(at(0, 0)); ok {
		t.Fatal("opaque formula still present after undo")
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("A1 after undo = %+v, want empty", v)
	}
	if !wb.Redo() {
		t.Fatal("Redo failed")
	}
	if got, ok := wb.FormulaText(at(0, 0)); !ok || got != text {
		t.Fatalf("FormulaText after redo = %q, %v", got, ok)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeString || wb.String(v.Handle) != "cached" {
		t.Fatalf("cached value after redo = %+v", v)
	}

	mustSetFormula(t, wb, at(0, 1), "=ISFORMULA(A1)")
	mustSetFormula(t, wb, at(0, 2), "=FORMULATEXT(A1)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeBool || !v.Bool {
		t.Fatalf("ISFORMULA = %+v, want TRUE", v)
	}
	if v := wb.Get(at(0, 2)); v.Type != cell.TypeString || wb.String(v.Handle) != text {
		t.Fatalf("FORMULATEXT = %+v %q", v, wb.String(v.Handle))
	}
	// Recalculation keeps the cached value because opaque formulas are not compiled.
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeString || wb.String(v.Handle) != "cached" {
		t.Fatalf("cached value after calculate = %+v", v)
	}

	// Structural edits move opaque formulas and rewrite references they can lex.
	if err := wb.SetOpaqueFormula(at(1, 0), "=FOO(A1)+1", cell.NewNumber(7)); err != nil {
		t.Fatal(err)
	}
	if err := wb.InsertRows(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	if got, ok := wb.FormulaText(at(2, 0)); !ok || got != "=FOO(A2)+1" {
		t.Fatalf("moved opaque formula = %q, %v", got, ok)
	}
	if v := wb.Get(at(2, 0)); v.Type != cell.TypeNumber || v.Num != 7 {
		t.Fatalf("moved opaque cached value = %+v", v)
	}

	// Overwriting with a value clears the opaque formula.
	if err := wb.SetValue(at(2, 0), cell.NewNumber(99)); err != nil {
		t.Fatal(err)
	}
	if _, ok := wb.FormulaText(at(2, 0)); ok {
		t.Fatal("opaque formula not cleared by SetValue")
	}
}

func TestRichTextMetadataLifecycle(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewString(wb.Intern("Bold plain")))
	rich := []byte(`<r><rPr><b/></rPr><t>Bold</t></r><r><t xml:space="preserve"> plain</t></r>`)
	if err := wb.SetCellRichText(at(0, 0), rich); err != nil {
		t.Fatal(err)
	}
	if got := wb.CellRichText(at(0, 0)); string(got) != string(rich) {
		t.Fatalf("CellRichText = %q", got)
	}
	if got := wb.PublishSnapshot().RichText[at(0, 0)]; string(got) != string(rich) {
		t.Fatalf("snapshot RichText = %q", got)
	}

	// Copy carries rich metadata; structural edits move it.
	if err := wb.CopyRange(0, 0, 0, 0, 0, at(0, 1)); err != nil {
		t.Fatal(err)
	}
	if got := wb.CellRichText(at(0, 1)); string(got) != string(rich) {
		t.Fatalf("copied rich text = %q", got)
	}
	if err := wb.InsertRows(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	if got := wb.CellRichText(at(1, 0)); string(got) != string(rich) {
		t.Fatalf("moved rich text = %q", got)
	}
	if got := wb.CellRichText(at(1, 1)); string(got) != string(rich) {
		t.Fatalf("copied+moved rich text = %q", got)
	}

	// Overwriting clears rich metadata, and undo restores it.
	if err := wb.SetValue(at(1, 0), cell.NewString(wb.Intern("changed"))); err != nil {
		t.Fatal(err)
	}
	if got := wb.CellRichText(at(1, 0)); len(got) != 0 {
		t.Fatalf("rich text after overwrite = %q, want none", got)
	}
	if !wb.Undo() {
		t.Fatal("Undo failed")
	}
	if got := wb.CellRichText(at(1, 0)); string(got) != string(rich) {
		t.Fatalf("rich text after undo = %q", got)
	}

	// Formula string results carry plain text only; rich runs belong to cell
	// literals.
	mustSetFormula(t, wb, at(0, 2), `="Plain result"`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(0, 2)); v.Type != cell.TypeString || wb.String(v.Handle) != "Plain result" {
		t.Fatalf("formula result = %+v", v)
	}
	if got := wb.CellRichText(at(0, 2)); len(got) != 0 {
		t.Fatalf("formula result rich text = %q, want none", got)
	}
}

func TestCalcBinOpaqueAndRichRoundTrip(t *testing.T) {
	wb := New()
	if err := wb.SetOpaqueFormula(at(0, 0), "=WEBSERVICE(1)", cell.NewNumber(42)); err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(0, 1), cell.NewString(wb.Intern("Bold")))
	rich := []byte(`<r><rPr><b/></rPr><t>Bold</t></r>`)
	if err := wb.SetCellRichText(at(0, 1), rich); err != nil {
		t.Fatal(err)
	}
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if txt, ok := got.FormulaText(at(0, 0)); !ok || txt != "=WEBSERVICE(1)" {
		t.Fatalf("opaque formula after calcbin = %q, %v", txt, ok)
	}
	if v := got.Get(at(0, 0)); v.Type != cell.TypeNumber || v.Num != 42 {
		t.Fatalf("opaque cached value after calcbin = %+v", v)
	}
	if raw := got.CellRichText(at(0, 1)); string(raw) != string(rich) {
		t.Fatalf("rich text after calcbin = %q", raw)
	}
	if _, err := got.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := got.Get(at(0, 0)); v.Type != cell.TypeNumber || v.Num != 42 {
		t.Fatalf("opaque cached value after calcbin calculate = %+v", v)
	}
}
