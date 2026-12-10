package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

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
	mark := "PASS"
	if got != want {
		mark = "FAIL"
	}
	fmt.Printf("%s %-30s got=%q want=%q\n", mark, name, got, want)
}

func main() {
	// JS semantics: `var` is hoisted and initialised to undefined
	run("var use before decl", `(function(){ var r = x; var x = 4; return r })()`, "undefined")
	run("var then value", `(function(){ var r = x; var x = 4; return r + x })()`, "NaN")
	run("fn hoist use before", `(function(){ return f(); function f(){ return 4 } })()`, "4")
	run("let TDZ", `(function(){ try { return y } catch(e){ return "err" } let y = 1 })()`, "err")
	// typeof on undeclared
	run("typeof undeclared", `typeof zzz`, "undefined")
	// hoisted var in block
	run("var hoist block", `(function(){ { var q = 5 } return q })()`, "5")
	// arguments object
	run("arguments", `(function(){ return arguments.length })(1,2,3)`, "3")
	// this in plain call
	run("this global call", `(function(){ return typeof this })()`, "object")
	fmt.Println("done")
}
