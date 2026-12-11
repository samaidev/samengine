package vm

import "testing"

// 对照基准：融合版 vs 非融合等价写法
// o.n++ 会被融合成 OP_INC_PROP；
// 而 t = o.n; o.n = t + 1 不会被融合（中间有多余指令，模式不匹配）。

func BenchmarkIncPropFused(b *testing.B) {
	src := `var o = {n: 0}; for (var i = 0; i < 10000; i++) { o.n++ } o.n`
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v := New()
		v.Run(src)
	}
}

func BenchmarkIncPropUnfused(b *testing.B) {
	src := `var o = {n: 0}; for (var i = 0; i < 10000; i++) { o.n = o.n + 1 } o.n`
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v := New()
		v.Run(src)
	}
}
