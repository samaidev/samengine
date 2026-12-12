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
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: zbcfile <file.js>")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "read:", err)
		os.Exit(2)
	}
	w, _ := os.Create("/workspace/bcdump.txt")
	defer w.Close()
	p := parser.New(string(data))
	prog, perr := p.ParseProgram()
	if perr != nil {
		fmt.Fprintln(w, "parse err:", perr)
		return
	}
	fn, cerr := compiler.Compile(prog)
	if cerr != nil {
		fmt.Fprintln(w, "compile err:", cerr)
		return
	}
	dump(w, "main", fn, 0)
}
