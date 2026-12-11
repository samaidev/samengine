// Package vm ties together the lexer, parser, compiler, interpreter, JIT, and runtime
// into a complete JavaScript execution pipeline.
package vm

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/interpreter"
	"github.com/samaidev/samengine/pkg/jit"
	"github.com/samaidev/samengine/pkg/parser"
	"github.com/samaidev/samengine/pkg/runtime"
	"github.com/samaidev/samengine/pkg/value"
)

// VM is the top-level JavaScript virtual machine.
type VM struct {
	realm       *runtime.Realm
	interpreter *interpreter.Interpreter
	jitCompiler *jit.Compiler
	baselineJIT *jit.BaselineCompiler
	jitEnabled  bool
}

// New creates a new VM with a fresh realm and interpreter.
func New() *VM {
	realm := runtime.NewRealm()
	interp := interpreter.New()
	baselineJIT := jit.NewBaselineCompiler()

	// Set up globals from the realm
	for key, val := range realm.Global.Properties {
		interp.SetGlobal(key, val)
	}
	// Set up prototypes
	interp.SetArrayProto(realm.ArrayProto)
	interp.SetBaselineJIT(baselineJIT)
	// Set up callback function for calling bytecode functions from native code
	// Promise reactions must not run inside .then(): the spec queues them and
	// runs them after the current synchronous execution. The interpreter owns
	// that queue (it is drained right after Run), so hand the runtime a sink
	// that pushes a plain Go closure onto it.
	realm.MicrotaskSink = func(fn func()) {
		interp.PushMicrotaskFn(fn)
	}

	realm.CallFunc = func(fn value.Value, this value.Value, args ...value.Value) value.Value {
		// Save/restore sp because CallValue->execute() modifies the interpreter stack
		savedSP, savedFrameIdx := interp.SaveState()
		result := interp.CallValue(fn, this, args...)
		interp.RestoreState(savedSP, savedFrameIdx)
		return result
	}

	vm := &VM{
		realm:       realm,
		interpreter: interp,
		baselineJIT: baselineJIT,
		jitEnabled:  true,
	}

	// eval lives here rather than in the runtime package: it needs the parser
	// and compiler, and those depend on value/runtime, so installing it from vm
	// avoids an import cycle.
	//
	// Direct eval (a bare `eval(...)` call) would need access to the caller's
	// scope; this implements the indirect form, which evaluates in global scope
	// and is what (0,eval)(src), window.eval(src) and bundler shims rely on.
	evalFn := value.NewFunction("eval", func(this value.Value, args []value.Value) value.Value {
		if len(args) == 0 {
			return value.Undefined()
		}
		// eval returns its argument unchanged when it is not a string.
		if !args[0].IsString() {
			return args[0]
		}
		src := args[0].String()
		if src == "" {
			return value.Undefined()
		}
		p := parser.New(src)
		program, err := p.ParseProgram()
		if err != nil {
			return value.Undefined()
		}
		fn, err := compiler.Compile(program)
		if err != nil {
			return value.Undefined()
		}
		// eval re-enters the interpreter, so the caller's stack and frame
		// position have to be preserved across the nested execution.
		savedSP, savedFrameIdx := interp.SaveState()
		result, err := interp.Run(fn)
		interp.RestoreState(savedSP, savedFrameIdx)
		if err != nil {
			return value.Undefined()
		}
		return result
	})
	evalFn.Properties["name"] = value.String("eval")
	realm.Global.Properties["eval"] = value.FunctionVal(evalFn)
	realm.Global.Properties["globalThis"] = value.ObjectVal(realm.Global)
	interp.SetGlobal("eval", value.FunctionVal(evalFn))

	return vm
}

// SetBaselineJIT installs or removes the baseline JIT tier. Passing nil turns
// the tier off and makes every call go through the interpreter, which is the
// control setting for comparing the two paths.
func (vm *VM) SetBaselineJIT(b *jit.BaselineCompiler) {
	if b == nil {
		vm.baselineJIT = nil
		vm.interpreter.SetBaselineJIT(nil)
		vm.jitEnabled = false
		return
	}
	vm.baselineJIT = b
	vm.interpreter.SetBaselineJIT(b)
	vm.jitEnabled = true
}

// NewWithJIT creates a VM with JIT compilation enabled.
func NewWithJIT(backend jit.Backend) *VM {
	vm := New()
	vm.jitCompiler = jit.NewCompiler(backend)
	vm.jitEnabled = true
	return vm
}

// Run parses, compiles, and executes JavaScript source code.
// Returns the result value and any error.
func (vm *VM) Run(src string) (value.Value, error) {
	// 1. Parse
	p := parser.New(src)
	program, err := p.ParseProgram()
	if err != nil {
		return value.Undefined(), fmt.Errorf("parse error: %w", err)
	}

	// 2. Compile
	fn, err := compiler.Compile(program)
	if err != nil {
		return value.Undefined(), fmt.Errorf("compile error: %w", err)
	}

	// 3. Execute
	// A thrown JS error is already a complete description of itself
	// ("TypeError: ..."); wrapping it in Go diagnostic text would leak the
	// wrapper into anything that stringifies the error, e.g. a test harness
	// comparing exception text against another engine.
	result, err := vm.interpreter.Run(fn)
	if err != nil {
		return value.Undefined(), err
	}

	// 4. Drain microtask queue (Promise callbacks)
	vm.interpreter.DrainMicrotasks()

	return result, nil
}

// RunBytecode executes a pre-compiled bytecode function.
func (vm *VM) RunBytecode(fn *bytecode.Function) (value.Value, error) {
	return vm.interpreter.Run(fn)
}

// SetGlobal sets a global variable.
func (vm *VM) SetGlobal(name string, v value.Value) {
	vm.interpreter.SetGlobal(name, v)
}

// GetGlobal retrieves a global variable.
func (vm *VM) GetGlobal(name string) value.Value {
	return vm.interpreter.GetGlobal(name)
}

// Realm returns the JavaScript realm.
func (vm *VM) Realm() *runtime.Realm {
	return vm.realm
}

// BaselineJIT returns the baseline JIT compiler.
func (vm *VM) BaselineJIT() *jit.BaselineCompiler {
	return vm.baselineJIT
}

// SetModuleSystem sets the ESM module system on the interpreter.
func (vm *VM) SetModuleSystem(ms interface{}) {
	vm.interpreter.SetModuleSystem(ms)
}

// IsJITEnabled reports whether JIT compilation is active.
func (vm *VM) IsJITEnabled() bool {
	return vm.jitEnabled
}

// JITStats returns JIT compilation statistics if JIT is enabled.
func (vm *VM) JITStats() *jit.Stats {
	if vm.jitCompiler == nil {
		return nil
	}
	s := vm.jitCompiler.Stats()
	return &s
}
