package gojaapi

import "testing"

func TestGojaBasicRun(t *testing.T) {
	r := New()
	v, err := r.RunString(`1 + 2`)
	if err != nil {
		t.Fatalf("RunString: %v", err)
	}
	if v.ToInteger() != 3 {
		t.Errorf("1+2 = %v, want 3", v.ToInteger())
	}
}

func TestGojaSetGet(t *testing.T) {
	r := New()
	r.Set("x", 42)
	if got := r.Get("x").ToInteger(); got != 42 {
		t.Errorf("Get x = %v want 42", got)
	}
	v, _ := r.RunString(`x * 2`)
	if v.ToInteger() != 84 {
		t.Errorf("x*2 = %v want 84", v.ToInteger())
	}
}

func TestGojaNativeFunc(t *testing.T) {
	r := New()
	r.Set("add", func(a, b int) int { return a + b })
	v, err := r.RunString(`add(3, 4)`)
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if v.ToInteger() != 7 {
		t.Errorf("add(3,4) = %v want 7", v.ToInteger())
	}
}

func TestGojaNativeFuncInLoop(t *testing.T) {
	r := New()
	r.Set("mul", func(a, b float64) float64 { return a * b })
	r.Set("add2", func(a, b float64) float64 { return a + b })
	v, err := r.RunString(`var s = 0; for (var i = 1; i <= 4; i++) { s = add2(s, mul(i, i)) } s`)
	if err != nil {
		t.Fatalf("loop: %v", err)
	}
	if v.ToInteger() != 30 {
		t.Errorf("loop sum = %v want 30", v.ToInteger())
	}
}

func TestGojaUnaryFunc(t *testing.T) {
	r := New()
	r.Set("sq", func(a float64) float64 { return a * a })
	v, err := r.RunString(`var s=0; for(var i=1;i<=4;i++){ s += sq(i) } s`)
	if err != nil {
		t.Fatalf("loop: %v", err)
	}
	if v.ToInteger() != 30 {
		t.Errorf("sq loop = %v want 30", v.ToInteger())
	}
}

func TestGojaExport(t *testing.T) {
	r := New()
	v, err := r.RunString(`({a: 1, b: "hi"})`)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	m, ok := v.Export().(map[string]interface{})
	if !ok {
		t.Fatalf("Export not a map")
	}
	if n, ok := m["a"].(float64); !ok || n != 1 {
		t.Errorf("Export a = %#v", m["a"])
	}
	if s, ok := m["b"].(string); !ok || s != "hi" {
		t.Errorf("Export b = %#v", m["b"])
	}
}

func TestGojaMapAndSlice(t *testing.T) {
	r := New()
	r.Set("cfg", map[string]interface{}{"port": 8080, "name": "srv"})
	v, err := r.RunString(`cfg.port + ":" + cfg.name`)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if v.ToString() != "8080:srv" {
		t.Errorf("map = %q want 8080:srv", v.ToString())
	}

	r2 := New()
	r2.Set("nums", []interface{}{1, 2, 3})
	v2, err := r2.RunString(`nums.length + ":" + nums.reduce(function(a,b){return a+b})`)
	if err != nil {
		t.Fatalf("slice: %v", err)
	}
	if v2.ToString() != "3:6" {
		t.Errorf("slice = %q want 3:6", v2.ToString())
	}

	v3, _ := r2.RunString(`nums.join("-")`)
	if v3.ToString() != "1-2-3" {
		t.Errorf("slice join = %q want 1-2-3", v3.ToString())
	}
	v4, _ := r2.RunString(`nums.map(function(x){return x*2}).join(",")`)
	if v4.ToString() != "2,4,6" {
		t.Errorf("slice map = %q want 2,4,6", v4.ToString())
	}
}

func TestGojaArrowWithNativeFunc(t *testing.T) {
	r := New()
	r.Set("inc", func(a int) int { return a + 1 })
	v, err := r.RunString(`[1,2,3].map(x => inc(x)).join(",")`)
	if err != nil {
		t.Fatalf("arrow: %v", err)
	}
	if v.ToString() != "2,3,4" {
		t.Errorf("arrow+native = %q want 2,3,4", v.ToString())
	}
}
