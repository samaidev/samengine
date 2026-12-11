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
		fmt.Printf("%s  %3d %-22s %d\n", pad, i, in.Op.String(), in.Operand)
	}
	for _, k := range f.Constants {
		if sub, ok := k.(*bytecode.Function); ok {
			dump(sub, d+1)
		}
	}
}

func main() {
	srcs := []struct{ name, src string }{
		{"global postfix", `var g=0; g++`},
		{"global postfix value", `var g=0; var a=g++`},
		{"global prefix", `var g=0; ++g`},
		{"global prefix value", `var g=0; var a=++g`},
		{"local prefix", `function f(){var n=0; return ++n} f()`},
		{"prop update", `var o={n:0}; o.n++`},
	}
	for _, t := range srcs {
		fmt.Println("=== " + t.name)
		p := parser.New(t.src)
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
		dump(bf, 0)
	}
}