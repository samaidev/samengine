package bytecode

import "fmt"

// Opcode represents a single bytecode operation.
type Opcode uint8

const (
	// Stack operations
	OP_PUSH_UNDEFINED Opcode = iota
	OP_PUSH_NULL
	OP_PUSH_TRUE
	OP_PUSH_FALSE
	OP_PUSH_FLOAT   // operand: float64 constant index
	OP_PUSH_INT     // operand: int32 immediate
	OP_PUSH_STRING  // operand: string constant index
	OP_PUSH_FUNC    // operand: function index
	OP_POP
	OP_DUP
	OP_SWAP

	// Variables
	OP_LOAD_LOCAL   // operand: local slot
	OP_STORE_LOCAL  // operand: local slot
	OP_LOAD_GLOBAL  // operand: name index
	OP_STORE_GLOBAL // operand: name index
	OP_LOAD_NAME    // operand: name index (scope-chain lookup)
	OP_LOAD_UPVALUE  // operand: upvalue index
	OP_STORE_UPVALUE // operand: upvalue index

	// Arithmetic
	OP_ADD
	OP_SUB
	OP_MUL
	OP_DIV
	OP_MOD
	OP_EXP
	OP_NEG
	OP_POS

	// Bitwise
	OP_BITAND
	OP_BITOR
	OP_BITXOR
	OP_BITNOT
	OP_SHL
	OP_SHR
	OP_USHR

	// Comparison
	OP_EQ
	OP_NEQ
	OP_SEQ
	OP_SNEQ
	OP_LT
	OP_GT
	OP_LTE
	OP_GTE

	// Logical
	OP_NOT
	OP_AND  // short-circuit: jump if falsy
	OP_OR   // short-circuit: jump if truthy
	OP_NULLISH // ?? operator

	// Control flow
	OP_JUMP          // operand: instruction index
	OP_JUMP_IF_TRUE  // operand: instruction index
	OP_JUMP_IF_FALSE // operand: instruction index
	OP_JUMP_IF_NULL  // operand: instruction index (for ??)
	OP_LOOP

	// Function calls
	OP_CALL          // operand: arg count
	OP_CALL_METHOD
	OP_JUMP_IF_NOT_UNDEF
	OP_REST_COLLECT   // operand: arg count, method name index
	OP_NEW           // operand: arg count
	OP_RETURN
	OP_RETURN_UNDEF

	// Objects
	OP_NEW_OBJECT
	OP_NEW_ARRAY    // operand: element count
	OP_GET_PROPERTY  // operand: property name index (or stack)
	OP_SET_PROPERTY  // operand: property name index (or stack)
	OP_INIT_PROP     // operand: property name index; fresh-literal fast path
	OP_GET_ELEMENT   // computed property
	OP_SET_ELEMENT   // computed property
	OP_DELETE_PROP
	OP_DELETE_ELEMENT // delete obj[key] (key on stack)

	// Increment/Decrement
	OP_INC
	OP_DEC

	// Iteration
	OP_FOR_IN_SETUP
	OP_FOR_IN_NEXT
	OP_FOR_OF_NEXT
	OP_SPREAD          // spread an iterable into the stack
	OP_GET_KEYS        // get object keys as array
	OP_ARRAY_PUSH      // push value to array on stack

	// Exception handling
	OP_THROW
	OP_ENTER_TRY     // operand: catch handler index
	OP_EXIT_TRY
	OP_ENTER_CATCH
	OP_PUSH_HANDLER  // operand: catch jump target
	OP_POP_HANDLER

	// Type checks / conversions
	OP_TYPEOF
	OP_INSTANCEOF
	OP_IN

	// This
	OP_PUSH_THIS
	OP_PUSH_NEW_TARGET

	// Misc
	OP_DEBUGGER
	OP_NOP
	OP_HALT

	// Modules (ESM)
	OP_IMPORT       // operand: module source index — pushes module namespace object
	OP_IMPORT_SPEC  // operand: specifier index — pushes specific export
	OP_EXPORT       // operand: name index — exports top of stack
	OP_EXPORT_DEFAULT // exports top of stack as default
	OP_EXPORT_NAMESPACE // operand: name index — exports all as namespace

	// Generators
	OP_YIELD          // yield value (on stack)
	OP_YIELD_DELEGATE // yield* iterable (on stack)
	OP_GENERATOR_RESUME   // resume generator (operand: jump target after resume)
	OP_JUMP_IF_NOT_NULLISH // if top of stack is NOT null/undefined, pop and jump (for ?.)
	OP_SPREAD_OBJECT   // spread object properties: pops [src, dst], copies props from src to dst, pushes dst
	OP_AWAIT           // await: pops promise, pushes resolved value (synchronous)

	OP_DEFINE_GETTER    // define getter: pops [fn, obj], stores getter with string operand as key
	OP_DEFINE_SETTER    // define setter: pops [fn, obj], stores setter with string operand as key
	OP_NEW_REGEX
	OP_ARRAY_SLICE  // destructuring rest: pops [start, arr], pushes arr.slice(start)        // create RegExp from string constant (operand: string index)
	OP_OBJECT_REST // object destructuring rest: pops [excludedKeysObj, src], pushes copy without those keys

	// Superinstructions. Appended last on purpose: opcode values are baked into
	// OpcodeNames below and into saved bytecode, so existing instructions must
	// keep their numbers. These fuse sequences the compiler emits in every hot
	// loop; each does exactly the work of the sequence it replaces.
	OP_ADD_LOCAL_LOCAL   // push locals[a] + locals[b]   (fuses LOAD_LOCAL a; LOAD_LOCAL b; ADD)
	OP_ADD_GLOBAL_LOCAL  // push globals[a] + locals[b]  (fuses LOAD_GLOBAL a; LOAD_LOCAL b; ADD)
	OP_MUL_INT           // push popped * operand       (fuses PUSH_INT n; MUL)
	OP_ADD_INT           // push popped + operand       (fuses PUSH_INT n; ADD)
	OP_SUB_INT           // push operand - popped       (fuses PUSH_INT n; SUB)
	OP_STORE_GLOBAL_KEEP // globals[a] = peek()         (fuses DUP; STORE_GLOBAL a; POP)
	OP_INC_LOCAL         // locals[a] += 1              (fuses LOAD_LOCAL a; DUP; INC; STORE_LOCAL a; POP)
	OP_STORE_LOCAL_KEEP  // locals[a] = peek()          (fuses DUP; STORE_LOCAL a; POP)
	OP_ADD_GLOBAL_GLOBAL // push globals[a] + globals[b] (fuses LOAD_GLOBAL a; LOAD_GLOBAL b; ADD)
	OP_LT_LOCAL_INT      // push locals[a] < operand    (fuses LOAD_LOCAL a; PUSH_INT n; LT)
	// OP_FRESH_LOOP_BINDING gives the loop variables named in the operand mask
	// a new binding for the iteration about to run. ECMA-262 creates a fresh
	// environment record per iteration, so closures made in the body each
	// capture their own value; `var` deliberately shares one binding.
	OP_FRESH_LOOP_BINDING

	// Fused local-vs-immediate comparisons. Operand high 16 = immediate n,
	// low 16 = local slot. Loops written `i < n`, `i > 0`, `i <= n-1` and
	// `i >= 0` all compile to LOAD_LOCAL + PUSH_INT + compare, so each of the
	// four operators gets the treatment LT_LOCAL_INT already had.
	OP_GT_LOCAL_INT  // push locals[a] > n   (fuses LOAD_LOCAL a; PUSH_INT n; GT)
	OP_GTE_LOCAL_INT // push locals[a] >= n  (fuses LOAD_LOCAL a; PUSH_INT n; GTE)
	OP_LTE_LOCAL_INT // push locals[a] <= n  (fuses LOAD_LOCAL a; PUSH_INT n; LTE)

	// Fused increment/decrement in place. The DEC halves were missing: `--i`
	// still expanded to LOAD; DUP; DEC; STORE; POP, five dispatches for one add.
	OP_INC_UPVALUE // upvalue[a] += 1  (fuses LOAD_UPVALUE a; DUP; INC; STORE_UPVALUE a; POP)
	OP_DEC_LOCAL   // locals[a] -= 1   (fuses LOAD_LOCAL a; DUP; DEC; STORE_LOCAL a; POP)
	OP_DEC_UPVALUE // upvalue[a] -= 1  (fuses LOAD_UPVALUE a; DUP; DEC; STORE_UPVALUE a; POP)

	// Postfix forms. `n++` used as a *value* compiles without a trailing POP:
	// LOAD a; DUP; INC; STORE a leaves the pre-increment value on the stack.
	// These fuse that shape and push the old value back, which is the whole
	// point of postfix.
	OP_INC_LOCAL_POST   // push locals[a], then locals[a] += 1   (fuses LOAD_LOCAL a; DUP; INC; STORE_LOCAL a)
	OP_DEC_LOCAL_POST   // push locals[a], then locals[a] -= 1   (fuses LOAD_LOCAL a; DUP; DEC; STORE_LOCAL a)
	OP_INC_UPVALUE_POST // push upvalue[a], then upvalue[a] += 1 (fuses LOAD_UPVALUE a; DUP; INC; STORE_UPVALUE a)
	OP_DEC_UPVALUE_POST // push upvalue[a], then upvalue[a] -= 1 (fuses LOAD_UPVALUE a; DUP; DEC; STORE_UPVALUE a)

	// Prefix forms. `++n` used as a value compiles to LOAD; INC; DUP; STORE --
	// note INC comes *before* DUP, because prefix returns the new value and the
	// DUP preserves it for the store. All four are 4 instructions -> 1.
	OP_INC_LOCAL_PRE   // locals[a] += 1, push new   (fuses LOAD_LOCAL a; INC; DUP; STORE_LOCAL a)
	OP_DEC_LOCAL_PRE   // locals[a] -= 1, push new   (fuses LOAD_LOCAL a; DEC; DUP; STORE_LOCAL a)
	OP_INC_UPVALUE_PRE // upvalue[a] += 1, push new  (fuses LOAD_UPVALUE a; INC; DUP; STORE_UPVALUE a)
	OP_DEC_UPVALUE_PRE // upvalue[a] -= 1, push new  (fuses LOAD_UPVALUE a; DEC; DUP; STORE_UPVALUE a)

	// Global increments. Every `g++` at top level or on a module-level binding
	// went through the generic LOAD_GLOBAL/DUP/INC/STORE_GLOBAL path because
	// only the local and upvalue forms had fusions.
	OP_INC_GLOBAL_POST // push globals[g], then globals[g] += 1 (fuses LOAD_GLOBAL g; DUP; INC; STORE_GLOBAL g)
	OP_INC_GLOBAL_PRE  // globals[g] += 1, push new          (fuses LOAD_GLOBAL g; INC; DUP; STORE_GLOBAL g)
	OP_DEC_GLOBAL_POST // push globals[g], then globals[g] -= 1 (fuses LOAD_GLOBAL g; DUP; DEC; STORE_GLOBAL g)
	OP_DEC_GLOBAL_PRE  // globals[g] -= 1, push new          (fuses LOAD_GLOBAL g; DEC; DUP; STORE_GLOBAL g)

	// Property post-increment used as a statement.
	//
	// `o.p++;` compiles to ten instructions that shuffle the old value
	// through a scratch local: LOAD_LOCAL o; GET_PROPERTY c; STORE_LOCAL t;
	// LOAD_LOCAL o; LOAD_LOCAL t; INC; SET_PROPERTY c; POP; LOAD_LOCAL t; POP.
	// The fused opcode replaces all ten and leaves the stack untouched.
	// Operand packs the object slot in the low 16 bits and the property
	// constant index in the high 16 bits.
	OP_INC_PROP

	// OP_<op>_PROP_IMM -- fused `o.p <op>= <small int>`.
	//
	// The unfused form is LOAD_LOCAL o; DUP; GET_PROPERTY c; <OP>_INT imm;
	// SET_PROPERTY c; POP -- six instructions that touch the operand stack
	// four times. The fused opcode replaces all six and leaves the stack
	// untouched.
	//
	// Operand packs the object slot in the low 16 bits and the property
	// constant index in the high 16 bits; the immediate lives in the
	// constant pool at index Constants[propIdx].(int32).
	OP_ADD_PROP_IMM
	OP_SUB_PROP_IMM
	OP_MUL_PROP_IMM

	// OP_SUPER_FORWARD calls this derived constructor's parent, forwarding the
	// current frame's own arguments verbatim. Emitted only by an implicit
	// derived constructor (class B extends A {}), which the spec defines as
	// constructor(...args) { super(...args); }. It cannot use OP_CALL_METHOD -1:
	// that form reads an explicit args array off the stack, so the parent ctor
	// was handed undefined instead of the values passed to new.
	// operand: local slot holding the parent constructor
	OP_SUPER_FORWARD

	// OP_GET_PRIVATE reads a private field with a brand check.
	//
	// Private fields are stored under a per-class mangled key
	// (#<classID>:<name>), so an object that does not belong to the class
	// simply has no such key. Plain OP_GET_PROPERTY therefore answered
	// undefined, whereas the spec requires a TypeError ("Cannot read private
	// member #x from an object whose class did not declare it") — that is the
	// brand check, and it is what makes `other.#x` fail from a sibling
	// instance. This opcode performs the read and throws when the key is
	// absent. It pops [obj] and pushes the value.
	// operand: property name index in the constant pool
	OP_GET_PRIVATE

	// OP_PUSH_TDZ pushes the temporal-dead-zone sentinel.
	//
	// Lexical declarations (let / const / class) are hoisted to the top of
	// their block but stay uninitialised until the declaration is evaluated;
	// reading one in that window is a ReferenceError. The compiler emits this
	// opcode as the prologue initialiser for every such slot, and any read
	// that finds the sentinel still in place raises the error.
	// No operands.
	OP_PUSH_TDZ
)
// OpcodeNames maps an opcode to its Go constant name. Disassemblers and
// debugging output use it; the interpreter does not.
var OpcodeNames = [256]string{
	OP_PUSH_UNDEFINED: "OP_PUSH_UNDEFINED",
	OP_PUSH_NULL: "OP_PUSH_NULL",
	OP_PUSH_TRUE: "OP_PUSH_TRUE",
	OP_PUSH_FALSE: "OP_PUSH_FALSE",
	OP_PUSH_FLOAT: "OP_PUSH_FLOAT",
	OP_PUSH_INT: "OP_PUSH_INT",
	OP_PUSH_STRING: "OP_PUSH_STRING",
	OP_PUSH_FUNC: "OP_PUSH_FUNC",
	OP_POP: "OP_POP",
	OP_DUP: "OP_DUP",
	OP_SWAP: "OP_SWAP",
	OP_LOAD_LOCAL: "OP_LOAD_LOCAL",
	OP_STORE_LOCAL: "OP_STORE_LOCAL",
	OP_LOAD_GLOBAL: "OP_LOAD_GLOBAL",
	OP_STORE_GLOBAL: "OP_STORE_GLOBAL",
	OP_LOAD_NAME: "OP_LOAD_NAME",
	OP_LOAD_UPVALUE: "OP_LOAD_UPVALUE",
	OP_STORE_UPVALUE: "OP_STORE_UPVALUE",
	OP_ADD: "OP_ADD",
	OP_SUB: "OP_SUB",
	OP_MUL: "OP_MUL",
	OP_DIV: "OP_DIV",
	OP_MOD: "OP_MOD",
	OP_EXP: "OP_EXP",
	OP_NEG: "OP_NEG",
	OP_POS: "OP_POS",
	OP_BITAND: "OP_BITAND",
	OP_BITOR: "OP_BITOR",
	OP_BITXOR: "OP_BITXOR",
	OP_BITNOT: "OP_BITNOT",
	OP_SHL: "OP_SHL",
	OP_SHR: "OP_SHR",
	OP_USHR: "OP_USHR",
	OP_EQ: "OP_EQ",
	OP_NEQ: "OP_NEQ",
	OP_SEQ: "OP_SEQ",
	OP_SNEQ: "OP_SNEQ",
	OP_LT: "OP_LT",
	OP_GT: "OP_GT",
	OP_LTE: "OP_LTE",
	OP_GTE: "OP_GTE",
	OP_NOT: "OP_NOT",
	OP_AND: "OP_AND",
	OP_OR: "OP_OR",
	OP_NULLISH: "OP_NULLISH",
	OP_JUMP: "OP_JUMP",
	OP_JUMP_IF_TRUE: "OP_JUMP_IF_TRUE",
	OP_JUMP_IF_FALSE: "OP_JUMP_IF_FALSE",
	OP_JUMP_IF_NULL: "OP_JUMP_IF_NULL",
	OP_LOOP: "OP_LOOP",
	OP_CALL: "OP_CALL",
	OP_CALL_METHOD: "OP_CALL_METHOD",
	OP_SUPER_FORWARD: "OP_SUPER_FORWARD",
	OP_JUMP_IF_NOT_UNDEF: "OP_JUMP_IF_NOT_UNDEF",
	OP_REST_COLLECT: "OP_REST_COLLECT",
	OP_NEW: "OP_NEW",
	OP_RETURN: "OP_RETURN",
	OP_RETURN_UNDEF: "OP_RETURN_UNDEF",
	OP_NEW_OBJECT: "OP_NEW_OBJECT",
	OP_NEW_ARRAY: "OP_NEW_ARRAY",
	OP_GET_PROPERTY: "OP_GET_PROPERTY",
	OP_GET_PRIVATE:  "OP_GET_PRIVATE",
	OP_PUSH_TDZ:     "OP_PUSH_TDZ",
	OP_SET_PROPERTY: "OP_SET_PROPERTY",
	OP_INIT_PROP: "OP_INIT_PROP",
	OP_GET_ELEMENT: "OP_GET_ELEMENT",
	OP_SET_ELEMENT: "OP_SET_ELEMENT",
	OP_DELETE_PROP: "OP_DELETE_PROP",
	OP_DELETE_ELEMENT: "OP_DELETE_ELEMENT",
	OP_INC: "OP_INC",
	OP_DEC: "OP_DEC",
	OP_FOR_IN_SETUP: "OP_FOR_IN_SETUP",
	OP_FOR_IN_NEXT: "OP_FOR_IN_NEXT",
	OP_FOR_OF_NEXT: "OP_FOR_OF_NEXT",
	OP_SPREAD: "OP_SPREAD",
	OP_GET_KEYS: "OP_GET_KEYS",
	OP_ARRAY_PUSH: "OP_ARRAY_PUSH",
	OP_THROW: "OP_THROW",
	OP_ENTER_TRY: "OP_ENTER_TRY",
	OP_EXIT_TRY: "OP_EXIT_TRY",
	OP_ENTER_CATCH: "OP_ENTER_CATCH",
	OP_PUSH_HANDLER: "OP_PUSH_HANDLER",
	OP_POP_HANDLER: "OP_POP_HANDLER",
	OP_TYPEOF: "OP_TYPEOF",
	OP_INSTANCEOF: "OP_INSTANCEOF",
	OP_IN: "OP_IN",
	OP_PUSH_THIS: "OP_PUSH_THIS",
	OP_PUSH_NEW_TARGET: "OP_PUSH_NEW_TARGET",
	OP_DEBUGGER: "OP_DEBUGGER",
	OP_NOP: "OP_NOP",
	OP_HALT: "OP_HALT",
	OP_IMPORT: "OP_IMPORT",
	OP_IMPORT_SPEC: "OP_IMPORT_SPEC",
	OP_EXPORT: "OP_EXPORT",
	OP_EXPORT_DEFAULT: "OP_EXPORT_DEFAULT",
	OP_EXPORT_NAMESPACE: "OP_EXPORT_NAMESPACE",
	OP_YIELD: "OP_YIELD",
	OP_YIELD_DELEGATE: "OP_YIELD_DELEGATE",
	OP_GENERATOR_RESUME: "OP_GENERATOR_RESUME",
	OP_JUMP_IF_NOT_NULLISH: "OP_JUMP_IF_NOT_NULLISH",
	OP_SPREAD_OBJECT: "OP_SPREAD_OBJECT",
	OP_AWAIT: "OP_AWAIT",
	OP_DEFINE_GETTER: "OP_DEFINE_GETTER",
	OP_DEFINE_SETTER: "OP_DEFINE_SETTER",
	OP_NEW_REGEX: "OP_NEW_REGEX",
	OP_ARRAY_SLICE: "OP_ARRAY_SLICE",
	OP_OBJECT_REST: "OP_OBJECT_REST",
	OP_ADD_LOCAL_LOCAL: "OP_ADD_LOCAL_LOCAL",
	OP_ADD_GLOBAL_LOCAL: "OP_ADD_GLOBAL_LOCAL",
	OP_MUL_INT: "OP_MUL_INT",
	OP_ADD_INT: "OP_ADD_INT",
	OP_SUB_INT: "OP_SUB_INT",
	OP_STORE_GLOBAL_KEEP: "OP_STORE_GLOBAL_KEEP",
	OP_INC_LOCAL: "OP_INC_LOCAL",
	OP_ADD_GLOBAL_GLOBAL: "OP_ADD_GLOBAL_GLOBAL",
	OP_LT_LOCAL_INT: "OP_LT_LOCAL_INT",
	OP_GT_LOCAL_INT: "OP_GT_LOCAL_INT",
	OP_GTE_LOCAL_INT: "OP_GTE_LOCAL_INT",
	OP_LTE_LOCAL_INT: "OP_LTE_LOCAL_INT",
	OP_INC_UPVALUE: "OP_INC_UPVALUE",
	OP_DEC_LOCAL: "OP_DEC_LOCAL",
	OP_DEC_UPVALUE: "OP_DEC_UPVALUE",
	OP_INC_LOCAL_POST: "OP_INC_LOCAL_POST",
	OP_DEC_LOCAL_POST: "OP_DEC_LOCAL_POST",
	OP_INC_UPVALUE_POST: "OP_INC_UPVALUE_POST",
	OP_DEC_UPVALUE_POST: "OP_DEC_UPVALUE_POST",
	OP_INC_LOCAL_PRE: "OP_INC_LOCAL_PRE",
	OP_DEC_LOCAL_PRE: "OP_DEC_LOCAL_PRE",
	OP_INC_UPVALUE_PRE: "OP_INC_UPVALUE_PRE",
	OP_DEC_UPVALUE_PRE: "OP_DEC_UPVALUE_PRE",
	OP_INC_GLOBAL_POST: "OP_INC_GLOBAL_POST",
	OP_INC_GLOBAL_PRE: "OP_INC_GLOBAL_PRE",
	OP_DEC_GLOBAL_POST: "OP_DEC_GLOBAL_POST",
	OP_DEC_GLOBAL_PRE: "OP_DEC_GLOBAL_PRE",
	OP_INC_PROP: "OP_INC_PROP",
	OP_ADD_PROP_IMM: "OP_ADD_PROP_IMM",
	OP_SUB_PROP_IMM: "OP_SUB_PROP_IMM",
	OP_MUL_PROP_IMM: "OP_MUL_PROP_IMM",
	OP_STORE_LOCAL_KEEP:   "OP_STORE_LOCAL_KEEP",
	OP_FRESH_LOOP_BINDING: "OP_FRESH_LOOP_BINDING",
}


var opcodeNames = [...]string{
	OP_PUSH_UNDEFINED: "PUSH_UNDEFINED",
	OP_PUSH_NULL:      "PUSH_NULL",
	OP_PUSH_TRUE:      "PUSH_TRUE",
	OP_PUSH_FALSE:     "PUSH_FALSE",
	OP_PUSH_FLOAT:     "PUSH_FLOAT",
	OP_PUSH_INT:       "PUSH_INT",
	OP_PUSH_STRING:    "PUSH_STRING",
	OP_PUSH_FUNC:      "PUSH_FUNC",
	OP_POP:            "POP",
	OP_DUP:            "DUP",
	OP_SWAP:           "SWAP",
	OP_LOAD_LOCAL:     "LOAD_LOCAL",
	OP_STORE_LOCAL:    "STORE_LOCAL",
	OP_LOAD_GLOBAL:    "LOAD_GLOBAL",
	OP_STORE_GLOBAL:   "STORE_GLOBAL",
	OP_LOAD_NAME:      "LOAD_NAME",
	OP_LOAD_UPVALUE:   "LOAD_UPVALUE",
	OP_STORE_UPVALUE:  "STORE_UPVALUE",
	OP_ADD:            "ADD",
	OP_SUB:            "SUB",
	OP_MUL:            "MUL",
	OP_DIV:            "DIV",
	OP_MOD:            "MOD",
	OP_EXP:            "EXP",
	OP_NEG:            "NEG",
	OP_POS:            "POS",
	OP_BITAND:         "BITAND",
	OP_BITOR:          "BITOR",
	OP_BITXOR:         "BITXOR",
	OP_BITNOT:         "BITNOT",
	OP_SHL:            "SHL",
	OP_SHR:            "SHR",
	OP_USHR:           "USHR",
	OP_EQ:             "EQ",
	OP_NEQ:            "NEQ",
	OP_SEQ:            "SEQ",
	OP_SNEQ:           "SNEQ",
	OP_LT:             "LT",
	OP_GT:             "GT",
	OP_LTE:            "LTE",
	OP_GTE:            "GTE",
	OP_NOT:            "NOT",
	OP_AND:            "AND",
	OP_OR:             "OR",
	OP_NULLISH:        "NULLISH",
	OP_JUMP:           "JUMP",
	OP_JUMP_IF_TRUE:   "JUMP_IF_TRUE",
	OP_JUMP_IF_FALSE:  "JUMP_IF_FALSE",
	OP_JUMP_IF_NULL:   "JUMP_IF_NULL",
	OP_LOOP:           "LOOP",
	OP_CALL:            "CALL",
	OP_CALL_METHOD:     "CALL_METHOD",
	OP_SUPER_FORWARD: "SUPER_FORWARD",
	OP_JUMP_IF_NOT_UNDEF: "JUMP_IF_NOT_UNDEF",
	OP_REST_COLLECT:    "REST_COLLECT",
	OP_NEW:             "NEW",
	OP_RETURN:         "RETURN",
	OP_RETURN_UNDEF:   "RETURN_UNDEF",
	OP_NEW_OBJECT:     "NEW_OBJECT",
	OP_NEW_ARRAY:      "NEW_ARRAY",
	OP_GET_PROPERTY:   "GET_PROPERTY",
	OP_GET_PRIVATE:    "GET_PRIVATE",
	OP_PUSH_TDZ:       "PUSH_TDZ",
	OP_SET_PROPERTY:   "SET_PROPERTY",
	OP_INIT_PROP:      "INIT_PROP",
	OP_GET_ELEMENT:    "GET_ELEMENT",
	OP_SET_ELEMENT:    "SET_ELEMENT",
	OP_DELETE_PROP:    "DELETE_PROP",
	OP_DELETE_ELEMENT: "DELETE_ELEMENT",
	OP_INC:            "INC",
	OP_DEC:            "DEC",
	OP_FOR_IN_SETUP:   "FOR_IN_SETUP",
	OP_FOR_IN_NEXT:    "FOR_IN_NEXT",
	OP_FOR_OF_NEXT:    "FOR_OF_NEXT",
	OP_SPREAD:         "SPREAD",
	OP_GET_KEYS:       "GET_KEYS",
	OP_ARRAY_PUSH:     "ARRAY_PUSH",
	OP_THROW:          "THROW",
	OP_ENTER_TRY:      "ENTER_TRY",
	OP_EXIT_TRY:       "EXIT_TRY",
	OP_ENTER_CATCH:    "ENTER_CATCH",
	OP_PUSH_HANDLER:   "PUSH_HANDLER",
	OP_POP_HANDLER:    "POP_HANDLER",
	OP_TYPEOF:         "TYPEOF",
	OP_INSTANCEOF:     "INSTANCEOF",
	OP_IN:             "IN",
	OP_PUSH_THIS:      "PUSH_THIS",
	OP_PUSH_NEW_TARGET: "PUSH_NEW_TARGET",
	OP_DEBUGGER:       "DEBUGGER",
	OP_NOP:            "NOP",
	OP_HALT:           "HALT",
	OP_IMPORT:         "IMPORT",
	OP_IMPORT_SPEC:    "IMPORT_SPEC",
	OP_EXPORT:         "EXPORT",
	OP_EXPORT_DEFAULT: "EXPORT_DEFAULT",
	OP_EXPORT_NAMESPACE:  "EXPORT_NAMESPACE",
	OP_YIELD:            "YIELD",
	OP_YIELD_DELEGATE:   "YIELD_DELEGATE",
	OP_GENERATOR_RESUME:      "GENERATOR_RESUME",
	OP_JUMP_IF_NOT_NULLISH:   "JUMP_IF_NOT_NULLISH",
	OP_SPREAD_OBJECT:         "SPREAD_OBJECT",
	OP_AWAIT:                 "AWAIT",
	OP_DEFINE_GETTER:         "DEFINE_GETTER",
	OP_DEFINE_SETTER:         "DEFINE_SETTER",
	OP_NEW_REGEX:             "NEW_REGEX",
	OP_ARRAY_SLICE:           "ARRAY_SLICE",
	// Superinstructions (keyed so the entries do not depend on position).
	OP_ADD_LOCAL_LOCAL:   "ADD_LOCAL_LOCAL",
	OP_ADD_GLOBAL_LOCAL:  "ADD_GLOBAL_LOCAL",
	OP_MUL_INT:           "MUL_INT",
	OP_ADD_INT:           "ADD_INT",
	OP_SUB_INT:           "SUB_INT",
	OP_STORE_GLOBAL_KEEP: "STORE_GLOBAL_KEEP",
	OP_INC_LOCAL:         "INC_LOCAL",
	OP_ADD_GLOBAL_GLOBAL: "ADD_GLOBAL_GLOBAL",
	OP_LT_LOCAL_INT:      "LT_LOCAL_INT",
	OP_GT_LOCAL_INT:      "GT_LOCAL_INT",
	OP_GTE_LOCAL_INT:     "GTE_LOCAL_INT",
	OP_LTE_LOCAL_INT:     "LTE_LOCAL_INT",
	OP_INC_UPVALUE:       "INC_UPVALUE",
	OP_DEC_LOCAL:         "DEC_LOCAL",
	OP_DEC_UPVALUE:       "DEC_UPVALUE",
	OP_INC_LOCAL_POST:    "INC_LOCAL_POST",
	OP_DEC_LOCAL_POST:    "DEC_LOCAL_POST",
	OP_INC_UPVALUE_POST:  "INC_UPVALUE_POST",
	OP_DEC_UPVALUE_POST:  "DEC_UPVALUE_POST",
	OP_INC_LOCAL_PRE:     "INC_LOCAL_PRE",
	OP_DEC_LOCAL_PRE:     "DEC_LOCAL_PRE",
	OP_INC_UPVALUE_PRE:   "INC_UPVALUE_PRE",
	OP_DEC_UPVALUE_PRE:   "DEC_UPVALUE_PRE",
	OP_INC_GLOBAL_POST:   "INC_GLOBAL_POST",
	OP_INC_GLOBAL_PRE:    "INC_GLOBAL_PRE",
	OP_DEC_GLOBAL_POST:   "DEC_GLOBAL_POST",
	OP_DEC_GLOBAL_PRE:    "DEC_GLOBAL_PRE",
	OP_STORE_LOCAL_KEEP:   "STORE_LOCAL_KEEP",
	OP_FRESH_LOOP_BINDING: "FRESH_LOOP_BINDING",
	OP_INC_PROP:           "INC_PROP",
	OP_ADD_PROP_IMM:       "ADD_PROP_IMM",
	OP_SUB_PROP_IMM:       "SUB_PROP_IMM",
	OP_MUL_PROP_IMM:       "MUL_PROP_IMM",
}

func (op Opcode) String() string {
	if int(op) < len(opcodeNames) && opcodeNames[op] != "" {
		return opcodeNames[op]
	}
	return fmt.Sprintf("OP_%d", uint8(op))
}

// UpvalueInfo describes a captured variable for closure support.
type UpvalueInfo struct {
	IsLocal bool // true = from parent frame locals, false = from parent upvalues
	Index   int  // local slot or upvalue index
}

// Instruction is a single bytecode instruction with an optional 32-bit operand.
type Instruction struct {
	Op      Opcode
	Operand int32
	Line    int
	ICSlot  int32 // inline cache slot index (-1 = no cache)

	// Extra carries the second operand of opcodes that need one out of band.
	// OP_*_PROP_IMM uses it for the `+= n` immediate so the main operand can
	// keep packing the receiver slot and the property constant index.
	Extra int32
}

func (i Instruction) String() string {
	return fmt.Sprintf("%-16s %d", i.Op, i.Operand)
}

// Function represents a compiled function in bytecode.
type Function struct {
	Name         string
	Instructions []Instruction
	Constants    []interface{} // float64, string, etc.
	ParamCount   int
	LocalCount   int
	// LocalNames maps a local slot to its source name, used to build the
	// reference error raised when a let/const/class binding is read inside its
	// temporal dead zone ("Cannot access 'x' before initialization").
	LocalNames   map[int]string
	SelfSlot     int // slot for function name (for recursion), -1 if none
	SuperSlot    int // slot holding the super class inside a derived constructor, -1 if none
	IsArrow      bool // true for arrow functions
	// Source is the function's original source text; Function.prototype.toString
	// must return it verbatim (ECMA-262 20.2.3.5).
	Source string
	// IsStrict marks a function body that is in strict mode ("use strict",
	// or nested inside one). It changes how an undefined/null `this` is
	// bound: strict keeps it, sloppy substitutes the global object.
	IsStrict     bool
	// IsClassConstructor marks a class's constructor. Class constructors cannot
	// be called without new: doing so must throw a TypeError (ECMA-262
	// [[Call]] on a class constructor), which is how frameworks detect a
	// forgotten `new`.
	IsClassConstructor bool
	RestParamSlot int  // -1 = no rest param
	RestParamCount int // number of named params before rest
	UpvalueInfos []UpvalueInfo // closure capture info
	StackDepth   int
	IsGenerator  bool
	IsAsync      bool
	SourceMap    map[int]int // instruction index → source line
	CallCount    int64 // JIT: invocation counter (atomic)
	// strConsts caches the string constants so the interpreter can index
	// them directly instead of running a type assertion on every
	// LOAD_GLOBAL/STORE_GLOBAL/GET_PROPERTY instruction. Filled lazily by
	// StringConsts; empty string means "not a string constant".
	strConsts []string
	strReady  bool
	// ShapeCache holds one opaque entry per constant-pool slot, used by the
	// interpreter to memoise the hidden class built for a literal shape. It
	// lives here rather than in pkg/value because bytecode cannot import
	// value (value already imports bytecode). Entries are written and read
	// only by the interpreter, single-threaded per Function.
	ShapeCache []any
}

// NewFunction creates a new bytecode function.
func NewFunction(name string, paramCount int) *Function {
	return &Function{
		Name:       name,
		ParamCount: paramCount,
		SelfSlot:   -1,
		SuperSlot:  -1,
		RestParamSlot: -1,
		SourceMap:  make(map[int]int),
	}
}

// StringConsts returns a lazily-built view of Constants where entry i holds
// Constants[i] when it is a string and "" otherwise. Callers that know the
// operand is a string constant can index this directly, which removes one
// interface assertion from the interpreter's hottest opcodes.
func (f *Function) StringConsts() []string {
	if f.strReady {
		return f.strConsts
	}
	f.strConsts = make([]string, len(f.Constants))
	for i, c := range f.Constants {
		if s, ok := c.(string); ok {
			f.strConsts[i] = s
		}
	}
	f.strReady = true
	return f.strConsts
}

// StrConst resolves one constant as a string. It returns the cached copy when
// the constant really is a string and reports ok=false otherwise, so callers
// can keep the precise panic/fallback behaviour they had before caching.
func (f *Function) StrConst(idx int32) (string, bool) {
	if int(idx) >= len(f.Constants) {
		return "", false
	}
	if _, isStr := f.Constants[idx].(string); !isStr {
		return "", false
	}
	return f.StringConsts()[idx], true
}

// ShapeSlot returns the memo slot for the constant at idx, growing the cache
// as needed.
func (f *Function) ShapeSlot(idx int32) *any {
	if int(idx) >= len(f.ShapeCache) {
		grown := make([]any, len(f.Constants))
		copy(grown, f.ShapeCache)
		f.ShapeCache = grown
	}
	return &f.ShapeCache[idx]
}

// AddConstant appends a constant and returns its index.
func (f *Function) AddConstant(v interface{}) int32 {
	for i, c := range f.Constants {
		if constantEquals(c, v) {
			return int32(i)
		}
	}
	f.Constants = append(f.Constants, v)
	return int32(len(f.Constants) - 1)
}

// Emit appends an instruction and returns its index.
func (f *Function) Emit(op Opcode, operand int32, line int) int {
	idx := len(f.Instructions)
	f.Instructions = append(f.Instructions, Instruction{Op: op, Operand: operand, Line: line, ICSlot: -1})
	if line > 0 {
		f.SourceMap[idx] = line
	}
	return idx
}

// Patch updates the operand of an existing instruction (for backpatching jumps).
func (f *Function) Patch(idx int, operand int32) {
	if idx >= 0 && idx < len(f.Instructions) {
		f.Instructions[idx].Operand = operand
	}
}

// CurrentPC returns the index of the next instruction to be emitted.
func (f *Function) CurrentPC() int {
	return len(f.Instructions)
}

// Disassemble returns a human-readable listing of the bytecode.
func (f *Function) Disassemble() string {
	var sb fmt.Stringer = nil
	_ = sb
	result := fmt.Sprintf("Function: %s (params=%d, locals=%d)\n", f.Name, f.ParamCount, f.LocalCount)
	for i, ins := range f.Instructions {
		result += fmt.Sprintf("  %4d  %-16s %d  (line %d)\n", i, ins.Op, ins.Operand, ins.Line)
	}
	return result
}

func constantEquals(a, b interface{}) bool {
	switch av := a.(type) {
	case float64:
		if bv, ok := b.(float64); ok {
			return av == bv
		}
	case string:
		if bv, ok := b.(string); ok {
			return av == bv
		}
	case bool:
		if bv, ok := b.(bool); ok {
			return av == bv
		}
	}
	return false
}
