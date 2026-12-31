package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestTextFunction(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantString(t, in, run(t, in, src, `=TEXT(45292,"yyyy-mm-dd")`), "2024-01-01")
	wantString(t, in, run(t, in, src, `=TEXT(1234.5,"#,##0.00")`), "1,234.50")
	wantString(t, in, run(t, in, src, `=TEXT(0.125,"0.00%")`), "12.50%")
	wantString(t, in, run(t, in, src, `=TEXT(-1234.5,"#,##0.00;(#,##0.00)")`), "(1,234.50)")
	wantString(t, in, run(t, in, src, `=TEXT(1.5,"General")`), "1.5")
	wantString(t, in, run(t, in, src, `=TEXT(0.5,"hh:mm")`), "12:00")
	wantString(t, in, run(t, in, src, `=TEXT(1.5,"[h]:mm")`), "36:00")
	wantString(t, in, run(t, in, src, `=TEXT(1234.5,"[Red]#,##0.00")`), "1,234.50")
	wantString(t, in, run(t, in, src, `=TEXT(1234.5,"#,##0.00"" kg""")`), "1,234.50 kg")
	wantString(t, in, run(t, in, src, `=TEXT(12345,"0.00E+00")`), "1.23E+04")
	wantString(t, in, run(t, in, src, `=TEXT(2.5,"# ?/?")`), "2 1/2")
	wantString(t, in, run(t, in, src, `=TEXT(45292,"[>=40000]yyyy-mm-dd;0")`), "2024-01-01")
	wantString(t, in, run(t, in, src, `=TEXT(45292,"[$-F800]")`), "Monday, January 1, 2024")
	wantString(t, in, run(t, in, src, `=TEXT(-1,"yyyy-mm-dd")`), "#####")

	// Text values use the fourth section; without one they pass through.
	wantString(t, in, run(t, in, src, `=TEXT("abc","0.00;0;0;""x""@")`), "xabc")
	wantString(t, in, run(t, in, src, `=TEXT("abc","0.00")`), "abc")
	wantString(t, in, run(t, in, src, `=TEXT(TRUE,"@")`), "TRUE")
	wantString(t, in, run(t, in, src, `=TEXT("abc","General")`), "abc")
	// Numeric and date text is coerced to a number before numeric formatting.
	wantString(t, in, run(t, in, src, `=TEXT("6  ","0;;;\0")`), "6")
	wantString(t, in, run(t, in, src, `=TEXT(" 4","0;;;\0")`), "4")
	wantString(t, in, run(t, in, src, `=TEXT("6  ","0")`), "6")
	wantString(t, in, run(t, in, src, `=TEXT("1 January 2023","General")`), "44927")

	wantErr(t, run(t, in, src, `=TEXT(1,"unterminated[")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=TEXT(1/0,"0")`), cell.ErrDiv0)
}
