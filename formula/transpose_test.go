package formula

import "testing"

func TestTransposeFormula(t *testing.T) {
	resolver := testSheetResolver{}
	cases := []struct {
		name           string
		src            string
		srcRow, srcCol int
		dstRow, dstCol int
		want           string
	}{
		{
			name:   "relative cell swaps offsets",
			src:    "=C3",
			srcRow: 1, srcCol: 1,
			dstRow: 3, dstCol: 5,
			want: "=G5",
		},
		{
			name:   "relative range transposes orientation",
			src:    "=SUM(A1:B1)",
			srcRow: 0, srcCol: 0,
			dstRow: 2, dstCol: 2,
			want: "=SUM(C3:C4)",
		},
		{
			name:   "absolute references stay fixed",
			src:    "=$B$3+$D$5",
			srcRow: 0, srcCol: 0,
			dstRow: 4, dstCol: 4,
			want: "=$B$3+$D$5",
		},
		{
			name:   "mixed references copy normally while relative references transpose",
			src:    "=$B$3+$B3+B$3+C2+B1",
			srcRow: 0, srcCol: 0,
			dstRow: 9, dstCol: 3,
			want: "=$B$3+$B12+E$3+E12+D11",
		},
		{
			name:   "absolute range stays fixed",
			src:    "=SUM($A$1:$C$2)",
			srcRow: 0, srcCol: 0,
			dstRow: 4, dstCol: 4,
			want: "=SUM($A$1:$C$2)",
		},
		{
			name:   "range with absolute and relative endpoints",
			src:    "=SUM($A$1:B2)",
			srcRow: 0, srcCol: 0,
			dstRow: 9, dstCol: 3,
			want: "=SUM($A$1:E11)",
		},
		{
			name:   "whole column becomes whole row",
			src:    "=SUM(A:B)",
			srcRow: 3, srcCol: 2,
			dstRow: 5, dstCol: 4,
			want: "=SUM(4:5)",
		},
		{
			name:   "whole row becomes whole column",
			src:    "=SUM(2:3)",
			srcRow: 3, srcCol: 2,
			dstRow: 5, dstCol: 4,
			want: "=SUM(C:D)",
		},
		{
			name:   "absolute whole column stays fixed",
			src:    "=SUM($A:$B)",
			srcRow: 3, srcCol: 2,
			dstRow: 5, dstCol: 4,
			want: "=SUM($A:$B)",
		},
		{
			name:   "mixed whole column shifts relative endpoint",
			src:    "=SUM($A:B)",
			srcRow: 5, srcCol: 0,
			dstRow: 9, dstCol: 8,
			want: "=SUM($A:J)",
		},
		{
			name:   "absolute whole row stays fixed",
			src:    "=SUM($1:$2)",
			srcRow: 1, srcCol: 0,
			dstRow: 2, dstCol: 0,
			want: "=SUM($1:$2)",
		},
		{
			name:   "mixed whole row shifts relative endpoint",
			src:    "=SUM($2:4)",
			srcRow: 1, srcCol: 0,
			dstRow: 2, dstCol: 0,
			want: "=SUM($2:5)",
		},
		{
			name:   "out of bounds relative reference becomes ref error",
			src:    "=A1",
			srcRow: 1, srcCol: 1,
			dstRow: 0, dstCol: 0,
			want: "=#REF!",
		},
		{
			name:   "sheet qualifier preserved",
			src:    "='Other Sheet'!A1",
			srcRow: 0, srcCol: 0,
			dstRow: 1, dstCol: 1,
			want: "='Other Sheet'!B2",
		},
		{
			name:   "sheet qualified absolute reference stays fixed",
			src:    "='Other Sheet'!$B$3",
			srcRow: 0, srcCol: 0,
			dstRow: 4, dstCol: 4,
			want: "='Other Sheet'!$B$3",
		},
	}
	for _, tc := range cases {
		got, err := TransposeFormula(tc.src, 0, resolver, tc.srcRow, tc.srcCol, tc.dstRow, tc.dstCol)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

type testSheetResolver struct{}

func (testSheetResolver) SheetID(name string) (uint16, bool) {
	if name == "Other Sheet" {
		return 1, true
	}
	return 0, false
}
func (testSheetResolver) SheetCount() int { return 2 }
