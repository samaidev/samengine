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

	// --- optional chaining / nullish ---
	`({a:{b:1}})?.a?.b`, `null?.x`, `undefined?.x?.()`,
	`({f(){return 7}})?.f?.()`, `null ?? "d"`, `0 ?? "d"`, `"" ?? "d"`,
	`(function(){let a;return a?.b ?? "none"})()`,

	// --- template literals ---
	"`a${1+1}b`", "`${[1,2]}`", "`x${null}y`",

	// --- generators / iterators ---
	`(function*(){yield 1;yield 2})().next().value`,
	`[...(function*(){yield 1;yield 2})()].join()`,
	`(function(){const g=(function*(){yield 1;return 9})();g.next();return g.next().value})()`,
	`[...new Map([[1,"a"]]).keys()].join()`,

	// --- Map / Set ---
	`(function(){const s=new Set([1,2,2]);return s.size})()`,
	`(function(){const m=new Map();m.set("k",1);return m.get("k")})()`,
	`(function(){const m=new Map();m.set("k",1);return m.has("k")})()`,
	`(function(){const s=new Set([1,2]);s.add(3);return s.size})()`,
	`(function(){const s=new Set([1,2]);s.add(2);return s.size})()`,

	// --- property accessors on literals ---
	`(function(){const o={get x(){return 5}};return o.x})()`,
	`(function(){const o={_v:1,get v(){return this._v},set v(n){this._v=n*2}};o.v=3;return o.v})()`,
	`(function(){const o={};Object.defineProperty(o,"x",{value:1,enumerable:false});return Object.keys(o).length})()`,
	`(function(){const o={};Object.defineProperty(o,"x",{value:1});return o.x})()`,

	// --- Proxy / Reflect ---
	`(function(){const p=new Proxy({},{get:()=>42});return p.anything})()`,
	`Reflect.has({a:1},"a")`,
	`Reflect.ownKeys({a:1,b:2}).length`,

	// --- promise ordering ---
	`(function(){let r=[];Promise.resolve().then(()=>r.push("m"));r.push("s");return r.join()})()`,

	// --- closures and scoping ---
	`(function(){var f=[];for(let i=0;i<2;i++){f.push(()=>i)}return f[1]()})()`,
	`(function(){const o={a:1};return (()=>o.a)()})()`,

	// --- error handling shapes ---
	`(function(){try{throw new RangeError("r")}catch(e){return e instanceof RangeError}})()`,
	`(function(){try{throw "s"}catch(e){return typeof e}})()`,
	`(function(){try{return "t"}finally{}})()`,
	`(function(){try{1}finally{return "f"}})()`,
	`(function(){var r=[];try{throw 1}catch(e){r.push("c")}finally{r.push("f")}return r.join()})()`,

	// --- getters through prototype chain ---
	`(function(){class A{get v(){return 3}}return Object.create(A.prototype).v})()`,
	`(function(){const base={get v(){return 1}};const o=Object.create(base);return o.v})()`,

	// --- destructuring and spread: the syntax real code is built from ---
	`(function(){const [a,b]=[1,2];return a+b})()`,
	`(function(){const {x,y=5}={x:1};return x+y})()`,
	`(function(){const {a:{b}}={a:{b:7}};return b})()`,
	`(function(){const [a,,c]=[1,2,3];return a+c})()`,
	`(function(){const [x,...rest]=[1,2,3];return rest.join()})()`,
	`(function(){const {a,...rest}={a:1,b:2,c:3};return JSON.stringify(rest)})()`,
	`(function f(...xs){return xs.length})(1,2,3)`,
	`Math.max(...[1,5,3])`,
	`JSON.stringify({...{a:1},b:2})`,
	`[...[1,2],3].join()`,
	`(function(){const {length}=[1,2,3];return length})()`,
	`(function(){let a=1;[a]=[9];return a})()`,

	// --- classes ---
	`(class A{constructor(x){this.x=x}get y(){return this.x*2}}).length`,
	`new (class A{constructor(x){this.x=x}})(3).x`,
	`(class A{f(){return 1}}).prototype.f.call(null)`,
	`(class A{static s(){return 2}}).s()`,
	`(function(){class A{};class B extends A{};return new B() instanceof A})()`,
	`(function(){class A{m(){return 1}};class B extends A{m(){return super.m()+1}};return new B().m()})()`,
	`typeof class{}`,
	`(class A{}).name`,

	// --- object model ---
	`Object.keys({a:1,b:2}).join()`,
	`Object.values({a:1,b:2}).join()`,
	`Object.entries({a:1}).map(e=>e[0]+e[1]).join()`,
	`Object.assign({a:1},{b:2}).b`,
	`Object.freeze({a:1}).a`,
	`(function(){const o={};Object.defineProperty(o,"x",{value:1,enumerable:false});return Object.keys(o).length})()`,
	`"a" in {a:1}`,
	`({a:1}).hasOwnProperty("a")`,
	`Object.getPrototypeOf([])===Array.prototype`,
	`Object.create(null) instanceof Object`,
	`Object.is(NaN,NaN)`, `Object.is(0,-0)`,

	// --- arrays ---
	`[3,1,2].sort().join()`,
	`[3,1,2].sort((a,b)=>b-a).join()`,
	`[1,2,3].reduce((a,b)=>a+b)`,
	`[1,2,3].reduce((a,b)=>a+b,10)`,
	`[1,2,3].flatMap(x=>[x,x]).join()`,
	`[[1,[2]]].flat(2).join()`,
	`[1,2,3].at(-1)`,
	`[1,2,3].slice(1).join()`,
	`[1,2,3].concat([4]).join()`,
	`Array.isArray([])`,
	`Array.of(1,2).join()`,
	`new Array(3).length`,
	`[..."abc"].join()`,
	`[1,2,3].filter(x=>x>1).map(x=>x*2).join()`,
	`[1,2,3].every(x=>x>0)`, `[1,2,3].some(x=>x>2)`,

	// --- strings ---
	`"abc".at(-1)`,
	`"a-b-c".split("-").join("+")`,
	`"  x ".trim()`,
	`"abc".padStart(5,"0")`,
	`"abc".padEnd(5,".")`,
	`"abc".includes("b")`,
	`"abc".repeat(2)`,
	`"abc".charCodeAt(0)`,
	`String.fromCharCode(97)`,
	`"abc".toUpperCase()`,
	`"\u{1F600}".length`,
	`[...""].length`,
	"`a${1+1}b`",
	"String.raw`a\\nb`",

	// --- Map / Set ---
	`(function(){const m=new Map();m.set("a",1);return m.get("a")})()`,
	`(function(){const m=new Map([["a",1]]);return m.size})()`,
	`(function(){const s=new Set([1,1,2]);return s.size})()`,
	`(function(){const s=new Set([1,2]);return [...s].join()})()`,
	`(function(){const m=new Map([[1,"x"]]);return [...m.keys()].join()})()`,
	`(function(){const s=new Set();s.add(NaN);return s.has(NaN)})()`,

	// --- functions and closures ---
	`(function(){let n=0;return function(){return ++n}})().call()===1`,
	`(function(){function f(a,b){return a+b}return f(1,2)})()`,
	`(function(){return (function(){return arguments.length})(1,2,3)})()`,
	`(function(){return (()=>arguments.length)(1,2,3)}).length`,
	`(function(a=1){return a})()`,
	`(function({a}={a:4}){return a})()`,
	`(function(){const f=x=>y=>x+y;return f(1)(2)})()`,
	`(function(){var f=function g(n){return n<=1?1:n*g(n-1)};return f(5)})()`,
	`(function(){return this===undefined}).call(undefined)`,
	`(function(){"use strict";return this}).call(undefined)===undefined`,

	// --- control flow / exceptions ---
	`(function(){try{throw new Error("x")}catch(e){return e.message}})()`,
	`(function(){try{JSON.parse("{")}catch(e){return e instanceof SyntaxError}})()`,
	`(function(){try{return 1}finally{}})()`,
	`(function(){let s="";for(const c of "ab")s+=c;return s})()`,
	`(function(){let s=0;for(const v of [1,2,3])s+=v;return s})()`,
	`(function(){let s="";for(const k in {a:1,b:2})s+=k;return s})()`,
	`(function(){let i=0;while(i<3)i++;return i})()`,
	`(function(){let s=0;outer:for(let i=0;i<3;i++){for(let j=0;j<3;j++){if(j==1)continue outer;s++}}return s})()`,
	`(function(){switch(2){case 1:return "a";case 2:return "b";default:return "c"}})()`,
	`(function(){let x=null;return x??"d"})()`,
	`(0||"x")`, `(1&&"y")`,
	`(function(){let a=0;a||=5;return a})()`,

	// --- Promise / async (microtask drain) ---
	`(function(){let r="";Promise.resolve(1).then(v=>{r=v});return typeof r})()`,
	`(function(){return typeof Promise})()`,
	`Promise.resolve(1) instanceof Promise`,
	`(function(){let s=0;[1,2].forEach(v=>{s+=v});return s})()`,

	// --- JSON ---
	`JSON.stringify([1,{a:2}])`,
	`JSON.stringify("x")`,
	`JSON.stringify({a:[1,2]})`,
	`JSON.parse('{"a":[1,2]}').a[1]`,
	`JSON.stringify({a:1},null,0)`,
	`JSON.stringify(null)`,
	`JSON.parse("null")`,

	// --- Math / Number ---
	`Math.trunc(-1.5)`,
	`Math.sign(-3)`,
	`Math.hypot(3,4)`,
	`Math.imul(3,4)`,
	`Math.clz32(1)`,
	`Number.EPSILON>0`,
	`(255).toString(16)`,
	`(8).toString(2)`,
	`parseInt("ff",16)`,
	`Number.MAX_VALUE>1e308`,
	`Number.isInteger(1.0)`,
	`(1.2345).toFixed(2)`,

	// --- destructuring (declaration, assignment, params, loops) ---
	`(function(){ var [a,b]=[1,2]; return a+','+b })()`,
	`(function(){ var {x,y}={x:3,y:4}; return x+','+y })()`,
	`(function(){ var [p,[q,r]]=[1,[2,3]]; return p+','+q+','+r })()`,
	`(function(){ var {m:{n}}={m:{n:9}}; return n })()`,
	`(function(){ var [u=7]=[]; return u })()`,
	`(function(){ var [h,...t]=[1,2,3]; return h+','+t.length })()`,
	`(function(){ var a,b; [a,b]=[1,2]; return a+','+b })()`,
	`(function(){ var o={}; ({x:o.p}={x:5}); return o.p })()`,
	`(function(){ var c,d; ({c,d}={c:7,d:8}); return c+','+d })()`,
	`(function(){ function f([m,n],{k}){return m+n+k} return f([1,2],{k:3}) })()`,
	`(function(){ function g(...r){return r.length} return g(1,2,3) })()`,
	`(function(){ var s=0; for (var [u,v] of [[1,2],[3,4]]) s+=u+v; return s })()`,
	`(function(){ var [z1=10,z2=20]=[undefined,2]; return z1+','+z2 })()`,
	`(function(){ var {a:aa=99}={}; return aa })()`,
	`(function(){ var [{q1},{q2}]=[{q1:1},{q2:2}]; return q1+','+q2 })()`,
	`(function(){ var t1,t2; [t1,...t2]=[1,2,3]; return t1+','+t2.length })()`,
	`(function(){ var {aa,bb=5}={aa:1}; return aa+','+bb })()`,
	`(function(){ var o={}; [o.a, o.b] = [1,2]; return o.a+','+o.b })()`,
	`(function(){ var swap=[1,2]; [swap[0],swap[1]]=[swap[1],swap[0]]; return swap[0]+','+swap[1] })()`,
	`(function(){ var [,,third]=[1,2,3]; return third })()`,
	`(function(){ var {a:[b1,b2]}={a:[5,6]}; return b1+','+b2 })()`,
	`(function(){ var {p:{q:{r}}}={p:{q:{r:7}}}; return r })()`,
	`(function(){ var k='dyn'; var {[k]:dv}={dyn:42}; return dv })()`,
	`(function(){ var d1; [d1=100]=[]; return d1 })()`,
	`(function(){ var o4={}; [o4.n=9]=[]; return o4.n })()`,
	`(function(){ function h({a=1,b=2}={}){return a+b} return h()+','+h({a:10}) })()`,
	`(function(){ var s1=''; for(var {v} of [{v:1},{v:2}]) s1+=v; return s1 })()`,
	`(function(){ var o3={}; [o3.m={}]= []; o3.m.v=1; return o3.m.v })()`,
	`(function(){ var arr=[1,2,3,4]; var [f1,...fr]=arr; return f1+','+fr.join('-') })()`,
	`(function(){ function k(o){return o.a} return 'x:'+k({a:10}) })()`,

	// ---------------------------------------------------------------
	// Compound assignment. This entire family was a silent no-op for
	// member targets until it was fixed; these cases pin the behaviour
	// down so it cannot regress quietly again.
	// ---------------------------------------------------------------
	`(function(){var o={n:1};o.n+=2;return o.n})()`,
	`(function(){var o={n:10};o.n-=4;return o.n})()`,
	`(function(){var o={n:3};o.n*=4;return o.n})()`,
	`(function(){var o={n:20};o.n/=5;return o.n})()`,
	`(function(){var o={n:17};o.n%=5;return o.n})()`,
	`(function(){var o={n:2};o.n**=10;return o.n})()`,
	`(function(){var o={n:12};o.n&=10;return o.n})()`,
	`(function(){var o={n:12};o.n|=3;return o.n})()`,
	`(function(){var o={n:12};o.n^=10;return o.n})()`,
	`(function(){var o={n:3};o.n<<=2;return o.n})()`,
	`(function(){var o={n:12};o.n>>=2;return o.n})()`,
	`(function(){var o={n:-1};o.n>>>=28;return o.n})()`,
	`(function(){var a=[1,2,3];a[0]+=10;return a[0]})()`,
	`(function(){var a=[1];var i=0;a[i]+=5;return a[0]})()`,
	`(function(){var s="a";s+="b";return s})()`,
	`(function(){var o={s:"a"};o.s+="b";return o.s})()`,
	`(function(){var o={};o.n+=1;return String(o.n)})()`,
	`(function(){var o={n:1};var r=(o.n+=2);return r+","+o.n})()`,
	`(function(){var o={n:1};o.n+=1;o.n+=1;o.n+=1;return o.n})()`,
	`(function(){var o={sum:0};for(var i=1;i<=4;i++)o.sum+=i;return o.sum})()`,
	`(function(){var st=0;var o={set n(v){st=v},get n(){return st}};o.n=10;o.n+=5;return st+","+o.n})()`,
	`(function(){var o={n:5};o.n%=3;return o.n})()`,
	`(function(){var a=[10,20];a[1]-=5;return a[1]})()`,
	`(function(){var o={a:{b:1}};o.a.b+=9;return o.a.b})()`,
	`(function(){var a=[[1]];a[0][0]+=4;return a[0][0]})()`,
	`(function(){var o={n:"5"};o.n+=1;return o.n})()`,
	`(function(){var o={n:1};o.n+=null;return o.n})()`,
	`(function(){var o={n:1};o.n+=undefined;return String(o.n)})()`,
	`(function(){var calls=0;var t={n:5};function g(){calls++;return t}g().n+=1;return calls+","+t.n})()`,

	// ---------------------------------------------------------------
	// Compound assignment corner cases: how many times the receiver and
	// the index are evaluated, and what happens when the target is an
	// accessor, a getter-only property, or a frozen object. Getting the
	// evaluation count wrong is invisible unless you count the side
	// effects, which is exactly what these do.
	// ---------------------------------------------------------------
	`(function(){var n=0;var o={v:1};function r(){n++;return o}r().v+=1;return n+","+o.v})()`,
	`(function(){var n=0;var a=[1];function r(){n++;return a}r()[0]+=1;return n+","+a[0]})()`,
	`(function(){var n=0;var a=[1];function ix(){n++;return 0}a[ix()]+=1;return n+","+a[0]})()`,
	`(function(){var n=0;function ix(){n++;return 0}var a=[1];a[ix()]+=1;return n})()`,
	`(function(){var o={get n(){return 1}};try{o.n+=1;return "no-throw"}catch(e){return e.constructor.name}})()`,
	`(function(){var st=1;var o={get n(){return st}};o.n+=1;return st})()`,
	`(function(){var log="";var o={set n(v){log+="s"+v},get n(){log+="g";return 1}};o.n+=2;return log})()`,
	`(function(){var o=Object.freeze({n:1});try{o.n+=1;return o.n}catch(e){return e.constructor.name}})()`,
	`(function(){var o={n:1};o.n**=2;o.n**=2;return o.n})()`,
	`(function(){var o={n:8};o.n>>>=1;return o.n})()`,
	`(function(){var o={n:-8};o.n>>=1;return o.n})()`,
	`(function(){var s="x";s+="y";s+="z";return s})()`,
	`(function(){var o={s:1};o.s+="";return typeof o.s+","+o.s})()`,
	`(function(){var o={n:true};o.n+=1;return o.n})()`,
	`(function(){var o={n:[1,2]};o.n+=1;return o.n})()`,
	`(function(){var o={n:[]};o.n+=1;return o.n})()`,
	`(function(){var o={n:{}};o.n+=1;return o.n})()`,
	`(function(){var o={n:1};o.n+=true;return o.n})()`,
	`(function(){var o={n:"3"};o.n-=1;return o.n})()`,
	`(function(){var o={n:"3"};o.n*=2;return o.n})()`,
	`(function(){var o={n:1};var r=o.n++;return r+","+o.n})()`,
	`(function(){var o={n:1};var r=++o.n;return r+","+o.n})()`,
	`(function(){var o={n:1};var r=o.n--;return r+","+o.n})()`,
	`(function(){var a=[1,2];a[0]+=a[1];return a[0]})()`,
	`(function(){var a=[1,2];var b=a;a[0]+=1;return b[0]})()`,
	`(function(){var o={a:{n:1}};var p=o.a;p.n+=1;return o.a.n})()`,
	`(function(){var o=Object.create({n:5});o.n+=1;return o.n+","+o.hasOwnProperty("n")})()`,
	`(function(){var o={n:1};delete o.n;o.n+=1;return String(o.n)})()`,
	`(function(){var o={};o.n=o.n||0;o.n+=1;o.n+=1;return o.n})()`,
	`(function(){var t=0;var o={n:0};while(t<3){o.n+=t;t++}return o.n})()`,
	`(function(){var o={n:0};for(var i=5;i>0;i--)o.n+=i;return o.n})()`,
	`(function(){var o={n:10};do{o.n-=3}while(o.n>0);return o.n})()`,
	`(function(){var o={n:1};o["n"]+=1;return o.n})()`,
	`(function(){var k="n";var o={n:1};o[k]+=1;return o.n})()`,
	`(function(){var i=0;var a=[0];a[i++]+=5;return a[0]+","+i})()`,
	`(function(){var o={n:1};return (o.n+=1,o.n+=1,o.n)})()`,

	// ---------------------------------------------------------------
	// String boundaries. Empty strings, lone slashes, multi-byte text,
	// escapes and templates -- all places where a lexer that peeks one
	// byte too far silently produces a different value.
	// ---------------------------------------------------------------
	`typeof "/x/"`,
	`("/x/").length`,
	`"/x/".split("/").length`,
	`"\"".length`,
	`'\''.length`,
	`"\\".length`,
	`"a\\tb".length`,
	`"\u0041"`,
	`"\u{41}"`,
	`"\x41"`,
	`"a\u2028b".length`,
	`"\0".charCodeAt(0)`,
	`"é".length`,
	`"日本語".length`,
	`[...("日本語")].length`,
	`"emoji😀".length`,
	`[...("emoji😀")].length`,
	`"".length`,
	`""+""`,
	`"".split(",").length`,
	`"".charAt(0)===""`,
	`"abc".slice(0,0)===""`,
	`"a"+"b"==="ab"`,
	`"A".toLowerCase()`,
	`"ß".toUpperCase()`,
	`"İ".toLowerCase().length`,
	"String.raw`a\\nb`.length",
	"``.length",
	"`a${1+1}b`",
	"`${1}${2}`",
	"`${`${`x`}`}`",
	`"abc".localeCompare("abd")<0`,
	`"  ".trim()===""`,
	`"\n".trim()===""`,
	`"a,b,,c".split(",").length`,
	`"a,b,,c".split(",,").length`,
	`"aaa".replace("a","b")`,
	`"aaa".replace(/a/g,"b")`,
	`"a-b_c".replace(/[-_]/g,".")`,
	`"café".normalize("NFC").length`,

	// ---------------------------------------------------------------
	// RegExp state. lastIndex is mutable global state on the regex
	// object, so a shared literal can behave differently the second
	// time through. source/flags must round-trip.
	// ---------------------------------------------------------------
	`/a/.source`,
	`/a/g.flags`,
	`/a/gi.flags`,
	`/a/gimsuy.flags`,
	`/a/g.lastIndex`,
	`(function(){var r=/a/g;r.test("aa");return r.lastIndex})()`,
	`(function(){var r=/a/g;r.test("aa");r.test("aa");return r.lastIndex})()`,
	`(function(){var r=/a/g;return [r.test("aa"),r.test("aa"),r.test("aa")].join()})()`,
	`(function(){var r=/a/g;r.lastIndex=5;return r.lastIndex})()`,
	`(function(){var r=new RegExp("a","g");r.exec("xa");return r.lastIndex})()`,
	`(function(){var r=/a/g;r.exec("aab");var m=r.exec("aab");return m.index})()`,
	`(function(){var r=/(a)(b)/;var m=r.exec("zab");return m[0]+","+m[1]+","+m[2]})()`,
	`(function(){var m="zab".match(/(a)(b)/);return m.index})()`,
	`(function(){var r=/(\d+)-(\d+)/;var m=r.exec("1-2");return m[1]+"/"+m[2]})()`,
	`(function(){var r=/(a)?b/;var m=r.exec("b");return String(m[1])})()`,
	`(function(){var r=/^a$/m;return r.test("x\na")})()`,
	`(function(){var r=/^a$/;return r.test("x\na")})()`,
	`(function(){var r=/a.b/s;return r.test("a\nb")})()`,
	`(function(){var r=/./s;return r.test("\n")})()`,
	`(function(){var r=/./;return r.test("\n")})()`,
	`(function(){var r=/a/y;r.lastIndex=1;return [r.test("aa"),r.lastIndex].join()})()`,
	`(function(){var r=/(?:a|(b))/;var m=r.exec("a");return String(m[1])})()`,
	`(function(){var r=/a/g;return "aaa".replace(r,"b")})()`,
	`(function(){var r=/a/g;return "aaa".split(r).length})()`,
	`(function(){var r=/a/;return r.test(/a/)})()`,
	`(function(){var r=/a/;return String(/a/)})()`,
	`(function(){var r=new RegExp("/");return r.source})()`,
	`(function(){var r=new RegExp("\\/");return r.source})()`,
	`(function(){var r=/[/]/;return r.test("/")})()`,
	`(function(){var r=/a{2}/;return r.test("aa")})()`,
	`(function(){var r=/(a)\1/;return r.test("aa")})()`,
	`(function(){var r=/(?<n>a)/;var m=r.exec("a");return m.groups.n})()`,
	`(function(){var r=/a/d;var m=r.exec("a");return m.indices[0].join("-")})()`,
	`(function(){var r=/a/gim;return r.global+","+r.ignoreCase+","+r.multiline})()`,
	`(function(){var r=/a/s;return r.dotAll})()`,
	`(function(){var r=/a/u;return r.unicode})()`,
	`(function(){var r=/a/y;return r.sticky})()`,

	// ---------------------------------------------------------------
	// String literals that begin with a slash. These used to be
	// compiled to RegExp objects, so typeof lied and length was
	// undefined. Both sides must agree on the plain string.
	// ---------------------------------------------------------------
	`typeof "/"`,
	`("/").length`,
	`"a"+"/"+"b"`,
	`"/"`,
	`"/abc"`,
	`"abc/"`,
	`"//"`,
	`"/usr/local/bin"`,
	`JSON.stringify("/")`,
	`"/".repeat(3)`,
	`String("/".charCodeAt(0))`,
	`["/","x"].join(",")`,
	`"/" === "/"`,
	`"a/b".split("/").join("|")`,
	`"/" + "/" + "/"`,
	`typeof "/x/"`,
	`("/x/").length`,
	`"/a/".indexOf("/")`,

	// real regex literals must still be regexes
	`typeof /abc/`,
	`/abc/.test("xabcx")`,
	`/^a+$/.source`,
	`/abc/gi.flags`,
	`"a1b2".replace(/\d/g,"#")`,
	`"abc".match(/b/)[0]`,
	`/a(b)c/.exec("abc")[1]`,
	`/(a)(b)/.exec("ab").length`,
	`"a.b".replace(/\./g,"-")`,
	`/x/g.global`,
	`/x/i.ignoreCase`,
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