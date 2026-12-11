package main

import (
	"fmt"
	"os"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func dumpFn(w *os.File, fn *bytecode.Function, depth int) {
	pad := ""
	for i := 0; i < depth; i++ {
		pad += "  "
	}
	fmt.Fprintf(w, "%sfn %q locals=%d\n", pad, fn.Name, fn.LocalCount)
	for i, ins := range fn.Instructions {
		fmt.Fprintf(w, "%s  %3d %-24s %d\n", pad, i, ins.Op.String(), ins.Operand)
	}
	for _, c := range fn.Constants {
		if sub, ok := c.(*bytecode.Function); ok {
			dumpFn(w, sub, depth+1)
		}
	}
}

func main() {
	out := os.Getenv("ZOUT")
	if out == "" {
		out = "/workspace/disasm_out.txt"
	}
	w, err := os.Create(out)
	if err != nil {
		fmt.Println("create:", err)
		return
	}
	defer w.Close()

	srcs := []string{
		`function f(o){ o.count++; return o.count }`,
		`function g(o){ return ++o.n }`,
		`function h(){ var o={n:0}; for(var i=0;i<3;i++){ o.n++ } return o.n }`,
	}
	for _, src := range srcs {
		fmt.Fprintf(w, "=== %s\n", src)
		p := parser.New(src)
		prog, err := p.ParseProgram()
		if err != nil {
			fmt.Fprintf(w, "parse error: %v\n", err)
			continue
		}
		fn, err := compiler.Compile(prog)
		if err != nil {
			fmt.Fprintf(w, "compile error: %v\n", err)
			continue
		}
		dumpFn(w, fn, 0)
	}
}
