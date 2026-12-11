package main

// Check comparison semantics across types: JS compares strings lexicographically
// when *both* operands are strings, and numerically otherwise.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

type tc struct{ src, want, note string }

func main() {
	cases := []tc{
		{`"abc" < "abd"`, "true", "string vs string is lexicographic"},
		{`"abc" > "abd"`, "false", ""},
		{`"a" < "b"`, "true", ""},
		{`"10" < "9"`, "true", "lexicographic, NOT numeric"},
		{`"10" < 9`, "false", "mixed falls back to numeric"},
		{`10 < "9"`, "false", ""},
		{`1 < 2`, "true", ""},
		{`"Z" < "a"`, "true", "uppercase sorts first by code unit"},
		{`"" < "a"`, "true", ""},
		{`"abc" <= "abc"`, "true", ""},
		{`"b" >= "abc"`, "true", ""},
		{`null == undefined`, "true", ""},
		{`null < 1`, "true", "null coerces to 0"},
		{`undefined < 1`, "false", "undefined -> NaN"},
		{`true > 0`, "true", ""},
		{`"5" == 5`, "true", "loose equality coerces"},
		{`"5" === 5`, "false", ""},
	}
	fail := 0
	for _, c := range cases {
		v := vm.New()
		r, err := v.Run(c.src)
		got := "ERR"
		if err == nil {
			got = r.String()
		}
		if got == c.want {
			fmt.Printf("PASS %-18s = %-6s %s\n", c.src, got, c.note)
		} else {
			fail++
			fmt.Printf("FAIL %-18s = %-6s want %-6s %s\n", c.src, got, c.want, c.note)
		}
	}
	fmt.Printf("\n%d passed, %d failed\n", len(cases)-fail, fail)
}
