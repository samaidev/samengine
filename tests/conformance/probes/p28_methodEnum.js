// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('methodEnum', function () { class A { m() { } } return Object.keys(new A()).length; });
console.log(out.join('\n'));
