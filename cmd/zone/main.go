package main

import (
	"fmt"
	"os"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	srcs := []string{
		`var g=0; var a=g++, b=g++, c=g++; a+","+b+","+c+","+g`,
		`var g=1; var r=++g + 10; r+","+g`,
		`var i=5; var a=--i; a+","+i`,
		`function f(){var n=5; var a=--n; return a+","+n} f()`,
		`function f(){var n=0; var a=++n, b=++n; return a+","+b+","+n} f()`,
		`function mk(){var n=0; return function(){return ++n}} var c=mk(); c()`,
		`function mk(){var n=0; return function(){return ++n}} var c=mk(); c(); c(); c()`,
		`function mk(){var n=5; return function(){return --n}} var c=mk(); c()`,
		`function mk(){var n=5; return function(){return --n}} var c=mk(); c(); c(); c()`,
		`function mk(){var n=0; var inc=function(){return ++n}; var get=function(){return n}; return inc()+","+get()} mk()`,
		`function mk(){var n=0; return function(){ return (n++) + "," + (++n) + "," + n }} var c=mk(); c()`,
		`var s=0; for(var i=5;i>0;--i){ s=s+i } s`,
		`var g="3"; var a=++g; a+","+g`,
		`var g=true; var a=++g; a+","+g`,
		`var g=1; g--; g--; g`,
		`function f(){var n=1; n--; n--; return n} f()`,
		`var g=5; for(var i=0;i<5;i++){ g-- } g`,
	}
	idx := 0
	if len(os.Args) > 1 {
		fmt.Sscanf(os.Args[1], "%d", &idx)
	}
	s := srcs[idx]
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("PANIC case %d: %v\n  src: %s\n", idx, r, s)
		}
	}()
	v := vm.New()
	res, err := v.Run(s)
	if err != nil {
		fmt.Printf("ERR   case %d: %v\n  src: %s\n", idx, err, s)
		return
	}
	fmt.Printf("ok    case %d => %s\n", idx, res.String())
}