package main

// Isolate which fusion rule breaks fib.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
	"github.com/samaidev/samengine/pkg/vm"
)

func run(src string) string {
	v := vm.New()
	r, err := v.Run(src)
	if err != nil {
		return "ERR:" + err.Error()
	}
	return r.String()
}

func dumpFn(f *bytecode.Function, depth int) {
	pad := ""
	for i := 0; i < depth; i++ {
		pad += "    "
	}
	fmt.Printf("%sfn %q\n", pad, f.Name)
	for i, in := range f.Instructions {
		fmt.Printf("%s  %3d %-20v %d\n", pad, i, in.Op, in.Operand)
	}
	for _, k := range f.Constants {
		if sub, ok := k.(*bytecode.Function); ok {
			dumpFn(sub, depth+1)
		}
	}
}

func main() {
	cases := []struct{ name, src, want string }{
		{"mul int", `var s=0; for(var i=1;i<=10;i++){ s = s + i*3 } s`, "165"},
		{"sub int", `var s=0; for(var i=0;i<10;i++){ s = s + 100 - 1 } s`, "990"},
		{"add int", `var s=0; for(var i=0;i<10;i++){ s = s + 5 } s`, "50"},
		{"inc local", `var i=0; for(;i<10;i++){} i`, "10"},
		{"store keep", `var s=0; for(var i=0;i<10;i++){ s = i } s`, "9"},
		{"ternary t", `function f(n){ return n<2 ? n : 100 } f(1)`, "1"},
		{"ternary f", `function f(n){ return n<2 ? n : 100 } f(5)`, "100"},
		{"fib 10", `function fib(n){return n<2?n:fib(n-1)+fib(n-2)} fib(10)`, "55"},
	}
	fails := 0
	for _, c := range cases {
		got := run(c.src)
		st := "PASS"
		if got != c.want {
			st = "FAIL"
			fails++
		}
		fmt.Printf("%-4s %-12s => %-8s (want %s)\n", st, c.name, got, c.want)
	}
	fmt.Printf("\n%d failed\n\n", fails)

	p := parser.New(`function fib(n){return n<2?n:fib(n-1)+fib(n-2)} fib(3)`)
	prog, err := p.ParseProgram()
	if err != nil {
		fmt.Println(err)
		return
	}
	bf, err := compiler.Compile(prog)
	if err != nil {
		fmt.Println(err)
		return
	}
	dumpFn(bf, 0)
}