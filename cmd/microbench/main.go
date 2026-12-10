package main

import (
	"fmt"
	"os"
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
	// warm up
	{
		v := vm.New()
		if _, err := v.RunBytecode(fn); err != nil {
			fmt.Println(name, "RUN", err)
			return
		}
	}
	best := time.Duration(1 << 62)
	const rounds = 7
	for k := 0; k < rounds; k++ {
		start := time.Now()
		v := vm.New()
		if _, err := v.RunBytecode(fn); err != nil {
			fmt.Println(name, "RUN", err)
			return
		}
		if d := time.Since(start); d < best {
			best = d
		}
	}
	per := float64(best.Nanoseconds()) / float64(inner)
	fmt.Printf("%-22s %9.1f ns/op\n", name, per)
}

func main() {
	only := ""
	if len(os.Args) > 1 {
		only = os.Args[1]
	}
	cases := []struct {
		name  string
		src   string
		inner int
	}{
		{"arith", `var s=0; for(var i=0;i<20000;i++){ s=s+i*2-1 } s`, 20000},
		{"prop get", `var o={a:1,b:2,c:3}; var s=0; for(var i=0;i<10000;i++){ s=s+o.a+o.b+o.c } s`, 30000},
		{"prop set", `var o={a:0}; for(var i=0;i<10000;i++){ o.a=i } o.a`, 10000},
		{"array idx", `var a=[1,2,3]; var s=0; for(var i=0;i<10000;i++){ s=s+a[0]+a[1]+a[2] } s`, 30000},
		{"fn call", `function f(x){return x+1} var s=0; for(var i=0;i<10000;i++){ s=s+f(i) } s`, 10000},
		{"closure call", `function mk(){var c=0; return function(){c++; return c}} var f=mk(); var s=0; for(var i=0;i<10000;i++){ s=s+f() } s`, 10000},
		{"method call", `var o={n:1,m:function(x){return this.n+x}}; var s=0; for(var i=0;i<5000;i++){ s=s+o.m(i) } s`, 5000},
		{"obj literal", `var t=0; for(var i=0;i<5000;i++){ var o={a:i,b:i+1}; t=t+o.a } t`, 5000},
		{"string concat", `var s=""; for(var i=0;i<2000;i++){ s=s+"x" } s.length`, 2000},
		{"fib(20)", `function f(n){return n<2?n:f(n-1)+f(n-2)} f(20)`, 21891},
	}
	for _, c := range cases {
		if only != "" && only != c.name {
			continue
		}
		bench(c.name, c.src, c.inner)
	}
}
