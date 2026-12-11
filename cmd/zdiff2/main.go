package main

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/samaidev/samengine/pkg/vm"
)

// A broader sweep than zdiff: strings, arrays, objects, closures, classes,
// destructuring, spread, iterators, symbols, Map/Set, number formats, JSON.
// Each snippet must evaluate to a printable value.
var snippets = []string{
	// --- String ---
	`"hello".toUpperCase()`,
	`"  pad  ".trim()`,
	`"a,b,c".split(",").length`,
	`"abc".charAt(1)`,
	`"abc".indexOf("c")`,
	`"abc".slice(1)`,
	`"abc".substring(1,3)`,
	`"abc".padStart(5,"xy")`,
	`"abc".padEnd(5,"-")`,
	`"a-b-c".replaceAll("-","+")`,
	`"abc".at(-1)`,
	`"x".repeat(3)`,
	`String.fromCharCode(72,105)`,
	`"abc".includes("bc")`,
	`"abc".startsWith("ab")`,
	`"ABC".toLowerCase()`,

	// --- Array ---
	`[1,2,3].reduce((a,b)=>a+b,0)`,
	`[1,2,3].reduceRight((a,b)=>a+b,0)`,
	`[3,1,2].sort().join()`,
	`[3,1,2].sort((a,b)=>b-a).join()`,
	`[1,2,3].reverse().join()`,
	`[1,[2,[3]]].flat(2).join()`,
	`[1,2].flatMap(x=>[x,x*2]).join()`,
	`[1,2,3].find(x=>x>1)`,
	`[1,2,3].findIndex(x=>x>1)`,
	`[1,2,3].some(x=>x>2)`,
	`[1,2,3].every(x=>x>0)`,
	`[1,2,3].includes(2)`,
	`[1,2,3].indexOf(2)`,
	`[1,2,3].lastIndexOf(3)`,
	`Array.of(1,2).join()`,
	`Array.isArray([])`,
	`[1,2,3].fill(0,1).join()`,
	`[1,2,3].copyWithin(0,1).join()`,
	`[].concat([1],[2,3]).join()`,
	`[1,2,3].slice(-2).join()`,
	`[..."abc"].join("-")`,

	// --- Object / destructuring ---
	`Object.keys({a:1,b:2}).join()`,
	`Object.values({a:1,b:2}).join()`,
	`Object.entries({a:1}).map(e=>e.join(":")).join()`,
	`Object.keys(Object.assign({},{a:1},{b:2})).join()`,
	`Object.is(NaN, NaN)`,
	`Object.freeze({a:1}).a`,
	`(()=>{const {a,b=5}={a:1};return a+b})()`,
	`(()=>{const [x,y=2]=[1];return x+y})()`,
	`(()=>{const {a:{b}}={a:{b:7}};return b})()`,
	`(()=>{const [a,...r]=[1,2,3];return r.join()})()`,
	`(()=>{const {a,...o}={a:1,b:2};return Object.keys(o).join()})()`,
	`(()=>{let x;({x}={x:9});return x})()`,
	`Object.keys({...{a:1},...{b:2}}).join()`,
	`[1,...[2,3]].join()`,

	// --- Function / closure / this ---
	`(function(a,b){return a+b}).length`,
	`(function(){return arguments.length})(1,2,3)`,
	`(function f(n){return n<=1?1:n*f(n-1)})(5)`,
	`(function(){var c=0;return function(){return ++c}})()()`,
	`((a)=>(b)=>a+b)(1)(2)`,
	`(function(){return this===globalThis}).call(undefined)`,
	`({f(){return 1}}).f()`,
	`({get a(){return 5}}).a`,
	`(function(x=1,y=2){return x+y})()`,
	`(function(...r){return r.length})(1,2)`,

	// --- Class ---
	`(class A{constructor(){this.x=1}}).name`,
	`new (class{constructor(x){this.x=x}})(3).x`,
	`(()=>{class A{m(){return 1}}return new A().m()})()`,
	`(()=>{class A{constructor(){this.v=1}}class B extends A{constructor(){super();this.v+=1}}return new B().v})()`,
	`(()=>{class A{static s(){return 2}}return A.s()})()`,
	`typeof class{}`,

	// --- Control flow / exceptions ---
	`(()=>{try{throw new Error("e")}catch(e){return e.message}})()`,
	`(()=>{try{throw 1}catch{return 2}})()`,
	`(()=>{try{return 1}finally{}})()`,
	`(()=>{var s=0;for(const x of [1,2,3])s+=x;return s})()`,
	`(()=>{var s="";for(const k in {a:1,b:2})s+=k;return s})()`,
	`(()=>{let i=0;do{i++}while(i<3);return i})()`,
	`(()=>{switch(2){case 1:return "a";case 2:return "b";default:return "c"}})()`,
	`(()=>{outer:for(var i=0;i<3;i++){for(var j=0;j<3;j++){if(j==1)continue outer}}return i})()`,
	`(()=>{var x=1;{let x=2}return x})()`,

	// --- Number ---
	`(0.1+0.2).toFixed(2)`,
	`Number.isInteger(3.0)`,
	`Number.isNaN(NaN)`,
	`Number.parseFloat("3.5x")`,
	`Number.parseInt("ff",16)`,
	`(255).toString(16)`,
	`(3.14159).toFixed(3)`,
	`Math.max(...[1,5,3])`,
	`Math.min(1,2)`,
	`Math.abs(-3)`,
	`Math.floor(-1.5)+","+Math.ceil(-1.5)+","+Math.trunc(-1.5)`,
	`Math.pow(2,10)`,
	`Math.sign(-5)`,
	`Number.MAX_SAFE_INTEGER`,
	`isFinite("3")`,
	`Number("  42  ")`,

	// --- JSON / misc ---
	`JSON.parse('{"a":[1,2]}').a[1]`,
	`JSON.stringify([1,"a",true,null])`,
	`JSON.stringify({a:[1,{b:2}]})`,
	`typeof Symbol()`,
	`(()=>{const s=Symbol("k");const o={[s]:1};return o[s]})()`,
	`(()=>{const m=new Map();m.set("a",1);return m.get("a")})()`,
	`(()=>{const s=new Set([1,1,2]);return s.size})()`,
	`encodeURIComponent("a b")`,
	`decodeURIComponent("a%20b")`,
	`new Date(0).getTime()`,
}

func quote(s string) string {
	return "`" + strings.ReplaceAll(strings.ReplaceAll(s, "`", "\\`"), "${", "\\${") + "`"
}

func runNode(src string) (string, bool) {
	code := "try{console.log(String(eval(" + quote(src) + ")))}catch(e){console.log('THREW')}"
	out, err := exec.Command("node", "-e", code).CombinedOutput()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

func runOurs(src string) string {
	v := vm.New()
	res, err := v.Run(src)
	if err != nil {
		return "THREW"
	}
	return res.String()
}

func main() {
	match, differ, skipped := 0, 0, 0
	var diffs []string
	for _, s := range snippets {
		want, ok := runNode(s)
		if !ok {
			skipped++
			continue
		}
		got := runOurs(s)
		if got == want {
			match++
			continue
		}
		differ++
		diffs = append(diffs, fmt.Sprintf("  %-46s node=%-20s sam=%s", s, want, got))
	}
	fmt.Printf("%d match, %d differ, %d skipped\n\n", match, differ, skipped)
	if len(diffs) > 0 {
		fmt.Println("differences:")
		for _, d := range diffs {
			fmt.Println(d)
		}
	}
}