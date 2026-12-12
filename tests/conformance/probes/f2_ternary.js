class A { }
class B extends A { }
var o = new B();
var G = Object.getPrototypeOf ? Object.getPrototypeOf : null;
console.log('g=' + (typeof G));