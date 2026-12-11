package main

// Prefix increments return the NEW value; postfix returns the OLD one. The two
// compile to sequences that differ only in whether INC/DEC sits before or after
// the DUP, so a wrong fusion rule silently swaps the two semantics. These cases
// separate them for locals, upvalues and globals.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	cases := []struct{ name, src, want string }{
		// --- globals ---
		{"global postfix ret", `var g=0; var a=g++; a`, "0"},
		{"global postfix stored", `var g=0; g++; g`, "1"},
		{"global postfix both", `var g=0; var a=g++; a+","+g`, "0,1"},
		{"global prefix ret", `var g=0; var a=++g; a`, "1"},
		{"global prefix both", `var g=0; var a=++g; a+","+g`, "1,1"},
		{"global postdec", `var g=5; var a=g--; a+","+g`, "5,4"},
		{"global predec", `var g=5; var a=--g; a+","+g`, "4,4"},
		{"global sequence", `var g=0; var a=g++, b=g++, c=g++; a+","+b+","+c+","+g`, "0,1,2,3"},
		{"global in expr", `var g=1; var r=++g + 10; r+","+g`, "12,2"},

		// --- locals ---
		{"local prefix both", `var i=0; var a=++i; a+","+i`, "1,1"},
		{"local predec both", `var i=5; var a=--i; a+","+i`, "4,4"},
		{"local prefix in fn", `function f(){var n=0; var a=++n; return a+","+n} f()`, "1,1"},
		{"local predec in fn", `function f(){var n=5; var a=--n; return a+","+n} f()`, "4,4"},
		{"local prefix twice", `function f(){var n=0; var a=++n, b=++n; return a+","+b+","+n} f()`, "1,2,2"},

		// --- upvalues ---
		{"upv prefix ret", `function mk(){var n=0; return function(){return ++n}} var c=mk(); c()`, "1"},
		{"upv prefix seq", `function mk(){var n=0; return function(){return ++n}} var c=mk(); c(); c(); c()`, "3"},
		{"upv predec ret", `function mk(){var n=5; return function(){return --n}} var c=mk(); c()`, "4"},
		{"upv predec seq", `function mk(){var n=5; return function(){return --n}} var c=mk(); c(); c(); c()`, "2"},
		{"upv prefix and read", `function mk(){var n=0; var inc=function(){return ++n}; var get=function(){return n}; return inc()+","+get()} mk()`, "1,1"},

		// --- prefix vs postfix interleaved on the same variable ---
		{"mixed upv", `function mk(){var n=0; return function(){ return (n++) + "," + (++n) + "," + n }} var c=mk(); c()`, "0,2,2"},
		{"mixed global", `var g=0; (g++)+","+(++g)+","+g`, "0,2,2"},

		// --- loops that use prefix in the update clause ---
		{"prefix loop", `var s=0; for(var i=0;i<5;++i){ s=s+i } s`, "10"},
		{"prefix countdown", `var s=0; for(var i=5;i>0;--i){ s=s+i } s`, "15"},

		// --- non-number coercion ---
		{"prefix string", `var g="3"; var a=++g; a+","+g`, "4,4"},
		{"prefix bool", `var g=true; var a=++g; a+","+g`, "2,2"},

		// --- decrement below zero / increments past float ---
		{"global dec below zero", `var g=1; g--; g--; g`, "-1"},
		{"local dec below zero", `function f(){var n=1; n--; n--; return n} f()`, "-1"},

		// --- statement forms must still work ---
		{"global stmt inc", `var g=0; for(var i=0;i<5;i++){ g++ } g`, "5"},
		{"global stmt dec", `var g=5; for(var i=0;i<5;i++){ g-- } g`, "0"},
	}
	fail := 0
	for _, c := range cases {
		v := vm.New()
		r, err := v.Run(c.src)
		got := "ERR:" + fmt.Sprint(err)
		if err == nil {
			got = r.String()
		}
		if got == c.want {
			fmt.Printf("PASS %s\n", c.name)
		} else {
			fail++
			fmt.Printf("FAIL %-24s got %-10s want %s\n", c.name, got, c.want)
		}
	}
	fmt.Printf("\n%d cases, %d failed\n", len(cases), fail)
}