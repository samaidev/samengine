// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('setter', function () { class A { set v(x) { this._v = x * 2; } } var o = new A(); o.v = 5; return o._v; });
console.log(out.join('\n'));
