package formula

import (
	"fmt"
	"math"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

type compiler struct {
	prog       *Program
	callable   func(string) bool
	locals     []map[string]bool
	tail       bool
	volatile   bool
	dynamic    bool
	styleMeta  bool
	aggregates AggregateSet
}

// volatileBuiltins are functions whose results can change across calculation
// waves independently of cell inputs.
var volatileBuiltins = map[string]bool{
	"RAND": true, "RANDBETWEEN": true, "RANDARRAY": true,
	"NOW": true, "TODAY": true,
	"IMPORTDATA": true, "IMPORTHTML": true, "IMPORTXML": true, "IMPORTFEED": true,
	"IMPORTRANGE": true, "GOOGLEFINANCE": true, "GOOGLETRANSLATE": true,
	"DETECTLANGUAGE": true,
	"RELATED":        true, "TABLEJOIN": true,
}

// dynamicBuiltins are reference-returning functions whose target is derived
// from runtime values. The engine tracks their resolved references as dynamic
// dependencies instead of treating the containing formula as unconditionally
// volatile.
var dynamicBuiltins = map[string]bool{
	"OFFSET": true, "INDIRECT": true,
}

// aggregateBuiltins maps aggregate function names to the Program.Aggregates
// bit they set for nested-cell filtering.
var aggregateBuiltins = map[string]AggregateSet{
	"SUBTOTAL":  AggregateSubtotal,
	"AGGREGATE": AggregateAggregate,
}

// Compile lowers an AST into bytecode, validating built-in arity at compile
// time. Calls to non-built-in names are rejected unless the name is bound by a
// LET/LAMBDA scope; use CompileWithNames to permit defined-name calls.
func Compile(n Node) (*Program, error) {
	return CompileWithNames(n, nil)
}

// CompileWithNames lowers an AST into bytecode. callable reports whether an
// otherwise unknown function name may be a lambda-valued defined name.
func CompileWithNames(n Node, callable func(string) bool) (*Program, error) {
	c := &compiler{prog: &Program{}, callable: callable}
	if err := c.compile(n); err != nil {
		return nil, err
	}
	c.prog.Code = append(c.prog.Code, Instruction{Op: OpHalt})
	c.prog.Volatile = c.volatile
	c.prog.Dynamic = c.dynamic
	c.prog.StyleMeta = c.styleMeta
	c.prog.Aggregates = c.aggregates
	c.detectFastBinary()
	return c.prog, nil
}

// detectFastBinary recognizes a top-level `cell op number` (or commutative
// `number op cell`) program so RunRaw can skip bytecode dispatch for numeric
// operands.
func (c *compiler) detectFastBinary() {
	p := c.prog
	if c.volatile || len(p.Code) != 4 || p.Code[3].Op != OpHalt {
		return
	}
	var refIdx, constIdx uint32
	constLeft := false
	switch {
	case p.Code[0].Op == OpLoadCell && p.Code[1].Op == OpPushConst:
		refIdx, constIdx = p.Code[0].A, p.Code[1].A
	case p.Code[0].Op == OpPushConst && p.Code[1].Op == OpLoadCell:
		if p.Code[2].Op != OpAdd && p.Code[2].Op != OpMul {
			return
		}
		constLeft = true
		constIdx, refIdx = p.Code[0].A, p.Code[1].A
	default:
		return
	}
	op := p.Code[2].Op
	switch op {
	case OpAdd, OpSub, OpMul, OpDiv:
	default:
		return
	}
	if int(refIdx) >= len(p.Refs) || int(constIdx) >= len(p.Consts) {
		return
	}
	k := p.Consts[constIdx]
	if k.Type != cell.TypeNumber || math.IsNaN(k.Num) || math.IsInf(k.Num, 0) {
		return
	}
	p.fastBinary = true
	p.fastOp = op
	p.fastRef = refIdx
	p.fastConst = k.Num
	p.fastConstLeft = constLeft
}

func (c *compiler) emit(op OpCode, a, b uint32) {
	c.prog.Code = append(c.prog.Code, Instruction{Op: op, A: a, B: b})
}

func (c *compiler) emitConst(k Const) {
	c.prog.Consts = append(c.prog.Consts, k)
	c.emit(OpPushConst, uint32(len(c.prog.Consts)-1), 0)
}

func (c *compiler) pushLocals(names ...string) {
	frame := make(map[string]bool, len(names))
	for _, n := range names {
		frame[strings.ToUpper(n)] = true
	}
	c.locals = append(c.locals, frame)
}

func (c *compiler) popLocals() {
	if len(c.locals) > 0 {
		c.locals = c.locals[:len(c.locals)-1]
	}
}

func (c *compiler) addLocal(name string) {
	if len(c.locals) == 0 {
		c.locals = append(c.locals, map[string]bool{})
	}
	c.locals[len(c.locals)-1][strings.ToUpper(name)] = true
}

// isLocalCallable reports whether name is bound by an enclosing LET/LAMBDA.
func (c *compiler) isLocalCallable(name string) bool {
	upper := strings.ToUpper(name)
	for i := len(c.locals) - 1; i >= 0; i-- {
		if c.locals[i][upper] {
			return true
		}
	}
	return false
}

// visibleLocals returns a flattened copy of the enclosing lexical names.
func (c *compiler) visibleLocals() []string {
	seen := make(map[string]bool)
	var out []string
	for _, frame := range c.locals {
		for n := range frame {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

func (c *compiler) emitLoadName(name string) {
	c.prog.Names = append(c.prog.Names, NameRef{Name: strings.ToUpper(name), Sheet: -1})
	c.emit(OpLoadName, uint32(len(c.prog.Names)-1), 0)
}

// compileNoTail lowers a subexpression that cannot be in tail position so a
// closure call nested inside an operator or argument is not mistaken for a
// tail call.
func (c *compiler) compileNoTail(n Node) error {
	saved := c.tail
	c.tail = false
	err := c.compile(n)
	c.tail = saved
	return err
}

func (c *compiler) compile(n Node) error {
	switch v := n.(type) {
	case *NumberNode:
		c.emitConst(Const{Type: cell.TypeNumber, Num: v.Value})
	case *StringNode:
		c.emitConst(Const{Type: cell.TypeString, Str: v.Value})
	case *BoolNode:
		c.emitConst(Const{Type: cell.TypeBool, Bool: v.Value})
	case *ErrorNode:
		c.emitConst(Const{Type: cell.TypeError, Err: v.Err})
	case *RefNode:
		if v.ExtBook != "" {
			c.prog.ExternalRefs = append(c.prog.ExternalRefs, ExternalRef{
				Book: v.ExtBook, Sheet: v.ExtSheet,
				R1: v.Coord.Row(), C1: v.Coord.Col(),
				R2: v.Coord.Row(), C2: v.Coord.Col(),
			})
			c.volatile = true
			c.emit(OpLoadExternalRef, uint32(len(c.prog.ExternalRefs)-1), 0)
			return nil
		}
		if v.HasSheetSpan && uint16(v.SheetEnd) != v.Coord.Sheet() {
			c.prog.Ranges3D = append(c.prog.Ranges3D, Range3D{
				SheetStart: v.Coord.Sheet(), SheetEnd: uint16(v.SheetEnd),
				R1: v.Coord.Row(), C1: v.Coord.Col(),
				R2: v.Coord.Row(), C2: v.Coord.Col(),
			})
			c.emit(OpLoadRange3D, uint32(len(c.prog.Ranges3D)-1), 0)
			return nil
		}
		c.prog.Refs = append(c.prog.Refs, v.Coord)
		c.emit(OpLoadCell, uint32(len(c.prog.Refs)-1), 0)
	case *RangeNode:
		r1, r2, col1, col2 := rangeBounds(v)
		switch {
		case v.ExtBook != "":
			c.prog.ExternalRefs = append(c.prog.ExternalRefs, ExternalRef{
				Book: v.ExtBook, Sheet: v.ExtSheet,
				R1: r1, C1: col1, R2: r2, C2: col2,
			})
			c.volatile = true
			c.emit(OpLoadExternalRef, uint32(len(c.prog.ExternalRefs)-1), 0)
		case v.From.Sheet() != v.To.Sheet():
			c.prog.Ranges3D = append(c.prog.Ranges3D, Range3D{
				SheetStart: v.From.Sheet(), SheetEnd: v.To.Sheet(),
				R1: r1, C1: col1, R2: r2, C2: col2,
			})
			c.emit(OpLoadRange3D, uint32(len(c.prog.Ranges3D)-1), 0)
		default:
			c.prog.Ranges = append(c.prog.Ranges, RangeRect{
				Sheet: v.From.Sheet(),
				R1:    r1, C1: col1,
				R2: r2, C2: col2,
			})
			c.emit(OpLoadRange, uint32(len(c.prog.Ranges)-1), 0)
		}
	case *UnionNode:
		for _, area := range v.Areas {
			if err := c.compileRefArg(area); err != nil {
				return err
			}
		}
		c.emit(OpMakeUnion, uint32(len(v.Areas)), 0)
	case *NameNode:
		c.prog.Names = append(c.prog.Names, NameRef{Name: strings.ToUpper(v.Name), Sheet: v.Sheet})
		c.emit(OpLoadName, uint32(len(c.prog.Names)-1), 0)
	case *StructRefNode:
		c.prog.StructRefs = append(c.prog.StructRefs, StructRef{
			Table:   v.Table,
			Column:  v.Column,
			Column2: v.Column2,
			Item:    v.Item,
		})
		c.emit(OpLoadStructRef, uint32(len(c.prog.StructRefs)-1), 0)
	case *ArrayNode:
		for _, elem := range v.Elems {
			if err := c.compileNoTail(elem); err != nil {
				return err
			}
		}
		c.emit(OpMakeArray, uint32(v.Rows), uint32(v.Cols))
	case *UnaryNode:
		if err := c.compileNoTail(v.X); err != nil {
			return err
		}
		if v.Op == TokMinus {
			c.emit(OpNegate, 0, 0)
		}
		// Unary plus is an identity operator in Excel: =+"123" keeps the text
		// and =+A1 returns A1's value unchanged (a blank reference displays as
		// 0 only because scalar formula results coerce blank to 0).
	case *PercentNode:
		if err := c.compileNoTail(v.X); err != nil {
			return err
		}
		c.emit(OpPercent, 0, 0)
	case *ImplicitNode:
		if err := c.compileNoTail(v.X); err != nil {
			return err
		}
		c.emit(OpIntersect, 0, 0)
	case *OmittedNode:
		c.emit(OpPushOmitted, 0, 0)
	case *SpillNode:
		// A bare reference keeps its coordinates so the VM can resolve the
		// spill rectangle from the workbook source.
		if ref, ok := v.X.(*RefNode); ok {
			if err := c.compileRefArg(ref); err != nil {
				return err
			}
		} else if err := c.compileNoTail(v.X); err != nil {
			return err
		}
		c.emit(OpSpillRef, 0, 0)
	case *InvokeNode:
		tail := c.tail
		if err := c.compileNoTail(v.Fn); err != nil {
			return err
		}
		for _, arg := range v.Args {
			if err := c.compileNoTail(arg); err != nil {
				return err
			}
		}
		c.emit(OpCallClosure, uint32(len(v.Args)), boolFlag(tail))
	case *BinaryNode:
		if err := c.compileNoTail(v.L); err != nil {
			return err
		}
		if err := c.compileNoTail(v.R); err != nil {
			return err
		}
		op, ok := binaryOpcode(v.Op)
		if !ok {
			return fmt.Errorf("formula: unsupported binary operator")
		}
		c.emit(op, 0, 0)
	case *CallNode:
		return c.compileCall(v)
	default:
		return fmt.Errorf("formula: unsupported AST node %T", n)
	}
	return nil
}

func (c *compiler) compileCall(v *CallNode) error {
	switch v.Name {
	case "LET":
		return c.compileLet(v)
	case "LAMBDA":
		return c.compileLambda(v)
	}
	id, fn, ok := LookupBuiltin(v.Name)
	if !ok {
		if c.isLocalCallable(v.Name) || (c.callable != nil && c.callable(v.Name)) {
			tail := c.tail
			c.emitLoadName(v.Name)
			for _, arg := range v.Args {
				if err := c.compileNoTail(arg); err != nil {
					return err
				}
			}
			c.emit(OpCallClosure, uint32(len(v.Args)), boolFlag(tail))
			return nil
		}
		return fmt.Errorf("formula: unknown function %q", v.Name)
	}
	if len(v.Args) < fn.MinArgs || (fn.MaxArgs >= 0 && len(v.Args) > fn.MaxArgs) {
		return fmt.Errorf("formula: %s expects %d..%d args, got %d",
			fn.Name, fn.MinArgs, fn.MaxArgs, len(v.Args))
	}
	if volatileBuiltins[fn.Name] {
		c.volatile = true
	}
	if dynamicBuiltins[fn.Name] {
		c.dynamic = true
	}
	if fn.Name == "CELL" {
		c.styleMeta = true
	}
	c.aggregates |= aggregateBuiltins[fn.Name]
	if fn.Lazy {
		return c.compileLazyCall(uint16(id), v.Name, v.Args)
	}
	tail := c.tail
	c.tail = false
	shapeOnly := fn.Name == "ROW" || fn.Name == "COLUMN" || fn.Name == "ROWS" || fn.Name == "COLUMNS"
	arrayCtx := legacyArrayContextArg(fn.Name)
	for i, arg := range v.Args {
		if shapeOnly && i == 0 {
			handled, err := c.compileShapeArg(arg)
			if err != nil {
				c.tail = tail
				return err
			}
			if handled {
				continue
			}
		}
		suspend := arrayCtx == legacyArrayAllArgs || (arrayCtx == legacyArrayArg0 && i == 0)
		if suspend {
			c.emit(OpLegacySuspend, 0, 0)
		}
		var err error
		if fn.RefArgs || (i == 0 && fn.RefArg0) || (i == 1 && fn.RefArg1) {
			err = c.compileRefArg(arg)
		} else {
			err = c.compile(arg)
		}
		if suspend {
			c.emit(OpLegacyResume, 0, 0)
		}
		if err != nil {
			c.tail = tail
			return err
		}
	}
	c.tail = tail
	if fn.RefFn != nil {
		c.emit(OpCallRef, uint32(id), uint32(len(v.Args)))
	} else {
		c.emit(OpCall, uint32(id), uint32(len(v.Args)))
	}
	return nil
}

// compileLet lowers LET(name1, value1, ..., body). Bindings evaluate
// sequentially into a fresh lexical scope; duplicate names shadow earlier ones.
func (c *compiler) compileLet(v *CallNode) error {
	if len(v.Args) < 3 || len(v.Args)%2 == 0 {
		return fmt.Errorf("formula: LET expects name/value pairs followed by a body")
	}
	c.emit(OpEnterScope, 0, 0)
	c.pushLocals()
	tail := c.tail
	for i := 0; i < len(v.Args)-1; i += 2 {
		nameNode, ok := v.Args[i].(*NameNode)
		if !ok || nameNode.Sheet >= 0 {
			return fmt.Errorf("formula: LET binding name must be an identifier")
		}
		c.addLocal(nameNode.Name)
		c.tail = false
		if err := c.compile(v.Args[i+1]); err != nil {
			return err
		}
		c.tail = tail
		c.prog.Locals = append(c.prog.Locals, strings.ToUpper(nameNode.Name))
		c.emit(OpBindLocal, uint32(len(c.prog.Locals)-1), 0)
	}
	c.tail = tail
	if err := c.compile(v.Args[len(v.Args)-1]); err != nil {
		return err
	}
	c.emit(OpLeaveScope, 0, 0)
	c.popLocals()
	return nil
}

// compileLambda lowers LAMBDA(p1, [p2], body) into a closure definition and an
// OpMakeLambda instruction.
func (c *compiler) compileLambda(v *CallNode) error {
	if len(v.Args) < 1 {
		return fmt.Errorf("formula: LAMBDA requires a body")
	}
	params := make([]LambdaParam, 0, len(v.Args)-1)
	seen := make(map[string]bool)
	for _, arg := range v.Args[:len(v.Args)-1] {
		var name string
		optional := false
		switch p := arg.(type) {
		case *NameNode:
			if p.Sheet >= 0 {
				return fmt.Errorf("formula: invalid LAMBDA parameter")
			}
			name = strings.ToUpper(p.Name)
		case *OptionalParamNode:
			name = strings.ToUpper(p.Name)
			optional = true
		default:
			return fmt.Errorf("formula: LAMBDA parameters must be identifiers")
		}
		if name == "" || seen[name] {
			return fmt.Errorf("formula: duplicate or empty LAMBDA parameter %q", name)
		}
		seen[name] = true
		params = append(params, LambdaParam{Name: name, Optional: optional})
	}

	sub := &compiler{prog: &Program{}, callable: c.callable}
	// Capture the enclosing lexical scope for compile-time call checks, then
	// add the parameters; the runtime scope is captured when the closure is
	// created.
	for _, n := range c.visibleLocals() {
		if len(sub.locals) == 0 {
			sub.locals = append(sub.locals, map[string]bool{})
		}
		sub.locals[0][n] = true
	}
	paramNames := make([]string, len(params))
	for i, p := range params {
		paramNames[i] = p.Name
	}
	sub.pushLocals(paramNames...)
	sub.tail = true
	if err := sub.compile(v.Args[len(v.Args)-1]); err != nil {
		return err
	}
	sub.prog.Code = append(sub.prog.Code, Instruction{Op: OpHalt})
	sub.prog.Volatile = sub.volatile
	if sub.prog.Volatile {
		c.volatile = true
	}
	sub.prog.Dynamic = sub.dynamic
	if sub.prog.Dynamic {
		c.dynamic = true
	}
	sub.prog.Aggregates = sub.aggregates
	c.aggregates |= sub.aggregates
	sub.prog.StyleMeta = sub.styleMeta
	if sub.prog.StyleMeta {
		c.styleMeta = true
	}
	c.prog.Lambdas = append(c.prog.Lambdas, LambdaDef{Params: params, Body: sub.prog})
	c.emit(OpMakeLambda, uint32(len(c.prog.Lambdas)-1), 0)
	return nil
}

// compileShapeArg compiles a reference used only for its geometry (ROW, COLUMN,
// ROWS, COLUMNS). Shape ranges are kept out of the value-precedent pool so a
// formula like =COLUMNS($G6:G6) in G6 is not treated as a circular reference.
func (c *compiler) compileShapeArg(n Node) (bool, error) {
	switch v := n.(type) {
	case *RefNode:
		if v.ExtBook != "" || (v.HasSheetSpan && uint16(v.SheetEnd) != v.Coord.Sheet()) {
			return false, nil
		}
		c.prog.ShapeRanges = append(c.prog.ShapeRanges, RangeRect{
			Sheet: v.Coord.Sheet(),
			R1:    v.Coord.Row(), C1: v.Coord.Col(),
			R2: v.Coord.Row(), C2: v.Coord.Col(),
		})
		c.emit(OpLoadShapeRange, uint32(len(c.prog.ShapeRanges)-1), 0)
		return true, nil
	case *RangeNode:
		if v.ExtBook != "" || v.From.Sheet() != v.To.Sheet() {
			return false, nil
		}
		r1, r2, c1, c2 := rangeBounds(v)
		c.prog.ShapeRanges = append(c.prog.ShapeRanges, RangeRect{
			Sheet: v.From.Sheet(),
			R1:    r1, C1: c1,
			R2: r2, C2: c2,
		})
		c.emit(OpLoadShapeRange, uint32(len(c.prog.ShapeRanges)-1), 0)
		return true, nil
	}
	return false, nil
}

// compileRefArg compiles a function's reference argument. A bare cell
// reference stays a reference (as a 1x1 range) so the built-in can inspect its
// coordinates; every other node compiles to a value as usual.
func (c *compiler) compileRefArg(n Node) error {
	if ref, ok := n.(*RefNode); ok && ref.ExtBook == "" && !(ref.HasSheetSpan && uint16(ref.SheetEnd) != ref.Coord.Sheet()) {
		c.prog.Ranges = append(c.prog.Ranges, RangeRect{
			Sheet: ref.Coord.Sheet(),
			R1:    ref.Coord.Row(), C1: ref.Coord.Col(),
			R2: ref.Coord.Row(), C2: ref.Coord.Col(),
		})
		c.emit(OpLoadRange, uint32(len(c.prog.Ranges)-1), 0)
		return nil
	}
	return c.compile(n)
}

// rangeBounds normalizes a RangeNode into inclusive row/column bounds.
func rangeBounds(v *RangeNode) (r1, r2, c1, c2 uint32) {
	switch {
	case v.WholeColumn:
		r1, r2 = 0, cell.MaxRows-1
		c1, c2 = v.From.Col(), v.To.Col()
		if c1 > c2 {
			c1, c2 = c2, c1
		}
	case v.WholeRow:
		r1, r2 = v.From.Row(), v.To.Row()
		if r1 > r2 {
			r1, r2 = r2, r1
		}
		c1, c2 = 0, cell.MaxCols-1
	default:
		r1, r2 = v.From.Row(), v.To.Row()
		if r1 > r2 {
			r1, r2 = r2, r1
		}
		c1, c2 = v.From.Col(), v.To.Col()
		if c1 > c2 {
			c1, c2 = c2, c1
		}
	}
	return r1, r2, c1, c2
}

// compileLazyCall emits a jump over the argument thunk code, compiles each
// argument into its own [Start,End) range, then emits OpCallLazy. Thunk slots
// are reserved up front so the call's thunks stay contiguous even when an
// argument itself contains a nested lazy call.
func (c *compiler) compileLazyCall(id uint16, name string, args []Node) error {
	jumpAt := len(c.prog.Code)
	c.prog.Code = append(c.prog.Code, Instruction{Op: OpJump})

	offset := len(c.prog.Thunks)
	for range args {
		c.prog.Thunks = append(c.prog.Thunks, ArgThunk{})
	}
	outerTail := c.tail
	for i, arg := range args {
		c.tail = outerTail && lazyArgInTailPosition(name, i, len(args))
		start := len(c.prog.Code)
		if err := c.compile(arg); err != nil {
			c.tail = outerTail
			return err
		}
		c.prog.Thunks[offset+i] = ArgThunk{Start: start, End: len(c.prog.Code)}
	}
	c.tail = outerTail

	c.prog.Code[jumpAt].A = uint32(len(c.prog.Code))
	c.prog.Code = append(c.prog.Code, Instruction{
		Op: OpCallLazy,
		A:  uint32(id),
		B:  uint32(offset),
		C:  uint32(len(args)),
	})
	return nil
}

func boolFlag(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

// lazyArgInTailPosition reports whether argument i of a lazy function is
// evaluated in tail position relative to the enclosing lambda body.
func lazyArgInTailPosition(name string, i, n int) bool {
	switch name {
	case "IF":
		return i == 1 || i == 2
	case "IFS":
		return i%2 == 1
	case "SWITCH":
		if i < 2 {
			return false
		}
		return i%2 == 0 || i == n-1
	case "CHOOSE":
		return i >= 1
	case "IFERROR", "IFNA":
		return i == 0 || i == 1
	}
	return false
}

func binaryOpcode(k TokenKind) (OpCode, bool) {
	switch k {
	case TokPlus:
		return OpAdd, true
	case TokMinus:
		return OpSub, true
	case TokStar:
		return OpMul, true
	case TokSlash:
		return OpDiv, true
	case TokCaret:
		return OpPow, true
	case TokAmp:
		return OpConcat, true
	case TokEq:
		return OpEq, true
	case TokNeq:
		return OpNeq, true
	case TokLt:
		return OpLt, true
	case TokLte:
		return OpLte, true
	case TokGt:
		return OpGt, true
	case TokGte:
		return OpGte, true
	}
	return 0, false
}
