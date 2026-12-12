// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('protoAssign', function () { class A { } A.prototype.extra = function () { return 'E'; }; return new A().extra(); });
console.log(out.join('\n'));
