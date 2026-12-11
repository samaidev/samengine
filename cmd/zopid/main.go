package main

import (
	"fmt"

	"github.com/samaidev/samengine/pkg/bytecode"
)

func main() {
	pairs := []struct {
		name string
		op   bytecode.Opcode
	}{
		{"OP_AWAIT", bytecode.OP_AWAIT},
		{"OP_ADD_LOCAL_LOCAL", bytecode.OP_ADD_LOCAL_LOCAL},
		{"OP_ADD_GLOBAL_LOCAL", bytecode.OP_ADD_GLOBAL_LOCAL},
		{"OP_MUL_INT", bytecode.OP_MUL_INT},
		{"OP_ADD_INT", bytecode.OP_ADD_INT},
		{"OP_SUB_INT", bytecode.OP_SUB_INT},
		{"OP_STORE_GLOBAL_KEEP", bytecode.OP_STORE_GLOBAL_KEEP},
		{"OP_INC_LOCAL", bytecode.OP_INC_LOCAL},
		{"OP_STORE_LOCAL_KEEP", bytecode.OP_STORE_LOCAL_KEEP},
	}
	for _, p := range pairs {
		fmt.Printf("%-22s = %3d   String()=%q\n", p.name, uint8(p.op), p.op.String())
	}
}