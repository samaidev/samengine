package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	srcs := []string{
		`var g=0; var a=g++; a`,
		`var g=0; g++; g`,
		`var g=0; var a=++g; a`,
		`var g=5; var a=g--; a+","+g`,
		`var g=5; var a=--g; a+","+g`,
		`var g=0; var a=g++, b=g++; a+","+b`,
		`var i=0; var a=++i; a+","+i`,
		`function f(){var n=0; var a=++n; return a+","+n} f()`,
		`var g=0; (g++)+","+(++g)+","+g`,
		`var s=0; for(var i=0;i<5;++i){ s=s+i } s`,
		`var g=0; for(var i=0;i<5;i++){ g++ } g`,
	}
	for _, s := range srcs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					fmt.Printf("PANIC %-50s %v\n", s, r)
				}
			}()
			v := vm.New()
			res, err := v.Run(s)
			if err != nil {
				fmt.Printf("ERR   %-50s %v\n", s, err)
				return
			}
			fmt.Printf("ok    %-50s => %s\n", s, res.String())
		}()
	}
}