package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

var fails int

func run(name, src, want string) {
	got := ""
	func() {
		defer func() {
			if r := recover(); r != nil {
				got = fmt.Sprintf("PANIC:%v", r)
			}
		}()
		v := vm.New()
		r, err := v.Run(src)
		if err != nil {
			got = "ERR:" + err.Error()
		} else {
			got = r.String()
		}
	}()
	if got != want {
		fails++
		fmt.Printf("FAIL %-30s got=%q want=%q\n", name, got, want)
	} else {
		fmt.Printf("PASS %-30s %s\n", name, got)
	}
}

func main() {
	run("fn hoist use before", `(function(){ return f(); function f(){ return 4 } })()`, "4")
	run("fn hoist nested", `(function(){ function o(){ return i(); function i(){ return 6 } } return o() })()`, "6")
	run("two fns order", `(function(){ function g(){return h()} function h(){return 7} return g() })()`, "7")
	run("fn hoist top", `f() + 1; function f(){ return 4 }`, "4")
	run("var use before", `(function(){ var r = x; var x = 4; return r })()`, "undefined")
	run("hoist in block fn", `(function(){ if(true){ return k(); function k(){ return 3 } } })()`, "3")
	fmt.Printf("\n%d failures\n", fails)
}
