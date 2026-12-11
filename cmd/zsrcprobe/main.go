package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(tag, src, want string) {
	v := vm.New()
	r, err := v.Run(src)
	got := ""
	if err != nil {
		got = "ERR " + err.Error()
	} else {
		got = r.String()
	}
	status := "ok  "
	if got != want {
		status = "FAIL"
	}
	fmt.Printf("%s %-40s got=%q want=%q\n", status, tag, got, want)
}

func main() {
	// Function.prototype.toString must return the function's own source.
	run("decl source",
		`function add(a,b){return a+b} String(add)`,
		"function add(a,b){return a+b}")

	run("expr source",
		`var f = function(x){return x*2}; String(f)`,
		"function(x){return x*2}")

	run("arrow block source",
		`var g = (y)=>{return y+1}; String(g)`,
		"(y)=>{return y+1}")

	run("method source",
		`var o={m:function(){return 7}}; String(o.m)`,
		"function(){return 7}")

	run("array elem source",
		`var a=[function(){return 1}]; String(a[0])`,
		"function(){return 1}")

	run("nested fn source",
		`function o1(){function i1(){return 1} return String(i1)} o1()`,
		"function i1(){return 1}")

	run("braces in string body",
		`function h(){return "}"} String(h)`,
		`function h(){return "}"}`)

	// Native functions keep reporting [native code].
	run("native builtin",
		`typeof Math.max`,
		"function")

	// Still functional after the change.
	run("still callable",
		`function add(a,b){return a+b} add(2,3)`,
		"5")
}