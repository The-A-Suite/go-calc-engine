package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

// evalRaw parses, compiles and executes a formula without scalarizing.
func evalRaw(t *testing.T, in *intern.Interner, src CellSource, f string) (*VM, Value) {
	t.Helper()
	n, err := Parse(f, 0)
	if err != nil {
		t.Fatalf("Parse(%q): %v", f, err)
	}
	p, err := Compile(n)
	if err != nil {
		t.Fatalf("Compile(%q): %v", f, err)
	}
	vm := NewVM(in, src)
	v, err := vm.RunRaw(p)
	if err != nil {
		t.Fatalf("RunRaw(%q): %v", f, err)
	}
	return vm, v
}

func evalArray(t *testing.T, in *intern.Interner, src CellSource, f string) *ArrayMatrix {
	t.Helper()
	vm, v := evalRaw(t, in, src, f)
	if v.Ref != nil || v.Val.Type != cell.TypeArray {
		t.Fatalf("%q did not produce an array: %+v", f, v)
	}
	arr := vm.ArrayMatrixOf(v.Val)
	if arr == nil {
		t.Fatalf("%q produced an invalid array handle", f)
	}
	return arr
}

func wantArrayNums(t *testing.T, arr *ArrayMatrix, wantRows, wantCols int, want []float64) {
	t.Helper()
	if arr.Rows != wantRows || arr.Cols != wantCols {
		t.Fatalf("array dims = %dx%d, want %dx%d", arr.Rows, arr.Cols, wantRows, wantCols)
	}
	if len(want) != len(arr.Data) {
		t.Fatalf("array has %d values, want %d", len(arr.Data), len(want))
	}
	for i, c := range arr.Data {
		if c.Type != cell.TypeNumber || c.Num != want[i] {
			t.Errorf("data[%d] = %+v, want %v", i, c, want[i])
		}
	}
}

func TestLetAndLambda(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=LET(x, 1, x)"), 1)
	wantNum(t, run(t, in, src, "=LET(x, 1, x, 2, x)"), 2)
	wantNum(t, run(t, in, src, "=LET(x, 2, y, x*3, x+y)"), 8)
	wantNum(t, run(t, in, src, "=LAMBDA(1)()"), 1)
	wantNum(t, run(t, in, src, "=LAMBDA(x, x*2)(21)"), 42)
	wantNum(t, run(t, in, src, "=LAMBDA(x, y, x+y)(2)(3)"), 5)
	wantNum(t, run(t, in, src, "=LET(x, 3, f, LAMBDA(y, x*y), f(4))"), 12)

	// Capture-by-value: inner shadowing does not mutate an existing closure.
	wantNum(t, run(t, in, src, "=LET(x, 1, LET(f, LAMBDA(x), LET(x, 2, f())))"), 1)

	// Optional parameters and ISOMITTED.
	wantNum(t, run(t, in, src, "=LAMBDA(x, [y], IF(ISOMITTED(y), x*2, x+y))(3)"), 6)
	wantNum(t, run(t, in, src, "=LAMBDA(x, [y], IF(ISOMITTED(y), x*2, x+y))(3, 4)"), 7)

	// Recursion through a LET binding.
	wantNum(t, run(t, in, src, "=LET(fact, LAMBDA(n, IF(n<=1, 1, n*fact(n-1))), fact(5))"), 120)

	// Tail-position recursion is trampolined and does not grow the Go stack.
	wantNum(t, run(t, in, src, "=LET(f, LAMBDA(n, acc, IF(n=0, acc, f(n-1, acc+n))), f(10000, 0))"), 50005000)
	// Runaway non-tail recursion is bounded by MaxLambdaRecursion.
	wantErr(t, run(t, in, src, "=LET(f, LAMBDA(n, 1+f(n)), f(0))"), cell.ErrNum)

	// A lambda parameter receives a range reference intact.
	rangeSrc := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3),
	}
	wantNum(t, run(t, in, rangeSrc, "=LET(f, LAMBDA(x, SUM(x)), f(A1:A3))"), 6)

	// Duplicate LAMBDA parameters are a compile error.
	n, err := Parse("=LAMBDA(x, x, x+1)", 0)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Compile(n); err == nil {
		t.Fatal("duplicate LAMBDA parameters should fail to compile")
	}
}

func TestLambdaNonTailRecursionDepth(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	// Deep non-tail recursion runs on the heap-backed call stack past the
	// parser nesting cap.
	wantNum(t, run(t, in, src, "=LET(f,LAMBDA(n,IF(n=0,0,1+f(n-1))),f(1000))"), 1000)
	// Excel's boundary: one-parameter recursion allows 5,460 levels and rejects
	// the next level with #NUM!.
	wantNum(t, run(t, in, src, "=LET(f,LAMBDA(n,IF(n=0,0,1+f(n-1))),f(5460))"), 5460)
	wantErr(t, run(t, in, src, "=LET(f,LAMBDA(n,IF(n=0,0,1+f(n-1))),f(5461))"), cell.ErrNum)
	// Each additional parameter reduces the boundary by one.
	wantNum(t, run(t, in, src, "=LET(f,LAMBDA(n,a,IF(n=0,a,0+f(n-1,a+1))),f(5459,0))"), 5459)
	wantErr(t, run(t, in, src, "=LET(f,LAMBDA(n,a,IF(n=0,a,0+f(n-1,a+1))),f(5460,0))"), cell.ErrNum)
}

func TestSequenceAndShaping(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	arr := evalArray(t, in, src, "=SEQUENCE(2,3)")
	wantArrayNums(t, arr, 2, 3, []float64{1, 2, 3, 4, 5, 6})

	arr = evalArray(t, in, src, "=SEQUENCE(5,1,10,-2)")
	wantArrayNums(t, arr, 5, 1, []float64{10, 8, 6, 4, 2})

	wantErr(t, run(t, in, src, "=SEQUENCE(0,1)"), cell.ErrCalc)
	wantErr(t, run(t, in, src, "=SEQUENCE(-1,1)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=SEQUENCE(100000,100000)"), cell.ErrNum)

	wantNum(t, run(t, in, src, "=ROWS(SEQUENCE(2,3))"), 2)
	wantNum(t, run(t, in, src, "=COLUMNS(SEQUENCE(2,3))"), 3)
}

func TestArrayShapingFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	// FILTER rows.
	arr := evalArray(t, in, src, `=FILTER({1;2;3;4}, {TRUE;FALSE;TRUE;FALSE})`)
	wantArrayNums(t, arr, 2, 1, []float64{1, 3})
	// FILTER columns.
	arr = evalArray(t, in, src, `=FILTER({1,2,3}, {TRUE,FALSE,TRUE})`)
	wantArrayNums(t, arr, 1, 2, []float64{1, 3})
	wantErr(t, run(t, in, src, `=FILTER({1;2}, {FALSE;FALSE})`), cell.ErrCalc)
	wantNum(t, run(t, in, src, `=INDEX(FILTER({1;2}, {FALSE;FALSE}, 99), 1, 1)`), 99)
	wantErr(t, run(t, in, src, `=FILTER({1;2}, {TRUE,FALSE})`), cell.ErrValue)

	// SORT / SORTBY.
	arr = evalArray(t, in, src, `=SORT({3;1;2})`)
	wantArrayNums(t, arr, 3, 1, []float64{1, 2, 3})
	arr = evalArray(t, in, src, `=SORT({3;1;2}, 1, -1)`)
	wantArrayNums(t, arr, 3, 1, []float64{3, 2, 1})
	arr = evalArray(t, in, src, `=SORTBY({"a";"b";"c"}, {2;3;1}, -1)`)
	if in.Get(arr.Data[0].Handle) != "b" || in.Get(arr.Data[2].Handle) != "c" {
		t.Errorf("SORTBY result = %+v", arr.Data)
	}

	// UNIQUE.
	arr = evalArray(t, in, src, `=UNIQUE({1;2;1;3;2})`)
	wantArrayNums(t, arr, 3, 1, []float64{1, 2, 3})
	arr = evalArray(t, in, src, `=UNIQUE({1;2;1;3;2}, FALSE, TRUE)`)
	wantArrayNums(t, arr, 1, 1, []float64{3})
	wantErr(t, run(t, in, src, `=UNIQUE({1;1}, FALSE, TRUE)`), cell.ErrCalc)

	// HSTACK / VSTACK.
	arr = evalArray(t, in, src, `=HSTACK({1;2}, {3})`)
	if arr.Rows != 2 || arr.Cols != 2 {
		t.Fatalf("HSTACK dims = %dx%d", arr.Rows, arr.Cols)
	}
	if arr.Data[3].Type != cell.TypeError || arr.Data[3].Err != cell.ErrNA {
		t.Errorf("HSTACK padded cell = %+v, want #N/A", arr.Data[3])
	}
	arr = evalArray(t, in, src, `=VSTACK({1,2}, {3})`)
	if arr.Rows != 2 || arr.Cols != 2 {
		t.Fatalf("VSTACK dims = %dx%d", arr.Rows, arr.Cols)
	}

	// TOCOL / TOROW.
	arr = evalArray(t, in, src, `=TOCOL({1,2;3,4})`)
	wantArrayNums(t, arr, 4, 1, []float64{1, 2, 3, 4})
	arr = evalArray(t, in, src, `=TOROW({1,2;3,4}, 0, TRUE)`)
	wantArrayNums(t, arr, 1, 4, []float64{1, 3, 2, 4})

	// WRAPROWS / WRAPCOLS.
	arr = evalArray(t, in, src, `=WRAPROWS({1,2,3,4,5}, 3, 0)`)
	wantArrayNums(t, arr, 2, 3, []float64{1, 2, 3, 4, 5, 0})
	arr = evalArray(t, in, src, `=WRAPCOLS({1,2,3,4,5}, 3, 0)`)
	wantArrayNums(t, arr, 3, 2, []float64{1, 4, 2, 5, 3, 0})

	// TAKE / DROP / EXPAND.
	arr = evalArray(t, in, src, `=TAKE({1,2;3,4;5,6}, -2, 1)`)
	wantArrayNums(t, arr, 2, 1, []float64{3, 5})
	arr = evalArray(t, in, src, `=DROP({1,2;3,4;5,6}, 1)`)
	wantArrayNums(t, arr, 2, 2, []float64{3, 4, 5, 6})
	arr = evalArray(t, in, src, `=EXPAND({1,2}, 2, 3, 0)`)
	wantArrayNums(t, arr, 2, 3, []float64{1, 2, 0, 0, 0, 0})

	// CHOOSECOLS / CHOOSEROWS.
	arr = evalArray(t, in, src, `=CHOOSECOLS({1,2,3;4,5,6}, 1, -1)`)
	wantArrayNums(t, arr, 2, 2, []float64{1, 3, 4, 6})
	arr = evalArray(t, in, src, `=CHOOSEROWS({1,2;3,4;5,6}, -1, 1)`)
	wantArrayNums(t, arr, 2, 2, []float64{5, 6, 1, 2})

	// MUNIT / TRANSPOSE remain array-aware.
	arr = evalArray(t, in, src, `=MUNIT(2)`)
	wantArrayNums(t, arr, 2, 2, []float64{1, 0, 0, 1})
}

func TestTextShapingFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	arr := evalArray(t, in, src, `=TEXTSPLIT("a,b;c,d", ",", ";")`)
	if arr.Rows != 2 || arr.Cols != 2 {
		t.Fatalf("TEXTSPLIT dims = %dx%d", arr.Rows, arr.Cols)
	}
	if in.Get(arr.Data[0].Handle) != "a" || in.Get(arr.Data[3].Handle) != "d" {
		t.Errorf("TEXTSPLIT = %+v", arr.Data)
	}
	arr = evalArray(t, in, src, `=TEXTSPLIT("a,,b", ",", , TRUE)`)
	if arr.Cols != 2 || in.Get(arr.Data[1].Handle) != "b" {
		t.Errorf("TEXTSPLIT ignore_empty = %+v", arr.Data)
	}

	v := run(t, in, src, `=TEXTBEFORE("one-two-three", "-", 2)`)
	if v.Type != cell.TypeString || in.Get(v.Handle) != "one-two" {
		t.Errorf("TEXTBEFORE = %+v", v)
	}
	v = run(t, in, src, `=TEXTAFTER("one-two-three", "-", -1)`)
	if v.Type != cell.TypeString || in.Get(v.Handle) != "three" {
		t.Errorf("TEXTAFTER = %+v", v)
	}
	wantErr(t, run(t, in, src, `=TEXTBEFORE("abc", "-")`), cell.ErrNA)
	v = run(t, in, src, `=TEXTBEFORE("abc", "-", 1, 0, FALSE, "none")`)
	if v.Type != cell.TypeString || in.Get(v.Handle) != "none" {
		t.Errorf("TEXTBEFORE if_not_found = %+v", v)
	}

	v = run(t, in, src, `=VALUETOTEXT("hi")`)
	if in.Get(v.Handle) != "hi" {
		t.Errorf("VALUETOTEXT concise = %q", in.Get(v.Handle))
	}
	v = run(t, in, src, `=VALUETOTEXT("hi", 1)`)
	if in.Get(v.Handle) != `"hi"` {
		t.Errorf("VALUETOTEXT strict = %q", in.Get(v.Handle))
	}
	v = run(t, in, src, `=ARRAYTOTEXT({1,2;3,4}, 1)`)
	if in.Get(v.Handle) != "{1,2;3,4}" {
		t.Errorf("ARRAYTOTEXT strict = %q", in.Get(v.Handle))
	}
	v = run(t, in, src, `=ARRAYTOTEXT({1,2;3,4})`)
	if in.Get(v.Handle) != "1, 2, 3, 4" {
		t.Errorf("ARRAYTOTEXT concise = %q", in.Get(v.Handle))
	}
}

func TestCombinators(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	arr := evalArray(t, in, src, `=MAP({1,2;3,4}, LAMBDA(x, x*10))`)
	wantArrayNums(t, arr, 2, 2, []float64{10, 20, 30, 40})

	arr = evalArray(t, in, src, `=MAP({1,2}, {10,20}, LAMBDA(a,b, a+b))`)
	wantArrayNums(t, arr, 1, 2, []float64{11, 22})

	wantNum(t, run(t, in, src, `=REDUCE(0, SEQUENCE(10), LAMBDA(a,b, a+b))`), 55)
	wantNum(t, run(t, in, src, `=REDUCE(, {1,2,3}, LAMBDA(a,b, a+b))`), 6)

	arr = evalArray(t, in, src, `=SCAN(0, {1;2;3}, LAMBDA(a,b, a+b))`)
	wantArrayNums(t, arr, 3, 1, []float64{1, 3, 6})
	arr = evalArray(t, in, src, `=SCAN(, {1;2;3}, LAMBDA(a,b, a+b))`)
	wantArrayNums(t, arr, 3, 1, []float64{1, 3, 6})

	arr = evalArray(t, in, src, `=BYROW({1,2;3,4}, LAMBDA(r, SUM(r)))`)
	wantArrayNums(t, arr, 2, 1, []float64{3, 7})
	arr = evalArray(t, in, src, `=BYCOL({1,2;3,4}, LAMBDA(c, SUM(c)))`)
	wantArrayNums(t, arr, 1, 2, []float64{4, 6})
	wantErr(t, run(t, in, src, `=BYROW({1,2;3,4}, LAMBDA(r, SEQUENCE(2)))`), cell.ErrCalc)

	arr = evalArray(t, in, src, `=MAKEARRAY(2,3, LAMBDA(r,c, r*10+c))`)
	wantArrayNums(t, arr, 2, 3, []float64{11, 12, 13, 21, 22, 23})
	wantErr(t, run(t, in, src, `=MAKEARRAY(0,3,LAMBDA(r,c,1))`), cell.ErrCalc)
}

func TestSpillRefOnArrayExpressions(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, `=SUM(SEQUENCE(3)#)`), 6)
	wantNum(t, run(t, in, src, `=SUM(FILTER({1;2;3;4}, {TRUE;FALSE;TRUE;FALSE})#)`), 4)
	wantNum(t, run(t, in, src, `=LET(x, SEQUENCE(3), SUM(x#))`), 6)
	wantNum(t, run(t, in, src, `=LET(x, SEQUENCE(3), ROWS(x#))`), 3)
	wantErr(t, run(t, in, src, `=42#`), cell.ErrRef)
}

func TestArrayCriteriaLifting(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, `=SUM(COUNTIF({1;2;3;4}, {">1","<3"}))`), 5)
	wantNum(t, run(t, in, src, `=INDEX(COUNTIF({1;2;3;4}, {"<=2",">2"}), 1, 2)`), 2)
	wantNum(t, run(t, in, src, `=SUM(SUMIF({1;2;3;4}, {1,3}, {10;20;30;40}))`), 40)
	wantNum(t, run(t, in, src, `=SUM(AVERAGEIF({1;2;3;4}, {1,3}, {10;20;30;40}))`), 40)
	wantNum(t, run(t, in, src, `=SUM(COUNTIFS({1;2;3;4}, {">1",">3"}, {1;2;3;4}, {"<4","<10"}))`), 3)
	wantNum(t, run(t, in, src, `=SUM(SUMIFS({10;20;30;40}, {1;2;3;4}, {">1",">3"}))`), 130)
	wantNum(t, run(t, in, src, `=SUM(AVERAGEIFS({10;20;30;40}, {1;2;3;4}, {">1",">3"}))`), 70)
	wantNum(t, run(t, in, src, `=SUM(MINIFS({10;20;30;40}, {1;2;3;4}, {">1",">3"}))`), 60)
	wantNum(t, run(t, in, src, `=SUM(MAXIFS({10;20;30;40}, {1;2;3;4}, {">1",">3"}))`), 80)

	// Criteria supplied by a multi-cell reference.
	refSrc := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3),
		cell.MakeCoord(0, 3, 0): cell.NewNumber(4),
		cell.MakeCoord(0, 0, 2): cell.NewString(in.Intern(">1")),
		cell.MakeCoord(0, 1, 2): cell.NewString(in.Intern("<3")),
	}
	wantNum(t, run(t, in, refSrc, `=SUM(COUNTIF(A1:A4, C1:C2))`), 5)

	arr := evalArray(t, in, src, `=COUNTIF({1;2;3;4}, {">1","<3"})`)
	wantArrayNums(t, arr, 1, 2, []float64{3, 2})
}

func TestRandArray(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	arr := evalArray(t, in, src, `=RANDARRAY(2,2)`)
	if arr.Rows != 2 || arr.Cols != 2 {
		t.Fatalf("RANDARRAY dims = %dx%d", arr.Rows, arr.Cols)
	}
	for _, c := range arr.Data {
		if c.Type != cell.TypeNumber || c.Num < 0 || c.Num >= 1 {
			t.Errorf("RANDARRAY element = %+v", c)
		}
	}
	arr = evalArray(t, in, src, `=RANDARRAY(3,1,1,5,TRUE)`)
	for _, c := range arr.Data {
		if c.Type != cell.TypeNumber || c.Num < 1 || c.Num > 5 || c.Num != float64(int(c.Num)) {
			t.Errorf("RANDARRAY whole element = %+v", c)
		}
	}
	wantErr(t, run(t, in, src, `=RANDARRAY(1,1,5,1)`), cell.ErrValue)
}

func TestReduceLargeSequence(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantNum(t, run(t, in, src, "=REDUCE(0, SEQUENCE(100000), LAMBDA(a,b,a+b))"), 5000050000)
}
