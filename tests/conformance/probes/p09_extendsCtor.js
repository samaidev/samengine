// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('extendsCtor', function () { class A { constructor() { this.a = 1; } } class B extends A { constructor() { super(); this.b = 2; } } var o = new B(); return o.a + ',' + o.b; });
console.log(out.join('\n'));
