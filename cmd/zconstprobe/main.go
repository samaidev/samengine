package main

// How expensive is the `Constants[i].(string)` interface assertion that every
// OP_GET_PROPERTY / OP_SET_PROPERTY performs to recover the property name?
//
// If it is significant, caching resolved names per instruction pays for itself.

import (
	"fmt"
	"time"
)

const N = 5_000_000

var (
	konst = func() []interface{} {
		s := make([]interface{}, 32)
		for i := range s {
			s[i] = fmt.Sprintf("propName%d", i)
		}
		return s
	}()
	pre = func() []string {
		s := make([]string, 32)
		for i := range s {
			s[i] = s[i] // filled below
		}
		for i := range s {
			s[i] = fmt.Sprintf("propName%d", i)
		}
		return s
	}()
	keep int
)

// assert: recover the name through an interface assertion each time
func withAssert() int {
	n := 0
	for i := 0; i < N; i++ {
		name := konst[i&31].(string)
		n += len(name)
	}
	return n
}

// cached: the name was resolved once, at compile time
func withCached() int {
	n := 0
	for i := 0; i < N; i++ {
		name := pre[i&31]
		n += len(name)
	}
	return n
}

func bestOf(k int, f func() int) time.Duration {
	best := time.Duration(1 << 62)
	for i := 0; i < k; i++ {
		t0 := time.Now()
		keep = f()
		if d := time.Since(t0); d < best {
			best = d
		}
	}
	return best
}

func main() {
	da := bestOf(7, withAssert)
	dc := bestOf(7, withCached)
	fmt.Printf("interface assert  %8.3f ms\n", float64(da.Microseconds())/1000)
	fmt.Printf("pre-resolved      %8.3f ms   %.2fx\n", float64(dc.Microseconds())/1000,
		float64(da)/float64(dc))
	fmt.Printf("=> per-op saving  %.2f ns\n", float64(da-dc)/N*1000)
}