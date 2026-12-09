// Package jit provides the JIT compilation interface for SamEngine.
// It supports two tiers:
//   - Baseline JIT: single-pass code generation, no optimization
//   - Optimizing JIT: type speculation, inline caches, inlining (planned)
package jit

import (
	"sync"
	"sync/atomic"

	"github.com/samaidev/samengine/pkg/bytecode"
	"github.com/samaidev/samengine/pkg/value"
)

// Tier represents a JIT compilation tier.
type Tier int

const (
	TierNone      Tier = iota // Not compiled — interpreted
	TierBaseline              // Baseline JIT (fast compilation, modest speedup)
	TierOptimized             // Optimizing JIT (type speculation, IC, inlining)
)

func (t Tier) String() string {
	switch t {
	case TierNone:
		return "none"
	case TierBaseline:
		return "baseline"
	case TierOptimized:
		return "optimized"
	}
	return "unknown"
}

// EntryFunc is a compiled JIT entry point. Calling it executes the compiled code.
type EntryFunc func(args []value.Value) value.Value

// CompiledCode holds the result of JIT compilation for a function.
type CompiledCode struct {
	Tier       Tier
	Entry      EntryFunc
	EntryAddr  uintptr // raw machine code address (for x64 backend)
	CodeSize   int
	ICSlots    []InlineCache // inline caches for property access
}

// InlineCache caches property lookup results for monomorphic call sites.
type InlineCache struct {
	Shape     *value.Object // observed object shape (hidden class)
	Offset    int           // property offset
	Property  string
	Hits      atomic.Int64
	Misses    atomic.Int64
}

// Compiler is the JIT compiler that converts bytecode to native code.
type Compiler struct {
	mu       sync.Mutex
	compiled map[*bytecode.Function]*CompiledCode
	backend  Backend
	enabled  bool
	threshold int // call count threshold to trigger JIT
}

// Backend is the machine code generation backend (e.g., x64).
type Backend interface {
	Name() string
	Compile(fn *bytecode.Function, ics []InlineCache) (*CompiledCode, error)
}

// NewCompiler creates a JIT compiler with the given backend.
func NewCompiler(backend Backend) *Compiler {
	return &Compiler{
		compiled:  make(map[*bytecode.Function]*CompiledCode),
		backend:   backend,
		enabled:   true,
		threshold: 50, // compile after 50 invocations
	}
}

// SetEnabled enables or disables JIT compilation.
func (c *Compiler) SetEnabled(enabled bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.enabled = enabled
}

// SetThreshold sets the call count threshold for JIT compilation.
func (c *Compiler) SetThreshold(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.threshold = n
}

// MaybeCompile checks if a function should be JIT-compiled and compiles it if needed.
// Returns the compiled code, or nil if not yet compiled.
func (c *Compiler) MaybeCompile(fn *bytecode.Function, callCount int) *CompiledCode {
	if !c.enabled || c.backend == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if cc, ok := c.compiled[fn]; ok {
		return cc
	}
	if callCount < c.threshold {
		return nil
	}

	cc, err := c.backend.Compile(fn, nil)
	if err != nil {
		return nil
	}
	c.compiled[fn] = cc
	return cc
}

// GetCompiled returns the compiled code for a function, or nil.
func (c *Compiler) GetCompiled(fn *bytecode.Function) *CompiledCode {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.compiled[fn]
}

// Stats returns JIT compilation statistics.
type Stats struct {
	CompiledFunctions int
	TotalCodeSize     int
	BaselineCount     int
	OptimizedCount    int
}

// Stats returns current compilation statistics.
func (c *Compiler) Stats() Stats {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Stats{}
	for _, cc := range c.compiled {
		s.CompiledFunctions++
		s.TotalCodeSize += cc.CodeSize
		switch cc.Tier {
		case TierBaseline:
			s.BaselineCount++
		case TierOptimized:
			s.OptimizedCount++
		}
	}
	return s
}

// InvalidateAll clears all compiled code (e.g., for deoptimization).
func (c *Compiler) InvalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.compiled = make(map[*bytecode.Function]*CompiledCode)
}
