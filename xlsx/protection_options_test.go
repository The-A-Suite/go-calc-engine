package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestProtectionOptionsAndWorkbookLocksRoundTrip(t *testing.T) {
	wb := engine.New()
	opts := engine.DefaultSheetProtectionOptions()
	opts.FormatCells = false
	opts.FormatColumns = false
	opts.InsertRows = false
	opts.Objects = true
	if err := wb.SetSheetProtectionOptions(0, &opts); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetProtected(0, true); err != nil {
		t.Fatal(err)
	}
	wb.SetWorkbookProtectionOptions(true, true, true)

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, out)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	for _, want := range []string{
		`formatCells="0"`,
		`formatColumns="0"`,
		`insertRows="0"`,
		`objects="1"`,
		`scenarios="0"`,
		`selectLockedCells="0"`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet1.xml missing %q:\n%s", want, sheet)
		}
	}
	wbXML := string(parts["xl/workbook.xml"])
	if !strings.Contains(wbXML, `<workbookProtection lockStructure="1" lockWindows="1" lockRevision="1"/>`) {
		t.Fatalf("workbook.xml missing lock flags:\n%s", wbXML)
	}
	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.SheetProtectionOptions(0)
	if got == nil {
		t.Fatal("reloaded sheet protection options missing")
	}
	if got.FormatCells || got.FormatColumns || got.InsertRows || !got.Objects ||
		got.Scenarios || got.SelectLockedCells || got.SelectUnlockedCells ||
		!got.FormatRows || !got.InsertColumns || !got.DeleteRows || !got.PivotTables {
		t.Fatalf("reloaded options = %+v", got)
	}
	structure, windows, revision := reloaded.WorkbookProtectionOptions()
	if !structure || !windows || !revision {
		t.Fatalf("reloaded workbook locks = %v %v %v", structure, windows, revision)
	}
	snap := reloaded.PublishSnapshot()
	if snap.SheetProtectionOptions(0) == nil || !snap.LockWindows || !snap.LockRevision {
		t.Fatal("snapshot protection options missing")
	}
}
