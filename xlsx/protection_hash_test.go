package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

func TestProtectionPasswordHashXMLRoundTrip(t *testing.T) {
	wb := engine.New()
	if err := wb.SetSheetProtectionPassword(0, "secret"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetProtected(0, true); err != nil {
		t.Fatal(err)
	}
	wb.SetWorkbookStructurePassword("admin")
	wb.SetWorkbookStructureProtected(true)

	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, out)
	wbXML := string(parts["xl/workbook.xml"])
	if !strings.Contains(wbXML, `<workbookProtection lockStructure="1" workbookPassword="`) {
		t.Fatalf("workbook.xml missing structure password:\n%s", wbXML)
	}
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	if !strings.Contains(sheet, `<sheetProtection sheet="1" password="`) {
		t.Fatalf("sheet1.xml missing sheet password:\n%s", sheet)
	}
	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.VerifySheetPassword(0, "secret") || reloaded.VerifySheetPassword(0, "wrong") {
		t.Fatal("reloaded sheet password hash mismatch")
	}
	if !reloaded.VerifyWorkbookStructurePassword("admin") || reloaded.VerifyWorkbookStructurePassword("wrong") {
		t.Fatal("reloaded workbook password hash mismatch")
	}
}

func TestModernProtectionHashXMLRoundTrip(t *testing.T) {
	wb := engine.New()
	modern := engine.PasswordHash{
		AlgorithmName: "SHA-512",
		HashValue:     "5l3mgNHXpWiFaBPv5Yso1Xd/UifWvQWmlDnl/hsCYbFT2sJCzorjRmBCQ/3qeDu6Q/4+GIE8a1DsdaTwYh1q2g==",
		SaltValue:     "876MLoKTq42+/DLp415iZQ==",
		SpinCount:     100000,
	}
	if err := wb.SetSheetProtectionHash(0, modern); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetProtected(0, true); err != nil {
		t.Fatal(err)
	}
	wb.SetWorkbookStructureHash(modern)
	wb.SetWorkbookStructureProtected(true)
	out, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, out)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	for _, want := range []string{
		`algorithmName="SHA-512"`,
		`hashValue="5l3mgNHXpWiFaBPv5Yso1Xd/UifWvQWmlDnl/hsCYbFT2sJCzorjRmBCQ/3qeDu6Q/4+GIE8a1DsdaTwYh1q2g=="`,
		`saltValue="876MLoKTq42+/DLp415iZQ=="`,
		`spinCount="100000"`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet1.xml missing %q:\n%s", want, sheet)
		}
	}
	wbXML := string(parts["xl/workbook.xml"])
	for _, want := range []string{
		`workbookAlgorithmName="SHA-512"`,
		`workbookHashValue="5l3mgNHXpWiFaBPv5Yso1Xd/UifWvQWmlDnl/hsCYbFT2sJCzorjRmBCQ/3qeDu6Q/4+GIE8a1DsdaTwYh1q2g=="`,
		`workbookSaltValue="876MLoKTq42+/DLp415iZQ=="`,
		`workbookSpinCount="100000"`,
	} {
		if !strings.Contains(wbXML, want) {
			t.Errorf("workbook.xml missing %q:\n%s", want, wbXML)
		}
	}
	reloaded, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.VerifySheetPassword(0, "pwd") {
		t.Fatal("reloaded modern sheet hash did not verify")
	}
	if !reloaded.VerifyWorkbookStructurePassword("pwd") {
		t.Fatal("reloaded modern workbook hash did not verify")
	}
}
