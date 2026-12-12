// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('staticMethod', function () { class A { static s() { return 'S'; } } return A.s(); });
console.log(out.join('\n'));
