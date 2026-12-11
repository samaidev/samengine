package main

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/samaidev/samengine/pkg/vm"
)

// Extra snippets beyond the built-in differential set, checked against node
// the same way: compare String(eval(...)) on both sides.
var extra = []string{
	// closures and scope
	`(function(){var a=[];for(let i=0;i<3;i++){setTimeout; a.push(()=>i)} return a.map(f=>f()).join()})()`,
	`(function(){let x=1; { let x=2; } return x})()`,
	`(function(){const o={a:1}; return Object.keys(o).join()})()`,

	// numbers and coercion
	`[+"0x10", +"0o17", +"0b101"].join()`,
	`[String(1e-7), String(1e21), String(0.000001), String(123456789012345680000)].join("|")`,
	`[Math.round(-0.5), Math.round(-2.5), Math.round(2.5)].join()`,
	`[NaN].includes(NaN)`,
	`[0,-0].includes(0)`,

	// strings and regexp
	`"a1b2c3".replace(/\d/g,"#")`,
	`"a1b2".replace(/(\d)/g,"[$1]")`,
	`"a1b2".replace(/\d/,"#")`,
	`"aaa".match(/a/g).length`,
	`"a1b2c".split(/\d/).join("|")`,
	`"x".replace(/x/,function(m){return m.toUpperCase()})`,

	// object model
	`({}).constructor === Object`,
	`[].constructor === Array`,
	`Object.prototype.toString.call([])`,
	`({a:1}).hasOwnProperty("a")`,

	// this binding
	`(function(){return typeof this})()`,
	`(function(){"use strict";return typeof this})()`,
	`[1,2,3].map(function(x){return this.m*x},{m:2}).join()`,

	// JSON
	`JSON.stringify({a:undefined,b:1})`,
	`JSON.stringify([undefined,1])`,
	`JSON.stringify({f:function(){},n:1})`,

	// errors
	`(function(){try{null.x}catch(e){return e instanceof TypeError}})()`,
	`(function(){try{throw new Error("boom")}catch(e){return e.message}})()`,

	// iteration helpers
	`Array.from({length:3},(_,i)=>i).join()`,
	`[1,2,3].reduce((a,b)=>a+b,0)`,
	`[1,2,3].filter(x=>x>1).join()`,
}

func nodeEval(src string) string {
	cmd := exec.Command("/usr/bin/node", "-e",
		"try{process.stdout.write(String(eval(process.argv[1])))}catch(e){process.stdout.write('THREW:'+e.constructor.name)}",
		src)
	out, _ := cmd.Output()
	return string(out)
}

func main() {
	v := vm.New()
	match, differ := 0, 0
	for _, src := range extra {
		want := nodeEval(src)
		r, err := v.Run(src)
		got := ""
		if err != nil {
			got = "THREW:" + strings.SplitN(err.Error(), ":", 2)[0]
		} else {
			got = r.String()
		}
		if got != want {
			differ++
			fmt.Printf("DIFF %-58s node=%-14q sam=%q\n", src, want, got)
		} else {
			match++
		}
	}
	fmt.Printf("\n%d match, %d differ of %d extra snippets\n", match, differ, len(extra))
}
