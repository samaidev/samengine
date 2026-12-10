package main

import (
	"fmt"
	"runtime"

	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
	"github.com/samaidev/samengine/pkg/vm"
)

func allocsOf(src string) uint64 {
	prog, _ := parser.New(src).ParseProgram()
	fn, _ := compiler.Compile(prog)
	var m0, m1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m0)
	v := vm.New()
	v.RunBytecode(fn)
	runtime.ReadMemStats(&m1)
	return m1.Mallocs - m0.Mallocs
}

func main() {
	cases := map[string]string{
		"0 calls (setup only)": `var s=0; for(var i=0;i<1;i++){ s=s+i } s`,
		"1 call":               `function f(x){return x+1} f(1)`,
		"10 calls":             `function f(x){return x+1} var s=0; for(var i=0;i<10;i++){ s=s+f(i) } s`,
		"100 calls":            `function f(x){return x+1} var s=0; for(var i=0;i<100;i++){ s=s+f(i) } s`,
		"1000 calls":           `function f(x){return x+1} var s=0; for(var i=0;i<1000;i++){ s=s+f(i) } s`,
	}
	for _, k := range []string{"0 calls (setup only)", "1 call", "10 calls", "100 calls", "1000 calls"} {
		fmt.Printf("%-22s %8d allocs\n", k, allocsOf(cases[k]))
	}
}
