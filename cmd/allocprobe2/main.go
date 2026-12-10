package main

import (
	"fmt"
	"runtime"

	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
	"github.com/samaidev/samengine/pkg/vm"
)

func measure(name, src string) {
	prog, err := parser.New(src).ParseProgram()
	if err != nil {
		fmt.Println(name, "PARSE", err)
		return
	}
	fn, err := compiler.Compile(prog)
	if err != nil {
		fmt.Println(name, "COMPILE", err)
		return
	}
	var m0, m1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m0)
	const rounds = 5
	for k := 0; k < rounds; k++ {
		v := vm.New()
		if _, err := v.RunBytecode(fn); err != nil {
			fmt.Println(name, "RUN", err)
			return
		}
	}
	runtime.ReadMemStats(&m1)
	fmt.Printf("%-18s %9d allocs %10d bytes\n", name,
		(m1.Mallocs-m0.Mallocs)/rounds, (m1.TotalAlloc-m0.TotalAlloc)/rounds)
}

func main() {
	measure("obj literal 5k", `var t=0; for(var i=0;i<5000;i++){ var o={a:i,b:i+1}; t=t+o.a } t`)
	measure("fn call 10k", `function f(x){return x+1} var s=0; for(var i=0;i<10000;i++){ s=s+f(i) } s`)
	measure("prop get 10k", `var o={a:1,b:2,c:3}; var s=0; for(var i=0;i<10000;i++){ s=s+o.a+o.b+o.c } s`)
	measure("arith 20k", `var s=0; for(var i=0;i<20000;i++){ s=s+i*2-1 } s`)
	measure("array push 2k", `var a=[]; for(var i=0;i<2000;i++){ a.push(i) } a.length`)
	measure("fib(18)", `function f(n){return n<2?n:f(n-1)+f(n-2)} f(18)`)
}
