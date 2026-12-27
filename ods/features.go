package ods

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

// --- cell children: text, rich runs, comments, raw drawings ---

type odsCellContent struct {
	text    string
	runs    []engine.RichTextRun
	hasRuns bool
	comment *engine.Comment
	extras  []string
}

func readCellChildren(d *xml.Decoder, reg *styleRegistry, rc *rawXMLCollector) (odsCellContent, error) {
	var out odsCellContent
	var paras []string
	var allRuns []engine.RichTextRun
	runFormatted := false
	depth := 1
	for depth > 0 {
		tok, err := d.Token()
		if err != nil {
			return out, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case t.Name.Local == "annotation" && (t.Name.Space == nsOffice || t.Name.Space == ""):
				comment, err := readAnnotation(d, reg)
				if err != nil {
					return out, err
				}
				if out.comment == nil && comment != nil {
					out.comment = comment
				}
			case t.Name.Local == "p" && (t.Name.Space == nsText || t.Name.Space == ""):
				text, runs, formatted, err := readParagraphRuns(d, reg)
				if err != nil {
					return out, err
				}
				if len(paras) > 0 {
					allRuns = append(allRuns, engine.RichTextRun{Text: "\n"})
				}
				paras = append(paras, text)
				allRuns = append(allRuns, runs...)
				if formatted {
					runFormatted = true
				}
			case t.Name.Space == nsDraw:
				if rc == nil {
					if err := d.Skip(); err != nil {
						return out, err
					}
				} else {
					rawXML, err := rc.capture(d, t)
					if err != nil {
						return out, err
					}
					out.extras = append(out.extras, rawXML)
				}
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	out.text = strings.Join(paras, "\n")
	if runFormatted {
		out.hasRuns = true
		out.runs = mergeAdjacentRuns(allRuns)
	}
	return out, nil
}

func mergeAdjacentRuns(runs []engine.RichTextRun) []engine.RichTextRun {
	if len(runs) == 0 {
		return nil
	}
	out := make([]engine.RichTextRun, 0, len(runs))
	for _, run := range runs {
		if run.Text == "" {
			continue
		}
		if n := len(out); n > 0 {
			prev := out[n-1]
			prev.Text = ""
			cur := run
			cur.Text = ""
			if prev == cur {
				out[n-1].Text += run.Text
				continue
			}
		}
		out = append(out, run)
	}
	return out
}

func runsPlainText(runs []engine.RichTextRun) string {
	var b strings.Builder
	for _, r := range runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

func runHasFormatting(r engine.RichTextRun) bool {
	return r.Bold || r.Italic || r.Underline || r.Strike ||
		strings.TrimSpace(r.FontName) != "" || r.FontSize != 0 || strings.TrimSpace(r.Color) != ""
}

// readParagraphRuns consumes the children of a text:p element (the start tag
// has already been read) and returns its plain text plus span-derived runs.
func readParagraphRuns(d *xml.Decoder, reg *styleRegistry) (string, []engine.RichTextRun, bool, error) {
	var text strings.Builder
	var runs []engine.RichTextRun
	stack := []engine.RichTextRun{{}}
	formatted := false
	appendText := func(s string) {
		if s == "" {
			return
		}
		text.WriteString(s)
		tmpl := stack[len(stack)-1]
		tmpl.Text = s
		if runHasFormatting(tmpl) {
			formatted = true
		}
		if n := len(runs); n > 0 {
			prev := runs[n-1]
			prev.Text = ""
			cur := tmpl
			cur.Text = ""
			if prev == cur {
				runs[n-1].Text += s
				return
			}
		}
		runs = append(runs, tmpl)
	}
	depth := 1
	for depth > 0 {
		tok, err := d.Token()
		if err != nil {
			return "", nil, false, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "span":
				tmpl := stack[len(stack)-1]
				if reg != nil {
					styleName := attrMap(t.Attr)["style-name"]
					rs := reg.resolveTextStyle(styleName)
					tmpl.Bold = rs.Bold
					tmpl.Italic = rs.Italic
					tmpl.Underline = rs.Underline
					tmpl.Strike = rs.Strike
					tmpl.FontName = rs.FontName
					tmpl.FontSize = rs.FontSize
					tmpl.Color = rs.Color
				}
				stack = append(stack, tmpl)
				depth++
			case "s":
				n := atoiDefault(attrMap(t.Attr)["c"], 1)
				if n < 1 {
					n = 1
				}
				appendText(strings.Repeat(" ", n))
				depth++
			case "tab":
				appendText("\t")
				depth++
			case "line-break":
				appendText("\n")
				depth++
			default:
				depth++
			}
		case xml.EndElement:
			if t.Name.Local == "span" && len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			depth--
		case xml.CharData:
			appendText(string(t))
		}
	}
	if len(runs) == 0 && text.Len() > 0 {
		runs = append(runs, engine.RichTextRun{Text: text.String()})
	}
	return text.String(), runs, formatted, nil
}

func readAnnotation(d *xml.Decoder, reg *styleRegistry) (*engine.Comment, error) {
	var author string
	var paras []string
	depth := 1
	for depth > 0 {
		tok, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				text, _, _, err := readParagraphRuns(d, reg)
				if err != nil {
					return nil, err
				}
				paras = append(paras, text)
			case "creator", "author":
				var s string
				if err := d.DecodeElement(&s, &t); err != nil {
					return nil, err
				}
				author = strings.TrimSpace(s)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			// ignore stray text directly inside the annotation
		}
	}
	text := strings.Join(paras, "\n")
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	return &engine.Comment{Author: author, Text: text}, nil
}

// --- protection ---

type odsSheetProtection struct {
	sheet     uint16
	protected bool
	options   *engine.SheetProtectionOptions
	key       *engine.ODSProtectionKey
}

// odsWorkbookProtection carries workbook-level structure/window/revision
// protection through the gce:workbook-protection extension element. ODF has no
// standard equivalent for workbook structure protection.
type odsWorkbookProtection struct {
	structure bool
	windows   bool
	revision  bool
	hash      engine.PasswordHash
}

func parseGceWorkbookProtection(attrs map[string]string) *odsWorkbookProtection {
	wp := &odsWorkbookProtection{
		structure: truthy(attrs["structure"]),
		windows:   truthy(attrs["windows"]),
		revision:  truthy(attrs["revision"]),
		hash: engine.PasswordHash{
			Password:      strings.TrimSpace(attrs["password"]),
			AlgorithmName: strings.TrimSpace(attrs["hash-algorithm"]),
			HashValue:     strings.TrimSpace(attrs["hash-value"]),
			SaltValue:     strings.TrimSpace(attrs["salt-value"]),
			SpinCount:     uint32(atoiDefault(attrs["spin-count"], 0)),
		},
	}
	return wp
}

func parseLoextTableProtection(attrs map[string]string) *engine.SheetProtectionOptions {
	// loext:table-protection attributes describe allowed operations. Absent
	// attributes are prohibited (matching LibreOffice's export behavior).
	opts := engine.SheetProtectionOptions{
		Objects:             true,
		Scenarios:           true,
		FormatCells:         true,
		FormatColumns:       true,
		FormatRows:          true,
		InsertColumns:       true,
		InsertRows:          true,
		InsertHyperlinks:    true,
		DeleteColumns:       true,
		DeleteRows:          true,
		SelectLockedCells:   true,
		SelectUnlockedCells: true,
		Sort:                true,
		AutoFilter:          true,
		PivotTables:         true,
	}
	set := func(attr string, dst *bool) {
		if v, ok := attrs[attr]; ok {
			*dst = !truthy(v)
		}
	}
	set("objects", &opts.Objects)
	set("scenarios", &opts.Scenarios)
	set("format-cells", &opts.FormatCells)
	set("format-columns", &opts.FormatColumns)
	set("format-rows", &opts.FormatRows)
	set("insert-columns", &opts.InsertColumns)
	set("insert-rows", &opts.InsertRows)
	set("insert-hyperlinks", &opts.InsertHyperlinks)
	set("delete-columns", &opts.DeleteColumns)
	set("delete-rows", &opts.DeleteRows)
	set("select-protected-cells", &opts.SelectLockedCells)
	set("select-unprotected-cells", &opts.SelectUnlockedCells)
	set("sort", &opts.Sort)
	set("auto-filter", &opts.AutoFilter)
	set("pivot-tables", &opts.PivotTables)
	return &opts
}

func loextProtectionAttrs(opts *engine.SheetProtectionOptions) string {
	if opts == nil {
		return ""
	}
	var attrs []string
	add := func(name string, prohibited bool) {
		if !prohibited {
			attrs = append(attrs, `loext:`+name+`="true"`)
		}
	}
	add("objects", opts.Objects)
	add("scenarios", opts.Scenarios)
	add("format-cells", opts.FormatCells)
	add("format-columns", opts.FormatColumns)
	add("format-rows", opts.FormatRows)
	add("insert-columns", opts.InsertColumns)
	add("insert-rows", opts.InsertRows)
	add("insert-hyperlinks", opts.InsertHyperlinks)
	add("delete-columns", opts.DeleteColumns)
	add("delete-rows", opts.DeleteRows)
	add("select-protected-cells", opts.SelectLockedCells)
	add("select-unprotected-cells", opts.SelectUnlockedCells)
	add("sort", opts.Sort)
	add("auto-filter", opts.AutoFilter)
	add("pivot-tables", opts.PivotTables)
	return strings.Join(attrs, " ")
}

// --- content validations ---

type odsValidationTemplate struct {
	dv engine.DataValidation
}

func parseContentValidations(node *xmlNode) map[string]*odsValidationTemplate {
	out := make(map[string]*odsValidationTemplate)
	for _, ch := range node.Children {
		if ch.Name.Local != "content-validation" {
			continue
		}
		attrs := attrMap(ch.Attrs)
		name := strings.TrimSpace(attrs["name"])
		if name == "" {
			continue
		}
		dv, err := parseODSValidationCondition(attrs["condition"])
		if err != nil {
			continue
		}
		dv.AllowBlank = truthy(attrs["allow-empty-cell"])
		for _, sub := range ch.Children {
			subAttrs := attrMap(sub.Attrs)
			title := strings.TrimSpace(subAttrs["title"])
			display := true
			if v, ok := subAttrs["display"]; ok {
				display = truthy(v)
			}
			msg := xmlNodeParagraphText(sub)
			switch sub.Name.Local {
			case "help-message":
				dv.PromptTitle = title
				dv.PromptMessage = msg
				dv.ShowInputMessage = display
			case "error-message":
				dv.ErrorTitle = title
				dv.ErrorMessage = msg
				dv.ShowErrorMessage = display
				switch strings.ToLower(strings.TrimSpace(subAttrs["message-type"])) {
				case "warning":
					dv.ErrorStyle = engine.ValidationErrorWarning
				case "information", "info":
					dv.ErrorStyle = engine.ValidationErrorInfo
				default:
					dv.ErrorStyle = engine.ValidationErrorStop
				}
			}
		}
		out[name] = &odsValidationTemplate{dv: dv}
	}
	return out
}

func xmlNodeParagraphText(node *xmlNode) string {
	var paras []string
	for _, ch := range node.Children {
		if ch.Name.Local == "p" {
			paras = append(paras, xmlNodeText(ch))
		}
	}
	if len(paras) == 0 {
		return strings.TrimSpace(xmlNodeText(node))
	}
	return strings.Join(paras, "\n")
}

func xmlNodeText(node *xmlNode) string {
	var b strings.Builder
	var walk func(*xmlNode)
	walk = func(n *xmlNode) {
		if n == nil {
			return
		}
		b.WriteString(n.Text)
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(node)
	return b.String()
}

// parseODSValidationCondition translates an ODF table:condition expression
// into a DataValidation template.
func parseODSValidationCondition(cond string) (engine.DataValidation, error) {
	s := strings.TrimSpace(stripODSFormulaPrefix(cond))
	if s == "" {
		return engine.DataValidation{}, fmt.Errorf("ods: empty validation condition")
	}
	lower := strings.ToLower(s)
	switch {
	case strings.HasPrefix(lower, "cell-content-is-in-list("):
		inner := extractODSCallArg(s, "cell-content-is-in-list")
		if inner == "" {
			return engine.DataValidation{}, fmt.Errorf("ods: empty validation list")
		}
		f1, err := parseValidationListArg(inner)
		if err != nil {
			return engine.DataValidation{}, err
		}
		return engine.DataValidation{
			Type:     engine.DataValidationList,
			Formula1: f1,
		}, nil
	case strings.HasPrefix(lower, "is-true-formula("):
		inner := extractODSCallArg(s, "is-true-formula")
		formula, err := openFormulaToExcel("of:=" + strings.TrimSpace(inner))
		if err != nil {
			return engine.DataValidation{}, err
		}
		return engine.DataValidation{
			Type:     engine.DataValidationCustom,
			Formula1: "=" + formula,
		}, nil
	case strings.HasPrefix(lower, "cell-content-text-length()"):
		rest := strings.TrimSpace(s[len("cell-content-text-length()"):])
		if len(rest) >= 4 && strings.EqualFold(rest[:4], "and ") {
			rest = strings.TrimSpace(rest[4:])
		}
		op, f1, f2, err := parseODSComparison(rest)
		if err != nil {
			return engine.DataValidation{}, err
		}
		return engine.DataValidation{
			Type:     engine.DataValidationTextLength,
			Operator: op,
			Formula1: f1,
			Formula2: f2,
		}, nil
	}
	typePrefixes := []struct {
		prefix string
		typ    engine.DataValidationType
	}{
		{"cell-content-is-whole-number()", engine.DataValidationWhole},
		{"cell-content-is-decimal-number()", engine.DataValidationDecimal},
		{"cell-content-is-date()", engine.DataValidationDate},
		{"cell-content-is-time()", engine.DataValidationTime},
	}
	for _, tp := range typePrefixes {
		if !strings.HasPrefix(lower, tp.prefix) {
			continue
		}
		rest := strings.TrimSpace(s[len(tp.prefix):])
		restLower := strings.ToLower(rest)
		if strings.HasPrefix(restLower, "and ") {
			rest = strings.TrimSpace(rest[4:])
		}
		op, f1, f2, err := parseODSComparison(rest)
		if err != nil {
			return engine.DataValidation{}, err
		}
		return engine.DataValidation{
			Type:     tp.typ,
			Operator: op,
			Formula1: f1,
			Formula2: f2,
		}, nil
	}
	if strings.HasPrefix(lower, "cell-content()") || strings.HasPrefix(lower, "cell-content-is-between(") ||
		strings.HasPrefix(lower, "cell-content-is-not-between(") {
		op, f1, f2, err := parseODSComparison(s)
		if err != nil {
			return engine.DataValidation{}, err
		}
		return engine.DataValidation{Type: engine.DataValidationAny, Operator: op, Formula1: f1, Formula2: f2}, nil
	}
	return engine.DataValidation{}, fmt.Errorf("ods: unsupported validation condition %q", cond)
}

func stripODSFormulaPrefix(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, ':'); i > 0 {
		switch strings.ToLower(strings.TrimSpace(s[:i])) {
		case "of", "oooc", "msoxl", "ods":
			s = strings.TrimSpace(s[i+1:])
		}
	}
	return strings.TrimPrefix(s, "=")
}

func extractODSCallArg(s, call string) string {
	open := strings.IndexByte(s, '(')
	if open < 0 {
		return ""
	}
	depth := 0
	inQuote := false
	for i := open; i < len(s); i++ {
		c := s[i]
		if c == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			continue
		}
		switch c {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return strings.TrimSpace(s[open+1 : i])
			}
		}
	}
	return ""
}

func splitTopLevelArgs(s string) []string {
	var parts []string
	start := 0
	paren, bracket := 0, 0
	inQuote := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' {
			if inQuote && i+1 < len(s) && s[i+1] == '"' {
				i++
				continue
			}
			inQuote = !inQuote
			continue
		}
		if inQuote {
			continue
		}
		switch c {
		case '(':
			paren++
		case ')':
			if paren > 0 {
				paren--
			}
		case '[':
			bracket++
		case ']':
			if bracket > 0 {
				bracket--
			}
		case ',', ';':
			if paren == 0 && bracket == 0 {
				parts = append(parts, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	parts = append(parts, strings.TrimSpace(s[start:]))
	return parts
}

func parseValidationListArg(inner string) (string, error) {
	inner = strings.TrimSpace(inner)
	if strings.HasPrefix(inner, "[") {
		return convertODSExprToExcel(inner), nil
	}
	if strings.HasPrefix(inner, `"`) {
		items := splitTopLevelArgs(inner)
		vals := make([]string, 0, len(items))
		for _, item := range items {
			item = strings.TrimSpace(item)
			if len(item) >= 2 && item[0] == '"' && item[len(item)-1] == '"' {
				item = strings.ReplaceAll(item[1:len(item)-1], `""`, `"`)
			}
			vals = append(vals, item)
		}
		joined := strings.Join(vals, ",")
		return `"` + strings.ReplaceAll(joined, `"`, `""`) + `"`, nil
	}
	return convertODSExprToExcel(inner), nil
}

func parseODSComparison(expr string) (engine.DataValidationOperator, string, string, error) {
	expr = strings.TrimSpace(expr)
	lower := strings.ToLower(expr)
	for _, between := range []struct {
		prefix string
		op     engine.DataValidationOperator
	}{
		{"cell-content-is-between(", engine.DataValidationBetween},
		{"cell-content-is-not-between(", engine.DataValidationNotBetween},
	} {
		if strings.HasPrefix(lower, between.prefix) {
			inner := extractODSCallArg(expr, between.prefix)
			args := splitTopLevelArgs(inner)
			if len(args) != 2 {
				return "", "", "", fmt.Errorf("ods: invalid between condition %q", expr)
			}
			return between.op, convertODSExprToExcel(args[0]), convertODSExprToExcel(args[1]), nil
		}
	}
	rest := expr
	if strings.HasPrefix(lower, "cell-content()") {
		rest = strings.TrimSpace(expr[len("cell-content()"):])
	}
	op, rhs, ok := splitComparisonOperator(rest)
	if !ok {
		return "", "", "", fmt.Errorf("ods: unsupported comparison %q", expr)
	}
	return op, convertODSExprToExcel(rhs), "", nil
}

func splitComparisonOperator(s string) (engine.DataValidationOperator, string, bool) {
	s = strings.TrimSpace(s)
	for _, cand := range []struct {
		sym string
		op  engine.DataValidationOperator
	}{
		{"<=", engine.DataValidationLessThanOrEqual},
		{">=", engine.DataValidationGreaterThanOrEqual},
		{"<>", engine.DataValidationNotEqual},
		{"!=", engine.DataValidationNotEqual},
		{"=", engine.DataValidationEqual},
		{"<", engine.DataValidationLessThan},
		{">", engine.DataValidationGreaterThan},
	} {
		if strings.HasPrefix(s, cand.sym) {
			return cand.op, strings.TrimSpace(s[len(cand.sym):]), true
		}
	}
	return "", "", false
}

func convertODSExprToExcel(expr string) string {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return ""
	}
	out, err := openFormulaToExcel("of:=" + expr)
	if err != nil {
		return expr
	}
	return strings.TrimSpace(out)
}

func excelExprToODS(expr string) string {
	expr = strings.TrimSpace(expr)
	expr = strings.TrimPrefix(expr, "=")
	if expr == "" {
		return ""
	}
	out, err := excelFormulaToOpenFormula(expr)
	if err != nil {
		return expr
	}
	return strings.TrimPrefix(out, "of:=")
}

// --- data style list/validation writing helpers ---

func odsValidationConditionString(dv engine.DataValidation) (string, error) {
	opSym := func(op engine.DataValidationOperator) string {
		switch op {
		case engine.DataValidationLessThanOrEqual:
			return "<="
		case engine.DataValidationGreaterThanOrEqual:
			return ">="
		case engine.DataValidationNotEqual:
			return "<>"
		case engine.DataValidationEqual:
			return "="
		case engine.DataValidationLessThan:
			return "<"
		case engine.DataValidationGreaterThan:
			return ">"
		}
		return "="
	}
	comparison := func(f1, f2 string) string {
		if dv.Operator == engine.DataValidationBetween || dv.Operator == engine.DataValidationNotBetween {
			name := "cell-content-is-between"
			if dv.Operator == engine.DataValidationNotBetween {
				name = "cell-content-is-not-between"
			}
			return name + "(" + excelExprToODS(f1) + "," + excelExprToODS(f2) + ")"
		}
		return "cell-content()" + opSym(dv.Operator) + excelExprToODS(f1)
	}
	switch dv.Type {
	case engine.DataValidationList:
		f1 := strings.TrimSpace(dv.Formula1)
		if len(f1) >= 2 && f1[0] == '"' && f1[len(f1)-1] == '"' {
			inner := strings.ReplaceAll(f1[1:len(f1)-1], `""`, `"`)
			items := strings.Split(inner, ",")
			quoted := make([]string, 0, len(items))
			for _, it := range items {
				it = strings.TrimSpace(it)
				quoted = append(quoted, `"`+strings.ReplaceAll(it, `"`, `""`)+`"`)
			}
			return "of:cell-content-is-in-list(" + strings.Join(quoted, ";") + ")", nil
		}
		return "of:cell-content-is-in-list(" + excelExprToODS(f1) + ")", nil
	case engine.DataValidationWhole:
		return "of:cell-content-is-whole-number() and " + comparison(dv.Formula1, dv.Formula2), nil
	case engine.DataValidationDecimal:
		return "of:cell-content-is-decimal-number() and " + comparison(dv.Formula1, dv.Formula2), nil
	case engine.DataValidationDate:
		return "of:cell-content-is-date() and " + comparison(dv.Formula1, dv.Formula2), nil
	case engine.DataValidationTime:
		return "of:cell-content-is-time() and " + comparison(dv.Formula1, dv.Formula2), nil
	case engine.DataValidationTextLength:
		if dv.Operator == engine.DataValidationBetween || dv.Operator == engine.DataValidationNotBetween {
			name := "cell-content-is-between"
			if dv.Operator == engine.DataValidationNotBetween {
				name = "cell-content-is-not-between"
			}
			return "of:cell-content-text-length() and " + name + "(" +
				excelExprToODS(dv.Formula1) + "," + excelExprToODS(dv.Formula2) + ")", nil
		}
		return "of:cell-content-text-length()" + opSym(dv.Operator) + excelExprToODS(dv.Formula1), nil
	case engine.DataValidationCustom:
		return "of:is-true-formula(" + excelExprToODS(dv.Formula1) + ")", nil
	case engine.DataValidationAny:
		return "", nil
	}
	return "", fmt.Errorf("ods: unsupported validation type %q", dv.Type)
}

// --- cell address helpers ---

func parseODSCellCoordinate(part string) (sheet string, row, col uint32, ok bool) {
	ep, err := parseODSEndpoint(part)
	if err != nil {
		return "", 0, 0, false
	}
	ref := strings.TrimSpace(ep.ref)
	ref = strings.TrimPrefix(ref, "$")
	i := 0
	for i < len(ref) && isASCIILetter(ref[i]) {
		i++
	}
	if i == 0 || i > 3 {
		return "", 0, 0, false
	}
	colIdx, okCol := cell.ColumnIndex(ref[:i])
	if !okCol {
		return "", 0, 0, false
	}
	rest := ref[i:]
	rest = strings.TrimPrefix(rest, "$")
	if rest == "" || !allDigits(rest) {
		return "", 0, 0, false
	}
	r, err := strconv.Atoi(rest)
	if err != nil || r < 1 || r > cell.MaxRows {
		return "", 0, 0, false
	}
	return ep.sheet, uint32(r - 1), uint32(colIdx), true
}

func parseODSRangeAddress(addr string) (sheet string, r1, c1, r2, c2 uint32, ok bool) {
	addr = strings.TrimSpace(addr)
	addr = strings.TrimPrefix(addr, "[")
	addr = strings.TrimSuffix(addr, "]")
	parts := splitOutsideQuotes(addr, ':')
	switch len(parts) {
	case 1:
		sh, r, c, ok1 := parseODSCellCoordinate(parts[0])
		if !ok1 {
			return "", 0, 0, 0, 0, false
		}
		return sh, r, c, r, c, true
	case 2:
		sh1, rr1, cc1, ok1 := parseODSCellCoordinate(parts[0])
		if !ok1 {
			return "", 0, 0, 0, 0, false
		}
		sh2, rr2, cc2, ok2 := parseODSCellCoordinate(parts[1])
		if !ok2 {
			return "", 0, 0, 0, 0, false
		}
		if sh1 != "" && sh2 != "" && !strings.EqualFold(sh1, sh2) {
			return "", 0, 0, 0, 0, false
		}
		if rr1 > rr2 {
			rr1, rr2 = rr2, rr1
		}
		if cc1 > cc2 {
			cc1, cc2 = cc2, cc1
		}
		return sh1, rr1, cc1, rr2, cc2, true
	}
	return "", 0, 0, 0, 0, false
}

func odsSheetCellAddress(sheetName string, row, col uint32) string {
	return quoteODSSheet(sheetName) + "." + cell.ColumnName(col) + strconv.FormatUint(uint64(row)+1, 10)
}

func odsSheetAbsoluteAddress(sheetName string, row, col uint32) string {
	return "$" + quoteODSSheet(sheetName) + ".$" + cell.ColumnName(col) + "$" + strconv.FormatUint(uint64(row)+1, 10)
}

// --- named expressions ---

type pendingDefinedName struct {
	name    string
	sheet   int
	formula string
	opaque  bool
}

func parseNamedExpressionsNode(node *xmlNode, scopeSheet int) []pendingDefinedName {
	var out []pendingDefinedName
	for _, ch := range node.Children {
		switch ch.Name.Local {
		case "named-range", "named-expression":
			attrs := attrMap(ch.Attrs)
			name := strings.TrimSpace(attrs["name"])
			if name == "" {
				continue
			}
			var formula string
			opaque := false
			if ch.Name.Local == "named-range" {
				addr := strings.TrimSpace(attrs["cell-range-address"])
				if addr == "" {
					continue
				}
				excel, err := odsReferenceToExcel(addr)
				if err != nil {
					formula = addr
					opaque = true
				} else {
					formula = excel
				}
			} else {
				expr := strings.TrimSpace(attrs["expression"])
				if expr == "" {
					continue
				}
				excel, err := openFormulaToExcel("of:=" + expr)
				if err != nil {
					formula = expr
					opaque = true
				} else {
					formula = excel
				}
			}
			out = append(out, pendingDefinedName{name: name, sheet: scopeSheet, formula: formula, opaque: opaque})
		}
	}
	return out
}

func writeNamedExpressionElement(def engine.DefinedName, sheetNames []string) string {
	formula := strings.TrimSpace(def.Formula)
	if formula == "" {
		return ""
	}
	base := "$" + quoteODSSheet(firstSheetName(sheetNames)) + ".$A$1"
	odsExpr, err := excelFormulaToOpenFormula(formula)
	if err != nil {
		odsExpr = ""
	}
	expr := strings.TrimPrefix(odsExpr, "of:=")
	attrs := ` table:name="` + escXML(def.Name) + `" table:base-cell-address="` + escXML(base) + `"`
	if !def.Opaque && expr != "" && strings.HasPrefix(expr, "[") && strings.HasSuffix(expr, "]") &&
		strings.Count(expr, "[") == 1 && strings.Count(expr, "]") == 1 {
		addr := expr[1 : len(expr)-1]
		addr = trimRepeatedODSSheetPrefix(addr)
		return `<table:named-range` + attrs + ` table:cell-range-address="` + escXML(addr) + `"/>`
	}
	if expr == "" {
		expr = formula
	}
	return `<table:named-expression` + attrs + ` table:expression="` + escXML(expr) + `"/>`
}

func firstSheetName(names []string) string {
	if len(names) > 0 && names[0] != "" {
		return names[0]
	}
	return "Sheet1"
}

// trimRepeatedODSSheetPrefix rewrites "$Sheet1.$A$1:$Sheet1.$B$3" into the
// LibreOffice form "$Sheet1.$A$1:.$B$3".
func trimRepeatedODSSheetPrefix(addr string) string {
	parts := splitOutsideQuotes(addr, ':')
	if len(parts) != 2 {
		return addr
	}
	rest := strings.TrimSpace(parts[1])
	if strings.HasPrefix(rest, ".") {
		return addr
	}
	p1 := odsAddressSheetPrefix(parts[0])
	p2 := odsAddressSheetPrefix(rest)
	if p1 != "" && p2 != "" && strings.EqualFold(p1, p2) {
		return parts[0] + ":." + strings.TrimPrefix(rest, p2)
	}
	return addr
}

// odsAddressSheetPrefix returns the sheet prefix including its trailing dot
// for an ODS address such as "$Sheet1.$A$1" or "$'My Sheet'.$A$1".
func odsAddressSheetPrefix(addr string) string {
	addr = strings.TrimSpace(addr)
	start := 0
	if strings.HasPrefix(addr, "$") {
		start = 1
	}
	if start >= len(addr) {
		return ""
	}
	if addr[start] == '\'' {
		end, ok := scanQuoted(addr, start, '\'')
		if !ok || end >= len(addr) || addr[end] != '.' {
			return ""
		}
		return addr[:end+1]
	}
	dot := strings.IndexByte(addr[start:], '.')
	if dot < 0 {
		return ""
	}
	return addr[:start+dot+1]
}

// --- database ranges (engine.Table) ---

type pendingDatabaseRange struct {
	name      string
	sheetName string
	r1, c1    uint32
	r2, c2    uint32
	hasHeader bool
}

func parseDatabaseRangesNode(node *xmlNode) []pendingDatabaseRange {
	var out []pendingDatabaseRange
	for _, ch := range node.Children {
		if ch.Name.Local != "database-range" {
			continue
		}
		attrs := attrMap(ch.Attrs)
		name := strings.TrimSpace(attrs["name"])
		if name == "" {
			continue
		}
		sheet, r1, c1, r2, c2, ok := parseODSRangeAddress(attrs["target-range-address"])
		if !ok {
			continue
		}
		hasHeader := truthy(attrs["contains-header"])
		out = append(out, pendingDatabaseRange{
			name: name, sheetName: sheet, r1: r1, c1: c1, r2: r2, c2: c2, hasHeader: hasHeader,
		})
	}
	return out
}

func applyDatabaseRanges(wb *engine.Workbook, ranges []pendingDatabaseRange) {
	for _, dr := range ranges {
		sheet := uint16(0)
		found := dr.sheetName == ""
		if !found {
			for _, sh := range wb.Sheets() {
				if strings.EqualFold(sh.Name, dr.sheetName) {
					sheet, found = sh.ID, true
					break
				}
			}
		}
		if !found {
			continue
		}
		width := int(dr.c2-dr.c1) + 1
		headerRows := uint32(0)
		if dr.hasHeader {
			headerRows = 1
		} else if dr.c2 >= dr.c1 && dr.r2 >= dr.r1 {
			// Detect a header row when contains-header was not written.
			names := headerRowNames(wb, sheet, dr.r1, dr.c1, width)
			unique := true
			seen := make(map[string]bool)
			for _, n := range names {
				k := strings.ToLower(n)
				if strings.HasPrefix(n, "Column") || seen[k] {
					unique = false
					break
				}
				seen[k] = true
			}
			if unique && len(names) == width {
				headerRows = 1
			}
		}
		columns := headerRowNames(wb, sheet, dr.r1+headerRows, dr.c1, width)
		if headerRows == 1 {
			columns = headerRowNames(wb, sheet, dr.r1, dr.c1, width)
		}
		table := engine.Table{
			Name: dr.name, Sheet: sheet,
			R1: dr.r1, C1: dr.c1, R2: dr.r2, C2: dr.c2,
			HeaderRows: headerRows, Columns: columns,
		}
		_ = wb.SetTable(table)
	}
}

func headerRowNames(wb *engine.Workbook, sheet uint16, row, c1 uint32, width int) []string {
	cols := make([]string, width)
	seen := make(map[string]int, width)
	for i := 0; i < width; i++ {
		col := c1 + uint32(i)
		name := ""
		if row < cell.MaxRows {
			v := wb.Get(cell.MakeCoord(sheet, row, col))
			if v.Type == cell.TypeString {
				name = strings.TrimSpace(wb.String(v.Handle))
			}
		}
		if name == "" {
			name = "Column" + strconv.Itoa(i+1)
		}
		base := name
		for n := seen[strings.ToLower(name)]; n > 0; {
			name = fmt.Sprintf("%s%d", base, n+1)
			if _, dup := seen[strings.ToLower(name)]; !dup {
				break
			}
			n++
		}
		seen[strings.ToLower(name)] = 1
		cols[i] = name
	}
	return cols
}

func writeDatabaseRangeElements(snap *engine.Snapshot) string {
	if len(snap.Tables) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<table:database-ranges>`)
	for _, t := range snap.Tables {
		if int(t.Sheet) >= len(snap.Sheets) {
			continue
		}
		name := snap.Sheets[t.Sheet].Name
		if strings.TrimSpace(t.Name) == "" {
			continue
		}
		b.WriteString(`<table:database-range table:name="` + escXML(t.Name) + `" table:target-range-address="` +
			escXML(odsSheetCellAddress(name, t.R1, t.C1)+":"+odsSheetCellAddress(name, t.R2, t.C2)) + `"`)
		if t.HeaderRows > 0 {
			b.WriteString(` table:contains-header="true"`)
		} else {
			b.WriteString(` table:contains-header="false"`)
		}
		b.WriteString(` table:display-filter-buttons="false"/>`)
	}
	b.WriteString(`</table:database-ranges>`)
	return b.String()
}

// --- conditional formatting ---

func parseConditionalFormatsNode(node *xmlNode, reg *styleRegistry, sheet uint16) []engine.ConditionalFormat {
	var out []engine.ConditionalFormat
	for _, ch := range node.Children {
		if ch.Name.Local != "conditional-format" {
			continue
		}
		attrs := attrMap(ch.Attrs)
		_, r1, c1, r2, c2, ok := parseODSRangeAddress(attrs["target-range-address"])
		if !ok {
			continue
		}
		for _, cond := range ch.Children {
			var cf engine.ConditionalFormat
			cf.Sheet = sheet
			cf.R1, cf.C1, cf.R2, cf.C2 = r1, c1, r2, c2
			switch cond.Name.Local {
			case "condition":
				ca := attrMap(cond.Attrs)
				styleName := ca["apply-style-name"]
				if spec, ok := reg.resolveCellStyle(styleName); ok {
					cf.Style = engine.ConditionalFormatStyle{
						FontColor: spec.FontColor,
						FillColor: spec.FillColor,
						Bold:      spec.Bold,
						Italic:    spec.Italic,
						Underline: spec.Underline,
					}
				}
				value := strings.TrimSpace(ca["value"])
				if !parseCalcextCondition(value, &cf) {
					continue
				}
			case "color-scale":
				cf.Type = engine.ConditionalColorScale
				rule := &engine.ColorScaleRule{}
				type entry struct {
					typ, val, color string
				}
				var list []entry
				for _, e := range cond.Children {
					if e.Name.Local != "color-scale-entry" {
						continue
					}
					ea := attrMap(e.Attrs)
					list = append(list, entry{typ: ea["type"], val: ea["value"], color: ea["color"]})
				}
				if len(list) < 2 {
					continue
				}
				conv := func(s string) string {
					switch strings.ToLower(strings.TrimSpace(s)) {
					case "minimum", "min":
						return "min"
					case "maximum", "max":
						return "max"
					case "percentile":
						return "percentile"
					case "percent":
						return "percent"
					case "number", "num":
						return "num"
					case "formula":
						return "formula"
					}
					return s
				}
				col := func(s string) string {
					if c, ok := parseODSColor(s); ok {
						return c
					}
					return s
				}
				rule.MinType, rule.MinValue, rule.MinColor = conv(list[0].typ), list[0].val, col(list[0].color)
				rule.MaxType, rule.MaxValue, rule.MaxColor = conv(list[len(list)-1].typ), list[len(list)-1].val, col(list[len(list)-1].color)
				if len(list) == 3 {
					rule.MidType, rule.MidValue, rule.MidColor = conv(list[1].typ), list[1].val, col(list[1].color)
				}
				cf.ColorScale = rule
			case "data-bar":
				cf.Type = engine.ConditionalFormatDataBar
				da := attrMap(cond.Attrs)
				rule := &engine.DataBarRule{Color: parseColorOrRaw(da["positive-color"]), ShowValue: true}
				if v, ok := da["show-value"]; ok {
					rule.ShowValue = truthy(v)
				}
				for _, e := range cond.Children {
					if e.Name.Local != "formatting-entry" {
						continue
					}
					ea := attrMap(e.Attrs)
					typ := convCalcextBoundType(ea["type"])
					if rule.MinType == "" {
						rule.MinType, rule.MinValue = typ, ea["value"]
					} else {
						rule.MaxType, rule.MaxValue = typ, ea["value"]
					}
				}
				if rule.MinType == "" {
					rule.MinType = "min"
				}
				if rule.MaxType == "" {
					rule.MaxType = "max"
				}
				cf.DataBar = rule
			case "icon-set":
				cf.Type = engine.ConditionalIconSet
				ia := attrMap(cond.Attrs)
				rule := &engine.IconSetRule{
					IconSet:   strings.TrimSpace(ia["icon-set-type"]),
					ShowValue: true,
				}
				if v, ok := ia["show-value"]; ok {
					rule.ShowValue = truthy(v)
				}
				if v, ok := ia["reverse"]; ok {
					rule.Reverse = truthy(v)
				}
				if v, ok := ia["percent"]; ok {
					rule.Percent = truthy(v)
				}
				for _, e := range cond.Children {
					if e.Name.Local != "formatting-entry" {
						continue
					}
					ea := attrMap(e.Attrs)
					if v, ok := ea["show-value"]; ok {
						rule.ShowValue = truthy(v)
					}
					rule.Thresholds = append(rule.Thresholds, engine.IconThreshold{
						Type:  convCalcextBoundType(ea["type"]),
						Value: ea["value"],
					})
				}
				if strings.TrimSpace(rule.IconSet) == "" {
					rule.IconSet = "3TrafficLights1"
				}
				cf.IconSet = rule
			case "date-is":
				cf.Type = engine.ConditionalTimePeriod
				da := attrMap(cond.Attrs)
				styleName := da["style"]
				if styleName == "" {
					styleName = da["apply-style-name"]
				}
				if spec, ok := reg.resolveCellStyle(styleName); ok {
					cf.Style = engine.ConditionalFormatStyle{
						FontColor: spec.FontColor,
						FillColor: spec.FillColor,
						Bold:      spec.Bold,
						Italic:    spec.Italic,
						Underline: spec.Underline,
					}
				}
				cf.TimePeriod = parseCalcextDateIs(da["date"])
				if cf.TimePeriod == "" {
					continue
				}
			default:
				continue
			}
			out = append(out, cf)
		}
	}
	return out
}

func parseColorOrRaw(s string) string {
	if c, ok := parseODSColor(s); ok {
		return c
	}
	return strings.TrimSpace(s)
}

func convCalcextBoundType(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "minimum", "min":
		return "min"
	case "maximum", "max":
		return "max"
	case "percentile":
		return "percentile"
	case "percent":
		return "percent"
	case "number", "num":
		return "num"
	case "formula":
		return "formula"
	}
	return s
}

func calcextBoundTypeToODS(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "min", "minimum", "":
		return "minimum"
	case "max", "maximum":
		return "maximum"
	case "num", "number":
		return "number"
	case "percent":
		return "percent"
	case "percentile":
		return "percentile"
	case "formula":
		return "formula"
	}
	return s
}

func parseCalcextCondition(value string, cf *engine.ConditionalFormat) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, "formula-is(") {
		inner := extractODSCallArg(value, "formula-is")
		cf.Type = engine.ConditionalExpression
		cf.Formula1 = "=" + convertODSExprToExcel(inner)
		return true
	}
	if strings.HasPrefix(lower, "contains-text(") || strings.HasPrefix(lower, "not-contains-text(") ||
		strings.HasPrefix(lower, "begins-with(") || strings.HasPrefix(lower, "ends-with(") {
		call := lower
		if i := strings.IndexByte(call, '('); i >= 0 {
			call = call[:i]
		}
		inner := extractODSCallArg(value, call)
		text := strings.TrimSpace(inner)
		if len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"' {
			text = strings.ReplaceAll(text[1:len(text)-1], `""`, `"`)
		}
		cf.Text = text
		switch call {
		case "contains-text":
			cf.Type = engine.ConditionalTextContains
		case "not-contains-text":
			cf.Type = engine.ConditionalTextNotContains
		case "begins-with":
			cf.Type = engine.ConditionalBeginsWith
		case "ends-with":
			cf.Type = engine.ConditionalEndsWith
		}
		return cf.Text != ""
	}
	switch lower {
	case "duplicate":
		cf.Type = engine.ConditionalDuplicateValues
		return true
	case "unique":
		cf.Type = engine.ConditionalUniqueValues
		return true
	case "contains-blank":
		cf.Type = engine.ConditionalContainsBlanks
		return true
	case "not-contains-blank":
		cf.Type = engine.ConditionalNotContainsBlanks
		return true
	case "contains-error":
		cf.Type = engine.ConditionalContainsErrors
		return true
	case "not-contains-error":
		cf.Type = engine.ConditionalNotContainsErrors
		return true
	case "above-average":
		cf.Type = engine.ConditionalAboveAverage
		return true
	case "below-average":
		cf.Type = engine.ConditionalAboveAverage
		cf.BelowAverage = true
		return true
	case "above-or-equal-average":
		cf.Type = engine.ConditionalAboveAverage
		cf.EqualAverage = true
		return true
	case "below-or-equal-average":
		cf.Type = engine.ConditionalAboveAverage
		cf.BelowAverage = true
		cf.EqualAverage = true
		return true
	}
	for _, top := range []struct {
		prefix  string
		bottom  bool
		percent bool
	}{
		{"top-elements(", false, false},
		{"bottom-elements(", true, false},
		{"top-percent(", false, true},
		{"bottom-percent(", true, true},
		{"top-elements-percent(", false, true},
		{"bottom-elements-percent(", true, true},
	} {
		if strings.HasPrefix(lower, top.prefix) {
			inner := extractODSCallArg(value, top.prefix)
			n, err := strconv.Atoi(strings.TrimSpace(inner))
			if err != nil || n < 1 {
				return false
			}
			cf.Type = engine.ConditionalTop10
			cf.Rank = n
			cf.Bottom = top.bottom
			cf.Percent = top.percent
			return true
		}
	}
	if strings.HasPrefix(lower, "cell-content-is-between(") || strings.HasPrefix(lower, "cell-content-is-not-between(") {
		opName := "cell-content-is-between"
		cf.Operator = engine.ConditionalBetween
		if strings.HasPrefix(lower, "cell-content-is-not-between(") {
			opName = "cell-content-is-not-between"
			cf.Operator = engine.ConditionalNotBetween
		}
		inner := extractODSCallArg(value, opName)
		args := splitTopLevelArgs(inner)
		if len(args) != 2 {
			return false
		}
		cf.Type = engine.ConditionalCellValue
		cf.Formula1 = convertODSExprToExcel(args[0])
		cf.Formula2 = convertODSExprToExcel(args[1])
		return true
	}
	if op, rhs, ok := splitComparisonOperator(value); ok {
		cf.Type = engine.ConditionalCellValue
		switch op {
		case engine.DataValidationLessThanOrEqual:
			cf.Operator = engine.ConditionalLessThanOrEqual
		case engine.DataValidationGreaterThanOrEqual:
			cf.Operator = engine.ConditionalGreaterThanOrEqual
		case engine.DataValidationNotEqual:
			cf.Operator = engine.ConditionalNotEqual
		case engine.DataValidationEqual:
			cf.Operator = engine.ConditionalEqual
		case engine.DataValidationLessThan:
			cf.Operator = engine.ConditionalLessThan
		case engine.DataValidationGreaterThan:
			cf.Operator = engine.ConditionalGreaterThan
		}
		cf.Formula1 = convertODSExprToExcel(rhs)
		return cf.Formula1 != ""
	}
	return false
}

var calcextTimePeriods = map[string]string{
	"today":       "today",
	"yesterday":   "yesterday",
	"tomorrow":    "tomorrow",
	"last-7-days": "last7Days",
	"last7days":   "last7Days",
	"this-week":   "thisWeek",
	"last-week":   "lastWeek",
	"next-week":   "nextWeek",
	"this-month":  "thisMonth",
	"last-month":  "lastMonth",
	"next-month":  "nextMonth",
	"this-year":   "thisYear",
	"last-year":   "lastYear",
}

var calcextTimePeriodNames = map[string]string{
	"today":     "today",
	"yesterday": "yesterday",
	"tomorrow":  "tomorrow",
	"last7Days": "last-7-days",
	"thisWeek":  "this-week",
	"lastWeek":  "last-week",
	"nextWeek":  "next-week",
	"thisMonth": "this-month",
	"lastMonth": "last-month",
	"nextMonth": "next-month",
	"thisYear":  "this-year",
	"lastYear":  "last-year",
}

func parseCalcextDateIs(s string) string {
	key := strings.ToLower(strings.TrimSpace(s))
	key = strings.ReplaceAll(key, "_", "-")
	if v, ok := calcextTimePeriods[key]; ok {
		return v
	}
	return ""
}

func calcextDateIsName(period string) string {
	if v, ok := calcextTimePeriodNames[strings.TrimSpace(period)]; ok {
		return v
	}
	return ""
}

func calcextConditionValue(cf engine.ConditionalFormat) (string, bool) {
	switch cf.Type {
	case engine.ConditionalCellValue:
		if cf.Operator == engine.ConditionalBetween || cf.Operator == engine.ConditionalNotBetween {
			name := "cell-content-is-between"
			if cf.Operator == engine.ConditionalNotBetween {
				name = "cell-content-is-not-between"
			}
			return name + "(" + excelExprToODS(cf.Formula1) + "," + excelExprToODS(cf.Formula2) + ")", true
		}
		sym := "="
		switch cf.Operator {
		case engine.ConditionalLessThanOrEqual:
			sym = "<="
		case engine.ConditionalGreaterThanOrEqual:
			sym = ">="
		case engine.ConditionalNotEqual:
			sym = "<>"
		case engine.ConditionalEqual:
			sym = "="
		case engine.ConditionalLessThan:
			sym = "<"
		case engine.ConditionalGreaterThan:
			sym = ">"
		}
		return sym + excelExprToODS(cf.Formula1), true
	case engine.ConditionalExpression:
		return "formula-is(" + excelExprToODS(cf.Formula1) + ")", true
	case engine.ConditionalTextContains:
		return `contains-text("` + strings.ReplaceAll(cf.Text, `"`, `""`) + `")`, true
	case engine.ConditionalTextNotContains:
		return `not-contains-text("` + strings.ReplaceAll(cf.Text, `"`, `""`) + `")`, true
	case engine.ConditionalBeginsWith:
		return `begins-with("` + strings.ReplaceAll(cf.Text, `"`, `""`) + `")`, true
	case engine.ConditionalEndsWith:
		return `ends-with("` + strings.ReplaceAll(cf.Text, `"`, `""`) + `")`, true
	case engine.ConditionalDuplicateValues:
		return "duplicate", true
	case engine.ConditionalUniqueValues:
		return "unique", true
	case engine.ConditionalContainsBlanks:
		return "contains-blank", true
	case engine.ConditionalNotContainsBlanks:
		return "not-contains-blank", true
	case engine.ConditionalContainsErrors:
		return "contains-error", true
	case engine.ConditionalNotContainsErrors:
		return "not-contains-error", true
	case engine.ConditionalAboveAverage:
		switch {
		case cf.BelowAverage && cf.EqualAverage:
			return "below-or-equal-average", true
		case cf.BelowAverage:
			return "below-average", true
		case cf.EqualAverage:
			return "above-or-equal-average", true
		default:
			return "above-average", true
		}
	case engine.ConditionalTop10:
		rank := cf.Rank
		if rank <= 0 {
			rank = 10
		}
		switch {
		case cf.Bottom && cf.Percent:
			return fmt.Sprintf("bottom-percent(%d)", rank), true
		case cf.Bottom:
			return fmt.Sprintf("bottom-elements(%d)", rank), true
		case cf.Percent:
			return fmt.Sprintf("top-percent(%d)", rank), true
		default:
			return fmt.Sprintf("top-elements(%d)", rank), true
		}
	}
	return "", false
}
