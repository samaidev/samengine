package vm

import "testing"

// The temporal dead zone: let / const / class are hoisted to the top of their
// block but stay uninitialised until the declaration is evaluated. Reading one
// in that window must throw ReferenceError, not yield undefined — undefined is
// a legal value for an initialised binding, so the two states are distinct.
func runTDZSrc(t *testing.T, src, want string) {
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

const tdzProbe = `(function(){ try { %s } catch (e) { return e.constructor.name } return %s })()`

func TestTDZClassDeclaration(t *testing.T) {
	runTDZSrc(t, `
try { typeof A } catch (e) { e.constructor.name }
class A {}
`, "ReferenceError")
}

func TestTDZClassIsLiveAfterDeclaration(t *testing.T) {
	runTDZSrc(t, `
class A {}
typeof A
`, "function")
}

func TestTDZLet(t *testing.T) {
	runTDZSrc(t, `
try { L } catch (e) { e.constructor.name }
let L = 1
`, "ReferenceError")
}

func TestTDZConst(t *testing.T) {
	runTDZSrc(t, `
try { K } catch (e) { e.constructor.name }
const K = 5
`, "ReferenceError")
}

// A binding in the dead zone must shadow an outer binding of the same name
// rather than reading it. This is the case that exposed a var/let mix-up:
// walkVarDeclarations used to hoist let names into the function scope, so the
// inner slot never existed and the outer value was returned.
func TestTDZShadowsOuterBinding(t *testing.T) {
	runTDZSrc(t, `
var B = 'outer';
function f() {
  try { return typeof B } catch (e) { return e.constructor.name }
  class B {}
}
f()
`, "ReferenceError")
}

// Inside a function body the dead zone applies too, and it must not extend
// past the declaration.
func TestTDZInsideFunctionBody(t *testing.T) {
	runTDZSrc(t, `
function g() {
  var before = (function(){ try { return typeof L } catch (e) { return e.constructor.name } })();
  let L = 'x';
  return before + '/' + L;
}
g()
`, "ReferenceError/x")
}

// A block-scoped let keeps its dead zone per block and does not leak.
func TestTDZBlockScopedIsolation(t *testing.T) {
	runTDZSrc(t, `
var out = [];
{ try { out.push(typeof Q) } catch (e) { out.push(e.constructor.name) } let Q = 1; out.push(Q); }
out.push(typeof Q);
out.join(',')
`, "ReferenceError,1,undefined")
}

// Reading a const after initialisation works normally.
func TestTDZConstValueAfterInit(t *testing.T) {
	runTDZSrc(t, `const K = 42; K`, "42")
}

// The sentinel must never be observable as a value: an initialised binding may
// legitimately hold undefined and must not be mistaken for the dead zone.
func TestUndefinedIsNotTDZ(t *testing.T) {
	runTDZSrc(t, `
let u = undefined;
try { String(u) } catch (e) { 'THREW' }
`, "undefined")
}

// A declaration without an initialiser still completes the binding: `let a;`
// leaves a === undefined. It must NOT remain in the dead zone — the slot is
// seeded with the sentinel, so the declaration has to overwrite it.
func TestLetWithoutInitialiserIsUndefined(t *testing.T) {
	runTDZSrc(t, `(function(){ let a; return String(a) })()`, "undefined")
}

// The optional-chaining path that crashed when a let binding without an
// initialiser was still holding the TDZ sentinel.
func TestOptionalChainOverUninitialisedLet(t *testing.T) {
	runTDZSrc(t, `(function(){ let a; return a?.b ?? "none" })()`, "none")
}
