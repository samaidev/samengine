package main

// Object literals are ~2.9us each. Where does that go?
// Three suspects: the Object allocation itself, the HiddenClass transition per
// INIT_PROP, and the Properties map write that INIT_PROP also performs.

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

func main() {
	var keep *value.Object
	_ = keep

	// 1. bare object allocation
	dNew := best(5, func() {
		for i := 0; i < N; i++ {
			keep = value.NewObject()
		}
	})

	// 2. + three Set() calls (what INIT_PROP does per property)
	dSet := best(5, func() {
		for i := 0; i < N; i++ {
			o := value.NewObject()
			o.Set("x", value.Number(1))
			o.Set("y", value.Number(2))
			o.Set("z", value.Number(3))
			keep = o
		}
	})

	fmt.Printf("NewObject            %8.3f ms  %6.0f ns\n", float64(dNew.Microseconds())/1000, float64(dNew.Nanoseconds())/N)
	fmt.Printf("NewObject+3 Set      %8.3f ms  %6.0f ns  (Set = %.0f ns each)\n",
		float64(dSet.Microseconds())/1000, float64(dSet.Nanoseconds())/N,
		float64((dSet-dNew).Nanoseconds())/3/N)

	// allocation counts
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	for i := 0; i < N; i++ {
		o := value.NewObject()
		o.Set("x", value.Number(1))
		o.Set("y", value.Number(2))
		o.Set("z", value.Number(3))
		keep = o
	}
	runtime.ReadMemStats(&b)
	fmt.Printf("allocs/object        %.1f   bytes/object %.0f\n",
		float64(b.Mallocs-a.Mallocs)/N, float64(b.TotalAlloc-a.TotalAlloc)/N)
}