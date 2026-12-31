package formula

import (
	"math"
	"runtime"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestAggregateFunction(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1), // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2), // A2
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3), // A3
		cell.MakeCoord(0, 3, 0): cell.NewNumber(4), // A4
		cell.MakeCoord(0, 4, 0): cell.NewError(cell.ErrDiv0),
		cell.MakeCoord(0, 0, 2): cell.NewString(in.Intern("x")), // C1
	}

	wantNum(t, run(t, in, src, "=AGGREGATE(9,4,A1:A4)"), 10)
	wantNum(t, run(t, in, src, "=AGGREGATE(1,4,A1:A4)"), 2.5)
	wantNum(t, run(t, in, src, "=AGGREGATE(2,4,A1:A4)"), 4)
	wantNum(t, run(t, in, src, "=AGGREGATE(3,4,A1:A4)"), 4)
	wantNum(t, run(t, in, src, "=AGGREGATE(4,4,A1:A4)"), 4)
	wantNum(t, run(t, in, src, "=AGGREGATE(5,4,A1:A4)"), 1)
	wantNum(t, run(t, in, src, "=AGGREGATE(6,4,A1:A4)"), 24)
	wantApprox(t, run(t, in, src, "=AGGREGATE(7,4,A1:A4)"), math.Sqrt(5.0/3), 1e-12)
	wantApprox(t, run(t, in, src, "=AGGREGATE(8,4,A1:A4)"), math.Sqrt(1.25), 1e-12)
	wantNum(t, run(t, in, src, "=AGGREGATE(10,4,A1:A4)"), 5.0/3)
	wantNum(t, run(t, in, src, "=AGGREGATE(11,4,A1:A4)"), 1.25)
	wantNum(t, run(t, in, src, "=AGGREGATE(12,4,A1:A4)"), 2.5)
	wantNum(t, run(t, in, src, "=AGGREGATE(13,4,{1,2,2,3,3})"), 2)
	wantNum(t, run(t, in, src, "=AGGREGATE(2,4,A1:C1)"), 1)
	wantNum(t, run(t, in, src, "=AGGREGATE(3,4,A1:C1)"), 2)

	// Error handling options.
	wantErr(t, run(t, in, src, "=AGGREGATE(9,4,A1:A5)"), cell.ErrDiv0)
	wantNum(t, run(t, in, src, "=AGGREGATE(9,6,A1:A5)"), 10)
	wantNum(t, run(t, in, src, "=AGGREGATE(9,2,A1:A5)"), 10)

	// Array forms.
	wantNum(t, run(t, in, src, "=AGGREGATE(14,4,{1,2,3,4},2)"), 3)
	wantNum(t, run(t, in, src, "=AGGREGATE(15,4,{1,2,3,4},2)"), 2)
	wantNum(t, run(t, in, src, "=AGGREGATE(16,4,{1,2,3,4},0.5)"), 2.5)
	wantNum(t, run(t, in, src, "=AGGREGATE(17,4,{1,2,3,4},1)"), 1.75)
	wantNum(t, run(t, in, src, "=AGGREGATE(18,4,{1,2,3,4},0.5)"), 2.5)
	wantNum(t, run(t, in, src, "=AGGREGATE(19,4,{1,2,3,4},1)"), 1.25)

	// Validation errors.
	wantErr(t, run(t, in, src, "=AGGREGATE(0,4,A1:A4)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=AGGREGATE(9,8,A1:A4)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=AGGREGATE(14,4,{1,2,3})"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=AGGREGATE(14,4,{1,2,3},5)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=AGGREGATE(16,4,{1,2,3},1.5)"), cell.ErrNum)
}

func TestAggregateSkipsNested(t *testing.T) {
	in := intern.New()
	src := &metaSource{
		cells: mapSource{
			cell.MakeCoord(0, 0, 0): cell.NewNumber(1),  // A1
			cell.MakeCoord(0, 1, 0): cell.NewNumber(2),  // A2
			cell.MakeCoord(0, 2, 0): cell.NewNumber(3),  // A3
			cell.MakeCoord(0, 3, 0): cell.NewNumber(10), // A4
		},
		formulas: map[cell.Coord]string{
			cell.MakeCoord(0, 2, 0): "=SUBTOTAL(9,A1:A2)",
			cell.MakeCoord(0, 3, 0): "=_xlfn.AGGREGATE(9,4,A1:A2)",
		},
	}
	at := cell.MakeCoord(0, 0, 5) // F1

	wantNum(t, runMetaAt(t, in, src, at, "=AGGREGATE(9,0,A1:A4)"), 3)
	wantNum(t, runMetaAt(t, in, src, at, "=AGGREGATE(9,1,A1:A4)"), 3)
	wantNum(t, runMetaAt(t, in, src, at, "=AGGREGATE(9,4,A1:A4)"), 16)
	wantNum(t, runMetaAt(t, in, src, at, "=AGGREGATE(9,5,A1:A4)"), 16)
}

type aggregateResolverSource struct {
	cells mapSource
	flags map[cell.Coord]AggregateSet
}

func (s *aggregateResolverSource) CellAt(c cell.Coord) cell.CellValue {
	return s.cells.CellAt(c)
}

func (s *aggregateResolverSource) AggregateFormula(c cell.Coord) AggregateSet {
	return s.flags[c]
}

type visibilitySource struct {
	cells      mapSource
	hiddenRows map[uint32]bool
	hiddenCols map[uint32]bool
}

func (s *visibilitySource) CellAt(c cell.Coord) cell.CellValue { return s.cells.CellAt(c) }
func (s *visibilitySource) RowHidden(sheet uint16, row uint32) bool {
	return s.hiddenRows[row]
}
func (s *visibilitySource) ColHidden(sheet uint16, col uint32) bool {
	return s.hiddenCols[col]
}

type visibilityMetaSource struct {
	*metaSource
	hiddenRows map[uint32]bool
	hiddenCols map[uint32]bool
}

func (s *visibilityMetaSource) RowHidden(sheet uint16, row uint32) bool {
	return s.hiddenRows[row]
}
func (s *visibilityMetaSource) ColHidden(sheet uint16, col uint32) bool {
	return s.hiddenCols[col]
}

func TestAggregateNestedDetectionResolverAndText(t *testing.T) {
	in := intern.New()
	cells := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1), // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2), // A2
		cell.MakeCoord(0, 2, 0): cell.NewNumber(4), // A3 (SUBTOTAL value)
		cell.MakeCoord(0, 3, 0): cell.NewNumber(3), // A4 (AGGREGATE value)
	}
	at := cell.MakeCoord(0, 0, 5)

	flags := &aggregateResolverSource{
		cells: cells,
		flags: map[cell.Coord]AggregateSet{
			cell.MakeCoord(0, 2, 0): AggregateSubtotal,
			cell.MakeCoord(0, 3, 0): AggregateAggregate,
		},
	}
	vm := NewVM(in, flags)
	wantNum(t, runProgram(t, vm, mustProgram(t, "=AGGREGATE(9,0,A1:A4)")), 3)
	wantNum(t, runProgram(t, vm, mustProgram(t, "=AGGREGATE(9,4,A1:A4)")), 10)
	wantNum(t, runProgram(t, vm, mustProgram(t, "=SUBTOTAL(9,A1:A4)")), 6)

	meta := &metaSource{
		cells: cells,
		formulas: map[cell.Coord]string{
			cell.MakeCoord(0, 2, 0): "=1+SUBTOTAL(9,A1:A2)",
			cell.MakeCoord(0, 3, 0): "=IF(TRUE,_xlfn.AGGREGATE(9,4,A1:A2),0)",
		},
	}
	wantNum(t, runMetaAt(t, in, meta, at, "=AGGREGATE(9,0,A1:A4)"), 3)
	wantNum(t, runMetaAt(t, in, meta, at, "=AGGREGATE(9,4,A1:A4)"), 10)
	wantNum(t, runMetaAt(t, in, meta, at, "=SUBTOTAL(9,A1:A4)"), 6)

	if got := aggregateFormulaFromText(`="SUBTOTAL(9,A1:A2)"+1`); got != AggregateNone {
		t.Fatalf("string literal aggregate flags = %v, want none", got)
	}
	if got := aggregateFormulaFromText(`=1+SUBTOTAL(9,A1:A2)`); got != AggregateSubtotal {
		t.Fatalf("nested SUBTOTAL flags = %v, want subtotal", got)
	}
	if got := aggregateFormulaFromText(`=_xlfn._xlws.AGGREGATE(9,4,A1:A2)`); got != AggregateAggregate {
		t.Fatalf("prefixed AGGREGATE flags = %v, want aggregate", got)
	}
	if got := aggregateFormulaFromText(`=Sheet1!SUBTOTAL(1,A1:A2)`); got != AggregateNone {
		t.Fatalf("qualified name flags = %v, want none", got)
	}
}

func TestSubtotalAggregateVisibilityResolvers(t *testing.T) {
	in := intern.New()
	cells := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),   // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),   // A2 (hidden row)
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3),   // A3
		cell.MakeCoord(0, 0, 1): cell.NewNumber(10),  // B1 (hidden column)
		cell.MakeCoord(0, 0, 2): cell.NewNumber(100), // C1
	}
	hiddenRows := map[uint32]bool{1: true}
	hiddenCols := map[uint32]bool{1: true}
	src := &visibilitySource{cells: cells, hiddenRows: hiddenRows, hiddenCols: hiddenCols}
	vm := NewVM(in, src)
	wantNum(t, runProgram(t, vm, mustProgram(t, "=SUBTOTAL(109,A1:A3)")), 4)
	wantNum(t, runProgram(t, vm, mustProgram(t, "=SUBTOTAL(9,A1:A3)")), 6)
	wantNum(t, runProgram(t, vm, mustProgram(t, "=AGGREGATE(9,1,A1:A3)")), 4)
	wantNum(t, runProgram(t, vm, mustProgram(t, "=AGGREGATE(9,5,A1:A3)")), 4)
	wantNum(t, runProgram(t, vm, mustProgram(t, "=AGGREGATE(9,4,A1:A3)")), 6)
	wantNum(t, runProgram(t, vm, mustProgram(t, "=SUBTOTAL(109,A1:C1)")), 101)
	wantNum(t, runProgram(t, vm, mustProgram(t, "=AGGREGATE(9,1,A1:C1)")), 101)
	wantNum(t, runProgram(t, vm, mustProgram(t, "=AGGREGATE(9,0,A1:C1)")), 111)

	// VM-level visibility resolvers also work without source interfaces.
	plain := NewVM(in, cells)
	plain.SetRowVisibility(&visibilitySource{hiddenRows: hiddenRows})
	plain.SetColumnVisibility(&visibilitySource{hiddenCols: hiddenCols})
	wantNum(t, runProgram(t, plain, mustProgram(t, "=SUBTOTAL(109,A1:A3)")), 4)
	wantNum(t, runProgram(t, plain, mustProgram(t, "=AGGREGATE(9,1,A1:C1)")), 101)

	// Visibility and nested metadata can be supplied by the MetaResolver too.
	meta := &visibilityMetaSource{
		metaSource: &metaSource{cells: cells},
		hiddenRows: hiddenRows,
		hiddenCols: hiddenCols,
	}
	metaVM := NewVM(in, cells)
	metaVM.SetMeta(meta)
	wantNum(t, runProgram(t, metaVM, mustProgram(t, "=SUBTOTAL(109,A1:A3)")), 4)
	wantNum(t, runProgram(t, metaVM, mustProgram(t, "=AGGREGATE(9,1,A1:C1)")), 101)
}

func TestReferenceAndInfoHelpers(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(10), // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(20), // A2
		cell.MakeCoord(0, 2, 0): cell.NewNumber(30), // A3
		cell.MakeCoord(0, 1, 1): cell.NewNumber(99), // B2
	}

	wantBool(t, run(t, in, src, "=ISREF(A1)"), true)
	wantBool(t, run(t, in, src, "=ISREF(A1:B2)"), true)
	wantBool(t, run(t, in, src, "=ISREF(OFFSET(A1,0,0))"), true)
	wantBool(t, run(t, in, src, `=ISREF(INDIRECT("A1"))`), true)
	wantBool(t, run(t, in, src, "=ISREF(1)"), false)
	wantBool(t, run(t, in, src, "=ISREF(1+1)"), false)
	wantBool(t, run(t, in, src, `=ISREF("A1")`), false)
	wantBool(t, run(t, in, src, "=ISREF(#N/A)"), false)
	wantBool(t, run(t, in, src, "=ISREF(SUM(A1:A2))"), false)

	wantNum(t, run(t, in, src, "=AREAS(A1:B2)"), 1)
	wantNum(t, run(t, in, src, "=AREAS(A1)"), 1)
	wantNum(t, run(t, in, src, "=AREAS(OFFSET(A1,0,0,2,2))"), 1)
	wantErr(t, run(t, in, src, "=AREAS(1)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=AREAS(1/0)"), cell.ErrDiv0)

	atB2 := cell.MakeCoord(0, 1, 1)
	atC5 := cell.MakeCoord(0, 4, 2)
	atB1 := cell.MakeCoord(0, 0, 1)
	wantNum(t, runAt(t, in, src, atB2, "=SINGLE(A1:A3)"), 20)
	wantNum(t, runAt(t, in, src, atB1, "=SINGLE(A1:A3)"), 10)
	wantNum(t, runAt(t, in, src, atB2, "=SINGLE(A1:B2)"), 99)
	wantNum(t, runAt(t, in, src, atB2, "=SINGLE(A1)"), 10)
	wantNum(t, runAt(t, in, src, atB2, "=SINGLE(5)"), 5)
	wantString(t, in, runAt(t, in, src, atB2, `=SINGLE("hi")`), "hi")
	wantErr(t, runAt(t, in, src, atC5, "=SINGLE(A1:A3)"), cell.ErrValue)

	wantString(t, in, run(t, in, src, `=HYPERLINK("http://example.com")`), "http://example.com")
	wantString(t, in, run(t, in, src, `=HYPERLINK("http://example.com","Click")`), "Click")
	wantString(t, in, run(t, in, src, `=HYPERLINK("http://example.com",A1)`), "10")
	wantErr(t, run(t, in, src, `=HYPERLINK(1/0,"x")`), cell.ErrDiv0)
	wantErr(t, run(t, in, src, `=HYPERLINK("x",1/0)`), cell.ErrDiv0)
	// A blank link cell and numeric arguments render as text.
	wantString(t, in, run(t, in, src, `=HYPERLINK(Z9)`), "")
	wantString(t, in, run(t, in, src, `=HYPERLINK(123)`), "123")

	wantString(t, in, run(t, in, src, `=INFO("recalc")`), "Automatic")
	wantString(t, in, run(t, in, src, `=INFO("system")`), "pcdos")
	wantString(t, in, run(t, in, src, `=INFO("release")`), "16.0")
	wantString(t, in, run(t, in, src, `=INFO("origin")`), "$A$1")
	wantString(t, in, run(t, in, src, `=INFO("directory")`), "")
	wantString(t, in, run(t, in, src, `=INFO("osversion")`), runtime.GOOS)
	wantNum(t, run(t, in, src, `=INFO("numfile")`), 1)
	wantErr(t, run(t, in, src, `=INFO("bogus")`), cell.ErrValue)
	for _, kind := range []string{"memavail", "memused", "totmem"} {
		if v := run(t, in, src, `=INFO("`+kind+`")`); v.Type != cell.TypeNumber || v.Num < 0 {
			t.Errorf("INFO(%q) = %+v, want non-negative number", kind, v)
		}
	}

	meta := &metaSource{cells: src, sheetCount: 3}
	wantNum(t, runMetaAt(t, in, meta, atB2, `=INFO("numfile")`), 3)
}
