package main

// Broader semantic sweep: the string-comparison bug suggests other operators may
// have similar holes. These are all things a JS engine must get exactly right.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

type tc struct{ src, want, note string }

func main() {
	cases := []tc{
		// === / !== with objects must be identity, not structural
		{`({}) === ({})`, "false", "distinct objects"},
		{`var o={}; o === o`, "true", "same object"},
		{`[] === []`, "false", ""},
		{`null === null`, "true", ""},
		{`NaN === NaN`, "false", ""},
		{`0 === -0`, "true", ""},

		// == coercion table
		{`null == 0`, "false", "null only equals undefined"},
		{`undefined == 0`, "false", ""},
		{`"" == 0`, "true", ""},
		{`" " == 0`, "true", ""},
		{`[] == 0`, "true", "empty array -> empty string -> 0"},
		{`[0] == 0`, "true", ""},
		{`[1] == 1`, "true", ""},
		{`[1,2] == "1,2"`, "true", ""},
		{`true == 1`, "true", ""},
		{`false == 0`, "true", ""},
		{`false == ""`, "true", ""},

		// arithmetic edge cases
		{`"" - 1`, "-1", ""},
		{`null + 1`, "1", ""},
		{`undefined + 1`, "NaN", ""},
		{`[] + []`, "", "both coerce to empty string"},
		{`[] + {}`, "[object Object]", ""},
		{`1/0`, "Infinity", ""},
		{`-1/0`, "-Infinity", ""},
		{`0/0`, "NaN", ""},
		{`1%0`, "NaN", ""},

		// string ordering / code units
		{`"abc".localeCompare("abd") < 0`, "true", ""},
		{`"a".charCodeAt(0)`, "97", ""},
		{`"A" < "a"`, "true", "65 < 97"},

		// typeof
		{`typeof null`, "object", ""},
		{`typeof undefined`, "undefined", ""},
		{`typeof function(){}`, "function", ""},
		{`typeof []`, "object", ""},

		// spread / rest
		{`Math.max(...[1,5,3])`, "5", ""},
		{`[...[1,2], 3].length`, "3", ""},
		{`var r; var [a,...r] = [1,2,3]; r.length`, "2", ""},

		// template literals
		{"`a${1+1}b`", "a2b", ""},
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
			fmt.Printf("PASS %-32s = %s\n", c.src, got)
		} else {
			fail++
			fmt.Printf("FAIL %-32s = %-14s want %-14s %s\n", c.src, got, c.want, c.note)
		}
	}
	fmt.Printf("\n%d passed, %d failed\n", len(cases)-fail, fail)
}
