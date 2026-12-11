package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(tag, src string) {
	v := vm.New()
	r, err := v.Run(src)
	if err != nil {
		fmt.Printf("%-38s ERR %v\n", tag, err)
		return
	}
	fmt.Printf("%-38s => %s\n", tag, r.String())
}

func main() {
	run("{} ctor", `({}).constructor === Object`)
	run("typeof {} ctor", `typeof ({}).constructor`)
	run("{} ctor name", `({}).constructor.name`)
	run("Object.prototype.constructor", `typeof Object.prototype.constructor`)
	run("proto chain {}", `Object.getPrototypeOf({}) === Object.prototype`)
	run("obj literal proto null?", `Object.getPrototypeOf({})`)
	run("new Object().constructor", `(new Object()).constructor === Object`)
	run("hasOwn toString", `({}).toString()`)
	run("hasOwn toString []", `[].toString()`)
	run("hasOwnProperty", `({a:1}).hasOwnProperty("a")`)
	run("valueOf", `({}).valueOf() === undefined ? "u" : "obj"`)
	// more toString tags
	run("ts function", `Object.prototype.toString.call(function(){})`)
	run("ts null", `Object.prototype.toString.call(null)`)
	run("ts undefined", `Object.prototype.toString.call(undefined)`)
	run("ts number", `Object.prototype.toString.call(1)`)
	run("ts string", `Object.prototype.toString.call("x")`)
	run("ts bool", `Object.prototype.toString.call(true)`)
}