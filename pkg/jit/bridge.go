// Package jit - Baseline JIT integration interface.
// This file defines the interface that the interpreter implements,
// allowing the JIT to call back into the interpreter for operations
// it can't handle natively (global vars, function calls, property access).
package jit

import (
	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/value"
)

// InterpBridge is the interface the interpreter implements to support
// baseline JIT execution. This avoids circular imports.
type InterpBridge interface {
	// GetGlobal retrieves a global variable by name.
	GetGlobal(name string) value.Value
	// CallFunction calls a function value with the given args.
	CallFunction(fn value.Value, this value.Value, args []value.Value) value.Value
	// GetProperty retrieves a property from an object.
	GetProperty(obj value.Value, key string) value.Value
	// SetProperty sets a property on an object.
	SetProperty(obj value.Value, key string, val value.Value)
	// NewObject creates a new empty object.
	NewObject() value.Value
	// NewArray creates a new array with the given elements.
	NewArray(elements []value.Value) value.Value
}

// BaselineRunner executes a baseline-compiled function using an InterpBridge.
type BaselineRunner struct {
	bridge InterpBridge
}

// NewBaselineRunner creates a runner with the given interpreter bridge.
func NewBaselineRunner(bridge InterpBridge) *BaselineRunner {
	return &BaselineRunner{bridge: bridge}
}

// RunFunction executes a baseline-compiled function.
// It sets up the ExecContext and runs the closure chain.
// Returns (result, fallbackPC, true) if executed, or (_, _, false) if fallback needed.
func (r *BaselineRunner) RunFunction(entry *BaselineEntry, this value.Value, args []value.Value, upvalues []value.Value) (value.Value, int, bool) {
	fn := entry.fn

	// Set up locals
	locals := make([]value.Value, fn.LocalCount)
	// Copy args into local slots
	for i := 0; i < len(args) && i < fn.ParamCount; i++ {
		if i < len(locals) {
			locals[i] = args[i]
		}
	}
	// Self slot (for recursion)
	if fn.SelfSlot >= 0 && fn.SelfSlot < len(locals) {
		// Self slot is set by the caller (the function value)
		// We need the function value here — but we don't have it directly
		// The caller should pass it via upvalues or we skip it
	}

	// Set up upvalues
	for i, info := range fn.UpvalueInfos {
		if info.Index < len(upvalues) {
			if fn.ParamCount+i < len(locals) {
				locals[fn.ParamCount+i] = upvalues[info.Index]
			}
		}
	}

	// Stack
	stack := make([]value.Value, fn.StackDepth+16)

	ctx := &ExecContext{
		Stack:    stack,
		SP:       0,
		Locals:   locals,
		This:     this,
		Args:     args,
		Upvalues: upvalues,
		PC:       0,
		Result:   value.Undefined(),
		Interp:   r.bridge,
	}

	result, fallback := entry.Execute(ctx)
	if fallback {
		return result, ctx.PC, false
	}
	return result, 0, true
}

// CompileAndRun is a convenience method that compiles and runs a function.
func (r *BaselineRunner) CompileAndRun(compiler *BaselineCompiler, fn *bytecode.Function, this value.Value, args []value.Value, upvalues []value.Value) (value.Value, bool) {
	entry := compiler.GetCompiled(fn)
	if entry == nil {
		entry = compiler.Compile(fn)
		if entry == nil {
			return value.Undefined(), false
		}
	}
	result, _, ok := r.RunFunction(entry, this, args, upvalues)
	return result, ok
}

// IncrementAndTryCompile increments call count and compiles if threshold reached.
func (r *BaselineRunner) IncrementAndTryCompile(compiler *BaselineCompiler, fn *bytecode.Function) *BaselineEntry {
	return compiler.IncrementCallCount(fn)
}
