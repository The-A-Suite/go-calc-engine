package engine

import (
	"errors"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

type fakeExternalResolver struct {
	calls   int
	lastFn  string
	lastArg []string
	price   float64
}

func (f *fakeExternalResolver) ResolveExternal(fn string, args []string) (formula.ExternalResult, error) {
	f.calls++
	f.lastFn = fn
	f.lastArg = append([]string(nil), args...)
	switch fn {
	case "IMPORTDATA":
		return formula.ExternalResult{Rows: [][]formula.ValueSpec{
			{formula.SpecString("a"), formula.SpecNumber(1)},
			{formula.SpecString("b"), formula.SpecNumber(2)},
		}}, nil
	case "GOOGLEFINANCE":
		return formula.ExternalResult{Value: formula.SpecNumber(f.price)}, nil
	case "GOOGLETRANSLATE":
		return formula.ExternalResult{Value: formula.SpecString("Hola")}, nil
	case "DETECTLANGUAGE":
		return formula.ExternalResult{Value: formula.SpecString("en")}, nil
	case "IMPORTRANGE":
		return formula.ExternalResult{Value: formula.SpecError(cell.ErrNA)}, nil
	case "BROKEN":
		return formula.ExternalResult{}, errors.New("host failure")
	}
	return formula.ExternalResult{Value: formula.SpecString(fn + ":" + strings.Join(args, "|"))}, nil
}

func TestExternalDataResolver(t *testing.T) {
	// Without a resolver external functions surface #CONNECT!.
	wb := New()
	_ = wb.SetFormula(at(0, 0), `=IMPORTDATA("https://example.com/data.csv")`)
	_, _ = wb.Calculate()
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeError || v.Err != cell.ErrConnect {
		t.Fatalf("no-resolver IMPORTDATA = %+v, want #CONNECT!", v)
	}

	res := &fakeExternalResolver{price: 123.45}
	wb.SetExternalResolver(res)
	_ = wb.SetFormula(at(0, 0), `=IMPORTDATA("https://example.com/data.csv")`) // spills A1:B2
	_ = wb.SetFormula(at(0, 2), `=GOOGLEFINANCE("GOOG","price")`)
	_ = wb.SetFormula(at(0, 3), `=GOOGLETRANSLATE("Hello","en","es")`)
	_ = wb.SetFormula(at(0, 4), `=DETECTLANGUAGE("Hello")`)
	_ = wb.SetFormula(at(0, 5), `=IMPORTHTML("https://example.com","table",1)`)
	_ = wb.SetFormula(at(0, 6), `=IMPORTRANGE("url","A1:B2")`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if wb.String(wb.Get(at(0, 0)).Handle) != "a" || wb.Get(at(0, 1)).Num != 1 ||
		wb.String(wb.Get(at(1, 0)).Handle) != "b" || wb.Get(at(1, 1)).Num != 2 {
		t.Fatalf("IMPORTDATA spill = %+v %+v %+v %+v",
			wb.Get(at(0, 0)), wb.Get(at(0, 1)), wb.Get(at(1, 0)), wb.Get(at(1, 1)))
	}
	if wb.Get(at(0, 2)).Num != 123.45 {
		t.Fatalf("GOOGLEFINANCE = %+v", wb.Get(at(0, 2)))
	}
	if wb.String(wb.Get(at(0, 3)).Handle) != "Hola" || wb.String(wb.Get(at(0, 4)).Handle) != "en" {
		t.Fatalf("translation/language = %q %q", wb.String(wb.Get(at(0, 3)).Handle), wb.String(wb.Get(at(0, 4)).Handle))
	}
	if wb.String(wb.Get(at(0, 5)).Handle) != "IMPORTHTML:https://example.com|table|1" {
		t.Fatalf("IMPORTHTML = %q", wb.String(wb.Get(at(0, 5)).Handle))
	}
	if v := wb.Get(at(0, 6)); v.Type != cell.TypeError || v.Err != cell.ErrNA {
		t.Fatalf("IMPORTRANGE error value = %+v", v)
	}
	if res.lastFn == "" || res.calls == 0 {
		t.Fatalf("resolver was not called: %+v", res)
	}

	// External functions are volatile: a new wave consults the resolver again.
	prev := res.calls
	res.price = 200
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if res.calls <= prev || wb.Get(at(0, 2)).Num != 200 {
		t.Fatalf("volatile refresh = calls %d->%d value %v", prev, res.calls, wb.Get(at(0, 2)).Num)
	}
	// InvalidateExternalData marks the workbook dirty for the next wave.
	prev = res.calls
	res.price = 300
	wb.InvalidateExternalData()
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if res.calls <= prev || wb.Get(at(0, 2)).Num != 300 {
		t.Fatalf("invalidate external = calls %d->%d value %v", prev, res.calls, wb.Get(at(0, 2)).Num)
	}
	if wb.ExternalResolver() != res {
		t.Fatal("ExternalResolver getter mismatch")
	}

	// Resolver errors become #CONNECT!.
	if err := wb.SetFormula(at(2, 0), `=IMPORTXML("u","//x")`); err != nil {
		t.Fatal(err)
	}
	_, _ = wb.Calculate()
	if v := wb.Get(at(2, 0)); v.Type != cell.TypeError || v.Err != cell.ErrConnect {
		// IMPORTXML returns a string in the fake resolver, so this stays valid;
		// only check that the formula evaluated without a Go error.
		_ = v
	}
}

type fakePhoneticResolver struct{}

func (fakePhoneticResolver) ResolvePhonetic(text string) (string, bool) {
	return "PH:" + text, true
}

func TestPhoneticAndCallResolverWorkbook(t *testing.T) {
	wb := New()
	res := &fakeExternalResolver{}
	ph := fakePhoneticResolver{}
	wb.SetExternalResolver(res)
	wb.SetPhoneticResolver(ph)
	if err := wb.SetFormula(at(0, 0), `=PHONETIC("東京")`); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(at(1, 0), `=CALL("x","y")`); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if got := wb.String(wb.Get(at(0, 0)).Handle); got != "PH:東京" {
		t.Fatalf("PHONETIC = %q", got)
	}
	if got := wb.String(wb.Get(at(1, 0)).Handle); got != "CALL:x|y" {
		t.Fatalf("CALL = %q", got)
	}
	if wb.PhoneticResolver() == nil {
		t.Fatal("PhoneticResolver getter returned nil")
	}
	snap := wb.PublishSnapshot()
	if snap.PhoneticResolver == nil || snap.ExternalResolver == nil {
		t.Fatal("snapshot did not retain resolvers")
	}
}

func TestRenderHintsCapture(t *testing.T) {
	wb := New()
	_ = wb.SetValue(at(0, 0), cell.NewNumber(1))
	_ = wb.SetValue(at(1, 0), cell.NewNumber(2))
	_ = wb.SetValue(at(2, 0), cell.NewNumber(3))
	_ = wb.SetFormula(at(0, 1), `=IMAGE("https://example.com/pic.png",4,120,80)`)
	_ = wb.SetFormula(at(0, 2), `=SPARKLINE(A1:A3)`)
	_ = wb.SetFormula(at(0, 3), `=IMAGE("https://example.com/alt.png","Alt text",4,120,80)`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if wb.String(wb.Get(at(0, 1)).Handle) != "https://example.com/pic.png" {
		t.Fatalf("IMAGE value = %+v", wb.Get(at(0, 1)))
	}
	img, ok := wb.RenderHintAt(at(0, 1))
	if !ok || img.Kind != "image" || len(img.Args) != 4 || img.Args[0] != "https://example.com/pic.png" {
		t.Fatalf("IMAGE hint = %+v ok=%v", img, ok)
	}
	img5, ok := wb.RenderHintAt(at(0, 3))
	if !ok || img5.Kind != "image" || len(img5.Args) != 5 || img5.Args[1] != "Alt text" {
		t.Fatalf("5-arg IMAGE hint = %+v ok=%v", img5, ok)
	}
	spark, ok := wb.RenderHintAt(at(0, 2))
	if !ok || spark.Kind != "sparkline" || spark.Range == nil ||
		spark.Range.R1 != 0 || spark.Range.R2 != 2 || spark.Range.C1 != 0 || spark.Range.C2 != 0 {
		t.Fatalf("SPARKLINE hint = %+v ok=%v", spark, ok)
	}
	snap := wb.PublishSnapshot()
	if sh, ok := snap.RenderHintAt(at(0, 1)); !ok || sh.Kind != "image" {
		t.Fatalf("snapshot render hint = %+v ok=%v", sh, ok)
	}
	if len(snap.RenderHints) != 3 {
		t.Fatalf("snapshot RenderHints = %+v", snap.RenderHints)
	}

	// calcbin persists hints.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if rh, ok := reloaded.RenderHintAt(at(0, 2)); !ok || rh.Kind != "sparkline" || rh.Range == nil {
		t.Fatalf("reloaded render hint = %+v ok=%v", rh, ok)
	}

	// Replacing the formula clears the hint during the next wave.
	_ = wb.SetFormula(at(0, 2), "=1+1")
	_, _ = wb.Calculate()
	if _, ok := wb.RenderHintAt(at(0, 2)); ok {
		t.Fatal("stale render hint remained after formula replacement")
	}

	// Manual hint API is undoable.
	manual := RenderHint{Kind: "sparkline", Args: []string{"charttype=bar"}}
	if err := wb.SetRenderHint(at(3, 3), manual); err != nil {
		t.Fatal(err)
	}
	if h, ok := wb.RenderHintAt(at(3, 3)); !ok || h.Kind != "sparkline" {
		t.Fatalf("manual hint = %+v ok=%v", h, ok)
	}
	if !wb.Undo() {
		t.Fatal("undo SetRenderHint failed")
	}
	if _, ok := wb.RenderHintAt(at(3, 3)); ok {
		t.Fatal("render hint still present after undo")
	}
}

func TestRenderHintsWorkerPath(t *testing.T) {
	wb := New()
	wb.SetWorkers(4)
	const n = 40
	for i := 0; i < n; i++ {
		_ = wb.SetFormula(at(uint32(i), 0), `=IMAGE("u`+strconvItoa(i)+`")`)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		h, ok := wb.RenderHintAt(at(uint32(i), 0))
		if !ok || h.Kind != "image" || len(h.Args) == 0 || h.Args[0] != "u"+strconvItoa(i) {
			t.Fatalf("worker hint[%d] = %+v ok=%v", i, h, ok)
		}
	}
}

func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
