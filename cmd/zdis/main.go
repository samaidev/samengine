package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func name(op bytecode.Opcode) string {
	if int(op) < len(bytecode.OpcodeNames) && bytecode.OpcodeNames[op] != "" {
		return bytecode.OpcodeNames[op]
	}
	return fmt.Sprintf("OP(%d)", op)
}

func dump(f *bytecode.Function, label string) {
	fmt.Printf("=== %s locals=%d params=%d ===\n", label, f.LocalCount, f.ParamCount)
	for pc, ins := range f.Instructions {
		fmt.Printf("  %3d  %-26s %d\n", pc, name(ins.Op), ins.Operand)
	}
}

func main() {
	src := `(function(){let x=1; { let x=2; } return x})()`
	prog, _ := parser.New(src).ParseProgram()
	fn, err := compiler.Compile(prog)
	if err != nil {
		fmt.Println("compile:", err)
		return
	}
	dump(fn, "main")
	for i, cst := range fn.Constants {
		if sub, ok := cst.(*bytecode.Function); ok {
			dump(sub, fmt.Sprintf("const[%d]", i))
		}
	}
}