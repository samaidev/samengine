package vm

import "testing"

// Compound assignment on a property is addition in JS: strings concatenate and
// objects go through ToPrimitive. The fused OP_{ADD,SUB,MUL}_PROP_IMM opcodes
// replaced the unfused 6-instruction sequence and initially regressed both the
// string case and accessor properties (a setter-backed property was read
// through o.Get, which only walks data properties, yielding NaN).
func TestCompoundAssignPropImmediate(t *testing.T) {
	cases := []struct{ src, want string }{
		// plain numeric data properties
		{`(function(){var o={n:1};o.n+=15;return o.n})()`, "16"},
		{`(function(){var o={n:1};o.n-=15;return o.n})()`, "-14"},
		{`(function(){var o={n:3};o.n*=4;return o.n})()`, "12"},
		// `+` must concatenate, not add
		{`(function(){var o={n:'5'};o.n+=1;return o.n})()`, "51"},
		{`(function(){var o={n:'a'};o.n+=1;return o.n})()`, "a1"},
		// ToPrimitive: an array stringifies, an empty array is "", an object
		// falls back to "[object Object]"
		{`(function(){var o={n:[1,2]};o.n+=1;return o.n})()`, "1,21"},
		{`(function(){var o={n:[]};o.n+=1;return o.n})()`, "1"},
		{`(function(){var o={n:{}};o.n+=1;return o.n})()`, "[object Object]1"},
		// other primitive receivers
		{`(function(){var o={n:true};o.n+=1;return o.n})()`, "2"},
		{`(function(){var o={n:null};o.n+=1;return o.n})()`, "1"},
		{`(function(){var o={n:undefined};o.n+=1;return o.n})()`, "NaN"},
		// repeated application inside one function
		{`(function(){var o={n:1};o.n+=1;o.n+=2;return o.n})()`, "4"},
		{`(function(){var o={n:1};while(o.n<10){o.n+=3;}return o.n})()`, "10"},
		{`(function(){var o={n:0};for(var i=0;i<5;i++){o.n+=i;}return o.n})()`, "10"},
		// receiver is a parameter, not a local
		{`(function(){function f(o){o.n+=5;return o.n}return f({n:0})})()`, "5"},
		// computed member is not fused but must still agree
		{`(function(){var o={n:1};o['n']+=9;return o.n})()`, "10"},
		// closure-held receiver
		{`(function(){var q={n:1};function h(){q.n+=4;return q.n}return h()})()`, "5"},
		// --- accessor properties: the getter supplies the old value and the
		// setter must receive the new one. Regression: both used to be NaN.
		{`(function(){var s=0;var o={set n(v){s=v},get n(){return s}};o.n+=15;return s})()`, "15"},
		{`(function(){var s=0;var o={set n(v){s=v},get n(){return s}};o.n++;return s})()`, "1"},
		{`(function(){var s=3;var o={set n(v){s=v},get n(){return s}};o.n+=1;return s})()`, "4"},
		// getter/setter reached through the prototype chain
		{`(function(){var s=0;var p={set n(v){s=v},get n(){return s}};var o=Object.create(p);o.n+=7;return s})()`, "7"},
		// top-level receiver still works
		{`var st=0;var go_={set n(v){st=v},get n(){return st}};go_.n+=15;st;`, "15"},
	}
	for _, c := range cases {
		m := New()
		res, err := m.Run(c.src)
		if err != nil {
			t.Errorf("%s\n  unexpected error: %v", c.src, err)
			continue
		}
		if got := res.ToString(); got != c.want {
			t.Errorf("%s\n  got %q, want %q", c.src, got, c.want)
		}
	}
}