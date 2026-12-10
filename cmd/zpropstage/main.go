package main

// Second probe: where does the ~890ns/property-op actually go?
// Break the property read into its stages and time each in isolation, so we
// optimize the stage that matters instead of guessing.

import (
	"fmt"
	"time"

	"github.com/samaidev/samengine/pkg/value"
)

const N = 2_000_000

var sink value.Value

func bestOf(k int, f func()) time.Duration {
	best := time.Duration(1 << 62)
	for i := 0; i < k; i++ {
		t0 := time.Now()
		f()
		if d := time.Since(t0); d < best {
			best = d
		}
	}
	return best
}

func main() {
	// build an object with a few properties
	o := value.NewObject()
	o.Set("x", value.Number(0))
	o.Set("y", value.Number(1))
	o.Set("z", value.Number(2))

	hc := o.HiddenClass
	fmt.Printf("HiddenClass=%v slots=%d\n", hc != nil, len(o.Slots))

	// 1. pure slot read (what the IC fast path does on a hit)
	dSlot := bestOf(5, func() {
		for i := 0; i < N; i++ {
			sink = o.Slots[0]
		}
	})

	// 2. SlotFor lookup (what a cache miss does)
	dSlotFor := bestOf(5, func() {
		for i := 0; i < N; i++ {
			if s := hc.SlotFor("x"); s >= 0 {
				sink = o.Slots[s]
			}
		}
	})

	// 3. full Object.Get (slow path)
	dGet := bestOf(5, func() {
		for i := 0; i < N; i++ {
			v, _ := o.Get("x")
			sink = v
		}
	})

	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
	fmt.Printf("slot read         %8.3f ms   %.2f ns/op\n", ms(dSlot), float64(dSlot.Nanoseconds())/N)
	fmt.Printf("SlotFor + read    %8.3f ms   %.2f ns/op\n", ms(dSlotFor), float64(dSlotFor.Nanoseconds())/N)
	fmt.Printf("Object.Get        %8.3f ms   %.2f ns/op\n", ms(dGet), float64(dGet.Nanoseconds())/N)
	fmt.Printf("sink=%v\n", sink)
}