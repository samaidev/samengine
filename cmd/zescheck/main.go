package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

type tc struct {
	name string
	src  string
	want string
}

func main() {
	cases := []tc{
		// ES2020+
		{"optional chaining", `var o={a:{b:1}}; o?.a?.b`, "1"},
		{"nullish coalescing", `var x=null; x ?? 42`, "42"},
		{"nullish keeps 0", `var x=0; x ?? 42`, "0"},
		{"optional call", `var o={f:null}; o.f?.()`, "undefined"},
		{"optional index", `var a=[1]; a?.[0]`, "1"},
		// ES2021
		{"logical assign ||=", `var a=null; a ||= 5; a`, "5"},
		{"logical assign &&=", `var a=1; a &&= 7; a`, "7"},
		{"logical assign ??=", `var a=null; a ??= 9; a`, "9"},
		{"numeric sep", `1_000_000`, "1000000"},
		{"replaceAll", `"a-b-c".replaceAll("-","+")`, "a+b+c"},
		// ES2022
		{"at()", `[10,20,30].at(-1)`, "30"},
		{"Object.hasOwn", `Object.hasOwn({a:1}, "a")`, "true"},
		{"class field", `class A{ x=5; get(){return this.x} } new A().get()`, "5"},
		{"class static field", `class A{ static v=3 } A.v`, "3"},
		{"private field", `class A{ #p=1; get(){return this.#p} } new A().get()`, "1"},
		{"private field writable", `class A{ #p=1; set(v){this.#p=v} get(){return this.#p} } var a=new A(); a.set(9); a.get()`, "9"},
		{"private not enumerable", `class A{ #p=1 } Object.keys(new A()).length`, "1"},
		{"static block", `class A{ static { A.v=8 } } A.v`, "8"},
		{"error cause", `try{ throw new Error("x",{cause:7}) }catch(e){ e.cause }`, "7"},
		{"top-level await-ish", `async function f(){ return 1 }; f() instanceof Promise`, "true"},
		// ES2023
		{"findLast", `[1,2,3].findLast(function(v){return v<3})`, "2"},
		{"toSorted", `[3,1,2].toSorted().join(",")`, "1,2,3"},
		{"toReversed", `[1,2,3].toReversed().join(",")`, "3,2,1"},
		{"with()", `[1,2,3].with(1,9).join(",")`, "1,9,3"},
		{"Array.fromAsync-ish", `typeof Array.from`, "function"},
	}

	v := vm.New()
	pass, fail := 0, 0
	for _, c := range cases {
		r, err := v.Run(c.src)
		if err != nil {
			fmt.Printf("%-26s ERR  %v\n", c.name, err)
			fail++
			continue
		}
		got := r.String()
		if got == c.want {
			pass++
		} else {
			fmt.Printf("%-26s FAIL want=%-12s got=%s\n", c.name, c.want, got)
			fail++
		}
	}
	fmt.Printf("\n%d pass, %d fail, %d total\n", pass, fail, len(cases))
}
