package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

type tc struct{ src, want string }

func main() {
	cases := []tc{
		{`class A{ #p=1; get(){return this.#p} } new A().get()`, "1"},
		{`class A{ #p=0; set(v){this.#p=v} get(){return this.#p} } var a=new A(); a.set(9); a.get()`, "9"},
		{`class A{ #p=0; inc(){ this.#p++ ; return this.#p } } new A().inc()`, "1"},
		{`class A{ #n=5; dbl(){ return this.#n*2 } } new A().dbl()`, "10"},
		{`class A{ static #s=5; static get(){return A.#s} } A.get()`, "5"},
		{`class A{ #hi(){ return "hi" } run(){ return this.#hi() } } new A().run()`, "hi"},
		{`class A{ constructor(){ this.#x = 7 } #x; get(){return this.#x} } new A().get()`, "7"},
		{`class A{ #p=1; get(){return this.#p} } class B extends A{ #p=2; get2(){return this.#p} } var b=new B(); b.get()+","+b.get2()`, "1,2"},
		// public fields must keep working
		{`class A{ x=1 } var a=new A(); a.x`, "1"},
		{`class A{ x=1; constructor(){ this.y=2 } } var a=new A(); a.x+","+a.y`, "1,2"},
		{`class A{ y=1; constructor(){ this.y=3 } } var a=new A(); a.y`, "3"},
		{`class A{ x=1 } var a=new A(); var b=new A(); a.x=9; b.x`, "1"},
	}
	fail := 0
	for _, c := range cases {
		v := vm.New()
		r, err := v.Run(c.src)
		got := "ERR:" + fmt.Sprint(err)
		if err == nil {
			got = r.String()
		}
		ok := got == c.want
		mark := "PASS"
		if !ok {
			mark = "FAIL"
			fail++
		}
		fmt.Printf("%s %-64s => %-10s (want %s)\n", mark, c.src, got, c.want)
	}
	fmt.Printf("\n%d passed, %d failed\n", len(cases)-fail, fail)
}
