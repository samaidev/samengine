
class A { m() { return 'A'; } }
class B extends A { m() { return 'B' + super.m(); } }
class C extends B { m() { return 'C' + super.m(); } }
console.log(new C().m());
