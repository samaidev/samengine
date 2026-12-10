package main

import (
	"fmt"
	"time"

	"github.com/samaidev/samengine/pkg/vm"
)

func bench(name, src string, iter int) {
	v := vm.New()
	// warm up
	if _, err := v.Run(src); err != nil {
		fmt.Println(name, "ERR", err)
		return
	}
	start := time.Now()
	for k := 0; k < iter; k++ {
		v2 := vm.New()
		if _, err := v2.Run(src); err != nil {
			fmt.Println(name, "ERR", err)
			return
		}
	}
	d := time.Since(start)
	fmt.Printf("%-24s %10.1f us/iter\n", name, float64(d.Microseconds())/float64(iter))
}

func main() {
	bench("prop get 10k", `var o={a:1,b:2,c:3}; var s=0; for(var i=0;i<10000;i++){ s=s+o.a+o.b+o.c } s`, 5)
	bench("prop set 10k", `var o={a:0}; for(var i=0;i<10000;i++){ o.a=i } o.a`, 5)
	bench("array idx 10k", `var a=[1,2,3]; var s=0; for(var i=0;i<10000;i++){ s=s+a[0]+a[1]+a[2] } s`, 5)
	bench("method call 5k", `var o={n:1,m:function(x){return this.n+x}}; var s=0; for(var i=0;i<5000;i++){ s=s+o.m(i) } s`, 5)
	bench("arith 20k", `var s=0; for(var i=0;i<20000;i++){ s=s+i*2-1 } s`, 5)
	bench("fn call 10k", `function f(x){return x+1} var s=0; for(var i=0;i<10000;i++){ s=s+f(i) } s`, 5)
	bench("fib(16)", `function f(n){return n<2?n:f(n-1)+f(n-2)} f(16)`, 3)
	bench("string concat 2k", `var s=""; for(var i=0;i<2000;i++){ s=s+"x" } s.length`, 3)
	bench("obj literal 5k", `var t=0; for(var i=0;i<5000;i++){ var o={a:i,b:i+1}; t=t+o.a } t`, 3)
	bench("closure 10k", `function mk(){var c=0; return function(){c++; return c}} var f=mk(); var s=0; for(var i=0;i<10000;i++){ s=s+f() } s`, 3)
}
