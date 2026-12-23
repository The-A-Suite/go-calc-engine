package formula

import (
	"encoding/xml"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

func builtinWebService(vm *VM, args []Value) cell.CellValue {
	return externalCall(vm, args, "WEBSERVICE")
}

func builtinEncodeURL(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&0x0f])
		}
	}
	return vm.strResult(b.String())
}

func builtinPhonetic(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	r := vm.phonetic
	if r == nil {
		if ext, ok := vm.external.(PhoneticResolver); ok {
			r = ext
		}
	}
	if r != nil {
		if out, ok := r.ResolvePhonetic(s); ok {
			return vm.strResult(out)
		}
	}
	return vm.strResult(s)
}

func builtinASCText(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\u3000':
			b.WriteByte(' ')
		case r >= '\uFF01' && r <= '\uFF5E':
			b.WriteRune(r - 0xFEE0)
		default:
			b.WriteRune(r)
		}
	}
	return vm.strResult(b.String())
}

func builtinDBCSText(vm *VM, args []Value) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == ' ':
			b.WriteRune('\u3000')
		case r >= '\u0021' && r <= '\u007E':
			b.WriteRune(r + 0xFEE0)
		default:
			b.WriteRune(r)
		}
	}
	return vm.strResult(b.String())
}

// Byte-oriented variants count double-byte characters as two bytes in DBCS
// locales (ja/zh/ko) and otherwise behave like their character counterparts.
func (vm *VM) isDBCS() bool {
	lc := strings.ToLower(vm.inputLocale.CaseLocale)
	return strings.HasPrefix(lc, "ja") || strings.HasPrefix(lc, "zh") || strings.HasPrefix(lc, "ko")
}

func dbcsRuneBytes(r rune) int {
	if r < 0x80 || (r >= 0xFF61 && r <= 0xFF9F) {
		return 1
	}
	return 2
}

func dbcsPrefixBytes(rs []rune) []int {
	pre := make([]int, len(rs)+1)
	for i, r := range rs {
		pre[i+1] = pre[i] + dbcsRuneBytes(r)
	}
	return pre
}

func builtinLenB(vm *VM, args []Value) cell.CellValue {
	if !vm.isDBCS() {
		return builtinLen(vm, args)
	}
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	pre := dbcsPrefixBytes([]rune(s))
	return cell.NewNumber(float64(pre[len(pre)-1]))
}

func builtinLeftB(vm *VM, args []Value) cell.CellValue {
	if !vm.isDBCS() {
		return builtinLeft(vm, args)
	}
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	n := 1
	if len(args) >= 2 {
		f, errv := vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
		n = int(math.Trunc(f))
	}
	if n < 0 {
		return cell.NewError(cell.ErrValue)
	}
	rs := []rune(s)
	pre := dbcsPrefixBytes(rs)
	idx := 0
	for idx < len(rs) && pre[idx+1] <= n {
		idx++
	}
	return vm.strResult(string(rs[:idx]))
}

func builtinRightB(vm *VM, args []Value) cell.CellValue {
	if !vm.isDBCS() {
		return builtinRight(vm, args)
	}
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	n := 1
	if len(args) >= 2 {
		f, errv := vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
		n = int(math.Trunc(f))
	}
	if n < 0 {
		return cell.NewError(cell.ErrValue)
	}
	rs := []rune(s)
	pre := dbcsPrefixBytes(rs)
	if n >= pre[len(rs)] {
		return vm.strResult(s)
	}
	idx := len(rs)
	for idx > 0 && dbcsRuneBytes(rs[idx-1]) <= n {
		n -= dbcsRuneBytes(rs[idx-1])
		idx--
	}
	return vm.strResult(string(rs[idx:]))
}

func builtinMidB(vm *VM, args []Value) cell.CellValue {
	if !vm.isDBCS() {
		return builtinMid(vm, args)
	}
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	fs, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	fl, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	start := int(math.Trunc(fs))
	n := int(math.Trunc(fl))
	if start < 1 || n < 0 {
		return cell.NewError(cell.ErrValue)
	}
	rs := []rune(s)
	pre := dbcsPrefixBytes(rs)
	startByte := start - 1
	endByte := startByte + n
	var out []rune
	for i, r := range rs {
		rsB, reB := pre[i], pre[i+1]
		if reB <= startByte {
			continue
		}
		if rsB >= endByte {
			break
		}
		if rsB >= startByte && reB <= endByte {
			out = append(out, r)
		}
	}
	return vm.strResult(string(out))
}

func builtinReplaceB(vm *VM, args []Value) cell.CellValue {
	if !vm.isDBCS() {
		return builtinReplace(vm, args)
	}
	old, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	fs, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	fl, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	neu, errv := vm.textOf(args[3])
	if errv != nil {
		return *errv
	}
	start := int(math.Trunc(fs))
	n := int(math.Trunc(fl))
	if start < 1 || n < 0 {
		return cell.NewError(cell.ErrValue)
	}
	rs := []rune(old)
	pre := dbcsPrefixBytes(rs)
	startByte := start - 1
	endByte := startByte + n
	var prefix, suffix []rune
	for i, r := range rs {
		rsB, reB := pre[i], pre[i+1]
		if reB <= startByte {
			prefix = append(prefix, r)
		} else if rsB >= endByte {
			suffix = append(suffix, r)
		}
	}
	return vm.strResult(string(prefix) + neu + string(suffix))
}

func builtinFindB(vm *VM, args []Value) cell.CellValue {
	if !vm.isDBCS() {
		return builtinFind(vm, args)
	}
	needle, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	hay, errv := vm.textOf(args[1])
	if errv != nil {
		return *errv
	}
	start := 1
	if len(args) >= 3 {
		f, errv := vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		start = int(math.Trunc(f))
	}
	rs := []rune(hay)
	pre := dbcsPrefixBytes(rs)
	total := pre[len(rs)]
	if start < 1 || start > total {
		if start == 1 && total == 0 && needle == "" {
			return cell.NewNumber(1)
		}
		return cell.NewError(cell.ErrValue)
	}
	from := 0
	for from < len(rs) && pre[from] < start-1 {
		from++
	}
	nr := []rune(needle)
	for i := from; i+len(nr) <= len(rs); i++ {
		match := true
		for j := range nr {
			if rs[i+j] != nr[j] {
				match = false
				break
			}
		}
		if match {
			return cell.NewNumber(float64(pre[i] + 1))
		}
	}
	return cell.NewError(cell.ErrValue)
}

func builtinSearchB(vm *VM, args []Value) cell.CellValue {
	if !vm.isDBCS() {
		return builtinSearch(vm, args)
	}
	needle, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	hay, errv := vm.textOf(args[1])
	if errv != nil {
		return *errv
	}
	start := 1
	if len(args) >= 3 {
		f, errv := vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		start = int(math.Trunc(f))
	}
	rs := []rune(hay)
	pre := dbcsPrefixBytes(rs)
	total := pre[len(rs)]
	if start < 1 || start > total {
		if start == 1 && total == 0 && needle == "" {
			return cell.NewNumber(1)
		}
		return cell.NewError(cell.ErrValue)
	}
	from := 0
	for from < len(rs) && pre[from] < start-1 {
		from++
	}
	for i := from; i <= len(rs); i++ {
		if wildcardPrefix(needle, string(rs[i:])) {
			return cell.NewNumber(float64(pre[i] + 1))
		}
	}
	return cell.NewError(cell.ErrValue)
}

var thaiDigits = []string{"ศูนย์", "หนึ่ง", "สอง", "สาม", "สี่", "ห้า", "หก", "เจ็ด", "แปด", "เก้า"}
var thaiPositions = []string{"", "สิบ", "ร้อย", "พัน", "หมื่น", "แสน"}

func thaiGroupText(n int) string {
	if n == 0 {
		return ""
	}
	digits := make([]int, 0, 6)
	for n > 0 {
		digits = append(digits, n%10)
		n /= 10
	}
	var b strings.Builder
	for pos, d := range slices.Backward(digits) {
		if d == 0 {
			continue
		}
		switch pos {
		case 0:
			if d == 1 && len(digits) > 1 {
				b.WriteString("เอ็ด")
			} else {
				b.WriteString(thaiDigits[d])
			}
		case 1:
			switch d {
			case 1:
				b.WriteString("สิบ")
			case 2:
				b.WriteString("ยี่สิบ")
			default:
				b.WriteString(thaiDigits[d])
				b.WriteString("สิบ")
			}
		default:
			b.WriteString(thaiDigits[d])
			b.WriteString(thaiPositions[pos])
		}
	}
	return b.String()
}

func thaiIntegerText(n int64) string {
	if n == 0 {
		return thaiDigits[0]
	}
	var groups []int64
	for n > 0 {
		groups = append(groups, n%1000000)
		n /= 1000000
	}
	var b strings.Builder
	for i, g := range slices.Backward(groups) {
		if g == 0 {
			continue
		}
		if i > 0 {
			b.WriteString(thaiGroupText(int(g)))
			b.WriteString("ล้าน")
		} else {
			b.WriteString(thaiGroupText(int(g)))
		}
	}
	return b.String()
}

func builtinBahtText(vm *VM, args []Value) cell.CellValue {
	num, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if math.IsNaN(num) || math.IsInf(num, 0) || math.Abs(num) >= 1e15 {
		return cell.NewError(cell.ErrNum)
	}
	negative := num < 0
	if negative {
		num = -num
	}
	totalSatang := int64(math.Round(num * 100))
	baht := totalSatang / 100
	satang := totalSatang % 100
	var b strings.Builder
	if negative && totalSatang != 0 {
		b.WriteString("ลบ")
	}
	b.WriteString(thaiIntegerText(baht))
	b.WriteString("บาท")
	if satang == 0 {
		b.WriteString("ถ้วน")
	} else {
		b.WriteString(thaiGroupText(int(satang)))
		b.WriteString("สตางค์")
	}
	return vm.strResult(b.String())
}

// ---------------------------------------------------------------------------
// FILTERXML (XML + practical XPath subset)
// ---------------------------------------------------------------------------

const (
	maxFilterXMLBytes      = 1 << 20
	maxFilterXMLXPathBytes = 16 << 10
	maxFilterXMLNodes      = 100_000
	maxFilterXMLDepth      = 256
)

type fxNode struct {
	name     string
	attrs    map[string]string
	children []*fxNode
	text     strings.Builder
	parent   *fxNode
}

func localXMLName(name string) string {
	if _, after, ok := strings.Cut(name, ":"); ok {
		return after
	}
	return name
}

func parseXMLTree(s string) (*fxNode, bool) {
	if len(s) > maxFilterXMLBytes {
		return nil, false
	}
	dec := xml.NewDecoder(strings.NewReader(s))
	var root *fxNode
	var stack []*fxNode
	nodes := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false
		}
		switch t := tok.(type) {
		case xml.StartElement:
			nodes++
			if nodes > maxFilterXMLNodes || len(stack)+1 > maxFilterXMLDepth {
				return nil, false
			}
			n := &fxNode{name: localXMLName(t.Name.Local), attrs: make(map[string]string)}
			for _, a := range t.Attr {
				n.attrs[localXMLName(a.Name.Local)] = a.Value
			}
			if len(stack) == 0 {
				if root != nil {
					return nil, false
				}
				root = n
			} else {
				p := stack[len(stack)-1]
				n.parent = p
				p.children = append(p.children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, false
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write([]byte(t))
			}
		}
	}
	if root == nil {
		return nil, false
	}
	return root, true
}

func fxTextContent(n *fxNode) string {
	var b strings.Builder
	var walk func(*fxNode)
	walk = func(x *fxNode) {
		b.WriteString(x.text.String())
		for _, c := range x.children {
			walk(c)
		}
	}
	walk(n)
	return strings.TrimSpace(b.String())
}

func fxDescendants(nodes []*fxNode) []*fxNode {
	var out []*fxNode
	var walk func(*fxNode)
	walk = func(n *fxNode) {
		out = append(out, n)
		for _, c := range n.children {
			walk(c)
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	return out
}

type fxStep struct {
	desc bool
	name string
	attr string
	text bool
	pred []string
}

func parseFXPath(path string) ([]fxStep, bool, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, false, false
	}
	absolute := false
	if strings.HasPrefix(path, "/") {
		absolute = true
	}
	var steps []fxStep
	i := 0
	first := true
	for i < len(path) {
		desc := false
		if strings.HasPrefix(path[i:], "//") {
			desc = true
			i += 2
		} else if path[i] == '/' {
			i++
		} else if !first {
			return nil, false, false
		}
		if i >= len(path) {
			return nil, false, false
		}
		start := i
		for i < len(path) && path[i] != '/' && path[i] != '[' {
			i++
		}
		token := strings.TrimSpace(path[start:i])
		if token == "" {
			return nil, false, false
		}
		step := fxStep{desc: desc}
		switch {
		case strings.HasPrefix(token, "@"):
			step.attr = strings.TrimPrefix(token, "@")
		case token == "text()":
			step.text = true
		case token == "node()":
			step.name = "*"
		default:
			step.name = token
		}
		for i < len(path) && path[i] == '[' {
			depth := 0
			pstart := i + 1
			j := i
			var quote byte
			for j < len(path) {
				ch := path[j]
				if quote != 0 {
					if ch == quote {
						quote = 0
					}
					j++
					continue
				}
				switch ch {
				case '\'', '"':
					quote = ch
				case '[':
					depth++
				case ']':
					depth--
				}
				if depth == 0 && ch == ']' {
					break
				}
				j++
			}
			if j >= len(path) {
				return nil, false, false
			}
			step.pred = append(step.pred, strings.TrimSpace(path[pstart:j]))
			i = j + 1
		}
		steps = append(steps, step)
		first = false
	}
	return steps, absolute, true
}

func fxNameMatches(node *fxNode, name string) bool {
	if name == "*" {
		return true
	}
	return localXMLName(name) == node.name
}

func applyFXPredicates(nodes []*fxNode, preds []string) []*fxNode {
	cur := nodes
	for _, p := range preds {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if p == "last()" {
			if len(cur) > 0 {
				cur = cur[len(cur)-1:]
			} else {
				cur = nil
			}
			continue
		}
		if n, err := strconv.Atoi(p); err == nil {
			if n >= 1 && n <= len(cur) {
				cur = cur[n-1 : n]
			} else {
				cur = nil
			}
			continue
		}
		var next []*fxNode
		size := len(cur)
		for i, n := range cur {
			if fxEvalPredicate(n, p, i+1, size) {
				next = append(next, n)
			}
		}
		cur = next
	}
	return cur
}

func fxStripOuterParens(s string) string {
	for {
		s = strings.TrimSpace(s)
		if len(s) < 2 || s[0] != '(' || s[len(s)-1] != ')' {
			return s
		}
		depth := 0
		var quote byte
		balanced := true
		for i := 0; i < len(s); i++ {
			c := s[i]
			if quote != 0 {
				if c == quote {
					quote = 0
				}
				continue
			}
			switch c {
			case '\'', '"':
				quote = c
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 && i < len(s)-1 {
					balanced = false
				}
			}
			if !balanced {
				break
			}
		}
		if !balanced || depth != 0 || quote != 0 {
			return s
		}
		s = s[1 : len(s)-1]
	}
}

func fxSplitTopLevelKeyword(s, keyword string) []string {
	var parts []string
	depthParen, depthBracket := 0, 0
	var quote byte
	start := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"':
			quote = ch
		case '(':
			depthParen++
		case ')':
			if depthParen > 0 {
				depthParen--
			}
		case '[':
			depthBracket++
		case ']':
			if depthBracket > 0 {
				depthBracket--
			}
		}
		if depthParen != 0 || depthBracket != 0 || quote != 0 {
			continue
		}
		if i+len(keyword) > len(s) || !strings.EqualFold(s[i:i+len(keyword)], keyword) {
			continue
		}
		prevOK := i == 0 || s[i-1] == ' ' || s[i-1] == '\t'
		nextIdx := i + len(keyword)
		nextOK := nextIdx == len(s) || s[nextIdx] == ' ' || s[nextIdx] == '\t'
		if prevOK && nextOK {
			parts = append(parts, strings.TrimSpace(s[start:i]))
			start = nextIdx
			i = nextIdx - 1
		}
	}
	if len(parts) == 0 {
		return []string{s}
	}
	parts = append(parts, strings.TrimSpace(s[start:]))
	return parts
}

func fxCallArgs(expr, name string) ([]string, bool) {
	expr = strings.TrimSpace(expr)
	prefix := name + "("
	if len(expr) <= len(prefix) || !strings.EqualFold(expr[:len(prefix)], prefix) || expr[len(expr)-1] != ')' {
		return nil, false
	}
	inner := expr[len(prefix) : len(expr)-1]
	depth := 0
	var quote byte
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return nil, false
			}
			depth--
		}
	}
	if depth != 0 || quote != 0 {
		return nil, false
	}
	var args []string
	start := 0
	depth, quote = 0, 0
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				args = append(args, strings.TrimSpace(inner[start:i]))
				start = i + 1
			}
		}
	}
	args = append(args, strings.TrimSpace(inner[start:]))
	return args, true
}

func fxSplitComparison(expr string) (lhs, op, rhs string, ok bool) {
	depth := 0
	var quote byte
	for i := 0; i < len(expr); i++ {
		c := expr[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case '!', '<', '>', '=':
			if depth != 0 {
				continue
			}
			if c == '!' {
				if i+1 < len(expr) && expr[i+1] == '=' {
					return strings.TrimSpace(expr[:i]), "!=", strings.TrimSpace(expr[i+2:]), true
				}
				continue
			}
			if c == '=' {
				return strings.TrimSpace(expr[:i]), "=", strings.TrimSpace(expr[i+1:]), true
			}
			opText := string(c)
			next := i + 1
			if next < len(expr) && expr[next] == '=' {
				opText += "="
				next++
			}
			return strings.TrimSpace(expr[:i]), opText, strings.TrimSpace(expr[next:]), true
		}
	}
	return "", "", "", false
}

func fxOperandValues(n *fxNode, expr string, pos, size int) []string {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil
	}
	if len(expr) >= 2 && ((expr[0] == '\'' && expr[len(expr)-1] == '\'') || (expr[0] == '"' && expr[len(expr)-1] == '"')) {
		return []string{expr[1 : len(expr)-1]}
	}
	switch expr {
	case ".":
		return []string{fxTextContent(n)}
	case "text()":
		return []string{fxTextContent(n)}
	case "position()":
		return []string{strconv.Itoa(pos)}
	case "last()":
		return []string{strconv.Itoa(size)}
	}
	if strings.HasPrefix(expr, "@") {
		if v, ok := n.attrs[strings.TrimSpace(expr[1:])]; ok {
			return []string{v}
		}
		return nil
	}
	if _, err := strconv.ParseFloat(expr, 64); err == nil {
		return []string{expr}
	}
	if args, ok := fxCallArgs(expr, "string"); ok && len(args) == 1 {
		return fxOperandValues(n, args[0], pos, size)
	}
	if args, ok := fxCallArgs(expr, "normalize-space"); ok && len(args) == 1 {
		vals := fxOperandValues(n, args[0], pos, size)
		for i := range vals {
			vals[i] = strings.Join(strings.Fields(vals[i]), " ")
		}
		return vals
	}
	return fxPathValues(n, expr)
}

func fxPathValues(n *fxNode, path string) []string {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	nodes := []*fxNode{n}
	desc := false
	switch {
	case strings.HasPrefix(path, ".//"):
		desc = true
		path = path[3:]
	case strings.HasPrefix(path, "//"):
		desc = true
		path = path[2:]
	case strings.HasPrefix(path, "./"):
		path = path[2:]
	}
	segs := strings.Split(path, "/")
	for _, seg := range segs {
		seg = strings.TrimSpace(seg)
		if seg == "" || seg == "." {
			continue
		}
		if seg == "text()" {
			return fxNodeTexts(nodes)
		}
		if strings.HasPrefix(seg, "@") {
			attr := seg[1:]
			var out []string
			for _, x := range nodes {
				if v, ok := x.attrs[attr]; ok {
					out = append(out, v)
				}
			}
			return out
		}
		var next []*fxNode
		for _, x := range nodes {
			if desc {
				for _, d := range fxDescendants([]*fxNode{x}) {
					if fxNameMatches(d, seg) {
						next = append(next, d)
					}
				}
				continue
			}
			for _, c := range x.children {
				if fxNameMatches(c, seg) {
					next = append(next, c)
				}
			}
		}
		nodes = next
		desc = false
	}
	return fxNodeTexts(nodes)
}

func fxNodeTexts(nodes []*fxNode) []string {
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, fxTextContent(n))
	}
	return out
}

func fxCompareValues(a, b, op string) bool {
	af, aerr := strconv.ParseFloat(strings.TrimSpace(a), 64)
	bf, berr := strconv.ParseFloat(strings.TrimSpace(b), 64)
	if aerr == nil && berr == nil {
		switch op {
		case "=":
			return af == bf
		case "!=":
			return af != bf
		case "<":
			return af < bf
		case "<=":
			return af <= bf
		case ">":
			return af > bf
		case ">=":
			return af >= bf
		}
	}
	switch op {
	case "=":
		return a == b
	case "!=":
		return a != b
	case "<":
		return a < b
	case "<=":
		return a <= b
	case ">":
		return a > b
	case ">=":
		return a >= b
	}
	return false
}

func fxEvalPredicate(n *fxNode, expr string, pos, size int) bool {
	expr = fxStripOuterParens(expr)
	if expr == "" {
		return false
	}
	if parts := fxSplitTopLevelKeyword(expr, "or"); len(parts) > 1 {
		for _, p := range parts {
			if fxEvalPredicate(n, p, pos, size) {
				return true
			}
		}
		return false
	}
	if parts := fxSplitTopLevelKeyword(expr, "and"); len(parts) > 1 {
		for _, p := range parts {
			if !fxEvalPredicate(n, p, pos, size) {
				return false
			}
		}
		return true
	}
	if args, ok := fxCallArgs(expr, "not"); ok && len(args) == 1 {
		return !fxEvalPredicate(n, args[0], pos, size)
	}
	for _, fnName := range []string{"contains", "starts-with", "ends-with"} {
		args, ok := fxCallArgs(expr, fnName)
		if !ok || len(args) != 2 {
			continue
		}
		lhs := fxOperandValues(n, args[0], pos, size)
		rhs := fxOperandValues(n, args[1], pos, size)
		for _, a := range lhs {
			for _, b := range rhs {
				switch fnName {
				case "contains":
					if strings.Contains(a, b) {
						return true
					}
				case "starts-with":
					if strings.HasPrefix(a, b) {
						return true
					}
				case "ends-with":
					if strings.HasSuffix(a, b) {
						return true
					}
				}
			}
		}
		return false
	}
	if lhs, op, rhs, ok := fxSplitComparison(expr); ok {
		lv := fxOperandValues(n, lhs, pos, size)
		rv := fxOperandValues(n, rhs, pos, size)
		if len(lv) == 0 || len(rv) == 0 {
			return false
		}
		for _, a := range lv {
			for _, b := range rv {
				if fxCompareValues(a, b, op) {
					return true
				}
			}
		}
		return false
	}
	if strings.HasPrefix(expr, "@") {
		_, ok := n.attrs[strings.TrimSpace(expr[1:])]
		return ok
	}
	return len(fxOperandValues(n, expr, pos, size)) > 0
}

func builtinFilterXML(vm *VM, args []Value) cell.CellValue {
	xmlText, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	xpath, errv := vm.textOf(args[1])
	if errv != nil {
		return *errv
	}
	if len(xpath) > maxFilterXMLXPathBytes {
		return cell.NewError(cell.ErrValue)
	}
	root, ok := parseXMLTree(xmlText)
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	steps, absolute, ok := parseFXPath(xpath)
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	current := []*fxNode{root}
	var attrValues []string
	attrMode := false
	for idx, step := range steps {
		if step.attr != "" {
			var vals []string
			for _, n := range current {
				if v, ok := n.attrs[step.attr]; ok {
					vals = append(vals, v)
				}
			}
			if idx != len(steps)-1 {
				return cell.NewError(cell.ErrValue)
			}
			attrValues = vals
			attrMode = true
			current = nil
			break
		}
		if step.text {
			current = applyFXPredicates(current, step.pred)
			continue
		}
		var candidates []*fxNode
		switch {
		case step.desc:
			candidates = fxDescendants(current)
			var matched []*fxNode
			for _, n := range candidates {
				if fxNameMatches(n, step.name) {
					matched = append(matched, n)
				}
			}
			current = matched
		case idx == 0 && absolute:
			var matched []*fxNode
			for _, n := range current {
				if fxNameMatches(n, step.name) {
					matched = append(matched, n)
				}
			}
			current = matched
		default:
			var matched []*fxNode
			for _, n := range current {
				for _, c := range n.children {
					if fxNameMatches(c, step.name) {
						matched = append(matched, c)
					}
				}
			}
			current = matched
		}
		current = applyFXPredicates(current, step.pred)
	}
	var values []string
	if attrMode {
		values = attrValues
	} else {
		for _, n := range current {
			values = append(values, fxTextContent(n))
		}
	}
	if len(values) == 0 {
		return cell.NewError(cell.ErrValue)
	}
	if len(values) == 1 {
		return vm.strResult(values[0])
	}
	out := make([]cell.CellValue, len(values))
	for i, v := range values {
		out[i] = vm.strResult(v)
		if out[i].Type == cell.TypeError {
			return out[i]
		}
	}
	return vm.newArray(len(out), 1, out)
}

func builtinEpochToDate(vm *VM, args []Value) cell.CellValue {
	ts, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	unit := 1
	if len(args) >= 2 && !argMissing(args, 1) {
		u, errv := vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
		unit = int(math.Trunc(u))
	}
	if unit < 1 || unit > 3 || ts < 0 || math.IsNaN(ts) || math.IsInf(ts, 0) {
		return cell.NewError(cell.ErrNum)
	}
	seconds := ts
	switch unit {
	case 2:
		seconds /= 1000
	case 3:
		seconds /= 1e6
	}
	secInt := int64(seconds)
	nsec := int64(math.Round((seconds - float64(secInt)) * 1e9))
	t := time.Unix(secInt, nsec).UTC()
	daySerial, ec := vm.dateToSerial(t.Year(), int(t.Month()), t.Day())
	if ec != cell.ErrNone {
		return cell.NewError(cell.ErrNum)
	}
	frac := (float64(t.Hour())*3600 + float64(t.Minute())*60 + float64(t.Second()) + float64(t.Nanosecond())/1e9) / 86400
	return cell.NewNumber(float64(daySerial) + frac)
}
