package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func main() {
	src := `var out="none"; async function f(){ var x = await 5; out = "v"+x } f(); out`
	p := parser.New(src)
	prog, err := p.ParseProgram()
	if err != nil {
		fmt.Println("parse err:", err)
		return
	}
	fn, err := compiler.Compile(prog)
	if err != nil {
		fmt.Println("compile err:", err)
		return
	}
	for i, ins := range fn.Instructions {
		fmt.Printf("%3d %s %d %d\n", i, ins.Op.String(), ins.Operand, ins.Operand2)
	}
	fmt.Println("--- constants ---")
	for i, cst := range fn.Constants {
		switch v := cst.(type) {
		case string:
			fmt.Printf("%d string %q\n", i, v)
		default:
			fmt.Printf("%d %T\n", i, cst)
		}
	}
}
