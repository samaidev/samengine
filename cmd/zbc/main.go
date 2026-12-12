package main

import (
	"fmt"
	"os"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func dump(w *os.File, name string, fn *bytecode.Function, depth int) {
	ind := ""
	for i := 0; i < depth; i++ {
		ind += "  "
	}
	fmt.Fprintf(w, "%s=== %s locals=%d params=%d\n", ind, name, fn.LocalCount, fn.ParamCount)
	for pc, in := range fn.Instructions {
		nm := "?"
		if int(in.Op) < len(bytecode.OpcodeNames) {
			nm = bytecode.OpcodeNames[in.Op]
		}
		fmt.Fprintf(w, "%s%4d %-22s op=%-8d extra=%-6d ic=%d\n", ind, pc, nm, in.Operand, in.Extra, in.ICSlot)
	}
	for i, c := range fn.Constants {
		fmt.Fprintf(w, "%s  const[%d] = %#v\n", ind, i, c)
	}
	for i, c := range fn.Constants {
		if sub, ok := c.(*bytecode.Function); ok {
			dump(w, fmt.Sprintf("%s/sub%d", name, i), sub, depth+1)
		}
	}
}

func main() {
	w, _ := os.Create("/workspace/bc7.txt")
	defer w.Close()
	src := `function f(){var o={n:0};for(var i=0;i<1000;i++){o.n+=1;}return o.n}
function g(){var o={n:0};for(var i=0;i<1000;i++){o.n++;}return o.n}`
	p := parser.New(src)
	prog, err := p.ParseProgram()
	if err != nil {
		fmt.Fprintln(w, "parse err:", err)
		return
	}
	fn, err := compiler.Compile(prog)
	if err != nil {
		fmt.Fprintln(w, "compile err:", err)
		return
	}
	dump(w, "main", fn, 0)
}
