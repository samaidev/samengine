package vm

import "testing"

// Regression tests for silently-wrong results (no error thrown, wrong value).
// Every case below returned a wrong value before the corresponding fix.

func runNum(t *testing.T, src string) float64 {
	t.Helper()
	v := New()
	res, err := v.Run(src)
	if err != nil {
		t.Fatalf("Run(%q) error: %v", src, err)
	}
	if !res.IsNumber() {
		t.Fatalf("Run(%q) = %s (type %s), want number", src, res.ToString(), res.Type())
	}
	return res.Number()
}

func runBool(t *testing.T, src string) bool {
	t.Helper()
	v := New()
	res, err := v.Run(src)
	if err != nil {
		t.Fatalf("Run(%q) error: %v", src, err)
	}
	if !res.IsBoolean() {
		t.Fatalf("Run(%q) = %s (type %s), want boolean", src, res.ToString(), res.Type())
	}
	return res.Bool()
}

func runString(t *testing.T, src string) string {
	t.Helper()
	v := New()
	res, err := v.Run(src)
	if err != nil {
		t.Fatalf("Run(%q) error: %v", src, err)
	}
	if !res.IsString() {
		t.Fatalf("Run(%q) = %s (type %s), want string", src, res.ToString(), res.Type())
	}
	return res.ToString()
}

// Bug: nested functions resolved enclosing `var`s as globals, because the
// function-expression path never hoisted var declarations.
func TestClosureSeesEnclosingVar(t *testing.T) {
	cases := []struct {
		src  string
		want float64
	}{
		{`(function(){ var calls=0; function g(){ calls++; return calls } g(); g(); return calls })()`, 2},
		{`(function(){ var n=7; function g(){ return n } return g() })()`, 7},
		{`(function(){ var t={n:5}; function g(){ return t } g().n+=1; return t.n })()`, 6},
		{`(function(){ var a=[1,2]; function g(){ return a } g()[0]+=10; return a[0] })()`, 11},
		{`(function(){ var c=0; function f(){ var d=0; function g(){ c++; d++ } g(); return d } f(); return c })()`, 1},
	}
	for _, c := range cases {
		if got := runNum(t, c.src); got != c.want {
			t.Errorf("src=%s\n got=%v want=%v", c.src, got, c.want)
		}
	}
}

// Bug: member compound assignment (o.p += y / a[i] += y) was a silent no-op.
func TestMemberCompoundAssign(t *testing.T) {
	cases := []struct {
		src  string
		want float64
	}{
		{`var o={n:1}; o.n+=2; o.n`, 3},
		{`var o={n:10}; o.n-=3; o.n`, 7},
		{`var o={n:3}; o.n*=4; o.n`, 12},
		{`var o={n:20}; o.n/=5; o.n`, 4},
		{`var a=[1,2]; a[0]+=10; a[0]`, 11},
		{`var o={a:{b:1}}; o.a.b+=5; o.a.b`, 6},
		{`var a=[[0]]; a[0][0]+=9; a[0][0]`, 9},
		{`var o={v:0}; (function(){ return {v:1} })().v+=1; o.v`, 0},
		{`var a=[0,0]; var f=function(){ return 1 }; a[f()]+=5; a[1]`, 5},
	}
	for _, c := range cases {
		if got := runNum(t, c.src); got != c.want {
			t.Errorf("src=%s\n got=%v want=%v", c.src, got, c.want)
		}
	}

	// receiver / index must be evaluated exactly once
	if got := runNum(t, `var i=0; var a=[0,0]; var f=function(){ i++; return 1 }; a[f()]+=5; i`); got != 1 {
		t.Errorf("element index evaluated %v times, want 1", got)
	}
	if got := runNum(t, `var n=0; var o={v:0}; var f=function(){ n++; return o }; f().v+=1; n`); got != 1 {
		t.Errorf("property receiver evaluated %v times, want 1", got)
	}
}

// Bug: RegExp instances only exposed source/flags; per-flag accessors and
// lastIndex were undefined.
func TestRegExpFlagProperties(t *testing.T) {
	bools := []struct {
		src  string
		want bool
	}{
		{`/x/g.global`, true},
		{`/x/.global`, false},
		{`/x/i.ignoreCase`, true},
		{`/x/i.global`, false},
		{`/x/m.multiline`, true},
		{`/x/s.dotAll`, true},
		{`/x/u.unicode`, true},
		{`/x/y.sticky`, true},
		{`/x/d.hasIndices`, true},
	}
	for _, c := range bools {
		if got := runBool(t, c.src); got != c.want {
			t.Errorf("src=%s\n got=%v want=%v", c.src, got, c.want)
		}
	}

	if got := runNum(t, `/x/g.lastIndex`); got != 0 {
		t.Errorf("lastIndex = %v, want 0", got)
	}
	if got := runString(t, `/x/g.flags`); got != "g" {
		t.Errorf("flags = %q, want \"g\"", got)
	}
	if got := runString(t, `/x/g.source`); got != "x" {
		t.Errorf("source = %q, want \"x\"", got)
	}
}