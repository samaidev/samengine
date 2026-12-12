// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('classExpr', function () { var C = class { m() { return 1; } }; return new C().m(); });
console.log(out.join('\n'));
