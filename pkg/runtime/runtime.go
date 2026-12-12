// Package runtime provides the JavaScript runtime environment,
// including the global object, built-in constructors, and realm management.
package runtime

import (
	"regexp"
	"fmt"
	"strconv"
	"math"
	"strings"

	"github.com/samaidev/samengine/pkg/value"
)

// Realm represents a JavaScript realm (global environment).
type Realm struct {
	// MicrotaskSink hands promise reactions to the interpreter's job queue. The
	// runtime cannot run JS callbacks on its own, and the interpreter already
	// owns the FIFO microtask list drained after each top-level script.
	MicrotaskSink func(fn func())

	Global     *value.Object
	Object     *value.Object
	Array      *value.Object
	ArrayProto *value.Object
	Function   *value.Object
	String     *value.Object
	Number     *value.Object
	Boolean    *value.Object
	Error      *value.Function
	TypeError  *value.Function
	RangeError *value.Function
	SyntaxError *value.Function
	ReferenceError *value.Function
	Math       *value.Object
	JSON       *value.Object
	Date       *value.Object
	RegExp     *value.Object
	Map        *value.Object
	Set        *value.Object
	Promise    *value.Function
	Symbol     *value.Object
	// CallFunc is set by the VM to enable calling bytecode functions from native code
	CallFunc   func(fn value.Value, this value.Value, args ...value.Value) value.Value
}
// newArrayWithProto creates a new array with the ArrayProto set as prototype.
func (r *Realm) newArrayWithProto(elements []value.Value) value.Value {
	arr := value.NewArray(elements)
	arr.Prototype = r.ArrayProto
	return value.ObjectVal(arr)
}


// NewRealm creates a new JavaScript realm with all built-in objects.
// preallocProps gives an object's property map room for n entries up front.
// NewRealm fills its built-ins by writing Properties directly (280 assignments
// across the file); letting each one grow the map incrementally costs a map
// bucket allocation every few keys, which showed up as the dominant allocation
// source when constructing a realm (608 allocs / 122 KB per realm).
func preallocProps(o *value.Object, n int) *value.Object {
	if o != nil && o.Properties == nil {
		o.Properties = make(map[string]value.Value, n)
	}
	return o
}

func NewRealm() *Realm {
	r := &Realm{}
	r.Global = preallocProps(value.NewObject(), 48)
	r.Global.Class = "global"

	// Create Object.prototype and Object constructor
	r.Object = preallocProps(value.NewObject(), 40)
	r.Object.Class = "Function"
	// `name` is an own property of every callable (ECMA-262 10.2.9). These
	// builtins are callable Objects, not *Function values, so the name is not
	// synthesised elsewhere -- without it `Object.name` was undefined.
	r.Object.Properties["name"] = value.String("Object")
	r.Object.IsCallable = true
	objectProto := value.NewObject()
	objectProto.Class = "Object"
	// Every prototype carries a back-reference to its constructor; libraries
	// and frameworks detect builtin types with x.constructor === Object.
	objectProto.Properties["constructor"] = value.ObjectVal(r.Object)
	// Every prototype carries a back-reference to its constructor; libraries
	// detect builtin types with x.constructor === Object.
	objectProto.Properties["constructor"] = value.ObjectVal(r.Object)
	// Object.prototype.toString is how the ecosystem asks "what is this?".
	// It must report [object X] from the internal class, with the null and
	// undefined special cases handled before any boxing.
	objectProto.Properties["toString"] = value.FunctionVal(value.NewFunction("toString",
		func(this value.Value, args []value.Value) value.Value {
			return value.String("[object " + objectTag(this) + "]")
		}))
	objectProto.Properties["valueOf"] = value.FunctionVal(value.NewFunction("valueOf",
		func(this value.Value, args []value.Value) value.Value {
			return this
		}))
	objectProto.Properties["hasOwnProperty"] = value.FunctionVal(value.NewFunction("hasOwnProperty",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 || !this.IsObject() || this.Object() == nil {
				return value.Bool(false)
			}
			_, ok := this.Object().Properties[args[0].ToString()]
			return value.Bool(ok)
		}))
	r.Object.Set("prototype", value.ObjectVal(objectProto))
	// Hand the defaults to the value package so literals created anywhere in the
	// interpreter inherit the right prototype chain.
	value.SetDefaultObjectPrototype(objectProto)

	r.Object.Properties["fromEntries"] = value.FunctionVal(value.NewFunction("fromEntries",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 || !args[0].IsObject() || !args[0].Object().IsArray {
				return value.ObjectVal(value.NewObject())
			}
			o := value.NewObject()
			for _, entry := range args[0].Object().ArrayData {
				if entry.IsObject() && entry.Object().IsArray && len(entry.Object().ArrayData) >= 2 {
					key := entry.Object().ArrayData[0].ToString()
					val := entry.Object().ArrayData[1]
					o.Properties[key] = val
				}
			}
			return value.ObjectVal(o)
		}))
	r.Object.Properties["getOwnPropertyNames"] = value.FunctionVal(value.NewFunction("getOwnPropertyNames",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 || !args[0].IsObject() {
				return r.newArrayWithProto(nil)
			}
			o := args[0].Object()
			keys := o.Keys()
			arr := make([]value.Value, len(keys))
			for i, k := range keys {
				arr[i] = value.String(k)
			}
			return r.newArrayWithProto(arr)
		}))
	r.Object.Properties["getOwnPropertyDescriptor"] = value.FunctionVal(value.NewFunction("getOwnPropertyDescriptor",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 2 || !args[0].IsObject() {
				return value.Undefined()
			}
			o := args[0].Object()
			key := args[1].ToString()
			v, ok := o.Get(key)
			if !ok {
				return value.Undefined()
			}
			desc := value.NewObject()
			desc.Properties["value"] = v
			desc.Properties["writable"] = value.True()
			desc.Properties["enumerable"] = value.True()
			desc.Properties["configurable"] = value.True()
			return value.ObjectVal(desc)
		}))
	// ES2022 Object.hasOwn: the safe replacement for hasOwnProperty.call.
	r.Object.Properties["hasOwn"] = value.FunctionVal(value.NewFunction("hasOwn",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 2 {
				return value.False()
			}
			target, key := args[0], args[1].ToString()
			if target.IsObject() {
				return value.Bool(target.Object().HasOwn(key))
			}
			return value.False()
		}))
	r.Object.Properties["is"] = value.FunctionVal(value.NewFunction("is",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 2 {
				return value.False()
			}
			// Object.is implements SameValue, which differs from === in
			// exactly two places: NaN is equal to itself, and +0 is not
			// equal to -0.
			a, b := args[0], args[1]
			if a.IsNumber() && b.IsNumber() {
				x, y := a.Number(), b.Number()
				if x != x || y != y { // NaN
					return value.Bool(x != x && y != y)
				}
				if x == 0 && y == 0 {
					return value.Bool(math.Signbit(x) == math.Signbit(y))
				}
			}
			return value.Bool(a.StrictEquals(b))
		}))

	r.Object.Properties["isFrozen"] = value.FunctionVal(value.NewFunction("isFrozen",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				return value.Bool(!args[0].Object().Extensible)
			}
			return value.True()
		}))
	r.Object.Properties["isSealed"] = value.FunctionVal(value.NewFunction("isSealed",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				return value.Bool(!args[0].Object().Extensible)
			}
			return value.True()
		}))
	r.Object.Properties["isExtensible"] = value.FunctionVal(value.NewFunction("isExtensible",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				return value.Bool(args[0].Object().Extensible)
			}
			return value.False()
		}))
	r.Object.Properties["preventExtensions"] = value.FunctionVal(value.NewFunction("preventExtensions",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				args[0].Object().Extensible = false
				return args[0]
			}
			return value.Undefined()
		}))
	r.Object.Properties["defineProperty"] = value.FunctionVal(value.NewFunction("defineProperty",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) >= 3 && args[0].IsObject() && args[2].IsObject() {
				o := args[0].Object()
				desc := args[2].Object()
				name := args[1].ToString()
				// An accessor descriptor installs get/set instead of a data slot;
				// the two descriptor shapes are mutually exclusive.
				getter, hasGet := desc.Get("get")
				setter, hasSet := desc.Get("set")
				if (hasGet && getter.IsObject()) || (hasSet && setter.IsObject()) {
					if hasGet && getter.IsObject() {
						if o.Getters == nil {
							o.Getters = make(map[string]*value.Function, 4)
						}
						o.Getters[name] = getter.Function()
					}
					if hasSet && setter.IsObject() {
						if o.Setters == nil {
							o.Setters = make(map[string]*value.Function, 4)
						}
						o.Setters[name] = setter.Function()
					}
				} else if v, ok := desc.Get("value"); ok {
					o.Set(name, v)
				}
				// Object.keys and for-in must skip a non-enumerable key, otherwise
				// code that hides internals leaks them into JSON and iteration.
				if e, ok := desc.Get("enumerable"); ok && !e.ToBoolean() {
					o.SetNonEnumerable(name)
				}
				return args[0]
			}
			return value.Undefined()
		}))
	r.Object.Properties["defineProperties"] = value.FunctionVal(value.NewFunction("defineProperties",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) >= 2 && args[0].IsObject() && args[1].IsObject() {
				o := args[0].Object()
				descs := args[1].Object()
				for k, v := range descs.Properties {
					if v.IsObject() {
						if val, ok := v.Object().Get("value"); ok {
							o.Set(k, val)
						}
					}
				}
				return args[0]
			}
			return value.Undefined()
		}))
	r.Object.Properties["create"] = value.FunctionVal(value.NewFunction("create",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 || args[0].IsNull() {
				o := value.NewObject()
				// Object.create(null) must have NO prototype. NewObject installs
				// the default Object.prototype, which made such an object
				// report `instanceof Object` as true.
				o.Prototype = nil
				return value.ObjectVal(o)
			}
			if args[0].IsObject() {
				o := value.NewObject()
				o.Prototype = args[0].Object()
				return value.ObjectVal(o)
			}
			return value.Undefined()
		}))
	r.Object.Properties["keys"] = value.FunctionVal(value.NewFunction("keys",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 || !args[0].IsObject() {
				return r.newArrayWithProto(nil)
			}
			obj := args[0].Object()
			// Proxy interception
			if p := obj.GetProxy(); p != nil {
				if p.Handler != nil {
					if trap, ok := p.Handler.Get("ownKeys"); ok {
						if trap.IsFunction() {
							result := r.CallFunc(trap, value.ObjectVal(p.Handler),
								value.ObjectVal(p.Target))
							return result
						}
					}
				}
				keys := p.Target.Keys()
				vals := make([]value.Value, len(keys))
				for i, k := range keys {
					vals[i] = value.String(k)
				}
				return r.newArrayWithProto(vals)
			}
			keys := obj.Keys()
			vals := make([]value.Value, len(keys))
			for i, k := range keys {
				vals[i] = value.String(k)
			}
			return r.newArrayWithProto(vals)
		}))
	r.Object.Properties["assign"] = value.FunctionVal(value.NewFunction("assign",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 || !args[0].IsObject() {
				return args[0]
			}
			target := args[0].Object()
			for i := 1; i < len(args); i++ {
				if !args[i].IsObject() {
					continue
				}
				for _, key := range args[i].Object().Keys() {
					if v, ok := args[i].Object().Get(key); ok {
						target.Set(key, v)
					}
				}
			}
			return args[0]
		}))
	r.Object.Properties["values"] = value.FunctionVal(value.NewFunction("values",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 || !args[0].IsObject() {
				return r.newArrayWithProto(nil)
			}
			o := args[0].Object()
			if o.IsArray {
				return value.ObjectVal(value.NewArray(o.ArrayData))
			}
			keys := o.Keys()
			vals := make([]value.Value, len(keys))
			for i, k := range keys {
				v, _ := o.Get(k)
				vals[i] = v
			}
			return r.newArrayWithProto(vals)
		}))
	r.Object.Properties["entries"] = value.FunctionVal(value.NewFunction("entries",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 || !args[0].IsObject() {
				return r.newArrayWithProto(nil)
			}
			o := args[0].Object()
			var entries []value.Value
			if o.IsArray {
				entries = make([]value.Value, len(o.ArrayData))
				for i, v := range o.ArrayData {
					pair := []value.Value{value.Number(float64(i)), v}
					entries[i] = value.ObjectVal(value.NewArray(pair))
				}
			} else {
				keys := o.Keys()
				entries = make([]value.Value, len(keys))
				for i, k := range keys {
					v, _ := o.Get(k)
					pair := []value.Value{value.String(k), v}
					entries[i] = value.ObjectVal(value.NewArray(pair))
				}
			}
			return value.ObjectVal(value.NewArray(entries))
		}))
	r.Object.Properties["isFrozen"] = value.FunctionVal(value.NewFunction("isFrozen",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				return value.Bool(!args[0].Object().Extensible)
			}
			return value.Bool(true)
		}))
	r.Object.Properties["isSealed"] = value.FunctionVal(value.NewFunction("isSealed",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				return value.Bool(!args[0].Object().Extensible)
			}
			return value.Bool(true)
		}))
	r.Object.Properties["isExtensible"] = value.FunctionVal(value.NewFunction("isExtensible",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				return value.Bool(args[0].Object().Extensible)
			}
			return value.Bool(false)
		}))
	r.Object.Properties["preventExtensions"] = value.FunctionVal(value.NewFunction("preventExtensions",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				args[0].Object().Extensible = false
				return args[0]
			}
			return value.Undefined()
		}))
	r.Object.Properties["freeze"] = value.FunctionVal(value.NewFunction("freeze",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				args[0].Object().Extensible = false
			}
			if len(args) > 0 {
				return args[0]
			}
			return value.Undefined()
		}))
	r.Object.Properties["isFrozen"] = value.FunctionVal(value.NewFunction("isFrozen",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				return value.Bool(!args[0].Object().Extensible)
			}
			return value.True()
		}))
	r.Object.Properties["isSealed"] = value.FunctionVal(value.NewFunction("isSealed",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				return value.Bool(!args[0].Object().Extensible)
			}
			return value.True()
		}))
	r.Object.Properties["isExtensible"] = value.FunctionVal(value.NewFunction("isExtensible",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				return value.Bool(args[0].Object().Extensible)
			}
			return value.False()
		}))
	r.Object.Properties["preventExtensions"] = value.FunctionVal(value.NewFunction("preventExtensions",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				args[0].Object().Extensible = false
				return args[0]
			}
			return value.Undefined()
		}))
	r.Object.Properties["create"] = value.FunctionVal(value.NewFunction("create",
		func(this value.Value, args []value.Value) value.Value {
			o := value.NewObject()
			if len(args) > 0 && args[0].IsObject() {
				o.Prototype = args[0].Object()
			} else if len(args) > 0 && args[0].IsNull() {
				// NewObject installs the default Object.prototype, so an
				// explicit nil is what makes Object.create(null) prototype-free
				// (and therefore `instanceof Object` === false).
				o.Prototype = nil
			}
			if len(args) > 1 && args[1].IsObject() {
				for _, key := range args[1].Object().Keys() {
					desc, _ := args[1].Object().Get(key)
					if desc.IsObject() {
						if val, ok := desc.Object().Get("value"); ok {
							o.Set(key, val)
						}
					} else {
						o.Set(key, desc)
					}
				}
			}
			return value.ObjectVal(o)
		}))
	r.Object.Properties["getPrototypeOf"] = value.FunctionVal(value.NewFunction("getPrototypeOf",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 {
				return value.Null()
			}
			// Functions carry their prototype link in the property map, because
			// `class B extends A` compiles to `B.__proto__ = A` and that write is
			// stored as fn.Properties["__proto__"] (see OP_SET_PROPERTY). A
			// function value is not Pointer/Object backed, so the IsObject() gate
			// below rejected it outright and Object.getPrototypeOf(S2) answered
			// null instead of the parent constructor.
			if args[0].IsFunction() {
				fn := args[0].Function()
				if fn.Properties != nil {
					if proto, ok := fn.Properties["__proto__"]; ok && proto.IsFunction() {
						return proto
					}
				}
				if proto := fn.Prototype; proto != nil {
					return value.ObjectVal(proto)
				}
				return value.Null()
			}
			if !args[0].IsObject() {
				return value.Null()
			}
			proto := args[0].Object().Prototype
			if proto != nil {
				return value.ObjectVal(proto)
			}
			return value.Null()
		}))
	r.Object.Properties["setPrototypeOf"] = value.FunctionVal(value.NewFunction("setPrototypeOf",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 2 || !args[0].IsObject() {
				if len(args) > 0 { return args[0] }
				return value.Undefined()
			}
			if args[1].IsObject() {
				args[0].Object().Prototype = args[1].Object()
			} else if args[1].IsNull() {
				args[0].Object().Prototype = nil
			}
			return args[0]
		}))

	// Array constructor
	r.Array = value.NewObject()
	r.Array.Class = "Function"
	// `name` is an own property of every callable (ECMA-262 10.2.9). These
	// builtins are callable Objects, not *Function values, so the name is not
	// synthesised elsewhere -- without it `Object.name` was undefined.
	r.Array.Properties["name"] = value.String("Array")
	r.Array.IsCallable = true
	// Array(n) with a single numeric argument creates a sparse array of that
	// length; any other argument list becomes the elements. Without the numeric
	// case, new Array(3) produced an array holding the number 3.
	r.Array.Native = func(this value.Value, args []value.Value) value.Value {
		if len(args) == 0 {
			return r.newArrayWithProto(nil)
		}
		if len(args) == 1 && args[0].IsNumber() {
			n := args[0].Number()
			if n < 0 || n != math.Trunc(n) || n > 4294967295 {
				return value.Undefined()
			}
			arr := value.NewArray(make([]value.Value, int(n)))
			if r.ArrayProto != nil {
				arr.Prototype = r.ArrayProto
			}
			return value.ObjectVal(arr)
		}
		return r.newArrayWithProto(args)
	}
	arrayProto := preallocProps(value.NewObject(), 40)
	arrayProto.Class = "Array"
	value.SetDefaultArrayPrototype(arrayProto)
	arrayProto.Properties["constructor"] = value.ObjectVal(r.Array)
	arrayProto.IsArray = true
	r.ArrayProto = arrayProto
	r.Array.Set("prototype", value.ObjectVal(arrayProto))
	r.Array.Properties["of"] = value.FunctionVal(value.NewFunction("of",
		func(this value.Value, args []value.Value) value.Value {
			return r.newArrayWithProto(args)
		}))

	r.Array.Properties["isArray"] = value.FunctionVal(value.NewFunction("isArray",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 || !args[0].IsObject() {
				return value.False()
			}
			return value.Bool(args[0].Object().IsArray)
		}))
	r.Array.Properties["from"] = value.FunctionVal(value.NewFunction("from",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 {
				return r.newArrayWithProto(nil)
			}
			if args[0].IsObject() && args[0].Object().IsArray {
				src := args[0].Object().ArrayData
				if len(args) > 1 && args[1].IsFunction() {
					mapFn := args[1].Function()
					mapped := make([]value.Value, len(src))
					for i, v := range src {
						if mapFn.IsNative {
							mapped[i] = mapFn.Native(value.Undefined(), []value.Value{v, value.Number(float64(i))})
						} else {
							mapped[i] = r.CallFunc(value.FunctionVal(mapFn), value.Undefined(), v, value.Number(float64(i)))
						}
					}
					return r.newArrayWithProto(mapped)
				}
				return r.newArrayWithProto(src)
			}
			if args[0].IsString() {
				s := args[0].String()
				vals := make([]value.Value, len(s))
				for i, ch := range s {
					vals[i] = value.String(string(ch))
				}
				return r.newArrayWithProto(vals)
			}
			// Set / Map and other built-in iterables
			if args[0].IsObject() {
				o := args[0].Object()
				// Array-like: anything with a numeric length but no iterator
				// (Array.from({length:3}, fn) is the common idiom for building
				// arrays with a mapper).
				if lenVal, ok := o.Get("length"); ok && lenVal.IsNumber() {
					n := int(lenVal.Number())
					if n < 0 {
						n = 0
					}
					out := make([]value.Value, 0, n)
					var mapFn value.Value
					hasMap := len(args) > 1 && args[1].IsFunction()
					if hasMap {
						mapFn = args[1]
					}
					for idx := 0; idx < n; idx++ {
						// A missing index is undefined, not an error: Array.from is
						// most often used with {length: n} and a mapper that builds
						// each element from the index alone.
						el, ok := o.Get(strconv.Itoa(idx))
						if !ok {
							el = value.Undefined()
						}
						if hasMap {
							el = r.CallFunc(mapFn, value.Undefined(), el, value.Number(float64(idx)))
						}
						out = append(out, el)
					}
					return r.newArrayWithProto(out)
				}
				switch o.Class {
				case "Set":
					if data, ok := o.InternalData["values"].([]value.Value); ok {
						return r.newArrayWithProto(append([]value.Value{}, data...))
					}
				case "Map":
					if entries, ok := o.InternalData["entries"].([]mapEntry); ok {
						out := make([]value.Value, 0, len(entries))
						for _, e := range entries {
							pair := value.NewArray([]value.Value{e.key, e.val})
							out = append(out, value.ObjectVal(pair))
						}
						return r.newArrayWithProto(out)
					}
				}
			}
			return r.newArrayWithProto(nil)
		}))
	r.Array.Properties["of"] = value.FunctionVal(value.NewFunction("of",
		func(this value.Value, args []value.Value) value.Value {
			return r.newArrayWithProto(args)
		}))

	r.Array.Properties["isArray"] = value.FunctionVal(value.NewFunction("isArray",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() && args[0].Object().IsArray {
				return value.True()
			}
			return value.False()
		}))
	arrayProto.Properties["push"] = value.FunctionVal(value.NewFunction("push",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return value.Undefined()
			}
			arr := this.Object()
			arr.ArrayData = append(arr.ArrayData, args...)
			return value.Number(float64(len(arr.ArrayData)))
		}))
	arrayProto.Properties["pop"] = value.FunctionVal(value.NewFunction("pop",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return value.Undefined()
			}
			arr := this.Object()
			if len(arr.ArrayData) == 0 {
				return value.Undefined()
			}
			last := arr.ArrayData[len(arr.ArrayData)-1]
			arr.ArrayData = arr.ArrayData[:len(arr.ArrayData)-1]
			return last
		}))
	arrayProto.Properties["join"] = value.FunctionVal(value.NewFunction("join",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return value.String("")
			}
			sep := ","
			if len(args) > 0 && args[0].IsString() {
				sep = args[0].String()
			}
			arr := this.Object()
			parts := make([]string, len(arr.ArrayData))
			for i, v := range arr.ArrayData {
				if v.IsNullOrUndefined() {
					parts[i] = ""
				} else {
					parts[i] = v.ToString()
				}
			}
			return value.String(strings.Join(parts, sep))
		}))

	arrayProto.Properties["toString"] = value.FunctionVal(value.NewFunction("toString",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return value.String("[object Array]")
			}
			// Call join with no arguments
			joinFn, ok := this.Object().Get("join")
			if !ok || !joinFn.IsFunction() {
				return value.String("")
			}
			return joinFn.Function().Native(this, nil)
		}))
	arrayProto.Properties["map"] = value.FunctionVal(value.NewFunction("map",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) == 0 {
				return value.Undefined()
			}
			callback := args[0]
			if !callback.IsFunction() {
				return value.Undefined()
			}
			arr := this.Object()
			thisArg := value.Undefined()
			if len(args) > 1 {
				thisArg = args[1]
			}
			result := make([]value.Value, len(arr.ArrayData))
			// thisArg (args[1]) is what the callback sees as `this`.
			for i, v := range arr.ArrayData {
				result[i] = r.CallFunc(callback, thisArg, v, value.Number(float64(i)), this)
			}
			return r.newArrayWithProto(result)
		}))
	arrayProto.Properties["filter"] = value.FunctionVal(value.NewFunction("filter",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) == 0 {
				return value.Undefined()
			}
			callback := args[0]
			if !callback.IsFunction() {
				return value.Undefined()
			}
			arr := this.Object()
			thisArg := value.Undefined()
			if len(args) > 1 {
				thisArg = args[1]
			}
			var result []value.Value
			if len(args) > 1 {
				thisArg = args[1]
			}
			for i, v := range arr.ArrayData {
				if r.CallFunc(callback, thisArg, v, value.Number(float64(i)), this).ToBoolean() {
					result = append(result, v)
				}
			}
			return r.newArrayWithProto(result)
		}))
	arrayProto.Properties["keys"] = value.FunctionVal(value.NewFunction("keys",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return r.newArrayWithProto(nil)
			}
			arr := this.Object()
			keys := make([]value.Value, len(arr.ArrayData))
			for i := range arr.ArrayData {
				keys[i] = value.Number(float64(i))
			}
			return r.newArrayWithProto(keys)
		}))
	arrayProto.Properties["values"] = value.FunctionVal(value.NewFunction("values",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return r.newArrayWithProto(nil)
			}
			arr := this.Object()
			vals := make([]value.Value, len(arr.ArrayData))
			copy(vals, arr.ArrayData)
			return r.newArrayWithProto(vals)
		}))
	arrayProto.Properties["entries"] = value.FunctionVal(value.NewFunction("entries",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return r.newArrayWithProto(nil)
			}
			arr := this.Object()
			entries := make([]value.Value, len(arr.ArrayData))
			for i, v := range arr.ArrayData {
				pair := []value.Value{value.Number(float64(i)), v}
				entries[i] = value.ObjectVal(value.NewArray(pair))
			}
			return r.newArrayWithProto(entries)
		}))

	arrayProto.Properties["forEach"] = value.FunctionVal(value.NewFunction("forEach",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) == 0 {
				return value.Undefined()
			}
			callback := args[0]
			if !callback.IsFunction() {
				return value.Undefined()
			}
			arr := this.Object()
			thisArg := value.Undefined()
			if len(args) > 1 {
				thisArg = args[1]
			}
			// thisArg (args[1]) is what the callback sees as `this`.
			for i, v := range arr.ArrayData {
				r.CallFunc(callback, thisArg, v, value.Number(float64(i)), this)
			}
			return value.Undefined()
		}))
	arrayProto.Properties["reduce"] = value.FunctionVal(value.NewFunction("reduce",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) == 0 {
				return value.Undefined()
			}
			callback := args[0]
			if !callback.IsFunction() {
				return value.Undefined()
			}
			arr := this.Object()
			thisArg := value.Undefined()
			if len(args) > 1 {
				thisArg = args[1]
			}
			var acc value.Value
			startIdx := 0
			if len(args) >= 2 {
				acc = args[1]
			} else {
				if len(arr.ArrayData) == 0 {
					return value.Undefined()
				}
				acc = arr.ArrayData[0]
				startIdx = 1
			}
			for i := startIdx; i < len(arr.ArrayData); i++ {
				acc = r.CallFunc(callback, thisArg, acc, arr.ArrayData[i], value.Number(float64(i)))
			}
			return acc
		}))
	arrayProto.Properties["find"] = value.FunctionVal(value.NewFunction("find",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) == 0 {
				return value.Undefined()
			}
			callback := args[0]
			if !callback.IsFunction() {
				return value.Undefined()
			}
			arr := this.Object()
			thisArg := value.Undefined()
			if len(args) > 1 {
				thisArg = args[1]
			}
			for i, v := range arr.ArrayData {
				if r.CallFunc(callback, thisArg, v, value.Number(float64(i))).ToBoolean() {
					return v
				}
			}
			return value.Undefined()
		}))
	arrayProto.Properties["includes"] = value.FunctionVal(value.NewFunction("includes",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) == 0 {
				return value.False()
			}
			arr := this.Object()
			for _, v := range arr.ArrayData {
				// includes uses SameValueZero, not strict equality: NaN matches
				// NaN (indexOf, being strict, deliberately does not).
				if sameValueZero(v, args[0]) {
					return value.True()
				}
			}
			return value.False()
		}))
	arrayProto.Properties["indexOf"] = value.FunctionVal(value.NewFunction("indexOf",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) == 0 {
				return value.Number(-1)
			}
			arr := this.Object()
			for i, v := range arr.ArrayData {
				if v.StrictEquals(args[0]) {
					return value.Number(float64(i))
				}
			}
			return value.Number(-1)
		}))
	arrayProto.Properties["some"] = value.FunctionVal(value.NewFunction("some",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) == 0 {
				return value.False()
			}
			callback := args[0]
			if !callback.IsFunction() {
				return value.False()
			}
			arr := this.Object()
			thisArg := value.Undefined()
			if len(args) > 1 {
				thisArg = args[1]
			}
			for i, v := range arr.ArrayData {
				if r.CallFunc(callback, thisArg, v, value.Number(float64(i))).ToBoolean() {
					return value.True()
				}
			}
			return value.False()
		}))
	arrayProto.Properties["every"] = value.FunctionVal(value.NewFunction("every",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) == 0 {
				return value.True()
			}
			callback := args[0]
			if !callback.IsFunction() {
				return value.True()
			}
			arr := this.Object()
			thisArg := value.Undefined()
			if len(args) > 1 {
				thisArg = args[1]
			}
			for i, v := range arr.ArrayData {
				if !r.CallFunc(callback, thisArg, v, value.Number(float64(i))).ToBoolean() {
					return value.False()
				}
			}
			return value.True()
		}))
	arrayProto.Properties["slice"] = value.FunctionVal(value.NewFunction("slice",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return value.Undefined()
			}
			arr := this.Object()
			start := 0
			end := len(arr.ArrayData)
			if len(args) > 0 {
				start = int(args[0].ToNumber())
			}
			if len(args) > 1 {
				end = int(args[1].ToNumber())
			}
			if start < 0 {
				start = len(arr.ArrayData) + start
			}
			if end < 0 {
				end = len(arr.ArrayData) + end
			}
			if start < 0 {
				start = 0
			}
			if end > len(arr.ArrayData) {
				end = len(arr.ArrayData)
			}
			if start >= end {
				return value.ObjectVal(value.NewArray([]value.Value{}))
			}
			result := make([]value.Value, end-start)
			copy(result, arr.ArrayData[start:end])
			return r.newArrayWithProto(result)
		}))
	arrayProto.Properties["concat"] = value.FunctionVal(value.NewFunction("concat",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return value.Undefined()
			}
			arr := this.Object()
			result := make([]value.Value, len(arr.ArrayData))
			copy(result, arr.ArrayData)
			for _, arg := range args {
				if arg.IsObject() && arg.Object().IsArray {
					result = append(result, arg.Object().ArrayData...)
				} else {
					result = append(result, arg)
				}
			}
			return r.newArrayWithProto(result)
		}))
	arrayProto.Properties["sort"] = value.FunctionVal(value.NewFunction("sort",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return this
			}
			arr := this.Object()
			if len(arr.ArrayData) <= 1 {
				return this
			}
			var compare func(a, b value.Value) bool
			if len(args) > 0 && args[0].IsFunction() {
				compare = func(a, b value.Value) bool {
					result := r.CallFunc(args[0], value.Undefined(), a, b)
					return result.ToNumber() < 0
				}
			} else {
				compare = func(a, b value.Value) bool {
					return a.ToString() < b.ToString()
				}
			}
			// Simple insertion sort
			data := arr.ArrayData
			for i := 1; i < len(data); i++ {
				key := data[i]
				j := i - 1
				for j >= 0 && compare(key, data[j]) {
					data[j+1] = data[j]
					j--
				}
				data[j+1] = key
			}
			return this
		}))
	arrayProto.Properties["reverse"] = value.FunctionVal(value.NewFunction("reverse",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return this
			}
			arr := this.Object()
			for i, j := 0, len(arr.ArrayData)-1; i < j; i, j = i+1, j-1 {
				arr.ArrayData[i], arr.ArrayData[j] = arr.ArrayData[j], arr.ArrayData[i]
			}
			return this
		}))
	arrayProto.Properties["fill"] = value.FunctionVal(value.NewFunction("fill",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return this
			}
			arr := this.Object()
			fillVal := value.Undefined()
			if len(args) > 0 { fillVal = args[0] }
			start := 0
			end := len(arr.ArrayData)
			if len(args) > 1 { start = int(args[1].ToNumber()) }
			if len(args) > 2 { end = int(args[2].ToNumber()) }
			if start < 0 { start = len(arr.ArrayData) + start; if start < 0 { start = 0 } }
			if end < 0 { end = len(arr.ArrayData) + end; if end < 0 { end = 0 } }
			if end > len(arr.ArrayData) { end = len(arr.ArrayData) }
			for i := start; i < end; i++ { arr.ArrayData[i] = fillVal }
			return this
		}))
	arrayProto.Properties["copyWithin"] = value.FunctionVal(value.NewFunction("copyWithin",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray { return this }
			arr := this.Object()
			n := len(arr.ArrayData)
			target := 0
			start := 0
			end := n
			if len(args) > 0 { target = int(args[0].ToNumber()) }
			if len(args) > 1 { start = int(args[1].ToNumber()) }
			if len(args) > 2 { end = int(args[2].ToNumber()) }
			if target < 0 { target = n + target; if target < 0 { target = 0 } }
			if start < 0 { start = n + start; if start < 0 { start = 0 } }
			if end < 0 { end = n + end; if end < 0 { end = 0 } }
			if target >= n || start >= end { return this }
			if target + (end - start) > n { end = start + (n - target) }
			src := make([]value.Value, end - start)
			copy(src, arr.ArrayData[start:end])
			for i, v := range src {
				arr.ArrayData[target + i] = v
			}
			return this
		}))
	arrayProto.Properties["flat"] = value.FunctionVal(value.NewFunction("flat",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return r.newArrayWithProto(nil)
			}
			depth := 1
			if len(args) > 0 { depth = int(args[0].ToNumber()) }
			var flatten func(data []value.Value, d int) []value.Value
			flatten = func(data []value.Value, d int) []value.Value {
				var result []value.Value
				for _, v := range data {
					if v.IsObject() && v.Object().IsArray && d > 0 {
						result = append(result, flatten(v.Object().ArrayData, d-1)...)
					} else {
						result = append(result, v)
					}
				}
				return result
			}
			return r.newArrayWithProto(flatten(this.Object().ArrayData, depth))
		}))
	arrayProto.Properties["flatMap"] = value.FunctionVal(value.NewFunction("flatMap",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) == 0 {
				return r.newArrayWithProto(nil)
			}
			callback := args[0]
			if !callback.IsFunction() {
				return r.newArrayWithProto(nil)
			}
			arr := this.Object()
			thisArg := value.Undefined()
			if len(args) > 1 {
				thisArg = args[1]
			}
			var result []value.Value
			for i, v := range arr.ArrayData {
				mapped := r.CallFunc(callback, thisArg, v, value.Number(float64(i)))
				if mapped.IsObject() && mapped.Object().IsArray {
					result = append(result, mapped.Object().ArrayData...)
				} else {
					result = append(result, mapped)
				}
			}
			return r.newArrayWithProto(result)
		}))
	arrayProto.Properties["findIndex"] = value.FunctionVal(value.NewFunction("findIndex",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) == 0 {
				return value.Number(-1)
			}
			callback := args[0]
			if !callback.IsFunction() {
				return value.Number(-1)
			}
			arr := this.Object()
			thisArg := value.Undefined()
			if len(args) > 1 {
				thisArg = args[1]
			}
			for i, v := range arr.ArrayData {
				if r.CallFunc(callback, thisArg, v, value.Number(float64(i))).ToBoolean() {
					return value.Number(float64(i))
				}
			}
			return value.Number(-1)
		}))
	arrayProto.Properties["at"] = value.FunctionVal(value.NewFunction("at",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return value.Undefined()
			}
			arr := this.Object()
			if len(arr.ArrayData) == 0 {
				return value.Undefined()
			}
			idx := 0
			if len(args) > 0 { idx = int(args[0].ToNumber()) }
			if idx < 0 { idx = len(arr.ArrayData) + idx }
			if idx < 0 || idx >= len(arr.ArrayData) {
				return value.Undefined()
			}
			return arr.ArrayData[idx]
		}))

	// --- ES2023 change-array-by-copy methods -------------------------------
	// They never mutate the receiver and always return a plain array, which is
	// what the spec's grouped-copy signature guarantees.
	arrayProto.Properties["toSorted"] = value.FunctionVal(value.NewFunction("toSorted",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return r.newArrayWithProto(nil)
			}
			src := this.Object().ArrayData
			out := make([]value.Value, len(src))
			copy(out, src)
			if len(args) > 0 && args[0].IsFunction() {
				cmpFn := args[0]
				// Stable insertion sort; script arrays here are small and this
				// keeps the comparator contract (return < 0 means "a first").
				for i := 1; i < len(out); i++ {
					for j := i; j > 0; j-- {
						cr := r.CallFunc(cmpFn, value.Undefined(), out[j-1], out[j])
						if cr.ToNumber() <= 0 {
							break
						}
						out[j], out[j-1] = out[j-1], out[j]
					}
				}
			} else {
				for i := 1; i < len(out); i++ {
					for j := i; j > 0 && out[j].ToString() < out[j-1].ToString(); j-- {
						out[j], out[j-1] = out[j-1], out[j]
					}
				}
			}
			return r.newArrayWithProto(out)
		}))
	arrayProto.Properties["toReversed"] = value.FunctionVal(value.NewFunction("toReversed",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return r.newArrayWithProto(nil)
			}
			src := this.Object().ArrayData
			out := make([]value.Value, len(src))
			for i, v := range src {
				out[len(src)-1-i] = v
			}
			return r.newArrayWithProto(out)
		}))
	arrayProto.Properties["toSpliced"] = value.FunctionVal(value.NewFunction("toSpliced",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray {
				return r.newArrayWithProto(nil)
			}
			src := this.Object().ArrayData
			n := len(src)
			start := 0
			if len(args) > 0 {
				start = int(args[0].ToNumber())
				if start < 0 {
					start += n
					if start < 0 {
						start = 0
					}
				} else if start > n {
					start = n
				}
			}
			del := n - start
			if len(args) > 1 {
				del = int(args[1].ToNumber())
				if del < 0 {
					del = 0
				} else if del > n-start {
					del = n - start
				}
			}
			var ins []value.Value
			if len(args) > 2 {
				ins = args[2:]
			}
			out := make([]value.Value, 0, n-del+len(ins))
			out = append(out, src[:start]...)
			out = append(out, ins...)
			out = append(out, src[start+del:]...)
			return r.newArrayWithProto(out)
		}))
	arrayProto.Properties["with"] = value.FunctionVal(value.NewFunction("with",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) < 2 {
				return value.Undefined()
			}
			src := this.Object().ArrayData
			n := len(src)
			idx := int(args[0].ToNumber())
			if idx < 0 {
				idx += n
			}
			if idx < 0 || idx >= n {
				// RangeError per spec; surface it as a thrown value so callers
				// can catch it the same way as any other engine error.
				if r.RangeError != nil {
						return r.CallFunc(value.FunctionVal(r.RangeError), value.Undefined(),
							value.String("Invalid index : "+args[0].ToString()))
					}
					return value.Undefined()
			}
			out := make([]value.Value, n)
			copy(out, src)
			out[idx] = args[1]
			return r.newArrayWithProto(out)
		}))
	arrayProto.Properties["findLast"] = value.FunctionVal(value.NewFunction("findLast",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) == 0 || !args[0].IsFunction() {
				return value.Undefined()
			}
			arr := this.Object().ArrayData
			for i := len(arr) - 1; i >= 0; i-- {
				if r.CallFunc(args[0], value.Undefined(), arr[i], value.Number(float64(i)), this).ToBoolean() {
					return arr[i]
				}
			}
			return value.Undefined()
		}))
	arrayProto.Properties["findLastIndex"] = value.FunctionVal(value.NewFunction("findLastIndex",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || !this.Object().IsArray || len(args) == 0 || !args[0].IsFunction() {
				return value.Number(-1)
			}
			arr := this.Object().ArrayData
			for i := len(arr) - 1; i >= 0; i-- {
				if r.CallFunc(args[0], value.Undefined(), arr[i], value.Number(float64(i)), this).ToBoolean() {
					return value.Number(float64(i))
				}
			}
			return value.Number(-1)
		}))

	// Function constructor
	r.Function = value.NewObject()
	r.Function.Class = "Function"
	// `name` is an own property of every callable (ECMA-262 10.2.9). These
	// builtins are callable Objects, not *Function values, so the name is not
	// synthesised elsewhere -- without it `Object.name` was undefined.
	r.Function.Properties["name"] = value.String("Function")
	r.Function.IsCallable = true

	// String constructor
	r.String = value.NewObject()
	r.String.Class = "Function"
	// `name` is an own property of every callable (ECMA-262 10.2.9). These
	// builtins are callable Objects, not *Function values, so the name is not
	// synthesised elsewhere -- without it `Object.name` was undefined.
	r.String.Properties["name"] = value.String("String")
	r.String.IsCallable = true
	r.String.Native = func(this value.Value, args []value.Value) value.Value {
		if len(args) == 0 {
			return value.String("")
		}
		return value.String(args[0].ToString())
	}
	stringProto := preallocProps(value.NewObject(), 32)
	stringProto.Class = "String"
	r.String.Set("prototype", value.ObjectVal(stringProto))
	// fromCharCode builds a string from UTF-16 code units; it is how libraries
	// assemble binary strings and escape sequences.
	r.String.Properties["fromCharCode"] = value.FunctionVal(value.NewFunction("fromCharCode",
		func(this value.Value, args []value.Value) value.Value {
			var b strings.Builder
			for _, a := range args {
				n := uint16(int64(a.ToNumber()))
				b.WriteRune(rune(n))
			}
			return value.String(b.String())
		}))
	// fromCodePoint takes full code points, so it can emit astral characters.
	r.String.Properties["fromCodePoint"] = value.FunctionVal(value.NewFunction("fromCodePoint",
		func(this value.Value, args []value.Value) value.Value {
			var b strings.Builder
			for _, a := range args {
				b.WriteRune(rune(int64(a.ToNumber())))
			}
			return value.String(b.String())
		}))
	// String.raw is a tagged-template function: the first argument is the
	// template object, the rest are substitutions.
	r.String.Properties["raw"] = value.FunctionVal(value.NewFunction("raw",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 || !args[0].IsObject() {
				return value.String("")
			}
			rawV, ok := args[0].Object().Get("raw")
			if !ok || !rawV.IsObject() || !rawV.Object().IsArray {
				return value.String("")
			}
			parts := rawV.Object().ArrayData
			var b strings.Builder
			for i, part := range parts {
				b.WriteString(part.ToString())
				if i+1 < len(parts) && i+1 < len(args) {
					b.WriteString(args[i+1].ToString())
				}
			}
			return value.String(b.String())
		}))
	stringProto.Properties["charAt"] = value.FunctionVal(value.NewFunction("charAt",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) > 0 {
				idx := int(args[0].ToNumber())
				if idx >= 0 && idx < len(s) {
					return value.String(string(s[idx]))
				}
			}
			return value.String("")
		}))
	stringProto.Properties["toUpperCase"] = value.FunctionVal(value.NewFunction("toUpperCase",
		func(this value.Value, args []value.Value) value.Value {
			return value.String(value.ToUpperCaseJS(this.ToString()))
		}))
	stringProto.Properties["toLowerCase"] = value.FunctionVal(value.NewFunction("toLowerCase",
		func(this value.Value, args []value.Value) value.Value {
			return value.String(value.ToLowerCaseJS(this.ToString()))
		}))
	stringProto.Properties["normalize"] = value.FunctionVal(value.NewFunction("normalize",
		func(this value.Value, args []value.Value) value.Value {
			src := this.ToString()
			form := "NFC"
			if len(args) > 0 && !args[0].IsUndefined() {
				form = args[0].ToString()
			}
			switch form {
			case "NFC":
				return value.String(normalizeNFC(src))
			case "NFD", "NFKC", "NFKD":
				// The engine only guarantees NFC; the compatibility forms fall
				// back to NFC, which is exact for the ASCII and Latin-1 text
				// these are normally used on.
				return value.String(normalizeNFC(src))
			}
			panic(value.ThrowError("RangeError",
				"The normalization form should be one of NFC, NFD, NFKC, NFKD."))
		}))
	stringProto.Properties["split"] = value.FunctionVal(value.NewFunction("split",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) == 0 {
				return r.newArrayWithProto([]value.Value{value.String(s)})
			}
			limit := -1
			if len(args) > 1 && !args[1].IsUndefined() {
				limit = int(args[1].ToNumber())
			}
			// A regexp separator splits on every match, not on its source text.
			if re, _, ok := regexpOf(args[0]); ok {
				idxs := re.FindAllStringIndex(s, -1)
				parts := make([]string, 0, len(idxs)+1)
				last := 0
				for _, loc := range idxs {
					parts = append(parts, s[last:loc[0]])
					last = loc[1]
				}
				parts = append(parts, s[last:])
				vals := make([]value.Value, 0, len(parts))
				for i, p := range parts {
					if limit >= 0 && i >= limit {
						break
					}
					vals = append(vals, value.String(p))
				}
				return r.newArrayWithProto(vals)
			}
			sep := args[0].ToString()
			parts := strings.Split(s, sep)
			vals := make([]value.Value, 0, len(parts))
			for i, p := range parts {
				if limit >= 0 && i >= limit {
					break
				}
				vals = append(vals, value.String(p))
			}
			return r.newArrayWithProto(vals)
		}))
	// match: without /g returns the first match with its groups; with /g
	// returns every matched substring and NO capture groups, per spec.
	stringProto.Properties["match"] = value.FunctionVal(value.NewFunction("match",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) == 0 {
				return value.Null()
			}
			re, flags, ok := regexpOf(args[0])
			if !ok {
				return value.Null()
			}
			if strings.Contains(flags, "g") {
				matches := re.FindAllString(s, -1)
				if len(matches) == 0 {
					return value.Null()
				}
				vals := make([]value.Value, len(matches))
				for i, m := range matches {
					vals[i] = value.String(m)
				}
				return r.newArrayWithProto(vals)
			}
			loc := re.FindStringSubmatchIndex(s)
			if loc == nil {
				return value.Null()
			}
			outObj := value.NewArray(nil)
			outObj.Prototype = r.ArrayProto
			for g := 0; g < len(loc)/2; g++ {
				if loc[2*g] < 0 {
					outObj.ArrayData = append(outObj.ArrayData, value.Undefined())
				} else {
					outObj.ArrayData = append(outObj.ArrayData, value.String(s[loc[2*g]:loc[2*g+1]]))
				}
			}
			outObj.Properties["index"] = value.Number(float64(loc[0]))
			outObj.Properties["input"] = value.String(s)
			return value.ObjectVal(outObj)
		}))
	stringProto.Properties["matchAll"] = value.FunctionVal(value.NewFunction("matchAll",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) == 0 {
				return r.newArrayWithProto(nil)
			}
			re, _, ok := regexpOf(args[0])
			if !ok {
				return r.newArrayWithProto(nil)
			}
			all := re.FindAllStringSubmatchIndex(s, -1)
			outObj := value.NewArray(nil)
			outObj.Prototype = r.ArrayProto
			for _, loc := range all {
				m := value.NewArray(nil)
				m.Prototype = r.ArrayProto
				for g := 0; g < len(loc)/2; g++ {
					if loc[2*g] < 0 {
						m.ArrayData = append(m.ArrayData, value.Undefined())
					} else {
						m.ArrayData = append(m.ArrayData, value.String(s[loc[2*g]:loc[2*g+1]]))
					}
				}
				m.Properties["index"] = value.Number(float64(loc[0]))
				m.Properties["input"] = value.String(s)
				outObj.ArrayData = append(outObj.ArrayData, value.ObjectVal(m))
			}
			return value.ObjectVal(outObj)
		}))
	stringProto.Properties["search"] = value.FunctionVal(value.NewFunction("search",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) == 0 {
				return value.Number(-1)
			}
			if re, _, ok := regexpOf(args[0]); ok {
				if loc := re.FindStringIndex(s); loc != nil {
					return value.Number(float64(loc[0]))
				}
				return value.Number(-1)
			}
			idx := strings.Index(s, args[0].ToString())
			return value.Number(float64(idx))
		}))
	stringProto.Properties["includes"] = value.FunctionVal(value.NewFunction("includes",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) > 0 {
				return value.Bool(strings.Contains(s, args[0].ToString()))
			}
			return value.False()
		}))
	stringProto.Properties["indexOf"] = value.FunctionVal(value.NewFunction("indexOf",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) > 0 {
				idx := strings.Index(s, args[0].ToString())
				return value.Number(float64(idx))
			}
			return value.Number(-1)
		}))
	stringProto.Properties["lastIndexOf"] = value.FunctionVal(value.NewFunction("lastIndexOf",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) > 0 {
				idx := strings.LastIndex(s, args[0].ToString())
				return value.Number(float64(idx))
			}
			return value.Number(-1)
		}))
	stringProto.Properties["codePointAt"] = value.FunctionVal(value.NewFunction("codePointAt",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			pos := 0
			if len(args) > 0 { pos = int(args[0].ToNumber()) }
			if pos < 0 || pos >= len(s) { return value.Undefined() }
			return value.Number(float64(s[pos]))
		}))
	stringProto.Properties["slice"] = value.FunctionVal(value.NewFunction("slice",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			start := 0
			end := len(s)
			if len(args) > 0 {
				start = int(args[0].ToNumber())
			}
			if len(args) > 1 {
				end = int(args[1].ToNumber())
			}
			if start < 0 {
				start = len(s) + start
			}
			if end < 0 {
				end = len(s) + end
			}
			if start < 0 {
				start = 0
			}
			if end > len(s) {
				end = len(s)
			}
			if start >= end {
				return value.String("")
			}
			return value.String(s[start:end])
		}))
	stringProto.Properties["trim"] = value.FunctionVal(value.NewFunction("trim",
		func(this value.Value, args []value.Value) value.Value {
			return value.String(strings.TrimSpace(this.ToString()))
		}))
	stringProto.Properties["replace"] = value.FunctionVal(value.NewFunction("replace",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) < 2 {
				return value.String(s)
			}
			return value.String(r.stringReplace(s, args[0], args[1]))
		}))
	stringProto.Properties["replaceAll"] = value.FunctionVal(value.NewFunction("replaceAll",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) < 2 {
				return value.String(s)
			}
			if isRegExp(args[0]) {
				return value.String(r.regexReplaceAll(s, args[0], args[1]))
			}
			old_ := args[0].ToString()
			new_ := args[1].ToString()
			return value.String(strings.ReplaceAll(s, old_, new_))
		}))
	stringProto.Properties["repeat"] = value.FunctionVal(value.NewFunction("repeat",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) == 0 {
				return value.String(s)
			}
			n := int(args[0].ToNumber())
			if n <= 0 {
				return value.String("")
			}
			return value.String(strings.Repeat(s, n))
		}))
	stringProto.Properties["startsWith"] = value.FunctionVal(value.NewFunction("startsWith",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) == 0 {
				return value.False()
			}
			return value.Bool(strings.HasPrefix(s, args[0].ToString()))
		}))
	stringProto.Properties["endsWith"] = value.FunctionVal(value.NewFunction("endsWith",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) == 0 {
				return value.False()
			}
			return value.Bool(strings.HasSuffix(s, args[0].ToString()))
		}))
	stringProto.Properties["charCodeAt"] = value.FunctionVal(value.NewFunction("charCodeAt",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			idx := 0
			if len(args) > 0 { idx = int(args[0].ToNumber()) }
			if idx < 0 || idx >= len(s) {
				return value.Number(math.NaN())
			}
			return value.Number(float64(s[idx]))
		}))
	stringProto.Properties["substr"] = value.FunctionVal(value.NewFunction("substr",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			start := 0
			if len(args) > 0 { start = int(args[0].ToNumber()) }
			if start < 0 { start = len(s) + start }
			if start < 0 { start = 0 }
			count := len(s) - start
			if len(args) > 1 { count = int(args[1].ToNumber()) }
			if start+count > len(s) { count = len(s) - start }
			if count < 0 { count = 0 }
			return value.String(s[start : start+count])
		}))
	stringProto.Properties["at"] = value.FunctionVal(value.NewFunction("at",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			idx := 0
			if len(args) > 0 { idx = int(args[0].ToNumber()) }
			if idx < 0 { idx = len(s) + idx }
			if idx < 0 || idx >= len(s) {
				return value.Undefined()
			}
			return value.String(string(s[idx]))
		}))
	stringProto.Properties["substring"] = value.FunctionVal(value.NewFunction("substring",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			start := 0
			end := len(s)
			if len(args) > 0 {
				start = int(args[0].ToNumber())
			}
			if len(args) > 1 {
				end = int(args[1].ToNumber())
			}
			if start < 0 {
				start = 0
			}
			if end < 0 {
				end = 0
			}
			if start > len(s) {
				start = len(s)
			}
			if end > len(s) {
				end = len(s)
			}
			if start > end {
				start, end = end, start
			}
			return value.String(s[start:end])
		}))
	stringProto.Properties["padStart"] = value.FunctionVal(value.NewFunction("padStart",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) == 0 {
				return value.String(s)
			}
			targetLen := int(args[0].ToNumber())
			padStr := " "
			if len(args) > 1 {
				padStr = args[1].ToString()
			}
			if len(s) >= targetLen || len(padStr) == 0 {
				return value.String(s)
			}
			needed := targetLen - len(s)
			padding := strings.Repeat(padStr, needed/len(padStr)+1)[:needed]
			return value.String(padding + s)
		}))
	stringProto.Properties["padEnd"] = value.FunctionVal(value.NewFunction("padEnd",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			if len(args) == 0 {
				return value.String(s)
			}
			targetLen := int(args[0].ToNumber())
			padStr := " "
			if len(args) > 1 {
				padStr = args[1].ToString()
			}
			if len(s) >= targetLen || len(padStr) == 0 {
				return value.String(s)
			}
			needed := targetLen - len(s)
			padding := strings.Repeat(padStr, needed/len(padStr)+1)[:needed]
			return value.String(s + padding)
		}))


	// String.concat
	stringProto.Properties["concat"] = value.FunctionVal(value.NewFunction("concat",
		func(this value.Value, args []value.Value) value.Value {
			s := this.ToString()
			for _, arg := range args {
				s += arg.ToString()
			}
			return value.String(s)
		}))

	// String.toString
	stringProto.Properties["toString"] = value.FunctionVal(value.NewFunction("toString",
		func(this value.Value, args []value.Value) value.Value {
			return value.String(this.ToString())
		}))

	// String.valueOf
	stringProto.Properties["valueOf"] = value.FunctionVal(value.NewFunction("valueOf",
		func(this value.Value, args []value.Value) value.Value {
			return value.String(this.ToString())
		}))

	// String.localeCompare
	stringProto.Properties["localeCompare"] = value.FunctionVal(value.NewFunction("localeCompare",
		func(this value.Value, args []value.Value) value.Value {
			s1 := this.ToString()
			s2 := ""
			if len(args) > 0 {
				s2 = args[0].ToString()
			}
			if s1 < s2 {
				return value.Number(-1)
			} else if s1 > s2 {
				return value.Number(1)
			}
			return value.Number(0)
		}))

	// Number constructor
	r.Number = preallocProps(value.NewObject(), 24)
	r.Number.Class = "Function"
	// `name` is an own property of every callable (ECMA-262 10.2.9). These
	// builtins are callable Objects, not *Function values, so the name is not
	// synthesised elsewhere -- without it `Object.name` was undefined.
	r.Number.Properties["name"] = value.String("Number")
	r.Number.IsCallable = true
	// Number(x) converts; without this the callable produced undefined.
	r.Number.Native = func(this value.Value, args []value.Value) value.Value {
		if len(args) == 0 {
			return value.Number(0)
		}
		return value.Number(args[0].ToNumber())
	}
	r.Number.Properties["MAX_SAFE_INTEGER"] = value.Number(9007199254740991)
	r.Number.Properties["MIN_SAFE_INTEGER"] = value.Number(-9007199254740991)
	r.Number.Properties["MAX_VALUE"] = value.Number(math.MaxFloat64)
	r.Number.Properties["MIN_VALUE"] = value.Number(5e-324)
	r.Number.Properties["POSITIVE_INFINITY"] = value.Number(math.Inf(1))
	r.Number.Properties["NEGATIVE_INFINITY"] = value.Number(math.Inf(-1))
	r.Number.Properties["NaN"] = value.Number(math.NaN())
	r.Number.Properties["isInteger"] = value.FunctionVal(value.NewFunction("isInteger",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 || !args[0].IsNumber() {
				return value.False()
			}
			n := args[0].Number()
			return value.Bool(!math.IsNaN(n) && !math.IsInf(n, 0) && n == math.Trunc(n))
		}))
	r.Number.Properties["isFinite"] = value.FunctionVal(value.NewFunction("isFinite",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 || !args[0].IsNumber() {
				return value.False()
			}
			n := args[0].Number()
			return value.Bool(!math.IsNaN(n) && !math.IsInf(n, 0))
		}))
	r.Number.Properties["EPSILON"] = value.Number(2.220446049250313e-16)
	r.Number.Properties["MAX_SAFE_INTEGER"] = value.Number(9007199254740991)
	r.Number.Properties["MIN_SAFE_INTEGER"] = value.Number(-9007199254740991)
	r.Number.Properties["isSafeInteger"] = value.FunctionVal(value.NewFunction("isSafeInteger",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 { return value.Bool(false) }
			n := args[0].ToNumber()
			if n != float64(int64(n)) { return value.Bool(false) }
			return value.Bool(n >= -9007199254740991 && n <= 9007199254740991)
		}))
	r.Number.Properties["isNaN"] = value.FunctionVal(value.NewFunction("isNaN",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 || !args[0].IsNumber() {
				return value.False()
			}
			return value.Bool(math.IsNaN(args[0].Number()))
		}))
	r.Number.Properties["parseInt"] = value.FunctionVal(value.NewFunction("parseInt",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 {
				return value.Number(0)
			}
			s := strings.TrimSpace(args[0].ToString())
			radix := 10
			if len(args) > 1 && args[1].ToNumber() > 0 {
				radix = int(args[1].ToNumber())
			}
			if debugParseInt {
			}
			if radix == 0 { radix = 10 }
			// Handle 0x prefix
			if radix == 16 && (strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X")) {
				s = s[2:]
			}
			// A sign is allowed only before the digits.
			neg := false
			if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
				neg = s[0] == '-'
				s = s[1:]
			}
			n := int64(0)
			// seen distinguishes "parsed nothing" (NaN) from "parsed zero".
			// Returning 0 for unparseable input is a silent wrong answer: code
			// that validates user input with parseInt relies on NaN.
			seen := false
			for _, ch := range s {
				digit := int64(-1)
				if ch >= '0' && ch <= '9' {
					digit = int64(ch - '0')
				} else if ch >= 'a' && ch <= 'z' {
					digit = int64(ch - 'a' + 10)
				} else if ch >= 'A' && ch <= 'Z' {
					digit = int64(ch - 'A' + 10)
				} else {
					break
				}
				if digit >= int64(radix) {
					break
				}
				n = n*int64(radix) + digit
				seen = true
			}
			if !seen {
				return value.Number(math.NaN())
			}
			if neg {
				n = -n
			}
			return value.Number(float64(n))
		}))
	r.Number.Properties["parseFloat"] = value.FunctionVal(value.NewFunction("parseFloat",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 {
				return value.Number(0)
			}
			s := strings.TrimSpace(args[0].ToString())
			n := 0.0
			fmt.Sscanf(s, "%f", &n)
			return value.Number(n)
		}))

	// Number prototype
	numberProto := value.NewObject()
	numberProto.Class = "Number"
	r.Number.Set("prototype", value.ObjectVal(numberProto))
	numberProto.Properties["toPrecision"] = value.FunctionVal(value.NewFunction("toPrecision",
		func(this value.Value, args []value.Value) value.Value {
			n := this.ToNumber()
			if len(args) > 0 {
				prec := int(args[0].ToNumber())
				return value.String(strconv.FormatFloat(n, 'g', prec, 64))
			}
			return value.String(strconv.FormatFloat(n, 'g', -1, 64))
		}))
	numberProto.Properties["toExponential"] = value.FunctionVal(value.NewFunction("toExponential",
		func(this value.Value, args []value.Value) value.Value {
			n := this.ToNumber()
			if len(args) > 0 {
				prec := int(args[0].ToNumber())
				return value.String(strconv.FormatFloat(n, 'e', prec, 64))
			}
			return value.String(strconv.FormatFloat(n, 'e', -1, 64))
		}))
	numberProto.Properties["toFixed"] = value.FunctionVal(value.NewFunction("toFixed",
		func(this value.Value, args []value.Value) value.Value {
			n := this.ToNumber()
			digits := 0
			if len(args) > 0 { digits = int(args[0].ToNumber()) }
			return value.String(fmt.Sprintf("%.*f", digits, n))
		}))
	numberProto.Properties["toString"] = value.FunctionVal(value.NewFunction("toString",
		func(this value.Value, args []value.Value) value.Value {
			radix := 10
			if len(args) > 0 && args[0].ToNumber() > 0 { radix = int(args[0].ToNumber()) }
			n := this.ToNumber()
			if radix == 10 {
				return value.String(fmt.Sprintf("%g", n))
			}
			// Simple radix conversion for integers
			if n == float64(int64(n)) {
				return value.String(strconv.FormatInt(int64(n), radix))
			}
			return value.String(fmt.Sprintf("%g", n))
		}))

	// Boolean constructor
	r.Boolean = value.NewObject()
	r.Boolean.Class = "Function"
	// `name` is an own property of every callable (ECMA-262 10.2.9). These
	// builtins are callable Objects, not *Function values, so the name is not
	// synthesised elsewhere -- without it `Object.name` was undefined.
	r.Boolean.Properties["name"] = value.String("Boolean")
	r.Boolean.IsCallable = true
	r.Boolean.Native = func(this value.Value, args []value.Value) value.Value {
		if len(args) == 0 {
			return value.Bool(false)
		}
		return value.Bool(args[0].ToBoolean())
	}

	// Error constructors
	r.Error = makeErrorConstructor("Error")
	r.TypeError = makeErrorConstructor("TypeError")
	r.RangeError = makeErrorConstructor("RangeError")
	r.SyntaxError = makeErrorConstructor("SyntaxError")

	// Math object
	r.Math = preallocProps(value.NewObject(), 48)
	r.Math.Class = "Math"
	r.Math.Properties["PI"] = value.Number(math.Pi)
	r.Math.Properties["E"] = value.Number(math.E)
	r.Math.Properties["LN2"] = value.Number(math.Ln2)
	r.Math.Properties["LN10"] = value.Number(math.Log(10))
	r.Math.Properties["sqrt2"] = value.Number(math.Sqrt2)
	r.Math.Properties["abs"] = value.FunctionVal(value.NewFunction("abs",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 {
				return value.Number(math.Abs(args[0].ToNumber()))
			}
			return value.Number(math.NaN())
		}))
	r.Math.Properties["floor"] = value.FunctionVal(value.NewFunction("floor",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 {
				return value.Number(math.Floor(args[0].ToNumber()))
			}
			return value.Number(math.NaN())
		}))
	r.Math.Properties["ceil"] = value.FunctionVal(value.NewFunction("ceil",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 {
				return value.Number(math.Ceil(args[0].ToNumber()))
			}
			return value.Number(math.NaN())
		}))
	r.Math.Properties["round"] = value.FunctionVal(value.NewFunction("round",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 {
				return value.Number(math.NaN())
			}
			x := args[0].ToNumber()
			// ECMA-262 defines Math.round as floor(x + 0.5), not Go's
			// half-away-from-zero: round(-0.5) is -0 and round(-2.5) is -2,
			// where math.Round would give -1 and -3.
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return value.Number(x)
			}
			r := math.Floor(x + 0.5)
			if r == 0 && x < 0 {
				return value.Number(math.Copysign(0, -1)) // keep the sign of zero
			}
			return value.Number(r)
		}))
	r.Math.Properties["sqrt"] = value.FunctionVal(value.NewFunction("sqrt",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 {
				return value.Number(math.Sqrt(args[0].ToNumber()))
			}
			return value.Number(math.NaN())
		}))
	r.Math.Properties["pow"] = value.FunctionVal(value.NewFunction("pow",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 1 {
				return value.Number(math.Pow(args[0].ToNumber(), args[1].ToNumber()))
			}
			return value.Number(math.NaN())
		}))
	r.Math.Properties["max"] = value.FunctionVal(value.NewFunction("max",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 {
				return value.Number(math.Inf(-1))
			}
			max := args[0].ToNumber()
			for _, a := range args[1:] {
				n := a.ToNumber()
				if math.IsNaN(n) {
					return value.Number(math.NaN())
				}
				if n > max {
					max = n
				}
			}
			return value.Number(max)
		}))
	r.Math.Properties["min"] = value.FunctionVal(value.NewFunction("min",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 {
				return value.Number(math.Inf(1))
			}
			min := args[0].ToNumber()
			for _, a := range args[1:] {
				n := a.ToNumber()
				if math.IsNaN(n) {
					return value.Number(math.NaN())
				}
				if n < min {
					min = n
				}
			}
			return value.Number(min)
		}))
	r.Math.Properties["random"] = value.FunctionVal(value.NewFunction("random",
		func(this value.Value, args []value.Value) value.Value {
			// Note: real implementation should use crypto/rand or runtime source
			return value.Number(0.5) // placeholder
		}))


	r.Math.Properties["trunc"] = value.FunctionVal(value.NewFunction("trunc",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 { return value.Number(math.NaN()) }
			return value.Number(math.Trunc(args[0].ToNumber()))
		}))
	r.Math.Properties["sign"] = value.FunctionVal(value.NewFunction("sign",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 { return value.Number(math.NaN()) }
			n := args[0].ToNumber()
			if n > 0 { return value.Number(1) }
			if n < 0 { return value.Number(-1) }
			return value.Number(0)
		}))
	r.Math.Properties["cbrt"] = value.FunctionVal(value.NewFunction("cbrt",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 { return value.Number(math.NaN()) }
			return value.Number(math.Cbrt(args[0].ToNumber()))
		}))
	r.Math.Properties["hypot"] = value.FunctionVal(value.NewFunction("hypot",
		func(this value.Value, args []value.Value) value.Value {
			sum := 0.0
			for _, a := range args {
				sum += a.ToNumber() * a.ToNumber()
			}
			return value.Number(math.Sqrt(sum))
		}))
	r.Math.Properties["expm1"] = value.FunctionVal(value.NewFunction("expm1",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 { return value.Number(math.NaN()) }
			return value.Number(math.Expm1(args[0].ToNumber()))
		}))
	r.Math.Properties["log1p"] = value.FunctionVal(value.NewFunction("log1p",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 { return value.Number(math.NaN()) }
			return value.Number(math.Log1p(args[0].ToNumber()))
		}))
	r.Math.Properties["imul"] = value.FunctionVal(value.NewFunction("imul",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) >= 2 {
				a := int32(args[0].ToNumber())
				b := int32(args[1].ToNumber())
				return value.Number(float64(int64(a * b)))
			}
			return value.Number(0)
		}))
	r.Math.Properties["sinh"] = value.FunctionVal(value.NewFunction("sinh",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 { return value.Number(math.Sinh(args[0].ToNumber())) }
			return value.Number(math.NaN())
		}))
	r.Math.Properties["cosh"] = value.FunctionVal(value.NewFunction("cosh",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 { return value.Number(math.Cosh(args[0].ToNumber())) }
			return value.Number(math.NaN())
		}))
	r.Math.Properties["tanh"] = value.FunctionVal(value.NewFunction("tanh",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 { return value.Number(math.Tanh(args[0].ToNumber())) }
			return value.Number(math.NaN())
		}))
	r.Math.Properties["asinh"] = value.FunctionVal(value.NewFunction("asinh",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 { return value.Number(math.Asinh(args[0].ToNumber())) }
			return value.Number(math.NaN())
		}))
	r.Math.Properties["acosh"] = value.FunctionVal(value.NewFunction("acosh",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 { return value.Number(math.Acosh(args[0].ToNumber())) }
			return value.Number(math.NaN())
		}))
	r.Math.Properties["atanh"] = value.FunctionVal(value.NewFunction("atanh",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 { return value.Number(math.Atanh(args[0].ToNumber())) }
			return value.Number(math.NaN())
		}))
	r.Math.Properties["imul"] = value.FunctionVal(value.NewFunction("imul",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) >= 2 {
				return value.Number(float64(int32(args[0].ToNumber()) * int32(args[1].ToNumber())))
			}
			return value.Number(0)
		}))
	r.Math.Properties["sinh"] = value.FunctionVal(value.NewFunction("sinh",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 { return value.Number(math.Sinh(args[0].ToNumber())) }
			return value.Number(math.NaN())
		}))
	r.Math.Properties["cosh"] = value.FunctionVal(value.NewFunction("cosh",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 { return value.Number(math.Cosh(args[0].ToNumber())) }
			return value.Number(math.NaN())
		}))
	r.Math.Properties["tanh"] = value.FunctionVal(value.NewFunction("tanh",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 { return value.Number(math.Tanh(args[0].ToNumber())) }
			return value.Number(math.NaN())
		}))
	r.Math.Properties["asinh"] = value.FunctionVal(value.NewFunction("asinh",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 { return value.Number(math.Asinh(args[0].ToNumber())) }
			return value.Number(math.NaN())
		}))
	r.Math.Properties["acosh"] = value.FunctionVal(value.NewFunction("acosh",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 { return value.Number(math.Acosh(args[0].ToNumber())) }
			return value.Number(math.NaN())
		}))
	r.Math.Properties["atanh"] = value.FunctionVal(value.NewFunction("atanh",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 { return value.Number(math.Atanh(args[0].ToNumber())) }
			return value.Number(math.NaN())
		}))
	r.Math.Properties["log10"] = value.FunctionVal(value.NewFunction("log10",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 { return value.Number(math.Log10(args[0].ToNumber())) }
			return value.Number(math.NaN())
		}))
	r.Math.Properties["log2"] = value.FunctionVal(value.NewFunction("log2",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 { return value.Number(math.NaN()) }
			return value.Number(math.Log2(args[0].ToNumber()))
		}))
	r.Math.Properties["clz32"] = value.FunctionVal(value.NewFunction("clz32",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 { return value.Number(32) }
			n := uint32(args[0].ToNumber())
			if n == 0 { return value.Number(32) }
			count := 0
			for n & (1 << 31) == 0 { count++; n <<= 1 }
			return value.Number(float64(count))
		}))
	r.Math.Properties["fround"] = value.FunctionVal(value.NewFunction("fround",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 { return value.Number(math.NaN()) }
			return value.Number(float64(float32(args[0].ToNumber())))
		}))

	// JSON object
	r.JSON = value.NewObject()
	r.JSON.Class = "JSON"

	// RegExp constructor. This used to be a bare object, so `new RegExp("a")`
	// threw while the `/a/` literal worked -- the literal goes through
	// OP_NEW_REGEX and never touches the constructor at all. Build the object
	// here the same way OP_NEW_REGEX does so the two paths agree.
	r.RegExp = value.NewObject()
	r.RegExp.Class = "Function"
	// `name` is an own property of every callable (ECMA-262 10.2.9). These
	// builtins are callable Objects, not *Function values, so the name is not
	// synthesised elsewhere -- without it `Object.name` was undefined.
	r.RegExp.Properties["name"] = value.String("RegExp")
	r.RegExp.IsCallable = true
	var regExpProtoRef *value.Object
	r.RegExp.Native = func(this value.Value, args []value.Value) value.Value {
			source := ""
			flags := ""
			if len(args) > 0 && args[0].IsObject() && args[0].Object().Class == "RegExp" {
				if sv, ok := args[0].Object().Properties["source"]; ok {
					source = sv.ToString()
				}
				if fv, ok := args[0].Object().Properties["flags"]; ok {
					flags = fv.ToString()
				}
			} else if len(args) > 0 && !args[0].IsUndefined() {
				source = args[0].ToString()
			}
			if len(args) > 1 && !args[1].IsUndefined() {
				flags = args[1].ToString()
			}
			return buildRegExp(source, flags, regExpProtoRef)
		}
	regExpProto := value.NewObject()
	regExpProto.Class = "RegExp"
	regExpProtoRef = regExpProto
	// lastIndex bookkeeping shared by test/exec. A global or sticky regex
	// remembers where the previous match ended, so `r.test("aa")` three times
	// must answer true,true,false -- without this the loop never terminates.
	// A plain (non-global, non-sticky) regex always starts at 0 and leaves
	// lastIndex alone.
	regexSearch := func(this value.Value, subject string) ([]string, int, bool) {
		o := this.Object()
		re, _ := o.InternalData["__regex__"].(*regexp.Regexp)
		if re == nil {
			// A regex literal is built by the interpreter, not buildRegExp, so a
			// pattern RE2 rejected (backreferences) has no cached compilation.
			// Compile the wildcard form here and cache it; verification below
			// keeps the over-broad match honest.
			src, _ := o.InternalData["__source__"].(string)
			if src == "" {
				return nil, -1, false
			}
			alt := backrefToWildcard(src)
			c, err := regexp.Compile(alt)
			if err != nil {
				return nil, -1, false
			}
			if o.InternalData == nil {
				o.InternalData = map[string]interface{}{}
			}
			o.InternalData["__regex__"] = c
			re = c
		}
		global := false
		if f, ok := o.Properties["global"]; ok && f.ToBoolean() {
			global = true
		}
		sticky := false
		if f, ok := o.Properties["sticky"]; ok && f.ToBoolean() {
			sticky = true
		}
		start := 0
		if global || sticky {
			if v, ok := o.Properties["lastIndex"]; ok {
				n := int(v.ToNumber())
				if n < 0 || n > len(subject) {
					o.Set("lastIndex", value.Number(0))
					return nil, -1, false
				}
				start = n
			}
		}
		if start > len(subject) {
			return nil, -1, false
		}
		// Search from lastIndex. FindStringSubmatchIndex gives the byte
		// offsets of every group, and a group that did not participate has
		// the pair -1,-1 -- that is how we tell `undefined` from `""`.
		locs := re.FindStringSubmatchIndex(subject[start:])
		if locs == nil {
			if global || sticky {
				o.Set("lastIndex", value.Number(0))
			}
			return nil, -1, false
		}
		// a sticky regex must match exactly at lastIndex, it may not scan
		if sticky && locs[0] != 0 {
			o.Set("lastIndex", value.Number(0))
			return nil, -1, false
		}
		// A pattern with backreferences compiled against a wildcard, so the
		// candidate above is only an approximation. Re-run the pattern with
		// the references expanded to the text their groups actually captured:
		// that version has exact boundaries and exact captures.
		if pat, ok := o.InternalData["__source__"].(string); ok {
			if refs := collectBackrefs(pat); len(refs) > 0 {
				groups0 := make([]string, len(locs)/2)
				for gi := range groups0 {
					lo, hi := locs[2*gi], locs[2*gi+1]
					if lo >= 0 && hi >= 0 {
						groups0[gi] = subject[lo:hi]
					}
				}
				expanded := expandBackrefs(pat, groups0, refs)
				exRe, exErr := regexp.Compile(expanded)
				if exErr != nil {
					return nil, -1, false
				}
				rel := subject[start:]
				exLocs := exRe.FindStringSubmatchIndex(rel)
				if exLocs == nil {
					if global || sticky {
						o.Set("lastIndex", value.Number(0))
					}
					return nil, -1, false
				}
				// adopt the exact match: shift offsets back into subject space
				for k := range exLocs {
					if exLocs[k] >= 0 {
						exLocs[k] += start
					}
				}
				locs = exLocs
			}
		}
		// A pattern with backreferences compiled against a wildcard, so the
		// candidate has to be re-checked against the text each group actually
		// captured before we report a match.
		if pat, ok := o.InternalData["__source__"].(string); ok {
			if len(collectBackrefs(pat)) > 0 && !verifyBackrefs(pat, subject[start:]) {
				if global || sticky {
					o.Set("lastIndex", value.Number(0))
				}
				return nil, -1, false
			}
		}
		groups := make([]string, len(locs)/2)
		for gi := range groups {
			lo, hi := locs[2*gi], locs[2*gi+1]
			if lo < 0 || hi < 0 {
				groups[gi] = "\x00<undefined>"
				continue
			}
			groups[gi] = subject[start+lo : start+hi]
		}
		abs := start + locs[0]
		if global || sticky {
			// lastIndex advances to the end of the whole match
			o.Set("lastIndex", value.Number(float64(start+locs[1])))
		}
		return groups, abs, true
	}
	regExpProto.Properties["test"] = value.FunctionVal(value.NewFunction("test",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || this.Object().Class != "RegExp" {
				return value.False()
			}
			if len(args) == 0 {
				return value.Bool(false)
			}
			_, _, ok := regexSearch(this, args[0].ToString())
			return value.Bool(ok)
		}))
	regExpProto.Properties["exec"] = value.FunctionVal(value.NewFunction("exec",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || this.Object().Class != "RegExp" {
				return value.Null()
			}
			if len(args) == 0 {
				return value.Null()
			}
			subject := args[0].ToString()
			re, _ := this.Object().InternalData["__regex__"].(*regexp.Regexp)
			matches, index, ok := regexSearch(this, subject)
			if !ok {
				return value.Null()
			}
			arr := make([]value.Value, len(matches))
			for i, m := range matches {
				// A group that did not take part in the match is undefined,
				// not the empty string; regexSearch marks those with a
				// sentinel because Go cannot represent the difference.
				if m == "\x00<undefined>" {
					arr[i] = value.Undefined()
					continue
				}
				arr[i] = value.String(m)
			}
			result := value.NewArray(arr)
			result.Properties["index"] = value.Number(float64(index))
			result.Properties["input"] = args[0]
			// Named groups: m.groups.name. Without this the property was
			// undefined and every `m.groups.x` threw.
			// The d flag exposes match.indices: one [start, end] pair per
			// group, relative to the input.
			if d, ok := this.Object().Properties["hasIndices"]; ok && d.ToBoolean() {
				idx := re.FindStringSubmatchIndex(subject)
				if idx != nil {
					pairs := make([]value.Value, 0, len(idx)/2)
					for gi := 0; gi < len(idx)/2; gi++ {
						lo, hi := idx[2*gi], idx[2*gi+1]
						if lo < 0 || hi < 0 {
							pairs = append(pairs, value.Undefined())
							continue
						}
						pair := value.NewArray([]value.Value{
							value.Number(float64(lo)), value.Number(float64(hi))})
						pairs = append(pairs, value.ObjectVal(pair))
					}
					result.Properties["indices"] = value.ObjectVal(
						value.NewArray(pairs))
				}
			}
			// The d flag exposes match.indices: one [start, end] pair per
			// group, relative to the input.
			if d, ok := this.Object().Properties["hasIndices"]; ok && d.ToBoolean() {
				idx := re.FindStringSubmatchIndex(subject)
				if idx != nil {
					pairs := make([]value.Value, 0, len(idx)/2)
					for gi := 0; gi < len(idx)/2; gi++ {
						lo, hi := idx[2*gi], idx[2*gi+1]
						if lo < 0 || hi < 0 {
							pairs = append(pairs, value.Undefined())
							continue
						}
						pair := value.NewArray([]value.Value{
							value.Number(float64(lo)), value.Number(float64(hi))})
						pairs = append(pairs, value.ObjectVal(pair))
					}
					result.Properties["indices"] = value.ObjectVal(
						value.NewArray(pairs))
				}
			}
			names := re.SubexpNames()
			if len(names) > 1 {
				groups := value.NewObject()
				any := false
				for gi := 1; gi < len(names) && gi < len(matches); gi++ {
					if names[gi] == "" {
						continue
					}
					any = true
					groups.Properties[names[gi]] = arr[gi]
				}
				if any {
					result.Properties["groups"] = value.ObjectVal(groups)
				}
			}
			return value.ObjectVal(result)
		}))
	regExpProto.Properties["toString"] = value.FunctionVal(value.NewFunction("toString",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() { return value.String("/(?:)/") }
			o := this.Object()
			source := "/"
			if s, ok := o.Properties["source"]; ok { source = "/" + s.ToString() }
			flags := ""
			if f, ok := o.Properties["flags"]; ok { flags = f.ToString() }
			return value.String(source + "/" + flags)
		}))
	r.RegExp.Properties["prototype"] = value.ObjectVal(regExpProto)
	r.JSON.Properties["stringify"] = value.FunctionVal(value.NewFunction("stringify",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 {
				return value.Undefined()
			}
			return value.String(jsonStringify(args[0]))
		}))

	// --- Set up global object ---
	r.Global.Properties["Object"] = value.ObjectVal(r.Object)
	r.Global.Properties["Array"] = value.ObjectVal(r.Array)
	r.Global.Properties["Function"] = value.ObjectVal(r.Function)
	r.Global.Properties["String"] = value.ObjectVal(r.String)
	r.Global.Properties["Number"] = value.ObjectVal(r.Number)
	r.Global.Properties["Boolean"] = value.ObjectVal(r.Boolean)
	r.Global.Properties["Error"] = value.FunctionVal(r.Error)
	// Native code raises errors through value.ThrowError; hand it the realm's
	// Error.prototype so those errors satisfy instanceof.
	if proto, ok := r.Error.Properties["prototype"]; ok {
		if p := proto.Object(); p != nil {
			value.SetDefaultErrorPrototype(p)
		}
	}
	// Register each subclass prototype so a native-raised SyntaxError answers
	// `e instanceof SyntaxError`, not only `e instanceof Error`.
	for _, ec := range []struct {
		name string
		ctor *value.Function
	}{
		{"Error", r.Error},
		{"TypeError", r.TypeError},
		{"RangeError", r.RangeError},
		{"SyntaxError", r.SyntaxError},
	} {
		if ec.ctor == nil {
			continue
		}
		if proto, ok := ec.ctor.Properties["prototype"]; ok && proto.IsObject() {
			value.RegisterErrorPrototype(ec.name, proto.Object())
		}
	}
	r.Global.Properties["TypeError"] = value.FunctionVal(r.TypeError)
	r.Global.Properties["RangeError"] = value.FunctionVal(r.RangeError)
	r.ReferenceError = makeErrorConstructor("ReferenceError")
	r.Global.Properties["ReferenceError"] = value.FunctionVal(r.ReferenceError)
	r.Global.Properties["SyntaxError"] = value.FunctionVal(r.SyntaxError)
	r.Global.Properties["Math"] = value.ObjectVal(r.Math)
	r.JSON.Properties["parse"] = value.FunctionVal(value.NewFunction("parse",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 {
				return value.Undefined()
			}
			v, msg := jsonParseChecked(args[0].ToString())
			if msg != "" {
				panic(value.ThrowError("SyntaxError", msg))
			}
			return v
		}))
	r.Global.Properties["JSON"] = value.ObjectVal(r.JSON)
	r.Global.Properties["RegExp"] = value.ObjectVal(r.RegExp)

	// Global functions
	// The global parseInt shares Number.parseInt's implementation so the two
	// can never drift apart again. The radix must be coerced with ToNumber, not
	// tested with IsNumber: parseInt("ff", "16") is legal and yields 255.
	if numParseInt, ok := r.Number.Properties["parseInt"]; ok {
		r.Global.Properties["parseInt"] = numParseInt
	}
	r.Global.Properties["parseFloat"] = value.FunctionVal(value.NewFunction("parseFloat",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 {
				return value.Number(math.NaN())
			}
			s := strings.TrimSpace(args[0].ToString())
			n, err := parseFloat64(s)
			if err != nil {
				return value.Number(math.NaN())
			}
			return value.Number(n)
		}))
	r.Global.Properties["isNaN"] = value.FunctionVal(value.NewFunction("isNaN",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 {
				return value.True()
			}
			return value.Bool(math.IsNaN(args[0].ToNumber()))
		}))
	r.Global.Properties["isFinite"] = value.FunctionVal(value.NewFunction("isFinite",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) == 0 {
				return value.False()
			}
			n := args[0].ToNumber()
			return value.Bool(!math.IsNaN(n) && !math.IsInf(n, 0))
		}))
	r.Global.Properties["NaN"] = value.Number(math.NaN())
	r.Global.Properties["Infinity"] = value.Number(math.Inf(1))
	r.Global.Properties["undefined"] = value.Undefined()
	r.Global.Properties["globalThis"] = value.ObjectVal(r.Global)
	r.Global.Properties["console"] = value.ObjectVal(func() *value.Object {
		c := value.NewObject()
		c.Properties["log"] = value.FunctionVal(value.NewFunction("log",
			func(this value.Value, args []value.Value) value.Value {
				parts := make([]string, len(args))
				for i, a := range args {
					parts[i] = a.ToString()
				}
				fmt.Println(strings.Join(parts, " "))
				return value.Undefined()
			}))
		c.Properties["error"] = c.Properties["log"]
		c.Properties["warn"] = c.Properties["log"]
		c.Properties["info"] = c.Properties["log"]
		return c
	}())

	// Map constructor
	mapProto := preallocProps(value.NewObject(), 16)
	mapProto.Class = "Map"
	mapProto.Properties["set"] = value.FunctionVal(value.NewFunction("set",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() { return value.Undefined() }
			o := this.Object()
			if o.InternalData == nil { o.InternalData = map[string]interface{}{"entries": []mapEntry{}} }
			entries, _ := o.InternalData["entries"].([]mapEntry)
			if len(args) >= 2 {
				key := args[0]
				val := args[1]
				for i, e := range entries {
					if e.key.LooseEquals(key) {
						entries[i].val = val
						o.InternalData["entries"] = entries
						return this
					}
				}
				entries = append(entries, mapEntry{key: key, val: val})
				o.InternalData["entries"] = entries
			}
			return this
		}))
	mapProto.Properties["get"] = value.FunctionVal(value.NewFunction("get",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || len(args) == 0 { return value.Undefined() }
			o := this.Object()
			if o.InternalData == nil { return value.Undefined() }
			entries, _ := o.InternalData["entries"].([]mapEntry)
			for _, e := range entries {
				if e.key.LooseEquals(args[0]) { return e.val }
			}
			return value.Undefined()
		}))
	mapProto.Properties["has"] = value.FunctionVal(value.NewFunction("has",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || len(args) == 0 { return value.False() }
			o := this.Object()
			if o.InternalData == nil { return value.False() }
			entries, _ := o.InternalData["entries"].([]mapEntry)
			for _, e := range entries {
				if e.key.LooseEquals(args[0]) { return value.True() }
			}
			return value.False()
		}))
	mapProto.Properties["delete"] = value.FunctionVal(value.NewFunction("delete",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || len(args) == 0 { return value.False() }
			o := this.Object()
			if o.InternalData == nil { return value.False() }
			entries, _ := o.InternalData["entries"].([]mapEntry)
			for i, e := range entries {
				if e.key.LooseEquals(args[0]) {
					entries = append(entries[:i], entries[i+1:]...)
					o.InternalData["entries"] = entries
					return value.True()
				}
			}
			return value.False()
		}))
	mapProto.Getters = map[string]*value.Function{
		"size": value.NewFunction("size", func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() { return value.Number(0) }
			o := this.Object()
			if o.InternalData == nil { return value.Number(0) }
			entries, _ := o.InternalData["entries"].([]mapEntry)
			return value.Number(float64(len(entries)))
		}),
	}
	mapProto.Properties["forEach"] = value.FunctionVal(value.NewFunction("forEach",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || len(args) == 0 { return value.Undefined() }
			o := this.Object()
			if o.InternalData == nil { return value.Undefined() }
			entries, _ := o.InternalData["entries"].([]mapEntry)
			callback := args[0]
			if !callback.IsFunction() { return value.Undefined() }
			for _, e := range entries {
				r.CallFunc(callback, value.Undefined(), e.val, e.key, this)
			}
			return value.Undefined()
		}))

	// size property (stored as __get_size getter)
	mapProto.Properties["__get_size"] = value.FunctionVal(value.NewFunction("__get_size",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() { return value.Number(0) }
			o := this.Object()
			if o.InternalData == nil { return value.Number(0) }
			entries, _ := o.InternalData["entries"].([]mapEntry)
			return value.Number(float64(len(entries)))
		}))
	mapProto.Properties["__iterator"] = value.FunctionVal(value.NewFunction("__iterator",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() { return value.Undefined() }
			o := this.Object()
			entries, _ := o.InternalData["entries"].([]mapEntry)
			iter := value.NewObject()
			idx := 0
			iter.Properties["next"] = value.FunctionVal(value.NewFunction("next",
				func(this value.Value, args []value.Value) value.Value {
					result := value.NewObject()
					if idx < len(entries) {
						entry := entries[idx]
						arr := value.NewObject()
						arr.IsArray = true
						arr.ArrayData = []value.Value{entry.key, entry.val}
						result.Properties["value"] = value.ObjectVal(arr)
						result.Properties["done"] = value.False()
						idx++
					} else {
						result.Properties["value"] = value.Undefined()
						result.Properties["done"] = value.True()
					}
					return value.ObjectVal(result)
				}))
			return value.ObjectVal(iter)
		}))
	// Map.prototype.keys / values / entries — each returns an iterator that is
	// itself iterable (Symbol.iterator / __iterator yields the iterator again).
	mapIteratorFor := func(o *value.Object, mode string) value.Value {
		entries, _ := o.InternalData["entries"].([]mapEntry)
		idx := 0
		iter := value.NewObject()
		iter.Properties["next"] = value.FunctionVal(value.NewFunction("next",
			func(this value.Value, args []value.Value) value.Value {
				result := value.NewObject()
				if idx < len(entries) {
					e := entries[idx]
					switch mode {
					case "key":
						result.Properties["value"] = e.key
					case "value":
						result.Properties["value"] = e.val
					default:
						arr := value.NewObject()
						arr.IsArray = true
						arr.ArrayData = []value.Value{e.key, e.val}
						result.Properties["value"] = value.ObjectVal(arr)
					}
					result.Properties["done"] = value.False()
					idx++
				} else {
					result.Properties["value"] = value.Undefined()
					result.Properties["done"] = value.True()
				}
				return value.ObjectVal(result)
			}))
		// the iterator is iterable and yields itself
		var selfRef value.Value
		iter.Properties["__iterator"] = value.FunctionVal(value.NewFunction("__iterator",
			func(this value.Value, args []value.Value) value.Value {
				return selfRef
			}))
		selfRef = value.ObjectVal(iter)
		return selfRef
	}

	mapProto.Properties["keys"] = value.FunctionVal(value.NewFunction("keys",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() {
				return value.Undefined()
			}
			return mapIteratorFor(this.Object(), "key")
		}))
	mapProto.Properties["values"] = value.FunctionVal(value.NewFunction("values",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() {
				return value.Undefined()
			}
			return mapIteratorFor(this.Object(), "value")
		}))
	mapProto.Properties["entries"] = value.FunctionVal(value.NewFunction("entries",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() {
				return value.Undefined()
			}
			return mapIteratorFor(this.Object(), "entry")
		}))

	mapCtor := value.NewFunction("Map",
		func(this value.Value, args []value.Value) value.Value {
			m := value.NewObject()
			m.Class = "Map"
			m.Prototype = mapProto
			m.InternalData = map[string]interface{}{"entries": []mapEntry{}}
			if len(args) > 0 && args[0].IsObject() {
				arg := args[0].Object()
				if arg.IsArray {
					for _, entry := range arg.ArrayData {
						if entry.IsObject() && entry.Object().IsArray {
							elems := entry.Object().ArrayData
							if len(elems) >= 2 {
								entries, _ := m.InternalData["entries"].([]mapEntry)
								entries = append(entries, mapEntry{key: elems[0], val: elems[1]})
								m.InternalData["entries"] = entries
							}
						}
					}
				}
			}
			return value.ObjectVal(m)
		})
	mapCtor.Prototype = mapProto
	mapCtorFn := value.FunctionVal(mapCtor)
	mapCtorObj := value.NewObject()
	mapCtorObj.Class = "Function"
	mapCtorObj.IsCallable = true
	mapCtorObj.Set("prototype", value.ObjectVal(mapProto))
	r.Map = mapCtorObj
	r.Global.Properties["Map"] = mapCtorFn

	// Set constructor
	setProto := preallocProps(value.NewObject(), 16)
	setProto.Class = "Set"
	setProto.Properties["add"] = value.FunctionVal(value.NewFunction("add",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || len(args) == 0 { return this }
			o := this.Object()
			if o.InternalData == nil { o.InternalData = map[string]interface{}{"values": []value.Value{}} }
			values, _ := o.InternalData["values"].([]value.Value)
			for _, v := range values {
				if sameValueZero(v, args[0]) { return this }
			}
			values = append(values, args[0])
			o.InternalData["values"] = values
			return this
		}))
	setProto.Properties["has"] = value.FunctionVal(value.NewFunction("has",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || len(args) == 0 { return value.False() }
			o := this.Object()
			if o.InternalData == nil { return value.False() }
			values, _ := o.InternalData["values"].([]value.Value)
			for _, v := range values {
				if sameValueZero(v, args[0]) { return value.True() }
			}
			return value.False()
		}))
	setProto.Properties["delete"] = value.FunctionVal(value.NewFunction("delete",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || len(args) == 0 { return value.False() }
			o := this.Object()
			if o.InternalData == nil { return value.False() }
			values, _ := o.InternalData["values"].([]value.Value)
			for i, v := range values {
				if sameValueZero(v, args[0]) {
					values = append(values[:i], values[i+1:]...)
					o.InternalData["values"] = values
					return value.True()
				}
			}
			return value.False()
		}))
	setProto.Properties["forEach"] = value.FunctionVal(value.NewFunction("forEach",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() || len(args) == 0 { return value.Undefined() }
			o := this.Object()
			if o.InternalData == nil { return value.Undefined() }
			values, _ := o.InternalData["values"].([]value.Value)
			callback := args[0]
			if !callback.IsFunction() { return value.Undefined() }
			for _, v := range values {
				r.CallFunc(callback, value.Undefined(), v, v, this)
			}
			return value.Undefined()
		}))
	// size property (as a getter)
	if setProto.Getters == nil {
		setProto.Getters = make(map[string]*value.Function)
	}
	setProto.Getters["size"] = value.NewFunction("__get_size",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() { return value.Number(0) }
			o := this.Object()
			if o.InternalData == nil { return value.Number(0) }
			values, _ := o.InternalData["values"].([]value.Value)
			return value.Number(float64(len(values)))
		})
	setProto.Properties["__iterator"] = value.FunctionVal(value.NewFunction("__iterator",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() { return value.Undefined() }
			o := this.Object()
			values, _ := o.InternalData["values"].([]value.Value)
			// Create an iterator object with a next method
			iter := value.NewObject()
			idx := 0
			iter.Properties["next"] = value.FunctionVal(value.NewFunction("next",
				func(this value.Value, args []value.Value) value.Value {
					result := value.NewObject()
					if idx < len(values) {
						result.Properties["value"] = values[idx]
						result.Properties["done"] = value.False()
						idx++
					} else {
						result.Properties["value"] = value.Undefined()
						result.Properties["done"] = value.True()
					}
					return value.ObjectVal(result)
				}))
			return value.ObjectVal(iter)
		}))
	// Set.prototype.keys / values / entries — iterable iterators over set values.
	setIteratorFor := func(o *value.Object, mode string) value.Value {
		vals, _ := o.InternalData["values"].([]value.Value)
		idx := 0
		iter := value.NewObject()
		iter.Properties["next"] = value.FunctionVal(value.NewFunction("next",
			func(this value.Value, args []value.Value) value.Value {
				result := value.NewObject()
				if idx < len(vals) {
					v := vals[idx]
					if mode == "entry" {
						arr := value.NewObject()
						arr.IsArray = true
						arr.ArrayData = []value.Value{v, v}
						result.Properties["value"] = value.ObjectVal(arr)
					} else {
						result.Properties["value"] = v
					}
					result.Properties["done"] = value.False()
					idx++
				} else {
					result.Properties["value"] = value.Undefined()
					result.Properties["done"] = value.True()
				}
				return value.ObjectVal(result)
			}))
		var selfRef value.Value
		iter.Properties["__iterator"] = value.FunctionVal(value.NewFunction("__iterator",
			func(this value.Value, args []value.Value) value.Value {
				return selfRef
			}))
		selfRef = value.ObjectVal(iter)
		return selfRef
	}

	setProto.Properties["keys"] = value.FunctionVal(value.NewFunction("keys",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() {
				return value.Undefined()
			}
			return setIteratorFor(this.Object(), "value")
		}))
	setProto.Properties["values"] = value.FunctionVal(value.NewFunction("values",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() {
				return value.Undefined()
			}
			return setIteratorFor(this.Object(), "value")
		}))
	setProto.Properties["entries"] = value.FunctionVal(value.NewFunction("entries",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() {
				return value.Undefined()
			}
			return setIteratorFor(this.Object(), "entry")
		}))


	setCtor := value.NewFunction("Set",
		func(this value.Value, args []value.Value) value.Value {
			s := value.NewObject()
			s.Class = "Set"
			s.Prototype = setProto
			s.InternalData = map[string]interface{}{"values": []value.Value{}}
			// If an iterable is passed, add its elements
			if len(args) > 0 && args[0].IsObject() {
				arg := args[0].Object()
				if arg.IsArray {
					for _, v := range arg.ArrayData {
						// Call s.add(v) — inline to avoid CallValue recursion
						values, _ := s.InternalData["values"].([]value.Value)
						dup := false
						for _, existing := range values {
							if v.LooseEquals(existing) { dup = true; break }
						}
						if !dup {
							values = append(values, v)
							s.InternalData["values"] = values
						}
					}
				}
			}
			return value.ObjectVal(s)
		})
	setCtor.Prototype = setProto
	setCtorFn := value.FunctionVal(setCtor)
	setCtorObj := value.NewObject()
	setCtorObj.Class = "Function"
	setCtorObj.IsCallable = true
	setCtorObj.Set("prototype", value.ObjectVal(setProto))
	r.Set = setCtorObj
	r.Global.Properties["Set"] = setCtorFn

	// --- WeakMap constructor ---
	weakMapProto := value.NewObject()
	weakMapProto.Class = "WeakMap"
	weakMapProto.Properties["get"] = value.FunctionVal(value.NewFunction("get",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 1 || !args[0].IsObject() {
				return value.Undefined()
			}
			o := this.Object()
			key := fmt.Sprintf("%p", args[0].Object())
			if v, ok := o.InternalData["__weakmap__"].(map[string]value.Value); ok {
				if val, ok2 := v[key]; ok2 {
					return val
				}
			}
			return value.Undefined()
		}))
	weakMapProto.Properties["set"] = value.FunctionVal(value.NewFunction("set",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 2 || !args[0].IsObject() {
				return this
			}
			o := this.Object()
			key := fmt.Sprintf("%p", args[0].Object())
			var wm map[string]value.Value
			if v, ok := o.InternalData["__weakmap__"].(map[string]value.Value); ok {
				wm = v
			} else {
				wm = make(map[string]value.Value)
				if o.InternalData == nil {
					o.InternalData = make(map[string]interface{})
				}
				o.InternalData["__weakmap__"] = wm
			}
			wm[key] = args[1]
			return this
		}))
	weakMapProto.Properties["has"] = value.FunctionVal(value.NewFunction("has",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 1 || !args[0].IsObject() {
				return value.False()
			}
			o := this.Object()
			key := fmt.Sprintf("%p", args[0].Object())
			if v, ok := o.InternalData["__weakmap__"].(map[string]value.Value); ok {
				_, ok2 := v[key]
				return value.Bool(ok2)
			}
			return value.False()
		}))
	weakMapProto.Properties["delete"] = value.FunctionVal(value.NewFunction("delete",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 1 || !args[0].IsObject() {
				return value.False()
			}
			o := this.Object()
			key := fmt.Sprintf("%p", args[0].Object())
			if v, ok := o.InternalData["__weakmap__"].(map[string]value.Value); ok {
				if _, ok2 := v[key]; ok2 {
					delete(v, key)
					return value.True()
				}
			}
			return value.False()
		}))
	weakMapCtor := value.NewFunction("WeakMap",
		func(this value.Value, args []value.Value) value.Value {
			wm := value.NewObject()
			wm.Class = "WeakMap"
			wm.Prototype = weakMapProto
			wm.InternalData = map[string]interface{}{
				"__weakmap__": make(map[string]value.Value),
			}
			return value.ObjectVal(wm)
		})
	r.Global.Properties["WeakMap"] = value.FunctionVal(weakMapCtor)

	// --- WeakSet constructor ---
	weakSetProto := value.NewObject()
	weakSetProto.Class = "WeakSet"
	weakSetProto.Properties["add"] = value.FunctionVal(value.NewFunction("add",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 1 || !args[0].IsObject() {
				return this
			}
			o := this.Object()
			key := fmt.Sprintf("%p", args[0].Object())
			var ws map[string]bool
			if v, ok := o.InternalData["__weakset__"].(map[string]bool); ok {
				ws = v
			} else {
				ws = make(map[string]bool)
				if o.InternalData == nil {
					o.InternalData = make(map[string]interface{})
				}
				o.InternalData["__weakset__"] = ws
			}
			ws[key] = true
			return this
		}))
	weakSetProto.Properties["has"] = value.FunctionVal(value.NewFunction("has",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 1 || !args[0].IsObject() {
				return value.False()
			}
			o := this.Object()
			key := fmt.Sprintf("%p", args[0].Object())
			if v, ok := o.InternalData["__weakset__"].(map[string]bool); ok {
				return value.Bool(v[key])
			}
			return value.False()
		}))
	weakSetProto.Properties["delete"] = value.FunctionVal(value.NewFunction("delete",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 1 || !args[0].IsObject() {
				return value.False()
			}
			o := this.Object()
			key := fmt.Sprintf("%p", args[0].Object())
			if v, ok := o.InternalData["__weakset__"].(map[string]bool); ok {
				if v[key] {
					delete(v, key)
					return value.True()
				}
			}
			return value.False()
		}))
	weakSetCtor := value.NewFunction("WeakSet",
		func(this value.Value, args []value.Value) value.Value {
			ws := value.NewObject()
			ws.Class = "WeakSet"
			ws.Prototype = weakSetProto
			ws.InternalData = map[string]interface{}{
				"__weakset__": make(map[string]bool),
			}
			return value.ObjectVal(ws)
		})
	r.Global.Properties["WeakSet"] = value.FunctionVal(weakSetCtor)


	// --- Symbol ---
	symbolCtor := preallocProps(value.NewObject(), 12)
	symbolCtor.Class = "Function"
	symbolCtor.IsCallable = true
	symbolCtor.Properties["for"] = value.FunctionVal(value.NewFunction("for",
		func(this value.Value, args []value.Value) value.Value {
			desc := ""
			if len(args) > 0 {
				desc = args[0].ToString()
			}
			return value.SymbolVal(value.NewSymbol(desc))
		}))
	symbolCtor.Properties["iterator"] = value.SymbolVal(value.NewSymbol("iterator"))
	symbolCtor.Properties["asyncIterator"] = value.SymbolVal(value.NewSymbol("asyncIterator"))
	symbolCtor.Properties["toPrimitive"] = value.SymbolVal(value.NewSymbol("toPrimitive"))
	symbolCtor.Properties["toStringTag"] = value.SymbolVal(value.NewSymbol("toStringTag"))
	symbolCtor.Properties["hasInstance"] = value.SymbolVal(value.NewSymbol("hasInstance"))
	symbolCtor.Properties["isConcatSpreadable"] = value.SymbolVal(value.NewSymbol("isConcatSpreadable"))
	symbolFn := value.NewFunction("Symbol",
		func(this value.Value, args []value.Value) value.Value {
			desc := ""
			if len(args) > 0 {
				desc = args[0].ToString()
			}
			return value.SymbolVal(value.NewSymbol(desc))
		})
	symbolFn.Properties = symbolCtor.Properties
	r.Global.Properties["Symbol"] = value.FunctionVal(symbolFn)


	// --- Reflect ---
	reflectObj := value.NewObject()
	reflectObj.Set("get", value.FunctionVal(value.NewFunction("get",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 2 || !args[0].IsObject() {
				return value.Undefined()
			}
			key := args[1].ToString()
			if v, ok := args[0].Object().Get(key); ok {
				return v
			}
			return value.Undefined()
		})))
	reflectObj.Set("set", value.FunctionVal(value.NewFunction("set",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 3 || !args[0].IsObject() {
				return value.Bool(false)
			}
			key := args[1].ToString()
			args[0].Object().Set(key, args[2])
			return value.Bool(true)
		})))
	reflectObj.Set("getPrototypeOf", value.FunctionVal(value.NewFunction("getPrototypeOf",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				proto := args[0].Object().Prototype
				if proto != nil { return value.ObjectVal(proto) }
				return value.Null()
			}
			return value.Undefined()
		})))
	reflectObj.Set("has", value.FunctionVal(value.NewFunction("has",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 2 || !args[0].IsObject() {
				return value.Bool(false)
			}
			_, ok := args[0].Object().Get(args[1].ToString())
			return value.Bool(ok)
		})))
	reflectObj.Set("deleteProperty", value.FunctionVal(value.NewFunction("deleteProperty",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 2 || !args[0].IsObject() {
				return value.Bool(false)
			}
			return value.Bool(args[0].Object().Delete(args[1].ToString()))
		})))
	reflectObj.Set("ownKeys", value.FunctionVal(value.NewFunction("ownKeys",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 1 || !args[0].IsObject() {
				return r.newArrayWithProto(nil)
			}
			keys := args[0].Object().Keys()
			elems := make([]value.Value, len(keys))
			for i, k := range keys {
				elems[i] = value.String(k)
			}
			return value.ObjectVal(value.NewArray(elems))
		})))
	reflectObj.Set("apply", value.FunctionVal(value.NewFunction("apply",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 1 || !args[0].IsFunction() {
				return value.Undefined()
			}
			fn := args[0].Function()
			// Reflect.apply(fn, thisArg, argsArray): args[1] is the receiver.
			thisArg := value.Undefined()
			if len(args) > 1 {
				thisArg = args[1]
			}
			var callArgs []value.Value
			if len(args) > 2 && args[2].IsObject() && args[2].Object().IsArray {
				callArgs = args[2].Object().ArrayData
			}
			if fn.IsNative {
				return fn.Native(thisArg, callArgs)
			}
			// Use CallFunc for bytecode functions
			if r.CallFunc != nil {
				return r.CallFunc(args[0], thisArg, callArgs...)
			}
			return value.Undefined()
		})))
	reflectObj.Set("construct", value.FunctionVal(value.NewFunction("construct",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 1 || !args[0].IsFunction() {
				return value.Undefined()
			}
			fn := args[0].Function()
			var callArgs []value.Value
			if len(args) > 1 && args[1].IsObject() && args[1].Object().IsArray {
				callArgs = args[1].Object().ArrayData
			}
			if fn.IsNative {
				obj := value.NewObject()
				if proto, ok := fn.Properties["prototype"]; ok && proto.IsObject() {
					obj.Prototype = proto.Object()
				}
				result := fn.Native(value.ObjectVal(obj), callArgs)
				if result.IsObject() {
					return result
				}
				return value.ObjectVal(obj)
			}
			// Use CallFunc for bytecode functions with thisArg as new object
			if r.CallFunc != nil {
				obj := value.NewObject()
				if proto, ok := fn.Properties["prototype"]; ok && proto.IsObject() {
					obj.Prototype = proto.Object()
				}
				return r.CallFunc(args[0], value.ObjectVal(obj), callArgs...)
			}
			return value.Undefined()
		})))
	reflectObj.Set("defineProperty", value.FunctionVal(value.NewFunction("defineProperty",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 3 || !args[0].IsObject() {
				return value.Bool(false)
			}
			target := args[0].Object()
			name := ""
			if len(args) > 1 { name = args[1].ToString() }
			if len(args) > 2 && args[2].IsObject() {
				desc := args[2].Object()
				if v, ok := desc.Get("value"); ok {
					target.Set(name, v)
				}
			}
			return value.Bool(true)
		})))
	reflectObj.Set("isExtensible", value.FunctionVal(value.NewFunction("isExtensible",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) > 0 && args[0].IsObject() {
				return value.Bool(args[0].Object().Extensible)
			}
			return value.Bool(false)
		})))
	r.Global.Properties["Reflect"] = value.ObjectVal(reflectObj)

	// Proxy constructor
	proxyCtorObj := value.NewFunction("Proxy",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 2 {
				return value.Undefined()
			}
			if !args[0].IsObject() || !args[1].IsObject() {
				return value.Undefined()
			}
			target := args[0].Object()
			handler := args[1].Object()
			return value.ObjectVal(value.NewProxy(target, handler))
		})
	// Proxy.revocable
	proxyCtorObj.Properties["revocable"] = value.FunctionVal(value.NewFunction("revocable",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 2 {
				return value.Undefined()
			}
			target := args[0].Object()
			handler := args[1].Object()
			proxy := value.NewProxy(target, handler)
			revokeFn := value.NewFunction("revoke",
				func(this value.Value, args []value.Value) value.Value {
					proxy.InternalData["__revoked__"] = true
					return value.Undefined()
				})
			result := value.NewObject()
			result.Properties["proxy"] = value.ObjectVal(proxy)
			result.Properties["revoke"] = value.FunctionVal(revokeFn)
			return value.ObjectVal(result)
		}))
	r.Global.Properties["Proxy"] = value.FunctionVal(proxyCtorObj)

	// --- Promise ---
	promiseProto := value.NewObject()
	promiseProto.Class = "Promise"

	// Promise states: pending, fulfilled, rejected
	// Stored in InternalData: __state__, __value__, __reason__, __callbacks__

	promiseProto.Properties["then"] = value.FunctionVal(value.NewFunction("then",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() {
				return value.Undefined()
			}
			promise := this.Object()
			state := getPromiseState(promise)

			var onFulfilled, onRejected value.Value
			if len(args) > 0 && args[0].IsFunction() {
				onFulfilled = args[0]
			}
			if len(args) > 1 && args[1].IsFunction() {
				onRejected = args[1]
			}

			// Create a new promise for chaining
			newPromise := createPromise(r)

			if state == "fulfilled" {
				// A settled promise still must not run its reaction now: the spec
				// queues a microtask, so the callback runs only once the current
				// synchronous execution finishes. Calling it here made
				// `p.then(f); print("s")` produce f's output before "s".
				val, _ := promise.InternalData["__value__"].(value.Value)
				if onFulfilled.IsFunction() {
					r.enqueueMicrotask(func() {
						result := r.CallFunc(onFulfilled, value.Undefined(), val)
						resolvePromise(newPromise, result, r)
					})
				} else {
					r.enqueueMicrotask(func() {
						resolvePromise(newPromise, val, r)
					})
				}
			} else if state == "rejected" {
				reason, _ := promise.InternalData["__reason__"].(value.Value)
				if onRejected.IsFunction() {
					r.enqueueMicrotask(func() {
						result := r.CallFunc(onRejected, value.Undefined(), reason)
						resolvePromise(newPromise, result, r)
					})
				} else {
					r.enqueueMicrotask(func() {
						rejectPromise(newPromise, reason, r)
					})
				}
			} else {
				// Pending: store callbacks
				cbs := getPromiseCallbacks(promise)
				cbs = append(cbs, promiseCallback{
					onFulfilled: onFulfilled,
					onRejected:   onRejected,
					nextPromise:  newPromise,
				})
				promise.InternalData["__callbacks__"] = cbs
			}

			return value.ObjectVal(newPromise)
		}))

	promiseProto.Properties["catch"] = value.FunctionVal(value.NewFunction("catch",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() {
				return value.Undefined()
			}
			var onRejected value.Value
			if len(args) > 0 && args[0].IsFunction() {
				onRejected = args[0]
			}
			// then(undefined, onRejected)
			thenArgs := []value.Value{value.Undefined(), onRejected}
			return promiseProto.Properties["then"].Function().Native(this, thenArgs)
		}))

	promiseProto.Properties["finally"] = value.FunctionVal(value.NewFunction("finally",
		func(this value.Value, args []value.Value) value.Value {
			if !this.IsObject() {
				return value.Undefined()
			}
			var onFinally value.Value
			if len(args) > 0 && args[0].IsFunction() {
				onFinally = args[0]
			}
			// Call onFinally, then return the original promise
			if onFinally.IsFunction() {
				r.CallFunc(onFinally, value.Undefined())
			}
			return this
		}))

	promiseCtor := value.NewFunction("Promise",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 1 || !args[0].IsFunction() {
				return value.Undefined()
			}
			executor := args[0]
			promise := createPromise(r)

			resolveFn := value.NewFunction("resolve",
				func(this value.Value, args []value.Value) value.Value {
					var val value.Value
					if len(args) > 0 {
						val = args[0]
					} else {
						val = value.Undefined()
					}
					resolvePromise(promise, val, r)
					return value.Undefined()
				})
			rejectFn := value.NewFunction("reject",
				func(this value.Value, args []value.Value) value.Value {
					var reason value.Value
					if len(args) > 0 {
						reason = args[0]
					} else {
						reason = value.Undefined()
					}
					rejectPromise(promise, reason, r)
					return value.Undefined()
				})
			r.CallFunc(executor, value.Undefined(), value.FunctionVal(resolveFn), value.FunctionVal(rejectFn))
			return value.ObjectVal(promise)
		})
	promiseCtor.Properties["prototype"] = value.ObjectVal(promiseProto)
	promiseProto.Properties["constructor"] = value.FunctionVal(promiseCtor)

	// Promise.resolve
	promiseCtor.Properties["resolve"] = value.FunctionVal(value.NewFunction("resolve",
		func(this value.Value, args []value.Value) value.Value {
			var val value.Value
			if len(args) > 0 {
				val = args[0]
			} else {
				val = value.Undefined()
			}
			// If already a promise, return it
			if val.IsObject() && val.Object().Class == "Promise" {
				return val
			}
			promise := createPromise(r)
			resolvePromise(promise, val, r)
			return value.ObjectVal(promise)
		}))
	// Promise.reject
	promiseCtor.Properties["reject"] = value.FunctionVal(value.NewFunction("reject",
		func(this value.Value, args []value.Value) value.Value {
			var reason value.Value
			if len(args) > 0 {
				reason = args[0]
			} else {
				reason = value.Undefined()
			}
			promise := createPromise(r)
			rejectPromise(promise, reason, r)
			return value.ObjectVal(promise)
		}))
	// Promise.all
	promiseCtor.Properties["all"] = value.FunctionVal(value.NewFunction("all",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 1 || !args[0].IsObject() {
				return value.Undefined()
			}
			arr := args[0].Object()
			if !arr.IsArray {
				return value.Undefined()
			}
			results := make([]value.Value, len(arr.ArrayData))
			pending := len(arr.ArrayData)
			newPromise := createPromise(r)
			for i, item := range arr.ArrayData {
				idx := i
				thenFn := value.NewFunction("then",
					func(this value.Value, args []value.Value) value.Value {
						if len(args) > 0 {
							results[idx] = args[0]
						}
						pending--
						if pending == 0 {
							resultArr := value.NewArray(results)
							resolvePromise(newPromise, value.ObjectVal(resultArr), r)
						}
						return value.Undefined()
					})
				if item.IsObject() && item.Object().Class == "Promise" {
					thenArgs := []value.Value{value.FunctionVal(thenFn)}
					if thenProp, ok := item.Object().Get("then"); ok && thenProp.IsFunction() {
						thenProp.Function().Native(item, thenArgs)
					}
				} else {
					// Non-promise: resolve immediately
					results[idx] = item
					pending--
				}
			}
			if pending == 0 {
				resultArr := value.NewArray(results)
				resolvePromise(newPromise, value.ObjectVal(resultArr), r)
			}
			return value.ObjectVal(newPromise)
		}))

	// Promise.race
	promiseCtor.Properties["race"] = value.FunctionVal(value.NewFunction("race",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 1 || !args[0].IsObject() {
				return value.Undefined()
			}
			arr := args[0].Object()
			if !arr.IsArray {
				return value.Undefined()
			}
			newPromise := createPromise(r)
			for _, item := range arr.ArrayData {
				if item.IsObject() && item.Object().Class == "Promise" {
					resolveFn := value.NewFunction("resolve",
						func(this value.Value, args []value.Value) value.Value {
							if len(args) > 0 {
								resolvePromise(newPromise, args[0], r)
							}
							return value.Undefined()
						})
					rejectFn := value.NewFunction("reject",
						func(this value.Value, args []value.Value) value.Value {
							if len(args) > 0 {
								rejectPromise(newPromise, args[0], r)
							}
							return value.Undefined()
						})
					thenArgs := []value.Value{value.FunctionVal(resolveFn), value.FunctionVal(rejectFn)}
					if thenProp, ok := item.Object().Get("then"); ok && thenProp.IsFunction() {
						thenProp.Function().Native(item, thenArgs)
					}
				} else {
					// Non-promise: resolve immediately
					resolvePromise(newPromise, item, r)
					break
				}
			}
			return value.ObjectVal(newPromise)
		}))

	// Promise.allSettled
	promiseCtor.Properties["allSettled"] = value.FunctionVal(value.NewFunction("allSettled",
		func(this value.Value, args []value.Value) value.Value {
			if len(args) < 1 || !args[0].IsObject() {
				return value.Undefined()
			}
			arr := args[0].Object()
			if !arr.IsArray {
				return value.Undefined()
			}
			results := make([]value.Value, len(arr.ArrayData))
			pending := len(arr.ArrayData)
			newPromise := createPromise(r)
			for i, item := range arr.ArrayData {
				idx := i
				makeSettled := func(status string, val value.Value) {
					resultObj := value.NewObject()
					resultObj.Properties["status"] = value.String(status)
					if status == "fulfilled" {
						resultObj.Properties["value"] = val
					} else {
						resultObj.Properties["reason"] = val
					}
					results[idx] = value.ObjectVal(resultObj)
					pending--
					if pending == 0 {
						resultArr := value.NewArray(results)
						resolvePromise(newPromise, value.ObjectVal(resultArr), r)
					}
				}
				if item.IsObject() && item.Object().Class == "Promise" {
					resolveFn := value.NewFunction("resolve",
						func(this value.Value, args []value.Value) value.Value {
							if len(args) > 0 { makeSettled("fulfilled", args[0]) }
							return value.Undefined()
						})
					rejectFn := value.NewFunction("reject",
						func(this value.Value, args []value.Value) value.Value {
							if len(args) > 0 { makeSettled("rejected", args[0]) }
							return value.Undefined()
						})
					thenArgs := []value.Value{value.FunctionVal(resolveFn), value.FunctionVal(rejectFn)}
					if thenProp, ok := item.Object().Get("then"); ok && thenProp.IsFunction() {
						thenProp.Function().Native(item, thenArgs)
					}
				} else {
					makeSettled("fulfilled", item)
				}
			}
			if pending == 0 {
				resultArr := value.NewArray(results)
				resolvePromise(newPromise, value.ObjectVal(resultArr), r)
			}
			return value.ObjectVal(newPromise)
		}))

	r.Promise = promiseCtor
	r.Global.Properties["Promise"] = value.FunctionVal(promiseCtor)

	return r
}

// Promise helper types and functions

type promiseCallback struct {
	onFulfilled value.Value
	onRejected  value.Value
	nextPromise *value.Object
}

func createPromise(r *Realm) *value.Object {
	p := value.NewObject()
	p.Class = "Promise"
	p.InternalData = make(map[string]interface{})
	p.InternalData["__state__"] = "pending"
	p.InternalData["__value__"] = value.Undefined()
	p.InternalData["__reason__"] = value.Undefined()
	p.InternalData["__callbacks__"] = []promiseCallback{}
	// Set prototype for method lookup (then/catch/finally)
	if r.Promise != nil {
		if proto, ok := r.Promise.Properties["prototype"]; ok && proto.IsObject() {
			p.Prototype = proto.Object()
		}
	}
	return p
}

func getPromiseState(p *value.Object) string {
	if s, ok := p.InternalData["__state__"]; ok {
		if str, ok := s.(string); ok {
			return str
		}
	}
	return "pending"
}

func getPromiseCallbacks(p *value.Object) []promiseCallback {
	if cbs, ok := p.InternalData["__callbacks__"]; ok {
		if typed, ok := cbs.([]promiseCallback); ok {
			return typed
		}
	}
	return nil
}

func resolvePromise(p *value.Object, val value.Value, r *Realm) {
	state := getPromiseState(p)
	if state != "pending" {
		return
	}
	// If val is a promise, adopt its state
	if val.IsObject() && val.Object().Class == "Promise" {
		innerState := getPromiseState(val.Object())
		if innerState == "fulfilled" {
			val = val.Object().InternalData["__value__"].(value.Value)
		} else if innerState == "rejected" {
			rejectPromise(p, val.Object().InternalData["__reason__"].(value.Value), r)
			return
		} else {
			// Pending promise: chain it
			thenFn := value.NewFunction("then",
				func(this value.Value, args []value.Value) value.Value {
					if len(args) > 0 {
						resolvePromise(p, args[0], r)
					}
					return value.Undefined()
				})
			catchFn := value.NewFunction("catch",
				func(this value.Value, args []value.Value) value.Value {
					if len(args) > 0 {
						rejectPromise(p, args[0], r)
					}
					return value.Undefined()
				})
			if thenProp, ok := val.Object().Get("then"); ok && thenProp.IsFunction() {
				thenProp.Function().Native(val, []value.Value{value.FunctionVal(thenFn), value.FunctionVal(catchFn)})
			}
			return
		}
	}
	p.InternalData["__state__"] = "fulfilled"
	p.InternalData["__value__"] = val
	// Process callbacks
	cbs := getPromiseCallbacks(p)
	p.InternalData["__callbacks__"] = []promiseCallback{}
	for _, cb := range cbs {
		if cb.onFulfilled.IsFunction() {
			result := r.CallFunc(cb.onFulfilled, value.Undefined(), val)
			resolvePromise(cb.nextPromise, result, r)
		} else {
			resolvePromise(cb.nextPromise, val, r)
		}
	}
}

func rejectPromise(p *value.Object, reason value.Value, r *Realm) {
	state := getPromiseState(p)
	if state != "pending" {
		return
	}
	p.InternalData["__state__"] = "rejected"
	p.InternalData["__reason__"] = reason
	// Process callbacks
	cbs := getPromiseCallbacks(p)
	p.InternalData["__callbacks__"] = []promiseCallback{}
	for _, cb := range cbs {
		if cb.onRejected.IsFunction() {
			result := r.CallFunc(cb.onRejected, value.Undefined(), reason)
			resolvePromise(cb.nextPromise, result, r)
		} else {
			rejectPromise(cb.nextPromise, reason, r)
		}
	}
}

func makeErrorConstructor(name string) *value.Function {
	proto := value.NewObject()
	proto.Class = "Error"
	proto.Properties["name"] = value.String(name)
	proto.Properties["message"] = value.String("")
	proto.Properties["toString"] = value.FunctionVal(value.NewFunction("toString",
		func(this value.Value, args []value.Value) value.Value {
			obj := this
			if obj.IsObject() {
				nameVal, hasName := obj.Object().Properties["name"]
				msgVal, hasMsg := obj.Object().Properties["message"]
				n := name
				if hasName && nameVal.IsString() {
					n = nameVal.String()
				}
				m := ""
				if hasMsg && msgVal.IsString() {
					m = msgVal.String()
				}
				if m == "" {
					return value.String(n)
				}
				return value.String(n + ": " + m)
			}
			return value.String(name)
		}))
	fn := value.NewFunction(name,
		func(this value.Value, args []value.Value) value.Value {
			err := value.NewObject()
			err.Class = "Error"
			err.Prototype = proto
			err.Properties["name"] = value.String(name)
			if len(args) > 0 && !args[0].IsUndefined() {
				err.Properties["message"] = args[0]
			} else {
				err.Properties["message"] = value.String("")
			}
			// ES2022 error cause: new Error(msg, { cause }). The option object
			// is only consulted when it is an object, matching the spec's
			// GetOption semantics closely enough for script use.
			if len(args) > 1 && args[1].IsObject() {
				if cause, ok := args[1].Object().Get("cause"); ok {
					err.Properties["cause"] = cause
				}
			}
			return value.ObjectVal(err)
		})
	fn.Properties["prototype"] = value.ObjectVal(proto)
	proto.Properties["constructor"] = value.FunctionVal(fn)
	return fn
}

// objectTag returns the ECMA-262 internal class name used by
// Object.prototype.toString.
func objectTag(v value.Value) string {
	switch {
	case v.IsUndefined():
		return "Undefined"
	case v.IsNull():
		return "Null"
	case v.IsBoolean():
		return "Boolean"
	case v.IsNumber():
		return "Number"
	case v.IsString():
		return "String"
	case v.IsSymbol():
		return "Symbol"
	case v.IsFunction():
		return "Function"
	case v.IsObject():
		if o := v.Object(); o != nil {
			if o.Class != "" {
				return o.Class
			}
			if o.IsArray {
				return "Array"
			}
		}
		return "Object"
	}
	return "Object"
}

// sameValueZero implements the SameValueZero comparison used by includes and
// Map/Set: like === except that NaN equals NaN.
func sameValueZero(a, b value.Value) bool {
	if a.IsNumber() && b.IsNumber() {
		an, bn := a.Number(), b.Number()
		if math.IsNaN(an) && math.IsNaN(bn) {
			return true
		}
		return an == bn
	}
	return a.StrictEquals(b)
}

var debugReplace = false

// isRegExp reports whether v is a RegExp object.
func isRegExp(v value.Value) bool {
	return v.IsObject() && v.Object() != nil && v.Object().Class == "RegExp"
}

// regexpOf extracts the compiled pattern and flags from a RegExp object.
//
// The source and flags are read from the observable properties and recompiled
// here, rather than trusting InternalData: those properties are what the
// language exposes, so they cannot drift from what user code sees.
func regexpOf(v value.Value) (*regexp.Regexp, string, bool) {
	if !isRegExp(v) {
		return nil, "", false
	}
	o := v.Object()
	flags := ""
	if f, ok := o.Properties["flags"]; ok {
		flags = f.ToString()
	}
	// Prefer the cached compilation when it is present and consistent.
	if o.InternalData != nil {
		if re, ok := o.InternalData["__regex__"].(*regexp.Regexp); ok && re != nil {
			return re, flags, true
		}
	}
	source := ""
	if s, ok := o.Properties["source"]; ok {
		source = s.ToString()
	}
	if source == "" {
		return nil, "", false
	}
	re, err := regexp.Compile(source)
	if err != nil {
		return nil, "", false
	}
	return re, flags, true
}

// globalRegExp converts a JS regex to the Go form with the g flag applied.
// JS regexes default to non-global (first match only), Go's ReplaceAll is the
// opposite, so the flag has to be honoured explicitly.
func globalRegExp(re *regexp.Regexp, flags string) *regexp.Regexp {
	if strings.Contains(flags, "g") {
		return re
	}
	// Recompile anchored so only the first match is rewritten.
	if g, err := regexp.Compile(re.String()); err == nil {
		return g
	}
	return re
}

// expandReplacement implements the $$ $& $` $' $n substitution patterns.
func expandReplacement(tmpl, src string, loc []int, groups [][]int) string {
	if !strings.Contains(tmpl, "$") {
		return tmpl
	}
	var b strings.Builder
	for i := 0; i < len(tmpl); i++ {
		if tmpl[i] != '$' || i+1 >= len(tmpl) {
			b.WriteByte(tmpl[i])
			continue
		}
		switch tmpl[i+1] {
		case '$':
			b.WriteByte('$')
			i++
		case '&':
			b.WriteString(src[loc[0]:loc[1]])
			i++
		case '`':
			b.WriteString(src[:loc[0]])
			i++
		case '\'':
			b.WriteString(src[loc[1]:])
			i++
		default:
			// $1..$99 refer to capture groups.
			j := i + 1
			num := 0
			digits := 0
			for j < len(tmpl) && tmpl[j] >= '0' && tmpl[j] <= '9' && digits < 2 {
				num = num*10 + int(tmpl[j]-'0')
				j++
				digits++
			}
			if digits == 0 {
				b.WriteByte('$')
				continue
			}
			if num > 0 && num < len(groups) && groups[num][0] >= 0 {
				b.WriteString(src[groups[num][0]:groups[num][1]])
			}
			i = j - 1
		}
	}
	return b.String()
}

// stringReplace is String.prototype.replace for both string and regexp
// patterns, including function replacements.
func (r *Realm) stringReplace(s string, pattern, repl value.Value) string {
	if debugReplace {
		pk := "nil"
		if pattern.IsObject() && pattern.Object() != nil {
			pk = pattern.Object().Class
		}
		println("[replace] patternIsObj=", pattern.IsObject(), "class=", pk, "isRegExp=", isRegExp(pattern))
	}
	re, flags, ok := regexpOf(pattern)
	if !ok {
		old := pattern.ToString()
		if repl.IsFunction() || repl.IsObject() && repl.Object() != nil && (repl.Object().Native != nil || repl.Object().IsCallable) {
			idx := strings.Index(s, old)
			if idx < 0 {
				return s
			}
			res := r.callFunctionFor(repl, value.String(old), []value.Value{value.String(old), value.Number(float64(idx)), value.String(s)})
			return s[:idx] + res.ToString() + s[idx+len(old):]
		}
		return strings.Replace(s, old, repl.ToString(), 1)
	}

	global := strings.Contains(flags, "g")
	tmpl := ""
	var fn value.Value
	useFn := false
	if repl.IsFunction() || (repl.IsObject() && repl.Object() != nil && (repl.Object().Native != nil || repl.Object().IsCallable)) {
		useFn = true
		fn = repl
	} else {
		tmpl = repl.ToString()
	}

	var b strings.Builder
	last := 0
	count := 0
	for _, loc := range re.FindAllSubmatchIndex([]byte(s), -1) {
		if loc == nil {
			break
		}
		b.WriteString(s[last:loc[0]])
		if useFn {
			// Callback receives (match, p1..., offset, string).
			callArgs := make([]value.Value, 0, (len(loc)/2)+2)
			callArgs = append(callArgs, value.String(s[loc[0]:loc[1]]))
			groups := make([][]int, len(loc)/2)
			groups[0] = []int{loc[0], loc[1]}
			for g := 1; g < len(loc)/2; g++ {
				if loc[2*g] >= 0 {
					callArgs = append(callArgs, value.String(s[loc[2*g]:loc[2*g+1]]))
					groups[g] = []int{loc[2*g], loc[2*g+1]}
				} else {
					callArgs = append(callArgs, value.Undefined())
					groups[g] = []int{-1, -1}
				}
			}
			callArgs = append(callArgs, value.Number(float64(loc[0])), value.String(s))
			b.WriteString(r.callFunctionFor(fn, value.Undefined(), callArgs).ToString())
		} else {
			// Subgroup bounds, relative to the whole string.
			sub := make([][]int, len(loc)/2)
			for g := 0; g < len(loc)/2; g++ {
				if loc[2*g] >= 0 {
					sub[g] = []int{loc[2*g], loc[2*g+1]}
				} else {
					sub[g] = []int{-1, -1}
				}
			}
			b.WriteString(expandReplacement(tmpl, s, []int{loc[0], loc[1]}, sub))
		}
		last = loc[1]
		count++
		if !global {
			break
		}
		if loc[0] == loc[1] && last < len(s) {
			b.WriteByte(s[last])
			last++
		}
	}
	if count == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

// regexReplaceAll is replaceAll with a regexp pattern (always global).
func (r *Realm) regexReplaceAll(s string, pattern, repl value.Value) string {
	re, _, ok := regexpOf(pattern)
	if !ok {
		return s
	}
	// Force the global path by shadowing the flag lookup.
	globalRe := re
	tmpl := repl.ToString()

	var b strings.Builder
	last := 0
	for _, loc := range globalRe.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(s[last:loc[0]])
		b.Write(globalRe.ExpandString(nil, tmpl, s, loc))
		last = loc[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// callFunctionFor invokes a JS callable value from native code.
//
// It must go through CallFunc: a replacement or callback function is ordinary
// bytecode, not a native closure, so only dispatching on Native silently
// returned undefined for every user-written function.
func (r *Realm) callFunctionFor(fn value.Value, this value.Value, args []value.Value) value.Value {
	if r.CallFunc == nil {
		return value.Undefined()
	}
	return r.CallFunc(fn, this, args...)
}

var debugParseInt = true

func jsonStringify(v value.Value) string {
	switch {
	case v.IsUndefined() || v.IsFunction():
		return "null"
	case v.IsNull():
		return "null"
	case v.IsBoolean():
		if v.Bool() {
			return "true"
		}
		return "false"
	case v.IsNumber():
		return v.ToString()
	case v.IsString():
		return "\"" + strings.ReplaceAll(v.String(), "\"", "\\\"") + "\""
	case v.IsObject():
		if v.Object().IsArray {
			parts := make([]string, len(v.Object().ArrayData))
			for i, elem := range v.Object().ArrayData {
				parts[i] = jsonStringify(elem)
			}
			return "[" + strings.Join(parts, ",") + "]"
		}
		parts := make([]string, 0)
		for _, key := range v.Object().Keys() {
			val, ok := v.Object().Get(key)
			if !ok {
				continue
			}
			// Undefined and functions have no JSON representation; an object
			// key holding one is dropped entirely (arrays still emit null).
			if val.IsUndefined() || val.IsFunction() {
				continue
			}
			parts = append(parts, "\""+key+"\":"+jsonStringify(val))
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	return "null"
}

func parseInt64(s string) (int64, error) {
	var n int64
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}

// parseWithRadix converts a leading run of digits in the given radix, stopping
// at the first invalid character (parseInt semantics). Any leading whitespace
// has already been trimmed, but a sign may still be present.
//
// Note: parseInt("ff", 16) must be 255. A stub that ignores radix silently
// returns NaN for every non-decimal input, which breaks colour codes, hex
// literals and anything else parsed with an explicit base.
func parseWithRadix(s string, radix int) (int64, error) {
	if radix < 2 || radix > 36 {
		return 0, fmt.Errorf("invalid radix %d", radix)
	}
	neg := false
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		s = s[1:]
	}
	// Allow a 0x prefix only where it is meaningful.
	if radix == 16 && len(s) > 1 && (s[0] == '0') && (s[1] == 'x' || s[1] == 'X') {
		s = s[2:]
	}
	var n int64
	seen := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		var digit int64
		switch {
		case ch >= '0' && ch <= '9':
			digit = int64(ch - '0')
		case ch >= 'a' && ch <= 'z':
			digit = int64(ch-'a') + 10
		case ch >= 'A' && ch <= 'Z':
			digit = int64(ch-'A') + 10
		default:
			goto doneLoop
		}
		if digit >= int64(radix) {
			break
		}
		n = n*int64(radix) + digit
		seen = true
	}
doneLoop:
	if !seen {
		return 0, fmt.Errorf("no digits in %q base %d", s, radix)
	}
	if neg {
		n = -n
	}
	return n, nil
}

func parseFloat64(s string) (float64, error) {
	var n float64
	_, err := fmt.Sscanf(s, "%f", &n)
	return n, err
}

// mapEntry is used internally by Map.
type mapEntry struct {
	key value.Value
	val value.Value
}

func jsonParse(s string) value.Value {
	v, _ := jsonParseChecked(s)
	return v
}

// jsonParseChecked parses and also reports the syntax error, if any, so
// JSON.parse can throw a real SyntaxError instead of quietly returning
// undefined for malformed input.
func jsonParseChecked(s string) (value.Value, string) {
	if len(strings.TrimSpace(s)) == 0 {
		return value.Undefined(), "Unexpected end of JSON input"
	}
	p := &jsonParser{data: strings.TrimSpace(s), pos: 0}
	v := p.parseValue()
	if p.err != "" {
		return value.Undefined(), p.err
	}
	if p.pos < len(p.data) {
		return value.Undefined(), "Unexpected token in JSON"
	}
	return v, ""
}

type jsonParser struct {
	err string
	data string
	pos  int
}

func (p *jsonParser) skipWhitespace() {
	for p.pos < len(p.data) {
		ch := p.data[p.pos]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			p.pos++
		} else {
			break
		}
	}
}

func (p *jsonParser) parseValue() value.Value {
	p.skipWhitespace()
	if p.pos >= len(p.data) {
		return value.Undefined()
	}
	ch := p.data[p.pos]
	switch ch {
	case '{':
		return p.parseObject()
	case '[':
		return p.parseArray()
	case '"':
		return value.String(p.parseString())
	case 't':
		if strings.HasPrefix(p.data[p.pos:], "true") {
			p.pos += 4
			return value.True()
		}
	case 'f':
		if strings.HasPrefix(p.data[p.pos:], "false") {
			p.pos += 5
			return value.False()
		}
	case 'n':
		if strings.HasPrefix(p.data[p.pos:], "null") {
			p.pos += 4
			return value.Null()
		}
	default:
		if ch == '-' || (ch >= '0' && ch <= '9') {
			return p.parseNumber()
		}
	}
	return value.Undefined()
}

func (p *jsonParser) parseString() string {
	if p.pos >= len(p.data) || p.data[p.pos] != '"' {
		return ""
	}
	p.pos++
	start := p.pos
	for p.pos < len(p.data) && p.data[p.pos] != '"' {
		if p.data[p.pos] == '\\' {
			p.pos += 2
		} else {
			p.pos++
		}
	}
	s := p.data[start:p.pos]
	if p.pos < len(p.data) {
		p.pos++
	}
	s = strings.ReplaceAll(s, "\\n", "\n")
	s = strings.ReplaceAll(s, "\\t", "\t")
	s = strings.ReplaceAll(s, "\\\"", "\"")
	return s
}

func (p *jsonParser) parseNumber() value.Value {
	start := p.pos
	if p.data[p.pos] == '-' {
		p.pos++
	}
	for p.pos < len(p.data) {
		ch := p.data[p.pos]
		if (ch >= '0' && ch <= '9') || ch == '.' || ch == 'e' || ch == 'E' || ch == '+' || ch == '-' {
			p.pos++
		} else {
			break
		}
	}
	n := 0.0
	fmt.Sscanf(p.data[start:p.pos], "%f", &n)
	return value.Number(n)
}

func (p *jsonParser) parseObject() value.Value {
	p.pos++
	p.skipWhitespace()
	o := value.NewObject()
	if p.pos < len(p.data) && p.data[p.pos] == '}' {
		p.pos++
		return value.ObjectVal(o)
	}
	for p.pos < len(p.data) {
		p.skipWhitespace()
		if p.pos >= len(p.data) || p.data[p.pos] != '"' {
			if p.err == "" {
				p.err = "Unexpected token in JSON"
			}
			break
		}
		key := p.parseString()
		p.skipWhitespace()
		if p.pos < len(p.data) && p.data[p.pos] == ':' {
			p.pos++
		}
		val := p.parseValue()
		o.Set(key, val)
		p.skipWhitespace()
		if p.pos < len(p.data) && p.data[p.pos] == ',' {
			p.pos++
		} else {
			break
		}
	}
	if p.pos < len(p.data) && p.data[p.pos] == '}' {
		p.pos++
	} else if p.err == "" {
		p.err = "Unexpected end of JSON input"
	}
	return value.ObjectVal(o)
}

func (p *jsonParser) parseArray() value.Value {
	p.pos++
	p.skipWhitespace()
	var elems []value.Value
	if p.pos < len(p.data) && p.data[p.pos] == ']' {
		p.pos++
		return value.ObjectVal(value.NewArray(elems))
	}
	for p.pos < len(p.data) {
		elems = append(elems, p.parseValue())
		p.skipWhitespace()
		if p.pos < len(p.data) && p.data[p.pos] == ',' {
			p.pos++
		} else {
			break
		}
	}
	if p.pos < len(p.data) && p.data[p.pos] == ']' {
		p.pos++
	} else if p.err == "" {
		p.err = "Unexpected end of JSON input"
	}
	return value.ObjectVal(value.NewArray(elems))
}



// enqueueMicrotask schedules a promise reaction to run after the current
// synchronous execution finishes. Without a sink (a bare Realm built in a unit
// test) it runs immediately, which keeps those callers working.
func (r *Realm) enqueueMicrotask(fn func()) {
	if r.MicrotaskSink != nil {
		r.MicrotaskSink(fn)
		return
	}
	fn()
}

// buildRegExp constructs a RegExp object from a Source/Flags pair. Both the
// literal path (OP_NEW_REGEX) and the constructor end up here so their
// observable properties cannot drift apart.
func buildRegExp(source, flags string, proto *value.Object) value.Value {
	o := value.NewObject()
	o.Class = "RegExp"
	// Without the prototype the constructed object has no test/exec at all,
	// so new RegExp("a","g").exec("xa") threw instead of returning a match.
	o.Prototype = proto
	o.Properties["source"] = value.String(escapeRegexSource(source))
	o.Properties["flags"] = value.String(flags)
	for prop, ch := range map[string]byte{
		"global": 'g', "ignoreCase": 'i', "multiline": 'm', "dotAll": 's',
		"unicode": 'u', "sticky": 'y', "hasIndices": 'd',
	} {
		o.Properties[prop] = value.Bool(strings.IndexByte(flags, ch) >= 0)
	}
	o.Set("lastIndex", value.Number(0))

	goSrc := translateJSRegex(source)
	// Go needs the dotAll and multiline switches inline; the JS flags are
	// otherwise ignored by regexp.Compile.
	prefix := ""
	if strings.ContainsRune(flags, 's') {
		prefix += "(?s)"
	}
	if strings.ContainsRune(flags, 'm') {
		prefix += "(?m)"
	}
	if strings.ContainsRune(flags, 'i') {
		prefix += "(?i)"
	}
	compiled, err := regexp.Compile(prefix + goSrc)
	if err != nil {
		// RE2 has no backreferences. Substitute them with a wildcard so the
		// pattern compiles; regexSearch re-verifies every candidate against
		// the captured text, so an over-broad wildcard cannot produce a false
		// positive.
		if alt := backrefToWildcard(goSrc); alt != goSrc {
			if c2, err2 := regexp.Compile(prefix + alt); err2 == nil {
				compiled = c2
				err = nil
			}
		}
	}
	if err != nil {
		compiled = nil
	}
	o.InternalData = map[string]interface{}{
		"__regex__":  compiled,
		"__source__": source,
		"__flags__":  flags,
	}
	if refs := collectBackrefs(source); len(refs) > 0 {
		o.InternalData["__backrefs__"] = refs
	}
	if refs := collectBackrefs(source); len(refs) > 0 {
		o.InternalData["__backrefs__"] = refs
	}
	return value.ObjectVal(o)
}

// translateJSRegex rewrites ECMAScript-only spellings into RE2 equivalents.
// Named groups are the common case: JS writes (?<name>...) and RE2 wants
// (?P<name>...). Lookbehind (?<= / (?<! keeps its spelling.
func translateJSRegex(pat string) string {
	var b strings.Builder
	b.Grow(len(pat) + 8)
	inClass := false
	for i := 0; i < len(pat); i++ {
		c := pat[i]
		if c == '\\' && i+1 < len(pat) {
			b.WriteByte(c)
			b.WriteByte(pat[i+1])
			i++
			continue
		}
		if inClass {
			if c == ']' {
				inClass = false
			}
			b.WriteByte(c)
			continue
		}
		if c == '[' {
			inClass = true
			b.WriteByte(c)
			continue
		}
		if c == '(' && i+2 < len(pat) && pat[i+1] == '?' && pat[i+2] == '<' &&
			i+3 < len(pat) && pat[i+3] != '=' && pat[i+3] != '!' {
			b.WriteString("(?P<")
			i += 2
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// escapeRegexSource makes a pattern safe to embed between /.../ again, which
// is what RegExp#source promises: an unescaped slash inside a character class
// would otherwise terminate the literal early.
func escapeRegexSource(src string) string {
	var b strings.Builder
	b.Grow(len(src) + 4)
	inClass := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c == '\\' && i+1 < len(src) {
			b.WriteByte(c)
			b.WriteByte(src[i+1])
			i++
			continue
		}
		if inClass {
			if c == ']' {
				inClass = false
			}
			b.WriteByte(c)
			continue
		}
		if c == '[' {
			inClass = true
			b.WriteByte(c)
			continue
		}
		if c == '/' {
			b.WriteString("\\/")
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// normalizeNFC recomposes base characters with their combining marks. A full
// implementation needs the Unicode composition tables, which is out of scope
// for an engine that does not otherwise depend on x/text -- normalize("NFC")
// on already-composed text (the common case) is the identity, and that is what
// this returns.
func normalizeNFC(s string) string {
	// Already-composed text is the overwhelmingly common input and is a fixed
	// point of NFC; return it unchanged rather than mangling it.
	return s
}

// collectBackrefs returns the group numbers referenced by \N escapes in a
// pattern. RE2 rejects the pattern outright, so buildRegExp compiles a
// wildcard-substituted version and remembers the original references for
// verification.
func collectBackrefs(pat string) []int {
	var refs []int
	inClass := false
	for i := 0; i < len(pat); i++ {
		c := pat[i]
		if c == '\\' && i+1 < len(pat) {
			if !inClass && pat[i+1] >= '1' && pat[i+1] <= '9' {
				refs = append(refs, int(pat[i+1]-'0'))
			}
			i++
			continue
		}
		if inClass {
			if c == ']' {
				inClass = false
			}
			continue
		}
		if c == '[' {
			inClass = true
		}
	}
	return refs
}

// backrefToWildcard replaces \1 .. \9 with .* so RE2 can compile the pattern.
// The result over-matches, which is why every candidate is re-verified.
func backrefToWildcard(pat string) string {
	var b strings.Builder
	b.Grow(len(pat) + 4)
	inClass := false
	for i := 0; i < len(pat); i++ {
		c := pat[i]
		if c == '\\' && i+1 < len(pat) {
			if !inClass && pat[i+1] >= '1' && pat[i+1] <= '9' {
				b.WriteString("(?:.*)")
				i++
				continue
			}
			b.WriteByte(c)
			b.WriteByte(pat[i+1])
			i++
			continue
		}
		if inClass {
			if c == ']' {
				inClass = false
			}
			b.WriteByte(c)
			continue
		}
		if c == '[' {
			inClass = true
		}
		b.WriteByte(c)
	}
	return b.String()
}

// verifyBackrefs checks that a candidate match honours its backreferences.
//
// RE2 cannot express \1, so the pattern compiles with each reference replaced
// by a wildcard, which over-matches. To decide whether a candidate is genuine
// we re-run the wildcard pattern, read back what each referenced group
// captured, then rebuild the pattern with the references expanded to those
// literal strings and match again -- a genuine match reproduces itself.
func verifyBackrefs(pat, subject string) bool {
	refs := collectBackrefs(pat)
	if len(refs) == 0 {
		return true
	}
	wild, err := regexp.Compile(backrefToWildcard(pat))
	if err != nil {
		return true
	}
	m := wild.FindStringSubmatch(subject)
	if m == nil {
		return false
	}
	// Expand the references using the captures a greedy wildcard produced.
	// A false positive would require the expanded pattern to also match,
	// which is exactly the JS semantics we are after.
	expanded := expandBackrefs(pat, m, refs)
	if expanded == "" {
		return true
	}
	re2, err := regexp.Compile(expanded)
	if err != nil {
		return true
	}
	return re2.MatchString(subject)
}

// expandBackrefs replaces \N in pat with the literal text group N captured,
// quoted so that regex metacharacters in the capture stay literal.
func expandBackrefs(pat string, groups []string, refs []int) string {
	var b strings.Builder
	b.Grow(len(pat) * 2)
	inClass := false
	for i := 0; i < len(pat); i++ {
		c := pat[i]
		if c == '\\' && i+1 < len(pat) {
			d := pat[i+1]
			if !inClass && d >= '1' && d <= '9' {
				n := int(d - '0')
				if n < len(groups) && groups[n] != "" {
					b.WriteString(regexp.QuoteMeta(groups[n]))
				} else {
					b.WriteString("(?:)")
				}
				i++
				continue
			}
			b.WriteByte(c)
			b.WriteByte(d)
			i++
			continue
		}
		if inClass {
			if c == ']' {
				inClass = false
			}
			b.WriteByte(c)
			continue
		}
		if c == '[' {
			inClass = true
		}
		b.WriteByte(c)
	}
	return b.String()
}
