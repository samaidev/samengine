// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('instanceofChain', function () { class A { } class B extends A { } return (new B()) instanceof A; });
console.log(out.join('\n'));
