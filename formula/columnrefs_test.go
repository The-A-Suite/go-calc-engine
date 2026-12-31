package formula

import "testing"

type columnRefSheets map[string]uint16

func (s columnRefSheets) SheetID(name string) (uint16, bool) {
	id, ok := s[name]
	return id, ok
}

func TestExpandColumnRefs(t *testing.T) {
	cases := []struct {
		name string
		src  string
		row  uint32
		col  uint32
		want string
	}{
		{name: "cell column", src: "=CELL!B*2", row: 1, col: 3, want: "=B2*2"},
		{name: "cell range", src: "=SUM(CELL!A:C)", row: 1, col: 3, want: "=SUM(A2:C2)"},
		{name: "bare cell left", src: "=CELL!*2", row: 4, col: 2, want: "=B5*2"},
		{name: "col single", src: "=SUM(COL!A)", row: 1, col: 3, want: "=SUM(A:A)"},
		{name: "col range", src: "=SUM(COL!A:C)", row: 1, col: 3, want: "=SUM(A:C)"},
		{name: "bare col left", src: "=SUM(COL!)", row: 1, col: 2, want: "=SUM(B:B)"},
		{name: "absolute columns", src: "=CELL!$B+COL!$A:$C", row: 0, col: 1, want: "=$B1+$A:$C"},
		{name: "string untouched", src: `="CELL!B"&CELL!A`, row: 1, col: 2, want: `="CELL!B"&A2`},
		{name: "quoted sheet untouched", src: "='CELL'!A1+CELL!A", row: 1, col: 2, want: "='CELL'!A1+A2"},
		{name: "lowercase", src: "=cell!b", row: 1, col: 2, want: "=B2"},
	}
	for _, tc := range cases {
		got, err := ExpandColumnRefs(tc.src, 0, tc.row, tc.col, nil)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s: ExpandColumnRefs(%q) = %q, want %q", tc.name, tc.src, got, tc.want)
		}
	}
}

func TestExpandColumnRefsErrorsAndSheetNamedCell(t *testing.T) {
	if _, err := ExpandColumnRefs("=CELL!", 0, 1, 0, nil); err == nil {
		t.Fatal("expected error for CELL! at column A")
	}
	if _, err := ExpandColumnRefs("=CELL!B2", 0, 1, 2, nil); err == nil {
		t.Fatal("expected error for CELL!B2")
	}
	got, err := ExpandColumnRefs("=CELL!B", 0, 1, 2, columnRefSheets{"CELL": 5})
	if err != nil {
		t.Fatal(err)
	}
	if got != "=CELL!B" {
		t.Fatalf("sheet named CELL not preserved: %q", got)
	}
	if _, err := ParseWithCoord("=CELL!A*2", 0, nil, 1, 2); err != nil {
		t.Fatalf("ParseWithCoord: %v", err)
	}
}
