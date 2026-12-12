// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('fieldThis', function () { class A { y = 3; z = this.y * 2; } return new A().z; });
console.log(out.join('\n'));
