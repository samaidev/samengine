package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	v := vm.New()
	r, err := v.Run(`var result; new Promise((resolve,reject)=>{resolve(99)}).then(v=>{result=v}); result`)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	fmt.Printf("sync read undefined=%v value=%q\n", r.IsUndefined(), r.String())
	r2, _ := v.Run(`result`)
	fmt.Printf("after drain value=%q\n", r2.String())
}
