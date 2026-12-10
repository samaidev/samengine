package main

import (
	"fmt"
	"sort"
	"time"

	"github.com/samaidev/samengine/pkg/vm"
)

type res struct {
	name string
	ns   float64
}

func bench(name, src string, rounds int) res {
	v := vm.New()
	// warm up
	if _, err := v.Run(src); err != nil {
		fmt.Printf("%-20s ERR %v\n", name, err)
		return res{name, 0}
	}
	samples := make([]float64, 0, rounds)
	for i := 0; i < rounds; i++ {
		t := time.Now()
		v.Run(src)
		samples = append(samples, float64(time.Since(t).Nanoseconds()))
	}
	sort.Float64s(samples)
	med := samples[len(samples)/2]
	fmt.Printf("%-20s %9.3f us  (min %.3f)\n", name, med/1000, samples[0]/1000)
	return res{name, med}
}

func main() {
	bench("arith loop 100k", `var s=0; for(var i=0;i<100000;i++){ s=s+i*2-1 } s`, 9)
	bench("fn call 100k", `var n=0; function f(x){ return x+1 } for(var i=0;i<100000;i++){ n=f(n) } n`, 9)
	bench("fib(20)", `function f(n){return n<2?n:f(n-1)+f(n-2)} f(20)`, 5)
	bench("prop rw 50k", `var o={a:0}; for(var i=0;i<50000;i++){ o.a=o.a+i } o.a`, 9)
	bench("obj literal 20k", `var t=0; for(var i=0;i<20000;i++){ var o={a:i,b:i+1}; t=t+o.a } t`, 9)
	bench("arr push 50k", `var a=[]; for(var i=0;i<50000;i++){ a.push(i) } a.length`, 9)
	bench("str concat 5k", `var s=""; for(var i=0;i<5000;i++){ s=s+"x" } s.length`, 9)
	bench("closure 50k", `function mk(){var c=0; return function(){c=c+1; return c}} var f=mk(); var s=0; for(var i=0;i<50000;i++){ s=f() } s`, 9)
}
