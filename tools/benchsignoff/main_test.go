package main

import (
	"math"
	"testing"
)

func TestParseAndSummarizeBenchmarkOutput(t *testing.T) {
	output := `goos: linux
goarch: amd64
pkg: github.com/The-A-Suite/go-calc-engine/engine
cpu: AMD Ryzen 7 7730U
BenchmarkLinearChain_100k-8   3   20500000 ns/op   123 B/op   4 allocs/op
BenchmarkLinearChain_100k-8   3   19800000 ns/op   123 B/op   4 allocs/op
BenchmarkMemory_1M-8          1   123456 ns/op   18.03 live-MB/1M   0.02 gc-pause-ms
PASS
ok  	github.com/The-A-Suite/go-calc-engine/engine	1.2s
`
	raw := parseBenchmarkOutput(output)
	if got := raw["BenchmarkLinearChain_100k"]["ns/op"]; len(got) != 2 || got[0] != 20500000 || got[1] != 19800000 {
		t.Fatalf("ns/op trials = %v", got)
	}
	if got := raw["BenchmarkLinearChain_100k"]["B/op"]; len(got) != 2 || got[0] != 123 {
		t.Fatalf("B/op trials = %v", got)
	}
	if got := raw["BenchmarkMemory_1M"]["live-MB/1M"]; len(got) != 1 || got[0] != 18.03 {
		t.Fatalf("live-MB trials = %v", got)
	}

	results := buildResults(raw, []string{"BenchmarkLinearChain_100k", "BenchmarkMemory_1M"})
	byName := map[string]benchmarkResult{}
	for _, r := range results {
		byName[r.Name] = r
	}
	linear := byName["BenchmarkLinearChain_100k"]
	if !linear.Pass {
		t.Fatalf("LinearChain failed: %+v", linear)
	}
	ms := linear.Metrics["ns/op"]
	if ms.Min != 19800000 || ms.Max != 20500000 || ms.Mean != 20150000 || ms.Median != 20150000 {
		t.Errorf("stats = %+v", ms)
	}
	mem := byName["BenchmarkMemory_1M"]
	if !mem.Pass {
		t.Fatalf("Memory_1M failed: %+v", mem)
	}
}

func TestBuildResultsDetectsTargetFailures(t *testing.T) {
	raw := map[string]map[string][]float64{
		"BenchmarkLinearChain_100k": {"ns/op": {30_000_000}},
		"BenchmarkMemory_1M":        {"live-MB/1M": {50}, "gc-pause-ms": {2}},
	}
	results := buildResults(raw, []string{"BenchmarkLinearChain_100k", "BenchmarkMemory_1M"})
	for _, r := range results {
		if r.Pass {
			t.Errorf("%s unexpectedly passed: %+v", r.Name, r)
		}
	}
	// Missing requested target benchmark should also fail.
	missing := buildResults(map[string]map[string][]float64{}, []string{"BenchmarkFanOut_100k"})
	if len(missing) != 1 || missing[0].Pass {
		t.Fatalf("missing benchmark result = %+v", missing)
	}
}

func TestSummarizeValuesMedian(t *testing.T) {
	got := summarizeValues([]float64{4, 1, 3, 2})
	if got.Min != 1 || got.Max != 4 || !math.IsNaN(got.Mean) && got.Mean != 2.5 {
		t.Errorf("summarize = %+v", got)
	}
	if got.Median != 2.5 {
		t.Errorf("median = %v, want 2.5", got.Median)
	}
}
