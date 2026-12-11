package main

// Count compiled instructions and how many of them are superinstructions.
// Wall-clock on this device swings ~60% between runs, so the deterministic
// instruction count is what actually tells you whether fusion helped.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func count(f *bytecode.Function) (n, fused int) {
	n += len(f.Instructions)
	for _, in := range f.Instructions {
		if in.Op >= bytecode.OP_ADD_LOCAL_LOCAL {
			fused++
		}
	}
	for _, k := range f.Constants {
		if sub, ok := k.(*bytecode.Function); ok {
			a, b := count(sub)
			n += a
			fused += b
		}
	}
	return
}

func main() {
	fmt.Printf("%-28s %8s %8s\n", "program", "instrs", "fused")
	srcs := []struct{ name, src string }{
		{"arith loop", `var s=0; for(var i=0;i<100;i++){ s = s + i*2 - 1 } s`},
		{"simple sum", `var s=0; for(var i=0;i<100;i++){ s = s + i } s`},
		{"prop rw", `var o={x:0}; for(var i=0;i<100;i++){ o.x = o.x + 1 } o.x`},
		{"bitwise", `var x=0; for(var i=0;i<100;i++){ x = (x ^ i) & 0xff } x`},
		{"modulo", `var s=0; for(var i=0;i<100;i++){ s = s + i % 7 } s`},
		{"array push", `var a=[]; for(var i=0;i<100;i++){ a.push(i) } a.length`},
		{"fn call", `function f(x){return x+1} var s=0; for(var i=0;i<100;i++){ s=f(s) } s`},
		{"fib", `function fib(n){return n<2?n:fib(n-1)+fib(n-2)} fib(15)`},
		{"closure", `function mk(){var n=0;return function(){return n++}} var c=mk(); c(); c()`},
		{"closure stmt", `function mk(){var n=0;return function(){n++; return n}} var c=mk(); c(); c()`},
		{"nested loop", `var c=0; for(var i=0;i<10;i++){ for(var j=0;j<10;j++){ c=c+1 } } c`},
		{"countdown", `var s=0; for(var i=100;i>0;i--){ s=s+i } s`},
		{"prefix loop", `var s=0; for(var i=0;i<100;++i){ s=s+i } s`},
		{"global counter", `var g=0; for(var i=0;i<100;i++){ g++ } g`},
		{"globals mix", `var g=0; for(var i=0;i<100;i++){ ++g } g`},
	}
	for _, t := range srcs {
		p := parser.New(t.src)
		prog, err := p.ParseProgram()
		if err != nil {
			fmt.Printf("%-28s parse error\n", t.name)
			continue
		}
		bf, err := compiler.Compile(prog)
		if err != nil {
			fmt.Printf("%-28s compile error\n", t.name)
			continue
		}
		n, fz := count(bf)
		fmt.Printf("%-28s %8d %8d\n", t.name, n, fz)
	}
}