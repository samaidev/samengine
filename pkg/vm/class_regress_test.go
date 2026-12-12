package vm

import "testing"

// These tests pin down class/prototype semantics that used to diverge from V8.
// Each case is a minimal reproduction of a bug found while diffing the
// engine's output against node v20; the fixes are described on the test.

// Regression: Scope.declare de-duplicates by name, so two sibling classes that
// both used the implicit `__super__` binding shared a single slot. The first
// class's method closure then captured the second class's parent and
// `super.m()` re-entered itself forever (observed as exit 124). The super
// binding is now named per class (`__super__<id>`).
func TestSuperChainNoInfiniteRecursion(t *testing.T) {
	got := runStr(t, `
class A { m() { return 'A'; } }
class B extends A { m() { return 'B' + super.m(); } }
class C extends B { m() { return 'C' + super.m(); } }
new C().m()
`)
	if got != "CBA" {
		t.Fatalf("super chain = %q, want %q", got, "CBA")
	}
}

// Regression: the implicit derived constructor emitted the spread form of
// OP_CALL_METHOD, which reads an args array off the stack, but nothing ever
// pushed one -- the parent received undefined and `this.x` stayed undefined.
// OP_SUPER_FORWARD now forwards the frame's incoming argument vector.
func TestImplicitDerivedConstructorForwardsArgs(t *testing.T) {
	got := runStr(t, `
class A { constructor(x) { this.x = x; } }
class B extends A {}
new B(9).x
`)
	if got != "9" {
		t.Fatalf("implicit super args = %q, want 9", got)
	}
}

// A derived constructor that forwards several arguments must pass all of them,
// in order, to the parent.
func TestImplicitDerivedConstructorForwardsAllArgs(t *testing.T) {
	got := runStr(t, `
class A { constructor(a, b, c) { this.sum = a + b + c; } }
class B extends A {}
new B(1, 2, 3).sum
`)
	if got != "6" {
		t.Fatalf("implicit super multi-arg = %q, want 6", got)
	}
}

// Regression: prototype.constructor was not wired back to the class, so
// `new C().constructor === C` was false.
func TestPrototypeConstructorPointsBack(t *testing.T) {
	if got := runStr(t, `class C {}; C.prototype.constructor === C;`); got != "true" {
		t.Fatalf("prototype.constructor === C: got %q, want true", got)
	}
}

func TestPrototypeOwnNamesContainsConstructor(t *testing.T) {
	got := runStr(t, `class C {}; Object.getOwnPropertyNames(C.prototype).indexOf('constructor') >= 0;`)
	if got != "true" {
		t.Fatalf("getOwnPropertyNames(C.prototype) misses constructor: %q", got)
	}
}

// Regression: `super.m()` unconditionally hopped through `.prototype`, so the
// static case looked for the method on the prototype object where it does not
// live (static inheritance is B.__proto__ = A). It returned "undefinedB"
// instead of "AB".
func TestSuperCallInStaticMethod(t *testing.T) {
	got := runStr(t, `
class S1 { static s() { return 'A'; } }
class S2 extends S1 { static s() { return super.s() + 'B'; } }
S2.s()
`)
	if got != "AB" {
		t.Fatalf("static super = %q, want AB", got)
	}
}

// Regression: the class-name slot was declared AFTER the method bodies were
// compiled, so a method referring to its own class
// (`class Inner { who(){ return typeof Inner } }`) resolved the name to nothing
// and silently compiled to undefined. The binding is now hoisted.
func TestClassNameVisibleInsideMethods(t *testing.T) {
	got := runStr(t, `
class Inner { who() { return typeof Inner; } }
new Inner().who()
`)
	if got != "function" {
		t.Fatalf("class name inside method = %q, want function", got)
	}
}

// A named class EXPRESSION binds its name inside the class body only; the name
// must not leak to the enclosing scope. Compiling it as a declaration inverted
// both halves.
func TestClassNameDoesNotLeak(t *testing.T) {
	got := runStr(t, `
var C = class Inner { who() { return typeof Inner; } };
new C().who() + '/' + typeof Inner
`)
	if got != "function/undefined" {
		t.Fatalf("class expression name scoping = %q, want function/undefined", got)
	}
}

// Regression: reading a private member on an object whose class did not
// declare it returned undefined instead of throwing. Private names are
// compiler-mangled to "\x00#<classID>:name" and a failed lookup is now a
// TypeError.
func TestPrivateAccessOnForeignObjectThrows(t *testing.T) {
	got := runStr(t, `
class A {
  #x = 1;
  static probe(o) { try { return o.#x; } catch (e) { return e.constructor.name; } }
}
A.probe(new A()) + '/' + A.probe({})
`)
	if got != "1/TypeError" {
		t.Fatalf("private access = %q, want 1/TypeError", got)
	}
}

// Regression: Function.name lives in the Function struct, not the Properties
// map, so reading `.name` off a NATIVE function returned undefined while script
// functions worked. That broke the canonical `e.constructor.name` idiom used to
// classify thrown errors.
func TestNativeFunctionName(t *testing.T) {
	if got := runStr(t, `TypeError.name`); got != "TypeError" {
		t.Fatalf("TypeError.name = %q, want TypeError", got)
	}
	if got := runStr(t, `(new TypeError('m')).constructor.name`); got != "TypeError" {
		t.Fatalf("e.constructor.name = %q, want TypeError", got)
	}
}

// The same hole applied to every builtin, not just errors.
func TestBuiltinFunctionNames(t *testing.T) {
	cases := map[string]string{
		`Object.name`:       "Object",
		`Array.name`:        "Array",
		`Function.name`:     "Function",
		`String.name`:       "String",
		`Math.floor.name`:   "floor",
		`JSON.stringify.name`: "stringify",
	}
	for src, want := range cases {
		if got := runStr(t, src); got != want {
			t.Errorf("%s = %q, want %q", src, got, want)
		}
	}
}
