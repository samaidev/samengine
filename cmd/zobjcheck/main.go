package main

// Object literal semantics after making INIT_PROP extend the shape directly
// instead of falling through to Set(). The risk is that a slots-only literal
// now never materialises its Properties map, so everything that reads the map
// (Object.keys, JSON, for-in, hasOwnProperty, spread) must still work.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

type tc struct{ name, src, want string }

func main() {
	cases := []tc{
		{"read", `var o={a:1,b:2,c:3}; o.a+o.b+o.c`, "6"},
		{"Object.keys", `var o={a:1,b:2,c:3}; Object.keys(o).join(",")`, "a,b,c"},
		{"keys order", `var o={z:1,a:2,m:3}; Object.keys(o).join(",")`, "z,a,m"},
		{"JSON", `JSON.stringify({a:1,b:"x"})`, `{"a":1,"b":"x"}`},
		{"for-in", `var o={a:1,b:2}; var s=""; for(var k in o){ s=s+k } s`, "ab"},
		{"hasOwnProperty", `var o={a:1}; o.hasOwnProperty("a")`, "true"},
		{"Object.hasOwn", `Object.hasOwn({a:1},"a")`, "true"},
		{"in operator", `var o={a:1}; "a" in o`, "true"},
		{"absent key", `var o={a:1}; o.b`, "undefined"},
		{"write existing", `var o={a:1}; o.a=9; o.a`, "9"},
		{"add after literal", `var o={a:1}; o.b=2; o.a+o.b`, "3"},
		{"add then keys", `var o={a:1}; o.b=2; Object.keys(o).join(",")`, "a,b"},
		{"delete", `var o={a:1,b:2}; delete o.a; Object.keys(o).join(",")`, "b"},
		{"nested", `var o={a:{b:{c:7}}}; o.a.b.c`, "7"},
		{"array in literal", `var o={a:[1,2,3]}; o.a[1]`, "2"},
		{"spread literal", `var a={x:1}; var b={...a,y:2}; b.x+b.y`, "3"},
		{"empty literal", `var o={}; Object.keys(o).length`, "0"},
		{"empty then add", `var o={}; o.z=1; Object.keys(o).join(",")`, "z"},
		{"computed key", `var k="dyn"; var o={[k]:5}; o.dyn`, "5"},
		{"method in literal", `var o={m:function(){return 42}}; o.m()`, "42"},
		{"shorthand", `var a=1; var o={a}; o.a`, "1"},
		{"many keys", `var o={a:1,b:2,c:3,d:4,e:5,f:6}; o.a+o.f`, "7"},
		{"literal in loop", `var s=0; for(var i=0;i<5;i++){ var o={v:i}; s=s+o.v } s`, "10"},
		{"literal each distinct", `var x={a:1},y={a:2}; x.a+","+y.a`, "1,2"},
		{"proto chain", `var o={a:1}; o.toString!==undefined`, "true"},
		{"constructor", `var o={}; o.constructor===Object`, "true"},
		{"freeze", `var o={a:1}; Object.freeze(o); o.a`, "1"},
		{"keys after freeze", `var o={a:1,b:2}; Object.freeze(o); Object.keys(o).join(",")`, "a,b"},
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
			fmt.Printf("FAIL %-20s => %-14s (want %s)\n", c.name, got, c.want)
		}
	}
	fmt.Printf("\n%d passed, %d failed\n", len(cases)-fail, fail)
}