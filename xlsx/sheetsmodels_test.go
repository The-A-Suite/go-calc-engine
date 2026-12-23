package xlsx

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

func TestFilterViewsRenderHintsAndProtectedMetadataXLSXRoundTrip(t *testing.T) {
	wb := engine.New()
	for i, h := range []string{"Name", "Score", "Region"} {
		if err := wb.SetValue(coord(0, 0, uint32(i)), cell.NewString(wb.Intern(h))); err != nil {
			t.Fatal(err)
		}
	}
	rows := []struct {
		name   string
		score  float64
		region string
	}{
		{"Alice", 20, "East"},
		{"Bob", 10, "West"},
		{"Alice", 30, "East"},
		{"Carol", 40, "West"},
	}
	for i, row := range rows {
		r := uint32(i + 1)
		if err := wb.SetValue(coord(0, r, 0), cell.NewString(wb.Intern(row.name))); err != nil {
			t.Fatal(err)
		}
		if err := wb.SetValue(coord(0, r, 1), cell.NewNumber(row.score)); err != nil {
			t.Fatal(err)
		}
		if err := wb.SetValue(coord(0, r, 2), cell.NewString(wb.Intern(row.region))); err != nil {
			t.Fatal(err)
		}
	}
	if err := wb.SetTable(engine.Table{
		Name: "Sales", Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 2, HeaderRows: 1,
		Columns: []string{"Name", "Score", "Region"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetFilterView(engine.FilterView{
		Name: "EastHigh", Sheet: 0,
		R1: 0, C1: 0, R2: 4, C2: 2, HasHeader: true, MatchCase: true,
		Conditions: []engine.FilterCondition{
			{Column: 2, Operator: engine.FilterEqual, Value: "East"},
			{Column: 1, Operator: engine.FilterBetween, Value: "10", Value2: "30"},
			{Column: 0, Operator: engine.FilterContains, Value: "Ali", CaseSensitive: true},
			{Column: 1, Operator: engine.FilterCustom, Formula: "=B2>=20"},
		},
		SortKeys: []engine.SortKey{{Col: 1, Descending: true}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetFilterView(engine.FilterView{
		Name: "TableEast", Sheet: 0, Table: "Sales",
		Conditions: []engine.FilterCondition{{Column: 2, Operator: engine.FilterEqual, Value: "East"}},
	}); err != nil {
		t.Fatal(err)
	}

	sparkRange := &formula.RangeRect{Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 0}
	if err := wb.SetRenderHint(coord(0, 0, 4), engine.RenderHint{
		Kind:  "sparkline",
		Args:  []string{"charttype=bar", `line="red"`, "a<&>"},
		Range: sparkRange,
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetRenderHint(coord(0, 1, 4), engine.RenderHint{
		Kind: "image",
		Args: []string{"https://example.com/pic.png", "Alt <&> text", "4", "120", "80"},
	}); err != nil {
		t.Fatal(err)
	}

	opts := engine.DefaultSheetProtectionOptions()
	opts.Objects = true
	opts.FormatCells = false
	opts.Sort = false
	sec := "O:model-sec="
	hash := engine.LegacyPasswordHash("secret")
	if _, err := wb.SetProtectedRange(engine.ProtectedRange{
		Sheet: 0, R1: 0, C1: 0, R2: 3, C2: 2,
		Name:               "Inputs",
		Description:        "Editable inputs with line\nbreak & <xml>",
		Owner:              "owner",
		Editors:            []string{"editor", "auditor"},
		Unprotected:        []engine.CellRange{{R1: 1, C1: 1, R2: 1, C2: 1}},
		PermissionOptions:  &opts,
		PasswordHash:       hash,
		SecurityDescriptor: sec,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.SetProtectedRange(engine.ProtectedRange{
		Sheet: 0, R1: 4, C1: 0, R2: 4, C2: 0,
		Name: "Warn", WarningOnly: true,
	}); err != nil {
		t.Fatal(err)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	parts := unzipAll(t, data)
	modelXML := string(parts[sheetsModelsPart])
	for _, want := range []string{
		`<sheetsModels xmlns="` + sheetsModelsNS + `">`,
		`<filterView sheet="0" name="EastHigh"`,
		`<condition column="1" operator="between" caseSensitive="0"><value>10</value><value2>30</value2></condition>`,
		`<condition column="1" operator="custom" caseSensitive="0"><formula>=B2`,
		`<filterView sheet="0" name="TableEast"`,
		`<renderHint sheet="0" row="0" col="4" kind="sparkline">`,
		`<arg>a&lt;&amp;&gt;</arg>`,
		`<range sheet="0" r1="0" c1="0" r2="2" c2="0"/>`,
		`<protectedRange sheet="0" r1="0" c1="0" r2="3" c2="2" name="Inputs" warningOnly="0">`,
		`<description>Editable inputs with line`,
		`<owner>owner</owner>`,
		`<editor>editor</editor>`,
		`<unprotected r1="1" c1="1" r2="1" c2="1"/>`,
		`<permissionOptions objects="1"`,
	} {
		if !strings.Contains(modelXML, want) {
			t.Errorf("sheetsModels.xml missing %q:\n%s", want, modelXML)
		}
	}
	ct := string(parts["[Content_Types].xml"])
	if !strings.Contains(ct, `PartName="/xl/sheetsModels.xml"`) || !strings.Contains(ct, sheetsModelsContentType) {
		t.Fatalf("content types missing sheetsModels override:\n%s", ct)
	}
	rels := string(parts["xl/_rels/workbook.xml.rels"])
	if !strings.Contains(rels, `/sheetsModels" Target="sheetsModels.xml"`) {
		t.Fatalf("workbook rels missing sheetsModels relationship:\n%s", rels)
	}

	reloaded, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	views := reloaded.FilterViews()
	if len(views) != 2 {
		t.Fatalf("reloaded filter views = %+v", views)
	}
	byName := make(map[string]engine.FilterView, len(views))
	for _, v := range views {
		byName[v.Name] = v
	}
	east := byName["EastHigh"]
	if east.Sheet != 0 || east.R1 != 0 || east.C1 != 0 || east.R2 != 4 || east.C2 != 2 ||
		!east.HasHeader || !east.MatchCase || east.Table != "" || len(east.Conditions) != 4 ||
		len(east.SortKeys) != 1 || east.SortKeys[0] != (engine.SortKey{Col: 1, Descending: true}) {
		t.Fatalf("reloaded EastHigh filter view = %+v", east)
	}
	if east.Conditions[1].Operator != engine.FilterBetween || east.Conditions[1].Value != "10" ||
		east.Conditions[1].Value2 != "30" ||
		east.Conditions[2].Operator != engine.FilterContains || !east.Conditions[2].CaseSensitive ||
		east.Conditions[3].Operator != engine.FilterCustom || east.Conditions[3].Formula != "=B2>=20" {
		t.Fatalf("reloaded EastHigh conditions = %+v", east.Conditions)
	}
	res, err := reloaded.EvaluateFilterView(east.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Rows, []uint32{3, 1}) {
		t.Fatalf("reloaded EastHigh rows = %+v", res)
	}
	tableFV := byName["TableEast"]
	if tableFV.Table != "Sales" || len(tableFV.Conditions) != 1 ||
		tableFV.Conditions[0].Column != 2 || tableFV.Conditions[0].Value != "East" {
		t.Fatalf("reloaded TableEast filter view = %+v", tableFV)
	}
	res, err = reloaded.EvaluateFilterView(tableFV.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Rows, []uint32{1, 3}) {
		t.Fatalf("reloaded TableEast rows = %+v", res)
	}

	hints := reloaded.RenderHints()
	if len(hints) != 2 {
		t.Fatalf("reloaded render hints = %+v", hints)
	}
	h1, ok := reloaded.RenderHintAt(coord(0, 0, 4))
	if !ok || h1.Kind != "sparkline" ||
		!reflect.DeepEqual(h1.Args, []string{"charttype=bar", `line="red"`, "a<&>"}) ||
		h1.Range == nil || *h1.Range != *sparkRange {
		t.Fatalf("reloaded sparkline hint = %+v ok=%v", h1, ok)
	}
	h2, ok := reloaded.RenderHintAt(coord(0, 1, 4))
	if !ok || h2.Kind != "image" ||
		!reflect.DeepEqual(h2.Args, []string{"https://example.com/pic.png", "Alt <&> text", "4", "120", "80"}) ||
		h2.Range != nil {
		t.Fatalf("reloaded image hint = %+v ok=%v", h2, ok)
	}
	if snap := reloaded.PublishSnapshot(); len(snap.RenderHints) != 2 {
		t.Fatalf("reloaded snapshot render hints = %+v", snap.RenderHints)
	}

	prs := reloaded.ProtectedRanges()
	if len(prs) != 2 {
		t.Fatalf("reloaded protected ranges = %+v", prs)
	}
	byPRName := make(map[string]engine.ProtectedRange, len(prs))
	for _, pr := range prs {
		byPRName[pr.Name] = pr
	}
	inputs := byPRName["Inputs"]
	if inputs.Sheet != 0 || inputs.R1 != 0 || inputs.C1 != 0 || inputs.R2 != 3 || inputs.C2 != 2 ||
		inputs.Description != "Editable inputs with line\nbreak & <xml>" ||
		inputs.Owner != "owner" || inputs.WarningOnly ||
		!reflect.DeepEqual(inputs.Editors, []string{"editor", "auditor"}) ||
		!reflect.DeepEqual(inputs.Unprotected, []engine.CellRange{{R1: 1, C1: 1, R2: 1, C2: 1}}) ||
		inputs.PermissionOptions == nil || *inputs.PermissionOptions != opts ||
		!inputs.PasswordHash.Verify("secret") || inputs.SecurityDescriptor != sec {
		t.Fatalf("reloaded Inputs protected range = %+v", inputs)
	}
	warn := byPRName["Warn"]
	if !warn.WarningOnly || warn.Owner != "" || len(warn.Editors) != 0 ||
		warn.PermissionOptions != nil {
		t.Fatalf("reloaded Warn protected range = %+v", warn)
	}
	reloaded.SetActor("other")
	if reloaded.CanEdit(coord(0, 0, 0)) {
		t.Fatal("reloaded protected range allowed unauthorized edit")
	}
	if !reloaded.CanEdit(coord(0, 1, 1)) {
		t.Fatal("reloaded unprotected subrange blocked edit")
	}
	reloaded.SetActor("editor")
	if !reloaded.CanEdit(coord(0, 0, 0)) {
		t.Fatal("reloaded editor blocked by protected range")
	}

	extras := reloaded.PackageExtras()
	if _, ok := extras.Parts[sheetsModelsPart]; ok {
		t.Fatalf("sheetsModels part remained in extras: %+v", extras.Parts[sheetsModelsPart])
	}
	for _, r := range extras.WorkbookRels {
		if strings.HasSuffix(r.Type, "/sheetsModels") {
			t.Fatalf("sheetsModels relationship remained in extras: %+v", r)
		}
	}
	for _, o := range extras.ContentTypeOverrides {
		if strings.EqualFold(strings.TrimSpace(o.PartName), "/xl/sheetsModels.xml") {
			t.Fatalf("sheetsModels content type remained in extras: %+v", o)
		}
	}

	data2, err := Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	parts2 := unzipAll(t, data2)
	if got := string(parts2[sheetsModelsPart]); got != modelXML {
		t.Fatalf("sheetsModels.xml not idempotent:\nfirst=%s\nsecond=%s", modelXML, got)
	}
	if got := strings.Count(string(parts2["xl/_rels/workbook.xml.rels"]), "/sheetsModels"); got != 1 {
		t.Fatalf("sheetsModels relationship count = %d:\n%s", got, parts2["xl/_rels/workbook.xml.rels"])
	}

	// A workbook with only standard protected-range fields does not need the custom part.
	plain := engine.New()
	if err := plain.SetValue(coord(0, 0, 0), cell.NewNumber(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := plain.SetProtectedRange(engine.ProtectedRange{
		Sheet: 0, R1: 0, C1: 0, R2: 0, C2: 0, Name: "Plain",
	}); err != nil {
		t.Fatal(err)
	}
	plainData, err := Marshal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := unzipAll(t, plainData)[sheetsModelsPart]; ok {
		t.Fatal("unexpected sheetsModels part for metadata-free workbook")
	}
}
