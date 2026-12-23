package formula

import (
	"context"
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func FuzzFormulaParseEval(f *testing.F) {
	seeds := []string{
		"=SUM(A1:A3)",
		"=1+2*3",
		"=IF(A1>0,\"yes\",\"no\")",
		"=LET(x,2,x*x)",
		"=SUM(A:A)",
		"=(A1:B2,C1:D2)",
		"=INDEX(A1:C3,2,2)",
		"=R1C1",
		"=#REF!",
		"=TEXT(A1,\"0.00\")",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 1024 {
			return
		}
		n, err := Parse(src, 0)
		if err != nil {
			_ = err.Error()
			return
		}
		prog, err := Compile(n)
		if err != nil {
			return
		}
		in := intern.New()
		srcMap := mapSource{
			cell.MakeCoord(0, 0, 0): cell.NewNumber(2),
			cell.MakeCoord(0, 1, 0): cell.NewNumber(3),
			cell.MakeCoord(0, 0, 1): cell.NewString(in.Intern("x")),
		}
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		defer cancel()
		vm := NewVM(in, srcMap)
		vm.SetContext(ctx)
		_, _ = vm.Run(prog)
	})
}

func FuzzFilterXML(f *testing.F) {
	seeds := []struct{ xml, xpath string }{
		{`<root><item id="1">A</item><item id="2">B</item></root>`, `//item`},
		{`<root><item id="1">A</item><item id="2">B</item></root>`, `//item[@id="2"]`},
		{`<root><a><b>1</b></a><a><b>2</b></a></root>`, `/root/a/b`},
		{`<root xmlns:x="urn:x"><x:a>1</x:a></root>`, `//x:a`},
		{`<root><a/></root>`, `//a/@missing`},
		{`not xml`, `//a`},
		{`<a>1</a>`, `//a[1]`},
	}
	for _, s := range seeds {
		f.Add(s.xml, s.xpath)
	}
	f.Fuzz(func(t *testing.T, xmlText, xpath string) {
		if len(xmlText) > 64<<10 || len(xpath) > 1024 {
			return
		}
		in := intern.New()
		vm := NewVM(in, mapSource{})
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		defer cancel()
		vm.SetContext(ctx)
		args := []Value{
			{Val: cell.NewString(in.Intern(xmlText))},
			{Val: cell.NewString(in.Intern(xpath))},
		}
		_ = builtinFilterXML(vm, args)
	})
}

func FuzzBreadthFormula(f *testing.F) {
	seeds := []string{
		`=BITAND(13,25)`,
		`=DEC2HEX(-1)`,
		`=COMPLEX(3,4)`,
		`=IMEXP("1+2i")`,
		`=BESSELJ(1,2)`,
		`=CONVERT(1,"kg","lbm")`,
		`=BETADIST(0.5,2,3)`,
		`=BINOM.INV(1000,0.5,0.5)`,
		`=CHISQ.INV(0.9,5)`,
		`=LINEST({1,2},{3,4})`,
		`=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,1,0.15,1)`,
		`=FILTERXML("<a><b>1</b></a>","//b")`,
		`=TRIMRANGE(A1:B2)`,
		`=EUROCONVERT(1,"EUR","DEM")`,
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 512 {
			return
		}
		n, err := Parse(src, 0)
		if err != nil {
			return
		}
		prog, err := Compile(n)
		if err != nil {
			return
		}
		in := intern.New()
		srcMap := mapSource{
			cell.MakeCoord(0, 0, 0): cell.NewNumber(2),
			cell.MakeCoord(0, 1, 0): cell.NewNumber(3),
			cell.MakeCoord(0, 0, 1): cell.NewString(in.Intern("1+2i")),
		}
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		defer cancel()
		vm := NewVM(in, srcMap)
		vm.SetContext(ctx)
		_, _ = vm.Run(prog)
	})
}
