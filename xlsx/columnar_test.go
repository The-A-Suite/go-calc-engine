package xlsx

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/columnar"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func buildXLSXColumnarTables(t *testing.T, firstAmount float64) []*columnar.Table {
	t.Helper()
	region := columnar.NewStringBuilder("Region")
	region.AppendString("East")
	region.AppendString("")
	region.AppendString("West_x0041_")
	region.AppendString("Ünïcode & <tag>")
	amount := columnar.NewNumberBuilder("Amount")
	amount.AppendNumber(firstAmount)
	amount.AppendNull()
	amount.AppendNumber(5.5)
	amount.AppendNumber(-2.25)
	active := columnar.NewBoolBuilder("Active")
	active.AppendBool(true)
	active.AppendBool(false)
	active.AppendNull()
	active.AppendBool(true)
	sales, err := columnar.NewTable("Sales", region.Build(), amount.Build(), active.Build())
	if err != nil {
		t.Fatalf("NewTable Sales: %v", err)
	}
	emptyNum := columnar.NewNumberBuilder("Value")
	emptyFlag := columnar.NewBoolBuilder("Flag")
	empty, err := columnar.NewTable("Empty", emptyNum.Build(), emptyFlag.Build())
	if err != nil {
		t.Fatalf("NewTable Empty: %v", err)
	}
	return []*columnar.Table{sales, empty}
}

func assertXLSXColumnarTableEqual(t *testing.T, want, got *columnar.Table) {
	t.Helper()
	if want.Name() != got.Name() || want.Len() != got.Len() ||
		want.NumColumns() != got.NumColumns() {
		t.Fatalf("table metadata = (%q,%d,%d), want (%q,%d,%d)",
			got.Name(), got.Len(), got.NumColumns(), want.Name(), want.Len(), want.NumColumns())
	}
	wn, gn := want.Names(), got.Names()
	for i := range wn {
		if wn[i] != gn[i] {
			t.Fatalf("column %d name = %q, want %q", i, gn[i], wn[i])
		}
	}
	wc, gc := want.Columns(), got.Columns()
	for j := range wc {
		w, g := wc[j], gc[j]
		if w.Kind() != g.Kind() {
			t.Fatalf("column %q kind = %v, want %v", w.Name(), g.Kind(), w.Kind())
		}
		for r := 0; r < want.Len(); r++ {
			if w.IsNull(r) != g.IsNull(r) {
				t.Fatalf("column %q row %d null = %v, want %v", w.Name(), r, g.IsNull(r), w.IsNull(r))
			}
			if w.IsNull(r) {
				continue
			}
			switch w.Kind() {
			case columnar.KindNumber:
				wv, _ := w.Number(r)
				gv, ok := g.Number(r)
				if !ok || gv != wv {
					t.Fatalf("column %q row %d = %v,%v, want %v", w.Name(), r, gv, ok, wv)
				}
			case columnar.KindBool:
				wv, _ := w.Bool(r)
				gv, ok := g.Bool(r)
				if !ok || gv != wv {
					t.Fatalf("column %q row %d = %v,%v, want %v", w.Name(), r, gv, ok, wv)
				}
			default:
				wv, _ := w.String(r)
				gv, ok := g.String(r)
				if !ok || gv != wv {
					t.Fatalf("column %q row %d = %q,%v, want %q", w.Name(), r, gv, ok, wv)
				}
			}
		}
	}
}

func zipPartBytes(t *testing.T, data []byte, name string) ([]byte, bool) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		defer rc.Close()
		raw, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return raw, true
	}
	return nil, false
}

func TestColumnarTablesXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	tables := buildXLSXColumnarTables(t, 10)
	for _, tbl := range tables {
		if err := wb.SetColumnarTable(tbl); err != nil {
			t.Fatalf("SetColumnarTable(%s): %v", tbl.Name(), err)
		}
	}
	sumCell := cell.MakeCoord(0, 0, 5)
	if err := wb.SetFormula(sumCell, "=SUM(Sales[Amount])"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(sumCell); v.Type != cell.TypeNumber || v.Num != 13.25 {
		t.Fatalf("SUM(Sales[Amount]) = %+v, want 13.25", v)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	part, ok := zipPartBytes(t, data, columnarTablesPart)
	if !ok {
		t.Fatalf("archive is missing %s", columnarTablesPart)
	}
	if !strings.Contains(string(part), `<table name="Sales">`) ||
		!strings.Contains(string(part), `<table name="Empty">`) {
		t.Fatalf("columnar part = %s", part)
	}
	ct, _ := zipPartBytes(t, data, "[Content_Types].xml")
	if !strings.Contains(string(ct), `PartName="/xl/columnarTables.xml"`) ||
		!strings.Contains(string(ct), columnarTablesContentType) {
		t.Fatalf("[Content_Types].xml missing columnar override:\n%s", ct)
	}
	rels, _ := zipPartBytes(t, data, "xl/_rels/workbook.xml.rels")
	if !strings.Contains(string(rels), `Target="columnarTables.xml"`) {
		t.Fatalf("workbook rels missing columnar relationship:\n%s", rels)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	for _, want := range tables {
		got, ok := reloaded.ColumnarTableByName(want.Name())
		if !ok {
			t.Fatalf("reloaded workbook missing columnar table %q", want.Name())
		}
		assertXLSXColumnarTableEqual(t, want, got)
	}
	extras := reloaded.PackageExtras()
	if _, exists := extras.Parts[columnarTablesPart]; exists {
		t.Fatal("columnar part should not remain in PackageExtras")
	}
	for _, r := range extras.WorkbookRels {
		if strings.HasSuffix(r.Type, "/columnarTables") {
			t.Fatalf("columnar relationship should not remain in PackageExtras: %+v", r)
		}
	}
	for _, o := range extras.ContentTypeOverrides {
		if strings.EqualFold(o.PartName, "/xl/columnarTables.xml") {
			t.Fatalf("columnar content type should not remain in PackageExtras: %+v", o)
		}
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := reloaded.Get(sumCell); v.Type != cell.TypeNumber || v.Num != 13.25 {
		t.Fatalf("SUM after reload = %+v, want 13.25", v)
	}

	// Second round-trip is stable and regenerates from the current model.
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatalf("Marshal (second): %v", err)
	}
	part2, _ := zipPartBytes(t, data2, columnarTablesPart)
	if !bytes.Equal(part, part2) {
		t.Fatalf("columnar part changed across round-trips:\nfirst:  %s\nsecond: %s", part, part2)
	}

	if err := reloaded.SetColumnarTable(buildXLSXColumnarTables(t, 100)[0]); err != nil {
		t.Fatalf("SetColumnarTable(update): %v", err)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	data3, err := Marshal(reloaded)
	if err != nil {
		t.Fatalf("Marshal (third): %v", err)
	}
	reloaded3, err := Read(bytes.NewReader(data3), int64(len(data3)))
	if err != nil {
		t.Fatalf("Read (third): %v", err)
	}
	got, ok := reloaded3.ColumnarTableByName("sales")
	if !ok {
		t.Fatal("third reload is missing Sales")
	}
	assertXLSXColumnarTableEqual(t, buildXLSXColumnarTables(t, 100)[0], got)
	if _, err := reloaded3.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := reloaded3.Get(sumCell); v.Type != cell.TypeNumber || v.Num != 103.25 {
		t.Fatalf("SUM after update reload = %+v, want 103.25", v)
	}
}
