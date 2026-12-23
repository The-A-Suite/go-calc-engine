// Command benchsignoff runs the calc-go-engine benchmark suite with a fixed
// GOMAXPROCS, multiple trials, and hardware/environment context, then checks
// the §12.2 and Production Readiness benchmark targets.
//
// Usage (from the repository root):
//
//	go run ./tools/benchsignoff
//	go run ./tools/benchsignoff -count 5 -benchtime 1s -gomaxprocs 6
//	go run ./tools/benchsignoff -bench 'BenchmarkLinearChain_100k' -json
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

type metricTarget struct {
	Metric string  `json:"metric"`
	Limit  float64 `json:"limit"`
	Label  string  `json:"label"`
}

var targetSpecs = map[string][]metricTarget{
	"BenchmarkLinearChain_100k":      {{Metric: "ns/op", Limit: 25_000_000, Label: "< 25 ms"}},
	"BenchmarkFanOut_100k":           {{Metric: "ns/op", Limit: 20_000_000, Label: "< 20 ms"}},
	"BenchmarkColumnarSum_1M":        {{Metric: "ns/op", Limit: 5_000_000, Label: "< 5 ms"}},
	"BenchmarkVLookupTable_50k":      {{Metric: "ns/op", Limit: 25_000_000, Label: "< 25 ms"}},
	"BenchmarkDynamicArraySpill_10k": {{Metric: "ns/op", Limit: 15_000_000, Label: "< 15 ms"}},
	"BenchmarkMemory_1M": {
		{Metric: "live-MB/1M", Limit: 45, Label: "<= 45 MB"},
		{Metric: "gc-pause-ms", Limit: 1, Label: "< 1 ms"},
	},
	"BenchmarkCancellationLatency":     {{Metric: "cancel-ns/op", Limit: 500_000, Label: "< 500 µs"}},
	"BenchmarkUndoRedoStackTruncation": {{Metric: "heap-growth-bytes", Limit: 2 << 20, Label: "<= 2 MiB"}},
	"BenchmarkInternerGrowth":          {{Metric: "interned-bytes", Limit: 128 << 10, Label: "<= 128 KiB"}},
}

type metricStats struct {
	Metric string    `json:"metric"`
	Min    float64   `json:"min"`
	Median float64   `json:"median"`
	Mean   float64   `json:"mean"`
	Max    float64   `json:"max"`
	Trials []float64 `json:"trials"`
}

type targetCheck struct {
	Metric string  `json:"metric"`
	Limit  float64 `json:"limit"`
	Label  string  `json:"label"`
	Worst  float64 `json:"worst"`
	Pass   bool    `json:"pass"`
}

type benchmarkResult struct {
	Name    string                 `json:"name"`
	Metrics map[string]metricStats `json:"metrics"`
	Checks  []targetCheck          `json:"checks,omitempty"`
	Pass    bool                   `json:"pass"`
}

type systemInfo struct {
	GoVersion     string `json:"goVersion"`
	GOOS          string `json:"goos"`
	GOARCH        string `json:"goarch"`
	NumCPU        int    `json:"numCPU"`
	GOMAXPROCS    int    `json:"gomaxprocs"`
	CPUModel      string `json:"cpuModel,omitempty"`
	MemTotalKB    string `json:"memTotalKB,omitempty"`
	Governor      string `json:"governor,omitempty"`
	CPUTempMilliC string `json:"cpuTempMilliC,omitempty"`
}

type report struct {
	System       systemInfo        `json:"system"`
	Command      string            `json:"command"`
	ExitCode     int               `json:"exitCode"`
	Stderr       string            `json:"stderr,omitempty"`
	Benchmarks   []benchmarkResult `json:"benchmarks"`
	TargetChecks int               `json:"targetChecks"`
	FailedChecks int               `json:"failedChecks"`
	Pass         bool              `json:"pass"`
}

var benchLineRE = regexp.MustCompile(`^(Benchmark\S+)\s+(\d+)\s+(.*)$`)
var gomaxSuffixRE = regexp.MustCompile(`-\d+$`)

// parseBenchmarkOutput parses `go test -bench` lines into per-benchmark metric
// values. Non-benchmark lines are ignored.
func parseBenchmarkOutput(output string) map[string]map[string][]float64 {
	out := make(map[string]map[string][]float64)
	sc := bufio.NewScanner(strings.NewReader(output))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		m := benchLineRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name := gomaxSuffixRE.ReplaceAllString(m[1], "")
		fields := strings.Fields(m[3])
		if out[name] == nil {
			out[name] = make(map[string][]float64)
		}
		for i := 0; i+1 < len(fields); i += 2 {
			val, err := strconv.ParseFloat(fields[i], 64)
			if err != nil {
				continue
			}
			unit := fields[i+1]
			out[name][unit] = append(out[name][unit], val)
		}
	}
	return out
}

func summarizeValues(values []float64) metricStats {
	s := metricStats{Trials: append([]float64(nil), values...)}
	if len(values) == 0 {
		return s
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	s.Min = sorted[0]
	s.Max = sorted[len(sorted)-1]
	if n := len(sorted); n%2 == 1 {
		s.Median = sorted[n/2]
	} else {
		s.Median = (sorted[n/2-1] + sorted[n/2]) / 2
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	s.Mean = sum / float64(len(values))
	return s
}

func buildResults(raw map[string]map[string][]float64, names []string) []benchmarkResult {
	if len(names) == 0 {
		for name := range raw {
			names = append(names, name)
		}
		sort.Strings(names)
	}
	results := make([]benchmarkResult, 0, len(names))
	for _, name := range names {
		metrics := raw[name]
		if len(metrics) == 0 {
			// A benchmark requested by the target set may not have run if a
			// package failed before reaching it; keep it visible as failed.
			if specs, want := targetSpecs[name]; want {
				checks := make([]targetCheck, len(specs))
				for i, target := range specs {
					checks[i] = targetCheck{
						Metric: target.Metric, Limit: target.Limit,
						Label: target.Label + " (not run)", Pass: false,
					}
				}
				results = append(results, benchmarkResult{Name: name, Checks: checks, Pass: false})
			}
			continue
		}
		br := benchmarkResult{Name: name, Metrics: make(map[string]metricStats, len(metrics)), Pass: true}
		for unit, vals := range metrics {
			br.Metrics[unit] = summarizeValues(vals)
		}
		for _, target := range targetSpecs[name] {
			ms, ok := br.Metrics[target.Metric]
			if !ok {
				br.Checks = append(br.Checks, targetCheck{
					Metric: target.Metric, Limit: target.Limit, Label: target.Label, Pass: false,
				})
				br.Pass = false
				continue
			}
			// Require every trial to meet the target; report the worst value.
			pass := !math.IsNaN(ms.Max) && ms.Max <= target.Limit
			br.Checks = append(br.Checks, targetCheck{
				Metric: target.Metric, Limit: target.Limit, Label: target.Label,
				Worst: ms.Max, Pass: pass,
			})
			if !pass {
				br.Pass = false
			}
		}
		results = append(results, br)
	}
	sort.Slice(results, func(i, j int) bool { return results[i].Name < results[j].Name })
	return results
}

func readFirstLine(path, prefix string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if prefix == "" || strings.HasPrefix(trimmed, prefix) {
			if prefix != "" {
				trimmed = strings.TrimPrefix(trimmed, prefix)
				trimmed = strings.TrimSpace(trimmed)
				trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, ":"))
			}
			return trimmed
		}
	}
	return ""
}

func collectSystemInfo(gomaxprocs int) systemInfo {
	info := systemInfo{
		GoVersion:     runtime.Version(),
		GOOS:          runtime.GOOS,
		GOARCH:        runtime.GOARCH,
		NumCPU:        runtime.NumCPU(),
		GOMAXPROCS:    gomaxprocs,
		CPUModel:      readFirstLine("/proc/cpuinfo", "model name"),
		MemTotalKB:    readFirstLine("/proc/meminfo", "MemTotal:"),
		Governor:      readFirstLine("/sys/devices/system/cpu/cpu0/cpufreq/scaling_governor", ""),
		CPUTempMilliC: readFirstLine("/sys/class/thermal/thermal_zone0/temp", ""),
	}
	return info
}

func formatMetric(metric string, value float64) string {
	switch metric {
	case "ns/op":
		if value >= 1e6 {
			return fmt.Sprintf("%.2f ms", value/1e6)
		}
		if value >= 1e3 {
			return fmt.Sprintf("%.1f µs", value/1e3)
		}
		return fmt.Sprintf("%.1f ns", value)
	case "cancel-ns/op":
		return fmt.Sprintf("%.1f µs", value/1e3)
	default:
		return strconv.FormatFloat(value, 'g', -1, 64)
	}
}

func renderText(rep report) string {
	var b strings.Builder
	fmt.Fprintln(&b, "calc-go-engine benchmark sign-off")
	s := rep.System
	fmt.Fprintf(&b, "Go: %s %s/%s | NumCPU=%d | GOMAXPROCS=%d\n", s.GoVersion, s.GOOS, s.GOARCH, s.NumCPU, s.GOMAXPROCS)
	if s.CPUModel != "" {
		fmt.Fprintf(&b, "CPU: %s\n", s.CPUModel)
	}
	if s.MemTotalKB != "" {
		fmt.Fprintf(&b, "Memory: %s | Governor: %s | Temp: %s\n", s.MemTotalKB, s.Governor, s.CPUTempMilliC)
	}
	fmt.Fprintf(&b, "Command: %s\n", rep.Command)
	if rep.Stderr != "" {
		fmt.Fprintf(&b, "Stderr:\n%s\n", strings.TrimRight(rep.Stderr, "\n"))
	}
	fmt.Fprintln(&b)
	for _, br := range rep.Benchmarks {
		state := "OK"
		if !br.Pass {
			state = "FAIL"
		}
		fmt.Fprintf(&b, "%-36s %s\n", br.Name, state)
		metricNames := make([]string, 0, len(br.Metrics))
		for m := range br.Metrics {
			metricNames = append(metricNames, m)
		}
		sort.Strings(metricNames)
		for _, m := range metricNames {
			ms := br.Metrics[m]
			fmt.Fprintf(&b, "  %-20s min=%s median=%s max=%s (trials=%d)\n",
				m, formatMetric(m, ms.Min), formatMetric(m, ms.Median), formatMetric(m, ms.Max), len(ms.Trials))
		}
		for _, chk := range br.Checks {
			status := "PASS"
			if !chk.Pass {
				status = "FAIL"
			}
			worst := chk.Worst
			if chk.Metric == "ns/op" || chk.Metric == "cancel-ns/op" {
				fmt.Fprintf(&b, "  check %-16s worst=%s limit=%s %s\n", chk.Metric, formatMetric(chk.Metric, worst), chk.Label, status)
			} else {
				fmt.Fprintf(&b, "  check %-16s worst=%s limit=%s %s\n", chk.Metric, strconv.FormatFloat(worst, 'g', -1, 64), chk.Label, status)
			}
		}
	}
	fmt.Fprintf(&b, "\nResult: %d target checks, %d failed — %s\n", rep.TargetChecks, rep.FailedChecks, map[bool]string{true: "PASS", false: "FAIL"}[rep.Pass])
	return b.String()
}

func main() {
	gomaxprocs := flag.Int("gomaxprocs", 6, "GOMAXPROCS value for benchmark runs")
	count := flag.Int("count", 5, "number of benchmark trials")
	benchtime := flag.String("benchtime", "1s", "benchtime passed to go test -bench")
	bench := flag.String("bench", ".", "benchmark regexp passed to go test -bench")
	jsonOut := flag.Bool("json", false, "emit JSON report")
	outPath := flag.String("out", "", "optional path to write the text report")
	flag.Parse()

	args := []string{
		"test",
		"-p", "1",
		"-run", "^$",
		"-bench", *bench,
		"-benchmem",
		"-benchtime", *benchtime,
		"-count", strconv.Itoa(*count),
		"./cell", "./engine", "./formula", "./storage",
	}
	cmd := exec.Command("go", args...)
	env := os.Environ()
	replaced := false
	for i, e := range env {
		if strings.HasPrefix(e, "GOMAXPROCS=") {
			env[i] = fmt.Sprintf("GOMAXPROCS=%d", *gomaxprocs)
			replaced = true
		}
	}
	if !replaced {
		env = append(env, fmt.Sprintf("GOMAXPROCS=%d", *gomaxprocs))
	}
	cmd.Env = env
	output, err := cmd.CombinedOutput()
	exitCode := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		} else {
			exitCode = 1
		}
	}

	raw := parseBenchmarkOutput(string(output))
	names := make([]string, 0, len(raw)+len(targetSpecs))
	for name := range raw {
		names = append(names, name)
	}
	// In the default full-suite mode, a missing target benchmark is a failure.
	// When the user narrows -bench, report only what actually ran.
	if *bench == "." {
		for name := range targetSpecs {
			if _, ok := raw[name]; !ok {
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)
	results := buildResults(raw, names)
	targetChecks, failed := 0, 0
	for _, br := range results {
		for _, chk := range br.Checks {
			targetChecks++
			if !chk.Pass {
				failed++
			}
		}
	}
	stderr := ""
	if exitCode != 0 {
		// Keep go test failure details visible when a benchmark's own target
		// assertion failed.
		for _, line := range strings.Split(string(output), "\n") {
			if strings.Contains(line, "FAIL") || strings.Contains(line, "exceeds") ||
				strings.Contains(line, "want") || strings.Contains(line, "panic") {
				stderr += line + "\n"
			}
		}
		if strings.TrimSpace(stderr) == "" {
			stderr = string(bytes.TrimSpace(output))
		}
	}
	rep := report{
		System:       collectSystemInfo(*gomaxprocs),
		Command:      "GOMAXPROCS=" + strconv.Itoa(*gomaxprocs) + " go " + strings.Join(args, " "),
		ExitCode:     exitCode,
		Stderr:       stderr,
		Benchmarks:   results,
		TargetChecks: targetChecks,
		FailedChecks: failed,
		Pass:         exitCode == 0 && failed == 0 && len(results) > 0,
	}
	text := renderText(rep)
	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
	} else {
		fmt.Print(text)
	}
	if *outPath != "" {
		if err := os.WriteFile(*outPath, []byte(text), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "benchsignoff: write %s: %v\n", *outPath, err)
			os.Exit(1)
		}
	}
	if !rep.Pass {
		os.Exit(1)
	}
}
