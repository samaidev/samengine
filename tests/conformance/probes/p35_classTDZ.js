// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('classTDZ', function () { try { return typeof A; } catch (e) { return e.constructor.name; } class A { } });
console.log(out.join('\n'));
