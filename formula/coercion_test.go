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

// Numeric built-ins coerce date/time text to its serial value like Excel's
// arithmetic operators do (verified against Excel on the corpus workbook).
func TestNumericFunctionsDateTextCoercion(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 1, 0): cell.NewString(in.Intern("01/09/2020 15:02:40")),
		cell.MakeCoord(0, 2, 0): cell.NewString(in.Intern("hello")),
	}
	wantNum(t, run(t, in, src, `=INT(A2)`), 43839)
	wantApprox(t, run(t, in, src, `=A2-INT(A2)`), 0.6268518518554629, 1e-12)
	wantNum(t, run(t, in, src, `=ABS("01/09/2020")`), 43839)
	wantNum(t, run(t, in, src, `=ROUND("01/09/2020",0)`), 43839)
	wantNum(t, run(t, in, src, `=ROUND("01/09/2020 15:02:40",0)`), 43840)
	wantNum(t, run(t, in, src, `=SQRT("16")`), 4)
	wantNum(t, run(t, in, src, `=MOD("01/09/2020",2)`), 1)
	wantNum(t, run(t, in, src, `=SIGN("01/09/2020")`), 1)
	wantErr(t, run(t, in, src, `=INT(A3)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=ABS("")`), cell.ErrValue)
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
	wantErr(t, run(t, in, src, `=SUMIF(#REF!,1,1)`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=SUMIF(#REF!,1)`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=COUNTIF(#REF!,1)`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=AVERAGEIF(#REF!,1,1)`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=SUMIFS(1,#REF!,1)`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=COUNTIFS(#REF!,1)`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=AVERAGEIFS(1,#REF!,1)`), cell.ErrRef)
	wantErr(t, run(t, in, src, `=COUNTBLANK(#REF!)`), cell.ErrRef)
	wantNum(t, run(t, in, src, `=SUMIF(A1,1)`), 0)
	wantNum(t, run(t, in, src, `=COUNTIF(A1,1)`), 0)
	wantNum(t, run(t, in, src, `=SUMIF(A1,"x",A1)`), 0)
	wantNum(t, run(t, in, src, `=SUMIF(A1:B1,"x",A1:B1)`), 0)
	// A criterion naming an error literal matches error cells by code; a
	// different error cell matches "<>#N/A" and propagates through SUMIF.
	errSrc := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewError(cell.ErrNA),
		cell.MakeCoord(0, 1, 0): cell.NewError(cell.ErrRef),
		cell.MakeCoord(0, 2, 0): cell.NewNumber(5),
	}
	wantErr(t, run(t, in, errSrc, `=SUMIF(A1:A3,"<>#N/A")`), cell.ErrRef)
	wantNum(t, run(t, in, errSrc, `=COUNTIF(A1:A3,"#N/A")`), 1)
	wantNum(t, run(t, in, errSrc, `=COUNTIF(A1:A3,"<>#N/A")`), 2)
	wantNum(t, run(t, in, errSrc, `=SUMIF(A1:A3,"<>#N/A",C1:C3)`), 0)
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

// Excel compares numbers at 15 significant decimal digits: floating-point dust
// from arithmetic (0.1+0.2 against 0.3) compares equal, while a genuine
// residual (0.1+0.2-0.3) stays unequal to zero.
func TestNumericComparisonPrecision(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantBool(t, run(t, in, src, `=0.1+0.2=0.3`), true)
	wantBool(t, run(t, in, src, `=0.1+0.2>0.3`), false)
	wantBool(t, run(t, in, src, `=0.1+0.2<=0.3`), true)
	wantBool(t, run(t, in, src, `=0.1+0.2-0.3=0`), false)
	wantBool(t, run(t, in, src, `=0.1+0.2-0.3>0`), true)
	wantBool(t, run(t, in, src, `=1/3=0.333333333333333`), true)
	wantBool(t, run(t, in, src, `=1/3>0.333333333333333`), false)
	wantBool(t, run(t, in, src, `=2^0.5=1.414213562373095`), false)
	wantBool(t, run(t, in, src, `=41646+0.666666666666667>=41646.6666666667`), true)
	wantBool(t, run(t, in, src, `=41646+0.666666666666667>41646.6666666667`), false)
}

// TEXT accepts Excel's "e"/"eeee" alternate year token and rejects unquoted
// "n" runs (#VALUE!), matching real Excel.
func TestTextYearTokenAndInvalidToken(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantString(t, in, run(t, in, src, `=TEXT(41645,"e")`), "2014")
	wantString(t, in, run(t, in, src, `=TEXT(41645,"eeee")`), "2014")
	wantErr(t, run(t, in, src, `=TEXT(41645,"eeee.hh.nn ")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=TEXT(0.4,"n")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=TEXT(41645,"nn")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=TEXT(0.4,"hh.nn")`), cell.ErrValue)
	wantString(t, in, run(t, in, src, `=TEXT(0.4,"óó:pp:mm")`), "óó:pp:01")
	wantString(t, in, run(t, in, src, `=TEXT(0.4,"hh:mm")`), "09:36")
	wantString(t, in, run(t, in, src, `=TEXT(41645,"yyyy-mm-dd")`), "2014-01-06")
	// Scientific formats keep their E+ exponent placeholders.
	wantString(t, in, run(t, in, src, `=TEXT(41645,"0.00E+00")`), "4.16E+04")
}
