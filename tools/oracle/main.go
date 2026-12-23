// Command oracle drives the Microsoft Excel (desktop VM) golden-corpus
// generator described in docs/TEST-ORACLE.md.
//
//	oracle emit <manifest.json>             Build the manifest for oracle.ps1.
//	oracle merge <manifest.json> <out.json> Merge Excel results into fixtures.
//	oracle export <dir>                     Write round-tripped corpus workbooks.
//	oracle reopen-check <results.json>      Verify Excel reopen results are clean.
//
// The PowerShell scripts run inside the Windows VM via WinApps/FreeRDP
// RemoteApp and write the results files; merge rewrites formula/testdata
// fixtures with the Excel-computed expectations.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/xlsx"
)

type goldenFixture struct {
	Meta   map[string]any  `json:"meta"`
	Layout json.RawMessage `json:"layout,omitempty"`
	Cases  []goldenCase    `json:"cases"`
}

type goldenCase struct {
	ID        string   `json:"id"`
	Formula   string   `json:"formula"`
	Kind      string   `json:"kind"`
	Number    *float64 `json:"number,omitempty"`
	Text      *string  `json:"text,omitempty"`
	Bool      *bool    `json:"bool,omitempty"`
	Error     *string  `json:"error,omitempty"`
	Tolerance *float64 `json:"tolerance,omitempty"`
}

type layoutEntry struct {
	Coord  string  `json:"coord"`
	Kind   string  `json:"kind"`
	Text   string  `json:"text,omitempty"`
	Number float64 `json:"number,omitempty"`
	Bool   bool    `json:"bool,omitempty"`
}

type manifest struct {
	Fixtures []manifestFixture `json:"fixtures"`
}

type manifestFixture struct {
	File   string         `json:"file"`
	Layout []layoutEntry  `json:"layout"`
	Cases  []manifestCase `json:"cases"`
}

type manifestCase struct {
	ID      string `json:"id"`
	Formula string `json:"formula"`
}

type resultsFile struct {
	Oracle   oracleInfo       `json:"oracle"`
	Fixtures []fixtureResults `json:"fixtures"`
	Error    string           `json:"error,omitempty"`
}

type oracleInfo struct {
	Source       string `json:"source"`
	ExcelVersion string `json:"excelVersion"`
	ExcelBuild   string `json:"excelBuild"`
	Culture      string `json:"culture"`
	Generated    string `json:"generated"`
}

type fixtureResults struct {
	File    string       `json:"file"`
	Results []caseResult `json:"results"`
}

type caseResult struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Number  *float64 `json:"number,omitempty"`
	Text    *string  `json:"text,omitempty"`
	Bool    *bool    `json:"bool,omitempty"`
	Error   *string  `json:"error,omitempty"`
	Formula string   `json:"excelFormula,omitempty"`
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: oracle emit <manifest.json> | oracle merge <manifest.json> <results.json> | oracle export <dir> | oracle reopen-check <results.json>")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "emit":
		err = emit(os.Args[2])
	case "merge":
		if len(os.Args) < 4 {
			fmt.Fprintln(os.Stderr, "usage: oracle merge <manifest.json> <results.json>")
			os.Exit(2)
		}
		err = merge(os.Args[2], os.Args[3])
	case "export":
		err = exportRoundTrip(os.Args[2])
	case "reopen-check":
		err = reopenCheck(os.Args[2])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "oracle:", err)
		os.Exit(1)
	}
}

func fixturePaths() ([]string, error) {
	paths, err := filepath.Glob(filepath.Join("formula", "testdata", "*_golden.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return nil, fmt.Errorf("no fixtures under formula/testdata")
	}
	return paths, nil
}

func emit(outPath string) error {
	paths, err := fixturePaths()
	if err != nil {
		return err
	}
	m := manifest{}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var g goldenFixture
		if err := json.Unmarshal(data, &g); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		var layout []layoutEntry
		if len(g.Layout) > 0 {
			if err := json.Unmarshal(g.Layout, &layout); err != nil {
				return fmt.Errorf("%s layout: %w", p, err)
			}
		}
		mf := manifestFixture{File: filepath.Base(p), Layout: layout}
		for _, c := range g.Cases {
			mf.Cases = append(mf.Cases, manifestCase{ID: c.ID, Formula: c.Formula})
		}
		m.Fixtures = append(m.Fixtures, mf)
	}
	data, err := marshal(m)
	if err != nil {
		return err
	}
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return err
	}
	total := 0
	for _, f := range m.Fixtures {
		total += len(f.Cases)
	}
	fmt.Printf("manifest: %d fixtures, %d cases -> %s\n", len(m.Fixtures), total, outPath)
	return nil
}

func merge(manifestPath, resultsPath string) error {
	var res resultsFile
	data, err := os.ReadFile(resultsPath)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return fmt.Errorf("parse results: %w", err)
	}
	if res.Error != "" {
		return fmt.Errorf("oracle script failed: %s", res.Error)
	}
	if res.Oracle.ExcelVersion == "" {
		return fmt.Errorf("results missing excelVersion")
	}
	byFile := make(map[string]fixtureResults, len(res.Fixtures))
	var order []string
	for _, f := range res.Fixtures {
		byFile[f.File] = f
		order = append(order, f.File)
	}
	if len(order) == 0 {
		return fmt.Errorf("results contain no fixtures")
	}

	changedTotal := 0
	for _, name := range order {
		path := filepath.Join("formula", "testdata", name)
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var g goldenFixture
		if err := json.Unmarshal(raw, &g); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		results := make(map[string]caseResult, len(byFile[name].Results))
		for _, r := range byFile[name].Results {
			results[r.ID] = r
		}
		changed := 0
		missing := 0
		errCount := 0
		for i := range g.Cases {
			c := &g.Cases[i]
			r, ok := results[c.ID]
			if !ok {
				missing++
				fmt.Printf("  %s/%s: MISSING result\n", name, c.ID)
				continue
			}
			if r.Kind == "error" && r.Error != nil && strings.HasPrefix(*r.Error, "SETFAIL") {
				errCount++
				fmt.Printf("  %s/%s: %s\n", name, c.ID, *r.Error)
			}
			oldKind := c.Kind
			oldVal := caseValue(c)
			c.Number, c.Text, c.Bool, c.Error = nil, nil, nil, nil
			c.Kind = r.Kind
			switch r.Kind {
			case "number":
				c.Number = r.Number
			case "text":
				c.Text = r.Text
			case "bool":
				c.Bool = r.Bool
			case "error":
				c.Error = r.Error
			default:
				return fmt.Errorf("%s/%s: bad result kind %q", name, c.ID, r.Kind)
			}
			newVal := caseValue(c)
			if !sameExpectation(oldKind, oldVal, c.Kind, newVal) {
				changed++
				fmt.Printf("  %s/%s: %s %s -> %s %s\n", name, c.ID, oldKind, oldVal, c.Kind, newVal)
			}
		}
		changedTotal += changed
		if g.Meta == nil {
			g.Meta = map[string]any{}
		}
		delete(g.Meta, "argumentSeparator")
		delete(g.Meta, "excluded")
		g.Meta["source"] = "desktop-vm"
		g.Meta["role"] = "ground truth (Microsoft Excel desktop via Windows VM, ADR-0007)"
		g.Meta["generated"] = res.Oracle.Generated
		g.Meta["locale"] = res.Oracle.Culture
		g.Meta["dateSystem"] = "1900"
		g.Meta["excelVersion"] = res.Oracle.ExcelVersion + " (build " + res.Oracle.ExcelBuild + ")"
		out, err := marshal(g)
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, out, 0o644); err != nil {
			return err
		}
		fmt.Printf("%s: %d cases, %d changed, %d set-failed, %d missing\n", name, len(g.Cases), changed, errCount, missing)
	}
	fmt.Printf("total changed expectations: %d\n", changedTotal)
	return nil
}

func caseValue(c *goldenCase) string {
	switch c.Kind {
	case "number":
		if c.Number == nil {
			return "<nil>"
		}
		return strconv.FormatFloat(*c.Number, 'g', 17, 64)
	case "text":
		if c.Text == nil {
			return "<nil>"
		}
		return strconv.Quote(*c.Text)
	case "bool":
		if c.Bool == nil {
			return "<nil>"
		}
		return strconv.FormatBool(*c.Bool)
	case "error":
		if c.Error == nil {
			return "<nil>"
		}
		return *c.Error
	default:
		return ""
	}
}

func sameExpectation(kindA, valA, kindB, valB string) bool {
	return kindA == kindB && valA == valB
}

func exportRoundTrip(outDir string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	var paths []string
	for _, pattern := range []string{
		filepath.Join("xlsx", "testdata", "corpus", "*.xlsx"),
		filepath.Join("xlsx", "testdata", "corpus_real", "*.xlsx"),
	} {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return err
		}
		paths = append(paths, matches...)
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return fmt.Errorf("no corpus workbooks found")
	}
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		name := filepath.Base(p)
		if seen[name] {
			return fmt.Errorf("duplicate corpus basename %q", name)
		}
		seen[name] = true
		wb, err := xlsx.Open(p)
		if err != nil {
			return fmt.Errorf("%s: open: %w", p, err)
		}
		if _, err := wb.Calculate(); err != nil {
			return fmt.Errorf("%s: calculate: %w", p, err)
		}
		data, err := xlsx.Marshal(wb)
		if err != nil {
			return fmt.Errorf("%s: marshal: %w", p, err)
		}
		if err := os.WriteFile(filepath.Join(outDir, name), data, 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("exported %d round-tripped workbooks -> %s\n", len(paths), outDir)
	return nil
}

type reopenReport struct {
	Oracle struct {
		ExcelVersion string `json:"excelVersion"`
		ExcelBuild   string `json:"excelBuild"`
	} `json:"oracle"`
	Error   string `json:"error"`
	Results []struct {
		File       string `json:"file"`
		OK         bool   `json:"ok"`
		Worksheets int    `json:"worksheets"`
		Charts     int    `json:"charts"`
		Error      string `json:"error"`
	} `json:"results"`
}

func reopenCheck(resultsPath string) error {
	data, err := os.ReadFile(resultsPath)
	if err != nil {
		return err
	}
	var rep reopenReport
	if err := json.Unmarshal(data, &rep); err != nil {
		return fmt.Errorf("parse reopen results: %w", err)
	}
	if rep.Error != "" {
		return fmt.Errorf("reopen script failed: %s", rep.Error)
	}
	if len(rep.Results) == 0 {
		return fmt.Errorf("reopen results are empty")
	}
	failures := 0
	for _, r := range rep.Results {
		if !r.OK {
			failures++
			fmt.Printf("FAIL %s: %s\n", r.File, r.Error)
			continue
		}
		fmt.Printf("ok   %s (worksheets=%d charts=%d)\n", r.File, r.Worksheets, r.Charts)
	}
	fmt.Printf("Excel %s (build %s): %d/%d workbooks reopened cleanly\n",
		rep.Oracle.ExcelVersion, rep.Oracle.ExcelBuild, len(rep.Results)-failures, len(rep.Results))
	if failures > 0 {
		return fmt.Errorf("%d workbooks failed to reopen in Excel", failures)
	}
	return nil
}

func marshal(v any) ([]byte, error) {
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return []byte(sb.String()), nil
}
