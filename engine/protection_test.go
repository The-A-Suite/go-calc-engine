package engine

import "testing"

func TestProtectionPasswordHashes(t *testing.T) {
	legacy := LegacyPasswordHash("secret")
	if legacy.Password == "" || !legacy.Verify("secret") {
		t.Fatalf("legacy hash %+v did not verify", legacy)
	}
	if legacy.Verify("wrong") {
		t.Fatal("legacy hash accepted wrong password")
	}
	if LegacyPasswordHash("").Password != "" {
		t.Fatal("empty password should not produce a hash")
	}

	modern := PasswordHash{
		AlgorithmName: "SHA-512",
		HashValue:     "5l3mgNHXpWiFaBPv5Yso1Xd/UifWvQWmlDnl/hsCYbFT2sJCzorjRmBCQ/3qeDu6Q/4+GIE8a1DsdaTwYh1q2g==",
		SaltValue:     "876MLoKTq42+/DLp415iZQ==",
		SpinCount:     100000,
	}
	if !modern.Verify("pwd") {
		t.Fatal("modern SHA-512 hash did not verify")
	}
	if modern.Verify("not-pwd") {
		t.Fatal("modern SHA-512 hash accepted wrong password")
	}

	wb := New()
	if err := wb.SetSheetProtectionPassword(0, "secret"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetProtected(0, true); err != nil {
		t.Fatal(err)
	}
	if !wb.VerifySheetPassword(0, "secret") || wb.VerifySheetPassword(0, "nope") {
		t.Fatal("sheet password verification mismatch")
	}
	if snap := wb.PublishSnapshot(); snap.SheetProtectionHash(0) != wb.SheetProtectionHash(0) {
		t.Fatal("snapshot sheet hash mismatch")
	}
	if err := wb.SetSheetProtectionPassword(0, ""); err != nil {
		t.Fatal(err)
	}
	if !wb.SheetProtectionHash(0).IsZero() {
		t.Fatal("empty sheet password did not clear hash")
	}

	wb.SetWorkbookStructurePassword("admin")
	wb.SetWorkbookStructureProtected(true)
	if !wb.VerifyWorkbookStructurePassword("admin") || wb.VerifyWorkbookStructurePassword("other") {
		t.Fatal("workbook password verification mismatch")
	}
	if snap := wb.PublishSnapshot(); snap.WorkbookStructureHash() != wb.WorkbookStructureHash() {
		t.Fatal("snapshot workbook hash mismatch")
	}

	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.VerifyWorkbookStructurePassword("admin") {
		t.Fatal("calcbin lost workbook password hash")
	}
	if err := reloaded.SetSheetProtectionPassword(0, "sheetpw"); err != nil {
		t.Fatal(err)
	}
	if !reloaded.VerifySheetPassword(0, "sheetpw") {
		t.Fatal("calcbin lost sheet password hash")
	}

	opts := DefaultSheetProtectionOptions()
	opts.FormatCells = false
	opts.InsertRows = false
	opts.Objects = true
	if err := wb.SetSheetProtectionOptions(0, &opts); err != nil {
		t.Fatal(err)
	}
	wb.SetWorkbookProtectionOptions(true, true, true)
	gotOpts := wb.SheetProtectionOptions(0)
	if gotOpts == nil || gotOpts.FormatCells || gotOpts.InsertRows || !gotOpts.Objects {
		t.Fatalf("sheet options = %+v", gotOpts)
	}
	structure, windows, revision := wb.WorkbookProtectionOptions()
	if !structure || !windows || !revision {
		t.Fatalf("workbook protection options = %v %v %v", structure, windows, revision)
	}
	data2, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded2, err := UnmarshalCalcBin(data2)
	if err != nil {
		t.Fatal(err)
	}
	gotOpts = reloaded2.SheetProtectionOptions(0)
	if gotOpts == nil || gotOpts.FormatCells || gotOpts.InsertRows || !gotOpts.Objects {
		t.Fatalf("reloaded sheet options = %+v", gotOpts)
	}
	structure, windows, revision = reloaded2.WorkbookProtectionOptions()
	if !structure || !windows || !revision {
		t.Fatalf("reloaded workbook options = %v %v %v", structure, windows, revision)
	}
	snap2 := reloaded2.PublishSnapshot()
	if snap2.SheetProtectionOptions(0) == nil || !snap2.LockWindows || !snap2.LockRevision {
		t.Fatal("snapshot protection options missing")
	}
}
