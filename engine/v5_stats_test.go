package engine

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestEngineStatsAndPatchMetadata(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2))
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(3))
	// Place lookup formulas in a different tile than A1:A3 so writing their
	// results does not bump the key range's tile mutation version.
	mustSetFormula(t, wb, at(0, 70), "=VLOOKUP(2,A1:A3,1,FALSE)")
	mustSetFormula(t, wb, at(1, 70), "=VLOOKUP(3,A1:A3,1,FALSE)")
	mustSetFormula(t, wb, at(0, 2), "=D1+1")
	mustSetFormula(t, wb, at(0, 3), "=C1+1")
	patch, err := wb.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if patch.SchemaVersion != statsSchemaVersion {
		t.Fatalf("patch schema = %d", patch.SchemaVersion)
	}
	if patch.Epoch != wb.Epoch() || patch.DirtyCount != 4 || patch.EvalCount != 2 {
		t.Fatalf("patch metadata = %+v", patch)
	}
	if patch.DurationNs <= 0 {
		t.Fatal("patch duration should be positive")
	}
	st := wb.Stats()
	if st.SchemaVersion != statsSchemaVersion || st.DirtyNodesMarked != 4 || st.CellsEvaluated != 2 {
		t.Fatalf("stats = %+v", st)
	}
	if st.DurationNs <= 0 || st.Passes < 1 || st.Workers < 1 {
		t.Fatalf("stats timing/worker fields = %+v", st)
	}
	if st.MaxSCCSize != 2 {
		t.Fatalf("MaxSCCSize = %d, want 2", st.MaxSCCSize)
	}
	if len(st.PerSheetStats) != 1 || st.PerSheetStats[0].SheetID != 0 || st.PerSheetStats[0].CellsEvaluated != 2 {
		t.Fatalf("PerSheetStats = %+v", st.PerSheetStats)
	}
	if st.LookupCacheHits == 0 {
		t.Fatalf("expected lookup cache hits, stats = %+v", st)
	}
	// A repeat calculate with no pending dirty work is a no-op wave but still
	// advances the epoch and reports stats.
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if st2 := wb.Stats(); st2.DirtyNodesMarked != 0 || st2.CellsEvaluated != 0 || st2.Epoch != patch.Epoch+1 {
		t.Fatalf("second stats = %+v", st2)
	}
}

func TestCalcBinRoundTrip(t *testing.T) {
	wb := New()
	second, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(10))
	mustSetValue(t, wb, at(0, 1), cell.NewString(wb.Intern("hello")))
	mustSetFormula(t, wb, at(0, 2), "=SEQUENCE(2,1)")
	mustSetFormula(t, wb, cell.MakeCoord(second, 0, 0), "=Sheet1!A1*2")
	mustSetFormula(t, wb, at(1, 0), "=SUM(C1#)")
	wb.SetStyles(nil, []string{"General", "0.00"})
	if err := wb.SetCellStyle(at(0, 0), 1); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetMeta(0, SheetMeta{
		Merges:     []MergeRange{{R1: 5, C1: 0, R2: 5, C2: 1}},
		ColWidths:  map[uint32]float64{2: 12},
		RowHeights: map[uint32]float64{4: 20},
		FreezeRows: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(DefinedName{Name: "Rate", Sheet: -1, Formula: "=0.5"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetTable(Table{
		Name: "Sales", Sheet: 0, R1: 10, C1: 0, R2: 12, C2: 1,
		HeaderRows: 1, Columns: []string{"Item", "Amount"},
	}); err != nil {
		t.Fatal(err)
	}
	wb.SetIterative(true, 25, 0.01)
	wb.SetPackageExtras(PackageExtras{
		Parts: map[string][]byte{"xl/charts/chart1.xml": []byte("<chart/>")},
		ContentTypeDefaults: []ContentTypeEntry{
			{Extension: "bin", ContentType: "application/vnd.ms-office.vbaProject"},
		},
	})
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}

	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	if string(data[:8]) != calcBinMagic {
		t.Fatalf("bad magic %q", data[:8])
	}
	got, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sheets()) != 2 || got.Sheets()[1].Name != "Data" {
		t.Fatalf("sheets = %+v", got.Sheets())
	}
	wantNumber(t, got, at(0, 0), 10)
	if v := got.Get(at(0, 1)); v.Type != cell.TypeString || got.String(v.Handle) != "hello" {
		t.Fatalf("string cell = %+v", v)
	}
	wantNumber(t, got, at(0, 2), 1)
	wantNumber(t, got, at(1, 2), 2)
	wantNumber(t, got, at(1, 0), 3)
	wantNumber(t, got, cell.MakeCoord(second, 0, 0), 20)
	if len(got.PublishSnapshot().Spills) != 1 {
		t.Fatalf("spills=%v", got.PublishSnapshot().Spills)
	}
	if rect, ok := got.PublishSnapshot().SpillRange(at(0, 2)); !ok || rect.R2 != 1 {
		t.Fatalf("restored spill range = %+v ok=%v", rect, ok)
	}
	if txt, _ := got.FormulaText(at(0, 2)); txt != "=SEQUENCE(2,1)" {
		t.Fatalf("formula = %q", txt)
	}
	if st := got.CellStyle(at(0, 0)); st != 1 {
		t.Fatalf("style = %d", st)
	}
	if got.Date1904() {
		t.Fatal("date1904 mismatch")
	}
	if it, cnt, delta := got.Iterative(); !it || cnt != 25 || delta != 0.01 {
		t.Fatalf("iterative settings = %v %d %v", it, cnt, delta)
	}
	if names := got.Names(); len(names) != 1 || names[0].Name != "RATE" {
		t.Fatalf("names = %+v", names)
	}
	if tables := got.Tables(); len(tables) != 1 || tables[0].Name != "Sales" {
		t.Fatalf("tables = %+v", tables)
	}
	if extra := got.PackageExtras(); string(extra.Parts["xl/charts/chart1.xml"]) != "<chart/>" {
		t.Fatalf("extras = %+v", extra)
	}
	if merges := got.Merges(0); len(merges) != 1 || merges[0].R1 != 5 {
		t.Fatalf("merges = %+v", merges)
	}
	// A recalculated snapshot is stable with the cached state.
	again, err := got.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Cells) != 0 {
		t.Fatalf("recalculation changed cells: %+v", again.Cells)
	}

	// Corruption and version checks.
	bad := append([]byte(nil), data...)
	bad[len(bad)-1] ^= 0xff
	if _, err := UnmarshalCalcBin(bad); !errors.Is(err, ErrCalcBinCorrupt) {
		t.Fatalf("tampered payload error = %v", err)
	}
	bad = append([]byte(nil), data...)
	binary.LittleEndian.PutUint16(bad[8:], calcBinFormatVersion+1)
	if _, err := UnmarshalCalcBin(bad); !errors.Is(err, ErrCalcBinVersion) {
		t.Fatalf("version error = %v", err)
	}

	path := filepath.Join(t.TempDir(), "wb.calcbin")
	if err := SaveCalcBin(wb, path); err != nil {
		t.Fatal(err)
	}
	opened, err := OpenCalcBin(path)
	if err != nil {
		t.Fatal(err)
	}
	wantNumber(t, opened, cell.MakeCoord(second, 0, 0), 20)
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
