// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('namedClassExpr', function () { var C = class Inner { who() { return typeof Inner; } }; return new C().who(); });
console.log(out.join('\n'));
