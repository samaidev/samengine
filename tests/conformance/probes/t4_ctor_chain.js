class A { constructor() { this.a='A'; } }
class B extends A { constructor() { super(); this.b='B'; } }
class C extends B { constructor() { super(); this.c='C'; } }
var o = new C(); console.log(o.a+o.b+o.c);
