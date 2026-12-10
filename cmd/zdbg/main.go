package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	srcs := []string{
		`class A{ #p=1; get(){return this.#p} } new A().get()`,
		`class A{ x=1; get(){return this.x} } new A().get()`,
		`class A{ #p=1; get(){return this.#p} }`,
	}
	for _, src := range srcs {
		fmt.Println("=== " + src)
		p := parser.New(src)
		prog, err := p.ParseProgram()
		if err != nil {
			fmt.Println("  parse error:", err)
			continue
		}
		c := compiler.New()
		_ = c
		_ = prog
		// Use the VM's own compile entry point so we see exactly what runs.
		bf, err := vm.CompileProgram(prog)
		if err != nil {
			fmt.Println("  compile error:", err)
			continue
		}
		fmt.Println("  consts:", bf.Constants)
		for i, ins := range bf.Code {
			fmt.Printf("   %3d %-24v A=%v B=%v\n", i, ins.Op, ins.A, ins.B)
		}
	}
}
