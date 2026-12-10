package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/jit"
	"github.com/samaidev/samengine/pkg/parser"
	"github.com/samaidev/samengine/pkg/value"
)

func run(fn *bytecode.Function, n int) (string, bool) {
	locals := make([]value.Value, fn.LocalCount)
	locals[0] = value.Number(float64(n))
	ctx := &jit.ExecContext{
		Stack:  make([]value.Value, 128),
		Locals: locals,
		This:   value.Undefined(),
	}
	entry := jit.NewBaselineCompiler().Compile(fn)
	r, fb := entry.Execute(ctx)
	return r.String(), fb
}

func check(name, src string, n int, want string) {
	prog, err := parser.New(src).ParseProgram()
	if err != nil {
		fmt.Printf("%-24s PARSE ERR %v\n", name, err)
		return
	}
	fnMain, err := compiler.Compile(prog)
	if err != nil {
		fmt.Printf("%-24s COMPILE ERR %v\n", name, err)
		return
	}
	var target *bytecode.Function
	for _, c := range fnMain.Constants {
		if f, ok := c.(*bytecode.Function); ok {
			target = f
		}
	}
	if target == nil {
		fmt.Printf("%-24s no fn\n", name)
		return
	}
	got, fb := run(target, n)
	status := "OK  "
	if got != want || fb {
		status = "FAIL"
	}
	fmt.Printf("%-24s %s got=%-14s want=%-14s fallback=%v\n", name, status, got, want, fb)
}

func main() {
	check("arith loop", `function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+i*2-1 } return s }`,
		2000, "3996000")
	check("sum to n", `function f(n){ var s=0; for(var i=1;i<=n;i++){ s=s+i } return s }`,
		100, "5050")
	check("nested loop", `function f(n){ var s=0; for(var i=0;i<n;i++){ for(var j=0;j<10;j++){ s=s+1 } } return s }`,
		50, "500")
	check("while sum", `function f(n){ var s=0,i=0; while(i<n){ s=s+i; i=i+1 } return s }`,
		100, "4950")
	check("fib(12)", `function f(n){ if(n<2){return n} return f(n-1)+f(n-2) }`,
		12, "144")
	check("small n=1", `function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+i*2-1 } return s }`,
		1, "-1")
	check("n=0", `function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+i*2-1 } return s }`,
		0, "0")
	check("n=5", `function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+i*2-1 } return s }`,
		5, "15")
}
