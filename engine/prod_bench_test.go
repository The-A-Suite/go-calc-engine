package engine

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// BenchmarkCancellationLatency measures the time between cancelling a
// long-running array/VM calculation and CalculateContext returning after
// rollback.
func BenchmarkCancellationLatency(b *testing.B) {
	wb := New()
	if err := wb.SetValue(at(0, 0), cell.NewNumber(1)); err != nil {
		b.Fatal(err)
	}
	if err := wb.SetFormula(at(0, 1), "=REDUCE(0, SEQUENCE(100000), LAMBDA(a,b,a+b))+A1*0"); err != nil {
		b.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		b.Fatalf("Calculate: %v", err)
	}

	var totalLatency time.Duration
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := wb.SetValue(at(0, 0), cell.NewNumber(float64(i%2+1))); err != nil {
			b.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			_, err := wb.CalculateContext(ctx)
			done <- err
		}()
		// Let the goroutine enter the long-running REDUCE before cancelling.
		time.Sleep(500 * time.Microsecond)
		start := time.Now()
		cancel()
		err := <-done
		latency := time.Since(start)
		totalLatency += latency
		if err == nil {
			b.Fatal("calculation completed before cancellation")
		}
		if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			b.Fatalf("CalculateContext err = %v, want cancellation", err)
		}
	}
	b.StopTimer()
	if b.N > 0 {
		avg := totalLatency / time.Duration(b.N)
		b.ReportMetric(float64(avg.Nanoseconds()), "cancel-ns/op")
		if avg > 500*time.Microsecond {
			b.Fatalf("average cancellation latency %v exceeds 500µs", avg)
		}
	}
}

// BenchmarkMemory_1M measures live heap and last GC pause for a workbook with
// one million populated cells.
func BenchmarkMemory_1M(b *testing.B) {
	b.ReportAllocs()
	var live uint64
	var pauseNs uint64
	for i := 0; i < b.N; i++ {
		runtime.GC()
		var before runtime.MemStats
		runtime.ReadMemStats(&before)

		wb := New()
		wb.SetUndoEnabled(false)
		// Populate a dense 1000x1000 block (1,000,000 cells).
		for r := uint32(0); r < 1000; r++ {
			for c := uint32(0); c < 1000; c++ {
				if err := wb.SetValue(at(r, c), cell.NewNumber(float64(r*1000+c))); err != nil {
					b.Fatal(err)
				}
			}
		}
		if _, err := wb.Calculate(); err != nil {
			b.Fatalf("Calculate: %v", err)
		}

		runtime.GC()
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		if after.HeapAlloc > before.HeapAlloc {
			live = after.HeapAlloc - before.HeapAlloc
		} else {
			live = 0
		}
		if after.NumGC > 0 {
			pauseNs = after.PauseNs[(after.NumGC-1)%uint32(len(after.PauseNs))]
		}
		runtime.KeepAlive(wb)
	}
	b.StopTimer()
	b.ReportMetric(float64(live)/(1<<20), "live-MB/1M")
	b.ReportMetric(float64(pauseNs)/1e6, "gc-pause-ms")
	if live > 45<<20 {
		b.Fatalf("live heap for 1M cells = %.1f MB, exceeds 45 MB", float64(live)/(1<<20))
	}
}

// BenchmarkUndoRedoStackTruncation runs 10,000 edit/undo/edit cycles and
// asserts the truncated redo tail and bounded undo stack do not leak memory.
func BenchmarkUndoRedoStackTruncation(b *testing.B) {
	const cycles = 10000
	b.ReportAllocs()
	var lastDelta uint64
	defer func() {
		if b.N > 0 {
			b.ReportMetric(float64(lastDelta), "heap-growth-bytes")
		}
	}()
	for i := 0; i < b.N; i++ {
		wb := New()
		if err := wb.SetValue(at(0, 0), cell.NewNumber(1)); err != nil {
			b.Fatal(err)
		}
		if err := wb.SetFormula(at(0, 1), "=A1+1"); err != nil {
			b.Fatal(err)
		}
		if err := wb.SetFormula(at(0, 3), "=SEQUENCE(4,1)"); err != nil {
			b.Fatal(err)
		}
		if _, err := wb.Calculate(); err != nil {
			b.Fatalf("Calculate: %v", err)
		}
		wb.SetUndoDepthLimit(8)
		wb.ClearHistory()

		runCycles := func(n int) error {
			for c := 0; c < n; c++ {
				if err := wb.SetValue(at(0, 0), cell.NewNumber(float64(c%7+1))); err != nil {
					return err
				}
				if !wb.Undo() {
					return fmt.Errorf("undo failed at cycle %d", c)
				}
				if err := wb.SetValue(at(0, 0), cell.NewNumber(float64(c%11+1))); err != nil {
					return err
				}
			}
			return nil
		}
		if err := runCycles(100); err != nil {
			b.Fatal(err)
		}
		runtime.GC()
		var before runtime.MemStats
		runtime.ReadMemStats(&before)

		if err := runCycles(cycles); err != nil {
			b.Fatal(err)
		}
		runtime.GC()
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		runtime.KeepAlive(wb)

		undo, redo := wb.UndoDepth()
		if redo != 0 || undo > 8 {
			b.Fatalf("undo depth = (%d,%d), want redo=0 undo<=8", undo, redo)
		}
		if after.HeapAlloc > before.HeapAlloc {
			lastDelta = after.HeapAlloc - before.HeapAlloc
			if lastDelta > 2<<20 {
				b.Fatalf("heap grew by %d bytes over %d edit/undo/edit cycles", lastDelta, cycles)
			}
		}
	}
	_ = lastDelta
}

// BenchmarkInternerGrowth interns one million distinct formulas under a small
// byte ceiling, relying on epoch-sweep reclamation during Calculate.
func BenchmarkInternerGrowth(b *testing.B) {
	const (
		cycles = 1000000
		batch  = 1000
		limit  = 128 << 10
	)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		wb := New()
		wb.SetUndoEnabled(false)
		wb.SetMaxInternedBytes(limit)
		if err := wb.SetValue(at(0, 0), cell.NewNumber(1)); err != nil {
			b.Fatal(err)
		}
		for c := 0; c < cycles; c++ {
			if err := wb.SetFormula(at(0, 1), "=A1+"+strconv.Itoa(c)); err != nil {
				b.Fatalf("SetFormula at cycle %d: %v", c, err)
			}
			if (c+1)%batch == 0 {
				if _, err := wb.Calculate(); err != nil {
					b.Fatalf("Calculate at cycle %d: %v", c, err)
				}
			}
		}
		bytes := wb.InternedBytes()
		if bytes > limit {
			b.Fatalf("interned bytes = %d, want <= %d", bytes, limit)
		}
		b.ReportMetric(float64(bytes), "interned-bytes")
	}
}
