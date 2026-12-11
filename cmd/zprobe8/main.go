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
	fmt.Printf("%s %-30s got=%-40q want=%q\n", status, tag, got, want)
}

func main() {
	run("fn toString", `String(function f(){})`, "function f(){}")
	run("fn toString arrow", `String((a,b)=>a+b)`, "(a,b)=>a+b")
	run("fn toString native", `String(Math.round)`, "function round() { [native code] }")
	run("fn toString concat", `""+function g(x){return x}`, "function g(x){return x}")
	run("fn toString method", `({f:function(){return 1}}).f.toString()`, "function(){return 1}")
	run("fn name", `(function h(){}).name`, "h")
	run("eval", `(0,eval)("1+1")`, "2")
	run("eval expr", `eval("2*21")`, "42")
	run("finally", `(function(){try{return 1}finally{return 2}})()`, "2")
	run("Array.from", `Array.from({length:3},(_,i)=>i).join()`, "0,1,2")
}