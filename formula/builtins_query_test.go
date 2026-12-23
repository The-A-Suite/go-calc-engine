package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func queryTestSource(in *intern.Interner) mapSource {
	src := mapSource{}
	putS := func(r, c uint32, s string) {
		src[cell.MakeCoord(0, r, c)] = cell.NewString(in.Intern(s))
	}
	putN := func(r, c uint32, n float64) {
		src[cell.MakeCoord(0, r, c)] = cell.NewNumber(n)
	}
	putS(0, 0, "Region")
	putS(0, 1, "Product")
	putS(0, 2, "Sales")
	putS(1, 0, "East")
	putS(1, 1, "Widget")
	putN(1, 2, 100)
	putS(2, 0, "East")
	putS(2, 1, "Gadget")
	putN(2, 2, 50)
	putS(3, 0, "West")
	putS(3, 1, "Widget")
	putN(3, 2, 200)
	putS(4, 0, "West")
	putS(4, 1, "Gadget")
	putN(4, 2, 20)
	return src
}

func queryArray(t *testing.T, in *intern.Interner, src CellSource, f string) (*VM, *ArrayMatrix) {
	t.Helper()
	vm, v := evalRaw(t, in, src, f)
	if v.Ref != nil || v.Val.Type != cell.TypeArray {
		t.Fatalf("%q did not produce an array: %+v", f, v)
	}
	arr := vm.ArrayMatrixOf(v.Val)
	if arr == nil {
		t.Fatalf("%q produced an invalid array", f)
	}
	return vm, arr
}

func queryStr(t *testing.T, vm *VM, arr *ArrayMatrix, r, c int) string {
	t.Helper()
	v := arr.Data[r*arr.Cols+c]
	if v.Type != cell.TypeString {
		t.Fatalf("cell(%d,%d) = %+v, want string", r, c, v)
	}
	return vm.resolve(v.Handle)
}

func queryNum(t *testing.T, arr *ArrayMatrix, r, c int) float64 {
	t.Helper()
	v := arr.Data[r*arr.Cols+c]
	if v.Type != cell.TypeNumber {
		t.Fatalf("cell(%d,%d) = %+v, want number", r, c, v)
	}
	return v.Num
}

func TestQuerySelectWhereOrderLimit(t *testing.T) {
	in := intern.New()
	src := queryTestSource(in)

	vm, arr := queryArray(t, in, src, `=QUERY(A1:C5,"select A, C where C > 60 order by C desc",1)`)
	if arr.Rows != 3 || arr.Cols != 2 {
		t.Fatalf("dims = %dx%d", arr.Rows, arr.Cols)
	}
	if queryStr(t, vm, arr, 0, 0) != "Region" || queryStr(t, vm, arr, 0, 1) != "Sales" {
		t.Fatalf("labels = %q %q", queryStr(t, vm, arr, 0, 0), queryStr(t, vm, arr, 0, 1))
	}
	if queryStr(t, vm, arr, 1, 0) != "West" || queryNum(t, arr, 1, 1) != 200 {
		t.Fatalf("row1 = %q %v", queryStr(t, vm, arr, 1, 0), queryNum(t, arr, 1, 1))
	}
	if queryStr(t, vm, arr, 2, 0) != "East" || queryNum(t, arr, 2, 1) != 100 {
		t.Fatalf("row2 = %q %v", queryStr(t, vm, arr, 2, 0), queryNum(t, arr, 2, 1))
	}

	vm, arr = queryArray(t, in, src, `=QUERY(A1:C5,"select * where A = 'East' limit 1",1)`)
	if arr.Rows != 2 || arr.Cols != 3 {
		t.Fatalf("limit dims = %dx%d", arr.Rows, arr.Cols)
	}
	if queryStr(t, vm, arr, 1, 0) != "East" || queryStr(t, vm, arr, 1, 1) != "Widget" || queryNum(t, arr, 1, 2) != 100 {
		t.Fatalf("limit row = %q %q %v", queryStr(t, vm, arr, 1, 0), queryStr(t, vm, arr, 1, 1), queryNum(t, arr, 1, 2))
	}

	// Offset.
	vm, arr = queryArray(t, in, src, `=QUERY(A1:C5,"select A where A = 'East' order by C asc offset 1 limit 1",1)`)
	if arr.Rows != 2 || queryStr(t, vm, arr, 1, 0) != "East" {
		t.Fatalf("offset result = %+v", arr)
	}
	// Order C asc among East rows: Gadget 50 first, Widget 100 second; offset 1 -> Widget (same Region label).
}

func TestQueryAggregatesGroupByLabel(t *testing.T) {
	in := intern.New()
	src := queryTestSource(in)

	vm, arr := queryArray(t, in, src, `=QUERY(A1:C5,"select A as Region, sum(C) group by A order by sum(C) desc label sum(C) 'Total'",1)`)
	if arr.Rows != 3 || arr.Cols != 2 {
		t.Fatalf("group dims = %dx%d", arr.Rows, arr.Cols)
	}
	if queryStr(t, vm, arr, 0, 0) != "Region" || queryStr(t, vm, arr, 0, 1) != "Total" {
		t.Fatalf("group labels = %q %q", queryStr(t, vm, arr, 0, 0), queryStr(t, vm, arr, 0, 1))
	}
	if queryStr(t, vm, arr, 1, 0) != "West" || queryNum(t, arr, 1, 1) != 220 {
		t.Fatalf("group row1 = %q %v", queryStr(t, vm, arr, 1, 0), queryNum(t, arr, 1, 1))
	}
	if queryStr(t, vm, arr, 2, 0) != "East" || queryNum(t, arr, 2, 1) != 150 {
		t.Fatalf("group row2 = %q %v", queryStr(t, vm, arr, 2, 0), queryNum(t, arr, 2, 1))
	}

	vm, arr = queryArray(t, in, src, `=QUERY(A1:C5,"select A, sum(C), avg(C), count(C) group by A order by A",1)`)
	if arr.Rows != 3 || arr.Cols != 4 {
		t.Fatalf("agg dims = %dx%d", arr.Rows, arr.Cols)
	}
	if queryStr(t, vm, arr, 0, 0) != "Region" || queryStr(t, vm, arr, 0, 1) != "sum Sales" ||
		queryStr(t, vm, arr, 0, 2) != "avg Sales" || queryStr(t, vm, arr, 0, 3) != "count Sales" {
		t.Fatalf("agg labels = %q %q %q %q", queryStr(t, vm, arr, 0, 0), queryStr(t, vm, arr, 0, 1), queryStr(t, vm, arr, 0, 2), queryStr(t, vm, arr, 0, 3))
	}
	// East first.
	if queryStr(t, vm, arr, 1, 0) != "East" || queryNum(t, arr, 1, 1) != 150 || queryNum(t, arr, 1, 2) != 75 || queryNum(t, arr, 1, 3) != 2 {
		t.Fatalf("East aggs = %q %v %v %v", queryStr(t, vm, arr, 1, 0), queryNum(t, arr, 1, 1), queryNum(t, arr, 1, 2), queryNum(t, arr, 1, 3))
	}
	if queryStr(t, vm, arr, 2, 0) != "West" || queryNum(t, arr, 2, 1) != 220 || queryNum(t, arr, 2, 2) != 110 || queryNum(t, arr, 2, 3) != 2 {
		t.Fatalf("West aggs = %q %v %v %v", queryStr(t, vm, arr, 2, 0), queryNum(t, arr, 2, 1), queryNum(t, arr, 2, 2), queryNum(t, arr, 2, 3))
	}

	// Aggregate without GROUP BY.
	vm, arr = queryArray(t, in, src, `=QUERY(A1:C5,"select sum(C), count(C)",1)`)
	if arr.Rows != 2 || arr.Cols != 2 || queryNum(t, arr, 1, 0) != 370 || queryNum(t, arr, 1, 1) != 4 {
		t.Fatalf("global aggregate = %+v", arr)
	}
}

func TestQueryPivot(t *testing.T) {
	in := intern.New()
	src := queryTestSource(in)

	vm, arr := queryArray(t, in, src, `=QUERY(A1:C5,"select A, sum(C) group by A pivot B",1)`)
	if arr.Rows != 3 || arr.Cols != 3 {
		t.Fatalf("pivot dims = %dx%d", arr.Rows, arr.Cols)
	}
	if queryStr(t, vm, arr, 0, 0) != "Region" || queryStr(t, vm, arr, 0, 1) != "sum Sales Gadget" ||
		queryStr(t, vm, arr, 0, 2) != "sum Sales Widget" {
		t.Fatalf("pivot labels = %q %q %q", queryStr(t, vm, arr, 0, 0), queryStr(t, vm, arr, 0, 1), queryStr(t, vm, arr, 0, 2))
	}
	// Groups in first-seen order: East, West.
	if queryStr(t, vm, arr, 1, 0) != "East" || queryNum(t, arr, 1, 1) != 50 || queryNum(t, arr, 1, 2) != 100 {
		t.Fatalf("East pivot = %q %v %v", queryStr(t, vm, arr, 1, 0), queryNum(t, arr, 1, 1), queryNum(t, arr, 1, 2))
	}
	if queryStr(t, vm, arr, 2, 0) != "West" || queryNum(t, arr, 2, 1) != 20 || queryNum(t, arr, 2, 2) != 200 {
		t.Fatalf("West pivot = %q %v %v", queryStr(t, vm, arr, 2, 0), queryNum(t, arr, 2, 1), queryNum(t, arr, 2, 2))
	}
}

func TestQueryTextFunctionsAndErrors(t *testing.T) {
	in := intern.New()
	src := queryTestSource(in)

	vm, arr := queryArray(t, in, src, `=QUERY(A1:C5,"select upper(A), concat(A, '-', B) where C >= 100 order by C desc",1)`)
	if arr.Rows != 3 || arr.Cols != 2 {
		t.Fatalf("fn dims = %dx%d", arr.Rows, arr.Cols)
	}
	if queryStr(t, vm, arr, 1, 0) != "WEST" || queryStr(t, vm, arr, 1, 1) != "West-Widget" {
		t.Fatalf("fn row1 = %q %q", queryStr(t, vm, arr, 1, 0), queryStr(t, vm, arr, 1, 1))
	}
	if queryStr(t, vm, arr, 2, 0) != "EAST" || queryStr(t, vm, arr, 2, 1) != "East-Widget" {
		t.Fatalf("fn row2 = %q %q", queryStr(t, vm, arr, 2, 0), queryStr(t, vm, arr, 2, 1))
	}

	vm, arr = queryArray(t, in, src, `=QUERY(A1:C5,"select B where A contains 'ea'",1)`)
	if arr.Rows != 3 || queryStr(t, vm, arr, 1, 0) != "Widget" || queryStr(t, vm, arr, 2, 0) != "Gadget" {
		t.Fatalf("contains result = %+v", arr)
	}

	vm, arr = queryArray(t, in, src, `=QUERY(A1:C5,"select A where C matches '^[12]00$' order by A",1)`)
	if arr.Rows != 3 || queryStr(t, vm, arr, 1, 0) != "East" || queryStr(t, vm, arr, 2, 0) != "West" {
		t.Fatalf("matches result = %+v", arr)
	}

	// Header names work as column identifiers when headers=1.
	vm, arr = queryArray(t, in, src, `=QUERY(A1:C5,"select Region, Sales where Sales > 150",1)`)
	if arr.Rows != 2 || queryStr(t, vm, arr, 1, 0) != "West" || queryNum(t, arr, 1, 1) != 200 {
		t.Fatalf("header-name query = %+v", arr)
	}

	// Omitted headers guesses a single header row for this data.
	vm, arr = queryArray(t, in, src, `=QUERY(A1:C5,"select A where C > 150")`)
	if arr.Rows != 2 || queryStr(t, vm, arr, 1, 0) != "West" {
		t.Fatalf("guessed-header query = %+v", arr)
	}

	// Empty output yields #N/A; invalid query yields #VALUE!.
	wantErr(t, run(t, in, src, `=QUERY(A1:C5,"select A where C > 1000",1)`), cell.ErrNA)
	wantErr(t, run(t, in, src, `=QUERY(A1:C5,"bogus clause",1)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=QUERY(A1:C5,"select A where",1)`), cell.ErrValue)
}
