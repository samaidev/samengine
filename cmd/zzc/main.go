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

func main() {
	cases := []struct{ src, want string }{
		{`var base=100; function f(x){ return x+base } var s=0; for(var i=0;i<40;i++){ s=s+f(i) } s`, "1780"},
		{`var base=100; function f(x){ return x+base } var s=0; for(var i=0;i<29;i++){ s=s+f(i) } s`, "2784"},
		{`var base=100; function f(x){ return x+base } var s=0; for(var i=0;i<31;i++){ s=s+f(i) } s`, "3441"},
		{`function add(a,b){ return a+b } var s=0; for(var i=0;i<40;i++){ s=s+add(i,i) } s`, "1560"},
	}
	for _, c := range cases {
		off := run(c.src, false)
		on := run(c.src, true)
		st := "OK  "
		if on != c.want {
			st = "FAIL"
		}
		fmt.Printf("%s want=%-8s jit_off=%-8s jit_on=%-8s %s\n", st, c.want, off, on, c.src)
	}
}
