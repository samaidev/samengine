package vm

import "testing"

// Private class members and hot-call paths are both areas where a silent
// wrong-answer regression is much more likely than a panic, so they get
// explicit value assertions rather than "it did not crash" checks.
func TestClassPrivateMembers(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"read", `class A{ #p=1; get(){return this.#p} } new A().get()`, "1"},
		{"write", `class A{ #p=1; set(v){this.#p=v} get(){return this.#p} } var a=new A(); a.set(9); a.get()`, "9"},
		{"two privates", `class A{ #a=1; #b=2; get(){return this.#a+this.#b} } new A().get()`, "3"},
		{"private method", `class A{ #f(){return 7} run(){return this.#f()} } new A().run()`, "7"},
		{"not in Object.keys", `class A{ #p=3 } Object.keys(new A()).length`, "0"},
		{"not in JSON", `class A{ #p=3 } JSON.stringify(Object.keys(new A()))`, "[]"},
		// The same private name in two classes must stay two bindings.
		{"same name two classes",
			`class A{ #p=1; get(){return this.#p} } class B{ #p=2; get(){return this.#p} } [new A().get(), new B().get()].join("|")`, "1|2"},
		{"inherited private",
			`class A{ #p=1; get(){return this.#p} } class B extends A{ #p=2; get2(){return this.#p} } var b=new B(); [b.get(), b.get2()].join("|")`, "1|2"},
		{"private state accumulates",
			`class C{ #n=0; inc(){ this.#n=this.#n+1; return this.#n } } var c=new C(); c.inc(); c.inc(); c.inc()`, "3"},
		{"for-in skips private",
			`class D{ #s=1; vis=2 } var ks=[]; for(var k in new D()){ ks.push(k) } ks.join(",")`, "vis"},
		{"public field still visible", `class A{ #p=1; pub=2 } var a=new A(); [a.pub, Object.keys(a).join(",")].join("|")`, "2|pub"},
		{"multiple instance fields", `class A{ x=1; y=2; z=3 } var a=new A(); [a.x,a.y,a.z].join("|")`, "1|2|3"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := New()
			r, err := v.Run(c.src)
			if err != nil {
				t.Fatalf("run error: %v\nsrc: %s", err, c.src)
			}
			if got := r.String(); got != c.want {
				t.Fatalf("got %q want %q\nsrc: %s", got, c.want, c.src)
			}
		})
	}
}

// Functions called past the baseline-JIT threshold take a different code path,
// so these assert the result is still the interpreter's answer.
// Note `s=f(...)` overwrites and `s=s+f(...)` accumulates -- the expectations
// below were cross-checked with an independent implementation.
func TestHotCallPaths(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"overwrite keeps last", `function add(a,b){ return a+b } var s=0; for(var i=0;i<40;i++){ s=add(i,i) } s`, "78"},
		{"accumulate", `function add(a,b){ return a+b } var s=0; for(var i=0;i<40;i++){ s=s+add(i,i) } s`, "1560"},
		{"closure upvalue", `var base=100; function f(x){ return x+base } var s=0; for(var i=0;i<40;i++){ s=s+f(i) } s`, "4780"},
		{"square loop", `function sq(x){ return x*x } var s=0; for(var i=0;i<50;i++){ s=s+sq(i) } s`, "40425"},
		{"branchy callee", `function pick(n){ if(n%2===0){ return "even" } return "odd" } var e=0; for(var i=0;i<40;i++){ if(pick(i)==="even") e=e+1 } e`, "20"},
		{"recursion falls back", `function fib(n){ if(n<2){ return n } return fib(n-1)+fib(n-2) } fib(15)`, "610"},
		{"object result", `function mk(v){ var o={k:v}; return o.k } var s=0; for(var i=0;i<40;i++){ s=s+mk(i) } s`, "780"},
		{"three params", `function mul(a,b,c){ return a*b*c } var s=0; for(var i=1;i<40;i++){ s=s+mul(i,2,3) } s`, "4680"},
		{"nested loop in callee", `function acc(n){ var s=0; for(var i=0;i<n;i++){ s=s+i } return s } var t=0; for(var k=0;k<35;k++){ t=t+acc(5) } t`, "350"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := New()
			r, err := v.Run(c.src)
			if err != nil {
				t.Fatalf("run error: %v\nsrc: %s", err, c.src)
			}
			if got := r.String(); got != c.want {
				t.Fatalf("got %q want %q\nsrc: %s", got, c.want, c.src)
			}
		})
	}
}
