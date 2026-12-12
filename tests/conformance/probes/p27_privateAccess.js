// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('privateAccess', function () { class A { #x = 1; static probe(o) { try { return o.#x; } catch (e) { return e.constructor.name; } } } return A.probe(new A()) + '/' + A.probe({}); });
console.log(out.join('\n'));
