package main

// Is the per-call `make([]value.Value, argCount)` in OP_CALL_METHOD's native
// branch the cost, or is it the native body itself?
//
// compare: a.push(i)  vs  a[i]=i   (no call at all)
// and count allocations per iteration with MemStats.

import (
	"fmt"
	"runtime"

	"github.com/samaidev/samengine/pkg/vm"
)

func measure(label, src string, iters int) {
	v := vm.New()
	// warm up so the realm and any ic are settled
	v.Run(src)

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	v2 := vm.New()
	v2.Run(src)
	runtime.ReadMemStats(&after)

	allocs := after.Mallocs - before.Mallocs
	fmt.Printf("%-18s allocs=%-8d (%.1f/iter)  bytes=%d\n",
		label, allocs, float64(allocs)/float64(iters), after.TotalAlloc-before.TotalAlloc)
}

func main() {
	const N = 50000
	measure("a.push(i)", `var a=[]; for(var i=0;i<50000;i++){ a.push(i) } a.length`, N)
	measure("a[i]=i", `var a=[]; for(var i=0;i<50000;i++){ a[i]=i } a.length`, N)
	measure("o.m()", `var o={m:function(){return 1}}; var s=0; for(var i=0;i<50000;i++){ s=s+o.m() } s`, N)
	measure("push() noarg", `var a=[]; for(var i=0;i<50000;i++){ a.length } a.length`, N)
}