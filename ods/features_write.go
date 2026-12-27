package ods

import (
	"encoding/base64"
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

type dvWriteRule struct {
	sheet  uint16
	r1, c1 uint32
	r2, c2 uint32
	name   string
}

type writeContext struct {
	snap       *engine.Snapshot
	sb         *styleBuilder
	sheetNames []string
	comments   map[cell.Coord]engine.Comment
	extras     map[cell.Coord][]string
	dvRules    []dvWriteRule
	dvDefsXML  string
}

func newWriteContext(snap *engine.Snapshot, sb *styleBuilder) *writeContext {
	ctx := &writeContext{snap: snap, sb: sb}
	for _, sh := range snap.Sheets {
		ctx.sheetNames = append(ctx.sheetNames, sh.Name)
	}
	if len(snap.Comments) > 0 {
		ctx.comments = make(map[cell.Coord]engine.Comment, len(snap.Comments))
		for _, c := range snap.Comments {
			ctx.comments[cell.MakeCoord(c.Sheet, c.Row, c.Col)] = c
		}
	}
	if raw := snap.Extras.ODS; len(raw.CellElements) > 0 {
		ctx.extras = raw.CellElements
	}
	ctx.dvDefsXML = ctx.buildValidationDefs()
	return ctx
}

func (ctx *writeContext) sheetName(id uint16) string {
	if int(id) < len(ctx.sheetNames) && ctx.sheetNames[id] != "" {
		return ctx.sheetNames[id]
	}
	return "Sheet1"
}

func boolStr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func (ctx *writeContext) buildValidationDefs() string {
	if len(ctx.snap.DataValidations) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<table:content-validations>`)
	n := 0
	for _, dv := range ctx.snap.DataValidations {
		if dv.R1 > dv.R2 || dv.C1 > dv.C2 || dv.R2 >= cell.MaxRows || dv.C2 >= cell.MaxCols {
			continue
		}
		cond, err := odsValidationConditionString(dv)
		if err != nil || cond == "" {
			continue
		}
		n++
		name := fmt.Sprintf("val%d", n)
		ctx.dvRules = append(ctx.dvRules, dvWriteRule{
			sheet: dv.Sheet, r1: dv.R1, c1: dv.C1, r2: dv.R2, c2: dv.C2, name: name,
		})
		b.WriteString(`<table:content-validation table:name="` + name + `" table:condition="` + escXML(cond) +
			`" table:allow-empty-cell="` + boolStr(dv.AllowBlank) + `"`)
		if dv.Type == engine.DataValidationList {
			b.WriteString(` table:display-list="unsorted"`)
		}
		b.WriteString(` table:base-cell-address="` +
			escXML(odsSheetCellAddress(ctx.sheetName(dv.Sheet), dv.R1, dv.C1)) + `">`)
		if dv.ShowInputMessage || dv.PromptTitle != "" || dv.PromptMessage != "" {
			b.WriteString(`<table:help-message table:title="` + escXML(dv.PromptTitle) +
				`" table:display="` + boolStr(dv.ShowInputMessage) + `">` +
				writeODFStringContent(dv.PromptMessage) + `</table:help-message>`)
		}
		if dv.ShowErrorMessage || dv.ErrorTitle != "" || dv.ErrorMessage != "" ||
			(dv.ErrorStyle != "" && dv.ErrorStyle != engine.ValidationErrorStop) {
			msgType := "stop"
			switch dv.ErrorStyle {
			case engine.ValidationErrorWarning:
				msgType = "warning"
			case engine.ValidationErrorInfo:
				msgType = "information"
			}
			b.WriteString(`<table:error-message table:message-type="` + msgType + `" table:title="` +
				escXML(dv.ErrorTitle) + `" table:display="` + boolStr(dv.ShowErrorMessage) + `">` +
				writeODFStringContent(dv.ErrorMessage) + `</table:error-message>`)
		}
		b.WriteString(`</table:content-validation>`)
	}
	if n == 0 {
		return ""
	}
	b.WriteString(`</table:content-validations>`)
	return b.String()
}

func (ctx *writeContext) validationNameAt(sheet uint16, r, c uint32) string {
	for _, rule := range ctx.dvRules {
		if rule.sheet == sheet && r >= rule.r1 && r <= rule.r2 && c >= rule.c1 && c <= rule.c2 {
			return rule.name
		}
	}
	return ""
}

func normalizeCFColorForODS(c string) string {
	return odsColor(c)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func (ctx *writeContext) conditionalFormatsXML(sheet uint16) string {
	var items []engine.ConditionalFormat
	for _, cf := range ctx.snap.ConditionalFormats {
		if cf.Sheet == sheet {
			items = append(items, cf)
		}
	}
	if len(items) == 0 {
		return ""
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Priority < items[j].Priority })
	sheetName := ctx.sheetName(sheet)
	var b strings.Builder
	for _, cf := range items {
		snippet := ctx.conditionalFormatSnippet(cf, sheetName)
		if snippet != "" {
			b.WriteString(snippet)
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return `<calcext:conditional-formats>` + b.String() + `</calcext:conditional-formats>`
}

func (ctx *writeContext) conditionalFormatSnippet(cf engine.ConditionalFormat, sheetName string) string {
	target := odsSheetCellAddress(sheetName, cf.R1, cf.C1) + ":" + odsSheetCellAddress(sheetName, cf.R2, cf.C2)
	head := `<calcext:conditional-format calcext:target-range-address="` + escXML(target) + `">`
	switch cf.Type {
	case engine.ConditionalColorScale:
		if cf.ColorScale == nil {
			return ""
		}
		rule := cf.ColorScale
		var entries []string
		addEntry := func(typ, val, color string) {
			typ = strings.TrimSpace(typ)
			if typ == "" && strings.TrimSpace(color) == "" {
				return
			}
			if typ == "" {
				typ = "min"
			}
			entries = append(entries, `<calcext:color-scale-entry calcext:value="`+escXML(val)+
				`" calcext:type="`+escXML(calcextBoundTypeToODS(typ))+`" calcext:color="`+
				escXML(normalizeCFColorForODS(color))+`"/>`)
		}
		minType := rule.MinType
		if minType == "" {
			minType = "min"
		}
		maxType := rule.MaxType
		if maxType == "" {
			maxType = "max"
		}
		addEntry(minType, rule.MinValue, firstNonEmpty(rule.MinColor, "#F8696B"))
		if strings.TrimSpace(rule.MidColor) != "" {
			midType := rule.MidType
			if midType == "" {
				midType = "percentile"
			}
			addEntry(midType, rule.MidValue, rule.MidColor)
		}
		addEntry(maxType, rule.MaxValue, firstNonEmpty(rule.MaxColor, "#63BE7B"))
		return head + `<calcext:color-scale>` + strings.Join(entries, "") + `</calcext:color-scale></calcext:conditional-format>`
	case engine.ConditionalFormatDataBar:
		if cf.DataBar == nil {
			return ""
		}
		rule := cf.DataBar
		color := normalizeCFColorForODS(firstNonEmpty(rule.Color, "#638EC6"))
		minType := rule.MinType
		if minType == "" {
			minType = "min"
		}
		maxType := rule.MaxType
		if maxType == "" {
			maxType = "max"
		}
		var b strings.Builder
		b.WriteString(head)
		b.WriteString(`<calcext:data-bar calcext:show-value="` + boolStr(rule.ShowValue) +
			`" calcext:positive-color="` + escXML(color) + `" calcext:negative-color="#FF0000" calcext:min-length="10" calcext:max-length="90" calcext:axis-position="none" calcext:axis-color="#000000">`)
		b.WriteString(`<calcext:formatting-entry calcext:value="` + escXML(rule.MinValue) +
			`" calcext:type="` + escXML(calcextBoundTypeToODS(minType)) + `"/>`)
		b.WriteString(`<calcext:formatting-entry calcext:value="` + escXML(rule.MaxValue) +
			`" calcext:type="` + escXML(calcextBoundTypeToODS(maxType)) + `"/>`)
		b.WriteString(`</calcext:data-bar></calcext:conditional-format>`)
		return b.String()
	case engine.ConditionalIconSet:
		if cf.IconSet == nil {
			return ""
		}
		rule := cf.IconSet
		iconSet := strings.TrimSpace(rule.IconSet)
		if iconSet == "" {
			iconSet = "3TrafficLights1"
		}
		var b strings.Builder
		b.WriteString(head)
		b.WriteString(`<calcext:icon-set calcext:icon-set-type="` + escXML(iconSet) + `"`)
		if rule.Reverse {
			b.WriteString(` calcext:reverse="true"`)
		}
		if rule.Percent {
			b.WriteString(` calcext:percent="true"`)
		}
		b.WriteString(`>`)
		for i, th := range rule.Thresholds {
			b.WriteString(`<calcext:formatting-entry`)
			if i == 0 && !rule.ShowValue {
				b.WriteString(` calcext:show-value="false"`)
			}
			b.WriteString(` calcext:value="` + escXML(th.Value) + `" calcext:type="` +
				escXML(calcextBoundTypeToODS(th.Type)) + `"/>`)
		}
		b.WriteString(`</calcext:icon-set></calcext:conditional-format>`)
		return b.String()
	case engine.ConditionalTimePeriod:
		date := calcextDateIsName(cf.TimePeriod)
		if date == "" {
			return ""
		}
		styleName := ctx.sb.cfStyle(cf.Style)
		var b strings.Builder
		b.WriteString(head)
		b.WriteString(`<calcext:date-is`)
		if styleName != "" {
			b.WriteString(` calcext:style="` + escXML(styleName) + `"`)
		}
		b.WriteString(` calcext:date="` + date + `"/></calcext:conditional-format>`)
		return b.String()
	}
	value, ok := calcextConditionValue(cf)
	if !ok {
		return ""
	}
	styleName := ctx.sb.cfStyle(cf.Style)
	var b strings.Builder
	b.WriteString(head)
	b.WriteString(`<calcext:condition calcext:value="` + escXML(value) + `"`)
	if styleName != "" {
		b.WriteString(` calcext:apply-style-name="` + escXML(styleName) + `"`)
	}
	b.WriteString(` calcext:base-cell-address="` +
		escXML(odsSheetCellAddress(sheetName, cf.R1, cf.C1)) + `"/></calcext:conditional-format>`)
	return b.String()
}

func (ctx *writeContext) namesXML(names []engine.DefinedName) string {
	var inner strings.Builder
	for _, n := range names {
		if el := writeNamedExpressionElement(n, ctx.sheetNames); el != "" {
			inner.WriteString(el)
		}
	}
	if inner.Len() == 0 {
		return ""
	}
	return `<table:named-expressions>` + inner.String() + `</table:named-expressions>`
}

func (ctx *writeContext) localNamesXML(sheet uint16) string {
	var items []engine.DefinedName
	for _, n := range ctx.snap.Names {
		if n.Sheet == int(sheet) {
			items = append(items, n)
		}
	}
	return ctx.namesXML(items)
}

func (ctx *writeContext) workbookNamesXML() string {
	var items []engine.DefinedName
	for _, n := range ctx.snap.Names {
		if n.Sheet < 0 {
			items = append(items, n)
		}
	}
	return ctx.namesXML(items)
}

// --- cell-level rich text, comments, and protection ---

func writeRichTextCell(runs []engine.RichTextRun, sb *styleBuilder) string {
	type seg struct {
		text string
		run  engine.RichTextRun
	}
	var paras [][]seg
	var cur []seg
	flushPara := func() {
		paras = append(paras, cur)
		cur = nil
	}
	for _, run := range runs {
		parts := strings.Split(run.Text, "\n")
		for i, part := range parts {
			if i > 0 {
				flushPara()
			}
			if part != "" {
				cur = append(cur, seg{text: part, run: run})
			}
		}
	}
	flushPara()
	var b strings.Builder
	for _, segs := range paras {
		if len(segs) == 0 {
			b.WriteString(`<text:p/>`)
			continue
		}
		b.WriteString(`<text:p>`)
		for _, sg := range segs {
			if styleName := sb.textStyle(sg.run); styleName != "" {
				b.WriteString(`<text:span text:style-name="` + styleName + `">`)
				writeODFTextRun(&b, sg.text)
				b.WriteString(`</text:span>`)
			} else {
				writeODFTextRun(&b, sg.text)
			}
		}
		b.WriteString(`</text:p>`)
	}
	if b.Len() == 0 {
		return `<text:p/>`
	}
	return b.String()
}

func writeAnnotationXML(c engine.Comment) string {
	var b strings.Builder
	b.WriteString(`<office:annotation>`)
	if strings.TrimSpace(c.Author) != "" {
		b.WriteString(`<dc:creator>` + escXML(c.Author) + `</dc:creator>`)
	}
	b.WriteString(writeODFStringContent(c.Text))
	b.WriteString(`</office:annotation>`)
	return b.String()
}

// writeGceWorkbookProtection renders the foreign-namespace extension element
// that preserves workbook structure/window/revision protection metadata, which
// ODF cannot represent natively. Other ODF consumers ignore the element.
func writeGceWorkbookProtection(snap *engine.Snapshot) string {
	if snap == nil {
		return ""
	}
	h := snap.StructureHash
	if !snap.StructureProtected && !snap.LockWindows && !snap.LockRevision && h.IsZero() {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<gce:workbook-protection gce:version="1"`)
	b.WriteString(` gce:structure="` + boolStr(snap.StructureProtected) + `"`)
	b.WriteString(` gce:windows="` + boolStr(snap.LockWindows) + `"`)
	b.WriteString(` gce:revision="` + boolStr(snap.LockRevision) + `"`)
	if h.Password != "" {
		b.WriteString(` gce:password="` + escXML(h.Password) + `"`)
	}
	if h.AlgorithmName != "" {
		b.WriteString(` gce:hash-algorithm="` + escXML(h.AlgorithmName) + `"`)
	}
	if h.HashValue != "" {
		b.WriteString(` gce:hash-value="` + escXML(h.HashValue) + `"`)
	}
	if h.SaltValue != "" {
		b.WriteString(` gce:salt-value="` + escXML(h.SaltValue) + `"`)
	}
	if h.SpinCount != 0 {
		b.WriteString(` gce:spin-count="` + fmt.Sprintf("%d", h.SpinCount) + `"`)
	}
	b.WriteString(`/>`)
	return b.String()
}

func odsProtectionKeyAttrs(hash engine.PasswordHash, rawKey engine.ODSProtectionKey, hasRaw bool) string {
	var b strings.Builder
	if hash.IsZero() {
		if hasRaw && strings.TrimSpace(rawKey.Key) != "" {
			b.WriteString(` table:protection-key="` + escXML(rawKey.Key) + `"`)
			if rawKey.Digest != "" {
				b.WriteString(` table:protection-key-digest-algorithm="` + escXML(rawKey.Digest) + `"`)
			}
			if rawKey.DigestAlt != "" {
				b.WriteString(` loext:protection-key-digest-algorithm-2="` + escXML(rawKey.DigestAlt) + `"`)
			}
		}
		return b.String()
	}
	key := ""
	digest := ""
	if strings.TrimSpace(hash.Password) != "" {
		key = base64.StdEncoding.EncodeToString([]byte(hash.Password))
		digest = "http://docs.oasis-open.org/office/ns/table/legacy-hash-excel"
	} else if strings.TrimSpace(hash.HashValue) != "" {
		key = hash.HashValue
		digest = odsDigestURIForAlgorithm(hash.AlgorithmName)
	}
	if key == "" {
		return ""
	}
	b.WriteString(` table:protection-key="` + escXML(key) + `"`)
	if digest != "" {
		b.WriteString(` table:protection-key-digest-algorithm="` + escXML(digest) + `"`)
	}
	return b.String()
}

func odsDigestURIForAlgorithm(name string) string {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "SHA-1", "SHA1":
		return "http://www.w3.org/2000/09/xmldsig#sha1"
	case "SHA-256", "SHA256":
		return "http://www.w3.org/2001/04/xmlenc#sha256"
	case "SHA-384", "SHA384":
		return "http://www.w3.org/2001/04/xmldsig-more#sha384"
	case "SHA-512", "SHA512":
		return "http://www.w3.org/2001/04/xmlenc#sha512"
	}
	return "http://www.w3.org/2001/04/xmlenc#sha256"
}
