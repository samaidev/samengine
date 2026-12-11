package main

// zopid: dump fused bytecode for realistic loop shapes, so fusion patterns are
// chosen from what the compiler actually emits rather than from intuition.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
)

func dump(title, src string) {
	fmt.Println("=== " + title)
	p := parser.New(src)
	prog, err := p.ParseProgram()
	if err != nil {
		fmt.Println("  parse:", err)
		return
	}
	f, err := compiler.Compile(prog)
	if err != nil {
		fmt.Println("  compile:", err)
		return
	}
	fmt.Printf("  (%d instructions)\\n", len(f.Instructions))
	for i, in := range f.Instructions {
		fmt.Printf("  %3d %-22v %d\\n", i, bytecode.OpcodeNames[in.Op], in.Operand)
	}
}

func main() {
	dump("counter accumulate", `var s=0; for(var i=0;i<100;i++){ s = s + i*2 - 1 } s`)
	dump("simple sum", `var s=0; for(var i=0;i<100;i++){ s = s + i } s`)
	dump("array fill", `var a=[]; for(var i=0;i<100;i++){ a.push(i) } a.length`)
	dump("property accumulate", `var o={x:0}; for(var i=0;i<100;i++){ o.x = o.x + 1 } o.x`)
	dump("two counters", `var s=0,a=0; for(var i=0;i<10;i++){ a = a + 2; s = s + a } s`)
	dump("while down", `var n=100,s=0; while(n > 0){ s = s + n; n = n - 1 } s`)
	dump("compare locals", `function f(a,b){ if(a < b) return 1; return 0 } f(1,2)`)
}