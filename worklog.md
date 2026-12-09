# SamEngine Worklog

## Phase 3 Progress

### Completed
- [x] Symbol type (commit cf71bd2)
- [x] ESM Module System (commit 48c3098)
- [x] Generator functions (commit 33efbe3) — function*, yield, yield*, next/return/throw
- [x] Proxy / Reflect API (commit 6622c80) — get/set/has/deleteProperty traps
- [x] for-of iterator protocol (commit 216839a) — arrays, strings, generators, custom iterators
- [x] compileUpdate upvalue fix — i++/i-- on captured variables was a no-op

### Test Status
- 128/128 tests passing (118 VM + 10 ESM)

### Next Steps
- [ ] Computed property names in object literals
- [ ] Tagged template literals
- [ ] WeakMap / WeakSet
- [ ] Array destructuring in for-of
- [ ] Spread in function calls / array literals (verify)
- [ ] test262 compliance testing
- [ ] Optimize JIT execution path
- [ ] Generational GC
- [ ] goja compatibility API completion

## Build
```
cd samengine && /usr/bin/go build ./...
cd samengine && /usr/bin/go test ./... -count=1 -timeout 60s
```

## Session 2026-12-09 (Phase 3 continued)

### Completed Features:
1. **Tagged Template Literals** - `compileTaggedTemplate` with strings array + expressions
2. **WeakMap/WeakSet** - `fmt.Sprintf("%p", obj)` for object identity keys
3. **Optional Chaining (?.)** - `OP_JUMP_IF_NOT_NULLISH` opcode, compileMember/compileCall handle Optional flag
4. **Nullish Coalescing (??)** - Already had `OP_NULLISH`, verified working
5. **Spread in Object Literals ({...obj})** - `OP_SPREAD_OBJECT` opcode
6. **Numeric Separators (1_000_000)** - Lexer accepts underscores, parser strips them
7. **for-of Array Destructuring** - `var [a,b] of pairs`, VariableDeclarator.Name changed to Expression
8. **Promise** - Full implementation: constructor, resolve/reject, then/catch/finally, all, chaining
   - Microtask queue in Interpreter, drained by VM.Run()
   - InternalData stores __state__/__value__/__reason__/__callbacks__
   - Prototype chain for method lookup
9. **async/await** - ASYNC keyword, IsAsync on functions, OP_AWAIT opcode
   - async functions return Promises (wrapInPromise in OP_RETURN)
   - await synchronously unwraps Promise values

### Test Count: 166/166 (156 VM + 10 ESM)
### Latest commit: f812286

### Next Steps:
- async arrow functions
- Promise.race, Promise.allSettled
- try/catch in async functions (await rejection)
- Baseline JIT execution path fix
- test262 compliance testing
- Generational GC
- goja compatibility API

## 2026-12-09 Session: Getter/Setter + Regex + Math/Object/Array methods

### Commits
- `ee523f7` - Fix mutable upvalue boxes for closures + compound assignment upvalue/global + String.concat/toString/valueOf/localeCompare
- `9dd6c9f` - Add async arrow functions support
- `f5b292a` - Add Promise.race and Promise.allSettled
- `90e58d4` - Add try/catch in async functions (await rejection handling)
- `9404fd6` - feat: object getter/setter + Set/Map iterators + size getter + Value.String() fix
- `483c1df` - Add regex literals, RegExp constructor, String.match/search

### Features Added
1. **Mutable Upvalue Boxes** - Closures can now modify outer variables (forEach, map, etc.)
2. **Async Arrow Functions** - `async () => ...`, `async x => ...`
3. **Promise.race / Promise.allSettled**
4. **Try/catch in async functions** - await rejection handling
5. **Getter/Setter** - `get x() {...}`, `set x(v) {...}` in object literals
6. **Regex Literals** - `/pattern/flags` with proper division vs regex detection
7. **RegExp constructor** - test(), exec(), toString()
8. **String.match() / String.search()** - using Go regexp
9. **Math methods** - trunc, sign, cbrt, hypot, expm1, log1p, log2, clz32, fround
10. **Object methods** - fromEntries, getOwnPropertyNames, getOwnPropertyDescriptor, is
11. **Array.prototype** - keys, values, entries
12. **String methods** - concat, toString, valueOf, localeCompare

### Test Count: 183 (173 VM + 10 ESM)
### Opcode Count: 101 (0-100, including OP_NEW_REGEX)
