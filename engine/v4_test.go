package engine

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func wantErrCode(t *testing.T, wb *Workbook, c cell.Coord, code cell.ErrorCode) {
	t.Helper()
	v := wb.Get(c)
	if v.Type != cell.TypeError || v.Err != code {
		t.Errorf("cell %v = %+v, want error %s", c, v, code)
	}
}

func TestIterativeConvergentCycle(t *testing.T) {
	wb := New()
	wb.SetIterative(true, 100, 0.001)
	mustSetFormula(t, wb, at(0, 0), "=A1/2+1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	v := wb.Get(at(0, 0))
	if v.Type != cell.TypeNumber || math.Abs(v.Num-2) > 0.002 {
		t.Fatalf("iterative A1 = %+v, want ~2", v)
	}

	// A two-cell convergent SCC.
	wb2 := New()
	wb2.SetIterative(true, 200, 0.0001)
	mustSetFormula(t, wb2, at(0, 0), "=B1+1")
	mustSetFormula(t, wb2, at(0, 1), "=A1/2")
	if _, err := wb2.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	a := wb2.Get(at(0, 0))
	b := wb2.Get(at(0, 1))
	if a.Type != cell.TypeNumber || b.Type != cell.TypeNumber ||
		math.Abs(a.Num-2) > 0.002 || math.Abs(b.Num-1) > 0.002 {
		t.Fatalf("two-cell SCC = (%+v, %+v), want (~2, ~1)", a, b)
	}
}

func TestIterativeNonConvergenceSetsAllMembersNum(t *testing.T) {
	wb := New()
	wb.SetIterative(true, 20, 0.001)
	mustSetFormula(t, wb, at(0, 0), "=A1+1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantErrCode(t, wb, at(0, 0), cell.ErrNum)

	wb2 := New()
	wb2.SetIterative(true, 20, 0.001)
	mustSetFormula(t, wb2, at(0, 0), "=B1+1")
	mustSetFormula(t, wb2, at(0, 1), "=A1+1")
	if _, err := wb2.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantErrCode(t, wb2, at(0, 0), cell.ErrNum)
	wantErrCode(t, wb2, at(0, 1), cell.ErrNum)
}

func TestIterativeSettings(t *testing.T) {
	wb := New()
	wb.SetIterative(true, 50, 0.01)
	if on, n, d := wb.Iterative(); !on || n != 50 || d != 0.01 {
		t.Fatalf("Iterative() = %v, %d, %v", on, n, d)
	}
}

func TestCancellationRollsBackWave(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb, at(0, 2), "=A1*2") // C1
	mustSetFormula(t, wb, at(0, 1), "=REDUCE(0, SEQUENCE(500000), LAMBDA(a,b,a+b))+A1*0")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	const bigSum = float64(500000) * 500001 / 2
	wantNumber(t, wb, at(0, 1), bigSum)
	wantNumber(t, wb, at(0, 2), 2)

	// Change an input so C1 would change; cancel mid-wave while B1 is busy.
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2))
	beforeSnap := wb.snap.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Millisecond)
	defer cancel()
	if _, err := wb.CalculateContext(ctx); !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		t.Fatalf("CalculateContext err = %v, want context cancellation", err)
	}
	// Live state is restored to the pre-wave values.
	wantNumber(t, wb, at(0, 0), 2)
	wantNumber(t, wb, at(0, 1), bigSum)
	wantNumber(t, wb, at(0, 2), 2)
	if wb.snap.Load() != beforeSnap {
		t.Error("cancellation published a new snapshot")
	}

	// A subsequent normal calculation completes.
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate after cancel: %v", err)
	}
	wantNumber(t, wb, at(0, 2), 4)
	wantNumber(t, wb, at(0, 1), bigSum)
}

func TestPreCanceledContextReturnsError(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb, at(0, 1), "=A1+1")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := wb.CalculateContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("CalculateContext err = %v, want context.Canceled", err)
	}
	// Pre-canceled calculation must not change cell values. B1 was never
	// calculated, so it keeps its empty placeholder value.
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeEmpty {
		t.Fatalf("pre-canceled calculation modified B1: %+v", v)
	}
}

func TestRangeStatsFastPathParity(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2))
	mustSetValue(t, wb, at(2, 0), cell.NewString(wb.Intern("3")))
	mustSetValue(t, wb, at(3, 0), cell.NewBool(true))
	mustSetFormula(t, wb, at(0, 1), "=SUM(A1:A4)")
	mustSetFormula(t, wb, at(1, 1), "=COUNT(A1:A4)")
	mustSetFormula(t, wb, at(2, 1), "=AVERAGE(A1:A4)")
	mustSetFormula(t, wb, at(3, 1), "=MIN(A1:A4)")
	mustSetFormula(t, wb, at(4, 1), "=MAX(A1:A4)")
	mustSetFormula(t, wb, at(5, 1), "=SUM(A1:A2)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 1), 3)
	wantNumber(t, wb, at(1, 1), 2)
	wantNumber(t, wb, at(2, 1), 1.5)
	wantNumber(t, wb, at(3, 1), 1)
	wantNumber(t, wb, at(4, 1), 2)

	// Errors propagate through the fast path.
	mustSetValue(t, wb, at(1, 0), cell.NewError(cell.ErrNA))
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantErrCode(t, wb, at(0, 1), cell.ErrNA)
	wantNumber(t, wb, at(1, 1), 1)
}

func TestClosureCaptureDependencyOrdering(t *testing.T) {
	wb := New()
	// B1 sorts before C1 and reads C1 only through a LAMBDA body.
	mustSetFormula(t, wb, at(0, 2), "=1+1")
	mustSetFormula(t, wb, at(0, 1), "=LET(f, LAMBDA(x, x+C1), f(2))")
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 1), 4)
}

func buildParallelWorkbook(t *testing.T) *Workbook {
	t.Helper()
	wb := New()
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	wb.SetClock(func() time.Time { return fixed })
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2))
	for r := uint32(0); r < 256; r++ {
		// Independent fan-out formulas with numbers, strings, clock, and RNG.
		mustSetFormula(t, wb, at(r, 1), "=A$1*ROW()")
		mustSetFormula(t, wb, at(r, 2), `="s"&ROW()`)
		mustSetFormula(t, wb, at(r, 3), "=NOW()")
		mustSetFormula(t, wb, at(r, 4), "=RAND()")
	}
	// A dependency chain and a spill with a dependent reading its footprint.
	mustSetFormula(t, wb, at(0, 5), "=A1+1")
	mustSetFormula(t, wb, at(1, 5), "=F1+1")
	mustSetFormula(t, wb, at(0, 7), "=SEQUENCE(4,1)")
	mustSetFormula(t, wb, at(0, 8), "=SUM(H1:H4)")
	return wb
}

func TestWorkerDeterminism(t *testing.T) {
	wb1 := buildParallelWorkbook(t)
	wb1.SetWorkers(1)
	wb8 := buildParallelWorkbook(t)
	wb8.SetWorkers(8)

	p1, err := wb1.Calculate()
	if err != nil {
		t.Fatalf("Calculate workers=1: %v", err)
	}
	p8, err := wb8.Calculate()
	if err != nil {
		t.Fatalf("Calculate workers=8: %v", err)
	}
	if len(p1.Cells) != len(p8.Cells) {
		t.Fatalf("patch lengths differ: %d vs %d", len(p1.Cells), len(p8.Cells))
	}
	for i := range p1.Cells {
		if p1.Cells[i] != p8.Cells[i] {
			t.Fatalf("patch[%d] differs: %+v vs %+v", i, p1.Cells[i], p8.Cells[i])
		}
	}
	for r := uint32(0); r < 256; r++ {
		for _, c := range []uint32{0, 1, 2, 3, 4, 5, 7, 8} {
			coord := at(r, c)
			if wb1.Get(coord) != wb8.Get(coord) {
				t.Fatalf("cell %v differs: %+v vs %+v", coord, wb1.Get(coord), wb8.Get(coord))
			}
		}
	}

	// A second wave also matches between worker counts.
	wb1.SetValue(at(0, 0), cell.NewNumber(3))
	wb8.SetValue(at(0, 0), cell.NewNumber(3))
	q1, err := wb1.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	q8, err := wb8.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if len(q1.Cells) != len(q8.Cells) {
		t.Fatalf("second patch lengths differ: %d vs %d", len(q1.Cells), len(q8.Cells))
	}
	for i := range q1.Cells {
		if q1.Cells[i] != q8.Cells[i] {
			t.Fatalf("second patch[%d] differs: %+v vs %+v", i, q1.Cells[i], q8.Cells[i])
		}
	}
}
