// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('staticInherit', function () { class A { static s() { return 'A'; } } class B extends A { } return B.s(); });
console.log(out.join('\n'));
