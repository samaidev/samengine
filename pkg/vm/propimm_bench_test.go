package vm

import "testing"

// Small scripts so VM construction does not dominate: the loop runs inside a
// single Run call and the fused opcode is the only hot instruction.
const propImmSrc = `
var o = { n: 0 };
for (var i = 0; i < 200000; i++) { o.n += 1; }
o.n;
`

const propIncSrc = `
var o = { n: 0 };
for (var i = 0; i < 200000; i++) { o.n++; }
o.n;
`

func benchRun(b *testing.B, src string) {
	b.ReportAllocs()
	warm := New()
	if _, err := warm.Run(src); err != nil {
		b.Fatalf("warmup: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m := New()
		if _, err := m.Run(src); err != nil {
			b.Fatalf("run: %v", err)
		}
	}
}

func BenchmarkPropAddImmLoop(b *testing.B) { benchRun(b, propImmSrc) }
func BenchmarkPropIncLoop(b *testing.B)    { benchRun(b, propIncSrc) }