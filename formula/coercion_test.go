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
	// Unary plus is an identity operator: text stays text.
	wantString(t, in, run(t, in, src, `=+"1 January 2023"`), "1 January 2023")
	wantString(t, in, run(t, in, src, `=+"123"`), "123")
	if v := run(t, in, src, `=+A1`); v.Type != cell.TypeEmpty {
		t.Fatalf("=+A1 = %+v, want empty", v)
	}
	wantErr(t, run(t, in, src, `=--"not a date"`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=--""`), cell.ErrValue)
}

func TestAggregateReferenceVsLiteralSemantics(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewString(in.Intern("5")), // A1 numeric text
		cell.MakeCoord(0, 1, 0): cell.NewString(in.Intern("x")), // A2 text
	}
	// Text inside a cell reference is ignored; a direct literal is coerced.
	wantNum(t, run(t, in, src, `=SUM(A1)`), 0)
	wantNum(t, run(t, in, src, `=SUM("5")`), 5)
	wantNum(t, run(t, in, src, `=MIN(A1,A2,3)`), 3)
	wantNum(t, run(t, in, src, `=COUNT(A1,A2)`), 0)
	wantNum(t, run(t, in, src, `=COUNT("5")`), 1)
}

// Criteria functions return #VALUE! when a range argument is a bare error
// value (an unresolvable external reference); a reference to a cell that holds
// an error stays a reference and is treated as a regular non-matching cell.
func TestCriteriaFunctionsErrorValueRange(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewError(cell.ErrRef),     // A1
		cell.MakeCoord(0, 0, 1): cell.NewString(in.Intern("x")), // B1
	}
	wantErr(t, run(t, in, src, `=SUMIF(#REF!,1,1)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=SUMIF(#REF!,1)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=COUNTIF(#REF!,1)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=AVERAGEIF(#REF!,1,1)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=SUMIFS(1,#REF!,1)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=COUNTIFS(#REF!,1)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=AVERAGEIFS(1,#REF!,1)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=COUNTBLANK(#REF!)`), cell.ErrValue)
	wantNum(t, run(t, in, src, `=SUMIF(A1,1)`), 0)
	wantNum(t, run(t, in, src, `=COUNTIF(A1,1)`), 0)
	wantNum(t, run(t, in, src, `=SUMIF(A1,"x",A1)`), 0)
	wantNum(t, run(t, in, src, `=SUMIF(A1:B1,"x",A1:B1)`), 0)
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
	// Month plus one number: Excel reads 0 as year 2000, >31 as a two-digit
	// year, and 1..31 as the day in the current year.
	wantNum(t, run(t, in, src, `=DATEVALUE("January0")`), 36526)
	wantNum(t, run(t, in, src, `=DATEVALUE("Jan2026")`), 46023)
	wantNum(t, run(t, in, src, `=DATEVALUE("January99")`), 36161)
	wantNum(t, run(t, in, src, `=DATEVALUE("1 January0")`), 36526)
	wantNum(t, run(t, in, src, `=MONTH("January0")`), 1)
}
