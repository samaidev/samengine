package vm

import "testing"

// TestStringLiteralNotRegex guards a compiler bug where any string literal
// whose value began with '/' was compiled to a RegExp instead of a string.
// The trigger was `"/"` itself: the check used `raw[0] == '/'` on the value,
// but a regex literal and a string literal both carry their text in Value, so
// only the Raw form (quoted vs unquoted) can tell them apart.
func TestStringLiteralNotRegex(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"bare_slash_typeof", `typeof "/"`, "string"},
		{"bare_slash_length", `("/").length`, "1"},
		{"bare_slash_concat", `"a" + "/" + "b"`, "a/b"},
		{"slash_only", `"/"`, "/"},
		{"slash_prefix", `"/abc"`, "/abc"},
		{"slash_suffix", `"abc/"`, "abc/"},
		{"slash_middle", `"a/b"`, "a/b"},
		{"path_literal", `"/usr/local/bin"`, "/usr/local/bin"},
		{"double_slash", `"//"`, "//"},
		{"slash_in_array", `var a=["/","x"]; a[0]+","+a[1]`, "/,x"},
		{"slash_repeat", `"/".repeat(3)`, "///"},
		{"slash_equality", `"/" === "/" ? "same" : "diff"`, "same"},
		{"slash_char_code", `String("/".charCodeAt(0))`, "47"},
		{"slash_json", `JSON.stringify("/")`, `"/"`},

		// real regex literals must still work
		{"regex_still_works", `/abc/.test("xabcx")`, "true"},
		{"regex_typeof", `typeof /abc/`, "object"},
		{"regex_source", `/^a+$/.source`, "^a+$"},
		{"regex_flags", `/abc/gi.flags`, "gi"},
		{"regex_replace", `"a1b2".replace(/\d/g, "#")`, "a#b#"},
		{"regex_match", `"abc".match(/b/)[0]`, "b"},
		{"regex_in_string_context", `"" + /x/.source`, "x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := New()
			got, err := v.Run(c.src)
			if err != nil {
				t.Fatalf("src=%q error: %v", c.src, err)
			}
			g := got.ToString()
			if g != c.want {
				t.Errorf("src=%q\n  got  %q\n  want %q", c.src, g, c.want)
			}
		})
	}
}
