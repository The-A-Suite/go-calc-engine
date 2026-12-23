package cell

import (
	"math"
	"testing"
)

func TestCoordRoundTrip(t *testing.T) {
	c := MakeCoord(3, 12345, 678)
	if c.Sheet() != 3 || c.Row() != 12345 || c.Col() != 678 {
		t.Fatalf("round trip failed: sheet=%d row=%d col=%d", c.Sheet(), c.Row(), c.Col())
	}
	if !c.IsCanonical() {
		t.Fatal("coordinate should be canonical")
	}
}

func TestCoordBounds(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on out-of-bounds row")
		}
	}()
	MakeCoord(0, MaxRows, 0)
}

func TestColumnName(t *testing.T) {
	cases := map[uint32]string{0: "A", 25: "Z", 26: "AA", 701: "ZZ", 702: "AAA", 16383: "XFD"}
	for idx, want := range cases {
		if got := ColumnName(idx); got != want {
			t.Errorf("ColumnName(%d) = %q, want %q", idx, got, want)
		}
	}
}

func TestColumnIndex(t *testing.T) {
	cases := map[string]uint32{"A": 0, "z": 25, "AA": 26, "XFD": 16383}
	for name, want := range cases {
		got, ok := ColumnIndex(name)
		if !ok || got != want {
			t.Errorf("ColumnIndex(%q) = (%d,%v), want (%d,true)", name, got, ok, want)
		}
	}
	if _, ok := ColumnIndex("XFE"); ok {
		t.Error("XFE should be out of range")
	}
	if _, ok := ColumnIndex(""); ok {
		t.Error("empty column should be invalid")
	}
}

func TestParseA1(t *testing.T) {
	good := map[string][2]uint32{
		"A1":         {0, 0},
		"B7":         {6, 1},
		"$A$1":       {0, 0},
		"XFD1048576": {MaxRows - 1, MaxCols - 1},
	}
	for s, want := range good {
		c, ok := ParseA1(s, 2)
		if !ok {
			t.Errorf("ParseA1(%q) failed", s)
			continue
		}
		if c.Sheet() != 2 || c.Row() != want[0] || c.Col() != want[1] {
			t.Errorf("ParseA1(%q) = (%d,%d,%d)", s, c.Sheet(), c.Row(), c.Col())
		}
	}

	for _, s := range []string{"", "A0", "1A", "A", "AAAA1", "A1B"} {
		if _, ok := ParseA1(s, 0); ok {
			t.Errorf("ParseA1(%q) should be invalid", s)
		}
	}
}

func TestGeneralFormatNegativeZero(t *testing.T) {
	if got := FormatGeneral(math.Copysign(0, -1)); got != "0" {
		t.Errorf("FormatGeneral(-0) = %q, want %q", got, "0")
	}
}
