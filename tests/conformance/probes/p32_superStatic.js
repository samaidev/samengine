// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('superStatic', function () { class A { static s() { return 'A'; } } class B extends A { static s() { return super.s() + 'B'; } } return B.s(); });
console.log(out.join('\n'));
