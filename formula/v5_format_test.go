package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestTextLocaleTagsAndCalendarErrors(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantString(t, in, run(t, in, src, `=TEXT(45292,"[$-411]aaaa")`), "月曜日")
	wantString(t, in, run(t, in, src, `=TEXT(45292,"[$-804]aaa")`), "一")
	wantString(t, in, run(t, in, src, `=TEXT(45292,"[$-1010411]ggge-m-d")`), "令和6-1-1")
	wantString(t, in, run(t, in, src, `=TEXT(45292,"[$-1070000]yyyy")`), "1445")
	wantErr(t, run(t, in, src, `=TEXT(45292,"[$-1080000]yyyy")`), cell.ErrValue)
}
