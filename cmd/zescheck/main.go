package main

// zescheck: quick ES feature-coverage sweep. Each case runs in its own VM so an
// inline cache or global from one case cannot affect the next.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

type tc struct{ name, src, want string }

func main() {
	cases := []tc{
		// ES2022 private class members
		{"priv read", `class A{ #p=1; g(){return this.#p} } new A().g()`, "1"},
		{"priv write", `class A{ #p=0; s(v){this.#p=v} g(){return this.#p} } var a=new A(); a.s(9); a.g()`, "9"},
		{"priv update", `class A{ #p=1; inc(){return ++this.#p} } new A().inc()`, "2"},
		{"priv uninit", `class A{ #p; g(){return this.#p} } new A().g()`, "undefined"},
		{"priv method", `class A{ #hi(){return "hi"} r(){return this.#hi()} } new A().r()`, "hi"},
		{"static priv", `class A{ static #s=5; static g(){return A.#s} } A.g()`, "5"},
		{"ctor priv", `class A{ constructor(){this.#x=7} #x; g(){return this.#x} } new A().g()`, "7"},
		{"priv isolated", `class A{ #p=1; g(){return this.#p} } class B extends A{ #p=2; g2(){return this.#p} } var b=new B(); b.g()+","+b.g2()`, "1,2"},
		{"priv not in json", `class A{ #p=1; q=2 } JSON.stringify(new A())`, `{"q":2}`},
		{"priv not in keys", `class A{ #p=1 } Object.keys(new A()).length`, "0"},

		// ES2022 static blocks
		{"static block", `class A{ static { A.v=8 } } A.v`, "8"},
		{"static block order", `class A{ static x=1; static { A.x=A.x+41 } } A.x`, "42"},
		{"static block this", `class A{ static { this.k="hi" } } A.k`, "hi"},

		// instance fields
		{"field default", `class A{ x=1 } new A().x`, "1"},
		{"field not shared", `class A{ x=1 } var a=new A(),b=new A(); a.x=9; b.x`, "1"},
		{"ctor overrides", `class A{ y=1; constructor(){this.y=3} } new A().y`, "3"},

		// ES2023 array copies
		{"toSorted", `[3,1,2].toSorted().join(",")`, "1,2,3"},
		{"toReversed", `[1,2,3].toReversed().join(",")`, "3,2,1"},
		{"with", `[1,2,3].with(1,9).join(",")`, "1,9,3"},
		{"toSpliced", `[1,2,3].toSpliced(0,1).join(",")`, "2,3"},
		{"findLast", `[1,2,3,4].findLast(x=>x%2==0)`, "4"},
		{"findLastIndex", `[1,2,3,4].findLastIndex(x=>x%2==0)`, "3"},

		// misc
		{"Object.hasOwn", `Object.hasOwn({a:1},"a")`, "true"},
		{"Object.hasOwn proto", `Object.hasOwn({},"toString")`, "false"},
		{"Error cause", `new Error("m",{cause:"c"}).cause`, "c"},
		{"Object.is -0", `Object.is(-0,0)`, "false"},
		{"Object.is NaN", `Object.is(NaN,NaN)`, "true"},

		// arithmetic regression (numOf fast path)
		{"add", `1+2`, "3"},
		{"sub", `5-2`, "3"},
		{"mul", `3*4`, "12"},
		{"div", `8/2`, "4"},
		{"mod", `7%3`, "1"},
		{"exp", `2**10`, "1024"},
		{"neg", `-5`, "-5"},
		{"bitand", `12&10`, "8"},
		{"bitor", `12|10`, "14"},
		{"bitxor", `12^10`, "6"},
		{"shl", `1<<4`, "16"},
		{"shr", `-16>>2`, "-4"},
		{"string add", `"a"+"b"`, "ab"},
		{"mixed add", `"x"+1`, "x1"},
		{"bool arith", `true+1`, "2"},
		{"null arith", `null+1`, "1"},
		{"fn call", `function f(x){return x+1} f(41)`, "42"},
		{"fib", `function fib(n){return n<2?n:fib(n-1)+fib(n-2)} fib(15)`, "610"},
		{"closure", `function mk(){var n=0;return function(){return ++n}} var c=mk(); c(); c()`, "2"},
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
			fmt.Printf("FAIL %-18s => %-12s (want %s)\n", c.name, got, c.want)
		}
	}
	fmt.Printf("\n%d passed, %d failed\n", len(cases)-fail, fail)
}
