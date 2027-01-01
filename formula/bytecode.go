package formula

import "github.com/The-A-Suite/go-calc-engine/cell"

// OpCode is a bytecode opcode.
type OpCode uint8

const (
	OpPushConst OpCode = iota // A = const index
	OpLoadCell                // A = ref index (push scalar cell value)
	OpLoadRange               // A = range index (push TypeReference)
	OpAdd
	OpSub
	OpMul
	OpDiv
	OpPow
	OpConcat
	OpEq
	OpNeq
	OpLt
	OpLte
	OpGt
	OpGte
	OpNegate
	OpPercent
	OpJump            // A = absolute target instruction index
	OpCall            // A = function id, B = arg count
	OpCallLazy        // A = function id, B = thunk table offset, C = arg count
	OpCallRef         // A = function id, B = arg count (result may be a reference)
	OpLoadName        // A = name index (resolve a defined name)
	OpLoadStructRef   // A = structured-ref index
	OpMakeArray       // A = rows, B = cols (pops rows*cols element values)
	OpIntersect       // implicit intersection (@)
	OpPushOmitted     // push TypeOmitted (omitted argument)
	OpEnterScope      // push a lexical scope frame (LET)
	OpLeaveScope      // pop the innermost lexical scope frame
	OpBindLocal       // A = local name index; pops a value into the current scope
	OpMakeLambda      // A = lambda definition index
	OpCallClosure     // A = arg count (callee is below the args on the stack)
	OpSpillRef        // A1# spill reference operator
	OpMakeUnion       // A = area count (pops references; pushes a multi-area reference)
	OpLoadRange3D     // A = 3D range index (pushes a multi-sheet reference)
	OpLoadExternalRef // A = external reference index (pushes a host-resolved value)
	OpLoadShapeRange  // A = shape-range index (reference used for geometry only)
	OpLegacySuspend   // suspend legacy implicit intersection (array-context function args)
	OpLegacyResume    // resume legacy implicit intersection
	OpHalt
)

// LambdaParam is one LAMBDA parameter. Optional parameters are written in
// brackets and bind TypeOmitted when omitted at the call site.
type LambdaParam struct {
	Name     string
	Optional bool
}

// LambdaDef is a compiled LAMBDA body stored in a Program's lambda table.
type LambdaDef struct {
	Params []LambdaParam
	Body   *Program
}

// Instruction is a single bytecode operation.
type Instruction struct {
	Op OpCode
	A  uint32
	B  uint32
	C  uint32
}

// ArgThunk is a compiled argument range [Start, End) inside Program.Code, used
// by lazy functions to evaluate arguments on demand.
type ArgThunk struct {
	Start int
	End   int
}

// RangeRect is a normalized rectangular reference.
type RangeRect struct {
	Sheet  uint16
	R1, C1 uint32
	R2, C2 uint32
}

// Range3D is a 3D reference spanning SheetStart..SheetEnd (inclusive) with a
// shared rectangle. SheetStart and SheetEnd are stored in written order.
type Range3D struct {
	SheetStart, SheetEnd uint16
	R1, C1               uint32
	R2, C2               uint32
}

// Rects expands a 3D reference into one single-sheet rectangle per sheet in
// the span, ordered from the lower to the higher sheet id.
func (r Range3D) Rects() []RangeRect {
	s0, s1 := r.SheetStart, r.SheetEnd
	if s0 > s1 {
		s0, s1 = s1, s0
	}
	out := make([]RangeRect, 0, int(s1-s0)+1)
	for s := uint32(s0); s <= uint32(s1); s++ {
		out = append(out, RangeRect{Sheet: uint16(s), R1: r.R1, C1: r.C1, R2: r.R2, C2: r.C2})
	}
	return out
}

// ExternalRef is a compiled external workbook reference such as
// [Book1.xlsx]Sheet1!A1:B2.
type ExternalRef struct {
	Book, Sheet    string
	R1, C1, R2, C2 uint32
}

// Const is a literal constant. Strings are interned by the VM at load time so
// the compiler stays interner-free.
type Const struct {
	Type cell.ValueType
	Num  float64
	Bool bool
	Err  cell.ErrorCode
	Str  string
}

// NameRef is a compiled defined-name operand. Sheet is -1 for an unqualified
// name, otherwise the explicit sheet index.
type NameRef struct {
	Name  string
	Sheet int
}

// AggregateSet is a bitmask of aggregate functions present in a compiled
// program. SUBTOTAL ignores nested SUBTOTAL cells; AGGREGATE options 0-3
// ignore nested SUBTOTAL and AGGREGATE cells.
type AggregateSet uint8

const (
	AggregateNone      AggregateSet = 0
	AggregateSubtotal  AggregateSet = 1 << 0
	AggregateAggregate AggregateSet = 1 << 1
)

// Program is compiled bytecode plus its constant/ref/range pools.
type Program struct {
	Code         []Instruction
	Consts       []Const
	Refs         []cell.Coord
	Ranges       []RangeRect
	ShapeRanges  []RangeRect // references used only for geometry (ROW/COLUMN/ROWS/COLUMNS)
	Ranges3D     []Range3D
	ExternalRefs []ExternalRef
	Thunks       []ArgThunk
	Names        []NameRef
	StructRefs   []StructRef
	Locals       []string
	Lambdas      []LambdaDef
	// Volatile marks programs that call functions whose results can change
	// across calculation waves independently of cell inputs (RAND, NOW, ...).
	Volatile bool
	// Dynamic marks programs that call dynamic-reference functions (OFFSET,
	// INDIRECT) whose resolved target is tracked as a per-cell dynamic
	// dependency by the engine.
	Dynamic bool
	// Aggregates records SUBTOTAL/AGGREGATE calls anywhere in the program
	// (including LAMBDA bodies) for nested-cell filtering.
	Aggregates AggregateSet
	// StyleMeta marks programs that call CELL (including inside LAMBDA
	// bodies). Only formatting changes can affect their results, so style-only
	// edits dirty just these programs' cells instead of the whole workbook.
	StyleMeta bool

	// fastBinary describes a simple `cell op number` program evaluated without
	// the bytecode dispatch loop (numeric operands only; other values fall
	// back to normal execution).
	fastBinary    bool
	fastOp        OpCode
	fastRef       uint32
	fastConst     float64
	fastConstLeft bool
}
