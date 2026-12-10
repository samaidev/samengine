package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	tests := []struct{ name, src string }{
		{"gen no-brace", `function* g(){ yield 1; yield 2 } var a=[]; for(var v of g()) a.push(v); a.join(",")`},
		{"arr no-brace", `var a=[]; for(var v of [1,2,3]) a.push(v); a.join(",")`},
		{"arr no-brace expr", `var s=0; for(var v of [1,2,3]) s=s+v; s`},
	}
	for _, t := range tests {
		func() {
			defer func() {
				if r := recover(); r != nil {
					fmt.Printf("%-20s PANIC %v\n", t.name, r)
				}
			}()
			m := vm.New()
			v, err := m.Run(t.src)
			if err != nil {
				fmt.Printf("%-20s ERR %v\n", t.name, err)
				return
			}
			fmt.Printf("%-20s -> %s\n", t.name, v.String())
		}()
	}
}