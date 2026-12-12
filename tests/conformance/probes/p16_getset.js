// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('getset', function () { class A { constructor() { this._n = 0; } get n() { return this._n; } set n(x) { this._n = x + 1; } } var o = new A(); o.n = 5; return o.n; });
console.log(out.join('\n'));
