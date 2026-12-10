package main

import (
	"fmt"
	"time"

	"github.com/samaidev/samengine/pkg/vm"
)

func bench(name, src string, iter int) {
	v := vm.New()
	if _, err := v.Run(src); err != nil {
		fmt.Printf("%-22s ERR %v\n", name, err)
		return
	}
	start := time.Now()
	for i := 0; i < iter; i++ {
		v2 := vm.New()
		if _, err := v2.Run(src); err != nil {
			fmt.Printf("%-22s ERR %v\n", name, err)
			return
		}
	}
	d := time.Since(start)
	fmt.Printf("%-22s %8.2f us/iter\n", name, float64(d.Microseconds())/float64(iter))
}

func main() {
	bench("arith loop 10k", `var s=0; for(var i=0;i<10000;i++){ s=s+i*2-1 } s`, 20)
	bench("fn call 10k", `var n=0; function f(x){ return x+1 } for(var i=0;i<10000;i++){ n=f(n) } n`, 20)
	bench("fib(18)", `function f(n){return n<2?n:f(n-1)+f(n-2)} f(18)`, 10)
	bench("obj ops 5k", `var o={a:0}; for(var i=0;i<5000;i++){ o.a++; } o.a`, 20)

	start := time.Now()
	for i := 0; i < 1000; i++ {
		vm.New()
	}
	fmt.Printf("%-22s %8.2f us/iter\n", "vm.New()", float64(time.Since(start).Microseconds())/1000)
}
