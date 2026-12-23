package format

import "testing"

func TestUX4HijriThaiAndJapaneseCalendars(t *testing.T) {
	// 45292 is 2024-01-01 Gregorian.
	cases := []struct {
		serial  float64
		pattern string
		want    string
	}{
		{45292, `[$-1070000]yyyy-mm-dd`, "1445-06-19"},
		{45292, `[$-1070000]d mmmm yyyy`, "19 Jumada al-thani 1445"},
		{45292, `[$-41E]yyyy-mm-dd`, "2567-01-01"},
		{45292, `[$-41E]mmmm`, "มกราคม"},
		{45292, `[$-41E]dddd`, "จันทร์"},
		{45292, `[$-411]ggge"年"m"月"d"日"`, "令和6年1月1日"},
	}
	for _, tc := range cases {
		got, err := Date(tc.serial, tc.pattern)
		if err != nil {
			t.Fatalf("Date(%s): %v", tc.pattern, err)
		}
		if got != tc.want {
			t.Errorf("Date(%q) = %q, want %q", tc.pattern, got, tc.want)
		}
	}

	if got, err := DateLocale(45292, "yyyy-mm-dd", Thai); err != nil || got != "2567-01-01" {
		t.Fatalf("Thai DateLocale = %q, %v", got, err)
	}
	if got, err := DateLocale(45292, "d mmmm yyyy", Hijri); err != nil || got != "19 Jumada al-thani 1445" {
		t.Fatalf("Hijri DateLocale = %q, %v", got, err)
	}
	jp := Locale{Calendar: CalendarJapanese}
	if got, err := DateLocale(45292, `ggge"年"m"月"d"日"`, jp); err != nil || got != "令和6年1月1日" {
		t.Fatalf("Japanese Calendar DateLocale = %q, %v", got, err)
	}
}

func TestUX4DisplayLocalesAndCalendars(t *testing.T) {
	cases := []struct {
		serial  float64
		pattern string
		want    string
	}{
		{45292, `[$-419]mmmm`, "январь"},
		{45292, `[$-419]dddd`, "понедельник"},
		{45292, `[$-415]mmmm`, "styczeń"},
		{45292, `[$-41F]mmmm`, "Ocak"},
		{45292, `[$-41F]dddd`, "Pazartesi"},
		{45292, `[$-40D]mmmm`, "ינואר"},
		{45292, `[$-01040404]yyyy-mm-dd`, "113-01-01"},
		{45292, `[$-01050412]yyyy-mm-dd`, "4357-01-01"},
		{45292, `[$-01050412]mmmm`, "1월"},
		{45292, `[$-0108040D]yyyy-mm-dd`, "5784-04-20"},
		{45292, `[$-0108040D]d mmmm yyyy`, "20 טבת 5784"},
		{45185, `[$-0108040D]yyyy-mm-dd`, "5784-01-01"},
		{45341, `[$-0108040D]yyyy-mm-dd`, "5784-06-10"},
		{45292, `[$-60401]d mmmm yyyy`, "19 جمادى الآخرة 1445"},
		{45292, `[$-02060401]d mmmm yyyy`, "١٩ جمادى الآخرة ١٤٤٥"},
		{45292, `[$-0D0741E]yyyy`, "๒๕๖๗"},
		{45292, `B1yyyy-mm-dd`, "2024-01-01"},
		{45292, `B2yyyy-mm-dd`, "1445-06-19"},
		{45292, `B2d mmmm yyyy`, "19 Jumada al-thani 1445"},
	}
	for _, tc := range cases {
		got, err := Date(tc.serial, tc.pattern)
		if err != nil {
			t.Fatalf("Date(%s): %v", tc.pattern, err)
		}
		if got != tc.want {
			t.Errorf("Date(%q) = %q, want %q", tc.pattern, got, tc.want)
		}
	}

	if got, err := DateLocale(45292, "d mmmm yyyy", Locale{Calendar: CalendarHebrew}); err != nil || got != "20 טבת 5784" {
		t.Errorf("Hebrew Calendar Locale = %q, %v", got, err)
	}
	if got, err := DateLocale(45292, "d mmmm yyyy", Locale{Calendar: CalendarHijri}); err != nil || got != "19 Jumada al-thani 1445" {
		t.Errorf("Hijri Calendar Locale = %q, %v", got, err)
	}
	if _, err := Date(45292, `[$-1080000]yyyy`); err == nil {
		t.Error("expected unsupported calendar error")
	}
}

func TestUX4DisplayMetadataAndCompiledCache(t *testing.T) {
	res, err := DisplayNumber(-5, "0.00;[Red]-0.00", DisplayOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "-5.00" {
		t.Fatalf("negative display = %q", res.Text)
	}
	if res.Meta.Index != 1 || res.Meta.Color.Name != "red" || res.Meta.Kind != SectionNumber {
		t.Fatalf("negative metadata = %+v", res.Meta)
	}
	if len(res.Format.Sections) != 2 {
		t.Fatalf("format sections = %+v", res.Format.Sections)
	}

	res, err = DisplayNumber(1500, "[>=1000][Blue]#,##0;0", DisplayOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "1,500" || res.Meta.Index != 0 || res.Meta.Condition != ">=1000" || res.Meta.Color.Name != "blue" {
		t.Fatalf("conditional display = %+v", res)
	}
	res, err = DisplayNumber(500, "[>=1000][Blue]#,##0;0", DisplayOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "500" || res.Meta.Index != 1 || res.Meta.Condition != "" {
		t.Fatalf("fallback section display = %+v", res)
	}

	res, err = DisplayNumber(1234.5, "_($* #,##0.00_)", DisplayOptions{Width: 16})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != " $     1,234.50 " {
		t.Fatalf("accounting display = %q", res.Text)
	}
	if res.Meta.Padding != 2 || res.Meta.FillChar != ' ' || !res.Meta.FillBefore {
		t.Fatalf("accounting metadata = %+v", res.Meta)
	}
	meta, err := ParseFormatMeta(`[Color3]#,##0;[Red]-#,##0`)
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Sections) != 2 || meta.Sections[0].Color.Index != 3 || meta.Sections[1].Color.Name != "red" {
		t.Fatalf("indexed color metadata = %+v", meta.Sections)
	}

	// Locale decimal/grouping separators (including in currency formats).
	res, err = DisplayNumber(1234.5, `[$€-407]#,##0.00`, DisplayOptions{Decimal: ',', Thousands: '.'})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "€1.234,50" {
		t.Fatalf("German currency display = %q", res.Text)
	}
	res, err = DisplayNumber(1234.5, `[$€-407]#,##0.00`, DisplayOptions{Decimal: ',', Thousands: ' '})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "€1 234,50" {
		t.Fatalf("French currency display = %q", res.Text)
	}

	textRes, err := DisplayText("hi", `0.00;[Red]-0.00;0;@ `)
	if err != nil {
		t.Fatal(err)
	}
	if textRes.Text != "hi " || textRes.Meta.Index != 3 || textRes.Meta.Kind != SectionText {
		t.Fatalf("text display = %+v", textRes)
	}

	dateRes, err := DisplayNumber(45292, `[$-1070000]yyyy-mm-dd`, DisplayOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if dateRes.Text != "1445-06-19" || dateRes.Meta.Kind != SectionDate {
		t.Fatalf("date display = %+v", dateRes)
	}

	// LRU cache behavior and bounded capacity.
	ClearCompiledFormatCache()
	SetCompiledFormatCacheSize(2)
	defer SetCompiledFormatCacheSize(DefaultFormatCacheSize)
	if _, err := CompileFormatCached("0.00"); err != nil {
		t.Fatal(err)
	}
	if _, err := CompileFormatCached("0.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := CompileFormatCached("0.00"); err != nil { // hit, promotes 0.00
		t.Fatal(err)
	}
	if _, err := CompileFormatCached("0.000"); err != nil { // evicts LRU 0.0
		t.Fatal(err)
	}
	stats := CompiledFormatCacheStats()
	if stats.Capacity != 2 || stats.Size != 2 || stats.Hits != 1 || stats.Misses != 3 {
		t.Fatalf("cache stats = %+v", stats)
	}
	if _, err := CompileFormatCached("0.0"); err != nil { // was evicted -> miss
		t.Fatal(err)
	}
	stats = CompiledFormatCacheStats()
	if stats.Misses != 4 || stats.Size != 2 {
		t.Fatalf("cache stats after evicted access = %+v", stats)
	}

	for _, bad := range []string{`0.00"unterminated`, `0.00\`, `0;0;0;0;0`, `[$-1080000]yyyy-mm-dd`} {
		if _, err := CompileFormat(bad); err == nil {
			t.Errorf("CompileFormat(%q) should fail", bad)
		}
	}
	if _, err := DisplayNumber(1, "0.00", DisplayOptions{}); err != nil {
		t.Fatal(err)
	}
	if s := CompiledFormatCacheStats(); s.Hits+s.Misses == 0 {
		t.Fatal("DisplayNumber did not use compiled-format cache")
	}
}
