package main

import (
	"fmt"
	"sort"
	"time"

	"github.com/samaidev/samengine/pkg/vm"
)

func bench(name, src string, rounds int) {
	v := vm.New()
	if _, err := v.Run(src); err != nil {
		fmt.Printf("%-20s ERR %v\n", name, err)
		return
	}
	s := make([]float64, 0, rounds)
	for i := 0; i < rounds; i++ {
		t := time.Now()
		v.Run(src)
		s = append(s, float64(time.Since(t).Nanoseconds())/1000.0)
	}
	sort.Float64s(s)
	// p10 is far more robust than the median when the phone is throttling.
	fmt.Printf("%-20s p10 %9.2f us   med %9.2f   min %9.2f\n",
		name, s[len(s)/10], s[len(s)/2], s[0])
}

func main() {
	n := 25
	bench("arith loop 100k", `var s=0; for(var i=0;i<100000;i++){ s=s+i*2-1 } s`, n)
	bench("fn call 100k", `var n=0; function f(x){ return x+1 } for(var i=0;i<100000;i++){ n=f(n) } n`, n)
	bench("fib(20)", `function f(n){return n<2?n:f(n-1)+f(n-2)} f(20)`, n)
	bench("prop rw 50k", `var o={a:0}; for(var i=0;i<50000;i++){ o.a=o.a+i } o.a`, n)
	bench("obj literal 20k", `var t=0; for(var i=0;i<20000;i++){ var o={a:i,b:i+1}; t=t+o.a } t`, n)
	bench("arr push 50k", `var a=[]; for(var i=0;i<50000;i++){ a.push(i) } a.length`, n)
	bench("closure 50k", `function mk(){var c=0; return function(){c=c+1; return c}} var f=mk(); var s=0; for(var i=0;i<50000;i++){ s=f() } s`, n)
}
