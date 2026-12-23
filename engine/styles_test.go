package engine

import "testing"

func TestCellStylesAPI(t *testing.T) {
	wb := New()
	if err := wb.SetCellStyle(at(0, 0), 1); err == nil {
		t.Fatal("SetCellStyle with unknown style should fail")
	}
	wb.SetStyles([]byte("<styleSheet/>"), []string{"General", "0.00"})
	if err := wb.SetCellStyle(at(0, 0), 1); err != nil {
		t.Fatalf("SetCellStyle: %v", err)
	}
	if got := wb.CellStyle(at(0, 0)); got != 1 {
		t.Errorf("CellStyle = %d, want 1", got)
	}
	if got := wb.NumberFormat(1); got != "0.00" {
		t.Errorf("NumberFormat(1) = %q, want 0.00", got)
	}

	snap := wb.PublishSnapshot()
	if got := snap.CellStyle(at(0, 0)); got != 1 {
		t.Errorf("snapshot CellStyle = %d, want 1", got)
	}
	if got := snap.NumberFormat(1); got != "0.00" {
		t.Errorf("snapshot NumberFormat(1) = %q", got)
	}

	if err := wb.SetCellStyle(at(0, 0), 0); err != nil {
		t.Fatalf("clear style: %v", err)
	}
	if got := wb.CellStyle(at(0, 0)); got != 0 {
		t.Errorf("cleared CellStyle = %d, want 0", got)
	}
}
