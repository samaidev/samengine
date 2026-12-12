package compiler

import (
	"github.com/samaidev/samengine/pkg/ast"
	"github.com/samaidev/samengine/pkg/bytecode"
)

// Compile parses and compiles source into a bytecode Function.
func Compile(program *ast.Program) (*bytecode.Function, error) {
	c := New()
	c.sourceText = program.Source
	// Hoist top-level function declarations first so mutually recursive
	// functions can see each other while their bodies are compiled.
	c.hoistFunctionDeclarations(program.Body)
	// Top-level let / const / class are lexically scoped and start in their
	// temporal dead zone, exactly like block-scoped ones. Without this a
	// top-level `typeof C` above `class C {}` read undefined instead of
	// throwing ReferenceError.
	c.hoistLexicalDeclarations(program.Body)
	// Bind the hoisted declarations before the first statement runs, so a
	// script may call a top-level function above its declaration.
	c.boundFnStack = append(c.boundFnStack, make(map[*ast.FunctionDeclaration]bool))
	for _, stmt := range program.Body {
		if fd, ok := stmt.(*ast.FunctionDeclaration); ok && fd.Name != nil {
			c.compileFunctionDeclaration(fd)
			c.boundFnMark(fd)
		}
	}
	for i, stmt := range program.Body {
		if fd, ok := stmt.(*ast.FunctionDeclaration); ok && c.boundFnHas(fd) {
			continue
		}
		c.compileStatement(stmt)
		// If this is an ExpressionStatement, it leaves a value on stack.
		// For all but the last statement, pop it.
		if _, isExpr := stmt.(*ast.ExpressionStatement); isExpr {
			if i < len(program.Body)-1 {
				c.emit(bytecode.OP_POP, 0, 0)
			}
		}
	}
	c.boundFnStack = c.boundFnStack[:len(c.boundFnStack)-1]
	c.emit(bytecode.OP_HALT, 0, 0)
	c.fn.LocalCount = c.scopes[0].NextSlot
	// Fuse instruction sequences across the whole function tree. Done here, once
	// every jump has been patched, so a branch can never point into the middle
	// of a sequence that fusion is about to absorb.
	fuseTree(c.fn)
	return c.fn, nil
}

// fuseTree applies the peephole fusion pass to a function and, recursively, to
// every nested function reachable through its constants. Nested functions are
// where hot loops usually live, so fusing only the top level would leave most
// of the available dispatch savings on the table.
func fuseTree(f *bytecode.Function) {
	if f == nil {
		return
	}
	FuseFunction(f)
	for _, k := range f.Constants {
		if sub, ok := k.(*bytecode.Function); ok {
			fuseTree(sub)
		}
	}
}
