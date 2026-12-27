package formula

import "github.com/The-A-Suite/go-calc-engine/cell"

// TokenKind enumerates lexical token kinds.
type TokenKind uint8

const (
	TokEOF TokenKind = iota
	TokNumber
	TokString
	TokBool
	TokError
	TokIdent
	TokRef
	TokStructRef
	TokLParen
	TokRParen
	TokLBrace
	TokRBrace
	TokComma
	TokSemi
	TokColon
	TokPlus
	TokMinus
	TokStar
	TokSlash
	TokCaret
	TokPercent
	TokAmp
	TokEq
	TokNeq
	TokLt
	TokLte
	TokGt
	TokGte
	TokAt
	TokHash
)

// DisplayText returns a printable token representation for diagnostics.
func (t Token) DisplayText() string {
	if t.Text != "" {
		return t.Text
	}
	switch t.Kind {
	case TokEOF:
		return "end of formula"
	case TokLParen:
		return "("
	case TokRParen:
		return ")"
	case TokLBrace:
		return "{"
	case TokRBrace:
		return "}"
	case TokComma:
		return ","
	case TokSemi:
		return ";"
	case TokColon:
		return ":"
	case TokPlus:
		return "+"
	case TokMinus:
		return "-"
	case TokStar:
		return "*"
	case TokSlash:
		return "/"
	case TokCaret:
		return "^"
	case TokPercent:
		return "%"
	case TokAmp:
		return "&"
	case TokEq:
		return "="
	case TokNeq:
		return "<>"
	case TokLt:
		return "<"
	case TokLte:
		return "<="
	case TokGt:
		return ">"
	case TokGte:
		return ">="
	case TokAt:
		return "@"
	case TokHash:
		return "#"
	}
	return "token"
}

// Token is a single lexical token.
type Token struct {
	Kind         TokenKind
	Text         string
	Num          float64
	Bool         bool
	Err          cell.ErrorCode
	Coord        cell.Coord
	Coord2       cell.Coord // second endpoint for synthetic whole-column/row ranges
	Sheet        uint16     // resolved sheet for a qualified reference or name
	SheetEnd     uint16     // last sheet of a 3D sheet span (Sheet1:Sheet3!A1)
	HasSheet     bool
	HasSheetSpan bool
	ExtBook      string // external workbook name from [Book.xlsx]Sheet1!A1
	ExtSheet     string // external sheet name
	HasExt       bool
	Pos          int

	// Synthetic whole-column/whole-row range metadata produced by rewrite
	// scanners (never emitted directly by the lexer).
	wholeCol      bool
	wholeRow      bool
	wholeEnd      int // end of the second endpoint label
	wholeMid      int // start of the second endpoint label
	wholeFirstEnd int // end of the first endpoint label
	wholeAbs1     bool
	wholeAbs2     bool
}
