
class A { m() { return 'A'; } }
class B extends A { }
// Does the prototype chain actually connect?  Walk it manually with a hop cap.
var o = new B();
var seen = [];
var cur = Object.getPrototypeOf ? Object.getPrototypeOf(o) : null;
console.log('hasGPO=' + (typeof Object.getPrototypeOf));
console.log('o.__proto__ ok=' + (o.__proto__ !== undefined));
class C extends B { }
var c = new C();
console.log('ctor names=' + [A.name, B.name, C.name].join(','));
console.log('Bproto===Aproto? ' + (B.prototype === A.prototype));
