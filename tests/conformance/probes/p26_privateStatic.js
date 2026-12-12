// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('privateStatic', function () { class A { static #s = 3; static getS() { return A.#s; } } return A.getS(); });
console.log(out.join('\n'));
