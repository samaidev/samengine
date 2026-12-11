package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

var pass, fail int

func chk(tag, src, want string) {
	v := vm.New()
	r, err := v.Run(src)
	var got string
	if err != nil {
		got = "ERR:" + err.Error()
	} else {
		got = r.String()
	}
	if got == want {
		pass++
		fmt.Printf("  ok   %-34s %s\n", tag, got)
	} else {
		fail++
		fmt.Printf("  FAIL %-34s got=%s want=%s\n", tag, got, want)
	}
}

func main() {
	// object spread (the headline regression)
	chk("spread merge", `JSON.stringify({...{a:1},b:2})`, `{"a":1,"b":2}`)
	chk("spread only", `JSON.stringify({...{a:1,aa:9}})`, `{"a":1,"aa":9}`)
	chk("spread two", `JSON.stringify({...{a:1},...{b:2}})`, `{"a":1,"b":2}`)
	chk("spread override", `JSON.stringify({...{a:1},a:5})`, `{"a":5}`)
	chk("spread keys", `Object.keys({...{a:1},b:2}).join()`, "a,b")

	// try/catch must survive builtin throws
	chk("json parse throws", `(function(){try{JSON.parse("{")}catch(e){return "caught"}})()`, "caught")
	chk("syntaxerror instanceof", `(function(){try{JSON.parse("{")}catch(e){return e instanceof SyntaxError}})()`, "true")
	chk("err name", `(function(){try{JSON.parse("{")}catch(e){return e.name}})()`, "SyntaxError")
	chk("throw TypeError", `(function(){try{null.x}catch(e){return e instanceof TypeError}})()`, "true")
	chk("throw in fn", `(function(){try{throw new Error("a")}catch(e){return e.message}})()`, "a")
	chk("finally runs", `(function(){var s="";try{s+="t"}finally{s+="f"}return s})()`, "tf")
	chk("catch then finally", `(function(){var s="";try{throw 1}catch(e){s+="c"}finally{s+="f"}return s})()`, "cf")
	chk("throw string", `(function(){try{throw "raw"}catch(e){return e}})()`, "raw")
	chk("nested catch", `(function(){try{try{JSON.parse("x")}catch(e){throw new Error("wrapped")}}catch(e2){return e2.message}})()`, "wrapped")

	// parseInt / Array / String statics
	chk("parseInt ff16", `parseInt("ff",16)`, "255")
	chk("parseInt str radix", `parseInt("ff","16")`, "255")
	chk("parseInt decimal", `parseInt("42px")`, "42")
	chk("parseInt bad", `String(parseInt("zzz"))`, "NaN")
	chk("parseInt neg", `parseInt("-7")`, "-7")
	chk("Array(3)", `new Array(3).length`, "3")
	chk("Array(1,2)", `new Array(1,2).length`, "2")
	chk("fromCharCode", `String.fromCharCode(97)`, "a")
	chk("fromCharCode multi", `String.fromCharCode(97,98)`, "ab")

	// defineProperty enumerability
	chk("nonenum hidden", `(function(){var o={};Object.defineProperty(o,"x",{value:1,enumerable:false});return Object.keys(o).length})()`, "0")
	chk("enum visible", `(function(){var o={};Object.defineProperty(o,"y",{value:1,enumerable:true});return Object.keys(o).join()})()`, "y")

	// prototype checks
	chk("null proto instanceof", `Object.create(null) instanceof Object`, "false")
	chk("normal instanceof", `({}) instanceof Object`, "true")

	// property order / JSON on plain literals
	chk("json literal", `JSON.stringify({a:1,b:2})`, `{"a":1,"b":2}`)
	chk("obj keys", `Object.keys({a:1,b:2}).join()`, "a,b")
	chk("nested json", `JSON.stringify({a:{b:[1,2]}})`, `{"a":{"b":[1,2]}}`)
	chk("omits undefined", `JSON.stringify({a:undefined,b:1})`, `{"b":1}`)

	fmt.Printf("\n%d pass / %d fail\n", pass, fail)
}