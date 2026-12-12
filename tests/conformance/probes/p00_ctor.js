// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('ctor', function () { class A { constructor(x) { this.x = x; } } return new A(5).x; });
console.log(out.join('\n'));
