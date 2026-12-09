package module

import (
	"testing"

	"github.com/samaidev/samengine/pkg/vm"
)

func TestESMSimpleExport(t *testing.T) {
	modules := map[string]string{
		"main.js": "export var x = 42;",
	}
	resolver := NewInMemoryResolver(modules)
	v := vm.New()
	sys := NewSystem(resolver, v)
	v.SetModuleSystem(sys)

	mod, err := sys.LoadModule("main.js", ".")
	if err != nil {
		t.Fatalf("LoadModule error: %v", err)
	}
	x, ok := mod.Namespace.Get("x")
	if !ok {
		t.Fatal("export x not found")
	}
	if x.Number() != 42 {
		t.Errorf("got %v, want 42", x.Number())
	}
}

func TestESMDefaultExport(t *testing.T) {
	modules := map[string]string{
		"main.js": "export default 99;",
	}
	resolver := NewInMemoryResolver(modules)
	v := vm.New()
	sys := NewSystem(resolver, v)
	v.SetModuleSystem(sys)

	mod, err := sys.LoadModule("main.js", ".")
	if err != nil {
		t.Fatalf("LoadModule error: %v", err)
	}
	def, ok := mod.Namespace.Get("default")
	if !ok {
		t.Fatal("default export not found")
	}
	if def.Number() != 99 {
		t.Errorf("got %v, want 99", def.Number())
	}
}

func TestESMImportNamed(t *testing.T) {
	modules := map[string]string{
		"main.js": "import { x } from \"dep.js\"; export var result = x + 8;",
		"dep.js":  "export var x = 100;",
	}
	resolver := NewInMemoryResolver(modules)
	v := vm.New()
	sys := NewSystem(resolver, v)
	v.SetModuleSystem(sys)

	mod, err := sys.LoadModule("main.js", ".")
	if err != nil {
		t.Fatalf("LoadModule error: %v", err)
	}
	result, ok := mod.Namespace.Get("result")
	if !ok {
		t.Fatal("export result not found")
	}
	if result.Number() != 108 {
		t.Errorf("got %v, want 108", result.Number())
	}
}

func TestESMImportDefault(t *testing.T) {
	modules := map[string]string{
		"main.js": "import foo from \"dep.js\"; export var result = foo * 2;",
		"dep.js":  "export default 21;",
	}
	resolver := NewInMemoryResolver(modules)
	v := vm.New()
	sys := NewSystem(resolver, v)
	v.SetModuleSystem(sys)

	mod, err := sys.LoadModule("main.js", ".")
	if err != nil {
		t.Fatalf("LoadModule error: %v", err)
	}
	result, ok := mod.Namespace.Get("result")
	if !ok {
		t.Fatal("export result not found")
	}
	if result.Number() != 42 {
		t.Errorf("got %v, want 42", result.Number())
	}
}

func TestESMExportFunction(t *testing.T) {
	modules := map[string]string{
		"main.js": "export function add(a, b) { return a + b } export var result = add(3, 4);",
	}
	resolver := NewInMemoryResolver(modules)
	v := vm.New()
	sys := NewSystem(resolver, v)
	v.SetModuleSystem(sys)

	mod, err := sys.LoadModule("main.js", ".")
	if err != nil {
		t.Fatalf("LoadModule error: %v", err)
	}
	add, ok := mod.Namespace.Get("add")
	if !ok {
		t.Fatal("export add not found")
	}
	if !add.IsFunction() {
		t.Fatal("export add is not a function")
	}
	result, ok := mod.Namespace.Get("result")
	if !ok {
		t.Fatal("export result not found")
	}
	if result.Number() != 7 {
		t.Errorf("got %v, want 7", result.Number())
	}
}

func TestESMMultipleExports(t *testing.T) {
	modules := map[string]string{
		"main.js": "export var a = 1; export var b = 2; export var c = 3; export var sum = a + b + c;",
	}
	resolver := NewInMemoryResolver(modules)
	v := vm.New()
	sys := NewSystem(resolver, v)
	v.SetModuleSystem(sys)

	mod, err := sys.LoadModule("main.js", ".")
	if err != nil {
		t.Fatalf("LoadModule error: %v", err)
	}
	sum, ok := mod.Namespace.Get("sum")
	if !ok {
		t.Fatal("export sum not found")
	}
	if sum.Number() != 6 {
		t.Errorf("got %v, want 6", sum.Number())
	}
}

func TestESMModuleCaching(t *testing.T) {
	modules := map[string]string{
		"main.js": "import { x } from \"dep.js\"; import { y } from \"dep2.js\"; export var result = x + y;",
		"dep.js":  "export var x = 10;",
		"dep2.js": "import { x } from \"dep.js\"; export var y = x + 5;",
	}
	resolver := NewInMemoryResolver(modules)
	v := vm.New()
	sys := NewSystem(resolver, v)
	v.SetModuleSystem(sys)

	mod, err := sys.LoadModule("main.js", ".")
	if err != nil {
		t.Fatalf("LoadModule error: %v", err)
	}
	result, ok := mod.Namespace.Get("result")
	if !ok {
		t.Fatal("export result not found")
	}
	if result.Number() != 25 {
		t.Errorf("got %v, want 25", result.Number())
	}
}

func TestESMSideEffectOnlyImport(t *testing.T) {
	modules := map[string]string{
		"main.js": "import \"./dep.js\"; export var result = 42;",
		"dep.js":  "var dummy = 1;",
	}
	resolver := NewInMemoryResolver(modules)
	v := vm.New()
	sys := NewSystem(resolver, v)
	v.SetModuleSystem(sys)

	mod, err := sys.LoadModule("main.js", ".")
	if err != nil {
		t.Fatalf("LoadModule error: %v", err)
	}
	result, ok := mod.Namespace.Get("result")
	if !ok {
		t.Fatal("export result not found")
	}
	if result.Number() != 42 {
		t.Errorf("got %v, want 42", result.Number())
	}
}

func TestESMImportNamespace(t *testing.T) {
	modules := map[string]string{
		"main.js": "import * as ns from \"dep.js\"; export var result = ns.a + ns.b;",
		"dep.js":  "export var a = 10; export var b = 20;",
	}
	resolver := NewInMemoryResolver(modules)
	v := vm.New()
	sys := NewSystem(resolver, v)
	v.SetModuleSystem(sys)

	mod, err := sys.LoadModule("main.js", ".")
	if err != nil {
		t.Fatalf("LoadModule error: %v", err)
	}
	result, ok := mod.Namespace.Get("result")
	if !ok {
		t.Fatal("export result not found")
	}
	if result.Number() != 30 {
		t.Errorf("got %v, want 30", result.Number())
	}
}

func TestESMValueTypes(t *testing.T) {
	modules := map[string]string{
		"main.js": "export var num = 42; export var str = \"hello\"; export var bool = true; export var nul = null; export var undef = undefined;",
	}
	resolver := NewInMemoryResolver(modules)
	v := vm.New()
	sys := NewSystem(resolver, v)
	v.SetModuleSystem(sys)

	mod, err := sys.LoadModule("main.js", ".")
	if err != nil {
		t.Fatalf("LoadModule error: %v", err)
	}
	num, _ := mod.Namespace.Get("num")
	if num.Number() != 42 {
		t.Errorf("num: got %v, want 42", num.Number())
	}
	str, _ := mod.Namespace.Get("str")
	if str.String() != "hello" {
		t.Errorf("str: got %v, want hello", str.String())
	}
	b, _ := mod.Namespace.Get("bool")
	if !b.ToBoolean() {
		t.Errorf("bool: got %v, want true", b.ToBoolean())
	}
	nul, _ := mod.Namespace.Get("nul")
	if !nul.IsNull() {
		t.Errorf("nul: not null")
	}
	undef, _ := mod.Namespace.Get("undef")
	if !undef.IsUndefined() {
		t.Errorf("undef: not undefined")
	}
}
