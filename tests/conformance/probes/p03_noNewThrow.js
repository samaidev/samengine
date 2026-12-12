// Class semantics probe — every result is compared against node.
var out = [];
function t(name, f) {
  try { out.push(name + ' = ' + f()); }
  catch (e) { out.push(name + ' !THREW ' + e.constructor.name + ': ' + e.message); }
}

t('noNewThrow', function () { class A { } try { A(); return 'no throw'; } catch (e) { return e.message; } });
console.log(out.join('\n'));
