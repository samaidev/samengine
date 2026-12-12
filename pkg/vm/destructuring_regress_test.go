package vm

import "testing"

// Regression tests for destructuring forms that were silently wrong or crashed.
// Every case below produced a wrong value, a panic, or lost output before the
// corresponding fix; none of them threw a catchable JS error.

func TestCatchParamDestructuring(t *testing.T) {
	cases := []struct{ src, want string }{
		{`var r=''; try{throw {code:42}}catch({code}){r=''+code} r`, "42"},
		{`var r=''; try{throw [7,8]}catch([a,b]){r=a+','+b} r`, "7,8"},
		{`var r=''; try{throw {x:1,y:2}}catch({x,y}){r=x+y} r`, "3"},
		{`var r=''; try{throw {a:{b:9}}}catch({a:{b}}){r=''+b} r`, "9"},
		{`var r=''; try{throw 'e'}catch(e){r=e} r`, "e"},
	}
	for _, c := range cases {
		if got := runStr(t, c.src); got != c.want {
			t.Errorf("%s = %q, want %q", c.src, got, c.want)
		}
	}
}

// The default-parameter prologue used to pop the tested value twice, so a
// supplied argument was replaced by the default and the operand stack came up
// one short (which also corrupted whatever the caller did next).
func TestDefaultParamPrologueBalances(t *testing.T) {
	cases := []struct{ src, want string }{
		{`var f=({a=5}={})=>a; f({a:1})+','+f()+','+f({})`, "1,5,5"},
		{`var f=({a=5}={})=>a; var r=f({a:1})+'|'+f(); r`, "1|5"},
		{`function g({a=5}={}){return a} g({a:1})+','+g()`, "1,5"},
		{`var f=(x=7)=>x; f(3)+','+f()`, "3,7"},
		{`var f=({a,b}={a:1,b:2})=>a+b; ''+f()+','+f({a:10,b:20})`, "3,30"},
	}
	for _, c := range cases {
		if got := runStr(t, c.src); got != c.want {
			t.Errorf("%s = %q, want %q", c.src, got, c.want)
		}
	}
}

// Object rest in an assignment target: convertToPattern ignored the spread
// property, so `({a, ...r} = src)` left r undefined.
func TestObjectRestAssignmentTarget(t *testing.T) {
	cases := []struct{ src, want string }{
		{`var a,r; ({a,...r}={a:1,b:2}); a+'|'+JSON.stringify(r)`, `1|{"b":2}`},
		{`var o={},q=null; ({x:o.p,...q}={x:1,y:2,z:3}); o.p+'|'+JSON.stringify(q)`, `1|{"y":2,"z":3}`},
		{`var a,r; ({a,...r}={a:1}); JSON.stringify(r)`, `{}`},
	}
	for _, c := range cases {
		if got := runStr(t, c.src); got != c.want {
			t.Errorf("%s = %q, want %q", c.src, got, c.want)
		}
	}
}

// A string is iterable, so an array rest element collects the rest of the code
// points instead of yielding undefined.
func TestArrayRestOverString(t *testing.T) {
	cases := []struct{ src, want string }{
		{`var [a,...b]='xyz'; a+'|'+b.join('')`, "x|yz"},
		{`var [a,b,...c]='abcd'; a+b+'|'+c.join('-')`, "ab|c-d"},
		{`var [a,...b]='x'; a+'|'+b.length`, "x|0"},
	}
	for _, c := range cases {
		if got := runStr(t, c.src); got != c.want {
			t.Errorf("%s = %q, want %q", c.src, got, c.want)
		}
	}
}

// Object rest calls ToObject, which must reject null/undefined.
func TestObjectRestRejectsNullish(t *testing.T) {
	cases := []struct{ src, want string }{
		{`var r=''; try{var {...x}=null; r='no'}catch(e){r='threw'} r`, "threw"},
		{`var r=''; try{var {...x}=undefined; r='no'}catch(e){r='threw'} r`, "threw"},
		{`var {...x}={a:1}; ''+x.a`, "1"},
	}
	for _, c := range cases {
		if got := runStr(t, c.src); got != c.want {
			t.Errorf("%s = %q, want %q", c.src, got, c.want)
		}
	}
}

// eval must restore the caller's try-handler stack. Before the fix the nested
// run consumed the caller's handler, so the catch silently stopped working and
// every statement after the throw vanished without an error.
func TestEvalPreservesCallerHandler(t *testing.T) {
	src := `var out=[];
function t(n,s){ try{ out.push(n+'='+eval(s)) }catch(e){ out.push(n+'=THREW') } }
t('a','1+1');
t('b','var r=0; try{var {...x}=null}catch(e){r=1} r');
t('c','2+2');
out.join(',')`
	if got := runStr(t, src); got != "a=2,b=1,c=4" {
		t.Errorf("eval lost caller state: %q", got)
	}
}

// Destructuring inside eval must not unbalance the caller's operand stack.
func TestEvalDestructuringKeepsStack(t *testing.T) {
	src := `var a=0,b=0;
eval("var t=[1,2]; var [p,q]=t; a=p; b=q;");
a+','+b`
	if got := runStr(t, src); got != "1,2" {
		t.Errorf("eval destructuring = %q, want 1,2", got)
	}
}
