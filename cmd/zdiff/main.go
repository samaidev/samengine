package main

// zdiff: differential testing against the real V8 (node) as oracle.
//
// The engine's goal is to match V8. Rather than hand-writing expectations and
// hoping they are right -- which has already burned us once, with three test
// cases whose expected values were simply miscalculated -- this runs each
// snippet through both engines and compares the printed result.
//
// Disagreements are the interesting output: they are either engine bugs or
// deliberate deviations, and both deserve a decision.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/samaidev/samengine/pkg/vm"
)

// snippets are expressions whose value gets printed by both engines.
var snippets = []string{
	// --- arithmetic edge cases ---
	`1/0`, `-1/0`, `0/0`, `1/-0`, `-0 === 0`, `Object.is(-0, 0)`,
	`0.1+0.2`, `(0.1+0.2).toFixed(17)`, `1e21+""`, `1e-7+""`,
	`Math.max()`, `Math.min()`, `Math.max(1,NaN)`, `Math.round(-0.5)`,
	`Math.round(0.5)`, `Math.round(2.5)`, `Math.round(-2.5)`,
	`(-5)%3`, `5%(-3)`, `2**53+1`, `Number.MAX_SAFE_INTEGER`,
	`Number.isSafeInteger(9007199254740993)`,
	`(0.1).toPrecision(1)`, `(123.456).toFixed(2)`, `(1.005).toFixed(2)`,

	// --- string / coercion ---
	`"" + null`, `"" + undefined`, `"" + []`, `"" + {}`, `"" + [1,2]`,
	`"" + function(){}`, `String(Symbol("a"))`, `typeof Symbol()`,
	`"a"+1+2`, `1+2+"a"`, `[]+[]`, `[]+{}`, `({})+[]`,
	`"5"*"2"`, `"5"-2`, `null+1`, `undefined+1`, `true+true`,
	`+"0x10"`, `+"  42  "`, `+""`, `+"1e3"`, `parseInt("08")`,
	`parseInt("0x10", 16)`, `parseFloat("1.2.3")`,

	// --- comparison ---
	`null == undefined`, `null === undefined`, `NaN == NaN`,
	`"1" == 1`, `"1" === 1`, `[] == false`, `[0] == false`, `"">0`,
	`null > 0`, `null >= 0`, `undefined >= 0`, `"abc" < "abd"`,
	`[1,2] == "1,2"`,

	// --- objects / arrays ---
	`({a:1}).a`, `[1,2,3].length`, `[,,].length`, `[1,,3].length`,
	`Object.keys({a:1,b:2}).join()`, `JSON.stringify({a:undefined})`,
	`JSON.stringify([undefined])`, `JSON.stringify({a:[1,{b:2}]})`,
	`[1,2,3].map(x=>x*2).join()`, `[1,2,3].filter(x=>x>1).join()`,
	`[1,2,3].reduce((a,b)=>a+b,0)`, `[3,1,2].sort().join()`,
	`[10,9,1].sort().join()`, `[10,9,1].sort((a,b)=>a-b).join()`,
	`Array.from({length:3},(_,i)=>i).join()`, `[...new Set([1,1,2])].join()`,
	`Array.isArray([])`, `[].concat([1],[2]).join()`,
	`[1,2,3].slice(-2).join()`, `[1,2,3].indexOf(2)`,
	`[[1,2],[3]].flat().join()`, `[1,2,3].at(-1)`,
	`Object.assign({},{a:1}).a`, `Object.freeze({a:1}).a`,
	// --- this binding / functions ---
	`(function(){return typeof this})()`,
	`(function(){"use strict";return typeof this})()`,
	`(()=>typeof this)()`,
	`(function f(n){return n?f(n-1):"done"})(3)`,
	`[1,2,3].map(function(x){return this.m*x},{m:2}).join()`,
	`(function(a=1,b=a+1){return a+b})()`,
	`(function(...a){return a.length})(1,2,3)`,
	`((a,b)=>a+b)(1,2)`,

	// --- classes ---
	`class A{constructor(){this.x=1}} new A().x`,
	`class A{ #p=5; g(){return this.#p} } new A().g()`,
	`class A{static s=3} A.s`,
	`class A{m(){return 1}} class B extends A{} new B().m()`,
	`(class{toString(){return "T"}})()+""`,
	`class A{ get x(){return 42} } new A().x`,
	`class A{ x=1; constructor(){this.x=2} } new A().x`,
	`typeof class{}`,

	// --- control flow / closures ---
	`(function(){var a=[];for(let i=0;i<3;i++)a.push(()=>i);return a.map(f=>f()).join()})()`,
	`(function(){var a=[];for(var i=0;i<3;i++)a.push(()=>i);return a.map(f=>f()).join()})()`,
	`(function(){try{throw 1}catch(e){return e}finally{}})()`,
	`(function(){try{return 1}finally{return 2}})()`,
	`(function(){switch(2){case 1:return "a";case 2:return "b";default:return "c"}})()`,
	`(function(){var s=0;for(var k in {a:1,b:2})s++;return s})()`,
	`(function(){var s=[];for(var v of [1,2])s.push(v);return s.join()})()`,
	`(function(){var i=0;do{i++}while(i<3);return i})()`,
	`[..."abc"].join("-")`,
	`(function(){label:for(var i=0;i<3;i++){for(var j=0;j<3;j++){if(j==1)continue label}}return i})()`,

	// --- ES2022/2023 ---
	`[3,1,2].toSorted().join()`, `[1,2,3].toReversed().join()`,
	`[1,2,3].with(1,9).join()`, `[1,2,3].toSpliced(0,1).join()`,
	`[1,2,3,4].findLast(x=>x%2==0)`, `Object.hasOwn({a:1},"a")`,
	`new Error("m",{cause:"c"}).cause`,
	`(function(){class A{static{this.v=1}}return A.v})()`,

	// --- regex ---
	`/a(b)c/.exec("xabc")[1]`, `"a1b2".replace(/\d/g,"#")`,
	`"a,b".split(",").length`, `/x/g.source`, `/a/i.flags`,
	`"aaa".match(/a/g).length`, `/(\d+)/.exec("ab123")[0]`,
	`"abc".search(/b/)`, `/^\s+$/.test("  ")`,

	// --- number / symbol / misc ---
	`Number("12px")`, `Boolean("")`, `Boolean([])`, `Boolean({})`,
	`typeof null`, `typeof undefined`, `typeof function(){}`,
	`typeof 1`, `typeof "s"`, `typeof true`, `typeof Symbol()`,
	`void 0`, `(0,eval)("1+1")`,
	`[1,2,3].includes(NaN)`, `[NaN].includes(NaN)`,
	`Number.parseInt("42px")`, `Number.isNaN("NaN")`, `isNaN("NaN")`,
	`Object.prototype.toString.call([])`,
	`Object.prototype.toString.call(null)`,
	`Object.prototype.toString.call(undefined)`,
	`[].constructor === Array`, `({}).constructor === Object`,
}

func nodeEval(src string) (string, error) {
	wrapped := `try{ console.log(String(eval(` + strconvQuote(src) + `))) }catch(e){ console.log("THREW:"+e.constructor.name) }`
	cmd := exec.Command("node", "-e", wrapped)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("node: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-v" {
		verbose = true
	}

	pass, fail, skipped := 0, 0, 0
	var failures []string

	for _, src := range snippets {
		want, err := nodeEval(src)
		if err != nil {
			skipped++
			continue
		}
		v := vm.New()
		r, runErr := v.Run(src)
		got := ""
		if runErr != nil {
			// Node reports only the error's constructor name, so compare like for
		// like; message wording legitimately differs between engines.
		kind := "Error"
		msg := runErr.Error()
		for _, k := range []string{"TypeError", "RangeError", "ReferenceError", "SyntaxError", "EvalError", "URIError", "Error"} {
			if strings.Contains(msg, k) {
				kind = k
				break
			}
		}
		got = "THREW:" + kind
		} else {
			got = r.String()
		}
		if got == want {
			pass++
			if verbose {
				fmt.Printf("PASS %-46s => %s\n", trunc(src), want)
			}
			continue
		}
		fail++
		failures = append(failures, fmt.Sprintf("%-46s node=%-18s sam=%s", trunc(src), want, got))
	}

	if verbose {
		for _, f := range failures {
			fmt.Println("FAIL " + f)
		}
	}
	fmt.Printf("\n%d match, %d differ, %d skipped\n", pass, fail, skipped)
	if fail > 0 && !verbose {
		fmt.Println("\ndifferences:")
		for _, f := range failures {
			fmt.Println("  " + f)
		}
	}
}

var verbose bool

func trunc(s string) string {
	if len(s) > 44 {
		return s[:44]
	}
	return s
}