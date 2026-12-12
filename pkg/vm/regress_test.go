package vm

import "testing"

// Regression tests for the backreference / case-folding / normalize fixes.
// Each case below produced a wrong answer (or undefined) before the fix.

func TestBackrefBasic(t *testing.T) {
	cases := []struct{ src string; want bool }{
		{`/(a)\1/.test('aa')`, true},
		{`/(a)\1/.test('ab')`, false},
		{`/(\d)\1/.test('11')`, true},
		{`/(\d)\1/.test('12')`, false},
		{`/(ab)\1/.test('abab')`, true},
		{`/(ab)\1/.test('abac')`, false},
		{`/(x)\1\1/.test('xxx')`, true},
	}
	for _, c := range cases {
		if got := runBool(t, c.src); got != c.want {
			t.Errorf("%s = %v, want %v", c.src, got, c.want)
		}
	}
}

func TestBackrefExecText(t *testing.T) {
	// The wildcard substitution must stay lazy, otherwise exec() reports a
	// longer match than the reference actually spans.
	if got := runString(t, `/(\w)\1/.exec('aabb')[0]`); got != "aa" {
		t.Errorf("exec()[0] = %q, want %q", got, "aa")
	}
	if got := runString(t, `/(\w)\1/.exec('aabb')[1]`); got != "a" {
		t.Errorf("exec()[1] = %q, want %q", got, "a")
	}
}

func TestCaseExpansionFixes(t *testing.T) {
	cases := []struct{ src, want string }{
		{`'\u00df'.toUpperCase()`, "SS"},
		{`'\ufb01'.toUpperCase()`, "FI"},
		{`'\u0130'.toLowerCase()`, "\u0069\u0307"},
		{`'abc'.toUpperCase()`, "ABC"},
		{`'ABC'.toLowerCase()`, "abc"},
	}
	for _, c := range cases {
		if got := runString(t, c.src); got != c.want {
			t.Errorf("%s = %q, want %q", c.src, got, c.want)
		}
	}
}

func TestNormalizeReturnsString(t *testing.T) {
	for _, form := range []string{"NFC", "NFD", "NFKC", "NFKD"} {
		src := `typeof "abc".normalize("` + form + `")`
		if got := runString(t, src); got != "string" {
			t.Errorf("normalize(%q) type = %q, want string", form, got)
		}
	}
}

func TestAddNoSpuriousConcat(t *testing.T) {
	cases := []struct{ src, want string }{
		{`'' + (1+2)`, "3"},
		{`'5'+1`, "51"},
		{`[1,2]+1`, "1,21"},
		{`[]+1`, "1"},
		{`1+[2]`, "12"},
	}
	for _, c := range cases {
		if got := runString(t, c.src); got != c.want {
			t.Errorf("%s = %q, want %q", c.src, got, c.want)
		}
	}
}

func TestTemplateLiteralAdjacentExpressions(t *testing.T) {
	cases := []struct{ src, want string }{
		{"`${1}${2}`", "12"},
		{"`a${1}b${2}c`", "a1b2c"},
		{"`${1}${2}${3}`", "123"},
	}
	for _, c := range cases {
		if got := runString(t, c.src); got != c.want {
			t.Errorf("%s = %q, want %q", c.src, got, c.want)
		}
	}
}

func TestFrozenObjectRejectsFusedWrite(t *testing.T) {
	cases := []struct{ src string; want float64 }{
		{`var o=Object.freeze({n:1}); o.n+=1; o.n`, 1},
		{`var o=Object.freeze({n:1}); o.n++; o.n`, 1},
		{`var o={n:1}; o.n+=1; o.n`, 2},
		{`var o={n:1}; o.n++; o.n`, 2},
	}
	for _, c := range cases {
		if got := runNum(t, c.src); got != c.want {
			t.Errorf("%s = %v, want %v", c.src, got, c.want)
		}
	}
}

func TestRegexGlobalLastIndex(t *testing.T) {
	if got := runNum(t,
		`var r=/a/g; var n=0; while(r.test("aa")){n++; if(n>5)break;} n`); got != 2 {
		t.Errorf("global test loop ran %v times, want 2", got)
	}
}

func TestRegexFlagEffects(t *testing.T) {
	cases := []struct{ src string; want bool }{
		{`/^b$/m.test("a\nb")`, true},
		{`/./s.test("\n")`, true},
		{`/A/i.test("a")`, true},
	}
	for _, c := range cases {
		if got := runBool(t, c.src); got != c.want {
			t.Errorf("%s = %v, want %v", c.src, got, c.want)
		}
	}
	if got := runNum(t, `/a(b)?/.exec("a").length`); got != 2 {
		t.Errorf("optional group length = %v, want 2", got)
	}
	if got := runString(t, `/(?<y>\d+)/.exec("ab12").groups.y`); got != "12" {
		t.Errorf("named group = %q, want 12", got)
	}
}