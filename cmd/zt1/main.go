package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	src := `var target = { a: 1, b: 2 };
var handler = { deleteProperty: function(t, prop) { delete t[prop]; return true; } };
var p = new Proxy(target, handler);
delete p.a;
"a" in target ? 1 : 0`
	v := vm.New()
	r, err := v.Run(src)
	fmt.Println("res:", r, "err:", err)

	v2 := vm.New()
	r2, _ := v2.Run(`var target = { a: 1, b: 2 };
var handler = { deleteProperty: function(t, prop) { delete t[prop]; return true; } };
var p = new Proxy(target, handler);
delete p.a;
Object.keys(target).join(",")`)
	fmt.Println("keys:", r2)
}
