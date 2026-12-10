package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	v := vm.New()
	cases := []string{
		`class A{ static { A.v=8 } } A.v`,
		`class A{ static x=1; static { A.x = A.x + 41 } } A.x`,
		`class A{ static { this.k = "hi" } } A.k`,
		`class A{ #p=1; get(){return this.#p} } new A().get()`,
	}
	for _, s := range cases {
		r, err := v.Run(s)
		if err != nil {
			fmt.Printf("%-46s ERR %v\n", s, err)
			continue
		}
		fmt.Printf("%-46s => %s\n", s, r.String())
	}
}