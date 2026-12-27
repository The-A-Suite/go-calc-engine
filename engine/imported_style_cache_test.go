package engine

import (
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

const importedCacheStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
	`<numFmts count="1"><numFmt numFmtId="164" formatCode="0.00"/></numFmts>` +
	`<fonts count="3">` +
	`<font><sz val="11"/><name val="Calibri"/></font>` +
	`<font><b/><sz val="14"/><color theme="4"/><name val="Calibri"/></font>` +
	`<font><i/><sz val="10"/><color rgb="FF112233"/><name val="Arial"/></font>` +
	`</fonts>` +
	`<fills count="2"><fill><patternFill patternType="none"/></fill>` +
	`<fill><patternFill patternType="solid"><fgColor rgb="FF00FF00"/><bgColor indexed="64"/></patternFill></fill></fills>` +
	`<borders count="2"><border><left/><right/><top/><bottom/><diagonal/></border>` +
	`<border><left style="thin"><color rgb="FF0000FF"/></left><right/><top/><bottom/><diagonal/></border></borders>` +
	`<cellStyleXfs count="2">` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>` +
	`<xf numFmtId="0" fontId="1" fillId="0" borderId="0"/>` +
	`</cellStyleXfs>` +
	`<cellXfs count="3">` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
	`<xf numFmtId="164" fontId="1" fillId="1" borderId="1" xfId="0" applyNumberFormat="1" applyFont="1" applyFill="1" applyBorder="1" applyProtection="1">` +
	`<alignment horizontal="center" vertical="top" wrapText="1"/><protection locked="0" hidden="1"/></xf>` +
	`<xf numFmtId="0" fontId="2" fillId="0" borderId="0" xfId="1" applyFont="0" applyFill="0" applyBorder="0" applyNumberFormat="0" applyProtection="0"/>` +
	`</cellXfs>` +
	`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
	`</styleSheet>`

func TestImportedStyleCacheMatchesDirectParse(t *testing.T) {
	theme := DefaultTheme()
	theme.Colors[4] = "#4472C4"
	formats := []string{"General", "0.00", "General"}

	wb := New()
	if err := wb.SetTheme(theme); err != nil {
		t.Fatalf("SetTheme: %v", err)
	}
	wb.SetStyles([]byte(importedCacheStyles), formats)
	snap := wb.PublishSnapshot()

	// The cache must return exactly what the per-lookup XML parser returns.
	for style := uint32(0); style < 4; style++ {
		want, wantOK := parseImportedStyleSpec([]byte(importedCacheStyles), formats, theme, wb.baseStyleSpecs, style)
		got, gotOK := wb.StyleSpec(style)
		if got != want || gotOK != wantOK {
			t.Fatalf("wb.StyleSpec(%d) = %+v ok=%v, want %+v ok=%v", style, got, gotOK, want, wantOK)
		}
		if got, gotOK := snap.StyleSpec(style); got != want || gotOK != wantOK {
			t.Fatalf("snap.StyleSpec(%d) = %+v ok=%v, want %+v ok=%v", style, got, gotOK, want, wantOK)
		}
	}
	for base := uint32(0); base < 3; base++ {
		want, wantOK := parseImportedBaseStyleSpec([]byte(importedCacheStyles), theme, base)
		got, gotOK := wb.BaseStyleSpec(base)
		if got != want || gotOK != wantOK {
			t.Fatalf("wb.BaseStyleSpec(%d) = %+v ok=%v, want %+v ok=%v", base, got, gotOK, want, wantOK)
		}
		if got, gotOK := snap.BaseStyleSpec(base); got != want || gotOK != wantOK {
			t.Fatalf("snap.BaseStyleSpec(%d) = %+v ok=%v, want %+v ok=%v", base, got, gotOK, want, wantOK)
		}
	}

	// Spot-check the decoded fields, including cellStyleXfs inheritance via
	// apply*="0" and theme color resolution.
	style1, ok := wb.StyleSpec(1)
	if !ok || style1.NumberFormat != "0.00" || !style1.Bold || style1.FontSize != 14 ||
		style1.FontColor != "#4472C4" || style1.FillColor != "#00FF00" ||
		style1.Borders.Left.Style != "thin" || style1.Borders.Left.Color != "#0000FF" ||
		style1.HAlign != "center" || style1.VAlign != "top" || !style1.WrapText ||
		!style1.Unlocked || !style1.Hidden {
		t.Fatalf("style 1 = %+v", style1)
	}
	style2, ok := wb.StyleSpec(2)
	if !ok || !style2.Bold || style2.FontSize != 14 || style2.FontName != "Calibri" ||
		style2.FontColor != "#4472C4" || style2.Italic || style2.Unlocked || style2.Hidden {
		t.Fatalf("inherited style 2 = %+v", style2)
	}

	unlocked := cell.MakeCoord(0, 0, 0)
	locked := cell.MakeCoord(0, 1, 0)
	if err := wb.SetCellStyle(unlocked, 1); err != nil {
		t.Fatalf("SetCellStyle(style 1): %v", err)
	}
	if err := wb.SetCellStyle(locked, 2); err != nil {
		t.Fatalf("SetCellStyle(style 2): %v", err)
	}
	snap = wb.PublishSnapshot()
	if wb.CellLocked(unlocked) || !wb.FormulaHidden(unlocked) {
		t.Fatalf("workbook style 1 lock/hidden = %v/%v", wb.CellLocked(unlocked), wb.FormulaHidden(unlocked))
	}
	if !wb.CellLocked(locked) || wb.FormulaHidden(locked) {
		t.Fatalf("workbook inherited style 2 lock/hidden = %v/%v", wb.CellLocked(locked), wb.FormulaHidden(locked))
	}
	if snap.CellLocked(unlocked) || !snap.FormulaHidden(unlocked) {
		t.Fatalf("snapshot style 1 lock/hidden = %v/%v", snap.CellLocked(unlocked), snap.FormulaHidden(unlocked))
	}
	if !snap.CellLocked(locked) || snap.FormulaHidden(locked) {
		t.Fatalf("snapshot inherited style 2 lock/hidden = %v/%v", snap.CellLocked(locked), snap.FormulaHidden(locked))
	}

	named := wb.NamedCellStyles()
	wantNamed := parseNamedCellStyles([]byte(importedCacheStyles))
	if len(named) != len(wantNamed) || len(named) != 1 || named[0] != wantNamed[0] {
		t.Fatalf("wb.NamedCellStyles() = %+v, want %+v", named, wantNamed)
	}
	if got := snap.NamedCellStyles(); len(got) != 1 || got[0] != wantNamed[0] {
		t.Fatalf("snap.NamedCellStyles() = %+v, want %+v", got, wantNamed)
	}
	named[0].Name = "Mutated"
	if again := wb.NamedCellStyles(); again[0].Name != "Normal" {
		t.Fatalf("NamedCellStyles returned cache-owned slice: %+v", again)
	}
}

func TestImportedStyleCacheInvalidation(t *testing.T) {
	theme := DefaultTheme()
	theme.Colors[4] = "#4472C4"
	formats := []string{"General", "0.00", "General"}

	wb := New()
	if err := wb.SetTheme(theme); err != nil {
		t.Fatalf("SetTheme: %v", err)
	}
	wb.SetStyles([]byte(importedCacheStyles), formats)
	if got, _ := wb.StyleSpec(1); got.FontColor != "#4472C4" {
		t.Fatalf("initial style 1 font color = %q", got.FontColor)
	}
	oldSnap := wb.PublishSnapshot()

	// Theme changes must rebuild imported colors without mutating old snapshots.
	theme2 := theme
	theme2.Colors[4] = "#FFAA00"
	if err := wb.SetTheme(theme2); err != nil {
		t.Fatalf("SetTheme(theme2): %v", err)
	}
	if got, _ := wb.StyleSpec(1); got.FontColor != "#FFAA00" {
		t.Fatalf("style 1 after theme change = %q, want #FFAA00", got.FontColor)
	}
	if got, _ := wb.PublishSnapshot().StyleSpec(1); got.FontColor != "#FFAA00" {
		t.Fatalf("new snapshot style 1 after theme change = %q", got.FontColor)
	}
	if got, _ := oldSnap.StyleSpec(1); got.FontColor != "#4472C4" {
		t.Fatalf("old snapshot style 1 mutated to %q", got.FontColor)
	}

	// Authored base-style overrides feed inherited imported styles.
	if err := wb.SetBaseStyleSpec(1, CellStyleSpec{
		FontName: "Arial", Bold: true, FontSize: 9, FontColor: "#123456",
	}); err != nil {
		t.Fatalf("SetBaseStyleSpec: %v", err)
	}
	if got, ok := wb.StyleSpec(2); !ok || got.FontName != "Arial" || got.FontSize != 9 ||
		got.FontColor != "#123456" || !got.Bold {
		t.Fatalf("inherited style after base override = %+v ok=%v", got, ok)
	}
	if got, ok := wb.PublishSnapshot().StyleSpec(2); !ok || got.FontName != "Arial" {
		t.Fatalf("snapshot inherited style after base override = %+v ok=%v", got, ok)
	}

	// Replacing styles.xml must rebuild the cache.
	replaced := strings.Replace(importedCacheStyles, `<color theme="4"/>`, `<color rgb="FFFF0000"/>`, 1)
	replaced = strings.Replace(replaced, `name="Normal"`, `name="Heading"`, 1)
	wb.SetStyles([]byte(replaced), formats)
	if got, _ := wb.StyleSpec(1); got.FontColor != "#FF0000" {
		t.Fatalf("style 1 after replacing styles.xml = %q, want #FF0000", got.FontColor)
	}
	if got, _ := wb.PublishSnapshot().StyleSpec(1); got.FontColor != "#FF0000" {
		t.Fatalf("snapshot style 1 after replacing styles.xml = %q", got.FontColor)
	}
	if named := wb.NamedCellStyles(); len(named) != 1 || named[0].Name != "Heading" {
		t.Fatalf("named styles after replacing styles.xml = %+v", named)
	}

	// Undo must invalidate the cache and restore the previous styles.
	if !wb.Undo() {
		t.Fatal("undo of SetStyles failed")
	}
	if got, _ := wb.StyleSpec(1); got.FontColor != "#FFAA00" {
		t.Fatalf("style 1 after undoing SetStyles = %q, want #FFAA00", got.FontColor)
	}

	// Malformed styles.xml yields no resolved styles and no panic.
	wb.SetStyles([]byte("<styleSheet><cellXfs"), formats)
	if _, ok := wb.StyleSpec(1); ok {
		t.Fatal("malformed styles.xml resolved style 1")
	}
	if _, ok := wb.PublishSnapshot().StyleSpec(1); ok {
		t.Fatal("malformed styles.xml resolved style 1 on snapshot")
	}
}

func TestImportedStyleCacheCalcBinRoundTrip(t *testing.T) {
	theme := DefaultTheme()
	theme.Colors[4] = "#4472C4"
	wb := New()
	if err := wb.SetTheme(theme); err != nil {
		t.Fatalf("SetTheme: %v", err)
	}
	wb.SetStyles([]byte(importedCacheStyles), []string{"General", "0.00", "General"})
	c := cell.MakeCoord(0, 0, 0)
	if err := wb.SetCellStyle(c, 2); err != nil {
		t.Fatalf("SetCellStyle: %v", err)
	}

	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatalf("MarshalCalcBin: %v", err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatalf("UnmarshalCalcBin: %v", err)
	}
	spec, ok := reloaded.StyleSpecAt(c)
	if !ok || !spec.Bold || spec.FontSize != 14 || spec.FontColor != "#4472C4" {
		t.Fatalf("reloaded imported style = %+v ok=%v", spec, ok)
	}
	if spec, ok := reloaded.PublishSnapshot().StyleSpecAt(c); !ok || spec.FontColor != "#4472C4" {
		t.Fatalf("reloaded snapshot imported style = %+v ok=%v", spec, ok)
	}
}
