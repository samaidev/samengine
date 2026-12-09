// Package jit - Baseline JIT execution integration.
// This file provides the execution path that connects the baseline JIT
// compiler with the interpreter. It uses function pointers to avoid
// circular imports.
package jit

import (
	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/value"
)

// JitExecFunc is the function type that executes a baseline-compiled function.
// The interpreter sets this via SetJitExecutor.
type JitExecFunc func(entry *BaselineEntry, fn *bytecode.Function, this value.Value, args []value.Value, upvalues []value.Value) (value.Value, int, bool)

// Global JIT executor function (set by the VM at startup).
var globalJitExecutor JitExecFunc

// SetJitExecutor sets the global JIT executor function.
// Called by the VM during initialization.
func SetJitExecutor(fn JitExecFunc) {
	globalJitExecutor = fn
}

// TryExecute attempts to execute a function via baseline JIT.
// Returns (result, fallbackPC, true) if executed, or (_, _, false) if fallback needed.
func (b *BaselineCompiler) TryExecute(fn *bytecode.Function, this value.Value, args []value.Value, upvalues []value.Value) (value.Value, int, bool) {
	if !b.enabled {
		return value.Undefined(), 0, false
	}

	entry := b.IncrementCallCount(fn)
	if entry == nil {
		return value.Undefined(), 0, false
	}

	if globalJitExecutor != nil {
		return globalJitExecutor(entry, fn, this, args, upvalues)
	}

	// Fallback: execute directly using the closure chain
	locals := make([]value.Value, fn.LocalCount)
	for j := 0; j < len(args) && j < fn.ParamCount; j++ {
		if j < len(locals) {
			locals[j] = args[j]
		}
	}

	// Set up upvalues
	for i, info := range fn.UpvalueInfos {
		if info.Index < len(upvalues) {
			if fn.ParamCount+i < len(locals) {
				locals[fn.ParamCount+i] = upvalues[info.Index]
			}
		}
	}

	stackSize := fn.StackDepth
	if stackSize < 16 {
		stackSize = 16
	}
	stack := make([]value.Value, stackSize)

	ctx := &ExecContext{
		Stack:    stack,
		SP:       0,
		Locals:   locals,
		This:     this,
		Args:     args,
		Upvalues: upvalues,
		PC:       0,
		Result:   value.Undefined(),
	}

	result, fallback := entry.Execute(ctx)
	if fallback {
		return result, ctx.PC, false
	}
	return result, 0, true
}
