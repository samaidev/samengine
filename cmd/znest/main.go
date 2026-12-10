package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"hot loop", `function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+i*2-1 } return s } f(100)`, "9800"},
		{"sibling call", `function g(a){ return a*a } function f(n){ var s=0; for(var i=0;i<n;i++){ s=s+g(i) } return s } f(50)`, "40425"},
		{"strings", `function f(n){ var s=""; for(var i=0;i<n;i++){ s=s+"a" } return s } f(20)`, "aaaaaaaaaaaaaaaaaaaa"},
		{"closure upvalue", `function mk(){ var c=0; return function(){ c++; return c } } var f=mk(); for(var i=0;i<5;i++) f(); f()`, "6"},
		{"recursion", `function fib(n){ if(n<2) return n; return fib(n-1)+fib(n-2) } fib(15)`, "610"},
		{"try/catch", `function f(n){ var s=0; for(var i=0;i<n;i++){ try { s=s+i } catch(e){ s=0 } } return s } f(10)`, "45"},
		{"generator", `function* g(){ yield 1; yield 2 } var a=[]; for(var v of g()) a.push(v); a.join(",")`, "1,2"},
		{"rest params", `function f(...a){ return a.length } f(1,2,3)`, "3"},
		{"method call", `var o={v:10, get:function(){ return this.v }}; var s=0; for(var i=0;i<10;i++){ s=s+o.get() } s`, "100"},
		{"array ops", `var a=[]; for(var i=0;i<100;i++) a.push(i); var s=0; for(var i=0;i<a.length;i++) s=s+a[i]; s`, "4950"},
		{"mutual calls", `function a(n){ if(n<=0) return 0; return n+b(n-1) } function b(n){ if(n<=0) return 0; return n+a(n-1) } a(4)`, "10"},
		{"while + call", `function g(a){ return a*a } function f(){ var s=0; var i=0; while(i<4){ s=s+g(i); i++ } return s } f()`, "14"},
	}

	fail := 0
	for _, tc := range cases {
		m := vm.New()
		v, err := m.Run(tc.src)
		if err != nil {
			fmt.Printf("%-16s ERROR %v\n", tc.name, err)
			fail++
			continue
		}
		got := v.String()
		if got != tc.want {
			fmt.Printf("%-16s MISMATCH got=%q want=%q\n", tc.name, got, tc.want)
			fail++
		} else {
			fmt.Printf("%-16s ok  %s\n", tc.name, got)
		}
	}
	if fail == 0 {
		fmt.Println("\nALL PASS")
	} else {
		fmt.Printf("\n%d FAILURES\n", fail)
	}
}