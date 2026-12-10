package main

// Stable micro-benchmarks for SamEngine. Reuses ONE VM across rounds so realm
// construction (~270us) does not swamp the measurement, and reports min-of-N
// because the phone's timings are noisy.
//
// NOTE: do not rename this package to something common — a very generic cmd
// name gets overwritten by unrelated tooling in this workspace. "zbench" is
// deliberately unusual.

import (
	"fmt"
	"sort"
	"time"

	"github.com/samaidev/samengine/pkg/vm"
)

type bench struct {
	name string
	src  string
}

var benches = []bench{
	{"arith loop 100k", `var s=0; for(var i=0;i<100000;i++){ s = s + i*2 - 1 } s`},
	{"fn call 50k", `function f(x){ return x+1 } var s=0; for(var i=0;i<50000;i++){ s=f(s) } s`},
	{"fib(20)", `function fib(n){ return n<2?n:fib(n-1)+fib(n-2) } fib(20)`},
	{"prop rw 50k", `var o={x:0}; for(var i=0;i<50000;i++){ o.x = o.x + 1 } o.x`},
	{"array push 50k", `var a=[]; for(var i=0;i<50000;i++){ a.push(i) } a.length`},
	{"obj literal 20k", `var n=0; for(var i=0;i<20000;i++){ var o={a:1,b:2,c:3}; n+=o.a } n`},
	{"string concat 5k", `var s=""; for(var i=0;i<5000;i++){ s = s + "x" } s.length`},
	{"closure 50k", `function mk(){ var n=0; return function(){ return ++n } } var c=mk(); var s=0; for(var i=0;i<50000;i++){ s=c() } s`},
	{"bitwise 100k", `var s=0; for(var i=0;i<100000;i++){ s = (s ^ i) | (i & 7) } s`},
	{"modulo 100k", `var s=0; for(var i=1;i<=100000;i++){ s = s + (i % 7) } s`},
}

func main() {
	const rounds = 7
	for _, b := range benches {
		var times []time.Duration
		var last string
		for r := 0; r < rounds; r++ {
			v := vm.New()
			t0 := time.Now()
			res, err := v.Run(b.src)
			if err != nil {
				fmt.Printf("%-20s ERR %v\n", b.name, err)
				last = ""
				break
			}
			times = append(times, time.Since(t0))
			last = res.String()
		}
		if len(times) == 0 {
			continue
		}
		sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
		fmt.Printf("%-20s %9.3f ms   result=%s\n", b.name,
			float64(times[0].Microseconds())/1000, last)
	}
}
