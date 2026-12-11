package main

// Where does a.push(i) spend its ~3.4us? Split the call path:
//   1. native push into ArrayData directly (what it *should* cost)
//   2. the JS-level CallValue on a native method
//   3. the full OP_CALL_METHOD via the VM
//
// If (1) is cheap and (3) is expensive, the win is in the call path, not in push.

import (
	"fmt"
	"time"

	"github.com/samaidev/samengine/pkg/vm"
)

const N = 50000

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

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func main() {
	// 3. full interpreter path
	dVM := best(5, func() {
		v := vm.New()
		v.Run(`var a=[]; for(var i=0;i<50000;i++){ a.push(i) } a.length`)
		if v.LastError() != nil {
			fmt.Println("err:", v.LastError())
		}
	})

	// 2. plain array index assignment (no native call at all)
	dIdx := best(5, func() {
		v := vm.New()
		v.Run(`var a=[]; for(var i=0;i<50000;i++){ a[i]=i } a.length`)
		if v.LastError() != nil {
			fmt.Println("err:", v.LastError())
		}
	})

	// 1b. method call with no work: a.concat() style is too heavy; use a.valueOf-free
	dNoop := best(5, func() {
		v := vm.New()
		v.Run(`var o={m:function(){return 1}}; var s=0; for(var i=0;i<50000;i++){ s=s+o.m() } s`)
		if v.LastError() != nil {
			fmt.Println("err:", v.LastError())
		}
	})

	fmt.Printf("a.push(i)       %8.3f ms  %6.0f ns/op\n", ms(dVM), float64(dVM.Nanoseconds())/N)
	fmt.Printf("a[i]=i          %8.3f ms  %6.0f ns/op\n", ms(dIdx), float64(dIdx.Nanoseconds())/N)
	fmt.Printf("o.m() js call   %8.3f ms  %6.0f ns/op\n", ms(dNoop), float64(dNoop.Nanoseconds())/N)
}