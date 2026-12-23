package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestWorkbookNameVariantsXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	data, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(1)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(data, 0, 0), cell.NewNumber(10)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(engine.DefinedName{Name: "Rate", Sheet: -1, Formula: "A1*2"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 0, 3), "=Rate"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(data, 0, 3), "=Rate"); err != nil {
		t.Fatal(err)
	}
	if err := wb.InsertRows(data, 0, 1); err != nil {
		t.Fatal(err)
	}
	// Data callers now use the per-sheet variant A2*2 while Sheet1 keeps A1*2.
	if v := wb.Get(coord(0, 0, 3)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Fatalf("Sheet1 D1 = %+v, want 2", v)
	}
	if v := wb.Get(coord(data, 1, 3)); v.Type != cell.TypeNumber || v.Num != 20 {
		t.Fatalf("Data D2 = %+v, want 20", v)
	}

	data1, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(zipPart(t, data1, "xl/workbook.xml"), `localSheetId="1"`) {
		t.Fatalf("workbook.xml missing local variant defined name:\n%s", zipPart(t, data1, "xl/workbook.xml"))
	}
	reloaded, err := Read(bytes.NewReader(data1), int64(len(data1)))
	if err != nil {
		t.Fatal(err)
	}
	mustCalc(t, reloaded)
	if v := reloaded.Get(coord(0, 0, 3)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Fatalf("reloaded Sheet1 D1 = %+v, want 2", v)
	}
	if v := reloaded.Get(coord(data, 1, 3)); v.Type != cell.TypeNumber || v.Num != 20 {
		t.Fatalf("reloaded Data D2 = %+v, want 20", v)
	}

	// Second pass remains stable.
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	mustCalc(t, again)
	if v := again.Get(coord(0, 0, 3)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Fatalf("second-pass Sheet1 D1 = %+v, want 2", v)
	}
	if v := again.Get(coord(data, 1, 3)); v.Type != cell.TypeNumber || v.Num != 20 {
		t.Fatalf("second-pass Data D2 = %+v, want 20", v)
	}
}

func TestUnionDefinedNameXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	data, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(1)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(0, 1, 0), cell.NewNumber(2)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(data, 0, 0), cell.NewNumber(10)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(data, 1, 0), cell.NewNumber(20)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(engine.DefinedName{
		Name:    "Multi",
		Sheet:   -1,
		Formula: "Sheet1!$A$1:$A$2,Data!$A$1:$A$2",
	}); err != nil {
		t.Fatalf("SetName union: %v", err)
	}
	if err := wb.SetFormula(coord(0, 0, 2), "=SUM(Multi)"); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, wb)
	if v := wb.Get(coord(0, 0, 2)); v.Type != cell.TypeNumber || v.Num != 33 {
		t.Fatalf("authored SUM(Multi) = %+v, want 33", v)
	}

	data1, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(zipPart(t, data1, "xl/workbook.xml"), `Sheet1!$A$1:$A$2,Data!$A$1:$A$2`) {
		t.Fatalf("workbook.xml missing union defined name:\n%s", zipPart(t, data1, "xl/workbook.xml"))
	}
	reloaded, err := Read(bytes.NewReader(data1), int64(len(data1)))
	if err != nil {
		t.Fatal(err)
	}
	var gotName *engine.DefinedName
	for _, n := range reloaded.Names() {
		if strings.EqualFold(n.Name, "Multi") {
			cp := n
			gotName = &cp
		}
	}
	if gotName == nil || gotName.Opaque || gotName.Formula != "Sheet1!$A$1:$A$2,Data!$A$1:$A$2" {
		t.Fatalf("reloaded union defined name = %+v", gotName)
	}
	mustCalc(t, reloaded)
	if v := reloaded.Get(coord(0, 0, 2)); v.Type != cell.TypeNumber || v.Num != 33 {
		t.Fatalf("reloaded SUM(Multi) = %+v, want 33", v)
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	mustCalc(t, again)
	if v := again.Get(coord(0, 0, 2)); v.Type != cell.TypeNumber || v.Num != 33 {
		t.Fatalf("second-pass SUM(Multi) = %+v, want 33", v)
	}
}
