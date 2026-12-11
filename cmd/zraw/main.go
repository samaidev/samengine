package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	v := vm.New()
	for _, src := range []string{
		"(function(s){return String(s.raw)})`a\\nb`",
		"(function(s){return String(Object.keys(s))})`a\\nb`",
		"(function(s){return String(s.raw[0])})`a\\nb`",
		"String.raw`a\\nb`",
	} {
		r, err := v.Run(src)
		if err != nil {
			fmt.Printf("%-50s ERR %v\n", src, err)
			continue
		}
		fmt.Printf("%-50s => %q\n", src, r.String())
	}
}
