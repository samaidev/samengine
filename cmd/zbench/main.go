package main

import (
	"fmt"
	"time"

	"github.com/samaidev/samengine/pkg/vm"
)

// Min-of-many is the only stable statistic on this device: the phone pauses,
// throttles and migrates cores, so medians move by 2x between runs.
func bench(name, src string, rounds int) {
	best := float64(1 << 62)
	v := vm.New()
	if _, err := v.Run(src); err != nil {
		fmt.Printf("%-20s ERR %v\n", name, err)
		return
	}
	for i := 0; i < rounds; i++ {
		t := time.Now()
		v.Run(src)
		d := float64(time.Since(t).Nanoseconds())
		if d < best {
			best = d
		}
	}
	fmt.Printf("%-20s min %9.3f us\n", name, best/1000)
}

func main() {
	bench("arith loop 100k", `var s=0; for(var i=0;i<100000;i++){ s=s+i*2-1 } s`, 25)
	bench("fn call 100k", `var n=0; function f(x){ return x+1 } for(var i=0;i<100000;i++){ n=f(n) } n`, 25)
	bench("fib(20)", `function f(n){return n<2?n:f(n-1)+f(n-2)} f(20)`, 9)
	bench("prop rw 50k", `var o={a:0}; for(var i=0;i<50000;i++){ o.a=o.a+i } o.a`, 25)
	bench("obj literal 20k", `var t=0; for(var i=0;i<20000;i++){ var o={a:i,b:i+1}; t=t+o.a } t`, 25)
	bench("arr push 50k", `var a=[]; for(var i=0;i<50000;i++){ a.push(i) } a.length`, 25)
	bench("str concat 5k", `var s=""; for(var i=0;i<5000;i++){ s=s+"x" } s.length`, 25)
	bench("closure 50k", `function mk(){var c=0; return function(){c=c+1; return c}} var f=mk(); var s=0; for(var i=0;i<50000;i++){ s=f() } s`, 25)
}
