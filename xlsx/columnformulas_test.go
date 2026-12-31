package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestColumnFormulasXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	if err := wb.SetValue(coord(0, 1, 0), cell.NewNumber(2)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(0, 1, 1), cell.NewNumber(3)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetColumnFormula(engine.ColumnFormula{
		Sheet: 0, Col: 2, Formula: "=CELL!A*CELL!B", AnchorRow: 1, StartRow: 1, AutoExtend: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	raw, ok := parts["xl/asheet-column-formulas.json"]
	if !ok {
		t.Fatalf("missing column formulas part; parts=%v", len(parts))
	}
	if !strings.Contains(string(raw), `"formula":"A2*B2"`) {
		t.Fatalf("column formula part = %s", raw)
	}
	if ct := string(parts["[Content_Types].xml"]); !strings.Contains(ct, "/xl/asheet-column-formulas.json") {
		t.Fatalf("content types missing column formulas override:\n%s", ct)
	}
	if rels := string(parts["xl/_rels/workbook.xml.rels"]); !strings.Contains(rels, "/columnFormulas") {
		t.Fatalf("workbook rels missing column formulas relationship:\n%s", rels)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	rules := reloaded.ColumnFormulas()
	if len(rules) != 1 || rules[0].Col != 2 || rules[0].Formula != "A2*B2" || !rules[0].AutoExtend {
		t.Fatalf("reloaded rules = %+v", rules)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Get(cell.MakeCoord(0, 1, 2)); got.Type != cell.TypeNumber || got.Num != 6 {
		t.Fatalf("reloaded C2 = %+v", got)
	}
	// Auto-extend still works after reload.
	if err := reloaded.SetValue(cell.MakeCoord(0, 2, 0), cell.NewNumber(4)); err != nil {
		t.Fatal(err)
	}
	if err := reloaded.SetValue(cell.MakeCoord(0, 2, 1), cell.NewNumber(5)); err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Get(cell.MakeCoord(0, 2, 2)); got.Type != cell.TypeNumber || got.Num != 20 {
		t.Fatalf("reloaded C3 = %+v", got)
	}
}
