package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	// 对照：完全不用热函数（低于 JIT 阈值 30 次）
	short := []struct{ src, want string }{
		{`function add(a,b){ return a+b } var s=0; for(var i=0;i<5;i++){ s=add(i,i) } s`, "20"},
		{`function add(a,b){ return a+b } add(3,4)`, "7"},
		{`function add(a,b){ return a+b } var s=0; for(var i=0;i<29;i++){ s=add(i,i) } s`, "812"},
		{`function add(a,b){ return a+b } var s=0; for(var i=0;i<31;i++){ s=add(i,i) } s`, "930"},
		{`function add(a,b){ return a+b } var s=0; for(var i=0;i<32;i++){ s=add(i,i) } s`, "992"},
		{`function add(a,b){ return a+b } var s=0; for(var i=0;i<35;i++){ s=add(i,i) } s`, "1190"},
		{`function add(a,b){ return a+b } var s=0; for(var i=0;i<40;i++){ s=add(i,i) } s`, "1560"},
	}
	for _, c := range short {
		v := vm.New()
		r, err := v.Run(c.src)
		got := ""
		if err != nil {
			got = "ERR:" + err.Error()
		} else {
			got = r.String()
		}
		st := "OK  "
		if got != c.want {
			st = "FAIL"
		}
		fmt.Printf("%s got=%-8s want=%-8s %s\n", st, got, c.want, c.src)
	}
}
