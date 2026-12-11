package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	v := vm.New()
	r, err := v.Run(`var result; new Promise((resolve,reject)=>{resolve(99)}).then(v=>{result=v}); result`)
	fmt.Printf("first: %q err=%v\n", r.String(), err)
	r2, err2 := v.Run(`result`)
	fmt.Printf("second: %q err=%v\n", r2.String(), err2)
	r3, err3 := v.Run(`result`)
	fmt.Printf("third: %q err=%v\n", r3.String(), err3)
}