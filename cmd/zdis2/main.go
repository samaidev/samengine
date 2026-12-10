package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func dumpFn(name string, fn *bytecode.Function) {
	fmt.Printf("\n=== %s  (locals=%d params=%d) ===\n", name, fn.LocalCount, fn.ParamCount)
	for i, ins := range fn.Instructions {
		fmt.Printf("  %-4d %-22s %d\n", i, bytecode.OpcodeNames[ins.Op], ins.Operand)
	}
}

func main() {
	src := `function g(a){ return a*a } function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+g(i) } return s }`
	prog, _ := parser.New(src).ParseProgram()
	fn, err := compiler.Compile(prog)
	if err != nil {
		fmt.Println("compile err:", err)
		return
	}
	for _, c := range fn.Constants {
		if f, ok := c.(*bytecode.Function); ok {
			dumpFn(f.Name, f)
		}
	}
}