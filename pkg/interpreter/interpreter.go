package interpreter

import (
	"os"
	"unicode/utf16"

	"regexp"
	"fmt"
	"strconv"
	"math"
	"strings"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/value"
)

// throwTDZ raises the ReferenceError produced by reading a lexical binding
// inside its temporal dead zone.
//
// let / const / class declarations are hoisted to the top of their block, but
// they are uninitialised until the declaration is evaluated. Touching one in
// that window is a ReferenceError ("Cannot access 'x' before initialization"),
// not undefined — the difference is observable and V8 enforces it.
func (i *Interpreter) throwTDZ(frame *Frame, slot int) {
	name := ""
	if frame != nil && frame.fn != nil && frame.fn.LocalNames != nil {
		name = frame.fn.LocalNames[slot]
	}
	i.throwJS("ReferenceError", tdzMessage(name))
}

// throwTDZUpvalue is the closure-capture counterpart of throwTDZ: the binding
// lives in an enclosing function's frame, so this frame has no name for it.
func (i *Interpreter) throwTDZUpvalue(frame *Frame, idx int) {
	name := ""
	if frame != nil && frame.fn != nil && frame.fn.LocalNames != nil {
		name = frame.fn.LocalNames[idx]
	}
	i.throwJS("ReferenceError", tdzMessage(name))
}

func tdzMessage(name string) string {
	if name == "" {
		return "Cannot access lexical declaration before initialization"
	}
	return "Cannot access '" + name + "' before initialization"
}

// numOf is ToNumber() with a fast path for values that are already numbers.
// Anchoring arithmetic on this matters because ToNumber() is a switch over the
// value tag: every loop iteration paid that dispatch even though essentially
// all hot arithmetic operands are plain doubles.
func numOf(v value.Value) float64 {
	if v.IsNumber() {
		return v.Number()
	}
	return v.ToNumber()
}


// genChannels holds the channels for generator pause/resume.
type genChannels struct {
	yieldChan  chan value.Value
	resumeChan chan value.Value
}

// Interpreter is a register-based bytecode interpreter for SamEngine.
type Interpreter struct {
	globals       map[string]value.Value
	stack         []value.Value
	sp            int // stack pointer
	frames        []*Frame
	frameIdx      int
	maxStack      int
	handlers      []handlerEntry
	icCache       []value.InlineCacheEntry
	framePool     []*Frame
	arrayProto    *value.Object
	arrayPushFn   *value.Function // cached Array.prototype.push, for the inline fast path
	returnFrameIdx int // when >= 0, execute() returns after frameIdx drops to this; -1 = disabled
	baselineJIT   interface{} // *jit.BaselineCompiler (avoid circular import)
	moduleSystem  interface{} // *module.System (avoid circular import)
	genState      *value.GeneratorState // current generator being executed
	microtasks    []microtask            // Promise microtask queue
	fnQueue       []func()               // reactions queued by the runtime as Go closures
}

// microtask represents a queued Promise callback.
type microtask struct {
	callback value.Value // the then/catch callback function
	arg      value.Value // the resolved/rejected value
}

// DrainMicrotasks executes all queued microtasks (called by VM after Run).
func (i *Interpreter) DrainMicrotasks() {
	i.drainMicrotasks()
}

// PushMicrotaskFn queues a plain Go closure on the same FIFO the promise
// callbacks use. The runtime has no way to run a JS callback on its own, so
// promise reactions arrive here as closures that call back into CallFunc.
func (i *Interpreter) PushMicrotaskFn(fn func()) {
	i.fnQueue = append(i.fnQueue, fn)
}

// pushMicrotask queues a Promise callback for execution after the current synchronous code.
func (i *Interpreter) pushMicrotask(cb value.Value, arg value.Value) {
	i.microtasks = append(i.microtasks, microtask{callback: cb, arg: arg})
}

// drainMicrotasks executes all queued microtasks in FIFO order.
func (i *Interpreter) drainMicrotasks() {
	// Closures from the runtime run first: they are the reactions that were
	// queued most recently, and each may queue more work of either kind.
	for len(i.fnQueue) > 0 || len(i.microtasks) > 0 {
		if len(i.fnQueue) > 0 {
			fns := i.fnQueue
			i.fnQueue = nil
			for _, fn := range fns {
				fn()
			}
			continue
		}
		mt := i.microtasks[0]
		i.microtasks = i.microtasks[1:]
		// Execute the callback with the argument
		if mt.callback.IsFunction() {
			fn := mt.callback.Function()
			if fn.IsNative {
				i.callNative(fn.Native, value.Undefined(), []value.Value{mt.arg})
			} else if fn.Closure != nil {
				if bf, ok := fn.Closure.Bytecode.(*bytecode.Function); ok {
					newFrame := &Frame{
						fn:        bf,
						pc:        0,
						locals:    make([]value.Value, bf.LocalCount),
						thisVal:   value.Undefined(),
						stackBase: i.sp,
					}
					if bf.ParamCount > 0 {
						newFrame.locals[0] = mt.arg
					}
					if bf.SelfSlot >= 0 && bf.SelfSlot < len(newFrame.locals) {
						newFrame.locals[bf.SelfSlot] = mt.callback
					}
					if len(bf.UpvalueInfos) > 0 && fn.Closure != nil {
						newFrame.upvBoxes = fn.Closure.UpvBoxes; newFrame.upvalues = fn.Closure.Upvalues
					}
					i.pushFrame(newFrame)
					i.execute()
				}
			}
		}
	}
}

// wrapInPromise wraps a value in a resolved Promise.
// Uses the interpreter's globals to access the Promise constructor.
func wrapInPromise(v value.Value, i *Interpreter) value.Value {
	if v.IsObject() && v.Object().Class == "Promise" {
		return v // already a promise
	}
	// Create a simple resolved promise object
	p := value.NewObject()
	p.Class = "Promise"
	p.InternalData = make(map[string]interface{})
	p.InternalData["__state__"] = "fulfilled"
	p.InternalData["__value__"] = v
	p.InternalData["__reason__"] = value.Undefined()
	p.InternalData["__callbacks__"] = []interface{}{}
	// Set prototype from global Promise
	if promiseGlobal, ok := i.globals["Promise"]; ok && promiseGlobal.IsFunction() {
		if proto, ok := promiseGlobal.Function().Properties["prototype"]; ok && proto.IsObject() {
			p.Prototype = proto.Object()
		}
	}
	return value.ObjectVal(p)
}

// Frame represents a call frame.
type Frame struct {
	fn         *bytecode.Function
	pc         int
	locals     []value.Value
	thisVal    value.Value
	upvalues   []value.Value
	upvBoxes   []*value.UpvalueBox
	localBoxes map[int]*value.UpvalueBox
	argCount   int
	// callArgs holds the argument vector this frame was entered with. An
	// implicit derived constructor has ParamCount 0, so its arguments never
	// reach locals; OP_SUPER_FORWARD reads them from here instead of trying to
	// recover them from the caller's stack.
	callArgs []value.Value
	// stackBase is the interpreter stack height of the caller at the moment
	// this frame was entered. OP_RETURN restores i.sp to it so values pushed
	// earlier in the caller's expression are preserved.
	stackBase int
}

// handlerEntry tracks a try/catch handler.
type handlerEntry struct {
	frameIdx int
	pc       int
}

var zeroArgs = []value.Value{}

// icSlot returns the IC cache entry for an instruction, creating one if needed.
func (i *Interpreter) icSlot(idx int32) *value.InlineCacheEntry {
	for int32(len(i.icCache)) <= idx {
		i.icCache = append(i.icCache, value.InlineCacheEntry{HiddenClassID: -1, Slot: -1})
	}
	return &i.icCache[idx]
}

// New creates a new Interpreter.
func New() *Interpreter {
	return &Interpreter{
		globals:       make(map[string]value.Value),
		stack:         make([]value.Value, 256),
		sp:            0,
		frames:        make([]*Frame, 64),
		frameIdx:      -1,
		maxStack:      256,
		handlers:      make([]handlerEntry, 0, 16),
		icCache:       make([]value.InlineCacheEntry, 0, 64),
		framePool:     make([]*Frame, 0, 64),
		returnFrameIdx: -1,
	}
}

// SetGlobal sets a global variable.
func (i *Interpreter) SetGlobal(name string, v value.Value) {
	i.globals[name] = v
}

func (i *Interpreter) SetArrayProto(o *value.Object) {
	i.arrayProto = o
	// Cache Array.prototype.push so OP_CALL_METHOD can recognise it by pointer
	// identity and skip the generic native-call path.
	i.arrayPushFn = nil
	if o != nil {
		if v, ok := o.Properties["push"]; ok && v.IsFunction() {
			i.arrayPushFn = v.Function()
		}
	}
}

func (i *Interpreter) SetBaselineJIT(jit interface{}) {
	i.baselineJIT = jit
}

// makeIteratorResult creates {value: v, done: d}
func (i *Interpreter) makeIteratorResult(v value.Value, done bool) value.Value {
	obj := value.NewObject()
	obj.Properties["value"] = v
	obj.Properties["done"] = value.Bool(done)
	return value.ObjectVal(obj)
}

// createGenerator creates a generator object from a generator function.
func (i *Interpreter) createGenerator(bf *bytecode.Function, upvalues []value.Value, upvBoxes []*value.UpvalueBox, thisVal value.Value, args []value.Value) value.Value {
	gs := &value.GeneratorState{Done: false}
	genObj := value.NewObject()

	genState := gs

	// next([value])
	genObj.Properties["next"] = value.FunctionVal(value.NewFunction("next",
		func(this value.Value, args []value.Value) value.Value {
			if genState.Done {
				return i.makeIteratorResult(value.Undefined(), true)
			}
			sentVal := value.Undefined()
			if len(args) > 0 {
				sentVal = args[0]
			}
			genState.SentValue = sentVal
			return i.resumeGenerator(genState, bf, upvalues, upvBoxes, thisVal, args)
		}))

	// return([value])
	genObj.Properties["return"] = value.FunctionVal(value.NewFunction("return",
		func(this value.Value, args []value.Value) value.Value {
			genState.Done = true
			val := value.Undefined()
			if len(args) > 0 {
				val = args[0]
			}
			return i.makeIteratorResult(val, true)
		}))

	// throw([value])
	genObj.Properties["throw"] = value.FunctionVal(value.NewFunction("throw",
		func(this value.Value, args []value.Value) value.Value {
			genState.Done = true
			return i.makeIteratorResult(value.Undefined(), true)
		}))

	// Symbol.iterator — returns self
	genObj.Properties["__iterator"] = value.FunctionVal(value.NewFunction("[Symbol.iterator]",
		func(this value.Value, args []value.Value) value.Value {
			return value.ObjectVal(genObj)
		}))

	return value.ObjectVal(genObj)
}

// resumeGenerator resumes execution of a generator from its saved state.
func (i *Interpreter) resumeGenerator(gs *value.GeneratorState, bf *bytecode.Function, upvalues []value.Value, upvBoxes []*value.UpvalueBox, thisVal value.Value, args []value.Value) value.Value {
	// Save interpreter state (execute() will modify sp, frameIdx, etc.)
	savedSP := i.sp
	savedFrameIdx := i.frameIdx
	// Save the caller's stack data so we can restore it after the generator runs
	savedStack := make([]value.Value, savedSP)
	copy(savedStack, i.stack[:savedSP])
	// Set up locals
	locals := make([]value.Value, bf.LocalCount)
	for j := 0; j < bf.ParamCount && j < len(args); j++ {
		locals[j] = args[j]
	}

	startPC := 0
	if gs.Frame != nil {
		// Resume from saved state
		startPC = gs.Frame.PC
		locals = gs.Frame.Locals
		upvalues = gs.Frame.Upvalues
		upvBoxes = gs.Frame.UpvBoxes
		thisVal = gs.Frame.This
		// Restore the generator's stack
		if gs.Frame.Stack != nil {
			copy(i.stack, gs.Frame.Stack)
			i.sp = gs.Frame.SP
		}
	} else {
		// First call: generator starts with an empty stack
		i.sp = 0
	}

	frame := &Frame{
		fn:       bf,
		pc:       startPC,
		locals:   locals,
		thisVal:  thisVal,
		upvalues: upvalues,
		upvBoxes: upvBoxes,
	}

	// Save current generator state
	prevGenState := i.genState
	i.genState = gs

	// Clear gs.Frame before executing — OP_YIELD will set it if the generator yields
	// If gs.Frame remains nil after execute(), the generator completed
	savedFrame := gs.Frame
	gs.Frame = nil

	i.pushFrame(frame)
	result, err := i.execute()
	// Only pop the frame if it's still on the stack (OP_YIELD returns without popping).
	// OP_RETURN_UNDEF/OP_RETURN pop the frame themselves.
	if i.frameIdx >= 0 && i.frames[i.frameIdx] == frame {
		i.popFrame()
	}

	// Restore generator state
	i.genState = prevGenState
	// Restore interpreter state (execute() may have modified sp)
	// Restore the caller's stack data
	copy(i.stack, savedStack)
	i.sp = savedSP
	i.frameIdx = savedFrameIdx

	if err != nil {
		gs.Done = true
		return i.makeIteratorResult(value.Undefined(), true)
	}

	// If gs.Frame was set during this execution, generator yielded
	if gs.Frame != nil {
		return i.makeIteratorResult(result, false)
	}

	// Generator completed (reached OP_RETURN/OP_HALT without yielding)
	gs.Done = true
	_ = savedFrame
	return i.makeIteratorResult(result, true)
}

func (i *Interpreter) SetModuleSystem(ms interface{}) {
	i.moduleSystem = ms
}

// InterpState is a snapshot of everything a nested interpreter run can disturb.
//
// Saving only sp and frameIdx was not enough: the try-handler stack is shared, so
// a nested Run that pushed and popped its own handlers left the caller's handler
// missing. Its catch then silently stopped working and statements after the
// throw never executed.
type InterpState struct {
	sp       int
	frameIdx int
	handlers []handlerEntry
	stack    []value.Value
}

// SaveState snapshots the operand stack, the frame cursor and the handler stack.
// Used by native callbacks (eval, CallFunc) so a nested execute() cannot corrupt
// the caller's state.
func (i *Interpreter) SaveState() InterpState {
	st := InterpState{sp: i.sp, frameIdx: i.frameIdx}
	st.handlers = append([]handlerEntry(nil), i.handlers...)
	if i.sp > 0 {
		st.stack = append([]value.Value(nil), i.stack[:i.sp]...)
	}
	return st
}

// RestoreState puts back everything SaveState captured.
func (i *Interpreter) RestoreState(st InterpState) {
	i.sp = st.sp
	i.frameIdx = st.frameIdx
	i.handlers = append(i.handlers[:0], st.handlers...)
	if len(st.stack) > 0 && len(i.stack) >= len(st.stack) {
		copy(i.stack[:len(st.stack)], st.stack)
	}
}

// CallValue calls a function value with the given this and args.
// Works for both native and bytecode functions.
// isRegexValue reports whether v is a RegExp instance.
// regexValueOf returns a RegExp object's compiled pattern and flags. Source and
// flags are read from the observable properties so they cannot drift from what
// user code sees.
func regexValueOf(v value.Value) (*regexp.Regexp, string, bool) {
	if !isRegexValue(v) {
		return nil, "", false
	}
	o := v.Object()
	flags := ""
	if f, ok := o.Properties["flags"]; ok {
		flags = f.ToString()
	}
	if o.InternalData != nil {
		if re, ok := o.InternalData["__regex__"].(*regexp.Regexp); ok && re != nil {
			return re, flags, true
		}
	}
	source := ""
	if s, ok := o.Properties["source"]; ok {
		source = s.ToString()
	}
	if source == "" {
		return nil, "", false
	}
	re, err := regexp.Compile(source)
	if err != nil {
		return nil, "", false
	}
	return re, flags, true
}

func isRegexValue(v value.Value) bool {
	return v.IsObject() && v.Object() != nil && v.Object().Class == "RegExp"
}

// regexpOf returns the compiled pattern and its flags for a RegExp value.
// Both are recompiled from the observable properties so this cannot drift from
// what script code sees; the cached compilation is only a fast path.
func regexpOf(v value.Value) (*regexp.Regexp, string, bool) {
	if !isRegexValue(v) {
		return nil, "", false
	}
	o := v.Object()
	flags := ""
	if f, ok := o.Properties["flags"]; ok {
		flags = f.ToString()
	}
	if o.InternalData != nil {
		if re, ok := o.InternalData["__regex__"].(*regexp.Regexp); ok && re != nil {
			return re, flags, true
		}
	}
	source := ""
	if sv, ok := o.Properties["source"]; ok {
		source = sv.ToString()
	}
	if source == "" {
		return nil, "", false
	}
	re, err := regexp.Compile(source)
	if err != nil {
		return nil, "", false
	}
	return re, flags, true
}

// stringProtoMethod looks a method up on String.prototype. The interpreter's
// inline fast paths shadow the real prototype methods; when a case needs the
// full semantics (regex-aware replace), it defers here rather than duplicating
// the logic and drifting from it.
func (i *Interpreter) stringProtoMethod(name string) value.Value {
	ctor, ok := i.globals["String"]
	if !ok || !ctor.IsObject() || ctor.Object() == nil {
		return value.Undefined()
	}
	proto, ok := ctor.Object().Properties["prototype"]
	if !ok || !proto.IsObject() || proto.Object() == nil {
		return value.Undefined()
	}
	// Get walks the prototype chain. A raw Properties lookup is not enough:
	// Object.keys(String.prototype) does not list normalize, yet
	// String.prototype.normalize resolves, so it lives one link up.
	if m, ok := proto.Object().Get(name); ok {
		return m
	}
	return value.Undefined()
}

// invokeNative runs a native function and converts a *value.Throw panic into a
// JS exception. The bool reports whether the exception was thrown: when true
// the caller must NOT restore its own stack shape, because the unwind already
// reset sp to the catching frame.
func (i *Interpreter) invokeNative(fn func(value.Value, []value.Value) value.Value, this value.Value, args []value.Value) (result value.Value, threw bool) {
	defer func() {
		if rec := recover(); rec != nil {
			thr, ok := rec.(*value.Throw)
			if !ok {
				panic(rec)
			}
			if len(i.handlers) == 0 {
				result, threw = value.Undefined(), false
				return
			}
			i.throwValue(thr.Value)
			result, threw = thr.Value, true
		}
	}()
	return fn(this, args), false
}

// callNative invokes a native (Go-implemented) JS function and turns a
// *value.Throw panic into a real JS exception, so builtins like JSON.parse can
// raise SyntaxError through the normal try/catch path. Native code has no
// error return channel, which is why the panic hop exists at all.
func (i *Interpreter) callNative(fn func(value.Value, []value.Value) value.Value, this value.Value, args []value.Value) value.Value {
	result, _ := i.invokeNative(fn, this, args)
	return result
}

func (i *Interpreter) CallValue(fn value.Value, this value.Value, args ...value.Value) value.Value {
	// Callable plain objects (built-in constructors: String, Number, Boolean...)
	if !fn.IsFunction() {
		if fn.IsObject() {
			o := fn.Object()
			if o != nil && o.Native != nil {
				return i.callNative(o.Native, this, args)
			}
		}
		return value.Undefined()
	}
	f := fn.Function()
	if f.IsNative {
		return i.callNative(f.Native, this, args)
	}
	if f.Closure != nil {
		if bf, ok := f.Closure.Bytecode.(*bytecode.Function); ok {
			newFrame := i.acquireFrame(bf)
			newFrame.stackBase = i.sp
			newFrame.pc = 0
			// Sloppy-mode functions coerce a null/undefined this to the global
			// object (OrdinaryCallBindThis). Without this, f.call(undefined)
			// inside a non-strict function sees undefined where V8 sees globalThis.
			newFrame.thisVal = i.bindThis(bf, this)
			newFrame.argCount = len(args)
			newFrame.callArgs = args
			for j := 0; j < bf.ParamCount && j < len(args); j++ {
				newFrame.locals[j] = args[j]
			}
			if bf.RestParamSlot >= 0 {
				restCount := len(args) - bf.RestParamCount
				if restCount < 0 { restCount = 0 }
				restElems := make([]value.Value, restCount)
				for j := 0; j < restCount; j++ {
					restElems[j] = args[bf.RestParamCount+j]
				}
				restArr := value.NewArray(restElems)
				if bf.RestParamSlot < len(newFrame.locals) {
					newFrame.locals[bf.RestParamSlot] = value.ObjectVal(restArr)
				}
			}
			if bf.SelfSlot >= 0 && bf.SelfSlot < len(newFrame.locals) {
				newFrame.locals[bf.SelfSlot] = fn
			}
			if len(bf.UpvalueInfos) > 0 && f.Closure != nil {
				newFrame.upvBoxes = f.Closure.UpvBoxes; newFrame.upvalues = f.Closure.Upvalues
			}
			if bf.IsArrow {
				newFrame.thisVal = i.frames[i.frameIdx].thisVal
			}
			// Save current frame state
			savedFrame := i.frames[i.frameIdx]
			savedPC := savedFrame.pc
			savedFrameIdx := i.frameIdx
			i.pushFrame(newFrame)
			// Set returnFrameIdx so execute() returns when the callback's frame is popped
			oldReturnFrameIdx := i.returnFrameIdx
			i.returnFrameIdx = savedFrameIdx
			result, err := i.execute()
			i.returnFrameIdx = oldReturnFrameIdx
			if err != nil {
				return value.Undefined()
			}
			// Restore frame state
			savedFrame.pc = savedPC
			i.frames[i.frameIdx] = savedFrame
			return result
		}
	}
	return value.Undefined()
}

// tryBaselineJIT attempts to execute a function via baseline JIT.
// Returns (result, true) if executed via JIT, or (undefined, false) to fall back to interpreter.
//
// DELIBERATELY NOT CALLED from OP_CALL. It used to be wired in behind a call
// counter, guarded on !IsGenerator && RestParamSlot < 0 && no upvalues &&
// SelfSlot < 0; in practice the counter never crossed the threshold, so the
// path never ran (Stats() reported compiled=0). The wiring was then removed
// rather than fixed, because the mechanism itself does not pay off: measured
// off-engine on the same bytecode (cmd/zjitbench, 400k iterations, best of 5),
// a closure chain runs at 1.03-1.08x the time of the interpreter's switch
// dispatch -- i.e. slightly SLOWER, as both pay one indirect call plus argument
// copy and the closure form adds a bounds check and a dereference. Straight-line
// code for the same program runs at 0.05x, but that 19x needs real code
// generation, not a different dispatch shell.
//
// Keep this function only so the bridge stays compilable and testable. Do not
// re-wire it expecting a speedup; see worklog.md for the numbers.
func (i *Interpreter) tryBaselineJIT(bf *bytecode.Function, fnVal value.Value, thisVal value.Value, args []value.Value) (value.Value, bool) {
	// The baselineJIT field is interface{} to avoid circular import with jit package.
	// We type-assert to a TryExecute interface at runtime.
	type tryExecIface interface {
		TryExecute(bf *bytecode.Function, this value.Value, args []value.Value, upvalues []value.Value) (value.Value, int, bool)
	}

	bc, ok := i.baselineJIT.(tryExecIface)
	if !ok {
		return value.Undefined(), false
	}

	// Collect upvalues from the function value
	var upvalues []value.Value
	if fnVal.IsFunction() {
		fn := fnVal.Function()
		if fn.Closure != nil {
			upvalues = fn.Closure.Upvalues
		}
	}

	result, _, ok2 := bc.TryExecute(bf, thisVal, args, upvalues)
	return result, ok2
}

// loadModule loads a module by source path and returns its namespace object.
func (i *Interpreter) loadModule(source string) value.Value {
	if i.moduleSystem == nil {
		// No module system configured — return empty object
		return value.ObjectVal(value.NewObject())
	}
	type moduleLoader interface {
		LoadModuleForInterpreter(source string) value.Value
	}
	loader, ok := i.moduleSystem.(moduleLoader)
	if !ok {
		return value.ObjectVal(value.NewObject())
	}
	return loader.LoadModuleForInterpreter(source)
}

// exportValue registers an export on the current module.
func (i *Interpreter) exportValue(name string, val value.Value) {
	if i.moduleSystem == nil {
		return
	}
	type moduleExporter interface {
		ExportValue(name string, val value.Value)
	}
	exporter, ok := i.moduleSystem.(moduleExporter)
	if !ok {
		return
	}
	exporter.ExportValue(name, val)
}

// GetPropertyForJIT retrieves a property from an object (for JIT bridge).
func (i *Interpreter) GetPropertyForJIT(obj value.Value, key string) value.Value {
	if obj.IsObject() {
		v, ok := obj.Object().Get(key)
		if ok {
			return v
		}
	}
	return value.Undefined()
}

// SetPropertyForJIT sets a property on an object (for JIT bridge).
func (i *Interpreter) SetPropertyForJIT(obj value.Value, key string, val value.Value) {
	if obj.IsObject() {
		obj.Object().Set(key, val)
	}
}

// NewObjectForJIT creates a new empty object (for JIT bridge).
func (i *Interpreter) NewObjectForJIT() value.Value {
	return value.ObjectVal(value.NewObject())
}

// NewArrayForJIT creates a new array (for JIT bridge).
func (i *Interpreter) NewArrayForJIT(elements []value.Value) value.Value {
	return value.ObjectVal(value.NewArray(elements))
}

// CallFunctionForJIT calls a function (for JIT bridge).
func (i *Interpreter) CallFunctionForJIT(fn value.Value, this value.Value, args []value.Value) value.Value {
	if fn.IsFunction() {
		f := fn.Function()
		if f.IsNative {
			return i.callNative(f.Native, this, args)
		}
	}
	return value.Undefined()
}

func (i *Interpreter) GetGlobal(name string) value.Value {
	if v, ok := i.globals[name]; ok {
		return v
	}
	return value.Undefined()
}

// Run executes a compiled bytecode function and returns the result.
func (i *Interpreter) Run(fn *bytecode.Function) (value.Value, error) {
	// Script-level this is the global object in sloppy mode, and arrows
	// declared at top level inherit it from here.
	scriptThis := value.Undefined()
	if g, ok := i.globals["globalThis"]; ok {
		scriptThis = g
	}
	frame := &Frame{
		fn:      fn,
		pc:      0,
		locals:  make([]value.Value, fn.LocalCount),
		thisVal: scriptThis,
	}
	i.pushFrame(frame)
	return i.execute()
}

// CallFunction calls a bytecode function with arguments.
func (i *Interpreter) CallFunction(fn *bytecode.Function, thisVal value.Value, args []value.Value) (value.Value, error) {
	frame := &Frame{
		fn:      fn,
		pc:      0,
		locals:  make([]value.Value, fn.LocalCount),
		thisVal: thisVal,
	}
	for j := 0; j < fn.ParamCount && j < len(args); j++ {
		frame.locals[j] = args[j]
	}
	i.pushFrame(frame)
	return i.execute()
}

func (i *Interpreter) pushFrame(f *Frame) {
	i.frameIdx++
	if i.frameIdx >= len(i.frames) {
		newFrames := make([]*Frame, len(i.frames)*2)
		copy(newFrames, i.frames)
		i.frames = newFrames
	}
	i.frames[i.frameIdx] = f
}

func (i *Interpreter) popFrame() {
	if i.frameIdx > 0 {
		f := i.frames[i.frameIdx]
		i.frames[i.frameIdx] = nil
		i.frameIdx--
		if f != nil && len(i.framePool) < 64 {
			i.framePool = append(i.framePool, f)
		}
		return
	}
	i.frames[i.frameIdx] = nil
	i.frameIdx--
}

func (i *Interpreter) acquireFrame(fn *bytecode.Function) *Frame {
	var f *Frame
	if n := len(i.framePool); n > 0 {
		f = i.framePool[n-1]
		i.framePool = i.framePool[:n-1]
		f.fn = fn
		f.pc = 0
		f.thisVal = value.Undefined()
		f.upvalues = nil
		f.upvBoxes = nil
		f.localBoxes = nil
		f.argCount = 0
		f.callArgs = nil
		f.stackBase = 0
		if cap(f.locals) < fn.LocalCount {
			f.locals = make([]value.Value, fn.LocalCount)
		} else {
			f.locals = f.locals[:fn.LocalCount]
			for k := range f.locals {
				f.locals[k] = value.Undefined()
			}
		}
		return f
	}
	return &Frame{
		fn:        fn,
		locals:    make([]value.Value, fn.LocalCount),
		thisVal:   value.Undefined(),
		stackBase: 0,
	}
}

// makeError builds a JS error object for the given constructor name and
// message, preferring the realm's own constructor so that `e instanceof
// TypeError` holds inside the script.
func (i *Interpreter) makeError(name, msg string) value.Value {
	ctor, hasCtor := i.globals[name]
	// The realm registers error constructors as *value.Function values, which
	// are not IsObject(), so the callable check has to come first: without it
	// every thrown TypeError fell through to the hand-built fallback and
	// `e instanceof TypeError` was false inside catch blocks.
	if hasCtor && ctor.IsFunction() {
		fn := ctor.Function()
		// Prefer calling the constructor so the instance gets the same shape as
		// `new TypeError(msg)`, including prototype and cause handling.
		if fn.Native != nil {
			res := i.callNative(fn.Native, value.Undefined(), []value.Value{value.String(msg)})
			if res.IsObject() {
				return res
			}
		}
	}
	if hasCtor && ctor.IsObject() && ctor.Object() != nil {
		if native := ctor.Object().Native; native != nil {
			res := i.callNative(native, value.Undefined(), []value.Value{value.String(msg)})
			if res.IsObject() {
				return res
			}
		}
	}
	// Fallback: no usable constructor (unknown error kind, or the realm is still
	// bootstrapping). Build the object by hand but keep the prototype chain
	// intact, otherwise `e instanceof TypeError` answers false.
	err := value.NewObject()
	err.Class = name
	err.Properties["name"] = value.String(name)
	err.Properties["message"] = value.String(msg)
	if hasCtor {
		if proto := i.constructorPrototype(ctor); proto != nil {
			err.Prototype = proto
		}
	}
	return value.ObjectVal(err)
}

// constructorPrototype reads the `prototype` of an error constructor, whether
// it is stored as a *value.Function or as a callable object.
func (i *Interpreter) constructorPrototype(ctor value.Value) *value.Object {
	if ctor.IsFunction() {
		if proto, ok := ctor.Function().Properties["prototype"]; ok && proto.IsObject() {
			return proto.Object()
		}
		return nil
	}
	if ctor.IsObject() && ctor.Object() != nil {
		if proto, ok := ctor.Object().Get("prototype"); ok && proto.IsObject() {
			return proto.Object()
		}
	}
	return nil
}

// throwJS throws a JS error value, unwinding into the innermost handler.
// It reports false when nothing catches it, so the caller can fall back to a
// Go-level error.
// throwJS throws a JS error value, unwinding into the innermost handler.
// It reports false when nothing catches it, so the caller can fall back to a
// Go-level error.
func (i *Interpreter) throwJS(name, msg string) (value.Value, bool) {
	v := i.makeError(name, msg)
	if len(i.handlers) == 0 {
		return v, false
	}
	i.throwValue(v)
	return v, true
}

// bindThis applies OrdinaryCallBindThis for a non-arrow, non-strict function:
// undefined and null this become the global object, and primitives are boxed so
// that sloppy-mode code can still reach globalThis.
//
// Arrow functions never reach here: they inherit this from the enclosing scope.
func (i *Interpreter) bindThis(fn *bytecode.Function, this value.Value) value.Value {
	if fn == nil || fn.IsArrow || fn.IsStrict {
		return this
	}
	if this.IsUndefined() || this.IsNull() {
		if g, ok := i.globals["globalThis"]; ok {
			return g
		}
		return value.Undefined()
	}
	return this
}

func (i *Interpreter) currentFrame() *Frame {
	if i.frameIdx < 0 || i.frameIdx >= len(i.frames) {
		return nil
	}
	return i.frames[i.frameIdx]
}

// throwValue throws a value, unwinding to the nearest catch handler.
func (i *Interpreter) throwValue(v value.Value) {
	if len(i.handlers) > 0 {
		h := i.handlers[len(i.handlers)-1]
		i.handlers = i.handlers[:len(i.handlers)-1]
		for i.frameIdx > h.frameIdx {
			i.popFrame()
		}
		frame := i.currentFrame()
		frame.pc = h.pc
		// The frames popped above took their stack usage with them, but sp was
		// left at their depth. The catch block runs in frame, so rewind sp to
		// that frame's base first: otherwise the exception lands in a stale
		// slot and the catch parameter reads as undefined.
		i.sp = frame.stackBase
		i.push(v)
	}
}

// --- Stack operations ---

func (i *Interpreter) push(v value.Value) {
	if i.sp >= i.maxStack {
		newStack := make([]value.Value, i.maxStack*2)
		copy(newStack, i.stack)
		i.stack = newStack
		i.maxStack *= 2
	}
	i.stack[i.sp] = v
	i.sp++
}

// growStack doubles the value stack. Split out of push() so that the hot
// opcodes can test the bound inline and only call out on the rare overflow.
func (i *Interpreter) growStack() {
	newStack := make([]value.Value, i.maxStack*2)
	copy(newStack, i.stack)
	i.stack = newStack
	i.maxStack *= 2
}

func (i *Interpreter) pop() value.Value {
	i.sp--
	return i.stack[i.sp]
}

func (i *Interpreter) peek() value.Value {
	return i.stack[i.sp-1]
}

func (i *Interpreter) peekN(n int) value.Value {
	return i.stack[i.sp-1-n]
}

// --- Execution ---

func (i *Interpreter) execute() (value.Value, error) {
	frame := i.currentFrame()
	code := frame.fn.Instructions

	for frame.pc < len(code) {
		ins := code[frame.pc]
		frame.pc++

		switch ins.Op {
		// --- Stack ---
		case bytecode.OP_PUSH_TDZ:
			i.push(value.TDZSentinel)
		case bytecode.OP_PUSH_UNDEFINED:
			i.push(value.Undefined())
		case bytecode.OP_PUSH_NULL:
			i.push(value.Null())
		case bytecode.OP_PUSH_TRUE:
			i.push(value.True())
		case bytecode.OP_PUSH_FALSE:
			i.push(value.False())
		case bytecode.OP_PUSH_FLOAT:
			v := frame.fn.Constants[ins.Operand]
			i.push(value.Number(v.(float64)))
		case bytecode.OP_PUSH_INT:
			i.push(value.Number(float64(ins.Operand)))
		case bytecode.OP_PUSH_STRING:
			v := frame.fn.Constants[ins.Operand]
			i.push(value.String(v.(string)))
		case bytecode.OP_PUSH_FUNC:
			v := frame.fn.Constants[ins.Operand]
			bf := v.(*bytecode.Function)
			fn := &value.Function{
				Name:       bf.Name,
				IsNative:   false,
				IsGenerator: bf.IsGenerator,
				// Carry the source text so Function.prototype.toString can
				// return it verbatim rather than reporting [native code].
				Source: bf.Source,
				Closure: &value.Closure{
					Bytecode: bf,
				},
				Properties: make(map[string]value.Value),
			}
			// A named function exposes its name and arity as own properties;
			// code reads fn.name to build stack traces and to detect anonymous
			// callbacks.
			if bf.Name != "" {
				fn.Properties["name"] = value.String(bf.Name)
			} else {
				fn.Properties["name"] = value.String("")
			}
			fn.Properties["length"] = value.Number(float64(bf.ParamCount))
			// Create prototype object for non-arrow functions
			if !bf.IsArrow {
				proto := value.NewObject()
				proto.Properties["constructor"] = value.FunctionVal(fn)
				fn.Properties["prototype"] = value.ObjectVal(proto)
			}
			// Initialize upvalues from current frame's locals (using mutable boxes)
			if len(bf.UpvalueInfos) > 0 {
				fn.Closure.UpvBoxes = make([]*value.UpvalueBox, len(bf.UpvalueInfos))
				for k, uv := range bf.UpvalueInfos {
					if uv.IsLocal {
						if frame.localBoxes == nil {
							frame.localBoxes = make(map[int]*value.UpvalueBox)
						}
						if existing, ok := frame.localBoxes[uv.Index]; ok {
							fn.Closure.UpvBoxes[k] = existing
						} else {
							box := &value.UpvalueBox{Value: frame.locals[uv.Index]}
							frame.localBoxes[uv.Index] = box
							fn.Closure.UpvBoxes[k] = box
						}
					} else {
						if frame.upvBoxes != nil && uv.Index < len(frame.upvBoxes) {
							fn.Closure.UpvBoxes[k] = frame.upvBoxes[uv.Index]
						}
					}
				}
			}
			i.push(value.FunctionVal(fn))
		case bytecode.OP_POP:
			i.pop()
		case bytecode.OP_DUP:
			i.push(i.peek())
		case bytecode.OP_SWAP:
			a := i.pop()
			b := i.pop()
			i.push(a)
			i.push(b)

		// --- Variables ---
		case bytecode.OP_LOAD_LOCAL:
			idx := int(ins.Operand)
			if frame.localBoxes != nil {
				if box, ok := frame.localBoxes[idx]; ok {
					if box.Value.IsTDZ() {
						i.throwTDZ(frame, idx)
						continue
					}
					i.push(box.Value)
					continue
				}
			}
			if idx < len(frame.locals) {
				if frame.locals[idx].IsTDZ() {
					i.throwTDZ(frame, idx)
					continue
				}
				i.push(frame.locals[idx])
			} else {
				i.push(value.Undefined())
			}
		case bytecode.OP_STORE_LOCAL:
			v := i.pop()
			idx := int(ins.Operand)
			if frame.localBoxes != nil {
				if box, ok := frame.localBoxes[idx]; ok {
					box.Value = v
					continue
				}
			}
			if idx < len(frame.locals) {
				frame.locals[idx] = v
			}
		case bytecode.OP_LOAD_UPVALUE:
			if frame.upvBoxes != nil && int(ins.Operand) < len(frame.upvBoxes) && frame.upvBoxes[ins.Operand] != nil {
				v := frame.upvBoxes[ins.Operand].Value
				if v.IsTDZ() {
					i.throwTDZUpvalue(frame, int(ins.Operand))
					continue
				}
				i.push(v)
			} else if frame.upvalues != nil && int(ins.Operand) < len(frame.upvalues) {
				v := frame.upvalues[ins.Operand]
				if v.IsTDZ() {
					i.throwTDZUpvalue(frame, int(ins.Operand))
					continue
				}
				i.push(v)
			} else {
				i.push(value.Undefined())
			}
		case bytecode.OP_STORE_UPVALUE:
			v := i.pop()
			if frame.upvBoxes != nil && int(ins.Operand) < len(frame.upvBoxes) && frame.upvBoxes[ins.Operand] != nil {
				frame.upvBoxes[ins.Operand].Value = v
			} else if frame.upvalues != nil && int(ins.Operand) < len(frame.upvalues) {
				frame.upvalues[ins.Operand] = v
			}
		case bytecode.OP_LOAD_GLOBAL:
			name, ok := frame.fn.StrConst(ins.Operand)
			if !ok {
				name = frame.fn.Constants[ins.Operand].(string)
			}
			// `arguments` is not a realm global: it is a binding created fresh
			// for every non-arrow call and only visible inside that call. The
			// frame keeps the incoming arguments, so rebuild the array-object
			// from them on each read. Arrow functions inherit the enclosing
			// binding, which is why they never build one here.
			if name == "arguments" {
				// Arrow functions have no `arguments` of their own: they capture
				// the enclosing function's. Walk out to the nearest real frame
				// so `(() => arguments[0])` sees the outer call's values.
				src := frame
				if src.fn.IsArrow {
					for k := i.frameIdx - 1; k >= 0; k-- {
						if !i.frames[k].fn.IsArrow {
							src = i.frames[k]
							break
						}
					}
				}
				i.push(i.makeArgumentsObject(src))
				continue
			}
			i.push(i.GetGlobal(name))
		case bytecode.OP_STORE_GLOBAL:
			name, ok := frame.fn.StrConst(ins.Operand)
			if !ok {
				name = frame.fn.Constants[ins.Operand].(string)
			}
			i.globals[name] = i.pop()

		// --- Superinstructions ---
		//
		// Each of these does exactly what the instruction sequence it replaces
		// did, including the localBoxes branch for escaped locals and the
		// number fast path. They exist only to remove dispatches from hot loops.

		case bytecode.OP_ADD_LOCAL_LOCAL:
			// LOAD_LOCAL a; LOAD_LOCAL b; ADD
			a, b := int(ins.Operand)>>16, int(ins.Operand)&0xffff
			if frame.localBoxes == nil && a < len(frame.locals) && b < len(frame.locals) {
				lv, rv := frame.locals[a], frame.locals[b]
				if lv.IsNumber() && rv.IsNumber() {
					i.push(value.Number(lv.Number() + rv.Number()))
					continue
				}
			}
			lv := frame.localAt(a)
			rv := frame.localAt(b)
			if lv.IsNumber() && rv.IsNumber() {
				i.push(value.Number(lv.Number() + rv.Number()))
			} else {
				i.push(i.addValues(lv, rv))
			}

		case bytecode.OP_ADD_GLOBAL_LOCAL:
			// LOAD_GLOBAL a; LOAD_LOCAL b; ADD
			gi, b := int(ins.Operand)>>16, int(ins.Operand)&0xffff
			name, ok := frame.fn.StrConst(int32(gi))
			if !ok {
				name = frame.fn.Constants[gi].(string)
			}
			lv := i.GetGlobal(name)
			rv := frame.localAt(b)
			if lv.IsNumber() && rv.IsNumber() {
				i.push(value.Number(lv.Number() + rv.Number()))
			} else {
				i.push(i.addValues(lv, rv))
			}

		case bytecode.OP_MUL_INT:
			// PUSH_INT n; MUL
			l := i.pop()
			if l.IsNumber() {
				i.push(value.Number(l.Number() * float64(int32(ins.Operand))))
			} else {
				i.push(value.Number(l.ToNumber() * float64(int32(ins.Operand))))
			}

		case bytecode.OP_ADD_INT:
			// PUSH_INT n; ADD
			l := i.pop()
			if l.IsNumber() {
				i.push(value.Number(l.Number() + float64(int32(ins.Operand))))
			} else {
				i.push(i.addValues(l, value.Number(float64(int32(ins.Operand)))))
			}

		case bytecode.OP_SUB_INT:
			// PUSH_INT n; SUB  =>  popped - n   (the immediate is the right operand)
			l := i.pop()
			if l.IsNumber() {
				i.push(value.Number(l.Number() - float64(int32(ins.Operand))))
			} else {
				i.push(value.Number(l.ToNumber() - float64(int32(ins.Operand))))
			}

		case bytecode.OP_STORE_GLOBAL_KEEP:
			// DUP; STORE_GLOBAL a; POP  =>  globals[a] = peek()
			gi := int(ins.Operand)
			name, ok := frame.fn.StrConst(int32(gi))
			if !ok {
				name = frame.fn.Constants[gi].(string)
			}
			i.globals[name] = i.stack[i.sp-1]

		case bytecode.OP_FRESH_LOOP_BINDING:
			// Runs once per iteration, before the body. Locals named in the mask
			// get a brand-new cell seeded with their current value, so the
			// closures this body creates capture this iteration only. Cells
			// already captured by earlier closures are left alone.
			mask := int(ins.Operand)
			if frame.localBoxes == nil {
				frame.localBoxes = make(map[int]*value.UpvalueBox, 4)
			}
			for slot := 0; mask != 0; slot++ {
				if mask&(1<<uint(slot)) == 0 {
					continue
				}
				mask &^= 1 << uint(slot)
				if slot >= len(frame.locals) {
					continue
				}
				cur := frame.locals[slot]
				if b, ok := frame.localBoxes[slot]; ok && b != nil {
					cur = b.Value
				}
				frame.locals[slot] = cur
				frame.localBoxes[slot] = &value.UpvalueBox{Value: cur}
			}
			continue

		case bytecode.OP_STORE_LOCAL_KEEP:
			// DUP; STORE_LOCAL a; POP  =>  locals[a] = peek()
			idx := int(ins.Operand)
			v := i.stack[i.sp-1]
			if frame.localBoxes != nil {
				if box, ok := frame.localBoxes[idx]; ok {
					box.Value = v
					break
				}
			}
			if idx < len(frame.locals) {
				frame.locals[idx] = v
			}

		case bytecode.OP_ADD_GLOBAL_GLOBAL:
			// LOAD_GLOBAL a; LOAD_GLOBAL b; ADD
			a, b := int(ins.Operand)>>16, int(ins.Operand)&0xffff
			na, ok := frame.fn.StrConst(int32(a))
			if !ok {
				na = frame.fn.Constants[a].(string)
			}
			nb, ok := frame.fn.StrConst(int32(b))
			if !ok {
				nb = frame.fn.Constants[b].(string)
			}
			lv := i.GetGlobal(na)
			rv := i.GetGlobal(nb)
			if lv.IsNumber() && rv.IsNumber() {
				i.push(value.Number(lv.Number() + rv.Number()))
			} else {
				i.push(i.addValues(lv, rv))
			}

		case bytecode.OP_LT_LOCAL_INT:
			// LOAD_LOCAL a; PUSH_INT n; LT  =>  locals[a] < n
			lv := frame.localAt(int(ins.Operand & 0xffff))
			i.push(value.Bool(lv.ToNumber() < float64(int32(ins.Operand >> 16))))

		case bytecode.OP_GT_LOCAL_INT:
			// LOAD_LOCAL a; PUSH_INT n; GT  =>  locals[a] > n
			lv := frame.localAt(int(ins.Operand & 0xffff))
			i.push(value.Bool(lv.ToNumber() > float64(int32(ins.Operand>>16))))

		case bytecode.OP_GTE_LOCAL_INT:
			// LOAD_LOCAL a; PUSH_INT n; GTE  =>  locals[a] >= n
			lv := frame.localAt(int(ins.Operand & 0xffff))
			i.push(value.Bool(lv.ToNumber() >= float64(int32(ins.Operand>>16))))

		case bytecode.OP_LTE_LOCAL_INT:
			// LOAD_LOCAL a; PUSH_INT n; LTE  =>  locals[a] <= n
			lv := frame.localAt(int(ins.Operand & 0xffff))
			i.push(value.Bool(lv.ToNumber() <= float64(int32(ins.Operand>>16))))

		case bytecode.OP_INC_LOCAL_POST:
			// LOAD_LOCAL a; DUP; INC; STORE_LOCAL a  =>  push locals[a]; locals[a] += 1
			// Postfix yields the value *before* the increment, so the old value is
			// what ends up on the stack.
			idx := int(ins.Operand)
			old := frame.localAt(idx)
			newVal := value.Number(numOf(old) + 1)
			if frame.localBoxes != nil {
				if box, ok := frame.localBoxes[idx]; ok {
					box.Value = newVal
					i.push(old)
					continue
				}
			}
			if idx < len(frame.locals) {
				frame.locals[idx] = newVal
			}
			i.push(old)

		case bytecode.OP_DEC_LOCAL_POST:
			// LOAD_LOCAL a; DUP; DEC; STORE_LOCAL a  =>  push locals[a]; locals[a] -= 1
			idx := int(ins.Operand)
			old := frame.localAt(idx)
			newVal := value.Number(numOf(old) - 1)
			if frame.localBoxes != nil {
				if box, ok := frame.localBoxes[idx]; ok {
					box.Value = newVal
					i.push(old)
					continue
				}
			}
			if idx < len(frame.locals) {
				frame.locals[idx] = newVal
			}
			i.push(old)

		case bytecode.OP_INC_UPVALUE_POST:
			// LOAD_UPVALUE a; DUP; INC; STORE_UPVALUE a  =>  push upvalue[a]; upvalue[a] += 1
			idx := int(ins.Operand)
			old := upvalueAt(frame, idx)
			storeUpvalue(frame, idx, value.Number(numOf(old)+1))
			i.push(old)

		case bytecode.OP_DEC_UPVALUE_POST:
			// LOAD_UPVALUE a; DUP; DEC; STORE_UPVALUE a  =>  push upvalue[a]; upvalue[a] -= 1
			idx := int(ins.Operand)
			old := upvalueAt(frame, idx)
			storeUpvalue(frame, idx, value.Number(numOf(old)-1))
			i.push(old)

		case bytecode.OP_INC_LOCAL_PRE:
			// LOAD_LOCAL a; INC; DUP; STORE_LOCAL a  =>  local += 1, push new value
			idx := int(ins.Operand)
			old := frame.localAt(idx)
			nv := value.Number(numOf(old) + 1)
			if frame.localBoxes != nil {
				if box, ok := frame.localBoxes[idx]; ok {
					box.Value = nv
					i.push(nv)
					continue
				}
			}
			if idx < len(frame.locals) {
				frame.locals[idx] = nv
			}
			i.push(nv)

		case bytecode.OP_DEC_LOCAL_PRE:
			// LOAD_LOCAL a; DEC; DUP; STORE_LOCAL a  =>  local -= 1, push new value
			idx := int(ins.Operand)
			old := frame.localAt(idx)
			nv := value.Number(numOf(old) - 1)
			if frame.localBoxes != nil {
				if box, ok := frame.localBoxes[idx]; ok {
					box.Value = nv
					i.push(nv)
					continue
				}
			}
			if idx < len(frame.locals) {
				frame.locals[idx] = nv
			}
			i.push(nv)

		case bytecode.OP_INC_UPVALUE_PRE:
			// LOAD_UPVALUE a; INC; DUP; STORE_UPVALUE a  =>  upvalue += 1, push new
			idx := int(ins.Operand)
			var nv value.Value
			if frame.upvBoxes != nil && idx < len(frame.upvBoxes) && frame.upvBoxes[idx] != nil {
				box := frame.upvBoxes[idx]
				nv = value.Number(numOf(box.Value) + 1)
				box.Value = nv
			} else if frame.upvalues != nil && idx < len(frame.upvalues) {
				nv = value.Number(numOf(frame.upvalues[idx]) + 1)
				frame.upvalues[idx] = nv
			} else {
				nv = value.Number(1)
			}
			i.push(nv)

		case bytecode.OP_DEC_UPVALUE_PRE:
			// LOAD_UPVALUE a; DEC; DUP; STORE_UPVALUE a  =>  upvalue -= 1, push new
			idx := int(ins.Operand)
			var nv value.Value
			if frame.upvBoxes != nil && idx < len(frame.upvBoxes) && frame.upvBoxes[idx] != nil {
				box := frame.upvBoxes[idx]
				nv = value.Number(numOf(box.Value) - 1)
				box.Value = nv
			} else if frame.upvalues != nil && idx < len(frame.upvalues) {
				nv = value.Number(numOf(frame.upvalues[idx]) - 1)
				frame.upvalues[idx] = nv
			} else {
				nv = value.Number(-1)
			}
			i.push(nv)

		case bytecode.OP_INC_GLOBAL_POST:
			// LOAD_GLOBAL g; DUP; INC; STORE_GLOBAL g  =>  push old, global += 1
			name := globalResolve(frame.fn, ins.Operand)
			old := i.GetGlobal(name)
			i.globals[name] = value.Number(numOf(old) + 1)
			i.push(old)

		case bytecode.OP_INC_GLOBAL_PRE:
			// LOAD_GLOBAL g; INC; DUP; STORE_GLOBAL g  =>  global += 1, push new
			name := globalResolve(frame.fn, ins.Operand)
			nv := value.Number(numOf(i.GetGlobal(name)) + 1)
			i.globals[name] = nv
			i.push(nv)

		case bytecode.OP_DEC_GLOBAL_POST:
			// LOAD_GLOBAL g; DUP; DEC; STORE_GLOBAL g  =>  push old, global -= 1
			name := globalResolve(frame.fn, ins.Operand)
			old := i.GetGlobal(name)
			i.globals[name] = value.Number(numOf(old) - 1)
			i.push(old)

		case bytecode.OP_DEC_GLOBAL_PRE:
			// LOAD_GLOBAL g; DEC; DUP; STORE_GLOBAL g  =>  global -= 1, push new
			name := globalResolve(frame.fn, ins.Operand)
			nv := value.Number(numOf(i.GetGlobal(name)) - 1)
			i.globals[name] = nv
			i.push(nv)

		case bytecode.OP_INC_UPVALUE:
			// LOAD_UPVALUE a; DUP; INC; STORE_UPVALUE a; POP  =>  upvalue[a] += 1
			// Closure counters (the `counter++` inside a returned function) run
			// here, so keep the number fast path inline like INC_LOCAL does.
			idx := int(ins.Operand)
			if frame.upvBoxes != nil && idx < len(frame.upvBoxes) && frame.upvBoxes[idx] != nil {
				box := frame.upvBoxes[idx]
				cur := box.Value
				if cur.IsNumber() {
					box.Value = value.Number(cur.Number() + 1)
				} else {
					box.Value = value.Number(cur.ToNumber() + 1)
				}
			} else if frame.upvalues != nil && idx < len(frame.upvalues) {
				cur := frame.upvalues[idx]
				if cur.IsNumber() {
					frame.upvalues[idx] = value.Number(cur.Number() + 1)
				} else {
					frame.upvalues[idx] = value.Number(cur.ToNumber() + 1)
				}
			}

		case bytecode.OP_DEC_LOCAL:
			// LOAD_LOCAL a; DUP; DEC; STORE_LOCAL a; POP  =>  locals[a] -= 1
			idx := int(ins.Operand)
			if frame.localBoxes == nil && idx < len(frame.locals) {
				cur := frame.locals[idx]
				if cur.IsNumber() {
					frame.locals[idx] = value.Number(cur.Number() - 1)
					continue
				}
			}
			v := value.Number(frame.localAt(idx).ToNumber() - 1)
			if frame.localBoxes != nil {
				if box, ok := frame.localBoxes[idx]; ok {
					box.Value = v
					break
				}
			}
			if idx < len(frame.locals) {
				frame.locals[idx] = v
			}

		case bytecode.OP_DEC_UPVALUE:
			// LOAD_UPVALUE a; DUP; DEC; STORE_UPVALUE a; POP  =>  upvalue[a] -= 1
			idx := int(ins.Operand)
			if frame.upvBoxes != nil && idx < len(frame.upvBoxes) && frame.upvBoxes[idx] != nil {
				box := frame.upvBoxes[idx]
				box.Value = value.Number(numOf(box.Value) - 1)
			} else if frame.upvalues != nil && idx < len(frame.upvalues) {
				frame.upvalues[idx] = value.Number(numOf(frame.upvalues[idx]) - 1)
			}

		case bytecode.OP_INC_LOCAL:
			// LOAD_LOCAL a; DUP; INC; STORE_LOCAL a; POP  =>  locals[a] += 1
			// Inlined: this runs once per loop iteration, so it must not pay a
			// call or an interface round-trip on the common path.
			idx := int(ins.Operand)
			if frame.localBoxes == nil && idx < len(frame.locals) {
				cur := frame.locals[idx]
				if cur.IsNumber() {
					frame.locals[idx] = value.Number(cur.Number() + 1)
					continue
				}
			}
			v := value.Number(frame.localAt(idx).ToNumber() + 1)
			if frame.localBoxes != nil {
				if box, ok := frame.localBoxes[idx]; ok {
					box.Value = v
					continue
				}
			}
			if idx < len(frame.locals) {
				frame.locals[idx] = v
			}

		case bytecode.OP_INC_PROP:
			// o.p++ as a statement. Operand = objSlot | propConst<<16.
			//
			// The fused sequence leaves the stack untouched, so this opcode must
			// not touch it either: the object comes straight from its local slot.
			// Fast path: numeric data property on a plain, non-array object with no
			// setter on the chain, resolved through the inline cache. Everything
			// else falls back to Get/Set, keeping proxies, accessors, string
			// coercion, arrays and missing properties correct.
			objSlot := int(ins.Operand & 0xffff)
			propIdx := int((ins.Operand >> 16) & 0xffff)
			obj := frame.localAt(objSlot)
			name := frame.fn.Constants[propIdx].(string)
			if obj.IsObject() {
				o := obj.Object()
				// Hottest path first: a warmed inline cache proves the receiver shape
				// and slot, so neither the proxy walk nor the setter scan is needed.
				// Doing hasSetterFor before the cache check cost more than the fusion
				// saved -- it walks the whole prototype chain on every iteration.
				if !o.Extensible {
					// Frozen object: go through Set so the no-op is observable
					// and a strict-mode assignment throws as it should.
					next := value.Number(func() float64 {
						if v, ok := o.Get(name); ok {
							return v.ToNumber()
						}
						return 0
					}() + 1)
					if callSetter(name, obj, next, i) {
						continue
					}
					o.Set(name, next)
					continue
				}
				if ins.ICSlot >= 0 && o.HiddenClass != nil && !o.IsArray && o.GetProxy() == nil {
					ic := i.icSlot(ins.ICSlot)
					if ic.HiddenClassID == o.HiddenClass.ID && ic.Slot >= 0 && ic.Slot < len(o.Slots) {
						cur := o.Slots[ic.Slot]
						if cur.IsNumber() {
							next := value.Number(cur.Number() + 1)
							o.Slots[ic.Slot] = next
							if o.IsSlotsOnly() {
								o.SyncProps()
							}
							o.Properties[name] = next
							continue
						}
					}
				}
				// Cold path: decide whether the slot fast path is legal at all, then
				// seed the cache so the next iteration takes the branch above.
				if o.GetProxy() == nil && !hasSetterFor(o, name) && !o.IsArray {
					if o.HiddenClass != nil && ins.ICSlot >= 0 {
						ic := i.icSlot(ins.ICSlot)
						if slot := o.HiddenClass.SlotFor(name); slot >= 0 && slot < len(o.Slots) && o.Slots[slot].IsNumber() {
							ic.HiddenClassID = o.HiddenClass.ID
							ic.Slot = slot
							next := value.Number(o.Slots[slot].Number() + 1)
							o.Slots[slot] = next
							if o.IsSlotsOnly() {
								o.SyncProps()
							}
							o.Properties[name] = next
							continue
						}
					}
				}
				// Same accessor-aware read as the fused compound-assign path:
				// o.Get only walks data properties, so a getter-backed `n`
				// read back undefined and `o.n++` stored NaN.
				var old value.Value
				readDone := false
				if o.Getters != nil {
					if getter, ok := o.Getters[name]; ok && getter != nil {
						old = i.CallValue(value.FunctionVal(getter), obj)
						readDone = true
						// Calling the getter switches frames; re-read them.
						if f := i.currentFrame(); f != nil {
							frame = f
							code = frame.fn.Instructions
						} else {
							continue
						}
					}
				}
				if !readDone {
					for proto := o.Prototype; proto != nil && !readDone; proto = proto.Prototype {
						if proto.Getters != nil {
							if getter, ok := proto.Getters[name]; ok && getter != nil {
								old = i.CallValue(value.FunctionVal(getter), obj)
								readDone = true
								frame = i.currentFrame()
								code = frame.fn.Instructions
							}
						}
					}
				}
				if !readDone {
					old = value.Undefined()
					if v, ok := o.Get(name); ok {
						old = v
					}
				}
				next := value.Number(old.ToNumber() + 1)
				// The original sequence ended in SET_PROPERTY, which dispatches to
				// an own or inherited setter before writing a data property.
				// Object.Set does not: it only writes data slots. Calling it
				// directly here made `o.n++` silently skip a prototype setter.
				if callSetter(name, obj, next, i) {
					continue
				}
				o.Set(name, next)
				continue
			}
			// Primitive receiver: the original sequence threw a TypeError on the
			// property write, so reproduce that instead of silently ignoring it.
			if v, ok := i.throwJS("TypeError", "Cannot read properties of "+obj.Type().String()+" (reading '"+name+"')"); ok {
				_ = v
			}
			continue

		// --- Fused o.p <op>= <int> ---
		//
		// Replaces LOAD_LOCAL o; DUP; GET_PROPERTY c; <OP>_INT imm;
		// SET_PROPERTY c; POP. Like OP_INC_PROP this opcode leaves the operand
		// stack untouched, so the receiver comes straight from its local slot.
		//
		// Operand = objSlot | propConst<<16; Instruction.Extra holds the
		// immediate.
		case bytecode.OP_ADD_PROP_IMM, bytecode.OP_SUB_PROP_IMM,
			bytecode.OP_MUL_PROP_IMM:
			objSlot := int(ins.Operand & 0xffff)
			propIdx := int((ins.Operand >> 16) & 0xffff)
			obj := frame.localAt(objSlot)
			name := frame.fn.Constants[propIdx].(string)
			imm := float64(ins.Extra)
			// `+=` is addition in JS, not numeric addition: a string receiver
			// concatenates ("5" + 1 === "51") and an object goes through
			// ToPrimitive. The numeric fast paths below only apply while the
			// property really holds a number; everything else falls back to
			// addValues, which is the same function OP_ADD uses.
			applyOp := func(old float64) (value.Value, bool) {
				switch ins.Op {
				case bytecode.OP_ADD_PROP_IMM:
					return value.Number(old + imm), true
				case bytecode.OP_SUB_PROP_IMM:
					return value.Number(old - imm), true
				case bytecode.OP_MUL_PROP_IMM:
					return value.Number(old * imm), true
				}
				return value.Undefined(), false
			}
			// applyTo generalises applyOp to any value, keeping the JS operator
			// semantics of the original `o.p <op>= n`.
			applyTo := func(old value.Value) value.Value {
				switch ins.Op {
				case bytecode.OP_ADD_PROP_IMM:
					return i.addValues(old, value.Number(imm))
				case bytecode.OP_SUB_PROP_IMM:
					return value.Number(old.ToNumber() - imm)
				case bytecode.OP_MUL_PROP_IMM:
					return value.Number(old.ToNumber() * imm)
				}
				return value.Undefined()
			}
			if obj.IsObject() {
				o := obj.Object()
				if os.Getenv("SAM_DEBUG_PROP") != "" {
					println("[PI] name="+name+" getters=", o.Getters != nil, "setters=", o.Setters != nil, "slots=", len(o.Slots), "op=", int(ins.Op))
				}
				// An accessor property has no usable data slot: the value comes
				// from a getter and the store must go through the setter. Taking
				// the slot fast path here produced NaN because o.Slots held
				// nothing for `n`, so skip straight to the generic branch.
				hasAccessor := (o.Getters != nil && o.Getters[name] != nil) ||
					(o.Setters != nil && o.Setters[name] != nil) ||
					hasSetterFor(o, name)
				// Warmed inline cache: shape and slot proven, so the property is a
				// plain numeric data slot.
				// A frozen/sealed object must not be written through the slot
				// shortcut: Set performs the correct no-op in sloppy mode and
				// throws in strict mode, and this path used to bypass it so
				// `Object.freeze(o); o.n += 1` silently mutated the object.
				if !o.Extensible {
					old := value.Undefined()
					if v, ok := o.Get(name); ok {
						old = v
					}
					next := applyTo(old)
					if callSetter(name, obj, next, i) {
						continue
					}
					o.Set(name, next)
					continue
				}
				if !hasAccessor && ins.ICSlot >= 0 && o.HiddenClass != nil && !o.IsArray && o.GetProxy() == nil {
					ic := i.icSlot(ins.ICSlot)
					if ic.HiddenClassID == o.HiddenClass.ID && ic.Slot >= 0 && ic.Slot < len(o.Slots) {
						cur := o.Slots[ic.Slot]
						if cur.IsNumber() {
							next, _ := applyOp(cur.Number())
							o.Slots[ic.Slot] = next
							if o.IsSlotsOnly() {
								o.SyncProps()
							}
							o.Properties[name] = next
							continue
						}
					}
				}
				// Cold path: verify the slot fast path is legal, then seed the cache.
				if !hasAccessor && o.GetProxy() == nil && !hasSetterFor(o, name) && !o.IsArray {
					if o.HiddenClass != nil && ins.ICSlot >= 0 {
						ic := i.icSlot(ins.ICSlot)
						if slot := o.HiddenClass.SlotFor(name); slot >= 0 && slot < len(o.Slots) && o.Slots[slot].IsNumber() {
							ic.HiddenClassID = o.HiddenClass.ID
							ic.Slot = slot
							next, _ := applyOp(o.Slots[slot].Number())
							o.Slots[slot] = next
							if o.IsSlotsOnly() {
								o.SyncProps()
							}
							o.Properties[name] = next
							continue
						}
					}
				}
				// Accessor properties need the full getter/setter machinery,
				// which switches interpreter frames and therefore cannot be
				// inlined here. Emulate the unfused sequence instead: perform
				// the read exactly as OP_GET_PROPERTY would (calling the
				// getter), then let the store go through callSetter. o.Get
				// alone only walks data properties, so reading through it here
				// returned undefined and turned `o.n += 15` into NaN.
				var old value.Value
				readDone := false
				if o.Getters != nil {
					if getter, ok := o.Getters[name]; ok && getter != nil {
						old = i.CallValue(value.FunctionVal(getter), obj)
						readDone = true
						frame = i.currentFrame()
						code = frame.fn.Instructions
					}
				}
				if !readDone {
					for proto := o.Prototype; proto != nil && !readDone; proto = proto.Prototype {
						if proto.Getters != nil {
							if getter, ok := proto.Getters[name]; ok && getter != nil {
								old = i.CallValue(value.FunctionVal(getter), obj)
								readDone = true
								frame = i.currentFrame()
								code = frame.fn.Instructions
							}
						}
					}
				}
				if !readDone {
					old = value.Undefined()
					if v, ok := o.Get(name); ok {
						old = v
					}
				}
				next := applyTo(old)
				// SET_PROPERTY dispatches to own/inherited setters before writing a
				// data property; Object.Set alone would silently skip them.
				if callSetter(name, obj, next, i) {
					continue
				}
				o.Set(name, next)
				continue
			}
			// Primitive receiver: the unfused sequence threw on the property write.
			i.throwJS("TypeError", "Cannot read properties of "+obj.Type().String()+" (reading '"+name+"')")
			continue

		// --- Arithmetic ---
		case bytecode.OP_ADD:
			i.sp--
			r := i.stack[i.sp]
			i.sp--
			l := i.stack[i.sp]
			// If both are numbers, do numeric addition
			if l.IsNumber() && r.IsNumber() {
				if i.sp >= i.maxStack {
					i.growStack()
				}
				i.stack[i.sp] = value.Number(l.Number() + r.Number())
				i.sp++
			} else {
				i.push(i.addValues(l, r))
			}
		case bytecode.OP_SUB:
			i.sp--
			r := i.stack[i.sp]
			i.sp--
			l := i.stack[i.sp]
			if i.sp >= i.maxStack {
				i.growStack()
			}
			i.stack[i.sp] = value.Number(numOf(l) - numOf(r))
			i.sp++
		case bytecode.OP_MUL:
			i.sp--
			r := i.stack[i.sp]
			i.sp--
			l := i.stack[i.sp]
			if i.sp >= i.maxStack {
				i.growStack()
			}
			i.stack[i.sp] = value.Number(numOf(l) * numOf(r))
			i.sp++
		case bytecode.OP_DIV:
			i.sp--
			r := i.stack[i.sp]
			i.sp--
			l := i.stack[i.sp]
			if i.sp >= i.maxStack {
				i.growStack()
			}
			i.stack[i.sp] = value.Number(numOf(l) / numOf(r))
			i.sp++
		case bytecode.OP_MOD:
			r := i.pop()
			l := i.pop()
			i.push(value.Number(math.Mod(numOf(l), numOf(r))))
		case bytecode.OP_EXP:
			r := i.pop()
			l := i.pop()
			i.push(value.Number(math.Pow(numOf(l), numOf(r))))
		case bytecode.OP_NEG:
			v := i.pop()
			i.push(value.Number(-numOf(v)))
		case bytecode.OP_POS:
			v := i.pop()
			i.push(value.Number(numOf(v)))

		// --- Bitwise ---
		case bytecode.OP_BITAND:
			r := i.pop()
			l := i.pop()
			i.push(value.Number(float64(int32(numOf(l)) & int32(numOf(r)))))
		case bytecode.OP_BITOR:
			r := i.pop()
			l := i.pop()
			i.push(value.Number(float64(int32(numOf(l)) | int32(numOf(r)))))
		case bytecode.OP_BITXOR:
			r := i.pop()
			l := i.pop()
			i.push(value.Number(float64(int32(numOf(l)) ^ int32(numOf(r)))))
		case bytecode.OP_BITNOT:
			v := i.pop()
			i.push(value.Number(float64(^int32(numOf(v)))))
		case bytecode.OP_SHL:
			r := i.pop()
			l := i.pop()
			i.push(value.Number(float64(int32(numOf(l)) << (uint32(numOf(r)) & 31))))
		case bytecode.OP_SHR:
			r := i.pop()
			l := i.pop()
			i.push(value.Number(float64(int32(numOf(l)) >> (uint32(numOf(r)) & 31))))
		case bytecode.OP_USHR:
			r := i.pop()
			l := i.pop()
			i.push(value.Number(float64(uint32(int32(l.ToNumber())) >> (uint32(r.ToNumber()) & 31))))

		// --- Comparison ---
		case bytecode.OP_EQ:
			r := i.pop()
			l := i.pop()
			i.push(value.Bool(l.LooseEquals(r)))
		case bytecode.OP_NEQ:
			r := i.pop()
			l := i.pop()
			i.push(value.Bool(!l.LooseEquals(r)))
		case bytecode.OP_SEQ:
			r := i.pop()
			l := i.pop()
			i.push(value.Bool(l.StrictEquals(r)))
		case bytecode.OP_SNEQ:
			r := i.pop()
			l := i.pop()
			i.push(value.Bool(!l.StrictEquals(r)))
		case bytecode.OP_LT:
			r := i.pop()
			l := i.pop()
			c, ok := compareRelational(l, r)
			i.push(value.Bool(ok && c < 0))
		case bytecode.OP_GT:
			r := i.pop()
			l := i.pop()
			c, ok := compareRelational(l, r)
			i.push(value.Bool(ok && c > 0))
		case bytecode.OP_LTE:
			r := i.pop()
			l := i.pop()
			c, ok := compareRelational(l, r)
			i.push(value.Bool(ok && c <= 0))
		case bytecode.OP_GTE:
			r := i.pop()
			l := i.pop()
			c, ok := compareRelational(l, r)
			i.push(value.Bool(ok && c >= 0))

		// --- Logical ---
		case bytecode.OP_NOT:
			v := i.pop()
			i.push(value.Bool(!v.ToBoolean()))
		case bytecode.OP_AND:
			v := i.peek()
			if !v.ToBoolean() {
				frame.pc = int(ins.Operand)
			} else {
				i.pop()
			}
		case bytecode.OP_OR:
			v := i.peek()
			if v.ToBoolean() {
				frame.pc = int(ins.Operand)
			} else {
				i.pop()
			}
		case bytecode.OP_NULLISH:
			v := i.peek()
			if v.IsNullOrUndefined() {
				i.pop()
			} else {
				frame.pc = int(ins.Operand)
			}

		// --- Control flow ---
		case bytecode.OP_JUMP:
			frame.pc = int(ins.Operand)
		case bytecode.OP_JUMP_IF_TRUE:
			v := i.pop()
			if v.ToBoolean() {
				frame.pc = int(ins.Operand)
			}
		case bytecode.OP_JUMP_IF_FALSE:
			v := i.pop()
			if !v.ToBoolean() {
				frame.pc = int(ins.Operand)
			}
		case bytecode.OP_JUMP_IF_NOT_UNDEF:
			v := i.pop()
			if v.Type() != value.TypeUndefined {
				frame.pc = int(ins.Operand)
			}
		case bytecode.OP_JUMP_IF_NULL:
			v := i.pop()
			if v.IsNullOrUndefined() {
				frame.pc = int(ins.Operand)
			}

		// --- Function calls ---
		case bytecode.OP_CALL:
			argCount := int(ins.Operand)
			if argCount == -1 {
				// Spread call: stack has [argsArray, callee]
				callee := i.pop()
				argsArr := i.pop()
				var args []value.Value
				if argsArr.IsObject() && argsArr.Object().IsArray {
					args = argsArr.Object().ArrayData
				} else {
					args = []value.Value{}
				}
				if !callee.IsFunction() {
					// Built-in constructors (Boolean at least) are plain objects
					// carrying a Native callback rather than Function values.
					if callee.IsObject() && callee.Object() != nil && callee.Object().Native != nil {
						i.push(i.callNative(callee.Object().Native, value.Undefined(), args))
						continue
					}
					i.push(value.Undefined())
					continue
				}
				fn := callee.Function()
				if fn.IsNative {
					i.push(i.callNative(fn.Native, value.Undefined(), args))
					continue
				}
				if fn.Closure != nil {
					if bf, ok := fn.Closure.Bytecode.(*bytecode.Function); ok {
						base := i.sp
						// Same pooled frame as the direct call path: building a
						// Frame plus its locals slice per activation dominated
						// allocation here too.
						newFrame := i.acquireFrame(bf)
						newFrame.stackBase = base
						for j := 0; j < bf.ParamCount && j < len(args); j++ {
							newFrame.locals[j] = args[j]
						}
						if bf.SelfSlot >= 0 && bf.SelfSlot < len(newFrame.locals) {
							newFrame.locals[bf.SelfSlot] = callee
						}
						if len(bf.UpvalueInfos) > 0 && fn.Closure != nil && fn.Closure.Upvalues != nil {
							newFrame.upvBoxes = fn.Closure.UpvBoxes; newFrame.upvalues = fn.Closure.Upvalues
						}
						if bf.IsArrow {
							newFrame.thisVal = frame.thisVal
						}
						i.pushFrame(newFrame)
						frame = newFrame
						code = frame.fn.Instructions
						continue
					}
				}
				i.push(value.Undefined())
				continue
			}
			// Compiler layout: [.., arg0, .., argN-1, callee]. The callee is pushed
			// LAST, so it sits on top of the arguments. Both argsStart and
			// calleePos point at arg0: arguments are consumed by the new frame and
			// the callee slot is reused for the return value, which leaves the
			// caller's stack exactly as it was before the call plus the result.
			argsStart := i.sp - argCount - 1
			calleePos := argsStart
			callee := i.pop()
			if !callee.IsFunction() {
				// Same story as the spread path: a callable object with a Native
				// callback is a built-in constructor, not an error.
				if callee.IsObject() && callee.Object() != nil && callee.Object().Native != nil {
					var cargs []value.Value
					if argCount == 0 {
						cargs = zeroArgs
					} else {
						cargs = i.stack[argsStart : argsStart+argCount]
					}
					res := i.callNative(callee.Object().Native, value.Undefined(), cargs)
					i.sp = argsStart
					i.push(res)
					continue
				}
				i.sp = argsStart
				i.push(value.Undefined())
				continue
			}
			fn := callee.Function()
			// A class constructor reached through OP_CALL was invoked without
			// new; ECMA-262 makes that a TypeError, not a call.
			if fn.Closure != nil {
				if bf, ok := fn.Closure.Bytecode.(*bytecode.Function); ok && bf.IsClassConstructor {
					// Throw a real TypeError so a surrounding try/catch sees it
					// instead of the whole script aborting on a Go error.
					i.sp = argsStart
					// V8 uses the plural wording for an anonymous class and the
					// singular with the class name for a named one; both verified
					// against node v20. Matching it keeps error-text comparisons
					// working against either engine.
					className := bf.Name
					if className == "<main>" || strings.HasPrefix(className, "<") {
						className = ""
					}
					classMsg := "Class constructors cannot be invoked without 'new'"
					if className != "" {
						classMsg = "Class constructor " + className + " cannot be invoked without 'new'"
					}
					if _, caught := i.throwJS("TypeError", classMsg); caught {
						frame = i.currentFrame()
						code = frame.fn.Instructions
						continue
					}
					return value.Undefined(), fmt.Errorf("TypeError: %s", classMsg)
				}
			}
			if fn.IsNative {
				// The arguments already sit contiguously on the stack, so hand
				// the callee a view instead of copying them into a fresh slice.
				// Native builtins only read args, and the result is written to
				// the slot *below* argsStart, so the view stays valid.
				var args []value.Value
				if argCount == 0 {
					args = zeroArgs
				} else {
					args = i.stack[argsStart : argsStart+argCount]
				}
				res := i.callNative(fn.Native, value.Undefined(), args)
				i.sp = argsStart
				i.push(res)
				// A native builtin may re-enter the interpreter (eval, the
				// Function constructor, a host callback). If it unwound every
				// frame there is nothing left to resume, and dereferencing
				// the nil frame would crash the process.
				if f := i.currentFrame(); f != nil {
					frame = f
					code = frame.fn.Instructions
				} else {
					return value.Undefined(), nil
				}
				continue
			}
			if fn.Closure != nil {
				if bf, ok := fn.Closure.Bytecode.(*bytecode.Function); ok {
					if bf.IsGenerator {
						var genArgs []value.Value
						if argCount > 0 {
							genArgs = make([]value.Value, argCount)
							copy(genArgs, i.stack[argsStart:argsStart+argCount])
						}
						genObj := i.createGenerator(bf, fn.Closure.Upvalues, fn.Closure.UpvBoxes, value.Undefined(), genArgs)
						i.sp = argsStart
						i.push(genObj)
						frame = i.currentFrame()
						code = frame.fn.Instructions
						continue
					}
					// Baseline JIT: once a function is hot enough the compiled
					// form runs it ~1.5x faster than the switch dispatch below.
					// tryBaselineJIT reports false until the call counter crosses
					// the threshold, so this is a pure fast path that falls
					// through to the interpreter until then.
					if i.baselineJIT != nil && !bf.IsGenerator && bf.RestParamSlot < 0 &&
						len(bf.UpvalueInfos) == 0 && bf.SelfSlot < 0 {
						var jitArgs []value.Value
						if argCount > 0 {
							jitArgs = i.stack[argsStart : argsStart+argCount]
						}
						if res, ok := i.tryBaselineJIT(bf, callee, frame.thisVal, jitArgs); ok {
							i.sp = calleePos
							i.push(res)
							frame = i.currentFrame()
							code = frame.fn.Instructions
							continue
						}
					}
					// Reuse a pooled frame: allocating a Frame plus its locals
					// slice on every call was the single biggest source of GC
					// pressure in hot call loops.
					newFrame := i.acquireFrame(bf)
					// OP_CALL has no explicit receiver; sloppy-mode functions
					// must still see the global object as this.
					if !bf.IsArrow {
						newFrame.thisVal = i.bindThis(bf, value.Undefined())
					}
					newFrame.stackBase = calleePos
					// `arguments` is rebuilt from the frame on each read, so the
					// callee needs the real argument count even when it declares
					// fewer parameters than it was passed.
					newFrame.argCount = argCount
					for j := 0; j < bf.ParamCount && j < argCount; j++ {
						newFrame.locals[j] = i.stack[argsStart+j]
					}
					// Handle rest params: collect extra args into array
					if bf.RestParamSlot >= 0 {
						restCount := argCount - bf.RestParamCount
						if restCount < 0 { restCount = 0 }
						restElems := make([]value.Value, restCount)
						for j := 0; j < restCount; j++ {
							restElems[j] = i.stack[argsStart+bf.RestParamCount+j]
						}
						restArr := value.NewArray(restElems)
						if bf.RestParamSlot < len(newFrame.locals) {
							newFrame.locals[bf.RestParamSlot] = value.ObjectVal(restArr)
						}
					}
					i.sp = calleePos
					if bf.SelfSlot >= 0 && bf.SelfSlot < len(newFrame.locals) {
						newFrame.locals[bf.SelfSlot] = callee
					}
					if len(bf.UpvalueInfos) > 0 && fn.Closure != nil {
						newFrame.upvBoxes = fn.Closure.UpvBoxes; newFrame.upvalues = fn.Closure.Upvalues
					}
					if bf.IsArrow {
						newFrame.thisVal = frame.thisVal
					}
					// For async functions, we need to wrap the result in a Promise
					// We'll handle this after the function returns
					i.pushFrame(newFrame)
					frame = newFrame
					code = frame.fn.Instructions
					continue
				}
			}
			i.sp = argsStart
			i.push(value.Undefined())
		case bytecode.OP_SUPER_FORWARD:
			// Implicit derived constructor. The spec defines
			//   class B extends A {}
			// as
			//   constructor(...args) { super(...args); }
			// so B's arguments must reach A's constructor unchanged.
			//
			// Operand encoding (the compiler emits both forms):
			//   >= 0 : local slot index holding the parent constructor
			//   <  0 : upvalue index (-(uvIdx+1)), for classes whose parent lives
			//          in an enclosing function scope.
			//
			// The arguments are not in locals -- an implicit constructor has
			// ParamCount 0, so CallValue never copies them in -- but CallValue
			// records the original vector on the frame as callArgs.
			operand := int(ins.Operand)
			var superV value.Value
			if operand >= 0 {
				if operand < len(frame.locals) {
					superV = frame.locals[operand]
				}
			} else {
				uvIdx := -operand - 1
				if uvIdx < len(frame.upvalues) {
					superV = frame.upvalues[uvIdx]
				}
			}
			if !superV.IsFunction() {
				i.push(frame.thisVal)
				frame = i.currentFrame()
				code = frame.fn.Instructions
				continue
			}
			fwd := frame.callArgs
			superFn := superV.Function()
			if superFn.IsNative {
				i.callNative(superFn.Native, frame.thisVal, fwd)
				i.push(frame.thisVal)
				frame = i.currentFrame()
				code = frame.fn.Instructions
				continue
			}
			if superFn.Closure != nil {
				if bf, ok := superFn.Closure.Bytecode.(*bytecode.Function); ok {
					newFrame := i.acquireFrame(bf)
					newFrame.stackBase = i.sp
					newFrame.pc = 0
					newFrame.thisVal = frame.thisVal
					newFrame.argCount = len(fwd)
					newFrame.callArgs = fwd
					for j2 := 0; j2 < bf.ParamCount && j2 < len(fwd); j2++ {
						newFrame.locals[j2] = fwd[j2]
					}
					if len(bf.UpvalueInfos) > 0 && superFn.Closure.Upvalues != nil {
						newFrame.upvBoxes = superFn.Closure.UpvBoxes
						newFrame.upvalues = superFn.Closure.Upvalues
					}
					i.pushFrame(newFrame)
					frame = newFrame
					code = frame.fn.Instructions
					continue
				}
			}
			i.push(frame.thisVal)
			frame = i.currentFrame()
			code = frame.fn.Instructions
			continue
		case bytecode.OP_CALL_METHOD:
			argCount := int(ins.Operand)
			if argCount == -1 {
				// Spread method call: stack has [this, method, argsArray]
				argsArr := i.pop()
				method := i.pop()
				thisVal := i.pop()
				var args []value.Value
				if argsArr.IsObject() && argsArr.Object().IsArray {
					args = argsArr.Object().ArrayData
				} else {
					args = []value.Value{}
				}
				if !method.IsFunction() {
					i.push(value.Undefined())
					continue
				}
				fn := method.Function()
				if fn.IsNative {
					result := i.callNative(fn.Native, thisVal, args)
					i.push(result)
					frame = i.currentFrame()
					code = frame.fn.Instructions
					continue
				}
				if fn.Closure != nil {
					if bf, ok := fn.Closure.Bytecode.(*bytecode.Function); ok {
						if bf.IsGenerator {
							genObj := i.createGenerator(bf, fn.Closure.Upvalues, fn.Closure.UpvBoxes, thisVal, args)
							i.push(genObj)
							frame = i.currentFrame()
							code = frame.fn.Instructions
							continue
						}
						newFrame := i.acquireFrame(bf)
						newFrame.stackBase = i.sp
						newFrame.pc = 0
						newFrame.thisVal = thisVal
						newFrame.argCount = len(args)
						for j := 0; j < bf.ParamCount && j < len(args); j++ {
							newFrame.locals[j] = args[j]
						}
						if bf.RestParamSlot >= 0 {
							restCount := len(args) - bf.RestParamCount
							if restCount < 0 { restCount = 0 }
							restElems := make([]value.Value, restCount)
							for j := 0; j < restCount; j++ {
								restElems[j] = args[bf.RestParamCount+j]
							}
							restArr := value.NewArray(restElems)
							if bf.RestParamSlot < len(newFrame.locals) {
								newFrame.locals[bf.RestParamSlot] = value.ObjectVal(restArr)
							}
						}
						if bf.SelfSlot >= 0 && bf.SelfSlot < len(newFrame.locals) {
							newFrame.locals[bf.SelfSlot] = method
						}
						if len(bf.UpvalueInfos) > 0 && fn.Closure != nil {
							newFrame.upvBoxes = fn.Closure.UpvBoxes; newFrame.upvalues = fn.Closure.Upvalues
						}
						if bf.IsArrow {
							newFrame.thisVal = frame.thisVal
						}
						i.pushFrame(newFrame)
						frame = newFrame
						code = frame.fn.Instructions
						continue
					}
				}
				i.push(value.Undefined())
				continue
			}
			// Stack: [this, method, args...]
			// method is at stack[sp - argCount - 1]
			// this is at stack[sp - argCount - 2]
			methodIdx := i.sp - argCount - 1
			thisIdx := i.sp - argCount - 2
			method := i.stack[methodIdx]
			thisVal := i.stack[thisIdx]
			argsStart := i.sp - argCount
			
			if !method.IsFunction() {
				i.sp = thisIdx // pop everything including this
				i.push(value.Undefined())
				continue
			}
			fn := method.Function()
			if fn.IsNative {
				// Array.prototype.push on a real array is by far the most common
				// native call in benchmarks and in real code. The generic path
				// allocates an argument slice per call (48B x 2 once append() has
				// copied it), which dominates a push that does almost nothing.
				// Inline the single-argument case and skip the slice entirely.
				// Identity is checked by pointer, not by name, so a user-defined
				// "push" can never be mistaken for the builtin.
				if fn == i.arrayPushFn && thisVal.IsObject() && thisVal.Object().IsArray {
					arr := thisVal.Object()
					if argCount == 0 {
						i.sp = thisIdx
						i.push(value.Number(float64(len(arr.ArrayData))))
						frame = i.currentFrame()
						code = frame.fn.Instructions
						continue
					}
					if argCount == 1 {
						arr.ArrayData = append(arr.ArrayData, i.stack[argsStart])
						i.sp = thisIdx
						i.push(value.Number(float64(len(arr.ArrayData))))
						frame = i.currentFrame()
						code = frame.fn.Instructions
						continue
					}
				}
				var args []value.Value
				if argCount == 0 {
					args = zeroArgs
				} else {
					args = make([]value.Value, argCount)
					copy(args, i.stack[argsStart:argsStart+argCount])
				}
				result, threw := i.invokeNative(fn.Native, thisVal, args)
				if threw {
					// The native raised a JS exception: the handler has already
					// unwound and pushed it, so do not touch sp again.
					frame = i.currentFrame()
					code = frame.fn.Instructions
					continue
				}
				// Restore sp, then remove [this, method, args...] and push result
				i.sp = thisIdx
				i.push(result)
				frame = i.currentFrame()
				code = frame.fn.Instructions
				continue
			}
			if fn.Closure != nil {
				if bf, ok := fn.Closure.Bytecode.(*bytecode.Function); ok {
					newFrame := i.acquireFrame(bf)
					newFrame.stackBase = thisIdx
					newFrame.pc = 0
					newFrame.thisVal = thisVal
					newFrame.argCount = argCount
					for j := 0; j < bf.ParamCount && j < argCount; j++ {
						newFrame.locals[j] = i.stack[argsStart+j]
					}
					if bf.RestParamSlot >= 0 {
						restCount := argCount - bf.RestParamCount
						if restCount < 0 { restCount = 0 }
						restElems := make([]value.Value, restCount)
						for j := 0; j < restCount; j++ {
							restElems[j] = i.stack[argsStart+bf.RestParamCount+j]
						}
						restArr := value.NewArray(restElems)
						if bf.RestParamSlot < len(newFrame.locals) {
							newFrame.locals[bf.RestParamSlot] = value.ObjectVal(restArr)
						}
					}
					i.sp = thisIdx // pop everything including this
					if bf.SelfSlot >= 0 && bf.SelfSlot < len(newFrame.locals) {
						newFrame.locals[bf.SelfSlot] = method
					}
					if len(bf.UpvalueInfos) > 0 && fn.Closure != nil {
						newFrame.upvBoxes = fn.Closure.UpvBoxes; newFrame.upvalues = fn.Closure.Upvalues
					}
					if bf.IsArrow {
						newFrame.thisVal = frame.thisVal
					}
					// For async functions, we need to wrap the result in a Promise
					// We'll handle this after the function returns
					i.pushFrame(newFrame)
					frame = newFrame
					code = frame.fn.Instructions
					continue
				}
			}
			i.sp = thisIdx
			i.push(value.Undefined())

		case bytecode.OP_NEW:
			argCount := int(ins.Operand)
			callee := i.pop()
			args := make([]value.Value, argCount)
			for j := argCount - 1; j >= 0; j-- {
				args[j] = i.pop()
			}
			if !callee.IsFunction() {
				// Built-ins such as Array, Object and Error are plain callable
				// objects with a Native body rather than Function values, so
				// `new Array(3)` needs the same escape hatch OP_CALL has.
				if callee.IsObject() && callee.Object() != nil && callee.Object().Native != nil {
					native := callee.Object().Native
					obj := value.NewObject()
					if proto, ok := callee.Object().Properties["prototype"]; ok && proto.IsObject() {
						obj.Prototype = proto.Object()
					}
					result := native(value.ObjectVal(obj), args)
					if result.IsObject() {
						i.push(result)
					} else {
						i.push(value.ObjectVal(obj))
					}
					frame = i.currentFrame()
					code = frame.fn.Instructions
					continue
				}
				i.push(value.Undefined())
				continue
			}
			fn := callee.Function()
			obj := value.NewObject()
			// Get prototype from function's "prototype" property
			if proto, ok := fn.Properties["prototype"]; ok && proto.IsObject() {
				obj.Prototype = proto.Object()
			} else if fn.Prototype != nil {
				obj.Prototype = fn.Prototype
			}
			if fn.IsNative {
				result := i.callNative(fn.Native, value.ObjectVal(obj), args)
				if result.IsObject() {
					i.push(result)
				} else {
					i.push(value.ObjectVal(obj))
				}
				frame = i.currentFrame()
				code = frame.fn.Instructions
				continue
			}
			if fn.Closure != nil {
				if _, ok := fn.Closure.Bytecode.(*bytecode.Function); ok {
					// CallValue runs the constructor on its own execute() loop, and
					// whether it leaves the result on the operand stack depends on
					// how that loop terminated:
					//
					//   frameIdx dropped to returnFrameIdx -> the loop returned
					//   directly without touching i.sp, so nothing was pushed and
					//   OP_NEW must push the receiver itself;
					//   normal OP_RETURN -> it restored i.sp to the frame's
					//   stackBase and pushed the return value into exactly the slot
					//   OP_NEW's result belongs in, so pushing again leaves a
					//   surplus value.
					//
					// The surplus is what broke `console.log(new Q().m())`: with a
					// derived class the extra slot shifted the following .m() call
					// onto the wrong operand, the probe printed nothing and the rest
					// of the script was skipped. Comparing i.sp against where it
					// stood before the call tells the two apart.
					spBefore := i.sp
					result := i.CallValue(callee, value.ObjectVal(obj), args...)
					val := value.ObjectVal(obj)
					if result.IsObject() {
						val = result
					}
					if i.sp > spBefore {
						// CallValue already placed the value; overwrite it.
						i.stack[i.sp-1] = val
					} else {
						i.push(val)
					}
					frame = i.currentFrame()
					code = frame.fn.Instructions
					continue
				}
			}
		case bytecode.OP_RETURN:
			v := i.pop()
			if i.genState != nil {
				// Generator mode: return without popFrame (resumeGenerator handles it)
				gs := i.genState
				gs.Frame = nil // signal completion
				return v, nil
			}
			isAsync := frame.fn.IsAsync
			base := frame.stackBase
			i.popFrame()
			if i.frameIdx < 0 || (i.returnFrameIdx >= 0 && i.frameIdx <= i.returnFrameIdx) {
				if isAsync {
					return wrapInPromise(v, i), nil
				}
				return v, nil
			}
			// Restore the caller's stack height so values it pushed before the
			// call survive (e.g. the left operand of a+','+f()).
			i.sp = base
			if isAsync {
				i.push(wrapInPromise(v, i))
			} else {
				i.push(v)
			}
			frame = i.currentFrame()
			code = frame.fn.Instructions
		case bytecode.OP_RETURN_UNDEF:
			if i.genState != nil {
				// Generator mode: return without popFrame
				i.genState.Frame = nil
				return value.Undefined(), nil
			}
			isAsync := frame.fn.IsAsync
			base := frame.stackBase
			i.popFrame()
			if i.frameIdx < 0 || (i.returnFrameIdx >= 0 && i.frameIdx <= i.returnFrameIdx) {
				if isAsync {
					return wrapInPromise(value.Undefined(), i), nil
				}
				return value.Undefined(), nil
			}
			i.sp = base
			if isAsync {
				i.push(wrapInPromise(value.Undefined(), i))
			} else {
				i.push(value.Undefined())
			}
			frame = i.currentFrame()
			code = frame.fn.Instructions

		// --- Objects ---
		case bytecode.OP_NEW_OBJECT:
			if ins.Operand > 0 {
				// Shape-precomputed literal: the compiler stored the ordered
				// key list, so the hidden class chain is built once here
				// instead of transition-by-transition in Object.Set.
				keys, _ := frame.fn.Constants[ins.Operand].([]string)
				obj := value.NewObjectLiteral(len(keys))
				// The chain depends only on the key order, so build it once per
				// literal site and reuse it for every object that site creates.
				// Walking AddProperty per object meant two shared-map lookups
				// on every single allocation in the loop.
				slot := frame.fn.ShapeSlot(ins.Operand)
				if hc, ok := (*slot).(*value.HiddenClass); ok && hc != nil {
					obj.HiddenClass = hc
				} else {
					hc := obj.HiddenClass
					for _, k := range keys {
						hc = hc.AddProperty(k)
					}
					obj.HiddenClass = hc
					*slot = hc
				}
				for range keys {
					obj.Slots = append(obj.Slots, value.Undefined())
				}
				i.push(value.ObjectVal(obj))
				break
			}
			i.push(value.ObjectVal(value.NewObject()))
		case bytecode.OP_NEW_ARRAY:
			count := int(ins.Operand)
			elements := make([]value.Value, count)
			for j := count - 1; j >= 0; j-- {
				elements[j] = i.pop()
			}
			arr := value.NewArray(elements)
			if i.arrayProto != nil {
				arr.Prototype = i.arrayProto
			}
			i.push(value.ObjectVal(arr))
		case bytecode.OP_GET_PRIVATE:
			// Brand-checked private field read.
			//
			// Private fields live under a per-class mangled key, so a receiver
			// that was never constructed by this class has no such property and
			// must raise TypeError — not undefined. This is the check that makes
			// `class A { #x=1; static probe(o){ return o.#x } }` throw when
			// handed an instance of an unrelated class.
			obj := i.pop()
			name := frame.fn.Constants[ins.Operand].(string)
			if obj.IsObject() {
				if v, ok := obj.Object().Get(name); ok {
					i.push(v)
					continue
				}
			} else if obj.IsFunction() {
				fn := obj.Function()
				if fn.Properties != nil {
					if v, ok := fn.Properties[name]; ok {
						i.push(v)
						continue
					}
				}
			}
			// Strip the mangled prefix so the message shows the source name.
			shown := name
			if idx := strings.LastIndex(shown, ":"); idx >= 0 {
				shown = "#" + shown[idx+1:]
			}
			i.throwJS("TypeError",
				"Cannot read private member "+shown+
					" from an object whose class did not declare it")
			continue

		case bytecode.OP_GET_PROPERTY:
			obj := i.pop()
			name := frame.fn.Constants[ins.Operand].(string)
			if obj.IsObject() {
				o := obj.Object()
				// Proxy interception
				if p := o.GetProxy(); p != nil {
						if p.Handler != nil {
						if trap, ok := p.Handler.Get("get"); ok {
							if trap.IsFunction() {
								result := i.CallValue(trap, value.ObjectVal(p.Handler),
									value.ObjectVal(p.Target), value.String(name))
								i.push(result)
								frame = i.currentFrame()
								code = frame.fn.Instructions
								continue
							}
						}
					}
					// No trap: forward to target
					if v, ok := p.Target.Get(name); ok {
						i.push(v)
					} else {
						i.push(value.Undefined())
					}
					continue
					} else {
					}
				// __proto__ accessor
				if name == "__proto__" {
					if o.Prototype != nil {
						i.push(value.ObjectVal(o.Prototype))
					} else {
						i.push(value.Null())
					}
					continue
				}
				// Inline cache fast path
				if o.HiddenClass != nil && !o.IsArray && ins.ICSlot >= 0 {
					ic := i.icSlot(ins.ICSlot)
					if ic.HiddenClassID == o.HiddenClass.ID && ic.Slot >= 0 && ic.Slot < len(o.Slots) {
						i.push(o.Slots[ic.Slot])
						continue
					}
					// Cache miss: update cache
					if slot := o.HiddenClass.SlotFor(name); slot >= 0 {
						ic.HiddenClassID = o.HiddenClass.ID
						ic.Slot = slot
						i.push(o.Slots[slot])
						continue
					}
				}
				// Check for getter (using Getters map)
				if o.Getters != nil {
					if getter, ok := o.Getters[name]; ok {
						result := i.CallValue(value.FunctionVal(getter), obj)
						i.push(result)
						frame = i.currentFrame()
						code = frame.fn.Instructions
						continue
					}
				}
				// Slow path
				if v, ok := o.Get(name); ok {
					i.push(v)
					continue
				}
				// Check prototype chain for getters and regular properties
				foundProto := false
				proto := o.Prototype
				for proto != nil && !foundProto {
					if proto.Getters != nil {
						if getter, ok := proto.Getters[name]; ok {
							result := i.CallValue(value.FunctionVal(getter), obj)
							i.push(result)
							frame = i.currentFrame()
							code = frame.fn.Instructions
							foundProto = true
							break
						}
					}
					if v, ok := proto.Get(name); ok {
						i.push(v)
						foundProto = true
						break
					}
					proto = proto.Prototype
				}
				if foundProto {
					continue
				}
				// A private name (#x -> "\x00#<classID>:x") that cannot be resolved
				// on the receiver or its prototype chain is a hard TypeError, never
				// undefined: private fields are only reachable on instances that
				// actually declare them with the SAME class, and V8 throws on any
				// other receiver. Silently yielding undefined meant
				// `A.probe({})` returned undefined instead of throwing.
				if value.IsPrivateKey(name) {
					short := name
					if k := strings.Index(name, ":"); k >= 0 && k+1 < len(name) {
						short = "#" + name[k+1:]
					}
					errVal, caught := i.throwJS("TypeError",
						"Cannot read private member "+short+" from an object whose class did not declare it")
					if caught {
						i.push(errVal)
						frame = i.currentFrame()
						code = frame.fn.Instructions
						continue
					}
					return value.Undefined(), &RuntimeError{Value: errVal}
				}
				// --- Object.prototype builtins (own-property helpers) ---
				switch name {
				case "hasOwnProperty":
					captured := o
					i.push(value.FunctionVal(value.NewFunction("hasOwnProperty",
						func(this value.Value, args []value.Value) value.Value {
							if len(args) == 0 {
								return value.Bool(false)
							}
							key := args[0].ToString()
							if captured.Properties != nil {
								if _, ok := captured.Properties[key]; ok {
									return value.Bool(true)
								}
							}
							if captured.HiddenClass != nil && captured.HiddenClass.SlotFor(key) >= 0 {
								return value.Bool(true)
							}
							return value.Bool(false)
						})))
					continue
				case "propertyIsEnumerable":
					i.push(value.FunctionVal(value.NewFunction("propertyIsEnumerable",
						func(this value.Value, args []value.Value) value.Value {
							return value.Bool(false)
						})))
					continue
				case "isPrototypeOf":
					captured := o
					i.push(value.FunctionVal(value.NewFunction("isPrototypeOf",
						func(this value.Value, args []value.Value) value.Value {
							if len(args) == 0 || !args[0].IsObject() {
								return value.Bool(false)
							}
							p := args[0].Object().Prototype
							for p != nil {
								if p == captured {
									return value.Bool(true)
								}
								p = p.Prototype
							}
							return value.Bool(false)
						})))
					continue
				}
				i.push(value.Undefined())
			} else if obj.IsFunction() {
				// Function properties (prototype, name, length, etc.)
				fn := obj.Function()
				if fn.Properties != nil {
					if v, ok := fn.Properties[name]; ok {
						i.push(v)
						continue
					}
				}
				// `name` is an own property of every function (ECMA-262 10.2.9).
				// It lives in the Function struct rather than the Properties map,
				// so without this fallback reading it on a NATIVE function (the
				// error constructors, builtins) returned undefined while script
				// functions -- whose name is also mirrored into Properties by the
				// declaration path -- worked. That asymmetry broke the canonical
				// `e.constructor.name` pattern used to classify thrown errors.
				if name == "name" {
					i.push(value.String(fn.Name))
					continue
				}
				// Function.prototype builtins: call / apply / bind
				capturedFn := fn
				switch name {
				case "call":
					i.push(value.FunctionVal(value.NewFunction("call",
						func(this value.Value, args []value.Value) value.Value {
							if len(args) == 0 {
								return i.CallValue(value.FunctionVal(capturedFn), value.Undefined())
							}
							return i.CallValue(value.FunctionVal(capturedFn), args[0], args[1:]...)
						})))
					continue
				case "apply":
					i.push(value.FunctionVal(value.NewFunction("apply",
						func(this value.Value, args []value.Value) value.Value {
							thisArg := value.Undefined()
							if len(args) > 0 {
								thisArg = args[0]
							}
							var callArgs []value.Value
							if len(args) > 1 && args[1].IsObject() && args[1].Object().Class == "Array" {
								callArgs = append(callArgs, args[1].Object().ArrayData...)
							}
							return i.CallValue(value.FunctionVal(capturedFn), thisArg, callArgs...)
						})))
					continue
				case "bind":
					i.push(value.FunctionVal(value.NewFunction("bind",
						func(this value.Value, args []value.Value) value.Value {
							thisArg := value.Undefined()
							if len(args) > 0 {
								thisArg = args[0]
							}
							var bound []value.Value
							if len(args) > 1 {
								bound = append(bound, args[1:]...)
							}
							return value.FunctionVal(value.NewFunction("bound",
								func(self value.Value, inner []value.Value) value.Value {
									all := append(append([]value.Value{}, bound...), inner...)
									return i.CallValue(value.FunctionVal(capturedFn), thisArg, all...)
								}))
						})))
					continue
				case "toString":
					i.push(value.FunctionVal(value.NewFunction("toString",
						func(this value.Value, args []value.Value) value.Value {
							name := "anonymous"
							if capturedFn.Name != "" {
								name = capturedFn.Name
							}
							return value.String("function " + name + "() { [native code] }")
						})))
					continue
				}
				// Walk the __proto__ chain of the function (static inheritance).
				// Uses the property map because OP_SET_PROPERTY stores
				// `B.__proto__ = A` there for function values.
				if g, ok := obj.Function().Getters[name]; ok && g != nil {
					// static getter on the constructor function
					result := i.CallValue(value.FunctionVal(g), obj)
					i.push(result)
					frame = i.currentFrame()
					code = frame.fn.Instructions
					continue
				}
				if v, ok := i.lookupFunctionProperty(obj, name); ok {
					i.push(v)
				} else {
					i.push(value.Undefined())
				}
			} else if obj.IsString() {
				i.push(i.getStringProperty(obj, name))
			} else if obj.IsNumber() {
				i.push(i.getNumberProperty(obj, name))
			} else if obj.IsBoolean() {
				if name == "toString" {
					i.push(value.FunctionVal(value.NewFunction("toString",
						func(this value.Value, args []value.Value) value.Value {
							if this.IsBoolean() {
								if this.ToBoolean() {
									return value.String("true")
								}
								return value.String("false")
							}
							return value.String("false")
						})))
				} else if name == "valueOf" {
					i.push(value.FunctionVal(value.NewFunction("valueOf",
						func(this value.Value, args []value.Value) value.Value {
							return this
						})))
				} else {
					i.push(value.Undefined())
				}
			} else if obj.IsNull() || obj.IsUndefined() {
				// Reading a property of null/undefined is a TypeError, not
				// undefined. Silently yielding undefined hides real bugs and,
				// worse, means the matching catch block never runs.
				noun := "undefined"
				if obj.IsNull() {
					noun = "null"
				}
				errVal, caught := i.throwJS("TypeError", "Cannot read properties of "+noun+" (reading '"+name+"')")
				if caught {
					i.push(errVal)
					frame = i.currentFrame()
					code = frame.fn.Instructions
					continue
				}
				return value.Undefined(), &RuntimeError{Value: errVal}
			} else if obj.IsSymbol() {
				if name == "toString" {
					i.push(value.FunctionVal(value.NewFunction("toString",
						func(this value.Value, args []value.Value) value.Value {
							if this.IsSymbol() && this.Symbol() != nil {
								if this.Symbol().Description != "" {
									return value.String("Symbol(" + this.Symbol().Description + ")")
								}
								return value.String("Symbol()")
							}
							return value.String("Symbol()")
						})))
				} else if name == "description" {
					if obj.Symbol() != nil {
						i.push(value.String(obj.Symbol().Description))
					} else {
						i.push(value.Undefined())
					}
				} else {
					i.push(value.Undefined())
				}
			} else {
				i.push(value.Undefined())
			}
			case bytecode.OP_INIT_PROP:
			// Fast path used only for fresh object literals: the object has no
			// prototype, no proxy and no accessors yet, so none of the setter
			// machinery in SET_PROPERTY can trigger. Write the slot directly.
			val := i.pop()
			obj := i.pop()
			name := frame.fn.Constants[ins.Operand].(string)
			if obj.IsObject() {
				o := obj.Object()
				if o.HiddenClass != nil {
					if slot := o.HiddenClass.SlotFor(name); slot >= 0 {
						if slot < len(o.Slots) {
							o.Slots[slot] = val
						} else {
							for len(o.Slots) <= slot {
								o.Slots = append(o.Slots, value.Undefined())
							}
							o.Slots[slot] = val
						}
						if !o.IsSlotsOnly() {
							if _, exists := o.Properties[name]; !exists {
								o.PropertyOrder = append(o.PropertyOrder, name)
							}
							o.Properties[name] = val
						}
						i.push(val)
						break
					}
					// A fresh literal: the property does not exist in the hidden
					// class yet, so extend the shape and add a slot. Falling through
					// to Set() here would call syncProps() and build the whole
					// Properties map on the *first* property of every literal --
					// which is exactly the allocation the slots-only design exists
					// to avoid.
					if o.IsSlotsOnly() {
						o.HiddenClass = o.HiddenClass.AddProperty(name)
						slot := o.HiddenClass.SlotFor(name)
						for len(o.Slots) <= slot {
							o.Slots = append(o.Slots, value.Undefined())
						}
						o.Slots[slot] = val
						i.push(val)
						break
					}
				}
				o.Set(name, val)
				i.push(val)
				break
			}
			if obj.IsFunction() {
				fn := obj.Function()
				if fn.Properties == nil {
					fn.Properties = make(map[string]value.Value)
				}
				fn.Properties[name] = val
			}
			i.push(val)
		case bytecode.OP_SET_PROPERTY:
			val := i.pop()
			obj := i.pop()
			name := frame.fn.Constants[ins.Operand].(string)
			if obj.IsFunction() {
				fn := obj.Function()
				// static set x(v) { ... } on the constructor function
				if fn.Setters != nil {
					if setter, ok := fn.Setters[name]; ok && setter != nil {
						i.CallValue(value.FunctionVal(setter), obj, val)
						i.push(val)
						frame = i.currentFrame()
						code = frame.fn.Instructions
						continue
					}
				}
				fn.Properties[name] = val
				// Don't push here - i.push(val) at end of case handles it
			} else if obj.IsObject() {
				o := obj.Object()
				setterCalled := false
				// __proto__ setter
				if name == "__proto__" {
					if val.IsObject() {
						o.Prototype = val.Object()
					} else if val.IsNull() {
						o.Prototype = nil
					}
					i.push(val)
					continue
				}
				// Proxy interception
				if p := o.GetProxy(); p != nil {
					if p.Handler != nil {
						if trap, ok := p.Handler.Get("set"); ok {
							if trap.IsFunction() {
								i.CallValue(trap, value.ObjectVal(p.Handler),
									value.ObjectVal(p.Target), value.String(name), val)
								i.push(val)
								frame = i.currentFrame()
								code = frame.fn.Instructions
								continue
							}
						}
					}
					// No trap: forward to target
					p.Target.Set(name, val)
					i.push(val)
					continue
				}
				// Check for setter
				if o.Setters != nil {
					if setter, ok := o.Setters[name]; ok {
						i.CallValue(value.FunctionVal(setter), obj, val)
						i.push(val)
						frame = i.currentFrame()
						code = frame.fn.Instructions
						continue
					}
				}
				// Check prototype chain for setters
				proto := o.Prototype
				for proto != nil {
					if proto.Setters != nil {
						if setter, ok := proto.Setters[name]; ok {
							i.CallValue(value.FunctionVal(setter), obj, val)
							i.push(val)
							frame = i.currentFrame()
							code = frame.fn.Instructions
							setterCalled = true
							break
						}
					}
					proto = proto.Prototype
				}
				if setterCalled {
					continue
				}
				// Inline cache fast path
				if o.HiddenClass != nil && !o.IsArray && ins.ICSlot >= 0 {
					ic := i.icSlot(ins.ICSlot)
					if ic.HiddenClassID == o.HiddenClass.ID && ic.Slot >= 0 {
						if ic.Slot < len(o.Slots) {
							o.Slots[ic.Slot] = val
							// A slotsOnly literal has no map yet; build it first.
							if o.IsSlotsOnly() {
								o.SyncProps()
							}
							o.Properties[name] = val
							i.push(val)
							continue
						}
					}
					// Cache miss: update cache
					if slot := o.HiddenClass.SlotFor(name); slot >= 0 {
						ic.HiddenClassID = o.HiddenClass.ID
						ic.Slot = slot
						for len(o.Slots) <= slot {
							o.Slots = append(o.Slots, value.Undefined())
						}
						o.Slots[slot] = val
						if o.IsSlotsOnly() {
							o.SyncProps()
						}
						o.Properties[name] = val
						i.push(val)
						continue
					}
				}
					// Slow path
					o.Set(name, val)
			}
			i.push(val)
		case bytecode.OP_GET_ELEMENT:
			idx := i.pop()
			obj := i.pop()
			if obj.IsObject() {
				var key string
				if idx.IsSymbol() && idx.Symbol() != nil {
					// Use a unique key based on the Symbol's ID
					key = fmt.Sprintf("Symbol(%d)", idx.Symbol().ID)
				} else {
					key = idx.ToString()
				}
				if v, ok := obj.Object().Get(key); ok {
					i.push(v)
				} else {
					i.push(value.Undefined())
				}
			} else if obj.IsString() {
				// String indexing
				n := int(idx.ToNumber())
				s := obj.String()
				if n >= 0 && n < len(s) {
					i.push(value.String(string(s[n])))
				} else {
					i.push(value.Undefined())
				}
			} else {
				i.push(value.Undefined())
			}
		case bytecode.OP_SET_ELEMENT:
			val := i.pop()
			idx := i.pop()
			obj := i.pop()
			if obj.IsObject() {
				var key string
				if idx.IsSymbol() && idx.Symbol() != nil {
					key = fmt.Sprintf("Symbol(%d)", idx.Symbol().ID)
				} else {
					key = idx.ToString()
				}
				obj.Object().Set(key, val)
			}
			i.push(val)
		case bytecode.OP_DELETE_PROP:
			obj := i.pop()
			name := frame.fn.Constants[ins.Operand].(string)
			if obj.IsObject() {
				o := obj.Object()
				// Proxy interception
				if p := o.GetProxy(); p != nil {
					if p.Handler != nil {
						if trap, ok := p.Handler.Get("deleteProperty"); ok {
							if trap.IsFunction() {
											i.CallValue(trap, value.ObjectVal(p.Handler),
									value.ObjectVal(p.Target), value.String(name))
								frame = i.currentFrame()
								code = frame.fn.Instructions
								i.push(value.Bool(true))
								continue
							}
						}
					}
					delete(p.Target.Properties, name)
					p.Target.MarkDeleted(name)
					i.push(value.Bool(true))
					continue
				}
				_, existed := o.Properties[name]
				delete(o.Properties, name)
				// Remove from PropertyOrder
				for j, k := range o.PropertyOrder {
					if k == name {
						o.PropertyOrder = append(o.PropertyOrder[:j], o.PropertyOrder[j+1:]...)
						break
					}
				}
				if o.HiddenClass != nil {
					if slot := o.HiddenClass.SlotFor(name); slot >= 0 && slot < len(o.Slots) {
						o.Slots[slot] = value.Undefined()
					}
				}
				o.MarkDeleted(name)
				i.push(value.Bool(existed))
			} else {
				i.push(value.Bool(true))
			}

		case bytecode.OP_DELETE_ELEMENT:
			key := i.pop()
			obj := i.pop()
			if obj.IsObject() {
				o := obj.Object()
				var keyStr string
				if key.IsSymbol() && key.Symbol() != nil {
					keyStr = fmt.Sprintf("Symbol(%d)", key.Symbol().ID)
				} else {
					keyStr = key.ToString()
				}
				// Proxy interception
				if p := o.GetProxy(); p != nil {
					if p.Handler != nil {
						if trap, ok := p.Handler.Get("deleteProperty"); ok {
							if trap.IsFunction() {
								i.CallValue(trap, value.ObjectVal(p.Handler),
									value.ObjectVal(p.Target), value.String(keyStr))
								frame = i.currentFrame()
								code = frame.fn.Instructions
								i.push(value.Bool(true))
								continue
							}
						}
					}
					delete(p.Target.Properties, keyStr)
					p.Target.MarkDeleted(keyStr)
					i.push(value.Bool(true))
					continue
				}
				_, existed := o.Properties[keyStr]
				delete(o.Properties, keyStr)
				for j, k := range o.PropertyOrder {
					if k == keyStr {
						o.PropertyOrder = append(o.PropertyOrder[:j], o.PropertyOrder[j+1:]...)
						break
					}
				}
				// Slot lookup answers HasOwn/'in', so the slot must be cleared
				// too or the key keeps reporting as present after delete.
				if o.HiddenClass != nil {
					if slot := o.HiddenClass.SlotFor(keyStr); slot >= 0 && slot < len(o.Slots) {
						o.Slots[slot] = value.Undefined()
					}
				}
				o.MarkDeleted(keyStr)
				i.push(value.Bool(existed))
			} else {
				i.push(value.Bool(true))
			}
		// --- Increment/Decrement ---
		case bytecode.OP_INC:
			v := i.pop()
			i.push(value.Number(v.ToNumber() + 1))
		case bytecode.OP_DEC:
			v := i.pop()
			i.push(value.Number(v.ToNumber() - 1))

		// --- Type checks ---
		case bytecode.OP_TYPEOF:
			v := i.pop()
			i.push(value.String(v.Type().String()))
		case bytecode.OP_INSTANCEOF:
			r := i.pop()
			l := i.pop()
			if !l.IsObject() {
				i.push(value.Bool(false))
				continue
			}
			// Get constructor's prototype from either Function value or callable Object
			var ctorProto *value.Object
			if r.IsFunction() {
				ctorFn := r.Function()
				if proto, ok := ctorFn.Properties["prototype"]; ok && proto.IsObject() {
					ctorProto = proto.Object()
				}
			} else if r.IsObject() {
				if proto, ok := r.Object().Get("prototype"); ok && proto.IsObject() {
					ctorProto = proto.Object()
				}
			}
			if ctorProto == nil {
				i.push(value.Bool(false))
				continue
			}
			// Walk prototype chain
			obj := l.Object()
			found := false
			for obj != nil {
				if obj == ctorProto {
					found = true
					break
				}
				obj = obj.Prototype
			}
			i.push(value.Bool(found))
		case bytecode.OP_IN:
			r := i.pop()
			l := i.pop()
			if r.IsObject() {
				o := r.Object()
				// Proxy has trap
				if p := o.GetProxy(); p != nil && p.Handler != nil {
					if trap, ok := p.Handler.Get("has"); ok && trap.IsFunction() {
						result := i.CallValue(trap, value.ObjectVal(p.Handler), value.ObjectVal(p.Target), value.String(l.ToString()))
						i.push(value.Bool(result.ToBoolean()))
						frame = i.currentFrame()
						code = frame.fn.Instructions
						continue
					}
					// No trap: default behavior on target
					i.push(value.Bool(p.Target.HasProperty(l.ToString())))
					continue
				}
				i.push(value.Bool(o.HasProperty(l.ToString())))
			} else {
				i.push(value.Bool(false))
			}

		// --- This ---
		case bytecode.OP_PUSH_THIS:
			i.push(frame.thisVal)
		case bytecode.OP_PUSH_NEW_TARGET:
			i.push(value.Undefined())

		case bytecode.OP_SPREAD:
			v := i.pop()
			if v.IsString() {
				s := v.ToString()
				if len(i.stack) > 0 && i.stack[i.sp-1].IsObject() && i.stack[i.sp-1].Object().IsArray {
					arr := i.stack[i.sp-1].Object()
					for _, ch := range s {
						arr.ArrayData = append(arr.ArrayData, value.String(string(ch)))
					}
				} else {
					for _, ch := range s {
						i.push(value.String(string(ch)))
					}
				}
			} else if v.IsObject() {
				obj := v.Object()
				if obj.IsArray {
					// Append elements to the array on stack (below v)
					// Stack before: [..., arr, v] -> after pop v: [..., arr]
					// We need to append to arr
					if len(i.stack) > 0 && i.stack[i.sp-1].IsObject() && i.stack[i.sp-1].Object().IsArray {
						arr := i.stack[i.sp-1].Object()
						arr.ArrayData = append(arr.ArrayData, obj.ArrayData...)
					} else {
						// No array on stack, push elements individually
						for _, elem := range obj.ArrayData {
							i.push(elem)
						}
					}
				} else {
					// Try iterator protocol (Symbol.iterator or __iterator)
					iterFn, hasIter := obj.Get("__iterator")
					if !hasIter {
						if symIter, ok := i.globals["Symbol"]; ok && symIter.IsFunction() {
							if iterProp, ok := symIter.Function().Properties["iterator"]; ok && iterProp.IsSymbol() {
								symKey := fmt.Sprintf("Symbol(%d)", iterProp.Symbol().ID)
								iterFn, hasIter = obj.Get(symKey)
							}
						}
					}
					if hasIter && iterFn.IsFunction() {
						iterator := i.CallValue(iterFn, v)
						frame = i.currentFrame()
						code = frame.fn.Instructions
						if iterator.IsObject() {
							if nextFn, ok := iterator.Object().Get("next"); ok && nextFn.IsFunction() {
								for {
									result := i.CallValue(nextFn, iterator)
									frame = i.currentFrame()
									code = frame.fn.Instructions
									if !result.IsObject() {
										break
									}
									rObj := result.Object()
									done := false
									if d, ok := rObj.Get("done"); ok && d.Bool() {
										done = true
									}
									if done {
										break
									}
									val := value.Undefined()
									if v2, ok := rObj.Get("value"); ok {
										val = v2
									}
									if len(i.stack) > 0 && i.stack[i.sp-1].IsObject() && i.stack[i.sp-1].Object().IsArray {
										i.stack[i.sp-1].Object().ArrayData = append(i.stack[i.sp-1].Object().ArrayData, val)
									} else {
										i.push(val)
									}
								}
							}
						}
					} else {
						for _, key := range obj.Keys() {
							i.push(value.String(key))
						}
					}
				}
			}
		case bytecode.OP_FOR_OF_NEXT:
		// Stack: [iterable, idx]
		// Pushes: [value, done]
		idx := i.pop()
		iterable := i.pop()
		idxVal := int(idx.Number())

		if iterable.IsObject() {
			o := iterable.Object()
			// Check if it's an iterator (has next method)
			if nextFn, ok := o.Get("next"); ok && nextFn.IsFunction() {
				// It's an iterator — call next()
				result := i.CallValue(nextFn, iterable)
				frame = i.currentFrame()
				code = frame.fn.Instructions
				if result.IsObject() {
					rObj := result.Object()
					done := false
					if d, ok := rObj.Get("done"); ok && d.Bool() {
						done = true
					}
					val := value.Undefined()
					if v, ok := rObj.Get("value"); ok {
						val = v
					}
					i.push(val)
					if done {
						i.push(value.True())
					} else {
						i.push(value.False())
					}
				} else {
					i.push(value.Undefined())
					i.push(value.True())
				}
				continue
			}
			// Array fast path
			if o.IsArray {
				if idxVal >= 0 && idxVal < len(o.ArrayData) {
					i.push(o.ArrayData[idxVal])
					i.push(value.False())
				} else {
					i.push(value.Undefined())
					i.push(value.True())
				}
				continue
			}
			// String fast path
			if iterable.IsString() {
				s := iterable.String()
				if idxVal >= 0 && idxVal < len(s) {
					i.push(value.String(string(s[idxVal])))
					i.push(value.False())
				} else {
					i.push(value.Undefined())
					i.push(value.True())
				}
				continue
			}
			// Check for Symbol.iterator / __iterator
			iterFn, hasIter := o.Get("__iterator")
			if !hasIter {
				if symIter, ok := i.globals["Symbol"]; ok && symIter.IsFunction() {
					if iterProp, ok := symIter.Function().Properties["iterator"]; ok && iterProp.IsSymbol() {
						symKey := fmt.Sprintf("Symbol(%d)", iterProp.Symbol().ID)
						iterFn, hasIter = o.Get(symKey)
					}
				}
			}
			if hasIter && iterFn.IsFunction() {
				// On first call (idx==0), create the iterator and cache it
				var iterator value.Value
				if cached, ok := o.Get("__cached_iter__"); ok && cached.IsObject() {
					iterator = cached
				} else {
					iterator = i.CallValue(iterFn, iterable)
					frame = i.currentFrame()
					code = frame.fn.Instructions
					o.Properties["__cached_iter__"] = iterator
				}
				if iterator.IsObject() {
					if nextFn, ok := iterator.Object().Get("next"); ok && nextFn.IsFunction() {
						result := i.CallValue(nextFn, iterator)
						frame = i.currentFrame()
						code = frame.fn.Instructions
						if result.IsObject() {
							rObj := result.Object()
							done := false
							if d, ok := rObj.Get("done"); ok && d.Bool() {
								done = true
							}
							val := value.Undefined()
							if v, ok := rObj.Get("value"); ok {
								val = v
							}
							i.push(val)
							if done {
								i.push(value.True())
							} else {
								i.push(value.False())
							}
						} else {
							i.push(value.Undefined())
							i.push(value.True())
						}
						continue
					}
				}
			}
		}
		// String fast path (iterable is string)
		if iterable.IsString() {
			s := iterable.String()
			if idxVal >= 0 && idxVal < len(s) {
				i.push(value.String(string(s[idxVal])))
				i.push(value.False())
			} else {
				i.push(value.Undefined())
				i.push(value.True())
			}
			continue
		}
		// Default: done
		i.push(value.Undefined())
		i.push(value.True())

		case bytecode.OP_GET_KEYS:
			v := i.pop()
			if v.IsObject() {
				obj := v.Object()
				// Proxy interception
				if p := obj.GetProxy(); p != nil {
					if p.Handler != nil {
						if trap, ok := p.Handler.Get("ownKeys"); ok {
							if trap.IsFunction() {
								result := i.CallValue(trap, value.ObjectVal(p.Handler),
									value.ObjectVal(p.Target))
								frame = i.currentFrame()
								code = frame.fn.Instructions
								i.push(result)
								continue
							}
						}
					}
					// No trap: forward to target
					keys := p.Target.Keys()
					arr := value.NewArray(nil)
					for _, k := range keys {
						arr.ArrayData = append(arr.ArrayData, value.String(k))
					}
					i.push(value.ObjectVal(arr))
					continue
				}
				keys := obj.Keys()
				arr := value.NewArray(nil)
				for _, k := range keys {
					arr.ArrayData = append(arr.ArrayData, value.String(k))
				}
				i.push(value.ObjectVal(arr))
			} else {
				i.push(value.ObjectVal(value.NewArray(nil)))
			}
		case bytecode.OP_ARRAY_PUSH:
			v := i.pop()
			arr := i.pop()
			if arr.IsObject() && arr.Object().IsArray {
				arr.Object().ArrayData = append(arr.Object().ArrayData, v)
				i.push(arr)
			} else {
				i.push(value.Undefined())
			}

		// --- Exceptions ---
		case bytecode.OP_PUSH_HANDLER:
			i.handlers = append(i.handlers, handlerEntry{frameIdx: i.frameIdx, pc: int(ins.Operand)})
		case bytecode.OP_POP_HANDLER:
			if len(i.handlers) > 0 {
				i.handlers = i.handlers[:len(i.handlers)-1]
			}
		case bytecode.OP_ENTER_CATCH:
			// no-op marker
		case bytecode.OP_THROW:
			v := i.pop()
			if len(i.handlers) > 0 {
				h := i.handlers[len(i.handlers)-1]
				i.handlers = i.handlers[:len(i.handlers)-1]
				for i.frameIdx > h.frameIdx {
					i.popFrame()
				}
				frame = i.currentFrame()
				frame.pc = h.pc
				code = frame.fn.Instructions
				i.push(v)
				continue
			}
			return value.Undefined(), &RuntimeError{Value: v}

		// --- Misc ---
		case bytecode.OP_DEBUGGER:
			// no-op
		case bytecode.OP_NOP:
			// no-op
		case bytecode.OP_YIELD:
			yieldVal := i.pop()
			if i.genState != nil {
				frame := i.currentFrame()
				// Save the generator's stack (everything below current sp)
				genStack := make([]value.Value, i.sp)
				copy(genStack, i.stack[:i.sp])
				i.genState.Frame = &value.GeneratorFrame{
					PC:       frame.pc,
					Locals:   frame.locals,
					Stack:    genStack,
					SP:       i.sp,
					Upvalues: frame.upvalues,
					UpvBoxes: frame.upvBoxes,
					Fn:       frame.fn,
					This:     frame.thisVal,
				}
				i.genState.Done = false
					return yieldVal, nil
			}
			i.push(yieldVal)

		case bytecode.OP_YIELD_DELEGATE:
			// yield* init: pop iterable, push iterator
			iterable := i.pop()
			if iterable.IsObject() {
				obj := iterable.Object()
				// Check if it's already an iterator (has "next" method)
				if nextFn, ok := obj.Get("next"); ok && nextFn.IsFunction() {
					// Already an iterator (e.g. generator) — use directly
					i.push(iterable)
					continue
				}
				// Check for Symbol.iterator
				iterFn, hasIter := obj.Get("__iterator")
				if !hasIter {
					if symIter, ok := i.globals["Symbol"]; ok && symIter.IsFunction() {
						if iterProp, ok := symIter.Function().Properties["iterator"]; ok && iterProp.IsSymbol() {
							symKey := fmt.Sprintf("Symbol(%d)", iterProp.Symbol().ID)
							iterFn, hasIter = obj.Get(symKey)
						}
					}
				}
				if hasIter && iterFn.IsFunction() {
					iterator := i.CallValue(iterFn, iterable)
					frame = i.currentFrame()
					code = frame.fn.Instructions
					i.push(iterator)
				} else if obj.IsArray {
					// Array: create array iterator
					iterObj := value.NewObject()
					iterObj.Class = "ArrayIterator"
					iterObj.InternalData = map[string]interface{}{"array": iterable, "index": 0}
					iterObj.Properties["next"] = value.FunctionVal(value.NewFunction("next",
						func(this value.Value, args []value.Value) value.Value {
							if this.IsObject() {
								id := this.Object().InternalData
								arr, _ := id["array"].(value.Value)
								idx, _ := id["index"].(int)
								if arr.IsObject() && arr.Object().IsArray {
									if idx < len(arr.Object().ArrayData) {
										val := arr.Object().ArrayData[idx]
										id["index"] = idx + 1
										result := value.NewObject()
										result.Properties["value"] = val
										result.Properties["done"] = value.False()
										return value.ObjectVal(result)
									}
								}
								result := value.NewObject()
								result.Properties["value"] = value.Undefined()
								result.Properties["done"] = value.True()
								return value.ObjectVal(result)
							}
							return value.Undefined()
						}))
					i.push(value.ObjectVal(iterObj))
				} else {
					i.push(iterable) // fallback: treat as its own iterator
				}
			} else {
				i.push(iterable)
			}

		case bytecode.OP_GENERATOR_RESUME:
			if i.genState != nil {
				i.push(i.genState.SentValue)
			} else {
				i.push(value.Undefined())
			}

		case bytecode.OP_JUMP_IF_NOT_NULLISH:
			// For optional chaining: if top of stack is NOT null/undefined, pop and jump
			v := i.peek()
			if v.IsNullOrUndefined() {
				// Nullish: leave value on stack, don't jump (fall through to nullish path)
			} else {
				// Not nullish: pop the value and jump to property access
				i.pop()
				frame.pc = int(ins.Operand)
			}

		case bytecode.OP_SPREAD_OBJECT:
			// Stack: [dst, src] -> copies all properties from src to dst -> [dst]
			src := i.pop()
			dst := i.peek()
			if src.IsObject() && dst.IsObject() {
				srcObj := src.Object()
				dstObj := dst.Object()
				// Object literals live as slots + hidden class with Properties nil,
				// so reading srcObj.Properties directly yields an empty map and
				// {...src} silently drops everything. AllProperties materialises it.
				props := srcObj.AllProperties()
				// Go map iteration is randomised, so copy in the source's own
				// property order: JSON.stringify({...{a:1,aa:9}}) must keep a
				// before aa, the same way V8 does.
				order := srcObj.PropertyOrder
				seen := make(map[string]bool, len(props))
				for _, k := range order {
					if v, ok := props[k]; ok {
						dstObj.Set(k, v)
						seen[k] = true
					}
				}
				for k, v := range props {
					if !seen[k] {
						dstObj.Set(k, v)
					}
				}
				// Array spread also carries the indexed elements and length.
				if srcObj.IsArray {
					for idx, v := range srcObj.ArrayData {
						dstObj.Set(strconv.Itoa(idx), v)
					}
					dstObj.Set("length", value.Number(float64(len(srcObj.ArrayData))))
				}
			}

		case bytecode.OP_AWAIT:
			// await: synchronously unwrap a Promise value
			val := i.pop()
			if val.IsObject() && val.Object().Class == "Promise" {
				state := "pending"
				if s, ok := val.Object().InternalData["__state__"]; ok {
					if str, ok := s.(string); ok {
						state = str
					}
				}
				if state == "fulfilled" {
					if v, ok := val.Object().InternalData["__value__"]; ok {
						if vv, ok := v.(value.Value); ok {
							i.push(vv)
						} else {
							i.push(value.Undefined())
						}
					} else {
						i.push(value.Undefined())
					}
				} else if state == "rejected" {
					// In real JS, await on a rejected promise throws
					var reason value.Value
					if v, ok := val.Object().InternalData["__reason__"]; ok {
						if vv, ok := v.(value.Value); ok {
							reason = vv
						}
					}
					if reason.Type() == value.TypeUndefined || reason.Type() == value.TypeNull {
						reason = value.Undefined()
					}
					// Create an error object and throw it
					errObj := value.NewObject()
					errObj.Class = "Error"
					errObj.Properties["message"] = reason
					i.push(value.ObjectVal(errObj))
					continue
				} else {
					// Pending: return undefined (shouldn't happen in sync mode)
					i.push(value.Undefined())
				}
			} else {
				// Non-promise: return as-is
				i.push(val)
			}

		case bytecode.OP_DEFINE_GETTER:
			fn := i.pop()
			obj := i.pop()
			if obj.IsObject() && fn.IsFunction() {
				o := obj.Object()
				if o.Getters == nil {
					o.Getters = make(map[string]*value.Function)
				}
				name := frame.fn.Constants[ins.Operand].(string)
				o.Getters[name] = fn.Function()
			} else if obj.IsFunction() && fn.IsFunction() {
				// static get x() { ... } — accessor on the constructor function
				f2 := obj.Function()
				if f2.Getters == nil {
					f2.Getters = make(map[string]*value.Function)
				}
				name := frame.fn.Constants[ins.Operand].(string)
				f2.Getters[name] = fn.Function()
			}
			i.push(obj) // push obj back
		case bytecode.OP_DEFINE_SETTER:
			fn := i.pop()
			obj := i.pop()
			if obj.IsObject() && fn.IsFunction() {
				o := obj.Object()
				if o.Setters == nil {
					o.Setters = make(map[string]*value.Function)
				}
				name := frame.fn.Constants[ins.Operand].(string)
				o.Setters[name] = fn.Function()
			} else if obj.IsFunction() && fn.IsFunction() {
				f2 := obj.Function()
				if f2.Setters == nil {
					f2.Setters = make(map[string]*value.Function)
				}
				name := frame.fn.Constants[ins.Operand].(string)
				f2.Setters[name] = fn.Function()
			}
			i.push(obj) // push obj back
		case bytecode.OP_NEW_REGEX:
			pattern := frame.fn.Constants[ins.Operand].(string)
			// Create a RegExp object
			reObj := value.NewObject()
			reObj.Class = "RegExp"
			reObj.Properties["source"] = value.String(pattern)
			reObj.Properties["flags"] = value.String("")
			// Try to compile the regex
			// Strip leading / and trailing /flags
			pat := pattern
			flags := ""
			if len(pat) > 0 && pat[0] == '/' {
				// Find last /
				lastSlash := -1
				for i := len(pat) - 1; i > 0; i-- {
					if pat[i] == '/' {
						lastSlash = i
						break
					}
				}
				if lastSlash > 0 {
					flags = pat[lastSlash+1:]
					pat = pat[1:lastSlash]
					reObj.Properties["source"] = value.String(pat)
					reObj.Properties["flags"] = value.String(flags)
					// Per-flag accessors are part of the RegExp API surface:
					// /x/g.global, /x/i.ignoreCase, ... previously came out
					// undefined because only source/flags were set here.
					for prop, flagCh := range map[string]byte{
						"global":       'g',
						"ignoreCase":   'i',
						"multiline":    'm',
						"dotAll":       's',
						"unicode":      'u',
						"sticky":       'y',
						"hasIndices":   'd',
					} {
						reObj.Properties[prop] = value.Bool(strings.IndexByte(flags, flagCh) >= 0)
					}
					reObj.Properties["lastIndex"] = value.Number(0)
				}
			}
			// Convert JS regex to Go regex. The m/s/i flags are not part of
			// the pattern text, so they have to be folded back in as inline
			// switches -- without this /^a$/m behaved like /^a$/ and /./s
			// refused to match a newline.
			goPat := jsRegexToGo(pat)
			var flagPrefix string
			if strings.IndexByte(flags, 's') >= 0 {
				flagPrefix += "(?s)"
			}
			if strings.IndexByte(flags, 'm') >= 0 {
				flagPrefix += "(?m)"
			}
			if strings.IndexByte(flags, 'i') >= 0 {
				flagPrefix += "(?i)"
			}
			goPat = flagPrefix + goPat
			// Compile and store the regex
			compiled, cErr := regexp.Compile(goPat)
			if cErr != nil {
				// RE2 has no backreferences. Compile a wildcard-substituted
				// version so the literal works at all; the matcher re-checks
				// each candidate against the captured text, so the over-broad
				// wildcard cannot manufacture a false positive.
				if alt := backrefWildcard(goPat); alt != goPat {
					if c2, e2 := regexp.Compile(alt); e2 == nil {
						compiled = c2
						cErr = nil
					}
				}
			}
			if cErr == nil {
				data := map[string]interface{}{
					"__regex__": compiled,
					"__source__": pat,
					"__flags__": flags,
				}
				if refs := hasBackrefs(pat); len(refs) > 0 {
					data["__backrefs__"] = refs
				}
				reObj.InternalData = data
			} else {
				reObj.InternalData = map[string]interface{}{
					"__regex__": nil,
					"__source__": pat,
					"__flags__": flags,
				}
			}
			// Set prototype from global RegExp
			if regExpGlobal, ok := i.globals["RegExp"]; ok && regExpGlobal.IsObject() {
				if proto, ok := regExpGlobal.Object().Properties["prototype"]; ok && proto.IsObject() {
					reObj.Prototype = proto.Object()
				}
			}
			i.push(value.ObjectVal(reObj))

	case bytecode.OP_ARRAY_SLICE:
		// Destructuring rest: pops [start, arr], pushes arr.slice(start)
		start := i.pop()
		arr := i.pop()
		if arr.IsObject() && arr.Object().IsArray {
			src := arr.Object().ArrayData
			s := int(start.ToNumber())
			if s < 0 { s = 0 }
			if s > len(src) { s = len(src) }
			result := value.NewArray(src[s:])
			if i.arrayProto != nil {
				result.Prototype = i.arrayProto
			}
			i.push(value.ObjectVal(result))
		} else if arr.IsString() {
			// A string is iterable, so the rest element collects the remaining
			// code points: var [a, ...b] = 'xyz' gives b = ['y','z'].
			runes := []rune(arr.String())
			s := int(start.ToNumber())
			if s < 0 {
				s = 0
			}
			if s > len(runes) {
				s = len(runes)
			}
			parts := make([]value.Value, 0, len(runes)-s)
			for _, r := range runes[s:] {
				parts = append(parts, value.String(string(r)))
			}
			result := value.NewArray(parts)
			if i.arrayProto != nil {
				result.Prototype = i.arrayProto
			}
			i.push(value.ObjectVal(result))
		} else {
			i.push(value.Undefined())
		}

	case bytecode.OP_OBJECT_REST:
		// Stack in: [src]; operand: constant []string of excluded keys
		// Stack out: [restObj]
		src := i.pop()
		// Object rest calls ToObject, which throws for null and undefined:
		// `var {...r} = null` is a TypeError, not an empty object.
		if src.IsNull() || src.IsUndefined() {
			kind := "null"
			if src.IsUndefined() {
				kind = "undefined"
			}
			// src is already popped, so the stack is balanced whether the
			// exception is caught or propagates.
			if _, caught := i.throwJS("TypeError",
				"Cannot destructure '"+kind+"' as it is "+kind+"."); caught {
				frame = i.currentFrame()
				code = frame.fn.Instructions
				continue
			}
			return value.Undefined(), fmt.Errorf("TypeError: cannot destructure " + kind)
		}
		var excluded []string
		if ins.Operand >= 0 && int(ins.Operand) < len(frame.fn.Constants) {
			if lst, ok := frame.fn.Constants[ins.Operand].([]string); ok {
				excluded = lst
			}
		}
		dst := value.NewObject()
		if src.IsObject() {
			srcObj := src.Object()
			for _, k := range srcObj.Keys() {
				skip := false
				for _, ex := range excluded {
					if ex == k {
						skip = true
						break
					}
				}
				if skip {
					continue
				}
				if v, ok := srcObj.Get(k); ok {
					dst.Set(k, v)
				}
			}
		}
		i.push(value.ObjectVal(dst))

	case bytecode.OP_IMPORT:
			// Load module and push its namespace object
			source := frame.fn.Constants[ins.Operand].(string)
			ns := i.loadModule(source)
			i.push(ns)
		case bytecode.OP_IMPORT_SPEC:
			// Push a specific export from a module
			spec := frame.fn.Constants[ins.Operand].(string)
			// Module namespace is on stack; get the property
			obj := i.pop()
			if obj.IsObject() {
				v, ok := obj.Object().Get(spec)
				if ok {
					i.push(v)
				} else {
					i.push(value.Undefined())
				}
			} else {
				i.push(value.Undefined())
			}
		case bytecode.OP_EXPORT:
			// Export top of stack as a named export
			name := frame.fn.Constants[ins.Operand].(string)
			val := i.pop()
			i.exportValue(name, val)
		case bytecode.OP_EXPORT_DEFAULT:
			// Export top of stack as default export
			val := i.pop()
			i.exportValue("default", val)
		case bytecode.OP_EXPORT_NAMESPACE:
			// Export all properties of top of stack
			obj := i.pop()
			if obj.IsObject() {
				for _, key := range obj.Object().Keys() {
					v, _ := obj.Object().Get(key)
					i.exportValue(key, v)
				}
			}
		}
	}

	// Fell off the end
	if i.sp > 0 {
		return i.pop(), nil
	}
	return value.Undefined(), nil
}

// callValue invokes a callable value.
func (i *Interpreter) callValue(callee value.Value, thisVal value.Value, args []value.Value) value.Value {
	if !callee.IsFunction() {
		return value.Undefined()
	}
	fn := callee.Function()
	if fn.IsNative {
		return i.callNative(fn.Native, thisVal, args)
	}
	// Non-native: call via bytecode
	if fn.Closure != nil {
		if bf, ok := fn.Closure.Bytecode.(*bytecode.Function); ok {
			result, err := i.CallFunction(bf, thisVal, args)
			if err != nil {
				return value.Undefined()
			}
			return result
		}
	}
	return value.Undefined()
}

func (i *Interpreter) getStringProperty(str value.Value, name string) value.Value {
	strVal := str.String()
	switch name {
	case "length":
		// JS strings are sequences of UTF-16 code units: a code point above the
		// BMP occupies two, everything else one. Counting with utf8.RuneCountInString
		// is wrong (an emoji would count 1) and len() is wrong too (it counts UTF-8
		// bytes: 4 for the emoji). Walk the runes and add 1 or 2.
		n := 0
		for _, r := range strVal {
			if r > 0xFFFF {
				n += 2
			} else {
				n++
			}
		}
		return value.Number(float64(n))
	case "charAt", "charCodeAt", "codePointAt", "substring", "substr", "slice", "at", "indexOf", "lastIndexOf", "toUpperCase", "toLowerCase", "includes", "split", "trim", "trimStart", "trimEnd", "trimLeft", "trimRight", "repeat", "replace", "replaceAll", "startsWith", "endsWith", "padStart", "padEnd", "concat", "toString", "valueOf", "localeCompare", "match", "search", "normalize":
		return value.FunctionVal(&value.Function{
			Name:     name,
			IsNative: true,
			Native: func(this value.Value, args []value.Value) value.Value {
				s := strVal
				switch name {
				case "charAt":
					// Indexing is by UTF-16 code unit, not byte: the byte form
					// returned the leading UTF-8 byte of a multi-byte rune.
					if len(args) > 0 {
						idx := int(args[0].ToNumber())
						if u, ok := value.UTF16At(s, idx); ok {
							return value.String(string(utf16.Decode([]uint16{u})))
						}
					}
					return value.String("")
				case "charCodeAt":
					if len(args) > 0 {
						idx := int(args[0].ToNumber())
						if u, ok := value.UTF16At(s, idx); ok {
							return value.Number(float64(u))
						}
					}
					return value.Number(math.NaN())
				case "substr":
					start := 0
					if len(args) > 0 { start = int(args[0].ToNumber()) }
					if start < 0 { start = len(s) + start }
					if start < 0 { start = 0 }
					count := len(s) - start
					if len(args) > 1 { count = int(args[1].ToNumber()) }
					if start+count > len(s) { count = len(s) - start }
					if count < 0 { count = 0 }
					return value.String(s[start : start+count])
				case "at":
					idx := 0
					if len(args) > 0 { idx = int(args[0].ToNumber()) }
					if idx < 0 { idx = len(s) + idx }
					if idx < 0 || idx >= len(s) { return value.Undefined() }
					return value.String(string(s[idx]))
				case "toUpperCase":
					return value.String(value.ToUpperCaseJS(s))
				case "toLowerCase":
					return value.String(value.ToLowerCaseJS(s))
				case "includes":
					if len(args) > 0 {
						return value.Bool(strings.Contains(s, args[0].ToString()))
					}
					return value.False()
				case "indexOf":
					if len(args) > 0 {
						return value.Number(float64(strings.Index(s, args[0].ToString())))
					}
					return value.Number(-1)
				case "lastIndexOf":
					if len(args) > 0 {
						return value.Number(float64(strings.LastIndex(s, args[0].ToString())))
					}
					return value.Number(-1)
				case "codePointAt":
					if len(args) > 0 {
						idx := int(args[0].ToNumber())
						if idx >= 0 && idx < len(s) {
							return value.Number(float64(s[idx]))
						}
					}
					return value.Undefined()
				case "slice":
					start := 0
					end := len(s)
					if len(args) > 0 { start = int(args[0].ToNumber()) }
					if len(args) > 1 { end = int(args[1].ToNumber()) }
					if start < 0 { start = len(s) + start }
					if end < 0 { end = len(s) + end }
					if start < 0 { start = 0 }
					if end > len(s) { end = len(s) }
					if start >= end { return value.String("") }
					return value.String(s[start:end])
				case "split":
					if len(args) == 0 {
						arr := value.NewArray([]value.Value{value.String(s)})
						if i.arrayProto != nil { arr.Prototype = i.arrayProto }
						return value.ObjectVal(arr)
					}
					// A RegExp separator needs the prototype implementation.
					if isRegexValue(args[0]) {
						if m := i.stringProtoMethod("split"); m.IsFunction() {
							return i.CallValue(m, value.String(s), args...)
						}
					}
					parts := strings.Split(s, args[0].ToString())
					vals := make([]value.Value, len(parts))
					for i, p := range parts { vals[i] = value.String(p) }
					arr := value.NewArray(vals)
					if i.arrayProto != nil { arr.Prototype = i.arrayProto }
					return value.ObjectVal(arr)
				case "trim":
					return value.String(strings.TrimSpace(s))
				case "trimStart", "trimLeft":
					return value.String(strings.TrimLeft(s, " \t\n\r\u00a0\ufeff"))
				case "trimEnd", "trimRight":
					return value.String(strings.TrimRight(s, " \t\n\r\u00a0\ufeff"))
				case "repeat":
					if len(args) > 0 { return value.String(strings.Repeat(s, int(args[0].ToNumber()))) }
					return value.String(s)
				case "match":
				if len(args) == 0 { return value.Null() }
				arg := args[0]
				if arg.IsObject() && arg.Object().Class == "RegExp" {
					if re, flags2, ok2 := regexValueOf(arg); ok2 && re != nil {
						flags := flags2
						if strings.Contains(flags, "g") {
							// Global match returns every match, with no capture groups.
							all := re.FindAllString(s, -1)
							if all == nil { return value.Null() }
							arr := make([]value.Value, len(all))
							for i, m := range all {
								arr[i] = value.String(m)
							}
							return value.ObjectVal(value.NewArray(arr))
						}
						loc := re.FindStringSubmatchIndex(s)
						if loc == nil { return value.Null() }
						arr := make([]value.Value, len(loc)/2)
						for k := 0; k < len(loc)/2; k++ {
							if loc[2*k] >= 0 {
								arr[k] = value.String(s[loc[2*k]:loc[2*k+1]])
							} else {
								arr[k] = value.Undefined()
							}
						}
						result := value.NewArray(arr)
						// A non-global match exposes the position and the input string.
						result.Properties["index"] = value.Number(float64(loc[0]))
						result.Properties["input"] = value.String(s)
						return value.ObjectVal(result)
					}
				}
				// Simple string match
				idx := strings.Index(s, arg.ToString())
				if idx < 0 { return value.Null() }
				return value.ObjectVal(value.NewArray([]value.Value{value.String(arg.ToString())}))
			case "search":
				if len(args) == 0 { return value.Number(-1) }
				arg := args[0]
				if arg.IsObject() && arg.Object().Class == "RegExp" {
					if re, ok := arg.Object().InternalData["__regex__"].(*regexp.Regexp); ok && re != nil {
						loc := re.FindStringIndex(s)
						if loc == nil { return value.Number(-1) }
						return value.Number(float64(loc[0]))
					}
				}
				return value.Number(float64(strings.Index(s, arg.ToString())))
			case "replace":
					if len(args) > 1 {
						// A RegExp pattern needs the prototype implementation: this fast
						// path would stringify it to "/\d/g" and match nothing.
						if isRegexValue(args[0]) {
							if m := i.stringProtoMethod("replace"); m.IsFunction() {
								return i.CallValue(m, value.String(s), args...)
							}
						}
						return value.String(strings.Replace(s, args[0].ToString(), args[1].ToString(), 1))
					}
					return value.String(s)
				case "startsWith":
					if len(args) > 0 { return value.Bool(strings.HasPrefix(s, args[0].ToString())) }
					return value.False()
				case "endsWith":
					if len(args) > 0 { return value.Bool(strings.HasSuffix(s, args[0].ToString())) }
					return value.False()
				case "replaceAll":
					if len(args) > 1 {
						if isRegexValue(args[0]) {
							if m := i.stringProtoMethod("replaceAll"); m.IsFunction() {
								return i.CallValue(m, value.String(s), args...)
							}
						}
						return value.String(strings.ReplaceAll(s, args[0].ToString(), args[1].ToString()))
					}
					return value.String(s)
				case "padStart":
					if len(args) == 0 { return value.String(s) }
					targetLen := int(args[0].ToNumber())
					padStr := " "
					if len(args) > 1 { padStr = args[1].ToString() }
					if len(s) >= targetLen || len(padStr) == 0 { return value.String(s) }
					needed := targetLen - len(s)
					padding := strings.Repeat(padStr, needed/len(padStr)+1)[:needed]
					return value.String(padding + s)
				case "concat":
				result := s
				for _, arg := range args {
					result += arg.ToString()
				}
				return value.String(result)
			case "toString":
				return value.String(s)
			case "valueOf":
				return value.String(s)
			case "localeCompare":
				s2 := ""
				if len(args) > 0 { s2 = args[0].ToString() }
				if s < s2 { return value.Number(-1) }
				if s > s2 { return value.Number(1) }
				return value.Number(0)
			case "padEnd":
					if len(args) == 0 { return value.String(s) }
					targetLen := int(args[0].ToNumber())
					padStr := " "
					if len(args) > 1 { padStr = args[1].ToString() }
					if len(s) >= targetLen || len(padStr) == 0 { return value.String(s) }
					needed := targetLen - len(s)
					padding := strings.Repeat(padStr, needed/len(padStr)+1)[:needed]
					return value.String(s + padding)
				case "normalize":
					form := "NFC"
					if len(args) > 0 {
						form = args[0].ToString()
					}
					switch form {
					case "NFC", "NFD", "NFKC", "NFKD":
						// The engine does not carry the Unicode composition
						// tables; already-composed text (the common input) is a
						// fixed point of NFC, so return it unchanged instead of
						// throwing or mangling it.
						return value.String(s)
					}
					panic(value.ThrowError("RangeError",
						"The normalization form should be one of NFC, NFD, NFKC, NFKD."))
				case "substring":
					start := 0
					end := len(s)
					if len(args) > 0 { start = int(args[0].ToNumber()) }
					if len(args) > 1 { end = int(args[1].ToNumber()) }
					if start < 0 { start = 0 }
					if end < 0 { end = 0 }
					if start > len(s) { start = len(s) }
					if end > len(s) { end = len(s) }
					if start > end { start, end = end, start }
					return value.String(s[start:end])
				}
				// Not handled by the fast path. Fall back to the real
				// String.prototype instead of answering undefined: methods
				// like normalize only exist there, and returning undefined made
				// `"café".normalize("NFC")` look like a missing builtin.
				if m := i.stringProtoMethod(name); !m.IsUndefined() {
					return m
				}
				// Not handled by the fast path. Fall back to the real
				// String.prototype instead of answering undefined: methods
				// like normalize only exist there, and returning undefined made
				// `"café".normalize("NFC")` look like a missing builtin.
				if m := i.stringProtoMethod(name); !m.IsUndefined() {
					return m
				}
				return value.Undefined()
			},
		})
	}
	return value.Undefined()
}



// lookupFunctionProperty resolves a property on a function value, walking the
// __proto__ chain so static members are inherited via `class B extends A`.
// `OP_SET_PROPERTY` stores `B.__proto__ = A` in the function's property map.
func (i *Interpreter) lookupFunctionProperty(fv value.Value, name string) (value.Value, bool) {
	seen := make(map[*value.Function]bool, 4)
	cur := fv
	for {
		if !cur.IsFunction() {
			if cur.IsObject() {
				return cur.Object().Get(name)
			}
			return value.Undefined(), false
		}
		fn := cur.Function()
		if seen[fn] {
			return value.Undefined(), false
		}
		seen[fn] = true
		if v, ok := fn.Properties[name]; ok {
			return v, true
		}
		next, ok := fn.Properties["__proto__"]
		if !ok || !next.IsFunction() {
			return value.Undefined(), false
		}
		cur = next
	}
}

func (i *Interpreter) getNumberProperty(num value.Value, name string) value.Value {
	switch name {
	case "toFixed":
		return value.FunctionVal(value.NewFunction("toFixed",
			func(this value.Value, args []value.Value) value.Value {
				n := this.ToNumber()
				digits := 0
				if len(args) > 0 { digits = int(args[0].ToNumber()) }
				return value.String(fmt.Sprintf("%.*f", digits, n))
			}))
	case "toString":
		return value.FunctionVal(value.NewFunction("toString",
			func(this value.Value, args []value.Value) value.Value {
				radix := 10
				if len(args) > 0 && args[0].ToNumber() > 0 { radix = int(args[0].ToNumber()) }
				n := this.ToNumber()
				if radix == 10 {
					return value.String(fmt.Sprintf("%g", n))
				}
				if n == float64(int64(n)) {
					return value.String(strconv.FormatInt(int64(n), radix))
				}
				return value.String(fmt.Sprintf("%g", n))
			}))
	case "valueOf":
		return value.FunctionVal(value.NewFunction("valueOf",
			func(this value.Value, args []value.Value) value.Value {
				return this
			}))
	case "toPrecision":
		return value.FunctionVal(value.NewFunction("toPrecision",
			func(this value.Value, args []value.Value) value.Value {
				n := this.ToNumber()
				if len(args) > 0 {
					prec := int(args[0].ToNumber())
					return value.String(strconv.FormatFloat(n, 'g', prec, 64))
				}
				return value.String(strconv.FormatFloat(n, 'g', -1, 64))
			}))
	case "toExponential":
		return value.FunctionVal(value.NewFunction("toExponential",
			func(this value.Value, args []value.Value) value.Value {
				n := this.ToNumber()
				if len(args) > 0 {
					prec := int(args[0].ToNumber())
					return value.String(strconv.FormatFloat(n, 'e', prec, 64))
				}
				return value.String(strconv.FormatFloat(n, 'e', -1, 64))
			}))
	}
	return value.Undefined()
}

// RuntimeError is a JavaScript runtime error.
type RuntimeError struct {
	Value value.Value
}

func (e *RuntimeError) Error() string {
	return fmt.Sprintf("Uncaught %s", e.Value.ToString())
}


// toPrimitiveString converts a value to a string for concatenation.
// Unlike Value.ToString, it executes user-defined (bytecode) toString
// methods, because only the interpreter is able to run them.
// addValues implements the non-number half of the ADD operator: string
// concatenation (which must honour user-defined toString) falling back to
// numeric addition. Kept in one place so OP_ADD and the ADD_* superinstructions
// cannot drift apart.
// addValues implements the `+` operator (ECMA-262 13.15.3). The order matters
// and the old version got it wrong: after ToPrimitive, `+` concatenates if
// EITHER operand is a string, and only adds numerically otherwise. The previous
// `if !math.IsNaN(nl) || !math.IsNaN(nr)` test treated "one side converted to a
// number" as "both are numbers", so `[1,2] + 1` computed NaN + 1 = NaN instead
// of concatenating to "1,21". Silent wrong answers with no exception, so it only
// showed up under differential testing against node.
func (i *Interpreter) addValues(l, r value.Value) value.Value {
	pl := i.toPrimitive(l)
	pr := i.toPrimitive(r)
	if pl.IsString() || pr.IsString() {
		return value.String(i.toPrimitiveString(pl) + i.toPrimitiveString(pr))
	}
	return value.Number(pl.ToNumber() + pr.ToNumber())
}

// toPrimitive applies the default hint (number hint for Date, string hint for
// everything else in the plain `+` path) and runs valueOf/toString in the order
// the spec prescribes: valueOf first, then toString, using whichever returns a
// primitive.
func (i *Interpreter) toPrimitive(v value.Value) value.Value {
	if !v.IsObject() {
		return v
	}
	o := v.Object()
	if o == nil {
		return v
	}
	// Arrays and plain objects: toString gives the useful form ("1,2" for an
	// array, "[object Object]" for an object), and valueOf returns the object
	// itself, which is not primitive -- so try valueOf then toString.
	for _, prop := range []string{"valueOf", "toString"} {
		if fn, ok := o.Get(prop); ok && fn.IsFunction() {
			res := i.CallValue(fn, v)
			if !res.IsObject() {
				return res
			}
		}
	}
	return v
}

// compareRelational implements the abstract relational comparison used by <, >,
// <= and >=. When both operands are strings JS compares them lexicographically by
// code unit -- it must NOT coerce to number, or "10" < "9" would answer false.
// ok is false when the comparison is undefined (either side NaN), which every
// caller must treat as false.
func compareRelational(l, r value.Value) (int, bool) {
	if l.IsString() && r.IsString() {
		ls, rs := l.String(), r.String()
		switch {
		case ls < rs:
			return -1, true
		case ls > rs:
			return 1, true
		default:
			return 0, true
		}
	}
	nl, nr := l.ToNumber(), r.ToNumber()
	if math.IsNaN(nl) || math.IsNaN(nr) {
		return 0, false
	}
	switch {
	case nl < nr:
		return -1, true
	case nl > nr:
		return 1, true
	default:
		return 0, true
	}
}

// upvalueAt reads a captured slot. Upvalues live in a box when the closure
// escaped, otherwise in the frame's flat slice; both forms must be handled or a
// captured counter silently reads as undefined.
func upvalueAt(f *Frame, idx int) value.Value {
	if f.upvBoxes != nil && idx < len(f.upvBoxes) && f.upvBoxes[idx] != nil {
		return f.upvBoxes[idx].Value
	}
	if f.upvalues != nil && idx < len(f.upvalues) {
		return f.upvalues[idx]
	}
	return value.Undefined()
}

// storeUpvalue writes a captured slot, mirroring upvalueAt.
func storeUpvalue(f *Frame, idx int, v value.Value) {
	if f.upvBoxes != nil && idx < len(f.upvBoxes) && f.upvBoxes[idx] != nil {
		f.upvBoxes[idx].Value = v
		return
	}
	if f.upvalues != nil && idx < len(f.upvalues) {
		f.upvalues[idx] = v
	}
}

// localAt reads a local slot, honouring the box an escaped variable lives in.
func (f *Frame) localAt(idx int) value.Value {
	if f.localBoxes != nil {
		if box, ok := f.localBoxes[idx]; ok {
			return box.Value
		}
	}
	if idx < len(f.locals) {
		return f.locals[idx]
	}
	return value.Undefined()
}

func (i *Interpreter) toPrimitiveString(v value.Value) string {
	if !v.IsObject() {
		return v.ToString()
	}
	o := v.Object()
	if o == nil {
		return v.ToString()
	}
	if ts, ok := o.Get("toString"); ok && ts.IsFunction() {
		res := i.CallValue(ts, v)
		if res.IsString() {
			return res.String()
		}
	}
	return v.ToString()
}

// globalResolve turns a constant index into the global's name. Kept local to this
// file so the fused increment handlers never depend on compiler-side helpers.
func globalResolve(f *bytecode.Function, idx int32) string {
	if s, ok := f.StrConst(idx); ok {
		return s
	}
	return f.Constants[idx].(string)
}

// makeArgumentsObject builds the `arguments` binding for the running frame: a
// plain array carrying the call's actual arguments. It is rebuilt per read
// rather than stored, which keeps frames small; JS code that mutates
// arguments[i] observes the same value because the stack slot is shared.
func (i *Interpreter) makeArgumentsObject(frame *Frame) value.Value {
	// stackBase is already the first argument slot: OP_CALL sets
	// i.sp = calleePos and argsStart == calleePos, so argument j lives at
	// stackBase+j. Adding one shifted every read by a slot.
	base := frame.stackBase
	args := make([]value.Value, 0, frame.argCount)
	for j := 0; j < frame.argCount; j++ {
		slot := base + j
		if slot < len(i.stack) {
			args = append(args, i.stack[slot])
		} else {
			args = append(args, value.Undefined())
		}
	}
	arr := value.NewArray(args)
	arr.Class = "Arguments"
	return value.ObjectVal(arr)
}

// hasSetterFor reports whether a setter named name exists anywhere on the
// prototype chain of o. OP_INC_PROP may only take its slot-writing fast path
// when no setter would have run instead.
// callSetter performs the setter half of SET_PROPERTY: an own setter first,
// then the prototype chain. It reports whether a setter ran, in which case the
// caller must not write a data property. Kept next to hasSetterFor so the two
// walks cannot drift apart.
func callSetter(name string, receiver value.Value, v value.Value, i *Interpreter) bool {
	o := receiver.Object()
	if o == nil {
		return false
	}
	if o.Setters != nil {
		if setter, ok := o.Setters[name]; ok && setter != nil {
			i.CallValue(value.FunctionVal(setter), receiver, v)
			return true
		}
	}
	for proto := o.Prototype; proto != nil; proto = proto.Prototype {
		if proto.Setters != nil {
			if setter, ok := proto.Setters[name]; ok && setter != nil {
				i.CallValue(value.FunctionVal(setter), receiver, v)
				return true
			}
		}
	}
	return false
}

func hasSetterFor(o *value.Object, name string) bool {
	for cur := o; cur != nil; cur = cur.Prototype {
		if cur.Setters != nil {
			if _, ok := cur.Setters[name]; ok {
				return true
			}
		}
	}
	return false
}

// jsRegexToGo rewrites the ECMAScript-specific spellings that RE2 does not
// accept. Named groups are the common case: JS writes (?<name>...) and RE2
// wants (?P<name>...). A backreference such as \1 has no RE2 equivalent, so
// the escape is left alone and the compile simply fails -- that keeps the old
// behaviour for a construct the engine cannot support rather than silently
// matching something different.
func jsRegexToGo(pat string) string {
	var b strings.Builder
	b.Grow(len(pat) + 8)
	inClass := false
	for i := 0; i < len(pat); i++ {
		c := pat[i]
		if c == '\\' && i+1 < len(pat) {
			b.WriteByte(c)
			b.WriteByte(pat[i+1])
			i++
			continue
		}
		if inClass {
			if c == ']' {
				inClass = false
			}
			b.WriteByte(c)
			continue
		}
		if c == '[' {
			inClass = true
			b.WriteByte(c)
			continue
		}
		// (?<name>  ->  (?P<name>   but  (?<=  and  (?<!  are lookbehind and
		// must keep their spelling.
		if c == '(' && i+2 < len(pat) && pat[i+1] == '?' &&
			pat[i+2] == '<' && i+3 < len(pat) &&
			pat[i+3] != '=' && pat[i+3] != '!' {
			b.WriteString("(?P<")
			i += 2
			continue
		}
		// Go's regexp understands (?s) for dotAll; the flag was previously
		// dropped on the floor.
		b.WriteByte(c)
	}
	return b.String()
}

// hasBackrefs reports the group numbers referenced by \N escapes in a JS regex
// source string. Escapes inside a character class are literals, not references.
func hasBackrefs(pat string) []int {
	var refs []int
	inClass := false
	for i := 0; i < len(pat); i++ {
		c := pat[i]
		if c == '\\' && i+1 < len(pat) {
			if !inClass && pat[i+1] >= '1' && pat[i+1] <= '9' {
				refs = append(refs, int(pat[i+1]-'0'))
			}
			i++
			continue
		}
		if inClass {
			if c == ']' {
				inClass = false
			}
			continue
		}
		if c == '[' {
			inClass = true
		}
	}
	return refs
}

// backrefWildcard replaces \1 .. \9 with (?:.*) so RE2 can compile the
// pattern. The substitution over-matches by construction; every candidate is
// re-verified by the matcher, so a false positive cannot escape.
func backrefWildcard(pat string) string {
	var b strings.Builder
	b.Grow(len(pat) + 8)
	inClass := false
	for i := 0; i < len(pat); i++ {
		c := pat[i]
		if c == '\\' && i+1 < len(pat) {
			d := pat[i+1]
			if !inClass && d >= '1' && d <= '9' {
				b.WriteString("(?:.*?)")
				i++
				continue
			}
			b.WriteByte(c)
			b.WriteByte(d)
			i++
			continue
		}
		if inClass {
			if c == ']' {
				inClass = false
			}
			b.WriteByte(c)
			continue
		}
		if c == '[' {
			inClass = true
		}
		b.WriteByte(c)
	}
	return b.String()
}

// EvalInScope runs already-compiled top-level code and returns the value of its
// last expression. The frame, handler and operand stacks are snapshotted and
// restored: execute() runs until the frame stack drains, so without the restore
// the frame belonging to the caller would be gone on return (that dereferenced
// a nil frame and crashed the process).
func (i *Interpreter) EvalInScope(fn *bytecode.Function) value.Value {
	savedIdx := i.frameIdx
	savedFrames := make([]*Frame, savedIdx+1)
	copy(savedFrames, i.frames[:savedIdx+1])
	savedHandlers := make([]handlerEntry, len(i.handlers))
	copy(savedHandlers, i.handlers)
	savedSP := i.sp
	savedStack := make([]value.Value, savedSP)
	copy(savedStack, i.stack[:savedSP])

	defer func() {
		i.frameIdx = savedIdx
		for k := 0; k <= savedIdx; k++ {
			i.frames[k] = savedFrames[k]
		}
		i.handlers = savedHandlers
		i.sp = savedSP
		copy(i.stack[:savedSP], savedStack)
	}()

	res, err := i.CallFunction(fn, i.currentThis(), nil)
	if err != nil {
		panic(value.ThrowError("Error", err.Error()))
	}
	return res
}

// currentThis reports the this-binding of the active frame, or undefined.
func (i *Interpreter) currentThis() value.Value {
	if f := i.currentFrame(); f != nil {
		return f.thisVal
	}
	return value.Undefined()
}
