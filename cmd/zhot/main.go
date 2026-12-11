package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func dump(label, src string) {
	fmt.Println("=== " + label)
	p := parser.New(src)
	prog, err := p.ParseProgram()
	if err != nil {
		fmt.Println("parse:", err)
		return
	}
	bf, err := compiler.Compile(prog)
	if err != nil {
		fmt.Println("compile:", err)
		return
	}
	fmt.Printf("  (%d instructions)\n", len(bf.Instructions))
	for i, in := range bf.Instructions {
		fmt.Printf("  %3d %-20s %d\n", i, in.Op.String(), in.Operand)
	}
	fmt.Println()
}

func main() {
	dump("array push", `var a=[]; for(var i=0;i<50;i++){ a.push(i) } a.length`)
	dump("obj literal", `var s=0; for(var i=0;i<20;i++){ var o={x:1,y:2,z:3}; s=s+o.y } s`)
	dump("string concat", `var s=""; for(var i=0;i<50;i++){ s=s+"x" } s.length`)
}