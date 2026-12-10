package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	type tc struct{ src, want string }
	cases := []tc{
		// 同名字段在不同类中互不干扰（这是 classID 混淆的关键收益）
		{`class A{ #p=1; get(){return this.#p} } class B{ #p=2; get(){return this.#p} } [new A().get(), new B().get()].join("|")`, "1|2"},
		{`class A{ #p=1; get(){return this.#p} } new A().get()`, "1"},
		{`class A{ #p=1; set(v){this.#p=v} get(){return this.#p} } var a=new A(); a.set(9); a.get()`, "9"},
		{`class A{ #a=1; #b=2; get(){return this.#a+this.#b} } new A().get()`, "3"},
		{`class A{ #f(){return 7} run(){return this.#f()} } new A().run()`, "7"},
		{`class A{ #p=3 } Object.keys(new A()).length`, "0"},
		{`class A{ #p=3 } JSON.stringify(Object.keys(new A()))`, "[]"},
		{`class A{ x=1; y=2; z=3 } var a=new A(); [a.x,a.y,a.z].join("|")`, "1|2|3"},
		// 私有字段 + 公开字段共存
		{`class A{ #p=1; pub=2 } var a=new A(); [a.pub, a.get===undefined].join("|")`, "2|false"},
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
		fmt.Printf("%d %s got=%-10s want=%-8s %s\n", i, st, got, c.want, c.src)
	}
	fmt.Printf("\n%d/%d passed\n", pass, len(cases))
}
