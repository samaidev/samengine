package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	v := vm.New()
	cases := []struct{ src, want string }{
		{`class A{ #p=1; get(){return this.#p} } new A().get()`, "1"},
		{`class A{ #p=1; get(){return this.#p} }
		  class B{ #p=2; get(){return this.#p} }
		  new A().get() + "," + new B().get()`, "1,2"},
		{`class A{ #p="a"; get(){return this.#p} }
		  class B extends A{ #p="b"; get(){return this.#p} getA(){return super.get()} }
		  var b=new B(); b.get() + "," + b.getA()`, "b,a"},
		{`class A{ #p=1; get(){return this.#p} }
		  Object.keys(new A()).length`, "1"},
		{`class A{ x=3; y=this.x*2 } var a=new A(); a.x+","+a.y`, "3,6"},
	}
	for _, c := range cases {
		r, err := v.Run(c.src)
		if err != nil {
			fmt.Printf("ERR  %v\n     src=%q\n", err, c.src)
			continue
		}
		got := r.String()
		mark := "ok "
		if got != c.want {
			mark = "BAD"
		}
		fmt.Printf("%s  got=%-6s want=%-6s\n", mark, got, c.want)
	}
}
