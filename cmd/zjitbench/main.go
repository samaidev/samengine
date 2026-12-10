package main

import (
	"fmt"
	"time"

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
		fmt.Println("no nested fn")
		return
	}

	bc := jit.NewBaselineCompiler()
	args := []value.Value{value.Number(1000)}

	// warm past the 30-call threshold
	for i := 0; i < 40; i++ {
		bc.TryExecute(target, value.Undefined(), args, nil)
	}
	compiled, _ := bc.Stats()
	fmt.Printf("compiled=%d\n", compiled)

	best := time.Hour
	var res value.Value
	fallbacks := 0
	for i := 0; i < 300; i++ {
		t := time.Now()
		r, _, ok := bc.TryExecute(target, value.Undefined(), args, nil)
		if d := time.Since(t); d < best {
			best = d
		}
		if !ok {
			fallbacks++
		}
		res = r
	}
	fmt.Printf("jit  best %8.2f us  result=%s  fallbacks=%d\n",
		float64(best.Nanoseconds())/1000, res.String(), fallbacks)
}
