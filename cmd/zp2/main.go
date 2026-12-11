package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	v := vm.New()
	r, err := v.Run(`var result; new Promise((resolve,reject)=>{resolve(99)}).then(v=>{result=v}); result`)
	fmt.Printf("run1 err=%v val=%q\n", err, r.String())
	r2, err2 := v.Run(`result`)
	fmt.Printf("run2 err=%v val=%q\n", err2, r2.String())
	r3, err3 := v.Run(`var a; Promise.resolve(7).then(x=>{a=x}); 1`)
	fmt.Printf("run3 err=%v val=%q\n", err3, r3.String())
	r4, _ := v.Run(`a`)
	fmt.Printf("run4 val=%q\n", r4.String())
}
