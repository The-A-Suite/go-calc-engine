package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

func TestRoundDirected(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, "=ROUNDUP(2.1,0)"), 3)
	wantNum(t, run(t, in, src, "=ROUNDUP(-2.1,0)"), -3)
	wantNum(t, run(t, in, src, "=ROUNDUP(1234,-2)"), 1300)
	wantNum(t, run(t, in, src, "=ROUNDDOWN(2.9,0)"), 2)
	wantNum(t, run(t, in, src, "=ROUNDDOWN(-2.9,0)"), -2)
	wantNum(t, run(t, in, src, "=ROUNDDOWN(1299,-2)"), 1200)
	wantNum(t, run(t, in, src, "=TRUNC(2.9)"), 2)
	wantNum(t, run(t, in, src, "=TRUNC(-2.9)"), -2)
	wantNum(t, run(t, in, src, "=TRUNC(1234,-2)"), 1200)
	wantNum(t, run(t, in, src, "=TRUNC(1.2345,2)"), 1.23)
}

func TestTextJoin(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewString(in.Intern("a")),
		cell.MakeCoord(0, 1, 0): cell.NewEmpty(),
		cell.MakeCoord(0, 2, 0): cell.NewString(in.Intern("b")),
	}

	wantString(t, in, run(t, in, src, `=TEXTJOIN(",",TRUE,"a","","b")`), "a,b")
	wantString(t, in, run(t, in, src, `=TEXTJOIN(",",FALSE,"a","","b")`), "a,,b")
	wantString(t, in, run(t, in, src, `=TEXTJOIN("-",TRUE,A1:A3)`), "a-b")
	wantString(t, in, run(t, in, src, `=TEXTJOIN("-",FALSE,A1:A3)`), "a--b")
	wantErr(t, run(t, in, src, `=TEXTJOIN(",",TRUE,1/0)`), cell.ErrDiv0)
}

func TestSubstitute(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantString(t, in, run(t, in, src, `=SUBSTITUTE("a-b-c","-","+")`), "a+b+c")
	wantString(t, in, run(t, in, src, `=SUBSTITUTE("a-b-c","-","+",2)`), "a-b+c")
	wantString(t, in, run(t, in, src, `=SUBSTITUTE("aaa","aa","X")`), "Xa")
	wantString(t, in, run(t, in, src, `=SUBSTITUTE("abc","","X")`), "abc")
	wantString(t, in, run(t, in, src, `=SUBSTITUTE("abc","x","y")`), "abc")
	wantErr(t, run(t, in, src, `=SUBSTITUTE("abc","a","b",0)`), cell.ErrValue)
}

func TestSearch(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, `=SEARCH("b","abc")`), 2)
	wantNum(t, run(t, in, src, `=SEARCH("B","abc")`), 2) // case-insensitive
	wantNum(t, run(t, in, src, `=SEARCH("a*c","abcdef")`), 1)
	wantNum(t, run(t, in, src, `=SEARCH("?b","abc")`), 1)
	wantNum(t, run(t, in, src, `=SEARCH("b","abc",2)`), 2)
	wantNum(t, run(t, in, src, `=SEARCH("","abc",2)`), 2)
	wantNum(t, run(t, in, src, `=SEARCH("b","😀b")`), 3) // emoji occupies two UTF-16 units
	wantNum(t, run(t, in, src, `=SEARCH("😀","a😀b")`), 2)
	wantErr(t, run(t, in, src, `=SEARCH("x","abc")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=SEARCH("b","abc",4)`), cell.ErrValue)
}

func TestValueLocale(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	runLocale := func(f string, loc format.InputLocale) cell.CellValue {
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
		vm.SetInputLocale(loc)
		v, err := vm.Run(p)
		if err != nil {
			t.Fatalf("Run(%q): %v", f, err)
		}
		return v
	}

	wantNum(t, runLocale(`=VALUE("1.234,5")`, format.InputDE), 1234.5)
	wantNum(t, runLocale(`=VALUE("1,234.5")`, format.InputEN), 1234.5)
	wantNum(t, runLocale(`=VALUE("1.234,5")`, format.InputEN), 1.2345)
}

func TestValue(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, run(t, in, src, `=VALUE("1234.5")`), 1234.5)
	wantNum(t, run(t, in, src, `=VALUE("1,234.50")`), 1234.5)
	wantNum(t, run(t, in, src, `=VALUE("$1,234.50")`), 1234.5)
	wantNum(t, run(t, in, src, `=VALUE("(1,234)")`), -1234)
	wantNum(t, run(t, in, src, `=VALUE("12%")`), 0.12)
	wantNum(t, run(t, in, src, `=VALUE("2024-01-01")`), 45292)
	wantNum(t, run(t, in, src, `=VALUE("1/1/2024")`), 45292)
	wantNum(t, run(t, in, src, `=VALUE("12:00")`), 0.5)
	wantNum(t, run(t, in, src, `=VALUE("2024-01-01 12:00")`), 45292.5)
	wantNum(t, run(t, in, src, `=VALUE("1:00 PM")`), 13.0/24.0)
	wantNum(t, run(t, in, src, "=VALUE(10)"), 10)

	wantErr(t, run(t, in, src, `=VALUE("abc")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=VALUE("")`), cell.ErrValue)
	wantErr(t, run(t, in, src, "=VALUE(TRUE)"), cell.ErrValue)
}
