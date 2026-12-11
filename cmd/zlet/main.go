package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	v := vm.New()
	cases := []string{
		`(function(){let x=1; { let x=2; } return x})()`,
		`(function(){let x=1; { let y=2; } return x})()`,
		`(function(){var x=1; { var x=2; } return x})()`,
		`(function(){let x=1; { x=2; } return x})()`,
		`(function(){let x=1; if(true){ let x=2; } return x})()`,
		`(function(){let x=1; for(let i=0;i<1;i++){ let x=2; } return x})()`,
	}
	for _, s := range cases {
		r, err := v.Run(s)
		if err != nil {
			fmt.Printf("%-62s ERR %v\n", s, err)
			continue
		}
		fmt.Printf("%-62s => %s\n", s, r.String())
	}
}