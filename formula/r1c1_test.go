package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestToR1C1(t *testing.T) {
	anchor := cell.MakeCoord(0, 1, 1) // B2
	sheets := testSheets{"sheet2": 1, "my sheet": 2}

	cases := []struct {
		src  string
		want string
	}{
		{"=A1+$B$2+C$3+$D4", "=R[-1]C[-1]+R2C2+R3C[1]+R[2]C4"},
		{"SUM(A1:B2)", "SUM(R[-1]C[-1]:RC)"},
		{"=B2", "=RC"},
		{"$B$2", "R2C2"},
		{"C3", "R[1]C[1]"},
		{`="A1"&A1`, `="A1"&R[-1]C[-1]`},
		{"_xlfn.ABS(A1)", "_xlfn.ABS(R[-1]C[-1])"},
		{"=SUM(Table1[Amount],Table1[@Qty])", "=SUM(Table1[Amount],Table1[@Qty])"},
		{"Sheet2!A1+'My Sheet'!B2", "Sheet2!R[-1]C[-1]+'My Sheet'!RC"},
		{"=A:A", "=C[-1]"},
		{"=A:C", "=C[-1]:C[1]"},
		{"=1:1", "=R[-1]"},
		{"=$1:$3", "=R1:R3"},
	}
	for _, tc := range cases {
		got, err := ToR1C1(tc.src, sheets, anchor)
		if err != nil {
			t.Fatalf("ToR1C1(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("ToR1C1(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}

	if _, err := ToR1C1(`="unterminated`, sheets, anchor); err == nil {
		t.Error("expected lexer error for unterminated string")
	}
}

func TestFromR1C1(t *testing.T) {
	anchor := cell.MakeCoord(0, 1, 1) // B2

	cases := []struct {
		src  string
		want string
	}{
		{"=R[-1]C[-1]+R2C2+R3C[1]+R[2]C4", "=A1+$B$2+C$3+$D4"},
		{"=RC", "=B2"},
		{"R[1]C[1]", "C3"},
		{"R1C1:R2C2", "$A$1:$B$2"},
		{"=Sheet2!R1C1+'My Sheet'!RC", "=Sheet2!$A$1+'My Sheet'!B2"},
		{`="R1C1"&R1C1`, `="R1C1"&$A$1`},
		{"=SUM(Table1[R1C1],Table1[@R1C1])", "=SUM(Table1[R1C1],Table1[@R1C1])"},
		{"=R1C1(1)", "=R1C1(1)"},
		{"=r[-1]c[-1]", "=A1"},
		{"=R[0]C[0]", "=B2"},
		{"=SUM(ROUND(R1C1,2))", "=SUM(ROUND($A$1,2))"},
		{"=R", "=2:2"},
		{"=C", "=B:B"},
		{"=C1:C3", "=$A:$C"},
		{"=R1:R3", "=$1:$3"},
		{"=R[-1]:R", "=1:2"},
		{"=C[-1]:C[1]", "=A:C"},
		{"=SUM(R:R)", "=SUM(2:2)"},
	}
	for _, tc := range cases {
		got, err := FromR1C1(tc.src, anchor)
		if err != nil {
			t.Fatalf("FromR1C1(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("FromR1C1(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}

	got, err := FromR1C1("=R[-1]C", cell.MakeCoord(0, 0, 0)) // A1
	if err != nil {
		t.Fatalf("FromR1C1 out-of-bounds: %v", err)
	}
	if got != "=#REF!" {
		t.Errorf("FromR1C1 out-of-bounds = %q, want =#REF!", got)
	}
	if _, err := FromR1C1(`="unterminated`, anchor); err == nil {
		t.Error("expected error for unterminated string")
	}
}

func TestR1C1RoundTrip(t *testing.T) {
	anchor := cell.MakeCoord(0, 1, 1) // B2
	sheets := testSheets{"sheet2": 1, "my sheet": 2}
	formulas := []string{
		"=A1+$B$2+C$3+$D4",
		"=SUM(A1:B2)",
		"=IF(A1>0,B2,C3)",
		"=Sheet2!A1+'My Sheet'!B2",
		`="A1"&A1`,
		"=SUM(Table1[Amount],Table1[@Qty])",
		"=A:A",
		"=A:C",
		"=1:1",
		"=$1:$3",
	}
	for _, f := range formulas {
		r1, err := ToR1C1(f, sheets, anchor)
		if err != nil {
			t.Fatalf("ToR1C1(%q): %v", f, err)
		}
		back, err := FromR1C1(r1, anchor)
		if err != nil {
			t.Fatalf("FromR1C1(%q): %v", r1, err)
		}
		if back != f {
			t.Errorf("round trip %q -> %q -> %q", f, r1, back)
		}
	}
}
