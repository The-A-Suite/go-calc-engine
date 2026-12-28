package engine

import (
	"fmt"
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

func at(row, col uint32) cell.Coord { return cell.MakeCoord(0, row, col) }

func mustSetValue(t *testing.T, wb *Workbook, c cell.Coord, v cell.CellValue) {
	t.Helper()
	if err := wb.SetValue(c, v); err != nil {
		t.Fatalf("SetValue(%v): %v", c, err)
	}
}

func mustSetFormula(t *testing.T, wb *Workbook, c cell.Coord, f string) {
	t.Helper()
	if err := wb.SetFormula(c, f); err != nil {
		t.Fatalf("SetFormula(%v, %q): %v", c, f, err)
	}
}

func wantNumber(t *testing.T, wb *Workbook, c cell.Coord, want float64) {
	t.Helper()
	v := wb.Get(c)
	if v.Type != cell.TypeNumber || v.Num != want {
		t.Errorf("cell %v = %+v, want number %v", c, v, want)
	}
}

func TestValueRoundTripAcrossTiles(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(200, 300), cell.NewNumber(2)) // far away, different tile

	wantNumber(t, wb, at(0, 0), 1)
	wantNumber(t, wb, at(200, 300), 2)
}

func TestFormulaDependencyChain(t *testing.T) {
	wb := New()
	// Set formulas out of dependency order on purpose.
	mustSetFormula(t, wb, at(2, 0), "=A2+1")
	mustSetFormula(t, wb, at(1, 0), "=A1+1")
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(1, 0), 2)
	wantNumber(t, wb, at(2, 0), 3)
}

func TestRangeDependency(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2))
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(3))
	mustSetFormula(t, wb, at(0, 1), "=SUM(A1:A3)")
	mustSetFormula(t, wb, at(0, 2), "=B1*2")

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 1), 6)
	wantNumber(t, wb, at(0, 2), 12)
}

func TestRangePrecedentsAcrossFormulaColumns(t *testing.T) {
	wb := New()
	for r := uint32(0); r < 5; r++ {
		mustSetValue(t, wb, at(r, 0), cell.NewNumber(float64(r+1)))
		mustSetFormula(t, wb, at(r, 1), fmt.Sprintf("=A%d*2", r+1))
	}
	// Single-column range (narrow path) over formula cells.
	mustSetFormula(t, wb, at(0, 2), "=SUM(B1:B5)") // C1 = 30
	// Wide range spanning more columns than the formula-column index.
	mustSetFormula(t, wb, at(0, 5), "=SUM(A1:E5)") // F1 = 15 + 30 + 30

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 2), 30)
	wantNumber(t, wb, at(0, 5), 75)
}

func TestCycleBecomesZeroAndDownstreamEvaluates(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=B1")
	mustSetFormula(t, wb, at(0, 1), "=A1")
	mustSetFormula(t, wb, at(0, 2), "=A1+1")

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 0)
	wantNumber(t, wb, at(0, 1), 0)
	wantNumber(t, wb, at(0, 2), 1) // reads cyclic A1 = 0
}

func TestSelfReferenceCycle(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=A1+1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 0)
}

func TestPatchReportsChangesThenStabilizes(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2))
	mustSetFormula(t, wb, at(1, 0), "=A1*10")

	patch, err := wb.Calculate()
	if err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if len(patch.Cells) != 1 || patch.Cells[0].Coord != at(1, 0) {
		t.Fatalf("patch = %+v, want one change at A2", patch)
	}
	if patch.Cells[0].New.Num != 20 {
		t.Fatalf("patch new value = %+v, want 20", patch.Cells[0].New)
	}

	again, err := wb.Calculate()
	if err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if len(again.Cells) != 0 {
		t.Fatalf("second Calculate should be stable, got %+v", again.Cells)
	}
}

func TestSnapshotIsolation(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	snap := wb.PublishSnapshot()

	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2))

	if got := snap.CellAt(at(0, 0)); got.Num != 1 {
		t.Fatalf("snapshot saw %+v, want the old value 1 (copy-on-write)", got)
	}
	if got := wb.Get(at(0, 0)); got.Num != 2 {
		t.Fatalf("live workbook = %+v, want 2", got)
	}
}

func TestFormulaTextAndClear(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=1+2")
	if txt, ok := wb.FormulaText(at(0, 0)); !ok || txt != "=1+2" {
		t.Fatalf("FormulaText = (%q,%v)", txt, ok)
	}

	mustSetValue(t, wb, at(0, 0), cell.NewNumber(9))
	if _, ok := wb.FormulaText(at(0, 0)); ok {
		t.Fatal("SetValue should clear the formula")
	}
	wantNumber(t, wb, at(0, 0), 9)
}

func TestSetFormulaRejectsBadInput(t *testing.T) {
	wb := New()
	for _, bad := range []string{"=1+", "=SUM()"} {
		if err := wb.SetFormula(at(0, 0), bad); err == nil {
			t.Errorf("SetFormula(%q) should fail", bad)
		}
	}
}

func TestSetValueRejectsRuntimeSlabValues(t *testing.T) {
	wb := New()
	for _, v := range []cell.CellValue{
		cell.NewSlabValue(cell.TypeArray, 1),
		cell.NewSlabValue(cell.TypeReference, 1),
		cell.NewSlabValue(cell.TypeLambda, 1),
		cell.NewSlabValue(cell.TypeEntity, 1),
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("SetValue accepted runtime %s value", v.Type)
				}
			}()
			_ = wb.SetValue(at(0, 0), v)
		}()
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("cell after rejected writes = %+v, want empty", v)
	}
}

func TestFormulaUnknownFunctionAndDeferredLambdaName(t *testing.T) {
	wb := New()
	// An undefined function call is stored as a deferred call and evaluates to
	// #NAME? until a matching callable name is defined.
	if err := wb.SetFormula(at(0, 0), "=NOSUCHFN(1)"); err != nil {
		t.Fatalf("SetFormula unknown call: %v", err)
	}
	// A formula may call a lambda-valued defined name before it is defined.
	if err := wb.SetFormula(at(1, 0), "=Double(3)"); err != nil {
		t.Fatalf("SetFormula deferred name: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	for _, c := range []cell.Coord{at(0, 0), at(1, 0)} {
		if v := wb.Get(c); v.Type != cell.TypeError || v.Err != cell.ErrName {
			t.Fatalf("%v before definition = %+v, want #NAME?", c, v)
		}
	}
	if err := wb.SetName(DefinedName{Name: "Double", Sheet: -1, Formula: "=LAMBDA(x, x*2)"}); err != nil {
		t.Fatalf("SetName Double: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(1, 0), 6)

	// Name bodies may forward-reference other lambda-valued names too.
	if err := wb.SetName(DefinedName{Name: "Twice", Sheet: -1, Formula: "=LAMBDA(x, Double(Double(x)))"}); err != nil {
		t.Fatalf("SetName Twice: %v", err)
	}
	if err := wb.SetName(DefinedName{Name: "Triple", Sheet: -1, Formula: "=LAMBDA(x, x*3)"}); err != nil {
		t.Fatalf("SetName Triple: %v", err)
	}
	if err := wb.SetName(DefinedName{Name: "Combine", Sheet: -1, Formula: "=LAMBDA(x, Triple(Double(x)))"}); err != nil {
		t.Fatalf("SetName Combine: %v", err)
	}
	if err := wb.SetFormula(at(2, 0), "=Combine(2)"); err != nil {
		t.Fatalf("SetFormula Combine: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(2, 0), 12)

	// Redefining the lambda body takes effect without re-setting the formula.
	if err := wb.SetName(DefinedName{Name: "Double", Sheet: -1, Formula: "=LAMBDA(x, x*5)"}); err != nil {
		t.Fatalf("SetName Double redefine: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(1, 0), 15)
	wantNumber(t, wb, at(2, 0), 30)

	// Named functions installed after formulas are also resolved live.
	if err := wb.SetFormula(at(3, 0), "=Quad(2)"); err != nil {
		t.Fatalf("SetFormula deferred named function: %v", err)
	}
	if err := wb.SetNamedFunction(NamedFunction{Name: "Quad", Formula: "=LAMBDA(x, x*4)"}); err != nil {
		t.Fatalf("SetNamedFunction Quad: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(3, 0), 8)
}

func TestInputLocale(t *testing.T) {
	wb := New()
	wb.SetInputLocale(format.InputDE)
	mustSetFormula(t, wb, at(0, 0), `=VALUE("1.234,5")`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 1234.5)
}

func TestSheetBounds(t *testing.T) {
	wb := New()
	if err := wb.SetValue(cell.MakeCoord(5, 0, 0), cell.NewNumber(1)); err == nil {
		t.Fatal("expected error writing to a nonexistent sheet")
	}
	id, err := wb.AddSheet("Data")
	if err != nil || id != 1 {
		t.Fatalf("AddSheet = (%d,%v)", id, err)
	}
	if err := wb.SetValue(cell.MakeCoord(1, 0, 0), cell.NewNumber(7)); err != nil {
		t.Fatalf("SetValue on new sheet: %v", err)
	}
	if got := wb.Get(cell.MakeCoord(1, 0, 0)); got.Num != 7 {
		t.Fatalf("sheet 1 value = %+v", got)
	}
	if _, err := wb.AddSheet("data"); err == nil {
		t.Fatal("duplicate sheet name should fail (case-insensitive)")
	}
}

func TestSnapshotConcurrentRead(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(0))
	snap := wb.PublishSnapshot()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 1000; i++ {
			if v := snap.CellAt(at(0, 0)); v.Type != cell.TypeNumber {
				t.Errorf("snapshot read returned %+v", v)
				return
			}
		}
	}()

	for i := 1; i <= 1000; i++ {
		mustSetValue(t, wb, at(0, 0), cell.NewNumber(float64(i)))
	}
	<-done
}

func TestLazyFunctionsInWorkbook(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(5))
	mustSetFormula(t, wb, at(0, 1), `=IF(A1>0,"pos","neg")`)
	mustSetFormula(t, wb, at(0, 2), "=IFERROR(1/0,0)")
	mustSetFormula(t, wb, at(0, 3), "=IF(A1>10,1/0,ABS(-7))")

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}

	v := wb.Get(at(0, 1))
	if v.Type != cell.TypeString || wb.String(v.Handle) != "pos" {
		t.Errorf("B1 = %+v, want \"pos\"", v)
	}
	wantNumber(t, wb, at(0, 2), 0)
	wantNumber(t, wb, at(0, 3), 7) // untaken branch (1/0) never evaluated
}

func TestCriteriaAndLookupInWorkbook(t *testing.T) {
	wb := New()
	for r := uint32(0); r < 3; r++ {
		mustSetValue(t, wb, at(r, 0), cell.NewNumber(float64(r+1)))    // A1:A3 = 1..3
		mustSetValue(t, wb, at(r, 1), cell.NewNumber(float64(r+1)*10)) // B1:B3 = 10,20,30
		mustSetValue(t, wb, at(r, 4), cell.NewNumber(float64(r+1)))    // E1:E3 = 1..3
		label := [...]string{"one", "two", "three"}[r]
		mustSetValue(t, wb, at(r, 5), cell.NewString(wb.Intern(label))) // F1:F3
	}
	mustSetFormula(t, wb, at(0, 2), `=SUMIF(A1:A3,">1",B1:B3)`)
	mustSetFormula(t, wb, at(1, 2), `=COUNTIF(A1:A3,">=2")`)
	mustSetFormula(t, wb, at(2, 2), `=VLOOKUP(2,E1:F3,2,FALSE)`)
	mustSetFormula(t, wb, at(3, 2), `=INDEX(E1:F3,3,2)`)
	mustSetFormula(t, wb, at(4, 2), `=MATCH("two",F1:F3,0)`)
	mustSetFormula(t, wb, at(5, 2), `=SUMIFS(B1:B3,A1:A3,">1",E1:E3,"<=3")`)
	mustSetFormula(t, wb, at(6, 2), `=AVERAGEIF(A1:A3,">=2",B1:B3)`)
	mustSetFormula(t, wb, at(7, 2), `=COUNTIFS(A1:A3,">1",F1:F3,"two")`)

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}

	wantNumber(t, wb, at(0, 2), 50)
	wantNumber(t, wb, at(1, 2), 2)
	if v := wb.Get(at(2, 2)); v.Type != cell.TypeString || wb.String(v.Handle) != "two" {
		t.Errorf("C3 = %+v, want \"two\"", v)
	}
	if v := wb.Get(at(3, 2)); v.Type != cell.TypeString || wb.String(v.Handle) != "three" {
		t.Errorf("C4 = %+v, want \"three\"", v)
	}
	wantNumber(t, wb, at(4, 2), 2)
	wantNumber(t, wb, at(5, 2), 50)
	wantNumber(t, wb, at(6, 2), 25)
	wantNumber(t, wb, at(7, 2), 1)
}

func TestDateFunctionsInWorkbook(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=DATE(2024,7,9)")
	mustSetFormula(t, wb, at(0, 1), "=YEAR(A1)")
	mustSetFormula(t, wb, at(0, 2), "=MONTH(A1)")
	mustSetFormula(t, wb, at(0, 3), "=DAY(A1)")

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 45482)
	wantNumber(t, wb, at(0, 1), 2024)
	wantNumber(t, wb, at(0, 2), 7)
	wantNumber(t, wb, at(0, 3), 9)
}

func TestClockInjectionInWorkbook(t *testing.T) {
	wb := New()
	wb.SetClock(func() time.Time { return time.Date(2024, 7, 9, 6, 0, 0, 0, time.UTC) })
	mustSetFormula(t, wb, at(0, 0), "=TODAY()")
	mustSetFormula(t, wb, at(0, 1), "=NOW()")
	mustSetFormula(t, wb, at(0, 2), "=YEAR(A1)")
	mustSetFormula(t, wb, at(0, 3), "=HOUR(B1)")

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 45482)
	wantNumber(t, wb, at(0, 1), 45482.25)
	wantNumber(t, wb, at(0, 2), 2024)
	wantNumber(t, wb, at(0, 3), 6)
}

func TestReferenceFunctionsInWorkbook(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1)) // A1
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2)) // A2
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(3)) // A3

	mustSetFormula(t, wb, at(0, 1), "=SUM(OFFSET(A1,0,0,3,1))") // B1
	mustSetFormula(t, wb, at(1, 1), `=INDIRECT("A2")`)          // B2
	mustSetFormula(t, wb, at(2, 1), "=ROW()")                   // B3
	mustSetFormula(t, wb, at(3, 1), "=COLUMN()")                // B4

	data, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	mustSetValue(t, wb, cell.MakeCoord(data, 0, 0), cell.NewNumber(42))
	mustSetFormula(t, wb, at(4, 1), `=INDIRECT("Data!A1")`) // B5

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 1), 6)
	wantNumber(t, wb, at(1, 1), 2)
	wantNumber(t, wb, at(2, 1), 3)
	wantNumber(t, wb, at(3, 1), 2)
	wantNumber(t, wb, at(4, 1), 42)
}

func TestSnapshotLookupCacheReuse(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewString(wb.Intern("a")))
	mustSetValue(t, wb, at(1, 0), cell.NewString(wb.Intern("b")))
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(1))
	mustSetValue(t, wb, at(1, 1), cell.NewNumber(2))

	snap := wb.PublishSnapshot()
	var _ formula.RangeVersionSource = snap
	node, err := formula.Parse(`=VLOOKUP("b",A1:B2,2,FALSE)`, 0)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	prog, err := formula.Compile(node)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	vm := formula.NewVM(snap.In, snap)
	got, err := vm.Run(prog)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got.Type != cell.TypeNumber || got.Num != 2 {
		t.Fatalf("first Run = %+v, want 2", got)
	}
	vm.ResetLookupCacheHits()
	if _, err := vm.Run(prog); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if vm.LookupCacheHits() == 0 {
		t.Errorf("versioned snapshot did not reuse cached lookup index")
	}
}

func TestSnapshotSharesFormulaMapUntilFormulasChange(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb, at(0, 1), "=A1+1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	s1 := wb.PublishSnapshot()
	if _, err := wb.SetColumnStyle(0, 0, 0, CellStyleSpec{Bold: true}); err != nil {
		t.Fatalf("SetColumnStyle: %v", err)
	}
	s2 := wb.PublishSnapshot()
	if fmt.Sprintf("%p", s1.Formulas) != fmt.Sprintf("%p", s2.Formulas) {
		t.Fatal("style-only publish rebuilt the formula map")
	}
	mustSetFormula(t, wb, at(1, 0), "=A1*2")
	s3 := wb.PublishSnapshot()
	if len(s3.Formulas) != 2 || len(s1.Formulas) != 1 {
		t.Fatalf("formula map lengths = %d/%d, want 2/1", len(s3.Formulas), len(s1.Formulas))
	}
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(9))
	s4 := wb.PublishSnapshot()
	if len(s4.Formulas) != 1 || len(s3.Formulas) != 2 {
		t.Fatalf("formula removal lengths = %d/%d, want 1/2", len(s4.Formulas), len(s3.Formulas))
	}
	if !wb.Undo() {
		t.Fatal("undo SetValue failed")
	}
	s5 := wb.PublishSnapshot()
	if len(s5.Formulas) != 2 {
		t.Fatalf("formulas after undo = %d, want 2", len(s5.Formulas))
	}
}
