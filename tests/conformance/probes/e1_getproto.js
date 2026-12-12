class A { m(){return 'A';} }
class B extends A { }
class C extends B { }
var c = new C();
console.log('before');
console.log(typeof Object.getPrototypeOf);
console.log(Object.getPrototypeOf(c) === C.prototype);