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
	fmt.Printf("%s %-44s got=%-18q want=%q\n", status, tag, got, want)
}

func main() {
	run("typeof this (sloppy fn)", `(function(){return typeof this})()`, "object")
	run("arrow inherits global this", `(()=>typeof this)()`, "object")
	run("this === globalThis", `(function(){return this === globalThis})()`, "true")
	run("strict this undefined", `(function(){"use strict";return typeof this})()`, "undefined")
	run("method this", `({m:2,f:function(){return this.m}}).f()`, "2")
	run("call this", `(function(){return this.v}).call({v:7})`, "7")

	// map thisArg
	run("map thisArg", `[1,2,3].map(function(x){return this.m*x},{m:2}).join()`, "2,4,6")
	run("filter thisArg", `[1,2,3].filter(function(x){return x>this.m},{m:1}).join()`, "2,3")
	run("forEach thisArg", `(function(){var s=0;[1,2].forEach(function(x){s+=x*this.m},{m:3});return s})()`, "9")

	// let/var loop closure
	run("let loop closure", `(function(){var a=[];for(let i=0;i<3;i++)a.push(()=>i);return a.map(f=>f()).join()})()`, "0,1,2")
	run("var loop closure", `(function(){var a=[];for(var i=0;i<3;i++)a.push(()=>i);return a.map(f=>f()).join()})()`, "3,3,3")

	// finally
	run("finally overrides return", `(function(){try{return 1}finally{return 2}})()`, "2")

	// JSON
	run("JSON undefined prop dropped", `JSON.stringify({a:undefined,b:1})`, `{"b":1}`)
	run("JSON array undefined", `JSON.stringify([undefined,1])`, "[null,1]")

	// number formatting
	run("1e-7 to string", `String(1e-7)`, "1e-7")
	run("1e21 to string", `String(1e21)`, "1e+21")
	run("0.000001", `String(0.000001)`, "0.000001")
	run("function toString", `String(function f(){})`, "function f(){}")

	// Array.from mapFn
	run("Array.from mapFn", `Array.from({length:3},(_,i)=>i).join()`, "0,1,2")

	// indirect eval
	run("indirect eval", `(0,eval)("1+1")`, "2")
}