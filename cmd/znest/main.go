package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(name, src string) {
	m := vm.New()
	v, err := m.Run(src)
	if err != nil {
		fmt.Printf("%-14s ERR %v\n", name, err)
		return
	}
	fmt.Printf("%-14s -> %s\n", name, v.String())
}

func main() {
	// one call only: no JIT involvement at all
	run("single", `function g(a){ return a*a } g(3)`)

	// function containing a call, invoked once
	run("one-call", `function g(a){ return a*a } function f(n){ return g(n) } f(3)`)

	// same, but repeated enough to cross the JIT threshold
	run("hot-nested", `function g(a){ return a*a } function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+g(i) } return s } f(50)`)

	// hot loop with no inner call (JIT-eligible)
	run("hot-simple", `function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+i } return s } f(50)`)

	// hot, called many times from top level
	m := vm.New()
	m.Run(`function g(a){ return a*a } function f(n){ return g(n) }`)
	for k := 0; k < 5; k++ {
		v, _ := m.Run(`f(3)`)
		fmt.Printf("repeat %d -> %s\n", k, v.String())
	}
}