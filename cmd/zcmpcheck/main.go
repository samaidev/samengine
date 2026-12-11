package main

// Boundary check for the fused comparison opcodes: the immediate is packed into
// the high 16 bits of Operand, which is int32. Negative immediates and immediates
// beyond +/-32767 must either round-trip correctly or be refused by the fuser.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	cases := []struct{ src, want string }{
		// in-range immediates, positive and negative
		{`var s=0; for(var i=0;i<5;i++){ s=s+1 } s`, "5"},
		{`var s=0; for(var i=0;i>-5;i--){ s=s+1 } s`, "5"},   // negative bound, uses LT/LT_LOCAL_INT
		{`var c=0; for(var i=-3;i<3;i++){ c++ } c`, "6"},     // negative start
		{`var i=0; var c=0; while(i<0){ i++ } c`, "0"},       // never enters
		{`var i=-10; var c=0; while(i<0){ i++ } i`, "0"},     // negative bound + negative start
		{`function f(n){var c=0; for(var i=0;i<n;i++){c++} return c} f(7)`, "7"},
		{`function f(n){var c=0; for(var i=-4;i<n;i++){c++} return c} f(2)`, "6"},
		// out-of-range immediate must not be fused (fuser refuses) and must still work
		{`var c=0; for(var i=0;i<100000;i++){c++} c`, "100000"},
		{`var c=0; for(var i=100000;i>0;i--){c++} c`, "100000"},
		// exactly at the boundaries
		{`var c=0; for(var i=0;i<32767;i++){c++} c`, "32767"},
		{`var c=0; for(var i=0;i<32768;i++){c++} c`, "32768"},
		{`var c=0; for(var i=0;i>-32768;i--){c++} c`, "32768"},
	}
	fail := 0
	for _, c := range cases {
		v := vm.New()
		r, err := v.Run(c.src)
		got := "ERR:" + fmt.Sprint(err)
		if err == nil {
			got = r.String()
		}
		if got == c.want {
			fmt.Println("PASS", c.src[:min(40, len(c.src))])
		} else {
			fail++
			fmt.Printf("FAIL %-46s got %-8s want %s\n", c.src[:min(46, len(c.src))], got, c.want)
		}
	}
	fmt.Printf("\n%d cases, %d failed\n", len(cases), fail)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}