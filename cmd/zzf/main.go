package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(src string, jit bool) string {
	v := vm.New()
	if !jit {
		v.SetBaselineJIT(nil)
	}
	r, err := v.Run(src)
	if err != nil {
		return "ERR:" + err.Error()
	}
	return r.String()
}

// 校验 JIT on/off 结果一致性 + 与手算值一致
func main() {
	cases := []struct {
		src, want string
	}{
		// sum(i+100), i in 0..n-1
		{`var base=100; function f(x){ return x+base } var s=0; for(var i=0;i<40;i++){ s=s+f(i) } s`, "4780"},
		{`var base=100; function f(x){ return x+base } var s=0; for(var i=0;i<29;i++){ s=s+f(i) } s`, "3306"},
		{`var base=100; function f(x){ return x+base } var s=0; for(var i=0;i<31;i++){ s=s+f(i) } s`, "3565"},
		// sum(2i), i in 0..39
		{`function add(a,b){ return a+b } var s=0; for(var i=0;i<40;i++){ s=s+add(i,i) } s`, "1560"},
		// sum(i*i), i in 0..49
		{`function sq(x){ return x*x } var s=0; for(var i=0;i<50;i++){ s=s+sq(i) } s`, "40425"},
		// sum(i*6), i in 1..39
		{`function mul(a,b,c){ return a*b*c } var s=0; for(var i=1;i<40;i++){ s=s+mul(i,2,3) } s`, "4680"},
		{`function fib(n){ if(n<2){ return n } return fib(n-1)+fib(n-2) } fib(15)`, "610"},
		{`function g(x){ return x*2 } function h(x){ return g(x)+1 } var s=0; for(var i=0;i<20;i++){ s=s+h(i) } s`, "400"},
		{`function a1(){ return 1 } function a2(){ return 2 } function a3(){ return 3 } var s=0; for(var i=0;i<10;i++){ s=s+a1()+a2()+a3() } s`, "60"},
		{`function mk(v){ var o={k:v}; return o.k } var s=0; for(var i=0;i<40;i++){ s=s+mk(i) } s`, "780"},
		{`function acc(n){ var s=0; for(var i=0;i<n;i++){ s=s+i } return s } var t=0; for(var k=0;k<35;k++){ t=t+acc(5) } t`, "350"},
		{`function pick(n){ if(n%2===0){ return 1 } return 0 } var e=0; for(var i=0;i<40;i++){ e=e+pick(i) } e`, "20"},
	}
	pass := 0
	for i, c := range cases {
		off := run(c.src, false)
		on := run(c.src, true)
		ok := off == c.want && on == c.want && off == on
		if ok {
			pass++
		}
		st := "OK  "
		if !ok {
			st = "FAIL"
		}
		fmt.Printf("%2d %s want=%-8s jit_off=%-8s jit_on=%-8s\n", i, st, c.want, off, on)
	}
	fmt.Printf("\n%d/%d passed (jit on == off == expected)\n", pass, len(cases))
}
