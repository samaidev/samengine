package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func main() {
	src := `h(); function h(){ return 2 }`
	prog, _ := parser.New(src).ParseProgram()
	fn, err := compiler.Compile(prog)
	if err != nil {
		fmt.Println("err:", err)
		return
	}
	fmt.Println("locals:", fn.LocalCount)
	for j, ins := range fn.Instructions {
		fmt.Printf("  %3d %-18s %d\n", j, ins.Op.String(), ins.Operand)
	}
	for ci, c := range fn.Constants {
		switch v := c.(type) {
		case string:
			fmt.Printf("  c%d = %q\n", ci, v)
		default:
			fmt.Printf("  c%d = %T\n", ci, v)
		}
	}
}
