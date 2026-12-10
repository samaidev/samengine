package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func main() {
	src := `var s=0; for(var i=0;i<100;i++){ s=s+i*2-1 } s`
	prog, err := parser.New(src).ParseProgram()
	if err != nil {
		fmt.Println("parse err:", err)
		return
	}
	fn, err := compiler.Compile(prog)
	if err != nil {
		fmt.Println("compile err:", err)
		return
	}
	fmt.Println("constants:", fn.Constants)
	fmt.Printf("%-5s %-8s %-8s %s\n", "pc", "op", "operand", "ic")
	for pc, ins := range fn.Instructions {
		fmt.Printf("%-5d %-8d %-8d %d\n", pc, int(ins.Op), ins.Operand, ins.ICSlot)
	}
}
