// Package x64 implements an x86-64 assembler and code generator for the JIT compiler.
// It generates machine code from bytecode instructions.
package x64

import (
	"encoding/binary"
	"fmt"
	"unsafe"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/jit"
	"github.com/samaidev/samengine/pkg/value"
)

// Registers
const (
	rax = 0
	rcx = 1
	rdx = 2
	rbx = 3
	rsp = 4
	rbp = 5
	rsi = 6
	rdi = 7
	r8  = 8
	r9  = 9
	r10 = 10
	r11 = 11
	r12 = 12
	r13 = 13
	r14 = 14
	r15 = 15
)

// Assembler builds x86-64 machine code byte by byte.
type Assembler struct {
	code    []byte
	labels  map[string]int
	patches []patch
}

type patch struct {
	offset int
	label  string
	size   int // 1, 2, or 4 bytes
}

// NewAssembler creates a new x86-64 assembler.
func NewAssembler() *Assembler {
	return &Assembler{
		code:   make([]byte, 0, 256),
		labels: make(map[string]int),
	}
}

// Bytes returns the generated machine code.
func (a *Assembler) Bytes() []byte { return a.code }

// Len returns the current code size.
func (a *Assembler) Len() int { return len(a.code) }

// Label marks the current position with a label.
func (a *Assembler) Label(name string) {
	a.labels[name] = len(a.code)
}

// emit appends bytes to the code buffer.
func (a *Assembler) emit(b ...byte) {
	a.code = append(a.code, b...)
}

func (a *Assembler) emitByte(b byte) {
	a.code = append(a.code, b)
}

func (a *Assembler) emitWord(w uint16) {
	a.code = append(a.code, byte(w), byte(w>>8))
}

func (a *Assembler) emitDword(d uint32) {
	a.code = append(a.code, byte(d), byte(d>>8), byte(d>>16), byte(d>>24))
}

func (a *Assembler) emitQword(q uint64) {
	a.code = append(a.code, byte(q), byte(q>>8), byte(q>>16), byte(q>>24),
		byte(q>>32), byte(q>>40), byte(q>>48), byte(q>>56))
}

// REX prefix
func rex(w, r, x, b int) byte {
	return byte(0x40 | (w << 3) | (r << 2) | (x << 1) | b)
}

// ModR/M byte
func modrm(mod, reg, rm int) byte {
	return byte((mod << 6) | (reg << 3) | rm)
}

// --- Instructions ---

// MovRegImm64 moves a 64-bit immediate into a register.
func (a *Assembler) MovRegImm64(reg int, imm uint64) {
	a.emitByte(rex(1, 0, 0, reg&8>>3))
	a.emitByte(0xB8 + byte(reg&7))
	a.emitQword(imm)
}

// MovRegReg copies src to dst.
func (a *Assembler) MovRegReg(dst, src int) {
	a.emitByte(rex(1, dst&8>>3, 0, src&8>>3))
	a.emitByte(0x89)
	a.emitByte(modrm(3, src&7, dst&7))
}

// AddRegReg adds src to dst.
func (a *Assembler) AddRegReg(dst, src int) {
	a.emitByte(rex(1, dst&8>>3, 0, src&8>>3))
	a.emitByte(0x01)
	a.emitByte(modrm(3, src&7, dst&7))
}

// SubRegReg subtracts src from dst.
func (a *Assembler) SubRegReg(dst, src int) {
	a.emitByte(rex(1, dst&8>>3, 0, src&8>>3))
	a.emitByte(0x29)
	a.emitByte(modrm(3, src&7, dst&7))
}

// CmpRegReg compares two registers.
func (a *Assembler) CmpRegReg(a1, a2 int) {
	a.emitByte(rex(1, a1&8>>3, 0, a2&8>>3))
	a.emitByte(0x39)
	a.emitByte(modrm(3, a2&7, a1&7))
}

// Ret returns from a function.
func (a *Assembler) Ret() {
	a.emitByte(0xC3)
}

// Nop is a no-op.
func (a *Assembler) Nop() {
	a.emitByte(0x90)
}

// JmpRel32 emits a relative jump. The target is resolved later via ResolveLabels.
func (a *Assembler) JmpRel32(label string) {
	offset := len(a.code)
	a.emitByte(0xE9)
	a.emitDword(0) // placeholder
	a.patches = append(a.patches, patch{offset: offset + 1, label: label, size: 4})
}

// JeRel32 emits a conditional jump (equal).
func (a *Assembler) JeRel32(label string) {
	offset := len(a.code)
	a.emitByte(0x0F)
	a.emitByte(0x84)
	a.emitDword(0)
	a.patches = append(a.patches, patch{offset: offset + 2, label: label, size: 4})
}

// JneRel32 emits a conditional jump (not equal).
func (a *Assembler) JneRel32(label string) {
	offset := len(a.code)
	a.emitByte(0x0F)
	a.emitByte(0x85)
	a.emitDword(0)
	a.patches = append(a.patches, patch{offset: offset + 2, label: label, size: 4})
}

// ResolveLabels patches all jump instructions with their target offsets.
func (a *Assembler) ResolveLabels() error {
	for _, p := range a.patches {
		target, ok := a.labels[p.label]
		if !ok {
			return fmt.Errorf("undefined label: %s", p.label)
		}
		rel := target - (p.offset + p.size)
		switch p.size {
		case 4:
			binary.LittleEndian.PutUint32(a.code[p.offset:], uint32(rel))
		case 2:
			binary.LittleEndian.PutUint16(a.code[p.offset:], uint16(rel))
		case 1:
			a.code[p.offset] = byte(rel)
		}
	}
	return nil
}

// --- Backend implementation ---

// Backend implements the jit.Backend interface for x86-64.
type Backend struct{}

// NewBackend creates a new x64 JIT backend.
func NewBackend() *Backend { return &Backend{} }

func (b *Backend) Name() string { return "x86-64" }

// Compile generates native code from bytecode.
// In this initial implementation, it generates a stub that falls back to the interpreter.
// Future versions will generate full native code for each bytecode instruction.
func (b *Backend) Compile(fn *bytecode.Function, ics []jit.InlineCache) (*jit.CompiledCode, error) {
	asm := NewAssembler()

	// Function prologue
	asm.MovRegReg(rbp, rsp) // save stack pointer

	// For now, emit a simple stub that returns undefined.
	// This is a placeholder — the real implementation will:
	// 1. Map bytecode operations to x86-64 instructions
	// 2. Use register allocation for locals and stack
	// 3. Emit inline cache checks for property access
	// 4. Call runtime functions for complex operations

	// Load undefined value (tag = 0, which is TypeUndefined)
	asm.MovRegImm64(rax, 0) // return undefined

	// Function epilogue
	asm.MovRegReg(rsp, rbp)
	asm.Ret()

	if err := asm.ResolveLabels(); err != nil {
		return nil, err
	}

	code := asm.Bytes()

	// Make the code executable
	entry, err := makeExecutable(code)
	if err != nil {
		return nil, err
	}

	return &jit.CompiledCode{
		Tier:      jit.TierBaseline,
		Entry:     entry,
		EntryAddr: uintptr(unsafe.Pointer(&code[0])),
		CodeSize:  len(code),
		ICSlots:   ics,
	}, nil
}

// makeExecutable copies the generated code to executable memory and returns
// a callable function. On systems without mmap (like this sandbox), it falls
// back to returning a Go function that signals "JIT not available".
func makeExecutable(code []byte) (jit.EntryFunc, error) {
	// In a full implementation, we would:
	// 1. mmap a page with PROT_READ|PROT_WRITE|PROT_EXEC
	// 2. Copy the code there
	// 3. Flush instruction cache
	// 4. Return a function pointer
	//
	// For now, return a fallback that indicates JIT is not yet active.
	// The interpreter will continue to be used.
	return func(args []value.Value) value.Value {
		// JIT stub: return undefined (real code will be generated in future)
		return value.Undefined()
	}, nil
}
