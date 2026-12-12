
class A { m() { return 'A'; } }
class B extends A { }
class C extends B { }
console.log(new C().m());
