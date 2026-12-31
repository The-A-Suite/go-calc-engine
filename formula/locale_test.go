package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

func TestTranslateLocalized(t *testing.T) {
	cases := []struct {
		src  string
		loc  format.InputLocale
		want string
	}{
		{"=SUMME(1,5;2)", format.InputDE, "=SUM(1.5,2)"},
		{"=SUMME(1.234,5;2)", format.InputDE, "=SUM(1234.5,2)"},
		{"=WENN(WAHR;1,5;0)", format.InputDE, "=IF(TRUE,1.5,0)"},
		{`=SUMME({1\2;3\4})`, format.InputDE, "=SUM({1,2;3,4})"},
		{`=SUMME("1,5";1,5)`, format.InputDE, `=SUM("1,5",1.5)`},
		{"=SUMME(Blatt2!A1;1,5)", format.InputDE, "=SUM(Blatt2!A1,1.5)"},
		{"=SUMME(Tabelle1[Umsatz];1,5)", format.InputDE, "=SUM(Tabelle1[Umsatz],1.5)"},
		{"=1,5e-2", format.InputDE, "=1.5e-2"},
		{"=SOMME(1,5;2)", format.InputFR, "=SUM(1.5,2)"},
		{"=SOMME(1 234,5;2)", format.InputFR, "=SUM(1234.5,2)"},
		{"=SI(VRAI;1,5;0)", format.InputFR, "=IF(TRUE,1.5,0)"},
		{"=SUM(1.5,2)", format.InputEN, "=SUM(1.5,2)"},
		{"=SUM({1,2;3,4})", format.InputEN, "=SUM({1,2;3,4})"},
	}
	for _, tc := range cases {
		got, err := TranslateLocalized(tc.src, tc.loc)
		if err != nil {
			t.Fatalf("TranslateLocalized(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("TranslateLocalized(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}

	if _, err := TranslateLocalized("=1,2,3", format.InputDE); err == nil {
		t.Error("expected error for malformed localized number")
	}
	if _, err := TranslateLocalized(`="unterminated`, format.InputDE); err == nil {
		t.Error("expected error for unterminated string")
	}

	node, err := ParseLocalized("=SUMME(1,5;2)", 0, nil, format.InputDE)
	if err != nil {
		t.Fatalf("ParseLocalized: %v", err)
	}
	prog, err := Compile(node)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	in := intern.New()
	vm := NewVM(in, mapSource{})
	vm.SetInputLocale(format.InputDE)
	v, err := vm.Run(prog)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantNum(t, v, 3.5)
}

func TestLocalizedRoundTrip(t *testing.T) {
	sheets := testSheets{"sheet2": 1}
	formulas := []string{
		"=SUM(1.5,2)",
		"=IF(TRUE,1.5,0)",
		"=SUM({1,2;3,4})",
		"=SUM(Sheet2!A1,1.5)",
		`=CONCAT("a,b","c;d")`,
		"=SUM(Table1[Amount],Table1[@Qty])",
	}
	for _, loc := range []format.InputLocale{format.InputDE, format.InputFR} {
		for _, f := range formulas {
			locText, err := ToLocalized(f, 0, sheets, loc)
			if err != nil {
				t.Fatalf("ToLocalized(%q): %v", f, err)
			}
			back, err := TranslateLocalized(locText, loc)
			if err != nil {
				t.Fatalf("TranslateLocalized(%q): %v", locText, err)
			}
			if back != f {
				t.Errorf("round trip %q -> %q -> %q", f, locText, back)
			}
		}
	}

	got, err := ToLocalized("=IF(TRUE,1.5,0)", 0, nil, format.InputDE)
	if err != nil {
		t.Fatalf("ToLocalized: %v", err)
	}
	if got != "=WENN(WAHR;1,5;0)" {
		t.Errorf("ToLocalized DE = %q", got)
	}
}

func runLocaleFormula(t *testing.T, in *intern.Interner, src CellSource, loc format.InputLocale, f string) cell.CellValue {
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

func TestLocaleNumberValueAndCase(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, runLocaleFormula(t, in, src, format.InputDE, `=NUMBERVALUE("1.234,5")`), 1234.5)
	wantNum(t, runLocaleFormula(t, in, src, format.InputDE, `=NUMBERVALUE("1.234,5",",",".")`), 1234.5)
	wantNum(t, runLocaleFormula(t, in, src, format.InputDE, `=VALUE("€1.234,5")`), 1234.5)
	wantNum(t, runLocaleFormula(t, in, src, format.InputFR, `=NUMBERVALUE("1 234,5")`), 1234.5)
	wantNum(t, runLocaleFormula(t, in, src, format.InputEN, `=NUMBERVALUE("1,234.5")`), 1234.5)

	wantString(t, in, runLocaleFormula(t, in, src, format.InputEN, `=UPPER("istanbul")`), "ISTANBUL")
	turkish := format.InputLocale{CaseLocale: "tr-TR"}
	wantString(t, in, runLocaleFormula(t, in, src, turkish, `=UPPER("istanbul")`), "İSTANBUL")
	wantString(t, in, runLocaleFormula(t, in, src, turkish, `=LOWER("Iİ")`), "ıi")
}

func TestTranslateLocalizedBuiltInLocales(t *testing.T) {
	cases := []struct {
		src  string
		loc  format.InputLocale
		want string
	}{
		{"=SUMA(1,5;2)", format.InputES, "=SUM(1.5,2)"},
		{"=SI(VERDADERO;1,5;0)", format.InputES, "=IF(TRUE,1.5,0)"},
		{`=SUMA({1\2;3\4})`, format.InputES, "=SUM({1,2;3,4})"},
		{"=SI.ERROR(#¡VALOR!;1)", format.InputES, "=IFERROR(#VALUE!,1)"},
		{"=#¿NOMBRE?", format.InputES, "=#NAME?"},
		{"=#¡DIV/0!", format.InputES, "=#DIV/0!"},
		{"=SOMMA(1,5;2)", format.InputIT, "=SUM(1.5,2)"},
		{"=SE(#RIF!;1;2)", format.InputIT, "=IF(#REF!,1,2)"},
		{"=#VALORE!", format.InputIT, "=#VALUE!"},
		{"=SOMA(1,5;2)", format.InputPT, "=SUM(1.5,2)"},
		{"=SE(#VALOR!;1;2)", format.InputPT, "=IF(#VALUE!,1,2)"},
		{"=#NÚM!", format.InputPT, "=#NUM!"},
		{"=SOM(1,5;2)", format.InputNL, "=SUM(1.5,2)"},
		{"=ALS(WAAR;1,5;0)", format.InputNL, "=IF(TRUE,1.5,0)"},
		{"=#WAARDE!", format.InputNL, "=#VALUE!"},
		{"=#DEEL/0!", format.InputNL, "=#DIV/0!"},
	}
	for _, tc := range cases {
		got, err := TranslateLocalized(tc.src, tc.loc)
		if err != nil {
			t.Fatalf("TranslateLocalized(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("TranslateLocalized(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}

	formulas := []string{
		"=SUM(1.5,2)",
		"=IF(TRUE,1.5,0)",
		"=IFERROR(#VALUE!,0)",
		"=#NAME?",
		"=#DIV/0!",
		"=SUM({1,2;3,4})",
		"=SUM(Sheet2!A1,1.5)",
	}
	for _, loc := range []format.InputLocale{format.InputES, format.InputIT, format.InputPT, format.InputNL} {
		for _, f := range formulas {
			locText, err := ToLocalized(f, 0, testSheets{"sheet2": 1}, loc)
			if err != nil {
				t.Fatalf("ToLocalized(%q): %v", f, err)
			}
			back, err := TranslateLocalized(locText, loc)
			if err != nil {
				t.Fatalf("TranslateLocalized(%q): %v", locText, err)
			}
			if back != f {
				t.Errorf("round trip locale %s %q -> %q -> %q", loc.CaseLocale, f, locText, back)
			}
		}
	}

	custom := format.InputLocale{
		Decimal: ',', ArgSep: ';', ArrayColSep: '\\', ArrayRowSep: ';',
		FuncAliases: map[string]string{"ADIEREN": "SUM"},
	}
	if got, err := TranslateLocalized("=ADIEREN(1,5;2)", custom); err != nil || got != "=SUM(1.5,2)" {
		t.Errorf("custom alias = %q, %v", got, err)
	}
	if got, err := ToLocalized("=SUM", 0, nil, format.InputDE); err != nil || got != "=SUM" {
		t.Errorf("bare identifier localization = %q, %v", got, err)
	}
}

func TestLocaleDateTimeParsing(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	date := func(loc format.InputLocale, f string) cell.CellValue {
		return runLocaleFormula(t, in, src, loc, f)
	}

	wantNum(t, date(format.InputDE, `=DATEVALUE("01.01.2024")`), 45292)
	wantNum(t, date(format.InputDE, `=DATEVALUE("1. März 2024")`), 45352)
	wantNum(t, date(format.InputDE, `=DATEVALUE("Montag, 1. Januar 2024")`), 45292)
	wantNum(t, date(format.InputDE, `=DATEVALUE("03/04/2024")`), 45385)
	wantNum(t, date(format.InputDE, `=VALUE("1.2.2024")`), 45323)
	wantNum(t, date(format.InputDE, `=TIMEVALUE("01.01.2024 18:00")`), 0.75)
	wantNum(t, date(format.InputDE, `=VALUE("1.234,5")`), 1234.5)

	wantNum(t, date(format.InputEN, `=DATEVALUE("January 1, 2024")`), 45292)
	wantNum(t, date(format.InputEN, `=DATEVALUE("1/1/24")`), 45292)
	wantNum(t, date(format.InputEN, `=DATEVALUE("03/04/2024")`), 45355)
	wantNum(t, date(format.InputEN, `=VALUE("12.5")`), 12.5)

	wantNum(t, date(format.InputFR, `=DATEVALUE("01/01/2024")`), 45292)
	wantNum(t, date(format.InputFR, `=DATEVALUE("1 janvier 2024")`), 45292)
	wantNum(t, date(format.InputFR, `=DATEVALUE("lundi 1 janvier 2024")`), 45292)
	wantNum(t, date(format.InputFR, `=DATEVALUE("1er février 2024")`), 45323)
	wantNum(t, date(format.InputFR, `=VALUE("1 février 2024 12:00")`), 45323.5)

	wantNum(t, date(format.InputES, `=DATEVALUE("1 de enero de 2024")`), 45292)
	wantNum(t, date(format.InputES, `=DATEVALUE("01/01/2024")`), 45292)
	wantNum(t, date(format.InputES, `=TIMEVALUE("6:00 p. m.")`), 0.75)

	wantNum(t, date(format.InputIT, `=DATEVALUE("1 gennaio 2024")`), 45292)
	wantNum(t, date(format.InputIT, `=DATEVALUE("01/01/2024")`), 45292)

	wantNum(t, date(format.InputPT, `=DATEVALUE("segunda-feira, 1 de janeiro de 2024")`), 45292)
	wantNum(t, date(format.InputPT, `=DATEVALUE("01/01/2024")`), 45292)

	wantNum(t, date(format.InputNL, `=DATEVALUE("1 januari 2024")`), 45292)
	wantNum(t, date(format.InputNL, `=DATEVALUE("01-01-2024")`), 45292)

	wantNum(t, date(format.InputES, `=VALUE("1.234,5")`), 1234.5)
	wantNum(t, date(format.InputPT, `=VALUE("R$ 1.234,5")`), 1234.5)
	wantNum(t, date(format.InputDE, `=TIMEVALUE("6 AM")`), 0.25)
	wantNum(t, date(format.InputDE, `=VALUE("6 PM")`), 0.75)
	japanese := format.InputLocale{Locale: format.Japanese, CaseLocale: "ja-JP"}
	wantNum(t, date(japanese, `=TIMEVALUE("午後6:00")`), 0.75)
	// Month plus a single day number resolves in the current year.
	wantNum(t, date(format.InputDE, `=MONTH(DATEVALUE("1. Januar"))`), 1)
	wantNum(t, date(format.InputDE, `=DAY(DATEVALUE("1. Januar"))`), 1)
	wantErr(t, date(format.InputDE, `=DATEVALUE("nope")`), cell.ErrValue)
	wantErr(t, date(format.InputDE, `=TIMEVALUE("6:00 nonsense")`), cell.ErrValue)
}

func TestLocaleCasingExtended(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	run := func(loc format.InputLocale, f string) cell.CellValue {
		return runLocaleFormula(t, in, src, loc, f)
	}
	greek := format.InputLocale{CaseLocale: "el-GR"}
	german := format.InputLocale{CaseLocale: "de-DE"}
	azeri := format.InputLocale{CaseLocale: "az-AZ"}

	wantString(t, in, run(format.InputEN, `=UPPER("straße")`), "STRASSE")
	wantString(t, in, run(german, `=UPPER("stellung")`), "STELLUNG")
	wantString(t, in, run(format.InputEN, `=UPPER("ﬁle ﬂow")`), "FILE FLOW")
	wantString(t, in, run(format.InputEN, `=LOWER("İ")`), "i\u0307")
	wantString(t, in, run(greek, `=UPPER("άΆϊ")`), "ΑΑΪ")
	wantString(t, in, run(greek, `=LOWER("ΟΣ")`), "ος")
	wantString(t, in, run(greek, `=LOWER("ΟΣΑ")`), "οσα")
	wantString(t, in, run(greek, `=LOWER("ΟΣ.")`), "ος.")
	wantString(t, in, run(azeri, `=UPPER("istanbul")`), "İSTANBUL")
	wantString(t, in, run(azeri, `=LOWER("Iİ")`), "ıi")
	wantString(t, in, run(german, `=PROPER("straße")`), "Straße")
	wantString(t, in, run(german, `=UPPER("maß")`), "MASS")
}
