package engine

import (
	"fmt"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func BenchmarkLinearChain_100k(b *testing.B) {
	wb := New()
	if err := wb.SetValue(at(0, 0), cell.NewNumber(1)); err != nil {
		b.Fatal(err)
	}
	for r := uint32(1); r < 100000; r++ {
		f := fmt.Sprintf("=A%d+1", r)
		if err := wb.SetFormula(at(r, 0), f); err != nil {
			b.Fatal(err)
		}
	}
	if _, err := wb.Calculate(); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Dirty the head of the chain so every iteration evaluates the full
		// 100k-cell dirty closure.
		if err := wb.SetValue(at(0, 0), cell.NewNumber(float64(i%100+1))); err != nil {
			b.Fatal(err)
		}
		if _, err := wb.Calculate(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFanOut_100k(b *testing.B) {
	wb := New()
	if err := wb.SetValue(at(0, 0), cell.NewNumber(2)); err != nil {
		b.Fatal(err)
	}
	for r := uint32(0); r < 100000; r++ {
		if err := wb.SetFormula(at(r, 1), "=A$1*ROW()"); err != nil {
			b.Fatal(err)
		}
	}
	if _, err := wb.Calculate(); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := wb.SetValue(at(0, 0), cell.NewNumber(float64(i%100+2))); err != nil {
			b.Fatal(err)
		}
		if _, err := wb.Calculate(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkColumnarSum_1M(b *testing.B) {
	wb := New()
	for r := uint32(0); r < 1000000; r++ {
		if err := wb.SetValue(at(r, 0), cell.NewNumber(1)); err != nil {
			b.Fatal(err)
		}
	}
	if err := wb.SetFormula(at(0, 1), "=SUM(A1:A1000000)"); err != nil {
		b.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := wb.SetValue(at(0, 0), cell.NewNumber(float64(i%100+1))); err != nil {
			b.Fatal(err)
		}
		if _, err := wb.Calculate(); err != nil {
			b.Fatal(err)
		}
	}
}
