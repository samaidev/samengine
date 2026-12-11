package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(tag, src string) {
	defer func() {
		if rec := recover(); rec != nil {
			fmt.Printf("%-44s PANIC %v\n", tag, rec)
		}
	}()
	v := vm.New()
	r, err := v.Run(src)
	if err != nil {
		fmt.Printf("%-44s ERR %v\n", tag, err)
		return
	}
	fmt.Printf("%-44s => %q\n", tag, r.String())
}

func main() {
	run("sloppy .call(undefined) this==undefined", `(function(){return this===undefined}).call(undefined)`)
	run("sloppy .call(undefined) typeof this", `(function(){return typeof this}).call(undefined)`)
	run("sloppy .call(null) this==null", `(function(){return this===null}).call(null)`)
	run("sloppy .call({}) this is obj", `(function(){return this&&this.a}).call({a:7})`)
	run("strict call undefined", `(function(){"use strict";return this===undefined}).call(undefined)`)
	run("arrow arguments", `(function(){return (()=>arguments.length)(1,2)})(9,8,7)`)
	run("String.raw basic", "String.raw`a`")
	run("String.raw raw prop", "String.raw({raw:['a','b']},1)")
}