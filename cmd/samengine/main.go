package main

import (
	"flag"
	"fmt"
	"io/ioutil"
	"os"

	"github.com/samaidev/samengine/pkg/vm"
)

func main() {
	var (
		file    string
		expr    string
		jitFlag bool
		version bool
	)

	flag.StringVar(&file, "f", "", "JavaScript file to execute")
	flag.StringVar(&expr, "e", "", "JavaScript expression to evaluate")
	flag.BoolVar(&jitFlag, "jit", false, "Enable JIT compilation")
	flag.BoolVar(&version, "v", false, "Print version")
	flag.Parse()

	if version {
		fmt.Println("SamEngine v0.1.0 (pure-Go JavaScript engine)")
		fmt.Println("  Interpreter: register-based bytecode VM")
		fmt.Println("  JIT: x86-64 baseline (experimental)")
		fmt.Println("  Target: ECMAScript 2024+")
		os.Exit(0)
	}

	var source string
	if file != "" {
		data, err := ioutil.ReadFile(file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading file: %v\n", err)
			os.Exit(1)
		}
		source = string(data)
	} else if expr != "" {
		source = expr
	} else if flag.NArg() > 0 {
		source = flag.Arg(0)
	} else {
		// REPL mode
		repl()
		return
	}

	// Create VM
	var engine *vm.VM
	if jitFlag {
		engine = vm.NewWithJIT(nil) // JIT backend will be wired up later
	} else {
		engine = vm.New()
	}

	// Execute
	result, err := engine.Run(source)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}

	// Print result if it's an expression
	if expr != "" {
		fmt.Println(result.ToString())
	}
}

func repl() {
	fmt.Println("SamEngine v0.1.0 — Interactive REPL")
	fmt.Println("Type .exit to quit")
	fmt.Println()

	engine := vm.New()
	buf := ""

	for {
		prompt := "> "
		if buf != "" {
			prompt = "... "
		}
		fmt.Print(prompt)

		var line string
		fmt.Scanln(&line)

		if line == ".exit" {
			break
		}

		buf += line + "\n"

		// Try to run the accumulated buffer
		result, err := engine.Run(buf)
		if err != nil {
			// Check if it's a syntax error that might be fixed with more input
			fmt.Printf("Error: %v\n", err)
			buf = ""
			continue
		}

		if !result.IsUndefined() {
			fmt.Println(result.ToString())
		}
		buf = ""
	}
}
