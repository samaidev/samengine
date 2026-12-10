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

	// The compiler never fills in StackDepth, so derive a safe bound by
	// walking the bytecode: track the net stack effect of every instruction
	// along the sequential order and keep the running maximum, then add
	// headroom for the block that the maximum occurred in.
	stackSize := fn.StackDepth
	if need := estimateStackDepth(fn); need > stackSize {
		stackSize = need
	}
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

// estimateStackDepth returns an upper bound on the evaluation stack a
// function needs. It replays the instructions linearly, accumulating each
// instruction's push/pop delta and remembering the peak. Backward jumps are
// ignored (they land on a lower stack level in well-formed code), which makes
// the result an overestimate rather than a risk of underflow.
func estimateStackDepth(fn *bytecode.Function) int {
	depth, max := 0, 0
	bump := func(d int) {
		depth += d
		if depth > max {
			max = depth
		}
		if depth < 0 {
			depth = 0
		}
	}
	for _, ins := range fn.Instructions {
		switch ins.Op {
		// pure pushes
		case bytecode.OP_PUSH_STRING, bytecode.OP_PUSH_FLOAT, bytecode.OP_PUSH_INT,
			bytecode.OP_PUSH_TRUE, bytecode.OP_PUSH_FALSE, bytecode.OP_PUSH_NULL,
			bytecode.OP_PUSH_UNDEFINED, bytecode.OP_LOAD_LOCAL, bytecode.OP_LOAD_GLOBAL:
			bump(1)
		// consume one, produce one
		case bytecode.OP_INC, bytecode.OP_DEC, bytecode.OP_NEG, bytecode.OP_TYPEOF,
			bytecode.OP_STORE_LOCAL:
			bump(0)
		case bytecode.OP_POP:
			bump(-1)
		case bytecode.OP_DUP:
			bump(1)
		// consume two, produce one
		case bytecode.OP_ADD, bytecode.OP_SUB, bytecode.OP_MUL, bytecode.OP_DIV,
			bytecode.OP_MOD, bytecode.OP_LT, bytecode.OP_GT, bytecode.OP_LTE,
			bytecode.OP_GTE, bytecode.OP_EQ, bytecode.OP_NEQ, bytecode.OP_SEQ,
			bytecode.OP_SNEQ, bytecode.OP_JUMP_IF_FALSE, bytecode.OP_JUMP_IF_TRUE:
			bump(-1)
		case bytecode.OP_RETURN:
			bump(-1)
		case bytecode.OP_NEW_ARRAY, bytecode.OP_NEW_OBJECT:
			bump(1)
		default:
			// Unknown instruction: assume it may push a few values so the
			// bound stays generous.
			bump(4)
		}
	}
	return max + 8
}
