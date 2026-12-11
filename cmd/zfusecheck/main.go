package main

// Verify the fused paths that only appear inside functions (local variables,
// not globals) and in tricky control flow. These are the cases where a jump
// remap bug or an operand-order bug would surface.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

type tc struct{ name, src, want string }

func main() {
	cases := []tc{
		// local accumulate -> STORE_LOCAL_KEEP
		{"local accum", `function f(n){var s=0; for(var i=0;i<n;i++){ s=s+i*2-1 } return s} f(10)`, "80"},
		{"local accum zero", `function f(n){var s=0; for(var i=0;i<n;i++){ s=s+i*2-1 } return s} f(0)`, "0"},
		{"local accum one", `function f(n){var s=0; for(var i=0;i<n;i++){ s=s+i*2-1 } return s} f(1)`, "-1"},
		{"local inc", `function f(){var s=0; for(var i=0;i<5;i++){ s++ } return s} f()`, "5"},
		{"local dec", `function f(){var s=10; for(var i=0;i<5;i++){ s-- } return s} f()`, "5"},
		{"nested loops", `function f(){var s=0; for(var i=0;i<4;i++){ for(var j=0;j<3;j++){ s=s+1 } } return s} f()`, "12"},
		{"while local", `function f(){var s=0,i=0; while(i<6){ s=s+i*2-1; i++ } return s} f()`, "24"},
		{"do while", `function f(){var s=0,i=0; do { s=s+i*2-1; i++ } while(i<3) return s} f()`, "3"},
		{"break in loop", `function f(){var s=0; for(var i=0;i<10;i++){ if(i==3) break; s=s+i*2-1 } return s} f()`, "3"},
		{"continue in loop", `function f(){var s=0; for(var i=0;i<6;i++){ if(i%2==0) continue; s=s+i*2-1 } return s} f()`, "15"},

		// closure over a fused local
		{"closure counter", `function mk(){var n=0; return function(){ n=n+1; return n }} var c=mk(); c(); c(); c()`, "3"},
		{"closure inc op", `function mk(){var n=0; return function(){ return ++n }} var c=mk(); c(); c()`, "2"},

		// recursion
		{"fib", `function fib(n){return n<2?n:fib(n-1)+fib(n-2)} fib(15)`, "610"},
		{"fact", `function f(n){return n<2?1:n*f(n-1)} f(6)`, "720"},

		// global variants
		{"global inc in fn", `var g=0; function f(){ for(var i=0;i<4;i++){ g++ } } f(); g`, "4"},
		{"global accum", `var g=0; for(var i=0;i<5;i++){ g=g+i*3 } g`, "30"},

		// try/catch across a fused body (jump target correctness)
		{"try in loop", `function f(){var s=0; for(var i=0;i<4;i++){ try { s=s+1 } catch(e) { s=99 } } return s} f()`, "4"},
		{"throw in loop", `function f(){var s=0; for(var i=0;i<4;i++){ try { if(i==1) throw new Error("x"); s=s+1 } catch(e) { s=s+10 } } return s} f()`, "13"},

		// switch (multiple jump targets)
		{"switch loop", `function f(){var s=0; for(var i=0;i<4;i++){ switch(i){ case 1: s=s+10; break; case 2: s=s+100; break; default: s=s+1 } } return s} f()`, "112"},

		// float and string operands through the fused int paths
		{"float accum", `function f(){var s=0; for(var i=0;i<3;i++){ s=s+i*2.5 } return s} f()`, "7.5"},
		{"string accum", `function f(){var s=""; for(var i=0;i<3;i++){ s=s+i } return s} f()`, "012"},
	}
	fail := 0
	for _, c := range cases {
		v := vm.New()
		r, err := v.Run(c.src)
		got := "ERR:" + fmt.Sprint(err)
		if err == nil {
			got = r.String()
		}
		if got == c.want {
			fmt.Printf("PASS %s\n", c.name)
		} else {
			fail++
			fmt.Printf("FAIL %-20s => %-12s (want %s)\n", c.name, got, c.want)
		}
	}
	fmt.Printf("\n%d passed, %d failed\n", len(cases)-fail, fail)
}