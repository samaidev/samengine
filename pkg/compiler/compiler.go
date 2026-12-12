package compiler

import (
	"strconv"
	"fmt"
	"math"
	"strings"

	"github.com/samaidev/samengine/pkg/ast"
	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/value"
)

// Compiler walks the AST and emits bytecode.
type Compiler struct {
	// sourceText is the program text, used to give functions their own source.
	sourceText string
	fn          *bytecode.Function
	scopes      []*Scope
	scopeIdx    int
	stringPool  map[string]int32
	floatPool   map[float64]int32
	breakTargets    [][]int
	// finallyStack holds the finalizers currently in scope. A `return` inside
	// try/catch must run them before leaving the function.
	finallyStack []*ast.BlockStatement
	continueTargets [][]int
	labelBreaks     map[string][]int  // label -> break jump PCs
	labelContinues  map[string][]int  // label -> continue jump PCs
	labelStack      []string          // current labels
	pendingLabel    string            // label waiting to bind to the next loop
	icCounter   int32
	tempCounter int
	superSlot    int // slot for parent class in class with extends
	boundFnStack []map[*ast.FunctionDeclaration]bool

	// classSeq / classID give every class a compile-time unique id so private
	// names can be scoped per class: `#p` in class A and `#p` in class B are
	// different bindings per the spec, and a subclass redeclaring `#p` must not
	// clobber the parent's value. The id is baked into the property key.
	classSeq int
	classID  int

	// superName is the local-variable name that holds THIS class's parent
	// constructor. It must be unique per class: Scope.declare() dedupes by
	// name, so two `class ... extends ...` declarations in the same scope
	// used to share one slot and each overwrote the other's parent. A method
	// closure inside the first class then saw the second class's parent and
	// `super.m()` recursed into itself forever.
	superName string

	// inStaticMethod is set while a `static` method body is being compiled so
	// that `super.x` resolves against the parent CONSTRUCTOR. Static inheritance
	// is B.__proto__ = A, so reading A.prototype there is wrong: it yielded
	// undefined and made `static s(){ return super.s() + 'B' }` return
	// "undefinedB" instead of "AB".
	inStaticMethod bool
}

// Scope tracks variable bindings in a lexical scope.
type Scope struct {
	Names     map[string]int // name → local slot
	NextSlot  int
	Parent    *Scope
	IsFunction bool
	Upvalues   []bytecode.UpvalueInfo
}

// privateKey rewrites a "#name" key into a per-class unique key. Public names
// pass through untouched. The separator byte is not legal in an identifier, so
// a mangled key can never collide with a user-written property name.
func (c *Compiler) privateKey(name string) string {
	if len(name) == 0 || name[0] != '#' {
		return name
	}
	return value.PrivateKeyPrefix + strconv.Itoa(c.classID) + ":" + name[1:]
}

func newScope(parent *Scope, isFunction bool) *Scope {
	return &Scope{
		Names:      make(map[string]int),
		Parent:     parent,
		IsFunction: isFunction,
	}
}

func (s *Scope) declare(name string) int {
	if slot, ok := s.Names[name]; ok {
		return slot
	}
	slot := s.NextSlot
	s.Names[name] = slot
	s.NextSlot++
	return slot
}

// declareVar declares a var variable, hoisting it to the nearest function scope.
// This ensures var declarations are function-scoped, not block-scoped.
func (s *Scope) declareVar(name string) int {
	// Hoist to function scope
	fnScope := s
	for fnScope.Parent != nil && !fnScope.IsFunction {
		fnScope = fnScope.Parent
	}
	if slot, ok := fnScope.Names[name]; ok {
		return slot
	}
	slot := fnScope.NextSlot
	fnScope.Names[name] = slot
	fnScope.NextSlot++
	// Update NextSlot in all intermediate scopes to avoid slot conflicts
	for sc := s; sc != nil && sc != fnScope; sc = sc.Parent {
		sc.NextSlot = fnScope.NextSlot
	}
	return slot
}

func (s *Scope) resolve(name string) (int, bool) {
	if slot, ok := s.Names[name]; ok {
		return slot, true
	}
	// Don't cross function boundary — use resolveUpvalue for that
	if s.Parent != nil && !s.IsFunction {
		return s.Parent.resolve(name)
	}
	return 0, false
}

// resolveUpvalue finds a variable in an enclosing function scope.
// Returns (upvalueIndex, true) if found across a function boundary.
//
// Intermediate block scopes must be traversed, not jumped over: a closure
// created inside a loop body sees that body's block scope as its parent, and
// the captured `var` lives in the enclosing function. Looking only at
// s.Parent.Names missed it, so closures made inside a block captured nothing
// and read undefined -- visible as "for(var i...) push(function(){return i})"
// producing undefined even though the identical closure at function top level
// worked.
func (s *Scope) resolveUpvalue(name string) (int, bool) {
	if s.Parent == nil {
		return 0, false
	}
	// Walk out through enclosing block scopes to the nearest function scope.
	// `crossed` counts function boundaries passed, which decides whether the
	// result is a local slot or a chained upvalue.
	src := s.Parent
	viaBlock := false
	for src != nil && !src.IsFunction {
		if slot, ok := src.Names[name]; ok {
			// Not a function boundary: it is still a plain local slot of the
			// enclosing function frame.
			return s.addUpvalue(bytecode.UpvalueInfo{IsLocal: true, Index: slot})
		}
		src = src.Parent
		viaBlock = true
	}
	if src == nil {
		return 0, false
	}
	_ = viaBlock
	// src is the nearest enclosing function scope.
	if slot, ok := src.Names[name]; ok {
		return s.addUpvalue(bytecode.UpvalueInfo{IsLocal: true, Index: slot})
	}
	// Otherwise it is one level further out: chain an upvalue through src.
	if idx, ok := src.resolveUpvalue(name); ok {
		return s.addUpvalue(bytecode.UpvalueInfo{IsLocal: false, Index: idx})
	}
	return 0, false
}

// addUpvalue records uv on this scope (deduplicated) and returns its index.
func (s *Scope) addUpvalue(uv bytecode.UpvalueInfo) (int, bool) {
	for i, existing := range s.Upvalues {
		if existing == uv {
			return i, true
		}
	}
	s.Upvalues = append(s.Upvalues, uv)
	return len(s.Upvalues) - 1, true
}

// New creates a Compiler for a top-level script.
func New() *Compiler {
	c := &Compiler{
		fn:         bytecode.NewFunction("<main>", 0),
		stringPool: make(map[string]int32),
		floatPool:  make(map[float64]int32),
		breakTargets:    make([][]int, 0, 8),
		continueTargets: make([][]int, 0, 8),
		labelBreaks:    make(map[string][]int),
		labelContinues: make(map[string][]int),
	}
	c.scopes = []*Scope{newScope(nil, true)}
	return c
}


// --- emit helpers ---

func (c *Compiler) emit(op bytecode.Opcode, operand int32, line int) int {
	return c.fn.Emit(op, operand, line)
}

func (c *Compiler) allocICSlot() int32 {
	slot := c.icCounter
	c.icCounter++
	return slot
}

func (c *Compiler) emitWithIC(op bytecode.Opcode, operand, aux, ic int32) int {
	pc := c.fn.CurrentPC()
	c.fn.Instructions = append(c.fn.Instructions, bytecode.Instruction{
		Op: op, Operand: operand, Line: int(aux), ICSlot: ic,
	})
	return pc
}

func (c *Compiler) emitString(s string) int32 {
	if idx, ok := c.stringPool[s]; ok {
		return idx
	}
	idx := c.fn.AddConstant(s)
	c.stringPool[s] = idx
	return idx
}

// emitConstant appends an arbitrary constant (string, float64, []string, ...)
// to the function's constant pool and returns its index.
func (c *Compiler) emitConstant(v interface{}) int32 {
	idx := int32(len(c.fn.Constants))
	c.fn.Constants = append(c.fn.Constants, v)
	return idx
}

func (c *Compiler) emitFloat(f float64) int32 {
	if idx, ok := c.floatPool[f]; ok {
		return idx
	}
	idx := c.fn.AddConstant(f)
	c.floatPool[f] = idx
	return idx
}

func (c *Compiler) currentScope() *Scope {
	return c.scopes[len(c.scopes)-1]
}

func (c *Compiler) pushScope(isFunction bool) {
	parent := c.currentScope()
	s := newScope(parent, isFunction)
	if !isFunction {
		s.NextSlot = parent.NextSlot
	}
	c.scopes = append(c.scopes, s)
}

func (c *Compiler) popScope() {
	if len(c.scopes) > 1 {
		s := c.scopes[len(c.scopes)-1]
		if !s.IsFunction {
			parent := c.scopes[len(c.scopes)-2]
			if s.NextSlot > parent.NextSlot {
				parent.NextSlot = s.NextSlot
			}
		}
	}
	c.scopes = c.scopes[:len(c.scopes)-1]
}

// --- Statement compilation ---

func (c *Compiler) compileStatement(node ast.Statement) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.ExpressionStatement:
		c.compileExpression(n.Expression)
		// Don't POP here — Compile() handles popping between statements
	case *ast.VariableDeclaration:
		c.compileVariableDeclaration(n)
	case *ast.FunctionDeclaration:
		c.compileFunctionDeclaration(n)
	case *ast.BlockStatement:
		c.compileBlock(n)
	case *ast.IfStatement:
		c.compileIf(n)
	case *ast.WhileStatement:
		c.compileWhile(n)
	case *ast.DoWhileStatement:
		c.compileDoWhile(n)
	case *ast.ForStatement:
		c.compileFor(n)
	case *ast.ReturnStatement:
		c.compileReturn(n)
	case *ast.ForInStatement:
		c.compileForIn(n)
	case *ast.BreakStatement:
		if n.Label != "" {
			// Labeled break: jump to end of labeled statement
			jmpPC := c.emit(bytecode.OP_JUMP, 0, 0)
			c.labelBreaks[n.Label] = append(c.labelBreaks[n.Label], jmpPC)
		} else if len(c.breakTargets) > 0 {
			jmpPC := c.emit(bytecode.OP_JUMP, 0, 0)
			c.breakTargets[len(c.breakTargets)-1] = append(c.breakTargets[len(c.breakTargets)-1], jmpPC)
		} else {
			c.emit(bytecode.OP_JUMP, 0, 0)
		}
	case *ast.ContinueStatement:
		if n.Label != "" {
			// Labeled continue: jump to start of labeled loop
			jmpPC := c.emit(bytecode.OP_JUMP, 0, 0)
			c.labelContinues[n.Label] = append(c.labelContinues[n.Label], jmpPC)
		} else if len(c.continueTargets) > 0 {
			jmpPC := c.emit(bytecode.OP_JUMP, 0, 0)
			c.continueTargets[len(c.continueTargets)-1] = append(c.continueTargets[len(c.continueTargets)-1], jmpPC)
		} else {
			c.emit(bytecode.OP_JUMP, 0, 0)
		}
	case *ast.ThrowStatement:
		c.compileExpression(n.Argument)
		c.emit(bytecode.OP_THROW, 0, 0)
	case *ast.TryStatement:
		c.compileTry(n)
	case *ast.SwitchStatement:
		c.compileSwitch(n)
	case *ast.ClassDeclaration:
		c.compileClass(n)
	case *ast.EmptyStatement:
		// nothing
	case *ast.DebuggerStatement:
		c.emit(bytecode.OP_DEBUGGER, 0, 0)
	case *ast.ImportDeclaration:
		c.compileImport(n)
	case *ast.ExportDeclaration:
		c.compileExport(n)
	case *ast.LabeledStatement:
		labelName := n.Label.Name
		c.labelStack = append(c.labelStack, labelName)
		c.labelBreaks[labelName] = nil
		c.labelContinues[labelName] = nil
		// If the labeled statement is a loop, bind the label to it so that
		// `continue label` jumps to that loop's continue point (not an inner one).
		if isLoopStmt(n.Body) {
			c.pendingLabel = labelName
		}
		c.compileStatement(n.Body)
		// Patch all breaks with this label to here (after the labeled statement)
		for _, jmpPC := range c.labelBreaks[labelName] {
			c.fn.Patch(jmpPC, int32(c.fn.CurrentPC()))
		}
		delete(c.labelBreaks, labelName)
		delete(c.labelContinues, labelName)
		c.labelStack = c.labelStack[:len(c.labelStack)-1]
	default:
		// Unhandled statement type — emit NOP
		c.emit(bytecode.OP_NOP, 0, 0)
	}
}

// isScriptTopLevel reports whether emission currently happens at the outermost
// script scope (not inside a function or block).
func (c *Compiler) isScriptTopLevel() bool {
	return len(c.scopes) == 1 && c.fn != nil && c.fn.Name == "<main>"
}

func (c *Compiler) compileVariableDeclaration(n *ast.VariableDeclaration) {
	for _, d := range n.Declarations {
		if d.Name == nil && d.Init != nil {
			// Destructuring: Init is an AssignmentExpression with pattern as Left
			if assign, ok := d.Init.(*ast.AssignmentExpression); ok {
				c.compileExpression(assign.Right)
				c.compileDestructuring(assign.Left)
			}
			continue
		}
		if ident, ok := d.Name.(*ast.Identifier); ok {
			// `var` at script top level is a property of the global object, but
			// `let`/`const` are lexically scoped even at the top: `{ let x = 2 }`
			// must shadow, not overwrite, an outer x. Only var may reach the
			// global object here; let/const always use a slot in their own
			// scope, which is what the enclosing pushScope gives a block.
			if c.isScriptTopLevel() && n.Kind == "var" {
				if d.Init != nil {
					c.compileExpression(d.Init)
					nameIdx := c.emitString(c.privateKey(ident.Name))
					c.emit(bytecode.OP_STORE_GLOBAL, nameIdx, 0)
				}
				continue
			}
			var slot int
			if n.Kind == "var" {
				slot = c.currentScope().declareVar(ident.Name)
			} else {
				slot = c.currentScope().declare(ident.Name)
			}
			if d.Init != nil {
				c.compileExpression(d.Init)
				c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
			} else if n.Kind != "var" {
				// `let a;` / `const a` have no initialiser but the declaration
				// still completes the binding: the name becomes undefined, it does
				// not stay in its temporal dead zone. The slot was seeded with the
				// TDZ sentinel by hoistLexicalDeclarations, so it has to be
				// overwritten here or every later read throws ReferenceError.
				c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
				c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
			}
		} else {
			// Destructuring pattern
			if d.Init != nil {
				c.compileExpression(d.Init)
				c.compileDestructuring(d.Name)
			}
		}
		continue
	}
}

// hoistFunctionDeclarations pre-declares every function declaration of a
// statement list in the current scope. JavaScript hoists function
// declarations, so two mutually recursive top-level functions must both be
// visible while either body is compiled. Without this, the first function
// resolves its sibling through LOAD_GLOBAL while the second captures it as
// an upvalue box created before the slot had been assigned, which yields
// undefined at runtime. Scope.declare is idempotent, so calling this more
// than once is harmless.
func (c *Compiler) hoistFunctionDeclarations(stmts []ast.Statement) {
	// At script top level declarations belong to the global object, so there is
	// no local slot to reserve: compileFunctionDeclaration emits
	// OP_STORE_GLOBAL for them and every reference goes through
	// OP_LOAD_GLOBAL. Declaring a slot here anyway made the script reference
	// its own functions through OP_LOAD_LOCAL while nested functions looked
	// them up on the global object, where nothing had been stored.
	if c.isScriptTopLevel() {
		return
	}
	for _, stmt := range stmts {
		fd, ok := stmt.(*ast.FunctionDeclaration)
		if !ok || fd.Name == nil {
			continue
		}
		// Reserve the slot so every function in this scope resolves the name
		// identically (as a local/upvalue) while bodies are compiled. The value
		// is still stored in source order by compileFunctionDeclaration.
		c.currentScope().declare(fd.Name.Name)
	}
}

// hoistVarDeclarations reserves a slot for every `var` in the body before any
// statement is compiled.
//
// Function declarations used to be the only thing hoisted, so a nested
// function's body was compiled while the enclosing `var`s had not been declared
// yet and its references resolved to globals:
//
//	(function(){
//	   var calls = 0;
//	   function g(){ calls++; return calls }   // compiled as a GLOBAL access
//	   g(); g();
//	   return calls                            // 0, not 2
//	})()
//
// JS hoists every var of a function to the top of that function, so the slots
// must exist before anything -- including nested function bodies -- is
// compiled. Blocks are traversed because `var` is function-scoped; nested
// functions are not, since their vars belong to their own frames.
func (c *Compiler) hoistVarDeclarations(stmts []ast.Statement) {
	if c.isScriptTopLevel() {
		return
	}
	c.walkVarDeclarations(stmts)
}

func (c *Compiler) walkVarDeclarations(stmts []ast.Statement) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *ast.VariableDeclaration:
			// Only `var` is function-scoped. Declaring a let/const name here
			// hoisted it into the surrounding function scope, which both put it
			// outside its block and made hoistLexicalDeclarations skip it (the
			// name already existed, so no TDZ sentinel was seeded) — that is why
			// `var r = typeof L; let L = 1` read undefined instead of throwing.
			if s.Kind != "var" {
				continue
			}
			for _, d := range s.Declarations {
				if ident, ok := d.Name.(*ast.Identifier); ok {
					c.currentScope().declareVar(ident.Name)
				}
			}
		case *ast.BlockStatement:
			c.walkVarDeclarations(s.Body)
		case *ast.IfStatement:
			c.walkVarStmt(s.Consequent)
			c.walkVarStmt(s.Alternate)
		case *ast.ForStatement:
			c.walkVarStmt(s.Body)
		case *ast.ForInStatement:
			c.walkVarStmt(s.Body)
		case *ast.WhileStatement:
			c.walkVarStmt(s.Body)
		case *ast.DoWhileStatement:
			c.walkVarStmt(s.Body)
		case *ast.TryStatement:
			if s.Block != nil {
				c.walkVarDeclarations(s.Block.Body)
			}
			if s.Finalizer != nil {
				c.walkVarDeclarations(s.Finalizer.Body)
			}
		case *ast.SwitchStatement:
			for _, cs := range s.Cases {
				c.walkVarDeclarations(cs.Consequent)
			}
		case *ast.LabeledStatement:
			c.walkVarStmt(s.Body)
		}
	}
}

// walkVarStmt applies the var-walk to one nested statement.
func (c *Compiler) walkVarStmt(stmt ast.Statement) {
	if stmt == nil {
		return
	}
	if b, ok := stmt.(*ast.BlockStatement); ok {
		c.walkVarDeclarations(b.Body)
		return
	}
	c.walkVarDeclarations([]ast.Statement{stmt})
}

// boundFnMark records that a prologue already emitted fd's value.
func (c *Compiler) boundFnMark(fd *ast.FunctionDeclaration) {
	if n := len(c.boundFnStack); n > 0 {
		c.boundFnStack[n-1][fd] = true
	}
}

// boundFnHas reports whether the innermost body already bound fd.
func (c *Compiler) boundFnHas(fd *ast.FunctionDeclaration) bool {
	if n := len(c.boundFnStack); n > 0 {
		return c.boundFnStack[n-1][fd]
	}
	return false
}

// hasUseStrictDirective reports whether a statement list opens with the
// "use strict" directive. Only the directive prologue counts: a string
// expression anywhere later in the body is just a string.
func hasUseStrictDirective(stmts []ast.Statement) bool {
	for _, st := range stmts {
		es, ok := st.(*ast.ExpressionStatement)
		if !ok {
			return false
		}
		lit, ok := es.Expression.(*ast.Literal)
		if !ok {
			return false
		}
		if s, ok := lit.Value.(string); ok && s == "use strict" {
			return true
		}
	}
	return false
}

func (c *Compiler) compileFunctionDeclaration(n *ast.FunctionDeclaration) {
	subFn := bytecode.NewFunction(n.Name.Name, len(n.Params))
	subFn.Source = c.funcSourceAt(n.Pos(), false)
	subFn.Source = n.Source
	subFn.IsStrict = hasUseStrictDirective(n.Body.Body)
	subFn.IsGenerator = n.IsGenerator
	subFn.IsAsync = n.IsAsync
	c.pushScope(true)
	paramSlots := make([]int, len(n.Params))
	for i, param := range n.Params {
		paramSlots[i] = c.currentScope().declare(param.Name)
	}
	selfSlot := c.currentScope().declare(n.Name.Name)
	subFn.SelfSlot = selfSlot
	prevFn := c.fn
	prevStringPool := c.stringPool
	prevFloatPool := c.floatPool
	c.stringPool = make(map[string]int32)
	c.floatPool = make(map[float64]int32)
	c.fn = subFn
	// Default parameters
	for i := range n.Params {
		if i < len(n.Defaults) && n.Defaults[i] != nil {
			// OP_JUMP_IF_NOT_UNDEF always pops, so the value has to be
			// duplicated before testing it. The old sequence emitted
			//   LOAD_LOCAL p / JUMP_IF_NOT_UNDEF / ... / STORE_LOCAL p
			// with a second STORE_LOCAL on the "has value" path -- but the
			// jump had already popped the only copy, so that STORE_LOCAL
			// wrote whatever happened to be below it on the stack and
			// clobbered the argument. `function h({a,b}={})` therefore
			// dropped its object argument depending on caller stack depth.
			c.emit(bytecode.OP_LOAD_LOCAL, int32(paramSlots[i]), 0)
			c.emit(bytecode.OP_DUP, 0, 0)
			jumpHasValue := c.emit(bytecode.OP_JUMP_IF_NOT_UNDEF, 0, 0)
			c.emit(bytecode.OP_POP, 0, 0)
			c.compileExpression(n.Defaults[i])
			c.emit(bytecode.OP_STORE_LOCAL, int32(paramSlots[i]), 0)
			c.fn.Patch(jumpHasValue, int32(c.fn.CurrentPC()))
		}
	}
	if n.RestParam != nil {
		restSlot := c.currentScope().declare(n.RestParam.Name)
		subFn.RestParamSlot = restSlot
		subFn.RestParamCount = len(n.Params)
		c.emit(bytecode.OP_REST_COLLECT, int32(restSlot), 0)
	}
	c.hoistFunctionDeclarations(n.Body.Body)
	// Every `var` in the body needs a slot before any statement (or nested
	// function body) is compiled; see hoistVarDeclarations.
	c.hoistVarDeclarations(n.Body.Body)
	// Function-body let / const / class are in their dead zone until the
	// declaration runs, so a reference on an earlier line throws instead of
	// reading undefined (or leaking to an outer binding of the same name).
	c.hoistLexicalDeclarations(n.Body.Body)
	// Bind every hoisted declaration before the first statement runs, so
	// calling a function above its declaration works (JS semantics).
	c.boundFnStack = append(c.boundFnStack, make(map[*ast.FunctionDeclaration]bool))
	for _, stmt := range n.Body.Body {
		if fd, ok := stmt.(*ast.FunctionDeclaration); ok && fd.Name != nil {
			c.compileFunctionDeclaration(fd)
			c.boundFnMark(fd)
		}
	}
	c.compileStatementsPop(n.Body.Body, len(n.Body.Body))
	c.boundFnStack = c.boundFnStack[:len(c.boundFnStack)-1]
	c.emit(bytecode.OP_RETURN_UNDEF, 0, 0)
	c.fn = prevFn
	c.stringPool = prevStringPool
	c.floatPool = prevFloatPool
	subFn.LocalCount = c.currentScope().NextSlot
	subFn.UpvalueInfos = c.currentScope().Upvalues
	c.popScope()

	idx := c.fn.AddConstant(subFn)
	c.emit(bytecode.OP_PUSH_FUNC, idx, 0)
	// Top-level function declarations live on the global object, exactly like
	// top-level `var`: a nested function resolves them through OP_LOAD_GLOBAL.
	// Binding them to a script-local slot made every call between sibling
	// top-level functions return undefined, because the callee looked the name
	// up on the global object and found nothing there. That is what turned
	// `for(...){ s = s + g(i) }` into NaN.
	if c.isScriptTopLevel() {
		nameIdx := c.emitString(c.privateKey(n.Name.Name))
		c.emit(bytecode.OP_STORE_GLOBAL, nameIdx, 0)
	} else {
		slot := c.currentScope().declare(n.Name.Name)
		c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
	}
}

// compileBodyStatements compiles a statement list, dropping the expression
// value of every non-final expression statement. Those values are otherwise
// never consumed and leak stack slots, which made later ADD/MUL opcodes read
// stale numbers (inc()+inc() evaluated to 4 instead of 3). The final statement
// keeps its value because `Compile` uses it as the script result.
// hoistLexicalDeclarations reserves a slot for every let / const / class
// declared directly in stmts and seeds each one with the temporal-dead-zone
// sentinel.
//
// JavaScript hoists these bindings to the top of their block, but leaves them
// uninitialised until control reaches the declaration. Reading one before that
// point throws ReferenceError rather than yielding undefined, and that window
// is observable:
//
//	typeof C            // ReferenceError, not "undefined"
//	class C {}
//
// Seeding the slot up front is what creates the window: OP_STORE_LOCAL in
// compileVariableDeclaration / compileClass later overwrites the sentinel with
// the real value. Reads are checked in the interpreter (OP_LOAD_LOCAL /
// OP_LOAD_UPVALUE), which is also where a shadowed outer binding is caught —
// the inner slot exists from the top of the block, so the name resolves to the
// sentinel instead of falling through to the enclosing scope.
//
// Only direct children are scanned: a nested block declares into its own scope
// and runs this same prologue there.
func (c *Compiler) hoistLexicalDeclarations(stmts []ast.Statement) {
	for _, stmt := range stmts {
		switch n := stmt.(type) {
		case *ast.VariableDeclaration:
			if n.Kind != "let" && n.Kind != "const" {
				continue
			}
			for _, d := range n.Declarations {
				ident, ok := d.Name.(*ast.Identifier)
				if !ok {
					// Destructuring patterns bind several names; collect them
					// from the pattern so they are in the dead zone too.
					for _, name := range patternBindingNames(d.Name) {
						c.seedTDZ(name)
					}
					continue
				}
				c.seedTDZ(ident.Name)
			}
		case *ast.ClassDeclaration:
			if n.Name != nil {
				c.seedTDZ(n.Name.Name)
			}
		}
	}
}

// seedTDZ declares name in the current scope and initialises its slot with the
// sentinel. An already-declared name (a duplicate declaration, or a slot
// reserved by compileClass) keeps its slot; re-seeding it would be harmless but
// pointless once the class prologue has run.
func (c *Compiler) seedTDZ(name string) {
	if name == "" {
		return
	}
	scope := c.currentScope()
	if _, exists := scope.Names[name]; exists {
		return
	}
	slot := scope.declare(name)
	if c.fn.LocalNames == nil {
		c.fn.LocalNames = make(map[int]string)
	}
	if _, ok := c.fn.LocalNames[slot]; !ok {
		c.fn.LocalNames[slot] = name
	}
	c.emit(bytecode.OP_PUSH_TDZ, 0, 0)
	c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
}

// patternBindingNames walks a binding pattern and returns every identifier it
// binds, so `let {a, b: [c]} = o` puts a, b and c in the dead zone.
func patternBindingNames(expr ast.Expression) []string {
	var out []string
	var walk func(ast.Expression)
	walk = func(e ast.Expression) {
		switch n := e.(type) {
		case *ast.Identifier:
			out = append(out, n.Name)
		case *ast.ObjectPattern:
			for _, prop := range n.Properties {
				if prop.Value != nil {
					walk(prop.Value)
				}
			}
			if n.Rest != nil {
				walk(n.Rest)
			}
		case *ast.ArrayPattern:
			for _, el := range n.Elements {
				if el != nil {
					walk(el)
				}
			}
			if n.Rest != nil {
				walk(n.Rest)
			}
		}
	}
	walk(expr)
	return out
}


func (c *Compiler) compileBodyStatements(stmts []ast.Statement) {
	// Lexical declarations must be in their dead zone before any statement of
	// this block is compiled, so a preceding reference resolves to the sentinel
	// instead of leaking to an outer binding or the global object.
	c.hoistLexicalDeclarations(stmts)
	c.compileStatementsPop(stmts, len(stmts)-1)
}

// compileStatementsPop compiles the list and pops every expression statement
// at an index below keepFrom (keepFrom = len(stmts) means pop them all).
func (c *Compiler) compileStatementsPop(stmts []ast.Statement, keepFrom int) {
	for i, stmt := range stmts {
		if fd, ok := stmt.(*ast.FunctionDeclaration); ok && c.boundFnHas(fd) {
			continue
		}
		c.compileStatement(stmt)
		if i < keepFrom {
			if _, isExpr := stmt.(*ast.ExpressionStatement); isExpr {
				c.emit(bytecode.OP_POP, 0, 0)
			}
		}
	}
}

func (c *Compiler) compileBlock(n *ast.BlockStatement) {
	c.pushScope(false)
	// A block keeps its last statement's value: `if (t) { a } else { b }` and
	// similar forms consume it. Loop bodies are the one place where that value
	// is dead and would leak a slot per iteration, so they use
	// compileLoopBody instead of relying on this.
	c.compileBodyStatements(n.Body)
	c.popScope()
}

// compileLoopBody compiles a loop body whose value is discarded. Keeping the
// last expression statement's value here leaked one evaluation-stack slot per
// iteration, which walked the operands of the next ADD out of reach and made
// `for(...){ s = s + f(i) }` produce NaN.
func (c *Compiler) compileLoopBody(stmt ast.Statement) {
	if blk, ok := stmt.(*ast.BlockStatement); ok {
		c.pushScope(false)
		c.compileStatementsPop(blk.Body, len(blk.Body))
		c.popScope()
		return
	}
	c.compileStatementsPop([]ast.Statement{stmt}, 1)
}

func (c *Compiler) compileIf(n *ast.IfStatement) {
	c.compileExpression(n.Test)
	jumpFalse := c.emit(bytecode.OP_JUMP_IF_FALSE, 0, 0)
	c.compileStatement(n.Consequent)
	if n.Alternate != nil {
		jumpEnd := c.emit(bytecode.OP_JUMP, 0, 0)
		c.fn.Patch(jumpFalse, int32(c.fn.CurrentPC()))
		c.compileStatement(n.Alternate)
		c.fn.Patch(jumpEnd, int32(c.fn.CurrentPC()))
	} else {
		c.fn.Patch(jumpFalse, int32(c.fn.CurrentPC()))
	}
}


// isLoopStmt reports whether a statement is a loop (for/while/do-while/for-in/for-of).
func isLoopStmt(s ast.Statement) bool {
	switch s.(type) {
	case *ast.ForStatement, *ast.WhileStatement, *ast.DoWhileStatement, *ast.ForInStatement:
		return true
	}
	return false
}

func (c *Compiler) patchLabeledContinues(loopStartPC int) {
	// Only the loop that a label was bound to (pendingLabel) may consume
	// that label's continue jumps. Inner loops must not steal them.
	if c.pendingLabel == "" {
		return
	}
	label := c.pendingLabel
	c.pendingLabel = "" // consumed by this loop
	if continues, ok := c.labelContinues[label]; ok {
		for _, jmpPC := range continues {
			c.fn.Patch(jmpPC, int32(loopStartPC))
		}
		c.labelContinues[label] = nil
	}
}

func (c *Compiler) compileWhile(n *ast.WhileStatement) {
	ownLabel := c.pendingLabel
	c.pendingLabel = ""
	loopStart := c.fn.CurrentPC()
	c.continueTargets = append(c.continueTargets, nil)
	ctIdx := len(c.continueTargets) - 1
	c.breakTargets = append(c.breakTargets, nil)
	btIdx := len(c.breakTargets) - 1
	c.compileExpression(n.Test)
	jumpEnd := c.emit(bytecode.OP_JUMP_IF_FALSE, 0, 0)
	c.compileLoopBody(n.Body)
	c.emit(bytecode.OP_JUMP, int32(loopStart), 0)
	for _, jmpPC := range c.continueTargets[ctIdx] {
		c.fn.Patch(jmpPC, int32(loopStart))
	}
	c.fn.Patch(jumpEnd, int32(c.fn.CurrentPC()))
	c.pendingLabel = ownLabel
	c.patchLabeledContinues(loopStart)
	for _, jmpPC := range c.breakTargets[btIdx] {
		c.fn.Patch(jmpPC, int32(c.fn.CurrentPC()))
	}
	c.breakTargets = c.breakTargets[:btIdx]
	c.continueTargets = c.continueTargets[:ctIdx]
}

func (c *Compiler) compileDoWhile(n *ast.DoWhileStatement) {
	ownLabel := c.pendingLabel
	c.pendingLabel = ""
	loopStart := c.fn.CurrentPC()
	c.continueTargets = append(c.continueTargets, nil)
	ctIdx := len(c.continueTargets) - 1
	c.breakTargets = append(c.breakTargets, nil)
	btIdx := len(c.breakTargets) - 1
	c.compileLoopBody(n.Body)
	testPC := c.fn.CurrentPC()
	for _, jmpPC := range c.continueTargets[ctIdx] {
		c.fn.Patch(jmpPC, int32(testPC))
	}
	c.compileExpression(n.Test)
	c.emit(bytecode.OP_JUMP_IF_TRUE, int32(loopStart), 0)
	c.pendingLabel = ownLabel
	c.patchLabeledContinues(testPC)
	for _, jmpPC := range c.breakTargets[btIdx] {
		c.fn.Patch(jmpPC, int32(c.fn.CurrentPC()))
	}
	c.breakTargets = c.breakTargets[:btIdx]
	c.continueTargets = c.continueTargets[:ctIdx]
}

func (c *Compiler) compileFor(n *ast.ForStatement) {
	// This loop owns the label set by an enclosing LabeledStatement (if any).
	ownLabel := c.pendingLabel
	c.pendingLabel = ""
	c.breakTargets = append(c.breakTargets, nil)
	btIdx := len(c.breakTargets) - 1
	c.pushScope(false)
	freshMask := 0
	if n.Init != nil {
		c.compileStatement(n.Init)
		// Resolve only after the declaration has been compiled: before that the
		// name does not exist in the scope and every lookup fails.
		if decl, ok := n.Init.(*ast.VariableDeclaration); ok && decl.Kind != "var" {
			for _, d := range decl.Declarations {
				if id, ok2 := d.Name.(*ast.Identifier); ok2 {
					if slot, hit := c.currentScope().resolve(id.Name); hit && slot >= 0 && slot < 31 {
						freshMask |= 1 << uint(slot)
					}
				}
			}
		}
	}
	loopStart := c.fn.CurrentPC()
	c.continueTargets = append(c.continueTargets, nil)
	ctIdx := len(c.continueTargets) - 1
	continuePC := loopStart // default: no update, continue goes to test
	if n.Test != nil {
		c.compileExpression(n.Test)
		jumpEnd := c.emit(bytecode.OP_JUMP_IF_FALSE, 0, 0)
		c.compileLoopBody(n.Body)
		// continue target is the update expression, not loopStart
		continuePC = c.fn.CurrentPC()
		for _, jmpPC := range c.continueTargets[ctIdx] {
			c.fn.Patch(jmpPC, int32(continuePC))
		}
		// Snapshot the loop bindings before the update runs: the body's
		// closures must keep this iteration's value, and the update is about
		// to overwrite it.
		if freshMask != 0 {
			c.emit(bytecode.OP_FRESH_LOOP_BINDING, int32(freshMask), 0)
		}
		if n.Update != nil {
			c.compileExpression(n.Update)
			c.emit(bytecode.OP_POP, 0, 0)
		}
		c.emit(bytecode.OP_JUMP, int32(loopStart), 0)
		c.fn.Patch(jumpEnd, int32(c.fn.CurrentPC()))
	} else {
		c.compileLoopBody(n.Body)
		continuePC = c.fn.CurrentPC()
		for _, jmpPC := range c.continueTargets[ctIdx] {
			c.fn.Patch(jmpPC, int32(continuePC))
		}
		// Snapshot the loop bindings before the update runs: the body's
		// closures must keep this iteration's value, and the update is about
		// to overwrite it.
		if freshMask != 0 {
			c.emit(bytecode.OP_FRESH_LOOP_BINDING, int32(freshMask), 0)
		}
		if n.Update != nil {
			c.compileExpression(n.Update)
			c.emit(bytecode.OP_POP, 0, 0)
		}
		c.emit(bytecode.OP_JUMP, int32(loopStart), 0)
	}
	c.pendingLabel = ownLabel
	c.patchLabeledContinues(continuePC)
	// patch plain breaks to the loop end
	for _, jmpPC := range c.breakTargets[btIdx] {
		c.fn.Patch(jmpPC, int32(c.fn.CurrentPC()))
	}
	c.breakTargets = c.breakTargets[:btIdx]
	c.continueTargets = c.continueTargets[:ctIdx]
	c.popScope()
}

func (c *Compiler) compileReturn(n *ast.ReturnStatement) {
	// A return inside try/catch must run the finalizer before leaving, and a
	// return inside the finalizer overrides the value being carried out.
	if len(c.finallyStack) == 0 {
		if n.Argument == nil {
			c.emit(bytecode.OP_RETURN_UNDEF, 0, 0)
			return
		}
		c.compileExpression(n.Argument)
		c.emit(bytecode.OP_RETURN, 0, 0)
		return
	}

	// Park the value: the finalizer may use the operand stack freely.
	if n.Argument == nil {
		c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
	} else {
		c.compileExpression(n.Argument)
	}
	retSlot := c.currentScope().declare("__ret_val__")
	c.emit(bytecode.OP_STORE_LOCAL, int32(retSlot), 0)

	// Run pending finalizers innermost-first. Clear the stack while compiling
	// them so a `return` inside a finalizer does not re-enter itself.
	pending := make([]*ast.BlockStatement, len(c.finallyStack))
	copy(pending, c.finallyStack)
	c.finallyStack = nil
	for i := len(pending) - 1; i >= 0; i-- {
		c.compileStatement(pending[i])
	}
	c.finallyStack = pending

	c.emit(bytecode.OP_LOAD_LOCAL, int32(retSlot), 0)
	c.emit(bytecode.OP_RETURN, 0, 0)
}

func (c *Compiler) compileTry(n *ast.TryStatement) {
	// While try and catch compile the finalizer is in scope, so a return in
	// either runs it first (ECMA-262: the finalizer runs on every completion
	// path, and its own completion wins).
	if n.Finalizer != nil {
		c.finallyStack = append(c.finallyStack, n.Finalizer)
	}
	catchTarget := c.emit(bytecode.OP_PUSH_HANDLER, 0, 0) // backpatch
	c.compileStatement(n.Block)
	c.emit(bytecode.OP_POP_HANDLER, 0, 0)
	jumpEnd := c.emit(bytecode.OP_JUMP, 0, 0)
	c.fn.Patch(catchTarget, int32(c.fn.CurrentPC()))
	if n.Handler != nil {
		c.emit(bytecode.OP_ENTER_CATCH, 0, 0)
		if n.Handler.Param != nil {
			// The thrown value sits on the stack; a pattern consumes it
			// through the same helper function parameters use.
			switch pt := n.Handler.Param.(type) {
			case *ast.Identifier:
				slot := c.currentScope().declare(pt.Name)
				c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
			case *ast.ArrayPattern, *ast.ObjectPattern:
				c.compileDestructuring(n.Handler.Param)
			default:
				c.emit(bytecode.OP_POP, 0, 0)
			}
		}
		c.compileStatement(n.Handler.Body)
	}
	if n.Finalizer != nil {
		c.finallyStack = c.finallyStack[:len(c.finallyStack)-1]
	}
	c.fn.Patch(jumpEnd, int32(c.fn.CurrentPC()))
	if n.Finalizer != nil {
		c.compileStatement(n.Finalizer)
	}
}

func (c *Compiler) compileForIn(n *ast.ForInStatement) {
	if n.IsOf {
		c.compileForOf(n)
		return
	}
	// Compile the right side (object/array to iterate)
	c.compileExpression(n.Right)
	c.emit(bytecode.OP_GET_KEYS, 0, 0)  // push keys array
	// Store keys array in a temp local
	keysSlot := c.currentScope().declare("__forin_keys__")
	c.emit(bytecode.OP_STORE_LOCAL, int32(keysSlot), 0)
	// Store index counter in a temp local
	idxSlot := c.currentScope().declare("__forin_idx__")
	c.emit(bytecode.OP_PUSH_FLOAT, c.emitFloat(0), 0)
	c.emit(bytecode.OP_STORE_LOCAL, int32(idxSlot), 0)
	// Store keys length in a temp local
	lenSlot := c.currentScope().declare("__forin_len__")
	c.emit(bytecode.OP_LOAD_LOCAL, int32(keysSlot), 0)
	c.emit(bytecode.OP_GET_PROPERTY, c.emitString("length"), 0)
	c.emit(bytecode.OP_STORE_LOCAL, int32(lenSlot), 0)

	// Loop start
	loopStart := c.fn.CurrentPC()
	// Check if idx < len
	c.emit(bytecode.OP_LOAD_LOCAL, int32(idxSlot), 0)
	c.emit(bytecode.OP_LOAD_LOCAL, int32(lenSlot), 0)
	c.emit(bytecode.OP_LT, 0, 0)
	exitJump := c.emit(bytecode.OP_JUMP_IF_FALSE, 0, 0)
	// Get key = keys[idx]
	c.emit(bytecode.OP_LOAD_LOCAL, int32(keysSlot), 0)
	c.emit(bytecode.OP_LOAD_LOCAL, int32(idxSlot), 0)
	c.emit(bytecode.OP_GET_ELEMENT, 0, 0)
	// Assign to left
	if ident, ok := n.Left.(*ast.Identifier); ok {
		slot, ok2 := c.currentScope().resolve(ident.Name)
		if !ok2 {
			slot = c.currentScope().declare(ident.Name)
		}
		c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
	} else {
		c.emit(bytecode.OP_POP, 0, 0)
	}
	// Compile body
	c.compileStatement(n.Body)
	// Increment idx
	c.emit(bytecode.OP_LOAD_LOCAL, int32(idxSlot), 0)
	c.emit(bytecode.OP_PUSH_FLOAT, c.emitFloat(1), 0)
	c.emit(bytecode.OP_ADD, 0, 0)
	c.emit(bytecode.OP_STORE_LOCAL, int32(idxSlot), 0)
	// Jump back to loop start
	c.emit(bytecode.OP_JUMP, int32(loopStart), 0)
	// Patch exit
	c.fn.Patch(exitJump, int32(c.fn.CurrentPC()))
	c.patchLabeledContinues(loopStart)
}

// compileForOf compiles a for-of loop using the iterator protocol.
// For arrays/strings: uses index-based iteration (fast path via OP_FOR_OF_NEXT).
// For iterators/generators: calls next() directly.
func (c *Compiler) compileForOf(n *ast.ForInStatement) {
	// Compile the right side (iterable)
	c.compileExpression(n.Right)
	// Store iterable in a temp local
	iterableSlot := c.currentScope().declare("__forof_iterable__")
	c.emit(bytecode.OP_STORE_LOCAL, int32(iterableSlot), 0)
	// Index counter for array/string fast path
	idxSlot := c.currentScope().declare("__forof_idx__")
	c.emit(bytecode.OP_PUSH_FLOAT, c.emitFloat(0), 0)
	c.emit(bytecode.OP_STORE_LOCAL, int32(idxSlot), 0)

	// Loop start
	loopStart := c.fn.CurrentPC()
	// OP_FOR_OF_NEXT: takes iterable + idx, pushes [value, done]
	c.emit(bytecode.OP_LOAD_LOCAL, int32(iterableSlot), 0)
	c.emit(bytecode.OP_LOAD_LOCAL, int32(idxSlot), 0)
	c.emit(bytecode.OP_FOR_OF_NEXT, 0, 0)
	// Stack: [value, done]
	// Check done
	doneJump := c.emit(bytecode.OP_JUMP_IF_TRUE, 0, 0)
	// Not done — assign value to left
	switch left := n.Left.(type) {
	case *ast.Identifier:
		slot, ok2 := c.currentScope().resolve(left.Name)
		if !ok2 {
			slot = c.currentScope().declare(left.Name)
		}
		c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
	case *ast.ArrayPattern, *ast.ObjectPattern:
		c.compileDestructuring(left)
	// Note: for (var x of ...) is handled by the parser which strips the var keyword
	// and produces an Identifier or pattern as Left directly
	default:
		c.emit(bytecode.OP_POP, 0, 0)
	}
	// Compile body
	c.compileStatement(n.Body)
	// Increment idx
	c.emit(bytecode.OP_LOAD_LOCAL, int32(idxSlot), 0)
	c.emit(bytecode.OP_PUSH_FLOAT, c.emitFloat(1), 0)
	c.emit(bytecode.OP_ADD, 0, 0)
	c.emit(bytecode.OP_STORE_LOCAL, int32(idxSlot), 0)
	// Jump back to loop start
	c.emit(bytecode.OP_JUMP, int32(loopStart), 0)
	// Patch exit: pop value and done
	c.fn.Patch(doneJump, int32(c.fn.CurrentPC()))
	c.emit(bytecode.OP_POP, 0, 0) // pop done
	c.emit(bytecode.OP_POP, 0, 0) // pop value
	c.patchLabeledContinues(loopStart)
}

func (c *Compiler) compileDestructuring(pattern ast.Expression) {
	// Stack has the value to destructure on top.
	switch p := pattern.(type) {
	case *ast.ObjectPattern:
		for _, prop := range p.Properties {
			c.emit(bytecode.OP_DUP, 0, 0)
			switch {
			case prop.Computed != nil:
				// { [expr]: target } -- evaluate the key, then read the element.
				c.compileExpression(prop.Computed)
				c.emit(bytecode.OP_GET_ELEMENT, 0, 0)
			case prop.Key != nil:
				nameIdx := c.emitString(c.privateKey(prop.Key.Name))
				ic := c.allocICSlot()
				c.emitWithIC(bytecode.OP_GET_PROPERTY, nameIdx, 0, ic)
			default:
				c.emit(bytecode.OP_POP, 0, 0)
				continue
			}
			// Stack now holds the extracted value.
			if prop.Default != nil {
				c.applyDefault(prop.Default)
			}
			c.storePatternTarget(prop.Value)
		}
		// Object rest: { a, ...rest } -> copy every key except the named ones.
		if p.Rest != nil {
			excluded := make([]string, 0, len(p.Properties))
			for _, prop := range p.Properties {
				if prop.Key != nil {
					excluded = append(excluded, c.privateKey(prop.Key.Name))
				}
			}
			keyIdx := c.emitConstant(excluded)
			c.emit(bytecode.OP_OBJECT_REST, keyIdx, 0)
			c.storePatternTarget(p.Rest)
			// OP_OBJECT_REST consumed the source object, so there is
			// nothing left for the POP that the plain branch still needs.
			return
		}
		c.emit(bytecode.OP_POP, 0, 0)
	case *ast.ArrayPattern:
		idx := 0
		for _, elem := range p.Elements {
			if elem == nil {
				// elision: [a, , c]
				idx++
				continue
			}
			c.emit(bytecode.OP_DUP, 0, 0)
			c.emit(bytecode.OP_PUSH_FLOAT, c.emitFloat(float64(idx)), 0)
			c.emit(bytecode.OP_GET_ELEMENT, 0, 0)
			idx++
			c.storePatternTarget(elem)
		}
		// Rest element: ...rest
		if p.Rest != nil {
			c.emit(bytecode.OP_DUP, 0, 0)
			c.emit(bytecode.OP_PUSH_FLOAT, c.emitFloat(float64(len(p.Elements))), 0)
			c.emit(bytecode.OP_ARRAY_SLICE, 0, 0)
			c.storePatternTarget(p.Rest)
		}
		c.emit(bytecode.OP_POP, 0, 0)
	default:
		c.emit(bytecode.OP_POP, 0, 0)
	}
}

// applyDefault replaces the value on top of the stack with `def` when it is
// undefined. Stack: [value] -> [valueOrDefault].
func (c *Compiler) applyDefault(def ast.Expression) {
	c.emit(bytecode.OP_DUP, 0, 0)
	jumpNotUndef := c.emit(bytecode.OP_JUMP_IF_NOT_UNDEF, 0, 0)
	c.emit(bytecode.OP_POP, 0, 0)
	c.compileExpression(def)
	c.fn.Patch(jumpNotUndef, int32(c.fn.CurrentPC()))
}

// storePatternTarget pops the top of stack into a pattern target: an
// identifier, a member expression, or a nested pattern.
//
// Member targets matter for assignment destructuring into an existing object,
// which used to be dropped on the floor:
//
//	var o = {};
//	({x: o.p} = {x: 5});     // o.p stayed undefined
//	[t1, ...t2] = [1,2,3];   // ...t2 stayed undefined (rest also went here)
func (c *Compiler) storePatternTarget(target ast.Expression) {
	switch t := target.(type) {
	case *ast.Identifier:
		slot, ok := c.currentScope().resolve(t.Name)
		if !ok {
			slot = c.currentScope().declare(t.Name)
		}
		c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
	case *ast.AssignmentExpression:
		// default value inside a pattern: [a = 1] = []
		c.emit(bytecode.OP_DUP, 0, 0)
		jumpNotUndef := c.emit(bytecode.OP_JUMP_IF_NOT_UNDEF, 0, 0)
		c.emit(bytecode.OP_POP, 0, 0)
		c.compileExpression(t.Right)
		c.fn.Patch(jumpNotUndef, int32(c.fn.CurrentPC()))
		c.storePatternTarget(t.Left)
	case *ast.MemberExpression:
		// Assignment destructuring into an existing object/array. This used
		// to fall into the default branch and be dropped, so
		//   var o = {}; ({x: o.p} = {x: 5});
		// left o.p undefined.
		//
		// OP_SET_PROPERTY / OP_SET_ELEMENT both pop [obj, value] and push the
		// stored value back, so the leftover value has to be dropped here --
		// otherwise the next pattern element reads the wrong stack slot and
		// [o.a, o.b] = [1, 2] left o.b undefined.
		tag := c.tempCounter
		c.tempCounter++
		tmpVal := c.declareScratch("$pv" + strconv.Itoa(tag))
		c.emit(bytecode.OP_STORE_LOCAL, int32(tmpVal), 0)
		if t.Computed {
			c.compileExpression(t.Object)
			c.compileExpression(t.Property)
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpVal), 0)
			c.emit(bytecode.OP_SET_ELEMENT, 0, 0)
			c.emit(bytecode.OP_POP, 0, 0)
		} else if propIdent, ok := t.Property.(*ast.Identifier); ok {
			nameIdx := c.emitString(c.privateKey(propIdent.Name))
			c.compileExpression(t.Object)
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpVal), 0)
			c.emit(bytecode.OP_SET_PROPERTY, nameIdx, 0)
			c.emit(bytecode.OP_POP, 0, 0)
		} else {
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpVal), 0)
		}
	case *ast.ObjectPattern:
		c.compileDestructuring(t)
	case *ast.ArrayPattern:
		c.compileDestructuring(t)
	default:
		c.emit(bytecode.OP_POP, 0, 0)
	}
}

func (c *Compiler) compileSwitch(n *ast.SwitchStatement) {
	c.compileExpression(n.Discriminant)
	var endJumps []int
	c.breakTargets = append(c.breakTargets, nil) // push break target level
	btIdx := len(c.breakTargets) - 1
	for _, cas := range n.Cases {
		if cas.Test != nil {
			c.emit(bytecode.OP_DUP, 0, 0)
			c.compileExpression(cas.Test)
			c.emit(bytecode.OP_SEQ, 0, 0)
			jumpNext := c.emit(bytecode.OP_JUMP_IF_FALSE, 0, 0)
			for _, stmt := range cas.Consequent {
				c.compileStatement(stmt)
				// Pop expression values (ExpressionStatement leaves value on stack)
				if _, isExpr := stmt.(*ast.ExpressionStatement); isExpr {
					c.emit(bytecode.OP_POP, 0, 0)
				}
			}
			endJumps = append(endJumps, c.emit(bytecode.OP_JUMP, 0, 0))
			c.fn.Patch(jumpNext, int32(c.fn.CurrentPC()))
		} else {
			for _, stmt := range cas.Consequent {
				c.compileStatement(stmt)
				if _, isExpr := stmt.(*ast.ExpressionStatement); isExpr {
					c.emit(bytecode.OP_POP, 0, 0)
				}
			}
			endJumps = append(endJumps, c.emit(bytecode.OP_JUMP, 0, 0))
		}
	}
	endPos := c.fn.CurrentPC()
	c.emit(bytecode.OP_POP, 0, 0)
	for _, jump := range endJumps {
		c.fn.Patch(jump, int32(endPos))
	}
	// Backpatch all break jumps to current PC (after OP_POP)
	for _, jmpPC := range c.breakTargets[btIdx] {
		c.fn.Patch(jmpPC, int32(c.fn.CurrentPC()))
	}
	c.breakTargets = c.breakTargets[:btIdx]
}

func (c *Compiler) compileClassExpr(n *ast.ClassExpression) {
	// A named class expression binds its own name INSIDE the class body only:
	//
	//   var C = class Inner { who() { return typeof Inner; } };
	//   new C().who()   // "function"
	//   typeof Inner    // "undefined"  <- the name must not leak out
	//
	// Compiling it as a declaration (the old approach) put the binding in the
	// ENCLOSING scope, which inverted both halves: the name leaked outside and
	// the methods, whose own scope is pushed by compileClass, resolved it to
	// undefined.
	//
	// A dedicated pushed scope plus SelfSlot reproduces the spec behaviour and
	// mirrors how function expressions already handle their own name.
	if n.Name == nil {
		c.compileClass(&ast.ClassDeclaration{
			Name:       nil,
			SuperClass: n.SuperClass,
			Body:       n.Body,
		})
		if slot, ok := c.currentScope().resolve("__anon_class__"); ok {
			c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0)
		}
		return
	}
	c.pushScope(false)
	c.compileClass(&ast.ClassDeclaration{
		Name:       n.Name,
		SuperClass: n.SuperClass,
		Body:       n.Body,
	})
	if slot, ok := c.currentScope().resolve(n.Name.Name); ok {
		c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0)
	}
	c.popScope()
}

func (c *Compiler) compileClass(n *ast.ClassDeclaration) {
	// Every class gets its own private-name namespace.
	prevClassID := c.classID
	c.classSeq++
	c.classID = c.classSeq
	defer func() { c.classID = prevClassID }()

	// Handle extends: compile super class and store in a slot.
	//
	// The binding name is made unique per class (__super__<id>) so that
	// Scope.declare's by-name dedup cannot alias this class's parent with
	// another class's parent declared in the same enclosing scope. Sharing
	// one slot made `class C extends B` overwrite the slot that B's methods
	// had captured, so B.m's `super.m()` resolved to B.m and recursed
	// forever (observed as a hang, exit code 124).
	prevSuperSlot := c.superSlot
	prevSuperName := c.superName
	if n.SuperClass != nil {
		c.compileExpression(n.SuperClass)
		c.superName = "__super__" + strconv.Itoa(c.classID)
		c.superSlot = c.currentScope().declare(c.superName)
		c.emit(bytecode.OP_STORE_LOCAL, int32(c.superSlot), 0)
	}
	defer func() { c.superName = prevSuperName }()
	className := ""
	if n.Name != nil {
		className = n.Name.Name
	}
	subFn := bytecode.NewFunction(className, 0)
	subFn.SelfSlot = -1

	// Reserve the class-name slot BEFORE compiling any method body.
	//
	// Method bodies are compiled inside the constructor's function scope, which
	// is nested in this one, so a method that mentions the class's own name (a
	// named class expression such as `var C = class Inner { m(){ return typeof
	// Inner } }`, or any recursive reference) resolves it as an upvalue of this
	// scope. Declaring the slot only at the END of compileClass — after the
	// methods were already emitted — made that lookup fail at method-compile
	// time, so the reference compiled to undefined and the name additionally
	// leaked into the enclosing scope.
	classSlot := -1
	if n.Name != nil {
		classSlot = c.currentScope().declare(n.Name.Name)
	} else {
		classSlot = c.currentScope().declare("__anon_class__")
	}
	// Class bodies are always strict, and a class constructor can only be
	// invoked with new: these two facts are what make `class{}()` a TypeError
	// and keep `this` undefined instead of leaking the global object.
	subFn.IsStrict = true
	subFn.IsClassConstructor = true
	c.pushScope(true)
	prevFn := c.fn
	prevStringPool := c.stringPool
	prevFloatPool := c.floatPool
	c.stringPool = make(map[string]int32)
	c.floatPool = make(map[float64]int32)
	c.fn = subFn
	// Capture the super class into the constructor scope so that `super(...)`
	// inside the constructor body can reach it. `resolve` does not cross a
	// function boundary, so we capture it as an upvalue and copy it into a
	// real local slot of this function.
	if n.SuperClass != nil {
		if uvIdx, ok := c.currentScope().resolveUpvalue(c.superName); ok {
			superLocal := c.currentScope().declare(c.superName)
			c.emit(bytecode.OP_LOAD_UPVALUE, int32(uvIdx), 0)
			c.emit(bytecode.OP_STORE_LOCAL, int32(superLocal), 0)
		}
	}
	// Instance fields are installed on `this` in declaration order BEFORE the
	// constructor body runs, which is what the spec requires: a field declared
	// as `#x;` must not wipe out a value the body already assigned to it.
	//
	// They must live on the instance rather than the prototype, otherwise every
	// instance shares one value and `#private` names collide between classes.
	for _, f := range n.Body.Methods {
		if f.Static || f.Kind != "field" {
			continue
		}
		ident, ok := f.Key.(*ast.Identifier)
		if !ok {
			continue
		}
		c.emit(bytecode.OP_PUSH_THIS, 0, 0)
		if f.Init != nil {
			c.compileExpression(f.Init)
		} else {
			c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
		}
		nameIdx := c.emitString(c.privateKey(ident.Name))
		ic := c.allocICSlot()
		c.emitWithIC(bytecode.OP_SET_PROPERTY, nameIdx, 0, ic)
		c.emit(bytecode.OP_POP, 0, 0)
	}

	// Compile constructor body into the class function
	hadCtor := false
	for _, method := range n.Body.Methods {
		if method.Kind == "constructor" {
			hadCtor = true
			subFn.ParamCount = len(method.Value.Params)
			for _, param := range method.Value.Params {
				c.currentScope().declare(param.Name)
			}
			for _, stmt := range method.Value.Body.Body {
				c.compileStatement(stmt)
			}
			break
		}
	}
	if !hadCtor && n.SuperClass != nil {
		// Default derived constructor: constructor(...args) { super(...args); }
		//
		// It MUST forward the arguments it received: `new B(9)` with
		// `class B extends A {}` has to reach A's constructor with 9, otherwise
		// the instance is half-initialised (b.x === undefined).
		//
		// This used to emit OP_CALL_METHOD(-1), the spread form, which reads an
		// explicit args array off the stack. The code declared a RestParamSlot
		// and loaded it, but nothing in the VM ever populates RestParamSlot, so
		// the parent was handed undefined. OP_SUPER_FORWARD instead forwards the
		// CURRENT frame's argument vector verbatim, which is exactly the spec
		// semantics and needs no rest support.
		// The parent class already lives in a local of this constructor: the
		// "capture the super class into the constructor scope" block above
		// copied it there (superLocal) so that `super(...)` in a user-written
		// constructor can reach it. Reuse that slot instead of inventing a new
		// one, and never capture it as an upvalue — subFn's upvalue table is
		// attached to the closure at the end of this function, and reading a
		// stale index from it yielded undefined.
		if slot, ok := c.currentScope().resolve(c.superName); ok {
			c.emit(bytecode.OP_SUPER_FORWARD, int32(slot), 0)
		}
	}
	c.emit(bytecode.OP_PUSH_THIS, 0, 0) // return `this`
	c.emit(bytecode.OP_RETURN, 0, 0)
	c.fn = prevFn
	c.stringPool = prevStringPool
	c.floatPool = prevFloatPool
	subFn.LocalCount = c.currentScope().NextSlot
	subFn.UpvalueInfos = c.currentScope().Upvalues
	c.popScope()
	idx := c.fn.AddConstant(subFn)
	c.emit(bytecode.OP_PUSH_FUNC, idx, 0)
	c.emit(bytecode.OP_DUP, 0, 0)
	c.emit(bytecode.OP_NEW_OBJECT, 0, 0)
	// Declare the class-name slot BEFORE compiling any method body.
	//
	// A method that refers to its own class by name
	// (`class Inner { who(){ return typeof Inner } }`) resolves Inner through
	// the enclosing scope. Declaring it after the method loops -- which is
	// where it used to happen -- meant the name did not exist yet while the
	// bodies were compiled, so resolveUpvalue failed and the reference silently
	// compiled to undefined.
	slot := classSlot

	// Set instance methods on the prototype object
	for _, method := range n.Body.Methods {
		if method.Kind == "constructor" || method.Static || method.Kind == "field" { continue }
		if method.Kind == "get" || method.Kind == "set" {
			c.emit(bytecode.OP_DUP, 0, 0)
			c.compileExpression(method.Value)
			if ident, ok := method.Key.(*ast.Identifier); ok {
				nameIdx := c.emitString(c.privateKey(ident.Name))
				if method.Kind == "get" {
					c.emit(bytecode.OP_DEFINE_GETTER, nameIdx, 0)
				} else {
					c.emit(bytecode.OP_DEFINE_SETTER, nameIdx, 0)
				}
				c.emit(bytecode.OP_POP, 0, 0)
			}
		} else {
			c.emit(bytecode.OP_DUP, 0, 0)
			c.compileExpression(method.Value)
			if ident, ok := method.Key.(*ast.Identifier); ok {
				nameIdx := c.emitString(c.privateKey(ident.Name))
				c.emit(bytecode.OP_SET_PROPERTY, nameIdx, 0)
				c.emit(bytecode.OP_POP, 0, 0)
			}
		}
	}
	protoIdx := c.emitString("prototype")
	c.emit(bytecode.OP_SET_PROPERTY, protoIdx, 0)
	c.emit(bytecode.OP_POP, 0, 0)
	c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)

	// proto.constructor = <the class function>
	//
	// Every class prototype must carry a `constructor` own property pointing
	// back at the class, otherwise `new C().constructor === C` is false and
	// Object.getOwnPropertyNames(C.prototype) misses it. V8 makes it
	// non-enumerable; OP_SET_PROPERTY stores it the same way the rest of this
	// compiler stores methods, so pass == class is the property that matters.
	//
	// OP_SET_PROPERTY pops value first then obj, so the stack must read
	// [proto, fn]. Load them in that order rather than relying on whatever
	// happens to be sitting underneath.
	c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0) // class function
	c.emit(bytecode.OP_GET_PROPERTY, protoIdx, 0)  // -> [proto]
	c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0) // -> [proto, fn]
	c.emit(bytecode.OP_SET_PROPERTY, c.emitString("constructor"), 0)
	c.emit(bytecode.OP_POP, 0, 0)
	// If extends, set up prototype chain: B.prototype.__proto__ = A.prototype
	if n.SuperClass != nil {
		c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0)
		protoIdx2 := c.emitString("prototype")
		c.emit(bytecode.OP_GET_PROPERTY, protoIdx2, 0)
		c.emit(bytecode.OP_LOAD_LOCAL, int32(c.superSlot), 0)
		c.emit(bytecode.OP_GET_PROPERTY, protoIdx2, 0)
		dunderProtoIdx := c.emitString("__proto__")
		c.emit(bytecode.OP_SET_PROPERTY, dunderProtoIdx, 0)
		c.emit(bytecode.OP_POP, 0, 0)
		// Static inheritance: B.__proto__ = A  (so B inherits A's static members)
		c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0)
		c.emit(bytecode.OP_LOAD_LOCAL, int32(c.superSlot), 0)
		c.emit(bytecode.OP_SET_PROPERTY, dunderProtoIdx, 0)
		c.emit(bytecode.OP_POP, 0, 0)
	}
	// Add static methods and fields to the constructor function itself
	for _, method := range n.Body.Methods {
		if !method.Static || method.Kind == "constructor" { continue }
		if method.Kind == "field" {
			// Static field: static x = 42
			c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0)
			if method.Init != nil {
				c.compileExpression(method.Init)
			} else {
				c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
			}
			if ident, ok := method.Key.(*ast.Identifier); ok {
				nameIdx := c.emitString(c.privateKey(ident.Name))
				ic3 := c.allocICSlot()
				c.emitWithIC(bytecode.OP_SET_PROPERTY, nameIdx, 0, ic3)
				c.emit(bytecode.OP_POP, 0, 0)
			}
		} else if method.Kind == "get" || method.Kind == "set" {
			// Static accessor: static get x() / static set x(v)
			c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0)
			prevStaticAcc := c.inStaticMethod
			c.inStaticMethod = true
			c.compileExpression(method.Value)
			c.inStaticMethod = prevStaticAcc
			if ident, ok := method.Key.(*ast.Identifier); ok {
				nameIdx := c.emitString(c.privateKey(ident.Name))
				if method.Kind == "get" {
					c.emit(bytecode.OP_DEFINE_GETTER, nameIdx, 0)
				} else {
					c.emit(bytecode.OP_DEFINE_SETTER, nameIdx, 0)
				}
				c.emit(bytecode.OP_POP, 0, 0)
			}
		} else {
			// Static method.
			// Mark the body as static so `super.x` inside it reads the parent
			// constructor (B.__proto__ = A) rather than A.prototype.
			c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0)
			prevStatic := c.inStaticMethod
			c.inStaticMethod = true
			c.compileExpression(method.Value)
			c.inStaticMethod = prevStatic
			if ident, ok := method.Key.(*ast.Identifier); ok {
				nameIdx := c.emitString(c.privateKey(ident.Name))
				ic3 := c.allocICSlot()
				c.emitWithIC(bytecode.OP_SET_PROPERTY, nameIdx, 0, ic3)
				c.emit(bytecode.OP_POP, 0, 0)
			}
		}
	}
	// Static initialisation blocks run in source order once the class body is
	// built. Each one is compiled as a function and invoked with `this` bound
	// to the constructor, so `this.x = ...` behaves like a real static block.
	for _, method := range n.Body.Methods {
		if method.Kind != "static_block" || method.Value == nil {
			continue
		}
		// OP_CALL_METHOD expects [this, fn, args...] so `this` inside the
		// block is the constructor itself, which is what the spec requires.
		c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0)
		c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0)
		c.compileExpression(method.Value)
		c.emit(bytecode.OP_CALL_METHOD, 0, 0)
		c.emit(bytecode.OP_POP, 0, 0)
	}

	// NOTE: instance fields are deliberately NOT written on the prototype here.
	// They are installed per-instance by the constructor epilogue above (see the
	// "Instance fields belong to the object" loop), which is what makes
	// `this.x = v` in a constructor override the declared default and keeps
	// `#private` fields from leaking between classes that reuse a name.
	// Writing them on the prototype as well would clobber the per-instance value
	// on every construction.
	// Restore superSlot
	c.superSlot = prevSuperSlot
}

// compileTemplateLiteral builds the string left to right with `+`, which is
// only correct if the left operand is a string: `1 + 2` is 3 while `"1" + 2`
// is "12". The old version pushed the first expression bare, so a template
// that STARTS with an interpolation (`` `${1}${2}` ``) computed a numeric sum.
// Seeding the chain with an empty string makes every subsequent `+` a
// concatenation, and `"" + x` also performs the correct ToPrimitive (arrays
// stringify, symbols throw) on the interpolated value.
func (c *Compiler) compileTemplateLiteral(n *ast.TemplateLiteral) {
	c.emit(bytecode.OP_PUSH_STRING, c.emitString(""), 0)
	for i, quasi := range n.Quasis {
		if quasi.Cooked != "" {
			c.emit(bytecode.OP_PUSH_STRING, c.emitString(quasi.Cooked), 0)
			c.emit(bytecode.OP_ADD, 0, 0)
		}
		if i < len(n.Expressions) {
			c.compileExpression(n.Expressions[i])
			c.emit(bytecode.OP_ADD, 0, 0)
		}
	}
}

// --- Expression compilation ---

func (c *Compiler) compileExpression(node ast.Expression) {
	if node == nil {
		c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
		return
	}
	switch n := node.(type) {
	case *ast.Literal:
		c.compileLiteral(n)
	case *ast.Identifier:
		c.compileIdentifier(n)
	case *ast.BinaryExpression:
		c.compileBinary(n)
	case *ast.LogicalExpression:
		c.compileLogical(n)
	case *ast.UnaryExpression:
		c.compileUnary(n)
	case *ast.UpdateExpression:
		c.compileUpdate(n)
	case *ast.AssignmentExpression:
		c.compileAssignment(n)
	case *ast.ConditionalExpression:
		c.compileConditional(n)
	case *ast.CallExpression:
		c.compileCall(n)
	case *ast.NewExpression:
		c.compileNew(n)
	case *ast.MemberExpression:
		c.compileMember(n)
	case *ast.SequenceExpression:
		for i, expr := range n.Expressions {
			c.compileExpression(expr)
			if i < len(n.Expressions)-1 {
				c.emit(bytecode.OP_POP, 0, 0)
			}
		}
	case *ast.YieldExpression:
		c.compileYield(n)
	case *ast.ClassExpression:
		c.compileClassExpr(n)
	case *ast.TemplateLiteral:
		c.compileTemplateLiteral(n)
	case *ast.ArrayExpression:
		c.compileArray(n)
	case *ast.ObjectExpression:
		c.compileObject(n)
	case *ast.ThisExpression:
		c.emit(bytecode.OP_PUSH_THIS, 0, 0)
	case *ast.FunctionExpression:
		c.compileFunctionExpression(n)
	case *ast.ArrowFunctionExpression:
		c.compileArrowFunction(n)
	default:
		c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
	}
}

func (c *Compiler) compileLiteral(n *ast.Literal) {
	// Check for regex literal.
	//
	// Both a regex literal and a plain string literal land here with a string
	// in n.Value, so the value alone cannot tell them apart. A regex literal's
	// Raw text starts with '/', while a string literal's Raw starts with a
	// quote -- and the string "/" has a value that also starts with '/', which
	// is why testing raw[0] == '/' silently turned every "/"-prefixed string
	// into a RegExp. The quote check is what actually distinguishes them.
	if raw, ok := n.Value.(string); ok && len(raw) > 0 && raw[0] == '/' &&
		n.Raw != "" && n.Raw[0] != '"' && n.Raw[0] != '\'' && n.Raw[0] != '`' {
		idx := c.emitString(raw)
		c.emit(bytecode.OP_NEW_REGEX, idx, 0)
		return
	}
	switch v := n.Value.(type) {
	case bool:
		if v {
			c.emit(bytecode.OP_PUSH_TRUE, 0, 0)
		} else {
			c.emit(bytecode.OP_PUSH_FALSE, 0, 0)
		}
	case float64:
		// Small integer literals travel in the operand, which skips both the
		// constant-pool lookup and the interface assertion in OP_PUSH_FLOAT.
		// Loops like `s = s + i*2 - 1` push such literals on every iteration.
		if v >= -2147483648 && v <= 2147483647 && float64(int32(v)) == v {
			// -0 must not be narrowed to 0: the literal has to keep its
			// sign bit (Object.is(-0, 0) is false).
			if v != 0 || !math.Signbit(v) {
				c.emit(bytecode.OP_PUSH_INT, int32(v), 0)
				break
			}
		}
		idx := c.emitFloat(v)
		c.emit(bytecode.OP_PUSH_FLOAT, idx, 0)
	case string:
		idx := c.emitString(v)
		c.emit(bytecode.OP_PUSH_STRING, idx, 0)
	case nil:
		if n.Raw == "undefined" {
			c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
		} else {
			c.emit(bytecode.OP_PUSH_NULL, 0, 0)
		}
	default:
		c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
	}
}

func (c *Compiler) compileIdentifier(n *ast.Identifier) {
	if slot, ok := c.currentScope().resolve(n.Name); ok {
		c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0)
		return
	}
	if uvIdx, ok := c.currentScope().resolveUpvalue(n.Name); ok {
		c.emit(bytecode.OP_LOAD_UPVALUE, int32(uvIdx), 0)
		return
	}
	idx := c.emitString(n.Name)
	c.emit(bytecode.OP_LOAD_GLOBAL, idx, 0)
}

func (c *Compiler) compileBinary(n *ast.BinaryExpression) {
	c.compileExpression(n.Left)
	c.compileExpression(n.Right)
	switch n.Operator {
	case "+":
		c.emit(bytecode.OP_ADD, 0, 0)
	case "-":
		c.emit(bytecode.OP_SUB, 0, 0)
	case "*":
		c.emit(bytecode.OP_MUL, 0, 0)
	case "/":
		c.emit(bytecode.OP_DIV, 0, 0)
	case "%":
		c.emit(bytecode.OP_MOD, 0, 0)
	case "**":
		c.emit(bytecode.OP_EXP, 0, 0)
	case "==":
		c.emit(bytecode.OP_EQ, 0, 0)
	case "!=":
		c.emit(bytecode.OP_NEQ, 0, 0)
	case "===":
		c.emit(bytecode.OP_SEQ, 0, 0)
	case "!==":
		c.emit(bytecode.OP_SNEQ, 0, 0)
	case "<":
		c.emit(bytecode.OP_LT, 0, 0)
	case ">":
		c.emit(bytecode.OP_GT, 0, 0)
	case "<=":
		c.emit(bytecode.OP_LTE, 0, 0)
	case ">=":
		c.emit(bytecode.OP_GTE, 0, 0)
	case "&":
		c.emit(bytecode.OP_BITAND, 0, 0)
	case "|":
		c.emit(bytecode.OP_BITOR, 0, 0)
	case "^":
		c.emit(bytecode.OP_BITXOR, 0, 0)
	case "<<":
		c.emit(bytecode.OP_SHL, 0, 0)
	case ">>":
		c.emit(bytecode.OP_SHR, 0, 0)
	case ">>>":
		c.emit(bytecode.OP_USHR, 0, 0)
	case "instanceof":
		c.emit(bytecode.OP_INSTANCEOF, 0, 0)
	case "in":
		c.emit(bytecode.OP_IN, 0, 0)
	}
}

func (c *Compiler) compileLogical(n *ast.LogicalExpression) {
	c.compileExpression(n.Left)
	switch n.Operator {
	case "&&":
		jump := c.emit(bytecode.OP_AND, 0, 0)
		c.compileExpression(n.Right)
		c.fn.Patch(jump, int32(c.fn.CurrentPC()))
	case "||":
		jump := c.emit(bytecode.OP_OR, 0, 0)
		c.compileExpression(n.Right)
		c.fn.Patch(jump, int32(c.fn.CurrentPC()))
	case "??":
		jump := c.emit(bytecode.OP_NULLISH, 0, 0)
		c.compileExpression(n.Right)
		c.fn.Patch(jump, int32(c.fn.CurrentPC()))
	}
}

func (c *Compiler) compileUnary(n *ast.UnaryExpression) {
	// Handle delete specially — it needs to compile the object separately
	if n.Operator == "delete" {
		if me, ok := n.Argument.(*ast.MemberExpression); ok {
			c.compileExpression(me.Object)
			if me.Computed {
				c.compileExpression(me.Property)
				c.emit(bytecode.OP_DELETE_ELEMENT, 0, 0)
			} else {
				nameIdx := c.emitString(c.privateKey(me.Property.(*ast.Identifier).Name))
				c.emit(bytecode.OP_DELETE_PROP, nameIdx, 0)
			}
		} else {
			c.emit(bytecode.OP_PUSH_TRUE, 0, 0)
		}
		return
	}
	c.compileExpression(n.Argument)
	switch n.Operator {
	case "!":
		c.emit(bytecode.OP_NOT, 0, 0)
	case "await":
		c.emit(bytecode.OP_AWAIT, 0, 0)
	case "-":
		c.emit(bytecode.OP_NEG, 0, 0)
	case "+":
		c.emit(bytecode.OP_POS, 0, 0)
	case "~":
		c.emit(bytecode.OP_BITNOT, 0, 0)
	case "typeof":
		c.emit(bytecode.OP_TYPEOF, 0, 0)
	case "void":
		// Discard the operand and yield undefined. This MUST return: the delete
		// code below used to run straight on after it, pushing `true` on top of
		// the undefined and making `void 0` evaluate to true.
		c.emit(bytecode.OP_POP, 0, 0)
		c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
		return
	case "delete":
		// Unreachable: delete is handled at the top of compileUnary. Kept so the
		// switch stays total if that early return is ever refactored away.
		if me, ok := n.Argument.(*ast.MemberExpression); ok {
			c.compileExpression(me.Object)
			if me.Computed {
				// delete obj[expr] — compile the key expression, use OP_DELETE_ELEMENT
				c.compileExpression(me.Property)
				c.emit(bytecode.OP_DELETE_ELEMENT, 0, 0)
			} else {
				// delete obj.prop — store property name as constant
				nameIdx := c.emitString(c.privateKey(me.Property.(*ast.Identifier).Name))
				c.emit(bytecode.OP_DELETE_PROP, nameIdx, 0)
			}
		} else {
			// delete x — not supported, just push true
			c.emit(bytecode.OP_PUSH_TRUE, 0, 0)
		}
	}
}

func (c *Compiler) compileUpdate(n *ast.UpdateExpression) {
	// For x++ / x--
	if ident, ok := n.Argument.(*ast.Identifier); ok {
		// Try local first
		if slot, ok := c.currentScope().resolve(ident.Name); ok {
			c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0)
			if n.Prefix {
				if n.Operator == "++" {
					c.emit(bytecode.OP_INC, 0, 0)
				} else {
					c.emit(bytecode.OP_DEC, 0, 0)
				}
				c.emit(bytecode.OP_DUP, 0, 0)
				c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
			} else {
				c.emit(bytecode.OP_DUP, 0, 0)
				if n.Operator == "++" {
					c.emit(bytecode.OP_INC, 0, 0)
				} else {
					c.emit(bytecode.OP_DEC, 0, 0)
				}
				c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
			}
			return
		}
		// Try upvalue
		if uvIdx, ok := c.currentScope().resolveUpvalue(ident.Name); ok {
			c.emit(bytecode.OP_LOAD_UPVALUE, int32(uvIdx), 0)
			if n.Prefix {
				if n.Operator == "++" {
					c.emit(bytecode.OP_INC, 0, 0)
				} else {
					c.emit(bytecode.OP_DEC, 0, 0)
				}
				c.emit(bytecode.OP_DUP, 0, 0)
				c.emit(bytecode.OP_STORE_UPVALUE, int32(uvIdx), 0)
			} else {
				c.emit(bytecode.OP_DUP, 0, 0)
				if n.Operator == "++" {
					c.emit(bytecode.OP_INC, 0, 0)
				} else {
					c.emit(bytecode.OP_DEC, 0, 0)
				}
				c.emit(bytecode.OP_STORE_UPVALUE, int32(uvIdx), 0)
			}
			return
		}
		// Global variable
		nameIdx := c.emitString(c.privateKey(ident.Name))
		c.emit(bytecode.OP_LOAD_GLOBAL, nameIdx, 0)
		if n.Prefix {
			if n.Operator == "++" {
				c.emit(bytecode.OP_INC, 0, 0)
			} else {
				c.emit(bytecode.OP_DEC, 0, 0)
			}
			c.emit(bytecode.OP_DUP, 0, 0)
			c.emit(bytecode.OP_STORE_GLOBAL, nameIdx, 0)
		} else {
			c.emit(bytecode.OP_DUP, 0, 0)
			if n.Operator == "++" {
				c.emit(bytecode.OP_INC, 0, 0)
			} else {
				c.emit(bytecode.OP_DEC, 0, 0)
			}
			c.emit(bytecode.OP_STORE_GLOBAL, nameIdx, 0)
		}
		return
	}
	// obj.prop++ / obj[expr]++ — this path previously emitted no bytecode at
	// all, which desynchronised the stack and panicked the interpreter.
	// Lower through temp locals so the stack discipline stays trivial.
	// The computed key is re-evaluated instead of parked in a temp slot:
	// keySlot allocation collided with the enclosing function's slot
	// bookkeeping and produced undefined keys.
	if member, ok := n.Argument.(*ast.MemberExpression); ok {
		t := c.tempCounter
		c.tempCounter++
		tmpObj := c.currentScope().declare("$uo" + strconv.Itoa(t))
		tmpOld := c.currentScope().declare("$uv" + strconv.Itoa(t))
		computed := member.Computed
		var nameIdx int32
		if !computed {
			nameIdx = c.emitString(c.privateKey(member.Property.(*ast.Identifier).Name))
		}
		// t_obj = obj
		c.compileExpression(member.Object)
		c.emit(bytecode.OP_STORE_LOCAL, int32(tmpObj), 0)
		// t_old = t_obj[key]
		c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpObj), 0)
		if computed {
			c.compileExpression(member.Property)
			c.emit(bytecode.OP_GET_ELEMENT, 0, 0)
		} else {
			c.emit(bytecode.OP_GET_PROPERTY, nameIdx, 0)
		}
		c.emit(bytecode.OP_STORE_LOCAL, int32(tmpOld), 0)
		// t_obj[key] = t_old +/- 1
		// OP_SET_ELEMENT expects the stack order [obj, key, value].
		if computed {
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpObj), 0)
			c.compileExpression(member.Property)
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpOld), 0)
			if n.Operator == "++" {
				c.emit(bytecode.OP_INC, 0, 0)
			} else {
				c.emit(bytecode.OP_DEC, 0, 0)
			}
			c.emit(bytecode.OP_SET_ELEMENT, 0, 0)
		} else {
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpObj), 0)
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpOld), 0)
			if n.Operator == "++" {
				c.emit(bytecode.OP_INC, 0, 0)
			} else {
				c.emit(bytecode.OP_DEC, 0, 0)
			}
			c.emit(bytecode.OP_SET_PROPERTY, nameIdx, 0)
		}
		// OP_SET_ELEMENT / OP_SET_PROPERTY leave the assigned value on the
		// stack; nobody consumes it here, so drop it to keep the stack balanced.
		c.emit(bytecode.OP_POP, 0, 0)
		// expression result: prefix -> new value, postfix -> old value
		if n.Prefix {
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpObj), 0)
			if computed {
				c.compileExpression(member.Property)
				c.emit(bytecode.OP_GET_ELEMENT, 0, 0)
			} else {
				c.emit(bytecode.OP_GET_PROPERTY, nameIdx, 0)
			}
		} else {
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpOld), 0)
		}
	}
}

func (c *Compiler) compileAssignment(n *ast.AssignmentExpression) {
	if n.Operator == "=" {
		if ident, ok := n.Left.(*ast.Identifier); ok {
			c.compileExpression(n.Right)
			if slot, ok := c.currentScope().resolve(ident.Name); ok {
				c.emit(bytecode.OP_DUP, 0, 0)
				c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
			} else if uvIdx, ok := c.currentScope().resolveUpvalue(ident.Name); ok {
				c.emit(bytecode.OP_DUP, 0, 0)
				c.emit(bytecode.OP_STORE_UPVALUE, int32(uvIdx), 0)
			} else {
				idx := c.emitString(c.privateKey(ident.Name))
				c.emit(bytecode.OP_DUP, 0, 0)
				c.emit(bytecode.OP_STORE_GLOBAL, idx, 0)
			}
		} else if member, ok := n.Left.(*ast.MemberExpression); ok {
			if member.Computed {
				// For obj[idx] = val: need [obj, idx, val] on stack
				c.compileExpression(member.Object)  // [obj]
				c.compileExpression(member.Property) // [obj, idx]
				c.compileExpression(n.Right)         // [obj, idx, val]
				c.emit(bytecode.OP_SET_ELEMENT, 0, 0)
			} else {
				// For obj.prop = val: need [obj, val] on stack
				c.compileExpression(member.Object)  // [obj]
				c.compileExpression(n.Right)         // [obj, val]
				if ident, ok := member.Property.(*ast.Identifier); ok {
					idx := c.emitString(c.privateKey(ident.Name))
					c.emit(bytecode.OP_SET_PROPERTY, idx, 0)
				}
			}
		} else if pattern, ok := n.Left.(*ast.ArrayPattern); ok {
			// compileDestructuring consumes (and pops) the source value itself,
			// so the DUP that used to be here left a stray stack slot behind and
			// made the inner DUP copy the wrong value.
			//
			// A destructuring assignment evaluates to the source value; JS
			// callers rely on that only rarely, so the stack entry is dropped
			// like the declaration path does.
			c.compileExpression(n.Right)
			c.compileDestructuring(pattern)
			c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
		} else if pattern, ok := n.Left.(*ast.ObjectPattern); ok {
			c.compileExpression(n.Right)
			c.compileDestructuring(pattern)
			c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
		}
		return
	}
	// Compound assignment: x op= y  (read x, apply op, store the result back)
	//
	// The target is either a plain binding or a member expression. The member
	// form (o.p op= y / a[i] op= y) previously computed the value and then fell
	// through to a store block that only handled identifiers, so the result was
	// silently discarded and the assignment was a no-op.
	//
	// Scratch locals follow the same pattern as the ++/-- member path above:
	// allocate $c<seq> slots, spill the receiver (and index) so they are
	// evaluated exactly once, then rebuild the [obj, key, value] stack shape
	// that OP_SET_PROPERTY / OP_SET_ELEMENT expect.

	// --- plain binding: n op= y -------------------------------------------
	if ident, ok := n.Left.(*ast.Identifier); ok {
		c.compileExpression(n.Left)
		c.compileExpression(n.Right)
		c.emitCompoundOp(n.Operator)
		if slot, ok := c.currentScope().resolve(ident.Name); ok {
			c.emit(bytecode.OP_DUP, 0, 0)
			c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
		} else if uvIdx, ok := c.currentScope().resolveUpvalue(ident.Name); ok {
			c.emit(bytecode.OP_DUP, 0, 0)
			c.emit(bytecode.OP_STORE_UPVALUE, int32(uvIdx), 0)
		} else {
			idx := c.emitString(c.privateKey(ident.Name))
			c.emit(bytecode.OP_DUP, 0, 0)
			c.emit(bytecode.OP_STORE_GLOBAL, idx, 0)
		}
		return
	}

	// --- member: o.p op= y  and  a[i] op= y -------------------------------
	//
	// Scratch slots must live in the FUNCTION scope. currentScope().declare()
	// numbers slots per-scope, so calling it from inside a block gave a number
	// that a user variable in the enclosing function already owned -- `calls`
	// and the scratch slot both came out as slot 3, and the assignment clobbered
	// the counter. Scratch slot allocation therefore goes through
	// declareScratch(), which always hoists to the function scope.
	if member, ok := n.Left.(*ast.MemberExpression); ok {
		if member.Computed {
			// a[i] op= y
			t := c.tempCounter
			c.tempCounter++
			tmpObj := c.declareScratch("$eo" + strconv.Itoa(t))
			tmpIdx := c.declareScratch("$ei" + strconv.Itoa(t))
			tmpVal := c.declareScratch("$ev" + strconv.Itoa(t))

			c.compileExpression(member.Object)
			c.emit(bytecode.OP_STORE_LOCAL, int32(tmpObj), 0)
			c.compileExpression(member.Property)
			c.emit(bytecode.OP_STORE_LOCAL, int32(tmpIdx), 0)

			// val = $eo[$ei] op y
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpObj), 0)
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpIdx), 0)
			c.emit(bytecode.OP_GET_ELEMENT, 0, 0)
			c.compileExpression(n.Right)
			c.emitCompoundOp(n.Operator)
			c.emit(bytecode.OP_STORE_LOCAL, int32(tmpVal), 0)

			// $eo[$ei] = val, leaving val as the expression value
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpObj), 0)
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpIdx), 0)
			c.emit(bytecode.OP_LOAD_LOCAL, int32(tmpVal), 0)
			c.emit(bytecode.OP_SET_ELEMENT, 0, 0)
			return
		}

		propIdent, isIdent := member.Property.(*ast.Identifier)
		if !isIdent {
			c.compileExpression(n.Left)
			c.compileExpression(n.Right)
			c.emitCompoundOp(n.Operator)
			return
		}
		nameIdx := c.emitString(c.privateKey(propIdent.Name))

		// The receiver is evaluated once and DUPed, so the stack-only form is
		// correct even when the receiver is a call -- nothing is held in a slot
		// across a function invocation.
		c.compileExpression(member.Object)
		c.emit(bytecode.OP_DUP, 0, 0)
		ic := c.allocICSlot()
		c.emitWithIC(bytecode.OP_GET_PROPERTY, nameIdx, 0, ic)
		c.compileExpression(n.Right)
		c.emitCompoundOp(n.Operator)
		c.emit(bytecode.OP_SET_PROPERTY, nameIdx, 0)
		return
	}

	// Fallback: value-only form (kept for safety; not reachable for valid JS).
	c.compileExpression(n.Left)
	c.compileExpression(n.Right)
	c.emitCompoundOp(n.Operator)
}

// declareScratch allocates a compiler-internal local slot in the enclosing
// FUNCTION scope and returns its index.
//
// Scope.declare numbers slots relative to its own NextSlot, so a scratch slot
// requested from inside a block can land on a number that an enclosing
// function's real variable already uses -- the two then silently share storage.
// Hoisting the declaration to the function scope (and syncing every scope in
// between, exactly like declareVar does) keeps the slots disjoint.
func (c *Compiler) declareScratch(name string) int {
	fnScope := c.currentScope()
	for fnScope.Parent != nil && !fnScope.IsFunction {
		fnScope = fnScope.Parent
	}
	if slot, ok := fnScope.Names[name]; ok {
		return slot
	}
	slot := fnScope.NextSlot
	fnScope.Names[name] = slot
	fnScope.NextSlot++
	for sc := c.currentScope(); sc != nil && sc != fnScope; sc = sc.Parent {
		if sc.NextSlot < fnScope.NextSlot {
			sc.NextSlot = fnScope.NextSlot
		}
	}
	return slot
}

// emitCompoundOp emits the arithmetic opcode for a compound assignment; the
// operator arrives with its '=' suffix (e.g. "+="), which is stripped here.
func (c *Compiler) emitCompoundOp(opAssign string) {
	op := opAssign[:len(opAssign)-1]
	switch op {
	case "+":
		c.emit(bytecode.OP_ADD, 0, 0)
	case "-":
		c.emit(bytecode.OP_SUB, 0, 0)
	case "*":
		c.emit(bytecode.OP_MUL, 0, 0)
	case "/":
		c.emit(bytecode.OP_DIV, 0, 0)
	case "%":
		c.emit(bytecode.OP_MOD, 0, 0)
	case "**":
		c.emit(bytecode.OP_EXP, 0, 0)
	case "&":
		c.emit(bytecode.OP_BITAND, 0, 0)
	case "|":
		c.emit(bytecode.OP_BITOR, 0, 0)
	case "^":
		c.emit(bytecode.OP_BITXOR, 0, 0)
	case "<<":
		c.emit(bytecode.OP_SHL, 0, 0)
	case ">>":
		c.emit(bytecode.OP_SHR, 0, 0)
	case ">>>":
		c.emit(bytecode.OP_USHR, 0, 0)
	}
}

func (c *Compiler) compileConditional(n *ast.ConditionalExpression) {
	c.compileExpression(n.Test)
	jumpFalse := c.emit(bytecode.OP_JUMP_IF_FALSE, 0, 0)
	c.compileExpression(n.Consequent)
	jumpEnd := c.emit(bytecode.OP_JUMP, 0, 0)
	c.fn.Patch(jumpFalse, int32(c.fn.CurrentPC()))
	c.compileExpression(n.Alternate)
	c.fn.Patch(jumpEnd, int32(c.fn.CurrentPC()))
}

func (c *Compiler) compileCall(n *ast.CallExpression) {
	// Handle super(...) inside a derived constructor.
	// Layout: OP_CALL_METHOD with `this` first so the parent constructor runs
	// against the already-allocated `this`. Result is discarded (super() === this).
	if _, isSuper := n.Callee.(*ast.SuperExpression); isSuper && c.superSlot >= 0 {
		c.emit(bytecode.OP_PUSH_THIS, 0, 0) // [this]
		if uvIdx, ok := c.currentScope().resolveUpvalue(c.superName); ok {
			c.emit(bytecode.OP_LOAD_UPVALUE, int32(uvIdx), 0) // [this, superCtor]
		} else if slot, ok := c.currentScope().resolve(c.superName); ok {
			c.emit(bytecode.OP_LOAD_LOCAL, int32(slot), 0) // [this, superCtor]
		} else {
			c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
		}
		for _, arg := range n.Arguments {
			c.compileExpression(arg)
		}
		c.emit(bytecode.OP_CALL_METHOD, int32(len(n.Arguments)), 0)
		c.emit(bytecode.OP_POP, 0, 0) // discard result; `this` is already mutated
		return
	}
	// Handle tagged template literals
	if n.IsTaggedTemplate && len(n.Arguments) == 1 {
		if tmpl, ok := n.Arguments[0].(*ast.TemplateLiteral); ok {
			c.compileTaggedTemplate(n.Callee, tmpl)
			return
		}
	}
	// Check if this is a method call (callee is MemberExpression)
	if member, ok := n.Callee.(*ast.MemberExpression); ok {
		if member.Optional || n.Optional {
			// Optional method call: obj?.method(args)
			// Stack: [obj]
			c.compileExpression(member.Object)
			c.emit(bytecode.OP_DUP, 0, 0) // [obj, obj]
			notNullishJump := c.emit(bytecode.OP_JUMP_IF_NOT_NULLISH, 0, 0)
			// Nullish path: pop both, push undefined
			c.emit(bytecode.OP_POP, 0, 0) // [obj]
			c.emit(bytecode.OP_POP, 0, 0) // []
			c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0) // [undefined]
			endJump := c.emit(bytecode.OP_JUMP, 0, 0)
			// Not-nullish path: obj on stack (dup was popped)
			c.fn.Patch(notNullishJump, int32(c.fn.CurrentPC()))
			c.emit(bytecode.OP_DUP, 0, 0) // dup obj for this
			if member.Computed {
				c.compileExpression(member.Property)
				c.emit(bytecode.OP_GET_ELEMENT, 0, 0)
			} else {
				nameIdx := c.emitString(c.privateKey(member.Property.(*ast.Identifier).Name))
				ic := c.allocICSlot()
				c.emitWithIC(bytecode.OP_GET_PROPERTY, nameIdx, 0, ic)
			}
			// Stack: [obj, method]
			for _, arg := range n.Arguments {
				c.compileExpression(arg)
			}
			// Stack: [obj, method, args...]
			c.emit(bytecode.OP_CALL_METHOD, int32(len(n.Arguments)), 0)
			c.fn.Patch(endJump, int32(c.fn.CurrentPC()))
			return
		}
		// Check if this is a super.method() call
		if _, isSuper := member.Object.(*ast.SuperExpression); isSuper && c.superSlot >= 0 {
			// super.method(): `this` is bound to the current receiver, and the
			// method comes from the parent.
			//
			// Which "parent" depends on where we are:
			//   instance method -> Parent.prototype   (B.prototype.__proto__ = A.prototype)
			//   static method   -> Parent constructor (B.__proto__ = A)
			// Reading .prototype unconditionally made `static s(){ return super.s() }`
			// look for the method on the prototype object, where it does not exist,
			// producing "undefinedB" instead of "AB".
			// Stack layout for OP_CALL_METHOD: [this, method, args...]
			c.emit(bytecode.OP_PUSH_THIS, 0, 0) // [this]
			// __super__ is in an enclosing function scope, access via upvalue
			if uvIdx, ok := c.currentScope().resolveUpvalue(c.superName); ok {
				c.emit(bytecode.OP_LOAD_UPVALUE, int32(uvIdx), 0) // [this, super]
			} else {
				c.emit(bytecode.OP_LOAD_LOCAL, int32(c.superSlot), 0) // [this, super]
			}
			if !c.inStaticMethod {
				protoStr := c.emitString("prototype")
				c.emit(bytecode.OP_GET_PROPERTY, protoStr, 0) // [this, superProto]
			}
			if member.Computed {
				c.compileExpression(member.Property)
				c.emit(bytecode.OP_GET_ELEMENT, 0, 0)
			} else {
				nameIdx := c.emitString(c.privateKey(member.Property.(*ast.Identifier).Name))
				ic := c.allocICSlot()
				c.emitWithIC(bytecode.OP_GET_PROPERTY, nameIdx, 0, ic)
			}
			// Stack: [this, method]
			for _, arg := range n.Arguments {
				c.compileExpression(arg)
			}
			// Stack: [this, method, args...]
			c.emit(bytecode.OP_CALL_METHOD, int32(len(n.Arguments)), 0)
			return
		}
		// Check for spread arguments in method call
		hasMethodSpread := false
		for _, arg := range n.Arguments {
			if _, ok := arg.(*ast.SpreadElement); ok {
				hasMethodSpread = true
				break
			}
		}
		if hasMethodSpread {
			// Method call with spread: push obj, get method, build args array, CALL_METHOD -1
			c.compileExpression(member.Object)
			c.emit(bytecode.OP_DUP, 0, 0) // dup obj for this
			if member.Computed {
				c.compileExpression(member.Property)
				c.emit(bytecode.OP_GET_ELEMENT, 0, 0)
			} else {
				nameIdx := c.emitString(c.privateKey(member.Property.(*ast.Identifier).Name))
				ic := c.allocICSlot()
				c.emitWithIC(bytecode.OP_GET_PROPERTY, nameIdx, 0, ic)
			}
			// Stack: [obj, method]
			// Build args array
			c.emit(bytecode.OP_NEW_ARRAY, 0, 0)
			for _, arg := range n.Arguments {
				if spread, ok := arg.(*ast.SpreadElement); ok {
					c.compileExpression(spread.Argument)
					c.emit(bytecode.OP_SPREAD, 0, 0)
				} else {
					c.compileExpression(arg)
					c.emit(bytecode.OP_ARRAY_PUSH, 0, 0)
				}
			}
			// Stack: [obj, method, argsArray]
			c.emit(bytecode.OP_CALL_METHOD, -1, 0)
			return
		}
		// Method call: push object as this, then get method
		// Stack: [obj, method, args...]
		c.compileExpression(member.Object)
		c.emit(bytecode.OP_DUP, 0, 0) // dup obj for this
		if member.Computed {
			c.compileExpression(member.Property)
			c.emit(bytecode.OP_GET_ELEMENT, 0, 0)
		} else {
			nameIdx := c.emitString(c.privateKey(member.Property.(*ast.Identifier).Name))
			ic := c.allocICSlot()
			c.emitWithIC(bytecode.OP_GET_PROPERTY, nameIdx, 0, ic)
		}
		// Stack: [obj, method]
		// Now push args
		for _, arg := range n.Arguments {
			c.compileExpression(arg)
		}
		// Stack: [obj, method, args...]
		// Use OP_CALL_METHOD: argCount, this is below callee
		c.emit(bytecode.OP_CALL_METHOD, int32(len(n.Arguments)), 0)
		return
	}
	
	// Check if any argument is a spread
	hasSpread := false
	for _, arg := range n.Arguments {
		if _, ok := arg.(*ast.SpreadElement); ok {
			hasSpread = true
			break
		}
	}
	if hasSpread {
		// For member expressions with spread, use CALL_METHOD with -1
		if member, ok := n.Callee.(*ast.MemberExpression); ok && !member.Computed {
			// Push object as this
			c.compileExpression(member.Object)
			// Get method
			nameIdx := c.emitString(c.privateKey(member.Property.(*ast.Identifier).Name))
			ic := c.allocICSlot()
			c.emitWithIC(bytecode.OP_GET_PROPERTY, nameIdx, 0, ic)
			// Stack: [obj, method]
			// Build args array
			c.emit(bytecode.OP_NEW_ARRAY, 0, 0)
			for _, arg := range n.Arguments {
				if spread, ok := arg.(*ast.SpreadElement); ok {
					c.compileExpression(spread.Argument)
					c.emit(bytecode.OP_SPREAD, 0, 0)
				} else {
					c.compileExpression(arg)
					c.emit(bytecode.OP_ARRAY_PUSH, 0, 0)
				}
			}
			// Stack: [obj, method, argsArray]
			// Use CALL_METHOD with -1 (spread flag)
			c.emit(bytecode.OP_CALL_METHOD, -1, 0)
		} else if member, ok := n.Callee.(*ast.MemberExpression); ok && member.Computed {
			// Computed member: obj[expr]
			c.compileExpression(member.Object)
			c.compileExpression(member.Property)
			c.emit(bytecode.OP_GET_ELEMENT, 0, 0)
			// Stack: [obj, method]
			c.emit(bytecode.OP_NEW_ARRAY, 0, 0)
			for _, arg := range n.Arguments {
				if spread, ok := arg.(*ast.SpreadElement); ok {
					c.compileExpression(spread.Argument)
					c.emit(bytecode.OP_SPREAD, 0, 0)
				} else {
					c.compileExpression(arg)
					c.emit(bytecode.OP_ARRAY_PUSH, 0, 0)
				}
			}
			c.emit(bytecode.OP_CALL_METHOD, -1, 0)
		} else {
			c.emit(bytecode.OP_NEW_ARRAY, 0, 0)
			for _, arg := range n.Arguments {
				if spread, ok := arg.(*ast.SpreadElement); ok {
					c.compileExpression(spread.Argument)
					c.emit(bytecode.OP_SPREAD, 0, 0)
				} else {
					c.compileExpression(arg)
					c.emit(bytecode.OP_ARRAY_PUSH, 0, 0)
				}
			}
			c.compileExpression(n.Callee)
			c.emit(bytecode.OP_CALL, -1, 0)
		}
	} else {
		for _, arg := range n.Arguments {
			c.compileExpression(arg)
		}
		c.compileExpression(n.Callee)
		c.emit(bytecode.OP_CALL, int32(len(n.Arguments)), 0)
	}
}

// compileTaggedTemplate compiles a tagged template literal: tag\`hello \${expr} world\`
// The tag function receives (strings, ...expressions) where strings is a frozen array
// of the template string segments.
func (c *Compiler) compileTaggedTemplate(tag ast.Expression, tmpl *ast.TemplateLiteral) {
	// ES2015 12.2.9.3: the tag receives the template object -- an array of the
	// cooked strings with a frozen-looking `raw` property holding the raw
	// (un-escaped) source text, same length. String.raw reads exactly that, so
	// without `raw` it silently produces the empty string.
	//
	// Build `raw` first (it must be a separate array), keep it in a temp local,
	// then build the cooked array and attach raw to it.
	rawSlot := c.currentScope().declare("__tmpl_raw__")
	c.emit(bytecode.OP_NEW_ARRAY, 0, 0)
	for _, quasi := range tmpl.Quasis {
		c.emit(bytecode.OP_DUP, 0, 0)
		c.emit(bytecode.OP_PUSH_STRING, c.emitString(quasi.Raw), 0)
		c.emit(bytecode.OP_ARRAY_PUSH, 0, 0)
	}
	c.emit(bytecode.OP_STORE_LOCAL, int32(rawSlot), 0)

	c.emit(bytecode.OP_NEW_ARRAY, 0, 0)
	for _, quasi := range tmpl.Quasis {
		c.emit(bytecode.OP_DUP, 0, 0)
		c.emit(bytecode.OP_PUSH_STRING, c.emitString(quasi.Cooked), 0)
		c.emit(bytecode.OP_ARRAY_PUSH, 0, 0)
	}
	// Attach `raw`. OP_SET_PROPERTY takes the property name from the constant
	// pool (Operand), not from the stack, and pushes the assigned value back as
	// its result -- drop that result so the template object is the only thing
	// left on the stack for the call.
	c.emit(bytecode.OP_DUP, 0, 0)
	c.emit(bytecode.OP_LOAD_LOCAL, int32(rawSlot), 0)
	c.emit(bytecode.OP_SET_PROPERTY, int32(c.emitString("raw")), 0)
	c.emit(bytecode.OP_POP, 0, 0)
	// Push expressions as additional arguments
	argCount := 1 // strings array
	for _, expr := range tmpl.Expressions {
		c.compileExpression(expr)
		argCount++
	}
	// Push tag function on top (OP_CALL expects callee on top)
	c.compileExpression(tag)
	// Stack: [strings, expr1, expr2, ..., tag]
	c.emit(bytecode.OP_CALL, int32(argCount), 0)
}

func (c *Compiler) compileCallWithSpread(n *ast.CallExpression) {
	// Build args array, then spread
	c.emit(bytecode.OP_NEW_ARRAY, 0, 0)
	for _, arg := range n.Arguments {
		if spread, ok := arg.(*ast.SpreadElement); ok {
			c.compileExpression(spread.Argument)
			c.emit(bytecode.OP_SPREAD, 0, 0)
		} else {
			c.compileExpression(arg)
			c.emit(bytecode.OP_ARRAY_PUSH, 0, 0)
		}
	}
	c.compileExpression(n.Callee)
	// TODO: need OP_CALL_SPREAD or flatten at runtime
	c.emit(bytecode.OP_CALL, 0, 0)
}

func (c *Compiler) compileNew(n *ast.NewExpression) {
	// Check for spread arguments
	hasSpread := false
	for _, arg := range n.Arguments {
		if _, ok := arg.(*ast.SpreadElement); ok {
			hasSpread = true
			break
		}
	}
	if hasSpread {
		// Build args array, then use OP_NEW with spread flag
		c.emit(bytecode.OP_NEW_ARRAY, 0, 0)
		for _, arg := range n.Arguments {
			if spread, ok := arg.(*ast.SpreadElement); ok {
				c.compileExpression(spread.Argument)
				c.emit(bytecode.OP_SPREAD, 0, 0)
			} else {
				c.emit(bytecode.OP_DUP, 0, 0)
				c.compileExpression(arg)
				c.emit(bytecode.OP_ARRAY_PUSH, 0, 0)
			}
		}
		c.compileExpression(n.Callee)
		c.emit(bytecode.OP_NEW, int32(-1), 0) // -1 signals spread
	} else {
		for _, arg := range n.Arguments {
			c.compileExpression(arg)
		}
		c.compileExpression(n.Callee)
		c.emit(bytecode.OP_NEW, int32(len(n.Arguments)), 0)
	}
}

// emitGetProp emits a property read. A private name (#x) goes through
// OP_GET_PRIVATE so that reading it off a receiver of the wrong class throws
// TypeError instead of yielding undefined — the brand check V8 performs.
func (c *Compiler) emitGetProp(idx int32) {
	if strings.HasPrefix(c.fn.Constants[idx].(string), value.PrivateKeyPrefix) {
		c.emit(bytecode.OP_GET_PRIVATE, idx, 0)
		return
	}
	c.emitWithIC(bytecode.OP_GET_PROPERTY, idx, 0, c.allocICSlot())
}

func (c *Compiler) compileMember(n *ast.MemberExpression) {
	c.compileExpression(n.Object)
	if n.Optional {
		// For optional chaining: if obj is null/undefined, short-circuit to undefined
		// Stack: [obj]
		c.emit(bytecode.OP_DUP, 0, 0) // [obj, obj]
		// JUMP_IF_NOT_NULLISH: if NOT nullish, pop the dup and jump to property access
		// If nullish, fall through (dup still on stack)
		notNullishJump := c.emit(bytecode.OP_JUMP_IF_NOT_NULLISH, 0, 0)
		// Nullish path: pop both obj and dup, push undefined
		c.emit(bytecode.OP_POP, 0, 0) // [obj]
		c.emit(bytecode.OP_POP, 0, 0) // []
		c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0) // [undefined]
		endJump := c.emit(bytecode.OP_JUMP, 0, 0) // skip the property access
		// Not-nullish path: obj is on stack (dup was popped by JUMP_IF_NOT_NULLISH)
		c.fn.Patch(notNullishJump, int32(c.fn.CurrentPC()))
		if n.Computed {
			c.compileExpression(n.Property)
			c.emit(bytecode.OP_GET_ELEMENT, 0, 0)
		} else {
			if ident, ok := n.Property.(*ast.Identifier); ok {
				idx := c.emitString(c.privateKey(ident.Name))
				c.emitGetProp(idx)
			}
		}
		c.fn.Patch(endJump, int32(c.fn.CurrentPC()))
	} else {
		if n.Computed {
			c.compileExpression(n.Property)
			c.emit(bytecode.OP_GET_ELEMENT, 0, 0)
		} else {
			if ident, ok := n.Property.(*ast.Identifier); ok {
				idx := c.emitString(c.privateKey(ident.Name))
				c.emitGetProp(idx)
			}
		}
	}
}

func (c *Compiler) compileArray(n *ast.ArrayExpression) {
	// Check if any element is a spread
	hasSpread := false
	for _, elem := range n.Elements {
		if _, ok := elem.(*ast.SpreadElement); ok {
			hasSpread = true
			break
		}
	}
	if hasSpread {
		c.emit(bytecode.OP_NEW_ARRAY, 0, 0)
		for _, elem := range n.Elements {
			if elem == nil {
				c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
				c.emit(bytecode.OP_ARRAY_PUSH, 0, 0)
			} else if spread, ok := elem.(*ast.SpreadElement); ok {
				c.compileExpression(spread.Argument)
				c.emit(bytecode.OP_SPREAD, 0, 0)
			} else {
				c.compileExpression(elem)
				c.emit(bytecode.OP_ARRAY_PUSH, 0, 0)
			}
		}
		return
	}
	count := 0
	for _, elem := range n.Elements {
		if elem != nil {
			c.compileExpression(elem)
			count++
		} else {
			c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
			count++
		}
	}
	c.emit(bytecode.OP_NEW_ARRAY, int32(count), 0)
}

func (c *Compiler) compileObject(n *ast.ObjectExpression) {
	// Pre-compute the property name order for plain data literals so the
	// interpreter can build the hidden-class chain in one pass instead of
	// paying a map copy per property inside Object.Set.
	if keys, ok := staticObjectKeys(n); ok {
		c.emit(bytecode.OP_NEW_OBJECT, c.emitConstant(keys), 0)
	} else {
		c.emit(bytecode.OP_NEW_OBJECT, 0, 0)
	}
	for _, prop := range n.Properties {
		if prop.Spread {
			// Spread: copy properties from source object
			// Stack: [obj]
			c.compileExpression(prop.Value)  // [obj, src]
			c.emit(bytecode.OP_SPREAD_OBJECT, 0, 0)  // [obj] — copies src props to obj
			continue
		}
		if prop.Kind == "get" || prop.Kind == "set" {
			c.compileExpression(prop.Value) // [obj, fn]
			var idx int32
			if ident, ok := prop.Key.(*ast.Identifier); ok {
				idx = c.emitString(c.privateKey(ident.Name))
			} else if lit, ok := prop.Key.(*ast.Literal); ok {
				if s, ok := lit.Value.(string); ok {
					idx = c.emitString(s)
				}
			}
			if prop.Kind == "get" {
				c.emit(bytecode.OP_DEFINE_GETTER, idx, 0) // pops fn, obj stays
			} else {
				c.emit(bytecode.OP_DEFINE_SETTER, idx, 0) // pops fn, obj stays
			}
			continue
		}
		if prop.Computed {
			// Computed property: { [expr]: value }
			// Stack: [obj]
			c.emit(bytecode.OP_DUP, 0, 0)           // [obj, obj]
			c.compileExpression(prop.Key)            // [obj, obj, key]
			c.compileExpression(prop.Value)          // [obj, obj, key, value]
			c.emit(bytecode.OP_SET_ELEMENT, 0, 0)    // [obj, value] — pops [obj,key,val], pushes val
			c.emit(bytecode.OP_POP, 0, 0)            // [obj]
			continue
		}
		c.emit(bytecode.OP_DUP, 0, 0)
		c.compileExpression(prop.Value)
		if ident, ok := prop.Key.(*ast.Identifier); ok {
			var propName string
			if prop.Kind == "get" {
				propName = "__get_" + ident.Name
			} else if prop.Kind == "set" {
				propName = "__set_" + ident.Name
			} else {
				propName = ident.Name
			}
			idx := c.emitString(propName)
			c.emit(bytecode.OP_INIT_PROP, idx, 0)
		} else if lit, ok := prop.Key.(*ast.Literal); ok {
			if s, ok := lit.Value.(string); ok {
				idx := c.emitString(s)
				c.emit(bytecode.OP_INIT_PROP, idx, 0)
			} else if n2, ok := lit.Value.(float64); ok {
				// Numeric key
				c.emit(bytecode.OP_POP, 0, 0) // undo dup
				c.emit(bytecode.OP_POP, 0, 0) // undo value
				c.emit(bytecode.OP_DUP, 0, 0) // obj
				c.emit(bytecode.OP_PUSH_FLOAT, c.emitFloat(n2), 0) // obj, key
				c.compileExpression(prop.Value) // obj, key, value
				c.emit(bytecode.OP_SET_ELEMENT, 0, 0)
			}
		}
		c.emit(bytecode.OP_POP, 0, 0)
	}
}

func (c *Compiler) compileFunctionExpression(n *ast.FunctionExpression) {
	name := ""
	if n.Name != nil {
		name = n.Name.Name
	}
	subFn := bytecode.NewFunction(name, len(n.Params))
	subFn.Source = c.funcSourceAt(n.Pos(), false)
	subFn.Source = n.Source
	subFn.IsStrict = hasUseStrictDirective(n.Body.Body)
	subFn.IsGenerator = n.IsGenerator
	subFn.IsAsync = n.IsAsync
	c.pushScope(true)
	paramSlots := make([]int, len(n.Params))
	for i, param := range n.Params {
		paramSlots[i] = c.currentScope().declare(param.Name)
	}
	if n.Name != nil {
		selfSlot := c.currentScope().declare(n.Name.Name)
		subFn.SelfSlot = selfSlot
	}
	prevFn := c.fn
	prevStringPool := c.stringPool
	prevFloatPool := c.floatPool
	c.stringPool = make(map[string]int32)
	c.floatPool = make(map[float64]int32)
	c.fn = subFn
	// Default parameters
	for i := range n.Params {
		if i < len(n.Defaults) && n.Defaults[i] != nil {
			// Same shape as the function-declaration prologue: DUP keeps
			// the value for the fall-through store, POP drops the copy the
			// conditional consumed, so both paths leave the stack balanced.
			c.emit(bytecode.OP_LOAD_LOCAL, int32(paramSlots[i]), 0)
			c.emit(bytecode.OP_DUP, 0, 0)
			jumpHasValue := c.emit(bytecode.OP_JUMP_IF_NOT_UNDEF, 0, 0)
			c.emit(bytecode.OP_POP, 0, 0)
			c.compileExpression(n.Defaults[i])
			c.emit(bytecode.OP_STORE_LOCAL, int32(paramSlots[i]), 0)
			c.fn.Patch(jumpHasValue, int32(c.fn.CurrentPC()))
		}
	}
	// Rest parameter
	if n.RestParam != nil {
		restSlot := c.currentScope().declare(n.RestParam.Name)
		subFn.RestParamSlot = restSlot
		subFn.RestParamCount = len(n.Params)
		c.emit(bytecode.OP_REST_COLLECT, int32(restSlot), 0)
	}
	c.hoistFunctionDeclarations(n.Body.Body)
	// `var` must be hoisted here too. Function expressions (and therefore
	// IIFEs) previously skipped this, so a nested function compiled before
	// the enclosing vars were declared and resolved them as globals:
	//   (function(){ var calls=0; function g(){calls++} g(); return calls })()
	// returned 0 instead of 1.
	c.hoistVarDeclarations(n.Body.Body)
	// Same dead-zone prologue for function expressions / arrow bodies.
	c.hoistLexicalDeclarations(n.Body.Body)
	c.boundFnStack = append(c.boundFnStack, make(map[*ast.FunctionDeclaration]bool))
	for _, stmt := range n.Body.Body {
		if fd, ok := stmt.(*ast.FunctionDeclaration); ok && fd.Name != nil {
			c.compileFunctionDeclaration(fd)
			c.boundFnMark(fd)
		}
	}
	c.compileStatementsPop(n.Body.Body, len(n.Body.Body))
	c.boundFnStack = c.boundFnStack[:len(c.boundFnStack)-1]
	c.emit(bytecode.OP_RETURN_UNDEF, 0, 0)
	c.fn = prevFn
	c.stringPool = prevStringPool
	c.floatPool = prevFloatPool
	subFn.LocalCount = c.currentScope().NextSlot
	subFn.UpvalueInfos = c.currentScope().Upvalues
	c.popScope()
	idx := c.fn.AddConstant(subFn)
	c.emit(bytecode.OP_PUSH_FUNC, idx, 0)
}

// funcSource returns the verbatim source of a function, which
// Function.prototype.toString is required to reproduce. The range comes from the
// node's recorded start position; when it is unavailable the call returns "" and
// the caller falls back to a reconstructed signature.
func (c *Compiler) funcSource(start, end ast.Position) string {
	src := c.sourceText
	if src == "" || end.Offset <= start.Offset || start.Offset < 0 || end.Offset > len(src) {
		return ""
	}
	return src[start.Offset:end.Offset]
}

// funcSourceAt reconstructs a function's source text starting at the node's
// offset. The AST records only start positions, so the extent is found by
// scanning to the matching brace or, for arrow functions, to the end of the
// expression. Returns "" when the text cannot be recovered, in which case the
// caller falls back to a synthetic signature.
func (c *Compiler) funcSourceAt(start ast.Position, isArrow bool) string {
	src := c.sourceText
	off := start.Offset
	if src == "" || off < 0 || off >= len(src) {
		return ""
	}
	depth := 0
	seenBrace := false
	quote := byte(0)
	for i := off; i < len(src); i++ {
		ch := src[i]
		if quote != 0 {
			if ch == '\\' {
				i++
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote = ch
		case '/':
			// Skip line and block comments so braces inside them do not count.
			if i+1 < len(src) && src[i+1] == '/' {
				for i < len(src) && src[i] != '\n' {
					i++
				}
			} else if i+1 < len(src) && src[i+1] == '*' {
				i += 2
				for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
					i++
				}
				i++
			}
		case '{':
			depth++
			seenBrace = true
		case '}':
			depth--
			if depth == 0 && seenBrace {
				return src[off : i+1]
			}
		}
	}
	return ""
}

func (c *Compiler) compileArrowFunction(n *ast.ArrowFunctionExpression) {
	subFn := bytecode.NewFunction("<arrow>", len(n.Params))
	subFn.Source = c.funcSourceAt(n.Pos(), true)
	subFn.IsArrow = true
	if blk, ok := n.Body.(*ast.BlockStatement); ok {
		subFn.IsStrict = hasUseStrictDirective(blk.Body)
	}
	subFn.IsAsync = n.IsAsync
	c.pushScope(true)
	paramSlots := make([]int, len(n.Params))
	for i, param := range n.Params {
		paramSlots[i] = c.currentScope().declare(param.Name)
	}
	prevFn := c.fn
	prevStringPool := c.stringPool
	prevFloatPool := c.floatPool
	c.stringPool = make(map[string]int32)
	c.floatPool = make(map[float64]int32)
	c.fn = subFn
	// Default parameters
	for i := range n.Params {
		if i < len(n.Defaults) && n.Defaults[i] != nil {
			// Same shape as the function-declaration prologue: DUP keeps
			// the value for the fall-through store, POP drops the copy the
			// conditional consumed, so both paths leave the stack balanced.
			c.emit(bytecode.OP_LOAD_LOCAL, int32(paramSlots[i]), 0)
			c.emit(bytecode.OP_DUP, 0, 0)
			jumpHasValue := c.emit(bytecode.OP_JUMP_IF_NOT_UNDEF, 0, 0)
			c.emit(bytecode.OP_POP, 0, 0)
			c.compileExpression(n.Defaults[i])
			c.emit(bytecode.OP_STORE_LOCAL, int32(paramSlots[i]), 0)
			c.fn.Patch(jumpHasValue, int32(c.fn.CurrentPC()))
		}
	}
	// Rest parameter
	if n.RestParam != nil {
		restSlot := c.currentScope().declare(n.RestParam.Name)
		subFn.RestParamSlot = restSlot
		subFn.RestParamCount = len(n.Params)
		c.emit(bytecode.OP_REST_COLLECT, int32(restSlot), 0)
	}
	if block, ok := n.Body.(*ast.BlockStatement); ok {
		for _, stmt := range block.Body {
			c.compileStatement(stmt)
		}
		c.emit(bytecode.OP_RETURN_UNDEF, 0, 0)
	} else {
		c.compileExpression(n.Body.(ast.Expression))
		c.emit(bytecode.OP_RETURN, 0, 0)
	}
	c.fn = prevFn
	c.stringPool = prevStringPool
	c.floatPool = prevFloatPool
	subFn.LocalCount = c.currentScope().NextSlot
	subFn.UpvalueInfos = c.currentScope().Upvalues
	c.popScope()
	idx := c.fn.AddConstant(subFn)
	c.emit(bytecode.OP_PUSH_FUNC, idx, 0)
}

// Error returns compilation errors if any.
func (c *Compiler) Error() error {
	return nil
}

// String returns a disassembly of the compiled function.
func (c *Compiler) String() string {
	return fmt.Sprintf("Compiled: %s (%d instructions)", c.fn.Name, len(c.fn.Instructions))
}

// compileImport compiles an import declaration.
// For now, imports are resolved at the module level before execution.
// The compiler emits OP_IMPORT to load the module namespace, then
// stores individual exports into local/global variables.
func (c *Compiler) compileImport(n *ast.ImportDeclaration) {
	if len(n.Specifiers) == 0 {
		// Side-effect only import: import "./module"
		srcIdx := c.emitString(n.Source)
		c.emit(bytecode.OP_IMPORT, srcIdx, 0)
		c.emit(bytecode.OP_POP, 0, 0)
		return
	}

	// Load module namespace object
	srcIdx := c.emitString(n.Source)
	c.emit(bytecode.OP_IMPORT, srcIdx, 0)

	// For each specifier, extract the export and store it
	for _, spec := range n.Specifiers {
		if spec.IsNamespace {
			// import * as foo from "./module"
			// The namespace object is already on stack
			slot := c.currentScope().declare(spec.Local)
			c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
			// Need to re-push module for next specifier
			// But we already consumed it. Re-import.
			if len(n.Specifiers) > 1 {
				c.emit(bytecode.OP_IMPORT, srcIdx, 0)
			}
		} else if spec.IsDefault {
			// import foo from "./module"
			// Get default export from module namespace
			defaultIdx := c.emitString("default")
			c.emit(bytecode.OP_GET_PROPERTY, defaultIdx, 0)
			slot := c.currentScope().declare(spec.Local)
			c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
			if len(n.Specifiers) > 1 {
				c.emit(bytecode.OP_IMPORT, srcIdx, 0)
			}
		} else {
			// import { foo } from "./module"
			importedIdx := c.emitString(spec.Imported)
			c.emit(bytecode.OP_GET_PROPERTY, importedIdx, 0)
			slot := c.currentScope().declare(spec.Local)
			c.emit(bytecode.OP_STORE_LOCAL, int32(slot), 0)
			if len(n.Specifiers) > 1 {
				c.emit(bytecode.OP_IMPORT, srcIdx, 0)
			}
		}
	}
}

// compileExport compiles an export declaration.
func (c *Compiler) compileExport(n *ast.ExportDeclaration) {
	if n.IsDefault {
		// export default <expression>
		if exprStmt, ok := n.Declaration.(*ast.ExpressionStatement); ok {
			c.compileExpression(exprStmt.Expression)
			c.emit(bytecode.OP_EXPORT_DEFAULT, 0, 0)
			return
		}
		// export default function/class declaration
		c.compileStatement(n.Declaration)
		c.emit(bytecode.OP_EXPORT_DEFAULT, 0, 0)
		return
	}

	// export var/let/const/function/class
	if n.Declaration != nil {
		c.compileStatement(n.Declaration)
		// Emit OP_EXPORT for each declared name
		switch decl := n.Declaration.(type) {
		case *ast.VariableDeclaration:
			for _, d := range decl.Declarations {
				if ident, ok := d.Name.(*ast.Identifier); ok {
					c.compileIdentifier(ident)
					nameIdx := c.emitString(c.privateKey(ident.Name))
					c.emit(bytecode.OP_EXPORT, nameIdx, 0)
				}
			}
		case *ast.FunctionDeclaration:
			if decl.Name != nil {
				c.compileIdentifier(decl.Name)
				nameIdx := c.emitString(decl.Name.Name)
				c.emit(bytecode.OP_EXPORT, nameIdx, 0)
			}
		}
	}

	// re-export: export { foo } from "./module"
	if n.Source != "" {
		srcIdx := c.emitString(n.Source)
		c.emit(bytecode.OP_IMPORT, srcIdx, 0)
		c.emit(bytecode.OP_POP, 0, 0)
	}
}

// compileYield compiles a yield expression.
// yield expr → compile expr, emit OP_YIELD
// yield (bare) → push undefined, emit OP_YIELD
// yield* expr → compile expr, get iterator, loop: next() → if done, return value; else yield value
func (c *Compiler) compileYield(n *ast.YieldExpression) {
	if n.Delegate {
		// yield* iterable
		// Compile the iterable expression
		if n.Argument != nil {
			c.compileExpression(n.Argument)
		} else {
			c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
		}

		// Get iterator: OP_YIELD_DELEGATE pops iterable, pushes iterator
		// Stack: [iterable] -> [iterator]
		c.emit(bytecode.OP_YIELD_DELEGATE, 0, 0)

		// Loop start — stack: [iterator]
		loopStart := c.fn.CurrentPC()

		// We need to call iterator.next() but keep iterator on stack.
		// OP_CALL_METHOD(0) consumes [this, method] and pushes [result].
		// So we need 3 copies: [iterator, iterator, iterator]
		// -> GET_PROPERTY("next") on top -> [iterator, iterator, nextFn]
		// -> CALL_METHOD(0) consumes [iterator, nextFn] -> [iterator, result]
		c.emit(bytecode.OP_DUP, 0, 0) // [iterator, iterator]
		c.emit(bytecode.OP_DUP, 0, 0) // [iterator, iterator, iterator]
		nextIdx := c.emitString("next")
		c.emit(bytecode.OP_GET_PROPERTY, nextIdx, 0) // [iterator, iterator, nextFn]
		c.emit(bytecode.OP_CALL_METHOD, 0, 0) // [iterator, result]

		// Check result.done
		// Stack: [iterator, result]
		c.emit(bytecode.OP_DUP, 0, 0) // [iterator, result, result]
		doneIdx := c.emitString("done")
		c.emit(bytecode.OP_GET_PROPERTY, doneIdx, 0) // [iterator, result, done]

		// If done, jump to end (pops done)
		doneJump := c.emit(bytecode.OP_JUMP_IF_TRUE, 0, 0) // [iterator, result]

		// Not done: get result.value and yield it
		// Stack: [iterator, result]
		// GET_PROPERTY("value") pops result, pushes value -> [iterator, value]
		valIdx := c.emitString("value")
		c.emit(bytecode.OP_GET_PROPERTY, valIdx, 0) // [iterator, value]
		// YIELD pops value, yields it, pushes sentValue -> [iterator, sentValue]
		c.emit(bytecode.OP_YIELD, 0, 0)
		// After yield resumes, push the value sent via next(arg)
		c.emit(bytecode.OP_GENERATOR_RESUME, 0, 0)
		// POP sentValue -> [iterator]
		c.emit(bytecode.OP_POP, 0, 0)

		// Jump back to loop start — stack: [iterator]
		c.emit(bytecode.OP_JUMP, int32(loopStart), 0)

		// Done: stack is [iterator, result]
		donePos := c.fn.CurrentPC()
		c.fn.Patch(doneJump, int32(donePos))
		// POP iterator -> [result]
		c.emit(bytecode.OP_POP, 0, 0)
		// GET result.value -> [returnValue]
		valIdx2 := c.emitString("value")
		c.emit(bytecode.OP_GET_PROPERTY, valIdx2, 0) // [returnValue]
		return
	}
	if n.Argument != nil {
		c.compileExpression(n.Argument)
	} else {
		c.emit(bytecode.OP_PUSH_UNDEFINED, 0, 0)
	}
	c.emit(bytecode.OP_YIELD, 0, 0)
	// After yield resumes, push the value sent via next(arg)
	c.emit(bytecode.OP_GENERATOR_RESUME, 0, 0)
}

// staticObjectKeys reports whether every property of the literal has a static
// name and no spread/computed/accessor entries, returning the key order.
func staticObjectKeys(n *ast.ObjectExpression) ([]string, bool) {
	keys := make([]string, 0, len(n.Properties))
	for _, prop := range n.Properties {
		if prop.Spread || prop.Computed {
			return nil, false
		}
		if prop.Kind == "get" || prop.Kind == "set" {
			return nil, false
		}
		switch k := prop.Key.(type) {
		case *ast.Identifier:
			keys = append(keys, k.Name)
		case *ast.Literal:
			if s, ok := k.Value.(string); ok {
				keys = append(keys, s)
			} else {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	return keys, true
}
