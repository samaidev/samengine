package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func main() {
	src := `function g(a){ return a*a } function f(){ var s=0; for(var i=0;i<1;i++){ s=s+g(i) } return s } f()`
	prog, _ := parser.New(src).ParseProgram()
	fn, err := compiler.Compile(prog)
	if err != nil {
		fmt.Println("err:", err)
		return
	}
	fmt.Println("--- MAIN ---")
	for i, ins := range fn.Instructions {
		fmt.Printf("  %-3d %-22s %d\n", i, bytecode.OpcodeNames[ins.Op], ins.Operand)
	}
	fmt.Println("\nconstants:")
	for i, c := range fn.Constants {
		switch v := c.(type) {
		case *bytecode.Function:
			fmt.Printf("  [%d] *Function name=%q\n", i, v.Name)
		case string:
			fmt.Printf("  [%d] string %q\n", i, v)
		default:
			fmt.Printf("  [%d] %T %v\n", i, c, c)
		}
	}
}