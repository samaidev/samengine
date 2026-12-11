package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func dump(f *bytecode.Function, d int) {
	pad := ""
	for i := 0; i < d; i++ {
		pad += "  "
	}
	fmt.Printf("%s fn %q (%d)\n", pad, f.Name, len(f.Instructions))
	for i, in := range f.Instructions {
		fmt.Printf("%s  %3d %-22v %d\n", pad, i, in.Op, in.Operand)
	}
	for _, k := range f.Constants {
		if sub, ok := k.(*bytecode.Function); ok {
			dump(sub, d+1)
		}
	}
}

func main() {
	srcs := map[string]string{
		"bitwise": `var x=0; for(var i=0;i<100;i++){ x = (x ^ i) & 0xff } x`,
		"modulo":  `var s=0; for(var i=0;i<100;i++){ s = s + i % 7 } s`,
	}
	for name, s := range srcs {
		fmt.Println("=== " + name)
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
		_ = bytecode.OP_HALT
		dump(bf, 0)
	}
}