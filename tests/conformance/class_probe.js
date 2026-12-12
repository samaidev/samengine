// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

// --- basic class / constructor / new -------------------------------
t('ctor', function () { class A { constructor(x) { this.x = x; } } return new A(5).x; });
t('methods', function () { class A { m() { return 7; } } return new A().m(); });
t('noNew', function () { class A { } return typeof A; });
t('noNewThrow', function () { class A { } try { A(); return 'no throw'; } catch (e) { return e.message; } });
t('instanceof', function () { class A { } return (new A()) instanceof A; });

// --- static --------------------------------------------------------
t('staticMethod', function () { class A { static s() { return 'S'; } } return A.s(); });
t('staticField', function () { class A { static n = 42; } return A.n; });
t('staticInherit', function () { class A { static s() { return 'A'; } } class B extends A { } return B.s(); });
t('staticThis', function () { class A { static who() { return this.name; } } class B extends A { } return B.who(); });

// --- inheritance / super -------------------------------------------
t('extendsCtor', function () { class A { constructor() { this.a = 1; } } class B extends A { constructor() { super(); this.b = 2; } } var o = new B(); return o.a + ',' + o.b; });
t('superMethod', function () { class A { m() { return 'A'; } } class B extends A { m() { return super.m() + 'B'; } } return new B().m(); });
t('superChain', function () { class A { m() { return 'A'; } } class B extends A { m() { return 'B' + super.m(); } } class C extends B { m() { return 'C' + super.m(); } } return new C().m(); });
t('implicitSuper', function () { class A { constructor(x) { this.x = x; } } class B extends A { } return new B(9).x; });
t('instanceofChain', function () { class A { } class B extends A { } return (new B()) instanceof A; });

// --- getters / setters ---------------------------------------------
t('getter', function () { class A { get v() { return 11; } } return new A().v; });
t('setter', function () { class A { set v(x) { this._v = x * 2; } } var o = new A(); o.v = 5; return o._v; });
t('getset', function () { class A { constructor() { this._n = 0; } get n() { return this._n; } set n(x) { this._n = x + 1; } } var o = new A(); o.n = 5; return o.n; });

// --- fields --------------------------------------------------------
t('fieldInit', function () { class A { x = 10; } return new A().x; });
t('fieldEach', function () { class A { x = []; } var a = new A(), b = new A(); a.x.push(1); return b.x.length; });
t('fieldThis', function () { class A { y = 3; z = this.y * 2; } return new A().z; });

// --- class expression ----------------------------------------------
t('classExpr', function () { var C = class { m() { return 1; } }; return new C().m(); });
t('namedClassExpr', function () { var C = class Inner { who() { return typeof Inner; } }; return new C().who(); });

// --- toString / name -----------------------------------------------
t('name', function () { class Foo { } return Foo.name; });
t('toStringType', function () { class Foo { } return typeof Foo.toString(); });

// --- private fields -------------------------------------------------
t('private', function () { class A { #x = 5; get() { return this.#x; } } return new A().get(); });
t('privateMethod', function () { class A { #m() { return 'p'; } call() { return this.#m(); } } return new A().call(); });
t('privateStatic', function () { class A { static #s = 3; static getS() { return A.#s; } } return A.getS(); });
t('privateAccess', function () { class A { #x = 1; static probe(o) { try { return o.#x; } catch (e) { return e.constructor.name; } } } return A.probe(new A()) + '/' + A.probe({}); });

// --- method not enumerable / non-ctor ------------------------------
t('methodEnum', function () { class A { m() { } } return Object.keys(new A()).length; });
t('protoKeys', function () { class A { m() { } n() { } } return Object.getOwnPropertyNames(A.prototype).filter(function (k) { return k !== 'constructor'; }).sort().join(','); });

// --- augmenting prototype ------------------------------------------
t('protoAssign', function () { class A { } A.prototype.extra = function () { return 'E'; }; return new A().extra(); });

// --- toStringTag / Symbol ------------------------------------------
t('protoCtor', function () { class A { } return new A().constructor === A; });

// --- super in static ------------------------------------------------
t('superStatic', function () { class A { static s() { return 'A'; } } class B extends A { static s() { return super.s() + 'B'; } } return B.s(); });

// --- accessor inheritance ------------------------------------------
t('getterInherit', function () { class A { get v() { return 'A'; } } class B extends A { } return new B().v; });

// --- constructor return object -------------------------------------
t('ctorReturnObj', function () { class A { constructor() { return { custom: 1 }; } } return new A().custom; });

// --- TDZ / hoisting -------------------------------------------------
t('classTDZ', function () { try { return typeof A; } catch (e) { return e.constructor.name; } class A { } });

console.log(out.join('\n'));
