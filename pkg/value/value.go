package value

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Type represents the JavaScript type of a value.
type Type int

const (
	TypeUndefined Type = iota
	TypeNull
	TypeBoolean
	TypeNumber
	TypeString
	TypeBigInt
	TypeSymbol
	TypeObject
	TypeFunction
)

func (t Type) String() string {
	switch t {
	case TypeUndefined:
		return "undefined"
	case TypeNull:
		return "object" // typeof null === "object"
	case TypeBoolean:
		return "boolean"
	case TypeNumber:
		return "number"
	case TypeString:
		return "string"
	case TypeBigInt:
		return "bigint"
	case TypeSymbol:
		return "symbol"
	case TypeObject:
		return "object"
	case TypeFunction:
		return "function"
	}
	return "unknown"
}

// Value is a JavaScript value. All JS values in SamEngine are represented as Value.
type Value struct {
	tag    Type
	num    float64
	str    string
	bool   bool
	obj    *Object
	fn     *Function
	bigint string
	sym    *Symbol
}

// GeneratorState holds the saved execution state of a generator.
type GeneratorFrame struct {
	PC          int
	Locals      []Value
	Stack       []Value
	SP          int
	Upvalues    []Value
	UpvBoxes    []*UpvalueBox
	Fn          interface{} // *bytecode.Function
	This        Value
	Args        []Value
	YieldPC     int // PC to resume from after yield
}

type GeneratorState struct {
	Frame     *GeneratorFrame // saved execution frame
	Done      bool            // generator has completed
	SentValue Value           // value sent via next(arg)
	Status    string          // "suspended", "executing", "completed"
}

// Generator represents a JavaScript generator object.

// Symbol represents a JavaScript Symbol.
type Symbol struct {
	Description string
	ID          uint64 // unique symbol ID
}

var symbolCounter uint64

// NewSymbol creates a new unique Symbol.
func NewSymbol(desc string) *Symbol {
	symbolCounter++
	return &Symbol{Description: desc, ID: symbolCounter}
}

// SymbolVal creates a Symbol Value.
func SymbolVal(s *Symbol) Value {
	return Value{tag: TypeSymbol, sym: s}
}

// --- Constructors ---

func Undefined() Value { return Value{tag: TypeUndefined} }
func Null() Value      { return Value{tag: TypeNull} }
func True() Value      { return Value{tag: TypeBoolean, bool: true} }
func False() Value     { return Value{tag: TypeBoolean, bool: false} }
func Number(n float64) Value { return Value{tag: TypeNumber, num: n} }
func String(s string) Value  { return Value{tag: TypeString, str: s} }
func NaN() Value { return Value{tag: TypeNumber, num: math.NaN()} }
func Bool(b bool) Value      { return Value{tag: TypeBoolean, bool: b} }
func ObjectVal(o *Object) Value { return Value{tag: TypeObject, obj: o} }
func FunctionVal(f *Function) Value { return Value{tag: TypeFunction, fn: f} }
func BigIntVal(s string) Value { return Value{tag: TypeBigInt, bigint: s} }

// FromGoValue converts a Go interface{} to a Value.
func FromGoValue(v interface{}) Value {
	switch x := v.(type) {
	case nil:
		return Null()
	case bool:
		return Bool(x)
	case float64:
		return Number(x)
	case float32:
		return Number(float64(x))
	case int:
		return Number(float64(x))
	case int32:
		return Number(float64(x))
	case int64:
		return Number(float64(x))
	case string:
		return String(x)
	case *Object:
		return ObjectVal(x)
	case *Function:
		return FunctionVal(x)
	case Value:
		return x
	}
	return Undefined()
}

// --- Accessors ---

func (v Value) Type() Type { return v.tag }
func (v Value) IsUndefined() bool { return v.tag == TypeUndefined }
func (v Value) IsNull() bool      { return v.tag == TypeNull }
func (v Value) IsNullOrUndefined() bool { return v.tag == TypeNull || v.tag == TypeUndefined }
func (v Value) IsBoolean() bool   { return v.tag == TypeBoolean }
func (v Value) IsNumber() bool    { return v.tag == TypeNumber }
func (v Value) IsString() bool    { return v.tag == TypeString }
func (v Value) IsObject() bool    { return v.tag == TypeObject }
func (v Value) IsFunction() bool  { return v.tag == TypeFunction }
func (v Value) IsBigInt() bool    { return v.tag == TypeBigInt }
func (v Value) IsSymbol() bool    { return v.tag == TypeSymbol }

func (v Value) Number() float64 { return v.num }
func (v Value) String() string  { return v.ToString() }
func (v Value) Bool() bool      { return v.bool }
func (v Value) Object() *Object { return v.obj }
func (v Value) Function() *Function { return v.fn }
func (v Value) Symbol() *Symbol { return v.sym }

// --- Conversions ---

// ToBoolean implements the ToBoolean abstract operation.
func (v Value) ToBoolean() bool {
	switch v.tag {
	case TypeUndefined, TypeNull:
		return false
	case TypeBoolean:
		return v.bool
	case TypeNumber:
		return v.num != 0 && !math.IsNaN(v.num)
	case TypeString:
		return len(v.str) > 0
	case TypeBigInt:
		return v.bigint != "0"
	case TypeSymbol, TypeObject, TypeFunction:
		return true
	}
	return false
}

// ToNumber implements the ToNumber abstract operation.
func (v Value) ToNumber() float64 {
	switch v.tag {
	case TypeUndefined:
		return math.NaN()
	case TypeNull:
		return 0
	case TypeBoolean:
		if v.bool {
			return 1
		}
		return 0
	case TypeNumber:
		return v.num
	case TypeString:
		s := strings.TrimSpace(v.str)
		if s == "" {
			return 0
		}
		if s == "Infinity" || s == "+Infinity" {
			return math.Inf(1)
		}
		if s == "-Infinity" {
			return math.Inf(-1)
		}
		// StringNumericLiteral accepts 0x/0o/0b radix prefixes, which
		// ParseFloat does not: +"0x10" is 16, not NaN.
		if len(s) > 2 && s[0] == '0' {
			switch s[1] {
			case 'x', 'X':
				if n, err := strconv.ParseInt(s[2:], 16, 64); err == nil {
					return float64(n)
				}
			case 'o', 'O':
				if n, err := strconv.ParseInt(s[2:], 8, 64); err == nil {
					return float64(n)
				}
			case 'b', 'B':
				if n, err := strconv.ParseInt(s[2:], 2, 64); err == nil {
					return float64(n)
				}
			}
		}
		// StringNumericLiteral accepts 0x/0o/0b radix prefixes, which
		// ParseFloat does not: +"0x10" is 16, not NaN.
		if len(s) > 2 && s[0] == '0' {
			switch s[1] {
			case 'x', 'X':
				if n, err := strconv.ParseInt(s[2:], 16, 64); err == nil {
					return float64(n)
				}
			case 'o', 'O':
				if n, err := strconv.ParseInt(s[2:], 8, 64); err == nil {
					return float64(n)
				}
			case 'b', 'B':
				if n, err := strconv.ParseInt(s[2:], 2, 64); err == nil {
					return float64(n)
				}
			}
		}
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return math.NaN()
		}
		return n
	case TypeBigInt:
		n, _ := strconv.ParseFloat(v.bigint, 64)
		return n
	}
	return math.NaN()
}

// ToString implements the ToString abstract operation.
func (v Value) ToString() string {
	switch v.tag {
	case TypeUndefined:
		return "undefined"
	case TypeNull:
		return "null"
	case TypeBoolean:
		if v.bool {
			return "true"
		}
		return "false"
	case TypeNumber:
		return numberToString(v.num)
	case TypeString:
		return v.str
	case TypeBigInt:
		return v.bigint
	case TypeSymbol:
		if v.sym.Description != "" {
			return "Symbol(" + v.sym.Description + ")"
		}
		return "Symbol()" + "n"
	case TypeObject, TypeFunction:
		if v.obj != nil {
			if toStr, ok := v.obj.Get("toString"); ok {
				if toStr.IsFunction() {
					result := toStr.Function().Call(v)
					if result.IsString() {
						return result.String()
					}
				}
			}
			return "[object Object]"
		}
		if v.fn != nil {
			if v.fn.Source != "" {
				return v.fn.Source
			}
			return fmt.Sprintf("function %s() { [native code] }", v.fn.Name)
		}
		return "[object Object]"
	}
	return ""
}

// ToObject converts a primitive to its wrapper object.
func (v Value) ToObject() *Object {
	switch v.tag {
	case TypeObject, TypeFunction:
		if v.obj != nil {
			return v.obj
		}
		if v.fn != nil {
			return v.fn.AsObject()
		}
	case TypeNumber:
		o := NewObject()
		o.Class = "Number"
		o.PrimitiveValue = v
		return o
	case TypeString:
		o := NewObject()
		o.Class = "String"
		o.PrimitiveValue = v
		return o
	case TypeBoolean:
		o := NewObject()
		o.Class = "Boolean"
		o.PrimitiveValue = v
		return o
	}
	return nil
}

// --- Comparison ---

// StrictEquals implements the Strict Equality Comparison.
func (v Value) StrictEquals(other Value) bool {
	if v.tag != other.tag {
		return false
	}
	switch v.tag {
	case TypeSymbol:
		return v.sym == other.sym // same pointer = same symbol
	case TypeUndefined, TypeNull:
		return true
	case TypeBoolean:
		return v.bool == other.bool
	case TypeNumber:
		if math.IsNaN(v.num) || math.IsNaN(other.num) {
			return false
		}
		return v.num == other.num
	case TypeString:
		return v.str == other.str
	case TypeBigInt:
		return v.bigint == other.bigint
	case TypeObject, TypeFunction:
		return v.obj == other.obj && v.fn == other.fn
	}
	return false
}

// LooseEquals implements the Abstract Equality Comparison (==).
func (v Value) LooseEquals(other Value) bool {
	if v.tag == other.tag {
		return v.StrictEquals(other)
	}
	// null == undefined
	if (v.tag == TypeNull && other.tag == TypeUndefined) ||
		(v.tag == TypeUndefined && other.tag == TypeNull) {
		return true
	}
	// number == string
	if v.tag == TypeNumber && other.tag == TypeString {
		return v.num == other.ToNumber()
	}
	if v.tag == TypeString && other.tag == TypeNumber {
		return v.ToNumber() == other.num
	}
	// boolean to number
	if v.tag == TypeBoolean {
		return Number(v.ToNumber()).LooseEquals(other)
	}
	if other.tag == TypeBoolean {
		return v.LooseEquals(Number(other.ToNumber()))
	}
	// object to primitive
	if (v.tag == TypeObject || v.tag == TypeFunction) &&
		(other.tag == TypeNumber || other.tag == TypeString) {
		return v.ToPrimitive().LooseEquals(other)
	}
	if (other.tag == TypeObject || other.tag == TypeFunction) &&
		(v.tag == TypeNumber || v.tag == TypeString) {
		return v.LooseEquals(other.ToPrimitive())
	}
	return false
}

// ToPrimitive converts to primitive via hint "default" → "number".
func (v Value) ToPrimitive() Value {
	if v.tag == TypeObject || v.tag == TypeFunction {
		// Simplified: try valueOf, then toString
		if v.obj != nil {
			if valueOf, ok := v.obj.Get("valueOf"); ok && valueOf.IsFunction() {
				result := valueOf.Function().Call(v)
				if !result.IsObject() {
					return result
				}
			}
			if toStr, ok := v.obj.Get("toString"); ok && toStr.IsFunction() {
				result := toStr.Function().Call(v)
				if !result.IsObject() {
					return result
				}
			}
		}
		return String("[object Object]")
	}
	return v
}

// --- Helpers ---

// UTF16Length reports the length JS reports for a string: a count of UTF-16
// code units. Go strings are UTF-8, so a non-BMP code point (an emoji) counts
// as 2 here even though it is 4 bytes and 1 code point.
func UTF16Length(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// UTF16At returns the code unit at UTF-16 index i, matching the character
// indexing JS exposes on strings (surrogate halves included).
func UTF16At(s string, i int) (uint16, bool) {
	idx := 0
	for _, r := range s {
		if r > 0xFFFF {
			x := r - 0x10000
			hi := uint16(0xD800 + (x >> 10))
			lo := uint16(0xDC00 + (x & 0x3FF))
			if idx == i {
				return hi, true
			}
			if idx+1 == i {
				return lo, true
			}
			idx += 2
			continue
		}
		if idx == i {
			return uint16(r), true
		}
		idx++
	}
	return 0, false
}

func numberToString(n float64) string {
	if math.IsNaN(n) {
		return "NaN"
	}
	if math.IsInf(n, 1) {
		return "Infinity"
	}
	if math.IsInf(n, -1) {
		return "-Infinity"
	}
	if n == 0 {
		return "0"
	}
	abs := math.Abs(n)
	// ECMA-262 Number::toString: decimal notation for 1e-6 <= |n| < 1e21,
	// exponential outside that range -- and the exponent carries no leading
	// zero ("1e-7", not Go's "1e-07").
	if abs >= 1e-6 && abs < 1e21 {
		// FormatFloat with 'f' and precision -1 prints the shortest decimal
		// that round-trips, which is exactly what the spec asks for. Going
		// through int64 first would silently saturate above 2^63
		// (123456789012345680000 came out as 9223372036854775807).
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	s := strconv.FormatFloat(n, 'e', -1, 64)
	// Go writes e-07 / e+21; JS writes e-7 / e+21.
	if i := strings.IndexByte(s, 'e'); i >= 0 {
		mant, exp := s[:i], s[i+1:]
		sign := ""
		if len(exp) > 0 && (exp[0] == '+' || exp[0] == '-') {
			sign = string(exp[0])
			exp = exp[1:]
		}
		exp = strings.TrimLeft(exp, "0")
		if exp == "" {
			exp = "0"
		}
		if sign == "+" {
			sign = "+"
		}
		return mant + "e" + sign + exp
	}
	return s
}

// --- Object ---

// Object represents a JavaScript object.
type Object struct {
	Class          string
	Properties     map[string]Value
	PropertyOrder  []string
	Prototype      *Object
	Extensible     bool
	PrimitiveValue Value
	IsArray        bool
	IsCallable     bool
	IsGenerator    bool
	ArrayData      []Value // for arrays
	InternalData   map[string]interface{}
	HiddenClass    *HiddenClass
	Slots          []Value // inline slots for hidden class optimization
	ProxyData      *ProxyData // non-nil if this object is a Proxy
	Getters        map[string]*Function
	Setters        map[string]*Function
	// Native is set on callable objects (built-in constructors such as
	// String / Number / Boolean / Object) so CallValue can invoke them.
	Native func(this Value, args []Value) Value
	// HadDeletes marks an object that lost at least one property. The
	// hidden class still lists removed names, so slot lookups can only be
	// trusted for shapes that were never mutated this way.
	HadDeletes bool
	// deletedProps remembers names removed from the shape. Hidden classes
	// are shared between objects, so a delete cannot rewrite them; the set
	// lets HasOwn/SlotFor-driven lookups report the key as gone.
	deletedProps map[string]struct{}

	// deleted marks names that were removed after a slot was assigned;
	// the hidden class is immutable so the tombstone lives on the object.
	deleted map[string]struct{}
	// slotsOnly marks a literal filled exclusively through slots. While it
	// is set, Properties/PropertyOrder lag behind Slots and are rebuilt by
	// syncProps on first read.
	slotsOnly bool

	// nonEnumerable records keys installed with enumerable:false through
	// Object.defineProperty. Properties has no attribute bits of its own and
	// hidden classes are shared between objects, so the flag must be per-object.
	nonEnumerable map[string]struct{}
}

// SetNonEnumerable marks name as skipped by Object.keys and for-in.
func (o *Object) SetNonEnumerable(name string) {
	if o.nonEnumerable == nil {
		o.nonEnumerable = make(map[string]struct{}, 4)
	}
	o.nonEnumerable[name] = struct{}{}
}

// IsEnumerable reports whether name should be surfaced by enumeration.
// Unknown keys are enumerable: ordinary assignment always creates enumerable
// properties, so only defineProperty ever populates this set.
func (o *Object) IsEnumerable(name string) bool {
	if o == nil || o.nonEnumerable == nil {
		return true
	}
	_, hidden := o.nonEnumerable[name]
	return !hidden
}

// ProxyData holds the handler and target for a Proxy object.
type ProxyData struct {
	Target  *Object
	Handler *Object
}

// Proxy represents a JavaScript Proxy object.
type Proxy struct {
	Target  *Object
	Handler *Object
}

// IsProxy checks if an object is a Proxy.
func (o *Object) IsProxy() bool {
	return o.ProxyData != nil
}

// GetProxy returns the Proxy data from an object.
func (o *Object) GetProxy() *ProxyData {
	return o.ProxyData
}

// NewProxy creates a new Proxy object.
func NewProxy(target *Object, handler *Object) *Object {
	o := &Object{
		Class:      "Proxy",
		Properties: make(map[string]Value),
		Extensible: target.Extensible,
		ProxyData:  &ProxyData{Target: target, Handler: handler},
	}
	return o
}

// MarkDeleted records that `name` was removed from this object.
func (o *Object) MarkDeleted(name string) {
	if o.deletedProps == nil {
		o.deletedProps = make(map[string]struct{}, 4)
	}
	o.deletedProps[name] = struct{}{}
}

// IsDeleted reports whether `name` was removed from this object.
func (o *Object) IsDeleted(name string) bool {
	if o.deletedProps == nil {
		return false
	}
	_, gone := o.deletedProps[name]
	return gone
}

// DefaultObjectPrototype is the prototype given to objects created without an
// explicit one (object literals, new Object()). The runtime installs
// Object.prototype here during setup; it stays nil until then, which keeps
// bootstrapping simple.
//
// Without this, a literal's prototype chain is empty, so everything inherited
// -- .constructor, .toString, .hasOwnProperty -- silently reads as undefined.
// Throw carries a JS exception value from native code (the runtime package)
// back to the interpreter. Native functions only get a (this, args) -> Value
// signature, so a builtin that must raise -- JSON.parse on malformed input,
// for instance -- panics with a *Throw and the interpreter's call boundary
// recovers it and routes it through the normal catch machinery.
// It lives in this package so both sides can reference it without an
// import cycle (interpreter -> runtime -> value).
type Throw struct {
	Value Value
}

// ThrowError builds a *Throw carrying an error object with the given name and
// message. Kept here so every package raises the same shape.
func ThrowError(name, message string) *Throw {
	o := NewObject()
	o.Class = name
	o.Properties["name"] = String(name)
	o.Properties["message"] = String(message)
	// Attach the matching <Name>Error.prototype so both instanceof Error and
	// instanceof SyntaxError hold for errors raised from native code. Falling
	// back to Error.prototype keeps the generic case working before the realm
	// has finished installing its error constructors.
	if p := ErrorPrototypeFor(name); p != nil {
		o.Prototype = p
	} else if DefaultErrorPrototype != nil {
		o.Prototype = DefaultErrorPrototype
	}
	return &Throw{Value: ObjectVal(o)}
}

// errorPrototypes maps an error constructor name to the prototype the runtime
// built for it. ThrowError consults this so a native-raised error answers
// instanceof correctly for its own constructor, not just for Error.
var errorPrototypes = map[string]*Object{}

// RegisterErrorPrototype records name's prototype (TypeError, RangeError, ...).
func RegisterErrorPrototype(name string, p *Object) {
	if errorPrototypes == nil {
		errorPrototypes = make(map[string]*Object, 8)
	}
	if p != nil {
		errorPrototypes[name] = p
	}
}

// ErrorPrototypeFor returns the prototype registered for an error name,
// falling back to Error.prototype when the specific one is unknown.
func ErrorPrototypeFor(name string) *Object {
	if errorPrototypes != nil {
		if p, ok := errorPrototypes[name]; ok {
			return p
		}
	}
	return DefaultErrorPrototype
}

// DefaultErrorPrototype is installed by the runtime once Error.prototype
// exists, so errors raised from native code share the realm's prototype chain.
var DefaultErrorPrototype *Object

// SetDefaultErrorPrototype installs the realm's Error.prototype.
func SetDefaultErrorPrototype(p *Object) { DefaultErrorPrototype = p }

var DefaultObjectPrototype *Object

// SetDefaultObjectPrototype installs the runtime's Object.prototype.
func SetDefaultObjectPrototype(p *Object) { DefaultObjectPrototype = p }

// NewObject creates a new empty object.
func NewObject() *Object {
	return &Object{
		Class:       "Object",
		Properties:  make(map[string]Value),
		Extensible:  true,
		HiddenClass: RootHiddenClass,
		Prototype:   DefaultObjectPrototype,
	}
}

// NewObjectSized creates an object prepared for a literal with n keys.
//
// Shape-precomputed literals fill nothing but Slots, so the property map is
// left nil and the object is marked slotsOnly: whatever reads Properties or
// PropertyOrder later rebuilds them from the hidden class once. That removes
// a map allocation (plus its bucket array) from every object literal.
func NewObjectSized(n int) *Object {
	o := &Object{
		Class:       "Object",
		Extensible:  true,
		HiddenClass: RootHiddenClass,
	}
	if n > 0 {
		o.Slots = make([]Value, 0, n)
		o.slotsOnly = true
	} else {
		o.Properties = make(map[string]Value)
	}
	return o
}

// NewObjectLiteral creates the backing object for an object literal whose
// key set is known at compile time. Unlike NewObject it deliberately leaves
// Properties nil: OP_INIT_PROP fills Slots directly and syncProps builds the
// map (and the key order) only if the program ever reads them. Skipping the
// map here removes one allocation plus one map bucket array per literal,
// which dominated GC cost in allocation-heavy loops.
func NewObjectLiteral(n int) *Object {
	o := &Object{
		Class:       "Object",
		Extensible:  true,
		HiddenClass: RootHiddenClass,
		Prototype:   DefaultObjectPrototype,
	}
	if n > 0 {
		o.Slots = make([]Value, 0, n)
		o.slotsOnly = true
	}
	return o
}

// DefaultArrayPrototype is installed by the runtime so array literals inherit
// Array.prototype (giving them .map, .constructor and the rest).
var DefaultArrayPrototype *Object

// SetDefaultArrayPrototype installs the runtime's Array.prototype.
func SetDefaultArrayPrototype(p *Object) { DefaultArrayPrototype = p }

// NewArray creates a new array object.
func NewArray(elements []Value) *Object {
	o := NewObject()
	o.Class = "Array"
	o.IsArray = true
	o.ArrayData = elements
	if DefaultArrayPrototype != nil {
		o.Prototype = DefaultArrayPrototype
	}
	return o
}

// Get retrieves a property.
func (o *Object) Get(name string) (Value, bool) {
	if o == nil {
		return Undefined(), false
	}
	if o.slotsOnly {
		// Slots may answer without building the map.
		if o.HiddenClass != nil {
			if slot := o.HiddenClass.SlotFor(name); slot >= 0 && slot < len(o.Slots) {
				if o.deletedProps == nil {
					return o.Slots[slot], true
				}
				if _, gone := o.deletedProps[name]; !gone {
					return o.Slots[slot], true
				}
			}
		}
		o.syncProps()
	}
	if o.IsArray {
		if idx, err := strconv.Atoi(name); err == nil && idx >= 0 && idx < len(o.ArrayData) {
			return o.ArrayData[idx], true
		}
		switch name {
		case "length":
			return Number(float64(len(o.ArrayData))), true
		}
	}
	// Fast path: HiddenClass slot lookup. Skip it once a property has been
	// removed, because the shape still lists the deleted name.
	if !o.HadDeletes && o.HiddenClass != nil && len(o.Slots) > 0 {
		if slot := o.HiddenClass.SlotFor(name); slot >= 0 && slot < len(o.Slots) {
			return o.Slots[slot], true
		}
	}
	// Slow path: map lookup
	if v, ok := o.Properties[name]; ok {
		return v, true
	}
	if o.Prototype != nil {
		return o.Prototype.Get(name)
	}
	return Undefined(), false
}

// Set sets a property.
func (o *Object) Set(name string, v Value) {
	if o == nil {
		return
	}
	// Inherited setters are NOT dispatched here: value has no way to run user
	// bytecode. SET_PROPERTY and OP_INC_PROP walk the prototype chain and call
	// the setter from the interpreter before falling back to this data write.

	// A literal keeps its data in slots only; materialise the map before any
	// branch below reads or writes it. This was called twice, and the first
	// call happened before the nil check -- so a nil receiver would have been
	// dereferenced, and every Set on a slots-only literal paid for a second
	// no-op sync in the hottest object path there is.
	o.syncProps()
	if !o.Extensible {
		// Frozen object: check if property already exists
		if _, ok := o.Properties[name]; !ok {
			return // Can't add new properties to frozen object
		}
		// Can't modify existing properties on frozen object either
		return
	}
	if o.IsArray && name == "length" {
		newLen := int(v.ToNumber())
		if newLen < len(o.ArrayData) {
			o.ArrayData = o.ArrayData[:newLen]
		} else {
			for len(o.ArrayData) < newLen {
				o.ArrayData = append(o.ArrayData, Undefined())
			}
		}
		return
	}
	if o.IsArray {
		if idx, err := strconv.Atoi(name); err == nil && idx >= 0 {
			for len(o.ArrayData) <= idx {
				o.ArrayData = append(o.ArrayData, Undefined())
			}
			o.ArrayData[idx] = v
			return
		}
	}
	if o.deletedProps != nil {
		if _, gone := o.deletedProps[name]; gone {
			delete(o.deletedProps, name)
		}
	}
	// HiddenClass fast path: if property exists in hidden class, use slot
	if o.HiddenClass != nil {
		if slot := o.HiddenClass.SlotFor(name); slot >= 0 {
			if slot < len(o.Slots) {
				o.Slots[slot] = v
			} else {
				// Grow slots
				for len(o.Slots) <= slot {
					o.Slots = append(o.Slots, Undefined())
				}
				o.Slots[slot] = v
			}
			// Mirror into Properties for the APIs that still read it
			// (HasOwn / Object.keys depend on the map today). Keep this in
			// sync until those paths migrate to slots.
			if _, exists := o.Properties[name]; !exists {
				o.PropertyOrder = append(o.PropertyOrder, name)
			}
			o.Properties[name] = v
			return
		}
		// New property: transition hidden class
		o.HiddenClass = o.HiddenClass.AddProperty(name)
		slot := o.HiddenClass.SlotFor(name)
		for len(o.Slots) <= slot {
			o.Slots = append(o.Slots, Undefined())
		}
		o.Slots[slot] = v
	}
	if o.Properties == nil {
		o.Properties = make(map[string]Value, 8)
	}
	if _, exists := o.Properties[name]; !exists {
		o.PropertyOrder = append(o.PropertyOrder, name)
	}
	o.Properties[name] = v
}

// SyncProps flushes the slot view of a fresh literal into the Properties map
// (and the key order). Safe to call on any object.
func (o *Object) SyncProps() { o.syncProps() }

// syncProps materialises Properties/PropertyOrder from the hidden class chain
// for an object that was filled through Slots only.
func (o *Object) syncProps() {
	if !o.slotsOnly {
		if o.Properties == nil {
			o.Properties = make(map[string]Value)
		}
		return
	}
	o.slotsOnly = false
	if o.HiddenClass == nil {
		if o.Properties == nil {
			o.Properties = make(map[string]Value)
		}
		return
	}
	names := o.HiddenClass.PropertyNames
	if o.Properties == nil {
		o.Properties = make(map[string]Value, len(names))
	}
	o.PropertyOrder = o.PropertyOrder[:0]
	for i, n := range names {
		if o.deletedProps != nil {
			if _, gone := o.deletedProps[n]; gone {
				continue
			}
		}
		var v Value
		if i < len(o.Slots) {
			v = o.Slots[i]
		} else {
			v = Undefined()
		}
		o.Properties[n] = v
		o.PropertyOrder = append(o.PropertyOrder, n)
	}
}

// HasOwn checks if the object has an own property.
func (o *Object) HasOwn(name string) bool {
	if o == nil {
		return false
	}
	if o.deletedProps != nil {
		if _, gone := o.deletedProps[name]; gone {
			return false
		}
	}
	if o.IsArray {
		if idx, err := strconv.Atoi(name); err == nil && idx >= 0 && idx < len(o.ArrayData) {
			return true
		}
		o.syncProps()
		_, ok := o.Properties[name]
		return ok
	}
	if !o.HadDeletes && o.HiddenClass != nil && o.HiddenClass.SlotFor(name) >= 0 {
		return true
	}
	_, ok := o.Properties[name]
	return ok
}

// HasProperty checks the prototype chain.
func (o *Object) HasProperty(name string) bool {
	if o == nil {
		return false
	}
	if o.HasOwn(name) {
		return true
	}
	if o.Prototype != nil {
		return o.Prototype.HasProperty(name)
	}
	return false
}

// Delete removes a property.
func (o *Object) Delete(name string) bool {
	if o == nil {
		return false
	}
	o.syncProps()
	if _, ok := o.Properties[name]; !ok {
		return true
	}
	o.HadDeletes = true
	delete(o.Properties, name)
	for i, p := range o.PropertyOrder {
		if p == name {
			o.PropertyOrder = append(o.PropertyOrder[:i], o.PropertyOrder[i+1:]...)
			break
		}
	}
	// Also clear the slot in Slots (HiddenClass optimization)
	if o.HiddenClass != nil {
		if slot := o.HiddenClass.SlotFor(name); slot >= 0 && slot < len(o.Slots) {
			o.Slots[slot] = Undefined()
		}
	}
	return true
}

// Keys returns own property keys.
func (o *Object) Keys() []string {
	o.syncProps()
	if o.IsArray {
		keys := make([]string, 0, len(o.ArrayData)+len(o.Properties))
		for i := range o.ArrayData {
			keys = append(keys, strconv.Itoa(i))
		}
		keys = append(keys, enumerable(o.PropertyOrder, o)...)
		return keys
	}
	// The filtered path allocates, so take it only when something can actually
	// be hidden. nonEnumerable has to be part of that test: an object built
	// purely through defineProperty has no tombstones and no private members,
	// yet its keys are exactly the ones we must drop.
	if o.deletedProps == nil && o.nonEnumerable == nil && !o.hasPrivateProps() {
		return o.PropertyOrder
	}
	return enumerable(o.PropertyOrder, o)
}

// PrivateKeyPrefix starts every compiler-mangled private class member key.
// The compiler rewrites "#p" into PrivateKeyPrefix + "<classID>:p" so that the
// same private name in two different classes stays two distinct bindings.
const PrivateKeyPrefix = "\x00#"

// TDZSentinel marks a lexically-declared binding (let / const / class) whose
// initialiser has not run yet. JavaScript puts such bindings in the temporal
// dead zone: reading one throws ReferenceError instead of yielding undefined.
//
// A dedicated sentinel is required because undefined is a perfectly legal
// value for an initialised binding, so the two states cannot be told apart by
// the payload alone. The value is a Symbol that is unreachable from script
// code, hence no user value can ever compare equal to it.
var TDZSentinel = SymbolVal(NewSymbol("[[tdz]]"))

// IsTDZ reports whether v is the temporal-dead-zone marker.
func (v Value) IsTDZ() bool {
	return v.tag == TypeSymbol && v.sym == TDZSentinel.sym
}

// IsPrivateKey reports whether k is a class private member key, in either the
// mangled form produced by the compiler or the bare "#name" form.
// Private members must never show up in Object.keys, for-in or JSON.
func IsPrivateKey(k string) bool {
	if len(k) == 0 {
		return false
	}
	if k[0] == '#' {
		return true
	}
	return len(k) > len(PrivateKeyPrefix) && k[:len(PrivateKeyPrefix)] == PrivateKeyPrefix
}

// enumerable filters a key list the way Object.keys must see it: removed keys
// disappear, and class private members (stored under their "#name" key because
// this runtime has no separate private slot) are never enumerated.
func enumerable(order []string, o *Object) []string {
	out := make([]string, 0, len(order))
	for _, k := range order {
		if IsPrivateKey(k) {
			continue
		}
		if o != nil {
			if o.deletedProps != nil {
				if _, gone := o.deletedProps[k]; gone {
					continue
				}
			}
			// Object.defineProperty(..., {enumerable:false}) keeps the value
			// reachable but out of Object.keys, for-in and JSON.
			if o.nonEnumerable != nil {
				if _, hidden := o.nonEnumerable[k]; hidden {
					continue
				}
			}
		}
		out = append(out, k)
	}
	return out
}

// hasPrivateProps reports whether any key in the shape is a private name.
func (o *Object) hasPrivateProps() bool {
	if o.HiddenClass != nil {
		for _, n := range o.HiddenClass.PropertyNames {
			if IsPrivateKey(n) {
				return true
			}
		}
	}
	// Objects built through Set() without a HiddenClass keep their keys only in
	// PropertyOrder, so the shape check above can miss them.
	for _, n := range o.PropertyOrder {
		if IsPrivateKey(n) {
			return true
		}
	}
	return false
}

// HiddenClass represents V8-style hidden classes for object shape optimization.
// Each hidden class records the property layout (name -> slot index).
// When a new property is added, a transition is created to a new hidden class.
type HiddenClass struct {
	ID           int
	Parent       *HiddenClass
	PropertyNames []string      // ordered property names
	SlotMap      map[string]int // property name -> slot index (root only; kept for compatibility)
	Transitions  map[string]*HiddenClass // property name -> next hidden class

	// A class adds exactly one property, so describing it with a name+slot
	// pair avoids copying the parent's whole slot map on every transition.
	ownName string
	ownSlot int
	hasOwn  bool
}

var hiddenClassIDCounter = 0

// RootHiddenClass is the empty hidden class (no properties).
var RootHiddenClass = &HiddenClass{
	ID:      0,
	SlotMap: make(map[string]int),
	Transitions: make(map[string]*HiddenClass),
}

// AddProperty transitions to a new hidden class by adding a property.
//
// The transition only records the new name and slot; SlotFor walks the parent
// chain instead of each class copying its parent's whole map. Copying made
// object-literal creation O(n^2) in the property count, which dominated the
// object-literal benchmark.
func (hc *HiddenClass) AddProperty(name string) *HiddenClass {
	if next, ok := hc.Transitions[name]; ok {
		return next
	}
	hiddenClassIDCounter++
	slot := len(hc.PropertyNames)
	next := &HiddenClass{
		ID:            hiddenClassIDCounter,
		Parent:        hc,
		PropertyNames: append(append(make([]string, 0, slot+1), hc.PropertyNames...), name),
		SlotMap:       nil, // lookups walk Parent instead of copying
		Transitions:   make(map[string]*HiddenClass, 1),
		ownName:       name,
		ownSlot:       slot,
		hasOwn:        true,
	}
	hc.Transitions[name] = next
	return next
}

// SlotFor returns the slot index for a property name, or -1 if not found.
func (hc *HiddenClass) SlotFor(name string) int {
	for h := hc; h != nil; h = h.Parent {
		if h.hasOwn && h.ownName == name {
			return h.ownSlot
		}
	}
	return -1
}

// InlineCacheEntry caches a property access for fast lookup.
type InlineCacheEntry struct {
	HiddenClassID int
	Slot          int
	Offset        int // for array-like access
}


// --- Function ---

// Function represents a JavaScript function.
type Function struct {
	Name       string
	Native     func(this Value, args []Value) Value
	Closure    *Closure
	IsNative   bool
	IsArrow    bool
	IsGenerator   bool
	IsConstructor bool
	Prototype  *Object
	Properties map[string]Value
	Getters    map[string]*Function // accessors defined on the function itself (static get x)
	Setters    map[string]*Function // accessors defined on the function itself (static set x)
	// Source is the function's original source text. Function.prototype.toString
	// must return it verbatim (ECMA-262 20.2.3.5); native functions leave it
	// empty and report [native code].
	Source string
}

// Closure holds the captured environment for a compiled function.
// UpvalueBox is a mutable container for closure-captured variables.
type UpvalueBox struct {
	Value Value
}

type Closure struct {
	Bytecode    interface{} // *bytecode.Function, typed as interface{} to avoid circular dep
	Upvalues    []Value
	UpvBoxes    []*UpvalueBox
	Environment map[string]Value
}

// Call invokes the function with the given this value and arguments.
func (f *Function) Call(this Value, args ...Value) Value {
	if f.IsNative {
		return f.Native(this, args)
	}
	// Non-native call would go through the VM — return undefined for now
	return Undefined()
}

// AsObject wraps the function as an Object.
func (f *Function) AsObject() *Object {
	o := NewObject()
	o.Class = "Function"
	o.IsCallable = true
	o.Properties["name"] = String(f.Name)
	o.Properties["length"] = Number(float64(len(f.Properties)))
	return o
}

// NewFunction creates a native function.
func NewFunction(name string, native func(this Value, args []Value) Value) *Function {
	return &Function{
		Name:       name,
		Native:     native,
		IsNative:   true,
		Properties: make(map[string]Value),
	}
}

// IsSlotsOnly reports whether the Properties map still lags behind Slots.
func (o *Object) IsSlotsOnly() bool { return o.slotsOnly }

// AllProperties returns every own property of the object.
//
// Literals built slots-only keep their values in Slots and their names in the
// hidden class, with Properties nil. Callers that need to enumerate own
// properties (spread, Object.keys, JSON) must not read Properties directly:
// for a fresh literal it is empty, which makes {...obj} silently drop
// everything. syncProps materialises the map exactly once.
// AsFunction reinterprets a callable object as a *Function.
//
// defineProperty needs to keep accessor descriptors, which arrive as callable
// objects rather than *Function values, so the getter map needs a function
// view. Returns nil when o is not callable.
func (o *Object) AsFunction() *Function {
	if o == nil || !o.IsCallable || o.Native == nil {
		return nil
	}
	return &Function{Native: o.Native}
}

func (o *Object) AllProperties() map[string]Value {
	if o.Properties == nil || o.slotsOnly {
		o.syncProps()
	}
	return o.Properties
}

// MarkSlotsOnly tells the object that its slots are authoritative and that
// Properties/PropertyOrder have not been filled in yet.
func (o *Object) MarkSlotsOnly() { o.slotsOnly = true }

// upperExpand holds the 1:many case expansions from the Unicode tables that a
// rune-by-rune ToUpper cannot express.
var upperExpand = map[rune]string{
	'\u00df':   "SS",
	'\ufb00':   "FF",
	'\ufb01':   "FI",
	'\ufb02':   "FL",
	'\ufb03':   "FFI",
	'\ufb04':   "FFL",
	'\ufb05':   "ST",
	'\ufb06':   "ST",
	'\u0149':   "\u02bcN",
	'\u01f0':   "J\u030c",
	'\u1e96':   "H\u0331",
	'\u1e97':   "T\u0308",
	'\u1e98':   "W\u030a",
	'\u1e99':   "Y\u030a",
	'\u1e9a':   "A\u02be",
	'\u0587':   "\u0535\u0552",
}

var lowerExpand = map[rune]string{
	'\u0130': "i\u0307",
}

// ToUpperCaseJS applies the Unicode uppercase mapping including the 1:many
// expansions (ß -> SS) that strings.ToUpper leaves alone.
func ToUpperCaseJS(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 4)
	for _, r := range s {
		if exp, ok := upperExpand[r]; ok {
			b.WriteString(exp)
			continue
		}
		b.WriteRune(unicode.ToUpper(r))
	}
	return b.String()
}

// ToLowerCaseJS is the mirror image, needed for U+0130.
func ToLowerCaseJS(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 4)
	for _, r := range s {
		if exp, ok := lowerExpand[r]; ok {
			b.WriteString(exp)
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
