// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('privateMethod', function () { class A { #m() { return 'p'; } call() { return this.#m(); } } return new A().call(); });
console.log(out.join('\n'));
