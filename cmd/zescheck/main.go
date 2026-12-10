package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

type tc struct{ name, src, want string }

func main() {
	cases := []tc{
		// ---- ES2022 private class members ----
		{"priv field read", `class A{ #p=1; get(){return this.#p} } new A().get()`, "1"},
		{"priv field write", `class A{ #p=0; s(v){this.#p=v} g(){return this.#p} } var a=new A(); a.s(9); a.g()`, "9"},
		{"priv field update", `class A{ #p=1; inc(){return ++this.#p} } new A().inc()`, "2"},
		{"priv uninitialised", `class A{ #p; g(){return this.#p} } new A().g()`, "undefined"},
		{"priv in arithmetic", `class A{ #n=5; d(){return this.#n*2} } new A().d()`, "10"},
		{"private method", `class A{ #hi(){return "hi"} run(){return this.#hi()} } new A().run()`, "hi"},
		{"static priv field", `class A{ static #s=5; static g(){return A.#s} } A.g()`, "5"},
		{"ctor assigns priv", `class A{ constructor(){this.#x=7} #x; g(){return this.#x} } new A().g()`, "7"},
		{"priv per-class isolation", `class A{ #p=1; g(){return this.#p} } class B extends A{ #p=2; g2(){return this.#p} } var b=new B(); b.g()+","+b.g2()`, "1,2"},
		{"priv hidden from JSON", `class A{ #p=1; q=2 } JSON.stringify(new A())`, `{"q":2}`},
		{"priv hidden from keys", `class A{ #p=1 } Object.keys(new A()).length`, "0"},
		{"priv hidden from gOPN", `class A{ #p=1 } Object.getOwnPropertyNames(new A()).indexOf("#p")`, "-1"},

		// ---- ES2022 static blocks ----
		{"static block basic", `class A{ static { A.v=8 } } A.v`, "8"},
		{"static block after field", `class A{ static x=1; static { A.x=A.x+41 } } A.x`, "42"},
		{"static block this", `class A{ static { this.k="hi" } } A.k`, "hi"},
		{"static block order", `var log=""; class A{ static { log+="b" } } log+="after"`, "bafter"},

		// ---- instance fields (regression: must not be shared) ----
		{"field default", `class A{ x=1 } new A().x`, "1"},
		{"field not shared", `class A{ x=1 } var a=new A(),b=new A(); a.x=9; b.x`, "1"},
		{"ctor overrides field", `class A{ y=1; constructor(){this.y=3} } new A().y`, "3"},
		{"field before ctor body", `class A{ #x; constructor(){this.#x=5} g(){return this.#x} } new A().g()`, "5"},

		// ---- ES2023 array copy methods ----
		{"toSorted", `[3,1,2].toSorted().join(",")`, "1,2,3"},
		{"toSorted keeps src", `var a=[3,1,2]; a.toSorted(); a.join(",")`, "3,1,2"},
		{"toReversed", `[1,2,3].toReversed().join(",")`, "3,2,1"},
		{"with", `[1,2,3].with(1,9).join(",")`, "1,9,3"},
		{"toSpliced", `[1,2,3].toSpliced(0,1).join(",")`, "2,3"},
		{"findLast", `[1,2,3,4].findLast(x=>x%2==0)`, "4"},
		{"findLastIndex", `[1,2,3,4].findLastIndex(x=>x%2==0)`, "3"},

		// ---- misc modern ----
		{"Object.hasOwn", `Object.hasOwn({a:1},"a")`, "true"},
		{"Object.hasOwn proto", `Object.hasOwn({},"toString")`, "false"},
		{"Error cause", `new Error("m",{cause:"c"}).cause`, "c"},
		{"Object.is -0", `Object.is(-0,0)`, "false"},
		{"Object.is NaN", `Object.is(NaN,NaN)`, "true"},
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
			fmt.Printf("PASS %-30s\n", c.name)
		} else {
			fail++
			fmt.Printf("FAIL %-30s => %-12s (want %s)\n", c.name, got, c.want)
		}
	}
	fmt.Printf("\n%d passed, %d failed\n", len(cases)-fail, fail)
}
