package xlsx

import (
	"bytes"
	"fmt"
	"math/bits"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

func corpusFiles(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", "corpus", "*.xlsx"))
	if err != nil {
		t.Fatalf("glob corpus: %v", err)
	}
	sort.Strings(paths)
	if len(paths) < 10 {
		t.Fatalf("expected at least 10 corpus workbooks, found %d", len(paths))
	}
	return paths
}

func corpusValueDiff(a, b *engine.Snapshot, va, vb cell.CellValue) string {
	if va.Type != vb.Type {
		return fmt.Sprintf("type %d vs %d", va.Type, vb.Type)
	}
	switch va.Type {
	case cell.TypeEmpty:
		return ""
	case cell.TypeNumber:
		if va.Num != vb.Num {
			return fmt.Sprintf("number %v vs %v", va.Num, vb.Num)
		}
	case cell.TypeBool:
		if va.Bool != vb.Bool {
			return fmt.Sprintf("bool %v vs %v", va.Bool, vb.Bool)
		}
	case cell.TypeError:
		if va.Err != vb.Err {
			return fmt.Sprintf("error %v vs %v", va.Err, vb.Err)
		}
	case cell.TypeString:
		sa, sb := a.In.Get(va.Handle), b.In.Get(vb.Handle)
		if sa != sb {
			return fmt.Sprintf("string %q vs %q", sa, sb)
		}
	default:
		if va.Handle != vb.Handle {
			return fmt.Sprintf("handle %d vs %d", va.Handle, vb.Handle)
		}
	}
	return ""
}

func corpusTileDiff(from, to *engine.Snapshot) string {
	for key, tile := range from.Tiles {
		baseR := key.TileRow() * storage.TileSize
		baseC := key.TileCol() * storage.TileSize
		for w := 0; w < len(tile.PopulatedMask); w++ {
			mask := tile.PopulatedMask[w]
			for mask != 0 {
				bit := bits.TrailingZeros64(mask)
				mask &^= 1 << uint(bit)
				idx := w*64 + bit
				coord := cell.MakeCoord(
					key.Sheet(),
					baseR+uint32(idx/storage.TileSize),
					baseC+uint32(idx%storage.TileSize),
				)
				if diff := corpusValueDiff(from, to, tile.Cells[idx], to.CellAt(coord)); diff != "" {
					return fmt.Sprintf("coord %v: %s", coord, diff)
				}
			}
		}
	}
	return ""
}

func corpusSnapshotDiff(a, b *engine.Snapshot) string {
	if a.Date1904 != b.Date1904 || a.Iterative != b.Iterative ||
		a.IterateCount != b.IterateCount || a.IterateDelta != b.IterateDelta ||
		a.PrecisionAsDisplayed != b.PrecisionAsDisplayed || a.StructureProtected != b.StructureProtected {
		return "workbook settings differ"
	}
	if !reflect.DeepEqual(a.Sheets, b.Sheets) {
		return fmt.Sprintf("sheets %+v vs %+v", a.Sheets, b.Sheets)
	}
	if !reflect.DeepEqual(a.Names, b.Names) {
		return fmt.Sprintf("names %+v vs %+v", a.Names, b.Names)
	}
	if !reflect.DeepEqual(a.Tables, b.Tables) {
		return fmt.Sprintf("tables %+v vs %+v", a.Tables, b.Tables)
	}
	if !reflect.DeepEqual(a.SheetMeta, b.SheetMeta) {
		return fmt.Sprintf("sheet meta %+v vs %+v", a.SheetMeta, b.SheetMeta)
	}
	if !reflect.DeepEqual(a.CellStyles, b.CellStyles) {
		return fmt.Sprintf("cell styles %+v vs %+v", a.CellStyles, b.CellStyles)
	}
	if !reflect.DeepEqual(a.StyleFormats, b.StyleFormats) {
		return fmt.Sprintf("style formats %+v vs %+v", a.StyleFormats, b.StyleFormats)
	}
	if !bytes.Equal(a.StylesXML, b.StylesXML) {
		return fmt.Sprintf("stylesXML differs (%d vs %d bytes)", len(a.StylesXML), len(b.StylesXML))
	}
	if len(a.Formulas) != len(b.Formulas) {
		return fmt.Sprintf("formula count %d vs %d", len(a.Formulas), len(b.Formulas))
	}
	for c, id := range a.Formulas {
		tb, ok := b.FormulaText(c)
		if !ok || tb != a.In.Get(id) {
			return fmt.Sprintf("formula at %v: %q vs %q (%v)", c, a.In.Get(id), tb, ok)
		}
	}
	if len(a.OpaqueFormulas) != len(b.OpaqueFormulas) {
		return fmt.Sprintf("opaque formula count %d vs %d", len(a.OpaqueFormulas), len(b.OpaqueFormulas))
	}
	for c := range a.OpaqueFormulas {
		ta, _ := a.FormulaText(c)
		tb, ok := b.FormulaText(c)
		if !ok || ta != tb {
			return fmt.Sprintf("opaque formula at %v: %q vs %q (%v)", c, ta, tb, ok)
		}
	}
	if diff := corpusTileDiff(a, b); diff != "" {
		return diff
	}
	if diff := corpusTileDiff(b, a); diff != "" {
		return diff
	}
	if !reflect.DeepEqual(a.Spills, b.Spills) || !reflect.DeepEqual(a.ArrayRefs, b.ArrayRefs) ||
		!reflect.DeepEqual(a.SpillBlockers, b.SpillBlockers) {
		return "spill/array metadata differs"
	}
	if !reflect.DeepEqual(a.Extras.Parts, b.Extras.Parts) {
		return "preserved package parts differ"
	}
	if !reflect.DeepEqual(a.Extras.ContentTypeDefaults, b.Extras.ContentTypeDefaults) ||
		!reflect.DeepEqual(a.Extras.ContentTypeOverrides, b.Extras.ContentTypeOverrides) {
		return "preserved content types differ"
	}
	if !reflect.DeepEqual(a.Extras.RootRels, b.Extras.RootRels) ||
		!reflect.DeepEqual(a.Extras.WorkbookRels, b.Extras.WorkbookRels) ||
		!reflect.DeepEqual(a.Extras.SheetRels, b.Extras.SheetRels) {
		return "preserved relationships differ"
	}
	if len(a.Extras.TableXML) != len(b.Extras.TableXML) {
		return fmt.Sprintf("preserved table XML count %d vs %d", len(a.Extras.TableXML), len(b.Extras.TableXML))
	}
	for k := range a.Extras.TableXML {
		if _, ok := b.Extras.TableXML[k]; !ok {
			return fmt.Sprintf("preserved table XML missing %q", k)
		}
	}
	if !sameXMLElements(a.Extras.SheetElements, b.Extras.SheetElements) {
		return "preserved sheet elements differ"
	}
	if !sameXMLList(a.Extras.WorkbookElements, b.Extras.WorkbookElements) {
		return "preserved workbook elements differ"
	}
	return ""
}

func sameXMLList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	as := append([]string(nil), a...)
	bs := append([]string(nil), b...)
	sort.Strings(as)
	sort.Strings(bs)
	for i := range as {
		if as[i] != bs[i] {
			return false
		}
	}
	return true
}

func sameXMLElements(a, b map[uint16][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, av := range a {
		if !sameXMLList(av, b[k]) {
			return false
		}
	}
	return true
}

func realWorldCorpusFiles(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", "corpus_real", "*.xlsx"))
	if err != nil {
		t.Fatalf("glob real-world corpus: %v", err)
	}
	sort.Strings(paths)
	if len(paths) < 10 {
		t.Fatalf("expected at least 10 real-world corpus workbooks, found %d", len(paths))
	}
	return paths
}

func runCorpusRoundTrip(t *testing.T, path string) {
	t.Helper()
	wb, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	before := wb.PublishSnapshot()
	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read round-trip: %v", err)
	}
	if _, err := wb2.Calculate(); err != nil {
		t.Fatalf("Calculate round-trip: %v", err)
	}
	after := wb2.PublishSnapshot()
	if diff := corpusSnapshotDiff(before, after); diff != "" {
		t.Fatalf("round-trip state mismatch: %s", diff)
	}
	// A second round-trip must be fully idempotent, including patched
	// preserved table XML.
	data2, err := Marshal(wb2)
	if err != nil {
		t.Fatalf("Marshal second round-trip: %v", err)
	}
	wb3, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatalf("Read second round-trip: %v", err)
	}
	if _, err := wb3.Calculate(); err != nil {
		t.Fatalf("Calculate second round-trip: %v", err)
	}
	again := wb3.PublishSnapshot()
	if !reflect.DeepEqual(after.Extras.TableXML, again.Extras.TableXML) {
		t.Fatalf("second round-trip table XML mismatch")
	}
	if diff := corpusSnapshotDiff(after, again); diff != "" {
		t.Fatalf("second round-trip state mismatch: %s", diff)
	}
}

func TestCorpusRoundTrip(t *testing.T) {
	for _, path := range corpusFiles(t) {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			runCorpusRoundTrip(t, path)
		})
	}
}

func TestRealWorldCorpusRoundTrip(t *testing.T) {
	for _, path := range realWorldCorpusFiles(t) {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			runCorpusRoundTrip(t, path)
		})
	}
}

// TestCorpusLibreOfficeReopen converts each exported corpus workbook through
// headless LibreOffice to verify the files open without corruption. It is
// opt-in because LibreOffice is an external dependency.
func TestCorpusLibreOfficeReopen(t *testing.T) {
	if os.Getenv("CALC_XLSX_CORPUS_REOPEN") == "" {
		t.Skip("set CALC_XLSX_CORPUS_REOPEN=1 to run LibreOffice reopen verification")
	}
	soffice, err := exec.LookPath("soffice")
	if err != nil {
		t.Skip("soffice not found")
	}
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "out")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range corpusFiles(t) {
		wb, err := Open(path)
		if err != nil {
			t.Fatalf("%s: Open: %v", path, err)
		}
		if _, err := wb.Calculate(); err != nil {
			t.Fatalf("%s: Calculate: %v", path, err)
		}
		data, err := Marshal(wb)
		if err != nil {
			t.Fatalf("%s: Marshal: %v", path, err)
		}
		name := filepath.Base(path)
		exported := filepath.Join(tmp, name)
		if err := os.WriteFile(exported, data, 0o644); err != nil {
			t.Fatal(err)
		}
		profile := "file://" + filepath.Join(tmp, "profile-"+name)
		cmd := exec.Command(soffice, "--headless", "-env:UserInstallation="+profile,
			"--convert-to", "ods", "--outdir", outDir, exported)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: LibreOffice reopen failed: %v\n%s", name, err, output)
		}
		ods := filepath.Join(outDir, name[:len(name)-len(filepath.Ext(name))]+".ods")
		if st, err := os.Stat(ods); err != nil || st.Size() == 0 {
			t.Fatalf("%s: LibreOffice produced no output: %v (%s)", name, err, output)
		}
	}
}
