package formula

import (
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// MaxFormulaChars is Excel's .xlsx formula length cap.
const MaxFormulaChars = 8192

// errorLiterals are matched longest-first when lexing an error primary.
var errorLiterals = []string{
	"#GETTING_DATA",
	"#BLOCKED!",
	"#UNKNOWN!",
	"#CONNECT!",
	"#VALUE!",
	"#SPILL!",
	"#FIELD!",
	"#CALC!",
	"#NULL!",
	"#DIV/0!",
	"#NAME?",
	"#REF!",
	"#NUM!",
	"#N/A",
}

// Lexer tokenizes a canonical (en-US) formula string.
type Lexer struct {
	src     string
	pos     int
	sheet   uint16
	sheets  SheetResolver
	fullSrc string
	offset  int
}

// NewLexer returns a lexer for src. A leading '=' is optional and ignored.
func NewLexer(src string, sheet uint16) (*Lexer, error) {
	return NewLexerWithSheets(src, sheet, nil)
}

// NewLexerWithSheets returns a lexer that can resolve sheet-qualified
// references such as Sheet2!A1.
func NewLexerWithSheets(src string, sheet uint16, sheets SheetResolver) (*Lexer, error) {
	full := src
	offset := 0
	if len(src) > 0 && src[0] == '=' {
		src = src[1:]
		offset = 1
	}
	if len(src) > MaxFormulaChars {
		return nil, newParseError(full, offset, "exceeds %d characters", MaxFormulaChars)
	}
	return &Lexer{src: src, sheet: sheet, sheets: sheets, fullSrc: full, offset: offset}, nil
}

func (l *Lexer) errAt(pos int, format string, args ...any) error {
	return newParseError(l.fullSrc, l.offset+pos, format, args...)
}

// Next returns the next token.
func (l *Lexer) Next() (Token, error) {
	for l.pos < len(l.src) {
		switch l.src[l.pos] {
		case ' ', '\t', '\n', '\r':
			l.pos++
			continue
		}
		break
	}

	start := l.pos
	if start >= len(l.src) {
		return Token{Kind: TokEOF, Pos: start}, nil
	}

	c := l.src[l.pos]
	switch {
	case c >= '0' && c <= '9':
		return l.lexNumber()
	case c == '.' && l.pos+1 < len(l.src) && isDigit(l.src[l.pos+1]):
		return l.lexNumber()
	case c == '"':
		return l.lexString()
	case c == '\'':
		return l.lexQuotedSheet()
	case c == '#':
		if tok, ok, err := l.tryLexError(); ok || err != nil {
			return tok, err
		}
		l.pos++
		return Token{Kind: TokHash, Text: "#", Pos: start}, nil
	case isIdentStart(c):
		return l.lexIdent()
	case c == '[':
		if tok, ok, err := l.tryExternalRef(); ok || err != nil {
			return tok, err
		}
		return l.lexStructRef(start)
	}

	switch c {
	case '(':
		l.pos++
		return Token{Kind: TokLParen, Pos: start}, nil
	case ')':
		l.pos++
		return Token{Kind: TokRParen, Pos: start}, nil
	case '{':
		l.pos++
		return Token{Kind: TokLBrace, Pos: start}, nil
	case '}':
		l.pos++
		return Token{Kind: TokRBrace, Pos: start}, nil
	case ',':
		l.pos++
		return Token{Kind: TokComma, Pos: start}, nil
	case ';':
		l.pos++
		return Token{Kind: TokSemi, Pos: start}, nil
	case ':':
		l.pos++
		return Token{Kind: TokColon, Pos: start}, nil
	case '+':
		l.pos++
		return Token{Kind: TokPlus, Pos: start}, nil
	case '-':
		l.pos++
		return Token{Kind: TokMinus, Pos: start}, nil
	case '*':
		l.pos++
		return Token{Kind: TokStar, Pos: start}, nil
	case '/':
		l.pos++
		return Token{Kind: TokSlash, Pos: start}, nil
	case '^':
		l.pos++
		return Token{Kind: TokCaret, Pos: start}, nil
	case '%':
		l.pos++
		return Token{Kind: TokPercent, Pos: start}, nil
	case '&':
		l.pos++
		return Token{Kind: TokAmp, Pos: start}, nil
	case '@':
		l.pos++
		return Token{Kind: TokAt, Pos: start}, nil
	case '=':
		l.pos++
		return Token{Kind: TokEq, Pos: start}, nil
	case '<':
		l.pos++
		if l.pos < len(l.src) {
			switch l.src[l.pos] {
			case '=':
				l.pos++
				return Token{Kind: TokLte, Pos: start}, nil
			case '>':
				l.pos++
				return Token{Kind: TokNeq, Pos: start}, nil
			}
		}
		return Token{Kind: TokLt, Pos: start}, nil
	case '>':
		l.pos++
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return Token{Kind: TokGte, Pos: start}, nil
		}
		return Token{Kind: TokGt, Pos: start}, nil
	}

	return Token{}, l.errAt(start, "unexpected character %q", c)
}

func (l *Lexer) lexNumber() (Token, error) {
	start := l.pos
	for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
		l.pos++
	}
	if l.pos < len(l.src) && l.src[l.pos] == '.' {
		l.pos++
		for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
			l.pos++
		}
	}
	if l.pos < len(l.src) && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
		save := l.pos
		l.pos++
		if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
			l.pos++
		}
		if l.pos < len(l.src) && isDigit(l.src[l.pos]) {
			for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
				l.pos++
			}
		} else {
			l.pos = save // not an exponent; leave for identifier/operator
		}
	}
	text := l.src[start:l.pos]
	f, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return Token{}, l.errAt(start, "invalid number %q", text)
	}
	return Token{Kind: TokNumber, Text: text, Num: f, Pos: start}, nil
}

func (l *Lexer) lexString() (Token, error) {
	start := l.pos
	l.pos++ // opening quote
	var b strings.Builder
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c == '"' {
			if l.pos+1 < len(l.src) && l.src[l.pos+1] == '"' {
				b.WriteByte('"')
				l.pos += 2
				continue
			}
			l.pos++
			return Token{Kind: TokString, Text: b.String(), Pos: start}, nil
		}
		b.WriteByte(c)
		l.pos++
	}
	return Token{}, l.errAt(start, "unterminated string")
}

// tryLexError matches an Excel error literal at the current position. It
// reports ok=false without consuming input when the '#' starts an operator
// (the spill reference operator A1#) instead.
func (l *Lexer) tryLexError() (tok Token, ok bool, err error) {
	start := l.pos
	rest := l.src[l.pos:]
	for _, lit := range errorLiterals {
		if len(rest) >= len(lit) && strings.EqualFold(rest[:len(lit)], lit) {
			l.pos += len(lit)
			code, _ := cell.ErrFromLiteral(lit)
			return Token{Kind: TokError, Text: lit, Err: code, Pos: start}, true, nil
		}
	}
	return Token{}, false, nil
}

func (l *Lexer) lexIdent() (Token, error) {
	start := l.pos
	for l.pos < len(l.src) && isIdentPart(l.src[l.pos]) {
		l.pos++
	}
	text := l.src[start:l.pos]
	upper := strings.ToUpper(text)

	// "Sheet1:Sheet3!A1" is a 3D sheet-span qualified reference.
	if tok, ok, err := l.tryIdentSpan(start, text); ok || err != nil {
		return tok, err
	}

	// "Sheet1!A1" or "Sheet1!Name" is a qualified reference/name.
	if bang := l.peekBang(); bang >= 0 {
		if l.sheets == nil {
			return Token{}, l.errAt(start, "sheet-qualified reference without a sheet table")
		}
		id, ok := l.sheets.SheetID(text)
		if !ok {
			return Token{}, l.errAt(start, "unknown sheet %q", text)
		}
		l.pos = bang + 1
		return l.qualified(id)
	}

	// A following '[' starts a structured table reference (Table1[Amount]).
	if l.pos < len(l.src) && l.src[l.pos] == '[' {
		return l.lexStructRef(start)
	}

	// A following '(' (ignoring spaces) makes this a function call, including
	// TRUE()/FALSE(), which are therefore not boolean literals. Future-function
	// prefixes written by Excel (_xlfn., _xlfn._xlws., _xlws.) are stripped so
	// imported modern formulas resolve to their registered names.
	if l.peekCall() {
		return Token{Kind: TokIdent, Text: stripFuturePrefix(upper), Pos: start}, nil
	}
	if upper == "TRUE" || upper == "FALSE" {
		return Token{Kind: TokBool, Text: upper, Bool: upper == "TRUE", Pos: start}, nil
	}
	if coord, ok := cell.ParseA1(text, l.sheet); ok {
		return Token{Kind: TokRef, Text: text, Coord: coord, Pos: start}, nil
	}
	return Token{Kind: TokIdent, Text: upper, Pos: start}, nil
}

// lexStructRef scans a structured table reference starting at l.pos (which
// points at '['). Brackets are balanced and an apostrophe escapes the next
// character inside a column name.
func (l *Lexer) lexStructRef(start int) (Token, error) {
	if l.pos >= len(l.src) || l.src[l.pos] != '[' {
		return Token{}, l.errAt(l.pos, "expected '['")
	}
	depth := 0
	for i := l.pos; i < len(l.src); i++ {
		switch l.src[i] {
		case '\'':
			// Escape the following byte, including a bracket.
			if i+1 < len(l.src) {
				i++
			}
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				raw := l.src[start : i+1]
				l.pos = i + 1
				return Token{Kind: TokStructRef, Text: raw, Pos: start}, nil
			}
		}
	}
	return Token{}, l.errAt(start, "unterminated structured reference")
}

// readQuotedName reads a single-quoted sheet name starting at l.pos and
// advances past the closing quote. Doubled quotes escape a literal quote.
func (l *Lexer) readQuotedName() (string, error) {
	start := l.pos
	l.pos++ // opening quote
	var b strings.Builder
	closed := false
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c == '\'' {
			if l.pos+1 < len(l.src) && l.src[l.pos+1] == '\'' {
				b.WriteByte('\'')
				l.pos += 2
				continue
			}
			l.pos++
			closed = true
			break
		}
		b.WriteByte(c)
		l.pos++
	}
	if !closed {
		return "", l.errAt(start, "unterminated sheet name")
	}
	return b.String(), nil
}

func (l *Lexer) skipSpaces() {
	for l.pos < len(l.src) && (l.src[l.pos] == ' ' || l.src[l.pos] == '\t' || l.src[l.pos] == '\n' || l.src[l.pos] == '\r') {
		l.pos++
	}
}

// splitExternalContent recognizes '[Book.xlsx]Sheet1' (optionally preceded by
// a path such as 'C:\dir\[Book.xlsx]Sheet1') inside a quoted sheet prefix.
func splitExternalContent(content string) (book, sheet string, ok bool) {
	open := strings.IndexByte(content, '[')
	if open < 0 {
		return "", "", false
	}
	closeRel := strings.IndexByte(content[open+1:], ']')
	if closeRel < 0 {
		return "", "", false
	}
	close := open + 1 + closeRel
	book = content[open+1 : close]
	sheet = content[close+1:]
	if book == "" || sheet == "" {
		return "", "", false
	}
	return book, sheet, true
}

// lexQuotedSheet lexes a quoted sheet prefix such as 'My Sheet'!, a quoted
// external workbook reference '[Book.xlsx]Sheet 1'!, or a quoted 3D sheet span
// such as 'Sheet 1:Sheet 3'!.
func (l *Lexer) lexQuotedSheet() (Token, error) {
	start := l.pos
	content, err := l.readQuotedName()
	if err != nil {
		return Token{}, err
	}
	afterQuote := l.pos
	l.skipSpaces()
	if l.pos < len(l.src) && l.src[l.pos] == '!' {
		l.pos++
		return l.qualifiedContent(start, content)
	}
	// 'Sheet 1':'Sheet 3'! form with separate quoted names.
	if l.pos < len(l.src) && l.src[l.pos] == ':' {
		l.pos++
		l.skipSpaces()
		var second string
		if l.pos < len(l.src) && l.src[l.pos] == '\'' {
			second, err = l.readQuotedName()
			if err != nil {
				return Token{}, err
			}
		} else {
			ns := l.pos
			for l.pos < len(l.src) && isIdentPart(l.src[l.pos]) {
				l.pos++
			}
			if l.pos == ns {
				l.pos = afterQuote
				return Token{}, l.errAt(start, "expected '!' after sheet name")
			}
			second = l.src[ns:l.pos]
		}
		l.skipSpaces()
		if l.pos >= len(l.src) || l.src[l.pos] != '!' {
			return Token{}, l.errAt(start, "expected '!' after sheet name")
		}
		l.pos++
		if _, _, ok := splitExternalContent(content); ok {
			return Token{}, l.errAt(start, "external workbook references cannot span sheets")
		}
		if l.sheets == nil {
			return Token{}, l.errAt(start, "sheet-qualified reference without a sheet table")
		}
		id1, ok := l.sheets.SheetID(content)
		if !ok {
			return Token{}, l.errAt(start, "unknown sheet %q", content)
		}
		id2, ok := l.sheets.SheetID(second)
		if !ok {
			return Token{}, l.errAt(start, "unknown sheet %q", second)
		}
		return l.qualifiedSpan(id1, id2)
	}
	return Token{}, l.errAt(start, "expected '!' after sheet name")
}

func (l *Lexer) qualifiedContent(start int, content string) (Token, error) {
	if book, sheet, ok := splitExternalContent(content); ok {
		return l.qualifiedExternal(book, sheet)
	}
	if i := strings.IndexByte(content, ':'); i >= 0 {
		first, second := content[:i], content[i+1:]
		if l.sheets == nil {
			return Token{}, l.errAt(start, "sheet-qualified reference without a sheet table")
		}
		id1, ok := l.sheets.SheetID(first)
		if !ok {
			return Token{}, l.errAt(start, "unknown sheet %q", first)
		}
		id2, ok := l.sheets.SheetID(second)
		if !ok {
			return Token{}, l.errAt(start, "unknown sheet %q", second)
		}
		return l.qualifiedSpan(id1, id2)
	}
	if l.sheets == nil {
		return Token{}, l.errAt(start, "sheet-qualified reference without a sheet table")
	}
	id, ok := l.sheets.SheetID(content)
	if !ok {
		return Token{}, l.errAt(start, "unknown sheet %q", content)
	}
	return l.qualified(id)
}

// qualified lexes the token following a sheet prefix and records its sheet.
func (l *Lexer) qualified(id uint16) (Token, error) {
	tok, err := l.Next()
	if err != nil {
		return Token{}, err
	}
	if tok.Kind == TokEOF {
		return Token{}, l.errAt(l.pos, "missing reference after sheet qualifier")
	}
	tok.Sheet = id
	tok.HasSheet = true
	if tok.Kind == TokRef {
		tok.Coord = cell.MakeCoord(id, tok.Coord.Row(), tok.Coord.Col())
	}
	return tok, nil
}

// qualifiedSpan lexes the token following a 3D sheet-span prefix
// (Sheet1:Sheet3!A1) and records the start and end sheet IDs.
func (l *Lexer) qualifiedSpan(startID, endID uint16) (Token, error) {
	tok, err := l.Next()
	if err != nil {
		return Token{}, err
	}
	if tok.Kind == TokEOF {
		return Token{}, l.errAt(l.pos, "missing reference after sheet span")
	}
	switch tok.Kind {
	case TokRef, TokIdent, TokNumber:
	default:
		return Token{}, l.errAt(tok.Pos, "invalid reference after 3D sheet span")
	}
	tok.Sheet = startID
	tok.HasSheet = true
	if startID != endID {
		tok.SheetEnd = endID
		tok.HasSheetSpan = true
	}
	if tok.Kind == TokRef {
		tok.Coord = cell.MakeCoord(startID, tok.Coord.Row(), tok.Coord.Col())
	}
	return tok, nil
}

// qualifiedExternal lexes the token following an external workbook prefix
// ([Book.xlsx]Sheet1!) and records the workbook and sheet names.
func (l *Lexer) qualifiedExternal(book, sheet string) (Token, error) {
	tok, err := l.Next()
	if err != nil {
		return Token{}, err
	}
	if tok.Kind == TokEOF {
		return Token{}, l.errAt(l.pos, "missing reference after external workbook qualifier")
	}
	switch tok.Kind {
	case TokRef, TokIdent, TokNumber, TokError:
	default:
		return Token{}, l.errAt(tok.Pos, "invalid reference after external workbook qualifier")
	}
	tok.Sheet = 0
	tok.HasSheet = false
	tok.SheetEnd = 0
	tok.HasSheetSpan = false
	tok.ExtBook = book
	tok.ExtSheet = sheet
	tok.HasExt = true
	if tok.Kind == TokRef {
		tok.Coord = cell.MakeCoord(0, tok.Coord.Row(), tok.Coord.Col())
	}
	return tok, nil
}

// tryIdentSpan recognizes the unquoted Sheet1:Sheet3! prefix from the text of
// an identifier just scanned. It restores l.pos when the pattern does not
// match.
func (l *Lexer) tryIdentSpan(start int, first string) (Token, bool, error) {
	save := l.pos
	l.skipSpaces()
	if l.pos >= len(l.src) || l.src[l.pos] != ':' {
		l.pos = save
		return Token{}, false, nil
	}
	l.pos++
	l.skipSpaces()
	var second string
	if l.pos < len(l.src) && l.src[l.pos] == '\'' {
		s, err := l.readQuotedName()
		if err != nil {
			l.pos = save
			return Token{}, false, nil
		}
		second = s
	} else {
		ns := l.pos
		for l.pos < len(l.src) && isIdentPart(l.src[l.pos]) {
			l.pos++
		}
		if l.pos == ns {
			l.pos = save
			return Token{}, false, nil
		}
		second = l.src[ns:l.pos]
	}
	l.skipSpaces()
	if l.pos >= len(l.src) || l.src[l.pos] != '!' {
		l.pos = save
		return Token{}, false, nil
	}
	if l.sheets == nil {
		return Token{}, true, l.errAt(start, "sheet-qualified reference without a sheet table")
	}
	id1, ok := l.sheets.SheetID(first)
	if !ok {
		return Token{}, true, l.errAt(start, "unknown sheet %q", first)
	}
	id2, ok := l.sheets.SheetID(second)
	if !ok {
		return Token{}, true, l.errAt(start, "unknown sheet %q", second)
	}
	l.pos++
	tok, err := l.qualifiedSpan(id1, id2)
	if err != nil {
		return Token{}, true, err
	}
	return tok, true, nil
}

// tryExternalRef recognizes an unquoted external workbook reference prefix
// such as [Book1.xlsx]Sheet1! at the current position. It reports ok=false
// without consuming input when the bracket form is not an external reference
// (for example a structured reference or LAMBDA optional parameter).
func (l *Lexer) tryExternalRef() (Token, bool, error) {
	start := l.pos
	closeRel := strings.IndexByte(l.src[start:], ']')
	if closeRel < 0 || closeRel == 1 {
		return Token{}, false, nil
	}
	closePos := start + closeRel
	book := l.src[start+1 : closePos]
	j := closePos + 1
	sheetStart := j
	for j < len(l.src) {
		c := l.src[j]
		if c == '!' {
			break
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' ||
			c == '(' || c == ')' || c == ',' || c == ':' ||
			c == '+' || c == '-' || c == '*' || c == '/' || c == '^' ||
			c == '&' || c == '=' || c == '<' || c == '>' ||
			c == '{' || c == '}' || c == '[' || c == ']' ||
			c == '"' || c == '\'' || c == '#' || c == '%' {
			return Token{}, false, nil
		}
		j++
	}
	if j >= len(l.src) {
		return Token{}, false, nil
	}
	if j == sheetStart {
		// [Book]!Table[...] is an external structured (table) reference. A
		// closed workbook's table definitions are not part of the link cache,
		// so Excel evaluates it to #REF!; lex it as that error value.
		if tok, ok := l.lexExternalTableRef(start, book); ok {
			return tok, true, nil
		}
		return Token{}, false, nil
	}
	sheet := l.src[sheetStart:j]
	l.pos = j + 1
	tok, err := l.qualifiedExternal(book, sheet)
	if err != nil {
		return Token{}, false, err
	}
	return tok, true, nil
}

// lexExternalTableRef scans an external structured reference written as
// [Book]!Table[Column] (or [Book]!#REF!) starting at start. It reports false
// without consuming input when the text after the qualifier is not one.
func (l *Lexer) lexExternalTableRef(start int, book string) (Token, bool) {
	j := start + len(book) + 2 // past "[book]"
	if j >= len(l.src) || l.src[j] != '!' {
		return Token{}, false
	}
	j++
	if j < len(l.src) && l.src[j] == '#' {
		saved := l.pos
		l.pos = j
		tok, ok, _ := l.tryLexError()
		if !ok {
			l.pos = saved
			return Token{}, false
		}
		tok.Pos = start
		tok.Text = l.src[start:l.pos]
		return tok, true
	}
	nameStart := j
	for j < len(l.src) && isIdentPart(l.src[j]) {
		j++
	}
	if j == nameStart {
		return Token{}, false
	}
	for j < len(l.src) && l.src[j] == '[' {
		depth := 0
		closed := false
		for k := j; k < len(l.src); k++ {
			switch l.src[k] {
			case '\'':
				if k+1 < len(l.src) {
					k++
				}
			case '[':
				depth++
			case ']':
				depth--
				if depth == 0 {
					j = k + 1
					closed = true
				}
			}
			if closed {
				break
			}
		}
		if !closed {
			return Token{}, false
		}
	}
	l.pos = j
	return Token{Kind: TokError, Text: l.src[start:j], Err: cell.ErrRef, Pos: start}, true
}

// peekBang returns the position of a '!' after optional spaces, or -1.
func (l *Lexer) peekBang() int {
	i := l.pos
	for i < len(l.src) {
		switch l.src[i] {
		case ' ', '\t', '\n', '\r':
			i++
			continue
		}
		break
	}
	if i < len(l.src) && l.src[i] == '!' {
		return i
	}
	return -1
}

func (l *Lexer) peekCall() bool {
	i := l.pos
	for i < len(l.src) {
		switch l.src[i] {
		case ' ', '\t', '\n', '\r':
			i++
			continue
		}
		break
	}
	return i < len(l.src) && l.src[i] == '('
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// stripFuturePrefix removes Excel's xlsx-only function prefixes from an
// uppercased identifier.
func stripFuturePrefix(name string) string {
	for {
		switch {
		case strings.HasPrefix(name, "_XLFN._XLWS."):
			name = name[len("_XLFN._XLWS."):]
		case strings.HasPrefix(name, "_XLFN."):
			name = name[len("_XLFN."):]
		case strings.HasPrefix(name, "_XLWS."):
			name = name[len("_XLWS."):]
		default:
			return name
		}
	}
}

func isIdentStart(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_' || c == '$'
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || isDigit(c) || c == '.'
}
