// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('ctorReturnObj', function () { class A { constructor() { return { custom: 1 }; } } return new A().custom; });
console.log(out.join('\n'));
