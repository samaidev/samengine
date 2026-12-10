package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(name, src string) {
	m := vm.New()
	v, err := m.Run(src)
	if err != nil {
		fmt.Printf("%-22s ERR %v\n", name, err)
		return
	}
	s := v.String()
	if len(s) > 40 {
		s = s[:40] + "..."
	}
	fmt.Printf("%-22s -> %s\n", name, s)
}

func main() {
	run("g direct", `function g(a){ return a*a } g(3)`)
	run("sum of two calls", `function g(a){ return a*a } g(1)+g(2)`)
	run("loop no call", `function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+i } return s } f(5)`)
	run("loop w/ call, n=1", `function g(a){ return a*a } function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+g(i) } return s } f(1)`)
	run("loop w/ call, n=2", `function g(a){ return a*a } function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+g(i) } return s } f(2)`)
	run("loop w/ call, n=5", `function g(a){ return a*a } function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+g(i) } return s } f(5)`)
	run("loop w/ call, n=50", `function g(a){ return a*a } function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+g(i) } return s } f(50)`)
	run("loop call, no return", `function g(a){ return a*a } function f(n){ var s=0; for(var i=0;i<n;i++){ var t=g(i); s=s+t } return s } f(5)`)
}