package engine

import "testing"

func TestThemeAndIndexedStyleResolution(t *testing.T) {
	theme := Theme{Name: "Custom", Colors: [12]string{
		"#FFFFFF", "#000000", "#E7E6E6", "#44546A",
		"#FF0000", "#00FF00", "#0000FF", "#FFFF00",
		"#00FFFF", "#FF00FF", "#0563C1", "#954F72",
	}}
	wb := New()
	if err := wb.SetTheme(theme); err != nil {
		t.Fatal(err)
	}
	if wb.Theme() != theme {
		t.Fatalf("Theme = %+v", wb.Theme())
	}
	styles := `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<fonts count="3"><font><sz val="11"/></font>` +
		`<font><b/><color theme="4"/></font>` +
		`<font><i/><color indexed="2"/></font></fonts>` +
		`<fills count="3"><fill><patternFill patternType="none"/></fill>` +
		`<fill><patternFill patternType="gray125"/></fill>` +
		`<fill><patternFill patternType="solid"><fgColor theme="4" tint="0.5"/><bgColor indexed="64"/></patternFill></fill></fills>` +
		`<borders count="2"><border><left/><right/><top/><bottom/><diagonal/></border>` +
		`<border><left style="thin"><color indexed="3"/></left><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellXfs count="3"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>` +
		`<xf numFmtId="0" fontId="1" fillId="2" borderId="1" applyFont="1" applyFill="1" applyBorder="1"/>` +
		`<xf numFmtId="0" fontId="2" fillId="0" borderId="0"/></cellXfs>` +
		`<colors><indexedColors><rgbColor rgb="FF000000"/><rgbColor rgb="FFFFFFFF"/><rgbColor rgb="FF112233"/></indexedColors></colors>` +
		`</styleSheet>`
	wb.SetStyles([]byte(styles), []string{"General", "General", "General"})
	if err := wb.SetCellStyle(at(0, 0), 1); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(at(0, 1), 2); err != nil {
		t.Fatal(err)
	}
	spec1, ok := wb.StyleSpecAt(at(0, 0))
	if !ok || !spec1.Bold || spec1.FontColor != "#FF0000" || spec1.FillColor != "#FF8080" ||
		spec1.Borders.Left.Color != "#00FF00" {
		t.Fatalf("theme style spec = %+v, %v", spec1, ok)
	}
	spec2, ok := wb.StyleSpecAt(at(0, 1))
	if !ok || !spec2.Italic || spec2.FontColor != "#112233" {
		t.Fatalf("indexed style spec = %+v, %v", spec2, ok)
	}
	snap := wb.PublishSnapshot()
	if snap.Theme != theme {
		t.Fatalf("snapshot Theme = %+v", snap.Theme)
	}
	if snapSpec, ok := snap.StyleSpecAt(at(0, 0)); !ok || snapSpec.FontColor != "#FF0000" {
		t.Fatalf("snapshot style spec = %+v, %v", snapSpec, ok)
	}

	// Changing the theme re-resolves imported theme colors; undo restores them.
	blue := theme
	blue.Name = "Blue"
	blue.Colors[4] = "#0000FF"
	if err := wb.SetTheme(blue); err != nil {
		t.Fatal(err)
	}
	if spec, _ := wb.StyleSpecAt(at(0, 0)); spec.FontColor != "#0000FF" || spec.FillColor != "#8080FF" {
		t.Fatalf("re-themed style spec = %+v", spec)
	}
	if !wb.Undo() {
		t.Fatal("undo SetTheme failed")
	}
	if wb.Theme() != theme {
		t.Fatalf("theme after undo = %+v", wb.Theme())
	}
	if spec, _ := wb.StyleSpecAt(at(0, 0)); spec.FontColor != "#FF0000" || spec.FillColor != "#FF8080" {
		t.Fatalf("restored style spec = %+v", spec)
	}

	// .calcbin persists the theme palette alongside imported styles.
	raw, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(raw)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Theme() != theme {
		t.Fatalf("calcbin Theme = %+v", reloaded.Theme())
	}
	if spec, _ := reloaded.StyleSpecAt(at(0, 0)); spec.FontColor != "#FF0000" ||
		spec.FillColor != "#FF8080" || spec.Borders.Left.Color != "#00FF00" {
		t.Fatalf("calcbin style spec = %+v", spec)
	}
	if spec, _ := reloaded.StyleSpecAt(at(0, 1)); spec.FontColor != "#112233" {
		t.Fatalf("calcbin indexed style spec = %+v", spec)
	}
	if err := wb.SetTheme(Theme{Colors: [12]string{"#GGGGGG"}}); err == nil {
		t.Fatal("SetTheme accepted invalid color")
	}
}

func TestThemeStyleReferencePreservation(t *testing.T) {
	theme := Theme{Name: "Custom", Colors: [12]string{
		"#FFFFFF", "#000000", "#E7E6E6", "#44546A",
		"#FF0000", "#00FF00", "#0000FF", "#FFFF00",
		"#00FFFF", "#FF00FF", "#0563C1", "#954F72",
	}}
	wb := New()
	if err := wb.SetTheme(theme); err != nil {
		t.Fatal(err)
	}
	styles := `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<fonts count="2"><font><sz val="11"/></font>` +
		`<font><b/><color theme="4"/></font></fonts>` +
		`<fills count="3"><fill><patternFill patternType="none"/></fill>` +
		`<fill><patternFill patternType="gray125"/></fill>` +
		`<fill><patternFill patternType="solid"><fgColor theme="4" tint="0.5"/><bgColor indexed="64"/></patternFill></fill></fills>` +
		`<borders count="2"><border><left/><right/><top/><bottom/><diagonal/></border>` +
		`<border><left style="thin"><color indexed="3"/></left><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>` +
		`<xf numFmtId="0" fontId="1" fillId="2" borderId="1" applyFont="1" applyFill="1" applyBorder="1"/></cellXfs>` +
		`</styleSheet>`
	wb.SetStyles([]byte(styles), []string{"General", "General"})
	_ = wb.SetCellStyle(at(0, 0), 1)
	spec, ok := wb.StyleSpecAt(at(0, 0))
	if !ok {
		t.Fatal("missing imported style")
	}
	if spec.FontColorRef != (ColorRef{Kind: ColorRefTheme, Index: 4}) ||
		spec.FillColorRef != (ColorRef{Kind: ColorRefTheme, Index: 4, Tint: 0.5}) ||
		spec.Borders.Left.ColorRef != (ColorRef{Kind: ColorRefIndexed, Index: 3}) {
		t.Fatalf("imported color refs = %+v", spec)
	}

	spec.Italic = true
	if err := wb.SetStyleSpec(1, spec); err != nil {
		t.Fatal(err)
	}
	if edited, _ := wb.StyleSpec(1); edited.FontColorRef != spec.FontColorRef ||
		edited.FillColorRef != spec.FillColorRef ||
		edited.Borders.Left.ColorRef != spec.Borders.Left.ColorRef {
		t.Fatalf("edited style lost refs: %+v", edited)
	}

	blue := theme
	blue.Colors[4] = "#0000FF"
	if err := wb.SetTheme(blue); err != nil {
		t.Fatal(err)
	}
	edited, _ := wb.StyleSpec(1)
	if edited.FontColor != "#0000FF" || edited.FillColor != "#8080FF" {
		t.Fatalf("edited style not re-resolved after SetTheme: %+v", edited)
	}
	if edited.FontColorRef != spec.FontColorRef || edited.FillColorRef != spec.FillColorRef {
		t.Fatalf("SetTheme dropped refs: %+v", edited)
	}

	raw, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := reloaded.StyleSpec(1); got != edited {
		t.Fatalf("calcbin style = %+v, want %+v", got, edited)
	}

	if _, err := wb.SetCellStyleSpec(at(0, 1), CellStyleSpec{
		FontColorRef: ColorRef{Kind: ColorRefTheme, Index: 12},
	}); err == nil {
		t.Fatal("out-of-range theme ref accepted")
	}
	if _, err := wb.SetCellStyleSpec(at(0, 1), CellStyleSpec{
		FillColorRef: ColorRef{Kind: ColorRefIndexed, Index: 64},
	}); err == nil {
		t.Fatal("out-of-range indexed ref accepted")
	}
}

func TestThemeColorMathAndResolution(t *testing.T) {
	if got := DefaultTheme().ResolveColor(4, 0); got != "#4472C4" {
		t.Fatalf("default accent1 = %q", got)
	}
	if got := (Theme{}).ResolveColor(0, 0); got != "#FFFFFF" {
		t.Fatalf("zero theme lt1 = %q", got)
	}
	if got := IndexedColor(2); got != "#FF0000" {
		t.Fatalf("IndexedColor(2) = %q", got)
	}
	if got := IndexedColor(63); got != "#333333" {
		t.Fatalf("IndexedColor(63) = %q", got)
	}
	if IndexedColor(-1) != "" || IndexedColor(64) != "" {
		t.Fatal("out-of-range indexed color should be empty")
	}
	cases := []struct {
		color string
		tint  float64
		want  string
	}{
		{"#FFFFFF", -0.15, "#D9D9D9"},
		{"#FF0000", 0.5, "#FF8080"},
		{"#000000", 0.5, "#808080"},
		{"#112233", 0, "#112233"},
	}
	for _, tc := range cases {
		if got := ApplyColorTint(tc.color, tc.tint); got != tc.want {
			t.Errorf("ApplyColorTint(%q, %v) = %q, want %q", tc.color, tc.tint, got, tc.want)
		}
	}
	if got := ApplyColorTint("nope", 0.5); got != "" {
		t.Fatalf("invalid tint color = %q", got)
	}
	custom := Theme{Colors: [12]string{"#FFFFFF", "#000000", "", "", "#FF0000"}}
	if got := custom.ResolveColor(4, 0.5); got != "#FF8080" {
		t.Fatalf("custom tint = %q", got)
	}
	if custom.ResolveColor(2, 0) != "" || custom.ResolveColor(12, 0) != "" {
		t.Fatal("unset/out-of-range theme color should be empty")
	}
}
