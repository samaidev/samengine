package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
	"github.com/samaidev/samengine/pkg/value"
)

func main() {
	// how expensive is a fresh literal shape walk?
	n := 200000
	hc := value.RootHiddenClass
	keys := []string{"a", "b"}
	// warm the transition cache
	for _, k := range keys {
		hc = hc.AddProperty(k)
	}
	hc = value.RootHiddenClass
	for _, k := range keys {
		hc = hc.AddProperty(k)
	}
	fmt.Println("final class id", hc.ID, "names", hc.PropertyNames)

	// fresh literal path, worst case (cache is warm)
	for i := 0; i < 3; i++ {
		o := value.NewObjectLiteral(2)
		cur := value.RootHiddenClass
		for _, k := range keys {
			cur = cur.AddProperty(k)
			o.Slots = append(o.Slots, value.Undefined())
		}
		o.HiddenClass = cur
	}
	fmt.Println("ok", n)

	prog, _ := parser.New(`var o={a:1,b:2}; o.a`).ParseProgram()
	fn, _ := compiler.Compile(prog)
	for i, c := range fn.Constants {
		fmt.Printf("const[%d] = %#v\n", i, c)
	}
}
