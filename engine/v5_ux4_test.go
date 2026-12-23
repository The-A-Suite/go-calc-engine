package engine

import (
	"errors"
	"math"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

func TestUX4DisplayAPI(t *testing.T) {
	wb := New()
	wb.SetStyles(nil, []string{
		"General",
		"0.00;[Red]-0.00",
		"_($* #,##0.00_)",
		"[$-1070000]yyyy-mm-dd",
		"0.00;[Red]-0.00;0;@ ",
	})
	for _, c := range []struct {
		coord cell.Coord
		style uint32
	}{
		{at(0, 0), 1}, {at(1, 0), 1}, {at(2, 0), 2}, {at(3, 0), 3}, {at(4, 0), 4},
	} {
		if err := wb.SetCellStyle(c.coord, c.style); err != nil {
			t.Fatal(err)
		}
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1234.5))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(-5))
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(1234.5))
	mustSetValue(t, wb, at(3, 0), cell.NewNumber(45292))
	mustSetValue(t, wb, at(4, 0), cell.NewString(wb.Intern("hi")))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		coord cell.Coord
		text  string
		check func(*testing.T, format.DisplayResult)
	}{
		{at(0, 0), "1234.50", func(t *testing.T, r format.DisplayResult) {
			if r.Meta.Index != 0 || r.Meta.Color.Name != "" {
				t.Fatalf("A1 meta = %+v", r.Meta)
			}
		}},
		{at(1, 0), "-5.00", func(t *testing.T, r format.DisplayResult) {
			if r.Meta.Index != 1 || r.Meta.Color.Name != "red" {
				t.Fatalf("A2 meta = %+v", r.Meta)
			}
		}},
		{at(2, 0), " $ 1,234.50 ", func(t *testing.T, r format.DisplayResult) {
			if r.Meta.Padding != 2 || r.Meta.FillChar != ' ' || !r.Meta.FillBefore {
				t.Fatalf("A3 meta = %+v", r.Meta)
			}
		}},
		{at(3, 0), "1445-06-19", func(t *testing.T, r format.DisplayResult) {
			if r.Meta.Kind != format.SectionDate {
				t.Fatalf("A4 meta = %+v", r.Meta)
			}
		}},
		{at(4, 0), "hi ", func(t *testing.T, r format.DisplayResult) {
			if r.Meta.Index != 3 || r.Meta.Kind != format.SectionText {
				t.Fatalf("A5 meta = %+v", r.Meta)
			}
		}},
		{at(9, 9), "", func(t *testing.T, r format.DisplayResult) {
			if r.Meta.Kind != format.SectionGeneral {
				t.Fatalf("empty meta = %+v", r.Meta)
			}
		}},
	}
	for _, tc := range cases {
		res, err := wb.Display(tc.coord)
		if err != nil {
			t.Fatalf("Display(%v): %v", tc.coord, err)
		}
		if res.Text != tc.text {
			t.Errorf("Display(%v).Text = %q, want %q", tc.coord, res.Text, tc.text)
		}
		tc.check(t, res)
		resSnap, err := wb.PublishSnapshot().Display(tc.coord)
		if err != nil {
			t.Fatalf("snapshot Display(%v): %v", tc.coord, err)
		}
		if resSnap.Text != res.Text || resSnap.Meta.Index != res.Meta.Index {
			t.Errorf("snapshot Display(%v) = %+v, want %+v", tc.coord, resSnap, res)
		}
	}

	res, err := wb.DisplayWithOptions(at(2, 0), format.DisplayOptions{Width: 16, Decimal: ',', Thousands: '.'})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != " $     1.234,50 " {
		t.Fatalf("localized accounting display = %q", res.Text)
	}
	if _, err := wb.Display(cell.MakeCoord(9, 0, 0)); err == nil {
		t.Fatal("Display on missing sheet should fail")
	}
}

func TestUX4GoalSeekOptions(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb, at(0, 1), "=A1*A1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}

	root, err := wb.GoalSeekWithOptions(at(0, 1), 2, at(0, 0), GoalSeekOptions{
		UseBracket:    true,
		Lower:         0,
		Upper:         2,
		Tolerance:     1e-10,
		MaxIterations: 100,
	})
	if err != nil {
		t.Fatalf("bracketed GoalSeek: %v", err)
	}
	if math.Abs(root-math.Sqrt2) > 1e-6 {
		t.Fatalf("root = %v, want sqrt(2)", root)
	}
	if got := wb.Get(at(0, 0)); got.Type != cell.TypeNumber || math.Abs(got.Num-math.Sqrt2) > 1e-6 {
		t.Fatalf("A1 after GoalSeek = %+v", got)
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(5))
	before := wb.Get(at(0, 0)).Num

	if _, err := wb.GoalSeekWithOptions(at(0, 1), 2, at(0, 0), GoalSeekOptions{
		UseBracket: true, Lower: 3, Upper: 4,
	}); !errors.Is(err, ErrGoalSeekNoRoot) {
		t.Fatalf("same-sign bracket error = %v, want ErrGoalSeekNoRoot", err)
	}
	if got := wb.Get(at(0, 0)).Num; got != before {
		t.Fatalf("failed bracket changed input to %v, want %v", got, before)
	}
	if _, err := wb.GoalSeekWithOptions(at(0, 1), 2, at(0, 0), GoalSeekOptions{
		UseBracket: true, Lower: 2, Upper: 2,
	}); err == nil {
		t.Fatal("inverted bracket should fail")
	}
	if _, err := wb.GoalSeekWithOptions(at(0, 1), 2, at(0, 0), GoalSeekOptions{
		UseBracket: true, Lower: 0, Upper: 2, MaxIterations: 1, Tolerance: 1e-15,
	}); !errors.Is(err, ErrGoalSeekNoRoot) {
		t.Fatalf("one-iteration GoalSeek error = %v, want ErrGoalSeekNoRoot", err)
	}

	// Automatic derivative-free bracket expansion is bounded by MaxBracketExpansions.
	wb2 := New()
	mustSetValue(t, wb2, at(0, 0), cell.NewNumber(0))
	mustSetFormula(t, wb2, at(0, 1), "=A1*A1")
	if _, err := wb2.Calculate(); err != nil {
		t.Fatal(err)
	}
	if _, err := wb2.GoalSeekWithOptions(at(0, 1), 100, at(0, 0), GoalSeekOptions{
		MaxBracketExpansions: 1,
	}); !errors.Is(err, ErrGoalSeekNoRoot) {
		t.Fatalf("bounded expansion error = %v, want ErrGoalSeekNoRoot", err)
	}
	root, err = wb2.GoalSeekWithOptions(at(0, 1), 100, at(0, 0), GoalSeekOptions{
		Tolerance:     1e-9,
		InitialStep:   1,
		MaxIterations: 100,
	})
	if err != nil {
		t.Fatalf("automatic GoalSeek: %v", err)
	}
	if math.Abs(root-10) > 1e-6 {
		t.Fatalf("root = %v, want 10", root)
	}
}

func TestGoalSeekDefaultOptionsAndMethods(t *testing.T) {
	defaults := DefaultGoalSeekOptions()
	if defaults.Tolerance != DefaultGoalSeekTolerance ||
		defaults.MaxIterations != DefaultGoalSeekMaxIterations ||
		defaults.MaxBracketExpansions != DefaultGoalSeekMaxBracketExpansions ||
		defaults.Method != GoalSeekBrent || defaults.UseBracket {
		t.Fatalf("DefaultGoalSeekOptions = %+v", defaults)
	}
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb, at(0, 1), "=A1*A1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}

	opts := DefaultGoalSeekOptions()
	opts.Method = GoalSeekBisection
	opts.UseBracket = true
	opts.Lower = 0
	opts.Upper = 2
	root, err := wb.GoalSeekWithOptions(at(0, 1), 2, at(0, 0), opts)
	if err != nil {
		t.Fatalf("bisection GoalSeek: %v", err)
	}
	if math.Abs(root-math.Sqrt2) > 1e-6 {
		t.Fatalf("bisection root = %v, want sqrt(2)", root)
	}

	before := wb.Get(at(0, 0)).Num
	bad := DefaultGoalSeekOptions()
	bad.Method = GoalSeekMethod(99)
	if _, err := wb.GoalSeekWithOptions(at(0, 1), 2, at(0, 0), bad); err == nil {
		t.Fatal("unknown goal seek method accepted")
	}
	if got := wb.Get(at(0, 0)).Num; got != before {
		t.Fatalf("unknown method changed input to %v, want %v", got, before)
	}

	mustSetValue(t, wb, at(0, 0), cell.NewNumber(5))
	capped := DefaultGoalSeekOptions()
	capped.Method = GoalSeekBisection
	capped.UseBracket = true
	capped.Lower = 0
	capped.Upper = 2
	capped.MaxIterations = 1
	capped.Tolerance = 1e-15
	if _, err := wb.GoalSeekWithOptions(at(0, 1), 2, at(0, 0), capped); !errors.Is(err, ErrGoalSeekNoRoot) {
		t.Fatalf("one-iteration bisection error = %v, want ErrGoalSeekNoRoot", err)
	}
	if got := wb.Get(at(0, 0)).Num; got != 5 {
		t.Fatalf("failed bisection changed input to %v, want 5", got)
	}
}

func TestUX4DataTableColumnAndRow(t *testing.T) {
	// Column-oriented 1D table: input A1, corner formula D1, margins C2:C4,
	// results D2:D4.
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2)) // A1
	mustSetFormula(t, wb, at(0, 4), "=A1*2")         // E1 helper formula
	mustSetFormula(t, wb, at(0, 3), "=E1")           // D1 corner
	mustSetValue(t, wb, at(1, 2), cell.NewNumber(1)) // C2
	mustSetValue(t, wb, at(2, 2), cell.NewNumber(2)) // C3
	mustSetValue(t, wb, at(3, 2), cell.NewNumber(3)) // C4
	if err := wb.SetArrayFormula(at(1, 3), "=TABLE(,A1)", 3, 1); err != nil {
		t.Fatalf("SetArrayFormula TABLE col: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 3), 4) // corner formula uses current A1=2
	wantNumber(t, wb, at(1, 3), 2)
	wantNumber(t, wb, at(2, 3), 4)
	wantNumber(t, wb, at(3, 3), 6)
	tables := wb.DataTables()
	if len(tables) != 1 || tables[0].Formula != at(0, 3) || !tables[0].HasColInput || tables[0].HasRowInput {
		t.Fatalf("DataTables = %+v", tables)
	}
	snap := wb.PublishSnapshot()
	if len(snap.DataTables) != 1 {
		t.Fatalf("snapshot DataTables = %+v", snap.DataTables)
	}
	// Changing a margin value updates the corresponding output.
	mustSetValue(t, wb, at(2, 2), cell.NewNumber(10))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(2, 3), 20)

	// Structural insertion above the table shifts the metadata and preserves
	// the table results.
	if err := wb.InsertRows(0, 0, 1); err != nil {
		t.Fatalf("InsertRows: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after InsertRows: %v", err)
	}
	tables = wb.DataTables()
	if len(tables) != 1 || tables[0].Formula != at(1, 3) || tables[0].R1 != 2 || tables[0].R2 != 4 {
		t.Fatalf("DataTables after InsertRows = %+v", tables)
	}
	wantNumber(t, wb, at(2, 3), 2)
	wantNumber(t, wb, at(3, 3), 20)
	wantNumber(t, wb, at(4, 3), 6)

	// Row-oriented 1D table: input A1, corner formula C7, margins D6:F6,
	// results D7:F7.
	wb2 := New()
	mustSetValue(t, wb2, at(0, 0), cell.NewNumber(2)) // A1
	mustSetFormula(t, wb2, at(6, 2), "=A1*10")        // C7 corner
	for i, v := range []float64{1, 2, 3} {
		mustSetValue(t, wb2, at(5, uint32(3+i)), cell.NewNumber(v)) // D6:F6
	}
	if err := wb2.SetArrayFormula(at(6, 3), "=TABLE(A1,)", 1, 3); err != nil {
		t.Fatalf("SetArrayFormula TABLE row: %v", err)
	}
	if _, err := wb2.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb2, at(6, 2), 20) // corner formula uses A1=2
	wantNumber(t, wb2, at(6, 3), 10)
	wantNumber(t, wb2, at(6, 4), 20)
	wantNumber(t, wb2, at(6, 5), 30)
}

func TestUX4DataTableTwoDimensional(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2))  // row input A1
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(3))  // col input B1
	mustSetFormula(t, wb, at(2, 2), "=A1*10+B1")      // C3 corner
	mustSetValue(t, wb, at(2, 3), cell.NewNumber(10)) // D3 row margin
	mustSetValue(t, wb, at(2, 4), cell.NewNumber(20)) // E3 row margin
	mustSetValue(t, wb, at(3, 2), cell.NewNumber(1))  // C4 col margin
	mustSetValue(t, wb, at(4, 2), cell.NewNumber(2))  // C5 col margin
	if err := wb.SetArrayFormula(at(3, 3), "=TABLE(A1,B1)", 2, 2); err != nil {
		t.Fatalf("SetArrayFormula TABLE 2D: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(2, 2), 23) // corner formula with A1=2, B1=3
	wantNumber(t, wb, at(3, 3), 101)
	wantNumber(t, wb, at(3, 4), 201)
	wantNumber(t, wb, at(4, 3), 102)
	wantNumber(t, wb, at(4, 4), 202)

	// Direct SetDataTable API validates geometry and round-trips through calcbin.
	dt := wb.DataTables()[0]
	root := New()
	mustSetValue(t, root, at(0, 0), cell.NewNumber(2))
	mustSetValue(t, root, at(0, 1), cell.NewNumber(3))
	mustSetFormula(t, root, at(2, 2), "=A1*10+B1")
	mustSetValue(t, root, at(2, 3), cell.NewNumber(10))
	mustSetValue(t, root, at(2, 4), cell.NewNumber(20))
	mustSetValue(t, root, at(3, 2), cell.NewNumber(1))
	mustSetValue(t, root, at(4, 2), cell.NewNumber(2))
	if err := root.SetDataTable(dt); err != nil {
		t.Fatalf("SetDataTable: %v", err)
	}
	if _, err := root.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, root, at(4, 4), 202)

	bad := dt
	bad.C1++ // breaks the required formula/body adjacency
	if err := New().SetDataTable(bad); err == nil {
		t.Fatal("SetDataTable accepted invalid geometry")
	}

	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.DataTables()) != 1 || reloaded.DataTables()[0].Formula != at(2, 2) {
		t.Fatalf("calcbin DataTables = %+v", reloaded.DataTables())
	}
	wantNumber(t, reloaded, at(4, 4), 202)
	if txt, ok := reloaded.FormulaText(at(4, 4)); ok || txt != "" {
		t.Fatalf("calcbin table body FormulaText = %q ok=%v, want not exposed", txt, ok)
	}
	mustSetValue(t, reloaded, at(2, 3), cell.NewNumber(30)) // D3 row margin
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, reloaded, at(3, 3), 301)

	// Deleting the table clears its body and can be undone.
	if !wb.DeleteDataTable(at(2, 2)) {
		t.Fatal("DeleteDataTable returned false")
	}
	if len(wb.DataTables()) != 0 {
		t.Fatalf("DataTables after delete = %+v", wb.DataTables())
	}
	if v := wb.Get(at(3, 3)); v.Type != cell.TypeEmpty {
		t.Fatalf("body after DeleteDataTable = %+v, want empty", v)
	}
	if !wb.Undo() {
		t.Fatal("Undo returned false")
	}
	if len(wb.DataTables()) != 1 {
		t.Fatalf("DataTables after undo = %+v", wb.DataTables())
	}
}

func TestUX4DataTableCalcAutoExceptTables(t *testing.T) {
	wb := New()
	wb.SetCalcMode(CalcAutoExceptTables)
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2)) // A1
	mustSetFormula(t, wb, at(0, 3), "=A1*2")         // D1 corner
	mustSetValue(t, wb, at(1, 2), cell.NewNumber(1)) // C2
	mustSetValue(t, wb, at(2, 2), cell.NewNumber(2)) // C3
	if err := wb.SetArrayFormula(at(1, 3), "=TABLE(,A1)", 2, 1); err != nil {
		t.Fatalf("SetArrayFormula TABLE: %v", err)
	}
	// Auto-except-tables defers table computation until RecalculateTables.
	if v := wb.Get(at(1, 3)); v.Type != cell.TypeEmpty {
		t.Fatalf("table body before RecalculateTables = %+v, want empty (deferred)", v)
	}
	wantNumber(t, wb, at(0, 3), 4) // corner formula is still a normal formula
	if _, err := wb.RecalculateTables(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(1, 3), 2)
	wantNumber(t, wb, at(2, 3), 4)

	// Editing a margin in CalcAutoExceptTables updates normal formulas but
	// defers the table until RecalculateTables.
	mustSetValue(t, wb, at(1, 2), cell.NewNumber(5))
	if v := wb.Get(at(1, 3)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Fatalf("deferred table body = %+v, want stale 2", v)
	}
	if _, err := wb.RecalculateTables(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(1, 3), 10)

	// Explicit Calculate also refreshes data tables.
	mustSetValue(t, wb, at(1, 2), cell.NewNumber(7))
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(1, 3), 14)
}

func TestCalcAutoExceptTablesDeferredTableWork(t *testing.T) {
	wb := New()
	wb.SetCalcMode(CalcAutoExceptTables)
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2)) // A1
	mustSetFormula(t, wb, at(0, 3), "=A1*2")         // D1 corner
	mustSetValue(t, wb, at(1, 2), cell.NewNumber(1)) // C2
	mustSetValue(t, wb, at(2, 2), cell.NewNumber(2)) // C3
	if err := wb.SetArrayFormula(at(1, 3), "=TABLE(,A1)", 2, 1); err != nil {
		t.Fatalf("SetArrayFormula TABLE: %v", err)
	}
	wantNumber(t, wb, at(0, 3), 4)
	if v := wb.Get(at(1, 3)); v.Type != cell.TypeEmpty {
		t.Fatalf("initial deferred table body = %+v, want empty", v)
	}
	if p := wb.Stats().PendingDirtyCount; p != 1 {
		t.Fatalf("PendingDirtyCount with deferred table = %d, want 1", p)
	}
	if _, err := wb.RecalculateTables(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(1, 3), 2)
	if p := wb.Stats().PendingDirtyCount; p != 0 {
		t.Fatalf("PendingDirtyCount after initial RecalculateTables = %d, want 0", p)
	}

	// Batch edits coalesce normal formula work while keeping table bodies
	// deferred until the explicit table flush.
	wb.BeginBatch()
	mustSetValue(t, wb, at(1, 2), cell.NewNumber(5))
	mustSetFormula(t, wb, at(0, 4), "=A1+1") // E1
	if err := wb.CommitBatch(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 4), 3)
	if v := wb.Get(at(1, 3)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Fatalf("batch deferred table body = %+v, want stale 2", v)
	}
	if p := wb.Stats().PendingDirtyCount; p != 1 {
		t.Fatalf("PendingDirtyCount after deferred batch = %d, want 1", p)
	}
	if _, err := wb.RecalculateTables(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(1, 3), 10)
	if p := wb.Stats().PendingDirtyCount; p != 0 {
		t.Fatalf("PendingDirtyCount after RecalculateTables = %d, want 0", p)
	}

	// Switching from CalcAutoExceptTables to CalcAuto flushes deferred tables.
	mustSetValue(t, wb, at(1, 2), cell.NewNumber(6))
	if v := wb.Get(at(1, 3)); v.Type != cell.TypeNumber || v.Num != 10 {
		t.Fatalf("auto-except Get table body = %+v, want stale 10", v)
	}
	wb.SetCalcMode(CalcAuto)
	wantNumber(t, wb, at(1, 3), 12)
	if p := wb.Stats().PendingDirtyCount; p != 0 {
		t.Fatalf("PendingDirtyCount after switching to CalcAuto = %d, want 0", p)
	}

	// Switching to manual retains pending table work until explicit Calculate.
	wb.SetCalcMode(CalcAutoExceptTables)
	mustSetValue(t, wb, at(1, 2), cell.NewNumber(7))
	if v := wb.Get(at(1, 3)); v.Type != cell.TypeNumber || v.Num != 12 {
		t.Fatalf("deferred table before manual switch = %+v, want stale 12", v)
	}
	wb.SetCalcMode(CalcManual)
	if p := wb.Stats().PendingDirtyCount; p != 1 {
		t.Fatalf("PendingDirtyCount in manual mode = %d, want 1", p)
	}
	if v := wb.Get(at(1, 3)); v.Type != cell.TypeNumber || v.Num != 12 {
		t.Fatalf("manual Get refreshed deferred table = %+v, want stale 12", v)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(1, 3), 14)
	if p := wb.Stats().PendingDirtyCount; p != 0 {
		t.Fatalf("PendingDirtyCount after explicit Calculate = %d, want 0", p)
	}
}

func TestUX4Scenarios(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(10)) // A1
	mustSetFormula(t, wb, at(0, 1), "=A1*2")          // B1
	mustSetFormula(t, wb, at(0, 2), "=B1+1")          // C1
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 20)
	wantNumber(t, wb, at(0, 2), 21)

	if err := wb.SetScenario(Scenario{
		Name:   "Low",
		Inputs: []ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(2)}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetScenario(Scenario{
		Name:   "High",
		Inputs: []ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(5)}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetScenario(Scenario{Name: "dup", Inputs: []ScenarioInput{
		{Coord: at(0, 0), Value: cell.NewNumber(1)},
		{Coord: at(0, 0), Value: cell.NewNumber(2)},
	}}); err == nil {
		t.Fatal("duplicate scenario input should fail")
	}
	if err := wb.SetScenario(Scenario{Name: "  "}); err == nil {
		t.Fatal("empty scenario name should fail")
	}
	if got := wb.Scenarios(); len(got) != 2 || got[0].Name != "High" || got[1].Name != "Low" {
		t.Fatalf("Scenarios = %+v", got)
	}
	if s, ok := wb.Scenario("low"); !ok || len(s.Inputs) != 1 || s.Inputs[0].Value.Num != 2 {
		t.Fatalf("Scenario(low) = %+v ok=%v", s, ok)
	}

	outputs := []cell.Coord{at(0, 1), at(0, 2)}
	vals, err := wb.ApplyScenario("high", outputs)
	if err != nil {
		t.Fatal(err)
	}
	if len(vals) != 2 || vals[0].Num != 10 || vals[1].Num != 11 {
		t.Fatalf("ApplyScenario(high) = %+v", vals)
	}
	// Workbook state is restored after scenario evaluation.
	wantNumber(t, wb, at(0, 0), 10)
	wantNumber(t, wb, at(0, 1), 20)
	wantNumber(t, wb, at(0, 2), 21)

	vals, err = wb.EvaluateScenario([]ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(7)}}, outputs)
	if err != nil {
		t.Fatal(err)
	}
	if vals[0].Num != 14 || vals[1].Num != 15 {
		t.Fatalf("EvaluateScenario = %+v", vals)
	}
	results, err := wb.EvaluateScenarios([]Scenario{
		{Name: "one", Inputs: []ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(1)}}},
		{Name: "two", Inputs: []ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(3)}}},
	}, outputs)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Name != "one" || results[0].Outputs[0].Num != 2 ||
		results[1].Outputs[0].Num != 6 || results[1].Outputs[1].Num != 7 {
		t.Fatalf("EvaluateScenarios = %+v", results)
	}
	if !wb.DeleteScenario("LOW") {
		t.Fatal("DeleteScenario returned false")
	}
	if _, ok := wb.Scenario("low"); ok {
		t.Fatal("Low scenario still present after delete")
	}
	wantNumber(t, wb, at(0, 1), 20)
}
