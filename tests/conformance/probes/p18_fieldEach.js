// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('fieldEach', function () { class A { x = []; } var a = new A(), b = new A(); a.x.push(1); return b.x.length; });
console.log(out.join('\n'));
