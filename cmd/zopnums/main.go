package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
)

func main() {
	// Print every opcode in 95..115 to see the real layout.
	for i := 95; i <= 118; i++ {
		op := bytecode.Opcode(i)
		fmt.Printf("%3d  %s\n", i, op.String())
	}
}