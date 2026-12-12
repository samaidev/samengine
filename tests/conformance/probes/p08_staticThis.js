// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('staticThis', function () { class A { static who() { return this.name; } } class B extends A { } return B.who(); });
console.log(out.join('\n'));
