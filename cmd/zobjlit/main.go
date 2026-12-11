package main

// NewObject() costs 643ns and ~6 allocations; the interpreter does NOT use it
// for literals (OP_NEW_OBJECT uses NewObjectLiteral). So measure the literal
// path instead, and see what a 3-key literal really costs at the value layer.

import (
	"fmt"
	"runtime"
	"time"

	"github.com/samaidev/samengine/pkg/value"
)

const N = 200000

func best(k int, f func()) time.Duration {
	b := time.Duration(1 << 62)
	for i := 0; i < k; i++ {
		t0 := time.Now()
		f()
		if d := time.Since(t0); d < b {
			b = d
		}
	}
	return b
}

var sink *value.Object

func allocs(f func()) (float64, float64) {
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	f()
	runtime.ReadMemStats(&b)
	return float64(b.Mallocs-a.Mallocs) / N, float64(b.TotalAlloc-a.TotalAlloc) / N
}

func main() {
	keys := []string{"x", "y", "z"}
	vals := []value.Value{value.Number(1), value.Number(2), value.Number(3)}

	dPlain := best(5, func() {
		for i := 0; i < N; i++ {
			sink = value.NewObject()
		}
	})

	dLit := best(5, func() {
		for i := 0; i < N; i++ {
			o := value.NewObjectLiteral(len(keys))
			for j, k := range keys {
				o.Set(k, vals[j])
			}
			sink = o
		}
	})

	fmt.Printf("NewObject          %8.3f ms  %6.0f ns\n", float64(dPlain.Microseconds())/1000, float64(dPlain.Nanoseconds())/N)
	fmt.Printf("NewObjectLiteral+3 %8.3f ms  %6.0f ns\n", float64(dLit.Microseconds())/1000, float64(dLit.Nanoseconds())/N)

	a1, b1 := allocs(func() {
		for i := 0; i < N; i++ {
			o := value.NewObjectLiteral(len(keys))
			for j, k := range keys {
				o.Set(k, vals[j])
			}
			sink = o
		}
	})
	fmt.Printf("literal allocs      %.1f /object,  %.0f bytes\n", a1, b1)

	// how much is Set() alone, on an already-created object?
	reuse := value.NewObjectLiteral(3)
	dSet3 := best(5, func() {
		for i := 0; i < N; i++ {
			reuse.Set("x", vals[0])
			reuse.Set("y", vals[1])
			reuse.Set("z", vals[2])
		}
	})
	fmt.Printf("3x Set (reused)    %8.3f ms  %6.0f ns  (%.0f ns each)\n",
		float64(dSet3.Microseconds())/1000, float64(dSet3.Nanoseconds())/N, float64(dSet3.Nanoseconds())/3/N)
}