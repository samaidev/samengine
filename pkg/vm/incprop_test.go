package vm

import "testing"

// TestIncPropFusion pins the exact semantics of OP_INC_PROP against the
// unfused expansion of `o.p++` as a statement. Every case here is a place
// where a too-eager fast path would silently diverge from the interpreter.
//
// Values are compared through ToString() so the assertions stay independent
// of the internal Value representation. Expected values were taken from Node,
// not hand-computed: getting an expectation wrong is worse than having no test.
func TestIncPropFusion(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		// Plain object field counter: the fused fast path.
		{`var o = {n: 0}; for (var i = 0; i < 10; i++) { o.n++; } String(o.n)`, "10"},
		// Field starts as a non-number: ToNumber coercion applies ("5" -> 6).
		{`var o = {n: "5"}; o.n++; String(o.n)`, "6"},
		// Undefined field: undefined+1 is NaN, and the property becomes NaN.
		{`var o = {}; o.n++; String(o.n)`, "NaN"},
		// Prototype setter must still run, and the read must not see a value:
		// the prototype has a setter but no getter, so `o.n` reads undefined,
		// undefined+1 is NaN, and the setter stores NaN. Node agrees.
		{`var store = 0;
		  var proto = { set n(v) { store = v } };
		  var o = Object.create(proto);
		  o.n = 41;
		  o.n++;
		  String(store)`, "NaN"},
		// Array element: IsArray disables the slot fast path.
		{`var a = [1, 2, 3]; a[0]++; String(a[0])`, "2"},
		// Increment on null must throw TypeError, not panic.
		{`try { null.n++; "no-throw" } catch (e) { String(e instanceof TypeError) }`, "true"},
		// Two distinct fields in the same loop keep independent values.
		{`var o = {a: 0, b: 100}; for (var i = 0; i < 5; i++) { o.a++; o.b++; } String(o.a * 1000 + o.b)`, "5105"},
		// Deleted-then-recreated property falls back to the slow path.
		{`var o = {n: 7}; o.n++; delete o.n; o.n = 1; o.n++; String(o.n)`, "2"},
		// Loop that exits on the counter's value.
		{`var o = {n: 1}; while (o.n < 4) { o.n++; } String(o.n)`, "4"},
	}

	for _, c := range cases {
		v := New()
		got, err := v.Run(c.src)
		if err != nil {
			t.Errorf("src=%q error: %v", c.src, err)
			continue
		}
		g := got.ToString()
		if g != c.want {
			t.Errorf("src=%q\n  got  %q\n  want %q", c.src, g, c.want)
		}
	}
}

// BenchmarkIncPropCounter isolates the `o.n++` hot path so the fusion's
// effect is measurable on its own.
func BenchmarkIncPropCounter(b *testing.B) {
	src := `var o = {n: 0}; for (var i = 0; i < 10000; i++) { o.n++ } o.n`
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v := New()
		v.Run(src)
	}
}
