package vm

import "testing"

// TestCompoundAssignMember covers `x op= y` where x is a member expression.
// Bug history: the compiler computed the value and then fell through to a
// store block that only handled identifiers, so every member compound
// assignment was a silent no-op (`o.n += 2` left o.n unchanged).
func TestCompoundAssignMember(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"prop_add", `var o={n:1}; o.n += 2; String(o.n)`, "3"},
		{"prop_sub", `var o={n:10}; o.n -= 4; String(o.n)`, "6"},
		{"prop_mul", `var o={n:3}; o.n *= 4; String(o.n)`, "12"},
		{"prop_div", `var o={n:20}; o.n /= 5; String(o.n)`, "4"},
		{"prop_mod", `var o={n:17}; o.n %= 5; String(o.n)`, "2"},
		{"prop_exp", `var o={n:2}; o.n **= 10; String(o.n)`, "1024"},
		{"prop_bitand", `var o={n:12}; o.n &= 10; String(o.n)`, "8"},
		{"prop_bitor", `var o={n:12}; o.n |= 3; String(o.n)`, "15"},
		{"prop_bitxor", `var o={n:12}; o.n ^= 10; String(o.n)`, "6"},
		{"prop_shl", `var o={n:3}; o.n <<= 2; String(o.n)`, "12"},
		{"prop_shr", `var o={n:12}; o.n >>= 2; String(o.n)`, "3"},
		{"prop_ushr", `var o={n:-1}; o.n >>>= 28; String(o.n)`, "15"},

		{"elem_add", `var a=[1,2,3]; a[0] += 10; String(a[0])`, "11"},
		{"elem_sub", `var a=[10]; a[0] -= 3; String(a[0])`, "7"},
		{"elem_var_index", `var a=[1]; var i=0; a[i] += 5; String(a[i])`, "6"},
		{"elem_string_key", `var o={k:0}; o["k"] += 4; String(o["k"])`, "4"},
		{"elem_multi", `var a=[1,2,3]; a[0]+=1; a[1]+=2; a[2]+=3; String(a[0])+","+String(a[1])+","+String(a[2])`, "2,4,6"},

		// the expression value is the newly assigned value
		{"expr_value", `var o={n:1}; var r = (o.n += 2); String(r)+","+String(o.n)`, "3,3"},
		{"chain", `var o={n:1}; o.n += 1; o.n += 1; String(o.n)`, "3"},

		// receiver evaluated exactly once
		{"receiver_once", `
			var calls = 0;
			var target = {n: 5};
			function get(){ calls++; return target }
			get().n += 1;
			String(calls) + "," + String(target.n)`, "1,6"},

		// index evaluated exactly once
		{"index_once", `
			var idxCalls = 0;
			var arr = [10];
			function idx(){ idxCalls++; return 0 }
			arr[idx()] += 5;
			String(idxCalls) + "," + String(arr[0])`, "1,15"},

		// string concatenation via +=
		{"string_concat", `var o={s:"a"}; o.s += "b"; String(o.s)`, "ab"},

		// undefined property: undefined + 1 is NaN (same as o.n = o.n + 1)
		{"undef_prop_add", `var o={}; o.n += 1; String(o.n)`, "NaN"},

		// setter must fire
		{"setter_fires", `
			var store = 0;
			var o = { set n(v){ store = v }, get n(){ return store } };
			o.n = 10;
			o.n += 5;
			String(store) + "," + String(o.n)`, "15,15"},

		// compound assign inside a loop (the common accumulator shape)
		{"loop_accum", `
			var o = {sum: 0};
			for (var i = 1; i <= 5; i++) { o.sum += i }
			String(o.sum)`, "15"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := New()
			got, err := v.Run(c.src)
			if err != nil {
				t.Fatalf("src=%q error: %v", c.src, err)
			}
			g := got.ToString()
			if g != c.want {
				t.Errorf("src=%q\n  got  %q\n  want %q", c.src, g, c.want)
			}
		})
	}
}
