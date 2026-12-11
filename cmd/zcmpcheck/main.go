package main

// Semantic check for the fused comparison opcodes. Fusion must not change any
// result: every loop shape that now hits GT/GTE/LTE_LOCAL_INT is exercised
// against its expected value, including negative and out-of-range bounds where
// the fuser should decline to fuse.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	cases := []struct{ name, src, want string }{
		// GT: i > 0
		{"gt down", `var s=0; for(var i=5;i>0;i--){s++} s`, "5"},
		{"gt negative bound", `var s=0; for(var i=0;i>-5;i--){s++} s`, "5"},
		{"gt zero iterations", `var s=0; for(var i=0;i>0;i--){s++} s`, "0"},
		{"gt fn", `function f(n){var c=0; for(var i=n;i>0;i--){c++} return c} f(9)`, "9"},

		// GTE: i >= 0
		{"gte down", `var s=0; for(var i=5;i>=0;i--){s++} s`, "6"},
		{"gte negative", `var s=0; for(var i=-1;i>=-4;i--){s++} s`, "4"},
		{"gte zero iterations", `var s=0; for(var i=-1;i>=0;i--){s++} s`, "0"},
		{"gte fn", `function f(n){var c=0; for(var i=n;i>=0;i--){c++} return c} f(4)`, "5"},

		// LTE: i <= n
		{"lte up", `var s=0; for(var i=0;i<=5;i++){s++} s`, "6"},
		{"lte negative bound", `var s=0; for(var i=-3;i<=-1;i++){s++} s`, "3"},
		{"lte zero iterations", `var s=0; for(var i=1;i<=0;i++){s++} s`, "0"},
		{"lte fn", `function f(n){var c=0; for(var i=0;i<=n;i++){c++} return c} f(6)`, "7"},

		// LT still correct alongside the new ones
		{"lt up", `var s=0; for(var i=0;i<5;i++){s++} s`, "5"},

		// comparison results themselves must be booleans of the right value
		{"cmp result lt", `var i=3; i<5`, "true"},
		{"cmp result gt", `var i=3; i>5`, "false"},
		{"cmp result gte", `var i=5; i>=5`, "true"},
		{"cmp result lte", `var i=5; i<=4`, "false"},

		// loop bodies that use the comparison value, not just as a guard
		{"nested cmp", `var c=0; for(var i=0;i<3;i++){ for(var j=0;j>=0;j--){ c++ } } c`, "3"},
		{"cmp in while", `var i=0; while(i<=4){ i++ } i`, "5"},

		// out-of-range immediates: fuser declines, semantics must hold
		{"big bound lt", `var c=0; for(var i=0;i<40000;i++){c++} c`, "40000"},
		{"big bound lte", `var c=0; for(var i=0;i<=39999;i++){c++} c`, "40000"},
		{"big bound gt", `var c=0; for(var i=40000;i>0;i--){c++} c`, "40000"},
		{"big bound gte", `var c=0; for(var i=39999;i>=0;i--){c++} c`, "40000"},

		// boundary immediates (the int16 edge)
		{"edge 32767 lte", `var c=0; for(var i=0;i<=32767;i++){c++} c`, "32768"},
		{"edge 32768 lte", `var c=0; for(var i=0;i<=32768;i++){c++} c`, "32769"},
		{"edge -32768 gte", `var c=0; for(var i=0;i>=-32768;i--){c++} c`, "32769"},

		// comparison against a non-integer / non-number literal must not be fused
		{"float bound", `var c=0; for(var i=0;i<2.5;i++){c++} c`, "3"},
		{"string compare", `var s=""; for(var i=0;i<3;i++){s=s+"x"} s`, "xxx"},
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
			fmt.Printf("PASS %s\n", c.name)
		} else {
			fail++
			fmt.Printf("FAIL %-22s got %-10s want %s\n", c.name, got, c.want)
		}
	}
	fmt.Printf("\n%d cases, %d failed\n", len(cases), fail)
}