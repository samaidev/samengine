package main

import (
	"fmt"
	"time"

	"github.com/samaidev/samengine/pkg/vm"
)

func check(name, src, want string) bool {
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
	ok := got == want
	s := "PASS"
	if !ok {
		s = "FAIL"
	}
	fmt.Printf("%s %-40s got=%q want=%q\n", s, name, got, want)
	return ok
}

func bench(name, src string) {
	v := vm.New()
	if _, err := v.Run(src); err != nil {
		fmt.Printf("ERR %s: %v\n", name, err)
		return
	}
	st := time.Now()
	v.Run(src)
	fmt.Printf("%-22s %8.3f ms\n", name, float64(time.Since(st).Microseconds())/1000)
}

func main() {
	f := 0
	// was the historical baseline failures - now fixed
	if !check("nested 3 deep", `function a(x){return b(x+1)} function b(x){return c(x+2)} function c(x){return x*3} a(0)`, "9") { f++ }
	if !check("mutual recursion", `function isEven(n){return n===0?true:isOdd(n-1)} function isOdd(n){return n===0?false:isEven(n-1)} isEven(10)+","+isOdd(10)`, "true,false") { f++ }
	if !check("async still works", `typeof (async function(){})()`, "object") { f++ }
	// frame pool + general regression
	if !check("factorial", `function f(n){return n<=1?1:n*f(n-1)} f(6)`, "720") { f++ }
	if !check("fib", `function f(n){return n<2?n:f(n-1)+f(n-2)} f(12)`, "144") { f++ }
	if !check("closure counter x3", `function mk(){var c=0;return function(){c++;return c}} var g=mk(); g();g();g()`, "3") { f++ }
	if !check("closure shadow arg", `function f(x){return function(x){return x}} f(1)(3)`, "3") { f++ }
	if !check("many params", `function f(a,b,c,d,e){return a+b+c+d+e} f(1,2,3,4,5)`, "15") { f++ }
	if !check("ret after call", `function g(){return 10} function f(){var a=g(); return a+4} f()`, "14") { f++ }
	if !check("recursion locals isolation", `function f(n){var x=n*2; if(n>0) f(n-1); return x} f(3)`, "6") { f++ }
	if !check("arg mutated", `function f(a,b){var t=a;a=b;b=t; return a+","+b} f(1,2)`, "2,1") { f++ }
	if !check("loop calling fn 100", `function inc(n){return n+1} var s=0; for(var i=0;i<100;i++){ s=inc(s) } s`, "100") { f++ }
	if !check("throw/catch across calls", `function g(){throw "x"} try{g()}catch(e){"caught:"+e}`, "caught:x") { f++ }
	if !check("method chain", `var o={v:1,m:function(){return this.v}}; o.m()`, "1") { f++ }
	if !check("call with spread", `function f(a,b){return a+b} f(...[3,4])`, "7") { f++ }
	if !check("IIFE", `(function(){return 6*6})()`, "36") { f++ }
	// hoisting specifics
	if !check("use before decl (hoist)", `var r = f(2); function f(x){return x*2} r`, "4") { f++ }
	if !check("nested hoist", `function o(){ function p(){return q()} function q(){return 7} return p() } o()`, "7") { f++ }
	// async specifics
	if !check("async promise value", `async function f(){return 42}; typeof f()`, "object") { f++ }
	if !check("async arrow", `var f = async () => 1; typeof f()`, "object") { f++ }
	fmt.Println("--- bench ---")
	bench("arith 10k", `var s=0; for(var i=0;i<10000;i++){ s+=i }`)
	bench("fn call 10k", `function f(x){return x+1} var s=0; for(var i=0;i<10000;i++){ s=f(s) }`)
	bench("prop get 100k", `var o={v:1}; var s=0; for(var i=0;i<100000;i++){ s+=o.v }`)
	bench("array idx 100k", `var a=[1,2,3]; var s=0; for(var i=0;i<100000;i++){ s+=a[0] }`)
	fmt.Printf("\n%d failures\n", f)
}
