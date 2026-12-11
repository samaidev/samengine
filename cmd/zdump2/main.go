package main

import (
	"fmt"
	"os"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func dump(f *bytecode.Function) {
	fmt.Printf(" fn %q (%d)\n", f.Name, len(f.Instructions))
	for i, in := range f.Instructions {
		fmt.Printf("  %3d %-20s %d\n", i, in.Op.String(), in.Operand)
	}
}

func main() {
	srcs := []string{
		`var o={x:0}; for(var i=0;i<100;i++){ o.x = o.x + 1 } o.x`,
		`var a=[0]; for(var i=0;i<100;i++){ a[0] = a[0] + 1 } a[0]`,
		`var o={x:0}; for(var i=0;i<100;i++){ o.x++ } o.x`,
	}
	if len(os.Args) > 1 {
		srcs = []string{os.Args[1]}
	}
	for _, s := range srcs {
		fmt.Println("=== " + s)
		p := parser.New(s)
		prog, err := p.ParseProgram()
		if err != nil {
			fmt.Println("parse:", err)
			continue
		}
		bf, err := compiler.Compile(prog)
		if err != nil {
			fmt.Println("compile:", err)
			continue
		}
		dump(bf)
		fmt.Println()
	}
}