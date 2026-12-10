package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

// 目的：让函数被调用超过 JIT 阈值(30)，然后校验结果仍与解释器一致。
func main() {
	type tc struct{ src, want string }
	cases := []tc{
		// 被调用 40 次的热函数
		{`function add(a,b){ return a+b } var s=0; for(var i=0;i<40;i++){ s=add(i,i) } s`, "1560"},
		// 循环内部调用热函数
		{`function sq(x){ return x*x } var s=0; for(var i=0;i<50;i++){ s=s+sq(i) } s`, "40425"},
		// 带闭包变量的函数（不应走 JIT，有 upvalue 守卫）
		{`var base=100; function f(x){ return x+base } var s=0; for(var i=0;i<40;i++){ s=f(i) } s`, "1780"},
		// 热函数内部有分支
		{`function pick(n){ if(n%2===0){ return "even" } else { return "odd" } } var e=0; for(var i=0;i<40;i++){ if(pick(i)==="even") e=e+1 } e`, "20"},
		// 递归（call 未编译，应安全回退）
		{`function fib(n){ if(n<2){ return n } return fib(n-1)+fib(n-2) } fib(15)`, "610"},
		// 热函数返回对象属性
		{`function mk(v){ var o={k:v}; return o.k } var s=0; for(var i=0;i<40;i++){ s=s+mk(i) } s`, "780"},
		// 热函数使用 arguments 之外的传参（无 rest）
		{`function mul(a,b,c){ return a*b*c } var s=0; for(var i=1;i<40;i++){ s=s+mul(i,2,3) } s`, "4680"},
		// 热函数修改外部不可见状态——纯计算
		{`function acc(n){ var s=0; for(var i=0;i<n;i++){ s=s+i } return s } var total=0; for(var k=0;k<35;k++){ total=total+acc(5) } total`, "350"},
	}
	pass := 0
	for i, c := range cases {
		v := vm.New()
		r, err := v.Run(c.src)
		got := ""
		if err != nil {
			got = "ERR:" + err.Error()
		} else {
			got = r.String()
		}
		ok := got == c.want
		if ok {
			pass++
		}
		st := "OK  "
		if !ok {
			st = "FAIL"
		}
		fmt.Printf("%d %s got=%-12s want=%-10s %s\n", i, st, got, c.want, c.src)
	}
	fmt.Printf("\n%d/%d passed\n", pass, len(cases))
}
