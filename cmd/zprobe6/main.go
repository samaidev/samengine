package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(tag, src string) {
	v := vm.New()
	r, err := v.Run(src)
	if err != nil {
		fmt.Printf("%-42s ERR %v\n", tag, err)
		return
	}
	fmt.Printf("%-42s => %q\n", tag, r.String())
}

func main() {
	run("non-strict this", `(function(){return typeof this})()`)
	run("non-strict this===global", `(function(){return this === globalThis})()`)
	run("strict this", `(function(){"use strict";return typeof this})()`)
	run("method this", `({m:1,f:function(){return this.m}}).f()`)
	run("call null this", `(function(){return typeof this}).call(null)`)
	run("call undefined this", `(function(){return typeof this}).call(undefined)`)
	run("arrow this", `(()=>typeof this)()`)
	run("globalThis exists", `typeof globalThis`)
}