package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func check(name, src, want string) {
	v := vm.New()
	r, err := v.Run(src)
	if err != nil {
		fmt.Printf("%-24s ERR %v\n", name, err)
		return
	}
	got := r.String()
	mark := "ok"
	if got != want {
		mark = "MISMATCH want=" + want
	}
	fmt.Printf("%-24s %-12s %s\n", name, got, mark)
}

func main() {
	check("int literal", `var a=2; a*3`, "6")
	check("negative", `-5 + 2`, "-3")
	check("zero", `0`, "0")
	check("-0 keeps sign", `1/(-0)`, "-Infinity")
	check("Object.is(-0,0)", `Object.is(-0,0)`, "false")
	check("big int", `2147483647 + 0`, "2147483647")
	check("beyond int32", `2147483648`, "2147483648")
	check("float literal", `1.5 + 1.5`, "3")
	check("neg float", `-1.25`, "-1.25")
	check("loop sum", `var s=0; for(var i=0;i<10;i++){ s=s+i*2-1 } s`, "80")
	check("typeof", `typeof 1`, "number")
	check("NaN", `0/0`, "NaN")
	check("hash", `1/3`, "0.3333333333333333")
}
