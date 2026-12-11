package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(tag, src string) {
	v := vm.New()
	r, err := v.Run(src)
	if err != nil {
		fmt.Printf("%-28s ERR %v\n", tag, err)
		return
	}
	fmt.Printf("%-28s => %s\n", tag, r.String())
}

func main() {
	// Boolean() as a call
	run("Boolean()", `Boolean()`)
	run("Boolean(1)", `Boolean(1)`)
	run("Boolean(0)", `Boolean(0)`)
	run("Boolean('')", `Boolean("")`)
	run("Boolean('a')", `Boolean("a")`)
	run("Boolean([])", `Boolean([])`)
	run("Boolean({})", `Boolean({})`)
	run("Boolean(null)", `Boolean(null)`)
	// ToBoolean on values directly
	run("!!''", `!!""`)
	run("!![]", `!![]`)
	run("!!{}", `!!{}`)
	run("!!1", `!!1`)
	run("'' ? 1 : 2", `"" ? 1 : 2`)
	run("[] ? 1 : 2", `[] ? 1 : 2`)
	run("if('')", `(function(){ if("") return "t"; return "f" })()`)
	run("if([])", `(function(){ if([]) return "t"; return "f" })()`)
}