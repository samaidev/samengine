package vm

import "testing"

// Private fields carry a brand check: reading #x from a receiver of the wrong
// class is a TypeError, not undefined. Private names are stored under a
// per-class mangled key, so a foreign object simply has no such property —
// OP_GET_PRIVATE turns that absence into the error.
func runPrivateSrc(t *testing.T, src, want string) {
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

const brandProbe = `
class A {
  #x = 1;
  static probe(o) {
    try { return String(o.#x) } catch (e) { return e.constructor.name }
  }
}
`

func TestPrivateFieldOwnInstance(t *testing.T) {
	runPrivateSrc(t, brandProbe+`A.probe(new A())`, "1")
}

func TestPrivateFieldForeignObject(t *testing.T) {
	runPrivateSrc(t, brandProbe+`A.probe({})`, "TypeError")
}

func TestPrivateFieldOtherClass(t *testing.T) {
	runPrivateSrc(t, brandProbe+`
class B { #x = 2; }
A.probe(new B())
`, "TypeError")
}

func TestPrivateFieldPrimitive(t *testing.T) {
	runPrivateSrc(t, brandProbe+`A.probe(5)`, "TypeError")
}

// A private method is the same brand check applied to a call site.
func TestPrivateMethodBrandCheck(t *testing.T) {
	runPrivateSrc(t, `
class D {
  #m() { return 'pm'; }
  static probe(o) { try { return String(o.#m()) } catch (e) { return e.constructor.name } }
  call() { return this.#m(); }
}
new D().call() + '/' + D.probe({})
`, "pm/TypeError")
}

// Accessors over a private field must keep working through the brand check.
func TestPrivateAccessorRoundTrip(t *testing.T) {
	runPrivateSrc(t, `
class C {
  #v = 7;
  get v() { return this.#v; }
  set v(n) { this.#v = n; }
}
var c = new C();
var first = c.v;
c.v = 42;
first + '/' + c.v
`, "7/42")
}
