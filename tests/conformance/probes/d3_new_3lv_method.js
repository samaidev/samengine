class A { m(){return 'A';} }
class B extends A { }
class C extends B { }
var o=new C();
console.log(o.m());