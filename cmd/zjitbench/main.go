package main

// Measures the core assumption behind the baseline JIT: does calling a
// closure through a []stepFn table beat a switch dispatch over the same
// bytecode? If not, no amount of wiring will make that JIT pay off.
//
// This program deliberately has no dependency on the engine: it isolates the
// dispatch mechanism itself.

import (
	"fmt"
	"time"
)

type op uint8

const (
	opAdd op = iota
	opMov
	opSubOneJmpNZ
)

type ins struct {
	op   op
	a, b int
}

type regs struct {
	acc, sum, ctr, pc int
}

func switchDispatch(code []ins, n int) int {
	r := &regs{ctr: n}
	for r.pc < len(code) {
		in := code[r.pc]
		switch in.op {
		case opAdd:
			r.acc += in.a
			r.pc++
		case opMov:
			r.sum += r.acc
			r.acc = in.a
			r.pc++
		case opSubOneJmpNZ:
			r.ctr--
			if r.ctr != 0 {
				r.pc = in.b
			} else {
				r.pc++
			}
		}
	}
	return r.sum
}

type stepFn func(r *regs) int

func closureDispatch(steps []stepFn, r *regs) int {
	for r.pc < len(steps) {
		next := steps[r.pc](r)
		if next >= 0 {
			r.pc = next
		} else {
			r.pc++
		}
	}
	return r.sum
}

func buildSteps(code []ins) []stepFn {
	steps := make([]stepFn, len(code))
	for idx, in := range code {
		in := in
		switch in.op {
		case opAdd:
			steps[idx] = func(r *regs) int { r.acc += in.a; return -1 }
		case opMov:
			steps[idx] = func(r *regs) int { r.sum += r.acc; r.acc = in.a; return -1 }
		case opSubOneJmpNZ:
			steps[idx] = func(r *regs) int {
				r.ctr--
				if r.ctr != 0 {
					return in.b
				}
				return -1
			}
		}
	}
	return steps
}

func main() {
	code := []ins{
		{op: opAdd, a: 3},
		{op: opAdd, a: 5},
		{op: opMov, a: 2},
		{op: opAdd, a: 7},
		{op: opSubOneJmpNZ, b: 0},
	}
	steps := buildSteps(code)
	const iters = 400000

	bestSwitch, bestClosure := time.Hour, time.Hour
	var a, b int
	for k := 0; k < 5; k++ {
		s := time.Now()
		a = switchDispatch(code, iters)
		if d := time.Since(s); d < bestSwitch {
			bestSwitch = d
		}

		s = time.Now()
		b = closureDispatch(steps, &regs{ctr: iters})
		if d := time.Since(s); d < bestClosure {
			bestClosure = d
		}
	}

	fmt.Printf("switch  dispatch: %-14v (%d)\n", bestSwitch, a)
	fmt.Printf("closure dispatch: %-14v (%d)\n", bestClosure, b)
	fmt.Printf("closure/switch:   %.2fx\n", float64(bestClosure)/float64(bestSwitch))
}
