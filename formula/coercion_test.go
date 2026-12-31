package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

// Excel coerces recognized date/time text in numeric contexts; the corpus
// showed =--_xlfn.TEXTAFTER(A2,", ") over "Sunday, 1 January 2023" returning
// #VALUE! instead of the date serial.
func TestArithmeticDateTextCoercion(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantNum(t, run(t, in, src, `=--"1 January 2023"`), 44927)
	wantNum(t, run(t, in, src, `="1 January 2023"+0`), 44927)
	wantNum(t, run(t, in, src, `=--_xlfn.TEXTAFTER("Sunday, 1 January 2023", ", ")`), 44927)
	wantNum(t, run(t, in, src, `=--"10:30"`), 0.4375)
	wantErr(t, run(t, in, src, `=--"not a date"`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=--""`), cell.ErrValue)
}

// Compact month+year tokens ("1-JAN2026" from DATEVALUE("1-JAN"&year)) are
// accepted by Excel.
func TestDateValueCompactMonthYear(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantNum(t, run(t, in, src, `=DATEVALUE("1-JAN2026")`), 46023)
	wantNum(t, run(t, in, src, `=DATEVALUE("1JAN2026")`), 46023)
	wantNum(t, run(t, in, src, `=DATEVALUE("1st January 2026")`), 46023)
	wantNum(t, run(t, in, src, `=VALUE("1-JAN2026")`), 46023)
}
