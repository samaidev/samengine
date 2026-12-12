// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('implicitSuper', function () { class A { constructor(x) { this.x = x; } } class B extends A { } return new B(9).x; });
console.log(out.join('\n'));
