package main

// Semantic check for the upvalue / decrement fusions.
//
// The dangerous part is that the fused opcode writes through the closure box
// without going through LOAD/STORE. If a variable is captured by two closures,
// or captured after being read, the box must still be the single source of
// truth. These cases pin that down.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	cases := []struct{ name, src, want string }{
		// upvalue increment
		{"counter", `function mk(){var n=0; return function(){return ++n}} var c=mk(); c(); c()`, "2"},
		{"counter postfix", `function mk(){var n=0; return function(){return n++}} var c=mk(); c(); c()`, "1"},
		{"counter postfix x3", `function mk(){var n=0; return function(){return n++}} var c=mk(); c(); c(); c()`, "2"},
		{"counter 100", `function mk(){var n=0; return function(){return ++n}} var c=mk(); for(var i=0;i<100;i++){c()} c()`, "101"},
		{"two closures share", `function mk(){var n=0; return [function(){return ++n}, function(){return n}]} var p=mk(); p[0](); p[0](); p[1]()`, "2"},
		{"independent closures", `function mk(){var n=0; return function(){return ++n}} var a=mk(), b=mk(); a(); a(); b()`, "1"},

		// upvalue decrement
		{"counter down", `function mk(){var n=5; return function(){return --n}} var c=mk(); c(); c()`, "3"},
		{"counter down postfix", `function mk(){var n=5; return function(){return n--}} var c=mk(); c(); c(); c()`, "3"},

		// local decrement
		{"dec local", `var s=0; for(var i=5;i>0;i--){s++} s`, "5"},
		{"dec local value", `var i=10; for(var j=0;j<3;j++){ i-- } i`, "7"},
		{"dec fn local", `function f(){var n=10; for(var i=0;i<4;i++){n--} return n} f()`, "6"},

		// pre/post semantics must not change
		{"pre inc local", `var i=0; var a=++i; a+","+i`, "1,1"},
		{"post inc local", `var i=0; var a=i++; a+","+i`, "0,1"},
		{"pre dec local", `var i=5; var a=--i; a+","+i`, "4,4"},
		{"post dec local", `var i=5; var a=i--; a+","+i`, "5,4"},

		// captured before and after the increment
		{"capture then inc", `function mk(){var n=0; var get=function(){return n}; var inc=function(){++n}; inc(); return get()+","+n} mk()`, "1,1"},

		// non-number upvalue must coerce, not crash
		{"string upvalue", `function mk(){var n="3"; return function(){return ++n}} var c=mk(); c()`, "4"},
		{"bool upvalue", `function mk(){var n=true; return function(){return ++n}} var c=mk(); c()`, "2"},

		// nested closures two levels deep
		{"nested closure", `function a(){var x=0; return function(){return function(){return ++x}}} var g=a()(); g(); g()`, "2"},

		// decrement on a property must still work (not fused, but must not break)
		{"obj dec", `var o={n:5}; for(var i=0;i<3;i++){o.n--} o.n`, "2"},
		{"array idx", `var a=[1,2,3]; var s=0; for(var i=2;i>=0;i--){s=s+a[i]} s`, "6"},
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
			fmt.Printf("FAIL %-22s got %-10s want %s\n", c.name, got, c.want)
		}
	}
	fmt.Printf("\n%d cases, %d failed\n", len(cases), fail)
}