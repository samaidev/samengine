package vm

import "testing"

// Object literals now use OP_INIT_PROP (a slot fast path that skips the
// accessor/proxy machinery). These tests pin down the semantics that the fast
// path must not change.
func TestObjectLiteralInitPropSemantics(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"plain keys", `var o={a:1,b:2}; o.a+o.b`, "3"},
		{"string key", `var o={"x y":5}; o["x y"]`, "5"},
		{"key order preserved", `var o={b:1,a:2,c:3}; Object.keys(o).join(",")`, "b,a,c"},
		{"nested literal", `var o={a:{b:{c:7}}}; o.a.b.c`, "7"},
		{"overwrite own key", `var o={a:1,a:2}; o.a`, "2"},
		{"literal then mutate", `var o={a:1}; o.a=9; o.a`, "9"},
		{"literal then add key", `var o={a:1}; o.b=2; o.a+o.b`, "3"},
		{"getter still works", `var o={get x(){return 42}}; o.x`, "42"},
		{"setter still works", `var o={set x(v){this._v=v}}; o.x=8; o._v`, "8"},
		{"spread into literal", `var s={a:1}; var o={...s,b:2}; o.a+o.b`, "3"},
		{"computed key", `var k="z"; var o={[k]:3}; o.z`, "3"},
		{"literal in loop shapes", `var t=0; for(var i=0;i<3;i++){ var o={a:i,b:i*2}; t=t+o.b } t`, "6"},
		{"hasOwn on literal", `var o={a:1}; o.hasOwnProperty("a")`, "true"},
		{"delete then read", `var o={a:1,b:2}; delete o.a; String(o.a)`, "undefined"},
	}
	for _, tc := range cases {
		got, err := runSrc(tc.src)
		if err != nil {
			t.Fatalf("%s: error %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}
