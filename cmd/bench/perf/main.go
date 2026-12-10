package main

import (
	"fmt"
	"time"

	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
	"github.com/samaidev/samengine/pkg/vm"
)

type bench struct{ name, src string }

func main() {
	benches := []bench{
		{"arith 10k", `var s=0; for(var i=0;i<10000;i++){ s=s+i*2-1 } s`},
		{"fncall 10k", `function f(x){return x+1} var s=0; for(var i=0;i<10000;i++){ s=s+f(i) } s`},
		{"fib(18)", `function f(n){return n<2?n:f(n-1)+f(n-2)} f(18)`},
		{"objops 5k", `var o={a:0}; for(var i=0;i<5000;i++){ o.a++ } o.a`},
		{"arr 10k", `var a=[]; var s=0; for(var i=0;i<10000;i++){ a[i]=i; s=s+a[i] } s`},
		{"strcat 2k", `var s=""; for(var i=0;i<2000;i++){ s=s+"x" } s.length`},
		{"propget 20k", `var o={a:1,b:2,c:3}; var s=0; for(var i=0;i<20000;i++){ s=s+o.a+o.b } s`},
	}
	fmt.Printf("%-13s %10s %10s\n", "bench", "ns/op", "us/run")
	for _, b := range benches {
		prog, err := parser.New(b.src).ParseProgram()
		if err != nil {
			fmt.Printf("%-13s PARSE ERR %v\n", b.name, err)
			continue
		}
		bf, err := compiler.Compile(prog)
		if err != nil {
			fmt.Printf("%-13s COMPILE ERR %v\n", b.name, err)
			continue
		}
		best := time.Duration(1 << 62)
		ok := true
		for round := 0; round < 5; round++ {
			v := vm.New()
			if _, err := v.RunBytecode(bf); err != nil {
				fmt.Printf("%-13s RUN ERR %v\n", b.name, err)
				ok = false
				break
			}
			t := time.Now()
			n := 0
			for time.Since(t) < 25*time.Millisecond {
				v.RunBytecode(bf)
				n++
			}
			d := time.Since(t) / time.Duration(n)
			if d < best {
				best = d
			}
		}
		if ok {
			fmt.Printf("%-13s %10.0f %10.2f\n", b.name, float64(best.Nanoseconds()), float64(best.Microseconds()))
		}
	}
}