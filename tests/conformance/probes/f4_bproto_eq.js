class A { m(){return 'A';} }
class B extends A { }
console.log(B.prototype === A.prototype);