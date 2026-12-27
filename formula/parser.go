package formula

import (
	"math"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// MaxNestingDepth bounds recursive parse depth (matches Excel's 64-level cap).
const MaxNestingDepth = 64

// Binding powers (higher binds tighter). See §3.2.
const (
	bpCompare = 1
	bpConcat  = 2
	bpAdd     = 3
	bpMul     = 4
	bpPow     = 5
	bpPercent = 6
	bpUnary   = 7
	bpRange   = 8
	bpCall    = 9
	bpSpill   = 9
)

func infixBP(k TokenKind) int {
	switch k {
	case TokEq, TokNeq, TokLt, TokLte, TokGt, TokGte:
		return bpCompare
	case TokAmp:
		return bpConcat
	case TokPlus, TokMinus:
		return bpAdd
	case TokStar, TokSlash:
		return bpMul
	case TokCaret:
		return bpPow
	case TokColon:
		return bpRange
	}
	return 0
}

// Parser is a Pratt parser over the token stream.
type Parser struct {
	lex   *Lexer
	tok   Token
	depth int
	sheet uint16
}

// Parse parses a formula string (an optional leading '=' is allowed).
func Parse(src string, sheet uint16) (Node, error) {
	return ParseWithSheets(src, sheet, nil)
}

// ParseWithSheets parses a formula string, resolving sheet-qualified
// references through sheets (nil disables them).
func ParseWithSheets(src string, sheet uint16, sheets SheetResolver) (Node, error) {
	lex, err := NewLexerWithSheets(src, sheet, sheets)
	if err != nil {
		return nil, err
	}
	p := &Parser{lex: lex, sheet: sheet}
	if err := p.advance(); err != nil {
		return nil, err
	}
	n, err := p.parseExpr(0)
	if err != nil {
		return nil, err
	}
	// Excel also writes multi-area references as top-level comma lists in
	// defined-name bodies (for example "Sheet1!$A$1:$A$2,Sheet1!$B$1:$B$2").
	if p.tok.Kind == TokComma {
		areas := []Node{n}
		for p.tok.Kind == TokComma {
			commaPos := p.tok.Pos
			if err := p.advance(); err != nil {
				return nil, err
			}
			if p.tok.Kind == TokEOF {
				return nil, p.errAt(commaPos, "missing reference in union")
			}
			area, err := p.parseExpr(0)
			if err != nil {
				return nil, err
			}
			areas = append(areas, area)
		}
		n = &UnionNode{Areas: areas}
	}
	if p.tok.Kind != TokEOF {
		return nil, p.errAt(p.tok.Pos, "unexpected token %q", p.tok.DisplayText())
	}
	return n, nil
}

func (p *Parser) advance() error {
	tok, err := p.lex.Next()
	if err != nil {
		return err
	}
	p.tok = tok
	return nil
}

func (p *Parser) errAt(pos int, format string, args ...any) error {
	return newParseError(p.lex.fullSrc, p.lex.offset+pos, format, args...)
}

func (p *Parser) parseExpr(minBP int) (Node, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > MaxNestingDepth {
		return nil, p.errAt(p.tok.Pos, "nesting depth exceeds %d", MaxNestingDepth)
	}

	left, err := p.parsePrefix()
	if err != nil {
		return nil, err
	}

	for {
		if p.tok.Kind == TokPercent {
			if bpPercent <= minBP {
				return left, nil
			}
			if err := p.advance(); err != nil {
				return nil, err
			}
			left = &PercentNode{X: left}
			continue
		}
		if p.tok.Kind == TokLParen {
			if bpCall <= minBP {
				return left, nil
			}
			if err := p.advance(); err != nil {
				return nil, err
			}
			args, err := p.parseArgs(false)
			if err != nil {
				return nil, err
			}
			left = &InvokeNode{Fn: left, Args: args}
			continue
		}
		if p.tok.Kind == TokHash {
			if bpSpill <= minBP {
				return left, nil
			}
			if err := p.advance(); err != nil {
				return nil, err
			}
			left = &SpillNode{X: left}
			continue
		}

		bp := infixBP(p.tok.Kind)
		if bp == 0 || bp <= minBP {
			return left, nil
		}
		op := p.tok.Kind
		pos := p.tok.Pos
		if err := p.advance(); err != nil {
			return nil, err
		}
		right, err := p.parseExpr(bp)
		if err != nil {
			return nil, err
		}

		if op == TokColon {
			if whole, err := p.wholeRange(left, right, pos); whole != nil || err != nil {
				if err != nil {
					return nil, err
				}
				left = whole
				continue
			}
			ln, ok1 := left.(*RefNode)
			rn, ok2 := right.(*RefNode)
			if !ok1 || !ok2 {
				return nil, p.errAt(pos, "':' requires two cell references")
			}
			// External workbook references.
			if ln.ExtBook != "" || rn.ExtBook != "" {
				sameBook := ln.ExtBook != "" && rn.ExtBook != "" &&
					strings.EqualFold(ln.ExtBook, rn.ExtBook) &&
					strings.EqualFold(ln.ExtSheet, rn.ExtSheet)
				inherits := ln.ExtBook != "" && rn.ExtBook == "" && !rn.ExplicitSheet && !rn.HasSheetSpan
				if !sameBook && !inherits {
					return nil, p.errAt(pos, "':' cannot combine external workbook references with other references")
				}
				from := cell.MakeCoord(0, ln.Coord.Row(), ln.Coord.Col())
				to := cell.MakeCoord(0, rn.Coord.Row(), rn.Coord.Col())
				left = &RangeNode{From: from, To: to, ExtBook: ln.ExtBook, ExtSheet: ln.ExtSheet}
				continue
			}
			if rn.HasSheetSpan {
				return nil, p.errAt(pos, "3D sheet range must start at the left endpoint")
			}
			// A sheet qualifier on either endpoint applies to the whole range.
			if ln.HasSheetSpan {
				rn.Coord = cell.MakeCoord(uint16(ln.SheetEnd), rn.Coord.Row(), rn.Coord.Col())
			} else if ln.Coord.Sheet() != rn.Coord.Sheet() {
				switch {
				case ln.ExplicitSheet && !rn.ExplicitSheet:
					rn.Coord = cell.MakeCoord(ln.Coord.Sheet(), rn.Coord.Row(), rn.Coord.Col())
				case !ln.ExplicitSheet && rn.ExplicitSheet:
					ln.Coord = cell.MakeCoord(rn.Coord.Sheet(), ln.Coord.Row(), ln.Coord.Col())
				}
			}
			left = &RangeNode{From: ln.Coord, To: rn.Coord}
			continue
		}
		left = &BinaryNode{Op: op, L: left, R: right}
	}
}

type wholeEndpoint struct {
	sheet    int
	sheetEnd int
	hasSpan  bool
	col      uint32
	row      uint32
	isCol    bool
	isRow    bool
	extBook  string
	extSheet string
}

func allColumnLetters(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) {
			return false
		}
	}
	return true
}

func parseWholeEndpoint(n Node) (wholeEndpoint, bool) {
	switch v := n.(type) {
	case *NumberNode:
		if v.Sheet < -1 || math.Trunc(v.Value) != v.Value || v.Value < 1 || v.Value > float64(cell.MaxRows) {
			return wholeEndpoint{}, false
		}
		e := wholeEndpoint{
			sheet: v.Sheet, sheetEnd: v.Sheet, row: uint32(v.Value) - 1,
			isRow: true, extBook: v.ExtBook, extSheet: v.ExtSheet,
		}
		if v.HasSheetSpan {
			e.hasSpan = true
			e.sheetEnd = v.SheetEnd
		}
		return e, true
	case *NameNode:
		s := strings.TrimSpace(v.Name)
		sheet := v.Sheet
		sheetEnd := v.Sheet
		hasSpan := v.HasSheetSpan
		if hasSpan {
			sheetEnd = v.SheetEnd
		}
		mk := func(col, row uint32, isCol, isRow bool) wholeEndpoint {
			return wholeEndpoint{
				sheet: sheet, sheetEnd: sheetEnd, hasSpan: hasSpan,
				col: col, row: row, isCol: isCol, isRow: isRow,
				extBook: v.ExtBook, extSheet: v.ExtSheet,
			}
		}
		if strings.HasPrefix(s, "$") {
			s = s[1:]
			if s == "" {
				return wholeEndpoint{}, false
			}
			if n, ok := parseWholeRowDigits(s); ok {
				return mk(0, n-1, false, true), true
			}
			if !allColumnLetters(s) {
				return wholeEndpoint{}, false
			}
			col, ok := cell.ColumnIndex(s)
			if !ok {
				return wholeEndpoint{}, false
			}
			return mk(col, 0, true, false), true
		}
		if n, ok := parseWholeRowDigits(s); ok {
			return mk(0, n-1, false, true), true
		}
		if !allColumnLetters(s) {
			return wholeEndpoint{}, false
		}
		col, ok := cell.ColumnIndex(s)
		if !ok {
			return wholeEndpoint{}, false
		}
		return mk(col, 0, true, false), true
	}
	return wholeEndpoint{}, false
}

func parseWholeRowDigits(s string) (uint32, bool) {
	if s == "" {
		return 0, false
	}
	n := uint32(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + uint32(c-'0')
		if n > cell.MaxRows {
			return 0, false
		}
	}
	if n < 1 {
		return 0, false
	}
	return n, true
}

// wholeRange recognizes whole-column (A:C) and whole-row (1:3) ranges from the
// parsed endpoint nodes. It returns nil, nil when the endpoints are not whole
// axis references.
func (p *Parser) wholeRange(left, right Node, pos int) (*RangeNode, error) {
	le, lok := parseWholeEndpoint(left)
	re, rok := parseWholeEndpoint(right)
	if !lok || !rok {
		return nil, nil
	}
	if le.isCol != re.isCol || le.isRow != re.isRow {
		return nil, p.errAt(pos, "':' requires two cell references or matching whole row/column references")
	}
	if le.extBook != "" || re.extBook != "" {
		switch {
		case le.extBook != "" && re.extBook == "" && re.sheet < 0 && !re.hasSpan:
		case re.extBook != "" && le.extBook == "" && le.sheet < 0 && !le.hasSpan:
			le.extBook, le.extSheet = re.extBook, re.extSheet
		case le.extBook != "" && re.extBook != "" &&
			strings.EqualFold(le.extBook, re.extBook) &&
			strings.EqualFold(le.extSheet, re.extSheet):
		default:
			return nil, p.errAt(pos, "':' cannot combine external workbook references with other references")
		}
		if le.isCol {
			return &RangeNode{
				From:        cell.MakeCoord(0, 0, le.col),
				To:          cell.MakeCoord(0, cell.MaxRows-1, re.col),
				WholeColumn: true,
				ExtBook:     le.extBook, ExtSheet: le.extSheet,
			}, nil
		}
		return &RangeNode{
			From:     cell.MakeCoord(0, le.row, 0),
			To:       cell.MakeCoord(0, re.row, cell.MaxCols-1),
			WholeRow: true,
			ExtBook:  le.extBook, ExtSheet: le.extSheet,
		}, nil
	}
	sheet := int(p.sheet)
	startSheet, endSheet := sheet, sheet
	switch {
	case le.sheet >= 0:
		startSheet, endSheet = le.sheet, le.sheet
		if le.hasSpan {
			endSheet = le.sheetEnd
		} else if re.sheet >= 0 {
			endSheet = re.sheet
		}
	case re.sheet >= 0:
		startSheet, endSheet = re.sheet, re.sheet
		if re.hasSpan {
			endSheet = re.sheetEnd
		}
	}
	if le.isCol {
		return &RangeNode{
			From:        cell.MakeCoord(uint16(startSheet), 0, le.col),
			To:          cell.MakeCoord(uint16(endSheet), cell.MaxRows-1, re.col),
			WholeColumn: true,
		}, nil
	}
	return &RangeNode{
		From:     cell.MakeCoord(uint16(startSheet), le.row, 0),
		To:       cell.MakeCoord(uint16(endSheet), re.row, cell.MaxCols-1),
		WholeRow: true,
	}, nil
}

// parsePrefix parses a prefix/primary expression.
func (p *Parser) parsePrefix() (Node, error) {
	tok := p.tok
	switch tok.Kind {
	case TokNumber:
		if err := p.advance(); err != nil {
			return nil, err
		}
		sheet := -1
		if tok.HasSheet {
			sheet = int(tok.Sheet)
		}
		return &NumberNode{
			Value: tok.Num, Sheet: sheet,
			SheetEnd: int(tok.SheetEnd), HasSheetSpan: tok.HasSheetSpan,
			ExtBook: tok.ExtBook, ExtSheet: tok.ExtSheet,
		}, nil
	case TokString:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return &StringNode{Value: tok.Text}, nil
	case TokBool:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return &BoolNode{Value: tok.Bool}, nil
	case TokError:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return &ErrorNode{Err: tok.Err}, nil
	case TokRef:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return &RefNode{
			Coord: tok.Coord, ExplicitSheet: tok.HasSheet && !tok.HasExt,
			SheetEnd: int(tok.SheetEnd), HasSheetSpan: tok.HasSheetSpan,
			ExtBook: tok.ExtBook, ExtSheet: tok.ExtSheet,
		}, nil
	case TokStructRef:
		if err := p.advance(); err != nil {
			return nil, err
		}
		n, err := parseStructRef(tok.Text)
		if err != nil {
			return nil, p.errAt(tok.Pos, "%s", strings.TrimPrefix(err.Error(), "formula: "))
		}
		return n, nil
	case TokIdent:
		return p.parseCallOrName()
	case TokLParen:
		if err := p.advance(); err != nil {
			return nil, err
		}
		n, err := p.parseExpr(0)
		if err != nil {
			return nil, err
		}
		if p.tok.Kind == TokComma {
			areas := []Node{n}
			for p.tok.Kind == TokComma {
				commaPos := p.tok.Pos
				if err := p.advance(); err != nil {
					return nil, err
				}
				if p.tok.Kind == TokRParen {
					return nil, p.errAt(commaPos, "missing reference in union")
				}
				area, err := p.parseExpr(0)
				if err != nil {
					return nil, err
				}
				areas = append(areas, area)
			}
			n = &UnionNode{Areas: areas}
		}
		if p.tok.Kind != TokRParen {
			return nil, p.errAt(p.tok.Pos, "expected ')'")
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
		return n, nil
	case TokLBrace:
		return p.parseArray()
	case TokMinus, TokPlus:
		if err := p.advance(); err != nil {
			return nil, err
		}
		x, err := p.parseExpr(bpUnary)
		if err != nil {
			return nil, err
		}
		return &UnaryNode{Op: tok.Kind, X: x}, nil
	case TokAt:
		if err := p.advance(); err != nil {
			return nil, err
		}
		// @ binds to a reference/range (bpRange) but not to arithmetic.
		x, err := p.parseExpr(bpUnary)
		if err != nil {
			return nil, err
		}
		return &ImplicitNode{X: x}, nil
	}
	return nil, p.errAt(tok.Pos, "unexpected token %q", tok.DisplayText())
}

// parseArray parses an array constant such as {1,2;3,4}. Rows are separated by
// ';' and columns by ',', with every row required to have the same width.
func (p *Parser) parseArray() (Node, error) {
	if err := p.advance(); err != nil { // consume '{'
		return nil, err
	}
	arr := &ArrayNode{Cols: -1}
	if p.tok.Kind == TokRBrace {
		return nil, p.errAt(p.tok.Pos, "empty array constant")
	}
	for {
		rowLen := 0
		for {
			elem, err := p.parseExpr(0)
			if err != nil {
				return nil, err
			}
			arr.Elems = append(arr.Elems, elem)
			rowLen++
			if p.tok.Kind != TokComma {
				break
			}
			if err := p.advance(); err != nil {
				return nil, err
			}
		}
		if arr.Cols < 0 {
			arr.Cols = rowLen
		} else if rowLen != arr.Cols {
			return nil, p.errAt(p.tok.Pos, "ragged array constant")
		}
		arr.Rows++
		if p.tok.Kind == TokSemi {
			if err := p.advance(); err != nil {
				return nil, err
			}
			if p.tok.Kind == TokRBrace {
				return nil, p.errAt(p.tok.Pos, "trailing ';' in array constant")
			}
			continue
		}
		break
	}
	if p.tok.Kind != TokRBrace {
		return nil, p.errAt(p.tok.Pos, "expected '}'")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	return arr, nil
}

// parseCallOrName handles an identifier in expression position: followed by
// '(' it is a built-in call, otherwise it is a defined name.
func (p *Parser) parseCallOrName() (Node, error) {
	tok := p.tok
	name := tok.Text
	pos := tok.Pos
	sheet := -1
	if tok.HasSheet && !tok.HasExt {
		sheet = int(tok.Sheet)
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.Kind != TokLParen {
		return &NameNode{
			Name: name, Sheet: sheet,
			SheetEnd: int(tok.SheetEnd), HasSheetSpan: tok.HasSheetSpan,
			ExtBook: tok.ExtBook, ExtSheet: tok.ExtSheet,
		}, nil
	}
	if sheet >= 0 || tok.HasSheetSpan || tok.HasExt {
		return nil, p.errAt(pos, "sheet-qualified function calls are not supported")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}

	call := &CallNode{Name: name}
	args, err := p.parseArgs(name == "LAMBDA")
	if err != nil {
		return nil, err
	}
	call.Args = args
	return call, nil
}

// parseArgs parses a parenthesized argument list after '(' has been consumed.
// Missing arguments (adjacent commas, a trailing comma, or an empty slot) are
// represented by OmittedNode. When allowOptionalParams is set, bracketed
// identifiers such as [y] become OptionalParamNode values (LAMBDA parameters).
func (p *Parser) parseArgs(allowOptionalParams bool) ([]Node, error) {
	if p.tok.Kind == TokRParen {
		if err := p.advance(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	var args []Node
	for {
		switch p.tok.Kind {
		case TokComma:
			args = append(args, &OmittedNode{})
			if err := p.advance(); err != nil {
				return nil, err
			}
			continue
		case TokRParen:
			args = append(args, &OmittedNode{})
			if err := p.advance(); err != nil {
				return nil, err
			}
			return args, nil
		}
		if allowOptionalParams && p.tok.Kind == TokStructRef {
			if name, ok := optionalParamName(p.tok.Text); ok {
				if err := p.advance(); err != nil {
					return nil, err
				}
				args = append(args, &OptionalParamNode{Name: name})
			} else {
				arg, err := p.parseExpr(0)
				if err != nil {
					return nil, err
				}
				args = append(args, arg)
			}
		} else {
			arg, err := p.parseExpr(0)
			if err != nil {
				return nil, err
			}
			args = append(args, arg)
		}
		switch p.tok.Kind {
		case TokComma:
			if err := p.advance(); err != nil {
				return nil, err
			}
		case TokRParen:
			if err := p.advance(); err != nil {
				return nil, err
			}
			return args, nil
		default:
			return nil, p.errAt(p.tok.Pos, "expected ',' or ')'")
		}
	}
}

// optionalParamName recognizes the bracketed LAMBDA parameter form [name].
func optionalParamName(text string) (string, bool) {
	if len(text) < 3 || text[0] != '[' || text[len(text)-1] != ']' {
		return "", false
	}
	inner := text[1 : len(text)-1]
	if inner == "" {
		return "", false
	}
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		ok := c == '_' || c == '.' || (c >= '0' && c <= '9') ||
			(c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		if !ok {
			return "", false
		}
	}
	return strings.ToUpper(inner), true
}
