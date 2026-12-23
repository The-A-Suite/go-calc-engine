package columnar

import (
	"math"
	"testing"
)

func TestBuildersAndColumnAccess(t *testing.T) {
	nb := NewNumberBuilder("Amount")
	nb.AppendNumber(10)
	nb.AppendNull()
	nb.AppendNumber(20)
	nc := nb.Build()
	if nc.Name() != "Amount" || nc.Kind() != KindNumber || nc.Len() != 3 || nc.NullCount() != 1 || nc.Count() != 2 {
		t.Fatalf("number column metadata = %+v", nc)
	}
	if v, ok := nc.Number(0); !ok || v != 10 {
		t.Errorf("Number(0) = %v,%v", v, ok)
	}
	if _, ok := nc.Number(1); ok || !nc.IsNull(1) {
		t.Errorf("row 1 should be null")
	}
	if _, ok := nc.Number(3); ok {
		t.Errorf("out-of-range Number should fail")
	}
	if _, ok := nc.Bool(0); ok {
		t.Errorf("Number column Bool should fail")
	}

	bb := NewBoolBuilder("Active")
	bb.AppendBool(true)
	bb.AppendNull()
	bc := bb.Build()
	if v, ok := bc.Bool(0); !ok || !v {
		t.Errorf("Bool(0) = %v,%v", v, ok)
	}
	if _, ok := bc.Bool(1); ok {
		t.Errorf("Bool(1) should be null")
	}

	sb := NewStringBuilder("Name")
	sb.AppendString("alpha")
	sb.AppendNull()
	sb.AppendString("")
	sc := sb.Build()
	if v, ok := sc.String(0); !ok || v != "alpha" {
		t.Errorf("String(0) = %q,%v", v, ok)
	}
	if v, ok := sc.String(1); ok {
		t.Errorf("String(1) should be null, got %q", v)
	}
	if v, ok := sc.String(2); !ok || v != "" {
		t.Errorf("String(2) = %q,%v, want non-null empty", v, ok)
	}

	allNull := NewNumberBuilder("Empty").Build()
	if allNull.Len() != 0 || allNull.NullCount() != 0 {
		t.Errorf("empty column = %+v", allNull)
	}
	if !allNull.IsNull(0) {
		t.Errorf("out-of-range IsNull should be true")
	}
	nulls := NewStringBuilder("Nulls")
	nulls.AppendNull()
	nulls.AppendNull()
	nc2 := nulls.Build()
	if nc2.NullCount() != 2 || nc2.Count() != 0 || !nc2.IsNull(1) {
		t.Errorf("all-null column = %+v", nc2)
	}
}

func TestTableValidationSelectFilterTakeSort(t *testing.T) {
	nb := NewNumberBuilder("Value")
	nb.AppendNumber(3)
	nb.AppendNull()
	nb.AppendNumber(1)
	nb.AppendNumber(2)
	value := nb.Build()
	sb := NewStringBuilder("Name")
	sb.AppendString("c")
	sb.AppendNull()
	sb.AppendString("a")
	sb.AppendString("b")
	name := sb.Build()

	if _, err := NewTable("t", value); err != nil {
		t.Fatal(err)
	}
	if _, err := NewTable("t"); err == nil {
		t.Error("empty table should fail")
	}
	if _, err := NewTable("t", value, NewStringBuilder("Value").Build()); err == nil {
		t.Error("duplicate column should fail")
	}
	short := NewNumberBuilder("Short")
	short.AppendNumber(1)
	if _, err := NewTable("t", value, short.Build()); err == nil {
		t.Error("mismatched lengths should fail")
	}

	tbl, err := NewTable("people", value, name)
	if err != nil {
		t.Fatal(err)
	}
	if tbl.Name() != "people" || tbl.Len() != 4 || tbl.NumColumns() != 2 {
		t.Fatalf("table metadata = %+v", tbl)
	}
	if got := tbl.Names(); len(got) != 2 || got[0] != "Value" || got[1] != "Name" {
		t.Errorf("Names = %v", got)
	}
	sel, err := tbl.Select("Name")
	if err != nil || sel.NumColumns() != 1 || sel.Columns()[0].Name() != "Name" {
		t.Errorf("Select = %+v, %v", sel, err)
	}
	if _, err := tbl.Select("Missing"); err == nil {
		t.Error("Select unknown action should fail")
	}

	filtered := tbl.Filter(func(row int) bool {
		v, ok := tbl.Columns()[0].Number(row)
		return ok && v >= 2
	})
	if filtered.Len() != 2 {
		t.Fatalf("filtered len = %d, want 2", filtered.Len())
	}
	if v, _ := filtered.Columns()[0].Number(0); v != 3 {
		t.Errorf("filtered[0] = %v, want 3", v)
	}
	if v, _ := filtered.Columns()[0].Number(1); v != 2 {
		t.Errorf("filtered[1] = %v, want 2", v)
	}

	taken, err := tbl.Take([]int{2, 0, 2})
	if err != nil {
		t.Fatal(err)
	}
	if taken.Len() != 3 {
		t.Fatalf("taken len = %d", taken.Len())
	}
	if n, _ := taken.Columns()[1].String(0); n != "a" {
		t.Errorf("taken[0].Name = %q, want a", n)
	}
	if n, _ := taken.Columns()[1].String(2); n != "a" {
		t.Errorf("taken[2].Name = %q, want a", n)
	}
	if _, err := tbl.Take([]int{0, 4}); err == nil {
		t.Error("out-of-range Take should fail")
	}

	asc, err := tbl.SortBy("Value", false)
	if err != nil {
		t.Fatal(err)
	}
	var ascVals []float64
	var ascNulls int
	for i := 0; i < asc.Len(); i++ {
		if v, ok := asc.Columns()[0].Number(i); ok {
			ascVals = append(ascVals, v)
		} else {
			ascNulls++
		}
	}
	if len(ascVals) != 3 || ascVals[0] != 1 || ascVals[1] != 2 || ascVals[2] != 3 || ascNulls != 1 {
		t.Errorf("ascending values = %v nulls=%d", ascVals, ascNulls)
	}
	if !asc.Columns()[0].IsNull(3) {
		t.Errorf("null should sort last in ascending order")
	}

	desc, err := tbl.SortBy("Value", true)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := desc.Columns()[0].Number(0); v != 3 {
		t.Errorf("descending first = %v, want 3", v)
	}
	if !desc.Columns()[0].IsNull(3) {
		t.Errorf("null should sort last in descending order")
	}

	byName, err := tbl.SortBy("Name", false)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for i := 0; i < byName.Len(); i++ {
		if s, ok := byName.Columns()[1].String(i); ok {
			names = append(names, s)
		}
	}
	if len(names) != 3 || names[0] != "a" || names[1] != "b" || names[2] != "c" {
		t.Errorf("sorted names = %v", names)
	}
}

func TestColumnAggregates(t *testing.T) {
	b := NewNumberBuilder("x")
	b.AppendNumber(2)
	b.AppendNull()
	b.AppendNumber(4)
	b.AppendNumber(6)
	c := b.Build()
	if sum, ok := c.Sum(); !ok || sum != 12 {
		t.Errorf("Sum = %v,%v", sum, ok)
	}
	if min, ok := c.Min(); !ok || min != 2 {
		t.Errorf("Min = %v,%v", min, ok)
	}
	if max, ok := c.Max(); !ok || max != 6 {
		t.Errorf("Max = %v,%v", max, ok)
	}
	if mean, ok := c.Mean(); !ok || mean != 4 {
		t.Errorf("Mean = %v,%v", mean, ok)
	}
	if cnt := c.Count(); cnt != 3 {
		t.Errorf("Count = %d, want 3", cnt)
	}
	empty := NewNumberBuilder("e").Build()
	if _, ok := empty.Sum(); ok {
		t.Error("empty Sum should report no values")
	}
	if _, ok := empty.Min(); ok {
		t.Error("empty Min should report no values")
	}
	if _, ok := empty.Mean(); ok {
		t.Error("empty Mean should report no values")
	}
	sc := NewStringBuilder("s")
	sc.AppendString("a")
	if _, ok := sc.Build().Sum(); ok {
		t.Error("string Sum should report no values")
	}
}

func TestGroupBy(t *testing.T) {
	region := NewStringBuilder("Region")
	for _, s := range []string{"East", "West", "East", "West", "East"} {
		region.AppendString(s)
	}
	amount := NewNumberBuilder("Amount")
	amount.AppendNumber(10)
	amount.AppendNumber(20)
	amount.AppendNumber(5)
	amount.AppendNull()
	amount.AppendNumber(15)
	qty := NewNumberBuilder("Qty")
	for _, v := range []float64{1, 2, 3, 4, 5} {
		qty.AppendNumber(v)
	}
	tbl, err := NewTable("sales", region.Build(), amount.Build(), qty.Build())
	if err != nil {
		t.Fatal(err)
	}

	grouped, err := tbl.GroupBy([]string{"Region"}, []Aggregate{
		{Func: AggCount}, // row count
		{Func: AggCount, Column: "Amount"},
		{Func: AggSum, Column: "Amount"},
		{Func: AggMean, Column: "Amount"},
		{Func: AggMin, Column: "Qty"},
		{Func: AggMax, Column: "Qty"},
	})
	if err != nil {
		t.Fatalf("GroupBy: %v", err)
	}
	if grouped.Len() != 2 {
		t.Fatalf("group rows = %d, want 2", grouped.Len())
	}
	wantNames := []string{
		"Region", "count", "count_Amount", "sum_Amount", "mean_Amount",
		"min_Qty", "max_Qty",
	}
	if got := grouped.Names(); len(got) != len(wantNames) {
		t.Fatalf("columns = %v, want %v", got, wantNames)
	} else {
		for i := range wantNames {
			if got[i] != wantNames[i] {
				t.Fatalf("columns = %v, want %v", got, wantNames)
			}
		}
	}
	r, _ := grouped.Column("Region")
	if v, _ := r.String(0); v != "East" {
		t.Errorf("group[0] = %q, want East", v)
	}
	if v, _ := r.String(1); v != "West" {
		t.Errorf("group[1] = %q, want West", v)
	}
	check := func(colName string, group int, want float64) {
		t.Helper()
		c, ok := grouped.Column(colName)
		if !ok {
			t.Fatalf("missing %q", colName)
		}
		got, valid := c.Number(group)
		if !valid || math.Abs(got-want) > 1e-12 {
			t.Errorf("%s[%d] = %v,%v want %v", colName, group, got, valid, want)
		}
	}
	// East: rows 0,2,4 (count=3, amount sum=30, mean=10, qty min=1,max=5)
	check("count", 0, 3)
	check("count_Amount", 0, 3)
	check("sum_Amount", 0, 30)
	check("mean_Amount", 0, 10)
	check("min_Qty", 0, 1)
	check("max_Qty", 0, 5)
	// West: rows 1,3 (count=2, amount count=1, sum=20, mean=20, qty min=2,max=4)
	check("count", 1, 2)
	check("count_Amount", 1, 1)
	check("sum_Amount", 1, 20)
	check("mean_Amount", 1, 20)
	check("min_Qty", 1, 2)
	check("max_Qty", 1, 4)

	// Global aggregation over no keys: one group.
	global, err := tbl.GroupBy(nil, []Aggregate{{Column: "Amount", Func: AggSum, Name: "total"}})
	if err != nil {
		t.Fatal(err)
	}
	if global.Len() != 1 {
		t.Fatalf("global len = %d, want 1", global.Len())
	}
	if c, _ := global.Column("total"); func() bool { v, ok := c.Number(0); return ok && v == 50 }() == false {
		t.Errorf("global total != 50")
	}
	// Empty table with no keys produces no groups.
	empty, _ := NewTable("empty", NewNumberBuilder("x").Build())
	eg, err := empty.GroupBy(nil, []Aggregate{{Column: "x", Func: AggSum}})
	if err != nil || eg.Len() != 0 {
		t.Errorf("empty groupby = %v, %v", eg, err)
	}

	// Null group key stays grouped and preserved as null.
	keyNull := NewStringBuilder("K")
	keyNull.AppendString("a")
	keyNull.AppendNull()
	keyNull.AppendNull()
	val := NewNumberBuilder("V")
	val.AppendNumber(1)
	val.AppendNumber(2)
	val.AppendNumber(3)
	nt, err := NewTable("n", keyNull.Build(), val.Build())
	if err != nil {
		t.Fatal(err)
	}
	ng, err := nt.GroupBy([]string{"K"}, []Aggregate{{Column: "V", Func: AggSum}})
	if err != nil {
		t.Fatal(err)
	}
	if ng.Len() != 2 {
		t.Fatalf("null key groups = %d, want 2", ng.Len())
	}
	kc, _ := ng.Column("K")
	if s, ok := kc.String(1); ok || s != "" || !kc.IsNull(1) {
		t.Errorf("null key not preserved: %q ok=%v", s, ok)
	}
	if c, _ := ng.Column("sum_V"); func() bool { v, ok := c.Number(1); return ok && v == 5 }() == false {
		t.Errorf("null-key group sum should be 5")
	}

	// Error cases.
	if _, err := tbl.GroupBy([]string{"Missing"}, nil); err == nil {
		t.Error("unknown key should fail")
	}
	if _, err := tbl.GroupBy([]string{"Region", "Region"}, nil); err == nil {
		t.Error("duplicate key should fail")
	}
	if _, err := tbl.GroupBy([]string{"Region"}, []Aggregate{{Column: "Missing", Func: AggSum}}); err == nil {
		t.Error("unknown aggregate column should fail")
	}
	if _, err := tbl.GroupBy([]string{"Region"}, []Aggregate{{Column: "Region", Func: AggSum}}); err == nil {
		t.Error("non-numeric Sum should fail")
	}
	if _, err := tbl.GroupBy([]string{"Region"}, []Aggregate{{Column: "", Func: AggSum}}); err == nil {
		t.Error("Sum without column should fail")
	}
	if _, err := tbl.GroupBy([]string{"Region"}, []Aggregate{{Column: "Amount", Func: AggSum, Name: "Region"}}); err == nil {
		t.Error("aggregate name colliding with key should fail")
	}
}
