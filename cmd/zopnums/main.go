package main

// Print the real numeric value of every superinstruction, so the name table
// and the interpreter handlers can be checked against ground truth instead of
// assumed.

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
)

func main() {
	ops := []struct {
		name string
		op   bytecode.Opcode
	}{
		{"OP_ADD_LOCAL_LOCAL", bytecode.OP_ADD_LOCAL_LOCAL},
		{"OP_ADD_GLOBAL_LOCAL", bytecode.OP_ADD_GLOBAL_LOCAL},
		{"OP_MUL_INT", bytecode.OP_MUL_INT},
		{"OP_ADD_INT", bytecode.OP_ADD_INT},
		{"OP_SUB_INT", bytecode.OP_SUB_INT},
		{"OP_STORE_GLOBAL_KEEP", bytecode.OP_STORE_GLOBAL_KEEP},
		{"OP_INC_LOCAL", bytecode.OP_INC_LOCAL},
	}
	for _, o := range ops {
		fmt.Printf("%-22s = %3d   OpcodeNames[%d] = %q\n", o.name, int(o.op), int(o.op), bytecode.OpcodeNames[int(o.op)])
	}
}