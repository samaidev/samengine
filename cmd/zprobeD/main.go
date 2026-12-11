package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	v := vm.New()
	for _, s := range []string{
		`(function(){function tag(s){return typeof s + "/" + (s.raw === undefined ? "noraw" : "hasraw") + "/" + s.length} return tag` + "`a${1}b`" + `})()`,
		`(function(){function tag(s){return String(s.raw)} return tag` + "`a\\nb`" + `})()`,
		`String.raw` + "`a\\nb`",
		`String.raw` + "`hello ${1} world`",
		`typeof String.raw`,
	} {
		r, err := v.Run(s)
		if err != nil {
			fmt.Printf("%-50s ERR %v\n", s, err)
			continue
		}
		fmt.Printf("%-50s => %q\n", s, r.String())
	}
}