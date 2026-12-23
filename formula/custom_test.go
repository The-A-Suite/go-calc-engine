package formula

import (
	"errors"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestRegisterCustomFunction(t *testing.T) {
	err := RegisterFunction(CustomFunction{
		Name:    "TESTCUSTOM",
		MinArgs: 1,
		MaxArgs: 2,
		Fn: func(args []ValueSpec) (ValueSpec, error) {
			if args[0].Type == cell.TypeError {
				return args[0], nil
			}
			if args[0].Type == cell.TypeString {
				if len(args) > 1 && args[1].Type == cell.TypeString {
					return SpecString(args[0].Text + ":" + args[1].Text), nil
				}
				return SpecString(strings.ToUpper(args[0].Text)), nil
			}
			if args[0].Text == "fail" {
				return ValueSpec{}, errors.New("boom")
			}
			if args[0].Type == cell.TypeNumber {
				if len(args) > 1 && args[1].Type == cell.TypeNumber {
					return SpecNumber(args[0].Num + args[1].Num), nil
				}
				return SpecNumber(args[0].Num * 2), nil
			}
			return SpecError(cell.ErrValue), nil
		},
	})
	if err != nil {
		t.Fatalf("RegisterFunction: %v", err)
	}
	in := intern.New()
	src := mapSource{}
	wantNum(t, run(t, in, src, "=TESTCUSTOM(21)"), 42)
	wantNum(t, run(t, in, src, "=TESTCUSTOM(2,3)"), 5)
	wantString(t, in, run(t, in, src, `=TESTCUSTOM("hello")`), "HELLO")
	wantString(t, in, run(t, in, src, `=TESTCUSTOM("a","b")`), "a:b")
	wantErr(t, run(t, in, src, `=TESTCUSTOM(1/0)`), cell.ErrDiv0)

	// Duplicate registration is rejected.
	if err := RegisterFunction(CustomFunction{Name: "TESTCUSTOM", MinArgs: 1, MaxArgs: 1,
		Fn: func(args []ValueSpec) (ValueSpec, error) { return SpecEmpty(), nil }}); err == nil {
		t.Fatal("duplicate custom function registration accepted")
	}
	if err := RegisterFunction(CustomFunction{Name: "TESTBAD", Fn: nil}); err == nil {
		t.Fatal("nil custom function implementation accepted")
	}

}

func TestExternalFunctionsWithoutResolver(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	for _, f := range []string{
		`=IMPORTDATA("https://example.com")`,
		`=IMPORTHTML("https://example.com","table",1)`,
		`=IMPORTXML("https://example.com","//x")`,
		`=IMPORTFEED("https://example.com/feed")`,
		`=IMPORTRANGE("id","A1:B2")`,
		`=GOOGLEFINANCE("GOOG")`,
		`=GOOGLETRANSLATE("hello","en","es")`,
		`=DETECTLANGUAGE("hello")`,
	} {
		wantErr(t, run(t, in, src, f), cell.ErrConnect)
	}
}
