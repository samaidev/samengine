class A { m() { return 'A'; } }
class B extends A { m() { return 'B' + super.m(); } }
console.log(new B().m());
