package main

// Postfix semantics are the easiest thing to get wrong when fusing: `n++` must
// yield the value BEFORE the increment while still storing the new one. These
// cases check both halves separately and together, for locals and for captured
// variables, since the two take different code paths in the interpreter.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	cases := []struct{ name, src, want string }{
		// --- local postfix ---
		{"local postfix ret", `var i=0; var a=i++; a`, "0"},
		{"local postfix stored", `var i=0; i++; i`, "1"},
		{"local postfix both", `var i=0; var a=i++; a+","+i`, "0,1"},
		{"local postfix twice", `var i=0; var a=i++, b=i++; a+","+b+","+i`, "0,1,2"},
		{"local postdec ret", `var i=5; var a=i--; a`, "5"},
		{"local postdec both", `var i=5; var a=i--; a+","+i`, "5,4"},
		{"local postfix in expr", `var i=1; var r=i++ + 10; r+","+i`, "11,2"},
		{"local postfix in fn", `function f(){var n=0; var a=n++; return a+","+n} f()`, "0,1"},

		// --- upvalue postfix ---
		{"upv postfix ret", `function mk(){var n=0; return function(){return n++}} var c=mk(); c()`, "0"},
		{"upv postfix seq", `function mk(){var n=0; return function(){return n++}} var c=mk(); c(); c(); c()`, "2"},
		{"upv postdec ret", `function mk(){var n=5; return function(){return n--}} var c=mk(); c()`, "5"},
		{"upv postdec seq", `function mk(){var n=5; return function(){return n--}} var c=mk(); c(); c(); c()`, "3"},
		{"upv postfix and read", `function mk(){var n=0; var inc=function(){return n++}; var get=function(){return n}; return inc()+","+get()} mk()`, "0,1"},

		// --- prefix must be unaffected ---
		{"local prefix inc", `var i=0; var a=++i; a+","+i`, "1,1"},
		{"local prefix dec", `var i=5; var a=--i; a+","+i`, "4,4"},
		{"upv prefix inc", `function mk(){var n=0; return function(){return ++n}} var c=mk(); c(); c()`, "2"},
		{"upv prefix dec", `function mk(){var n=5; return function(){return --n}} var c=mk(); c(); c()`, "3"},

		// --- statement form (trailing POP) still works ---
		{"stmt upv inc", `function mk(){var n=0; return function(){ n++; return n }} var c=mk(); c(); c()`, "2"},
		{"stmt upv dec", `function mk(){var n=5; return function(){ n--; return n }} var c=mk(); c(); c()`, "3"},
		{"stmt local inc", `var i=0; for(var j=0;j<3;j++){ i++ } i`, "3"},

		// --- counters in loops (the hot path) ---
		{"upv counter loop", `function mk(){var n=0; return function(){return n++}} var c=mk(); for(var i=0;i<10;i++){c()} c()`, "10"},
		// i++ inside the body consumes an iteration itself, so s takes 0,2,4,6,8
		// -- the loop increments i twice per pass. 8 is the correct answer; the
		// case previously asserted 9, which was simply a wrong expectation.
		{"local counter loop", `var s=0; for(var i=0;i<10;i++){ s=i++ ; } s`, "8"},

		// --- non-number postfix coerces ---
		{"string postfix", `var n="3"; var a=n++; a+","+n`, "3,4"},
		{"bool postfix", `var n=true; var a=n++; a+","+n`, "true,2"},

		// --- chained / nested ---
		{"nested fn postfix", `function a(){var x=0; return function(){return function(){return x++}}} var g=a()(); g(); g()`, "1"},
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
			fmt.Printf("FAIL %-24s got %-10s want %s\n", c.name, got, c.want)
		}
	}
	fmt.Printf("\n%d cases, %d failed\n", len(cases), fail)
}