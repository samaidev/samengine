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
	vm     *vm.VM
	global *value.Object
}

// New creates a new goja-compatible runtime.
func New() *Runtime {
	v := vm.New()
	return &Runtime{
		vm: v,
	}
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

// GetGlobal returns a global variable by name.
func (r *Runtime) Get(name string) Value {
	v, err := r.vm.Run(name)
	if err != nil {
		return wrapValue(value.Undefined())
	}
	return wrapValue(v)
}

// SetGlobal sets a global variable.
func (r *Runtime) Set(name string, v interface{}) {
	val := toValue(v)
	switch val.Type() {
	case value.TypeString:
		r.vm.Run(name + " = " + fmt.Sprintf("%q", val.String()))
	case value.TypeNumber:
		r.vm.Run(name + " = " + fmt.Sprintf("%v", val.Number()))
	case value.TypeBoolean:
		if val.Bool() {
			r.vm.Run(name + " = true")
		} else {
			r.vm.Run(name + " = false")
		}
	default:
		r.vm.Run(name + " = undefined")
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
	default:
		return value.Undefined()
	}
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
