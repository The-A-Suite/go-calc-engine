package format

import "testing"

func TestLocaleTablesAndDefaults(t *testing.T) {
	en := (InputLocale{}).WithDefaults()
	if en.Decimal != '.' || en.Thousands != ',' || en.ArgSep != ',' ||
		en.ArrayColSep != ',' || en.ArrayRowSep != ';' || en.CaseLocale != "en-US" {
		t.Fatalf("en defaults = %+v", en)
	}
	de := (InputLocale{Decimal: ','}).WithDefaults()
	if de.Thousands != '.' || de.ArgSep != ';' || de.ArrayColSep != '\\' ||
		de.ArrayRowSep != ';' {
		t.Fatalf("comma-decimal defaults = %+v", de)
	}
	if InputDE.FuncAliases["SUMME"] != "SUM" || InputDE.FuncAliases["WAHR"] != "TRUE" {
		t.Errorf("German aliases missing: %v", InputDE.FuncAliases)
	}
	if InputFR.FuncAliases["SOMME"] != "SUM" || InputFR.FuncAliases["VRAI"] != "TRUE" {
		t.Errorf("French aliases missing: %v", InputFR.FuncAliases)
	}
	if InputES.FuncAliases["SUMA"] != "SUM" || InputES.FuncAliases["VERDADERO"] != "TRUE" {
		t.Errorf("Spanish aliases missing: %v", InputES.FuncAliases)
	}
	if InputIT.FuncAliases["SOMMA"] != "SUM" || InputIT.FuncAliases["VERO"] != "TRUE" {
		t.Errorf("Italian aliases missing: %v", InputIT.FuncAliases)
	}
	if InputPT.FuncAliases["SOMA"] != "SUM" || InputPT.FuncAliases["VERDADEIRO"] != "TRUE" {
		t.Errorf("Portuguese aliases missing: %v", InputPT.FuncAliases)
	}
	if InputNL.FuncAliases["SOM"] != "SUM" || InputNL.FuncAliases["WAAR"] != "TRUE" {
		t.Errorf("Dutch aliases missing: %v", InputNL.FuncAliases)
	}
	if InputES.ErrorAliases["#¡VALOR!"] != "#VALUE!" || InputNL.ErrorAliases["#DEEL/0!"] != "#DIV/0!" {
		t.Errorf("localized error aliases missing")
	}

	if InputDE.DateOrder != DateOrderDMY || InputDE.DateSep != '.' || InputDE.Locale != German {
		t.Errorf("German input locale date fields = %+v", InputDE)
	}
	if InputEN.DateOrder != DateOrderMDY || InputEN.DateSep != '/' || InputEN.Locale != English {
		t.Errorf("English input locale date fields = %+v", InputEN)
	}
	if InputNL.DateOrder != DateOrderDMY || InputNL.DateSep != '-' || InputNL.Locale != Dutch {
		t.Errorf("Dutch input locale date fields = %+v", InputNL)
	}
	if en.DateOrder != DateOrderMDY || en.DateSep != '/' || en.TimeSep != ':' || en.Locale != English {
		t.Errorf("en date defaults = %+v", en)
	}

	if got, err := DateLocale(45292, "mmmm d yyyy", German); err != nil || got != "Januar 1 2024" {
		t.Errorf("German date = %q, %v", got, err)
	}
	if got, err := DateLocale(1, "dddd", German); err != nil || got != "Sonntag" {
		t.Errorf("German weekday = %q, %v", got, err)
	}
	if got, err := DateLocale(45292, "mmmm d yyyy", French); err != nil || got != "janvier 1 2024" {
		t.Errorf("French date = %q, %v", got, err)
	}
	if got, err := DateLocale(1, "dddd", French); err != nil || got != "dimanche" {
		t.Errorf("French weekday = %q, %v", got, err)
	}
	if got, err := DateLocale(45292, "mmmm", Spanish); err != nil || got != "enero" {
		t.Errorf("Spanish date = %q, %v", got, err)
	}
	if got, err := DateLocale(45292, "mmmm", Italian); err != nil || got != "gennaio" {
		t.Errorf("Italian date = %q, %v", got, err)
	}
	if got, err := DateLocale(45292, "mmmm", Portuguese); err != nil || got != "janeiro" {
		t.Errorf("Portuguese date = %q, %v", got, err)
	}
	if got, err := DateLocale(45292, "mmmm", Dutch); err != nil || got != "januari" {
		t.Errorf("Dutch date = %q, %v", got, err)
	}
	if got, err := Date(45292, "[$-40a]mmmm"); err != nil || got != "enero" {
		t.Errorf("Spanish LCID date = %q, %v", got, err)
	}
	if got, err := Date(45292, "[$-410]mmmm"); err != nil || got != "gennaio" {
		t.Errorf("Italian LCID date = %q, %v", got, err)
	}
	if got, err := Date(45292, "[$-416]mmmm"); err != nil || got != "janeiro" {
		t.Errorf("Portuguese LCID date = %q, %v", got, err)
	}
	if got, err := Date(45292, "[$-413]mmmm"); err != nil || got != "januari" {
		t.Errorf("Dutch LCID date = %q, %v", got, err)
	}
}
