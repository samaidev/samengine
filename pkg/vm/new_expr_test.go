package vm

import "testing"

// OP_NEW invoked constructors through CallValue, which runs them on their own
// execute() loop. Whether that loop left the result on the operand stack
// depended on how it terminated, and the opcode then pushed unconditionally.
//
// With a derived class the surplus value shifted the following method call
// onto the wrong operand: `console.log(new Q().m())` printed nothing at all and
// every statement after it was skipped. Plain classes were unaffected because
// their constructor path never pushed twice, which is why the whole-suite
// probe (which wraps each case in a helper function) never caught it.
func runNewSrc(t *testing.T, src, want string) {
	t.Helper()
	v := New()
	res, err := v.Run(src)
	if err != nil {
		t.Fatalf("run error: %v\nsrc:\n%s", err, src)
	}
	if got := res.String(); got != want {
		t.Fatalf("got %q, want %q\nsrc:\n%s", got, want, src)
	}
}

// The exact shape that used to produce no output at all.
func TestNewDerivedInlineMethodCall(t *testing.T) {
	runNewSrc(t, `
class P { m() { return 'P'; } }
class Q extends P {}
new Q().m()
`, "P")
}

// A derived constructor that takes arguments: implicit super forwarding.
func TestNewDerivedInlineWithArgs(t *testing.T) {
	runNewSrc(t, `
class P { constructor(a) { this.a = a; } }
class Q extends P {}
new Q(7).a
`, "7")
}

// The receiver must still win when the constructor returns a primitive.
func TestNewReturnsReceiverWhenCtorReturnsPrimitive(t *testing.T) {
	runNewSrc(t, `
class A { constructor() { this.k = 1; return 42; } }
new A().k
`, "1")
}

// ...and the returned object must win when it returns an object.
func TestNewReturnsExplicitObject(t *testing.T) {
	runNewSrc(t, `
class A { constructor() { return { custom: 9 }; } }
new A().custom
`, "9")
}

// Three levels, to make sure the surplus did not merely move one level up.
func TestNewThreeLevelChainInline(t *testing.T) {
	runNewSrc(t, `
class A { m() { return 'A'; } }
class B extends A { m() { return 'B' + super.m(); } }
class C extends B { m() { return 'C' + super.m(); } }
new C().m()
`, "CBA")
}

// A new expression as a call argument must not disturb the surrounding stack:
// the statements after it have to run.
func TestNewInlineDoesNotSkipFollowingStatements(t *testing.T) {
	runNewSrc(t, `
var log = [];
class P { m() { return 'P'; } }
class Q extends P {}
log.push('before');
log.push(String(new Q().m()));
log.push('after');
log.join(',')
`, "before,P,after")
}

// Nested new expressions in one argument list.
func TestNewNestedInArguments(t *testing.T) {
	runNewSrc(t, `
class P { constructor(v) { this.v = v; } }
class Q extends P {}
[new Q(1).v, new Q(2).v].join('')
`, "12")
}
