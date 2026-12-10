package main

import (
	"fmt"
	"time"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/interpreter"
	"github.com/samaidev/samengine/pkg/jit"
	"github.com/samaidev/samengine/pkg/parser"
	"github.com/samaidev/samengine/pkg/value"
)

func main() {
	const src = `function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+i*2-1 } return s }`
	prog, _ := parser.New(src).ParseProgram()
	fnMain, _ := compiler.Compile(prog)

	var target *bytecode.Function
	for _, c := range fnMain.Constants {
		if f, ok := c.(*bytecode.Function); ok {
			target = f
		}
	}
	if target == nil {
		fmt.Println("no fn")
		return
	}

	bc := jit.NewBaselineCompiler()
	entry := bc.Compile(target)
	if entry == nil {
		fmt.Println("jit compile failed")
		return
	}

	interpreted := interpreter.New()

	// ---------- correctness: JIT vs interpreter for several n ----------
	bad := 0
	for _, n := range []int{0, 1, 2, 3, 5, 10, 100} {
		args := []value.Value{value.Number(float64(n))}
		want, err := interpreted.CallFunction(target, value.Undefined(), args)
		if err != nil {
			fmt.Println("interp err:", err)
			return
		}

		locals := make([]value.Value, target.LocalCount)
		for i := range locals {
			locals[i] = value.Undefined()
		}
		locals[0] = value.Number(float64(n))
		ctx := &jit.ExecContext{Stack: make([]value.Value, 64), Locals: locals, This: value.Undefined()}
		got, fb := entry.Execute(ctx)
		if fb {
			fmt.Printf("n=%-4d FALLBACK\n", n)
			bad++
			continue
		}
		if got.ToNumber() != want.ToNumber() {
			fmt.Printf("n=%-4d MISMATCH jit=%s interp=%s\n", n, got.String(), want.String())
			bad++
		} else {
			fmt.Printf("n=%-4d ok  jit=%s\n", n, got.String())
		}
	}

	if bad == 0 {
		fmt.Println("ALL CORRECT (jit == interpreter)")
	}

	// ---------- speed ----------
	const N = 2000
	const ITER = 200
	args := []value.Value{value.Number(N)}

	interpreted.CallFunction(target, value.Undefined(), args)
	bestI := time.Hour
	for k := 0; k < ITER; k++ {
		t := time.Now()
		interpreted.CallFunction(target, value.Undefined(), args)
		if d := time.Since(t); d < bestI {
			bestI = d
		}
	}

	locals := make([]value.Value, target.LocalCount)
	stack := make([]value.Value, 64)
	bestJ := time.Hour
	for k := 0; k < ITER; k++ {
		for i := range locals {
			locals[i] = value.Undefined()
		}
		locals[0] = value.Number(N)
		ctx := &jit.ExecContext{Stack: stack, Locals: locals, This: value.Undefined()}
		ctx.SP, ctx.PC = 0, 0
		t := time.Now()
		entry.Execute(ctx)
		if d := time.Since(t); d < bestJ {
			bestJ = d
		}
	}

	fmt.Printf("\ninterpreter best %8.2f us\n", float64(bestI.Nanoseconds())/1000)
	fmt.Printf("jit         best %8.2f us\n", float64(bestJ.Nanoseconds())/1000)
	fmt.Printf("speedup: %.2fx\n", float64(bestI)/float64(bestJ))
}
