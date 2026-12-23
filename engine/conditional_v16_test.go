package engine

import (
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func conditionalStyleMatchesID(st ConditionalStyle, id uint32) bool {
	for _, got := range st.MatchedRuleIDs {
		if got == id {
			return true
		}
	}
	return false
}

func TestConditionalFormattingRuleBreadth(t *testing.T) {
	wb := New()
	for i, v := range []float64{10, 20, 30, 40, 50} {
		mustSetValue(t, wb, cell.MakeCoord(0, uint32(i), 0), cell.NewNumber(v))
	}
	for i, s := range []string{"alpha", "Beta", "alpha", "gamma", ""} {
		mustSetValue(t, wb, cell.MakeCoord(0, uint32(i), 1), cell.NewString(wb.Intern(s)))
	}
	mustSetValue(t, wb, cell.MakeCoord(0, 0, 2), cell.NewError(cell.ErrDiv0))
	mustSetValue(t, wb, cell.MakeCoord(0, 2, 2), cell.NewString(wb.Intern("")))

	topID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 0,
		Type: ConditionalTop10, Rank: 2,
		Style: ConditionalFormatStyle{FillColor: "#FF0000"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(top10): %v", err)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 2, 0)); conditionalStyleMatchesID(st, topID) {
		t.Fatalf("top10 matched 30: %+v", st)
	}
	for _, row := range []uint32{3, 4} {
		if st := wb.ConditionalStyleAt(cell.MakeCoord(0, row, 0)); !conditionalStyleMatchesID(st, topID) {
			t.Fatalf("top10 missed row %d: %+v", row, st)
		}
	}

	pctID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 0,
		Type: ConditionalTop10, Rank: 40, Percent: true,
		Style: ConditionalFormatStyle{FillColor: "#00FF00"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(top10 percent): %v", err)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 3, 0)); !conditionalStyleMatchesID(st, pctID) {
		t.Fatalf("top10 percent missed 40: %+v", st)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 2, 0)); conditionalStyleMatchesID(st, pctID) {
		t.Fatalf("top10 percent matched 30: %+v", st)
	}

	bottomID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 0,
		Type: ConditionalTop10, Rank: 2, Bottom: true,
		Style: ConditionalFormatStyle{FillColor: "#0000FF"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(top10 bottom): %v", err)
	}
	for _, row := range []uint32{0, 1} {
		if st := wb.ConditionalStyleAt(cell.MakeCoord(0, row, 0)); !conditionalStyleMatchesID(st, bottomID) {
			t.Fatalf("bottom2 missed row %d: %+v", row, st)
		}
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 2, 0)); conditionalStyleMatchesID(st, bottomID) {
		t.Fatalf("bottom2 matched 30: %+v", st)
	}

	// Above average (strict), including equal, below average, and stdDev offset.
	aboveID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 0,
		Type:  ConditionalAboveAverage,
		Style: ConditionalFormatStyle{FillColor: "#111111"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(aboveAverage): %v", err)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 2, 0)); conditionalStyleMatchesID(st, aboveID) {
		t.Fatalf("aboveAverage matched 30: %+v", st)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 3, 0)); !conditionalStyleMatchesID(st, aboveID) {
		t.Fatalf("aboveAverage missed 40: %+v", st)
	}
	equalID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 0,
		Type: ConditionalAboveAverage, EqualAverage: true,
		Style: ConditionalFormatStyle{FillColor: "#222222"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(equalAverage): %v", err)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 2, 0)); !conditionalStyleMatchesID(st, equalID) {
		t.Fatalf("equalAverage missed 30: %+v", st)
	}
	belowID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 0,
		Type: ConditionalAboveAverage, BelowAverage: true,
		Style: ConditionalFormatStyle{FillColor: "#333333"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(belowAverage): %v", err)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 1, 0)); !conditionalStyleMatchesID(st, belowID) {
		t.Fatalf("belowAverage missed 20: %+v", st)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 2, 0)); conditionalStyleMatchesID(st, belowID) {
		t.Fatalf("belowAverage matched 30: %+v", st)
	}
	stddevID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 0,
		Type: ConditionalAboveAverage, StdDev: 1,
		Style: ConditionalFormatStyle{FillColor: "#444444"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(stdDev): %v", err)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 3, 0)); conditionalStyleMatchesID(st, stddevID) {
		t.Fatalf("stdDev above matched 40: %+v", st)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 4, 0)); !conditionalStyleMatchesID(st, stddevID) {
		t.Fatalf("stdDev above missed 50: %+v", st)
	}

	dupID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 1, R2: 4, C2: 1,
		Type:  ConditionalDuplicateValues,
		Style: ConditionalFormatStyle{FillColor: "#555555"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(duplicate): %v", err)
	}
	uniqID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 1, R2: 4, C2: 1,
		Type:  ConditionalUniqueValues,
		Style: ConditionalFormatStyle{FillColor: "#666666"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(unique): %v", err)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 0, 1)); !conditionalStyleMatchesID(st, dupID) || conditionalStyleMatchesID(st, uniqID) {
		t.Fatalf("alpha A duplicate/unique mismatch: %+v", st)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 2, 1)); !conditionalStyleMatchesID(st, dupID) || conditionalStyleMatchesID(st, uniqID) {
		t.Fatalf("alpha C duplicate/unique mismatch: %+v", st)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 1, 1)); conditionalStyleMatchesID(st, dupID) || !conditionalStyleMatchesID(st, uniqID) {
		t.Fatalf("Beta unique mismatch: %+v", st)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 4, 1)); conditionalStyleMatchesID(st, dupID) || conditionalStyleMatchesID(st, uniqID) {
		t.Fatalf("empty string should not match duplicate/unique: %+v", st)
	}

	blankID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 2, R2: 2, C2: 2,
		Type:  ConditionalContainsBlanks,
		Style: ConditionalFormatStyle{FillColor: "#777777"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(blanks): %v", err)
	}
	noBlankID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 2, R2: 2, C2: 2,
		Type:  ConditionalNotContainsBlanks,
		Style: ConditionalFormatStyle{FillColor: "#888888"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(notBlanks): %v", err)
	}
	errID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 2, R2: 2, C2: 2,
		Type:  ConditionalContainsErrors,
		Style: ConditionalFormatStyle{FillColor: "#999999"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(errors): %v", err)
	}
	noErrID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 2, R2: 2, C2: 2,
		Type:  ConditionalNotContainsErrors,
		Style: ConditionalFormatStyle{FillColor: "#AAAAAA"},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(notErrors): %v", err)
	}
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 0, 2)); !conditionalStyleMatchesID(st, noBlankID) || !conditionalStyleMatchesID(st, errID) || conditionalStyleMatchesID(st, blankID) || conditionalStyleMatchesID(st, noErrID) {
		t.Fatalf("error cell blank/error mismatch: %+v", st)
	}
	for _, row := range []uint32{1, 2} {
		if st := wb.ConditionalStyleAt(cell.MakeCoord(0, row, 2)); !conditionalStyleMatchesID(st, blankID) || !conditionalStyleMatchesID(st, noErrID) || conditionalStyleMatchesID(st, noBlankID) || conditionalStyleMatchesID(st, errID) {
			t.Fatalf("blank cell %d mismatch: %+v", row, st)
		}
	}

	// Validation and defaults.
	if _, err := wb.SetConditionalFormat(ConditionalFormat{Sheet: 0, Type: ConditionalTop10, Rank: 1001}); err == nil {
		t.Fatal("top10 rank 1001 accepted")
	}
	if _, err := wb.SetConditionalFormat(ConditionalFormat{Sheet: 0, Type: ConditionalAboveAverage, StdDev: 4}); err == nil {
		t.Fatal("aboveAverage stdDev 4 accepted")
	}
	defID, err := wb.SetConditionalFormat(ConditionalFormat{Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 0, Type: ConditionalTop10})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := wb.ConditionalFormat(defID); !ok || got.Rank != 10 {
		t.Fatalf("default top10 = %+v ok=%v", got, ok)
	}

	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	gotTop, ok := reloaded.ConditionalFormat(topID)
	if !ok || gotTop.Rank != 2 || gotTop.Type != ConditionalTop10 {
		t.Fatalf("reloaded top10 = %+v ok=%v", gotTop, ok)
	}
	gotAbove, ok := reloaded.ConditionalFormat(stddevID)
	if !ok || gotAbove.StdDev != 1 || gotAbove.Type != ConditionalAboveAverage {
		t.Fatalf("reloaded aboveAverage = %+v ok=%v", gotAbove, ok)
	}
	if st := reloaded.ConditionalStyleAt(cell.MakeCoord(0, 0, 1)); !conditionalStyleMatchesID(st, dupID) {
		t.Fatalf("reloaded duplicate style = %+v", st)
	}
}

func TestConditionalFormattingIconSetAndTimePeriod(t *testing.T) {
	wb := New()
	fixed := time.Date(2024, 3, 15, 12, 0, 0, 0, time.UTC)
	wb.SetClock(func() time.Time { return fixed })

	for i, v := range []float64{10, 20, 30} {
		mustSetValue(t, wb, cell.MakeCoord(0, uint32(i), 0), cell.NewNumber(v))
		mustSetValue(t, wb, cell.MakeCoord(0, uint32(i), 1), cell.NewNumber(v))
	}
	iconID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 0,
		Type: ConditionalIconSet,
		IconSet: &IconSetRule{
			IconSet: "3Arrows", ShowValue: true,
			Thresholds: []IconThreshold{
				{Type: "percent", Value: "0"},
				{Type: "percent", Value: "50"},
				{Type: "percent", Value: "100"},
			},
		},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(iconSet): %v", err)
	}
	reverseID, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, R1: 0, C1: 1, R2: 2, C2: 1,
		Type: ConditionalIconSet,
		IconSet: &IconSetRule{
			IconSet: "3Arrows", Reverse: true, ShowValue: false,
			Thresholds: []IconThreshold{
				{Type: "percent", Value: "0"},
				{Type: "percent", Value: "50"},
				{Type: "percent", Value: "100"},
			},
		},
	})
	if err != nil {
		t.Fatalf("SetConditionalFormat(iconSet reverse): %v", err)
	}
	for i, want := range []int{0, 1, 2} {
		st := wb.ConditionalStyleAt(cell.MakeCoord(0, uint32(i), 0))
		if !conditionalStyleMatchesID(st, iconID) || st.Icon == nil ||
			st.Icon.IconSet != "3Arrows" || st.Icon.Index != want || st.Icon.Count != 3 {
			t.Fatalf("iconSet A%d style = %+v", i+1, st)
		}
	}
	for i, want := range []int{2, 1, 0} {
		st := wb.ConditionalStyleAt(cell.MakeCoord(0, uint32(i), 1))
		if !conditionalStyleMatchesID(st, reverseID) || st.Icon == nil || st.Icon.Index != want {
			t.Fatalf("reverse iconSet B%d style = %+v", i+1, st)
		}
	}

	periodCells := []struct {
		period           string
		year, month, day int
	}{
		{"today", 2024, 3, 15},
		{"yesterday", 2024, 3, 14},
		{"tomorrow", 2024, 3, 16},
		{"last7Days", 2024, 3, 10},
		{"thisWeek", 2024, 3, 11},
		{"lastWeek", 2024, 3, 9},
		{"nextWeek", 2024, 3, 18},
		{"thisMonth", 2024, 3, 2},
		{"lastMonth", 2024, 2, 15},
		{"nextMonth", 2024, 4, 10},
		{"thisYear", 2024, 1, 1},
		{"lastYear", 2023, 6, 1},
	}
	periodIDs := make([]uint32, len(periodCells))
	for i, pc := range periodCells {
		serial, ec := cell.DateToSerial(pc.year, pc.month, pc.day)
		if ec != cell.ErrNone {
			t.Fatalf("DateToSerial(%d-%d-%d) = %v", pc.year, pc.month, pc.day, ec)
		}
		mustSetValue(t, wb, cell.MakeCoord(0, uint32(i), 2), cell.NewNumber(float64(serial)))
		id, err := wb.SetConditionalFormat(ConditionalFormat{
			Sheet: 0, R1: uint32(i), C1: 2, R2: uint32(i), C2: 2,
			Type: ConditionalTimePeriod, TimePeriod: pc.period,
			Style: ConditionalFormatStyle{Bold: true},
		})
		if err != nil {
			t.Fatalf("SetConditionalFormat(%s): %v", pc.period, err)
		}
		periodIDs[i] = id
	}
	for i, pc := range periodCells {
		st := wb.ConditionalStyleAt(cell.MakeCoord(0, uint32(i), 2))
		if !conditionalStyleMatchesID(st, periodIDs[i]) || !st.Bold {
			t.Fatalf("%s cell style = %+v", pc.period, st)
		}
	}
	// A date outside last7Days must not match the last7Days rule.
	serial, _ := cell.DateToSerial(2024, 3, 1)
	mustSetValue(t, wb, cell.MakeCoord(0, 20, 2), cell.NewNumber(float64(serial)))
	if st := wb.ConditionalStyleAt(cell.MakeCoord(0, 20, 2)); len(st.MatchedRuleIDs) != 0 {
		t.Fatalf("control date matched time periods: %+v", st)
	}

	// Snapshot parity (including the injected clock).
	snap := wb.PublishSnapshot()
	if st := snap.ConditionalStyleAt(cell.MakeCoord(0, 2, 0)); st.Icon == nil || st.Icon.Index != 2 {
		t.Fatalf("snapshot icon style = %+v", st)
	}
	if st := snap.ConditionalStyleAt(cell.MakeCoord(0, 0, 2)); !conditionalStyleMatchesID(st, periodIDs[0]) || !st.Bold {
		t.Fatalf("snapshot time period style = %+v", st)
	}

	// Validation.
	if _, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, Type: ConditionalIconSet,
		IconSet: &IconSetRule{IconSet: "bogus", Thresholds: []IconThreshold{{Type: "percent", Value: "0"}}},
	}); err == nil {
		t.Fatal("invalid icon set accepted")
	}
	if _, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, Type: ConditionalIconSet,
		IconSet: &IconSetRule{IconSet: "3Arrows", Thresholds: []IconThreshold{{Type: "percent", Value: "0"}}},
	}); err == nil {
		t.Fatal("icon set with wrong threshold count accepted")
	}
	if _, err := wb.SetConditionalFormat(ConditionalFormat{
		Sheet: 0, Type: ConditionalTimePeriod, TimePeriod: "someday",
	}); err == nil {
		t.Fatal("invalid time period accepted")
	}

	// calcbin round-trip preserves iconSet/timePeriod models and evaluation.
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	reloaded.SetClock(func() time.Time { return fixed })
	gotIcon, ok := reloaded.ConditionalFormat(iconID)
	if !ok || gotIcon.IconSet == nil || gotIcon.IconSet.IconSet != "3Arrows" ||
		!gotIcon.IconSet.ShowValue || len(gotIcon.IconSet.Thresholds) != 3 ||
		gotIcon.IconSet.Thresholds[1].Value != "50" {
		t.Fatalf("reloaded iconSet = %+v ok=%v", gotIcon, ok)
	}
	gotRev, ok := reloaded.ConditionalFormat(reverseID)
	if !ok || gotRev.IconSet == nil || !gotRev.IconSet.Reverse || gotRev.IconSet.ShowValue {
		t.Fatalf("reloaded reverse iconSet = %+v ok=%v", gotRev, ok)
	}
	gotPeriod, ok := reloaded.ConditionalFormat(periodIDs[0])
	if !ok || gotPeriod.Type != ConditionalTimePeriod || gotPeriod.TimePeriod != "today" {
		t.Fatalf("reloaded timePeriod = %+v ok=%v", gotPeriod, ok)
	}
	if st := reloaded.ConditionalStyleAt(cell.MakeCoord(0, 1, 0)); st.Icon == nil || st.Icon.Index != 1 {
		t.Fatalf("reloaded icon style = %+v", st)
	}
	if st := reloaded.ConditionalStyleAt(cell.MakeCoord(0, 0, 2)); !conditionalStyleMatchesID(st, periodIDs[0]) {
		t.Fatalf("reloaded time period style = %+v", st)
	}
}

func TestCalcModeSnapshotUndoAndCalcBin(t *testing.T) {
	wb := New()
	if wb.CalcMode() != CalcManual || wb.PublishSnapshot().CalcMode != CalcManual {
		t.Fatal("default calc mode is not manual")
	}
	wb.SetCalcMode(CalcAutoExceptTables)
	if wb.CalcMode() != CalcAutoExceptTables || wb.PublishSnapshot().CalcMode != CalcAutoExceptTables {
		t.Fatalf("calc mode = %v snapshot=%v", wb.CalcMode(), wb.PublishSnapshot().CalcMode)
	}
	if wb.LastCommand() != "SetCalcMode" {
		t.Fatalf("last command = %q", wb.LastCommand())
	}
	if !wb.Undo() {
		t.Fatal("undo SetCalcMode failed")
	}
	if wb.CalcMode() != CalcManual || wb.PublishSnapshot().CalcMode != CalcManual {
		t.Fatalf("calc mode after undo = %v snapshot=%v", wb.CalcMode(), wb.PublishSnapshot().CalcMode)
	}
	if !wb.Redo() || wb.CalcMode() != CalcAutoExceptTables {
		t.Fatalf("redoS calc mode = %v", wb.CalcMode())
	}
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.CalcMode() != CalcAutoExceptTables || reloaded.PublishSnapshot().CalcMode != CalcAutoExceptTables {
		t.Fatalf("reloaded calc mode = %v snapshot=%v", reloaded.CalcMode(), reloaded.PublishSnapshot().CalcMode)
	}
}
