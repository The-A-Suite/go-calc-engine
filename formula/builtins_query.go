package formula

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// QUERY implements a practical subset of the Google Visualization API Query
// Language over a rectangular array/range:
//
//	SELECT, WHERE, GROUP BY, PIVOT, ORDER BY, LIMIT, OFFSET, LABEL, FORMAT
//
// Columns can be referenced by letter (A, B, ...), by position (Col1, Col2,
// ...), or by header name when headers > 0.
func builtinQuery(vm *VM, args []Value) cell.CellValue {
	return runQuery(vm, args)
}

type qTokKind int

const (
	qEOF qTokKind = iota
	qIdent
	qNumber
	qString
	qSymbol
)

type qTok struct {
	kind qTokKind
	text string
	num  float64
}

func tokenizeQuery(src string) ([]qTok, bool) {
	rs := []rune(src)
	var out []qTok
	for i := 0; i < len(rs); {
		r := rs[i]
		if unicode.IsSpace(r) {
			i++
			continue
		}
		if r == '\'' || r == '"' {
			quote := r
			i++
			var b strings.Builder
			closed := false
			for i < len(rs) {
				if rs[i] == '\\' && i+1 < len(rs) {
					b.WriteRune(rs[i+1])
					i += 2
					continue
				}
				if rs[i] == quote {
					if i+1 < len(rs) && rs[i+1] == quote {
						b.WriteRune(quote)
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				b.WriteRune(rs[i])
				i++
			}
			if !closed {
				return nil, false
			}
			out = append(out, qTok{kind: qString, text: b.String()})
			continue
		}
		if r == '`' {
			i++
			var b strings.Builder
			closed := false
			for i < len(rs) {
				if rs[i] == '`' {
					i++
					closed = true
					break
				}
				b.WriteRune(rs[i])
				i++
			}
			if !closed {
				return nil, false
			}
			out = append(out, qTok{kind: qIdent, text: b.String()})
			continue
		}
		if unicode.IsDigit(r) || (r == '.' && i+1 < len(rs) && unicode.IsDigit(rs[i+1])) {
			start := i
			for i < len(rs) && (unicode.IsDigit(rs[i]) || rs[i] == '.') {
				i++
			}
			if i < len(rs) && (rs[i] == 'e' || rs[i] == 'E') {
				j := i + 1
				if j < len(rs) && (rs[j] == '+' || rs[j] == '-') {
					j++
				}
				if j < len(rs) && unicode.IsDigit(rs[j]) {
					i = j
					for i < len(rs) && unicode.IsDigit(rs[i]) {
						i++
					}
				}
			}
			txt := string(rs[start:i])
			f, err := strconv.ParseFloat(txt, 64)
			if err != nil {
				return nil, false
			}
			out = append(out, qTok{kind: qNumber, text: txt, num: f})
			continue
		}
		if unicode.IsLetter(r) || r == '_' {
			start := i
			for i < len(rs) && (unicode.IsLetter(rs[i]) || unicode.IsDigit(rs[i]) || rs[i] == '_') {
				i++
			}
			out = append(out, qTok{kind: qIdent, text: string(rs[start:i])})
			continue
		}
		// Symbols / operators.
		if i+1 < len(rs) {
			two := string(rs[i : i+2])
			switch two {
			case "<=", ">=", "<>", "!=", "==":
				out = append(out, qTok{kind: qSymbol, text: two})
				i += 2
				continue
			}
		}
		switch r {
		case '=', '<', '>', '+', '-', '*', '/', '%', '(', ')', ',':
			out = append(out, qTok{kind: qSymbol, text: string(r)})
			i++
			continue
		}
		return nil, false
	}
	return out, true
}

type qExpr interface{ qexpr() }

type qColExpr struct{ idx int }
type qLitExpr struct {
	val   cell.CellValue
	str   string
	isStr bool
}
type qUnaryExpr struct {
	op string
	x  qExpr
}
type qBinaryExpr struct {
	op   string
	l, r qExpr
}
type qCallExpr struct {
	name string
	args []qExpr
	star bool
}
type qIsNullExpr struct {
	x   qExpr
	not bool
}

func (*qColExpr) qexpr()    {}
func (*qLitExpr) qexpr()    {}
func (*qUnaryExpr) qexpr()  {}
func (*qBinaryExpr) qexpr() {}
func (*qCallExpr) qexpr()   {}
func (*qIsNullExpr) qexpr() {}

type querySpec struct {
	selectItems []qSelectItem
	hasSelect   bool
	where       qExpr
	groupBy     []qExpr
	pivot       qExpr
	orderBy     []qOrderItem
	limit       int
	offset      int
	labels      []qLabelItem
	formats     []qLabelItem
}

type qSelectItem struct {
	expr  qExpr
	label string
	star  bool
}

type qOrderItem struct {
	expr qExpr
	desc bool
}

type qLabelItem struct {
	expr  qExpr
	label string
}

type queryParser struct {
	toks    []qTok
	pos     int
	width   int
	headers []string
	err     error
}

func (p *queryParser) fail(format string, args ...any) {
	if p.err == nil {
		p.err = fmt.Errorf(format, args...)
	}
}

func (p *queryParser) peek() qTok {
	if p.pos >= len(p.toks) {
		return qTok{kind: qEOF}
	}
	return p.toks[p.pos]
}

func (p *queryParser) peekAt(off int) qTok {
	if p.pos+off >= len(p.toks) {
		return qTok{kind: qEOF}
	}
	return p.toks[p.pos+off]
}

func (p *queryParser) next() qTok {
	t := p.peek()
	if p.pos < len(p.toks) {
		p.pos++
	}
	return t
}

func (p *queryParser) acceptSym(sym string) bool {
	if p.peek().kind == qSymbol && p.peek().text == sym {
		p.pos++
		return true
	}
	return false
}

func (p *queryParser) expectSym(sym string) bool {
	if p.acceptSym(sym) {
		return true
	}
	p.fail("expected %q", sym)
	return false
}

func (p *queryParser) acceptKW(kw string) bool {
	t := p.peek()
	if t.kind == qIdent && strings.EqualFold(t.text, kw) {
		p.pos++
		return true
	}
	return false
}

func (p *queryParser) expectKW(kw string) bool {
	if p.acceptKW(kw) {
		return true
	}
	p.fail("expected %s", kw)
	return false
}

func (p *queryParser) expectInt() (int, bool) {
	t := p.peek()
	if t.kind != qNumber || t.num != math.Trunc(t.num) {
		p.fail("expected integer")
		return 0, false
	}
	p.pos++
	n := int(t.num)
	if n < 0 {
		p.fail("expected non-negative integer")
		return 0, false
	}
	return n, true
}

func (p *queryParser) expectString() (string, bool) {
	t := p.peek()
	if t.kind != qString && t.kind != qIdent {
		p.fail("expected string")
		return "", false
	}
	p.pos++
	return t.text, true
}

func (p *queryParser) resolveColumn(name string) (int, bool) {
	up := strings.ToUpper(strings.TrimSpace(name))
	if strings.HasPrefix(up, "COL") && len(up) > 3 {
		if n, err := strconv.Atoi(up[3:]); err == nil && n >= 1 && n <= p.width {
			return n - 1, true
		}
	}
	if col, ok := cell.ColumnIndex(up); ok && int(col) < p.width {
		return int(col), true
	}
	for i, h := range p.headers {
		if h != "" && strings.EqualFold(strings.TrimSpace(h), strings.TrimSpace(name)) {
			return i, true
		}
	}
	return 0, false
}

func parseQueryText(src string, width int, headers []string) (*querySpec, error) {
	toks, ok := tokenizeQuery(src)
	if !ok {
		return nil, fmt.Errorf("invalid query token stream")
	}
	p := &queryParser{toks: toks, width: width, headers: headers}
	spec := &querySpec{limit: -1}
	for p.peek().kind != qEOF {
		t := p.next()
		if t.kind != qIdent {
			return nil, fmt.Errorf("expected clause keyword, got %q", t.text)
		}
		switch strings.ToUpper(t.text) {
		case "SELECT":
			if spec.hasSelect {
				return nil, fmt.Errorf("duplicate SELECT")
			}
			spec.hasSelect = true
			for {
				if p.acceptSym("*") {
					spec.selectItems = append(spec.selectItems, qSelectItem{star: true})
				} else {
					expr := p.parseExpr(0)
					if p.err != nil {
						return nil, p.err
					}
					label := ""
					if p.acceptKW("AS") {
						l, ok := p.expectString()
						if !ok {
							return nil, p.err
						}
						label = l
					}
					spec.selectItems = append(spec.selectItems, qSelectItem{expr: expr, label: label})
				}
				if !p.acceptSym(",") {
					break
				}
			}
		case "WHERE":
			if spec.where != nil {
				return nil, fmt.Errorf("duplicate WHERE")
			}
			spec.where = p.parseExpr(0)
			if p.err != nil {
				return nil, p.err
			}
		case "GROUP":
			if !p.expectKW("BY") {
				return nil, p.err
			}
			for {
				expr := p.parseExpr(0)
				if p.err != nil {
					return nil, p.err
				}
				spec.groupBy = append(spec.groupBy, expr)
				if !p.acceptSym(",") {
					break
				}
			}
		case "PIVOT":
			if spec.pivot != nil {
				return nil, fmt.Errorf("duplicate PIVOT")
			}
			spec.pivot = p.parseExpr(0)
			if p.err != nil {
				return nil, p.err
			}
		case "ORDER":
			if !p.expectKW("BY") {
				return nil, p.err
			}
			for {
				expr := p.parseExpr(0)
				if p.err != nil {
					return nil, p.err
				}
				desc := false
				if p.acceptKW("DESC") {
					desc = true
				} else {
					p.acceptKW("ASC")
				}
				spec.orderBy = append(spec.orderBy, qOrderItem{expr: expr, desc: desc})
				if !p.acceptSym(",") {
					break
				}
			}
		case "LIMIT":
			n, ok := p.expectInt()
			if !ok {
				return nil, p.err
			}
			spec.limit = n
		case "OFFSET":
			n, ok := p.expectInt()
			if !ok {
				return nil, p.err
			}
			spec.offset = n
		case "LABEL":
			for {
				expr := p.parseExpr(0)
				if p.err != nil {
					return nil, p.err
				}
				lbl, ok := p.expectString()
				if !ok {
					return nil, p.err
				}
				spec.labels = append(spec.labels, qLabelItem{expr: expr, label: lbl})
				if !p.acceptSym(",") {
					break
				}
			}
		case "FORMAT":
			for {
				expr := p.parseExpr(0)
				if p.err != nil {
					return nil, p.err
				}
				pat, ok := p.expectString()
				if !ok {
					return nil, p.err
				}
				spec.formats = append(spec.formats, qLabelItem{expr: expr, label: pat})
				if !p.acceptSym(",") {
					break
				}
			}
		default:
			return nil, fmt.Errorf("unexpected query clause %q", t.text)
		}
	}
	return spec, nil
}

func (p *queryParser) peekInfix() (op string, prec int, consume int, ok bool) {
	t := p.peek()
	if t.kind == qSymbol {
		switch t.text {
		case "=", "==", "!=", "<>", "<", "<=", ">", ">=":
			norm := t.text
			switch norm {
			case "==":
				norm = "="
			case "!=":
				norm = "<>"
			}
			return norm, 3, 1, true
		case "+", "-":
			return t.text, 4, 1, true
		case "*", "/", "%":
			return t.text, 5, 1, true
		}
		return "", 0, 0, false
	}
	if t.kind != qIdent {
		return "", 0, 0, false
	}
	up := strings.ToUpper(t.text)
	switch up {
	case "OR":
		return "OR", 0, 1, true
	case "AND":
		return "AND", 1, 1, true
	case "IS":
		t1 := p.peekAt(1)
		if t1.kind == qIdent && strings.EqualFold(t1.text, "NULL") {
			return "ISNULL", 3, 2, true
		}
		if t1.kind == qIdent && strings.EqualFold(t1.text, "NOT") {
			t2 := p.peekAt(2)
			if t2.kind == qIdent && strings.EqualFold(t2.text, "NULL") {
				return "ISNOTNULL", 3, 3, true
			}
		}
	case "CONTAINS":
		return "CONTAINS", 3, 1, true
	case "MATCHES":
		return "MATCHES", 3, 1, true
	case "STARTS":
		if t1 := p.peekAt(1); t1.kind == qIdent && strings.EqualFold(t1.text, "WITH") {
			return "STARTSWITH", 3, 2, true
		}
	case "ENDS":
		if t1 := p.peekAt(1); t1.kind == qIdent && strings.EqualFold(t1.text, "WITH") {
			return "ENDSWITH", 3, 2, true
		}
	}
	return "", 0, 0, false
}

func (p *queryParser) parseExpr(minPrec int) qExpr {
	if p.err != nil {
		return nil
	}
	var left qExpr
	if minPrec <= 2 && p.acceptKW("NOT") {
		left = &qUnaryExpr{op: "NOT", x: p.parseExpr(2)}
	} else {
		left = p.parseUnary()
	}
	if p.err != nil {
		return nil
	}
	for {
		op, prec, consume, ok := p.peekInfix()
		if !ok || prec < minPrec {
			break
		}
		p.pos += consume
		if op == "ISNULL" || op == "ISNOTNULL" {
			left = &qIsNullExpr{x: left, not: op == "ISNOTNULL"}
			continue
		}
		right := p.parseExpr(prec + 1)
		if p.err != nil {
			return nil
		}
		left = &qBinaryExpr{op: op, l: left, r: right}
	}
	return left
}

func (p *queryParser) parseUnary() qExpr {
	t := p.peek()
	if t.kind == qSymbol && (t.text == "+" || t.text == "-") {
		p.pos++
		return &qUnaryExpr{op: t.text, x: p.parseUnary()}
	}
	return p.parsePrimary()
}

func (p *queryParser) parsePrimary() qExpr {
	if p.err != nil {
		return nil
	}
	t := p.peek()
	switch t.kind {
	case qNumber:
		p.pos++
		return &qLitExpr{val: cell.NewNumber(t.num)}
	case qString:
		p.pos++
		return &qLitExpr{str: t.text, isStr: true}
	case qSymbol:
		if t.text == "(" {
			p.pos++
			e := p.parseExpr(0)
			if p.err != nil {
				return nil
			}
			if !p.expectSym(")") {
				return nil
			}
			return e
		}
		p.fail("unexpected symbol %q", t.text)
		return nil
	case qIdent:
		p.pos++
		up := strings.ToUpper(t.text)
		switch up {
		case "TRUE":
			return &qLitExpr{val: cell.NewBool(true)}
		case "FALSE":
			return &qLitExpr{val: cell.NewBool(false)}
		case "NULL":
			return &qLitExpr{val: cell.NewEmpty()}
		}
		if p.acceptSym("(") {
			call := &qCallExpr{name: up}
			if p.acceptSym("*") {
				call.star = true
			} else if !p.acceptSym(")") {
				for {
					arg := p.parseExpr(0)
					if p.err != nil {
						return nil
					}
					call.args = append(call.args, arg)
					if !p.acceptSym(",") {
						break
					}
				}
				if !p.expectSym(")") {
					return nil
				}
			}
			return call
		}
		idx, ok := p.resolveColumn(t.text)
		if !ok {
			p.fail("unknown column %q", t.text)
			return nil
		}
		return &qColExpr{idx: idx}
	}
	p.fail("unexpected end of query")
	return nil
}

func qExprKey(e qExpr) string {
	switch x := e.(type) {
	case *qColExpr:
		return fmt.Sprintf("col%d", x.idx)
	case *qLitExpr:
		if x.isStr {
			return "str:" + x.str
		}
		if x.val.Type == cell.TypeNumber {
			return "num:" + strconv.FormatFloat(x.val.Num, 'g', -1, 64)
		}
		if x.val.Type == cell.TypeBool {
			if x.val.Bool {
				return "bool:true"
			}
			return "bool:false"
		}
		return "null"
	case *qUnaryExpr:
		return "u" + x.op + "(" + qExprKey(x.x) + ")"
	case *qBinaryExpr:
		return "b(" + qExprKey(x.l) + x.op + qExprKey(x.r) + ")"
	case *qCallExpr:
		if x.star {
			return "call:" + x.name + "(*)"
		}
		parts := make([]string, len(x.args))
		for i, a := range x.args {
			parts[i] = qExprKey(a)
		}
		return "call:" + x.name + "(" + strings.Join(parts, ",") + ")"
	case *qIsNullExpr:
		return "isnull(" + qExprKey(x.x) + ")"
	}
	return "?"
}

func qExprHasAggregate(e qExpr) bool {
	switch x := e.(type) {
	case *qUnaryExpr:
		return qExprHasAggregate(x.x)
	case *qBinaryExpr:
		return qExprHasAggregate(x.l) || qExprHasAggregate(x.r)
	case *qCallExpr:
		if qIsAggregate(x.name) {
			return true
		}
		for _, a := range x.args {
			if qExprHasAggregate(a) {
				return true
			}
		}
	case *qIsNullExpr:
		return qExprHasAggregate(x.x)
	}
	return false
}

func qIsAggregate(name string) bool {
	switch strings.ToUpper(name) {
	case "SUM", "COUNT", "AVG", "AVERAGE", "MIN", "MAX":
		return true
	}
	return false
}

func runQuery(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	if rows == 0 || cols == 0 {
		return cell.NewError(cell.ErrCalc)
	}
	grid := make([][]cell.CellValue, rows)
	for r := 0; r < rows; r++ {
		grid[r] = append([]cell.CellValue(nil), vals[r*cols:(r+1)*cols]...)
	}
	headersArg := -1
	if len(args) >= 3 && !argMissing(args, 2) {
		f, errv := vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		headersArg = int(math.Trunc(f))
	}
	headerRows := headersArg
	if headerRows < 0 {
		headerRows = guessQueryHeaderRows(grid)
	}
	if headerRows > rows {
		return cell.NewError(cell.ErrValue)
	}
	headerLabels := make([]string, cols)
	for c := 0; c < cols; c++ {
		headerLabels[c] = fmt.Sprintf("Col%d", c+1)
	}
	if headerRows > 0 {
		for c := 0; c < cols; c++ {
			var parts []string
			for r := 0; r < headerRows; r++ {
				v := grid[r][c]
				if v.Type == cell.TypeEmpty {
					continue
				}
				s, ec := cell.ToString(v, vm.resolve)
				if ec == cell.ErrNone && strings.TrimSpace(s) != "" {
					parts = append(parts, strings.TrimSpace(s))
				}
			}
			if len(parts) > 0 {
				headerLabels[c] = strings.Join(parts, " ")
			}
		}
	}
	dataRows := grid[headerRows:]
	queryText, errv := vm.textOf(args[1])
	if errv != nil {
		return *errv
	}
	spec, err := parseQueryText(queryText, cols, headerLabels)
	if err != nil {
		return cell.NewError(cell.ErrValue)
	}
	// Expand * / implicit select.
	var items []qSelectItem
	if !spec.hasSelect || len(spec.selectItems) == 0 {
		for i := 0; i < cols; i++ {
			items = append(items, qSelectItem{expr: &qColExpr{idx: i}})
		}
	} else {
		for _, it := range spec.selectItems {
			if it.star {
				for i := 0; i < cols; i++ {
					items = append(items, qSelectItem{expr: &qColExpr{idx: i}})
				}
			} else {
				items = append(items, it)
			}
		}
	}
	if spec.pivot != nil {
		if _, ok := spec.pivot.(*qColExpr); !ok {
			return cell.NewError(cell.ErrValue)
		}
	}
	resolve := vm.resolve

	// Filter rows with WHERE.
	filtered := make([][]cell.CellValue, 0, len(dataRows))
	for _, row := range dataRows {
		if spec.where != nil {
			w := evalQueryExpr(vm, spec.where, [][]cell.CellValue{row}, cols)
			if !qTruthy(w, resolve) {
				continue
			}
		}
		filtered = append(filtered, row)
	}

	selectHasAgg := false
	for _, it := range items {
		if qExprHasAggregate(it.expr) {
			selectHasAgg = true
			break
		}
	}
	grouped := len(spec.groupBy) > 0 || spec.pivot != nil || selectHasAgg

	var outLabels []string
	var outRows []queryResultRow

	resolveLabel := func(expr qExpr, explicit string) string {
		if explicit != "" {
			return explicit
		}
		key := qExprKey(expr)
		for _, l := range spec.labels {
			if qExprKey(l.expr) == key {
				return l.label
			}
		}
		return queryDefaultLabel(expr, headerLabels)
	}

	if !grouped {
		outLabels = make([]string, len(items))
		for i, it := range items {
			outLabels[i] = resolveLabel(it.expr, it.label)
		}
		for _, row := range filtered {
			rr := queryResultRow{vals: make([]cell.CellValue, len(items))}
			for i, it := range items {
				rr.vals[i] = evalQueryExpr(vm, it.expr, [][]cell.CellValue{row}, cols)
			}
			if len(spec.orderBy) > 0 {
				rr.order = make([]cell.CellValue, len(spec.orderBy))
				for i, o := range spec.orderBy {
					rr.order[i] = evalQueryExpr(vm, o.expr, [][]cell.CellValue{row}, cols)
				}
			}
			outRows = append(outRows, rr)
		}
		sortQueryRows(outRows, spec.orderBy, resolve)
		outRows = sliceQueryRows(outRows, spec.offset, spec.limit)
	} else if spec.pivot != nil {
		pivotIdx := spec.pivot.(*qColExpr).idx
		var groupItems []qSelectItem
		var aggItems []qSelectItem
		for _, it := range items {
			if qExprHasAggregate(it.expr) {
				aggItems = append(aggItems, it)
			} else {
				groupItems = append(groupItems, it)
			}
		}
		if len(aggItems) == 0 {
			return cell.NewError(cell.ErrValue)
		}
		groups := groupQueryRows(vm, spec.groupBy, filtered, cols)
		// Collect unique pivot values in sorted display order.
		type pivotVal struct {
			key     string
			display string
		}
		pvMap := make(map[string]string)
		for _, row := range filtered {
			v := row[pivotIdx]
			k := valueKey(v, resolve)
			if _, ok := pvMap[k]; !ok {
				s, _ := cell.ToString(v, resolve)
				pvMap[k] = s
			}
		}
		pivotVals := make([]pivotVal, 0, len(pvMap))
		for k, d := range pvMap {
			pivotVals = append(pivotVals, pivotVal{key: k, display: d})
		}
		sort.Slice(pivotVals, func(i, j int) bool {
			li, lj := strings.ToLower(pivotVals[i].display), strings.ToLower(pivotVals[j].display)
			if li != lj {
				return li < lj
			}
			return pivotVals[i].display < pivotVals[j].display
		})
		for _, it := range groupItems {
			outLabels = append(outLabels, resolveLabel(it.expr, it.label))
		}
		aggLabels := make([]string, len(aggItems))
		for i, it := range aggItems {
			aggLabels[i] = resolveLabel(it.expr, it.label)
		}
		for _, pv := range pivotVals {
			for _, al := range aggLabels {
				if pv.display == "" {
					outLabels = append(outLabels, al)
				} else if al == "" {
					outLabels = append(outLabels, pv.display)
				} else {
					outLabels = append(outLabels, al+" "+pv.display)
				}
			}
		}
		if len(pivotVals) == 0 && len(groupItems) == 0 {
			return cell.NewError(cell.ErrNA)
		}
		for _, g := range groups {
			rowsForEval := g.rows
			if len(rowsForEval) == 0 {
				rowsForEval = [][]cell.CellValue{emptyQueryRow(cols)}
			}
			rr := queryResultRow{}
			for _, it := range groupItems {
				rr.vals = append(rr.vals, evalQueryExpr(vm, it.expr, rowsForEval, cols))
			}
			for _, pv := range pivotVals {
				var subset [][]cell.CellValue
				for _, row := range g.rows {
					if valueKey(row[pivotIdx], resolve) == pv.key {
						subset = append(subset, row)
					}
				}
				for _, it := range aggItems {
					if len(subset) == 0 {
						rr.vals = append(rr.vals, cell.NewEmpty())
						continue
					}
					rr.vals = append(rr.vals, evalQueryExpr(vm, it.expr, subset, cols))
				}
			}
			if len(spec.orderBy) > 0 {
				rr.order = make([]cell.CellValue, len(spec.orderBy))
				for i, o := range spec.orderBy {
					rr.order[i] = evalQueryExpr(vm, o.expr, rowsForEval, cols)
				}
			}
			outRows = append(outRows, rr)
		}
		sortQueryRows(outRows, spec.orderBy, resolve)
		outRows = sliceQueryRows(outRows, spec.offset, spec.limit)
	} else {
		outLabels = make([]string, len(items))
		for i, it := range items {
			outLabels[i] = resolveLabel(it.expr, it.label)
		}
		groups := groupQueryRows(vm, spec.groupBy, filtered, cols)
		if len(spec.groupBy) == 0 && len(groups) == 0 && selectHasAgg {
			groups = append(groups, queryGroup{rows: nil})
		}
		for _, g := range groups {
			rowsForEval := g.rows
			if len(rowsForEval) == 0 {
				rowsForEval = [][]cell.CellValue{emptyQueryRow(cols)}
			}
			rr := queryResultRow{vals: make([]cell.CellValue, len(items))}
			for i, it := range items {
				rr.vals[i] = evalQueryExpr(vm, it.expr, rowsForEval, cols)
			}
			if len(spec.orderBy) > 0 {
				rr.order = make([]cell.CellValue, len(spec.orderBy))
				for i, o := range spec.orderBy {
					rr.order[i] = evalQueryExpr(vm, o.expr, rowsForEval, cols)
				}
			}
			outRows = append(outRows, rr)
		}
		sortQueryRows(outRows, spec.orderBy, resolve)
		outRows = sliceQueryRows(outRows, spec.offset, spec.limit)
	}

	if len(outRows) == 0 {
		return cell.NewError(cell.ErrNA)
	}
	if len(outLabels) == 0 {
		return cell.NewError(cell.ErrValue)
	}
	totalRows := len(outRows) + 1
	totalCols := len(outLabels)
	if errv := vm.matrixLimits(totalRows, totalCols); errv != nil {
		return *errv
	}
	data := make([]cell.CellValue, totalRows*totalCols)
	for c, label := range outLabels {
		data[c] = vm.strResult(label)
		if data[c].Type == cell.TypeError {
			return data[c]
		}
	}
	for r, rr := range outRows {
		if len(rr.vals) != totalCols {
			return cell.NewError(cell.ErrValue)
		}
		copy(data[(r+1)*totalCols:(r+2)*totalCols], rr.vals)
	}
	return vm.newArray(totalRows, totalCols, data)
}

type queryGroup struct {
	rows [][]cell.CellValue
}

func groupQueryRows(vm *VM, groupBy []qExpr, rows [][]cell.CellValue, width int) []queryGroup {
	if len(groupBy) == 0 {
		if len(rows) == 0 {
			return nil
		}
		return []queryGroup{{rows: rows}}
	}
	var groups []queryGroup
	idx := make(map[string]int)
	for _, row := range rows {
		var kb strings.Builder
		for _, g := range groupBy {
			v := evalQueryExpr(vm, g, [][]cell.CellValue{row}, width)
			kb.WriteString(valueKey(v, vm.resolve))
			kb.WriteByte('\x1f')
		}
		key := kb.String()
		gi, ok := idx[key]
		if !ok {
			gi = len(groups)
			idx[key] = gi
			groups = append(groups, queryGroup{})
		}
		groups[gi].rows = append(groups[gi].rows, row)
	}
	return groups
}

func emptyQueryRow(width int) []cell.CellValue {
	row := make([]cell.CellValue, width)
	for i := range row {
		row[i] = cell.NewEmpty()
	}
	return row
}

func sortQueryRows(rows []queryResultRow, order []qOrderItem, resolve cell.StringResolver) {
	if len(order) == 0 {
		return
	}
	sort.SliceStable(rows, func(i, j int) bool {
		for k, o := range order {
			cmp := sortCompare(rows[i].order[k], rows[j].order[k], resolve)
			if cmp != 0 {
				if o.desc {
					return cmp > 0
				}
				return cmp < 0
			}
		}
		return false
	})
}

// queryResultRow is shared by sortQueryRows and the runQuery local builders.
type queryResultRow struct {
	vals  []cell.CellValue
	order []cell.CellValue
}

func sliceQueryRows(rows []queryResultRow, offset, limit int) []queryResultRow {
	if offset > 0 {
		if offset >= len(rows) {
			return nil
		}
		rows = rows[offset:]
	}
	if limit >= 0 && limit < len(rows) {
		rows = rows[:limit]
	}
	return rows
}

func guessQueryHeaderRows(grid [][]cell.CellValue) int {
	if len(grid) < 2 || len(grid[0]) == 0 {
		return 0
	}
	sawString := false
	for _, v := range grid[0] {
		switch v.Type {
		case cell.TypeString:
			if v.Handle != 0 {
				sawString = true
			}
		case cell.TypeEmpty:
		default:
			return 0
		}
	}
	if sawString {
		return 1
	}
	return 0
}

func queryDefaultLabel(expr qExpr, headers []string) string {
	switch x := expr.(type) {
	case *qColExpr:
		if x.idx >= 0 && x.idx < len(headers) && headers[x.idx] != "" {
			return headers[x.idx]
		}
		return fmt.Sprintf("Col%d", x.idx+1)
	case *qLitExpr:
		if x.isStr {
			return x.str
		}
		if x.val.Type == cell.TypeNumber {
			return cell.FormatGeneral(x.val.Num)
		}
		if x.val.Type == cell.TypeBool {
			if x.val.Bool {
				return "TRUE"
			}
			return "FALSE"
		}
		return "null"
	case *qUnaryExpr:
		return x.op + queryDefaultLabel(x.x, headers)
	case *qBinaryExpr:
		return queryDefaultLabel(x.l, headers) + " " + x.op + " " + queryDefaultLabel(x.r, headers)
	case *qCallExpr:
		lower := strings.ToLower(x.name)
		if qIsAggregate(x.name) {
			if x.star {
				return lower + " *"
			}
			parts := make([]string, len(x.args))
			for i, a := range x.args {
				parts[i] = queryDefaultLabel(a, headers)
			}
			return lower + " " + strings.Join(parts, ", ")
		}
		parts := make([]string, len(x.args))
		for i, a := range x.args {
			parts[i] = queryDefaultLabel(a, headers)
		}
		return lower + "(" + strings.Join(parts, ", ") + ")"
	case *qIsNullExpr:
		if x.not {
			return queryDefaultLabel(x.x, headers) + " is not null"
		}
		return queryDefaultLabel(x.x, headers) + " is null"
	}
	return ""
}

func qTruthy(v cell.CellValue, resolve cell.StringResolver) bool {
	if v.Type == cell.TypeError {
		return false
	}
	if v.Type == cell.TypeEmpty {
		return false
	}
	b, ec := cell.ToBool(v, resolve)
	return ec == cell.ErrNone && b
}

func evalQueryExpr(vm *VM, expr qExpr, rows [][]cell.CellValue, width int) cell.CellValue {
	if expr == nil {
		return cell.NewEmpty()
	}
	row := func() []cell.CellValue {
		if len(rows) == 0 {
			return nil
		}
		return rows[0]
	}
	switch x := expr.(type) {
	case *qColExpr:
		r := row()
		if x.idx < 0 || x.idx >= len(r) {
			return cell.NewEmpty()
		}
		return r[x.idx]
	case *qLitExpr:
		if x.isStr {
			return vm.strResult(x.str)
		}
		return x.val
	case *qUnaryExpr:
		v := evalQueryExpr(vm, x.x, rows, width)
		switch x.op {
		case "+":
			return v
		case "-":
			if v.Type == cell.TypeError {
				return v
			}
			f, ec := cell.ToNumber(v, vm.resolve)
			if ec != cell.ErrNone {
				return cell.NewError(ec)
			}
			return cell.NewNumber(-f)
		case "NOT":
			return cell.NewBool(!qTruthy(v, vm.resolve))
		}
		return cell.NewError(cell.ErrValue)
	case *qIsNullExpr:
		v := evalQueryExpr(vm, x.x, rows, width)
		isNull := v.Type == cell.TypeEmpty || (v.Type == cell.TypeString && vm.resolve(v.Handle) == "")
		if x.not {
			return cell.NewBool(!isNull)
		}
		return cell.NewBool(isNull)
	case *qBinaryExpr:
		if x.op == "AND" || x.op == "OR" {
			l := evalQueryExpr(vm, x.l, rows, width)
			r := evalQueryExpr(vm, x.r, rows, width)
			lb, rb := qTruthy(l, vm.resolve), qTruthy(r, vm.resolve)
			if x.op == "AND" {
				return cell.NewBool(lb && rb)
			}
			return cell.NewBool(lb || rb)
		}
		l := evalQueryExpr(vm, x.l, rows, width)
		r := evalQueryExpr(vm, x.r, rows, width)
		if l.Type == cell.TypeError {
			return l
		}
		if r.Type == cell.TypeError {
			return r
		}
		switch x.op {
		case "+", "-", "*", "/", "%":
			lf, ec := cell.ToNumber(l, vm.resolve)
			if ec != cell.ErrNone {
				return cell.NewError(ec)
			}
			rf, ec := cell.ToNumber(r, vm.resolve)
			if ec != cell.ErrNone {
				return cell.NewError(ec)
			}
			switch x.op {
			case "+":
				return cell.NewNumber(lf + rf)
			case "-":
				return cell.NewNumber(lf - rf)
			case "*":
				return cell.NewNumber(lf * rf)
			case "/":
				if rf == 0 {
					return cell.NewError(cell.ErrDiv0)
				}
				return cell.NewNumber(lf / rf)
			case "%":
				if rf == 0 {
					return cell.NewError(cell.ErrDiv0)
				}
				return cell.NewNumber(math.Mod(lf, rf))
			}
		case "CONTAINS", "STARTSWITH", "ENDSWITH":
			ls, ec := cell.ToString(l, vm.resolve)
			if ec != cell.ErrNone {
				return cell.NewError(ec)
			}
			rs, ec := cell.ToString(r, vm.resolve)
			if ec != cell.ErrNone {
				return cell.NewError(ec)
			}
			ls, rs = strings.ToLower(ls), strings.ToLower(rs)
			switch x.op {
			case "CONTAINS":
				return cell.NewBool(strings.Contains(ls, rs))
			case "STARTSWITH":
				return cell.NewBool(strings.HasPrefix(ls, rs))
			case "ENDSWITH":
				return cell.NewBool(strings.HasSuffix(ls, rs))
			}
		case "MATCHES":
			ls, ec := cell.ToString(l, vm.resolve)
			if ec != cell.ErrNone {
				return cell.NewError(ec)
			}
			rs, ec := cell.ToString(r, vm.resolve)
			if ec != cell.ErrNone {
				return cell.NewError(ec)
			}
			re, err := regexp.Compile(rs)
			if err != nil {
				return cell.NewBool(false)
			}
			return cell.NewBool(re.MatchString(ls))
		case "=", "<>", "<", "<=", ">", ">=":
			if qIsNullCell(l, vm.resolve) || qIsNullCell(r, vm.resolve) {
				return cell.NewBool(false)
			}
			cmp, ok := qCompareValues(l, r, vm.resolve)
			if !ok {
				return cell.NewBool(false)
			}
			switch x.op {
			case "=":
				return cell.NewBool(cmp == 0)
			case "<>":
				return cell.NewBool(cmp != 0)
			case "<":
				return cell.NewBool(cmp < 0)
			case "<=":
				return cell.NewBool(cmp <= 0)
			case ">":
				return cell.NewBool(cmp > 0)
			case ">=":
				return cell.NewBool(cmp >= 0)
			}
		}
		return cell.NewError(cell.ErrValue)
	case *qCallExpr:
		if qIsAggregate(x.name) {
			return evalQueryAggregate(vm, x, rows, width)
		}
		return evalQueryScalarCall(vm, x, rows, width)
	}
	return cell.NewError(cell.ErrValue)
}

func qIsNullCell(v cell.CellValue, resolve cell.StringResolver) bool {
	return v.Type == cell.TypeEmpty || (v.Type == cell.TypeString && resolve(v.Handle) == "")
}

func qCompareValues(a, b cell.CellValue, resolve cell.StringResolver) (int, bool) {
	if a.Type == cell.TypeNumber && b.Type == cell.TypeNumber {
		switch {
		case a.Num < b.Num:
			return -1, true
		case a.Num > b.Num:
			return 1, true
		default:
			return 0, true
		}
	}
	if a.Type == cell.TypeString && b.Type == cell.TypeString {
		return strings.Compare(resolve(a.Handle), resolve(b.Handle)), true
	}
	if a.Type == cell.TypeBool && b.Type == cell.TypeBool {
		ba, bb := 0, 0
		if a.Bool {
			ba = 1
		}
		if b.Bool {
			bb = 1
		}
		return ba - bb, true
	}
	return 0, false
}

func evalQueryAggregate(vm *VM, call *qCallExpr, rows [][]cell.CellValue, width int) cell.CellValue {
	name := strings.ToUpper(call.name)
	if name == "COUNT" && call.star {
		return cell.NewNumber(float64(len(rows)))
	}
	if len(call.args) != 1 {
		return cell.NewError(cell.ErrValue)
	}
	arg := call.args[0]
	switch name {
	case "COUNT":
		n := 0
		for _, row := range rows {
			v := evalQueryExpr(vm, arg, [][]cell.CellValue{row}, width)
			if v.Type == cell.TypeError {
				continue
			}
			if !qIsNullCell(v, vm.resolve) {
				n++
			}
		}
		return cell.NewNumber(float64(n))
	case "SUM", "AVG", "AVERAGE":
		sum, n := 0.0, 0
		for _, row := range rows {
			v := evalQueryExpr(vm, arg, [][]cell.CellValue{row}, width)
			if v.Type == cell.TypeError {
				return v
			}
			if v.Type == cell.TypeNumber {
				sum += v.Num
				n++
				continue
			}
			if v.Type != cell.TypeEmpty {
				if f, ec := cell.ToNumber(v, vm.resolve); ec == cell.ErrNone {
					sum += f
					n++
				}
			}
		}
		if name == "SUM" {
			return cell.NewNumber(sum)
		}
		if n == 0 {
			return cell.NewError(cell.ErrDiv0)
		}
		return cell.NewNumber(sum / float64(n))
	case "MIN", "MAX":
		var best cell.CellValue
		has := false
		for _, row := range rows {
			v := evalQueryExpr(vm, arg, [][]cell.CellValue{row}, width)
			if v.Type == cell.TypeError {
				return v
			}
			if qIsNullCell(v, vm.resolve) {
				continue
			}
			if !has {
				best, has = v, true
				continue
			}
			cmp, ok := qCompareValues(v, best, vm.resolve)
			if !ok {
				continue
			}
			if (name == "MIN" && cmp < 0) || (name == "MAX" && cmp > 0) {
				best = v
			}
		}
		if !has {
			return cell.NewEmpty()
		}
		return best
	}
	return cell.NewError(cell.ErrValue)
}

func evalQueryScalarCall(vm *VM, call *qCallExpr, rows [][]cell.CellValue, width int) cell.CellValue {
	ev := func(i int) cell.CellValue {
		if i >= len(call.args) {
			return cell.NewEmpty()
		}
		return evalQueryExpr(vm, call.args[i], rows, width)
	}
	strArg := func(i int) (string, cell.CellValue, bool) {
		v := ev(i)
		if v.Type == cell.TypeError {
			return "", v, false
		}
		s, ec := cell.ToString(v, vm.resolve)
		if ec != cell.ErrNone {
			return "", cell.NewError(ec), false
		}
		return s, cell.CellValue{}, true
	}
	numArg := func(i int) (float64, cell.CellValue, bool) {
		v := ev(i)
		if v.Type == cell.TypeError {
			return 0, v, false
		}
		f, ec := cell.ToNumber(v, vm.resolve)
		if ec != cell.ErrNone {
			return 0, cell.NewError(ec), false
		}
		return f, cell.CellValue{}, true
	}
	switch strings.ToUpper(call.name) {
	case "UPPER":
		s, bad, ok := strArg(0)
		if !ok {
			return bad
		}
		return vm.strResult(strings.ToUpper(s))
	case "LOWER":
		s, bad, ok := strArg(0)
		if !ok {
			return bad
		}
		return vm.strResult(strings.ToLower(s))
	case "CONCAT":
		var b strings.Builder
		for i := range call.args {
			s, bad, ok := strArg(i)
			if !ok {
				return bad
			}
			b.WriteString(s)
		}
		return vm.strResult(b.String())
	case "LENGTH":
		s, bad, ok := strArg(0)
		if !ok {
			return bad
		}
		return cell.NewNumber(float64(utf16Len(s)))
	case "ABS":
		f, bad, ok := numArg(0)
		if !ok {
			return bad
		}
		return cell.NewNumber(math.Abs(f))
	case "ROUND":
		f, bad, ok := numArg(0)
		if !ok {
			return bad
		}
		digits := 0.0
		if len(call.args) >= 2 {
			d, bad, ok := numArg(1)
			if !ok {
				return bad
			}
			digits = d
		}
		mul := math.Pow(10, math.Trunc(digits))
		return cell.NewNumber(math.Round(f*mul) / mul)
	case "FLOOR":
		f, bad, ok := numArg(0)
		if !ok {
			return bad
		}
		return cell.NewNumber(math.Floor(f))
	case "CEIL", "CEILING":
		f, bad, ok := numArg(0)
		if !ok {
			return bad
		}
		return cell.NewNumber(math.Ceil(f))
	case "SQRT":
		f, bad, ok := numArg(0)
		if !ok {
			return bad
		}
		if f < 0 {
			return cell.NewError(cell.ErrNum)
		}
		return cell.NewNumber(math.Sqrt(f))
	case "POW":
		a, bad, ok := numArg(0)
		if !ok {
			return bad
		}
		b, bad, ok := numArg(1)
		if !ok {
			return bad
		}
		return cell.NewNumber(math.Pow(a, b))
	case "LOG":
		f, bad, ok := numArg(0)
		if !ok {
			return bad
		}
		if f <= 0 {
			return cell.NewError(cell.ErrNum)
		}
		return cell.NewNumber(math.Log10(f))
	case "LN":
		f, bad, ok := numArg(0)
		if !ok {
			return bad
		}
		if f <= 0 {
			return cell.NewError(cell.ErrNum)
		}
		return cell.NewNumber(math.Log(f))
	case "EXP":
		f, bad, ok := numArg(0)
		if !ok {
			return bad
		}
		return cell.NewNumber(math.Exp(f))
	case "YEAR", "MONTH", "DAY":
		f, bad, ok := numArg(0)
		if !ok {
			return bad
		}
		y, m, d, code := cell.SerialToDateSys(vm.dateSystem, f)
		if code != cell.ErrNone {
			return cell.NewError(code)
		}
		switch strings.ToUpper(call.name) {
		case "YEAR":
			return cell.NewNumber(float64(y))
		case "MONTH":
			return cell.NewNumber(float64(m))
		default:
			return cell.NewNumber(float64(d))
		}
	case "TO_TEXT":
		v := ev(0)
		if v.Type == cell.TypeError {
			return v
		}
		s, ec := cell.ToString(v, vm.resolve)
		if ec != cell.ErrNone {
			return cell.NewError(ec)
		}
		return vm.strResult(s)
	case "TO_DATE", "TO_PURE_NUMBER":
		return ev(0)
	}
	return cell.NewError(cell.ErrValue)
}
