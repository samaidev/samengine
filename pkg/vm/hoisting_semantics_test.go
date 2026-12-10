package vm

import "testing"

// TestFunctionHoistingSemantics covers JavaScript hoisting rules: a function
// declared anywhere in a body may be called from the first statement.
func TestFunctionHoistingSemantics(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"call above decl in function expression",
			`(function(){ return f(); function f(){ return 4 } })()`, "4"},
		{"nested hoist",
			`(function(){ function o(){ return i(); function i(){ return 6 } } return o() })()`, "6"},
		{"two functions order",
			`(function(){ function g(){return h()} function h(){return 7} return g() })()`, "7"},
		{"call above decl at script top level",
			`var r = f(); function f(){ return 4 } r`, "4"},
		{"hoisted var is undefined before init",
			`(function(){ var r = x; var x = 4; return r })()`, "undefined"},
		{"var hoisted out of block",
			`(function(){ { var q = 5 } return q })()`, "5"},
		{"function declaration value",
			`(function(){ var r = f; return typeof r; function f(){} })()`, "function"},
		{"hoisting order independence",
			`(function(){ function b(){return 2} return b() + c(); function c(){return 3} })()`, "5"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := New()
			res, err := v.Run(c.src)
			if err != nil {
				t.Fatalf("%s: error: %v", c.name, err)
			}
			if got := res.String(); got != c.want {
				t.Fatalf("%s: got %q want %q", c.name, got, c.want)
			}
		})
	}
}
