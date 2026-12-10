package main

import (
	"fmt"
	"runtime"

	"github.com/samaidev/samengine/pkg/vm"
)

func measure(name, src string) {
	var m0, m1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m0)
	v := vm.New()
	if _, err := v.Run(src); err != nil {
		fmt.Println(name, "ERR", err)
		return
	}
	runtime.ReadMemStats(&m1)
	fmt.Printf("%-20s %8d allocs  %9d bytes\n", name, m1.Mallocs-m0.Mallocs, m1.TotalAlloc-m0.TotalAlloc)
}

func main() {
	measure("fn call 10k", `function f(x){return x+1} var s=0; for(var i=0;i<10000;i++){ s=s+f(i) } s`)
	measure("fib(18)", `function f(n){return n<2?n:f(n-1)+f(n-2)} f(18)`)
	measure("closure 10k", `function mk(){var c=0; return function(){c++; return c}} var f=mk(); var s=0; for(var i=0;i<10000;i++){ s=s+f() } s`)
	measure("obj literal 5k", `var t=0; for(var i=0;i<5000;i++){ var o={a:i,b:i+1}; t=t+o.a } t`)
	measure("method call 5k", `var o={n:1,m:function(x){return this.n+x}}; var s=0; for(var i=0;i<5000;i++){ s=s+o.m(i) } s`)
	measure("arith 20k", `var s=0; for(var i=0;i<20000;i++){ s=s+i*2-1 } s`)
}
