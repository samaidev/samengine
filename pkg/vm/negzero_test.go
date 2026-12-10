package vm_test

import (
	"testing"

	"github.com/samaidev/samengine/pkg/vm"
)

// TestNegativeZeroLiteral keeps -0 from being narrowed into a plain 0 by the
// integer-literal fast path in the compiler: the sign bit has to survive into
// the runtime value, because Object.is distinguishes them.
func TestNegativeZeroLiteral(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{`var z = -0; 1/z`, "-Infinity"},
		{`var z = 0 * -1; 1/z`, "-Infinity"},
		{`var z = -0; Object.is(z, 0)`, "false"},
		{`var z = -0; Object.is(z, -0)`, "true"},
		{`var z = 0; 1/z`, "Infinity"},
		// plain integers must still work through the inlined path
		{`var s=0; for(var i=0;i<10;i++){ s=s+i*2-1 } s`, "80"},
		{`2147483647 + 0`, "2147483647"},
		{`-2147483648 + 0`, "-2147483648"},
		// out of int32 range: must round-trip through the constant pool
		{`9007199254740991 + 0`, "9007199254740991"},
		{`1.5 + 1.5`, "3"},
	}
	for _, tc := range cases {
		v := vm.New()
		got, err := v.Run(tc.src)
		if err != nil {
			t.Errorf("%s: unexpected error: %v", tc.src, err)
			continue
		}
		if got.String() != tc.want {
			t.Errorf("%s: got %s, want %s", tc.src, got.String(), tc.want)
		}
	}
}
