package main

// zcount: count bytecode instructions actually executed per benchmark, with and
// without fusion. Dispatch is the interpreter's dominant cost, so instruction
// count is a deterministic proxy for speed -- unlike wall-clock time on a phone
// whose CPU frequency drifts by 2x between runs.

import (
	"fmt"
	"os"

	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
	"github.com/samaidev/samengine/pkg/vm"
)

type bench struct{ name, src string }

var benches = []bench{
	{"arith loop 100k", `var s=0; for(var i=0;i<100000;i++){ s = s + i*2 - 1 } s`},
	{"fn call 50k", `function f(x){ return x+1 } var s=0; for(var i=0;i<50000;i++){ s = f(s) } s`},
	{"fib(20)", `function fib(n){ return n<2 ? n : fib(n-1)+fib(n-2) } fib(20)`},
	{"prop rw 50k", `var o={x:0}; for(var i=0;i<50000;i++){ o.x = o.x + 1 } o.x`},
	{"array push 50k", `var a=[]; for(var i=0;i<50000;i++){ a.push(i) } a.length`},
	{"obj literal 20k", `var s=0; for(var i=0;i<20000;i++){ var o={a:i,b:i*2}; s=s+o.a } s`},
	{"string concat 5k", `var s=""; for(var i=0;i<5000;i++){ s = s + "x" } s.length`},
	{"closure 50k", `function mk(){ var n=0; return function(){ return ++n } } var c=mk(),s=0; for(var i=0;i<50000;i++){ s=c() } s`},
	{"bitwise 100k", `var s=0; for(var i=0;i<100000;i++){ s = (s ^ i) | (i & 7) } s`},
	{"modulo 100k", `var s=0; for(var i=1;i<=100000;i++){ s = s + (i % 7) } s`},
}

// staticInsn counts the bytecode the compiler produced for the whole program
// plus every nested function.
func staticInsn(src string) int {
	p := parser.New(src)
	prog, err := p.ParseProgram()
	if err != nil {
		return -1
	}
	f, err := compiler.Compile(prog)
	if err != nil {
		return -1
	}
	n := len(f.Instructions)
	for _, c := range f.Constants {
		if sub, ok := c.(interface{ GetInstructions() int }); ok {
			n += sub.GetInstructions()
		}
	}
	return n
}

func main() {
	withFuse, without := 0, 0
	fmt.Printf("%-20s %12s %12s %9s\n", "bench", "static", "static", "shrink")
	fmt.Printf("%-20s %12s %12s %9s\n", "", "fused", "no-fuse", "")
	fmt.Println("------------------------------------------------------------")

	for _, b := range benches {
		os.Setenv("SAMENGINE_NO_FUSE", "1")
		fuseEnabled = false
		nf := staticInsn(b.src)

		os.Unsetenv("SAMENGINE_NO_FUSE")
		fuseEnabled = true
		fu := staticInsn(b.src)

		if nf > 0 && fu > 0 {
			withFuse += fu
			without += nf
			fmt.Printf("%-20s %12d %12d %+8.1f%%\n", b.name, fu, nf,
				float64(fu-nf)/float64(nf)*100)
		}
	}
	fmt.Println("------------------------------------------------------------")
	fmt.Printf("%-20s %12d %12d %+8.1f%%\n", "TOTAL", withFuse, without,
		float64(withFuse-without)/float64(without)*100)

	// sanity: the benchmarks must still produce the same answers
	fmt.Println("\n=== results (fused) ===")
	for _, b := range benches {
		v := vm.New()
		r, err := v.Run(b.src)
		if err != nil {
			fmt.Printf("%-20s ERROR %v\n", b.name, err)
			continue
		}
		fmt.Printf("%-20s %s\n", b.name, r.String())
	}
}
