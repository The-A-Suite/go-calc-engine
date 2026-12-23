package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestUX4TextCalendarSystems(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	cases := []struct {
		formula string
		want    string
	}{
		{`=TEXT(45292,"[$-1070000]yyyy-mm-dd")`, "1445-06-19"},
		{`=TEXT(45292,"[$-1070000]d mmmm yyyy")`, "19 Jumada al-thani 1445"},
		{`=TEXT(45292,"[$-41E]yyyy-mm-dd")`, "2567-01-01"},
		{`=TEXT(45292,"[$-41E]mmmm")`, "มกราคม"},
		{`=TEXT(45292,"[$-411]ggge""年""m""月""d""日""")`, "令和6年1月1日"},
		{`=TEXT(45292,"[$-419]mmmm")`, "январь"},
		{`=TEXT(45292,"[$-01040404]yyyy-mm-dd")`, "113-01-01"},
		{`=TEXT(45292,"[$-01050412]yyyy-mm-dd")`, "4357-01-01"},
		{`=TEXT(45292,"[$-0108040D]d mmmm yyyy")`, "20 טבת 5784"},
		{`=TEXT(45292,"B2yyyy-mm-dd")`, "1445-06-19"},
	}
	for _, tc := range cases {
		wantString(t, in, run(t, in, src, tc.formula), tc.want)
	}
	wantErr(t, run(t, in, src, `=TEXT(45292,"[$-1080000]yyyy")`), cell.ErrValue)
}
