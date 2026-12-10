package main

import (
	"fmt"
	"os"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func dump(fn *bytecode.Function, indent string, depth int) {
	if depth > 2 {
		return
	}
	fmt.Printf("%s=== %q locals=%d params=%d\n", indent, fn.Name, fn.LocalCount, fn.ParamCount)
	for j, ins := range fn.Instructions {
		consts := ""
		fmt.Printf("%s  %3d %-18s %d\n", indent, j, ins.Op.String(), ins.Operand)
		_ = consts
	}
	for _, cst := range fn.Constants {
		if bf, ok := cst.(*bytecode.Function); ok {
			dump(bf, indent+"    ", depth+1)
		}
	}
}

func main() {
	src := `(function(){ return f(); function f(){ return 4 } })()`
	if len(os.Args) > 1 {
		src = os.Args[1]
	}
	prog, err := parser.New(src).ParseProgram()
	if err != nil {
		fmt.Println("parse:", err)
		return
	}
	fn, err := compiler.Compile(prog)
	if err != nil {
		fmt.Println("compile:", err)
		return
	}
	dump(fn, "", 0)
}
