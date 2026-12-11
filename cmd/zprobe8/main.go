package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(tag, src string) {
	v := vm.New()
	r, err := v.Run(src)
	if err != nil {
		fmt.Printf("%-46s ERR %v\n", tag, err)
		return
	}
	fmt.Printf("%-46s => %q\n", tag, r.String())
}

func main() {
	// Narrow down: is the upvalue boxed to the wrong slot, or never assigned?
	run("no loop, closure in block",
		`(function(){ var i=5; { var g=function(){return i}; return g() } })()`)
	run("loop, capture AFTER loop",
		`(function(){ var i; for(i=0;i<3;i++){}; var g=function(){return i}; return g() })()`)
	run("loop, capture INSIDE, ret last",
		`(function(){ var f; for(var i=0;i<3;i++){ f=function(){return i} } return f() })()`)
	run("loop, one iteration",
		`(function(){ var f; for(var i=0;i<1;i++){ f=function(){return i} } return f() })()`)
	run("while loop capture",
		`(function(){ var f; var i=0; while(i<3){ f=function(){return i}; i++ } return f() })()`)
	run("no decl in loop, capture param-like",
		`(function(i){ var f; for(i=0;i<3;i++){ f=function(){return i} } return f() })()`)
	run("two vars in fn",
		`(function(){ var a=1; var b=2; var g=function(){return a+b}; return g() })()`)
	run("var decl in block",
		`(function(){ { var q=9; } var g=function(){return q}; return g() })()`)
}