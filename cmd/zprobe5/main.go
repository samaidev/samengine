package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	v := vm.New()
	// Ask the engine itself what the object looks like.
	for _, src := range []string{
		`typeof /\d/g`,
		`/\d/g.source`,
		`/\d/g.flags`,
		`/\d/g.constructor === RegExp`,
		`Object.getOwnPropertyNames(/\d/g).join(",")`,
		`/\d/g.exec("a1b2") ? "ok" : "no"`,
		`"a1b2".search(/\d/)`,
	} {
		r, err := v.Run(src)
		if err != nil {
			fmt.Printf("%-40s ERR %v\n", src, err)
			continue
		}
		fmt.Printf("%-40s => %q\n", src, r.String())
	}
}