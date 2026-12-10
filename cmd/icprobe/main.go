package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func main() {
	srcs := []string{
		`var o={a:0}; for(var i=0;i<10;i++){ o.a++ } o.a`,
		`var a=[1,2]; a[0]`,
		`var o={a:1}; var s=0; for(var i=0;i<10;i++){ s=s+o.a } s`,
	}
	for _, s := range srcs {
		pr, _ := parser.New(s).ParseProgram()
		fn, _ := compiler.Compile(pr)
		fmt.Println("=== ", s)
		for i, ins := range fn.Instructions {
			switch ins.Op {
			case bytecode.OP_GET_PROPERTY, bytecode.OP_SET_PROPERTY,
				bytecode.OP_GET_ELEMENT, bytecode.OP_SET_ELEMENT:
				fmt.Printf("  [%3d] %-14s icSlot=%d operand=%d\n",
					i, ins.Op.String(), ins.ICSlot, ins.Operand)
			}
		}
	}
}
