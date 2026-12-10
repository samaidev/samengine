package main

import (
	"fmt"
	"time"

	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
	"github.com/samaidev/samengine/pkg/vm"
)

func bench(name, src string, inner int) {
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
	// warm
	v := vm.New()
	if _, err := v.RunCompiled(fn); err != nil {
		fmt.Println(name, "RUN", err)
		return
	}
	const rounds = 5
	start := time.Now()
	for k := 0; k < rounds; k++ {
		v2 := vm.New()
		if _, err := v2.RunCompiled(fn); err != nil {
			fmt.Println(name, "RUN", err)
			return
		}
	}
	d := time.Since(start)
	perIter := float64(d.Nanoseconds()) / float64(rounds) / float64(inner)
	fmt.Printf("%-22s %10.1f ns/op  (%d ops x %d runs)\n", name, perIter, inner, rounds)
}

func main() {
	bench("arith", `var s=0; for(var i=0;i<20000;i++){ s=s+i*2-1 } s`, 20000)
	bench("prop get", `var o={a:1,b:2,c:3}; var s=0; for(var i=0;i<10000;i++){ s=s+o.a+o.b+o.c } s`, 30000)
	bench("prop set", `var o={a:0}; for(var i=0;i<10000;i++){ o.a=i } o.a`, 10000)
	bench("array idx", `var a=[1,2,3]; var s=0; for(var i=0;i<10000;i++){ s=s+a[0]+a[1]+a[2] } s`, 30000)
	bench("fn call", `function f(x){return x+1} var s=0; for(var i=0;i<10000;i++){ s=s+f(i) } s`, 10000)
	bench("closure call", `function mk(){var c=0; return function(){c++; return c}} var f=mk(); var s=0; for(var i=0;i<10000;i++){ s=s+f() } s`, 10000)
	bench("method call", `var o={n:1,m:function(x){return this.n+x}}; var s=0; for(var i=0;i<5000;i++){ s=s+o.m(i) } s`, 5000)
	bench("obj literal", `var t=0; for(var i=0;i<5000;i++){ var o={a:i,b:i+1}; t=t+o.a } t`, 5000)
	bench("string concat", `var s=""; for(var i=0;i<2000;i++){ s=s+"x" } s.length`, 2000)
	bench("fib(20)", `function f(n){return n<2?n:f(n-1)+f(n-2)} f(20)`, 21891)
}
