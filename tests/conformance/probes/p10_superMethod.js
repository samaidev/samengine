// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('superMethod', function () { class A { m() { return 'A'; } } class B extends A { m() { return super.m() + 'B'; } } return new B().m(); });
console.log(out.join('\n'));
