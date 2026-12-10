package main

// Compare two ways of running the same arithmetic loop in Go, to see whether
// removing per-instruction dispatch is worth the complexity of generating Go
// source for hot JS functions.
//
// Loop body in bytecode is roughly:
//   i < n ? then  : exit
//   acc = acc + i*2 - 1
//   i = i + 1
//   jump
//
// interpreted: one `switch` per instruction, pc counter, stack slice
// expanded:    straight Go statements

import (
	"fmt"
	"time"
)

const N = 5_000_000

// --- interpreted shape: flat instruction array + switch dispatch ---
type instr struct {
	op  uint8
	arg int64
}

const (
	opPushInt uint8 = iota
	opLoad
	opStore
	opAdd
	opMul
	opSub
	opLt
	opJumpIfFalse
	opJump
	opHalt
)

func interpreted(code []instr, slots []int64) int64 {
	pc := 0
	sp := 0
	stack := make([]int64, 32)
	for {
		in := code[pc]
		pc++
		switch in.op {
		case opPushInt:
			stack[sp] = in.arg
			sp++
		case opLoad:
			stack[sp] = slots[in.arg]
			sp++
		case opStore:
			sp--
			slots[in.arg] = stack[sp]
		case opAdd:
			sp--
			stack[sp-1] += stack[sp]
		case opSub:
			sp--
			stack[sp-1] -= stack[sp]
		case opMul:
			sp--
			stack[sp-1] *= stack[sp]
		case opLt:
			sp--
			if stack[sp-1] < stack[sp] {
				stack[sp-1] = 1
			} else {
				stack[sp-1] = 0
			}
		case opJumpIfFalse:
			sp--
			if stack[sp] == 0 {
				pc = int(in.arg)
			}
		case opJump:
			pc = int(in.arg)
		case opHalt:
			return slots[0]
		}
	}
}

// --- expanded shape: the same program as straight Go code ---
func expanded(n int64) int64 {
	var i, acc int64 = 0, 0
	for i < n {
		acc = acc + i*2 - 1
		i = i + 1
	}
	return acc
}

func bestOf(k int, f func() int64) time.Duration {
	best := time.Duration(1 << 62)
	for i := 0; i < k; i++ {
		t0 := time.Now()
		f()
		if d := time.Since(t0); d < best {
			best = d
		}
	}
	return best
}

func main() {
	// program: i=0; acc=0;
	// loop: if !(i<n) goto end; acc=acc+i*2-1; i=i+1; goto loop; end: halt
	code := []instr{
		{opPushInt, 0}, {opStore, 1}, // i = 0
		{opPushInt, 0}, {opStore, 0}, // acc = 0
		// 4: loop
		{opLoad, 1}, {opLoad, 2}, {opLt, 0}, {opJumpIfFalse, 18},
		// 8: acc = acc + i*2 - 1
		{opLoad, 0}, {opLoad, 1}, {opPushInt, 2}, {opMul, 0},
		{opAdd, 0}, {opPushInt, 1}, {opSub, 0}, {opStore, 0},
		// 16: i = i + 1
		{opLoad, 1}, {opPushInt, 1}, {opAdd, 0}, {opStore, 1},
		{opJump, 4},
		// 21: halt
		{opHalt, 0},
	}
	// fix jump targets (index 7 -> 21, index 20 -> 4) and slot 2 = N
	code[7].arg = 21
	code[20].arg = 4

	var a, b int64
	di := bestOf(5, func() int64 {
		s := []int64{0, 0, N}
		a = interpreted(code, s)
		return a
	})
	de := bestOf(5, func() int64 {
		b = expanded(N)
		return b
	})

	fmt.Printf("result  interpreted=%d expanded=%d equal=%v\n", a, b, a == b)
	fmt.Printf("interp   %8.3f ms\n", float64(di.Microseconds())/1000)
	fmt.Printf("expanded %8.3f ms   speedup %.1fx\n", float64(de.Microseconds())/1000,
		float64(di)/float64(de))
}
