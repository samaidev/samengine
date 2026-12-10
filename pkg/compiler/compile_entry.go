package compiler

import (
	"github.com/samaidev/samengine/pkg/ast"
	"github.com/samaidev/samengine/pkg/bytecode"
)

// Compile parses and compiles source into a bytecode Function.
func Compile(program *ast.Program) (*bytecode.Function, error) {
	c := New()
	// Hoist top-level function declarations first so mutually recursive
	// functions can see each other while their bodies are compiled.
	c.hoistFunctionDeclarations(program.Body)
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
	return c.fn, nil
}
