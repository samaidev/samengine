package vm

import "testing"

// Regression tests for destructuring. Every case returned a wrong value before
// the corresponding fix; none of them threw.

func runStr(t *testing.T, src string) string {
	t.Helper()
	v := New()
	res, err := v.Run(src)
	if err != nil {
		t.Fatalf("Run(%q) error: %v", src, err)
	}
	return res.ToString()
}

// Bug: assignment destructuring into members dropped the target, and
// OP_SET_PROPERTY left a stray value that shifted every later element.
func TestDestructuringAssignToMember(t *testing.T) {
	cases := []struct{ src, want string }{
		{`var o={}; [o.a,o.b]=[1,2]; o.a+','+o.b`, "1,2"},
		{`var o={}; ({x:o.p}={x:5}); ''+o.p`, "5"},
		{`var o={}; ({x:o.p,y:o.q}={x:3,y:4}); o.p+','+o.q`, "3,4"},
		{`var swap=[1,2]; [swap[0],swap[1]]=[swap[1],swap[0]]; swap[0]+','+swap[1]`, "2,1"},
		{`var o={}; [o.n=9]=[]; ''+o.n`, "9"},
		{`var o={}; [o.m={}]=[]; o.m.v=1; ''+o.m.v`, "1"},
	}
	for _, c := range cases {
		if got := runStr(t, c.src); got != c.want {
			t.Errorf("src=%s\n got=%q want=%q", c.src, got, c.want)
		}
	}
}

// Bug: convertToPattern ignored SpreadElement, so `[a, ...rest] = xs` lost the
// rest target; holes were also miscounted.
func TestDestructuringRestAndHoles(t *testing.T) {
	cases := []struct{ src, want string }{
		{`var t1,t2; [t1,...t2]=[1,2,3]; t1+','+t2.length`, "1,2"},
		{`var arr=[1,2,3,4]; var [f1,...fr]=arr; f1+','+fr.join('-')`, "1,2-3-4"},
		{`var [,,third]=[1,2,3]; ''+third`, "3"},
		{`var a1,a2; [a1,,a2]=[1,2,3]; a1+','+a2`, "1,3"},
	}
	for _, c := range cases {
		if got := runStr(t, c.src); got != c.want {
			t.Errorf("src=%s\n got=%q want=%q", c.src, got, c.want)
		}
	}
}

// Bug: nested / computed / default forms.
func TestDestructuringNestedAndComputed(t *testing.T) {
	cases := []struct{ src, want string }{
		{`var {a:[b1,b2]}={a:[5,6]}; b1+','+b2`, "5,6"},
		{`var {p:{q:{r}}}={p:{q:{r:7}}}; ''+r`, "7"},
		{`var k='dyn'; var {[k]:dv}={dyn:42}; ''+dv`, "42"},
		{`var [p,[q,r]]=[1,[2,3]]; p+','+q+','+r`, "1,2,3"},
		{`var {a:aa=99}={}; ''+aa`, "99"},
		{`var {aa,bb=5}={aa:1}; aa+','+bb`, "1,5"},
		{`var d1; [d1=100]=[]; ''+d1`, "100"},
		{`var s=0; for(var {v} of [{v:1},{v:2}]) s+=v; ''+s`, "3"},
	}
	for _, c := range cases {
		if got := runStr(t, c.src); got != c.want {
			t.Errorf("src=%s\n got=%q want=%q", c.src, got, c.want)
		}
	}
}

// Bug: the default-parameter prologue emitted LOAD_LOCAL / JUMP_IF_NOT_UNDEF /
// STORE_LOCAL, but JUMP_IF_NOT_UNDEF pops -- so the "has value" path stored
// whatever sat below the popped value and clobbered the argument. It only
// showed up once the caller's stack had extra entries (e.g. 'x:' + f({...})).
func TestDefaultParamKeepsArgument(t *testing.T) {
	cases := []struct{ src, want string }{
		{`function h({a=1,b=2}={}){return a+b} ''+h()`, "3"},
		{`function h({a=1,b=2}={}){return a+b} ''+h({a:10})`, "12"},
		{`function h({a=1,b=2}={}){return a+b} 'x:'+h()+','+h({a:10})`, "x:3,12"},
		{`function k(o){return o.a} 'x:'+k({a:10})`, "x:10"},
		{`function k2(x,o){return x+o.a} 'y:'+k2(1,{a:10})`, "y:11"},
		{`function f(a=5){return a} 'p:'+f()+','+f(1)`, "p:5,1"},
		{`function f(a=5,b=a*2){return a+b} ''+f()`, "15"},
		{`function g(x,{y=2}={}){return x+y} ''+g(1,{y:3})`, "4"},
	}
	for _, c := range cases {
		if got := runStr(t, c.src); got != c.want {
			t.Errorf("src=%s\n got=%q want=%q", c.src, got, c.want)
		}
	}
}