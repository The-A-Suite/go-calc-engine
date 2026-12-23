package formula

import "github.com/The-A-Suite/go-calc-engine/cell"

// Node is a formula AST node.
type Node interface{ isNode() }

// NumberNode is a numeric literal. Sheet is -1 for ordinary literals and the
// resolved sheet index when the number is a sheet-qualified whole-row label
// (for example Sheet2!1:1).
type NumberNode struct {
	Value        float64
	Sheet        int
	SheetEnd     int
	HasSheetSpan bool
	ExtBook      string
	ExtSheet     string
}

// StringNode is a text literal.
type StringNode struct{ Value string }

// BoolNode is TRUE/FALSE.
type BoolNode struct{ Value bool }

// ErrorNode is an error literal such as #REF!.
type ErrorNode struct{ Err cell.ErrorCode }

// RefNode is a single-cell reference. ExplicitSheet records whether the sheet
// was written in the formula (Sheet2!A1) rather than defaulted.
type RefNode struct {
	Coord         cell.Coord
	ExplicitSheet bool
	SheetEnd      int
	HasSheetSpan  bool
	ExtBook       string
	ExtSheet      string
}

// RangeNode is a rectangular A1:B2 reference. WholeColumn marks column-only
// ranges such as A:C; WholeRow marks row-only ranges such as 1:3.
type RangeNode struct {
	From, To    cell.Coord
	WholeColumn bool
	WholeRow    bool
	ExtBook     string
	ExtSheet    string
}

// UnionNode is a multi-area reference such as (A1:A2,B1:B2) or a top-level
// comma list in a defined-name body (Sheet1!$A$1:$A$2,Sheet1!$B$1:$B$2).
type UnionNode struct{ Areas []Node }

// NameNode is a bare defined name. Sheet is -1 for an unqualified name (which
// resolves against the current sheet) or an explicit sheet index.
type NameNode struct {
	Name         string
	Sheet        int
	SheetEnd     int
	HasSheetSpan bool
	ExtBook      string
	ExtSheet     string
}

// StructRefNode is a structured table reference such as Sales[Amount] or
// Sales[[#Headers],[Amount]]. Table is empty for an unqualified reference
// (for example [@Amount]) that resolves against the table containing the
// formula cell. Column2 is set for a column range ([Qty]:[Price]).
type StructRefNode struct {
	Table   string
	Column  string
	Column2 string
	Item    StructItem
}

// ArrayNode is an array constant such as {1,2;3,4}. Elems are row-major.
type ArrayNode struct {
	Rows  int
	Cols  int
	Elems []Node
}

// UnaryNode is a prefix + or -.
type UnaryNode struct {
	Op TokenKind
	X  Node
}

// PercentNode is the postfix % operator.
type PercentNode struct{ X Node }

// ImplicitNode is the prefix @ implicit-intersection operator.
type ImplicitNode struct{ X Node }

// BinaryNode is an infix operator.
type BinaryNode struct {
	Op   TokenKind
	L, R Node
}

// CallNode is a built-in function call or a name in call position.
type CallNode struct {
	Name string
	Args []Node
}

// OmittedNode is an omitted function argument (for example REDUCE(, arr, f)).
type OmittedNode struct{}

// OptionalParamNode is an optional LAMBDA parameter written in brackets.
type OptionalParamNode struct{ Name string }

// SpillNode is the postfix spill reference operator (A1#).
type SpillNode struct{ X Node }

// InvokeNode is a postfix closure invocation ((expr)(args), LAMBDA(...)(x)).
type InvokeNode struct {
	Fn   Node
	Args []Node
}

func (*NumberNode) isNode()        {}
func (*StringNode) isNode()        {}
func (*BoolNode) isNode()          {}
func (*ErrorNode) isNode()         {}
func (*RefNode) isNode()           {}
func (*RangeNode) isNode()         {}
func (*UnionNode) isNode()         {}
func (*NameNode) isNode()          {}
func (*StructRefNode) isNode()     {}
func (*ArrayNode) isNode()         {}
func (*UnaryNode) isNode()         {}
func (*PercentNode) isNode()       {}
func (*ImplicitNode) isNode()      {}
func (*BinaryNode) isNode()        {}
func (*CallNode) isNode()          {}
func (*OmittedNode) isNode()       {}
func (*OptionalParamNode) isNode() {}
func (*SpillNode) isNode()         {}
func (*InvokeNode) isNode()        {}
