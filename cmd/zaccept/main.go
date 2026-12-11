package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

var pass, fail int

func check(tag, src, want string) {
	v := vm.New()
	r, err := v.Run(src)
	got := ""
	if err != nil {
		got = "THREW"
	} else {
		got = r.String()
	}
	if got == want {
		pass++
		fmt.Printf("PASS %-40s %q\n", tag, got)
	} else {
		fail++
		fmt.Printf("FAIL %-40s got=%q want=%q\n", tag, got, want)
	}
}

func main() {
	// prototype chain
	check("literal ctor", `({}).constructor === Object`, "true")
	check("literal proto", `Object.getPrototypeOf({}) === Object.prototype`, "true")
	check("array ctor", `[].constructor === Array`, "true")
	check("literal toString", `({}).toString()`, "[object Object]")
	check("array toString", `[].toString()`, "")
	check("hasOwnProperty", `({a:1}).hasOwnProperty("a")`, "true")
	check("toString tags", `Object.prototype.toString.call([])`, "[object Array]")
	check("toString null", `Object.prototype.toString.call(null)`, "[object Null]")

	// this binding
	check("sloppy this", `(function(){return typeof this})()`, "object")
	check("this===globalThis", `(function(){return this===globalThis})()`, "true")
	check("arrow this", `(()=>typeof this)()`, "object")
	check("strict this", `(function(){"use strict";return typeof this})()`, "undefined")
	check("method this", `({m:2,f:function(){return this.m}}).f()`, "2")
	check("call this", `(function(){return this.v}).call({v:7})`, "7")

	// array callback thisArg
	check("map thisArg", `[1,2,3].map(function(x){return this.m*x},{m:2}).join()`, "2,4,6")
	check("filter thisArg", `[1,2,3].filter(function(x){return x>this.m},{m:1}).join()`, "2,3")
	check("forEach thisArg", `(function(){var s=0;[1,2].forEach(function(x){s+=x*this.m},{m:3});return s})()`, "9")

	// regex
	check("replace g", `"a1b2".replace(/\d/g,"#")`, "a#b#")
	check("replace once", `"a1b2".replace(/\d/,"#")`, "a#b2")
	check("replace $1", `"a1b2".replace(/(\d)/g,"[$1]")`, "a[1]b[2]")
	check("replaceAll", `"a1b2".replaceAll(/\d/g,"#")`, "a#b#")
	check("match g", `"aaa".match(/a/g).length`, "3")
	check("split re", `"a1b2c".split(/\d/).join("|")`, "a|b|c")
	check("replace fn", `"a1b2".replace(/\d/g,function(m){return "<"+m+">"})`, "a<1>b<2>")

	// coercions
	check("hex string", `+"0x10"`, "16")
	check("octal string", `+"0o10"`, "8")
	check("binary string", `+"0b101"`, "5")
	check("Number()", `Number("42")`, "42")
	check("Number() empty", `Number()`, "0")
	check("Boolean()", `Boolean(1)`, "true")
	check("includes NaN", `[NaN].includes(NaN)`, "true")
	check("indexOf NaN", `[NaN].indexOf(NaN)`, "-1")

	// strings / numbers
	check("string compare", `"a" < "b"`, "true")
	check("Math.round -0.5", `String(Math.round(-0.5))`, "0")
	check("1e-7", `String(1e-7)`, "1e-7")
	check("1e21", `String(1e21)`, "1e+21")
	check("0.000001", `String(0.000001)`, "0.000001")

	// JSON
	check("JSON drop undefined", `JSON.stringify({a:undefined,b:1})`, `{"b":1}`)
	check("JSON array null", `JSON.stringify([undefined,1])`, "[null,1]")

	// class
	check("class without new", `(function(){try{(class{})()}catch(e){return "TypeError"}return "no throw"})()`, "TypeError")

	fmt.Printf("\n%d PASS / %d FAIL\n", pass, fail)
}