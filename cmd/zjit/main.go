package main

import (
	"fmt"
	"time"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(name, src string, rounds int) float64 {
	v := vm.New()
	if _, err := v.Run(src); err != nil {
		fmt.Printf("%-16s ERR %v\n", name, err)
		return 0
	}
	best := float64(1 << 62)
	for i := 0; i < rounds; i++ {
		t := time.Now()
		v.Run(src)
		d := float64(time.Since(t).Nanoseconds())
		if d < best {
			best = d
		}
	}
	return best
}

func main() {
	cases := []struct{ n, s string }{
		{"arith 100k", `var s=0; for(var i=0;i<100000;i++){ s=s+i*2-1 } s`},
		{"fncall 100k", `var n=0; function f(x){ return x+1 } for(var i=0;i<100000;i++){ n=f(n) } n`},
		{"fib(20)", `function f(n){return n<2?n:f(n-1)+f(n-2)} f(20)`},
	}
	for _, c := range cases {
		a := run(c.n, c.s, 15)
		fmt.Printf("%-16s %9.3f us\n", c.n, a/1000)
	}
}