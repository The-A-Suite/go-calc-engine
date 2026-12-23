package formula

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

// goldenFixture follows the TEST-ORACLE fixture shape
// ({id, inputs, expected, meta}) documented in docs/TEST-ORACLE.md. Fixtures
// are consumed on every platform; only the generator (desktop Microsoft Excel
// in the Windows VM via tools/oracle) needs the oracle application.
type goldenFixture struct {
	Meta   map[string]any `json:"meta"`
	Layout []goldenLayout `json:"layout"`
	Cases  []goldenCase   `json:"cases"`
}

type goldenLayout struct {
	Coord  string  `json:"coord"`
	Kind   string  `json:"kind"`
	Text   string  `json:"text"`
	Number float64 `json:"number"`
	Bool   bool    `json:"bool"`
}

type goldenCase struct {
	ID        string  `json:"id"`
	Formula   string  `json:"formula"`
	Kind      string  `json:"kind"`
	Number    float64 `json:"number"`
	Text      string  `json:"text"`
	Bool      bool    `json:"bool"`
	Error     string  `json:"error"`
	Tolerance float64 `json:"tolerance"`
}

// TestGoldenCorpusSize enforces the Prod-ready 500+ golden-case gate.
func TestGoldenCorpusSize(t *testing.T) {
	files, err := filepath.Glob("testdata/*_golden.json")
	if err != nil {
		t.Fatalf("glob fixtures: %v", err)
	}
	total := 0
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read fixture %s: %v", path, err)
		}
		var g goldenFixture
		if err := json.Unmarshal(data, &g); err != nil {
			t.Fatalf("parse fixture %s: %v", path, err)
		}
		total += len(g.Cases)
	}
	if total < 500 {
		t.Fatalf("golden fixture cases = %d, want >= 500", total)
	}
}

// TestEveryBuiltinHasTestCoverage verifies that every registered built-in
// appears as a call in at least one Go test string literal or golden fixture
// formula, so registry additions cannot land without test coverage.
func TestEveryBuiltinHasTestCoverage(t *testing.T) {
	root, err := testModuleRoot()
	if err != nil {
		t.Fatal(err)
	}
	var corpus strings.Builder
	goldenFiles, err := filepath.Glob(filepath.Join(root, "formula", "testdata", "*_golden.json"))
	if err != nil {
		t.Fatalf("glob golden fixtures: %v", err)
	}
	for _, path := range goldenFiles {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read golden fixture %s: %v", path, err)
		}
		var g goldenFixture
		if err := json.Unmarshal(data, &g); err != nil {
			t.Fatalf("parse golden fixture %s: %v", path, err)
		}
		for _, c := range g.Cases {
			corpus.WriteString(c.Formula)
			corpus.WriteByte('\n')
		}
	}
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "graphify-out" || name == "vendor" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			if v, err := strconv.Unquote(lit.Value); err == nil {
				corpus.WriteString(v)
				corpus.WriteByte('\n')
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("scan test files: %v", err)
	}
	text := corpus.String()
	missing := make([]string, 0)
	for _, b := range funcTable {
		pattern := `(?i)(?:^|[^A-Za-z0-9_])` + regexp.QuoteMeta(b.Name) + `\s*\(`
		if !regexp.MustCompile(pattern).MatchString(text) {
			missing = append(missing, b.Name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf("%d registered built-in function(s) have no test call coverage: %s",
			len(missing), strings.Join(missing, ", "))
	}
}

func testModuleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}
		dir = parent
	}
}

// TestGoldenFixtures runs every testdata/*_golden.json fixture. New function
// families add a fixture file; no runner changes are needed.
func TestGoldenFixtures(t *testing.T) {
	files, err := filepath.Glob("testdata/*_golden.json")
	if err != nil {
		t.Fatalf("glob fixtures: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no golden fixtures found")
	}
	for _, path := range files {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			runGoldenFixture(t, path)
		})
	}
}

func runGoldenFixture(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden fixture: %v", err)
	}
	var g goldenFixture
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatalf("parse golden fixture: %v", err)
	}
	if g.Meta["source"] == nil {
		t.Fatal("golden fixture missing meta.source")
	}
	sys := cell.Date1900
	if v, _ := g.Meta["dateSystem"].(string); v == "1904" {
		sys = cell.Date1904
	}

	in := intern.New()
	src := mapSource{}
	for _, l := range g.Layout {
		coord, ok := cell.ParseA1(l.Coord, 0)
		if !ok {
			t.Fatalf("bad layout coord %q", l.Coord)
		}
		switch l.Kind {
		case "text":
			src[coord] = cell.NewString(in.Intern(l.Text))
		case "number":
			src[coord] = cell.NewNumber(l.Number)
		case "bool":
			src[coord] = cell.NewBool(l.Bool)
		default:
			t.Fatalf("bad layout kind %q", l.Kind)
		}
	}

	for _, c := range g.Cases {
		node, err := Parse(c.Formula, 0)
		if err != nil {
			t.Errorf("%s: Parse(%q): %v", c.ID, c.Formula, err)
			continue
		}
		prog, err := Compile(node)
		if err != nil {
			t.Errorf("%s: Compile(%q): %v", c.ID, c.Formula, err)
			continue
		}
		vm := NewVM(in, src)
		vm.SetDateSystem(sys)
		v, err := vm.Run(prog)
		if err != nil {
			t.Errorf("%s: Run(%q): %v", c.ID, c.Formula, err)
			continue
		}

		switch c.Kind {
		case "number":
			if v.Type != cell.TypeNumber {
				t.Errorf("%s: %q = %s, want number %v", c.ID, c.Formula, v.Type, c.Number)
				continue
			}
			tol := c.Tolerance
			if tol == 0 {
				tol = 1e-12
			}
			if math.Abs(v.Num-c.Number) > tol*math.Max(1, math.Abs(c.Number)) {
				t.Errorf("%s: %q = %v, want %v (tol %g)", c.ID, c.Formula, v.Num, c.Number, tol)
			}
		case "text":
			if v.Type != cell.TypeString || in.Get(v.Handle) != c.Text {
				t.Errorf("%s: %q = %+v (%q), want %q", c.ID, c.Formula, v, in.Get(v.Handle), c.Text)
			}
		case "bool":
			if v.Type != cell.TypeBool || v.Bool != c.Bool {
				t.Errorf("%s: %q = %+v, want bool %v", c.ID, c.Formula, v, c.Bool)
			}
		case "error":
			if v.Type != cell.TypeError || v.Err.Literal() != c.Error {
				t.Errorf("%s: %q = %+v, want error %s", c.ID, c.Formula, v, c.Error)
			}
		default:
			t.Errorf("%s: bad case kind %q", c.ID, c.Kind)
		}
	}
}
