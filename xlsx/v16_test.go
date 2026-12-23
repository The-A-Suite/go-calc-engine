package xlsx

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestConditionalFormattingBreadthXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	for i, v := range []float64{10, 20, 30, 40, 50} {
		if err := wb.SetValue(coord(0, uint32(i), 0), cell.NewNumber(v)); err != nil {
			t.Fatal(err)
		}
	}
	for i, s := range []string{"alpha", "beta"} {
		if err := wb.SetValue(coord(0, uint32(i), 1), cell.NewString(wb.Intern(s))); err != nil {
			t.Fatal(err)
		}
	}
	rules := []engine.ConditionalFormat{
		{
			Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 0,
			Type: engine.ConditionalTop10, Rank: 3, Percent: true, Bottom: true,
			Style: engine.ConditionalFormatStyle{FillColor: "#FF0000", Bold: true},
		},
		{
			Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 0,
			Type: engine.ConditionalAboveAverage, BelowAverage: true, EqualAverage: true, StdDev: 1,
			Style: engine.ConditionalFormatStyle{FillColor: "#00FF00"},
		},
		{
			Sheet: 0, R1: 0, C1: 1, R2: 1, C2: 1,
			Type:  engine.ConditionalDuplicateValues,
			Style: engine.ConditionalFormatStyle{FontColor: "#0000FF"},
		},
		{
			Sheet: 0, R1: 0, C1: 1, R2: 1, C2: 1,
			Type:  engine.ConditionalUniqueValues,
			Style: engine.ConditionalFormatStyle{Italic: true},
		},
		{
			Sheet: 0, R1: 0, C1: 1, R2: 1, C2: 1,
			Type:  engine.ConditionalContainsBlanks,
			Style: engine.ConditionalFormatStyle{FillColor: "#111111"},
		},
		{
			Sheet: 0, R1: 0, C1: 1, R2: 1, C2: 1,
			Type:  engine.ConditionalNotContainsBlanks,
			Style: engine.ConditionalFormatStyle{FillColor: "#222222"},
		},
		{
			Sheet: 0, R1: 0, C1: 1, R2: 1, C2: 1,
			Type:  engine.ConditionalContainsErrors,
			Style: engine.ConditionalFormatStyle{FillColor: "#333333"},
		},
		{
			Sheet: 0, R1: 0, C1: 1, R2: 1, C2: 1,
			Type:  engine.ConditionalNotContainsErrors,
			Style: engine.ConditionalFormatStyle{FillColor: "#444444"},
		},
	}
	for _, cf := range rules {
		if _, err := wb.SetConditionalFormat(cf); err != nil {
			t.Fatalf("SetConditionalFormat(%s): %v", cf.Type, err)
		}
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	for _, want := range []string{
		`type="top10"`,
		`rank="3"`,
		`percent="1"`,
		`bottom="1"`,
		`type="aboveAverage"`,
		`aboveAverage="0"`,
		`equalAverage="1"`,
		`stdDev="1"`,
		`type="duplicateValues"`,
		`type="uniqueValues"`,
		`type="containsBlanks"`,
		`type="notContainsBlanks"`,
		`type="containsErrors"`,
		`type="notContainsErrors"`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet XML missing %q:\n%s", want, sheet)
		}
	}
	styles := string(parts["xl/styles.xml"])
	if got, want := strings.Count(styles, "<dxf>"), len(rules); got != want {
		t.Fatalf("dxf count = %d, want %d:\n%s", got, want, styles)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	byType := make(map[engine.ConditionalFormatType]engine.ConditionalFormat)
	for _, cf := range reloaded.ConditionalFormats() {
		byType[cf.Type] = cf
	}
	if len(byType) != len(rules) {
		t.Fatalf("reloaded conditional formats = %+v", reloaded.ConditionalFormats())
	}
	if top := byType[engine.ConditionalTop10]; top.Rank != 3 || !top.Percent || !top.Bottom ||
		top.Style.FillColor != "#FF0000" || !top.Style.Bold {
		t.Fatalf("reloaded top10 = %+v", top)
	}
	if avg := byType[engine.ConditionalAboveAverage]; !avg.BelowAverage || !avg.EqualAverage || avg.StdDev != 1 ||
		avg.Style.FillColor != "#00FF00" {
		t.Fatalf("reloaded aboveAverage = %+v", avg)
	}
	if dup := byType[engine.ConditionalDuplicateValues]; dup.Style.FontColor != "#0000FF" {
		t.Fatalf("reloaded duplicates = %+v", dup)
	}
	if uniq := byType[engine.ConditionalUniqueValues]; !uniq.Style.Italic {
		t.Fatalf("reloaded unique = %+v", uniq)
	}
	if blank := byType[engine.ConditionalContainsBlanks]; blank.Style.FillColor != "#111111" {
		t.Fatalf("reloaded blanks = %+v", blank)
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	styles2 := string(parts2["xl/styles.xml"])
	if strings.Count(styles2, "<dxf>") != strings.Count(styles, "<dxf>") {
		t.Fatalf("dxfs duplicated:\nfirst=%s\nsecond=%s", styles, styles2)
	}
	reloaded2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded2.ConditionalFormats()) != len(rules) {
		t.Fatalf("second reload conditional formats = %+v", reloaded2.ConditionalFormats())
	}
}

func TestConditionalFormattingIconSetAndTimePeriodXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	for i, v := range []float64{10, 20, 30} {
		if err := wb.SetValue(coord(0, uint32(i), 0), cell.NewNumber(v)); err != nil {
			t.Fatal(err)
		}
	}
	serial, ec := cell.DateToSerial(2024, 3, 15)
	if ec != cell.ErrNone {
		t.Fatalf("DateToSerial: %v", ec)
	}
	if err := wb.SetValue(coord(0, 0, 1), cell.NewNumber(float64(serial))); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 0,
		Type: engine.ConditionalIconSet,
		IconSet: &engine.IconSetRule{
			IconSet: "3Arrows", ShowValue: false, Reverse: true,
			Thresholds: []engine.IconThreshold{
				{Type: "percent", Value: "0"},
				{Type: "percent", Value: "50"},
				{Type: "percent", Value: "100"},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetConditionalFormat(engine.ConditionalFormat{
		Sheet: 0, R1: 0, C1: 1, R2: 0, C2: 1,
		Type: engine.ConditionalTimePeriod, TimePeriod: "today",
		Style: engine.ConditionalFormatStyle{FillColor: "#FFFF00"},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	for _, want := range []string{
		`type="iconSet"`,
		`<iconSet iconSet="3Arrows" showValue="0" reverse="1">`,
		`<cfvo type="percent" val="0"/>`,
		`<cfvo type="percent" val="50"/>`,
		`<cfvo type="percent" val="100"/>`,
		`type="timePeriod"`,
		`timePeriod="today"`,
		`dxfId="0"`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet XML missing %q:\n%s", want, sheet)
		}
	}
	styles := string(parts["xl/styles.xml"])
	if !strings.Contains(styles, `<dxf>`) || !strings.Contains(styles, `FFFFFF00`) {
		t.Fatalf("styles.xml missing timePeriod dxf:\n%s", styles)
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var iconCF, periodCF engine.ConditionalFormat
	for _, cf := range reloaded.ConditionalFormats() {
		switch cf.Type {
		case engine.ConditionalIconSet:
			iconCF = cf
		case engine.ConditionalTimePeriod:
			periodCF = cf
		}
	}
	if iconCF.IconSet == nil || iconCF.IconSet.IconSet != "3Arrows" || iconCF.IconSet.ShowValue ||
		!iconCF.IconSet.Reverse || len(iconCF.IconSet.Thresholds) != 3 ||
		iconCF.IconSet.Thresholds[1].Value != "50" {
		t.Fatalf("reloaded iconSet rule = %+v", iconCF)
	}
	if periodCF.Type != engine.ConditionalTimePeriod || periodCF.TimePeriod != "today" ||
		periodCF.Style.FillColor != "#FFFF00" {
		t.Fatalf("reloaded timePeriod rule = %+v", periodCF)
	}
	for _, raw := range reloaded.PackageExtras().SheetElements[0] {
		if elementLocalName(raw) == "conditionalFormatting" {
			t.Fatalf("modeled conditionalFormatting remained in extras: %s", raw)
		}
	}
	reloaded.SetClock(func() time.Time { return time.Date(2024, 3, 15, 12, 0, 0, 0, time.UTC) })
	for i, want := range []int{2, 1, 0} {
		if st := reloaded.ConditionalStyleAt(coord(0, uint32(i), 0)); st.Icon == nil || st.Icon.Index != want {
			t.Fatalf("reloaded icon A%d = %+v, want index %d", i+1, st.Icon, want)
		}
	}
	if st := reloaded.ConditionalStyleAt(coord(0, 0, 1)); st.FillColor != "#FFFF00" {
		t.Fatalf("reloaded timePeriod style = %+v", st)
	}
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	styles2 := string(unzipAll(t, data2)["xl/styles.xml"])
	if strings.Count(styles2, "<dxf>") != strings.Count(styles, "<dxf>") {
		t.Fatalf("dxfs duplicated on second save:\nfirst=%s\nsecond=%s", styles, styles2)
	}
	reloaded2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded2.ConditionalFormats()) != 2 {
		t.Fatalf("second reload conditional formats = %+v", reloaded2.ConditionalFormats())
	}
}

func TestCalcModeXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(2)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 0, 1), "=A1*3"); err != nil {
		t.Fatal(err)
	}
	wb.SetCalcMode(engine.CalcAuto)
	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	wbXML := string(unzipAll(t, data)["xl/workbook.xml"])
	if !strings.Contains(wbXML, `calcMode="auto"`) {
		t.Fatalf("workbook XML missing calcMode auto:\n%s", wbXML)
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.CalcMode() != engine.CalcAuto || reloaded.PublishSnapshot().CalcMode != engine.CalcAuto {
		t.Fatalf("reloaded calcMode = %v snapshot=%v", reloaded.CalcMode(), reloaded.PublishSnapshot().CalcMode)
	}

	reloaded.SetCalcMode(engine.CalcAutoExceptTables)
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	wbXML2 := string(unzipAll(t, data2)["xl/workbook.xml"])
	if !strings.Contains(wbXML2, `calcMode="autoNoTable"`) {
		t.Fatalf("workbook XML missing calcMode autoNoTable:\n%s", wbXML2)
	}
	reloaded2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	if reloaded2.CalcMode() != engine.CalcAutoExceptTables {
		t.Fatalf("reloaded calcMode = %v", reloaded2.CalcMode())
	}

	reloaded2.SetCalcMode(engine.CalcManual)
	data3, err := Marshal(reloaded2)
	if err != nil {
		t.Fatal(err)
	}
	wbXML3 := string(unzipAll(t, data3)["xl/workbook.xml"])
	if !strings.Contains(wbXML3, `calcMode="manual"`) {
		t.Fatalf("workbook XML missing calcMode manual:\n%s", wbXML3)
	}
	reloaded3, err := Read(bytes.NewReader(data3), int64(len(data3)))
	if err != nil {
		t.Fatal(err)
	}
	if reloaded3.CalcMode() != engine.CalcManual {
		t.Fatalf("reloaded calcMode = %v", reloaded3.CalcMode())
	}
}

func TestReferenceStyleCalcPrRoundTrip(t *testing.T) {
	wb := engine.New()
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(2)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(0, 0, 1), cell.NewNumber(3)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetR1C1Formula(coord(0, 0, 2), "=RC[-2]+RC[-1]"); err != nil {
		t.Fatal(err)
	}
	wb.SetReferenceStyle(engine.ReferenceStyleR1C1)
	mustCalc(t, wb)

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	wbXML := string(unzipAll(t, data)["xl/workbook.xml"])
	if !strings.Contains(wbXML, `refMode="R1C1"`) {
		t.Fatalf("workbook XML missing refMode R1C1:\n%s", wbXML)
	}
	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.ReferenceStyle() != engine.ReferenceStyleR1C1 ||
		reloaded.PublishSnapshot().ReferenceStyle != engine.ReferenceStyleR1C1 {
		t.Fatalf("reloaded reference style = %v", reloaded.ReferenceStyle())
	}
	if txt, ok := reloaded.FormulaText(coord(0, 0, 2)); !ok || txt != "A1+B1" {
		t.Fatalf("reloaded stored formula = %q ok=%v", txt, ok)
	}
	if txt, ok := reloaded.R1C1FormulaText(coord(0, 0, 2)); !ok || txt != "RC[-2]+RC[-1]" {
		t.Fatalf("reloaded R1C1FormulaText = %q ok=%v", txt, ok)
	}
	mustCalc(t, reloaded)
	if v := reloaded.Get(coord(0, 0, 2)); v.Type != cell.TypeNumber || v.Num != 5 {
		t.Fatalf("reloaded formula value = %+v, want 5", v)
	}

	reloaded.SetReferenceStyle(engine.ReferenceStyleA1)
	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	wbXML2 := string(unzipAll(t, data2)["xl/workbook.xml"])
	if strings.Contains(wbXML2, `refMode=`) {
		t.Fatalf("A1 workbook XML unexpectedly contains refMode:\n%s", wbXML2)
	}
	reloaded2, err := Read(bytes.NewReader(data2), int64(len(data2)))
	if err != nil {
		t.Fatal(err)
	}
	if reloaded2.ReferenceStyle() != engine.ReferenceStyleA1 ||
		reloaded2.PublishSnapshot().ReferenceStyle != engine.ReferenceStyleA1 {
		t.Fatalf("reloaded2 reference style = %v", reloaded2.ReferenceStyle())
	}
}
