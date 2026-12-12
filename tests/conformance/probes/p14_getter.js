// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('getter', function () { class A { get v() { return 11; } } return new A().v; });
console.log(out.join('\n'));
