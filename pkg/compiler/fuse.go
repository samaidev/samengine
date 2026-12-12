package compiler

// Peephole fusion pass.
//
// The interpreter is dispatch-bound: measurements in worklog.md put a property
// read at 6.9ns of slot access against ~890ns/op end to end, i.e. almost all of
// the time is the switch in execute(). The cheapest way to cut that is to emit
// fewer instructions for the same work.
//
// This pass runs over a finished function's bytecode and replaces common
// sequences the compiler produces in every loop body:
//
//	LOAD_LOCAL a; LOAD_LOCAL b; ADD   -> ADD_LOCAL_LOCAL a|b
//	LOAD_GLOBAL a; LOAD_LOCAL b; ADD  -> ADD_GLOBAL_LOCAL a|b
//	PUSH_INT n; MUL                   -> MUL_INT n
//	PUSH_INT n; ADD                   -> ADD_INT n
//	PUSH_INT n; SUB                   -> SUB_INT n
//	DUP; STORE_GLOBAL a; POP          -> STORE_GLOBAL_KEEP a
//	LOAD_LOCAL a; DUP; INC; STORE_LOCAL a; POP
//	                                  -> INC_LOCAL a
//
// Two safety rules matter more than the win:
//
//  1. A removed instruction must not be a jump target. If anything jumps into
//     the middle of a sequence, the whole sequence is left alone -- otherwise a
//     branch would land on a stale offset.
//  2. Removing instructions shifts every later index, so all jump operands are
//     remapped through old->new positions afterwards.
//
// Fused instructions keep the Line of the first instruction they replace, so
// stack traces still point at the right source line.

import (
	"os"

	"github.com/samaidev/samengine/pkg/bytecode"
)

// isJumpTarget records which instruction indices are branch destinations.
func isJumpTarget(code []bytecode.Instruction) map[int]bool {
	targets := make(map[int]bool, len(code)/4+1)
	for _, in := range code {
		var isJump bool
		switch in.Op {
		case bytecode.OP_JUMP, bytecode.OP_JUMP_IF_TRUE, bytecode.OP_JUMP_IF_FALSE,
			bytecode.OP_JUMP_IF_NULL, bytecode.OP_JUMP_IF_NOT_UNDEF,
			bytecode.OP_JUMP_IF_NOT_NULLISH, bytecode.OP_PUSH_HANDLER:
			isJump = true
		}
		if isJump && in.Operand >= 0 {
			targets[int(in.Operand)] = true
		}
	}
	return targets
}

// tryFuse looks for a fusable sequence starting at i and returns the number of
// instructions consumed (0 if nothing matches). The replacement instruction is
// written to *out.
func tryFuse(code []bytecode.Instruction, i int, targets map[int]bool, out *bytecode.Instruction) int {
	n := len(code)

	// A sequence may not consume an instruction that is a branch target
	// (other than the first one, which is where the branch legitimately lands).
	match := func(seq ...bytecode.Opcode) bool {
		if i+len(seq) > n {
			return false
		}
		for k, op := range seq {
			if code[i+k].Op != op {
				return false
			}
			if k > 0 && targets[i+k] {
				return false
			}
		}
		return true
	}

	in := code[i]

	// LOAD_LOCAL a; DUP; INC; STORE_LOCAL a; POP  ->  INC_LOCAL a
	// Checked first: it is the longest pattern.
	if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_DUP, bytecode.OP_INC, bytecode.OP_STORE_LOCAL, bytecode.OP_POP) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_INC_LOCAL, Operand: a, Line: in.Line, ICSlot: -1}
			return 5
		}
		return 0
	}

	// LOAD_LOCAL a; DUP; DEC; STORE_LOCAL a; POP  ->  DEC_LOCAL a
	if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_DUP, bytecode.OP_DEC, bytecode.OP_STORE_LOCAL, bytecode.OP_POP) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_DEC_LOCAL, Operand: a, Line: in.Line, ICSlot: -1}
			return 5
		}
		return 0
	}

	// LOAD_LOCAL o; GET_PROPERTY c; STORE_LOCAL t; LOAD_LOCAL o; LOAD_LOCAL t;
	// INC; SET_PROPERTY c; POP; LOAD_LOCAL t; POP   ->   INC_PROP
	//
	// This is `o.p++;` as a statement. The compiler keeps the old value in a
	// scratch local t rather than using DUP, so the fusion matches that shape.
	// The sequence leaves the stack exactly as it found it, which is why the
	// fused opcode neither pushes nor pops.
	//
	// Operand carries the object slot in the low 16 bits and the property
	// constant index in the high 16 bits.
	if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_GET_PROPERTY, bytecode.OP_STORE_LOCAL,
		bytecode.OP_LOAD_LOCAL, bytecode.OP_LOAD_LOCAL, bytecode.OP_INC,
		bytecode.OP_SET_PROPERTY, bytecode.OP_POP, bytecode.OP_LOAD_LOCAL, bytecode.OP_POP) {
		o1 := code[i].Operand
		c1 := code[i+1].Operand
		t1 := code[i+2].Operand
		o2 := code[i+3].Operand
		t2 := code[i+4].Operand
		c2 := code[i+6].Operand
		t3 := code[i+8].Operand
		if o1 == o2 && t1 == t2 && t1 == t3 && c1 == c2 && o1 != t1 &&
			o1 >= 0 && o1 < 65536 && c1 >= 0 && c1 < 65536 {
			*out = bytecode.Instruction{
				Op:      bytecode.OP_INC_PROP,
				Operand: int32(o1) | int32(c1)<<16,
				Line:    in.Line,
				ICSlot: -1, // fresh slot assigned in Fuse() below
			}
			return 10
		}
		return 0
	}


	// LOAD_LOCAL o; DUP; GET_PROPERTY c; ADD_INT imm; SET_PROPERTY c; POP
	//   -> OP_ADD_PROP_IMM   (same for SUB / MUL)
	//
	// This is `o.p += <int>` as a statement. The compiler emits exactly that
	// shape (see compileAssignment's member branch), so both the object slot
	// and the property constant must line up and the receiver must be a plain
	// local -- anything else stays unfused and keeps the generic path.
	if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_DUP, bytecode.OP_GET_PROPERTY,
		bytecode.OP_ADD_INT, bytecode.OP_SET_PROPERTY, bytecode.OP_POP) ||
		match(bytecode.OP_LOAD_LOCAL, bytecode.OP_DUP, bytecode.OP_GET_PROPERTY,
			bytecode.OP_SUB_INT, bytecode.OP_SET_PROPERTY, bytecode.OP_POP) ||
		match(bytecode.OP_LOAD_LOCAL, bytecode.OP_DUP, bytecode.OP_GET_PROPERTY,
			bytecode.OP_MUL_INT, bytecode.OP_SET_PROPERTY, bytecode.OP_POP) {
		oSlot := code[i].Operand
		c1 := code[i+2].Operand
		c2 := code[i+4].Operand
		if oSlot >= 0 && oSlot < 65536 && c1 >= 0 && c1 < 65536 && c1 == c2 {
			fused := bytecode.OP_ADD_PROP_IMM
			switch code[i+3].Op {
			case bytecode.OP_SUB_INT:
				fused = bytecode.OP_SUB_PROP_IMM
			case bytecode.OP_MUL_INT:
				fused = bytecode.OP_MUL_PROP_IMM
			}
			*out = bytecode.Instruction{
				Op:      fused,
				Operand: int32(oSlot) | int32(c1)<<16,
				Line:    in.Line,
				ICSlot:  -1,   // assigned in Fuse() below
				Extra:   code[i+3].Operand, // the `+= n` immediate
			}
			return 6
		}
		return 0
	}

	// LOAD_UPVALUE a; DUP; INC; STORE_UPVALUE a; POP  ->  INC_UPVALUE a
	// Closure counters live here: this is the `counter++` inside a function the
	// outer scope returned. Both slot operands must name the same upvalue, or
	// the sequence is not the in-place increment it looks like.
	if match(bytecode.OP_LOAD_UPVALUE, bytecode.OP_DUP, bytecode.OP_INC, bytecode.OP_STORE_UPVALUE, bytecode.OP_POP) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_INC_UPVALUE, Operand: a, Line: in.Line, ICSlot: -1}
			return 5
		}
		return 0
	}

	// LOAD_UPVALUE a; DUP; DEC; STORE_UPVALUE a; POP  ->  DEC_UPVALUE a
	if match(bytecode.OP_LOAD_UPVALUE, bytecode.OP_DUP, bytecode.OP_DEC, bytecode.OP_STORE_UPVALUE, bytecode.OP_POP) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_DEC_UPVALUE, Operand: a, Line: in.Line, ICSlot: -1}
			return 5
		}
		return 0
	}

	// Postfix forms: the same sequences without the trailing POP. `n++` used as a
	// value leaves the pre-increment result on the stack, so the fused opcode has
	// to push it back. These are checked after the POP forms above so a statement
	// `n++;` (which does have the POP) prefers the simpler 5-to-1 fusion.
	if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_DUP, bytecode.OP_INC, bytecode.OP_STORE_LOCAL) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_INC_LOCAL_POST, Operand: a, Line: in.Line, ICSlot: -1}
			return 4
		}
		return 0
	}

	if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_DUP, bytecode.OP_DEC, bytecode.OP_STORE_LOCAL) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_DEC_LOCAL_POST, Operand: a, Line: in.Line, ICSlot: -1}
			return 4
		}
		return 0
	}

	if match(bytecode.OP_LOAD_UPVALUE, bytecode.OP_DUP, bytecode.OP_INC, bytecode.OP_STORE_UPVALUE) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_INC_UPVALUE_POST, Operand: a, Line: in.Line, ICSlot: -1}
			return 4
		}
		return 0
	}

	if match(bytecode.OP_LOAD_UPVALUE, bytecode.OP_DUP, bytecode.OP_DEC, bytecode.OP_STORE_UPVALUE) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_DEC_UPVALUE_POST, Operand: a, Line: in.Line, ICSlot: -1}
			return 4
		}
		return 0
	}

	// Prefix forms: INC/DEC comes before DUP, because the value that survives is
	// the *new* one. Distinguishing this from the postfix rule above hinges only
	// on which side of the DUP the arithmetic sits, so the two must never be
	// collapsed into one pattern.
	if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_INC, bytecode.OP_DUP, bytecode.OP_STORE_LOCAL) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_INC_LOCAL_PRE, Operand: a, Line: in.Line, ICSlot: -1}
			return 4
		}
		return 0
	}

	if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_DEC, bytecode.OP_DUP, bytecode.OP_STORE_LOCAL) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_DEC_LOCAL_PRE, Operand: a, Line: in.Line, ICSlot: -1}
			return 4
		}
		return 0
	}

	if match(bytecode.OP_LOAD_UPVALUE, bytecode.OP_INC, bytecode.OP_DUP, bytecode.OP_STORE_UPVALUE) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_INC_UPVALUE_PRE, Operand: a, Line: in.Line, ICSlot: -1}
			return 4
		}
		return 0
	}

	if match(bytecode.OP_LOAD_UPVALUE, bytecode.OP_DEC, bytecode.OP_DUP, bytecode.OP_STORE_UPVALUE) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_DEC_UPVALUE_PRE, Operand: a, Line: in.Line, ICSlot: -1}
			return 4
		}
		return 0
	}

	// Global forms. The operand is a constant index, not a slot, so both the
	// LOAD and the STORE must name the same constant before this counts as an
	// in-place update.
	if match(bytecode.OP_LOAD_GLOBAL, bytecode.OP_DUP, bytecode.OP_INC, bytecode.OP_STORE_GLOBAL) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_INC_GLOBAL_POST, Operand: a, Line: in.Line, ICSlot: -1}
			return 4
		}
		return 0
	}

	if match(bytecode.OP_LOAD_GLOBAL, bytecode.OP_INC, bytecode.OP_DUP, bytecode.OP_STORE_GLOBAL) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_INC_GLOBAL_PRE, Operand: a, Line: in.Line, ICSlot: -1}
			return 4
		}
		return 0
	}

	if match(bytecode.OP_LOAD_GLOBAL, bytecode.OP_DUP, bytecode.OP_DEC, bytecode.OP_STORE_GLOBAL) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_DEC_GLOBAL_POST, Operand: a, Line: in.Line, ICSlot: -1}
			return 4
		}
		return 0
	}

	if match(bytecode.OP_LOAD_GLOBAL, bytecode.OP_DEC, bytecode.OP_DUP, bytecode.OP_STORE_GLOBAL) {
		a := code[i].Operand
		if code[i+3].Operand == a {
			*out = bytecode.Instruction{Op: bytecode.OP_DEC_GLOBAL_PRE, Operand: a, Line: in.Line, ICSlot: -1}
			return 4
		}
		return 0
	}

	// DUP; STORE_GLOBAL a; POP  ->  STORE_GLOBAL_KEEP a
	if match(bytecode.OP_DUP, bytecode.OP_STORE_GLOBAL, bytecode.OP_POP) {
		*out = bytecode.Instruction{Op: bytecode.OP_STORE_GLOBAL_KEEP, Operand: code[i+1].Operand, Line: in.Line, ICSlot: -1}
		return 3
	}

	// DUP; STORE_LOCAL a; POP  ->  STORE_LOCAL_KEEP a
	// This is the local-variable counterpart of STORE_GLOBAL_KEEP, and it is the
	// shape `s = s + i` compiles to inside a function.
	if match(bytecode.OP_DUP, bytecode.OP_STORE_LOCAL, bytecode.OP_POP) {
		*out = bytecode.Instruction{Op: bytecode.OP_STORE_LOCAL_KEEP, Operand: code[i+1].Operand, Line: in.Line, ICSlot: -1}
		return 3
	}

	// LOAD_LOCAL a; LOAD_LOCAL b; ADD  ->  ADD_LOCAL_LOCAL a|b
	if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_LOAD_LOCAL, bytecode.OP_ADD) {
		a, b := code[i].Operand, code[i+1].Operand
		if a >= 0 && a < 0x10000 && b >= 0 && b < 0x10000 {
			*out = bytecode.Instruction{Op: bytecode.OP_ADD_LOCAL_LOCAL, Operand: a<<16 | b, Line: in.Line, ICSlot: -1}
			return 3
		}
		return 0
	}

	// LOAD_GLOBAL a; LOAD_LOCAL b; ADD  ->  ADD_GLOBAL_LOCAL a|b
	if match(bytecode.OP_LOAD_GLOBAL, bytecode.OP_LOAD_LOCAL, bytecode.OP_ADD) {
		a, b := code[i].Operand, code[i+1].Operand
		if a >= 0 && a < 0x10000 && b >= 0 && b < 0x10000 {
			*out = bytecode.Instruction{Op: bytecode.OP_ADD_GLOBAL_LOCAL, Operand: a<<16 | b, Line: in.Line, ICSlot: -1}
			return 3
		}
		return 0
	}

	// LOAD_GLOBAL a; LOAD_GLOBAL b; ADD  ->  ADD_GLOBAL_GLOBAL a|b
	if match(bytecode.OP_LOAD_GLOBAL, bytecode.OP_LOAD_GLOBAL, bytecode.OP_ADD) {
		a, b := code[i].Operand, code[i+1].Operand
		if a >= 0 && a < 0x10000 && b >= 0 && b < 0x10000 {
			*out = bytecode.Instruction{Op: bytecode.OP_ADD_GLOBAL_GLOBAL, Operand: a<<16 | b, Line: in.Line, ICSlot: -1}
			return 3
		}
		return 0
	}

	// LOAD_LOCAL a; PUSH_INT n; LT  ->  LT_LOCAL_INT a with n in the high half
	if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_PUSH_INT, bytecode.OP_LT) {
		a, n := code[i].Operand, code[i+1].Operand
		if a >= 0 && a < 0x10000 && n >= -32768 && n <= 32767 {
			*out = bytecode.Instruction{Op: bytecode.OP_LT_LOCAL_INT, Operand: n<<16 | a, Line: in.Line, ICSlot: -1}
			return 3
		}
		return 0
	}

	// LOAD_LOCAL a; PUSH_INT n; <cmp>  ->  <cmp>_LOCAL_INT a with n in the high half.
	// Same shape as LT above, for the other three operators. Keeping them
	// separate rather than table-driven keeps the packing arithmetic in one
	// glance-able place, which matters because a wrong shift shows up as a
	// silently wrong loop bound rather than a crash.
	if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_PUSH_INT, bytecode.OP_GT) {
		a, n := code[i].Operand, code[i+1].Operand
		if a >= 0 && a < 0x10000 && n >= -32768 && n <= 32767 {
			*out = bytecode.Instruction{Op: bytecode.OP_GT_LOCAL_INT, Operand: n<<16 | a, Line: in.Line, ICSlot: -1}
			return 3
		}
		return 0
	}

	if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_PUSH_INT, bytecode.OP_GTE) {
		a, n := code[i].Operand, code[i+1].Operand
		if a >= 0 && a < 0x10000 && n >= -32768 && n <= 32767 {
			*out = bytecode.Instruction{Op: bytecode.OP_GTE_LOCAL_INT, Operand: n<<16 | a, Line: in.Line, ICSlot: -1}
			return 3
		}
		return 0
	}

	if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_PUSH_INT, bytecode.OP_LTE) {
		a, n := code[i].Operand, code[i+1].Operand
		if a >= 0 && a < 0x10000 && n >= -32768 && n <= 32767 {
			*out = bytecode.Instruction{Op: bytecode.OP_LTE_LOCAL_INT, Operand: n<<16 | a, Line: in.Line, ICSlot: -1}
			return 3
		}
		return 0
	}

	// PUSH_INT n; <arith>  ->  <arith>_INT n
	if in.Op == bytecode.OP_PUSH_INT && i+1 < n && !targets[i+1] {
		var op bytecode.Opcode
		switch code[i+1].Op {
		case bytecode.OP_MUL:
			op = bytecode.OP_MUL_INT
		case bytecode.OP_ADD:
			op = bytecode.OP_ADD_INT
		case bytecode.OP_SUB:
			op = bytecode.OP_SUB_INT
		}
		if op != 0 {
			*out = bytecode.Instruction{Op: op, Operand: in.Operand, Line: in.Line, ICSlot: -1}
			return 2
		}
	}
	return 0
}

// Fuse replaces fusable sequences in code with superinstructions and remaps
// every jump operand. It is safe to call on any function; when nothing matches
// the input slice is returned unchanged.
func Fuse(code []bytecode.Instruction) []bytecode.Instruction {
	if len(code) < 2 {
		return code
	}
	targets := isJumpTarget(code)

	// newIndex[i] = index in the output of the instruction at old index i,
	// or -1 if it was absorbed into a fused instruction.
	newIndex := make([]int, len(code))
	out := make([]bytecode.Instruction, 0, len(code))

	for i := 0; i < len(code); {
		var fused bytecode.Instruction
		if n := tryFuse(code, i, targets, &fused); n > 0 {
			newIndex[i] = len(out)
			for k := 1; k < n; k++ {
				newIndex[i+k] = -1
			}
			out = append(out, fused)
			i += n
			continue
		}
		newIndex[i] = len(out)
		out = append(out, code[i])
		i++
	}

	if len(out) == len(code) {
		return code // nothing fused
	}

	// The property-city fused opcodes carry an inline cache that can only be
	// seeded at run time. Hand each a fresh slot past every one the compiler
	// already allocated; leaving ICSlot at -1 would keep the cache cold and
	// force the slow path on every iteration.
	var nextIC int32
	for _, ins := range code {
		if ins.ICSlot >= nextIC {
			nextIC = ins.ICSlot + 1
		}
	}
	for k := range out {
		switch out[k].Op {
		case bytecode.OP_INC_PROP,
			bytecode.OP_ADD_PROP_IMM,
			bytecode.OP_SUB_PROP_IMM,
			bytecode.OP_MUL_PROP_IMM:
			if out[k].ICSlot < 0 {
				out[k].ICSlot = nextIC
				nextIC++
			}
		}
	}

	// Remap branch operands to their new positions. A target is never inside a
	// fused sequence, so the lookup always finds a live instruction.
	for k := range out {
		in := &out[k]
		switch in.Op {
		case bytecode.OP_JUMP, bytecode.OP_JUMP_IF_TRUE, bytecode.OP_JUMP_IF_FALSE,
			bytecode.OP_JUMP_IF_NULL, bytecode.OP_JUMP_IF_NOT_UNDEF,
			bytecode.OP_JUMP_IF_NOT_NULLISH, bytecode.OP_PUSH_HANDLER:
			old := int(in.Operand)
			if old >= 0 && old < len(newIndex) {
				if ni := newIndex[old]; ni >= 0 {
					in.Operand = int32(ni)
				} else {
					// Defensive: back up to the fused instruction that absorbed it.
					for j := old - 1; j >= 0; j-- {
						if newIndex[j] >= 0 {
							in.Operand = int32(newIndex[j])
							break
						}
					}
				}
			}
		}
	}
	return out
}

// FuseFunction applies Fuse to f and to every nested function reachable through
// its constant pool, since each of those has its own instruction stream.
func FuseFunction(f *bytecode.Function) {
	if f == nil {
		return
	}
	for _, k := range f.Constants {
		if sub, ok := k.(*bytecode.Function); ok {
			FuseFunction(sub)
		}
	}
	FuseCode(f)
}

// FuseCode fuses one function's own instructions and rebuilds its source map.
// fuseEnabled lets a benchmark A/B the pass at runtime from a single binary,
// which matters on a phone where CPU frequency drifts between builds.
var fuseEnabled = os.Getenv("SAMENGINE_NO_FUSE") == ""

// SetFusionEnabled overrides the env switch at runtime. Used by the instruction
// count tool to compare fused and unfused bytecode from one process.
func SetFusionEnabled(on bool) { fuseEnabled = on }

// FusionEnabled reports the current setting.
func FusionEnabled() bool { return fuseEnabled }

func FuseCode(f *bytecode.Function) {
	if !fuseEnabled {
		return
	}
	n := len(f.Instructions)
	fused := Fuse(f.Instructions)
	if len(fused) == n {
		return
	}
	f.Instructions = fused
	if f.SourceMap != nil {
		// Positional source maps are keyed by instruction index; rebuild them
		// from the Line fields, which fusion preserved.
		sm := make(map[int]int, len(fused))
		for idx, in := range fused {
			if in.Line > 0 {
				sm[idx] = in.Line
			}
		}
		f.SourceMap = sm
	}
}