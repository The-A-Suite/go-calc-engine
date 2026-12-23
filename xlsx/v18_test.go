package xlsx

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestProtectionStylesXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(4)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 0, 1), "=A1*2"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpec(coord(0, 0, 1), engine.CellStyleSpec{
		Bold: true, Unlocked: true, Hidden: true,
	}); err != nil {
		t.Fatal(err)
	}
	opts := engine.DefaultSheetProtectionOptions()
	opts.FormatCells = false
	if err := wb.SetSheetProtectionOptions(0, &opts); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetProtected(0, true); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(0, 0, 1), cell.NewNumber(7)); err != nil {
		t.Fatalf("unlocked cell edit before save: %v", err)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	styles := zipPart(t, out, "xl/styles.xml")
	if !strings.Contains(styles, `applyProtection="1"`) || !strings.Contains(styles, `<protection locked="0" hidden="1"/>`) {
		t.Fatalf("styles.xml missing authored protection:\n%s", styles)
	}
	sheet := zipPart(t, out, "xl/worksheets/sheet1.xml")
	if !strings.Contains(sheet, `<sheetProtection`) || !strings.Contains(sheet, `formatCells="0"`) {
		t.Fatalf("sheet1.xml missing protection XML:\n%s", sheet)
	}

	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.CellLocked(coord(0, 0, 0)) != true || reloaded.CellLocked(coord(0, 0, 1)) != false {
		t.Fatal("reloaded per-cell locked state mismatch")
	}
	if !reloaded.FormulaHidden(coord(0, 0, 1)) {
		t.Fatal("reloaded hidden formula flag missing")
	}
	if snap := reloaded.PublishSnapshot(); snap.CellLocked(coord(0, 0, 1)) || !snap.FormulaHidden(coord(0, 0, 1)) {
		t.Fatal("snapshot protection style flags missing")
	}
	spec, ok := reloaded.StyleSpecAt(coord(0, 0, 1))
	if !ok || !spec.Unlocked || !spec.Hidden || !spec.Bold {
		t.Fatalf("reloaded StyleSpecAt = %+v, %v", spec, ok)
	}
	if err := reloaded.SetValue(coord(0, 0, 1), cell.NewNumber(8)); err != nil {
		t.Fatalf("reloaded unlocked cell edit: %v", err)
	}
	if err := reloaded.SetValue(coord(0, 0, 0), cell.NewNumber(8)); !errors.Is(err, engine.ErrSheetProtected) {
		t.Fatalf("reloaded locked cell edit = %v, want ErrSheetProtected", err)
	}
	gotOpts := reloaded.SheetProtectionOptions(0)
	if gotOpts == nil || gotOpts.FormatCells {
		t.Fatalf("reloaded protection options = %+v", gotOpts)
	}

	// Second pass remains stable.
	out2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Read(bytes.NewReader(out2), int64(len(out2)))
	if err != nil {
		t.Fatal(err)
	}
	if again.CellLocked(coord(0, 0, 1)) != false || !again.FormulaHidden(coord(0, 0, 1)) {
		t.Fatal("second-pass protection style flags mismatch")
	}
}

func TestSortStateXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	data, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatal(err)
	}
	for r, vals := range [][2]cell.CellValue{
		{cell.NewString(wb.Intern("Item")), cell.NewString(wb.Intern("Amount"))},
		{cell.NewString(wb.Intern("b")), cell.NewNumber(1)},
		{cell.NewString(wb.Intern("a")), cell.NewNumber(2)},
	} {
		if err := wb.SetValue(coord(0, uint32(r), 0), vals[0]); err != nil {
			t.Fatal(err)
		}
		if err := wb.SetValue(coord(0, uint32(r), 1), vals[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := wb.SetTable(engine.Table{
		Name: "Sales", Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 1,
		HeaderRows: 1, Columns: []string{"Item", "Amount"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSortState(engine.SortState{
		Sheet: 0, Table: "Sales",
		Conditions: []engine.SortCondition{{R1: 1, C1: 1, R2: 2, C2: 1, Descending: true}},
	}); err != nil {
		t.Fatal(err)
	}
	for r := uint32(0); r < 4; r++ {
		if err := wb.SetValue(coord(data, r, 0), cell.NewNumber(float64(r+1))); err != nil {
			t.Fatal(err)
		}
	}
	if err := wb.SetSortState(engine.SortState{
		Sheet: data, R1: 0, C1: 0, R2: 3, C2: 0, CaseSensitive: true,
		Conditions: []engine.SortCondition{{R1: 0, C1: 0, R2: 3, C2: 0}},
	}); err != nil {
		t.Fatal(err)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	tableXML := zipPart(t, out, "xl/tables/table1.xml")
	if !strings.Contains(tableXML, `<sortState ref="A1:B3"><sortCondition ref="B2:B3" descending="1"/></sortState>`) {
		t.Fatalf("table1.xml missing sortState:\n%s", tableXML)
	}
	sheet2 := zipPart(t, out, "xl/worksheets/sheet2.xml")
	if !strings.Contains(sheet2, `<sortState ref="A1:A4" caseSensitive="1"><sortCondition ref="A1:A4"/></sortState>`) {
		t.Fatalf("sheet2.xml missing sortState:\n%s", sheet2)
	}

	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	tss, ok := reloaded.SortState(0, "Sales")
	if !ok || tss.R1 != 0 || tss.C1 != 0 || tss.R2 != 2 || tss.C2 != 1 ||
		len(tss.Conditions) != 1 || !tss.Conditions[0].Descending ||
		tss.Conditions[0].R1 != 1 || tss.Conditions[0].R2 != 2 || tss.Conditions[0].C1 != 1 {
		t.Fatalf("reloaded table SortState = %+v, %v", tss, ok)
	}
	sss, ok := reloaded.SortState(data, "")
	if !ok || !sss.CaseSensitive || len(sss.Conditions) != 1 ||
		sss.R1 != 0 || sss.R2 != 3 || sss.Conditions[0].R2 != 3 {
		t.Fatalf("reloaded sheet SortState = %+v, %v", sss, ok)
	}
	// Loading preserves stored order; applying the loaded table sort state
	// materializes the conditions through SortRange.
	if err := reloaded.ApplySortState(0, "Sales"); err != nil {
		t.Fatalf("apply reloaded table sort state: %v", err)
	}
	if v := reloaded.Get(coord(0, 1, 1)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Fatalf("applied sort B2 = %+v, want 2", v)
	}
	if v := reloaded.Get(coord(0, 2, 1)); v.Type != cell.TypeNumber || v.Num != 1 {
		t.Fatalf("applied sort B3 = %+v, want 1", v)
	}

	out2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Read(bytes.NewReader(out2), int64(len(out2)))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := again.SortState(0, "Sales"); !ok {
		t.Fatal("second-pass table SortState missing")
	}
	if _, ok := again.SortState(data, ""); !ok {
		t.Fatal("second-pass sheet SortState missing")
	}
}
