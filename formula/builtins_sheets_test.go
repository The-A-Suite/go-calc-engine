package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestSheetsRegexFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantBool(t, run(t, in, src, `=REGEXMATCH("abc123","\d+")`), true)
	wantBool(t, run(t, in, src, `=REGEXMATCH("abc","\d+")`), false)
	wantBool(t, run(t, in, src, `=REGEXMATCH("PINE","(?i)pine")`), true)
	wantErr(t, run(t, in, src, `=REGEXMATCH(123,"1")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=REGEXMATCH("a","(")`), cell.ErrValue)

	wantString(t, in, run(t, in, src, `=REGEXEXTRACT("abc123def","\d+")`), "123")
	wantString(t, in, run(t, in, src, `=REGEXEXTRACT("abc123def","([a-z]+)(\d+)")`), "abc")
	wantErr(t, run(t, in, src, `=REGEXEXTRACT("abc","\d+")`), cell.ErrNA)

	vm, v := evalRaw(t, in, src, `=REGEXEXTRACT("abc123def","([a-z]+)(\d+)")`)
	arr := vm.ArrayMatrixOf(v.Val)
	if arr == nil || arr.Rows != 1 || arr.Cols != 2 {
		t.Fatalf("REGEXEXTRACT groups = %+v", v)
	}
	if vm.resolve(arr.Data[0].Handle) != "abc" || vm.resolve(arr.Data[1].Handle) != "123" {
		t.Fatalf("REGEXEXTRACT groups = %q, %q", vm.resolve(arr.Data[0].Handle), vm.resolve(arr.Data[1].Handle))
	}
	// One capture group returns a scalar, not a one-cell array.
	wantString(t, in, run(t, in, src, `=REGEXEXTRACT("id=42","id=(\d+)")`), "42")

	wantString(t, in, run(t, in, src, `=REGEXREPLACE("a1b2","\d","X")`), "aXbX")
	wantString(t, in, run(t, in, src, `=REGEXREPLACE("John Smith","(\w+) (\w+)","$2, $1")`), "Smith, John")
	wantErr(t, run(t, in, src, `=REGEXREPLACE("a","(","X")`), cell.ErrValue)

	// Regex functions element-wise lift over arrays like other scalar built-ins.
	rangeSrc := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewString(in.Intern("a1")),
		cell.MakeCoord(0, 1, 0): cell.NewString(in.Intern("bb")),
	}
	vm2, v2 := evalRaw(t, in, rangeSrc, `=REGEXMATCH(A1:A2,"\d")`)
	arr2 := vm2.ArrayMatrixOf(v2.Val)
	if arr2 == nil || arr2.Rows != 2 || arr2.Cols != 1 || !arr2.Data[0].Bool || arr2.Data[1].Bool {
		t.Fatalf("lifted REGEXMATCH = %+v", arr2)
	}
}

func TestSheetsArrayCompatibilityFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3),
		cell.MakeCoord(0, 0, 1): cell.NewNumber(4),
		cell.MakeCoord(0, 1, 1): cell.NewNumber(5),
		cell.MakeCoord(0, 2, 1): cell.NewNumber(6),
	}
	wantArrayNums(t, evalArray(t, in, src, "=ARRAYFORMULA(A1:A3)"), 3, 1, []float64{1, 2, 3})
	wantArrayNums(t, evalArray(t, in, src, "=ARRAYFORMULA(A1:A3*2)"), 3, 1, []float64{2, 4, 6})
	wantArrayNums(t, evalArray(t, in, src, "=ARRAY_CONSTRAIN(A1:B3,2,1)"), 2, 1, []float64{1, 2})
	wantArrayNums(t, evalArray(t, in, src, "=ARRAY_CONSTRAIN(A1:B3,10,10)"), 3, 2, []float64{1, 4, 2, 5, 3, 6})
	wantArrayNums(t, evalArray(t, in, src, "=FLATTEN(A1:B2)"), 4, 1, []float64{1, 4, 2, 5})
	wantErr(t, run(t, in, src, "=ARRAY_CONSTRAIN(A1:B3,0,1)"), cell.ErrValue)
}

func TestSheetsSplitJoinAndSortN(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	vm, v := evalRaw(t, in, src, `=SPLIT("a,b,,c",",",TRUE,FALSE)`)
	arr := vm.ArrayMatrixOf(v.Val)
	if arr == nil || arr.Rows != 1 || arr.Cols != 4 {
		t.Fatalf("SPLIT array = %+v", arr)
	}
	want := []string{"a", "b", "", "c"}
	for i, w := range want {
		if vm.resolve(arr.Data[i].Handle) != w {
			t.Errorf("SPLIT[%d] = %q, want %q", i, vm.resolve(arr.Data[i].Handle), w)
		}
	}
	vm, v = evalRaw(t, in, src, `=SPLIT("a,b,,c",",")`)
	arr = vm.ArrayMatrixOf(v.Val)
	if arr == nil || arr.Rows != 1 || arr.Cols != 3 || vm.resolve(arr.Data[0].Handle) != "a" || vm.resolve(arr.Data[2].Handle) != "c" {
		t.Fatalf("SPLIT default remove-empty = %+v", arr)
	}
	vm, v = evalRaw(t, in, src, `=SPLIT("a--b--c","--",FALSE)`)
	arr = vm.ArrayMatrixOf(v.Val)
	if arr == nil || arr.Cols != 3 || vm.resolve(arr.Data[1].Handle) != "b" {
		t.Fatalf("SPLIT whole delimiter = %+v", arr)
	}

	wantString(t, in, run(t, in, src, `=JOIN("-",A1:A3)`), "--")
	joinSrc := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewString(in.Intern("x")),
		cell.MakeCoord(0, 1, 0): cell.NewString(in.Intern("y")),
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3),
	}
	wantString(t, in, run(t, in, joinSrc, `=JOIN("-",A1:A3)`), "x-y-3")

	// Rows: [a,3], [b,1], [c,2], [d,1]
	sortSrc := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewString(in.Intern("a")),
		cell.MakeCoord(0, 0, 1): cell.NewNumber(3),
		cell.MakeCoord(0, 1, 0): cell.NewString(in.Intern("b")),
		cell.MakeCoord(0, 1, 1): cell.NewNumber(1),
		cell.MakeCoord(0, 2, 0): cell.NewString(in.Intern("c")),
		cell.MakeCoord(0, 2, 1): cell.NewNumber(2),
		cell.MakeCoord(0, 3, 0): cell.NewString(in.Intern("d")),
		cell.MakeCoord(0, 3, 1): cell.NewNumber(1),
	}
	vm, v = evalRaw(t, in, sortSrc, "=SORTN(A1:B4,2,0,2,TRUE)")
	arr = vm.ArrayMatrixOf(v.Val)
	if arr == nil || arr.Rows != 2 || arr.Cols != 2 || vm.resolve(arr.Data[0].Handle) != "b" || vm.resolve(arr.Data[2].Handle) != "d" {
		t.Fatalf("SORTN mode 0 = %+v", arr)
	}
	vm, v = evalRaw(t, in, sortSrc, "=SORTN(A1:B4,1,1,2,TRUE)")
	arr = vm.ArrayMatrixOf(v.Val)
	if arr == nil || arr.Rows != 2 || vm.resolve(arr.Data[0].Handle) != "b" || vm.resolve(arr.Data[2].Handle) != "d" {
		t.Fatalf("SORTN mode 1 ties = %+v", arr)
	}
	vm, v = evalRaw(t, in, sortSrc, "=SORTN(A1:B4,2,2,2,TRUE)")
	arr = vm.ArrayMatrixOf(v.Val)
	if arr == nil || arr.Rows != 2 || vm.resolve(arr.Data[0].Handle) != "b" || vm.resolve(arr.Data[2].Handle) != "d" {
		t.Fatalf("SORTN mode 2 = %+v", arr)
	}
	dupSrc := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewString(in.Intern("a")),
		cell.MakeCoord(0, 0, 1): cell.NewNumber(1),
		cell.MakeCoord(0, 1, 0): cell.NewString(in.Intern("a")),
		cell.MakeCoord(0, 1, 1): cell.NewNumber(1),
		cell.MakeCoord(0, 2, 0): cell.NewString(in.Intern("b")),
		cell.MakeCoord(0, 2, 1): cell.NewNumber(2),
	}
	vm, v = evalRaw(t, in, dupSrc, "=SORTN(A1:B3,2,2,2,TRUE)")
	arr = vm.ArrayMatrixOf(v.Val)
	if arr == nil || arr.Rows != 2 || vm.resolve(arr.Data[0].Handle) != "a" || vm.resolve(arr.Data[2].Handle) != "b" {
		t.Fatalf("SORTN mode 2 exact duplicate = %+v", arr)
	}
	wantErr(t, run(t, in, sortSrc, "=SORTN(A1:B4,0)"), cell.ErrValue)
}

func TestSheetsCountUniqueAndWeightedAverage(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),
		cell.MakeCoord(0, 2, 0): cell.NewNumber(2),
		cell.MakeCoord(0, 3, 0): cell.NewString(in.Intern("X")),
		cell.MakeCoord(0, 4, 0): cell.NewString(in.Intern("x")),
	}
	wantNum(t, run(t, in, src, "=COUNTUNIQUE(A1:A5)"), 3)
	wantNum(t, run(t, in, src, "=COUNTUNIQUE(A1:A5,\"y\")"), 4)

	ifSrc := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewString(in.Intern("Widget")),
		cell.MakeCoord(0, 1, 0): cell.NewString(in.Intern("Widget")),
		cell.MakeCoord(0, 2, 0): cell.NewString(in.Intern("Gadget")),
		cell.MakeCoord(0, 3, 0): cell.NewString(in.Intern("Widget")),
		cell.MakeCoord(0, 0, 1): cell.NewString(in.Intern("East")),
		cell.MakeCoord(0, 1, 1): cell.NewString(in.Intern("East")),
		cell.MakeCoord(0, 2, 1): cell.NewString(in.Intern("East")),
		cell.MakeCoord(0, 3, 1): cell.NewString(in.Intern("West")),
	}
	wantNum(t, run(t, in, ifSrc, "=COUNTUNIQUEIFS(A1:A4,B1:B4,\"East\")"), 2)
	wantNum(t, run(t, in, ifSrc, "=COUNTUNIQUEIFS(A1:A4,B1:B4,\"West\")"), 1)

	wantNum(t, run(t, in, mapSource{}, "=AVERAGE.WEIGHTED({10,20},{1,3})"), 17.5)
	wantNum(t, run(t, in, mapSource{}, "=AVERAGE.WEIGHTED({10},{1},{20},{3})"), 17.5)
	wantErr(t, run(t, in, mapSource{}, "=AVERAGE.WEIGHTED({10,20},{1})"), cell.ErrValue)
	wantErr(t, run(t, in, mapSource{}, "=AVERAGE.WEIGHTED({10},{0})"), cell.ErrDiv0)
}

func TestSheetsConversionAndValidationFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantString(t, in, run(t, in, src, "=TO_TEXT(42)"), "42")
	wantString(t, in, run(t, in, src, "=TO_TEXT(TRUE)"), "TRUE")
	wantString(t, in, run(t, in, src, `=TO_TEXT("hi")`), "hi")
	wantNum(t, run(t, in, src, "=TO_PURE_NUMBER(12.5)"), 12.5)
	wantNum(t, run(t, in, src, "=TO_PERCENT(0.25)"), 0.25)
	wantNum(t, run(t, in, src, "=TO_DOLLARS(15)"), 15)
	wantNum(t, run(t, in, src, "=TO_DATE(45292)"), 45292)
	wantString(t, in, run(t, in, src, `=TO_PURE_NUMBER("text")`), "text")

	wantBool(t, run(t, in, src, `=ISEMAIL("a@example.com")`), true)
	wantBool(t, run(t, in, src, `=ISEMAIL("Name <a@example.com>")`), false)
	wantBool(t, run(t, in, src, `=ISEMAIL("not-an-email")`), false)
	wantBool(t, run(t, in, src, `=ISURL("https://example.com/path?q=1")`), true)
	wantBool(t, run(t, in, src, `=ISURL("example.com")`), false)
	wantBool(t, run(t, in, src, `=ISURL("https://example.com/a b")`), false)
}
