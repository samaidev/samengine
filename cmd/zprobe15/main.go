package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(tag, src string) {
	defer func() {
		if rec := recover(); rec != nil {
			fmt.Printf("%-40s PANIC %v\n", tag, rec)
		}
	}()
	v := vm.New()
	r, err := v.Run(src)
	if err != nil {
		fmt.Printf("%-40s ERR %v\n", tag, err)
		return
	}
	fmt.Printf("%-40s => %q\n", tag, r.String())
}

func main() {
	run("args[0]", `(function(){return String(arguments[0])})("a","b")`)
	run("args[1]", `(function(){return String(arguments[1])})("a","b")`)
	run("args join", `(function(){return Array.prototype.join.call(arguments,"-")})("a","b")`)
	run("args join2", `(function(){return arguments.join("-")})("a","b")`)
	run("three args", `(function(){return String(arguments[0])+String(arguments[2])})("x","y","z")`)
}