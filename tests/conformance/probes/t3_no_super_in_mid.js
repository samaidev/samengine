class A { m() { return 'A'; } }
class B extends A { n() { return 'B'; } }
class C extends B { m() { return 'C' + super.m(); } }
console.log(new C().m());
