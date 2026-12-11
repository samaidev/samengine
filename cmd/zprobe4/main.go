package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(tag, src string) {
	v := vm.New()
	println("--")
	r, err := v.Run(src)
	if err != nil {
		fmt.Printf("%-46s ERR %v\n", tag, err)
		return
	}
	fmt.Printf("%-46s => %q\n", tag, r.String())
}

func main() {
	run("typeof /a/", `typeof /a/`)
	run("/a/.source", `/a/ ? "obj" : "falsy"`)
	run("regex instanceof RegExp", `/\d/g instanceof RegExp`)
	run(`/\d/g flag`, `String(/a/g)`)
	run("replace g", `"a1b2".replace(/\d/g,"#")`)
	run("replace noflag", `"a1b2".replace(/\d/,"#")`)
	run("replace string", `"a1b2".replace("1","#")`)
	run("replace $1", `"a1b2".replace(/(\d)/g,"[$1]")`)
	run("replaceAll", `"a1b2".replaceAll(/\d/g,"#")`)
	run("match g", `"aaa".match(/a/g).length`)
	run("test", `/a/.test("xax")`)
	run("split re", `"a1b2c".split(/\d/).join("|")`)
}