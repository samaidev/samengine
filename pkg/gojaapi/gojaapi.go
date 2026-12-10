// Package gojaapi provides a goja-compatible API for SamEngine.
// This allows drop-in replacement of goja in existing projects.
package gojaapi

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/value"
	"github.com/samaidev/samengine/pkg/vm"
)

// Runtime is a goja-compatible runtime that wraps SamEngine's VM.
type Runtime struct {
	vm         *vm.VM
	global     *value.Object
	arrayProto *value.Object
}

// New creates a new goja-compatible runtime.
func New() *Runtime {
	v := vm.New()
	r := &Runtime{vm: v}
	if realm := v.Realm(); realm != nil {
		r.arrayProto = realm.ArrayProto
	}
	return r
}

// RunString parses and executes a JavaScript string.
func (r *Runtime) RunString(src string) (Value, error) {
	return r.Run(src)
}

// Run parses and executes JavaScript source code.
func (r *Runtime) Run(src string) (Value, error) {
	result, err := r.vm.Run(src)
	if err != nil {
		return nil, err
	}
	return wrapValue(result), nil
}

// Get returns a global variable by name.
func (r *Runtime) Get(name string) Value {
	return wrapValue(r.vm.GetGlobal(name))
}

// Set sets a global variable. Go functions are automatically wrapped as
// native JavaScript functions so `myGoFunc(1, 2)` works from script code.
func (r *Runtime) Set(name string, v interface{}) {
	val := toValue(v)
	r.addProtos(val)
	r.vm.SetGlobal(name, val)
}

// addProtos recursively links freshly-created array objects to the realm's
// Array.prototype so that methods like join/map/push are available.
// Only arrays that have no __proto__ yet are touched.
func (r *Runtime) addProtos(v value.Value) {
	if r.arrayProto == nil || !v.IsObject() {
		return
	}
	o := v.Object()
	if o == nil {
		return
	}
	if o.IsArray && o.Prototype == nil {
		o.Prototype = r.arrayProto
		if o.Properties == nil {
			o.Properties = make(map[string]value.Value)
		}
		if _, has := o.Properties["__proto__"]; !has {
			o.Properties["__proto__"] = value.ObjectVal(r.arrayProto)
		}
	}
	for _, k := range o.Keys() {
		if child, ok := o.Get(k); ok && child.IsObject() {
			r.addProtos(child)
		}
	}
	for _, e := range o.ArrayData {
		if e.IsObject() {
			r.addProtos(e)
		}
	}
}

// ToValue converts a Go value to a SamEngine value.
func (r *Runtime) ToValue(v interface{}) Value {
	return wrapValue(toValue(v))
}

// Value is the interface for JavaScript values accessible from Go.
type Value interface {
	ToInteger() int64
	ToString() string
	ToBoolean() bool
	ToFloat() float64
	Export() interface{}
	ToObject() *Object
	IsNull() bool
	IsUndefined() bool
	IsString() bool
	IsNumber() bool
	IsBoolean() bool
	IsObject() bool
	IsFunction() bool
	IsArray() bool
}

// wrapValue wraps a SamEngine value into a goja-compatible Value.
func wrapValue(v value.Value) Value {
	return &wrappedValue{v: v}
}

type wrappedValue struct {
	v value.Value
}

func (w *wrappedValue) ToInteger() int64 {
	return int64(w.v.ToNumber())
}

func (w *wrappedValue) ToString() string {
	return w.v.ToString()
}

func (w *wrappedValue) ToBoolean() bool {
	return w.v.ToBoolean()
}

func (w *wrappedValue) ToFloat() float64 {
	return w.v.ToNumber()
}

func (w *wrappedValue) Export() interface{} {
	if w.v.IsUndefined() {
		return nil
	}
	if w.v.IsNull() {
		return nil
	}
	if w.v.IsBoolean() {
		return w.v.Bool()
	}
	if w.v.IsNumber() {
		return w.v.Number()
	}
	if w.v.IsString() {
		return w.v.String()
	}
	if w.v.IsObject() {
		o := w.v.Object()
		if o.IsArray {
			result := make([]interface{}, len(o.ArrayData))
			for i, e := range o.ArrayData {
				result[i] = wrapValue(e).Export()
			}
			return result
		}
		result := make(map[string]interface{})
		for _, k := range o.Keys() {
			v, _ := o.Get(k)
			result[k] = wrapValue(v).Export()
		}
		return result
	}
	return nil
}

func (w *wrappedValue) ToObject() *Object {
	if !w.v.IsObject() {
		return nil
	}
	return &Object{obj: w.v.Object()}
}

func (w *wrappedValue) IsNull() bool      { return w.v.IsNull() }
func (w *wrappedValue) IsUndefined() bool { return w.v.IsUndefined() }
func (w *wrappedValue) IsString() bool    { return w.v.IsString() }
func (w *wrappedValue) IsNumber() bool    { return w.v.IsNumber() }
func (w *wrappedValue) IsBoolean() bool   { return w.v.IsBoolean() }
func (w *wrappedValue) IsObject() bool    { return w.v.IsObject() }
func (w *wrappedValue) IsFunction() bool  { return w.v.IsFunction() }
func (w *wrappedValue) IsArray() bool {
	return w.v.IsObject() && w.v.Object().IsArray
}

// Object wraps a SamEngine Object for goja-compatible access.
type Object struct {
	obj *value.Object
}

func (o *Object) Get(key string) Value {
	v, ok := o.obj.Get(key)
	if !ok {
		return wrapValue(value.Undefined())
	}
	return wrapValue(v)
}

func (o *Object) Set(key string, v interface{}) {
	o.obj.Set(key, toValue(v))
}

func (o *Object) Keys() []string {
	return o.obj.Keys()
}

func (o *Object) Delete(key string) bool {
	return o.obj.Delete(key)
}

func (o *Object) Export() interface{} {
	return wrapValue(value.ObjectVal(o.obj)).Export()
}

// toValue converts a Go value to a SamEngine value.
func toValue(v interface{}) value.Value {
	switch val := v.(type) {
	case nil:
		return value.Null()
	case bool:
		return value.Bool(val)
	case int:
		return value.Number(float64(val))
	case int32:
		return value.Number(float64(val))
	case int64:
		return value.Number(float64(val))
	case float32:
		return value.Number(float64(val))
	case float64:
		return value.Number(val)
	case string:
		return value.String(val)
	case []interface{}:
		elems := make([]value.Value, len(val))
		for i, e := range val {
			elems[i] = toValue(e)
		}
		return value.ObjectVal(value.NewArray(elems))
	case map[string]interface{}:
		o := value.NewObject()
		for k, e := range val {
			o.Set(k, toValue(e))
		}
		return value.ObjectVal(o)
	case value.Value:
		return val
	case *Object:
		return value.ObjectVal(val.obj)
	case *wrappedValue:
		return val.v
	case func(a, b int) int:
		return goBinaryIntFunc(val)
	case func(a, b float64) float64:
		return goBinaryFloatFunc(val)
	case func(a float64) float64:
		return value.FunctionVal(value.NewFunction("", func(this value.Value, args []value.Value) value.Value {
			var a float64
			if len(args) > 0 {
				a = args[0].ToNumber()
			}
			return value.Number(val(a))
		}))
	case func() float64:
		return value.FunctionVal(value.NewFunction("", func(this value.Value, args []value.Value) value.Value {
			return value.Number(val())
		}))
	case func(a float64) int:
		return value.FunctionVal(value.NewFunction("", func(this value.Value, args []value.Value) value.Value {
			var a float64
			if len(args) > 0 {
				a = args[0].ToNumber()
			}
			return value.Number(float64(val(a)))
		}))
	case func(a float64) bool:
		return value.FunctionVal(value.NewFunction("", func(this value.Value, args []value.Value) value.Value {
			var a float64
			if len(args) > 0 {
				a = args[0].ToNumber()
			}
			return value.Bool(val(a))
		}))
	case func(s string) bool:
		return value.FunctionVal(value.NewFunction("", func(this value.Value, args []value.Value) value.Value {
			var s string
			if len(args) > 0 {
				s = args[0].ToString()
			}
			return value.Bool(val(s))
		}))
	case func(s string) string:
		return goUnaryStringFunc(val)
	case func(a, b int) int64:
		return value.FunctionVal(value.NewFunction("", func(this value.Value, args []value.Value) value.Value {
			if len(args) < 2 {
				return value.Number(0)
			}
			return value.Number(float64(val(int(args[0].ToNumber()), int(args[1].ToNumber()))))
		}))
	case func(a int) int:
		return value.FunctionVal(value.NewFunction("", func(this value.Value, args []value.Value) value.Value {
			var a float64
			if len(args) > 0 {
				a = args[0].ToNumber()
			}
			return value.Number(float64(val(int(a))))
		}))
	case func(a, b float64) bool:
		return value.FunctionVal(value.NewFunction("", func(this value.Value, args []value.Value) value.Value {
			if len(args) < 2 {
				return value.Bool(false)
			}
			return value.Bool(val(args[0].ToNumber(), args[1].ToNumber()))
		}))
	case func() interface{}:
		return value.FunctionVal(value.NewFunction("", func(this value.Value, args []value.Value) value.Value {
			return toValue(val())
		}))
	default:
		return value.Undefined()
	}
}

func goBinaryIntFunc(fn func(a, b int) int) value.Value {
	return value.FunctionVal(value.NewFunction("", func(this value.Value, args []value.Value) value.Value {
		var a, b int
		if len(args) > 0 {
			a = int(args[0].ToNumber())
		}
		if len(args) > 1 {
			b = int(args[1].ToNumber())
		}
		return value.Number(float64(fn(a, b)))
	}))
}

func goBinaryFloatFunc(fn func(a, b float64) float64) value.Value {
	return value.FunctionVal(value.NewFunction("", func(this value.Value, args []value.Value) value.Value {
		var a, b float64
		if len(args) > 0 {
			a = args[0].ToNumber()
		}
		if len(args) > 1 {
			b = args[1].ToNumber()
		}
		return value.Number(fn(a, b))
	}))
}

func goUnaryStringFunc(fn func(s string) string) value.Value {
	return value.FunctionVal(value.NewFunction("", func(this value.Value, args []value.Value) value.Value {
		var s string
		if len(args) > 0 {
			s = args[0].ToString()
		}
		return value.String(fn(s))
	}))
}

// AssertFunction checks if a value is a function and returns a callable.
func AssertFunction(v Value) Callable {
	if !v.IsFunction() {
		return nil
	}
	wv, ok := v.(*wrappedValue)
	if !ok {
		return nil
	}
	fn := wv.v.Function()
	return func(args ...interface{}) (Value, error) {
		vals := make([]value.Value, len(args))
		for i, a := range args {
			vals[i] = toValue(a)
		}
		result := fn.Native(value.Undefined(), vals)
		return wrapValue(result), nil
	}
}

// Callable is a function callable from Go.
type Callable func(args ...interface{}) (Value, error)

// IsSyntaxError checks if an error is a syntax error.
func IsSyntaxError(err error) bool {
	if err == nil {
		return false
	}
	return fmt.Sprintf("%v", err)[:11] == "SyntaxError"
}


// GetGlobal returns a global variable by name (goja-compatible alias).
func (r *Runtime) GetGlobal(name string) Value {
	return r.Get(name)
}

// SetGlobal sets a global variable (goja-compatible alias).
func (r *Runtime) SetGlobal(name string, v interface{}) {
	r.Set(name, v)
}

// NewObject creates a new JavaScript object.
func (r *Runtime) NewObject() *Object {
	obj := value.NewObject()
	return &Object{obj: obj}
}

// NewArray creates a new JavaScript array.
func (r *Runtime) NewArray() *Object {
	arr := value.NewArray(nil)
	return &Object{obj: arr}
}

// SetGoValue sets a property on an object with a Go value.
func (o *Object) SetGoValue(key string, v interface{}) {
	o.obj.Set(key, toValue(v))
}

// GetKeys returns all keys of the object.
func (o *Object) GetKeys() []string {
	return o.obj.Keys()
}

// SetFunction sets a native function on the object.
func (o *Object) SetFunction(key string, fn func(Value) Value) {
	nativeFn := value.NewFunction(key, func(this value.Value, args []value.Value) value.Value {
		// Convert args
		var goArgs []Value
		if len(args) > 0 {
			goArgs = make([]Value, len(args))
			for i, a := range args {
				goArgs[i] = wrapValue(a)
			}
		}
		// Call with first arg as this (goja style)
		var result Value
		if len(goArgs) > 0 {
			result = fn(goArgs[0])
		} else {
			result = fn(wrapValue(value.Undefined()))
		}
		if wv, ok := result.(*wrappedValue); ok {
			return wv.v
		}
		return value.Undefined()
	})
	o.obj.Set(key, value.FunctionVal(nativeFn))
}
