# SamEngine

A pure-Go JavaScript engine with JIT compilation, designed for safe embedding in Go applications.

## Design Goals

- **Pure Go** — no CGO, no external dependencies, cross-compile anywhere
- **Memory Safe** — leverage Go's type system to eliminate use-after-free, buffer overflows
- **JIT Compilation** — baseline + optimizing JIT for competitive performance
- **Embeddable** — clean API for embedding in Go applications (browsers, serverless, rule engines)
- **Spec Compliant** — target ECMAScript 2024+ (test262)

## Architecture

```
Source → Lexer → Parser → AST → Compiler → Bytecode → Interpreter (Ignition-like)
                                         ↓
                                    JIT Compiler (TurboFan-like)
                                         ↓
                                    Native x86-64 Code
```

### Modules

| Package | Description |
|---------|-------------|
| `pkg/token` | Token definitions |
| `pkg/lexer` | Lexer / Scanner |
| `pkg/ast` | AST node types |
| `pkg/parser` | Recursive descent parser (ES2024+) |
| `pkg/bytecode` | Opcode definitions, bytecode emitter |
| `pkg/compiler` | AST → Bytecode compiler |
| `pkg/interpreter` | Bytecode interpreter (register-based VM) |
| `pkg/jit` | JIT compiler interface + inline caches |
| `pkg/jit/x64` | x86-64 assembler and code generator |
| `pkg/value` | JavaScript value types (Object, Array, String, Number, Function) |
| `pkg/gc` | Garbage collector (mark-sweep, generational planned) |
| `pkg/runtime` | Runtime environment, realm, built-in objects |
| `pkg/optimizer` | Optimization passes, type speculation |
| `pkg/vm` | VM orchestrator tying everything together |

## License

MIT
