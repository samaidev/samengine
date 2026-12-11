package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func dump(f *bytecode.Function, d int) int {
	pad := ""
	for i := 0; i < d; i++ {
		pad += "  "
	}
	fmt.Printf("%s fn %q  (%d instructions)\n", pad, f.Name, len(f.Instructions))
	for i, in := range f.Instructions {
		fmt.Printf("%s  %3d %-22v %d\n", pad, i, in.Op, in.Operand)
	}
	n := len(f.Instructions)
	for _, k := range f.Constants {
		if sub, ok := k.(*bytecode.Function); ok {
			n += dump(sub, d+1)
		}
	}
	return n
}

func main() {
	srcs := []string{
		`var s=0; for(var i=0;i<100;i++){ s = s + i*2 - 1 } s`,
		`function loop(n){ var s=0; for(var i=0;i<n;i++){ s=s+i*2-1 } return s } loop(10)`,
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
		fmt.Printf("total after fusion: %d\n", dump(bf, 0))
	}
}