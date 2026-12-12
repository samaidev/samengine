// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('private', function () { class A { #x = 5; get() { return this.#x; } } return new A().get(); });
console.log(out.join('\n'));
