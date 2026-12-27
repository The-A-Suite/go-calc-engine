package engine

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func TestCellStyleSpecAuthoring(t *testing.T) {
	wb := New()
	c := cell.MakeCoord(0, 0, 0)
	if err := wb.SetValue(c, cell.NewNumber(0.5)); err != nil {
		t.Fatal(err)
	}
	spec := CellStyleSpec{
		NumberFormat: "0.00",
		Bold:         true,
		Italic:       true,
		Underline:    true,
		FontSize:     14,
		FontColor:    "#f00",
		FillColor:    "00ff00",
		HAlign:       "center",
		VAlign:       "top",
		WrapText:     true,
		Borders: CellBorders{
			Top:    BorderLine{Style: "thin", Color: "#0000FF"},
			Bottom: BorderLine{Style: "medium"},
		},
	}
	style, err := wb.SetCellStyleSpec(c, spec)
	if err != nil {
		t.Fatalf("SetCellStyleSpec: %v", err)
	}
	if style != 1 {
		t.Fatalf("style index = %d, want 1", style)
	}
	if wb.CellStyle(c) != style {
		t.Fatalf("CellStyle = %d", wb.CellStyle(c))
	}
	got, ok := wb.StyleSpecAt(c)
	if !ok || got != (CellStyleSpec{
		NumberFormat: "0.00",
		Bold:         true,
		Italic:       true,
		Underline:    true,
		FontSize:     14,
		FontColor:    "#FF0000",
		FillColor:    "#00FF00",
		HAlign:       "center",
		VAlign:       "top",
		WrapText:     true,
		Borders: CellBorders{
			Top:    BorderLine{Style: "thin", Color: "#0000FF"},
			Bottom: BorderLine{Style: "medium"},
		},
	}) {
		t.Fatalf("StyleSpecAt = %+v ok=%v", got, ok)
	}
	if wb.NumberFormat(style) != "0.00" {
		t.Fatalf("NumberFormat = %q", wb.NumberFormat(style))
	}
	res, err := wb.Display(c)
	if err != nil || res.Text != "0.50" {
		t.Fatalf("Display = %+v err=%v", res, err)
	}
	snap := wb.PublishSnapshot()
	if sgot, ok := snap.StyleSpecAt(c); !ok || sgot.FontColor != "#FF0000" {
		t.Fatalf("snapshot StyleSpecAt = %+v ok=%v", sgot, ok)
	}
	if snap.NumberFormat(style) != "0.00" {
		t.Fatalf("snapshot NumberFormat = %q", snap.NumberFormat(style))
	}

	// Equal specs reuse the same style index; distinct specs allocate a new one.
	same := CellStyleSpec{
		NumberFormat: "0.00",
		Bold:         true, Italic: true, Underline: true,
		FontSize: 14, FontColor: "#FF0000", FillColor: "#00FF00",
		HAlign: "center", VAlign: "top", WrapText: true,
		Borders: CellBorders{
			Top:    BorderLine{Style: "thin", Color: "#0000FF"},
			Bottom: BorderLine{Style: "medium"},
		},
	}
	if s2, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 1, 0), same); err != nil || s2 != style {
		t.Fatalf("dedupe style = %d err=%v", s2, err)
	}
	other, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 2, 0), CellStyleSpec{NumberFormat: "0.0"})
	if err != nil || other != 2 {
		t.Fatalf("second style = %d err=%v", other, err)
	}

	// Validation.
	bad := []CellStyleSpec{
		{FontColor: "not-a-color"},
		{FontSize: -1},
		{HAlign: "diagonal"},
		{VAlign: "baseline"},
		{Borders: CellBorders{Top: BorderLine{Style: "wavy"}}},
	}
	for i, b := range bad {
		if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 3, uint32(i)), b); err == nil {
			t.Fatalf("invalid style %d accepted: %+v", i, b)
		}
	}

	// calcbin round-trip.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if rs, ok := reloaded.StyleSpecAt(c); !ok || rs.FillColor != "#00FF00" || rs.Borders.Top.Style != "thin" {
		t.Fatalf("reloaded StyleSpecAt = %+v ok=%v", rs, ok)
	}
	if reloaded.NumberFormat(style) != "0.00" {
		t.Fatalf("reloaded NumberFormat = %q", reloaded.NumberFormat(style))
	}

	// Zero spec clears the cell style; undo restores it.
	if _, err := wb.SetCellStyleSpec(c, CellStyleSpec{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := wb.StyleSpecAt(c); ok {
		t.Fatal("style spec remained after clear")
	}
	if !wb.Undo() {
		t.Fatal("undo clear style failed")
	}
	if got, ok := wb.StyleSpecAt(c); !ok || got.FontColor != "#FF0000" {
		t.Fatalf("style after undo = %+v ok=%v", got, ok)
	}
}

func TestCellStyleSpecExtendedFields(t *testing.T) {
	wb := New()
	c := cell.MakeCoord(0, 0, 0)
	spec := CellStyleSpec{
		NumberFormat: "0.0",
		FontName:     "Aptos",
		Bold:         true,
		Italic:       true,
		Underline:    true,
		Strike:       true,
		VertAlign:    "superscript",
		FontSize:     12,
		FontColor:    "#112233",
		FillPattern:  "darkGrid",
		FillColor:    "#CC0000",
		FillBgColor:  "#FFFF00",
		HAlign:       "justify",
		VAlign:       "bottom",
		WrapText:     true,
		TextRotation: 135,
		Indent:       2,
		ShrinkToFit:  true,
		Borders: CellBorders{
			Diagonal:     BorderLine{Style: "dashed", Color: "#0000FF"},
			DiagonalUp:   true,
			DiagonalDown: true,
		},
		Unlocked: true,
		Hidden:   true,
	}
	style, err := wb.SetCellStyleSpec(c, spec)
	if err != nil {
		t.Fatalf("SetCellStyleSpec: %v", err)
	}
	got, ok := wb.StyleSpecAt(c)
	if !ok || got != spec {
		t.Fatalf("StyleSpecAt = %+v ok=%v, want %+v", got, ok, spec)
	}
	if snap, ok := wb.PublishSnapshot().StyleSpecAt(c); !ok || snap != spec {
		t.Fatalf("snapshot StyleSpecAt = %+v ok=%v", snap, ok)
	}
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := reloaded.StyleSpecAt(c); !ok || got != spec {
		t.Fatalf("calcbin StyleSpecAt = %+v ok=%v", got, ok)
	}
	if kind := reloaded.CellStyle(c); kind != style {
		t.Fatalf("calcbin style index = %d, want %d", kind, style)
	}

	bad := []CellStyleSpec{
		{FillPattern: "weird"},
		{FillBgColor: "not-a-color"},
		{FillBgColorRef: ColorRef{Kind: ColorRefTheme, Index: 99}},
		{VertAlign: "middle"},
		{TextRotation: -1},
		{TextRotation: 181},
		{Indent: -1},
		{Indent: 251},
		{Borders: CellBorders{Diagonal: BorderLine{Style: "wavy"}}},
	}
	for i, b := range bad {
		if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 3, uint32(i)), b); err == nil {
			t.Fatalf("invalid extended style %d accepted: %+v", i, b)
		}
	}
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 4, 0), CellStyleSpec{
		TextRotation: 255, FillPattern: "gray125", VertAlign: "subscript",
	}); err != nil {
		t.Fatalf("valid vertical rotation/pattern rejected: %v", err)
	}
}

func TestImportedStyleParsingAndEditing(t *testing.T) {
	const imported = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<numFmts count="1"><numFmt numFmtId="164" formatCode="0.00"/></numFmts>` +
		`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font>` +
		`<font><b/><sz val="14"/><color rgb="FFFF0000"/><name val="Calibri"/></font></fonts>` +
		`<fills count="2"><fill><patternFill patternType="none"/></fill>` +
		`<fill><patternFill patternType="solid"><fgColor rgb="FF00FF00"/><bgColor indexed="64"/></patternFill></fill></fills>` +
		`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
		`<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
		`<xf numFmtId="164" fontId="1" fillId="1" borderId="0" xfId="0" applyNumberFormat="1" applyFont="1" applyFill="1">` +
		`<alignment horizontal="center" vertical="top" wrapText="1"/></xf></cellXfs>` +
		`</styleSheet>`
	wb := New()
	wb.SetStyles([]byte(imported), []string{"General", "0.00"})
	c := cell.MakeCoord(0, 0, 0)
	if err := wb.SetCellStyle(c, 1); err != nil {
		t.Fatal(err)
	}
	parsed, ok := wb.StyleSpecAt(c)
	if !ok || parsed.NumberFormat != "0.00" || !parsed.Bold || parsed.FontSize != 14 ||
		parsed.FontColor != "#FF0000" || parsed.FillColor != "#00FF00" ||
		parsed.HAlign != "center" || parsed.VAlign != "top" || !parsed.WrapText {
		t.Fatalf("parsed imported style = %+v ok=%v", parsed, ok)
	}
	if snapSpec, ok := wb.PublishSnapshot().StyleSpecAt(c); !ok || snapSpec.FillColor != "#00FF00" {
		t.Fatalf("snapshot parsed style = %+v ok=%v", snapSpec, ok)
	}

	edited := CellStyleSpec{
		NumberFormat: "0.0",
		Bold:         true,
		Italic:       true,
		FillColor:    "#0000FF",
		HAlign:       "right",
	}
	if err := wb.SetStyleSpec(1, edited); err != nil {
		t.Fatalf("SetStyleSpec: %v", err)
	}
	if got, ok := wb.StyleSpec(1); !ok || got != edited {
		t.Fatalf("StyleSpec after edit = %+v ok=%v", got, ok)
	}
	if wb.CellStyle(c) != 1 || wb.NumberFormat(1) != "0.0" {
		t.Fatalf("style index/format after edit = %d %q", wb.CellStyle(c), wb.NumberFormat(1))
	}
	if res, err := wb.Display(c); err == nil {
		if res.Text != "" {
			t.Fatalf("unexpected display text for empty cell: %+v", res)
		}
	} else {
		t.Fatalf("Display: %v", err)
	}
	if err := wb.SetStyleSpec(9, edited); err == nil {
		t.Fatal("SetStyleSpec accepted missing style index")
	}

	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := reloaded.StyleSpec(1); !ok || got != edited || reloaded.NumberFormat(1) != "0.0" {
		t.Fatalf("calcbin edited style = %+v ok=%v format=%q", got, ok, reloaded.NumberFormat(1))
	}
	if !wb.Undo() {
		t.Fatal("undo style edit failed")
	}
	if got, ok := wb.StyleSpec(1); !ok || got.NumberFormat != "0.00" || !got.Bold || got.Italic {
		t.Fatalf("style after undo = %+v ok=%v", got, ok)
	}
}

func TestAddBaseStyleSpec(t *testing.T) {
	wb := New()
	idx, err := wb.AddBaseStyleSpec(CellStyleSpec{Bold: true, FillColor: "#FFF2CC", FontColor: "#1B4332"})
	if err != nil {
		t.Fatalf("AddBaseStyleSpec: %v", err)
	}
	if idx != 1 {
		t.Fatalf("first added base style index = %d, want 1", idx)
	}
	got, ok := wb.BaseStyleSpec(idx)
	if !ok || !got.Bold || got.FillColor != "#FFF2CC" || got.FontColor != "#1B4332" {
		t.Fatalf("BaseStyleSpec(%d) = %+v ok=%v", idx, got, ok)
	}
	if err := wb.SetNamedCellStyle(NamedCellStyle{Name: "Accent", XfID: idx}); err != nil {
		t.Fatalf("SetNamedCellStyle: %v", err)
	}
	next, err := wb.AddBaseStyleSpec(CellStyleSpec{Italic: true})
	if err != nil || next != 2 {
		t.Fatalf("second AddBaseStyleSpec = %d, %v", next, err)
	}
	if !wb.Undo() {
		t.Fatal("undo AddBaseStyleSpec failed")
	}
	if _, ok := wb.BaseStyleSpec(2); ok {
		t.Fatal("base style 2 survived undo")
	}
	if _, ok := wb.NamedCellStyle("Accent"); !ok {
		t.Fatal("named style lost after undo of later base style")
	}
}

func TestNamedCellStylesAndInheritance(t *testing.T) {
	const imported = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<numFmts count="1"><numFmt numFmtId="164" formatCode="0.000"/></numFmts>` +
		`<fonts count="3"><font><sz val="11"/><name val="Calibri"/></font>` +
		`<font><b/><sz val="14"/><color rgb="FFFF0000"/><name val="Calibri"/></font>` +
		`<font><i/><sz val="11"/><color rgb="FF0000FF"/><name val="Calibri"/></font></fonts>` +
		`<fills count="3"><fill><patternFill patternType="none"/></fill>` +
		`<fill><patternFill patternType="gray125"/></fill>` +
		`<fill><patternFill patternType="solid"><fgColor rgb="FF00FF00"/><bgColor indexed="64"/></patternFill></fill></fills>` +
		`<borders count="2"><border><left/><right/><top/><bottom/><diagonal/></border>` +
		`<border><left style="thin"><color rgb="FF000000"/></left><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellStyleXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>` +
		`<xf numFmtId="164" fontId="1" fillId="2" borderId="1" applyNumberFormat="1" applyFont="1" applyFill="1" applyBorder="1">` +
		`<alignment horizontal="center" wrapText="1"/><protection locked="0"/></xf></cellStyleXfs>` +
		`<cellXfs count="3"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
		`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="1" applyNumberFormat="0" applyFont="0" applyFill="0" applyBorder="0" applyAlignment="0" applyProtection="0"/>` +
		`<xf numFmtId="0" fontId="2" fillId="0" borderId="0" xfId="1" applyNumberFormat="0" applyFont="1" applyFill="0" applyBorder="0" applyAlignment="0" applyProtection="0"/></cellXfs>` +
		`<cellStyles count="2"><cellStyle name="Normal" xfId="0" builtinId="0"/>` +
		`<cellStyle name="Heading 1" xfId="1" builtinId="16" customBuiltin="1"/></cellStyles>` +
		`</styleSheet>`

	wb := New()
	wb.SetStyles([]byte(imported), []string{"General", "General", "General"})
	if err := wb.SetCellStyle(at(0, 0), 1); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetCellStyle(at(0, 1), 2); err != nil {
		t.Fatal(err)
	}

	named := wb.NamedCellStyles()
	if len(named) != 2 || named[1].Name != "Heading 1" || named[1].XfID != 1 ||
		!named[1].HasBuiltinID || named[1].BuiltinID != 16 || !named[1].CustomBuiltin {
		t.Fatalf("NamedCellStyles = %+v", named)
	}
	if got, ok := wb.NamedCellStyle("heading 1"); !ok || got.XfID != 1 {
		t.Fatalf("NamedCellStyle lookup = %+v ok=%v", got, ok)
	}
	if snap := wb.PublishSnapshot(); len(snap.NamedStyles) != 2 {
		t.Fatalf("snapshot NamedStyles = %+v", snap.NamedStyles)
	} else if got, ok := snap.NamedCellStyle("Heading 1"); !ok || got.XfID != 1 {
		t.Fatalf("snapshot NamedCellStyle = %+v ok=%v", got, ok)
	}

	base, ok := wb.BaseStyleSpec(1)
	if !ok || base.NumberFormat != "0.000" || !base.Bold || base.FontSize != 14 ||
		base.FontColor != "#FF0000" || base.FillColor != "#00FF00" ||
		base.Borders.Left.Style != "thin" || base.HAlign != "center" ||
		!base.WrapText || !base.Unlocked {
		t.Fatalf("BaseStyleSpec(1) = %+v ok=%v", base, ok)
	}

	inherited, ok := wb.StyleSpecAt(at(0, 0))
	if !ok || inherited != base {
		t.Fatalf("inherited style = %+v ok=%v, want %+v", inherited, ok, base)
	}
	overridden, ok := wb.StyleSpecAt(at(0, 1))
	if !ok || overridden.NumberFormat != "0.000" || overridden.Bold || !overridden.Italic ||
		overridden.FontSize != 11 || overridden.FontColor != "#0000FF" ||
		overridden.FillColor != "#00FF00" || overridden.Borders.Left.Style != "thin" ||
		overridden.HAlign != "center" || !overridden.Unlocked {
		t.Fatalf("overridden style = %+v ok=%v", overridden, ok)
	}

	link1, ok := wb.CellStyleLink(1)
	if !ok || !link1.HasBase || link1.BaseXfID != 1 ||
		link1.Apply.NumberFormat || link1.Apply.Font || link1.Apply.Fill ||
		link1.Apply.Border || link1.Apply.Alignment || link1.Apply.Protection {
		t.Fatalf("style 1 link = %+v ok=%v", link1, ok)
	}
	link2, ok := wb.CellStyleLink(2)
	if !ok || !link2.HasBase || link2.BaseXfID != 1 || !link2.Apply.Font ||
		link2.Apply.Fill || link2.Apply.Alignment || link2.Apply.Protection {
		t.Fatalf("style 2 link = %+v ok=%v", link2, ok)
	}

	// Editing the base style propagates through the inheritance chain.
	base.FillColor = "#112233"
	base.NumberFormat = "0.0"
	if err := wb.SetBaseStyleSpec(1, base); err != nil {
		t.Fatal(err)
	}
	if got, _ := wb.StyleSpecAt(at(0, 0)); got.FillColor != "#112233" || got.NumberFormat != "0.0" {
		t.Fatalf("inherited style after base edit = %+v", got)
	}
	if got, _ := wb.StyleSpecAt(at(0, 1)); got.FillColor != "#112233" || got.NumberFormat != "0.0" ||
		!got.Italic || got.FontColor != "#0000FF" {
		t.Fatalf("overridden style after base edit = %+v", got)
	}
	if wb.NumberFormat(1) != "0.0" || wb.PublishSnapshot().NumberFormat(2) != "0.0" {
		t.Fatalf("inherited NumberFormat = %q / %q", wb.NumberFormat(1), wb.PublishSnapshot().NumberFormat(2))
	}
	if err := wb.SetBaseStyleSpec(9, base); err == nil {
		t.Fatal("SetBaseStyleSpec accepted missing base style")
	}

	// Named style authoring, snapshots, undo, and .calcbin persistence.
	if err := wb.SetNamedCellStyle(NamedCellStyle{
		Name: "  Custom Heading ", XfID: 1, BuiltinID: 7, HasBuiltinID: true,
	}); err != nil {
		t.Fatal(err)
	}
	if got, ok := wb.NamedCellStyle("custom heading"); !ok || got.Name != "Custom Heading" || got.BuiltinID != 7 {
		t.Fatalf("SetNamedCellStyle lookup = %+v ok=%v", got, ok)
	}
	if err := wb.SetNamedCellStyle(NamedCellStyle{Name: "Bad", XfID: 9}); err == nil {
		t.Fatal("SetNamedCellStyle accepted missing base style")
	}
	if err := wb.SetNamedCellStyle(NamedCellStyle{Name: " "}); err == nil {
		t.Fatal("SetNamedCellStyle accepted empty name")
	}
	if !wb.DeleteNamedCellStyle("Custom Heading") || wb.DeleteNamedCellStyle("Custom Heading") {
		t.Fatal("DeleteNamedCellStyle existence mismatch")
	}
	if !wb.Undo() {
		t.Fatal("undo DeleteNamedCellStyle failed")
	}
	if _, ok := wb.NamedCellStyle("Custom Heading"); !ok {
		t.Fatal("named style missing after undo")
	}

	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := reloaded.BaseStyleSpec(1); !ok || got != base {
		t.Fatalf("calcbin base style = %+v ok=%v want %+v", got, ok, base)
	}
	if got, ok := reloaded.NamedCellStyle("Custom Heading"); !ok || got.BuiltinID != 7 {
		t.Fatalf("calcbin named style = %+v ok=%v", got, ok)
	}
	if got, _ := reloaded.StyleSpecAt(at(0, 0)); got.FillColor != "#112233" || got.NumberFormat != "0.0" {
		t.Fatalf("calcbin inherited style = %+v", got)
	}
}

func TestApplyFilterViewHiddenRows(t *testing.T) {
	wb := New()
	setText := func(r, c uint32, s string) {
		t.Helper()
		if err := wb.SetValue(cell.MakeCoord(0, r, c), cell.NewString(wb.Intern(s))); err != nil {
			t.Fatal(err)
		}
	}
	setText(0, 0, "Name")
	setText(0, 1, "Region")
	setText(1, 0, "A")
	setText(1, 1, "East")
	setText(2, 0, "B")
	setText(2, 1, "West")
	setText(3, 0, "C")
	setText(3, 1, "East")
	id, err := wb.SetFilterView(FilterView{
		Name: "East", Sheet: 0,
		R1: 0, C1: 0, R2: 3, C2: 1, HasHeader: true,
		Conditions: []FilterCondition{{Column: 1, Operator: FilterEqual, Value: "East"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := wb.ApplyFilterView(id); err != nil {
		t.Fatalf("ApplyFilterView: %v", err)
	}
	meta := wb.SheetMeta(0)
	if !meta.HiddenRows[2] || meta.HiddenRows[1] || meta.HiddenRows[3] || meta.HiddenRows[0] {
		t.Fatalf("HiddenRows = %+v", meta.HiddenRows)
	}
	if !wb.Undo() {
		t.Fatal("undo ApplyFilterView failed")
	}
	if len(wb.SheetMeta(0).HiddenRows) != 0 {
		t.Fatalf("HiddenRows after undo = %+v", wb.SheetMeta(0).HiddenRows)
	}
	if err := wb.ApplyFilterView(id); err != nil {
		t.Fatal(err)
	}
	if err := wb.ClearFilterView(id); err != nil {
		t.Fatalf("ClearFilterView: %v", err)
	}
	if len(wb.SheetMeta(0).HiddenRows) != 0 {
		t.Fatalf("HiddenRows after clear = %+v", wb.SheetMeta(0).HiddenRows)
	}
}

func TestCellStyleSpecRect(t *testing.T) {
	wb := New()
	if _, err := wb.SetCellStyleSpec(cell.MakeCoord(0, 0, 0), CellStyleSpec{Bold: true}); err != nil {
		t.Fatal(err)
	}
	undoBefore, _ := wb.UndoDepth()

	// Patch-style pass over A1:C2: resolve sees each cell's existing spec.
	applied, err := wb.SetCellStyleSpecRect(0, 0, 0, 1, 2, func(_ cell.Coord, existing CellStyleSpec) CellStyleSpec {
		existing.Italic = true
		return existing
	})
	if err != nil {
		t.Fatalf("SetCellStyleSpecRect: %v", err)
	}
	if applied != 6 {
		t.Fatalf("applied = %d, want 6", applied)
	}
	undoAfter, _ := wb.UndoDepth()
	if undoAfter != undoBefore+1 {
		t.Fatalf("undo depth = %d, want %d (one record for the whole rectangle)", undoAfter, undoBefore+1)
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 0, 0)); !ok || !got.Bold || !got.Italic {
		t.Fatalf("A1 = %+v ok=%v, want bold+italic", got, ok)
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 1, 2)); !ok || got.Bold || !got.Italic {
		t.Fatalf("C2 = %+v ok=%v, want italic only", got, ok)
	}
	if wb.CellStyle(cell.MakeCoord(0, 1, 0)) != wb.CellStyle(cell.MakeCoord(0, 1, 1)) {
		t.Fatal("equal resolved specs did not share a style index")
	}
	if wb.CellStyle(cell.MakeCoord(0, 0, 0)) == wb.CellStyle(cell.MakeCoord(0, 1, 0)) {
		t.Fatal("bold+italic cell reused the italic style index")
	}
	if got, ok := wb.PublishSnapshot().StyleSpecAt(cell.MakeCoord(0, 1, 2)); !ok || !got.Italic {
		t.Fatalf("snapshot C2 = %+v ok=%v, want italic", got, ok)
	}

	// One undo reverts the whole rectangle; redo restores it.
	if !wb.Undo() {
		t.Fatal("undo failed")
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 0, 0)); !ok || !got.Bold || got.Italic {
		t.Fatalf("A1 after undo = %+v ok=%v, want bold only", got, ok)
	}
	if _, ok := wb.StyleSpecAt(cell.MakeCoord(0, 1, 0)); ok {
		t.Fatal("B1 style survived undo")
	}
	if !wb.Redo() {
		t.Fatal("redo failed")
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 1, 2)); !ok || !got.Italic {
		t.Fatalf("C2 after redo = %+v ok=%v, want italic", got, ok)
	}

	// A zero spec clears that cell's style.
	if _, err := wb.SetCellStyleSpecRect(0, 0, 0, 2, 0, func(coord cell.Coord, existing CellStyleSpec) CellStyleSpec {
		if coord.Row() == 1 {
			return CellStyleSpec{}
		}
		existing.Underline = true
		return existing
	}); err != nil {
		t.Fatalf("clear pass: %v", err)
	}
	if _, ok := wb.StyleSpecAt(cell.MakeCoord(0, 1, 0)); ok {
		t.Fatal("B2 style remained after zero spec")
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 0, 0)); !ok || !got.Underline || !got.Bold || !got.Italic {
		t.Fatalf("A1 = %+v ok=%v, want bold+italic+underline", got, ok)
	}

	// An invalid spec rejects the whole rectangle without changing any cell.
	undoBefore, _ = wb.UndoDepth()
	if _, err := wb.SetCellStyleSpecRect(0, 3, 0, 3, 2, func(coord cell.Coord, _ CellStyleSpec) CellStyleSpec {
		if coord.Col() == 1 {
			return CellStyleSpec{FontColor: "not-a-color"}
		}
		return CellStyleSpec{Bold: true}
	}); err == nil {
		t.Fatal("invalid spec accepted")
	}
	for c := uint32(0); c < 3; c++ {
		if _, ok := wb.StyleSpecAt(cell.MakeCoord(0, 3, c)); ok {
			t.Fatalf("cell row 3 col %d styled despite rejection", c)
		}
	}
	if d, _ := wb.UndoDepth(); d != undoBefore {
		t.Fatalf("undo depth changed on rejected rectangle: %d → %d", undoBefore, d)
	}

	// Merged cells resolve to their anchor.
	if err := wb.MergeCells(0, 5, 1, 5, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpecRect(0, 5, 2, 5, 2, func(_ cell.Coord, existing CellStyleSpec) CellStyleSpec {
		existing.Bold = true
		return existing
	}); err != nil {
		t.Fatalf("merged rect: %v", err)
	}
	if got, ok := wb.StyleSpecAt(cell.MakeCoord(0, 5, 1)); !ok || !got.Bold {
		t.Fatalf("merge anchor = %+v ok=%v, want bold", got, ok)
	}

	// A protected range rejects the whole rectangle atomically.
	if _, err := wb.SetProtectedRange(ProtectedRange{Sheet: 0, R1: 7, C1: 0, R2: 7, C2: 0}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetCellStyleSpecRect(0, 6, 0, 7, 1, func(_ cell.Coord, existing CellStyleSpec) CellStyleSpec {
		existing.Bold = true
		return existing
	}); err != ErrRangeProtected {
		t.Fatalf("protected rect err = %v, want ErrRangeProtected", err)
	}
	if _, ok := wb.StyleSpecAt(cell.MakeCoord(0, 6, 0)); ok {
		t.Fatal("cell styled before protected cell rejected the rectangle")
	}

	if _, err := wb.SetCellStyleSpecRect(0, 0, 0, cell.MaxRows, 0, func(_ cell.Coord, existing CellStyleSpec) CellStyleSpec {
		return existing
	}); err == nil {
		t.Fatal("out-of-bounds rectangle accepted")
	}
}
