package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func main() {
	src := `var a=[0]; a[0]++ + a[0]++`
	prog, _ := parser.New(src).ParseProgram()
	fn, err := compiler.Compile(prog)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("=== main locals=%d ===\n", fn.LocalCount)
	for j, ins := range fn.Instructions {
		fmt.Printf("  %3d %-18s %d\n", j, ins.Op.String(), ins.Operand)
	}
}