// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('protoKeys', function () { class A { m() { } n() { } } return Object.getOwnPropertyNames(A.prototype).filter(function (k) { return k !== 'constructor'; }).sort().join(','); });
console.log(out.join('\n'));
