package main

import (
	"fmt"
	"os"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	w, _ := os.Create("/workspace/dbg2.txt")
	defer w.Close()
	cases := []string{
		// top level
		"var st=0; var o={set n(v){st=v}, get n(){return st}}; o.n+=15; st",
		// inside a function
		"function f(){var st=0;var o={set n(v){st=v},get n(){return st}};o.n+=15;return st} f()",
		// inside a function, plain data property
		"function f(){var o={n:1}; o.n+=15; return o.n} f()",
		// inside a function, string property
		"function f(){var o={n:'5'}; o.n+=1; return o.n} f()",
	}
	for _, src := range cases {
		m := vm.New()
		res, err := m.Run(src)
		fmt.Fprintf(w, "%-70s => %v", src, res.ToString())
		if err != nil {
			fmt.Fprintf(w, " ERR=%v", err)
		}
		fmt.Fprintln(w)
	}
}
