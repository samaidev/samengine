package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(tag, src string) {
	v := vm.New()
	r, err := v.Run(src)
	if err != nil {
		fmt.Printf("%-30s ERR %v\n", tag, err)
		return
	}
	fmt.Printf("%-30s => %s\n", tag, r.String())
}

func main() {
	// void must yield undefined, not true
	run("void 0", `void 0`)
	run("void 1", `void 1`)
	run("typeof void 0", `typeof void 0`)
	run("var x=void 0", `(function(){var x=void 0;return typeof x})()`)
	run("void side effect", `(function(){var n=0; void (n=5); return n})()`)

	// relational comparison must be lexicographic for strings
	run(`"abc" < "abd"`, `"abc" < "abd"`)
	run(`"a" < "b"`, `"a" < "b"`)
	run(`"10" < "9"`, `"10" < "9"`)
	run(`"b" > "a"`, `"b" > "a"`)
	run(`"abc" > "abd"`, `"abc" > "abd"`)
	run(`1 < 2`, `1 < 2`)
	run(`"a" <= "a"`, `"a" <= "a"`)
	run(`NaN < 1`, `NaN < 1`)
	run(`"2" < 10`, `"2" < 10`)

	// delete must keep working now that the void branch returns
	run("delete prop", `(function(){var o={a:1}; delete o.a; return o.a})()`)
	run("delete true", `(function(){var o={a:1}; return delete o.a})()`)

	// constructor tag
	run("[] ctor", `[].constructor === Array`)
	run("{} ctor", `({}).constructor === Object`)
	run("ts array", `Object.prototype.toString.call([])`)
}