package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	v := vm.New()
	cases := []string{
		`var a=[1,2,3].toSorted(); a.length`,
		`var a=[1,2,3].toSorted(); a[0]`,
		`var a=[1,2,3].toSorted(); Array.isArray(a)`,
		`[1,2,3].toSorted().length`,
		`[3,1,2].toSorted() + ""`,
		`JSON.stringify([1,2,3])`,
		`JSON.stringify([3,1,2].toSorted())`,
	}
	for _, s := range cases {
		r, err := v.Run(s)
		if err != nil {
			fmt.Printf("%-38s ERR %v\n", s, err)
			continue
		}
		fmt.Printf("%-38s => %s\n", s, r.String())
	}
}
