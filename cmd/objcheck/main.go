package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

var fails int

func run(name, src, want string) {
	got := ""
	func() {
		defer func() {
			if r := recover(); r != nil {
				got = fmt.Sprintf("PANIC:%v", r)
			}
		}()
		v := vm.New()
		r, err := v.Run(src)
		if err != nil {
			got = "ERR:" + err.Error()
		} else {
			got = r.String()
		}
	}()
	if got != want {
		fails++
		fmt.Printf("FAIL %-28s got=%q want=%q\n", name, got, want)
	} else {
		fmt.Printf("PASS %-28s %s\n", name, got)
	}
}

func main() {
	run("obj basic", `var o={a:1,b:2}; o.a+o.b`, "3")
	run("obj string key", `var o={"x y":5}; o["x y"]`, "5")
	run("obj numeric key", `var o={0:"z"}; o[0]`, "z")
	run("obj nested", `var o={a:{b:{c:7}}}; o.a.b.c`, "7")
	run("obj method", `var o={f:function(x){return x*2}}; o.f(4)`, "8")
	run("obj getter", `var o={get v(){return 42}}; o.v`, "42")
	run("obj setter", `var o={set v(x){this._x=x*2}}; o.v=3; o._x`, "6")
	run("obj computed", `var k="q"; var o={[k]:9}; o.q`, "9")
	run("obj spread", `var a={x:1}; var b={...a, y:2}; b.x+b.y`, "3")
	run("obj in loop", `var t=0; for(var i=0;i<5;i++){ var o={a:i}; t=t+o.a } t`, "10")
	run("obj keys order", `var o={a:1,b:2,c:3}; var s=""; for(var k in o){ s=s+k } s`, "abc")
	run("obj hasOwn", `var o={a:1}; o.hasOwnProperty("a")`, "true")
	run("obj delete", `var o={a:1,b:2}; delete o.a; o.b`, "2")
	run("obj mutate", `var o={a:1}; o.a=5; o.b=6; o.a+o.b`, "11")
	run("obj proto drop", `var o={__proto__:null, a:1}; o.a`, "1")
	run("class still ok", `class A{constructor(){this.x=1} get y(){return this.x+1}} new A().y`, "2")
	run("class method", `class A{f(){return 5}} new A().f()`, "5")
	run("class static", `class A{static s(){return 9}} A.s()`, "9")
	run("class field", `class A{x=3} new A().x`, "3")
	run("class extends", `class A{f(){return 1}} class B extends A{g(){return 2}} var b=new B(); b.f()+b.g()`, "3")
	fmt.Printf("\n%d failures\n", fails)
}
