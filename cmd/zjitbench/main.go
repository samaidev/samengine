package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/jit"
	"github.com/samaidev/samengine/pkg/parser"
	"github.com/samaidev/samengine/pkg/value"
)

func main() {
	src := `function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+i*2-1 } return s }`
	prog, _ := parser.New(src).ParseProgram()
	fnMain, _ := compiler.Compile(prog)

	var target *bytecode.Function
	for _, c := range fnMain.Constants {
		if f, ok := c.(*bytecode.Function); ok {
			target = f
		}
	}
	if target == nil {
		fmt.Println("no fn")
		return
	}
	fmt.Printf("locals=%d params=%d stackDepth=%d\n", target.LocalCount, target.ParamCount, target.StackDepth)

	bc := jit.NewBaselineCompiler()
	b := bc.Compile(target)
	if b == nil {
		fmt.Println("compile returned nil")
		return
	}
	fmt.Println("entry:", b.String())

	locals := make([]value.Value, target.LocalCount)
	locals[0] = value.Number(3) // n = 3 ; expect s = 0+1-1 + 2+2-1 + 4+3-1 = 0+3+6 = 9
	ctx := &jit.ExecContext{
		Stack:  make([]value.Value, 64),
		Locals: locals,
		This:   value.Undefined(),
	}
	fmt.Println("executing with n=3 (expect s=9) ...")
	res, fb := b.Execute(ctx)
	fmt.Printf("result=%s fallback=%v pc=%d sp=%d locals=%v\n",
		res.String(), fb, ctx.PC, ctx.SP, ctx.Locals)
}
