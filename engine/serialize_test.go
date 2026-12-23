package engine

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

func TestEncodePatchJSON(t *testing.T) {
	wb := New()
	a1 := cell.MakeCoord(0, 0, 0)
	a2 := cell.MakeCoord(0, 1, 0)
	b1 := cell.MakeCoord(0, 0, 1)
	c1 := cell.MakeCoord(0, 0, 2)
	d1 := cell.MakeCoord(0, 0, 3)

	if err := wb.SetValue(a1, cell.NewNumber(2)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(b1, cell.NewString(wb.Intern("hi"))); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(a2, "=A1*3"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(c1, "=1/0"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(d1, `=B1&"!"`); err != nil {
		t.Fatal(err)
	}
	firstPatch, err := wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if u := wb.EncodePatch(firstPatch); len(u.Cells) == 0 {
		t.Fatal("initial patch has no cells")
	} else {
		byRef := make(map[string]CellUpdate, len(u.Cells))
		for _, cu := range u.Cells {
			byRef[cu.Ref] = cu
		}
		if cu := byRef["C1"]; cu.New.Kind != "error" || cu.New.Error != "#DIV/0!" {
			t.Errorf("initial C1 = %+v, want #DIV/0! error", cu.New)
		}
		if cu := byRef["D1"]; cu.New.Kind != "string" || cu.New.Text != "hi!" {
			t.Errorf("initial D1 = %+v, want string \"hi!\"", cu.New)
		}
	}
	// Recalculate after an edit so the patch has both old and new values.
	if err := wb.SetValue(a1, cell.NewNumber(5)); err != nil {
		t.Fatal(err)
	}
	patch, err := wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}

	updates := wb.EncodePatch(patch)
	snap := wb.PublishSnapshot()
	if got := snap.EncodePatch(patch); !reflect.DeepEqual(got, updates) {
		t.Fatalf("Snapshot.EncodePatch = %+v, want %+v", got, updates)
	}
	if updates.SchemaVersion != patch.SchemaVersion || updates.Epoch != patch.Epoch ||
		updates.DirtyCount != patch.DirtyCount || updates.EvalCount != patch.EvalCount ||
		len(updates.Cells) != len(patch.Cells) {
		t.Fatalf("patch metadata mismatch: %+v vs %+v", updates, patch)
	}

	byRef := make(map[string]CellUpdate, len(updates.Cells))
	for _, u := range updates.Cells {
		byRef[u.Ref] = u
	}
	update, ok := byRef["A2"]
	if !ok {
		t.Fatalf("missing A2 update: %+v", updates.Cells)
	}
	if update.Sheet != 0 || update.Row != 1 || update.Col != 0 {
		t.Errorf("A2 coords = (%d,%d,%d), want (0,1,0)", update.Sheet, update.Row, update.Col)
	}
	if update.Old.Kind != "number" || update.Old.Number != 6 ||
		update.New.Kind != "number" || update.New.Number != 15 {
		t.Errorf("A2 old/new = %+v -> %+v, want 6 -> 15", update.Old, update.New)
	}

	raw, err := json.Marshal(updates)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "Handle") {
		t.Errorf("JSON leaks interned/slab handle field: %s", raw)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, ok := decoded["cells"]; !ok {
		t.Errorf("JSON missing cells field: %s", raw)
	}
}

func TestViewportCells(t *testing.T) {
	wb := New()
	wb.SetStyles(nil, []string{"General", "0.00"})
	setVal := func(c cell.Coord, v cell.CellValue) {
		t.Helper()
		if err := wb.SetValue(c, v); err != nil {
			t.Fatal(err)
		}
	}
	setFormula := func(c cell.Coord, f string) {
		t.Helper()
		if err := wb.SetFormula(c, f); err != nil {
			t.Fatal(err)
		}
	}
	a1 := cell.MakeCoord(0, 0, 0)
	a2 := cell.MakeCoord(0, 1, 0)
	b1 := cell.MakeCoord(0, 0, 1)
	c1 := cell.MakeCoord(0, 0, 2)
	d1 := cell.MakeCoord(0, 0, 3)
	e2 := cell.MakeCoord(0, 1, 4)
	f1 := cell.MakeCoord(0, 0, 5)
	setVal(a1, cell.NewNumber(2))
	setVal(b1, cell.NewString(wb.Intern("hi")))
	setVal(c1, cell.NewBool(true))
	setFormula(a2, "=A1*3")
	setFormula(d1, "=1/0")
	setVal(e2, cell.NewNumber(1.5))
	if err := wb.SetCellStyle(e2, 1); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(f1, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}

	cells, err := wb.ViewportCells(0, 0, 0, 4, 5, format.DisplayOptions{})
	if err != nil {
		t.Fatalf("ViewportCells: %v", err)
	}
	snap := wb.PublishSnapshot()
	snapCells, err := snap.ViewportCells(0, 0, 0, 4, 5, format.DisplayOptions{})
	if err != nil {
		t.Fatalf("Snapshot.ViewportCells: %v", err)
	}
	if !reflect.DeepEqual(cells, snapCells) {
		t.Fatalf("workbook/snapshot viewport mismatch:\n%+v\n%+v", cells, snapCells)
	}

	byRef := make(map[string]DisplayCell, len(cells))
	for _, c := range cells {
		byRef[c.Ref] = c
	}
	// Row-major order: A1 B1 C1 D1 F1 then A2 E2 (empty unstyled omitted).
	wantRefs := []string{"A1", "B1", "C1", "D1", "F1", "A2", "E2"}
	if len(cells) != len(wantRefs) {
		t.Fatalf("viewport returned %d cells, want %d: %+v", len(cells), len(wantRefs), cells)
	}
	for i, ref := range wantRefs {
		if cells[i].Ref != ref {
			t.Fatalf("viewport[%d].Ref = %q, want %q", i, cells[i].Ref, ref)
		}
	}
	if c := byRef["A1"]; c.Value.Kind != "number" || c.Value.Number != 2 || c.Display != "2" {
		t.Errorf("A1 = %+v, want number 2 display \"2\"", c)
	}
	if c := byRef["B1"]; c.Value.Kind != "string" || c.Value.Text != "hi" || c.Display != "hi" {
		t.Errorf("B1 = %+v, want string \"hi\"", c)
	}
	if c := byRef["C1"]; c.Value.Kind != "bool" || !c.Value.Bool || c.Display != "TRUE" {
		t.Errorf("C1 = %+v, want bool TRUE", c)
	}
	if c := byRef["D1"]; c.Value.Kind != "error" || c.Value.Error != "#DIV/0!" || c.Display != "#DIV/0!" {
		t.Errorf("D1 = %+v, want #DIV/0!", c)
	}
	if c := byRef["A2"]; c.Value.Kind != "number" || c.Value.Number != 6 || c.Display != "6" {
		t.Errorf("A2 = %+v, want number 6", c)
	}
	if c := byRef["E2"]; c.Value.Kind != "number" || c.Value.Number != 1.5 || c.Display != "1.50" {
		t.Errorf("E2 = %+v, want styled 1.50", c)
	}
	if c := byRef["F1"]; c.Value.Kind != "empty" || c.Display != "" {
		t.Errorf("F1 = %+v, want styled empty cell", c)
	}

	raw, err := json.Marshal(cells)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "Handle") {
		t.Errorf("viewport JSON leaks handle field: %s", text)
	}
	if !strings.Contains(text, `"display":"1.50"`) || !strings.Contains(text, `"ref":"E2"`) {
		t.Errorf("unexpected viewport JSON: %s", text)
	}

	for _, tc := range []struct {
		name           string
		sheet          uint16
		r1, c1, r2, c2 uint32
	}{
		{"bad sheet", 1, 0, 0, 0, 0},
		{"inverted rows", 0, 2, 0, 1, 1},
		{"inverted cols", 0, 0, 2, 1, 1},
		{"out of bounds", 0, cell.MaxRows, 0, cell.MaxRows, 0},
	} {
		if _, err := wb.ViewportCells(tc.sheet, tc.r1, tc.c1, tc.r2, tc.c2, format.DisplayOptions{}); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
		if _, err := snap.ViewportCells(tc.sheet, tc.r1, tc.c1, tc.r2, tc.c2, format.DisplayOptions{}); err == nil {
			t.Errorf("snapshot %s: expected error", tc.name)
		}
	}
}
