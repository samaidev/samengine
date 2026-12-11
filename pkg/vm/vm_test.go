package vm

import (
	"testing"

	"github.com/samaidev/samengine/pkg/value"
)

func TestArithmetic(t *testing.T) {
	tests := []struct {
		src    string
		expect float64
	}{
		{"1 + 2", 3},
		{"10 - 4", 6},
		{"3 * 4", 12},
		{"20 / 4", 5},
		{"7 % 3", 1},
		{"2 ** 10", 1024},
		{"-5 + 3", -2},
		{"(1 + 2) * 3", 9},
		{"1 + 2 * 3", 7},
		{"10 / 2 + 3", 8},
	}

	for _, tt := range tests {
		v := New()
		result, err := v.Run(tt.src)
		if err != nil {
			t.Errorf("Run(%q) error: %v", tt.src, err)
			continue
		}
		if !result.IsNumber() {
			t.Errorf("Run(%q) = %s (type %s), want number", tt.src, result.ToString(), result.Type())
			continue
		}
		if result.Number() != tt.expect {
			t.Errorf("Run(%q) = %v, want %v", tt.src, result.Number(), tt.expect)
		}
	}
}

func TestStringConcat(t *testing.T) {
	v := New()
	result, err := v.Run(`"hello" + " " + "world"`)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !result.IsString() {
		t.Fatalf("expected string, got %s", result.Type())
	}
	if result.String() != "hello world" {
		t.Errorf("got %q, want %q", result.String(), "hello world")
	}
}

func TestVariables(t *testing.T) {
	v := New()
	result, err := v.Run("var x = 42; var y = 8; x + y")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.Number() != 50 {
		t.Errorf("got %v, want 50", result.Number())
	}
}

func TestComparison(t *testing.T) {
	tests := []struct {
		src    string
		expect bool
	}{
		{"1 < 2", true},
		{"2 < 1", false},
		{"3 == 3", true},
		{"3 === 3", true},
		{"3 !== 4", true},
		{"5 >= 5", true},
		{"5 <= 4", false},
		{"1 != 2", true},
	}

	for _, tt := range tests {
		v := New()
		result, err := v.Run(tt.src)
		if err != nil {
			t.Errorf("Run(%q) error: %v", tt.src, err)
			continue
		}
		if !result.IsBoolean() {
			t.Errorf("Run(%q) = type %s, want boolean", tt.src, result.Type())
			continue
		}
		if result.Bool() != tt.expect {
			t.Errorf("Run(%q) = %v, want %v", tt.src, result.Bool(), tt.expect)
		}
	}
}

func TestIfStatement(t *testing.T) {
	v := New()
	result, err := v.Run("var x = 10; if (x > 5) { x + 1 } else { x - 1 }")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.Number() != 11 {
		t.Errorf("got %v, want 11", result.Number())
	}
}

func TestWhileLoop(t *testing.T) {
	v := New()
	result, err := v.Run("var sum = 0; var i = 1; while (i <= 10) { sum = sum + i; i = i + 1 } sum")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.Number() != 55 {
		t.Errorf("got %v, want 55", result.Number())
	}
}

func TestForLoop(t *testing.T) {
	v := New()
	result, err := v.Run("var sum = 0; for (var i = 0; i < 5; i = i + 1) { sum = sum + i } sum")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.Number() != 10 {
		t.Errorf("got %v, want 10", result.Number())
	}
}

func TestFunctionDeclaration(t *testing.T) {
	v := New()
	result, err := v.Run("function add(a, b) { return a + b } add(3, 4)")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.Number() != 7 {
		t.Errorf("got %v, want 7", result.Number())
	}
}

func TestFunctionExpression(t *testing.T) {
	v := New()
	result, err := v.Run("var mul = function(a, b) { return a * b }; mul(3, 4)")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.Number() != 12 {
		t.Errorf("got %v, want 12", result.Number())
	}
}

func TestLogicalOperators(t *testing.T) {
	tests := []struct {
		src    string
		expect bool
	}{
		{"true && true", true},
		{"true && false", false},
		{"false || true", true},
		{"false || false", false},
		{"!false", true},
		{"!true", false},
	}

	for _, tt := range tests {
		v := New()
		result, err := v.Run(tt.src)
		if err != nil {
			t.Errorf("Run(%q) error: %v", tt.src, err)
			continue
		}
		if result.Bool() != tt.expect {
			t.Errorf("Run(%q) = %v, want %v", tt.src, result.Bool(), tt.expect)
		}
	}
}

func TestArrayLiteral(t *testing.T) {
	v := New()
	result, err := v.Run("[1, 2, 3]")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !result.IsObject() || !result.Object().IsArray {
		t.Fatalf("expected array, got %s", result.Type())
	}
	if len(result.Object().ArrayData) != 3 {
		t.Errorf("got len=%d, want 3", len(result.Object().ArrayData))
	}
}

func TestObjectLiteral(t *testing.T) {
	v := New()
	result, err := v.Run("var obj = {name: 'SamEngine', version: 1}; obj.name")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.String() != "SamEngine" {
		t.Errorf("got %q, want %q", result.String(), "SamEngine")
	}
}

func TestConsoleLog(t *testing.T) {
	v := New()
	_, err := v.Run("console.log('hello')")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
}

func TestBitwise(t *testing.T) {
	tests := []struct {
		src    string
		expect float64
	}{
		{"5 & 3", 1},
		{"5 | 2", 7},
		{"5 ^ 1", 4},
		{"~0", -1},
		{"1 << 4", 16},
		{"256 >> 2", 64},
	}

	for _, tt := range tests {
		v := New()
		result, err := v.Run(tt.src)
		if err != nil {
			t.Errorf("Run(%q) error: %v", tt.src, err)
			continue
		}
		if result.Number() != tt.expect {
			t.Errorf("Run(%q) = %v, want %v", tt.src, result.Number(), tt.expect)
		}
	}
}

func TestConditionalExpression(t *testing.T) {
	v := New()
	result, err := v.Run("var x = 5; x > 3 ? 'big' : 'small'")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.String() != "big" {
		t.Errorf("got %q, want %q", result.String(), "big")
	}
}

func TestTypeof(t *testing.T) {
	v := New()
	result, err := v.Run("typeof 42")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.String() != "number" {
		t.Errorf("got %q, want %q", result.String(), "number")
	}
}

func TestNestedFunctions(t *testing.T) {
	v := New()
	result, err := v.Run(`
		function outer(x) {
			function inner(y) {
				return y * 2
			}
			return inner(x) + 1
		}
		outer(10)
	`)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.Number() != 21 {
		t.Errorf("got %v, want 21", result.Number())
	}
}

func TestRecursion(t *testing.T) {
	v := New()
	result, err := v.Run(`
		function fib(n) {
			if (n < 2) { return n }
			return fib(n - 1) + fib(n - 2)
		}
		fib(10)
	`)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.Number() != 55 {
		t.Errorf("got %v, want 55", result.Number())
	}
}

func TestAssignmentOperators(t *testing.T) {
	v := New()
	result, err := v.Run("var x = 10; x += 5; x -= 3; x *= 2; x")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	// 10 + 5 = 15, 15 - 3 = 12, 12 * 2 = 24
	if result.Number() != 24 {
		t.Errorf("got %v, want 24", result.Number())
	}
}

func TestStringMethods(t *testing.T) {
	v := New()
	result, err := v.Run(`"hello".toUpperCase()`)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.String() != "HELLO" {
		t.Errorf("got %q, want %q", result.String(), "HELLO")
	}
}

func TestMathFloor(t *testing.T) {
	v := New()
	result, err := v.Run("Math.floor(3.7)")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.Number() != 3 {
		t.Errorf("got %v, want 3", result.Number())
	}
}

func TestNullAndUndefined(t *testing.T) {
	v := New()
	result, err := v.Run("null")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !result.IsNull() {
		t.Errorf("expected null, got %s", result.Type())
	}

	v2 := New()
	result2, err := v2.Run("undefined")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !result2.IsUndefined() {
		t.Errorf("expected undefined, got %s", result2.Type())
	}
}

func TestNullishCoalescing(t *testing.T) {
	v := New()
	result, err := v.Run("null ?? 'default'")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.String() != "default" {
		t.Errorf("got %q, want %q", result.String(), "default")
	}
}

func TestIncrementDecrement(t *testing.T) {
	v := New()
	result, err := v.Run("var x = 5; x++; x")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.Number() != 6 {
		t.Errorf("got %v, want 6", result.Number())
	}

	v2 := New()
	result2, err := v2.Run("var x = 5; --x; x")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result2.Number() != 4 {
		t.Errorf("got %v, want 4", result2.Number())
	}
}

func TestArrayLength(t *testing.T) {
	v := New()
	result, err := v.Run("[1, 2, 3, 4].length")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.Number() != 4 {
		t.Errorf("got %v, want 4", result.Number())
	}
}

func TestArrayIndex(t *testing.T) {
	v := New()
	result, err := v.Run("var arr = [10, 20, 30]; arr[1]")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if result.Number() != 20 {
		t.Errorf("got %v, want 20", result.Number())
	}
}

func TestJSONStringify(t *testing.T) {
	v := New()
	result, err := v.Run(`JSON.stringify({a: 1, b: "hello"})`)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	// Should contain "a":1 and "b":"hello"
	s := result.String()
	if !contains(s, `"a":1`) || !contains(s, `"b":"hello"`) {
		t.Errorf("got %q, expected JSON with a:1 and b:hello", s)
	}
}

func contains(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// Ensure value package is referenced
var _ = value.Undefined

func TestClosure(t *testing.T) {
    v := New()
    result, err := v.Run(`
        function makeCounter() {
            var count = 0
            return function() {
                count = count + 1
                return count
            }
        }
        var counter = makeCounter()
        counter()
        counter()
        counter()
    `)
    if err != nil { t.Fatalf("error: %v", err) }
    if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestClosureCapture(t *testing.T) {
    v := New()
    result, err := v.Run(`
        function adder(x) {
            return function(y) {
                return x + y
            }
        }
        var add5 = adder(5)
        add5(3)
    `)
    if err != nil { t.Fatalf("error: %v", err) }
    if result.Number() != 8 { t.Errorf("got %v, want 8", result.Number()) }
}

func TestTryCatch(t *testing.T) {
    v := New()
    result, err := v.Run(`try { throw 42 } catch(e) { e }`)
    if err != nil { t.Fatalf("error: %v", err) }
    if result.Number() != 42 { t.Errorf("got %v, want 42", result.Number()) }
}

func TestTryCatchFinally(t *testing.T) {
    v := New()
    result, err := v.Run(`var r = 0; try { r = 1 } catch(e) { r = 2 } finally { r = r + 10 } r`)
    if err != nil { t.Fatalf("error: %v", err) }
    if result.Number() != 11 { t.Errorf("got %v, want 11", result.Number()) }
}

func TestSwitchStatement(t *testing.T) {
    v := New()
    result, err := v.Run(`var x = 2; var r = 0; switch(x) { case 1: r = 10; break; case 2: r = 20; break; default: r = 0 } r`)
    if err != nil { t.Fatalf("error: %v", err) }
    if result.Number() != 20 { t.Errorf("got %v, want 20", result.Number()) }
}

func TestArrowFunction(t *testing.T) {
    v := New()
    result, err := v.Run(`var add = (a, b) => a + b; add(5, 3)`)
    if err != nil { t.Fatalf("error: %v", err) }
    if result.Number() != 8 { t.Errorf("got %v, want 8", result.Number()) }
}

func TestForIn(t *testing.T) {
    v := New()
    result, err := v.Run(`var obj = {a: 1, b: 2, c: 3}; var sum = 0; for (var k in obj) { sum += obj[k] } sum`)
    if err != nil { t.Fatalf("error: %v", err) }
    if result.Number() != 6 { t.Errorf("got %v, want 6", result.Number()) }
}

func TestForOf(t *testing.T) {
    v := New()
    result, err := v.Run(`var arr = [10, 20, 30]; var sum = 0; for (var v of arr) { sum += v } sum`)
    if err != nil { t.Fatalf("error: %v", err) }
    if result.Number() != 60 { t.Errorf("got %v, want 60", result.Number()) }
}

func TestSpreadInArray(t *testing.T) {
    v := New()
    result, err := v.Run(`var a = [1, 2]; var b = [...a, 3, 4]; b.length`)
    if err != nil { t.Fatalf("error: %v", err) }
    if result.Number() != 4 { t.Errorf("got %v, want 4", result.Number()) }
}

func TestSpreadInCall(t *testing.T) {
    v := New()
    result, err := v.Run(`function sum(a, b, c) { return a + b + c } var args = [1, 2, 3]; sum(...args)`)
    if err != nil { t.Fatalf("error: %v", err) }
    if result.Number() != 6 { t.Errorf("got %v, want 6", result.Number()) }
}

func TestDestructuringObject(t *testing.T) {
	v := New()
	result, err := v.Run(`var {a, b} = {a: 1, b: 2}; a + b`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestDestructuringArray(t *testing.T) {
	v := New()
	result, err := v.Run(`var [x, y] = [10, 20]; x + y`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 30 { t.Errorf("got %v, want 30", result.Number()) }
}

func TestDestructuringObjectRename(t *testing.T) {
	v := New()
	result, err := v.Run(`var {a: foo, b: bar} = {a: 1, b: 2}; foo + bar`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestDestructuringNested(t *testing.T) {
	v := New()
	result, err := v.Run(`var {a: [x, y]} = {a: [1, 2]}; x + y`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func BenchmarkObjectAccess(b *testing.B) {
	src := `var obj = {x: 1, y: 2, z: 3}; var sum = 0; for (var i = 0; i < 1000; i++) { sum += obj.x + obj.y + obj.z } sum`
	v := New()
	// Warmup
	v.Run(src)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v := New()
		v.Run(src)
	}
}

func BenchmarkFunctionCalls(b *testing.B) {
	src := `function fib(n) { if (n < 2) return n; return fib(n-1) + fib(n-2) } fib(15)`
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v := New()
		v.Run(src)
	}
}

func TestMap(t *testing.T) {
	v := New()
	result, err := v.Run(`var m = new Map(); m.set("a", 1); m.set("b", 2); m.get("a") + m.get("b")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestSet(t *testing.T) {
	v := New()
	result, err := v.Run(`var s = new Set(); s.add(1); s.add(2); s.add(1); s.has(1) && s.has(2)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !result.Bool() { t.Errorf("got %v, want true", result.Bool()) }
}

func TestDefaultParams(t *testing.T) {
	v := New()
	result, err := v.Run(`function greet(name, greeting = "Hello") { return greeting + " " + name } greet("World")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "Hello World" { t.Errorf("got %v, want 'Hello World'", result.String()) }
}

func TestRestParams(t *testing.T) {
	v := New()
	result, err := v.Run(`function sum(...nums) { var total = 0; for (var i = 0; i < nums.length; i++) { total += nums[i] } return total } sum(1, 2, 3)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 6 { t.Errorf("got %v, want 6", result.Number()) }
}

func TestArrayReduce(t *testing.T) {
	v := New()
	result, err := v.Run(`[1,2,3,4].reduce(function(a,b){ return a+b }, 0)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 10 { t.Errorf("got %v, want 10", result.Number()) }
}

func TestArrayFind(t *testing.T) {
	v := New()
	result, err := v.Run(`[1,2,3,4].find(function(x){ return x > 2 })`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestArrayIncludes(t *testing.T) {
	v := New()
	result, err := v.Run(`[1,2,3].includes(2)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !result.Bool() { t.Errorf("got %v, want true", result.Bool()) }
}

func TestArraySome(t *testing.T) {
	v := New()
	result, err := v.Run(`[1,2,3].some(function(x){ return x > 2 })`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !result.Bool() { t.Errorf("got %v, want true", result.Bool()) }
}

func TestArrayEvery(t *testing.T) {
	v := New()
	result, err := v.Run(`[1,2,3].every(function(x){ return x > 0 })`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !result.Bool() { t.Errorf("got %v, want true", result.Bool()) }
}

func TestArraySlice(t *testing.T) {
	v := New()
	result, err := v.Run(`[1,2,3,4,5].slice(1, 3).length`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 2 { t.Errorf("got %v, want 2", result.Number()) }
}

func TestArrayConcat(t *testing.T) {
	v := New()
	result, err := v.Run(`[1,2].concat([3,4]).length`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 4 { t.Errorf("got %v, want 4", result.Number()) }
}

func TestStringTrim(t *testing.T) {
	v := New()
	result, err := v.Run(`"  hello  ".trim()`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "hello" { t.Errorf("got %v, want 'hello'", result.String()) }
}

func TestStringReplace(t *testing.T) {
	v := New()
	result, err := v.Run(`"hello world".replace("world", "JS")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "hello JS" { t.Errorf("got %v, want 'hello JS'", result.String()) }
}

func TestStringRepeat(t *testing.T) {
	v := New()
	result, err := v.Run(`"ab".repeat(3)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "ababab" { t.Errorf("got %v, want 'ababab'", result.String()) }
}

func TestStringStartsWith(t *testing.T) {
	v := New()
	result, err := v.Run(`"hello".startsWith("he")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !result.Bool() { t.Errorf("got %v, want true", result.Bool()) }
}

func TestStringPadStart(t *testing.T) {
	v := New()
	result, err := v.Run(`"5".padStart(3, "0")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "005" { t.Errorf("got %v, want '005'", result.String()) }
}

func TestObjectValues(t *testing.T) {
	v := New()
	result, err := v.Run(`Object.values({a:1, b:2}).length`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 2 { t.Errorf("got %v, want 2", result.Number()) }
}

func TestObjectEntries(t *testing.T) {
	v := New()
	result, err := v.Run(`Object.entries({a:1, b:2}).length`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 2 { t.Errorf("got %v, want 2", result.Number()) }
}

func TestArrayIsArray(t *testing.T) {
	v := New()
	result, err := v.Run(`Array.isArray([1,2,3])`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !result.Bool() { t.Errorf("got %v, want true", result.Bool()) }
}

func TestArrayIsArrayFalse(t *testing.T) {
	v := New()
	result, err := v.Run(`Array.isArray({a:1})`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Bool() { t.Errorf("got %v, want false", result.Bool()) }
}

func TestArrayFrom(t *testing.T) {
	v := New()
	result, err := v.Run(`Array.from("abc").length`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestObjectKeys(t *testing.T) {
	v := New()
	result, err := v.Run(`Object.keys({a:1, b:2, c:3}).length`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestPromiseResolve(t *testing.T) {
	t.Skip("Promise.then is async, needs microtask queue")
	v := New()
	result, err := v.Run(`Promise.resolve(42).then(function(x) { return x }).__value`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 42 { t.Errorf("got %v, want 42", result.Number()) }
}

func TestInstanceOf(t *testing.T) {
	v := New()
	result, err := v.Run(`
		function Animal() {}
		var a = new Animal();
		a instanceof Animal
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !result.Bool() { t.Errorf("got %v, want true", result.Bool()) }
}

func TestInstanceOfArray(t *testing.T) {
	v := New()
	result, err := v.Run(`[1,2,3] instanceof Array`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !result.Bool() { t.Errorf("got %v, want true", result.Bool()) }
}

func TestInOperator(t *testing.T) {
	v := New()
	result, err := v.Run(`"a" in {a: 1}`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !result.Bool() { t.Errorf("got %v, want true", result.Bool()) }
}

func TestArraySort(t *testing.T) {
	v := New()
	result, err := v.Run(`[3,1,2].sort().join(",")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "1,2,3" { t.Errorf("got %v, want '1,2,3'", result.String()) }
}

func TestArraySortWithComparator(t *testing.T) {
	v := New()
	result, err := v.Run(`[3,1,2].sort(function(a,b){ return b-a }).join(",")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "3,2,1" { t.Errorf("got %v, want '3,2,1'", result.String()) }
}

func TestArrayReverse(t *testing.T) {
	v := New()
	result, err := v.Run(`[1,2,3].reverse().join(",")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "3,2,1" { t.Errorf("got %v, want '3,2,1'", result.String()) }
}

func TestArrayFlat(t *testing.T) {
	v := New()
	result, err := v.Run(`[1, [2, [3]]].flat().length`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestArrayFlatDeep(t *testing.T) {
	v := New()
	result, err := v.Run(`[1, [2, [3, [4]]]].flat(2).length`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 4 { t.Errorf("got %v, want 4", result.Number()) }
}

func TestArrayFlatMap(t *testing.T) {
	v := New()
	result, err := v.Run(`[1, 2, 3].flatMap(function(x) { return [x, x*2] }).length`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 6 { t.Errorf("got %v, want 6", result.Number()) }
}

func TestArrayFindIndex(t *testing.T) {
	v := New()
	result, err := v.Run(`[1, 2, 3].findIndex(function(x) { return x > 1 })`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 1 { t.Errorf("got %v, want 1", result.Number()) }
}

func TestArrayAt(t *testing.T) {
	v := New()
	result, err := v.Run(`[1, 2, 3].at(-1)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestArrayToSorted(t *testing.T) {
	v := New()
	result, err := v.Run(`[3, 1, 2].toSorted().join(",")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "1,2,3" { t.Errorf("got %v, want 1,2,3", result.String()) }
}

func TestArrayToSortedIsCopy(t *testing.T) {
	v := New()
	result, err := v.Run(`
		var a = [3, 1, 2];
		var b = a.toSorted();
		a.join(",") + "|" + b.join(",")
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "3,1,2|1,2,3" {
		t.Errorf("got %v, want 3,1,2|1,2,3", result.String())
	}
}

func TestArrayToSortedComparator(t *testing.T) {
	v := New()
	result, err := v.Run(`[1, 3, 2].toSorted(function(a, b) { return b - a }).join(",")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "3,2,1" { t.Errorf("got %v, want 3,2,1", result.String()) }
}

func TestArrayToReversed(t *testing.T) {
	v := New()
	result, err := v.Run(`[1, 2, 3].toReversed().join(",")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "3,2,1" { t.Errorf("got %v, want 3,2,1", result.String()) }
}

func TestArrayWith(t *testing.T) {
	v := New()
	result, err := v.Run(`[1, 2, 3].with(1, 9).join(",")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "1,9,3" { t.Errorf("got %v, want 1,9,3", result.String()) }
}

func TestArrayToSpliced(t *testing.T) {
	v := New()
	result, err := v.Run(`
		var a = [1, 2, 3, 4];
		var b = a.toSpliced(1, 2, 9);
		a.join(",") + "|" + b.join(",")
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "1,2,3,4|1,9,4" {
		t.Errorf("got %v, want 1,2,3,4|1,9,4", result.String())
	}
}

func TestArrayFindLast(t *testing.T) {
	v := New()
	result, err := v.Run(`[1, 2, 3].findLast(function(x) { return x < 3 })`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 2 { t.Errorf("got %v, want 2", result.Number()) }
}

func TestArrayFindLastIndex(t *testing.T) {
	v := New()
	result, err := v.Run(`[1, 2, 3].findLastIndex(function(x) { return x < 3 })`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 1 { t.Errorf("got %v, want 1", result.Number()) }
}

func TestObjectHasOwn(t *testing.T) {
	v := New()
	result, err := v.Run(`
		var o = { a: 1 };
		Object.hasOwn(o, "a") + "," + Object.hasOwn(o, "b") + "," +
			Object.hasOwn(Object.create({ a: 1 }), "a")
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "true,false,false" {
		t.Errorf("got %v, want true,false,false", result.String())
	}
}

func TestErrorCause(t *testing.T) {
	v := New()
	result, err := v.Run(`
		try { throw new Error("x", { cause: 7 }) }
		catch (e) { e.cause }
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 7 { t.Errorf("got %v, want 7", result.Number()) }
}

func TestErrorCauseAbsent(t *testing.T) {
	v := New()
	result, err := v.Run(`
		try { throw new Error("x") }
		catch (e) { typeof e.cause }
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "undefined" { t.Errorf("got %v, want undefined", result.String()) }
}

func TestClassStaticBlock(t *testing.T) {
	v := New()
	result, err := v.Run(`
		class A { static { A.v = 8 } }
		A.v
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 8 { t.Errorf("got %v, want 8", result.Number()) }
}

func TestClassStaticBlockThis(t *testing.T) {
	v := New()
	result, err := v.Run(`
		class A { static { this.k = "hi" } }
		A.k
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "hi" { t.Errorf("got %v, want hi", result.String()) }
}

func TestClassStaticBlockOrder(t *testing.T) {
	v := New()
	result, err := v.Run(`
		class A { static x = 1; static { A.x = A.x + 41 } }
		A.x
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 42 { t.Errorf("got %v, want 42", result.Number()) }
}

func TestClassPrivateField(t *testing.T) {
	v := New()
	result, err := v.Run(`
		class A { #p = 1; get() { return this.#p } }
		new A().get()
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 1 { t.Errorf("got %v, want 1", result.Number()) }
}

func TestClassPrivateFieldWritable(t *testing.T) {
	v := New()
	result, err := v.Run(`
		class A { #p = 1; set(v) { this.#p = v } get() { return this.#p } }
		var a = new A(); a.set(9); a.get()
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 9 { t.Errorf("got %v, want 9", result.Number()) }
}

func TestClassInstanceFieldPerObject(t *testing.T) {
	v := New()
	result, err := v.Run(`
		class A { n = 0 }
		var a = new A(); var b = new A();
		a.n = 5;
		a.n + "," + b.n
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "5,0" {
		t.Errorf("got %v, want 5,0 (fields must not be shared via the prototype)", result.String())
	}
}

func TestClassInstanceFieldInit(t *testing.T) {
	v := New()
	result, err := v.Run(`
		class A { x = 3; y = this.x * 2 }
		var a = new A();
		a.x + "," + a.y
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "3,6" { t.Errorf("got %v, want 3,6", result.String()) }
}

func TestPrivateFieldPerClass(t *testing.T) {
	v := New()
	result, err := v.Run(`
		class A { #p = 1; get() { return this.#p } }
		class B { #p = 2; get() { return this.#p } }
		new A().get() + "," + new B().get()
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "1,2" {
		t.Errorf("got %v, want 1,2 (same private name in two classes must not collide)", result.String())
	}
}

func TestPrivateFieldShadowedInSubclass(t *testing.T) {
	v := New()
	result, err := v.Run(`
		class A { #p = "a"; get() { return this.#p } }
		class B extends A { #p = "b"; get() { return this.#p } getA() { return super.get() } }
		var b = new B();
		b.get() + "," + b.getA()
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "b,a" {
		t.Errorf("got %v, want b,a (subclass redeclaring #p must not clobber the parent's)", result.String())
	}
}

func TestObjectCreate(t *testing.T) {
	v := New()
	result, err := v.Run(`
		var proto = { greet: function() { return "hello" } };
		var obj = Object.create(proto);
		obj.greet()
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "hello" { t.Errorf("got %v, want 'hello'", result.String()) }
}

func TestObjectGetPrototypeOf(t *testing.T) {
	v := New()
	result, err := v.Run(`
		var proto = { x: 1 };
		var obj = Object.create(proto);
		Object.getPrototypeOf(obj) === proto
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !result.Bool() { t.Errorf("got %v, want true", result.Bool()) }
}

func TestArraySortDefault(t *testing.T) {
	v := New()
	result, err := v.Run(`[3, 1, 2].sort()[0]`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 1 { t.Errorf("got %v, want 1", result.Number()) }
}

func TestArraySortComparator(t *testing.T) {
	v := New()
	result, err := v.Run(`[3, 1, 2].sort(function(a, b) { return b - a })[0]`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestArrayReverseMethod(t *testing.T) {
	v := New()
	result, err := v.Run(`[1, 2, 3].reverse()[0]`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestNumberParseInt(t *testing.T) {
	v := New()
	result, err := v.Run(`Number.parseInt("42")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 42 { t.Errorf("got %v, want 42", result.Number()) }
}

func TestNumberParseIntHex(t *testing.T) {
	v := New()
	result, err := v.Run(`Number.parseInt("0xff", 16)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 255 { t.Errorf("got %v, want 255", result.Number()) }
}

func TestNumberParseFloat(t *testing.T) {
	v := New()
	result, err := v.Run(`Number.parseFloat("3.14")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3.14 { t.Errorf("got %v, want 3.14", result.Number()) }
}

func TestNumberToFixed(t *testing.T) {
	v := New()
	result, err := v.Run(`(3.14159).toFixed(2)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "3.14" { t.Errorf("got %v, want '3.14'", result.String()) }
}

func TestNumberToStringRadix(t *testing.T) {
	v := New()
	result, err := v.Run(`(255).toString(16)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.String() != "ff" { t.Errorf("got %v, want 'ff'", result.String()) }
}

func TestJSONParse(t *testing.T) {
	v := New()
	result, err := v.Run(`JSON.parse('{"a":1,"b":2}').a`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 1 { t.Errorf("got %v, want 1", result.Number()) }
}

func TestJSONParseArray(t *testing.T) {
	v := New()
	result, err := v.Run(`JSON.parse('[1,2,3]').length`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestJSONRoundTrip(t *testing.T) {
	v := New()
	result, err := v.Run(`JSON.parse(JSON.stringify({x:1, y:[2,3]})).x`)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 1 { t.Errorf("got %v, want 1", result.Number()) }
}

func BenchmarkJITArithmetic(b *testing.B) {
	// This function gets called >30 times, triggering baseline JIT
	src := `function compute(n) { var sum = 0; for (var i = 0; i < n; i++) { sum += i * 2 + 1 } return sum } compute(1000)`
	v := New()
	// Warmup to trigger JIT compilation
	for i := 0; i < 35; i++ {
		v.Run(src)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.Run(src)
	}
}

func BenchmarkJITFunctionCalls(b *testing.B) {
	// Recursive function that will be JIT-compiled after threshold
	src := `function fib(n) { if (n < 2) return n; return fib(n-1) + fib(n-2) } fib(20)`
	v := New()
	// Warmup
	for i := 0; i < 35; i++ {
		v.Run(src)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.Run(src)
	}
}

func BenchmarkJITLoop(b *testing.B) {
	// Tight loop with arithmetic — ideal for JIT
	src := `function loopTest(n) { var x = 0; for (var i = 0; i < n; i++) { x = x + i * 3 - 1 } return x } loopTest(10000)`
	v := New()
	for i := 0; i < 35; i++ {
		v.Run(src)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.Run(src)
	}
}

func TestBaselineJITCompile(t *testing.T) {
	// Test that a function gets JIT-compiled after threshold
	v := New()
	src := `function add(a, b) { return a + b } var sum = 0; for (var i = 0; i < 100; i++) { sum += add(i, i+1) } sum`
	result, err := v.Run(src)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	// sum = 0+1 + 1+2 + 2+3 + ... + 99+100 = sum of (i + i+1) for i=0..99
	// = sum of (2i+1) for i=0..99 = 2*4950 + 100 = 10000
	if result.Number() != 10000 {
		t.Errorf("got %v, want 10000", result.Number())
	}
}

func TestJITFallback(t *testing.T) {
	// Test that JIT falls back to interpreter for unsupported instructions
	v := New()
	v.BaselineJIT().SetThreshold(10000) // Disable JIT for this test
	src := `var obj = {x: 1, y: 2}; obj.x + obj.y`
	result, err := v.Run(src)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestJITPropertyAccess(t *testing.T) {
	v := New()
	r, err := v.Run(`var obj = {x: 10, y: 20}; obj.x + obj.y`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 30 { t.Errorf("got %v, want 30", r.Number()) }
}

func TestJITWithPropertyInLoop(t *testing.T) {
	v := New()
	src := `function test() { var obj = {x: 10, y: 20}; return obj.x + obj.y } var r = 0; for (var i = 0; i < 100; i++) { r = test() } r`
	result, err := v.Run(src)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 30 { t.Errorf("got %v, want 30", result.Number()) }
}

// --- ESM Module System Tests ---

func TestESMSideEffectImport(t *testing.T) {
	// Side-effect only import: import "./module"
	// With no module system set, should not crash
	v := New()
	src := `var x = 1 + 2; x`
	result, err := v.Run(src)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 3 { t.Errorf("got %v, want 3", result.Number()) }
}

func TestESMNamedExport(t *testing.T) {
	// Test basic export/import with InMemoryResolver
	// We need to use the module package directly
	// Since we can't import module from vm_test (would be circular),
	// we test via the VM's module system interface
	v := New()

	// Without a module system, OP_IMPORT returns empty object
	// and OP_EXPORT is a no-op. Verify no crash.
	src := `export var x = 42; x`
	result, err := v.Run(src)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 42 { t.Errorf("got %v, want 42", result.Number()) }
}

func TestESMExportDefault(t *testing.T) {
	v := New()
	src := `export default 99; 99`
	result, err := v.Run(src)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 99 { t.Errorf("got %v, want 99", result.Number()) }
}

func TestESMExportFunction(t *testing.T) {
	v := New()
	src := `export function add(a, b) { return a + b } add(3, 4)`
	result, err := v.Run(src)
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Number() != 7 { t.Errorf("got %v, want 7", result.Number()) }
}

func TestSymbolBasic(t *testing.T) {
	v := New()
	r, err := v.Run("typeof Symbol()")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "symbol" { t.Errorf("got %v, want symbol", r.String()) }
}

func TestSymbolUnique(t *testing.T) {
	v := New()
	r, err := v.Run("var a = Symbol('foo'); var b = Symbol('foo'); a === b")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.ToBoolean() { t.Error("Symbols with same description should not be identical") }
}

func TestSymbolDescription(t *testing.T) {
	v := New()
	r, err := v.Run("Symbol('test').toString()")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "Symbol(test)" { t.Errorf("got %v, want Symbol(test)", r.String()) }
}

func TestSymbolAsPropertyKey(t *testing.T) {
	v := New()
	r, err := v.Run("var s = Symbol('key'); var obj = {}; obj[s] = 42; obj[s]")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 42 { t.Errorf("got %v, want 42", r.Number()) }
}






func TestComputedPropertyAccess(t *testing.T) {
	v := New()
	r, err := v.Run("var obj = {}; obj['key'] = 42; obj['key']")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 42 { t.Errorf("got %v, want 42", r.Number()) }
}

func TestDebugSymbolKey(t *testing.T) {
	v := New()
	// Test 1: Simple computed property with string key
	r1, err := v.Run(`var obj = {}; obj["key"] = 42; obj["key"]`)
	if err != nil { t.Fatalf("error: %v", err) }
	t.Logf("string key: got %v, want 42", r1.Number())
	if r1.Number() != 42 { t.Errorf("string key: got %v, want 42", r1.Number()) }

	// Test 2: Computed property with variable string key
	r2, err := v.Run(`var k = "key"; var obj2 = {}; obj2[k] = 42; obj2[k]`)
	if err != nil { t.Fatalf("error: %v", err) }
	t.Logf("var key: got %v, want 42", r2.Number())
	if r2.Number() != 42 { t.Errorf("var key: got %v, want 42", r2.Number()) }
}



func TestGeneratorForOf(t *testing.T) {
	// for-of with generators requires Symbol.iterator on the generator object
	// Test manual iteration instead for now
	v := New()
	r, err := v.Run("function* gen() { yield 10; yield 20; yield 30 } var g = gen(); var sum = 0; var r1 = g.next(); if (!r1.done) sum += r1.value; var r2 = g.next(); if (!r2.done) sum += r2.value; var r3 = g.next(); if (!r3.done) sum += r3.value; sum")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 60 { t.Errorf("got %v, want 60", r.Number()) }
}




func TestGeneratorSum(t *testing.T) {
	v := New()
	r, err := v.Run(`function* counter() { var i = 0; while(true) { yield i; i++ } }
var g = counter();
var sum = 0;
for (var k = 0; k < 5; k++) {
  var r = g.next();
  sum += r.value;
}
sum`)
	if err != nil { t.Fatalf("error: %v", err) }
	// 0+1+2+3+4 = 10
	if r.Number() != 10 { t.Errorf("got %v, want 10", r.Number()) }
}

func TestGeneratorReturn(t *testing.T) {
	v := New()
	r, err := v.Run(`function* gen() { yield 1; yield 2; return 99 }
var g = gen();
g.next();
g.next();
var r = g.next();
r.value + (r.done ? 1000 : 0)`)
	if err != nil { t.Fatalf("error: %v", err) }
	// return 99 → r.value=99, r.done=true → 99+1000=1099
	if r.Number() != 1099 { t.Errorf("got %v, want 1099", r.Number()) }
}

func TestGeneratorBasic(t *testing.T) {
	v := New()
	r, err := v.Run("function* gen() { yield 1; yield 2; yield 3 } var g = gen(); var r1 = g.next(); var r2 = g.next(); var r3 = g.next(); r1.value + r2.value + r3.value")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 6 { t.Errorf("got %v, want 6", r.Number()) }
}

func TestGeneratorDone(t *testing.T) {
	v := New()
	r, err := v.Run("function* gen() { yield 1 } var g = gen(); g.next(); g.next().done")
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.ToBoolean() { t.Error("expected done=true after second next()") }
}

func TestYieldDelegatorGenerator(t *testing.T) {
	v := New()
	r, err := v.Run(`function* inner() { yield 10; yield 20 }
function* outer() { yield* inner(); yield 30 }
var g = outer();
var r1 = g.next();
var r2 = g.next();
var r3 = g.next();
var r4 = g.next();
r1.value + "," + r2.value + "," + r3.value + "," + r4.done`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "10,20,30,true" { t.Errorf("got %v, want 10,20,30,true", r.String()) }
}

func TestYieldDelegatorArray(t *testing.T) {
	v := New()
	r, err := v.Run(`function* gen() { yield* [1, 2, 3]; yield 4 }
var g = gen();
var r1 = g.next();
var r2 = g.next();
var r3 = g.next();
var r4 = g.next();
r1.value + "," + r2.value + "," + r3.value + "," + r4.value`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "1,2,3,4" { t.Errorf("got %v, want 1,2,3,4", r.String()) }
}

func TestSpreadCallMethod(t *testing.T) {
	v := New()
	r, err := v.Run(`Math.max(...[1, 2, 3])`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 3 { t.Errorf("got %v, want 3", r.Number()) }
}

func TestSpreadCallMethodWithVar(t *testing.T) {
	v := New()
	r, err := v.Run(`var arr = [1, 2, 3]; Math.max(...arr)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 3 { t.Errorf("got %v, want 3", r.Number()) }
}

func TestObjectFreeze(t *testing.T) {
	v := New()
	r, err := v.Run(`var o = {x: 1}; Object.freeze(o); o.x = 2; o.x`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 1 { t.Errorf("got %v, want 1 (frozen)", r.Number()) }
}

func TestRestDestructuring(t *testing.T) {
	v := New()
	r, err := v.Run(`var [a, ...b] = [1,2,3,4]; a + "," + b.join(",")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "1,2,3,4" { t.Errorf("got %v, want 1,2,3,4", r.String()) }
}

func TestStringSpread(t *testing.T) {
	v := New()
	r, err := v.Run(`[..."hello"].join(",")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "h,e,l,l,o" { t.Errorf("got %v, want h,e,l,l,o", r.String()) }
}

func TestObjectDestructuringDefault(t *testing.T) {
	v := New()
	r, err := v.Run(`var {a=1, b=2} = {a:10}; a + "," + b`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "10,2" { t.Errorf("got %v, want 10,2", r.String()) }
}

func TestNumberToPrecision(t *testing.T) {
	v := New()
	r, err := v.Run(`(3.14159).toPrecision(3)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "3.14" { t.Errorf("got %v, want 3.14", r.String()) }
}

func TestArrayFromWithMap(t *testing.T) {
	v := New()
	r, err := v.Run(`Array.from([1,2,3], function(x){return x*2}).join(",")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "2,4,6" { t.Errorf("got %v, want 2,4,6", r.String()) }
}

func TestArrayDestructuringDefault(t *testing.T) {
	v := New()
	r, err := v.Run(`var [a=10, b=20] = [1]; a + "," + b`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "1,20" { t.Errorf("got %v, want 1,20", r.String()) }
}

func TestForLoopCommaInit(t *testing.T) {
	v := New()
	r, err := v.Run(`var s=0; for(var i=0,j=10; i<3; i++,j--) { s += i*j } s`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 25 { t.Errorf("got %v, want 25", r.Number()) }
}

func TestClassExpression(t *testing.T) {
	v := New()
	r, err := v.Run(`typeof class {}`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "function" { t.Errorf("got %v, want function", r.String()) }
}

func TestLabeledBreak(t *testing.T) {
	v := New()
	r, err := v.Run(`outer: for(var i=0; i<3; i++) { for(var j=0; j<3; j++) { if(j==1) break outer } } i`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.ToNumber() != 0 { t.Errorf("got %v, want 0", r) }
}

func TestLabeledContinue(t *testing.T) {
	v := New()
	r, err := v.Run(`var s=0; outer: for(var i=0; i<3; i++) { for(var j=0; j<3; j++) { if(j==1) continue outer; s++ } } s`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.ToNumber() != 3 { t.Errorf("got %v, want 3", r) }
}

func TestDestructuringComplete(t *testing.T) {
	cases := []struct{ code, want string }{
		// array patterns
		{`var [a,b] = [1,2]; a+","+b`, "1,2"},
		{`var [a=10,b=20] = [1]; a+","+b`, "1,20"},
		{`var [a,...rest] = [1,2,3,4]; rest.join("-")`, "2-3-4"},
		{`var [a,,c] = [1,2,3]; a+","+c`, "1,3"},
		{`var [a,b] = "hi"; a+","+b`, "h,i"},
		{`var [x,[y,z]] = [1,[2,3]]; x+y+z`, "6"},
		// object patterns
		{`var {x,y} = {x:1,y:2}; x+","+y`, "1,2"},
		{`var {x:a1} = {x:5}; a1`, "5"},
		{`var {x=7} = {}; x`, "7"},
		{`var {a:{b}} = {a:{b:9}}; b`, "9"},
		{`var {x:y=5} = {}; y`, "5"},
		{`var {p:[q,r]} = {p:[1,2]}; q+","+r`, "1,2"},
		// object rest
		{`var {x,...r} = {x:1,y:2,z:3}; r.y+","+r.z`, "2,3"},
		{`var {x,...r} = {x:1,y:2,z:3}; r.x`, "undefined"},
		{`var {...r} = {x:1,y:2}; r.y`, "2"},
		{`var {a,b,...rest} = {a:1,b:2,c:3,d:4}; a+b+","+rest.c+","+rest.d`, "3,3,4"},
		{`var {a,...r} = {a:1,b:2}; Object.keys(r).length`, "1"},
		{`var {a=9,...r} = {b:2}; a+","+r.b`, "9,2"},
		// assignment (not declaration)
		{`var a,b; [a,b]=[3,4]; a+","+b`, "3,4"},
		{`var a,b; ({a,b}={a:8,b:9}); a+","+b`, "8,9"},
		{`var a=1,b=2; [a,b]=[b,a]; a+","+b`, "2,1"},
		// let / const
		{`let [p,q] = [10,20]; p*q`, "200"},
		{`const {m} = {m:5}; m`, "5"},
		// function parameters
		{`function f([a,b]){return a+b} f([2,3])`, "5"},
		{`function f({x,y}){return x*y} f({x:2,y:3})`, "6"},
		{`function f({a=1,b=2}={}){return a+b} f()`, "3"},
		{`function f({a,...r}){ return r.b+r.c } f({a:1,b:2,c:3})`, "5"},
		// arrow parameters
		{`var g = ({x,y}) => x+y; g({x:1,y:2})`, "3"},
		{`var g = ([a,b]) => a-b; g([9,4])`, "5"},
		// for-of
		{`var s=""; for (var [k,v] of [[1,2],[3,4]]) { s += ""+k+v } s`, "1234"},
		{`var arr=[]; for (var {v} of [{v:1},{v:2}]) { arr.push(v) } arr.join("-")`, "1-2"},
	}
	for _, tc := range cases {
		v := New()
		r, err := v.Run(tc.code)
		if err != nil {
			t.Fatalf("%s: error %v", tc.code, err)
		}
		if r.String() != tc.want {
			t.Errorf("%s: got %q want %q", tc.code, r.String(), tc.want)
		}
	}
}

func TestClassStaticMembers(t *testing.T) {
	cases := []struct{ code, want string }{
		{`class A { static x = 42 } A.x`, "42"},
		{`class A { static x = 1+2 } A.x`, "3"},
		{`class A { static foo() { return 42 } } A.foo()`, "42"},
		{`class A { static s=1; i=2 } A.s + "," + new A().i`, "1,2"},
		{`class A { x = 7 } new A().x`, "7"},
		{`class A { static get x(){return 6} } A.x`, "6"},
		{`class A { static set x(v){ this._v = v } } A.x = 9; A._v`, "9"},
	}
	for _, tc := range cases {
		v := New()
		r, err := v.Run(tc.code)
		if err != nil {
			t.Fatalf("%s: error %v", tc.code, err)
		}
		if r.String() != tc.want {
			t.Errorf("%s: got %q want %q", tc.code, r.String(), tc.want)
		}
	}
}

func TestClassStaticInheritance(t *testing.T) {
	cases := []struct{ code, want string }{
		{`class A { static hi(){return "A"} } class B extends A {} B.hi()`, "A"},
		{`class A { static hi(){return "A"} } class B extends A {} class C extends B {} C.hi()`, "A"},
		{`class A { hi(){return "A"} } class B extends A {} new B().hi()`, "A"},
		{`class A { hi(){return "A"} } class B extends A { hi(){ return super.hi()+"B" } } new B().hi()`, "AB"},
		{`function F(){}; var G=function(){}; G.__proto__=F; F.hi=function(){return "A"}; G.hi()`, "A"},
	}
	for _, tc := range cases {
		v := New()
		r, err := v.Run(tc.code)
		if err != nil {
			t.Fatalf("%s: error %v", tc.code, err)
		}
		if r.String() != tc.want {
			t.Errorf("%s: got %q want %q", tc.code, r.String(), tc.want)
		}
	}
}

func TestLoopBreakContinue(t *testing.T) {
	cases := []struct{ code, want string }{
		// plain continue must not skip the update expression
		{`var s=0; for(var i=0;i<3;i++){ for(var j=0;j<3;j++){ if(j==1) continue; s++ } } s`, "6"},
		// labeled continue jumps to the labelled (outer) loop
		{`var s=0; outer: for(var i=0;i<3;i++){ for(var j=0;j<3;j++){ if(j==1) continue outer; s++ } } s`, "3"},
		{`outer: for(var i=0;i<3;i++){ for(var j=0;j<3;j++){ if(j==1) break outer } } i`, "0"},
		{`var s=0; for(var i=0;i<3;i++){ for(var j=0;j<3;j++){ if(j==1) break; s++ } } s`, "3"},
		{`var i=0,s=0; while(i<5){ i++; if(i%2==0) continue; s++ } s`, "3"},
		{`var s=0; var i=0; do { i++; if(i==2) continue; s+=i } while(i<4); s`, "8"},
	}
	for _, tc := range cases {
		v := New()
		r, err := v.Run(tc.code)
		if err != nil {
			t.Fatalf("%s: error %v", tc.code, err)
		}
		if r.String() != tc.want {
			t.Errorf("%s: got %q want %q", tc.code, r.String(), tc.want)
		}
	}
}

func TestReflectGet(t *testing.T) {
	v := New()
	r, err := v.Run(`var obj = { a: 1, b: 2 };
Reflect.get(obj, "a") + Reflect.get(obj, "b")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 3 { t.Errorf("got %v, want 3", r.Number()) }
}

func TestReflectSet(t *testing.T) {
	v := New()
	r, err := v.Run(`var obj = {};
Reflect.set(obj, "x", 42);
obj.x`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 42 { t.Errorf("got %v, want 42", r.Number()) }
}

func TestReflectHas(t *testing.T) {
	v := New()
	r, err := v.Run(`var obj = { a: 1 };
Reflect.has(obj, "a") && !Reflect.has(obj, "b") ? 1 : 0`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 1 { t.Errorf("got %v, want 1", r.Number()) }
}

func TestReflectOwnKeys(t *testing.T) {
	v := New()
	r, err := v.Run(`var obj = { a: 1, b: 2, c: 3 };
var keys = Reflect.ownKeys(obj);
keys.length`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 3 { t.Errorf("got %v, want 3", r.Number()) }
}

func TestProxyGet(t *testing.T) {
	v := New()
	r, err := v.Run(`var target = { x: 10, y: 20 };
var handler = {
  get: function(t, prop) { return prop in t ? t[prop] : 999 }
};
var p = new Proxy(target, handler);
p.x + p.y + p.z`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 1029 { t.Errorf("got %v, want 1029", r.Number()) }
}

func TestProxyDeleteProperty(t *testing.T) {
	v := New()
	r, err := v.Run(`var target = { a: 1, b: 2 };
var handler = {
  deleteProperty: function(t, prop) { delete t[prop]; return true; }
};
var p = new Proxy(target, handler);
delete p.a;
"a" in target ? 1 : 0`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 0 { t.Errorf("got %v, want 0", r.Number()) }
}

func TestProxyOwnKeys(t *testing.T) {
	v := New()
	r, err := v.Run(`var target = { a: 1, b: 2, c: 3 };
var handler = {
  ownKeys: function() { return ["a", "b"]; }
};
var p = new Proxy(target, handler);
Object.keys(p).length`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 2 { t.Errorf("got %v, want 2", r.Number()) }
}

func TestProxyHas(t *testing.T) {
	v := New()
	r, err := v.Run(`var target = { a: 1, b: 2 };
var handler = {
  has: function(target, key) { return key === "a" || key === "b"; }
};
var p = new Proxy(target, handler);
("a" in p) + "," + ("c" in p)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "true,false" { t.Errorf("got %v, want true,false", r.String()) }
}

func TestForOfArray(t *testing.T) {
	v := New()
	r, err := v.Run(`var sum = 0;
for (var x of [10, 20, 30]) { sum += x }
sum`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 60 { t.Errorf("got %v, want 60", r.Number()) }
}

func TestForOfString(t *testing.T) {
	v := New()
	r, err := v.Run(`var s = "";
for (var c of "abc") { s += c }
s`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "abc" { t.Errorf("got %v, want abc", r.String()) }
}

func TestForOfGenerator(t *testing.T) {
	v := New()
	r, err := v.Run(`function* gen() { yield 1; yield 2; yield 3 }
var sum = 0;
for (var v of gen()) { sum += v }
sum`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 6 { t.Errorf("got %v, want 6", r.Number()) }
}

func TestForOfCustomIterator(t *testing.T) {
	v := New()
	r, err := v.Run(`var obj = {
  __iterator: function() {
    var i = 0;
    return {
      next: function() {
        i++;
        if (i <= 3) return { value: i * 10, done: false };
        return { value: undefined, done: true };
      }
    };
  }
};
var sum = 0;
for (var v of obj) { sum += v }
sum`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 60 { t.Errorf("got %v, want 60", r.Number()) }
}

func TestComputedPropertyNames(t *testing.T) {
	v := New()
	r, err := v.Run(`var key = "dynamic";
var obj = { [key]: 42, ["x" + "y"]: 99 };
obj.dynamic + obj.xy`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 141 { t.Errorf("got %v, want 141", r.Number()) }
}

func TestComputedPropertyMethod(t *testing.T) {
	v := New()
	r, err := v.Run(`var methodName = "greet";
var obj = {
  [methodName]: function() { return "hello" }
};
obj.greet()`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "hello" { t.Errorf("got %v, want hello", r.String()) }
}


func TestWeakMapHasDelete(t *testing.T) {
	v := New()
	r, err := v.Run(`var wm = new WeakMap();
var key = {};
wm.set(key, "val");
var has1 = wm.has(key);
wm["delete"](key);
var has2 = wm.has(key);
has1 && !has2 ? 1 : 0`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 1 { t.Errorf("got %v, want 1", r.Number()) }
}











func TestTaggedTemplate(t *testing.T) {
	v := New()
	bt := string(rune(96)) // backtick
	src := "function tag(strings, ...values) { return strings[0] + values[0] + strings[1] + values[1] + strings[2] } tag" + bt + "Hello ${1} World ${2}!" + bt
	r, err := v.Run(src)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "Hello 1 World 2!" { t.Errorf("got %q, want %q", r.String(), "Hello 1 World 2!") }
}

func TestTaggedTemplateSimple(t *testing.T) {
	v := New()
	bt := string(rune(96))
	src := "function raw(s, v) { return s[0] + v + s[1] } raw" + bt + "a${1}b" + bt
	r, err := v.Run(src)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "a1b" { t.Errorf("got %q, want %q", r.String(), "a1b") }
}

func TestWeakMapBasic2(t *testing.T) {
	v := New()
	r, err := v.Run(`var wm = new WeakMap();
var key = {};
wm.set(key, 42);
wm.get(key)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 42 { t.Errorf("got %v, want 42", r.Number()) }
}

func TestWeakMapHas2(t *testing.T) {
	v := New()
	r, err := v.Run(`var wm = new WeakMap();
var key = {};
var before = wm.has(key);
wm.set(key, 1);
var after = wm.has(key);
before === false && after === true ? 1 : 0`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 1 { t.Errorf("got %v, want 1", r.Number()) }
}

func TestWeakSetBasic2(t *testing.T) {
	v := New()
	r, err := v.Run(`var ws = new WeakSet();
var obj = {};
ws.add(obj);
ws.has(obj)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Bool() != true { t.Errorf("got %v, want true", r.Bool()) }
}

func TestOptionalChainingNull(t *testing.T) {
	v := New()
	r, err := v.Run("var obj = null; obj?.foo")
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.IsNullOrUndefined() { t.Errorf("expected undefined, got %s", r.String()) }
}

func TestOptionalChainingUndefined(t *testing.T) {
	v := New()
	r, err := v.Run("var obj = undefined; obj?.foo")
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.IsNullOrUndefined() { t.Errorf("expected undefined, got %s", r.String()) }
}

func TestOptionalChainingValue(t *testing.T) {
	v := New()
	r, err := v.Run("var obj = {foo: 'bar'}; obj?.foo")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "bar" { t.Errorf("got %q, want %q", r.String(), "bar") }
}

func TestOptionalChainingMethod(t *testing.T) {
	v := New()
	r, err := v.Run("var obj = null; obj?.toString()")
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.IsNullOrUndefined() { t.Errorf("expected undefined, got %s", r.String()) }
}

func TestOptionalChainingMethodValue(t *testing.T) {
	v := New()
	r, err := v.Run("var obj = {greet: function() { return 'hello' }}; obj?.greet()")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "hello" { t.Errorf("got %q, want %q", r.String(), "hello") }
}

func TestOptionalChainingDeep(t *testing.T) {
	v := New()
	r, err := v.Run("var obj = {a: {b: {c: 42}}}; obj?.a?.b?.c")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 42 { t.Errorf("got %v, want 42", r.Number()) }
}

func TestOptionalChainingNullInChain(t *testing.T) {
	v := New()
	r, err := v.Run("var obj = {a: null}; obj?.a?.b")
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.IsNullOrUndefined() { t.Errorf("expected undefined, got %s", r.String()) }
}

func TestNullishCoalescingWithNull(t *testing.T) {
	v := New()
	r, err := v.Run("var x = null; x ?? 'default'")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "default" { t.Errorf("got %q, want %q", r.String(), "default") }
}

func TestNullishCoalescingWithZero(t *testing.T) {
	v := New()
	r, err := v.Run("var x = 0; x ?? 'default'")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 0 { t.Errorf("got %v, want 0", r.Number()) }
}

func TestNullishCoalescingWithEmptyString(t *testing.T) {
	v := New()
	r, err := v.Run("var x = ''; x ?? 'default'")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "" { t.Errorf("got %q, want empty string", r.String()) }
}

func TestSpreadObject(t *testing.T) {
	v := New()
	r, err := v.Run("var a = {x: 1, y: 2}; var b = {...a, z: 3}; b.x + b.y + b.z")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 6 { t.Errorf("got %v, want 6", r.Number()) }
}

func TestSpreadObjectOverride(t *testing.T) {
	v := New()
	r, err := v.Run("var a = {x: 1}; var b = {...a, x: 2}; b.x")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 2 { t.Errorf("got %v, want 2", r.Number()) }
}

func TestNumericSeparator(t *testing.T) {
	v := New()
	r, err := v.Run("1_000_000")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 1000000 { t.Errorf("got %v, want 1000000", r.Number()) }
}

func TestNumericSeparatorHex(t *testing.T) {
	v := New()
	r, err := v.Run("0xFF_FF")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 65535 { t.Errorf("got %v, want 65535", r.Number()) }
}

func TestNumericSeparatorBinary(t *testing.T) {
	v := New()
	r, err := v.Run("0b1010_1010")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 170 { t.Errorf("got %v, want 170", r.Number()) }
}

func TestNumericSeparatorDecimal(t *testing.T) {
	v := New()
	r, err := v.Run("1_000.5")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 1000.5 { t.Errorf("got %v, want 1000.5", r.Number()) }
}


func TestNumericSeparatorFloat(t *testing.T) {
	v := New()
	r, err := v.Run("1_000.5")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 1000.5 { t.Errorf("got %v, want 1000.5", r.Number()) }
}

func TestForOfArrayDestructuring(t *testing.T) {
	v := New()
	r, err := v.Run(`
		var pairs = [[1, 'a'], [2, 'b'], [3, 'c']];
		var result = '';
		for (var [num, letter] of pairs) {
			result += num + letter;
		}
		result
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "1a2b3c" { t.Errorf("got %q, want %q", r.String(), "1a2b3c") }
}

func TestForOfObjectDestructuring(t *testing.T) {
	v := New()
	r, err := v.Run(`
		var items = [{x: 1, y: 2}, {x: 3, y: 4}];
		var sum = 0;
		for (var {x, y} of items) {
			sum += x + y;
		}
		sum
	`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 10 { t.Errorf("got %v, want 10", r.Number()) }
}

func TestForOfArrayDestructuringPairs(t *testing.T) {
	v := New()
	r, err := v.Run("var pairs = [[1,2],[3,4],[5,6]]; var sum = 0; for (var [a,b] of pairs) { sum += a + b }; sum")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 21 { t.Errorf("got %v, want 21", r.Number()) }
}

func TestForOfConst(t *testing.T) {
	v := New()
	r, err := v.Run("var arr = [10,20,30]; var sum = 0; for (const x of arr) { sum += x }; sum")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 60 { t.Errorf("got %v, want 60", r.Number()) }
}

func TestForOfLet(t *testing.T) {
	v := New()
	r, err := v.Run("var arr = [1,2,3]; var sum = 0; for (let x of arr) { sum += x }; sum")
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 6 { t.Errorf("got %v, want 6", r.Number()) }
}

func TestPromiseResolveVal(t *testing.T) {
	v := New()
	r, err := v.Run("Promise.resolve(42).then(function(val) { return val })")
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.IsObject() { t.Fatalf("expected object, got %d", r.Type()) }
	val, _ := r.Object().InternalData["__value__"].(value.Value)
	if val.Number() != 42 { t.Errorf("got %v, want 42", val.Number()) }
}

func TestPromiseChain(t *testing.T) {
	v := New()
	r, err := v.Run("Promise.resolve(1).then(function(v) { return v + 1 }).then(function(v) { return v * 2 })")
	if err != nil { t.Fatalf("error: %v", err) }
	val, _ := r.Object().InternalData["__value__"].(value.Value)
	if val.Number() != 4 { t.Errorf("got %v, want 4", val.Number()) }
}

func TestPromiseConstructor(t *testing.T) {
	v := New()
	r, err := v.Run("new Promise(function(resolve) { resolve(10) }).then(function(v) { return v })")
	if err != nil { t.Fatalf("error: %v", err) }
	val, _ := r.Object().InternalData["__value__"].(value.Value)
	if val.Number() != 10 { t.Errorf("got %v, want 10", val.Number()) }
}

func TestPromiseRejectCatch(t *testing.T) {
	v := New()
	r, err := v.Run("Promise.reject('error').catch(function(e) { return e })")
	if err != nil { t.Fatalf("error: %v", err) }
	val, _ := r.Object().InternalData["__value__"].(value.Value)
	if val.String() != "error" { t.Errorf("got %q, want %q", val.String(), "error") }
}

func TestPromiseAll(t *testing.T) {
	v := New()
	r, err := v.Run("Promise.all([Promise.resolve(1), Promise.resolve(2), Promise.resolve(3)]).then(function(arr) { return arr[0] + arr[1] + arr[2] })")
	if err != nil { t.Fatalf("error: %v", err) }
	val, _ := r.Object().InternalData["__value__"].(value.Value)
	if val.Number() != 6 { t.Errorf("got %v, want 6", val.Number()) }
}

func TestAsyncFunctionReturns(t *testing.T) {
	v := New()
	r, err := v.Run("async function foo() { return 42 }; foo()")
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.IsObject() { t.Fatalf("expected Promise object") }
	if r.Object().Class != "Promise" { t.Errorf("class=%s, want Promise", r.Object().Class) }
	val, _ := r.Object().InternalData["__value__"].(value.Value)
	if val.Number() != 42 { t.Errorf("got %v, want 42", val.Number()) }
}

func TestAsyncAwait(t *testing.T) {
	v := New()
	r, err := v.Run("async function bar() { return await Promise.resolve(10) }; bar()")
	if err != nil { t.Fatalf("error: %v", err) }
	val, _ := r.Object().InternalData["__value__"].(value.Value)
	if val.Number() != 10 { t.Errorf("got %v, want 10", val.Number()) }
}

func TestAsyncAwaitCalc(t *testing.T) {
	v := New()
	r, err := v.Run("async function baz() { var x = await Promise.resolve(5); return x * 2 }; baz()")
	if err != nil { t.Fatalf("error: %v", err) }
	val, _ := r.Object().InternalData["__value__"].(value.Value)
	if val.Number() != 10 { t.Errorf("got %v, want 10", val.Number()) }
}

func TestAsyncAwaitExpression(t *testing.T) {
	v := New()
	r, err := v.Run("async function qux() { return await Promise.resolve(5) * 2 }; qux()")
	if err != nil { t.Fatalf("error: %v", err) }
	val, _ := r.Object().InternalData["__value__"].(value.Value)
	if val.Number() != 10 { t.Errorf("got %v, want 10", val.Number()) }
}

func TestAsyncArrowSimple(t *testing.T) {
	v := New()
	r, err := v.Run("async () => 42")
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.IsFunction() { t.Errorf("expected function, got %v", r.Type()) }
}

func TestAsyncArrowCall(t *testing.T) {
	v := New()
	r, err := v.Run("(async () => 42)()")
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.IsObject() { t.Errorf("expected object (Promise), got %v", r.Type()) }
}

func TestAsyncArrowWithParam(t *testing.T) {
	v := New()
	r, err := v.Run("async (x) => x + 1")
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.IsFunction() { t.Errorf("expected function, got %v", r.Type()) }
}

func TestAsyncArrowFunction(t *testing.T) {
	v := New()
	r, err := v.Run(`(async () => 42)()`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.IsObject() { t.Fatalf("expected Promise object, got %v", r.Type()) }
	obj := r.Object()
	if obj.Class != "Promise" { t.Errorf("expected Promise class, got %s", obj.Class) }
	state := obj.InternalData["__state__"]
	if state != "fulfilled" { t.Errorf("expected fulfilled, got %v", state) }
}

func TestAsyncArrowWithAwait(t *testing.T) {
	v := New()
	r, err := v.Run(`(async () => await Promise.resolve(10))()`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.IsObject() { t.Fatalf("expected Promise object, got %v", r.Type()) }
	obj := r.Object()
	state := obj.InternalData["__state__"]
	if state != "fulfilled" { t.Errorf("expected fulfilled, got %v", state) }
	val, ok := obj.InternalData["__value__"].(value.Value)
	if !ok { t.Fatalf("expected value.Value, got %T", obj.InternalData["__value__"]) }
	if val.Number() != 10 { t.Errorf("expected 10, got %v", val.Number()) }
}

func TestPromiseRace(t *testing.T) {
	v := New()
	r, err := v.Run("Promise.race([Promise.resolve(1), Promise.resolve(2)]).then(function(v) { return v })")
	if err != nil { t.Fatalf("error: %v", err) }
	_ = r // Promise result
}

func TestPromiseAllSettled(t *testing.T) {
	v := New()
	r, err := v.Run("Promise.allSettled([Promise.resolve(1), Promise.reject('err')]).then(function(v) { return v.length })")
	if err != nil { t.Fatalf("error: %v", err) }
	_ = r
}


func TestAsyncAwaitRejection(t *testing.T) {
	v := New()
	r, err := v.Run("async function f() { try { await Promise.reject('err') } catch(e) { return e } }; f().then(function(v) { return v })")
	if err != nil { t.Fatalf("error: %v", err) }
	_ = r
}

func TestAsyncAwaitResolve(t *testing.T) {
	v := New()
	r, err := v.Run("async function f() { return await Promise.resolve(42) }; f().then(function(v) { return v })")
	if err != nil { t.Fatalf("error: %v", err) }
	_ = r
}

func TestGetterSetter(t *testing.T) {
	v := New()
	r, err := v.Run(`var o = {get x() { return 42 }}; o.x`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 42 { t.Errorf("got %v, want 42", r.Number()) }
}

func TestGetterSetterPair(t *testing.T) {
	v := New()
	r, err := v.Run(`var _v = 0; var o = {get v() { return _v }, set v(val) { _v = val * 2 }}; o.v = 5; o.v`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 10 { t.Errorf("got %v, want 10", r.Number()) }
}

func TestSetterOnly(t *testing.T) {
	v := New()
	r, err := v.Run(`var s = 0; var o = {set x(v) { s = v }}; o.x = 10; s`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 10 { t.Errorf("got %v, want 10", r.Number()) }
}

func TestRegexLiteral(t *testing.T) {
	v := New()
	r, err := v.Run(`/abc/.source`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.ToString() != "abc" { t.Errorf("got %v, want abc", r.ToString()) }
}

func TestRegexTest(t *testing.T) {
	v := New()
	r, err := v.Run(`/abc/.test("xabcx")`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.Bool() { t.Errorf("got %v, want true", r.Bool()) }
}

func TestStringMatch(t *testing.T) {
	v := New()
	r, err := v.Run(`"hello world".match(/world/)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.IsObject() || !r.Object().IsArray { t.Fatalf("expected array, got %v", r.Type()) }
	if len(r.Object().ArrayData) < 1 { t.Fatalf("expected at least 1 match") }
	if r.Object().ArrayData[0].ToString() != "world" { t.Errorf("got %v, want world", r.Object().ArrayData[0].ToString()) }
}

func TestStringSearch(t *testing.T) {
	v := New()
	r, err := v.Run(`"hello world".search(/world/)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 6 { t.Errorf("got %v, want 6", r.Number()) }
}

func TestDivisionNotRegex(t *testing.T) {
	v := New()
	r, err := v.Run(`20 / 4`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 5 { t.Errorf("got %v, want 5", r.Number()) }
}


func TestClassMethod(t *testing.T) {
	v := New()
	result, err := v.Run("class A{m(){return 1}}; new A().m()")
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Type() != value.TypeNumber || result.Number() != 1 {
		t.Errorf("expected 1, got %v", result)
	}
}

func TestClassConstructor(t *testing.T) {
	v := New()
	result, err := v.Run("class A{constructor(){this.x=42}; getX(){return this.x}}; new A().getX()")
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Type() != value.TypeNumber || result.Number() != 42 {
		t.Errorf("expected 42, got %v", result)
	}
}

func TestClassStaticMethod(t *testing.T) {
	v := New()
	result, err := v.Run("class C{static method(){return 42}}; C.method()")
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Type() != value.TypeNumber || result.Number() != 42 {
		t.Errorf("expected 42, got %v", result)
	}
}

func TestClassExtendsNoOverride(t *testing.T) {
	v := New()
	result, err := v.Run("class A{m(){return 1}}; class B extends A{}; new B().m()")
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Type() != value.TypeNumber || result.Number() != 1 {
		t.Errorf("expected 1, got %v", result)
	}
}

func TestClassExtendsOverride(t *testing.T) {
	v := New()
	result, err := v.Run("class A{m(){return 1}}; class B extends A{m(){return 2}}; new B().m()")
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Type() != value.TypeNumber || result.Number() != 2 {
		t.Errorf("expected 2, got %v", result)
	}
}

func TestClassGetter(t *testing.T) {
	v := New()
	result, err := v.Run("class A{get x(){return 42}}; new A().x")
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Type() != value.TypeNumber || result.Number() != 42 {
		t.Errorf("expected 42, got %v", result)
	}
}

func TestClassSetter(t *testing.T) {
	v := New()
	result, err := v.Run("class A{set x(v){this._x=v}; get x(){return this._x}}; var a=new A(); a.x=10; a.x")
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Type() != value.TypeNumber || result.Number() != 10 {
		t.Errorf("expected 10, got %v", result)
	}
}

func TestClassThisBinding(t *testing.T) {
	v := New()
	result, err := v.Run("class A{constructor(){this.val=10}; getVal(){return this.val}}; new A().getVal()")
	if err != nil { t.Fatalf("error: %v", err) }
	if result.Type() != value.TypeNumber || result.Number() != 10 {
		t.Errorf("expected 10, got %v", result)
	}
}


func TestClassSetterWithMultiplication(t *testing.T) {
	v := New()
	r, err := v.Run(`class A{set x(v){this._x=v*2}; get x(){return this._x}}; var a=new A(); a.x=5; a.x`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 10 { t.Errorf("got %v, want 10", r.Number()) }
}

func TestClassEmptySetter(t *testing.T) {
	v := New()
	r, err := v.Run(`class A{set x(v){}}; var a=new A(); a.x=10; 1`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 1 { t.Errorf("got %v, want 1", r.Number()) }
}

func TestClassGetterSetterChain(t *testing.T) {
	v := New()
	r, err := v.Run(`class Temperature{constructor(c){this._c=c}; get fahrenheit(){return this._c*9/5+32}; set fahrenheit(f){this._c=(f-32)*5/9}; get celsius(){return this._c}}; var t=new Temperature(0); t.fahrenheit=212; t.celsius`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 100 { t.Errorf("got %v, want 100", r.Number()) }
}

func TestClassSuperMethod(t *testing.T) {
	v := New()
	r, err := v.Run(`class A{m(){return 1}}; class B extends A{m(){return super.m()+1}}; new B().m()`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 2 { t.Errorf("got %v, want 2", r.Number()) }
}

func TestClassSuperMethodNoOverride(t *testing.T) {
	v := New()
	r, err := v.Run(`class A{m(){return 42}}; class B extends A{}; new B().m()`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 42 { t.Errorf("got %v, want 42", r.Number()) }
}


func TestGeneratorMultiple(t *testing.T) {
	v := New()
	r, err := v.Run(`function* g(){yield 1; yield 2}; var i=g(); i.next().value + i.next().value`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 3 { t.Errorf("got %v, want 3", r.Number()) }
}



func TestPromiseNew(t *testing.T) {
	// A .then() reaction is a microtask: it must NOT run during the synchronous
	// part of the script, so reading `result` right after .then() still yields
	// undefined (V8 does the same). The queue is drained when Run returns, so a
	// second Run sees the settled value.
	v := New()
	r, err := v.Run(`var result; new Promise((resolve,reject)=>{resolve(99)}).then(v=>{result=v}); result`)
	if err != nil { t.Fatalf("error: %v", err) }
	if !r.IsUndefined() {
		t.Errorf("synchronous read: got %v, want undefined (reactions are microtasks)", r.String())
	}
	r2, err := v.Run(`result`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r2.Number() != 99 { t.Errorf("after microtask drain: got %v, want 99", r2.Number()) }
}


// Async/await + function hoisting regression tests (framepool session).
func TestMutualRecursionHoisting(t *testing.T) {
	v := New()
	r, err := v.Run(`function isEven(n){ return n===0 ? true : isOdd(n-1) }
		function isOdd(n){ return n===0 ? false : isEven(n-1) } isEven(10)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "true" { t.Errorf("got %v, want true", r.String()) }
}

func TestClosureFramePool(t *testing.T) {
	v := New()
	r, err := v.Run(`function mk(){ var c=0; return function(){ c++; return c } }
		var a=mk(), b=mk(); a(); a(); a(); b()`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 1 { t.Errorf("got %v, want 1", r.Number()) }
}

func TestDeepCallChain(t *testing.T) {
	v := New()
	r, err := v.Run(`function c(x){return x*3} function b(x){ return c(x+1) } function a(y){ return b(y+1) } a(0)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 6 { t.Errorf("got %v, want 6", r.Number()) }
}

func TestAsyncFunctionExpression(t *testing.T) {
	v := New()
	r, err := v.Run(`var f = async function(){ return 1 }; typeof f()`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "object" { t.Errorf("got %v, want object", r.String()) }
}

func TestAwaitNonPromise(t *testing.T) {
	v := New()
	r, err := v.Run(`var o="none"; async function f(){ var x = await 5; o = "v"+x } f(); o`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "v5" { t.Errorf("got %v, want v5", r.String()) }
}

func TestAwaitPromise(t *testing.T) {
	v := New()
	r, err := v.Run(`var o="none"; async function f(){ var x = await Promise.resolve(9); o = "v"+x } f(); o`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "v9" { t.Errorf("got %v, want v9", r.String()) }
}


// TestFunctionHoistingMutualRecursion verifies that top-level function
// declarations are bound before any statement runs, so mutually recursive
// functions can call each other regardless of declaration order.
func TestFunctionHoistingMutualRecursion(t *testing.T) {
	v := New()
	r, err := v.Run(`function isEven(n){ return n===0 ? true : isOdd(n-1) }
		function isOdd(n){ return n===0 ? false : isEven(n-1) }
		isEven(10) ? "even" : "odd"`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "even" { t.Errorf("got %q, want \"even\"", r.String()) }

	v2 := New()
	r2, err := v2.Run(`function a(x){ return b(x)+1 }
		function b(x){ return x*2 }
		a(5)`)
	if err != nil { t.Fatalf("forward ref error: %v", err) }
	if r2.Number() != 11 { t.Errorf("forward ref got %v, want 11", r2.Number()) }
}


// TestClosureAcrossRepeatedCalls guards the frame pool: reusing interpreter
// frames must not leak locals between calls or break captured boxes.
func TestClosureAcrossPooledFrames(t *testing.T) {
	v := New()
	r, err := v.Run(`function mk(){ var c=0; return function(){ c++; return c } }
		var a=mk(), b=mk(); a(); a(); a(); var x=a(); x + "," + b()`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.String() != "4,1" { t.Errorf("got %q, want \"4,1\"", r.String()) }
}

// TestRecursionLocalIsolation guards the frame pool: recursive calls must not
// clobber the caller's locals.
func TestRecursionPooledFrameIsolation(t *testing.T) {
	v := New()
	r, err := v.Run(`function f(n){ var x = n*2; if(n>0){ f(n-1) } return x } f(3)`)
	if err != nil { t.Fatalf("error: %v", err) }
	if r.Number() != 6 { t.Errorf("got %v, want 6", r.Number()) }
}

// --- Regression tests for the call-frame stack discipline fixes ---

func TestCallWithArguments(t *testing.T) {
	v := New()
	r, err := v.Run(`function add(a,b){ return a+b } add(2,3)`)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if r.Number() != 5 {
		t.Errorf("got %v, want 5", r.Number())
	}
}

func TestCallArgumentsNotSwapped(t *testing.T) {
	v := New()
	r, err := v.Run(`function sub(a,b){ return a-b } sub(10,4)`)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if r.Number() != 6 {
		t.Errorf("got %v, want 6", r.Number())
	}
}

func TestRecursionKeepsLeftOperand(t *testing.T) {
	cases := []struct {
		src  string
		want float64
	}{
		{`function f(n){ return n<=1?1:n*f(n-1) } f(6)`, 720},
		{`function f(n){ return n<2?n:f(n-1)+f(n-2) } f(10)`, 55},
		{`function f(n){ return n<=0?0:n+f(n-1) } f(100)`, 5050},
	}
	for _, c := range cases {
		v := New()
		r, err := v.Run(c.src)
		if err != nil {
			t.Fatalf("error: %v", err)
		}
		if r.Number() != c.want {
			t.Errorf("%s => got %v, want %v", c.src, r.Number(), c.want)
		}
	}
}

func TestClosureCallKeepsLeftOperand(t *testing.T) {
	// A call whose callee is a closure with upvalues must not clobber values
	// the caller already pushed for the surrounding expression.
	v := New()
	r, err := v.Run(`
		function mk(){ var c=0; return function(){ c++; return c } }
		var a=mk(), b=mk();
		a(); a(); a();
		var x=a();
		x + "," + b()
	`)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if r.String() != "4,1" {
		t.Errorf("got %q, want \"4,1\"", r.String())
	}
}

func TestUpdateOnObjectAndArrayElement(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{`var o={n:0}; o.n++; o.n`, "1"},
		{`var o={n:0}; o["n"]++; o["n"]`, "1"},
		{`var a=[0]; a[0]++; a[0]`, "1"},
		{`var a=[5]; a[0]--; a[0]`, "4"},
		{`var a=[0]; a[0]++ + a[0]++`, "1"},
	}
	for _, c := range cases {
		v := New()
		r, err := v.Run(c.src)
		if err != nil {
			t.Fatalf("%s error: %v", c.src, err)
		}
		if r.String() != c.want {
			t.Errorf("%s => got %q, want %q", c.src, r.String(), c.want)
		}
	}
}

func TestExpressionStatementDoesNotLeakStack(t *testing.T) {
	cases := []struct {
		src  string
		want float64
	}{
		{`var n=0; function inc(){ n=n+1; return n } inc()+inc()+inc()+inc()`, 10},
		{`var n=0; function inc(){ n=n+1; return n } 2*inc()`, 2},
		{`var n=0; function inc(){ n=n+1; return n } 5+inc()`, 6},
		{`function inc2(){ var n=3; n=n+1; return n } inc2()+inc2()`, 8},
	}
	for _, c := range cases {
		v := New()
		r, err := v.Run(c.src)
		if err != nil {
			t.Fatalf("%s error: %v", c.src, err)
		}
		if r.Number() != c.want {
			t.Errorf("%s => got %v, want %v", c.src, r.Number(), c.want)
		}
	}
}

func TestMethodCallKeepsThisAndLeftOperand(t *testing.T) {
	v := New()
	r, err := v.Run(`
		var o = { n: 2, f: function(x){ return this.n * x } };
		var t = 10;
		t + "," + o.f(3)
	`)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if r.String() != "10,6" {
		t.Errorf("got %q, want \"10,6\"", r.String())
	}
}
